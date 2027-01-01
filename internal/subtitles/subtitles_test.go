package subtitles

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

const (
	ms  = timeline.Millisecond
	sec = timeline.Second
)

func TestParseSRT(t *testing.T) {
	// BOM, CRLF, optional sequence numbers, comma and dot decimals, multi-line CJK/Catalan, basic HTML tags, SRT coords.
	raw := "\xef\xbb\xbf1\r\n00:00:01,250 --> 00:00:03,500\r\n<i>Hello</i> world\r\nSecond line\r\n\r\n" +
		"00:00:04.000 --> 00:00:06.125 X1:10 X2:200 Y1:30 Y2:80\r\n<font color=\"#fff\">Català col·legi</font>\r\n日本語 · 한국어 · 中文\r\n\r\n" +
		"3\n01:02:03,004 --> 01:02:05,006\n2 < 3 & 4 > 1\n"

	cues, err := ParseSRT([]byte(raw))
	if err != nil {
		t.Fatalf("ParseSRT: %v", err)
	}
	want := []Cue{
		{Start: 1250 * ms, End: 3500 * ms, Text: "Hello world\nSecond line"},
		{Start: 4000 * ms, End: 6125 * ms, Text: "Català col·legi\n日本語 · 한국어 · 中文"},
		{Start: (3723)*sec + 4*ms, End: (3725)*sec + 6*ms, Text: "2 < 3 & 4 > 1"},
	}
	if !reflect.DeepEqual(cues, want) {
		t.Fatalf("cues =\n%+v\nwant\n%+v", cues, want)
	}
}

func TestParseVTT(t *testing.T) {
	// BOM, header title + metadata, NOTE/STYLE/REGION blocks, cue IDs, long & short timestamps, cue settings, VTT tags & entities.
	raw := "\xef\xbb\xbfWEBVTT - Sample Title\r\nKind: captions\r\nLanguage: en\r\n\r\n" +
		"NOTE This is a multi-line\r\ncomment block.\r\n\r\n" +
		"STYLE\r\n::cue { color: white; }\r\n\r\n" +
		"REGION\r\nid:bottom\r\n\r\n" +
		"intro-1\r\n00:01.250 --> 00:03.500 align:center line:85%\r\n<v Speaker>Hello &amp; welcome</v>\r\n<c.yellow>Line 2 &lt;3&gt;</c>\r\n\r\n" +
		"01:02:03.004 --> 01:02:05.006 position:50%\r\nCatalà col·legi<01:02:04.000>\n日本語 한국어 中文\r\n"

	cues, err := ParseVTT([]byte(raw))
	if err != nil {
		t.Fatalf("ParseVTT: %v", err)
	}
	want := []Cue{
		{Start: 1250 * ms, End: 3500 * ms, Text: "Hello & welcome\nLine 2 <3>"},
		{Start: 3723*sec + 4*ms, End: 3725*sec + 6*ms, Text: "Català col·legi\n日本語 한국어 中文"},
	}
	if !reflect.DeepEqual(cues, want) {
		t.Fatalf("cues =\n%+v\nwant\n%+v", cues, want)
	}
}

func TestRoundTrip(t *testing.T) {
	cues := []Cue{
		{Start: 0, End: 1500 * ms, Text: "Opening line"},
		{Start: 2250 * ms, End: 5750 * ms, Text: "First line\nSecond line\nThird line"},
		{Start: 10*sec + 5*ms, End: 12*sec + 999*ms, Text: "Català l·l · 简体中文 · 繁體中文 · 日本語 · 한국어"},
		{Start: 3661*sec + 123*ms, End: 3665*sec + 456*ms, Text: "1 < 2 & 3 > 0"},
	}

	srt := FormatSRT(cues)
	gotSRT, err := ParseSRT([]byte(srt))
	if err != nil {
		t.Fatalf("ParseSRT(FormatSRT): %v\n%s", err, srt)
	}
	if !reflect.DeepEqual(gotSRT, cues) {
		t.Fatalf("SRT round-trip:\n got %+v\nwant %+v", gotSRT, cues)
	}

	vtt := FormatVTT(cues)
	if !strings.HasPrefix(vtt, "WEBVTT\n") {
		t.Fatalf("FormatVTT missing header:\n%s", vtt)
	}
	gotVTT, err := ParseVTT([]byte(vtt))
	if err != nil {
		t.Fatalf("ParseVTT(FormatVTT): %v\n%s", err, vtt)
	}
	if !reflect.DeepEqual(gotVTT, cues) {
		t.Fatalf("VTT round-trip:\n got %+v\nwant %+v", gotVTT, cues)
	}
}

