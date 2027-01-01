package subtitles

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// jfk is what tinyasr heard of an eleven second clip of a speech, as it
// reports it: note how short most ends are.
const jfk = `[{"text":"And","start":0.44,"end":0.48},{"text":"so","start":0.76,"end":0.80},{"text":"my","start":1.08,"end":1.12},{"text":"fellow","start":1.28,"end":1.44},{"text":"Americans.","start":1.64,"end":2.20},
{"text":"Ask","start":3.56,"end":3.80},{"text":"not","start":4.16,"end":4.20},{"text":"what","start":5.32,"end":5.36},{"text":"your","start":5.76,"end":5.80},{"text":"country","start":6.08,"end":6.32},{"text":"can","start":6.52,"end":6.56},{"text":"do","start":6.80,"end":6.84},{"text":"for","start":7.08,"end":7.12},{"text":"you","start":7.48,"end":7.52},{"text":"ask","start":8.28,"end":8.32},{"text":"what","start":8.72,"end":8.76},{"text":"you","start":9.00,"end":9.04},{"text":"can","start":9.24,"end":9.28},{"text":"do","start":9.44,"end":9.48},{"text":"for","start":9.64,"end":9.68},{"text":"your","start":9.84,"end":9.88},{"text":"country.","start":10.04,"end":10.52}]`

func TestSegmentJFK(t *testing.T) {
	words, err := ParseWords([]byte(jfk))
	if err != nil {
		t.Fatal(err)
	}
	if len(words) != 22 || words[4].Text != "Americans." || words[4].Start != 1640000 || words[4].End != 2200000 {
		t.Fatalf("words: %+v", words)
	}
	// A sentence ends a caption, and so does a pause; a caption stays on a
	// quarter of a second after its last word, and is shown for a second at
	// least where the next caption leaves room.
	want := []Cue{
		{Start: 440000, End: 2670000, Text: "And so my fellow Americans."},
		{Start: 3560000, End: 4770000, Text: "Ask not"},
		{Start: 5320000, End: 8090000, Text: "what your country can do for you"},
		{Start: 8280000, End: 10950000, Text: "ask what you can do for your country."},
	}
	got := SegmentWords(words, "en")
	if !slices.Equal(got, want) {
		t.Errorf("captions:\n got %+v\nwant %+v", got, want)
	}
	check(t, got)
}

func w(text string, start, end float64) Word {
	return Word{Text: text, Start: timeline.Us(start * 1e6), End: timeline.Us(end * 1e6)}
}

func TestSegmentChineseAndJapaneseAreNotSpaced(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "zh-Hant", "ja"} {
		got := SegmentWords([]Word{w("今天", 0, 0.3), w("天气", 0.5, 0.8), w("很好，", 1, 1.3), w("我们", 1.6, 1.9), w("去", 2.1, 2.2), w("公园", 2.4, 2.8), w("吧。", 3, 3.2)}, lang)
		check(t, got)
		if len(got) != 1 || got[0].Text != "今天天气很好，我们去公园吧。" {
			t.Errorf("%s: %+v", lang, got)
		}
	}
	// Latin letters beside characters keep their spaces; Join removes one.
	got := SegmentWords([]Word{w("用", 0, 0.1), w("Wi-Fi", 0.3, 0.6), w("上网", 0.8, 1), {Text: "。", Start: 1100000, End: 1200000, Join: true}}, "zh")
	if len(got) != 1 || got[0].Text != "用 Wi-Fi 上网。" {
		t.Errorf("mixed: %+v", got)
	}
	// Korean is written with spaces.
	got = SegmentWords([]Word{w("안녕하세요", 0, 0.5), w("여러분", 0.7, 1)}, "ko")
	if len(got) != 1 || got[0].Text != "안녕하세요 여러분" {
		t.Errorf("ko: %+v", got)
	}
}

