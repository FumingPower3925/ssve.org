// Package subtitles parses and formats SubRip (.srt) and WebVTT (.vtt)
// subtitle files. It imports nothing outside the standard library and
// internal/timeline.
package subtitles

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// Format identifies a subtitle file format.
type Format string

// Supported subtitle formats.
const (
	SRT Format = "srt"
	VTT Format = "vtt"
)

// Limits bound the size and cue count of an imported subtitle file.
const (
	MaxSize        = 4 << 20 // 4 MiB
	MaxCues        = 5000
	maxRawCueBytes = 256 << 10 // 256 KiB cap on raw cue payload before tag stripping
)

// Errors returned by Parse, ParseSRT and ParseVTT. Test with errors.Is.
var (
	ErrEmpty            = errors.New("subtitles: no cues found")
	ErrTooLarge         = errors.New("subtitles: file is too large")
	ErrTooMany          = errors.New("subtitles: too many cues")
	ErrInvalidEncoding  = errors.New("subtitles: invalid UTF-8")
	ErrInvalidHeader    = errors.New("subtitles: missing WEBVTT header")
	ErrInvalidTimestamp = errors.New("subtitles: invalid timestamp")
	ErrInvalidRange     = errors.New("subtitles: cue end is not after start")
	ErrInvalidCue       = errors.New("subtitles: malformed cue")
)

// Cue is one timed subtitle entry. Start and End are timeline positions in
// microseconds with End > Start, and Text is the cue's plain text (possibly
// multi-line).
type Cue struct {
	Start timeline.Us
	End   timeline.Us
	Text  string
}

// FileName returns the default download file name for format f.
func FileName(f Format) string {
	if f == VTT {
		return "captions.vtt"
	}
	return "captions.srt"
}

// MIME returns the media type for format f.
func MIME(f Format) string {
	if f == VTT {
		return "text/vtt; charset=utf-8"
	}
	return "application/x-subrip; charset=utf-8"
}

