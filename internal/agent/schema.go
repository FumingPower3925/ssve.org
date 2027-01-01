package agent

import (
	json "encoding/json/v2"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// The arguments of a tool are a Go struct, and its JSON Schema is written
// from the struct, so that what the catalog promises and what the decoder
// accepts cannot differ. A field is a pointer (so that "absent" is not a
// value), a slice, or a struct; its tags say the rest:
//
//	json:"name"   the member's name
//	desc:"…"      what it is, for the agent
//	req:"1"       the member must be there
//	min, max      the range of a number
//	enum:"a,b"    the values a string or a whole number may have
//	minlen, maxlen  the bytes of a string
//	minitems, maxitems  the length of a list
//	def:"…"       the default, as documentation (the handler applies it)
//	nullable:"1"  null is a value
//
// A field with no json tag name is not a member.

// schemaOf writes the JSON Schema of a type.
func schemaOf(t reflect.Type, tag reflect.StructTag) map[string]any {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	s := map[string]any{}
	var typ string
	switch t.Kind() {
	case reflect.String:
		typ = "string"
	case reflect.Bool:
		typ = "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		typ = "integer"
	case reflect.Float32, reflect.Float64:
		typ = "number"
	case reflect.Slice:
		typ = "array"
		s["items"] = schemaOf(t.Elem(), "")
	case reflect.Struct:
		typ = "object"
		props, req := properties(t)
		s["properties"] = props
		s["additionalProperties"] = false
		if len(req) > 0 {
			s["required"] = req
		}
	default:
		panic("agent: no schema for " + t.String())
	}
	if tag.Get("nullable") != "" {
		s["type"] = []string{typ, "null"}
	} else {
		s["type"] = typ
	}
	if d := tag.Get("desc"); d != "" {
		s["description"] = d
	}
	number := func(key, name string) {
		if v := tag.Get(name); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				panic("agent: bad " + name + " tag " + v)
			}
			s[key] = f
		}
	}
	number("minimum", "min")
	number("maximum", "max")
	number("minLength", "minlen")
	number("maxLength", "maxlen")
	number("minItems", "minitems")
	number("maxItems", "maxitems")
	if e := tag.Get("enum"); e != "" {
		vals := strings.Split(e, ",")
		if typ == "integer" {
			ints := make([]int, len(vals))
			for i, v := range vals {
				ints[i], _ = strconv.Atoi(v)
			}
			s["enum"] = ints
		} else {
			s["enum"] = vals
		}
	}
	if d := tag.Get("def"); d != "" {
		switch typ {
		case "boolean":
			s["default"] = d == "true"
		case "integer", "number":
			f, _ := strconv.ParseFloat(d, 64)
			s["default"] = f
		default:
			s["default"] = d
		}
	}
	return s
}

