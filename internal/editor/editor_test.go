package editor

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

const (
	sec = timeline.Second
	ms  = timeline.Millisecond
)

// fakeHost records what the editor asks of its host.
type fakeHost struct {
	pictures      []Picture
	bound         map[string]string
	statuses      []string
	resets        int
	mediaPicks    int
	subtitlePicks int
	projectPicks  int
	exports       int
	snapshots     int
	savedName     string
	saved         []byte
	rect          [4]float32
	toolbars      []Toolbar
	helps         int
	changed       int
	voice         []bool // what the editor asked of the microphone: on or off
	peaks         []string
	transcribes   []string // the languages the editor offered to caption the speech in
	hasHelp       bool     // whether the host has a list of the shortcuts
	fail          error    // returned by the methods that can fail
}

func newFake() *fakeHost { return &fakeHost{bound: map[string]string{}} }

func (f *fakeHost) Present(p Picture)               { f.pictures = append(f.pictures, p) }
func (f *fakeHost) PlacePreview(x, y, w, h float32) { f.rect = [4]float32{x, y, w, h} }
func (f *fakeHost) Bind(id, key string)             { f.bound[id] = key }
func (f *fakeHost) Reset()                          { f.resets++; clear(f.bound) }
func (f *fakeHost) PickMedia() error                { f.mediaPicks++; return f.fail }
func (f *fakeHost) PickSubtitles() error            { f.subtitlePicks++; return f.fail }
func (f *fakeHost) PickProject() error              { f.projectPicks++; return f.fail }
func (f *fakeHost) Export() error                   { f.exports++; return f.fail }
func (f *fakeHost) Snapshot() error                 { f.snapshots++; return f.fail }
func (f *fakeHost) Status(msg string)               { f.statuses = append(f.statuses, msg) }
func (f *fakeHost) Toolbar(t Toolbar)               { f.toolbars = append(f.toolbars, t) }
func (f *fakeHost) Help() bool                      { f.helps++; return f.hasHelp }
func (f *fakeHost) ProjectChanged()                 { f.changed++ }
func (f *fakeHost) RecordVoice(on bool) error       { f.voice = append(f.voice, on); return f.fail }
func (f *fakeHost) Transcribe(lang string) error {
	f.transcribes = append(f.transcribes, lang)
	return f.fail
}
func (f *fakeHost) MeasurePeak(clip, asset string, _, _ timeline.Us) error {
	f.peaks = append(f.peaks, clip+"/"+asset)
	return f.fail
}
func (f *fakeHost) SaveFile(name, _ string, data []byte) error {
	if f.fail != nil {
		return f.fail
	}
	f.savedName, f.saved = name, data
	return nil
}

func (f *fakeHost) last() Picture { return f.pictures[len(f.pictures)-1] }

// manual is a Clock that ticks when the test says so.
type manual struct {
	tick          func(timeline.Us)
	starts, stops int
}

func (m *manual) Start(tick func(timeline.Us)) func() {
	m.tick = tick
	m.starts++
	return func() { m.stops++ }
}

func fresh(t *testing.T) (*Controller, *fakeHost, *manual) {
	t.Helper()
	h, k := newFake(), &manual{}
	c := NewController(h, k, timeline.New("Untitled"))
	t.Cleanup(c.Pause)
	return c, h, k
}

var (
	clipMP4 = Media{Key: "k1", Name: "clip.mp4", Kind: timeline.AssetVideo, Duration: 10 * sec, Width: 640, Height: 360, Size: 1000, Hash: "s1:aa"}
	talkMP3 = Media{Key: "k2", Name: "talk.mp3", Kind: timeline.AssetAudio, Duration: 20 * sec, Size: 2000, Hash: "s1:bb"}
	picPNG  = Media{Key: "k3", Name: "pic.png", Kind: timeline.AssetImage, Width: 800, Height: 600, Size: 3000, Hash: "s1:cc"}
)