func TestSegmentJoinAndBreaks(t *testing.T) {
	got := SegmentWords([]Word{w("ខ្ញុំ", 0, 0.1), {Text: "ស្រលាញ់", Start: 200000, End: 300000, Join: true}, w("ភាសា", 0.5, 0.6)}, "km")
	if len(got) != 1 || got[0].Text != "ខ្ញុំស្រលាញ់ ភាសា" {
		t.Errorf("join: %+v", got)
	}
	// A line break between words (as a paragraph model reports it) ends a caption.
	got = SegmentWords([]Word{w("One", 0, 0.2), w("\n", 0.3, 0.3), w("two", 0.4, 0.6), w("three", 0.8, 1)}, "en")
	if len(got) != 2 || got[0].Text != "One" || got[1].Text != "two three" {
		t.Errorf("hard break: %+v", got)
	}
	// A pause of more than 0.6 s ends a caption, a shorter one does not.
	got = SegmentWords([]Word{w("slow", 0, 0.1), w("down", 0.5, 0.6), w("now", 1.6, 1.7)}, "en")
	if len(got) != 2 || got[0].Text != "slow down" || got[1].Text != "now" {
		t.Errorf("pause: %+v", got)
	}
	// Nothing to caption.
	if got := SegmentWords(nil, "en"); len(got) != 0 {
		t.Errorf("no words: %+v", got)
	}
	if got := SegmentWords([]Word{w("  ", 0, 1), w("\n\n", 1, 1)}, "en"); len(got) != 0 {
		t.Errorf("blank words: %+v", got)
	}
}

func TestSegmentLongSpeechIsCutIntoTwoLinesAtMost(t *testing.T) {
	var words []Word
	at := 0.0
	for range 120 {
		words = append(words, w("recognition", at, at+0.04))
		at += 0.35
	}
	got := SegmentWords(words, "en")
	check(t, got)
	if len(got) < 10 {
		t.Fatalf("%d captions for a minute of speech", len(got))
	}
	for i, c := range got {
		if c.End-c.Start > maxCueLength+holdAfter+timeline.Second {
			t.Errorf("caption %d lasts %d", i, c.End-c.Start)
		}
		for line := range strings.SplitSeq(c.Text, "\n") {
			if columns(line) > lineColumns {
				t.Errorf("caption %d has a line of %d columns: %q", i, columns(line), line)
			}
		}
	}
	// A wide line is broken at a character boundary, not before a closing mark.
	var han []Word
	for i := range 30 {
		han = append(han, w("汉字", float64(i)*0.3, float64(i)*0.3+0.1))
	}
	han = append(han, w("。", 9.5, 9.6))
	for _, c := range SegmentWords(han, "zh") {
		for line := range strings.SplitSeq(c.Text, "\n") {
			if strings.HasPrefix(line, "。") || columns(line) > lineColumnsCJ+2 {
				t.Errorf("a line of %d columns: %q", columns(line), line)
			}
		}
	}
}

func TestSegmentKeepsToTheTimeline(t *testing.T) {
	// Out of order, negative and huge times do not make overlapping or
	// empty captions.
	words := []Word{w("b", 5, 5.1), w("a", 1, 1.1), {Text: "c", Start: -5, End: -1}, {Text: "d", Start: timeline.MaxTime * 2, End: timeline.MaxTime * 3}, w("e", 6, 5)}
	got := SegmentWords(words, "en")
	check(t, got)
	if len(got) == 0 {
		t.Error("no captions")
	}
	// At most MaxCues captions come out of any amount of speech.
	var many []Word
	for i := range 3 * MaxCues {
		many = append(many, Word{Text: "Yes.", Start: timeline.Us(i) * 2 * timeline.Second, End: timeline.Us(i)*2*timeline.Second + timeline.Millisecond})
	}
	check(t, SegmentWords(many, "en"))
	if n := len(SegmentWords(many, "en")); n != MaxCues {
		t.Errorf("%d captions, want %d", n, MaxCues)
	}
}