// Parse detects whether data is WebVTT or SRT from name's extension (or from
// the WEBVTT header when name has no known extension) and parses its cues.
func Parse(data []byte, name string) ([]Cue, Format, error) {
	switch strings.ToLower(path.Ext(strings.TrimSpace(name))) {
	case ".vtt":
		cues, err := ParseVTT(data)
		return cues, VTT, err
	case ".srt":
		cues, err := ParseSRT(data)
		return cues, SRT, err
	}
	trimmed := bytes.TrimPrefix(data, utf8BOM)
	if hasVTTHeader(trimmed) {
		cues, err := ParseVTT(data)
		return cues, VTT, err
	}
	cues, err := ParseSRT(data)
	return cues, SRT, err
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

func hasVTTHeader(b []byte) bool {
	if !bytes.HasPrefix(b, []byte("WEBVTT")) {
		return false
	}
	if len(b) == 6 {
		return true
	}
	c := b[6]
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

// prepare validates size and UTF-8 encoding, strips an optional UTF-8 BOM, and
// normalizes CRLF and lone CR line endings to LF.
func prepare(data []byte) (string, error) {
	if len(data) > MaxSize {
		return "", fmt.Errorf("%w (%d bytes; limit %d)", ErrTooLarge, len(data), MaxSize)
	}
	data = bytes.TrimPrefix(data, utf8BOM)
	if !utf8.Valid(data) {
		return "", ErrInvalidEncoding
	}
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s, nil
}

// splitBlocks groups lines into non-empty blocks separated by blank lines.
func splitBlocks(lines []string) [][]string {
	var blocks [][]string
	var cur []string
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			if len(cur) > 0 {
				blocks = append(blocks, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 {
		blocks = append(blocks, cur)
	}
	return blocks
}

// ParseSRT parses SubRip (.srt) subtitle data.
func ParseSRT(data []byte) ([]Cue, error) {
	s, err := prepare(data)
	if err != nil {
		return nil, err
	}
	blocks := splitBlocks(strings.Split(s, "\n"))
	if len(blocks) == 0 {
		return nil, ErrEmpty
	}
	cues := make([]Cue, 0, len(blocks))
	for bi, block := range blocks {
		if len(cues) >= MaxCues {
			return nil, fmt.Errorf("%w: more than %d cues", ErrTooMany, MaxCues)
		}
		idx := 0
		if !strings.Contains(block[0], "-->") && isDigits(strings.TrimSpace(block[0])) {
			idx = 1
		}
		if idx >= len(block) {
			return nil, fmt.Errorf("%w: cue %d has no timing line", ErrInvalidCue, bi+1)
		}
		start, end, err := parseSRTTiming(block[idx])
		if err != nil {
			return nil, fmt.Errorf("cue %d: %w", bi+1, err)
		}
		if idx+1 >= len(block) {
			return nil, fmt.Errorf("%w: cue %d has no text", ErrInvalidCue, bi+1)
		}
		text := cleanSRTText(strings.Join(block[idx+1:], "\n"))
		if strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("%w: cue %d has empty text", ErrInvalidCue, bi+1)
		}
		cues = append(cues, Cue{Start: start, End: end, Text: text})
	}
	if len(cues) == 0 {
		return nil, ErrEmpty
	}
	return cues, nil
}

// ParseVTT parses WebVTT (.vtt) subtitle data.
func ParseVTT(data []byte) ([]Cue, error) {
	s, err := prepare(data)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(s, "\n")
	if len(lines) == 0 || !isVTTHeaderLine(lines[0]) {
		return nil, ErrInvalidHeader
	}
	// Skip optional header metadata lines before the first blank line.
	pos := 1
	for pos < len(lines) && strings.TrimSpace(lines[pos]) != "" {
		if strings.Contains(lines[pos], "-->") {
			return nil, fmt.Errorf("%w: missing blank line after WEBVTT header", ErrInvalidHeader)
		}
		pos++
	}
	blocks := splitBlocks(lines[pos:])
	if len(blocks) == 0 {
		return nil, ErrEmpty
	}
	cues := make([]Cue, 0, len(blocks))
	for bi, block := range blocks {
		head := strings.TrimSpace(block[0])
		if isVTTIgnoredBlock(head) {
			continue
		}
		if len(cues) >= MaxCues {
			return nil, fmt.Errorf("%w: more than %d cues", ErrTooMany, MaxCues)
		}
		idx := 0
		if !strings.Contains(block[0], "-->") {
			idx = 1
		}
		if idx >= len(block) || !strings.Contains(block[idx], "-->") {
			return nil, fmt.Errorf("%w: block %d has no timing line", ErrInvalidCue, bi+1)
		}
		start, end, err := parseVTTTiming(block[idx])
		if err != nil {
			return nil, fmt.Errorf("cue %d: %w", len(cues)+1, err)
		}
		if idx+1 >= len(block) {
			return nil, fmt.Errorf("%w: cue %d has no text", ErrInvalidCue, len(cues)+1)
		}
		text := cleanVTTText(strings.Join(block[idx+1:], "\n"))
		if strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("%w: cue %d has empty text", ErrInvalidCue, len(cues)+1)
		}
		cues = append(cues, Cue{Start: start, End: end, Text: text})
	}
	if len(cues) == 0 {
		return nil, ErrEmpty
	}
	return cues, nil
}

func isVTTHeaderLine(line string) bool {
	if line == "WEBVTT" {
		return true
	}
	return strings.HasPrefix(line, "WEBVTT ") || strings.HasPrefix(line, "WEBVTT\t")
}

func isVTTIgnoredBlock(head string) bool {
	for _, kw := range []string{"NOTE", "STYLE", "REGION"} {
		if head == kw || strings.HasPrefix(head, kw+" ") || strings.HasPrefix(head, kw+"\t") {
			return true
		}
	}
	return false
}

func parseSRTTiming(line string) (timeline.Us, timeline.Us, error) {
	left, right, ok := strings.Cut(line, "-->")
	if !ok || strings.Contains(right, "-->") {
		return 0, 0, fmt.Errorf("%w: expected start --> end", ErrInvalidTimestamp)
	}
	start, err := parseSRTTime(strings.TrimSpace(left))
	if err != nil {
		return 0, 0, err
	}
	fields := strings.Fields(right)
	if len(fields) == 0 {
		return 0, 0, fmt.Errorf("%w: missing end timestamp", ErrInvalidTimestamp)
	}
	end, err := parseSRTTime(fields[0])
	if err != nil {
		return 0, 0, err
	}
	for _, extra := range fields[1:] {
		if !isSRTCoord(extra) {
			return 0, 0, fmt.Errorf("%w: unexpected token %q", ErrInvalidTimestamp, extra)
		}
	}
	if end <= start {
		return 0, 0, fmt.Errorf("%w: %s --> %s", ErrInvalidRange, start, end)
	}
	return start, end, nil
}

// isSRTCoord accepts optional SubRip positioning coordinates like X1:100.
func isSRTCoord(tok string) bool {
	if len(tok) < 4 || tok[2] != ':' {
		return false
	}
	prefix := strings.ToUpper(tok[:2])
	return (prefix == "X1" || prefix == "X2" || prefix == "Y1" || prefix == "Y2") && isDigits(tok[3:])
}

func parseVTTTiming(line string) (timeline.Us, timeline.Us, error) {
	left, right, ok := strings.Cut(line, "-->")
	if !ok || strings.Contains(right, "-->") {
		return 0, 0, fmt.Errorf("%w: expected start --> end", ErrInvalidTimestamp)
	}
	start, err := parseVTTTime(strings.TrimSpace(left))
	if err != nil {
		return 0, 0, err
	}
	fields := strings.Fields(right)
	if len(fields) == 0 {
		return 0, 0, fmt.Errorf("%w: missing end timestamp", ErrInvalidTimestamp)
	}
	end, err := parseVTTTime(fields[0])
	if err != nil {
		return 0, 0, err
	}
	for _, setting := range fields[1:] {
		k, v, ok := strings.Cut(setting, ":")
		if !ok || k == "" || v == "" {
			return 0, 0, fmt.Errorf("%w: invalid cue setting %q", ErrInvalidTimestamp, setting)
		}
	}
	if end <= start {
		return 0, 0, fmt.Errorf("%w: %s --> %s", ErrInvalidRange, start, end)
	}
	return start, end, nil
}

// parseSRTTime parses HH:MM:SS,mmm (also tolerating '.' as decimal separator).
func parseSRTTime(s string) (timeline.Us, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, s)
	}
	return parseHMS(parts[0], parts[1], parts[2], true, s)
}

