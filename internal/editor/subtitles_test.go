package editor

import (
	"errors"
	"slices"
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

// TestTitlesNeverLeakIntoCaptionExport verifies that a title or a lower third
// on a Text track never leaks into .srt/.vtt export or gets hidden by Burn-in
// OFF, with or without a Captions track.
func TestTitlesNeverLeakIntoCaptionExport(t *testing.T) {
	c, h, _ := loaded(t)
	c.Seek(sec)
	c.AddText("Opening Title", 0, 0)
	c.ApplyTextPreset(0) // StyleTitle
	c.Seek(3 * sec)
	c.AddText("Lower Third Note", 0, 0)
	c.ApplyTextPreset(1) // StyleLowerThird

	if c.HasCaptions() || c.CaptionCount() != 0 {
		t.Fatalf("CaptionCount = %d, want 0 when there is no caption", c.CaptionCount())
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
	if len(f1.Texts) != 1 || f1.Texts[0].Text != "Opening Title" || len(f2.Texts) != 1 || f2.Texts[0].Text != "Lower Third Note" {
		t.Fatalf("burn-in OFF should keep all Text track clips: f1=%+v f2=%+v", f1.Texts, f2.Texts)
	}
}

// legacyCaptions is a project of format 2, saved before Captions had a track
// of their own: a title and a caption (the Caption look, on the Text track).
const legacyCaptions = `{"version":2,"name":"LegacyV2","width":1280,"height":720,"fpsNum":30,"fpsDen":1,"nextId":9,"assets":[],"tracks":[
	{"id":"text-1","name":"Text","kind":"text","volume":1,"muted":false,"clips":[
		{"id":"t1","start":0,"in":0,"duration":2000000,"overlay":{"text":"Opening Title","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.5,"size":0.1,"color":"#ffffff","style":"title"}},
		{"id":"t2","start":2500000,"in":0,"duration":2000000,"overlay":{"text":"Old caption","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.93,"size":0.05,"color":"#ffffff","backdrop":true,"valign":"bottom","style":"caption"}}
	]},
	{"id":"video-1","name":"Video","kind":"video","volume":1,"muted":false,"clips":[]}
]}`

// TestLegacyCaptionsOnTheTextTrackAreStillCaptions verifies that a project
// saved before the Captions track keeps its captions: only the clip with the
// Caption look is exported as a subtitle and hidden by Burn-in OFF, never the
// title beside it, and a caption of the Captions track joins them.
func TestLegacyCaptionsOnTheTextTrackAreStillCaptions(t *testing.T) {
	c, h, _ := fresh(t)
	if err := c.LoadProject([]byte(legacyCaptions)); err != nil {
		t.Fatal(err)
	}
	if n := c.CaptionCount(); n != 1 {
		t.Fatalf("CaptionCount = %d, want the one caption", n)
	}
	items := c.CaptionItems()
	if len(items) != 1 || items[0].ID != "t2" || items[0].Text != "Old caption" || items[0].Start != 2500000 {
		t.Fatalf("CaptionItems = %+v", items)
	}
	for format, name := range map[subtitles.Format]string{subtitles.SRT: "captions.srt", subtitles.VTT: "captions.vtt"} {
		h.savedName, h.saved = "", nil
		c.ExportSubtitles(format)
		if h.savedName != name || strings.Contains(string(h.saved), "Opening Title") || !strings.Contains(string(h.saved), "Old caption") {
			t.Fatalf("%s: saved %q:\n%s", name, h.savedName, h.saved)
		}
	}
	// Burn-in OFF hides the caption alone.
	off, err := c.ExportBeginWithOptions(export.Options{HideCaptions: true})
	if err != nil {
		t.Fatal(err)
	}
	title, caption := off.Compose(sec), off.Compose(3*sec)
	c.ExportEnd(off.ID())
	if len(title.Texts) != 1 || title.Texts[0].Text != "Opening Title" || len(caption.Texts) != 0 {
		t.Fatalf("burn-in OFF: title=%+v caption=%+v", title.Texts, caption.Texts)
	}
	// Burn-in ON shows both.
	on, err := c.ExportBeginWithOptions(export.Options{})
	if err != nil {
		t.Fatal(err)
	}
	title, caption = on.Compose(sec), on.Compose(3*sec)
	c.ExportEnd(on.ID())
	if len(title.Texts) != 1 || len(caption.Texts) != 1 || caption.Texts[0].Text != "Old caption" {
		t.Fatalf("burn-in ON: title=%+v caption=%+v", title.Texts, caption.Texts)
	}
	// A cue of the Captions track is a caption too, in time order.
	c.Seek(5 * sec)
	c.AddCaption()
	items = c.CaptionItems()
	if len(items) != 2 || items[0].ID != "t2" || items[1].Start < items[0].End || items[1].TrackID == "text-1" {
		t.Fatalf("CaptionItems after adding a cue = %+v", items)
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

// jfkWords is the speech of a short clip as a recognizer reports it.
const jfkWords = `[{"text":"And","start":0.44,"end":0.48},{"text":"so","start":0.76,"end":0.80},{"text":"my","start":1.08,"end":1.12},{"text":"fellow","start":1.28,"end":1.44},{"text":"Americans.","start":1.64,"end":2.20},{"text":"Ask","start":3.56,"end":3.80},{"text":"not","start":4.16,"end":4.20}]`

func TestAutoCaptionAsksTheHostAndImportWordsIsOneUndoStep(t *testing.T) {
	c, h, _ := loaded(t)
	c.SetLanguage(i18n.ES, false)
	if err := c.Command(CmdAutoCaption); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.transcribes, []string{"es"}) {
		t.Fatalf("the host was asked to caption in %v, want es", h.transcribes)
	}
	before := len(clips(c, "t1"))
	if err := c.ImportWords([]byte(jfkWords), "en"); err != nil {
		t.Fatal(err)
	}
	cues := c.CaptionCues()
	if len(cues) != 2 || cues[0].Text != "And so my fellow Americans." || cues[0].Start != 440*timeline.Millisecond || cues[1].Text != "Ask not" {
		t.Fatalf("captions: %+v", cues)
	}
	if n := len(clips(c, "t1")); n != before {
		t.Errorf("the text track has %d clips, not %d: captions belong on the Captions track", n, before)
	}
	items := c.CaptionItems()
	if len(items) != 2 || c.Selected() != items[0].ID {
		t.Errorf("the first caption is not selected: %+v", c.Selected())
	}
	// One undo takes away all the captions, and the track they made.
	c.Undo()
	if c.CaptionCount() != 0 {
		t.Fatalf("%d captions are left after one undo", c.CaptionCount())
	}
	c.Redo()
	if c.CaptionCount() != 2 {
		t.Fatalf("%d captions after redo", c.CaptionCount())
	}
}

func TestAutoCaptionRefusals(t *testing.T) {
	c, h, _ := fresh(t)
	c.AutoCaption()
	if len(h.transcribes) != 0 || c.Status() != "Add a clip with speech first: there is nothing to caption yet." {
		t.Errorf("an empty film was offered to the host: %v, %q", h.transcribes, c.Status())
	}
	c, h, _ = loaded(t)
	h.fail = errors.New("captioning speech needs the browser build of SSVE (it recognizes the speech on the device, in the page)")
	c.AutoCaption()
	if len(h.transcribes) != 1 || !strings.HasPrefix(c.Status(), "Captioning speech needs the browser build") {
		t.Errorf("a host that cannot: %q", c.Status())
	}
	// No words, or words of no use, change nothing.
	for _, bad := range []string{``, `[]`, `{}`, `[{"text":"hi","start":-1,"end":0}]`, `[{"text":"  ","start":0,"end":1}]`} {
		if err := c.ImportWords([]byte(bad), "en"); err == nil || c.Status() != "No speech was found to caption." {
			t.Errorf("ImportWords(%q) = %v, %q", bad, err, c.Status())
		}
	}
	if c.CaptionCount() != 0 || c.Project().Tracks == nil {
		t.Errorf("captions from nothing")
	}
	if _, ok := c.Project().TrackByKind(timeline.TrackCaption); ok {
		t.Error("a Captions track was made for no captions")
	}
}
