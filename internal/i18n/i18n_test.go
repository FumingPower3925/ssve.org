package i18n

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestLanguages(t *testing.T) {
	langs := Langs()
	if len(langs) != 11 || langs[0] != EN {
		t.Fatalf("languages %v", langs)
	}
	names := map[string]bool{}
	for _, l := range langs {
		if !l.Valid() || l.Name() == "" || names[l.Name()] {
			t.Errorf("%q is named %q", l, l.Name())
		}
		names[l.Name()] = true
	}
	for _, want := range []string{"English", "Català", "Español", "Français", "Deutsch", "Português", "Italiano", "简体中文", "繁體中文", "日本語", "한국어"} {
		if !names[want] {
			t.Errorf("no language is named %s", want)
		}
	}
	if Lang("xx").Valid() || Lang("").Valid() || Lang("xx").Name() != "English" {
		t.Error("a language SSVE does not speak passes for one")
	}
}

func TestParseAndPick(t *testing.T) {
	for _, tc := range []struct {
		tag  string
		want Lang
	}{
		{"es", ES}, {"es-MX", ES}, {"pt_BR", PT}, {" DE ", DE}, {"fr-CA", FR}, {"it-IT", IT}, {"en-GB", EN},
		{"ca", CA}, {"ca-ES", CA}, {"ca-AD", CA}, {"CA_es", CA}, {"ca-ES-valencia", CA},
		{"ja", JA}, {"ja-JP", JA}, {"ko", KO}, {"ko-KR", KO}, {"ko_KR.UTF-8", KO},
		{"zh", ZHHans}, {"zh-CN", ZHHans}, {"zh-SG", ZHHans}, {"zh-Hans", ZHHans}, {"zh-Hans-CN", ZHHans}, {"zh-Hans-HK", ZHHans}, {"zh_CN.UTF-8", ZHHans}, {"ZH", ZHHans},
		{"zh-TW", ZHHant}, {"zh-HK", ZHHant}, {"zh-MO", ZHHant}, {"zh-Hant", ZHHant}, {"zh-Hant-TW", ZHHant}, {"zh-Hant-CN", ZHHant}, {"zh_TW.UTF-8", ZHHant}, {"zh-hant-hk", ZHHant},
	} {
		if l, ok := Parse(tc.tag); !ok || l != tc.want {
			t.Errorf("Parse(%q) = %q, %v", tc.tag, l, ok)
		}
	}
	for _, tag := range []string{"", "xx", "nl", "e", "español", "-es", "_zh", "zhx", "cmn-Hans", " "} {
		if l, ok := Parse(tag); ok {
			t.Errorf("Parse(%q) = %q", tag, l)
		}
	}
	for want, tags := range map[Lang][]string{
		EN:     nil,
		ES:     {"es-ES", "en"},
		FR:     {"nl", "fr", "de"},
		JA:     {"ja-JP", "en"},
		KO:     {"sv", "ko-KR"},
		CA:     {"ca-ES", "es"},
		ZHHant: {"zh-TW", "zh"},
		ZHHans: {"zh", "zh-TW"},
		DE:     {"nl", "", "de-AT"},
		PT:     {"pt"},
	} {
		if got := Pick(tags...); got != want {
			t.Errorf("Pick(%q) = %q, want %q", tags, got, want)
		}
	}
	if Pick("nl", "sv") != EN {
		t.Error("with no language it speaks, SSVE does not speak English")
	}
}

func TestDecimal(t *testing.T) {
	for _, l := range Langs() {
		want := ","
		switch l {
		case EN, ZHHans, ZHHant, JA, KO:
			want = "."
		}
		if Decimal(l) != want {
			t.Errorf("Decimal(%q) = %q", l, Decimal(l))
		}
	}
	if Decimal("xx") != "." {
		t.Error("an unknown language does not count as English does")
	}
}