// properties lists the members of a struct type, those of embedded structs
// among them, and which are required.
func properties(t reflect.Type) (map[string]any, []string) {
	props := map[string]any{}
	var req []string
	for f := range t.Fields() {
		if f.Anonymous {
			p, r := properties(f.Type)
			maps.Copy(props, p)
			req = append(req, r...)
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		props[name] = schemaOf(f.Type, f.Tag)
		if f.Tag.Get("req") != "" {
			req = append(req, name)
		}
	}
	return props, req
}

// validate holds a decoded value to what its tags say.
func validate(v any) error {
	return check(reflect.ValueOf(v), "", "")
}

func check(v reflect.Value, name string, tag reflect.StructTag) error {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	where := name
	if where == "" {
		where = "the arguments"
	}
	switch v.Kind() {
	case reflect.String:
		s := v.String()
		if !utf8.ValidString(s) {
			return invalid("%s is not valid UTF-8", where)
		}
		if lo, ok := bound(tag, "minlen"); ok && float64(len(s)) < lo {
			return invalid("%s must have at least %g bytes", where, lo)
		}
		if hi, ok := bound(tag, "maxlen"); ok && float64(len(s)) > hi {
			return invalid("%s must have at most %g bytes", where, hi)
		}
		if e := tag.Get("enum"); e != "" && !slicesHas(strings.Split(e, ","), s) {
			return invalid("%s must be one of %s", where, strings.ReplaceAll(e, ",", ", "))
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return number(float64(v.Int()), where, tag)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return number(float64(v.Uint()), where, tag)
	case reflect.Float32, reflect.Float64:
		return number(v.Float(), where, tag)
	case reflect.Slice:
		if lo, ok := bound(tag, "minitems"); ok && float64(v.Len()) < lo {
			return invalid("%s must have at least %g items", where, lo)
		}
		if hi, ok := bound(tag, "maxitems"); ok && float64(v.Len()) > hi {
			return invalid("%s must have at most %g items", where, hi)
		}
		for i := range v.Len() {
			if err := check(v.Index(i), fmt.Sprintf("%s[%d]", where, i), ""); err != nil {
				return err
			}
		}
	case reflect.Struct:
		return checkStruct(v, name)
	}
	return nil
}

func checkStruct(v reflect.Value, prefix string) error {
	t := v.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Anonymous {
			if err := checkStruct(v.Field(i), prefix); err != nil {
				return err
			}
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		full := name
		if prefix != "" {
			full = prefix + "." + name
		}
		fv := v.Field(i)
		if f.Tag.Get("req") != "" && fv.Kind() == reflect.Pointer && fv.IsNil() && f.Tag.Get("nullable") == "" {
			return invalid("%s is required", full)
		}
		if f.Tag.Get("req") != "" && fv.Kind() == reflect.Slice && fv.IsNil() {
			return invalid("%s is required", full)
		}
		if err := check(fv, full, f.Tag); err != nil {
			return err
		}
	}
	return nil
}

func number(x float64, where string, tag reflect.StructTag) error {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return invalid("%s must be a finite number", where)
	}
	if lo, ok := bound(tag, "min"); ok && x < lo {
		return Errorf(CodeOutOfRange, "%s must be at least %g", where, lo)
	}
	if hi, ok := bound(tag, "max"); ok && x > hi {
		return Errorf(CodeOutOfRange, "%s must be at most %g", where, hi)
	}
	if e := tag.Get("enum"); e != "" && !slicesHas(strings.Split(e, ","), strconv.FormatFloat(x, 'f', -1, 64)) {
		return invalid("%s must be one of %s", where, strings.ReplaceAll(e, ",", ", "))
	}
	return nil
}

func bound(tag reflect.StructTag, name string) (float64, bool) {
	v := tag.Get(name)
	if v == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(v, 64)
	return f, err == nil
}

func slicesHas(list []string, s string) bool {
	return slices.Contains(list, s)
}

// ---- the catalog ----

// entry is one tool as the catalog lists it.
type entry struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations annotations    `json:"annotations"`
	// Page says that the page answers this tool itself.
	Page bool `json:"page,omitzero"`
}

type annotations struct {
	ReadOnly  bool `json:"readOnlyHint"`
	Untrusted bool `json:"untrustedContentHint"`
}

var (
	catalogOnce sync.Once
	catalogJSON []byte
)

// Catalog lists every tool as JSON: [{name, title, description,
// inputSchema, annotations, page?}]. The schemas are JSON Schema objects
// that refuse members they do not name.
func Catalog() []byte {
	catalogOnce.Do(func() {
		list := make([]entry, 0, len(tools()))
		for _, t := range tools() {
			s := schemaOf(reflect.TypeOf(t.args()), "")
			list = append(list, entry{Name: t.Name, Title: t.Title, Description: t.Description, InputSchema: s, Page: t.Page,
				Annotations: annotations{ReadOnly: t.Kind == Read, Untrusted: t.Untrusted}})
		}
		b, err := json.Marshal(list, json.Deterministic(true))
		if err != nil {
			panic("agent: the catalog cannot be written: " + err.Error())
		}
		catalogJSON = b
	})
	return catalogJSON
}