// loaded is an editor with a 10 s video (clip c2) followed by an image
// (c6, 5 s) on the video track and a 20 s sound (c4) on the audio track.
func loaded(t *testing.T) (*Controller, *fakeHost, *manual) {
	t.Helper()
	c, h, k := fresh(t)
	got := c.ImportAssets([]Media{clipMP4, talkMP3, picPNG})
	want := []Imported{{Key: "k1", ID: "a1"}, {Key: "k2", ID: "a3"}, {Key: "k3", ID: "a5"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("import: %+v", got)
	}
	return c, h, k
}

func clips(c *Controller, track string) []timeline.Clip {
	tr, _ := c.Project().Track(track)
	return tr.Clips
}

// laneMid is the middle of lane i.
func laneMid(i int) float32 { return LaneY(i) + LaneH/2 }

func TestNewControllerNeedsAHost(t *testing.T) {
	for name, build := range map[string]func(){
		"no host":  func() { NewController(nil, &manual{}, timeline.New("x")) },
		"no clock": func() { NewController(newFake(), nil, timeline.New("x")) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			build()
		}()
	}
}

func TestImportPlacesClipsBindsFilesAndIsOneStep(t *testing.T) {
	c, h, _ := loaded(t)
	p := c.Project()
	if len(p.Assets) != 3 || !reflect.DeepEqual(h.bound, map[string]string{"a1": "k1", "a3": "k2", "a5": "k3"}) {
		t.Fatalf("assets %+v bound %v", p.Assets, h.bound)
	}
	if a := p.Assets[0]; a.Size != 1000 || a.Hash != "s1:aa" || a.Width != 640 {
		t.Fatalf("%+v", a)
	}
	v, a := clips(c, "video-1"), clips(c, "audio-1")
	if len(v) != 2 || v[0].Start != 0 || v[1].Start != 10*sec || v[1].Duration != timeline.DefaultImageDuration || len(a) != 1 {
		t.Fatalf("video %+v audio %+v", v, a)
	}
	if c.Selected() != "c6" || c.Status() != "Added 3 file(s)." || len(c.Missing()) != 0 || !c.Bound("a1") {
		t.Fatalf("selected %q, status %q", c.Selected(), c.Status())
	}
	if len(h.pictures) == 0 || h.last().Width != 1280 || len(h.last().Frame.Videos) != 1 {
		t.Fatalf("preview: %+v", h.pictures)
	}
	// the whole batch is one step: one undo takes all of it back
	c.Undo()
	if q := c.Project(); len(q.Assets) != 0 || q.ClipCount() != 0 || c.CanUndo() || c.Selected() != "" {
		t.Fatalf("after one undo: %+v", q)
	}
	c.Redo()
	if c.Project().ClipCount() != 3 {
		t.Fatal("redo")
	}
}

func TestImportReportsWhatCouldNotBeUsed(t *testing.T) {
	c, h, _ := fresh(t)
	got := c.ImportAssets([]Media{
		{Key: "k1", Name: "blip.wav", Kind: timeline.AssetAudio, Duration: 50 * ms},
		{Key: "k2", Name: "what.bin", Kind: "nonsense", Duration: sec},
	})
	want := []Imported{{Key: "k1", Error: "too short, too long or too large"}, {Key: "k2", Error: "not media this editor can use"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if c.Status() != "No file was added. 2 could not be used (blip.wav: too short, too long or too large)." {
		t.Fatal(c.Status())
	}
	if c.CanUndo() || c.Dirty() || len(h.bound) != 0 {
		t.Fatal("a failed import changed the project")
	}
	// one good file among bad ones is taken
	got = c.ImportAssets([]Media{{Key: "k3", Name: "", Kind: timeline.AssetImage}, picPNG})
	if got[0].Error == "" || got[1].ID != "a1" || c.Status() != "Added 1 file(s). 1 could not be used (: not media this editor can use)." {
		t.Fatalf("%+v %q", got, c.Status())
	}
	if out := c.ImportAssets(nil); len(out) != 0 || !strings.HasPrefix(c.Status(), "Added 1") {
		t.Fatal("an empty batch says nothing")
	}
}

func TestSplitDeleteUndoRedo(t *testing.T) {
	c, _, _ := loaded(t)
	c.Select("")
	c.Seek(4 * sec)
	c.SplitAtPlayhead() // finds the clip under the playhead
	v := clips(c, "video-1")
	if len(v) != 3 || v[1].Start != 4*sec || v[1].In != 4*sec || c.Selected() != v[1].ID {
		t.Fatalf("split %+v selected %q", v, c.Selected())
	}
	c.DeleteSelected()
	if len(clips(c, "video-1")) != 2 || c.Selected() != "" {
		t.Fatal("delete")
	}
	c.Undo()
	if len(clips(c, "video-1")) != 3 {
		t.Fatal("undo delete")
	}
	c.Redo()
	if len(clips(c, "video-1")) != 2 {
		t.Fatal("redo delete")
	}
	c.Undo()
	c.Select(v[1].ID)
	c.Undo() // the split is undone: the selected half is gone
	if c.Selected() != "" {
		t.Fatal("selection of a clip that no longer exists")
	}
	// the selected clip is the one split when the playhead is inside it
	c.Select("c4")
	c.SplitAtPlayhead()
	if a := clips(c, "audio-1"); len(a) != 2 || len(clips(c, "video-1")) != 2 {
		t.Fatalf("split of the selected clip: %+v", a)
	}
	c.Seek(c.Project().Duration())
	c.SplitAtPlayhead()
	if c.Status() != "Put the playhead inside a clip to split it." {
		t.Fatal(c.Status())
	}
	c.Seek(50 * ms)
	c.Select("")
	c.SplitAtPlayhead()
	if c.Status() != "Too close to the clip's edge: each part must last at least 0.1s." {
		t.Fatal(c.Status())
	}
	c.DeleteSelected()
	if c.Status() != "Select a clip to delete it." {
		t.Fatal(c.Status())
	}
	for c.CanUndo() {
		c.Undo()
	}
	c.Undo()
	if c.Status() != "Nothing to undo." {
		t.Fatal(c.Status())
	}
	for c.CanRedo() {
		c.Redo()
	}
	c.Redo()
	if c.Status() != "Nothing to redo." {
		t.Fatal(c.Status())
	}
}

func TestSeekKeepsThePlayheadInTheFilm(t *testing.T) {
	c, h, _ := loaded(t)
	c.Seek(-5)
	if c.Playhead() != 0 {
		t.Fatal("below 0")
	}
	c.Seek(timeline.MaxTime)
	if c.Playhead() != 20*sec {
		t.Fatalf("beyond the end: %s", c.Playhead())
	}
	// at the very end the preview shows the last frame, not black
	if f := h.last().Frame; f.T != 20*sec-1 || len(f.Audio) != 1 {
		t.Fatalf("%+v", f)
	}
	c.Step(-sec / 10)
	if c.Playhead() != 20*sec-sec/10 {
		t.Fatal("step")
	}
	// deleting the last clip pulls the playhead back inside
	c.Select("c4")
	c.DeleteSelected()
	if c.Playhead() != 15*sec {
		t.Fatalf("playhead %s after the film got shorter", c.Playhead())
	}
}

func TestMixerCoalescesASliderDrag(t *testing.T) {
	c, _, _ := loaded(t)
	for c.CanUndo() {
		c.Undo() // an empty history, to count steps
	}
	c.Redo()
	for _, v := range []float64{0.9, 0.7, 0.5, 0.25} {
		c.SetVolume("audio-1", v)
	}
	c.EndEdit()
	if tr, _ := c.Project().Track("audio-1"); tr.Volume != 0.25 {
		t.Fatal("volume")
	}
	c.SetVolume("audio-1", 0.3) // a second drag of the same slider
	c.SetVolume("audio-1", 0.4)
	c.EndEdit()
	c.Undo()
	if tr, _ := c.Project().Track("audio-1"); tr.Volume != 0.25 {
		t.Fatalf("one undo must take one drag back: %v", tr.Volume)
	}
	c.Undo()
	if tr, _ := c.Project().Track("audio-1"); tr.Volume != 1 {
		t.Fatalf("the first drag: %v", tr.Volume)
	}
	c.SetMute("music-1", true)
	if tr, _ := c.Project().Track("music-1"); !tr.Muted {
		t.Fatal("mute")
	}
	c.SetVolume("audio-1", 7)
	if tr, _ := c.Project().Track("audio-1"); tr.Volume != 1 || !strings.HasPrefix(c.Status(), "That did not work") {
		t.Fatalf("bad volume: %v %q", tr.Volume, c.Status())
	}
	c.SetVolume("nope", 1)
	if c.Status() != "That is no longer in the project." {
		t.Fatal(c.Status())
	}
}

func TestText(t *testing.T) {
	c, _, _ := loaded(t)
	c.AddText("  ", 0, 0)
	if c.Status() != "A text needs some words: type them first." {
		t.Fatal(c.Status())
	}
	c.Seek(sec)
	c.AddText("Hello", sec/2, sec/2)
	cl, ok := c.SelectedText()
	if !ok || cl.Start != sec || cl.Duration != DefaultTextSpan || cl.Overlay.Text != "Hello" || cl.Overlay.FadeIn != sec/2 {
		t.Fatalf("%+v", cl)
	}
	// A new text has the look the inspector shows as chosen: at the bottom,
	// across the middle, White, no backdrop.
	if l := LookOf(*cl.Overlay); l != (TextLook{Row: 2, Column: 1, Color: 0, Backdrop: 0}) || cl.Overlay.Style != timeline.StylePlain || cl.Overlay.Size != timeline.DefaultTextSize {
		t.Fatalf("the look of a new text: %+v", l)
	}
	// fades longer than the clip are fitted into it
	c.SetFades(2*sec, 2*sec)
	cl, _ = c.SelectedText()
	if cl.Overlay.FadeIn != 2*sec || cl.Overlay.FadeOut != sec {
		t.Fatalf("%+v %q", cl.Overlay, c.Status())
	}
	c.SetFades(-sec, 9*sec)
	if cl, _ = c.SelectedText(); cl.Overlay.FadeIn != 0 || cl.Overlay.FadeOut != 3*sec {
		t.Fatalf("%+v", cl.Overlay)
	}
	c.Select("c2")
	if _, ok := c.SelectedText(); ok {
		t.Fatal("a video clip is not text")
	}
	for name, change := range map[string]func(){
		"text": func() { c.SetText("x") }, "size": func() { c.SetTextSize(0.05) },
		"row": func() { c.SetTextRow(0) }, "column": func() { c.SetTextColumn(0) }, "preset": func() { c.ApplyTextPreset(0) },
		"colour": func() { c.SetTextColor(1) }, "backdrop": func() { c.SetTextBackdrop(1) },
	} {
		c.Say("")
		before := c.Project()
		if change(); c.Status() != "Select a text clip first." || !reflect.DeepEqual(before, c.Project()) {
			t.Fatalf("%s with a video clip selected: %q", name, c.Status())
		}
	}
	if err := c.Command(CmdAddText); err != nil {
		t.Fatal(err)
	}
	if cl, ok := c.SelectedText(); !ok || cl.Overlay.Text != DefaultText || cl.Overlay.FadeIn != DefaultFade {
		t.Fatalf("%+v", cl)
	}
}

// The words of a text are typed in place: the whole of the typing is one
// step of history, and text with nothing in it is refused when it is
// changed as it is when it is added.
func TestTextIsTypedInPlace(t *testing.T) {
	c, _, _ := loaded(t)
	c.AddText("Hello", 0, 0)
	id := c.Selected()
	steps := func() (n int) {
		for c.CanUndo() {
			c.Undo()
			n++
		}
		for c.CanRedo() {
			c.Redo()
		}
		c.Select(id)
		return n
	}
	base := steps()
	for _, typed := range []string{"Hell", "Hel", "He", "Hey", "Hey!"} {
		c.SetText(typed)
	}
	c.EndEdit()
	if cl, _ := c.SelectedText(); cl.Overlay.Text != "Hey!" || steps() != base+1 {
		t.Fatalf("%q in %d steps, want one more than %d", cl.Overlay.Text, steps(), base)
	}
	c.SetText("Hey!") // nothing changes: no step
	c.SetText("Hey there")
	c.EndEdit()
	c.SetText("Hey you") // the field was left and entered again: another step
	if steps() != base+3 {
		t.Fatalf("%d steps, want %d", steps(), base+3)
	}
	c.Undo()
	if cl, _ := c.SelectedText(); cl.Overlay.Text != "Hey there" {
		t.Fatalf("undo of the second edit: %q", cl.Overlay.Text)
	}

	for _, empty := range []string{"", "   ", " \n\t "} {
		c.Say("")
		c.SetText(empty)
		if cl, _ := c.SelectedText(); cl.Overlay.Text != "Hey there" || c.Status() != "A text needs some words: type them first." {
			t.Fatalf("SetText(%q): %q, %q", empty, cl.Overlay.Text, c.Status())
		}
	}
	c.SetText(strings.Repeat("x", timeline.MaxText+1))
	if cl, _ := c.SelectedText(); cl.Overlay.Text != "Hey there" || c.Status() != "That is more text than one overlay holds." {
		t.Fatalf("too long: %q", c.Status())
	}
	c.SetText(strings.Repeat("x", timeline.MaxText))
	if cl, _ := c.SelectedText(); len(cl.Overlay.Text) != timeline.MaxText {
		t.Fatal("the longest text an overlay holds was refused")
	}
}

// A text on its backdrop reads whatever the picture behind it: every colour
// on offer has the contrast of body text (WCAG AA, 4.5:1) on the plate it is
// offered with, over the picture that is the worst for it. Ink is the one
// colour made for the light plate; the others read on the dark one.
func TestTextColoursReadOnTheBackdrop(t *testing.T) {
	dark, err := palette.Over(palette.Plate, palette.PlateAlpha, "#ffffff")
	if err != nil {
		t.Fatal(err)
	}
	light, err := palette.Over(palette.PlateLight, palette.PlateLightAlpha, "#000000")
	if err != nil {
		t.Fatal(err)
	}
	for _, sw := range TextColors() {
		under, want := dark, "the dark plate over white"
		if sw.Color == palette.TextInk {
			under, want = light, "the light plate over black"
		}
		r, err := palette.Contrast(sw.Color, under)
		if err != nil {
			t.Fatal(err)
		}
		if r < 4.5 {
			t.Errorf("%s (%s) on %s is %.2f:1", sw.Name, sw.Color, want, r)
		}
	}
	// The accent bar is seen against the card it stands on.
	card, _ := palette.Over(palette.Plate, palette.PlateAlpha, "#ffffff")
	if r, _ := palette.Contrast(palette.TextBar, card); r < 3 {
		t.Errorf("the bar on its card is %.2f:1", r)
	}
}

func TestTextLook(t *testing.T) {
	c, _, _ := loaded(t)
	c.AddText("Hello", 0, 0)
	if len(TextPresets()) != len(textStyles) || len(TextRows()) != len(textRows) || len(TextColumns()) != len(textCols) ||
		len(TextBackdrops()) != len(textPlates) || len(TextColors()) != 5 {
		t.Fatal("the names and the values on offer do not match")
	}
	for i, name := range []string{"White", "Ink", "Amber", "Coral", "Sky"} {
		if sw := TextColors()[i]; sw.Name != name || !timeline.ValidColor(sw.Color) || len(sw.Color) != 7 {
			t.Fatalf("colour %d: %+v", i, sw)
		}
	}
	// What is handed out is the caller's to change.
	own := TextColors()
	own[0].Name, TextPresets()[0], TextRows()[0], TextColumns()[0], TextBackdrops()[0] = "x", "x", "x", "x", "x"
	own = append(own[:1], Swatch{})
	if len(own) != 2 || TextColors()[0].Name != "White" || TextColors()[1].Name != "Ink" || TextPresets()[0] == "x" || TextRows()[0] == "x" ||
		TextColumns()[0] == "x" || TextBackdrops()[0] == "x" {
		t.Fatal("a caller changed the looks on offer")
	}
	for row := range textRows {
		for col := range textCols {
			for color := range textColors {
				for plate := range textPlates {
					c.SetTextRow(row)
					c.SetTextColumn(col)
					c.SetTextColor(color)
					c.SetTextBackdrop(plate)
					cl, _ := c.SelectedText()
					got := LookOf(*cl.Overlay)
					o := cl.Overlay
					if got.Row != row || got.Column != col || got.Backdrop != plate {
						t.Fatalf("look %+v, want row %d column %d backdrop %d (%+v)", got, row, col, plate, o)
					}
					if o.VAlign != textRows[row] || o.Align != textCols[col] || o.Y != timeline.AnchorY(textRows[row]) || o.X != timeline.AnchorX(textCols[col]) {
						t.Fatalf("%+v", o)
					}
					// The colour is what was chosen, but for ink and white, which
					// change places with the light plate (see TestTextPresets).
					if color >= 2 && got.Color != color {
						t.Fatalf("the colour %d on backdrop %d is %d", color, plate, got.Color)
					}
				}
			}
		}
	}
	// Each choice is a step of its own; choosing what is chosen is none.
	c.SetTextRow(0)
	c.SetTextRow(2)
	c.SetTextRow(2)
	c.Undo()
	if cl, _ := c.SelectedText(); LookOf(*cl.Overlay).Row != 0 {
		t.Fatalf("one undo takes one choice back: %+v", cl.Overlay)
	}
	// A choice that is not on offer changes nothing.
	before := c.Project()
	for _, i := range []int{-1, 3, 99} {
		c.SetTextRow(i)
		c.SetTextColumn(i)
		c.ApplyTextPreset(i)
	}
	for _, i := range []int{-1, 5, 99} {
		c.SetTextColor(i)
	}
	for _, i := range []int{-1, 4, 99} {
		c.SetTextBackdrop(i)
	}
	if !reflect.DeepEqual(before, c.Project()) {
		t.Fatal("a choice that is not on offer changed the text")
	}
	// A value from a file that is none of the choices shows as none.
	for o, want := range map[timeline.Overlay]TextLook{
		{Size: 0.2, X: 0.5, Y: 0.5, Color: "#FFFFFF"}:                                           {Row: 1, Column: 1, Color: 0, Backdrop: 0},
		{Size: 0.05, X: 0.3, Y: 0.5, Color: "#fff"}:                                             {Row: 1, Column: -1, Color: -1, Backdrop: 0},
		{Size: 0.12, X: 0.5, Y: 0.7, Color: "#fb7185"}:                                          {Row: -1, Column: 1, Color: 3, Backdrop: 0},
		{Size: 0.08, X: 0.5, Y: 0.85, Color: "#34d399ff"}:                                       {Row: -1, Column: 1, Color: -1, Backdrop: 0},
		{Size: 0.08, X: 0.5, Y: 0.93, VAlign: timeline.VBottom, Backdrop: true}:                 {Row: 2, Column: 1, Color: -1, Backdrop: 1},
		{Size: 0.08, X: 0.07, Y: 0.5, Align: timeline.AlignLeft, Backdrop: true, Plate: "bar"}:  {Row: 1, Column: 0, Color: -1, Backdrop: 3},
		{Size: 0.08, X: 0.07, Y: 0.5, Align: timeline.AlignLeft, Backdrop: false, Plate: "bar"}: {Row: 1, Column: 0, Color: -1, Backdrop: 0},
		{Size: 0.0800000001, X: 0.5000000001, Y: 0.850001}:                                      {Row: -1, Column: 1, Color: -1, Backdrop: 0},
		{X: 0.5, Y: 0.5, Align: timeline.AlignLeft}:                                             {Row: 1, Column: -1, Color: -1, Backdrop: 0},
	} {
		if got := LookOf(o); got != want {
			t.Errorf("LookOf(%+v) = %+v, want %+v", o, got, want)
		}
	}
}

// A preset gives a text its place, size, colour and backdrop for the shape
// of the film, keeps its words and fades, is one step of history, and leaves
// every field open to change.
func TestTextPresets(t *testing.T) {
	c, _, _ := loaded(t)
	c.AddText("Jane Doe\nDirector", sec/2, sec/4)
	for i, want := range []struct {
		style    timeline.TextStyle
		row      int
		column   int
		backdrop int
	}{{timeline.StyleTitle, 1, 1, 0}, {timeline.StyleLower, 2, 0, 3}, {timeline.StyleCaption, 2, 1, 1}} {
		c.SetTextColor(2)
		c.ApplyTextPreset(i)
		cl, _ := c.SelectedText()
		o := cl.Overlay
		if o.Style != want.style || o.Text != "Jane Doe\nDirector" || o.FadeIn != sec/2 || o.FadeOut != sec/4 || o.Color != "#ffffff" {
			t.Fatalf("preset %d: %+v", i, o)
		}
		if l := LookOf(*o); l.Row != want.row || l.Column != want.column || l.Backdrop != want.backdrop || l.Color != 0 {
			t.Fatalf("preset %d: the look is %+v", i, l)
		}
		// Every field can be changed after a preset, and the style stays.
		c.SetTextColumn(2)
		c.SetTextSize(0.09)
		c.SetTextBackdrop(2)
		c.EndEdit()
		cl, _ = c.SelectedText()
		if o := cl.Overlay; o.Style != want.style || o.Align != timeline.AlignRight || o.Size != 0.09 || o.Plate != timeline.PlateLight || o.Color != palette.TextInk || !o.Backdrop {
			t.Fatalf("preset %d, then changed: %+v", i, o)
		}
	}
	// One undo takes the whole preset back.
	c.SetTextColor(0)
	c.SetTextBackdrop(0)
	before, _ := c.SelectedText()
	c.ApplyTextPreset(1)
	c.Undo()
	if after, _ := c.SelectedText(); *after.Overlay != *before.Overlay {
		t.Fatalf("a preset is more than one step: %+v, was %+v", after.Overlay, before.Overlay)
	}
	// The size of a drag is one step, kept within reach and on the steps.
	c.SetTextSize(0.05)
	c.EndEdit()
	n := 0
	for _, size := range []float64{0.07, 0.071, 0.0753, 9, -3} {
		c.SetTextSize(size)
		n++
	}
	c.EndEdit()
	if cl, _ := c.SelectedText(); cl.Overlay.Size != timeline.MinTextSize {
		t.Fatalf("size %v", cl.Overlay.Size)
	}
	c.Undo()
	if cl, _ := c.SelectedText(); cl.Overlay.Size != 0.05 {
		t.Fatalf("a drag of the size is not one step: %v", cl.Overlay.Size)
	}
	// Ink comes back to white when the light plate goes.
	c.SetTextBackdrop(2)
	if cl, _ := c.SelectedText(); cl.Overlay.Color != palette.TextInk {
		t.Fatal(cl.Overlay.Color)
	}
	c.SetTextBackdrop(1)
	if cl, _ := c.SelectedText(); cl.Overlay.Color != "#ffffff" {
		t.Fatal(cl.Overlay.Color)
	}
	// A preset in a narrow frame has a smaller text than in a wide one.
	wide := timeline.Overlay{Text: "x", X: 0.5, Y: 0.5, Size: 0.08, Color: "#fff"}.WithPreset(timeline.StyleTitle, 1920, 1080)
	tall := wide.WithPreset(timeline.StyleTitle, 1080, 1920)
	if !(tall.Size < wide.Size) || tall.Size < 0.05 {
		t.Fatalf("a title is %v tall in a wide film and %v in a tall one", wide.Size, tall.Size)
	}
}

// A text is added where the right click on the text track was made.
func TestAddTextFromTheTrackMenu(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	items := c.Menu(g.X(2*sec), laneMid(0))
	if len(items) == 0 || items[0].ID != MenuAddText || items[0].Disabled {
		t.Fatalf("the menu of the text track: %+v", items)
	}
	if !Choose(items, MenuAddText) {
		t.Fatal("add text here does nothing")
	}
	cl, ok := c.SelectedText()
	if !ok || cl.Start < 2*sec-sec/10 || cl.Start > 2*sec+sec/10 || cl.Overlay.Text != DefaultText || c.Status() != "Text added here. Type its words in the Inspector." {
		t.Fatalf("%+v %q", cl, c.Status())
	}
	c.Undo()
	if _, ok := c.SelectedText(); ok || len(clips(c, "text-1")) != 0 {
		t.Fatal("undo does not take the text away")
	}
	// A video track has no such line; and on the header it is the playhead's.
	for _, it := range c.Menu(g.X(sec), laneMid(1)) {
		if it.ID == MenuAddText {
			t.Fatal("a video track offers to add text")
		}
	}
	c.Seek(3 * sec)
	Choose(c.Menu(HeaderW-4, laneMid(0)), MenuAddText)
	if cl, ok := c.SelectedText(); !ok || cl.Start != 3*sec {
		t.Fatalf("%+v", cl)
	}
}

func TestDragMovesTrimsAndSnaps(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry() // 60 units a second
	// press the middle of the image clip (10 s to 15 s) and move it 2 s later
	c.Press(g.X(12*sec), laneMid(1))
	if !c.Dragging() || c.Selected() != "c6" {
		t.Fatal("press on a clip")
	}
	c.Move(g.X(14*sec), laneMid(1))
	if clips(c, "video-1")[1].Start != 12*sec {
		t.Fatalf("drag preview: %+v", clips(c, "video-1"))
	}
	// while it is dragged, nothing else may change the history
	c.Undo()
	c.Redo()
	c.DeleteSelected()
	c.SplitAtPlayhead()
	if !c.Dragging() || len(clips(c, "video-1")) != 2 {
		t.Fatal("a command ran in the middle of a drag")
	}
	c.Release()
	if c.Dragging() || clips(c, "video-1")[1].Start != 12*sec {
		t.Fatal("release")
	}
	c.Undo() // the whole drag is one step
	if clips(c, "video-1")[1].Start != 10*sec {
		t.Fatal("undo of a drag")
	}
	// it cannot be dropped on the video before it: it stays where it last fitted
	c.Press(g.X(12*sec), laneMid(1))
	c.Move(g.X(6*sec), laneMid(1))
	c.Release()
	if clips(c, "video-1")[1].Start != 10*sec {
		t.Fatalf("overlap accepted: %+v", clips(c, "video-1"))
	}
	// a drag that ends where it began leaves no step behind
	before := c.CanRedo()
	c.Press(g.X(12*sec), laneMid(1))
	c.Move(g.X(13*sec), laneMid(1))
	c.Move(g.X(12*sec), laneMid(1))
	c.Release()
	if c.CanRedo() != before {
		t.Fatal("an empty drag cleared redo")
	}

	// trim the tail of the video (ends at 10 s) back to 7 s
	c.Press(g.X(10*sec)-2, laneMid(1))
	c.Move(g.X(7*sec)-2, laneMid(1))
	c.Release()
	if v := clips(c, "video-1")[0]; v.Duration != 7*sec || v.In != 0 {
		t.Fatalf("tail trim: %+v", v)
	}
	// trim its head from 0 to 2 s: the source offset follows
	c.Press(g.X(0)+2, laneMid(1))
	c.Move(g.X(2*sec)+2, laneMid(1))
	c.Release()
	if v := clips(c, "video-1")[0]; v.Start != 2*sec || v.In != 2*sec || v.Duration != 5*sec {
		t.Fatalf("head trim: %+v", v)
	}
	// moving the image so that its start comes within reach of the video's
	// end (7 s) snaps to it: 8 units are 0.133 s
	c.Press(g.X(12*sec), laneMid(1))
	c.Move(g.X(12*sec)-g.Width(3*sec)+5, laneMid(1))
	c.Release()
	if got := clips(c, "video-1")[1].Start; got != 7*sec {
		t.Fatalf("snap to the neighbour: %s", got)
	}
	// and the playhead is a snap target too
	c.Seek(16 * sec)
	c.Press(g.X(9*sec), laneMid(1))
	c.Move(g.X(9*sec)+g.Width(4*sec)-4, laneMid(1)) // its end (12 s) to just short of 16 s
	c.Release()
	if got := clips(c, "video-1")[1].End(); got != 16*sec {
		t.Fatalf("snap to the playhead: %s", got)
	}
}

func TestDragBetweenAudioAndMusic(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	c.Press(g.X(5*sec), laneMid(2)) // the sound, on the Audio lane
	c.Move(g.X(6*sec), laneMid(3))  // to the Music lane, 1 s later
	if a, m := clips(c, "audio-1"), clips(c, "music-1"); len(a) != 0 || len(m) != 1 || m[0].Start != sec {
		t.Fatalf("audio %+v music %+v", a, m)
	}
	c.Move(g.X(6*sec), laneMid(1)) // a sound does not go on the Video lane: it stays on its own
	if a, m := clips(c, "audio-1"), clips(c, "music-1"); len(a) != 1 || len(m) != 0 || a[0].Start != sec {
		t.Fatalf("audio %+v music %+v", a, m)
	}
	c.Move(g.X(5*sec), laneMid(3))
	c.Release()
	if m := clips(c, "music-1"); len(m) != 1 || m[0].ID != "c4" || m[0].Start != 0 {
		t.Fatalf("music %+v", m)
	}
	c.Undo()
	if len(clips(c, "audio-1")) != 1 || len(clips(c, "music-1")) != 0 {
		t.Fatal("undo of a move between tracks")
	}
}

func TestPressScrubsAndCancelDiscards(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	c.Press(g.X(3*sec), 5) // the ruler
	c.Move(g.X(4*sec), 300)
	if c.Playhead() != 4*sec || c.Dragging() {
		t.Fatalf("scrub: %s", c.Playhead())
	}
	c.Release()
	c.Move(g.X(9*sec), 5)
	if c.Playhead() != 4*sec {
		t.Fatal("moved after release")
	}
	c.Select("c2")
	c.Press(g.X(18*sec), laneMid(1)) // the lane, beside the clips
	if c.Selected() != "" || c.Playhead() != 18*sec {
		t.Fatal("press on an empty lane")
	}
	c.Release()
	c.Press(10, laneMid(1)) // the header column does nothing
	if c.Playhead() != 18*sec || c.Dragging() {
		t.Fatal("press on the header")
	}
	c.Release()

	// a drag the window takes away is discarded
	c.Press(g.X(12*sec), laneMid(1))
	c.Move(g.X(17*sec), laneMid(1))
	c.CancelPointer()
	if c.Dragging() || clips(c, "video-1")[1].Start != 10*sec {
		t.Fatal("cancel kept the drag")
	}
	c.Release()
	if clips(c, "video-1")[1].Start != 10*sec {
		t.Fatal("release after cancel committed it")
	}
	// so is one that a new press interrupts
	c.Press(g.X(12*sec), laneMid(1))
	c.Move(g.X(17*sec), laneMid(1))
	c.Press(g.X(3*sec), 5)
	c.Release()
	if clips(c, "video-1")[1].Start != 10*sec {
		t.Fatal("a second press committed the first drag")
	}
}

func TestAddToTimelineFallsBackToTheEnd(t *testing.T) {
	c, _, _ := loaded(t)
	c.Seek(sec) // inside the video
	c.AddToTimeline("a1", timeline.TrackVideo)
	if v := clips(c, "video-1"); len(v) != 3 || v[2].Start != 15*sec || c.Selected() != v[2].ID {
		t.Fatalf("%+v", v)
	}
	if c.Status() != "No room at the playhead: added at the end of V1." {
		t.Fatal(c.Status())
	}
	// music is reachable: the same sound goes on the Music track
	c.AddToTimeline("a3", timeline.TrackMusic)
	if m := clips(c, "music-1"); len(m) != 1 || m[0].Start != sec || c.Status() != "Added to Music at the playhead." {
		t.Fatalf("%+v %q", m, c.Status())
	}
	c.AddToTimeline("a3", timeline.TrackVideo)
	if c.Status() != "That media does not fit this track." {
		t.Fatal(c.Status())
	}
	c.AddToTimeline("nope", timeline.TrackVideo)
	if c.Status() != "That is no longer in the project." {
		t.Fatal(c.Status())
	}
	c.AddToTimeline("a1", "nonsense")
	if !strings.HasPrefix(c.Status(), "That did not work") {
		t.Fatal(c.Status())
	}
}

func TestZoomAndScroll(t *testing.T) {
	c, _, _ := loaded(t)
	c.Seek(10 * sec)
	x := c.Geometry().X(7 * sec)
	c.ZoomAt(2, x)
	if g := c.Geometry(); g.PxPerSec != 120 || g.T(x) != 7*sec {
		t.Fatalf("zoom about a point: %+v, %s under it", g, g.T(x))
	}
	c.ZoomAt(0.5, x)
	if g := c.Geometry(); g.PxPerSec != 60 || g.Scroll != 0 {
		t.Fatalf("%+v", g)
	}
	for range 40 {
		c.Zoom(2)
	}
	if c.Geometry().PxPerSec != MaxZoom {
		t.Fatal("zoom limit")
	}
	for range 40 {
		c.Zoom(0.5)
	}
	if c.Geometry().PxPerSec != MinZoom || c.Geometry().Scroll != 0 {
		t.Fatalf("%+v", c.Geometry())
	}
	for _, bad := range []float32{0, -1, float32(nan())} {
		c.ZoomAt(bad, 100)
		if c.Geometry().PxPerSec != MinZoom {
			t.Fatalf("zoom by %v", bad)
		}
	}
	c.ScrollBy(-50)
	if c.Geometry().Scroll != 0 {
		t.Fatal("scrolled before the start")
	}
	c.ScrollBy(1e9)
	if got := c.Geometry().Scroll; got != 20*sec+ScrollPast {
		t.Fatalf("scrolled to %s", got)
	}
	if err := c.Command(CmdZoomIn); err != nil || c.Geometry().PxPerSec != 10 {
		t.Fatal("zoom command")
	}
	_ = c.Command(CmdZoomOut)
	if c.Geometry().PxPerSec != 8 {
		t.Fatal("zoom out command")
	}
}

func nan() float64 { z := 0.0; return z / z }

func TestPlaybackFollowsTheClock(t *testing.T) {
	c, h, k := loaded(t)
	c.Seek(sec / 2)
	c.TogglePlay()
	if !c.Playing() || k.starts != 1 || !h.last().Playing {
		t.Fatal("play")
	}
	k.tick(33 * ms)
	k.tick(33 * ms)
	if c.Playhead() != sec/2+66*ms {
		t.Fatalf("playhead %s", c.Playhead())
	}
	c.TogglePlay()
	if c.Playing() || k.stops != 1 || h.last().Playing {
		t.Fatal("pause")
	}
	k.tick(33 * ms) // a tick that was already on its way
	if c.Playhead() != sec/2+66*ms {
		t.Fatal("a tick after pause moved the playhead")
	}
	c.TogglePlay()
	k.tick(-5) // a clock that runs backwards moves nothing
	if c.Playhead() != sec/2+66*ms {
		t.Fatal("negative tick")
	}
	k.tick(timeline.Us(1) << 62) // far beyond the end: playback stops there
	if c.Playing() || c.Playhead() != 20*sec || k.stops != 2 {
		t.Fatalf("at the end: playing %v, %s", c.Playing(), c.Playhead())
	}
	c.TogglePlay() // from the end it starts over
	if !c.Playing() || c.Playhead() != 0 {
		t.Fatal("restart")
	}
	c.Pause()
	c.Pause()
	if k.stops != 3 {
		t.Fatalf("stopped %d times", k.stops)
	}

	e, _, ek := fresh(t)
	e.TogglePlay()
	if e.Playing() || e.Status() != "Add a clip to play." || ek.starts != 0 {
		t.Fatal("playing an empty project")
	}
}

// TestRealTicker plays against the real clock. Its ticks are made on
// another goroutine and handed to the test's own, as MyGo hands them to the
// main one: under -race this is the proof that nothing is shared.
func TestRealTicker(t *testing.T) {
	queue := make(chan func(), 64)
	h := newFake()
	c := NewController(h, NewTicker(time.Millisecond, func(fn func()) { queue <- fn }), timeline.New("t"))
	t.Cleanup(c.Pause)
	c.ImportAssets([]Media{clipMP4})
	c.TogglePlay()
	deadline := time.After(10 * time.Second)
	for c.Playhead() < 5*ms {
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("the clock never ticked")
		}
	}
	c.Pause()
	at := c.Playhead()
	// ticks already handed over do nothing once playback has stopped
	time.Sleep(5 * time.Millisecond)
	for len(queue) > 0 {
		(<-queue)()
	}
	if c.Playing() || c.Playhead() != at {
		t.Fatalf("playhead moved after pause: %s to %s", at, c.Playhead())
	}
}

func TestSaveLoadAndDirty(t *testing.T) {
	c, h, _ := fresh(t)
	if c.Dirty() {
		t.Fatal("a new project is dirty")
	}
	c.ImportAssets([]Media{clipMP4, talkMP3, picPNG})
	if !c.Dirty() {
		t.Fatal("an edited project is clean")
	}
	c.Save()
	if c.Dirty() || h.savedName != project.FileName || !strings.HasPrefix(c.Status(), "Project saved as project.ssve.json.") {
		t.Fatalf("save: dirty %v, %q, %q", c.Dirty(), h.savedName, c.Status())
	}
	saved := h.saved
	c.Seek(2 * sec)
	c.SplitAtPlayhead()
	if !c.Dirty() {
		t.Fatal("clean after an edit")
	}
	c.Undo() // back to what was saved
	if c.Dirty() {
		t.Fatal("dirty after undoing to the saved state")
	}
	c.Redo()
	if !c.Dirty() {
		t.Fatal("clean after redo")
	}
	h.fail = errors.New("the disk is full")
	c.Save()
	if !c.Dirty() || c.Status() != "The disk is full." {
		t.Fatalf("failed save: %q", c.Status())
	}
	h.fail = nil

	// opening a project: nothing of the editing state survives
	c.TogglePlay()
	c.Press(c.Geometry().X(sec), laneMid(1))
	c.ScrollBy(100)
	if err := c.LoadProject(saved); err != nil {
		t.Fatal(err)
	}
	if c.Playing() || c.Dragging() || c.Playhead() != 0 || c.Selected() != "" || c.Geometry().Scroll != 0 || c.CanUndo() || c.Dirty() {
		t.Fatalf("state after load: %+v", c.State())
	}
	if h.resets != 1 || len(h.bound) != 0 || c.Bound("a1") {
		t.Fatal("the host kept the old media")
	}
	want := "Opened “Untitled”. Its 3 media file(s) are not in the project file: add them again (Open media) to relink them."
	if c.Status() != want {
		t.Fatal(c.Status())
	}
	if got := c.State().Missing; !reflect.DeepEqual(got, []string{"clip.mp4", "talk.mp3", "pic.png"}) {
		t.Fatalf("missing %v", got)
	}

	// a file that is not a project changes nothing and says why
	if err := c.LoadProject([]byte(`{"name":"old","tracks":[],"textOverlays":[]}`)); !errors.Is(err, project.ErrLegacy) || c.Status() != project.ErrLegacy.Error() {
		t.Fatalf("%v / %q", err, c.Status())
	}
	if err := c.LoadProject([]byte("not json")); !errors.Is(err, project.ErrNotProject) {
		t.Fatal(err)
	}
	if c.Project().ClipCount() != 3 || h.resets != 1 {
		t.Fatal("a refused file replaced the project")
	}
	if err := c.RefuseProject([]byte(`{"created":"2024","assets":[{"fileData":"AAAA`), 300<<20); !errors.Is(err, project.ErrLegacy) || c.Status() != project.ErrLegacy.Error() {
		t.Fatalf("%v", err)
	}
	if err := c.RefuseProject([]byte(`{"version":1,"name":"big"`), 9<<20); !errors.Is(err, project.ErrTooLarge) {
		t.Fatal(err)
	}
	empty, _ := project.Save(timeline.New(""))
	if err := c.LoadProject(empty); err != nil || c.Status() != "Opened “Untitled”." {
		t.Fatalf("%v %q", err, c.Status())
	}
}

func TestRelinkAfterLoad(t *testing.T) {
	c, h, _ := loaded(t)
	c.Save()
	if err := c.LoadProject(h.saved); err != nil {
		t.Fatal(err)
	}
	if len(c.Missing()) != 3 {
		t.Fatal("setup")
	}
	c.Export()
	if h.exports != 0 || c.Status() != "Cannot export: 3 media file(s) are missing (clip.mp4, talk.mp3, pic.png). Add them again (Open media) to relink them." {
		t.Fatal(c.Status())
	}
	if _, err := c.ExportBegin(); err == nil || c.Exporting() {
		t.Fatal("exported with missing media")
	}

	// the same files again, under the host's new keys, and one new file
	again := func(m Media, key string) Media { m.Key = key; return m }
	extra := Media{Key: "n4", Name: "extra.mp4", Kind: timeline.AssetVideo, Duration: 2 * sec, Hash: "s1:dd"}
	got := c.ImportAssets([]Media{again(talkMP3, "n2"), extra, again(clipMP4, "n1")})
	want := []Imported{{Key: "n2", ID: "a3"}, {Key: "n4", ID: "a7"}, {Key: "n1", ID: "a1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if c.Status() != "Relinked 2 file(s), added 1 file(s). 1 file(s) are still missing." {
		t.Fatal(c.Status())
	}
	if !reflect.DeepEqual(h.bound, map[string]string{"a1": "n1", "a3": "n2", "a7": "n4"}) {
		t.Fatalf("bound %v", h.bound)
	}
	// nothing was duplicated: the old clips are the ones that play
	p := c.Project()
	if len(p.Assets) != 4 || p.ClipCount() != 4 || len(clips(c, "audio-1")) != 1 {
		t.Fatalf("%d assets, %d clips", len(p.Assets), p.ClipCount())
	}
	if m := c.Missing(); len(m) != 1 || m[0].Name != "pic.png" {
		t.Fatalf("missing %+v", m)
	}
	// relinking alone is not an edit: one undo takes the added file back,
	// and the relinked ones stay bound
	c.Undo()
	if len(c.Project().Assets) != 3 || !c.Bound("a1") || !c.Bound("a3") || c.CanUndo() {
		t.Fatal("undo after relink")
	}

	// a file that was renamed and re-saved has another fingerprint: it is
	// not the missing one, but the same name and length without one is
	renamed := Media{Key: "n5", Name: "pic.png", Kind: timeline.AssetImage, Hash: "s1:ee"}
	if got := c.ImportAssets([]Media{renamed}); got[0].ID == "a5" {
		t.Fatal("relinked a file with another fingerprint")
	}
	c.Undo()
	if got := c.ImportAssets([]Media{{Key: "n6", Name: "pic.png", Kind: timeline.AssetImage}}); got[0].ID != "a5" || c.Status() != "Relinked 1 file(s), added 0 file(s)." {
		t.Fatalf("%+v %q", got, c.Status())
	}
	if len(c.Missing()) != 0 {
		t.Fatal("still missing")
	}
	// with every file at hand, the same file once more is a new asset
	if got := c.ImportAssets([]Media{again(clipMP4, "n7")}); got[0].ID == "a1" || c.Status() != "Added 1 file(s)." {
		t.Fatalf("%+v %q", got, c.Status())
	}
}

func TestRelinkByNameAndLength(t *testing.T) {
	a := timeline.Asset{Name: "talk.mp4", Kind: timeline.AssetVideo, Duration: 10 * sec}
	m := Media{Name: "talk.mp4", Kind: timeline.AssetVideo, Duration: 10*sec + 50*ms}
	if !same(a, m) {
		t.Fatal("50 ms apart")
	}
	m.Duration++
	if same(a, m) {
		t.Fatal("more than 50 ms apart")
	}
	m.Duration = 10*sec - 50*ms
	if !same(a, m) {
		t.Fatal("50 ms shorter")
	}
	m.Name = "Talk.mp4"
	if same(a, m) {
		t.Fatal("another name")
	}
	m.Name, m.Kind = "talk.mp4", timeline.AssetAudio
	if same(a, m) {
		t.Fatal("another kind")
	}
	// fingerprints decide when both sides have one, whatever the name
	a.Hash, a.Size = "s1:aa", 100
	h := Media{Name: "renamed.mp4", Kind: timeline.AssetVideo, Duration: sec, Hash: "s1:aa", Size: 100}
	if !same(a, h) {
		t.Fatal("same fingerprint")
	}
	h.Size = 101
	if same(a, h) {
		t.Fatal("same fingerprint, another size")
	}
	h.Size = 0
	if !same(a, h) {
		t.Fatal("size unknown")
	}
	h.Hash = "s1:ab"
	if same(a, h) {
		t.Fatal("another fingerprint")
	}

	// two missing assets with the same name: each file takes one
	c, _, _ := fresh(t)
	twin := Media{Key: "k", Name: "twin.wav", Kind: timeline.AssetAudio, Duration: sec}
	c.ImportAssets([]Media{twin, twin})
	h2 := c.host.(*fakeHost)
	c.Save()
	_ = c.LoadProject(h2.saved)
	got := c.ImportAssets([]Media{twin, twin, twin})
	if got[0].ID != "a1" || got[1].ID != "a3" || got[2].ID == "a1" || got[2].ID == "a3" || got[2].ID == "" {
		t.Fatalf("%+v", got)
	}
}

func TestExportLocksTheProject(t *testing.T) {
	c, h, k := loaded(t)
	c.Export()
	if h.exports != 1 {
		t.Fatal("the host was not asked")
	}
	h.fail = errors.New("this browser has no H.264 encoder")
	c.Export()
	if c.Status() != "This browser has no H.264 encoder." {
		t.Fatal(c.Status())
	}
	h.fail = nil

	c.TogglePlay()
	c.Press(c.Geometry().X(12*sec), laneMid(1))
	s, err := c.ExportBegin()
	if err != nil {
		t.Fatal(err)
	}
	if !c.Exporting() || c.Playing() || c.Dragging() || k.stops != 1 || s.ID() != "export-1" || c.Status() != "Exporting…" {
		t.Fatalf("after begin: %+v", c.State())
	}
	if _, err := c.ExportBegin(); err == nil {
		t.Fatal("a second export began")
	}
	c.Export()
	if h.exports != 2 || c.Status() != "An export is already running." {
		t.Fatalf("%d %q", h.exports, c.Status())
	}

	// nothing can change the project now
	before := c.Project()
	locked := "An export is running. Wait for it, or cancel it, to keep editing."
	for name, change := range map[string]func(){
		"split":   func() { c.Seek(3 * sec); c.SplitAtPlayhead() },
		"delete":  func() { c.Select("c2"); c.DeleteSelected() },
		"undo":    c.Undo,
		"redo":    c.Redo,
		"volume":  func() { c.SetVolume("audio-1", 0.5) },
		"mute":    func() { c.SetMute("audio-1", true) },
		"text":    func() { c.AddText("x", 0, 0) },
		"update":  func() { c.SetText("x") },
		"fades":   func() { c.SetFades(0, 0) },
		"size":    func() { c.SetTextSize(0.12) },
		"place":   func() { c.SetTextRow(0) },
		"preset":  func() { c.ApplyTextPreset(1) },
		"colour":  func() { c.SetTextColor(2) },
		"plate":   func() { c.SetTextBackdrop(1) },
		"format":  func() { c.SetFormat(1080, 1080) },
		"remove":  func() { c.RemoveAsset("a1") },
		"add":     func() { c.AddToTimeline("a1", timeline.TrackVideo) },
		"import":  func() { c.ImportAssets([]Media{picPNG}) },
		"load":    func() { _ = c.LoadProject(h.saved) },
		"open":    c.OpenMedia,
		"project": c.OpenProject,
		"drag": func() {
			c.Press(c.Geometry().X(12*sec), laneMid(1))
			c.Move(c.Geometry().X(14*sec), laneMid(1))
			c.Release()
			c.say(locked) // a press only selects: it has nothing to say
		},
	} {
		c.Say("")
		change()
		if !reflect.DeepEqual(c.Project(), before) || c.Dragging() {
			t.Errorf("%s changed the project during an export", name)
		}
		if c.Status() != locked {
			t.Errorf("%s: status %q", name, c.Status())
		}
	}
	if got := c.ImportAssets([]Media{picPNG}); got[0].Error != locked || got[0].ID != "" {
		t.Fatalf("%+v", got)
	}
	if h.mediaPicks != 0 || h.projectPicks != 0 {
		t.Fatal("a picker opened during an export")
	}
	// looking around is still allowed
	c.Seek(4 * sec)
	c.Select("c4")
	c.Zoom(2)
	c.TogglePlay()
	if c.Playhead() != 4*sec || c.Selected() != "c4" || !c.Playing() {
		t.Fatal("the view is locked too")
	}
	// and the film is made of the frozen project, whatever is on show
	if got := s.Compose(sec / 2); len(got.Videos) != 1 || got.Videos[0].ClipID != "c2" {
		t.Fatalf("%+v", got)
	}

	if got, err := c.ExportSession("export-1"); err != nil || got != s {
		t.Fatal(err)
	}
	if _, err := c.ExportSession("export-0"); !errors.Is(err, ErrNoExport) {
		t.Fatal(err)
	}
	c.ExportEnd("export-7") // not this export: nothing happens
	if !c.Exporting() {
		t.Fatal("another export's end unlocked this one")
	}
	c.ExportEnd("export-1")
	c.ExportEnd("export-1")
	if c.Exporting() {
		t.Fatal("still locked")
	}
	if _, err := c.ExportSession("export-1"); !errors.Is(err, ErrNoExport) {
		t.Fatal("a finished export is still there")
	}
	c.SetMute("audio-1", true)
	if tr, _ := c.Project().Track("audio-1"); !tr.Muted {
		t.Fatal("still locked after the export ended")
	}
	if s2, err := c.ExportBegin(); err != nil || s2.ID() != "export-2" {
		t.Fatalf("%v", err)
	}

	e, eh, _ := fresh(t)
	e.Export()
	if eh.exports != 0 || e.Status() != "Nothing to export yet: add a clip first." {
		t.Fatal(e.Status())
	}
	if _, err := e.ExportBegin(); err == nil {
		t.Fatal("an empty project began an export")
	}
}

func TestSnapshot(t *testing.T) {
	// A film with nothing in it has no frame to keep: the host is not asked.
	e, eh, _ := fresh(t)
	if err := e.Command(CmdSnapshot); err != nil || eh.snapshots != 0 || e.Status() != "Nothing to snapshot yet: add a clip first." {
		t.Fatalf("empty: %d %q %v", eh.snapshots, e.Status(), err)
	}
	c, h, _ := loaded(t)
	c.Snapshot()
	if h.snapshots != 1 {
		t.Fatalf("snapshots %d", h.snapshots)
	}
	// A host that cannot says why.
	h.fail = errors.New("the page cannot draw")
	c.Snapshot()
	if h.snapshots != 2 || c.Status() != "The page cannot draw." {
		t.Fatalf("%d %q", h.snapshots, c.Status())
	}
	h.fail = nil
	// Not while the film is being made: the page is busy with its frames.
	if _, err := c.ExportBegin(); err != nil {
		t.Fatal(err)
	}
	c.Snapshot()
	if h.snapshots != 2 || c.Status() != "An export is already running." {
		t.Fatalf("%d %q", h.snapshots, c.Status())
	}
}

func TestManyMissingFilesAreSummed(t *testing.T) {
	c, h, _ := fresh(t)
	var list []Media
	for i := range 5 {
		list = append(list, Media{Key: fmt.Sprint("k", i), Name: fmt.Sprintf("f%d.wav", i), Kind: timeline.AssetAudio, Duration: sec})
	}
	c.ImportAssets(list)
	c.Save()
	_ = c.LoadProject(h.saved)
	c.Export()
	if c.Status() != "Cannot export: 5 media file(s) are missing (f0.wav, f1.wav, f2.wav and 2 more). Add them again (Open media) to relink them." {
		t.Fatal(c.Status())
	}
	// an asset no clip uses is not needed
	c.ImportAssets(list)
	for _, cl := range clips(c, "audio-1")[1:] {
		c.Select(cl.ID)
		c.DeleteSelected()
	}
	_ = c.LoadProject(func() []byte { c.Save(); return h.saved }())
	if got := c.State().Missing; !reflect.DeepEqual(got, []string{"f0.wav"}) {
		t.Fatalf("missing %v", got)
	}
}

func TestCommands(t *testing.T) {
	c, h, _ := loaded(t)
	c.Seek(3 * sec)
	c.Select("")
	steps := []struct {
		name string
		ok   func() bool
	}{
		{CmdPlay, func() bool { return c.Playing() }},
		{CmdPlay, func() bool { return !c.Playing() }},
		{CmdSplit, func() bool { return len(clips(c, "video-1")) == 3 }},
		{CmdDelete, func() bool { return len(clips(c, "video-1")) == 2 }},
		{CmdUndo, func() bool { return len(clips(c, "video-1")) == 3 }},
		{CmdRedo, func() bool { return len(clips(c, "video-1")) == 2 }},
		{CmdAddText, func() bool { return len(clips(c, "text-1")) == 1 }},
		{CmdOpen, func() bool { return h.mediaPicks == 1 }},
		{CmdLoad, func() bool { return h.projectPicks == 1 }},
		{CmdSave, func() bool { return h.savedName != "" }},
		{CmdExport, func() bool { return h.exports == 1 }},
		{CmdSnapshot, func() bool { return h.snapshots == 1 }},
		{CmdZoomIn, func() bool { return c.Geometry().PxPerSec == 75 }},
		{CmdZoomOut, func() bool { return c.Geometry().PxPerSec == 60 }},
		{CmdEnd, func() bool { return c.Playhead() == 20*sec }},
		{CmdStart, func() bool { return c.Playhead() == 0 }},
		{CmdForward, func() bool { return c.Playhead() == 33333 }},
		{CmdForward, func() bool { return c.Playhead() == 66667 }},
		{CmdBack, func() bool { return c.Playhead() == 33333 }},
		{CmdFit, func() bool { return c.Geometry().PxPerSec == 60 }}, // the view never said how wide it is
		{CmdHelp, func() bool { return h.helps == 1 && strings.HasPrefix(c.Status(), "Space plays.") }},
	}
	for _, s := range steps {
		if err := c.Command(s.name); err != nil || !s.ok() {
			t.Fatalf("%s: %v", s.name, err)
		}
	}
	for _, bad := range []string{"", "Play", "format-disk", "play "} {
		if err := c.Command(bad); !errors.Is(err, ErrCommand) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	h.fail = errors.New("no file picker here")
	_ = c.Command(CmdOpen)
	if c.Status() != "No file picker here." {
		t.Fatal(c.Status())
	}
	_ = c.Command(CmdLoad)
	if c.Status() != "No file picker here." {
		t.Fatal(c.Status())
	}
}

func TestChangesAreTargeted(t *testing.T) {
	c, h, _ := loaded(t)
	var got []Change
	c.OnChange(func(what Change) { got = append(got, what) })
	shown := func() int { return len(h.pictures) }
	check := func(name string, want Change, present bool, do func()) {
		t.Helper()
		got = nil
		before := shown()
		do()
		var all Change
		for _, g := range got {
			all |= g
		}
		if all != want {
			t.Errorf("%s: changed %b, want %b", name, all, want)
		}
		if (shown() > before) != present {
			t.Errorf("%s: preview shown again = %v", name, shown() > before)
		}
	}
	check("seek", ChangedPlayhead, true, func() { c.Seek(sec) })
	check("seek to the same time", 0, false, func() { c.Seek(sec) })
	check("select", ChangedSelection, false, func() { c.Select("c2") })
	check("select the same", 0, false, func() { c.Select("c2") })
	check("say", ChangedStatus, false, func() { c.Say("hello") })
	check("zoom", ChangedView, false, func() { c.Zoom(2) })
	check("scroll", ChangedView, false, func() { c.ScrollBy(10) })
	check("mute", ChangedProject|ChangedStatus, true, func() { c.SetMute("audio-1", true) })
	check("play", ChangedTransport, true, c.TogglePlay)
	check("pause", ChangedTransport, true, c.Pause)
	check("failed undo", ChangedStatus, false, func() {
		for c.CanRedo() {
			c.Redo()
		}
		got = nil
		c.Redo()
	})
	check("press on a clip", ChangedSelection, false, func() { c.Press(c.Geometry().X(12*sec)-c.Geometry().Width(c.Geometry().Scroll), laneMid(1)) })
	check("release without moving", ChangedProject, true, c.Release)
	if c.Status() != "Nothing to redo." || h.statuses[len(h.statuses)-1] != "Nothing to redo." {
		t.Fatalf("status %q, host %q", c.Status(), h.statuses[len(h.statuses)-1])
	}
	c.PlacePreview(1, 2, 3, 4)
	if h.rect != [4]float32{1, 2, 3, 4} {
		t.Fatal("preview rect")
	}
}

func TestGeometry(t *testing.T) {
	g := Geometry{PxPerSec: 50, Scroll: 2 * sec}
	if g.T(g.X(7300*ms)) != 7300*ms {
		t.Fatal("X and T are not inverse")
	}
	if g.X(2*sec) != HeaderW || g.Width(2*sec) != 100 || g.Span(100) != 2*sec {
		t.Fatal("scale")
	}
	if (Geometry{}).Span(10) != 0 || (Geometry{Scroll: sec}).T(500) != sec {
		t.Fatal("a geometry without a zoom")
	}
	if got := (Geometry{PxPerSec: 1e-30}).Span(1e30); got != timeline.MaxTime {
		t.Fatalf("span %d", got)
	}
	// The labelled ticks are never closer than 70 units, the small ones
	// divide the space between them evenly, and the labels of ticks less
	// than a second apart can be told apart in tenths.
	for zoom, want := range map[float32][2]timeline.Us{
		10: {10 * sec, 2 * sec}, 70: {sec, sec / 5}, 700: {sec / 10, sec / 50}, MinZoom: {10 * sec, 2 * sec},
		DefaultZoom: {2 * sec, sec / 2}, MaxZoom: {sec / 5, sec / 20}, 0.001: {600 * sec, 120 * sec}, 1: {300 * sec, 60 * sec},
	} {
		if label, tick := RulerTicks(zoom); label != want[0] || tick != want[1] {
			t.Errorf("RulerTicks(%v) = %s, %s; want %s, %s", zoom, label, tick, want[0], want[1])
		}
	}
	for zoom := float32(0.01); zoom <= 2*MaxZoom; zoom *= 1.07 {
		label, tick := RulerTicks(zoom)
		wide := float64(label) * float64(zoom) / float64(sec)
		if tick <= 0 || label%tick != 0 || label/tick < 2 || label/tick > 6 || (wide < 70 && label != 600*sec) {
			t.Fatalf("RulerTicks(%v) = %s, %s: labels %v units apart", zoom, label, tick, wide)
		}
		if label < sec && label%(sec/10) != 0 {
			t.Fatalf("RulerTicks(%v): labels %s apart cannot be told apart in tenths", zoom, label)
		}
	}
	for at, want := range map[timeline.Us]string{65300 * ms: "1:05.3", -4: "0:00.0", 0: "0:00.0", 99 * ms: "0:00.0", 3600 * sec: "60:00.0"} {
		if got := FormatTime(at); got != want {
			t.Errorf("FormatTime(%d) = %q", at, got)
		}
	}
	for at, want := range map[timeline.Us]string{65300 * ms: "01:05.3", -4: "00:00.0", 0: "00:00.0", 10 * sec: "00:10.0", 5999900 * ms: "99:59.9", 6000 * sec: "100:00.0"} {
		if got := FormatClock(at); got != want {
			t.Errorf("FormatClock(%d) = %q", at, got)
		}
	}
	for _, tc := range []struct {
		at, step timeline.Us
		want     string
	}{{65 * sec, sec, "1:05"}, {65300 * ms, 10 * sec, "1:05"}, {65200 * ms, sec / 5, "1:05.2"}, {0, 2 * sec, "0:00"}, {-sec, sec, "0:00"}, {600 * sec, 60 * sec, "10:00"}} {
		if got := FormatRuler(tc.at, tc.step); got != tc.want {
			t.Errorf("FormatRuler(%d, %s) = %q", tc.at, tc.step, got)
		}
	}
	for d, want := range map[timeline.Us]string{0: "0.0s", -sec: "0.0s", 4500 * ms: "4.5s", 4449 * ms: "4.4s", 4450 * ms: "4.5s", 59949 * ms: "59.9s", 59950 * ms: "1:00", 65 * sec: "1:05", 3725 * sec: "62:05"} {
		if got := FormatLength(d); got != want {
			t.Errorf("FormatLength(%d) = %q, want %q", d, got, want)
		}
	}
	if Handled(3*EdgeGrab) || !Handled(3*EdgeGrab+1) {
		t.Fatal("a clip has handles from the width at which a body is left between them")
	}
	if Height(4) <= LaneY(3)+LaneH || LaneAt(LaneY(2)+1, 4) != 2 || LaneAt(LaneY(2)-1, 4) != -1 || LaneAt(LaneY(4)+1, 4) != -1 || LaneAt(0, 4) != -1 {
		t.Fatal("lanes")
	}

	c, _, _ := loaded(t)
	p, g := c.Project(), c.Geometry()
	for _, tc := range []struct {
		name string
		x, y float32
		want Hit
	}{
		{"ruler", g.X(3 * sec), 5, Hit{Kind: HitRuler, T: 3 * sec, Lane: -1}},
		{"header", 10, laneMid(1), Hit{Kind: HitHeader, Track: "video-1", Lane: 1}},
		{"mute mark", HeaderW - 4, laneMid(2), Hit{Kind: HitMute, Track: "audio-1", Lane: 2}},
		{"solo mark", HeaderW - MuteW - 4, laneMid(2), Hit{Kind: HitSolo, Track: "audio-1", Lane: 2}},
		{"name beside the marks", HeaderW - MuteW - SoloW - 2, laneMid(2), Hit{Kind: HitHeader, Track: "audio-1", Lane: 2}},
		{"a text track has a visibility mark", HeaderW - 4, laneMid(0), Hit{Kind: HitMute, Track: "text-1"}},
		{"a text track has no solo mark", HeaderW - MuteW - 4, laneMid(0), Hit{Kind: HitHeader, Track: "text-1"}},
		{"the corner above the headers", 10, 5, Hit{Lane: -1}},
		{"above", g.X(sec), -3, Hit{T: sec, Lane: -1}},
		{"between lanes", g.X(sec), LaneY(2) - 2, Hit{T: sec, Lane: -1}},
		{"body", g.X(5 * sec), laneMid(1), Hit{Kind: HitClip, Clip: "c2", Track: "video-1", Lane: 1, T: 5 * sec}},
		{"head", g.X(0) + 3, laneMid(1), Hit{Kind: HitHead, Clip: "c2", Track: "video-1", Lane: 1, T: 50 * ms}},
		{"tail", g.X(15*sec) - 3, laneMid(1), Hit{Kind: HitTail, Clip: "c6", Track: "video-1", Lane: 1, T: 15*sec - 50*ms}},
		{"empty lane", g.X(17 * sec), laneMid(1), Hit{Kind: HitLane, Track: "video-1", Lane: 1, T: 17 * sec}},
		{"audio", g.X(17 * sec), laneMid(2), Hit{Kind: HitClip, Clip: "c4", Track: "audio-1", Lane: 2, T: 17 * sec}},
		{"text lane", g.X(sec), laneMid(0), Hit{Kind: HitLane, Track: "text-1", T: sec}},
	} {
		if got := g.Hit(p, tc.x, tc.y); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
	// a clip too narrow for handles moves as a whole
	far := Geometry{PxPerSec: MinZoom}
	short, _, _ := timeline.New("s").AddText("text-1", 0, sec, timeline.Overlay{Text: "t"})
	if got := far.Hit(short, far.X(0)+1, laneMid(0)); got.Kind != HitClip {
		t.Fatalf("%+v", got)
	}
	// of two overlapping texts the later one is on top
	two, _, _ := short.AddText("text-1", sec/2, sec, timeline.Overlay{Text: "u"})
	wide := Geometry{PxPerSec: 200}
	if got := wide.Hit(two, wide.X(750*ms), laneMid(0)); got.Clip != two.Tracks[0].Clips[1].ID {
		t.Fatalf("%+v", got)
	}
}

func TestFriendlyAndSentence(t *testing.T) {
	c, _, _ := fresh(t)
	for _, err := range []error{timeline.ErrOverlap, timeline.ErrWrongTrack, timeline.ErrTooMany, timeline.ErrOutOfRange, timeline.ErrNotFound, timeline.ErrLastTrack, errors.New("x")} {
		if s := c.friendly(fmt.Errorf("wrapped: %w", err)); s == "" || !strings.HasSuffix(s, ".") {
			t.Errorf("%v: %q", err, s)
		}
	}
	for in, want := range map[string]string{"": "That did not work.", "disk full": "Disk full.", "Already fine.": "Already fine.", "it failed (code 3)": "It failed (code 3)", "éa": "éa."} {
		if got := c.sentence(errors.New(in)); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if c.whyNot(timeline.ErrTooMany) != "the project is full" {
		t.Fatal("whyNot")
	}
}

// The host is told which commands would do something, when that changes
// and only then. It starts with none, which is what an empty editor has.
// What is done on the timeline, cutting and deleting, the state tells.
func TestToolbarSaysWhatCanBeDone(t *testing.T) {
	c, h, _ := fresh(t)
	c.Seek(sec)
	c.Select("")
	c.Zoom(2)
	c.Say("hello")
	if len(h.toolbars) != 0 || c.Toolbar() != (Toolbar{}) {
		t.Fatalf("an empty editor told its host %+v", h.toolbars)
	}
	now := func(want Toolbar, split, del bool, what string) {
		t.Helper()
		if len(h.toolbars) == 0 || h.toolbars[len(h.toolbars)-1] != want || c.Toolbar() != want {
			t.Fatalf("%s: the host was told %+v, the editor says %+v, want %+v", what, h.toolbars, c.Toolbar(), want)
		}
		if s := c.State(); s.CanUndo != c.CanUndo() || s.CanRedo != c.CanRedo() || s.CanSplit != split || s.CanDelete != del ||
			c.CanSplit() != split || c.CanDelete() != del {
			t.Fatalf("%s: the state says %+v", what, s)
		}
	}
	c.ImportAssets([]Media{clipMP4, talkMP3, picPNG})
	now(Toolbar{CanUndo: true}, false, true, "an import, which selects its last clip")
	c.Seek(3 * sec)
	now(Toolbar{CanUndo: true}, true, true, "the playhead inside a clip")
	told := len(h.toolbars)
	c.Seek(4 * sec)
	c.Zoom(2)
	c.Say("nothing new")
	c.SetVolume("audio-1", 0.5)
	c.Select("")
	if len(h.toolbars) != told {
		t.Fatalf("told again with nothing new: %+v", h.toolbars[told:])
	}
	now(Toolbar{CanUndo: true}, true, false, "nothing selected")
	// Too near the end of a clip for both parts to last: Split says so, and
	// is not on offer.
	c.Seek(timeline.MinClip / 2)
	now(Toolbar{CanUndo: true}, false, false, "the playhead at the very start of the clips")
	c.SplitAtPlayhead()
	if !strings.HasPrefix(c.Status(), "Too close to the clip's edge") {
		t.Fatal(c.Status())
	}
	c.Seek(20 * sec)
	c.Seek(3 * sec)
	c.Undo()
	c.Undo()
	now(Toolbar{CanRedo: true}, false, false, "everything undone")
	c.Redo()
	c.Redo()
	c.Select("c2")
	now(Toolbar{CanUndo: true}, false, true, "redone: the playhead went to the start of the film that came back")
	c.Seek(3 * sec)
	now(Toolbar{CanUndo: true}, true, true, "inside the selected clip")
	// While an export runs nothing can be done, and the buttons say so.
	s, err := c.ExportBegin()
	if err != nil {
		t.Fatal(err)
	}
	now(Toolbar{}, false, false, "exporting")
	c.ExportEnd(s.ID())
	now(Toolbar{CanUndo: true}, true, true, "the export ended")
	for i := 1; i < len(h.toolbars); i++ {
		if h.toolbars[i] == h.toolbars[i-1] {
			t.Fatalf("told the same twice in a row: %+v", h.toolbars)
		}
	}
	if s := c.State(); s.Width != 1280 || s.Height != 720 || s.FPS != 30 {
		t.Fatalf("the state has the film as %d by %d at %v frames a second", s.Width, s.Height, s.FPS)
	}
}

// The film is 30 frames a second: a frame lasts a thirtieth of one.
func TestKeysStepByFramesAndSeconds(t *testing.T) {
	c, _, _ := loaded(t)
	at := func(want timeline.Us, what string) {
		t.Helper()
		if c.Playhead() != want {
			t.Fatalf("%s: the playhead is at %d, want %d", what, c.Playhead(), want)
		}
	}
	c.StepFrames(1)
	at(33333, "one frame on")
	c.StepFrames(2)
	at(100000, "two more")
	c.StepFrames(-1)
	at(66667, "one back")
	c.Seek(50000) // inside the second frame
	c.StepFrames(-1)
	at(33333, "back from inside a frame goes to its start")
	c.StepFrames(-1)
	at(0, "and then to the frame before")
	c.StepFrames(-1)
	at(0, "there is no frame before the first")
	c.Seek(50000)
	c.StepFrames(1)
	at(66667, "on from inside a frame goes to the next")
	c.End()
	at(20*sec, "End")
	c.StepFrames(1)
	at(20*sec, "there is no frame after the end")
	c.StepFrames(-1)
	at(19966667, "the last frame")
	c.Step(-sec)
	at(18966667, "a second back")
	c.Step(5 * sec)
	at(20*sec, "a jump stops at the end")
	c.Home()
	at(0, "Home")
	c.Step(-sec)
	at(0, "a jump stops at the start")

	e, _, _ := fresh(t)
	e.StepFrames(1)
	e.End()
	e.Step(sec)
	if e.Playhead() != 0 {
		t.Fatal("the playhead left an empty film")
	}
}

func TestFitShowsTheWholeFilm(t *testing.T) {
	c, _, _ := loaded(t) // 20 s of film
	const view = HeaderW + 600 + FitPad
	c.Zoom(4)
	c.Seek(18 * sec)
	c.ScrollBy(500)
	c.SetViewport(view)
	c.SetViewport(0) // not a width: the last one stands
	c.SetViewport(-5)
	c.Fit()
	if g := c.Geometry(); g.PxPerSec != 30 || g.Scroll != 0 || g.X(20*sec) != view-FitPad {
		t.Fatalf("fit: %+v, the end at %v of %v", g, g.X(20*sec), view)
	}
	// Short and long films stay within the zoom's limits.
	c.Undo()
	c.Fit()
	if g := c.Geometry(); g.PxPerSec != DefaultZoom || c.Project().Duration() != 0 {
		t.Fatalf("an empty film: %+v", g)
	}
	c.AddText("x", 0, 0) // 3 s
	c.Fit()
	if g := c.Geometry(); g.PxPerSec != 200 {
		t.Fatalf("a short film: %+v", g)
	}
	c.SetViewport(HeaderW + 4000)
	c.Fit()
	if g := c.Geometry(); g.PxPerSec != MaxZoom {
		t.Fatalf("zoomed in beyond the limit: %+v", g)
	}
	c.SetViewport(HeaderW + 10)
	c.Fit()
	if g := c.Geometry(); g.PxPerSec != DefaultZoom {
		t.Fatalf("a view with no room: %+v", g)
	}
	c.SetViewport(HeaderW + FitPad + 12)
	c.Fit()
	if g := c.Geometry(); g.PxPerSec != MinZoom {
		t.Fatalf("zoomed out beyond the limit: %+v", g)
	}

	// The first clips of a film are shown whole if they are longer than the
	// view; the zoom is never raised for them, and later clips leave it.
	long, _, _ := fresh(t)
	long.SetViewport(view)
	long.ImportAssets([]Media{talkMP3})
	if g := long.Geometry(); g.PxPerSec != 30 {
		t.Fatalf("a long first clip: %+v", g)
	}
	short, _, _ := fresh(t)
	short.SetViewport(view)
	short.ImportAssets([]Media{picPNG}) // 5 s
	if g := short.Geometry(); g.PxPerSec != DefaultZoom {
		t.Fatalf("a short first clip: %+v", g)
	}
	short.ImportAssets([]Media{talkMP3})
	if g := short.Geometry(); g.PxPerSec != DefaultZoom {
		t.Fatalf("a later clip changed the zoom: %+v", g)
	}
	// An opened project shows whole too.
	l, lh, _ := loaded(t)
	l.Save()
	short.Zoom(4)
	if err := short.LoadProject(lh.saved); err != nil {
		t.Fatal(err)
	}
	if g := short.Geometry(); g.PxPerSec != 30 || g.Scroll != 0 {
		t.Fatalf("an opened project: %+v", g)
	}
}

func TestTimelineKeepsThePlayheadInSight(t *testing.T) {
	c, _, k := loaded(t) // 20 s of film
	const view = HeaderW + 600
	c.SetViewport(view)
	c.Zoom(2) // 120 units a second: 5 s show
	pad := float32(FollowPad)
	c.TogglePlay()
	for i := range 12 {
		k.tick(sec)
		g := c.Geometry()
		if x := g.X(c.Playhead()); x > view-pad+0.01 || x < HeaderW {
			t.Fatalf("after %d s the playhead is drawn at %v of %v", i+1, x, view)
		}
		if g.Scroll == 0 != (i < 4) { // the view starts to move when the playhead comes to the pad
			t.Fatalf("after %d s the view is at %s", i+1, g.Scroll)
		}
	}
	// It moves by as much as the playhead does: smoothly.
	before := c.Geometry().Scroll
	k.tick(33 * ms)
	if got := c.Geometry().Scroll - before; got != 33*ms {
		t.Fatalf("the view moved by %s for a tick of 33 ms", got)
	}
	// Scrolled away by hand, the view is left where the user put it.
	c.ScrollBy(-900)
	away := c.Geometry().Scroll
	k.tick(sec)
	if c.Geometry().Scroll != away {
		t.Fatal("the view was pulled back to the playhead")
	}
	c.Pause()

	// A key that moves the playhead out of sight brings the view along.
	c.Home()
	if g := c.Geometry(); g.Scroll != 0 || c.Playhead() != 0 {
		t.Fatalf("Home: %+v", g)
	}
	c.End()
	if g := c.Geometry(); g.X(20*sec) != view-pad {
		t.Fatalf("End: the playhead is drawn at %v of %v", g.X(20*sec), view)
	}
	end := c.Geometry().Scroll
	c.Step(-sec) // still in sight: the view stays
	if c.Geometry().Scroll != end {
		t.Fatal("the view moved for a playhead in sight")
	}
	c.ScrollBy(1e6)
	c.StepFrames(-1)
	if g := c.Geometry(); !c.visible(c.Playhead()) || g.X(c.Playhead()) != HeaderW+pad {
		t.Fatalf("a step back from out of sight on the left: %+v", g)
	}
	c.ScrollBy(-1e6)
	c.Step(-sec)
	if g := c.Geometry(); !c.visible(c.Playhead()) || g.X(c.Playhead()) != view-pad {
		t.Fatalf("a jump from out of sight on the right: %+v", g)
	}
	// Zooming is about the playhead in sight, else about the middle.
	c.Home()
	c.Seek(2 * sec)
	x := c.Geometry().X(2 * sec)
	c.Zoom(2)
	if got := c.Geometry().X(2 * sec); got != x {
		t.Fatalf("zoom moved the playhead from %v to %v", x, got)
	}
	c.Zoom(0.5)
	c.ScrollBy(120 * 10) // the playhead is far to the left
	mid := c.Geometry().T(HeaderW + 300)
	c.Zoom(2)
	if got := c.Geometry().T(HeaderW + 300); got != mid {
		t.Fatalf("zoom about the middle: %s became %s", mid, got)
	}
	// Playing from out of sight shows the playhead first.
	c.TogglePlay()
	if !c.visible(c.Playhead()) {
		t.Fatal("the film plays out of sight")
	}
}

func TestSnapGuide(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry() // 60 units a second
	guide := func(want timeline.Us, on bool, what string) {
		t.Helper()
		if at, ok := c.SnapGuide(); ok != on || (on && at != want) {
			t.Fatalf("%s: guide at %s, %v; want %s, %v", what, at, ok, want, on)
		}
	}
	guide(0, false, "no drag")
	if _, ok := c.Drag(); ok {
		t.Fatal("a drag before a press")
	}
	c.Seek(17 * sec)
	c.Press(g.X(12*sec), laneMid(1)) // the image, 10 s to 15 s
	guide(0, false, "pressed, not moved")
	if kind, ok := c.Drag(); !ok || kind != HitClip {
		t.Fatalf("drag %v, %v", kind, ok)
	}
	c.Move(g.X(14*sec)-3, laneMid(1)) // its end comes 3 units short of the playhead
	guide(17*sec, true, "the end at the playhead")
	if got := clips(c, "video-1")[1].End(); got != 17*sec {
		t.Fatalf("snapped to %s", got)
	}
	c.Move(g.X(13*sec), laneMid(1))
	guide(0, false, "moved away")
	c.Move(g.X(14*sec)+2, laneMid(1))
	guide(17*sec, true, "and back")
	c.Release()
	guide(0, false, "released")
	c.Undo()

	// Where it would snap to there is no room: no guide is shown, the clip
	// stays where it last fitted, and the user is told why.
	c.Say("")
	c.Press(g.X(12*sec), laneMid(1))
	c.Move(g.X(7*sec)+2, laneMid(1)) // its end 2 units from the end of the video before it
	guide(0, false, "snapped into another clip")
	c.Release()
	if got := clips(c, "video-1")[1].Start; got != 10*sec || c.Status() != "No room for the clip there: it stays where it last fitted." {
		t.Fatalf("the image is at %s: %q", got, c.Status())
	}
	c.Say("")
	c.Press(g.X(12*sec), laneMid(1))
	c.Move(g.X(7*sec), laneMid(1))
	c.Move(g.X(13*sec), laneMid(1)) // back to where there is room
	c.Release()
	if got := clips(c, "video-1")[1].Start; got != 11*sec || c.Status() != "" {
		t.Fatalf("the image is at %s: %q", got, c.Status())
	}
	c.Undo()

	// An edge that is trimmed snaps too: the head of the image to the playhead.
	c.Seek(12 * sec)
	c.Press(g.X(10*sec)+2, laneMid(1))
	if kind, _ := c.Drag(); kind != HitHead {
		t.Fatalf("drag %v", kind)
	}
	c.Move(g.X(12*sec)+6, laneMid(1))
	guide(12*sec, true, "the head at the playhead")
	c.Release()
	if cl := clips(c, "video-1")[1]; cl.Start != 12*sec || cl.End() != 15*sec {
		t.Fatalf("%+v", cl)
	}
}

// An edge follows the pointer as far as the clip can be trimmed, and stops
// there: it does not stay behind where the pointer last was in range.
func TestTrimStopsAtItsLimit(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	video := func() timeline.Clip { return clips(c, "video-1")[0] }
	// The tail of the video back to 4 s, then far beyond its source in one move.
	c.Press(g.X(10*sec)-2, laneMid(1))
	c.Move(g.X(4*sec)-2, laneMid(1))
	c.Move(g.X(40*sec), laneMid(1))
	if v := video(); v.Duration != 10*sec {
		t.Fatalf("the tail stopped at %s of a 10 s source", v.Duration)
	}
	// Short of nothing: the clip keeps its least length.
	c.Move(g.X(-30*sec), laneMid(1))
	if v := video(); v.Duration != timeline.MinClip {
		t.Fatalf("the tail stopped at %s", v.Duration)
	}
	c.Move(g.X(6*sec)-2, laneMid(1))
	c.Release()
	if v := video(); v.Duration != 6*sec || c.Status() == "No room for the clip there: it stays where it last fitted." {
		t.Fatalf("%+v %q", v, c.Status())
	}
	// The head of the image stops at the end of the video before it (6 s is
	// free now, but an image has no neighbour nearer than that).
	c.Press(g.X(10*sec)+2, laneMid(1))
	c.Move(g.X(0), laneMid(1))
	if im := clips(c, "video-1")[1]; im.Start != 6*sec || im.End() != 15*sec {
		t.Fatalf("the head of the image: %+v", im)
	}
	c.Release()
	c.Undo()
	// At its limit, an edge does not claim to have snapped to what lies
	// beyond: the playhead is 3 units after the end of the video's source.
	c.Seek(10*sec + 50*ms)
	c.Press(g.X(6*sec)-2, laneMid(1))
	c.Move(g.X(10*sec)+1, laneMid(1))
	if _, ok := c.SnapGuide(); ok || video().Duration != 10*sec {
		t.Fatalf("%+v", video())
	}
	c.CancelPointer()
	// Text stops at the start of the film.
	c.Seek(2 * sec)
	c.AddText("x", 0, 0)
	c.Press(g.X(2*sec)+2, laneMid(0))
	c.Move(g.X(-9*sec), laneMid(0))
	c.Release()
	if tx := clips(c, "text-1")[0]; tx.Start != 0 || tx.End() != 5*sec {
		t.Fatalf("the head of the text: %+v", tx)
	}
}

func TestEscape(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	c.Press(g.X(12*sec), laneMid(1))
	c.Move(g.X(14*sec), laneMid(1))
	undo := c.CanRedo()
	c.Escape()
	if c.Dragging() || clips(c, "video-1")[1].Start != 10*sec || c.Selected() != "c6" {
		t.Fatalf("escape of a drag: %+v, %q selected", clips(c, "video-1"), c.Selected())
	}
	// The pointer is still down: what it does until it is let go is nothing.
	c.Move(g.X(16*sec), laneMid(1))
	c.Release()
	if clips(c, "video-1")[1].Start != 10*sec || c.CanRedo() != undo {
		t.Fatal("a dropped drag still moved the clip")
	}
	c.Escape()
	if c.Selected() != "" {
		t.Fatal("escape with no drag deselects")
	}
	c.Escape() // nothing to take back: nothing happens
	// A press that moves the playhead is dropped too.
	c.Press(g.X(3*sec), 5)
	c.Move(g.X(4*sec), 5)
	c.Escape()
	c.Move(g.X(9*sec), 5)
	if c.Playhead() != 4*sec {
		t.Fatalf("the playhead followed a dropped press to %s", c.Playhead())
	}
}

func TestRemoveAsset(t *testing.T) {
	c, h, _ := loaded(t)
	c.AddToTimeline("a1", timeline.TrackVideo) // no room at the playhead: a second clip of the video, 15 s to 25 s
	second := c.Selected()
	c.Seek(24 * sec)
	steps := 0
	for c.CanUndo() {
		c.Undo()
		steps++
	}
	for c.CanRedo() {
		c.Redo()
	}
	c.Select(second)
	c.Seek(24 * sec)

	c.RemoveAsset("a1")
	p := c.Project()
	if _, ok := p.Asset("a1"); ok || len(p.Assets) != 2 || len(clips(c, "video-1")) != 1 || clips(c, "video-1")[0].ID != "c6" {
		t.Fatalf("after the removal: %+v", p)
	}
	if c.Selected() != "" || c.Playhead() != 20*sec || c.Status() != "Removed clip.mp4 and its 2 clips. Undo brings them back." {
		t.Fatalf("selected %q, playhead %s, %q", c.Selected(), c.Playhead(), c.Status())
	}
	if !c.Bound("a1") || h.bound["a1"] != "k1" || len(c.Missing()) != 0 {
		t.Fatal("the file was let go: undo could not bring the picture back")
	}
	c.Undo() // one step
	if p := c.Project(); len(p.Assets) != 3 || len(clips(c, "video-1")) != 3 || !c.Bound("a1") || len(c.Missing()) != 0 {
		t.Fatalf("after undo: %+v", p)
	}
	n := 0
	for c.CanUndo() {
		c.Undo()
		n++
	}
	if n != steps {
		t.Fatalf("%d steps to undo, want %d", n, steps)
	}
	for c.CanRedo() {
		c.Redo()
	}

	// A clip of another file stays selected.
	c.Select("c4")
	c.RemoveAsset("a5")
	if c.Selected() != "c4" || c.Status() != "Removed pic.png and its clip. Undo brings them back." {
		t.Fatalf("%q %q", c.Selected(), c.Status())
	}
	c.DeleteSelected()
	c.RemoveAsset("a3")
	if c.Status() != "Removed talk.mp3. Undo brings it back." {
		t.Fatal(c.Status())
	}
	before := c.Project()
	for _, id := range []string{"a3", "", "nope"} {
		c.RemoveAsset(id)
		if c.Status() != "That is no longer in the project." || !reflect.DeepEqual(before, c.Project()) {
			t.Fatalf("RemoveAsset(%q): %q", id, c.Status())
		}
	}
}

func TestFormat(t *testing.T) {
	c, h, _ := loaded(t)
	if c.Format() != 1 || Formats()[c.Format()].Name != "720p 16:9" {
		t.Fatalf("a new film is format %d", c.Format())
	}
	seen := map[string]bool{}
	for i, f := range Formats() {
		// H.264 takes even sizes only.
		if f.Width%2 != 0 || f.Height%2 != 0 || f.Width > 1920 || f.Height > 1920 || f.Name == "" || seen[f.Name] {
			t.Fatalf("format %d: %+v", i, f)
		}
		seen[f.Name] = true
		c.SetFormat(f.Width, f.Height)
		if p := c.Project(); p.Width != f.Width || p.Height != f.Height || c.Format() != i || h.last().Width != f.Width || h.last().Height != f.Height {
			t.Fatalf("SetFormat(%+v): %d by %d, format %d, shown as %d by %d", f, p.Width, p.Height, c.Format(), h.last().Width, h.last().Height)
		}
	}
	for _, name := range []string{"1080p 16:9", "720p 16:9", "Vertical 9:16", "Square 1:1", "Portrait 4:5"} {
		if !seen[name] {
			t.Errorf("no format named %q", name)
		}
	}
	Formats()[0].Width = 7 // what is handed out is the caller's to change
	if Formats()[0].Width != 1920 {
		t.Fatal("a caller changed the formats on offer")
	}
	c.SetFormat(1080, 1920)
	if c.Status() != "The video is now Vertical 9:16, 1080 × 1920." {
		t.Fatal(c.Status())
	}
	// The size it has is no change, and no step of history.
	c.Say("")
	c.SetFormat(1080, 1920)
	c.Undo()
	if p := c.Project(); p.Width != 1080 || p.Height != 1350 || c.Status() != "" {
		t.Fatalf("one undo: %d by %d, %q", p.Width, p.Height, c.Status())
	}
	// Only the sizes on offer are taken.
	for _, size := range [][2]int{{0, 0}, {1000, 1000}, {1920, 1920}, {1080, 1921}, {-1280, 720}, {1 << 20, 1 << 20}} {
		c.SetFormat(size[0], size[1])
		if p := c.Project(); p.Width != 1080 || p.Height != 1350 || !strings.HasSuffix(c.Status(), "is not a video size on offer.") {
			t.Fatalf("SetFormat(%v): %d by %d, %q", size, p.Width, p.Height, c.Status())
		}
	}
	// A project file may hold any size: it is none of those on offer.
	odd, err := timeline.New("odd").SetFrame(640, 362)
	if err != nil {
		t.Fatal(err)
	}
	if o := NewController(newFake(), &manual{}, odd); o.Format() != -1 {
		t.Fatalf("640 by 362 is format %d", o.Format())
	}
}

func TestClipTransformUndoRedo(t *testing.T) {
	c, h, _ := loaded(t)
	v := clips(c, "video-1")[0]
	img := clips(c, "video-1")[1]
	aud := clips(c, "audio-1")[0]
	if !c.Visual(v) || !c.Visual(img) || c.Visual(aud) {
		t.Fatalf("Visual: video=%v image=%v audio=%v", c.Visual(v), c.Visual(img), c.Visual(aud))
	}

	c.SetClipScale(v.ID, timeline.ScaleFill)
	if _, cl, _ := c.Project().FindClip(v.ID); cl.Transform.Scale != timeline.ScaleFill || c.Status() != "Clip set to fill the frame." {
		t.Fatalf("fill: %+v %q", cl.Transform, c.Status())
	}
	// Setting the same scale is a no-op.
	c.Say("")
	c.SetClipScale(v.ID, timeline.ScaleFill)
	if c.Status() != "" {
		t.Fatalf("no-op scale said %q", c.Status())
	}

	c.RotateClip(v.ID, false)
	if _, cl, _ := c.Project().FindClip(v.ID); cl.Transform.Rotation != 90 || c.Status() != "Clip rotated to 90°." {
		t.Fatalf("rot cw: %+v %q", cl.Transform, c.Status())
	}
	c.RotateClip(v.ID, true)
	if _, cl, _ := c.Project().FindClip(v.ID); cl.Transform.Rotation != 0 || c.Status() != "Clip rotated to 0°." {
		t.Fatalf("rot ccw: %+v %q", cl.Transform, c.Status())
	}
	c.RotateClip(v.ID, true)
	if _, cl, _ := c.Project().FindClip(v.ID); cl.Transform.Rotation != 270 || c.Status() != "Clip rotated to 270°." {
		t.Fatalf("rot ccw wrap: %+v %q", cl.Transform, c.Status())
	}

	c.FlipClip(v.ID, false)
	if _, cl, _ := c.Project().FindClip(v.ID); !cl.Transform.FlipH || c.Status() != "Clip flipped horizontally." {
		t.Fatalf("flip h: %+v %q", cl.Transform, c.Status())
	}
	c.FlipClip(v.ID, true)
	if _, cl, _ := c.Project().FindClip(v.ID); !cl.Transform.FlipV || c.Status() != "Clip flipped vertically." {
		t.Fatalf("flip v: %+v %q", cl.Transform, c.Status())
	}
	// Live preview frame carries the updated transform and matrix.
	c.Seek(sec)
	want := timeline.Transform{Scale: timeline.ScaleFill, Rotation: 270, FlipH: true, FlipV: true}
	if fv := h.last().Frame.Videos; len(fv) != 1 || fv[0].Transform != want || fv[0].Matrix == nil {
		t.Fatalf("preview frame: %+v", fv)
	}

	// Clearing flips and resetting transform.
	c.FlipClip(v.ID, false)
	if c.Status() != "Horizontal flip cleared." {
		t.Fatalf("clear flip h: %q", c.Status())
	}
	c.FlipClip(v.ID, true)
	if c.Status() != "Vertical flip cleared." {
		t.Fatalf("clear flip v: %q", c.Status())
	}
	c.ResetTransform(v.ID)
	if _, cl, _ := c.Project().FindClip(v.ID); !cl.Transform.IsZero() || c.Status() != "Transform reset." {
		t.Fatalf("reset: %+v %q", cl.Transform, c.Status())
	}
	// Reset on default transform is a no-op.
	c.Say("")
	c.ResetTransform(v.ID)
	if c.Status() != "" {
		t.Fatalf("no-op reset said %q", c.Status())
	}
	// Undo brings back the pre-reset transform.
	c.Undo()
	if _, cl, _ := c.Project().FindClip(v.ID); cl.Transform != (timeline.Transform{Scale: timeline.ScaleFill, Rotation: 270}) {
		t.Fatalf("undo reset: %+v", cl.Transform)
	}
	c.Redo()
	if _, cl, _ := c.Project().FindClip(v.ID); !cl.Transform.IsZero() {
		t.Fatalf("redo reset: %+v", cl.Transform)
	}

	// Audio clip cannot be transformed.
	c.RotateClip(aud.ID, false)
	if c.Status() != "That media does not fit this track." {
		t.Fatalf("audio clip rotate: %q", c.Status())
	}
	// Locked while exporting.
	if _, err := c.ExportBegin(); err != nil {
		t.Fatal(err)
	}
	c.SetClipScale(v.ID, timeline.ScaleFill)
	if _, cl, _ := c.Project().FindClip(v.ID); !cl.Transform.IsZero() {
		t.Fatal("transform changed during export")
	}
}

func TestClipColorAndPiPUndoRedo(t *testing.T) {
	c, h, _ := loaded(t)
	v := clips(c, "video-1")[0]
	aud := clips(c, "audio-1")[0]

	// Color slider drag coalesces into one undo step until EndEdit.
	c.SetClipColor(v.ID, timeline.Color{Brightness: 10})
	c.SetClipColor(v.ID, timeline.Color{Brightness: 25, Contrast: -15, Saturation: -100})
	c.EndEdit()
	wantCol := timeline.Color{Brightness: 25, Contrast: -15, Saturation: -100}
	if _, cl, _ := c.Project().FindClip(v.ID); cl.Color != wantCol {
		t.Fatalf("color after drag: %+v", cl.Color)
	}
	c.Seek(sec)
	if fv := h.last().Frame.Videos; len(fv) != 1 || fv[0].Color != wantCol {
		t.Fatalf("preview frame color: %+v", fv)
	}
	// Reset color is one undo step.
	c.ResetColor(v.ID)
	if _, cl, _ := c.Project().FindClip(v.ID); !cl.Color.IsZero() || c.Status() != "Color reset." {
		t.Fatalf("after ResetColor: %+v %q", cl.Color, c.Status())
	}
	// Resetting neutral color is a no-op.
	c.Say("")
	c.ResetColor(v.ID)
	if c.Status() != "" {
		t.Fatalf("no-op ResetColor said %q", c.Status())
	}
	c.Undo()
	if _, cl, _ := c.Project().FindClip(v.ID); cl.Color != wantCol {
		t.Fatalf("undo ResetColor: %+v", cl.Color)
	}
	c.Undo()
	if _, cl, _ := c.Project().FindClip(v.ID); !cl.Color.IsZero() {
		t.Fatalf("undo coalesced color drag: %+v", cl.Color)
	}
	c.Redo()
	if _, cl, _ := c.Project().FindClip(v.ID); cl.Color != wantCol {
		t.Fatalf("redo color drag: %+v", cl.Color)
	}

	// PiP corner presets and coalesced size slider.
	c.SetClipPiPPreset(v.ID, timeline.PiPBR)
	if _, cl, _ := c.Project().FindClip(v.ID); !cl.Transform.IsPiP() || cl.Transform.PosX != 1 || cl.Transform.PosY != 1 || c.Status() != "Picture-in-picture moved to bottom-right." {
		t.Fatalf("PiPBR: %+v %q", cl.Transform, c.Status())
	}
	if fv := h.last().Frame.Videos; len(fv) != 1 || fv[0].Rect == nil {
		t.Fatalf("preview frame PiP rect missing: %+v", fv)
	}
	// Resizing PiP coalesces into one undo step, and switching corners keeps custom size.
	c.SetClipPiPSize(v.ID, 0.40)
	c.SetClipPiPSize(v.ID, 0.50)
	c.EndEdit()
	c.SetClipPiPPreset(v.ID, timeline.PiPTL)
	if _, cl, _ := c.Project().FindClip(v.ID); cl.Transform.Size != 0.50 || cl.Transform.PosX != -1 || cl.Transform.PosY != -1 || c.Status() != "Picture-in-picture moved to top-left." {
		t.Fatalf("PiPTL keeping 0.50: %+v %q", cl.Transform, c.Status())
	}
	// ResetTransform clears PiP along with Scale/Rotate/Flip in one step.
	c.RotateClip(v.ID, false)
	c.ResetTransform(v.ID)
	if _, cl, _ := c.Project().FindClip(v.ID); !cl.Transform.IsZero() || c.Status() != "Transform reset." {
		t.Fatalf("ResetTransform with PiP: %+v %q", cl.Transform, c.Status())
	}
	c.Undo()
	if _, cl, _ := c.Project().FindClip(v.ID); cl.Transform.Rotation != 90 || cl.Transform.Size != 0.50 || cl.Transform.PosX != -1 {
		t.Fatalf("undo ResetTransform: %+v", cl.Transform)
	}

	// Audio clip cannot receive color or PiP.
	c.SetClipColor(aud.ID, timeline.Color{Saturation: -100})
	if c.Status() != "That media does not fit this track." {
		t.Fatalf("audio color status: %q", c.Status())
	}
	c.SetClipPiPPreset(aud.ID, timeline.PiPBR)
	if c.Status() != "That media does not fit this track." {
		t.Fatalf("audio PiP status: %q", c.Status())
	}
}

func TestHelp(t *testing.T) {
	c, h, _ := fresh(t)
	h.hasHelp = true
	c.Say("as it was")
	c.Help()
	if h.helps != 1 || c.Status() != "as it was" {
		t.Fatalf("a host with a list of the shortcuts: %d, %q", h.helps, c.Status())
	}
	h.hasHelp = false
	c.Help()
	if h.helps != 2 || !strings.HasPrefix(c.Status(), "Space plays.") {
		t.Fatalf("a host without one: %q", c.Status())
	}
}

// The picture says when there is no film to show, so that the host leaves
// the preview's place to the view, which says what to do about it.
func TestPictureSaysWhenTheFilmIsEmpty(t *testing.T) {
	c, h, _ := loaded(t)
	if h.last().Empty {
		t.Fatal("a film with clips is shown as empty")
	}
	c.Undo()
	if !h.last().Empty || c.Project().Duration() != 0 {
		t.Fatalf("an empty film: %+v", h.last())
	}
	c.Redo()
	if h.last().Empty {
		t.Fatal("the film came back, the picture did not")
	}
}