func TestParseAutoDetect(t *testing.T) {
	srtData := []byte("1\n00:00:01,000 --> 00:00:02,000\nHi\n")
	vttData := []byte("WEBVTT\n\n00:01.000 --> 00:02.000\nHi\n")

	if cues, format, err := Parse(srtData, "demo.srt"); err != nil || format != SRT || len(cues) != 1 {
		t.Fatalf("Parse(.srt): %v, %s, %v", cues, format, err)
	}
	if cues, format, err := Parse(vttData, "demo.VTT"); err != nil || format != VTT || len(cues) != 1 {
		t.Fatalf("Parse(.vtt): %v, %s, %v", cues, format, err)
	}
	if cues, format, err := Parse(vttData, "captions.txt"); err != nil || format != VTT || len(cues) != 1 {
		t.Fatalf("Parse(sniff vtt): %v, %s, %v", cues, format, err)
	}
	if cues, format, err := Parse(srtData, ""); err != nil || format != SRT || len(cues) != 1 {
		t.Fatalf("Parse(sniff srt): %v, %s, %v", cues, format, err)
	}
	// Extension wins: a .vtt file without WEBVTT header fails cleanly with ErrInvalidHeader.
	if _, format, err := Parse(srtData, "wrong.vtt"); !errors.Is(err, ErrInvalidHeader) || format != VTT {
		t.Fatalf("Parse(srt as .vtt): format=%s err=%v", format, err)
	}
}

func TestParseSRTErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		data []byte
		want error
	}{
		"empty":           {[]byte(""), ErrEmpty},
		"whitespace only": {[]byte("  \r\n\n\t "), ErrEmpty},
		"invalid utf8":    {[]byte{0xff, 0xfe, 0x00}, ErrInvalidEncoding},
		"too large":       {make([]byte, MaxSize+1), ErrTooLarge},
		"no timing":       {[]byte("1\nHello world\n"), ErrInvalidTimestamp},
		"index only":      {[]byte("1\n"), ErrInvalidCue},
		"no text":         {[]byte("1\n00:00:01,000 --> 00:00:02,000\n"), ErrInvalidCue},
		"tags only text":  {[]byte("1\n00:00:01,000 --> 00:00:02,000\n<i>   </i>\n"), ErrInvalidCue},
		"bad minutes":     {[]byte("1\n00:60:00,000 --> 00:61:00,000\nHi\n"), ErrInvalidTimestamp},
		"bad seconds":     {[]byte("1\n00:00:60,000 --> 00:01:00,000\nHi\n"), ErrInvalidTimestamp},
		"short ms":        {[]byte("1\n00:00:01,12 --> 00:00:02,000\nHi\n"), ErrInvalidTimestamp},
		"short format":    {[]byte("1\n00:01,000 --> 00:02,000\nHi\n"), ErrInvalidTimestamp},
		"extra garbage":   {[]byte("1\n00:00:01,000 --> 00:00:02,000 bogus\nHi\n"), ErrInvalidTimestamp},
		"inverted range":  {[]byte("1\n00:00:03,000 --> 00:00:01,000\nHi\n"), ErrInvalidRange},
		"zero duration":   {[]byte("1\n00:00:02,000 --> 00:00:02,000\nHi\n"), ErrInvalidRange},
		"double arrow":    {[]byte("1\n00:00:01,000 --> 00:00:02,000 --> 00:00:03,000\nHi\n"), ErrInvalidTimestamp},
	} {
		if _, err := ParseSRT(tc.data); !errors.Is(err, tc.want) {
			t.Errorf("%s: got err %v, want %v", name, err, tc.want)
		}
	}
}

func TestParseVTTErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		data []byte
		want error
	}{
		"empty":              {[]byte(""), ErrInvalidHeader},
		"missing header":     {[]byte("00:00:01.000 --> 00:00:02.000\nHi\n"), ErrInvalidHeader},
		"bad header prefix":  {[]byte("WEBVTTX\n\n00:01.000 --> 00:02.000\nHi\n"), ErrInvalidHeader},
		"missing blank line": {[]byte("WEBVTT\n00:01.000 --> 00:02.000\nHi\n"), ErrInvalidHeader},
		"header only":        {[]byte("WEBVTT\n\n"), ErrEmpty},
		"only notes":         {[]byte("WEBVTT\n\nNOTE just a comment\n"), ErrEmpty},
		"invalid utf8":       {[]byte{0xff, 0xfe}, ErrInvalidEncoding},
		"too large":          {make([]byte, MaxSize+1), ErrTooLarge},
		"comma decimal":      {[]byte("WEBVTT\n\n00:00:01,000 --> 00:00:02,000\nHi\n"), ErrInvalidTimestamp},
		"bad minutes":        {[]byte("WEBVTT\n\n60:00.000 --> 61:00.000\nHi\n"), ErrInvalidTimestamp},
		"bad setting":        {[]byte("WEBVTT\n\n00:01.000 --> 00:02.000 badsetting\nHi\n"), ErrInvalidTimestamp},
		"inverted range":     {[]byte("WEBVTT\n\n00:05.000 --> 00:02.000\nHi\n"), ErrInvalidRange},
		"zero duration":      {[]byte("WEBVTT\n\n00:02.000 --> 00:02.000\nHi\n"), ErrInvalidRange},
		"no text":            {[]byte("WEBVTT\n\n00:01.000 --> 00:02.000\n"), ErrInvalidCue},
		"id without timing":  {[]byte("WEBVTT\n\njust-an-id\n"), ErrInvalidCue},
	} {
		if _, err := ParseVTT(tc.data); !errors.Is(err, tc.want) {
			t.Errorf("%s: got err %v, want %v", name, err, tc.want)
		}
	}
}