func FuzzSegment(f *testing.F) {
	f.Add(jfk, "en")
	f.Add(`[{"text":"今天","start":0,"end":0.3},{"text":"很好。","start":1,"end":1.2},{"text":"\n","start":1.2,"end":1.2}]`, "zh-Hans")
	f.Add(`[{"text":"a","start":0,"end":0,"join":true},{"text":"b","start":0,"end":0}]`, "")
	f.Add(`[{"text":"x","start":1099511627.7,"end":1099511627.7}]`, "ja")
	f.Fuzz(func(t *testing.T, data, lang string) {
		words, err := ParseWords([]byte(data))
		if err != nil {
			return
		}
		cues := SegmentWords(words, lang)
		check(t, cues)
		// The same words, the same captions.
		if again := SegmentWords(words, lang); !slices.Equal(cues, again) {
			t.Fatal("SegmentWords is not deterministic")
		}
	})
}

func TestParseWordsRefusesWhatIsNotWords(t *testing.T) {
	for _, bad := range []string{``, `{}`, `[{"text":"a"}]`, `[{"text":"a","start":-1,"end":0}]`, `[{"text":"a","start":0,"end":1e99}]`, `[{"text":"a","start":"0","end":1}]`, `[{"text":"` + strings.Repeat("x", 300) + `","start":0,"end":1}]`} {
		if _, err := ParseWords([]byte(bad)); !errors.Is(err, ErrInvalidWords) {
			t.Errorf("ParseWords(%.40q) = %v", bad, err)
		}
	}
	if _, err := ParseWords([]byte(`[]`)); !errors.Is(err, ErrEmpty) {
		t.Errorf("an empty list: %v", err)
	}
}

// check holds the promises of SegmentWords about any input.
func check(t testing.TB, cues []Cue) {
	t.Helper()
	if len(cues) > MaxCues {
		t.Fatalf("%d cues", len(cues))
	}
	for i, c := range cues {
		switch {
		case c.Start < 0 || c.End > timeline.MaxTime || c.End-c.Start < timeline.MinClip:
			t.Fatalf("cue %d has the span %d to %d", i, c.Start, c.End)
		case strings.TrimSpace(c.Text) == "" || !utf8.ValidString(c.Text) || strings.HasPrefix(c.Text, "\n") || strings.HasSuffix(c.Text, "\n") || strings.Count(c.Text, "\n") > 1:
			t.Fatalf("cue %d says %q", i, c.Text)
		case i > 0 && c.Start < cues[i-1].End:
			t.Fatalf("cue %d starts at %d, before cue %d ends at %d", i, c.Start, i-1, cues[i-1].End)
		}
	}
}

// Words that all come at once (a recognizer with no times, or a bug) must not
// make the work grow with the square of their number: the captions are cut
// by what they hold, whatever the times say, and spread out in time. The
// cap is loose (a busy machine, the race detector, WebAssembly): work that
// grows with the square of the words takes minutes, not seconds.
func TestSegmentWordsLinearTime(t *testing.T) {
	const n = 20000
	shapes := map[string]func(i int) Word{
		"identical": func(int) Word {
			return Word{Text: "alpha", Start: timeline.Second, End: timeline.Second + 10*timeline.Millisecond}
		},
		"sub-MinClip": func(i int) Word {
			at := timeline.Second + timeline.Us(i%50)*timeline.Millisecond
			return Word{Text: "beta,", Start: at, End: at + 10*timeline.Millisecond}
		},
		"one letter": func(int) Word { return Word{Text: "a", Start: 0, End: 0} },
		"chinese":    func(int) Word { return Word{Text: "你好", Start: 5 * timeline.Second, End: 5 * timeline.Second} },
	}
	for name, word := range shapes {
		words := make([]Word, n)
		for i := range words {
			words[i] = word(i)
		}
		lang := "en"
		if name == "chinese" {
			lang = "zh-Hans"
		}
		began := time.Now()
		cues := SegmentWords(words, lang)
		if took := time.Since(began); took > 3*time.Second {
			t.Errorf("%s: %d words took %v", name, n, took)
		}
		if len(cues) < 2 {
			t.Errorf("%s: %d words made %d captions", name, n, len(cues))
		}
		check(t, cues)
	}
}
