package i18n_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// The code that says something in the editor's language: the editor, its
// view and the hosts it runs in.
var speaking = []string{"../editor", "../editor/ui", "../platform/web", "../platform/desktop"}

// said is what the code asks the catalog App for, as far as reading the
// code tells.
type said struct {
	// sentences are those the code names itself, by where it does: as the
	// words between quotes, or as a constant that is such words.
	sentences map[string]string
	// values are the calls that ask for a sentence only a running program
	// knows, by what they ask for: v.t(n) is "n".
	values map[string]string
	// written is every text between quotes in the code, whatever it is for.
	written map[string]bool
}

// read reads the code of the packages that speak.
func read(t *testing.T) said {
	t.Helper()
	out := said{sentences: map[string]string{}, values: map[string]string{}, written: map[string]bool{}}
	fset := token.NewFileSet()
	var files []*ast.File
	consts := map[string]string{} // "package.Name" -> the words of a constant
	for _, dir := range speaking {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
			for _, d := range f.Decls {
				g, ok := d.(*ast.GenDecl)
				if !ok || g.Tok != token.CONST {
					continue
				}
				for _, spec := range g.Specs {
					v := spec.(*ast.ValueSpec)
					for i, name := range v.Names {
						if i < len(v.Values) {
							if words, ok := quoted(v.Values[i]); ok {
								consts[f.Name.Name+"."+name.Name] = words
							}
						}
					}
				}
			}
		}
	}
	if len(files) < 10 {
		t.Fatalf("only %d files of code were read", len(files))
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if words, ok := quoted(n); ok {
				out.written[words] = true
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			at := 0
			switch fun := call.Fun.(type) {
			case *ast.Ident:
				if fun.Name != "T" && fun.Name != "t" && fun.Name != "say" {
					return true
				}
			case *ast.SelectorExpr:
				if fun.Sel.Name != "T" && fun.Sel.Name != "t" && fun.Sel.Name != "say" {
					return true
				}
				// The T of the timeline's geometry is a time, not a sentence.
				if on := types.ExprString(fun.X); on == "g" || strings.HasSuffix(on, ".geo") {
					return true
				}
				// A catalog is asked in which language first: i18n.App.T(l, "…").
				if x, ok := fun.X.(*ast.SelectorExpr); ok && (x.Sel.Name == "App" || x.Sel.Name == "Page") {
					at = 1
				}
			default:
				return true
			}
			if at >= len(call.Args) {
				return true
			}
			where := fset.Position(call.Pos()).String()
			switch arg := call.Args[at].(type) {
			case *ast.BasicLit:
				if words, ok := quoted(arg); ok {
					out.sentences[where] = words
					return true
				}
			case *ast.Ident:
				if words, ok := consts[f.Name.Name+"."+arg.Name]; ok {
					out.sentences[where] = words
					return true
				}
			case *ast.SelectorExpr:
				if pkg, ok := arg.X.(*ast.Ident); ok {
					if words, ok := consts[pkg.Name+"."+arg.Sel.Name]; ok {
						out.sentences[where] = words
						return true
					}
				}
			}
			out.values[where] = types.ExprString(call.Args[at])
			return true
		})
	}
	return out
}

// quoted is the text of a node that is a text between quotes.
func quoted(n ast.Node) (string, bool) {
	lit, ok := n.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	words, err := strconv.Unquote(lit.Value)
	return words, err == nil
}

// offered is what the editor says that it holds as values, and not as
// words in a call: the names of what it offers, and the errors of a project
// file. Each is asked for by one of the calls that values names.
func offered() map[string][]string {
	var colors, formats, badges, refusals []string
	for _, sw := range editor.TextColors() {
		colors = append(colors, sw.Name)
	}
	for _, f := range editor.Formats() {
		formats = append(formats, f.Name)
	}
	for _, a := range []timeline.Asset{{Kind: timeline.AssetVideo}, {Kind: timeline.AssetImage}, {Kind: timeline.AssetAudio}, {Kind: timeline.AssetAudio, Music: true}} {
		badges = append(badges, editor.Badge(a))
	}
	for _, err := range []error{project.ErrLegacy, project.ErrNewer, project.ErrNotProject, project.ErrTooLarge, project.ErrUnknown, project.ErrDamaged} {
		refusals = append(refusals, err.Error())
	}
	return map[string][]string{
		"n":                        slices.Concat(editor.MediaFilters(), editor.TextPresets(), editor.TextRows(), editor.TextColumns(), editor.TextBackdrops()),
		"sw.Name":                  colors,
		"editor.Formats()[i].Name": formats,
		"f.Name":                   formats,
		"editor.Badge(a)":          badges,
		"known.Error()":            refusals,
		// What a sentence is made of where it is said (Controller.T, say and
		// the view's t), and what a host answered: no words of their own.
		"key": nil,
		"s":   nil,
	}
}

func TestEverySentenceOfTheEditorIsInTheCatalog(t *testing.T) {
	code := read(t)
	if len(code.sentences) < 150 {
		t.Fatalf("only %d sentences were found in the code", len(code.sentences))
	}
	for where, words := range code.sentences {
		if !i18n.App.Has(words) {
			t.Errorf("%s: %q is not in the catalog", where, words)
		}
	}
	lists := offered()
	asked := map[string]bool{}
	for where, value := range code.values {
		asked[value] = true
		if _, ok := lists[value]; !ok {
			t.Errorf("%s asks for the sentence %s, which this test cannot read: say in offered what it can be", where, value)
		}
	}
	for value, words := range lists {
		if !asked[value] {
			t.Errorf("no call asks for the sentence %s any more", value)
		}
		for _, w := range words {
			if !i18n.App.Has(w) {
				t.Errorf("%q, which %s can be, is not in the catalog", w, value)
			}
		}
	}
}

func TestNoSentenceOfTheCatalogIsLeftOver(t *testing.T) {
	code := read(t)
	used := map[string]bool{}
	for _, words := range offered() {
		for _, w := range words {
			used[w] = true
		}
	}
	var over []string
	for _, key := range i18n.App.Keys() {
		if !code.written[key] && !used[key] {
			over = append(over, key)
		}
	}
	slices.Sort(over)
	for _, key := range over {
		t.Errorf("nothing in the code says %q", key)
	}
}

// What the editor says in another language is that language: a sentence
// with something filled in comes out whole.
func TestTheEditorSpeaksEachLanguage(t *testing.T) {
	for l, want := range map[i18n.Lang]string{
		i18n.EN:     "Language: English.",
		i18n.ES:     "Idioma: Español.",
		i18n.FR:     "Langue : Français.",
		i18n.DE:     "Sprache: Deutsch.",
		i18n.PT:     "Idioma: Português.",
		i18n.IT:     "Lingua: Italiano.",
		i18n.CA:     "Idioma: Català.",
		i18n.ZHHans: "语言：简体中文。",
		i18n.ZHHant: "語言：繁體中文。",
		i18n.JA:     "言語：日本語。",
		i18n.KO:     "언어: 한국어.",
	} {
		if got := i18n.App.Sprintf(l, "Language: %s.", l.Name()); got != want {
			t.Errorf("%s: %q, want %q", l, got, want)
		}
	}
}
