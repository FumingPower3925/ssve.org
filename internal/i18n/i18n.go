// Package i18n holds every sentence SSVE shows, in the languages it speaks:
// English, Spanish, French, German, Portuguese and Italian. It imports
// nothing outside the standard library.
//
// A sentence is known by its English text, which is what the code writes:
// c.T("Nothing to undo.") reads as what it says, and shows as that until a
// language is chosen. There are two catalogs. App is what the editor says
// and draws itself, in its window: it is compiled into the program. Page is
// what the pages around it say, in their markup and their scripts: the site
// hands it to the browser as one script (internal/site).
//
// The tests of this package hold both to their word: every language has
// every sentence, with the same places for what is filled in, and every
// sentence the code asks for is in the catalog it asks.
package i18n

import (
	"fmt"
	"slices"
	"strings"
)

// Lang is a language SSVE speaks, by its ISO 639-1 code.
type Lang string

// The languages, English first: it is the one every sentence is written in.
const (
	EN Lang = "en"
	ES Lang = "es"
	FR Lang = "fr"
	DE Lang = "de"
	PT Lang = "pt"
	IT Lang = "it"
)

// Langs lists the languages in the order a picker offers them.
func Langs() []Lang { return []Lang{EN, ES, FR, DE, PT, IT} }

// Name is the language's name in the language itself.
func (l Lang) Name() string {
	switch l {
	case ES:
		return "Español"
	case FR:
		return "Français"
	case DE:
		return "Deutsch"
	case PT:
		return "Português"
	case IT:
		return "Italiano"
	}
	return "English"
}

// Valid reports whether l is one of the languages.
func (l Lang) Valid() bool { return slices.Contains(Langs(), l) }

// Parse finds the language of a tag as a browser gives it ("es-MX", "pt_BR",
// "DE"): its first part decides. ok is false for a language SSVE does not
// speak.
func Parse(tag string) (l Lang, ok bool) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(tag, "-_"); i >= 0 {
		tag = tag[:i]
	}
	l = Lang(tag)
	return l, l.Valid()
}

// Pick chooses the first of some tags, in the order of preference, that is
// a language SSVE speaks, and English when none is.
func Pick(tags ...string) Lang {
	for _, tag := range tags {
		if l, ok := Parse(tag); ok {
			return l
		}
	}
	return EN
}

// Catalog is a set of sentences with their translations.
type Catalog struct {
	// One table for each language but English: its sentences by their
	// English text. A catalog only points at its tables, so that a program
	// that never asks one of the two catalogs anything is built without it:
	// the editor does not carry what the pages say.
	es, fr, de, pt, it *map[string]string
}

// App is what the editor says and draws itself; Page what the pages say.
var (
	App  = Catalog{&appES, &appFR, &appDE, &appPT, &appIT}
	Page = Catalog{&pageES, &pageFR, &pageDE, &pagePT, &pageIT}
)

// Table is the catalog's translations in one language, by their English
// text: nil for English, which needs none. It must not be changed.
func (c Catalog) Table(l Lang) map[string]string {
	var t *map[string]string
	switch l {
	case ES:
		t = c.es
	case FR:
		t = c.fr
	case DE:
		t = c.de
	case PT:
		t = c.pt
	case IT:
		t = c.it
	}
	if t == nil {
		return nil
	}
	return *t
}

// T is a sentence in a language: its translation or, in English and for a
// sentence the catalog does not have, the sentence itself.
func (c Catalog) T(l Lang, key string) string {
	if s, ok := c.Table(l)[key]; ok {
		return s
	}
	return key
}

// Sprintf is T with the sentence's places filled in, as fmt.Sprintf fills
// them. A translation that puts them in another order says which is which
// (%[2]d).
func (c Catalog) Sprintf(l Lang, key string, args ...any) string {
	if len(args) == 0 {
		return c.T(l, key)
	}
	return fmt.Sprintf(c.T(l, key), args...)
}

// Has reports whether the catalog has a sentence.
func (c Catalog) Has(key string) bool {
	_, ok := c.Table(ES)[key]
	return ok
}

// Keys lists the catalog's sentences, in order.
func (c Catalog) Keys() []string {
	keys := make([]string, 0, len(c.Table(ES)))
	for k := range c.Table(ES) {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Decimal is the mark between the whole and the tenths of a number in a
// language: 4.5 in English, 4,5 in the others.
func Decimal(l Lang) string {
	if l == EN || !l.Valid() {
		return "."
	}
	return ","
}