func TestFormatSanitizesEdgeCases(t *testing.T) {
	cues := []Cue{
		{Start: -500 * ms, End: 0, Text: "Clamped"},
		{Start: 1000 * ms, End: 1000 * ms, Text: "Line A\n\nLine B\r\n"},
		{Start: 2000 * ms, End: 3000 * ms, Text: "   "},
	}
	srt := FormatSRT(cues)
	gotSRT, err := ParseSRT([]byte(srt))
	if err != nil {
		t.Fatalf("ParseSRT: %v\n%s", err, srt)
	}
	if len(gotSRT) != 2 || gotSRT[0].Start != 0 || gotSRT[0].End != ms || gotSRT[1].Text != "Line A\nLine B" {
		t.Fatalf("sanitized SRT: %+v", gotSRT)
	}

	vtt := FormatVTT(cues)
	gotVTT, err := ParseVTT([]byte(vtt))
	if err != nil {
		t.Fatalf("ParseVTT: %v\n%s", err, vtt)
	}
	if len(gotVTT) != 2 || gotVTT[0].Start != 0 || gotVTT[0].End != ms || gotVTT[1].Text != "Line A\nLine B" {
		t.Fatalf("sanitized VTT: %+v", gotVTT)
	}
}

func TestTooManyCues(t *testing.T) {
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	for i := range MaxCues + 1 {
		b.WriteString("\n00:00:01.000 --> 00:00:02.000\nLine ")
		b.WriteString(strings.Repeat("x", 1+(i%3)))
		b.WriteByte('\n')
	}
	if _, err := ParseVTT([]byte(b.String())); !errors.Is(err, ErrTooMany) {
		t.Fatalf("got %v, want ErrTooMany", err)
	}
}

func TestMeta(t *testing.T) {
	if FileName(SRT) != "captions.srt" || FileName(VTT) != "captions.vtt" {
		t.Fatal("FileName")
	}
	if !strings.Contains(MIME(SRT), "subrip") || !strings.Contains(MIME(VTT), "text/vtt") {
		t.Fatal("MIME")
	}
}

func TestStripTagsLinearTime(t *testing.T) {
	// 200 KB of deeply nested <b<b...>>> and <c<c...>>> must parse in milliseconds
	// (regression test for cubic regex re-scanning DoS).
	const depth = 68000 // ~204 KB raw cue payload
	srtNested := "1\n00:00:01,000 --> 00:00:02,000\n" + strings.Repeat("<b", depth) + strings.Repeat(">", depth) + "kept\n"
	t0 := time.Now()
	cues, err := ParseSRT([]byte(srtNested))
	if elapsed := time.Since(t0); err != nil || len(cues) != 1 || cues[0].Text != "kept" || elapsed > 500*time.Millisecond {
		t.Fatalf("nested SRT (200KB): err=%v cues=%+v elapsed=%v", err, cues, elapsed)
	}

	vttNested := "WEBVTT\n\n00:01.000 --> 00:02.000\n" + strings.Repeat("<c", depth) + strings.Repeat(">", depth) + "kept\n"
	t1 := time.Now()
	cues, err = ParseVTT([]byte(vttNested))
	if elapsed := time.Since(t1); err != nil || len(cues) != 1 || cues[0].Text != "kept" || elapsed > 500*time.Millisecond {
		t.Fatalf("nested VTT (200KB): err=%v cues=%+v elapsed=%v", err, cues, elapsed)
	}

	// Oversized raw cue (> maxRawCueBytes) is safely bounded and truncated to timeline.MaxText.
	huge := "1\n00:00:01,000 --> 00:00:02,000\n" + strings.Repeat("a", maxRawCueBytes+1024) + "\n"
	cues, err = ParseSRT([]byte(huge))
	if err != nil || len(cues) != 1 || len(cues[0].Text) != timeline.MaxText {
		t.Fatalf("oversized cue: err=%v len=%d", err, len(cues[0].Text))
	}
}

func TestFormatVTTEscapesArrowInCueText(t *testing.T) {
	cues := []Cue{
		{Start: sec, End: 3 * sec, Text: "Step 1 --> Step 2\nA --> B"},
	}
	vtt := FormatVTT(cues)
	// No cue payload line may contain a literal "-->".
	for line := range strings.SplitSeq(vtt, "\n") {
		if strings.Contains(line, "-->") && !strings.HasPrefix(line, "00:00:01.000 --> 00:00:03.000") {
			t.Fatalf("FormatVTT leaked literal --> into cue payload line %q:\n%s", line, vtt)
		}
	}
	got, err := ParseVTT([]byte(vtt))
	if err != nil || !reflect.DeepEqual(got, cues) {
		t.Fatalf("FormatVTT arrow round-trip: err=%v got=%+v want=%+v\n%s", err, got, cues, vtt)
	}
}
