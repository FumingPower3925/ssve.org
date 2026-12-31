package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

const sec = timeline.Second

// host is a Host that keeps what a test looks at.
type host struct {
	rect               [4]float32
	saved              []byte
	picks, exports     int
	presented, resets  int
	helps              int
	status             string
	bound              map[string]string
	lastPictureVideos  int
	lastPicturePlaying bool
	toolbar            editor.Toolbar
}

func (h *host) Present(p editor.Picture) {
	h.presented++
	h.lastPictureVideos, h.lastPicturePlaying = len(p.Frame.Videos), p.Playing
}
func (h *host) PlacePreview(x, y, w, ht float32) { h.rect = [4]float32{x, y, w, ht} }
func (h *host) Bind(id, key string) {
	if h.bound == nil {
		h.bound = map[string]string{}
	}
	h.bound[id] = key
}
func (h *host) Reset()                   { h.resets++ }
func (h *host) PickMedia() error         { h.picks++; return nil }
func (h *host) PickProject() error       { h.picks++; return nil }
func (h *host) Export() error            { h.exports++; return nil }
func (h *host) Status(msg string)        { h.status = msg }
func (h *host) Toolbar(t editor.Toolbar) { h.toolbar = t }
func (h *host) Help() bool               { h.helps++; return true }
func (h *host) SaveFile(_, _ string, data []byte) error {
	h.saved = data
	return nil
}

// clock never ticks by itself.
type clock struct{ tick func(timeline.Us) }

func (k *clock) Start(tick func(timeline.Us)) func() {
	k.tick = tick
	return func() {}
}

var (
	video = editor.Media{Key: "k1", Name: "holiday.mp4", Kind: timeline.AssetVideo, Duration: 6 * sec, Width: 1280, Height: 720, Hash: "s1:aa"}
	song  = editor.Media{Key: "k2", Name: "song.mp3", Kind: timeline.AssetAudio, Duration: 8 * sec, Hash: "s1:bb"}
)

// window opens the editor in a test window of 1280 by 800.
func window(t *testing.T, o Options, media ...editor.Media) (*gui.Tester, *editor.Controller, *host) {
	t.Helper()
	h := &host{}
	c := editor.NewController(h, &clock{}, timeline.New("Untitled"))
	t.Cleanup(c.Pause)
	if len(media) > 0 {
		c.ImportAssets(media)
	}
	tt := gui.NewTester(View(c, o), 1280, 800)
	t.Cleanup(tt.Close)
	return tt, c, h
}

func clips(c *editor.Controller, track string) []timeline.Clip {
	tr, _ := c.Project().Track(track)
	return tr.Clips
}

// named is what assistive technology is told of the element named so.
func named(t *testing.T, tt *gui.Tester, name string) gui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessNamed(name)
	if !ok {
		t.Fatalf("nothing is named %q; the window shows %v", name, tt.Texts())
	}
	return info
}

// count is how many texts of the window are exactly text.
func count(tt *gui.Tester, text string) (n int) {
	for _, got := range tt.Texts() {
		if got == text {
			n++
		}
	}
	return n
}

// timelineAt is the point of the window where the timeline draws time at
// on lane.
func timelineAt(t *testing.T, tt *gui.Tester, c *editor.Controller, at timeline.Us, lane int) gui.Point {
	t.Helper()
	box := named(t, tt, "Timeline")
	return gui.Point{X: box.Bounds.X + c.Geometry().X(at), Y: box.Bounds.Y + editor.LaneY(lane) + editor.LaneH/2}
}

func same(got color.RGBA, want s.Color) bool {
	return got.R == want.R && got.G == want.G && got.B == want.B
}