// parseVTTTime parses HH:MM:SS.mmm or short MM:SS.mmm.
func parseVTTTime(s string) (timeline.Us, error) {
	parts := strings.Split(s, ":")
	switch len(parts) {
	case 2:
		return parseHMS("00", parts[0], parts[1], false, s)
	case 3:
		return parseHMS(parts[0], parts[1], parts[2], false, s)
	default:
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, s)
	}
}

func parseHMS(hh, mm, ssmm string, allowComma bool, raw string) (timeline.Us, error) {
	if len(hh) < 2 || len(hh) > 6 || !isDigits(hh) || len(mm) != 2 || !isDigits(mm) {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}
	var secStr, msStr string
	var ok bool
	if allowComma {
		if secStr, msStr, ok = strings.Cut(ssmm, ","); !ok {
			secStr, msStr, ok = strings.Cut(ssmm, ".")
		}
	} else {
		secStr, msStr, ok = strings.Cut(ssmm, ".")
	}
	if !ok || len(secStr) != 2 || !isDigits(secStr) || len(msStr) != 3 || !isDigits(msStr) {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}
	h, err1 := strconv.ParseInt(hh, 10, 64)
	m, err2 := strconv.ParseInt(mm, 10, 64)
	sec, err3 := strconv.ParseInt(secStr, 10, 64)
	ms, err4 := strconv.ParseInt(msStr, 10, 64)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || m >= 60 || sec >= 60 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, raw)
	}
	totalMs := ((h*60+m)*60+sec)*1000 + ms
	us := timeline.Us(totalMs) * timeline.Millisecond
	if totalMs < 0 || us < 0 || us > timeline.MaxTime {
		return 0, fmt.Errorf("%w: %q out of range", ErrInvalidTimestamp, raw)
	}
	return us, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

var (
	vttUnesc   = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&nbsp;", "\u00a0", "&lrm;", "\u200e", "&rlm;", "\u200f")
	vttEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
)

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	n := maxBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func isASCIISpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

func isBRTag(cand []byte) bool {
	if len(cand) < 4 || cand[0] != '<' || cand[len(cand)-1] != '>' {
		return false
	}
	b := cand[1 : len(cand)-1]
	if (b[0] != 'b' && b[0] != 'B') || (b[1] != 'r' && b[1] != 'R') {
		return false
	}
	i := 2
	for i < len(b) && isASCIISpace(b[i]) {
		i++
	}
	if i < len(b) && b[i] == '/' {
		i++
	}
	return i == len(b)
}

