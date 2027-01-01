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

	// Import SRT: auto-creates the dedicated Captions track at index 0 and
	// places timed captions styled with Caption preset in one atomic Undo step.
	srt := []byte("1\n00:00:01,000 --> 00:00:03,000\nHello world\n\n2\n00:00:04,500 --> 00:00:06,500\nCatalà col·legi\n日本語\n")
	if err := c.ImportSubtitles("demo.srt", srt); err != nil {
		t.Fatalf("ImportSubtitles SRT: %v", err)
	}
	if c.Status() != "Imported 2 caption(s)." {
		t.Fatalf("status = %q", c.Status())
	}
	capTr, ok := c.Project().TrackByKind(timeline.TrackCaption)
	if !ok || c.Project().Tracks[0].ID != capTr.ID {
		t.Fatalf("expected dedicated Captions track at index 0, got %+v", c.Project().Tracks)
	}
	if got := len(clips(c, "text-1")); got != 0 {
		t.Fatalf("expected text-1 to stay clean, got %d clips", got)
	}
	tc := capTr.Clips
	if len(tc) != 2 {
		t.Fatalf("expected 2 caption clips, got %d", len(tc))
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

	// Single atomic Undo removes both the imported captions AND the auto-created Captions track; Redo brings them back.
	c.Undo()
	if _, ok := c.Project().TrackByKind(timeline.TrackCaption); ok || c.CaptionCount() != 0 {
		t.Fatalf("after undo: caption track still exists or count=%d", c.CaptionCount())
	}
	c.Redo()
	if capTr, ok = c.Project().TrackByKind(timeline.TrackCaption); !ok || len(capTr.Clips) != 2 {
		t.Fatalf("after redo: %+v", capTr.Clips)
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

	// Add a non-caption Title overlay on Text track so we verify Burn-in OFF hides ONLY Captions while keeping titles.
	c.Seek(2 * sec)
	c.AddText("Main Title", 0, 0)
	c.ApplyTextPreset(0) // StyleTitle

	// Burn-in ON (default): both Title on Text and Caption on Captions appear at t=2s, with Captions on top.
	sOn, err := c.ExportBeginWithOptions(export.Options{HideCaptions: false})
	if err != nil {
		t.Fatal(err)
	}
	fOn := sOn.Compose(2 * sec)
	c.ExportEnd(sOn.ID())
	if len(fOn.Texts) != 2 || fOn.Texts[0].Text != "Main Title" || fOn.Texts[0].Caption || fOn.Texts[1].Text != "Edited caption" || !fOn.Texts[1].Caption {
		t.Fatalf("burn-in ON texts = %+v", fOn.Texts)
	}

	// Burn-in OFF: caption is hidden at t=2s, non-caption Title stays visible.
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

	// Export SRT and VTT via commands: only the 3 captions on Captions track are exported in chronological order.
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

// TestTitlesNeverLeakIntoCaptionExport verifies that adding titles or even
// Caption-styled overlays on a Text track never leaks into .srt/.vtt export
// or gets hidden by Burn-in OFF.
func TestTitlesNeverLeakIntoCaptionExport(t *testing.T) {
	c, h, _ := loaded(t)
	c.Seek(sec)
	c.AddText("Opening Title", 0, 0)
	c.ApplyTextPreset(0) // StyleTitle
	c.Seek(3 * sec)
	c.AddText("Styled Note", 0, 0)
	c.ApplyTextPreset(2) // StyleCaption on Text track

	if c.HasCaptions() || c.CaptionCount() != 0 {
		t.Fatalf("CaptionCount = %d, want 0 when no Captions track exists", c.CaptionCount())
	}
	c.ExportSubtitles(subtitles.SRT)
	if c.Status() != "There are no captions to export." || h.savedName != "" {
		t.Fatalf("unexpected export: status=%q saved=%q", c.Status(), h.savedName)
	}
	sOff, err := c.ExportBeginWithOptions(export.Options{HideCaptions: true})
	if err != nil {
		t.Fatal(err)
	}
	f1 := sOff.Compose(2 * sec)
	f2 := sOff.Compose(4 * sec)
	c.ExportEnd(sOff.ID())
	if len(f1.Texts) != 1 || f1.Texts[0].Text != "Opening Title" || len(f2.Texts) != 1 || f2.Texts[0].Text != "Styled Note" {
		t.Fatalf("burn-in OFF should keep all Text track clips: f1=%+v f2=%+v", f1.Texts, f2.Texts)
	}
}

// TestCaptionAuthoringAndProofreadingWorkflow exercises AddCaption, AddNextCaption,
// NudgeCueStart/End, SplitCaption, SetCaptionText, SelectCue, visibility toggle,
// and full Undo/Redo.
func TestCaptionAuthoringAndProofreadingWorkflow(t *testing.T) {
	c, h, _ := loaded(t)
	c.Seek(sec)
	if err := c.Command(CmdAddCaption); err != nil {
		t.Fatal(err)
	}
	if c.Status() != "Caption added at the playhead." || c.CaptionCount() != 1 {
		t.Fatalf("AddCaption: status=%q count=%d", c.Status(), c.CaptionCount())
	}
	items := c.CaptionItems()
	id1 := items[0].ID
	if items[0].Start != sec || items[0].Duration != DefaultCaptionSpan || c.Selected() != id1 {
		t.Fatalf("cue 1 = %+v, selected=%q", items[0], c.Selected())
	}

	// Inline text edit (coalesced).
	c.SetCaptionText(id1, "Hello there general")
	c.EndEdit()
	if got := c.CaptionItems()[0].Text; got != "Hello there general" {
		t.Fatalf("edited text = %q", got)
	}

	// Timing nudges: start -0.1s, end +0.1s, both cleanly undoable.
	c.NudgeCueStart(id1, -CaptionCueNudge)
	c.NudgeCueEnd(id1, CaptionCueNudge)
	if got := c.CaptionItems()[0]; got.Start != 900*ms || got.End != 3100*ms {
		t.Fatalf("after nudges: %+v", got)
	}
	c.Undo()
	if got := c.CaptionItems()[0]; got.End != 3*sec {
		t.Fatalf("after undo end nudge: %+v", got)
	}
	c.Undo()
	if got := c.CaptionItems()[0]; got.Start != sec {
		t.Fatalf("after undo start nudge: %+v", got)
	}

	// Split caption splits both timing and words in one undoable step.
	c.SplitCaption(id1)
	if items = c.CaptionItems(); len(items) != 2 || items[0].Text != "Hello" || items[1].Text != "there general" || items[0].End != items[1].Start {
		t.Fatalf("after split: %+v", items)
	}
	id2 := items[1].ID

	// Add next caption appends right after id2 and seeks playhead there.
	c.AddNextCaption(id2)
	if items = c.CaptionItems(); len(items) != 3 || items[2].Start != items[1].End || c.Playhead() != items[2].Start {
		t.Fatalf("after AddNextCaption: %+v playhead=%v", items, c.Playhead())
	}

	// SelectCue seeks playhead to cue 1 start and selects it.
	c.SelectCue(id1)
	if c.Selected() != id1 || c.Playhead() != items[0].Start {
		t.Fatalf("SelectCue: sel=%q head=%v", c.Selected(), c.Playhead())
	}

	// Hiding the Captions track hides captions from preview while keeping SRT export intact.
	capTr, _ := c.Project().TrackByKind(timeline.TrackCaption)
	c.SetMute(capTr.ID, true)
	if len(h.last().Frame.Texts) != 0 {
		t.Fatalf("hidden Captions track still rendered: %+v", h.last().Frame.Texts)
	}
	if c.CaptionCount() != 3 {
		t.Fatalf("hidden Captions track lost SRT cues: %d", c.CaptionCount())
	}
	c.SetMute(capTr.ID, false)
	if len(h.last().Frame.Texts) != 1 || h.last().Frame.Texts[0].Text != "Hello" {
		t.Fatalf("visible Captions track did not render: %+v", h.last().Frame.Texts)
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