// TestPanelsFitTheWindow: whatever the width of the window, down to the
// narrowest the editor is made for, every panel is inside it, and the
// transport says as much as it has room for.
func TestPanelsFitTheWindow(t *testing.T) {
	tt, c, h := window(t, Options{}, video, song)
	c.AddText("Title", 0, 0) // a text selected: the inspector with the most in it
	tt.Frame()
	for _, size := range []struct {
		w, h       float32
		shape      shape
		zoom, play bool // the words the transport shows
	}{
		{1440, 900, shapeWide, true, true}, {1280, 800, shapeWide, true, true}, {wideFrom, 720, shapeWide, true, true},
		{wideFrom - 1, 720, shapeMedium, false, true}, {1024, 768, shapeMedium, false, true}, {mediumFrom, 700, shapeMedium, false, true},
		{mediumFrom - 1, 700, shapeStacked, false, false}, {768, 1024, shapeStacked, false, false}, {760, 720, shapeStacked, false, false},
	} {
		tt.Resize(size.w, size.h)
		if got := shapeOf(size.w); got != size.shape {
			t.Fatalf("a window %v wide has shape %d, want %d", size.w, got, size.shape)
		}
		for _, name := range []string{
			"Preview", "Timeline", "Time", "Go to start", "Step back", "Play", "Step forward", "Fit the film", "Zoom out", "Zoom in",
			"Open media…", "Overlay text", "Clip audio volume", "Mute Music",
		} {
			info := named(t, tt, name)
			b := info.Bounds
			if b != info.UnclippedBounds || b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 || b.X+b.W > size.w || b.Y+b.H > size.h {
				t.Errorf("%v × %v: %s is at %v, of which %v shows", size.w, size.h, name, info.UnclippedBounds, b)
			}
		}
		if got := tt.HasExactText("Zoom"); got != size.zoom {
			t.Errorf("%v × %v: the zoom is named: %v", size.w, size.h, got)
		}
		// the button is as wide as its mark where its word is left out
		if got := named(t, tt, "Play").Bounds.W > 60; got != size.play {
			t.Errorf("%v × %v: play is written out: %v", size.w, size.h, got)
		}
		// the stage keeps room for a picture, which the host is told the place of
		if r := h.rect; r[2] < 200 || r[0] < 0 || r[0]+r[2] > size.w || math.Abs(float64(r[2]/r[3])-16.0/9) > 0.01 {
			t.Errorf("%v × %v: the preview is at %v", size.w, size.h, r)
		}
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

func TestViewShowsThePanels(t *testing.T) {
	tt, c, h := window(t, Options{Chrome: true})
	for _, want := range []string{
		"Media", "Open media…", "Inspector", "Film size", "Audio mixer", "Play", "Split", "Delete", "Undo", "Redo", "Add text",
		"Save", "Load", "Export", "Clip audio", "Audio", "Music", "100%", "Mute", "Fit", "720p 16:9 · 1280 × 720 · 30 fps",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("missing %q; have %v", want, tt.Texts())
		}
	}
	if got := named(t, tt, "Time").Value; got != "00:00.0 / 00:00.0" {
		t.Errorf("the clock reads %q", got)
	}
	// the preview's place is told to the host: 16:9, inside the window
	if r := h.rect; r[2] <= 0 || math.Abs(float64(r[2]/r[3])-16.0/9) > 0.01 {
		t.Fatalf("preview at %v", r)
	}
	// with no film yet, the stage says how to start one
	if got := named(t, tt, "Preview").Value; got != stageHint || stageHint != "Drop video, images, or audio anywhere to start" {
		t.Fatalf("an empty stage says %q", got)
	}
	// and the commands that have nothing to work on are off
	for _, name := range []string{"Undo", "Redo", "Split", "Delete"} {
		if !named(t, tt, name).Disabled {
			t.Errorf("%s is on in an empty editor", name)
		}
	}
	if err := tt.Click("Open media…"); err != nil || h.picks != 1 {
		t.Fatalf("open media: %v, %d", err, h.picks)
	}
	if err := tt.Click("Play"); err != nil || c.Status() != "Add a clip to play." || !tt.HasText("Add a clip to play.") {
		t.Fatalf("status %q in %v", c.Status(), tt.Texts())
	}
	if err := tt.Click("Export"); err != nil || !tt.HasText("Nothing to export yet: add a clip first.") {
		t.Fatalf("export: %v %q", err, c.Status())
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Errorf("effects that follow nothing: %v", got)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}

	// with clips, the commands come on as they come to have something to do
	c.ImportAssets([]editor.Media{video})
	c.Seek(2 * sec)
	tt.Frame()
	for name, on := range map[string]bool{"Undo": true, "Redo": false, "Split": true, "Delete": true} {
		if named(t, tt, name).Disabled == on {
			t.Errorf("%s: disabled %v with a clip under the playhead", name, !on)
		}
	}
	if named(t, tt, "Preview").Value != "" || named(t, tt, "Time").Value != "00:02.0 / 00:06.0" {
		t.Fatalf("with a film: the stage says %q, the clock %q", named(t, tt, "Preview").Value, named(t, tt, "Time").Value)
	}
	if err := tt.Click("Undo"); err != nil || c.Project().ClipCount() != 0 {
		t.Fatalf("Undo: %v", err)
	}

	// with a page around the window, the page has the toolbar and the status
	bare, bc, _ := window(t, Options{})
	bc.Say("hello")
	bare.Frame()
	for _, absent := range []string{"Split", "Undo", "Export", "Save", "hello"} {
		if bare.HasExactText(absent) {
			t.Errorf("%q is drawn in the window though the page shows it", absent)
		}
	}
	if !bare.HasExactText("Media") || !bare.HasExactText("Play") || named(t, bare, "Time").Value != "00:00.0 / 00:00.0" {
		t.Fatalf("%v", bare.Texts())
	}
}

func TestShortcuts(t *testing.T) {
	tt, c, h := window(t, Options{}, video)
	tt.Key(0, gui.KeySpace)
	if !c.Playing() {
		t.Fatal("Space should play")
	}
	// a key held down repeats: the film must not stutter between play and pause
	tt.KeyPress(0, gui.KeySpace)
	if c.Playing() {
		t.Fatal("Space should pause")
	}
	for range 5 {
		tt.KeyRepeat(0, gui.KeySpace)
	}
	tt.KeyRelease(0, gui.KeySpace)
	if c.Playing() {
		t.Fatal("a held Space toggled playback again")
	}
	// the arrows step a frame of the film, and with Shift a second
	tt.Key(0, gui.KeyRight)
	tt.Key(0, gui.KeyRight)
	tt.Key(0, gui.KeyLeft)
	if c.Playhead() != 33333 {
		t.Fatalf("arrows: %d", c.Playhead())
	}
	tt.Key(gui.Shift, gui.KeyRight)
	tt.Key(gui.Shift, gui.KeyRight)
	tt.Key(gui.Shift, gui.KeyLeft)
	if c.Playhead() != sec+33333 {
		t.Fatalf("Shift and the arrows: %d", c.Playhead())
	}
	tt.Key(0, gui.KeyEnd)
	if c.Playhead() != 6*sec {
		t.Fatalf("End: %s", c.Playhead())
	}
	tt.Key(0, gui.KeyHome)
	if c.Playhead() != 0 {
		t.Fatalf("Home: %s", c.Playhead())
	}
	c.Seek(2 * sec)
	tt.KeyPress(0, gui.KeyS)
	tt.KeyRepeat(0, gui.KeyS)
	tt.KeyRelease(0, gui.KeyS)
	if n := len(clips(c, "video-1")); n != 2 {
		t.Fatalf("S should split once: %d clips", n)
	}
	tt.Key(gui.Cmd, gui.KeyZ)
	if len(clips(c, "video-1")) != 1 {
		t.Fatal("undo")
	}
	tt.Key(gui.Cmd|gui.Shift, gui.KeyZ)
	if len(clips(c, "video-1")) != 2 {
		t.Fatal("redo with Shift")
	}
	tt.Key(gui.Cmd, gui.KeyZ)
	tt.Key(gui.Cmd, gui.KeyY)
	if len(clips(c, "video-1")) != 2 {
		t.Fatal("redo with Y")
	}
	// Escape drops the selection
	c.Select(clips(c, "video-1")[1].ID)
	tt.Key(0, gui.KeyEscape)
	if c.Selected() != "" {
		t.Fatal("Escape should deselect")
	}
	c.Select(clips(c, "video-1")[1].ID)
	tt.KeyPress(0, gui.KeyDelete)
	tt.KeyRepeat(0, gui.KeyDelete)
	tt.KeyRelease(0, gui.KeyDelete)
	if len(clips(c, "video-1")) != 1 || c.Status() == "Select a clip to delete it." {
		t.Fatalf("Delete should remove the clip, once: %d clips, %q", len(clips(c, "video-1")), c.Status())
	}
	// the save shortcut saves, once however long it is held
	tt.KeyPress(gui.Cmd, gui.KeyS)
	tt.KeyRepeat(gui.Cmd, gui.KeyS)
	tt.KeyRelease(gui.Cmd, gui.KeyS)
	if h.saved == nil || c.Dirty() || len(clips(c, "video-1")) != 1 {
		t.Fatalf("the save shortcut: %d bytes saved, dirty %v, %d clips", len(h.saved), c.Dirty(), len(clips(c, "video-1")))
	}
	// the zoom keys, and F to see the whole film
	tt.Key(0, gui.KeyEqual)
	if z := c.Geometry().PxPerSec; z != 75 {
		t.Fatalf("+ zoomed to %v", z)
	}
	tt.Key(0, gui.KeyMinus)
	tt.Key(0, gui.KeyMinus)
	if z := c.Geometry().PxPerSec; z != 48 {
		t.Fatalf("- zoomed to %v", z)
	}
	tt.Key(gui.Shift, gui.KeyEqual)
	tt.Key(0, gui.KeyF)
	box := named(t, tt, "Timeline")
	if g := c.Geometry(); math.Abs(float64(g.X(2*sec)-(box.Bounds.W-editor.FitPad))) > 0.5 || g.Scroll != 0 {
		t.Fatalf("F: the end of the film is drawn at %v of %v", g.X(2*sec), box.Bounds.W)
	}
	// ? and F1 show the shortcuts
	tt.Key(gui.Shift, gui.KeySlash)
	tt.Key(0, gui.KeyF1)
	if h.helps != 2 {
		t.Fatalf("the host was asked for its shortcuts %d times", h.helps)
	}
	c.Select(clips(c, "video-1")[0].ID)
	tt.Key(0, gui.KeyBackspace)
	if len(clips(c, "video-1")) != 0 {
		t.Fatal("Backspace")
	}
}

func TestMediaListButtonsAndMissingBadge(t *testing.T) {
	tt, c, h := window(t, Options{}, video, song)
	for _, want := range []string{"VIDEO", "holiday.mp4", "6.0s · 1280 × 720", "AUDIO", "song.mp3", "8.0s", "+ Video", "+ Audio", "+ Music", "2"} {
		if !tt.HasExactText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
	if count(tt, "missing") != 0 {
		t.Fatal("a file at hand is shown as missing")
	}
	// the music track is reachable from the list
	c.Seek(8 * sec)
	if err := tt.Click("+ Music"); err != nil {
		t.Fatal(err)
	}
	if m := clips(c, "music-1"); len(m) != 1 || m[0].Start != 8*sec {
		t.Fatalf("music %+v", m)
	}
	if err := tt.Click("+ Audio"); err != nil || len(clips(c, "audio-1")) != 2 {
		t.Fatalf("+ Audio: %v", err)
	}
	if err := tt.Click("+ Video"); err != nil || len(clips(c, "video-1")) != 2 {
		t.Fatalf("+ Video: %v", err)
	}
	// a file is taken out with its clips, and undo brings them back
	if err := tt.Click("Remove holiday.mp4"); err != nil {
		t.Fatal(err)
	}
	if len(c.Project().Assets) != 1 || len(clips(c, "video-1")) != 0 || tt.HasExactText("holiday.mp4") || !tt.HasExactText("1") {
		t.Fatalf("after Remove: %d assets, %d video clips, %v", len(c.Project().Assets), len(clips(c, "video-1")), tt.Texts())
	}
	if c.Status() != "Removed holiday.mp4 and its 2 clips. Undo brings them back." {
		t.Fatal(c.Status())
	}
	c.Undo()
	tt.Frame()
	if len(clips(c, "video-1")) != 2 || !tt.HasExactText("holiday.mp4") || count(tt, "missing") != 0 {
		t.Fatalf("after undo: %d video clips, %v", len(clips(c, "video-1")), tt.Texts())
	}
	// a project that was opened has none of its files
	c.Save()
	if err := c.LoadProject(h.saved); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := count(tt, "missing"); n != 2 {
		t.Fatalf("%d files shown as missing: %v", n, tt.Texts())
	}
	c.ImportAssets([]editor.Media{song})
	tt.Frame()
	if n := count(tt, "missing"); n != 1 || len(c.Project().Assets) != 2 {
		t.Fatalf("after relinking one: %d missing, %d assets", n, len(c.Project().Assets))
	}

	// with no media, the list says how to get some
	empty, _, _ := window(t, Options{})
	if !empty.HasText("Drop video, picture or sound files anywhere in the window") {
		t.Fatalf("an empty list: %v", empty.Texts())
	}
	for kind, want := range map[timeline.Asset]string{
		{Kind: timeline.AssetVideo, Duration: 65 * sec, Width: 640, Height: 360}: "1:05 · 640 × 360",
		{Kind: timeline.AssetImage, Duration: 99, Width: 800, Height: 600}:       "800 × 600",
		{Kind: timeline.AssetAudio, Duration: 1500 * timeline.Millisecond}:       "1.5s",
		{Kind: timeline.AssetImage}: "Picture",
	} {
		if got := assetMeta(kind); got != want {
			t.Errorf("assetMeta(%+v) = %q, want %q", kind, got, want)
		}
	}
}

// With no clip selected the inspector is about the film; with one, about it.
func TestInspectorFollowsTheSelection(t *testing.T) {
	tt, c, h := window(t, Options{}, video)
	c.Select("")
	tt.Frame()
	if !tt.HasExactText("Inspector") || !tt.HasExactText("720p 16:9 · 1280 × 720 · 30 fps") || !tt.Checked("720p") {
		t.Fatalf("the film's inspector: %v", tt.Texts())
	}
	// the film takes another shape, and the preview takes it with it
	if err := tt.Click("9:16"); err != nil {
		t.Fatal(err)
	}
	if p := c.Project(); p.Width != 1080 || p.Height != 1920 || !tt.HasExactText("Vertical 9:16 · 1080 × 1920 · 30 fps") {
		t.Fatalf("after 9:16: %d by %d, %v", p.Width, p.Height, tt.Texts())
	}
	if r := h.rect; math.Abs(float64(r[2]/r[3])-9.0/16) > 0.01 {
		t.Fatalf("the preview is at %v: not 9:16", r)
	}
	c.Undo()
	tt.Frame()
	if !tt.Checked("720p") || tt.Checked("9:16") || !tt.HasExactText("720p 16:9 · 1280 × 720 · 30 fps") {
		t.Fatalf("after undo: %v", tt.Texts())
	}
	// a size that is none of those on offer shows as none of them
	odd, err := c.Project().SetFrame(640, 362)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := project.Save(odd)
	if err := c.LoadProject(data); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasExactText("Custom size · 640 × 362 · 30 fps") || tt.Checked("720p") || tt.Checked("1080p") {
		t.Fatalf("a custom size: %v", tt.Texts())
	}
	c.ImportAssets([]editor.Media{video}) // relinks

	// a clip of media: what it is, where, and what to do with it
	id := clips(c, "video-1")[0].ID
	c.Select(id)
	tt.Frame()
	for _, want := range []string{"Clip", "Video", "0:00.0 · 6.0s long", "Split", "Delete"} {
		if !tt.HasExactText(want) {
			t.Fatalf("missing %q in the clip's inspector: %v", want, tt.Texts())
		}
	}
	if tt.HasExactText("Inspector") || !named(t, tt, "Split the clip at the playhead").Disabled {
		t.Fatal("Split is on with the playhead at the clip's start")
	}
	c.Seek(2 * sec)
	tt.Frame()
	if err := tt.Click("Split the clip at the playhead"); err != nil || len(clips(c, "video-1")) != 2 {
		t.Fatalf("Split: %v, %d clips", err, len(clips(c, "video-1")))
	}
	if !tt.HasExactText("0:02.0 · 4.0s long") { // the part after the cut is selected
		t.Fatalf("after the split: %v", tt.Texts())
	}
	// neither is on while a film is made, and both are again after it
	off := func() (bool, bool) {
		tt.Frame()
		return named(t, tt, "Split the clip at the playhead").Disabled, named(t, tt, "Delete the clip").Disabled
	}
	c.Seek(3 * sec)
	if split, del := off(); split || del {
		t.Fatalf("with the playhead inside the selected clip Split is off: %v, or Delete: %v", split, del)
	}
	film, err := c.ExportBegin()
	if err != nil {
		t.Fatal(err)
	}
	if split, del := off(); !split || !del {
		t.Fatalf("while a film is made Split is off: %v, and Delete: %v", split, del)
	}
	c.ExportEnd(film.ID())
	if split, del := off(); split || del {
		t.Fatalf("after the film Split is off: %v, or Delete: %v", split, del)
	}
	c.Seek(2 * sec)
	tt.Frame()
	// it follows the clip as it is dragged
	tt.Drag(timelineAt(t, tt, c, 4*sec, 0), timelineAt(t, tt, c, 7*sec, 0))
	if !tt.HasExactText("0:05.0 · 4.0s long") {
		t.Fatalf("after a drag: %v", tt.Texts())
	}
	if err := tt.Click("Delete the clip"); err != nil || len(clips(c, "video-1")) != 1 || !tt.HasExactText("Inspector") {
		t.Fatalf("Delete: %v, %d clips, %v", err, len(clips(c, "video-1")), tt.Texts())
	}
}

func TestTextIsEditedInTheInspector(t *testing.T) {
	tt, c, _ := window(t, Options{}, video)
	value := func() string { return named(t, tt, "Overlay text").Value }
	look := func() editor.TextLook {
		cl, ok := c.SelectedText()
		if !ok {
			t.Fatal("no text selected")
		}
		return editor.LookOf(*cl.Overlay)
	}
	words := func() string {
		cl, _ := c.SelectedText()
		return cl.Overlay.Text
	}
	// steps counts the steps of history that can be undone, and leaves
	// the editor as it was.
	steps := func() (n int) {
		id := c.Selected()
		for c.CanUndo() {
			c.Undo()
			n++
		}
		for range n {
			c.Redo()
		}
		c.Select(id)
		tt.Frame()
		return n
	}
	c.AddText(editor.DefaultText, editor.DefaultFade, editor.DefaultFade)
	tt.Frame()
	first := c.Selected()
	if !tt.HasExactText("Text") || value() != editor.DefaultText || !tt.Checked("M") || !tt.Checked("Bottom") || !tt.Checked("White") || tt.Checked("Readable backdrop") {
		t.Fatalf("a new text in the inspector: %q, %v", value(), tt.Texts())
	}
	base := steps()

	// The words are typed in place. The keys that are shortcuts elsewhere
	// type here: S does not split, Space does not play.
	if err := tt.Focus("Overlay text"); err != nil {
		t.Fatal(err)
	}
	tt.Key(gui.Cmd, gui.KeyA)
	tt.Type("Sea side sunset")
	if words() != "Sea side sunset" || c.Playing() || len(clips(c, "video-1")) != 1 || len(clips(c, "text-1")) != 1 {
		t.Fatalf("typed %q: playing %v, %d video clips", words(), c.Playing(), len(clips(c, "video-1")))
	}
	// Emptied, the field keeps nothing: the clip keeps its words, and
	// leaving the field shows them again.
	tt.Key(gui.Cmd, gui.KeyA)
	tt.Key(0, gui.KeyBackspace)
	if value() != "" || words() != "Sea side sunset" || c.Status() != "A text needs some words: type them first." || len(clips(c, "text-1")) != 1 {
		t.Fatalf("emptied: field %q, clip %q, %q", value(), words(), c.Status())
	}
	if err := tt.Focus("Fade in time"); err != nil {
		t.Fatal(err)
	}
	if value() != "Sea side sunset" {
		t.Fatalf("after leaving the field it shows %q", value())
	}
	// All of the typing is one step of history, which the form follows.
	if got := steps(); got != base+1 {
		t.Fatalf("typing left %d steps, want one", got-base)
	}
	c.Undo()
	tt.Frame()
	if value() != editor.DefaultText {
		t.Fatalf("after undo: %q", value())
	}
	c.Redo()
	tt.Frame()
	if value() != "Sea side sunset" {
		t.Fatalf("after redo: %q", value())
	}

	// The look, one choice at a time.
	for _, pick := range []string{"L", "Top", "Coral", "Readable backdrop"} {
		if err := tt.Click(pick); err != nil {
			t.Fatalf("%s: %v", pick, err)
		}
	}
	if got := look(); got != (editor.TextLook{Size: 2, Position: 2, Color: 4, Backdrop: true}) {
		t.Fatalf("the look is %+v", got)
	}
	if !tt.Checked("L") || tt.Checked("M") || !tt.Checked("Top") || !tt.Checked("Coral") || !tt.Checked("Readable backdrop") || !tt.HasExactText("On") {
		t.Fatalf("the controls do not show the look: %v", tt.Texts())
	}
	c.Undo() // the backdrop
	c.Undo() // the colour
	tt.Frame()
	if got := look(); got != (editor.TextLook{Size: 2, Position: 2}) || tt.Checked("Readable backdrop") || !tt.Checked("White") || !tt.HasExactText("Off") {
		t.Fatalf("after two undos the look is %+v", got)
	}

	// A drag of a fade's slider is one step, and a fade never outlasts the clip.
	before := steps()
	slider := named(t, tt, "Fade out time")
	if slider.Now != 0.5 || slider.Min != 0 || slider.Max != maxFade {
		t.Fatalf("the fade out slider reads %v of %v to %v", slider.Now, slider.Min, slider.Max)
	}
	b := slider.Bounds
	y := b.Y + b.H/2
	tt.Press(gui.Point{X: b.X + b.W/4, Y: y}, 0)
	for _, f := range []float32{0.4, 0.6, 0.8, 0.75} {
		tt.MoveTo(gui.Point{X: b.X + b.W*f, Y: y})
	}
	tt.Release(gui.Point{X: b.X + b.W*0.75, Y: y})
	cl, _ := c.SelectedText()
	if out := cl.Overlay.FadeOut; out < sec || out > 2*sec || !tt.HasExactText(fmt.Sprintf("%.1fs", seconds(out))) {
		t.Fatalf("the fade out is %s: %v", out, tt.Texts())
	}
	if got := steps(); got != before+1 {
		t.Fatalf("the drag left %d steps, want one", got-before)
	}

	// Another text selected: its words and its look show.
	c.Seek(4 * sec)
	c.AddText("Chapter two", 0, 0)
	tt.Frame()
	if value() != "Chapter two" || !tt.Checked("M") || !tt.Checked("Bottom") || !tt.HasExactText("0:04.0 · 3.0s long") {
		t.Fatalf("second clip: %q %v", value(), tt.Texts())
	}
	c.Select(first)
	tt.Frame()
	if value() != "Sea side sunset" || !tt.Checked("L") || !tt.Checked("Top") {
		t.Fatalf("first clip again: %q", value())
	}
	// A clip of media has no words to type.
	c.Select(clips(c, "video-1")[0].ID)
	tt.Frame()
	if _, ok := tt.AccessNamed("Overlay text"); ok || !tt.HasExactText("Clip") {
		t.Fatalf("a video clip is selected: %v", tt.Texts())
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

func TestMixerSliderDragIsOneUndoStep(t *testing.T) {
	tt, c, _ := window(t, Options{}, song)
	for c.CanUndo() {
		c.Undo()
	}
	c.Redo()
	slider := named(t, tt, "Audio volume")
	b := slider.Bounds
	y := b.Y + b.H/2
	tt.Press(gui.Point{X: b.X + b.W/2, Y: y}, 0)
	for _, f := range []float32{0.4, 0.3, 0.2, 0.25} {
		tt.MoveTo(gui.Point{X: b.X + b.W*f, Y: y})
	}
	tt.Release(gui.Point{X: b.X + b.W*0.25, Y: y})
	tr, _ := c.Project().Track("audio-1")
	if tr.Volume <= 0 || tr.Volume >= 0.8 {
		t.Fatalf("volume %v after dragging the slider to its first quarter", tr.Volume)
	}
	// the volume is written beside the slider
	if want := fmt.Sprintf("%d%%", int(math.Round(tr.Volume*100))); !tt.HasExactText(want) || count(tt, "100%") != 2 {
		t.Fatalf("no %s beside the slider: %v", want, tt.Texts())
	}
	c.Undo()
	if tr, _ = c.Project().Track("audio-1"); tr.Volume != 1 {
		t.Fatalf("one undo left the volume at %v", tr.Volume)
	}
	c.Undo() // the import
	if c.CanUndo() {
		t.Fatal("the drag left more than one step")
	}
	c.Redo()
	c.Redo()
	// the slider follows the project when history moves it
	tt.Frame()
	tr, _ = c.Project().Track("audio-1")
	if got := named(t, tt, "Audio volume"); got.Now != tr.Volume || got.Min != 0 || got.Max != 2 {
		t.Fatalf("slider reads %v after redo, the track is at %v", got.Now, tr.Volume)
	}
	c.Undo()
	tt.Frame()
	if got := named(t, tt, "Audio volume"); got.Now != 1 || count(tt, "100%") != 3 {
		t.Fatalf("slider reads %v after undo", got.Now)
	}
	c.Redo()
	if err := tt.Click("Mute Music"); err != nil {
		t.Fatal(err)
	}
	for _, tr := range c.Project().Tracks {
		if tr.Muted != (tr.Kind == timeline.TrackMusic) {
			t.Fatalf("%s: muted %v", tr.Kind, tr.Muted)
		}
	}
	if !tt.Checked("Mute Music") || tt.Checked("Mute Audio") || tt.Checked("Mute Clip audio") {
		t.Fatal("the toggles do not show which track is muted")
	}
	c.Undo()
	tt.Frame()
	if tt.Checked("Mute Music") {
		t.Fatal("the toggle did not follow undo")
	}
}

func TestTimelinePointerAndWheel(t *testing.T) {
	tt, c, _ := window(t, Options{}, video, song)
	// drag the video clip 2 s later
	from, to := timelineAt(t, tt, c, 3*sec, 0), timelineAt(t, tt, c, 5*sec, 0)
	tt.Drag(from, to)
	if v := clips(c, "video-1"); v[0].Start != 2*sec || c.Selected() != v[0].ID {
		t.Fatalf("drag: %+v", v)
	}
	// a drag the system takes away is discarded
	tt.Press(timelineAt(t, tt, c, 3*sec, 0), 0)
	tt.MoveTo(timelineAt(t, tt, c, 9*sec, 0))
	if !c.Dragging() || clips(c, "video-1")[0].Start == 2*sec {
		t.Fatal("no drag under way")
	}
	tt.CancelPress()
	if c.Dragging() || clips(c, "video-1")[0].Start != 2*sec {
		t.Fatalf("cancel kept the drag: %+v", clips(c, "video-1"))
	}
	// and so is one that Escape drops, whatever the pointer does next
	tt.Press(timelineAt(t, tt, c, 3*sec, 0), 0)
	tt.MoveTo(timelineAt(t, tt, c, 9*sec, 0))
	tt.Key(0, gui.KeyEscape)
	tt.MoveTo(timelineAt(t, tt, c, 10*sec, 0))
	tt.Release(timelineAt(t, tt, c, 10*sec, 0))
	if c.Dragging() || clips(c, "video-1")[0].Start != 2*sec || c.Selected() == "" {
		t.Fatalf("Escape kept the drag: %+v", clips(c, "video-1"))
	}
	// the sound goes to the Music lane when dragged there
	tt.Drag(timelineAt(t, tt, c, 4*sec, 1), timelineAt(t, tt, c, 4*sec, 2))
	if len(clips(c, "audio-1")) != 0 || len(clips(c, "music-1")) != 1 {
		t.Fatal("drag from Audio to Music")
	}
	// a press on the ruler moves the playhead
	box := named(t, tt, "Timeline")
	tt.ClickAt(gui.Point{X: box.Bounds.X + c.Geometry().X(6*sec), Y: box.Bounds.Y + 6})
	if c.Playhead() != 6*sec {
		t.Fatalf("playhead %s", c.Playhead())
	}
	// the timeline told the editor how wide it is
	c.Fit()
	if g := c.Geometry(); math.Abs(float64(g.X(8*sec)-(box.Bounds.W-editor.FitPad))) > 0.5 {
		t.Fatalf("Fit: the end of the film is drawn at %v of %v", g.X(8*sec), box.Bounds.W)
	}
	c.ZoomAt(60/c.Geometry().PxPerSec, 0)

	// the pointer shows what a press would take hold of
	edge := timelineAt(t, tt, c, 2*sec, 0)
	for _, tc := range []struct {
		name string
		at   gui.Point
		want s.CursorShape
	}{
		{"the body of a clip", timelineAt(t, tt, c, 5*sec, 0), s.CursorGrab},
		{"the start of a clip", gui.Point{X: edge.X + 3, Y: edge.Y}, s.CursorResizeEW},
		{"the end of a clip", gui.Point{X: timelineAt(t, tt, c, 8*sec, 0).X - 3, Y: edge.Y}, s.CursorResizeEW},
		{"the ruler", gui.Point{X: edge.X, Y: box.Bounds.Y + 6}, s.CursorPointer},
		{"an empty lane", timelineAt(t, tt, c, 3*sec, 3), s.CursorDefault},
	} {
		tt.MoveTo(tc.at)
		if got := tt.Cursor(); got != tc.want {
			t.Errorf("over %s the pointer is %v, want %v", tc.name, got, tc.want)
		}
	}

	// Ctrl and the wheel zoom about the pointer
	at := timelineAt(t, tt, c, 4*sec, 0)
	tt.Wheel(at, 0, -200, true, gui.Cmd)
	g := c.Geometry()
	if want := float32(60 * math.Exp(0.3)); math.Abs(float64(g.PxPerSec-want)) > 0.01 {
		t.Fatalf("zoom %v, want %v", g.PxPerSec, want)
	}
	if got := g.T(at.X - box.Bounds.X); got < 4*sec-20*timeline.Millisecond || got > 4*sec+20*timeline.Millisecond {
		t.Fatalf("the time under the pointer moved to %s", got)
	}
	// the wheel alone scrolls, and never before the start
	tt.Wheel(at, 0, 120, true, 0)
	if c.Geometry().Scroll <= g.Scroll {
		t.Fatal("no scroll")
	}
	tt.Wheel(at, 0, -1e6, true, 0)
	if c.Geometry().Scroll != 0 {
		t.Fatalf("scrolled to %s", c.Geometry().Scroll)
	}
}

func TestPaintTimeline(t *testing.T) {
	_, c, _ := window(t, Options{}, video, song)
	c.Seek(7 * sec)
	c.AddToTimeline("a3", timeline.TrackMusic)
	c.Seek(0)
	c.AddText("Title", 0, 0)
	c.Seek(7500 * timeline.Millisecond)
	v := &view{c: c, labels: map[string]*gui.TextLayout{}}
	render := func() *image.RGBA {
		img := gui.RenderDraw(1000, int(editor.Height(4)), 1, v.paintTimeline)
		if img == nil || img.Bounds().Dx() != 1000 {
			t.Fatal("no image")
		}
		return img
	}
	// low is a point of a lane under what is written on a clip.
	low := func(img *image.RGBA, at timeline.Us, lane int) color.RGBA {
		return img.RGBAAt(int(c.Geometry().X(at)), int(editor.LaneY(lane)+editor.LaneH-8))
	}
	img := render()
	for lane, want := range []s.Color{colVideo, colAudio, colMusic, colText} {
		at := sec
		if lane == 2 {
			at = 9 * sec
		}
		if got := low(img, at, lane); !same(got, want) {
			t.Errorf("lane %d at %s is %v, want %v", lane, at, got, want)
		}
	}
	if got := low(img, 10*sec, 0); same(got, colVideo) {
		t.Error("a clip is drawn where the video lane is empty")
	}
	// the window is light here: the playhead and the ring are those of a light page
	head, ring := s.Hex(palette.PlayheadLight), s.Hex(palette.Light.Text)
	if got := low(img, 7500*timeline.Millisecond, 0); !same(got, head) {
		t.Errorf("no playhead at 7.5 s: %v", got)
	}
	if got := img.RGBAAt(int(c.Geometry().X(7500*timeline.Millisecond)), 8); !same(got, head) {
		t.Errorf("no cap on the playhead in the ruler: %v", got)
	}
	// the ruler has a tick at every labelled step and smaller ones between
	tickAt := func(at timeline.Us, y float32) bool {
		x := int(c.Geometry().X(at))
		return img.RGBAAt(x, int(y)) != img.RGBAAt(x+6, int(y))
	}
	if !tickAt(2*sec, editor.RulerH-9) || !tickAt(2*sec, editor.RulerH-3) {
		t.Error("no long tick at 2 s")
	}
	if tickAt(2500*timeline.Millisecond, editor.RulerH-9) || !tickAt(2500*timeline.Millisecond, editor.RulerH-3) {
		t.Error("no short tick at 2.5 s")
	}

	// The selected clip (the text, 0 s to 3 s) has a ring around it and a
	// handle at each end; the others have neither.
	g := c.Geometry()
	mid := int(editor.LaneY(3) + 8)
	if got := img.RGBAAt(int(g.X(0))+2, mid); !same(got, ring) {
		t.Errorf("no handle at the start of the selected clip: %v", got)
	}
	if got := img.RGBAAt(int(g.X(3*sec))-4, mid); !same(got, ring) {
		t.Errorf("no handle at the end of the selected clip: %v", got)
	}
	if got := img.RGBAAt(int(g.X(sec)), int(editor.LaneY(3))+clipInset); !same(got, ring) {
		t.Errorf("no ring along the top of the selected clip: %v", got)
	}
	if got := img.RGBAAt(int(g.X(0))+2, int(editor.LaneY(0)+8)); !same(got, colVideo) {
		t.Errorf("a handle on a clip that is not selected: %v", got)
	}
	// A clip too narrow for handles keeps its ring.
	c.Zoom(0.01)
	img = render()
	g = c.Geometry()
	if w := g.Width(3 * sec); editor.Handled(w) {
		t.Fatalf("at the least zoom the text is %v wide", w)
	}
	if got := img.RGBAAt(int(g.X(1500*timeline.Millisecond)), int(editor.LaneY(3)+editor.LaneH/2)); !same(got, colText) {
		t.Errorf("a narrow selected clip is covered by handles: %v", got)
	}
	c.ZoomAt(editor.DefaultZoom/c.Geometry().PxPerSec, editor.HeaderW)
	if c.Geometry().PxPerSec != editor.DefaultZoom || c.Geometry().Scroll != 0 {
		t.Fatalf("%+v", c.Geometry())
	}

	// While an edge is snapped, a line shows where to.
	g = c.Geometry()
	c.Seek(0)
	c.Press(g.X(sec), editor.LaneY(0)+editor.LaneH/2) // the video, 0 s to 6 s: its end to where the song ends
	c.Move(g.X(3*sec)-4, editor.LaneY(0)+editor.LaneH/2)
	at, ok := c.SnapGuide()
	if !ok || at != 8*sec {
		t.Fatalf("the drag did not snap to the end of the song: %s %v", at, ok)
	}
	img = render()
	warn := gui.LightTheme().Resolve(s.Palette.Warning)
	if got := img.RGBAAt(int(g.X(8*sec)), int(editor.LaneY(1)+10)); !same(got, warn) {
		t.Errorf("no guide at 8 s: %v, want %v", got, warn)
	}
	c.CancelPointer()
	if got := render().RGBAAt(int(g.X(8*sec))+3, int(editor.LaneY(1)+10)); same(got, warn) {
		t.Error("the guide outlived the drag")
	}
	c.Seek(7500 * timeline.Millisecond)

	// every text is shaped once: painting again, or with the playhead
	// elsewhere, shapes nothing new
	render()
	n := len(v.labels)
	if n == 0 {
		t.Fatal("no labels kept")
	}
	for _, at := range []timeline.Us{sec, 2 * sec, 3333 * timeline.Millisecond} {
		c.Seek(at)
		render()
	}
	if len(v.labels) != n {
		t.Fatalf("%d labels became %d as the playhead moved", n, len(v.labels))
	}
	// the cache is bounded however far the ruler scrolls
	for range 200 {
		c.ScrollBy(700)
		render()
	}
	if len(v.labels) > maxLabels {
		t.Fatalf("%d labels kept", len(v.labels))
	}

	// lanes follow the project's track order
	p := c.Project()
	p.Tracks[0], p.Tracks[3] = p.Tracks[3], p.Tracks[0]
	data, err := project.Save(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.LoadProject(data); err != nil {
		t.Fatal(err)
	}
	img = render()
	if !same(low(img, sec, 0), colText) || !same(low(img, sec, 3), colVideo) {
		t.Fatalf("lanes after reordering: %v %v", low(img, sec, 0), low(img, sec, 3))
	}

	// an empty timeline says what it is for
	e := &view{c: editor.NewController(&host{}, &clock{}, timeline.New("e")), labels: map[string]*gui.TextLayout{}}
	gui.RenderDraw(1000, int(editor.Height(4)), 1, e.paintTimeline)
	said := false
	for key := range e.labels {
		said = said || strings.HasSuffix(key, "|"+emptyHint)
	}
	if !said {
		t.Fatal("an empty timeline says nothing")
	}
	for key := range v.labels {
		if strings.HasSuffix(key, "|"+emptyHint) {
			t.Fatal("a timeline with clips still says it is empty")
		}
	}
}

// The names of long clips end in "…" inside their clip, and a clip that
// starts out of sight still shows its name in what shows of it.
func TestClipNamesStayInsideTheirClips(t *testing.T) {
	long := editor.Media{Key: "k9", Name: "a-very-long-file-name-from-a-camera-2026-12-31.mp4", Kind: timeline.AssetVideo, Duration: 2 * sec, Width: 1280, Height: 720}
	_, c, _ := window(t, Options{}, long)
	v := &view{c: c, labels: map[string]*gui.TextLayout{}}
	c.Escape() // no clip selected: no handle over the end of the clip
	img := gui.RenderDraw(1000, int(editor.Height(4)), 1, v.paintTimeline)
	width := c.Geometry().Width(2 * sec) // 120
	found := false
	for key, l := range v.labels {
		if !strings.HasSuffix(key, "|"+long.Name) || strings.HasSuffix(key, "|0|"+long.Name) {
			continue // another text, or the whole name, which is shaped to be measured
		}
		found = true
		if !l.Truncated || l.Width > width-2*clipPad {
			t.Fatalf("the name is %v wide in a clip of %v, cut %v", l.Width, width, l.Truncated)
		}
	}
	if !found {
		t.Fatalf("the clip has no name cut to fit it: %d labels", len(v.labels))
	}
	// and what is drawn of it ends before the clip does: the last of the
	// block is all in the clip's colour
	for x := editor.HeaderW + int(width) - clipPad + 2; x < editor.HeaderW+int(width)-3; x++ {
		for y := int(editor.LaneY(0)) + clipInset + 3; y < int(editor.LaneY(0)+editor.LaneH)-clipInset-3; y++ {
			if got := img.RGBAAt(x, y); !same(got, colVideo) {
				t.Fatalf("the name runs to the end of its clip: %v at %d, %d", got, x, y)
			}
		}
	}
	// scrolled so that the clip starts out of sight, its colour and its
	// name are still drawn from the left edge of the lanes
	c.ScrollBy(60)
	img = gui.RenderDraw(1000, int(editor.Height(4)), 1, v.paintTimeline)
	if got := img.RGBAAt(editor.HeaderW+2, int(editor.LaneY(0)+editor.LaneH-8)); !same(got, colVideo) {
		t.Fatalf("the clip is not drawn at the left edge of the lanes: %v", got)
	}
	if got := img.RGBAAt(editor.HeaderW-4, int(editor.LaneY(0)+editor.LaneH-8)); same(got, colVideo) {
		t.Fatal("the clip is drawn over the header column")
	}
}

func TestThemesAreThePalette(t *testing.T) {
	light, dark := themes()
	for name, tc := range map[string]struct {
		theme *gui.Theme
		want  palette.Colors
		dark  bool
	}{"light": {light, palette.Light, false}, "dark": {dark, palette.Dark, true}} {
		th, w := tc.theme, tc.want
		for token, pair := range map[string][2]s.Color{
			"background": {th.Background, s.Hex(w.Background)}, "surface": {th.Surface, s.Hex(w.Surface)},
			"hover": {th.SurfaceHover, s.Hex(w.SurfaceHover)}, "pressed": {th.SurfacePressed, s.Hex(w.SurfacePressed)},
			"border": {th.Border, s.Hex(w.Border)}, "strong border": {th.BorderStrong, s.Hex(w.BorderStrong)},
			"text": {th.Text, s.Hex(w.Text)}, "muted text": {th.TextMuted, s.Hex(w.TextMuted)},
			"accent": {th.Accent, s.Hex(w.Accent)}, "accent hover": {th.AccentHover, s.Hex(w.AccentHover)},
			"accent pressed": {th.AccentPressed, s.Hex(w.AccentPressed)}, "accent text": {th.AccentText, s.Hex(w.AccentText)},
			"danger": {th.Danger, s.Hex(w.Danger)}, "warning": {th.Warning, s.Hex(w.Warning)}, "success": {th.Success, s.Hex(w.Success)},
			"focus": {th.Focus, s.Hex(w.Focus)},
		} {
			if pair[0] != pair[1] {
				t.Errorf("%s theme: %s is %v, the palette has %v", name, token, pair[0], pair[1])
			}
		}
		if th.Dark != tc.dark || th.Radius != palette.Radius || th.FontSize != palette.FontSize {
			t.Errorf("%s theme: dark %v, radius %v, font size %v", name, th.Dark, th.Radius, th.FontSize)
		}
	}
	// the window wears them: its background is the page's in either look
	tt, _, _ := window(t, Options{})
	for isDark, want := range map[bool]string{false: palette.Light.Background, true: palette.Dark.Background} {
		tt.SetDark(isDark)
		if got := tt.Image().RGBAAt(2, 2); !same(got, s.Hex(want)) {
			t.Errorf("dark %v: the window's background is %v, want %s", isDark, got, want)
		}
	}
	for kind, want := range map[timeline.TrackKind]string{
		timeline.TrackVideo: palette.ClipVideo, timeline.TrackAudio: palette.ClipAudio,
		timeline.TrackMusic: palette.ClipMusic, timeline.TrackText: palette.ClipText, "other": palette.ClipVideo,
	} {
		ratio, err := palette.Contrast(palette.OnClip, want)
		if trackColor(kind) != s.Hex(want) || err != nil || ratio < 4.5 {
			t.Errorf("%s clips are %v: what is written on them has a contrast of %.2f:1", kind, trackColor(kind), ratio)
		}
	}
}

// The stage writes its hint on the film's frame while there is no film,
// and leaves the frame to the picture once there is one.
func TestStageHintIsDrawnOnAnEmptyFrame(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("the tests of a js build run outside a browser, where MyGo lays text out and draws none of it")
	}
	tt, c, h := window(t, Options{})
	lit := func() (n int) {
		img := tt.Image()
		x0, y0 := int(h.rect[0])+2, int(h.rect[1])+2
		for y := y0; y < int(h.rect[1]+h.rect[3])-2; y++ {
			for x := x0; x < int(h.rect[0]+h.rect[2])-2; x++ {
				if px := img.RGBAAt(x, y); px.R > 96 && px.G > 96 && px.B > 96 {
					n++
				}
			}
		}
		return n
	}
	if n := lit(); n < 200 {
		t.Fatalf("an empty frame has %d lit pixels: no hint is written on it", n)
	}
	c.ImportAssets([]editor.Media{video})
	tt.Frame()
	if n := lit(); n != 0 {
		t.Fatalf("a frame with a film has %d lit pixels under the picture", n)
	}
}

func TestHelpers(t *testing.T) {
	r := fitRect(gui.Rect{W: 200, H: 200}, 16, 9)
	if r.W != 200 || r.H != 112.5 || r.Y != 43.75 {
		t.Fatalf("%+v", r)
	}
	if r := fitRect(gui.Rect{X: 10, W: 400, H: 90}, 16, 9); r.W != 160 || r.X != 130 || r.H != 90 {
		t.Fatalf("%+v", r)
	}
	if fitRect(gui.Rect{W: 5, H: 5}, 0, 0).W != 5 || fitRect(gui.Rect{}, 16, 9).W != 0 {
		t.Fatal("degenerate fit")
	}
	if got := inset(gui.Rect{X: 10, Y: 20, W: 100, H: 50}, 14); got != (gui.Rect{X: 24, Y: 34, W: 72, H: 22}) {
		t.Fatalf("inset: %+v", got)
	}
	if got := inset(gui.Rect{W: 10, H: 4}, 14); got.W != 6 || got.H != 0 || got.X != 2 {
		t.Fatalf("inset of a box with no room: %+v", got)
	}
	for kind, want := range map[timeline.TrackKind]string{timeline.TrackVideo: "Video", timeline.TrackAudio: "Audio", timeline.TrackMusic: "Music", timeline.TrackText: "Text", "x": "x"} {
		if got := trackTitle(timeline.Track{Kind: kind}); got != want {
			t.Errorf("%s: %q", kind, got)
		}
	}
	if trackTitle(timeline.Track{Kind: timeline.TrackAudio, Name: "Voice"}) != "Voice" {
		t.Fatal("a named track")
	}
	if micros(seconds(1234567)) != 1234567 || micros(0.5) != sec/2 || seconds(sec/4) != 0.25 {
		t.Fatal("seconds")
	}
	p, _, _ := timeline.New("n").AddText("text-1", 0, sec, timeline.Overlay{Text: "words"})
	if clipName(p, p.Tracks[3].Clips[0]) != "words" || clipName(p, timeline.Clip{ID: "c9", AssetID: "gone"}) != "c9" {
		t.Fatal("clip names")
	}
	for kind, want := range map[editor.HitKind]s.CursorShape{
		editor.HitNone: s.CursorDefault, editor.HitLane: s.CursorDefault, editor.HitRuler: s.CursorPointer,
		editor.HitClip: s.CursorGrab, editor.HitHead: s.CursorResizeEW, editor.HitTail: s.CursorResizeEW,
	} {
		if got := cursorOver(kind); got != want {
			t.Errorf("cursorOver(%v) = %v", kind, got)
		}
	}
}

func TestChangesReachOnlyTheirSignals(t *testing.T) {
	v := &view{}
	sigs := []**gui.Signal[int]{&v.projectRev, &v.playheadSig, &v.selectionSig, &v.statusSig, &v.viewSig, &v.transportSig, &v.mediaSig}
	for _, sp := range sigs {
		*sp = gui.NewSignal(0)
	}
	bits := []editor.Change{editor.ChangedProject, editor.ChangedPlayhead, editor.ChangedSelection, editor.ChangedStatus, editor.ChangedView, editor.ChangedTransport, editor.ChangedMedia}
	for i, bit := range bits {
		v.changed(bit)
		for j, sp := range sigs {
			want := 0
			if j <= i {
				want = 1
			}
			if got := (*sp).Peek(); got != want {
				t.Fatalf("after change %d, signal %d is %d", i, j, got)
			}
		}
	}
	v.changed(editor.ChangedPlayhead | editor.ChangedStatus)
	v.changed(0)
	if v.playheadSig.Peek() != 2 || v.statusSig.Peek() != 2 || v.projectRev.Peek() != 1 {
		t.Fatal("a mask of two")
	}
}