func matchTagName(b []byte, allowDot bool, names ...string) bool {
	if len(b) > 0 && b[0] == '/' {
		b = b[1:]
	}
	if len(b) == 0 {
		return false
	}
	// Read ASCII letters of the tag name (at most 4 bytes for all known tags).
	end := 0
	for end < len(b) && end < 5 && ((b[end] >= 'a' && b[end] <= 'z') || (b[end] >= 'A' && b[end] <= 'Z')) {
		end++
	}
	if end == 0 || end == 5 {
		return false
	}
	if end < len(b) && !isASCIISpace(b[end]) && (!allowDot || b[end] != '.') {
		return false
	}
	var low [4]byte
	for i := range end {
		c := b[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		low[i] = c
	}
	name := string(low[:end])
	return slices.Contains(names, name)
}

func isSRTTag(cand []byte) bool {
	if len(cand) < 3 || cand[0] != '<' || cand[len(cand)-1] != '>' {
		return false
	}
	return matchTagName(cand[1:len(cand)-1], false, "i", "b", "u", "s", "font")
}

func isVTTTimestampTag(b []byte) bool {
	// \d{2,}:\d{2}(?::\d{2})?\.\d{3}
	dot := bytes.IndexByte(b, '.')
	if dot < 5 || len(b)-dot-1 != 3 || !isDigits(string(b[dot+1:])) {
		return false
	}
	parts := strings.Split(string(b[:dot]), ":")
	switch len(parts) {
	case 2:
		return len(parts[0]) >= 2 && isDigits(parts[0]) && len(parts[1]) == 2 && isDigits(parts[1])
	case 3:
		return len(parts[0]) >= 2 && isDigits(parts[0]) && len(parts[1]) == 2 && isDigits(parts[1]) && len(parts[2]) == 2 && isDigits(parts[2])
	default:
		return false
	}
}

func isVTTTag(cand []byte) bool {
	if len(cand) < 3 || cand[0] != '<' || cand[len(cand)-1] != '>' {
		return false
	}
	b := cand[1 : len(cand)-1]
	return matchTagName(b, true, "i", "b", "u", "s", "c", "v", "lang", "ruby", "rt") || isVTTTimestampTag(b)
}

// stripTags removes subtitle markup tags in a single O(n) linear pass using a
// stack of '<' offsets and replaces <br> tags with newlines. Nested/crafted
// tags such as "<b<b...>>>" are stripped completely in linear time (each input
// byte is matched at most once), avoiding cubic regex re-scanning while
// keeping Parse(Format(...)) idempotent.
func stripTags(text string, match func([]byte) bool) string {
	if len(text) > maxRawCueBytes {
		text = truncateUTF8(text, maxRawCueBytes)
	}
	if !strings.Contains(text, "<") {
		return text
	}
	out := make([]byte, 0, len(text))
	var opens []int
	for i := range len(text) {
		ch := text[i]
		out = append(out, ch)
		switch ch {
		case '<':
			opens = append(opens, len(out)-1)
		case '>':
			if len(opens) == 0 {
				continue
			}
			start := opens[len(opens)-1]
			opens = opens[:len(opens)-1]
			cand := out[start:]
			switch {
			case isBRTag(cand):
				out = append(out[:start], '\n')
			case match(cand):
				out = out[:start]
			default:
				// Not a subtitle tag: tags cannot span '>', so no earlier '<'
				// can match across this '>', keeping total match work O(n).
				opens = opens[:0]
			}
		}
	}
	return string(out)
}

func cleanSRTText(text string) string {
	return truncateUTF8(sanitizeCueText(stripTags(text, isSRTTag)), timeline.MaxText)
}

func cleanVTTText(text string) string {
	return truncateUTF8(sanitizeCueText(vttUnesc.Replace(stripTags(text, isVTTTag))), timeline.MaxText)
}

// sanitizeCueText removes blank lines inside a cue so serialized SRT and VTT
// blocks never split prematurely on re-parse.
func sanitizeCueText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	raw := strings.Split(text, "\n")
	kept := make([]string, 0, len(raw))
	for _, line := range raw {
		if strings.TrimSpace(line) == "" {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func usToMs(u timeline.Us) int64 {
	if u <= 0 {
		return 0
	}
	return (int64(u) + int64(timeline.Millisecond)/2) / int64(timeline.Millisecond)
}

func formatTime(ms int64, sep byte) string {
	if ms < 0 {
		ms = 0
	}
	totalSec := ms / 1000
	remMs := ms % 1000
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	return fmt.Sprintf("%02d:%02d:%02d%c%03d", h, m, s, sep, remMs)
}

// FormatSRT formats cues as a SubRip (.srt) document.
func FormatSRT(cues []Cue) string {
	var b strings.Builder
	seq := 0
	for _, cue := range cues {
		text := sanitizeCueText(cue.Text)
		if text == "" {
			continue
		}
		startMs := usToMs(cue.Start)
		endMs := max(usToMs(cue.End), startMs+1)
		if seq > 0 {
			b.WriteByte('\n')
		}
		seq++
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n", seq, formatTime(startMs, ','), formatTime(endMs, ','), text)
	}
	return b.String()
}

// FormatVTT formats cues as a WebVTT (.vtt) document.
func FormatVTT(cues []Cue) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	for _, cue := range cues {
		text := sanitizeCueText(cue.Text)
		if text == "" {
			continue
		}
		startMs := usToMs(cue.Start)
		endMs := max(usToMs(cue.End), startMs+1)
		fmt.Fprintf(&b, "\n%s --> %s\n%s\n", formatTime(startMs, '.'), formatTime(endMs, '.'), vttEscaper.Replace(text))
	}
	return b.String()
}