func TestCatalog(t *testing.T) {
	if got := App.T(ES, "Undo"); got != "Deshacer" {
		t.Errorf("Undo in Spanish is %q", got)
	}
	if got := App.T(EN, "Undo"); got != "Undo" {
		t.Errorf("Undo in English is %q", got)
	}
	if got := App.T(DE, "no such sentence"); got != "no such sentence" {
		t.Errorf("a sentence the catalog lacks came out as %q", got)
	}
	if got := App.T("xx", "Undo"); got != "Undo" {
		t.Errorf("Undo in no language is %q", got)
	}
	if got := App.Sprintf(FR, "Language: %s.", "Français"); got != "Langue : Français." {
		t.Errorf("Sprintf: %q", got)
	}
	if got := App.Sprintf(IT, "Undo"); got != "Annulla" {
		t.Errorf("Sprintf with nothing to fill in: %q", got)
	}
	if !App.Has("Undo") || App.Has("no such sentence") || !Page.Has("Open editor") {
		t.Error("Has")
	}
	if App.Table(EN) != nil || Page.Table("xx") != nil || len(App.Table(PT)) == 0 {
		t.Error("Table")
	}
	keys := Page.Keys()
	if len(keys) != len(Page.Table(ES)) || !slices.IsSorted(keys) {
		t.Errorf("Keys lists %d sentences of %d, sorted: %v", len(keys), len(Page.Table(ES)), slices.IsSorted(keys))
	}
	if (Catalog{}).T(ES, "x") != "x" || (Catalog{}).Has("x") || len((Catalog{}).Keys()) != 0 {
		t.Error("an empty catalog has sentences")
	}
}

// What a sentence has filled in: the verbs of fmt in what the editor says,
// {0} and the like in what the pages say.
var (
	verb  = regexp.MustCompile(`%(?:\[\d+\])?[-+# 0]*\d*(?:\.\d+)?[a-zA-Z%]`)
	place = regexp.MustCompile(`\{\d\}`)
)

// filled lists what a sentence has filled in, in order of kind: a
// translation may put its places in another order, and must have the same.
func filled(re *regexp.Regexp, s string) []string {
	found := re.FindAllString(s, -1)
	slices.Sort(found)
	return found
}

// ending is how a sentence ends, as far as its translations must end the
// same: with a full stop, an ellipsis, a question, a colon, or none of them.
// The full-width marks of Chinese and Japanese count as the ones they stand
// for.
func ending(s string) string {
	s = strings.TrimRight(s, " \u00a0")
	for _, e := range []struct{ mark, as string }{
		{"…", "…"}, {".", "."}, {"。", "."}, {"?", "?"}, {"？", "?"}, {":", ":"}, {"：", ":"},
	} {
		if strings.HasSuffix(s, e.mark) {
			return e.as
		}
	}
	return ""
}

func TestEveryLanguageHasEverySentence(t *testing.T) {
	for name, c := range map[string]Catalog{"App": App, "Page": Page} {
		keys := c.Keys()
		if len(keys) < 150 {
			t.Errorf("%s has %d sentences", name, len(keys))
		}
		fills, other := verb, place
		if name == "Page" {
			fills, other = place, verb
		}
		for _, l := range Langs()[1:] {
			table := c.Table(l)
			if len(table) != len(keys) {
				t.Errorf("%s in %s has %d sentences, not %d", name, l, len(table), len(keys))
			}
			for _, key := range keys {
				said, ok := table[key]
				switch {
				case !ok:
					t.Errorf("%s in %s lacks %q", name, l, key)
					continue
				case strings.TrimSpace(said) == "":
					t.Errorf("%s in %s says nothing for %q", name, l, key)
					continue
				}
				if want, got := filled(fills, key), filled(fills, said); !slices.Equal(want, got) {
					t.Errorf("%s in %s: %q fills in %v, its translation %q fills in %v", name, l, key, want, said, got)
				}
				if found := other.FindString(said); found != "" && other.FindString(key) == "" {
					t.Errorf("%s in %s: %q has %s, which nothing fills in there", name, l, said, found)
				}
				if strings.HasPrefix(key, " ") != strings.HasPrefix(said, " ") || strings.HasSuffix(key, " ") != strings.HasSuffix(said, " ") {
					t.Errorf("%s in %s: %q and %q do not start and end with the same space", name, l, key, said)
				}
				if ending(key) != ending(said) {
					t.Errorf("%s in %s: %q ends with %q, %q with %q", name, l, key, ending(key), said, ending(said))
				}
				if strings.Contains(said, "  ") || strings.ContainsAny(said, "\t\n\"") || strings.Contains(said, "'") {
					t.Errorf("%s in %s: %q has a double space, a line break or a typewriter quote", name, l, said)
				}
			}
		}
	}
}

// The letters the languages need beyond those of English, which the editor
// must be able to draw: each of them is in a sentence it shows.
func TestTheLettersOfTheLanguagesAreInWhatTheEditorSays(t *testing.T) {
	var all strings.Builder
	for _, l := range Langs()[1:] {
		for _, said := range App.Table(l) {
			all.WriteString(said)
		}
	}
	for _, r := range "áéíóúñüçäößãõàèêò·" {
		if !strings.ContainsRune(all.String(), r) {
			t.Errorf("no sentence of the editor has %q", r)
		}
	}
}
