package agent

import (
	"bytes"
	json "encoding/json/v2"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// feed hands out the bytes of a fuzz input, and zeros when it has none left.
type feed struct {
	b []byte
	i int
}

func (f *feed) next() byte {
	if f.i >= len(f.b) {
		f.i++
		return 0
	}
	f.i++
	return f.b[f.i-1]
}

func (f *feed) done() bool { return f.i >= len(f.b) }

// pool is what a string member may be, besides an ID.
var pool = []string{"", "x", "Hello", "é\n2nd line", "#ff0000", "#abc", "not a color", "00:00:01,000 --> 00:00:02,000", strings.Repeat("w", 70)}

// value makes a value for a schema, as an agent that means well and one that
// does not might: on the edge of its range, just outside it, or anywhere.
func (f *feed) value(s map[string]any, name string, ids []string, depth int) any {
	typ := s["type"]
	if list, ok := typ.([]any); ok {
		typ = list[0]
	}
	if e, ok := s["enum"].([]any); ok && f.next()%8 != 0 {
		return e[int(f.next())%len(e)]
	}
	switch typ {
	case "string":
		if strings.HasSuffix(name, "Id") && f.next()%6 != 0 {
			return ids[int(f.next())%len(ids)]
		}
		if name == "content" && f.next()%2 == 0 {
			return "1\n00:00:01,000 --> 00:00:02,000\nA cue\n\n2\n00:00:02,500 --> 00:00:04,000\nAnother\n"
		}
		return pool[int(f.next())%len(pool)]
	case "boolean":
		return f.next()%2 == 0
	case "integer", "number":
		lo, hi := -10.0, 100.0
		if m, ok := s["minimum"].(float64); ok {
			lo = m
		}
		if m, ok := s["maximum"].(float64); ok {
			hi = m
		}
		var v float64
		switch f.next() % 6 {
		case 0:
			v = lo
		case 1:
			v = hi
		case 2:
			v = lo - 1
		case 3:
			v = hi + 1
		default:
			v = lo + (hi-lo)*float64(f.next())/255
			if strings.Contains(name, "econds") || name == "seconds" {
				v = float64(f.next()) / 8 // the film is short: stay on it
			}
		}
		if typ == "integer" {
			return int(v)
		}
		return v
	case "array":
		n := int(f.next() % 4)
		out := make([]any, n)
		for i := range out {
			out[i] = f.value(s["items"].(map[string]any), name, ids, depth+1)
		}
		return out
	case "object":
		out := map[string]any{}
		props := s["properties"].(map[string]any)
		req := map[string]bool{}
		if r, ok := s["required"].([]any); ok {
			for _, n := range r {
				req[n.(string)] = true
			}
		}
		for n, p := range sortedProps(props) {
			if depth < 4 && (req[n] && f.next()%16 != 0 || f.next()%3 == 0) {
				out[n] = f.value(p, n, ids, depth+1)
			}
		}
		if f.next()%64 == 0 {
			out["surprise"] = 1
		}
		return out
	}
	return nil
}

// sortedProps iterates the members of a schema in a stable order.
func sortedProps(props map[string]any) func(func(string, map[string]any) bool) {
	names := make([]string, 0, len(props))
	for n := range props {
		names = append(names, n)
	}
	for i := range names {
		for j := i + 1; j < len(names); j++ {
			if names[j] < names[i] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}
	return func(yield func(string, map[string]any) bool) {
		for _, n := range names {
			if !yield(n, props[n].(map[string]any)) {
				return
			}
		}
	}
}

func saved(t *testing.T, p timeline.Project) []byte {
	t.Helper()
	b, err := project.Save(p)
	if err != nil {
		t.Fatalf("the project cannot be saved: %v", err)
	}
	return b
}

// FuzzAgentToolsKeepInvariants makes calls of tools, some of them well
// formed and some garbled, against a project. After each one the project
// must be valid; a call that fails must leave it as it was; one that edits
// must be exactly one step of history (one undo brings back the project as
// it was, one redo the edit); and all of them undone leave the first project.
func FuzzAgentToolsKeepInvariants(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{8, 0, 1, 2, 3, 4, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27})
	f.Add([]byte("a seed that has the fuzzer call all sorts of tools with all sorts of arguments, and now some more to call"))
	f.Add(bytes.Repeat([]byte{0x81, 3, 200, 7, 60, 2, 1, 250, 9}, 40))
	f.Add(bytes.Repeat([]byte{0x02, 16, 1, 9, 4, 3, 77, 5, 6, 0, 255}, 60))
	f.Fuzz(func(t *testing.T, data []byte) {
		w := seeded(t)
		w.must(t, "add_text", `{"text":"Base","startSeconds":1}`)
		w.must(t, "add_captions", `{"cues":[{"startSeconds":2,"endSeconds":3,"text":"cue"}]}`)
		clear(w.agentRevs) // what was set up is the user's
		start := saved(t, w.Project())
		startRev := w.Revision()
		var names []*Tool
		var schemas []map[string]any
		for _, e := range readCatalog(t) {
			if tool, _ := Lookup(e.Name); !tool.Page {
				names, schemas = append(names, tool), append(schemas, e.InputSchema)
			}
		}
		in := &feed{b: data}
		edits := 0
		for n := 0; n < 150 && !in.done(); n++ {
			mode := in.next()
			k := int(in.next()) % len(names)
			tool := names[k]
			var ids []string
			ids = append(ids, "nope")
			for _, a := range w.Project().Assets {
				ids = append(ids, a.ID)
			}
			for _, tr := range w.Project().Tracks {
				ids = append(ids, tr.ID)
				for _, c := range tr.Clips {
					ids = append(ids, c.ID)
				}
			}
			var args string
			if mode%4 == 0 { // garbled
				l := int(in.next())
				var raw []byte
				for range l {
					raw = append(raw, in.next())
				}
				args = string(raw)
			} else {
				raw, err := json.Marshal(in.value(schemas[k], "", ids, 0))
				if err != nil {
					t.Fatal(err)
				}
				args = string(raw)
			}
			before, rev := saved(t, w.Project()), w.Revision()
			m := w.call(tool.Name, args)
			if _, ok := m["ok"].(bool); !ok {
				t.Fatalf("%s %q: no ok in %v", tool.Name, args, m)
			}
			if err := w.Project().Validate(); err != nil {
				t.Fatalf("%s %q left an invalid project: %v", tool.Name, args, err)
			}
			after := saved(t, w.Project())
			switch {
			case m["ok"] != true:
				if !bytes.Equal(before, after) || w.Revision() != rev {
					t.Fatalf("%s %q failed (%v) and changed the project", tool.Name, args, m["error"])
				}
			case tool.Kind == Read || tool.Kind == Nav || tool.Kind == Gate:
				if !bytes.Equal(before, after) || w.Revision() != rev {
					t.Fatalf("%s %q changed the project", tool.Name, args)
				}
			case tool.Kind == Edit:
				edits++
				if w.Revision() == rev {
					t.Fatalf("%s %q made no step", tool.Name, args)
				}
				// One step: one undo brings back what it was, and one redo the edit.
				if !w.ed.Undo() || !bytes.Equal(saved(t, w.Project()), before) || w.Revision() != rev {
					t.Fatalf("%s %q was not one undo step", tool.Name, args)
				}
				if !w.ed.Redo() || !bytes.Equal(saved(t, w.Project()), after) {
					t.Fatalf("%s %q was not redone", tool.Name, args)
				}
			}
			if _, _, ok := w.Project().FindClip(w.selected); !ok && w.selected != "" {
				t.Fatalf("%s %q left a clip selected that is gone", tool.Name, args)
			}
		}
		// All of it undone leaves the project it began with, and what is left survives its file.
		final := w.Project()
		loaded, err := project.Load(saved(t, final))
		if err != nil {
			t.Fatalf("the project cannot be loaded again: %v", err)
		}
		if !bytes.Equal(saved(t, loaded), saved(t, final)) {
			t.Fatal("the project is not the same after saving and loading")
		}
		for w.Revision() != startRev && w.ed.Undo() {
		}
		if w.Revision() != startRev || !bytes.Equal(saved(t, w.Project()), start) {
			t.Fatalf("all of it undone (%d edits) is not the project it began with", edits)
		}
	})
}
