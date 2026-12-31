package ui

import (
	"io/fs"
	"strconv"
	"strings"
	"sync"

	"github.com/FumingPower3925/ssve.org/internal/i18n"
	words "github.com/egoist/mygo/i18n"
)

// MyGo says a few things itself, in the windows of any app: the lines of
// the menu of a field that is typed in, and the name of the button that
// empties a search. It says them in the language it shows, and an app
// gives it the words with a catalog of its own, which names them
// mygo.<name>. This is the editor's: it is made of the sentences of the
// editor's catalog (i18n.App), so that every word of the window is kept in
// one place and is checked with the others.
//
// The catalog also tells MyGo which languages the editor is written in.
// Which of them it shows is for the host of the editor to say, with the
// language of the editor (mygo.App.SetLocale): the page's <html lang>, and
// what MyGo says itself, follow from there.

// builtin are MyGo's own words as the editor says them in a language, by
// the names MyGo knows them by.
func builtin(l i18n.Lang) map[string]string {
	return map[string]string{
		"undo":      i18n.App.T(l, "Undo"),
		"cut":       i18n.App.T(l, "Cut"),
		"copy":      i18n.App.T(l, "Copy"),
		"paste":     i18n.App.T(l, "Paste"),
		"delete":    i18n.App.T(l, "Delete"),
		"selectAll": i18n.App.T(l, "Select all"),
		"clear":     i18n.App.T(l, "Clear the search"),
	}
}

// catalogs are the catalog as MyGo reads it: one file for each language,
// named after it, of the words by their names. A message of MyGo's takes
// what is between braces as a place to fill and an apostrophe as a quote:
// the words of the editor have neither, which its tests make sure of.
type catalogs map[string]string

func newCatalogs() catalogs {
	files := catalogs{}
	for _, l := range i18n.Langs() {
		var b strings.Builder
		b.WriteString(`{"@@locale":` + strconv.Quote(string(l)))
		named := builtin(l)
		for _, name := range []string{"undo", "cut", "copy", "paste", "delete", "selectAll", "clear"} {
			b.WriteString(`,` + strconv.Quote("mygo."+name) + `:` + strconv.Quote(named[name]))
		}
		b.WriteString("}")
		files[string(l)+".json"] = b.String()
	}
	return files
}

// Open implements fs.FS. MyGo lists the files and reads each whole (Glob,
// ReadFile): none is opened.
func (c catalogs) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// Glob implements fs.GlobFS: every file is at the root.
func (c catalogs) Glob(pattern string) (names []string, err error) {
	for _, l := range i18n.Langs() {
		name := string(l) + ".json"
		ok, err := matches(pattern, name)
		if err != nil {
			return nil, err
		}
		if _, has := c[name]; ok && has {
			names = append(names, name)
		}
	}
	return names, nil
}

// ReadFile implements fs.ReadFileFS.
func (c catalogs) ReadFile(name string) ([]byte, error) {
	s, ok := c[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return []byte(s), nil
}

// matches reports whether a file of the catalog is one a pattern asks for:
// MyGo asks for every file of JSON.
func matches(pattern, name string) (bool, error) {
	if pattern != "*.json" {
		return false, &fs.PathError{Op: "glob", Path: pattern, Err: fs.ErrInvalid}
	}
	return strings.HasSuffix(name, ".json"), nil
}

var speak sync.Once

// speakBuiltin gives MyGo the editor's words for what it says itself. The
// first window does it, once for the program.
func speakBuiltin() {
	speak.Do(func() {
		c, err := words.NewCatalog(newCatalogs(), string(i18n.EN))
		if err != nil {
			panic("ui: the catalog of MyGo's own words: " + err.Error())
		}
		words.Register(c)
	})
}
