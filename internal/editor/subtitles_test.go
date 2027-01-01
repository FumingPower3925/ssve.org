package editor

import (
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/export"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/subtitles"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

func TestSubtitlesImportEditExportAndBurnIn(t *testing.T) {
	c, h, _ := loaded(t)

	// Exporting with no captions says so and saves nothing.
	c.ExportSubtitles(subtitles.SRT)
	if c.Status() != "There are no captions to export." || h.savedName != "" {
		t.Fatalf("empty export: status=%q saved=%q", c.Status(), h.savedName)
	}

	// OpenSubtitles asks the host via PickSubtitles.
	if err := c.Command(CmdImportSubtitles); err != nil {
		t.Fatal(err)
	}
	if h.subtitlePicks != 1 {
		t.Fatalf("subtitlePicks = %d", h.subtitlePicks)
	}

	// Import SRT: places timed captions styled with Caption preset in one atomic Undo step.
	srt := []byte("1\n00:00:01,000 --> 00:00:03,000\nHello world\n\n2\n00:00:04,500 --> 00:00:06,500\nCatalà col·legi\n日本語\n")
	if err := c.ImportSubtitles("demo.srt", srt); err != nil {
		t.Fatalf("ImportSubtitles SRT: %v", err)
	}
	if c.Status() != "Imported 2 caption(s)." {
		t.Fatalf("status = %q", c.Status())
	}
	tc := clips(c, "text-1")
	if len(tc) != 2 {
		t.Fatalf("expected 2 text clips, got %d", len(tc))
	}
	if tc[0].Start != 1*sec || tc[0].Duration != 2*sec || tc[0].Overlay.Text != "Hello world" || !tc[0].Overlay.Subtitle || tc[0].Overlay.Style != timeline.StyleCaption || !tc[0].Overlay.Backdrop {
		t.Fatalf("cue 0 = %+v, overlay = %+v", tc[0], tc[0].Overlay)
	}
	if tc[1].Start != 4500*ms || tc[1].Duration != 2*sec || tc[1].Overlay.Text != "Català col·legi\n日本語" || !tc[1].Overlay.Subtitle {
		t.Fatalf("cue 1 = %+v, overlay = %+v", tc[1], tc[1].Overlay)
	}
	if c.Selected() != tc[0].ID {
		t.Fatalf("selected = %q, want %q", c.Selected(), tc[0].ID)
	}

	// Single atomic Undo removes all imported captions at once; Redo brings them back.
	c.Undo()
	if got := len(clips(c, "text-1")); got != 0 {
		t.Fatalf("after undo: %d text clips", got)
	}
	c.Redo()
	if got := len(clips(c, "text-1")); got != 2 {
		t.Fatalf("after redo: %d text clips", got)
	}

	// Edit the first caption text and import a VTT cue as well.
	c.Select(tc[0].ID)
	c.SetText("Edited caption")
	c.EndEdit()
	vtt := []byte("WEBVTT\n\n00:07.000 --> 00:09.000\nThird cue\n")
	if err := c.ImportSubtitles("extra.vtt", vtt); err != nil {
		t.Fatalf("ImportSubtitles VTT: %v", err)
	}
	if got := c.CaptionCount(); got != 3 {
		t.Fatalf("CaptionCount = %d, want 3", got)
	}

	// Add a non-caption Title overlay so we verify Burn-in OFF hides captions while keeping titles.
	c.Seek(2 * sec)
	c.AddText("Main Title", 0, 0)
	c.ApplyTextPreset(0) // StyleTitle

	// Burn-in ON (default): both caption and title appear at t=2s.
	sOn, err := c.ExportBeginWithOptions(export.Options{HideCaptions: false})
	if err != nil {
		t.Fatal(err)
	}
	fOn := sOn.Compose(2 * sec)
	c.ExportEnd(sOn.ID())
	if len(fOn.Texts) != 2 {
		t.Fatalf("burn-in ON texts = %d, want 2: %+v", len(fOn.Texts), fOn.Texts)
	}

	// Burn-in OFF: caption is hidden at t=2s, non-caption title stays.
	sOff, err := c.ExportBeginWithOptions(export.Options{HideCaptions: true})
	if err != nil {
		t.Fatal(err)
	}
	fOff := sOff.Compose(2 * sec)
	fOff2 := sOff.Compose(5 * sec) // only caption active here
	c.ExportEnd(sOff.ID())
	if len(fOff.Texts) != 1 || fOff.Texts[0].Text != "Main Title" {
		t.Fatalf("burn-in OFF at 2s = %+v", fOff.Texts)
	}
	if len(fOff2.Texts) != 0 {
		t.Fatalf("burn-in OFF at 5s = %+v, want empty", fOff2.Texts)
	}

	// Export SRT and VTT via commands: only the 3 captions are exported in chronological order.
	if err := c.Command(CmdExportSRT); err != nil {
		t.Fatal(err)
	}
	if h.savedName != "captions.srt" || c.Status() != "Exported 3 caption(s) as captions.srt." {
		t.Fatalf("export srt: name=%q status=%q", h.savedName, c.Status())
	}
	parsedSRT, err := subtitles.ParseSRT(h.saved)
	if err != nil || len(parsedSRT) != 3 || parsedSRT[0].Text != "Edited caption" || parsedSRT[1].Text != "Català col·legi\n日本語" || parsedSRT[2].Text != "Third cue" {
		t.Fatalf("exported SRT parse: err=%v cues=%+v\n%s", err, parsedSRT, h.saved)
	}

	if err := c.Command(CmdExportVTT); err != nil {
		t.Fatal(err)
	}
	if h.savedName != "captions.vtt" || c.Status() != "Exported 3 caption(s) as captions.vtt." {
		t.Fatalf("export vtt: name=%q status=%q", h.savedName, c.Status())
	}
	parsedVTT, err := subtitles.ParseVTT(h.saved)
	if err != nil || len(parsedVTT) != 3 || parsedVTT[0].Text != "Edited caption" || parsedVTT[2].Start != 7*sec || parsedVTT[2].End != 9*sec {
		t.Fatalf("exported VTT parse: err=%v cues=%+v\n%s", err, parsedVTT, h.saved)
	}
}

func TestSubtitlesMalformedImportDoesNotCorrupt(t *testing.T) {
	c, _, _ := loaded(t)
	c.SetLanguage(i18n.ES, false)
	before := c.Project()

	for name, tc := range map[string]struct {
		file string
		data []byte
	}{
		"empty":         {"empty.srt", []byte("   \n")},
		"missing vtt":   {"bad.vtt", []byte("00:01.000 --> 00:02.000\nHi\n")},
		"bad timestamp": {"bad.srt", []byte("1\nnot-a-time --> 00:00:02,000\nHi\n")},
		"inverted":      {"inv.srt", []byte("1\n00:00:05,000 --> 00:00:02,000\nHi\n")},
		"bad utf8":      {"bin.srt", []byte{0xff, 0xfe}},
		"no text":       {"notext.srt", []byte("1\n00:00:01,000 --> 00:00:02,000\n")},
	} {
		if err := c.ImportSubtitles(tc.file, tc.data); err == nil {
			t.Errorf("%s: malformed subtitle was accepted", name)
		}
		if c.Status() == "" || strings.HasPrefix(c.Status(), "Imported") {
			t.Errorf("%s: unexpected status %q", name, c.Status())
		}
		if c.Project().ClipCount() != before.ClipCount() {
			t.Errorf("%s: project was modified", name)
		}
	}
}
