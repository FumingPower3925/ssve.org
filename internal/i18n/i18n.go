// Package i18n holds every sentence SSVE shows, in the languages it speaks:
// English, Catalan, Spanish, French, German, Portuguese, Italian, Simplified
// and Traditional Chinese, Japanese and Korean. It imports nothing outside
// the standard library.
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

// Lang is a language SSVE speaks, by its BCP 47 tag: its ISO 639-1 code,
// and for Chinese the script as well, as "zh-Hans" is the language of
// "zh-CN" and "zh-Hant" that of "zh-TW".
type Lang string

// The languages, English first: it is the one every sentence is written in.
const (
	EN     Lang = "en"
	CA     Lang = "ca"
	ES     Lang = "es"
	FR     Lang = "fr"
	DE     Lang = "de"
	PT     Lang = "pt"
	IT     Lang = "it"
	ZHHans Lang = "zh-Hans"
	ZHHant Lang = "zh-Hant"
	JA     Lang = "ja"
	KO     Lang = "ko"
)

// Langs lists the languages in the order a picker offers them.
func Langs() []Lang { return []Lang{EN, CA, ES, FR, DE, PT, IT, ZHHans, ZHHant, JA, KO} }

// Name is the language's name in the language itself.
func (l Lang) Name() string {
	switch l {
	case CA:
		return "Català"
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
	case ZHHans:
		return "简体中文"
	case ZHHant:
		return "繁體中文"
	case JA:
		return "日本語"
	case KO:
		return "한국어"
	}
	return "English"
}

// Mark is the few characters that stand for the language on a button: its
// code in capitals ("ES"), and for the languages written in Han or Hangul
// the one character that tells it (简 is Simplified Chinese, 繁 Traditional,
// 日 Japanese, 한 Korean).
func (l Lang) Mark() string {
	switch l {
	case ZHHans:
		return "简"
	case ZHHant:
		return "繁"
	case JA:
		return "日"
	case KO:
		return "한"
	}
	return strings.ToUpper(string(l))
}

// Valid reports whether l is one of the languages.
func (l Lang) Valid() bool { return slices.Contains(Langs(), l) }

// Parse finds the language of a tag as a browser gives it ("es-MX", "pt_BR",
// "DE"): its first part decides, but for Chinese, which is Traditional where
// the tag names the script Hant, or lacking a script, the region of Taiwan,
// Hong Kong or Macao, and Simplified otherwise ("zh", "zh-CN", "zh-SG"). ok
// is false for a language SSVE does not speak.
func Parse(tag string) (l Lang, ok bool) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(tag, ".@"); i >= 0 { // a locale of the system: zh_TW.UTF-8
		tag = tag[:i]
	}
	parts := strings.FieldsFunc(tag, func(r rune) bool { return r == '-' || r == '_' })
	if len(parts) == 0 || strings.HasPrefix(tag, "-") || strings.HasPrefix(tag, "_") {
		return "", false
	}
	if parts[0] != "zh" {
		l = Lang(parts[0])
		return l, l.Valid()
	}
	for _, p := range parts[1:] {
		switch p {
		case "hant":
			return ZHHant, true
		case "hans":
			return ZHHans, true
		}
	}
	for _, p := range parts[1:] {
		switch p {
		case "tw", "hk", "mo":
			return ZHHant, true
		}
	}
	return ZHHans, true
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
	ca, es, fr, de, pt, it, hans, hant, ja, ko *map[string]string
}

// App is what the editor says and draws itself; Page what the pages say.
var (
	App  = Catalog{&appCA, &appES, &appFR, &appDE, &appPT, &appIT, &appZHHans, &appZHHant, &appJA, &appKO}
	Page = Catalog{&pageCA, &pageES, &pageFR, &pageDE, &pagePT, &pageIT, &pageZHHans, &pageZHHant, &pageJA, &pageKO}
)

// Table is the catalog's translations in one language, by their English
// text: nil for English, which needs none. It must not be changed.
func (c Catalog) Table(l Lang) map[string]string {
	var t *map[string]string
	switch l {
	case CA:
		t = c.ca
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
	case ZHHans:
		t = c.hans
	case ZHHant:
		t = c.hant
	case JA:
		t = c.ja
	case KO:
		t = c.ko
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
// language: 4.5 in English, Chinese, Japanese and Korean, 4,5 in the others.
func Decimal(l Lang) string {
	switch l {
	case EN, ZHHans, ZHHant, JA, KO:
		return "."
	}
	if !l.Valid() {
		return "."
	}
	return ","
}
