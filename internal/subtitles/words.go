package subtitles

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// Word is one word (or, for Chinese and Japanese, one piece of text) that a
// speech recognizer heard. Start is when it begins on the timeline; End is
// when the recognizer says it ends, which is often only a few dozen
// milliseconds after Start: what really bounds a word is the start of the
// next one, so SegmentWords never relies on End alone. Join says that the
// word continues the one before with no space between them.
type Word struct {
	Text  string
	Start timeline.Us
	End   timeline.Us
	Join  bool
}

// Limits on a list of words from a recognizer.
const (
	MaxWords     = 1 << 20 // words in one recognition
	maxWordBytes = 256     // bytes of one word
)

// ErrInvalidWords is the error of a list of words that is not a list of
// {text, start, end} objects with times in seconds.
var ErrInvalidWords = errors.New("subtitles: invalid list of words")

// ParseWords reads the words a recognizer reports as JSON: an array of
// {"text": "…", "start": seconds, "end": seconds, "join": bool}, in the order
// spoken. Times are turned into microseconds; a word with an impossible time
// (not a number, below zero or beyond timeline.MaxTime) is an error.
func ParseWords(data []byte) ([]Word, error) {
	var raw []struct {
		Text  string   `json:"text"`
		Start *float64 `json:"start"`
		End   *float64 `json:"end"`
		Join  bool     `json:"join"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidWords, err)
	}
	if len(raw) > MaxWords {
		return nil, ErrTooMany
	}
	limit := float64(timeline.MaxTime) / float64(timeline.Second)
	out := make([]Word, 0, len(raw))
	for i, r := range raw {
		if r.Start == nil || r.End == nil || len(r.Text) > maxWordBytes || !utf8.ValidString(r.Text) {
			return nil, fmt.Errorf("%w: word %d", ErrInvalidWords, i)
		}
		for _, f := range []float64{*r.Start, *r.End} {
			if math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > limit {
				return nil, fmt.Errorf("%w: word %d has the time %v", ErrInvalidWords, i, f)
			}
		}
		out = append(out, Word{
			Text:  r.Text,
			Start: timeline.Us(math.Round(*r.Start * float64(timeline.Second))),
			End:   timeline.Us(math.Round(*r.End * float64(timeline.Second))),
			Join:  r.Join,
		})
	}
	if len(out) == 0 {
		return nil, ErrEmpty
	}
	return out, nil
}

// The shape of the captions SegmentWords makes. Lines are measured in
// columns: a letter takes one, a Chinese, Japanese or Korean character two.
const (
	lineColumns   = 42                         // columns of a line of letters
	lineColumnsCJ = 32                         // columns of a line of Chinese or Japanese (16 characters)
	pauseBreak    = 600 * timeline.Millisecond // a pause that always ends a caption
	softPause     = 400 * timeline.Millisecond // one that does, once a caption holds softColumns
	softColumns   = 24
	maxCueLength  = 6 * timeline.Second
	minCueLength  = timeline.Second
	holdAfter     = 250 * timeline.Millisecond // a caption stays this long after its last word
	sentenceMin   = 800 * timeline.Millisecond // a sentence ends a caption only once it has lasted this long
)

// SegmentWords groups recognized words into captions: sentences and pauses
// end a caption, so do too many characters for two lines (42 columns each, 32
// for Chinese and Japanese) and six seconds, and a caption is never shorter
// than a second where the next one leaves room. Captions do not overlap, and
// each is at least timeline.MinClip long. A caption of more than one line is
// broken at the space or the character nearest its middle, and never so that
// a line starts with a closing mark. Words are joined with a space, except
// where one says Join and between two Chinese or Japanese characters. lang is
// the language of the speech ("en", "zh-Hans", "ja", …).
func SegmentWords(words []Word, lang string) []Cue {
	line := lineColumns
	switch strings.ToLower(lang) {
	case "zh", "zh-hans", "zh-hant", "ja", "yue":
		line = lineColumnsCJ
	}
	type piece struct {
		Word
		hard bool // a line or paragraph break came before it
	}
	var ws []piece
	hard := false
	for _, w := range words {
		text := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\n' {
				return -1
			}
			return r
		}, w.Text)
		if strings.TrimSpace(text) == "" {
			hard = hard || strings.Contains(text, "\n")
			continue
		}
		w.Text = strings.TrimSpace(text)
		w.Start = max(0, min(w.Start, timeline.MaxTime-minCueLength))
		if n := len(ws); n > 0 {
			w.Start = max(w.Start, ws[n-1].Start)
		}
		w.End = max(w.Start, min(w.End, timeline.MaxTime))
		ws = append(ws, piece{w, hard})
		hard = false
	}

	type draft struct {
		text   strings.Builder
		width  int
		start  timeline.Us
		spoken timeline.Us // when the last word has been said
		last   string
		words  int
	}
	var cur draft
	var cues []Cue
	var starts []timeline.Us
	var spokens []timeline.Us
	flush := func() {
		if cur.words == 0 {
			return
		}
		text, _ := wrap(cur.text.String(), line)
		cues = append(cues, Cue{Start: cur.start, Text: text})
		starts = append(starts, cur.start)
		spokens = append(spokens, cur.spoken)
		cur = draft{}
	}
	for _, w := range ws {
		said := spokenEnd(w.Word)
		if cur.words > 0 {
			gap := joinGap(cur.last, w.Text, w.Join)
			next := cur.width + gap + columns(w.Text)
			switch {
			// What can never be shown on two lines ends a caption however
			// close the words are in time, so that a caption, and the work
			// to wrap it, stay small: SegmentWords takes time in proportion
			// to the words. The captions are spaced out below.
			case next > 2*line:
				flush()
			case w.Start-cur.start < timeline.MinClip:
				// Too soon to end a caption: each is at least MinClip long.
			case w.hard,
				w.Start-cur.spoken >= pauseBreak,
				w.Start-cur.spoken >= softPause && cur.width >= softColumns,
				next > line && !fits(cur.text.String()+strings.Repeat(" ", gap)+w.Text, line),
				said-cur.start > maxCueLength:
				flush()
			}
		}
		if cur.words == 0 {
			cur.start = w.Start
		} else if joinGap(cur.last, w.Text, w.Join) == 1 {
			cur.text.WriteByte(' ')
			cur.width++
		}
		cur.text.WriteString(w.Text)
		cur.width += columns(w.Text)
		cur.spoken = max(cur.spoken, said)
		cur.last = w.Text
		cur.words++
		switch {
		case endsSentence(w.Text) && (cur.spoken-cur.start >= sentenceMin || cur.width >= 16):
			flush()
		case endsClause(w.Text) && cur.width*10 >= 2*line*6:
			flush()
		}
		if len(cues) >= MaxCues {
			break
		}
	}
	flush()
	if len(cues) > MaxCues {
		cues, starts, spokens = cues[:MaxCues], starts[:MaxCues], spokens[:MaxCues]
	}
	// Captions start at least MinClip apart, as each is at least that long:
	// words that all come at once (a recognizer with no times) are spread.
	for i := 1; i < len(cues); i++ {
		if starts[i] < starts[i-1]+timeline.MinClip {
			starts[i] = starts[i-1] + timeline.MinClip
			cues[i].Start = starts[i]
		}
		if starts[i]+timeline.MinClip > timeline.MaxTime {
			cues, starts, spokens = cues[:i], starts[:i], spokens[:i]
			break
		}
	}
	for i := range cues {
		spokens[i] = max(spokens[i], starts[i])
		end := spokens[i] + holdAfter
		end = max(end, starts[i]+minCueLength)
		if i+1 < len(cues) {
			end = min(end, starts[i+1])
		}
		cues[i].End = min(end, timeline.MaxTime)
	}
	return cues
}

// spokenEnd is when a word has been said, as far as can be told: its end as
// the recognizer gave it, or the time a word of its length takes to say if
// that is later, since recognizers often report only the moment a word
// starts.
func spokenEnd(w Word) timeline.Us {
	est := 180 * timeline.Millisecond
	for _, r := range w.Text {
		if isWide(r) {
			est += 180 * timeline.Millisecond
		} else {
			est += 60 * timeline.Millisecond
		}
	}
	return max(w.End, w.Start+min(est, 1200*timeline.Millisecond))
}

// joinGap is the width of what goes between a word and the one before it:
// 1 for a space, 0 for nothing.
func joinGap(prev, next string, join bool) int {
	if join {
		return 0
	}
	a, _ := utf8.DecodeLastRuneInString(prev)
	b, _ := utf8.DecodeRuneInString(next)
	if spaceless(a) && spaceless(b) {
		return 0
	}
	return 1
}

// spaceless reports whether r belongs to a script that is written with no
// spaces between words: Han, Japanese kana and the marks of those.
func spaceless(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo) ||
		(r >= 0x3000 && r <= 0x303f) || (r >= 0xff00 && r <= 0xffef)
}

// isWide reports whether r takes two columns: the characters above, Hangul
// and the full-width forms.
func isWide(r rune) bool { return spaceless(r) || unicode.Is(unicode.Hangul, r) }

func columns(s string) int {
	n := 0
	for _, r := range s {
		if isWide(r) {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// closing are the marks that do not start a line.
const closing = ".,;:!?…)]}»”’%、。，．：；！？）］｝】」』〉》ー"

func endsSentence(s string) bool {
	s = strings.TrimRight(s, "\"'”’)»」』")
	r, _ := utf8.DecodeLastRuneInString(s)
	return strings.ContainsRune(".!?…。！？", r)
}

func endsClause(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return strings.ContainsRune(",;:、，；：", r)
}

// fits reports whether text can be shown on at most two lines of line columns.
func fits(text string, line int) bool {
	_, ok := wrap(text, line)
	return ok
}

// wrap breaks text of more than one line's width in two, at the space or the
// character boundary nearest its middle where neither side starts with a
// closing mark. It reports whether both lines are short enough.
func wrap(text string, line int) (string, bool) {
	total := columns(text)
	if total <= line {
		return text, true
	}
	best, bestDiff := -1, math.MaxInt
	skip := 0
	// One pass: the columns before each place are counted as it goes, and
	// the spaces that trimming takes off each side are left out.
	run, trail := 0, 0
	for i, r := range text {
		_, size := utf8.DecodeRuneInString(text[i:])
		right := i + size
		switch {
		case r == ' ':
			lead := 0
			for lead < len(text)-right && text[right+lead] == ' ' {
				lead++
			}
			left, rest := run-trail, total-run-1-lead
			if left > 0 && rest > 0 {
				if d := abs(left - rest); d < bestDiff {
					best, bestDiff, skip = i, d, size
				}
			}
			trail++
		case spaceless(r) && right < len(text):
			trail = 0
			after, _ := utf8.DecodeRuneInString(text[right:])
			if spaceless(after) && !strings.ContainsRune(closing, after) {
				if d := abs(run + 2 - (total - run - 2)); d < bestDiff {
					best, bestDiff, skip = right, d, 0
				}
			}
		default:
			trail = 0
		}
		if isWide(r) {
			run += 2
		} else {
			run++
		}
	}
	if best < 0 {
		return text, false
	}
	left, right := strings.TrimSpace(text[:best]), strings.TrimSpace(text[best+skip:])
	return left + "\n" + right, columns(left) <= line && columns(right) <= line
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
