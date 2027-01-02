package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

const sec = timeline.Second

// The lanes of a new project, from the top one down.
const (
	laneText = iota
	laneVideo
	laneAudio
	laneMusic
)

// host is a Host that keeps what a test looks at.
type host struct {
	rect               [4]float32
	saved              []byte
	picks, exports     int
	snapshots          int
	presented, resets  int
	helps              int
	status             string
	bound              map[string]string
	lastPictureVideos  int
	lastPicturePlaying bool
	toolbar            editor.Toolbar
	voice              []bool
	peaks              []string
	transcribes        []string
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
func (h *host) PickSubtitles() error     { h.picks++; return nil }
func (h *host) PickProject() error       { h.picks++; return nil }
func (h *host) Export() error            { h.exports++; return nil }
func (h *host) Snapshot() error          { h.snapshots++; return nil }
func (h *host) Status(msg string)        { h.status = msg }
func (h *host) Toolbar(t editor.Toolbar) { h.toolbar = t }
func (h *host) Help() bool               { h.helps++; return true }
func (h *host) ProjectChanged()          {}
func (h *host) Transcribe(lang string) error {
	h.transcribes = append(h.transcribes, lang)
	return nil
}
func (h *host) RecordVoice(on bool) error {
	h.voice = append(h.voice, on)
	return nil
}
func (h *host) MeasurePeak(clip, _ string, _, _ timeline.Us) error {
	h.peaks = append(h.peaks, clip)
	return nil
}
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

// The files of the tests: a video, a voice, which goes to the audio track,
// music, which goes to the music track, and a picture.
var (
	video = editor.Media{Key: "k1", Name: "holiday.mp4", Kind: timeline.AssetVideo, Duration: 6 * sec, Width: 1280, Height: 720, Hash: "s1:aa"}
	voice = editor.Media{Key: "k2", Name: "voice-over.wav", Kind: timeline.AssetAudio, Duration: 8 * sec, Hash: "s1:bb", Channels: 1}
	song  = editor.Media{Key: "k3", Name: "soundtrack.mp3", Kind: timeline.AssetAudio, Duration: 8 * sec, Hash: "s1:cc", Channels: 2}
	photo = editor.Media{Key: "k4", Name: "forest.jpg", Kind: timeline.AssetImage, Width: 800, Height: 600, Hash: "s1:dd"}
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

// painter is a view that draws the timeline of c with no window around it.
func painter(c *editor.Controller) *view {
	return &view{c: c, labels: map[string]*gui.TextLayout{}, pictures: map[string]picture{}, named: map[string]gui.Element{}}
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

// pill is the nth element of the window with that name: the rail's
// "Audio" comes before the "Audio" of the kinds of media.
func pill(t *testing.T, tt *gui.Tester, name string, nth int) gui.AccessInfo {
	t.Helper()
	n := 0
	for _, info := range tt.AccessAll() {
		if info.Name == name && info.Bounds.W > 0 {
			if n == nth {
				return info
			}
			n++
		}
	}
	t.Fatalf("the window has no %dth %q", nth, name)
	return gui.AccessInfo{}
}

// clickPill clicks that element.
func clickPill(t *testing.T, tt *gui.Tester, name string, nth int) {
	t.Helper()
	b := pill(t, tt, name, nth).Bounds
	tt.ClickAt(gui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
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
	box := named(t, tt, c.T("Timeline"))
	return gui.Point{X: box.Bounds.X + c.Geometry().X(at), Y: box.Bounds.Y + editor.LaneY(lane) + editor.LaneH/2}
}

// headerAt is the point of the window in the header of lane that is x from
// the timeline's left edge.
func headerAt(t *testing.T, tt *gui.Tester, x float32, lane int) gui.Point {
	t.Helper()
	box := named(t, tt, "Timeline")
	return gui.Point{X: box.Bounds.X + x, Y: box.Bounds.Y + editor.LaneY(lane) + editor.LaneH/2}
}

// asset is the ID the project gave the file named so.
func asset(t *testing.T, c *editor.Controller, name string) string {
	t.Helper()
	for _, a := range c.Project().Assets {
		if a.Name == name {
			return a.ID
		}
	}
	t.Fatalf("the project has no file named %q", name)
	return ""
}

// offered lists the lines of the menu drawn in the window, "-" for a line
// between two groups of them, and nil while no menu shows.
func offered(tt *gui.Tester) []string {
	var menu uint64
	var out []string
	for _, a := range tt.AccessAll() {
		switch {
		case a.Role == gui.RoleMenu:
			menu = a.ID
		case menu == 0 || a.ParentID != menu:
		case a.Role == gui.RoleSeparator:
			out = append(out, "-")
		case a.Role == gui.RoleMenuItem:
			out = append(out, a.Name)
		}
	}
	return out
}

// buttons is how many elements of the window are named so.
func buttons(tt *gui.Tester, name string) (n int) {
	for _, a := range tt.AccessAll() {
		if a.Name == name {
			n++
		}
	}
	return n
}

func same(got color.RGBA, want s.Color) bool {
	return got.R == want.R && got.G == want.G && got.B == want.B
}

// light is how light a colour is, from 0 to 255.
func light(c color.RGBA) float64 {
	return 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
}

// width is how wide a word is at a size and a weight, on one line.
func width(word string, size float32, weight s.Weight) float32 {
	return gui.ShapeText(word, s.Of(s.FontSize(size), s.FontWeight(weight), s.SingleLine(true)), 0).Width
}

// loud is the waveform of a file that is as loud as can be for its first
// seconds and silent after, fifty loudnesses to the second.
func loud(seconds, of int) []byte {
	peaks := make([]byte, of*50)
	for i := range seconds * 50 {
		peaks[i] = 255
	}
	return peaks
}

// sameRect reports whether two rectangles are one, to a thousandth of a
// unit: the height of a field that grows with its text is the sum of
// lines, and is not the same number to the last bit in two computations.
func sameRect(a, b gui.Rect) bool {
	near := func(x, y float32) bool { return math.Abs(float64(x-y)) < 1e-3 }
	return near(a.X, b.X) && near(a.Y, b.Y) && near(a.W, b.W) && near(a.H, b.H)
}

// TestPanelsFitTheWindow: whatever the width of the window, down to the
// narrowest the editor is made for, and whatever the language, every panel
// and every tool is inside it, whole, the keys of the bar stand in a row none
// over the next, and no word of a control is cut.
func TestPanelsFitTheWindow(t *testing.T) {
	tt, c, h := window(t, Options{}, video, voice)
	c.AddText("Title", 0, 0) // a text selected: the inspector with the most in it
	tt.Frame()
	for _, size := range []struct {
		w, h  float32
		shape shape
	}{
		{1440, 900, shapeWide}, {1280, 800, shapeWide}, {wideFrom, 720, shapeWide},
		{wideFrom - 1, 720, shapeNarrow}, {1024, 768, shapeNarrow}, {768, 1024, shapeNarrow}, {760, 720, shapeNarrow},
	} {
		tt.Resize(size.w, size.h)
		if got := shapeOf(size.w); got != size.shape {
			t.Fatalf("a window %v wide has shape %d, want %d", size.w, got, size.shape)
		}
		for _, l := range i18n.Langs() {
			c.SetLanguage(l, false)
			tt.Frame()
			say := func(key string, args ...any) string { return i18n.App.Sprintf(l, key, args...) }
			// The keys of the bar, from its left end to its right end.
			bar := []string{say("Select"), say("Blade"), say("Snap"), say("Go to start"), say("Step back"), say("Play"), say("Step forward"),
				say("Delete"), say("Snapshot"), say("Record voice"), say("Fit the timeline"), say("Zoom out"), say("Zoom in")}
			for _, name := range append([]string{
				say("Preview"), say("Timeline"), say("Time"), say("Level"), say("Overview"), say("Open media…"), say("Search media"), say("Kind of media"),
				say("Overlay text"), say("Guides"), say("Media"), say("Titles"), say("Captions"), say("Audio"), say("Clip"), say("Mix"),
			}, bar...) {
				info := named(t, tt, name)
				b := info.Bounds
				if !sameRect(b, info.UnclippedBounds) || b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 || b.X+b.W > size.w || b.Y+b.H > size.h {
					t.Errorf("%v × %v, %s: %s is at %v, of which %v shows", size.w, size.h, l, name, info.UnclippedBounds, b)
				}
			}
			// The keys stand in a row, none over the next, each as wide as
			// what it says.
			end := float32(0)
			for _, name := range bar {
				b := named(t, tt, name).Bounds
				if b.X < end {
					t.Errorf("%v × %v, %s: %s starts at %v, before the key on its left ends at %v", size.w, size.h, l, name, b.X, end)
				}
				end = b.X + b.W
			}
			// What the bar writes out is written where the window is wide.
			if got := tt.HasExactText(say("Fit")); got != (size.w >= barWordsFrom) {
				t.Errorf("%v × %v, %s: the button that fits the film is written out: %v", size.w, size.h, l, got)
			}
			// The bar is flush with the timeline under it, 36 high, and the
			// overview strip and the timeline are as wide as the window.
			ov, tl := named(t, tt, say("Overview")).Bounds, named(t, tt, say("Timeline")).Bounds
			if ov.Y+ov.H > tl.Y || ov.H != editor.OverviewH || ov.W != size.w || tl.W != size.w {
				t.Errorf("%v × %v, %s: the overview is at %v and the timeline at %v", size.w, size.h, l, ov, tl)
			}
			if play := named(t, tt, say("Play")).Bounds; play.H < 20 || play.H > railH {
				t.Errorf("%v × %v, %s: the play key is %v high in a bar %d high", size.w, size.h, l, play.H, railH)
			}
			// The segments of a control are each as wide as their word
			// is when it is chosen, and so heavier: the places of a text,
			// beside their name or under it.
			type segment struct {
				name string
				size float32
			}
			var segments []segment
			for _, k := range slices.Concat(editor.TextRows(), editor.TextColumns(), editor.TextBackdrops()) {
				segments = append(segments, segment{say(k), 12})
			}
			for _, k := range editor.MediaFilters() {
				segments = append(segments, segment{say(k), 11})
			}
			radios := map[string][]gui.AccessInfo{}
			for _, a := range tt.AccessAll() {
				if a.Role == gui.RoleRadio {
					radios[a.Name] = append(radios[a.Name], a)
				}
			}
			for _, seg := range segments {
				got := radios[seg.name]
				if len(got) != 1 {
					t.Fatalf("%v × %v, %s: %d segments are named %q", size.w, size.h, l, len(got), seg.name)
				}
				// A short window scrolls the inspector: a segment may be
				// partly out of sight, and is whole across all the same.
				if need := width(seg.name, seg.size, s.Semibold) + 2*segPad; got[0].UnclippedBounds.W < need {
					t.Errorf("%v × %v, %s: the segment %q is %v wide, and its word needs %v", size.w, size.h, l, seg.name, got[0].UnclippedBounds.W, need)
				}
			}
		}
		c.SetLanguage(i18n.EN, false)
		tt.Frame()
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
		"SSVE", "MEDIA", "Open media…", "INSPECTOR", "Video size", "Play", "Undo", "Redo", "Add text", "EN",
		"Save", "Load", "Export", "Select", "Blade", "Snap", "Delete", "Media", "Titles", "Captions", "Audio",
		"Clip", "Mix", "Guides", "Overview", "Fit", "720p 16:9 · 1280×720 · 30 fps",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("missing %q; have %v", want, tt.Texts())
		}
	}
	// the Mix tab holds the mixer and the tracks
	if err := tt.Click("Mix"); err != nil {
		t.Fatalf("Mix: %v", err)
	}
	for _, want := range []string{"AUDIO MIXER", "TRACKS", "+ Video", "+ Audio", "V1", "A1", "Music"} {
		if !tt.HasExactText(want) {
			t.Errorf("the Mix tab misses %q; have %v", want, tt.Texts())
		}
	}
	// A clip is cut on the timeline, and deleted from the one place its
	// rail has for that: neither is a command of the bar.
	if tt.HasExactText("Split") || buttons(tt, "Delete") != 1 {
		t.Errorf("the window offers to split, or to delete in %d places: %v", buttons(tt, "Delete"), tt.Texts())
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
	for _, name := range []string{"Undo", "Redo", "Delete"} {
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
	if err := tt.Click("Snapshot"); err != nil || !tt.HasText("Nothing to snapshot yet: add a clip first.") || h.snapshots != 0 {
		t.Fatalf("snapshot: %v %q %d", err, c.Status(), h.snapshots)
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
	for name, on := range map[string]bool{"Undo": true, "Redo": false, "Delete": true} {
		if named(t, tt, name).Disabled == on {
			t.Errorf("%s: disabled %v with a clip selected", name, !on)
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
	for _, absent := range []string{"SSVE", "Undo", "Export", "Save", "EN", "hello"} {
		if bare.HasExactText(absent) {
			t.Errorf("%q is drawn in the window though the page shows it", absent)
		}
	}
	if !bare.HasExactText("MEDIA") || !bare.HasExactText("Play") || !bare.HasExactText("Blade") || named(t, bare, "Time").Value != "00:00.0 / 00:00.0" {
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
	// C takes the blade and V the selection tool, N turns snapping off and
	// on, and the lamps of the rail follow the keys.
	tt.Key(0, gui.KeyC)
	if c.Tool() != editor.ToolBlade || !tt.Checked("Blade") || tt.Checked("Select") {
		t.Fatalf("C: the tool is %v", c.Tool())
	}
	tt.Key(0, gui.KeyV)
	if c.Tool() != editor.ToolSelect || tt.Checked("Blade") || !tt.Checked("Select") {
		t.Fatalf("V: the tool is %v", c.Tool())
	}
	tt.KeyPress(0, gui.KeyN)
	tt.KeyRepeat(0, gui.KeyN)
	tt.KeyRelease(0, gui.KeyN)
	if c.Snap() || tt.Checked("Snap") {
		t.Fatal("N should turn snapping off, once")
	}
	tt.Key(0, gui.KeyN)
	if !c.Snap() || !tt.Checked("Snap") {
		t.Fatal("N should turn snapping on again")
	}
	// Escape puts the blade down before it drops the selection
	c.Select(clips(c, "video-1")[1].ID)
	tt.Key(0, gui.KeyC)
	tt.Key(0, gui.KeyEscape)
	if c.Tool() != editor.ToolSelect || c.Selected() == "" {
		t.Fatalf("Escape with the blade in hand: tool %v, selected %q", c.Tool(), c.Selected())
	}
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

// The rail above the timeline has the tool in hand, whether edges snap,
// the one button that deletes, and a button to add a track of each kind
// that takes media.
func TestRailOfTools(t *testing.T) {
	tt, c, _ := window(t, Options{}, video)
	if !tt.Checked("Select") || tt.Checked("Blade") || !tt.Checked("Snap") {
		t.Fatal("a new editor has the selection tool in hand, and snaps")
	}
	// A lamp shows what the editor made of the click: the tool in hand
	// stays in hand when its button is clicked again.
	for range 2 {
		if err := tt.Click("Blade"); err != nil || c.Tool() != editor.ToolBlade || !tt.Checked("Blade") || tt.Checked("Select") {
			t.Fatalf("Blade: %v, the tool is %v", err, c.Tool())
		}
	}
	// With the blade in hand the pointer says where a press would cut, and
	// a press cuts the clip right there, whatever the playhead does.
	c.Seek(5 * sec)
	at := timelineAt(t, tt, c, 2500*timeline.Millisecond, laneVideo)
	tt.MoveTo(at)
	if got := tt.Cursor(); got != s.CursorCrosshair {
		t.Errorf("over a clip the blade's pointer is %v", got)
	}
	tt.Frame()
	if got := tt.Image().RGBAAt(int(at.X), int(at.Y)); !same(got, s.Hex(palette.PlayheadLight)) {
		t.Errorf("no line where the blade would cut: %v", got)
	}
	// too near an end of the clip there is nothing to cut, and the pointer says so
	tt.MoveTo(gui.Point{X: timelineAt(t, tt, c, 0, laneVideo).X + 2, Y: at.Y})
	if got := tt.Cursor(); got != s.CursorNotAllowed {
		t.Errorf("at the very start of a clip the blade's pointer is %v", got)
	}
	tt.MoveTo(timelineAt(t, tt, c, 3*sec, laneAudio))
	if got := tt.Cursor(); got != s.CursorDefault {
		t.Errorf("over an empty lane the blade's pointer is %v", got)
	}
	tt.ClickAt(at)
	v := clips(c, "video-1")
	if len(v) != 2 || v[0].Duration != 2500*timeline.Millisecond || v[1].Start != 2500*timeline.Millisecond || c.Playhead() != 5*sec {
		t.Fatalf("the blade cut %+v, with the playhead at %s", v, c.Playhead())
	}
	if c.Tool() != editor.ToolBlade {
		t.Fatal("the blade was put down by its cut")
	}
	if err := tt.Click("Select"); err != nil || c.Tool() != editor.ToolSelect || tt.Checked("Blade") {
		t.Fatalf("Select: %v", err)
	}
	if err := tt.Click("Snap"); err != nil || c.Snap() || tt.Checked("Snap") {
		t.Fatalf("Snap off: %v, %v", err, c.Snap())
	}
	if err := tt.Click("Snap"); err != nil || !c.Snap() || !tt.Checked("Snap") {
		t.Fatalf("Snap on: %v, %v", err, c.Snap())
	}

	// Delete takes out the selected clip, and is off with none selected.
	c.Select(v[1].ID)
	tt.Frame()
	if named(t, tt, "Delete").Disabled {
		t.Fatal("Delete is off with a clip selected")
	}
	if err := tt.Click("Delete"); err != nil || len(clips(c, "video-1")) != 1 || c.Selected() != "" {
		t.Fatalf("Delete: %v, %d clips", err, len(clips(c, "video-1")))
	}
	if !named(t, tt, "Delete").Disabled {
		t.Fatal("Delete is on with no clip selected")
	}

	// A track more of each kind: the timeline grows by a lane, the mixer
	// by a row, and a video track goes on top of the others.
	height := named(t, tt, "Timeline").UnclippedBounds.H
	if err := tt.Click("Mix"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Add video track"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Add audio track"); err != nil {
		t.Fatal(err)
	}
	var lanes []string
	for _, tr := range c.State().Tracks {
		lanes = append(lanes, tr.Label)
	}
	if want := []string{"Text", "V2", "V1", "A1", "A2", "Music"}; !slices.Equal(lanes, want) {
		t.Fatalf("the tracks are %v, want %v", lanes, want)
	}
	if got := named(t, tt, "Timeline").UnclippedBounds.H; got != height+2*(editor.LaneH+editor.LaneGap) || got != editor.Height(6) {
		t.Fatalf("with two tracks more the timeline is %v high, from %v", got, height)
	}
	for _, name := range []string{"Volume of V2", "Volume of V1", "Volume of A1", "Volume of A2", "Volume of Music", "Mute A2"} {
		named(t, tt, name)
	}
	// More lanes than the window has room for scroll: the timeline keeps
	// its place, and what is under it is not pushed out of the window.
	for range 3 {
		if err := tt.Click("Add audio track"); err != nil {
			t.Fatal(err)
		}
	}
	box := named(t, tt, "Timeline")
	if n := len(c.Project().Tracks); n != 9 || box.UnclippedBounds.H != editor.Height(9) || box.Bounds.H != editor.Height(maxLanes) {
		t.Fatalf("%d tracks in a timeline %v high, of which %v shows", n, box.UnclippedBounds.H, box.Bounds.H)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

// A click leaves the keyboard with the editor. The button that was clicked
// would otherwise keep Space and Enter for itself, and a row of choices the
// arrows: Space after a click on Snap would switch snapping again, and not
// play the film.
func TestAClickLeavesTheKeysToTheEditor(t *testing.T) {
	tt, c, _ := window(t, Options{}, video, voice)
	c.Select("")
	tt.Frame()
	tracks := len(c.Project().Tracks)
	// plays reports whether Space played the film, and stops it again.
	plays := func() bool {
		tt.Key(0, gui.KeySpace)
		played := c.Playing()
		c.Pause()
		tt.Frame()
		return played
	}

	// a button: neither Space nor Enter presses it again
	if err := tt.Click("Mix"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Add audio track"); err != nil {
		t.Fatal(err)
	}
	played := plays()
	tt.Key(0, gui.KeyEnter)
	if got := len(c.Project().Tracks); got != tracks+1 || !played || tt.Focused("Add audio track") {
		t.Fatalf("after a click on Add audio track there are %d tracks more, and Space played: %v", got-tracks, played)
	}
	// a button that stays pressed
	if err := tt.Click("Snap"); err != nil {
		t.Fatal(err)
	}
	if played := plays(); c.Snap() || !played {
		t.Fatalf("after a click on Snap, Space played: %v, and snapping is on: %v", played, c.Snap())
	}
	if err := tt.Click("Blade"); err != nil {
		t.Fatal(err)
	}
	if played := plays(); c.Tool() != editor.ToolBlade || !played {
		t.Fatalf("after a click on Blade, Space played: %v, with the tool %v in hand", played, c.Tool())
	}
	c.SetTool(editor.ToolSelect)
	// a row of choices: the arrows move the playhead, not the choice
	clickPill(t, tt, "Audio", 1)
	tt.Key(0, gui.KeyRight)
	tt.Key(0, gui.KeyRight)
	if !pill(t, tt, "Audio", 1).Checked || c.Playhead() != 66667 {
		t.Fatalf("after a click on Audio the arrows left the playhead at %d, and Audio chosen: %v", c.Playhead(), pill(t, tt, "Audio", 1).Checked)
	}
	// a file of the list: Space does not add it a second time
	if err := tt.Click("Add voice-over.wav to the timeline: + Audio"); err != nil {
		t.Fatal(err)
	}
	before := len(clips(c, "audio-1"))
	if played := plays(); len(clips(c, "audio-1")) != before || !played {
		t.Fatalf("after a click on + Audio, Space played: %v, and added %d clips", played, len(clips(c, "audio-1"))-before)
	}
	// a slider keeps the keyboard while it is held, its drag being one
	// step of history, and gives it back as it is let go
	c.Select("")
	if err := tt.Click("Mix"); err != nil {
		t.Fatal(err)
	}
	b := named(t, tt, "Volume of A1").Bounds
	y := b.Y + b.H/2
	tt.Press(gui.Point{X: b.X + b.W/2, Y: y}, 0)
	tt.MoveTo(gui.Point{X: b.X + b.W/4, Y: y})
	if !tt.Focused("Volume of A1") {
		t.Fatal("a slider that is held does not have the keyboard")
	}
	tt.Release(gui.Point{X: b.X + b.W/4, Y: y})
	tr, _ := c.Project().Track("audio-1")
	volume, at := tr.Volume, c.Playhead()
	tt.Key(0, gui.KeyRight)
	if tr, _ = c.Project().Track("audio-1"); tr.Volume != volume || volume >= 1 || c.Playhead() == at || tt.Focused("Volume of A1") {
		t.Fatalf("after a drag of the slider to %v an arrow left the volume at %v and the playhead at %d, from %d", volume, tr.Volume, c.Playhead(), at)
	}

	// A field that is typed in keeps the keyboard: Space is a letter
	// there, and so are the keys of the tools.
	if err := tt.Click("Media"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Search media"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Search media") {
		t.Fatal("a click on the search field did not give it the keyboard")
	}
	tt.Key(0, gui.KeySpace)
	tt.Key(0, gui.KeyC)
	tt.Type("voice")
	if c.Playing() || c.Tool() != editor.ToolSelect || c.MediaQuery() != "voice" {
		t.Fatalf("in the search field Space played: %v, C took the tool %v, and the search is %q", c.Playing(), c.Tool(), c.MediaQuery())
	}
	// and a click beside the field takes the keyboard back from it
	if err := tt.Click("Snap"); err != nil {
		t.Fatal(err)
	}
	if played := plays(); !played || tt.Focused("Search media") {
		t.Fatalf("after a click beside the search field, Space played: %v", played)
	}

	// A menu that a click opened has the keyboard, to be chosen from.
	c.Seek(0)
	tt.RightClickAt(timelineAt(t, tt, c, 2*sec, laneVideo))
	if len(offered(tt)) == 0 {
		t.Fatal("no menu")
	}
	tt.Key(0, gui.KeyDown)
	tt.Key(0, gui.KeyEnter)
	if v := clips(c, "video-1"); len(v) != 2 || v[1].Start != 2*sec || offered(tt) != nil {
		t.Fatalf("the first line of the menu, chosen with the keyboard: %+v, and the menu shows %q", v, offered(tt))
	}

	// A control reached with Tab keeps its keys.
	snap := c.Snap()
	if err := tt.Focus("Snap"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, gui.KeySpace)
	if c.Snap() == snap || c.Playing() || !tt.Focused("Snap") {
		t.Fatalf("Space on Snap, reached with the keyboard, left snapping %v and played: %v", c.Snap(), c.Playing())
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

// A right click on the timeline opens the menu of what it is on: a clip,
// or a track.
func TestRightClickOpensAMenu(t *testing.T) {
	tt, c, _ := window(t, Options{}, video, voice)
	// choose clicks a line of the menu that shows.
	choose := func(line string) {
		t.Helper()
		if !slices.Contains(offered(tt), line) {
			t.Fatalf("the menu has no %q: %q", line, offered(tt))
		}
		if err := tt.Click(line); err != nil {
			t.Fatal(err)
		}
		if offered(tt) != nil {
			t.Fatalf("the menu stayed open after %q was chosen", line)
		}
	}
	c.Seek(4 * sec)
	c.Select("")
	tt.Frame()
	if offered(tt) != nil {
		t.Fatalf("a menu shows before any click: %q", offered(tt))
	}
	tt.RightClickAt(timelineAt(t, tt, c, 2*sec, laneVideo))
	if want := []string{"Split here", "Split at playhead", "-", "Detach audio", "Mute clip", "Duplicate clip", "Freeze frame", "-", "Delete"}; !slices.Equal(offered(tt), want) {
		t.Fatalf("the menu of a video clip is %q", offered(tt))
	}
	if c.Selected() != clips(c, "video-1")[0].ID {
		t.Fatal("a right click selects the clip it is on")
	}
	// Split here cuts where the pointer was, not where the playhead is.
	choose("Split here")
	if v := clips(c, "video-1"); len(v) != 2 || v[1].Start != 2*sec {
		t.Fatalf("Split here: %+v", v)
	}
	c.Undo()
	tt.Frame()
	tt.RightClickAt(timelineAt(t, tt, c, 2*sec, laneVideo))
	choose("Split at playhead")
	if v := clips(c, "video-1"); len(v) != 2 || v[1].Start != 4*sec {
		t.Fatalf("Split at playhead: %+v", v)
	}
	c.Undo()
	// with the playhead outside the clip there is no cut at it to offer
	c.Seek(7 * sec)
	tt.Frame()
	tt.RightClickAt(timelineAt(t, tt, c, 2*sec, laneVideo))
	if got := offered(tt); slices.Contains(got, "Split at playhead") || !slices.Contains(got, "Split here") {
		t.Fatalf("with the playhead after the clip its menu is %q", got)
	}

	// Detach audio sets the sound of a video on an audio track, at the same
	// time, and mutes the video; one undo takes both back.
	choose("Detach audio")
	var sound timeline.Clip
	for _, tr := range c.Project().Tracks {
		for _, cl := range tr.Clips {
			if tr.Kind == timeline.TrackAudio && cl.AssetID == clips(c, "video-1")[0].AssetID {
				sound = cl
			}
		}
	}
	if v := clips(c, "video-1")[0]; sound.ID == "" || sound.Start != v.Start || sound.Duration != v.Duration || !v.Muted || c.Selected() != sound.ID {
		t.Fatalf("Detach audio: the video %+v, its sound %+v", v, sound)
	}
	// the voice has the first audio track from 0 to 8 s: the sound went to one of its own
	if n := len(c.Project().Tracks); n != 5 || !tt.HasExactText("A2") {
		t.Fatalf("%d tracks after the sound was detached: %v", n, tt.Texts())
	}
	// The video's menu now offers to let it sound again.
	tt.RightClickAt(timelineAt(t, tt, c, 2*sec, laneVideo))
	if got := offered(tt); !slices.Contains(got, "Unmute clip") || slices.Contains(got, "Mute clip") {
		t.Fatalf("the menu of a muted clip is %q", got)
	}
	// Escape closes a menu, and chooses nothing from it.
	tt.Key(0, gui.KeyEscape)
	if offered(tt) != nil || !clips(c, "video-1")[0].Muted {
		t.Fatalf("after Escape the menu is %q", offered(tt))
	}
	c.Undo()
	tt.Frame()
	if v := clips(c, "video-1")[0]; v.Muted || len(c.Project().Tracks) != 4 {
		t.Fatalf("after undo the video is %+v, on %d tracks", v, len(c.Project().Tracks))
	}
	// So does a click outside it.
	tt.RightClickAt(timelineAt(t, tt, c, 2*sec, laneVideo))
	tt.ClickAt(gui.Point{X: 4, Y: 4})
	if offered(tt) != nil || len(clips(c, "video-1")) != 1 {
		t.Fatalf("after a click outside it the menu is %q", offered(tt))
	}

	// A clip with fades can have them taken off.
	c.Select(clips(c, "video-1")[0].ID)
	c.SetFades(sec, sec)
	c.EndEdit()
	tt.Frame()
	tt.RightClickAt(timelineAt(t, tt, c, 3*sec, laneVideo))
	choose("Reset fades")
	if in, out := clips(c, "video-1")[0].Fades(); in != 0 || out != 0 {
		t.Fatalf("Reset fades left %s and %s", in, out)
	}
	tt.RightClickAt(timelineAt(t, tt, c, 3*sec, laneVideo))
	if slices.Contains(offered(tt), "Reset fades") {
		t.Fatalf("the menu of a clip with no fades is %q", offered(tt))
	}
	choose("Duplicate clip")
	if len(clips(c, "video-1")) != 2 {
		t.Fatalf("Duplicate clip left %d clips", len(clips(c, "video-1")))
	}
	tt.RightClickAt(timelineAt(t, tt, c, 9*sec, laneVideo))
	choose("Delete")
	if len(clips(c, "video-1")) != 1 {
		t.Fatalf("Delete left %d clips", len(clips(c, "video-1")))
	}

	// The header of a track, and a lane beside its clips, open the menu of
	// the track.
	tt.RightClickAt(headerAt(t, tt, 30, laneAudio))
	if want := []string{"Add video track", "Add audio track", "Add music track", "-", "Mute track", "Solo track", "Delete track"}; !slices.Equal(offered(tt), want) {
		t.Fatalf("the menu of a track is %q", offered(tt))
	}
	choose("Mute track")
	if err := tt.Click("Mix"); err != nil {
		t.Fatal(err)
	}
	if tr, _ := c.Project().Track("audio-1"); !tr.Muted || !tt.Checked("Mute A1") {
		t.Fatal("Mute track did not mute the track, or the mixer does not show it")
	}
	tt.RightClickAt(timelineAt(t, tt, c, 12*sec, laneAudio))
	if got := offered(tt); !slices.Contains(got, "Unmute track") {
		t.Fatalf("the menu of a muted track is %q", got)
	}
	choose("Add music track")
	if len(c.Project().Tracks) != 5 || !tt.HasExactText("Music 2") {
		t.Fatalf("Add music track: %d tracks", len(c.Project().Tracks))
	}
	// A track with nothing on it is deleted from its menu; the one video
	// track a film must have is not.
	tt.RightClickAt(timelineAt(t, tt, c, 2*sec, 4))
	choose("Delete track")
	if len(c.Project().Tracks) != 4 {
		t.Fatalf("Delete track left %d tracks", len(c.Project().Tracks))
	}
	tt.RightClickAt(headerAt(t, tt, 30, laneVideo))
	last := tt.AccessAll()
	off := false
	for _, a := range last {
		off = off || a.Role == gui.RoleMenuItem && a.Name == "Delete track" && a.Disabled
	}
	if !off {
		t.Fatalf("the only video track can be deleted: %q", offered(tt))
	}
	tt.Key(0, gui.KeyEscape)
	// the ruler has no menu
	box := named(t, tt, "Timeline")
	tt.RightClickAt(gui.Point{X: box.Bounds.X + c.Geometry().X(2*sec), Y: box.Bounds.Y + 6})
	if offered(tt) != nil {
		t.Fatalf("the ruler opened the menu %q", offered(tt))
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

func TestMediaListButtonsAndMissingBadge(t *testing.T) {
	tt, c, h := window(t, Options{}, video, voice, song)
	for _, want := range []string{"VIDEO", "holiday.mp4", "6.0s · 1280×720", "AUDIO", "voice-over.wav", "MUSIC", "soundtrack.mp3", "8.0s", "+ Video", "+ Audio", "+ Music", "3"} {
		if !tt.HasExactText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
	if count(tt, "missing") != 0 {
		t.Fatal("a file at hand is shown as missing")
	}
	// What a file is decides where it went, and which track its card offers
	// first; the other kind of sound track is one click away all the same.
	if len(clips(c, "audio-1")) != 1 || len(clips(c, "music-1")) != 1 || len(clips(c, "video-1")) != 1 {
		t.Fatalf("the files went to %d video, %d audio and %d music clips", len(clips(c, "video-1")), len(clips(c, "audio-1")), len(clips(c, "music-1")))
	}
	first := func(asset string) string {
		t.Helper()
		var names []string
		for name := range c.State().Places {
			if strings.HasPrefix(name, "add:"+asset+":") {
				names = append(names, name)
			}
		}
		slices.SortFunc(names, func(a, b string) int { return int(c.State().Places[a].X - c.State().Places[b].X) })
		if len(names) == 0 {
			t.Fatalf("the card of %s has no button: %v", asset, c.State().Places)
		}
		return strings.Join(names, " ")
	}
	film, speech, music := asset(t, c, video.Name), asset(t, c, voice.Name), asset(t, c, song.Name)
	if got, want := []string{first(film), first(speech), first(music)}, []string{"add:" + film + ":video", "add:" + speech + ":audio add:" + speech + ":music", "add:" + music + ":music add:" + music + ":audio"}; !slices.Equal(got, want) {
		t.Fatalf("the cards offer %q, want %q", got, want)
	}
	c.Seek(8 * sec)
	if err := tt.Click("Add voice-over.wav to the timeline: + Music"); err != nil {
		t.Fatal(err)
	}
	if m := clips(c, "music-1"); len(m) != 2 || m[1].Start != 8*sec {
		t.Fatalf("music %+v", m)
	}
	if err := tt.Click("Add soundtrack.mp3 to the timeline: + Audio"); err != nil || len(clips(c, "audio-1")) != 2 {
		t.Fatalf("+ Audio: %v", err)
	}
	if err := tt.Click("Add holiday.mp4 to the timeline: + Video"); err != nil || len(clips(c, "video-1")) != 2 {
		t.Fatalf("+ Video: %v", err)
	}
	// a file is taken out with its clips, and undo brings them back
	if err := tt.Click("Remove holiday.mp4"); err != nil {
		t.Fatal(err)
	}
	if len(c.Project().Assets) != 2 || len(clips(c, "video-1")) != 0 || tt.HasExactText("holiday.mp4") || !tt.HasExactText("2") {
		t.Fatalf("after Remove: %d assets, %d video clips, %v", len(c.Project().Assets), len(clips(c, "video-1")), tt.Texts())
	}
	if c.Status() != "Removed holiday.mp4 and its 2 clips. Undo brings them back." {
		t.Fatal(c.Status())
	}
	if _, told := c.State().Places["card:"+film]; told {
		t.Fatal("the place of a card that is gone is still told")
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
	if n := count(tt, "missing"); n != 3 {
		t.Fatalf("%d files shown as missing: %v", n, tt.Texts())
	}
	c.ImportAssets([]editor.Media{song})
	tt.Frame()
	if n := count(tt, "missing"); n != 2 || len(c.Project().Assets) != 3 {
		t.Fatalf("after relinking one: %d missing, %d assets", n, len(c.Project().Assets))
	}

	// with no media, the list says how to get some
	empty, ec, _ := window(t, Options{})
	if !empty.HasText("Drop video, picture or sound files anywhere in the window") {
		t.Fatalf("an empty list: %v", empty.Texts())
	}
	v := painter(ec)
	for kind, want := range map[timeline.Asset]string{
		{Kind: timeline.AssetVideo, Duration: 65 * sec, Width: 640, Height: 360}: "1:05 · 640×360",
		{Kind: timeline.AssetImage, Duration: 99, Width: 800, Height: 600}:       "800×600",
		{Kind: timeline.AssetAudio, Duration: 1500 * timeline.Millisecond}:       "1.5s",
		{Kind: timeline.AssetImage}: "",
	} {
		if got := v.assetMeta(kind); got != want {
			t.Errorf("assetMeta(%+v) = %q, want %q", kind, got, want)
		}
	}
}

// The list shows the kinds of media asked for, and the files whose names
// hold what is typed in its search field.
func TestMediaListFiltersAndSearches(t *testing.T) {
	tt, c, _ := window(t, Options{}, video, voice, song, photo)
	c.Select("") // the inspector is about the film: a file's name shows in the list alone
	tt.Frame()
	shown := func() (names []string) {
		tt.Frame()
		// a file's name shows in its card, and the monitor names what it shows
		for _, name := range []string{video.Name, voice.Name, song.Name, photo.Name} {
			if _, ok := c.State().Places["card:"+asset(t, c, name)]; ok {
				names = append(names, name)
			}
		}
		return names
	}
	if !tt.Checked("All") || len(shown()) != 4 || !tt.HasExactText("4") || !tt.HasExactText("IMAGE") {
		t.Fatalf("a new list shows %v", shown())
	}
	for _, tc := range []struct {
		pill string
		want []string
	}{{"Video", []string{video.Name}}, {"Image", []string{photo.Name}}, {"Audio", []string{voice.Name, song.Name}}} {
		nth := 0
		if tc.pill == "Audio" {
			nth = 1 // the rail of the bin has an Audio too
		}
		clickPill(t, tt, tc.pill, nth)
		if got := shown(); !slices.Equal(got, tc.want) || !pill(t, tt, tc.pill, nth).Checked || tt.Checked("All") {
			t.Errorf("%s shows %v, want %v", tc.pill, got, tc.want)
		}
		if want := fmt.Sprintf("%d/4", len(tc.want)); !tt.HasExactText(want) {
			t.Errorf("%s: the list does not count %s: %v", tc.pill, want, tt.Texts())
		}
	}
	// A file of the list is still added with one click, to the track of its kind.
	if err := tt.Click("Add soundtrack.mp3 to the timeline: + Music"); err != nil || len(clips(c, "music-1")) != 2 {
		t.Fatalf("+ Music in a filtered list: %v", err)
	}
	c.Select("")
	if err := tt.Click("All"); err != nil || len(shown()) != 4 {
		t.Fatalf("All: %v, %v", err, shown())
	}

	// The search is instant: each letter narrows the list, whatever its case.
	if err := tt.Focus("Search media"); err != nil {
		t.Fatal(err)
	}
	tt.Type("O")
	if got := shown(); !slices.Equal(got, []string{video.Name, voice.Name, song.Name, photo.Name}) {
		t.Fatalf("searching for O shows %v", got)
	}
	tt.Type("V")
	if got := shown(); !slices.Equal(got, []string{voice.Name}) || c.MediaQuery() != "OV" || !tt.HasExactText("1/4") {
		t.Fatalf("searching for OV shows %v", got)
	}
	// The keys that are shortcuts elsewhere type here: none cut, played or
	// took a tool.
	tt.Type("c s n")
	if c.Tool() != editor.ToolSelect || !c.Snap() || c.Playing() || len(clips(c, "audio-1")) != 1 {
		t.Fatal("typing in the search field ran shortcuts")
	}
	if !tt.HasExactText("No file of the list matches.") || len(shown()) != 0 {
		t.Fatalf("a search that finds nothing: %v", tt.Texts())
	}
	tt.Key(gui.Cmd, gui.KeyA)
	tt.Key(0, gui.KeyBackspace)
	if len(shown()) != 4 || c.MediaQuery() != "" {
		t.Fatalf("an emptied search shows %v", shown())
	}
	// Search and kind narrow together.
	tt.Type("o")
	clickPill(t, tt, "Audio", 1)
	if got := shown(); !slices.Equal(got, []string{voice.Name, song.Name}) {
		t.Fatalf("o among the sounds shows %v", got)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

// A card shows a small picture of its file: a frame of a video or a picture
// made small, once the host has it, and the waveform of a sound.
func TestMediaCardsShowTheirFiles(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("the tests of a js build run outside a browser, where the window is not drawn")
	}
	tt, c, _ := window(t, Options{}, video, voice)
	film, speech := asset(t, c, video.Name), asset(t, c, voice.Name)
	// middle is the pixel in the middle of the small picture of a card.
	middle := func(asset string) color.RGBA {
		t.Helper()
		tt.Frame()
		card, ok := c.State().Places["card:"+asset]
		if !ok {
			t.Fatalf("the place of the card of %s is not told: %v", asset, c.State().Places)
		}
		return tt.Image().RGBAAt(int(card.X+7+thumbW/2), int(card.Y+7+thumbH/2))
	}
	// Before the host has read a file: a mark of what it is, on the matte
	// for a picture, on the colour of its clips for a sound.
	if got := middle(speech); light(got) < light(color.RGBA{R: colAudio.R, G: colAudio.G, B: colAudio.B})-1 {
		t.Errorf("the card of a sound is %v before its waveform comes", got)
	}
	teal := []byte{0, 200, 180, 255}
	px := make([]byte, 0, 4*8*6)
	for range 8 * 6 {
		px = append(px, teal...)
	}
	if !c.SetThumb(film, 8, 6, px) {
		t.Fatal("the picture was not taken")
	}
	if got := middle(film); got != (color.RGBA{R: 0, G: 200, B: 180, A: 255}) {
		t.Errorf("the card of the video shows %v, not its picture", got)
	}
	// The waveform of a sound, loud all along: its bars fill the picture.
	if !c.SetWaveform(speech, loud(8, 8), 50) {
		t.Fatal("the waveform was not taken")
	}
	tt.Frame()
	card := c.State().Places["card:"+speech]
	img, bars := tt.Image(), 0
	for x := int(card.X) + 7 + 6; x < int(card.X)+7+thumbW-6; x++ {
		if got := img.RGBAAt(x, int(card.Y)+7+thumbH/2); light(got) > 200 {
			bars++
		}
	}
	if bars < thumbW/4 {
		t.Errorf("the card of a sound shows %d units of waveform", bars)
	}
	if st := c.State(); st.Pictures != 1 || st.Waveforms != 1 {
		t.Errorf("the editor counts %d pictures and %d waveforms", st.Pictures, st.Waveforms)
	}
}

// A card of the list is dragged onto a lane: its file lands there, where
// the lane takes its kind.
func TestCardsAreDraggedOntoTheTimeline(t *testing.T) {
	tt, c, _ := window(t, Options{}, video, voice)
	tt.Frame()
	speech := asset(t, c, voice.Name)
	card, ok := c.State().Places["card:"+speech]
	if !ok {
		t.Fatalf("the place of the card of %s is not told", voice.Name)
	}
	from := gui.Point{X: card.X + card.W/2, Y: card.Y + 14} // on its name
	tt.Drag(from, timelineAt(t, tt, c, 10*sec, laneMusic))
	if m := clips(c, "music-1"); len(m) != 1 || m[0].AssetID != speech || m[0].Start < 9*sec || m[0].Start > 11*sec {
		t.Fatalf("the voice dropped on the music lane: %+v", m)
	}
	// a sound has no place on a video track
	tt.Drag(from, timelineAt(t, tt, c, 10*sec, laneVideo))
	if len(clips(c, "video-1")) != 1 || len(clips(c, "music-1")) != 1 {
		t.Fatalf("a sound dropped on the video lane: %d video and %d music clips", len(clips(c, "video-1")), len(clips(c, "music-1")))
	}
}

// With no clip selected the inspector is about the film; with one, about it.
func TestInspectorFollowsTheSelection(t *testing.T) {
	tt, c, h := window(t, Options{}, video, photo)
	c.Select("")
	tt.Frame()
	if !tt.HasExactText("INSPECTOR") || !tt.HasExactText("720p 16:9 · 1280×720 · 30 fps") || !tt.Checked("720p") {
		t.Fatalf("the film's inspector: %v", tt.Texts())
	}
	// the film takes another shape, and the preview takes it with it
	if err := tt.Click("9:16"); err != nil {
		t.Fatal(err)
	}
	if p := c.Project(); p.Width != 1080 || p.Height != 1920 || !tt.HasExactText("Vertical 9:16 · 1080×1920 · 30 fps") {
		t.Fatalf("after 9:16: %d by %d, %v", p.Width, p.Height, tt.Texts())
	}
	if r := h.rect; math.Abs(float64(r[2]/r[3])-9.0/16) > 0.01 {
		t.Fatalf("the preview is at %v: not 9:16", r)
	}
	if err := tt.Click("4:5"); err != nil {
		t.Fatal(err)
	}
	if p := c.Project(); p.Width != 1080 || p.Height != 1350 || !tt.HasExactText("Portrait 4:5 · 1080×1350 · 30 fps") {
		t.Fatalf("after 4:5: %d by %d, %v", p.Width, p.Height, tt.Texts())
	}
	if r := h.rect; math.Abs(float64(r[2]/r[3])-4.0/5) > 0.01 {
		t.Fatalf("the preview is at %v: not 4:5", r)
	}
	c.Undo()
	c.Undo()
	tt.Frame()
	if !tt.Checked("720p") || tt.Checked("9:16") || tt.Checked("4:5") || !tt.HasExactText("720p 16:9 · 1280×720 · 30 fps") {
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
	if !tt.HasExactText("Custom size · 640×362 · 30 fps") || tt.Checked("720p") || tt.Checked("1080p") {
		t.Fatalf("a custom size: %v", tt.Texts())
	}
	c.ImportAssets([]editor.Media{video, photo}) // relinks

	// A clip of media: what it is, where, whether it is heard and its
	// fades, under a legend of their own. To cut it and to delete it are
	// not here: the rail of the timeline and the menu of the clip have them.
	id := clips(c, "video-1")[0].ID
	c.Select(id)
	tt.Frame()
	for _, want := range []string{"CLIP", "holiday.mp4", "Track", "V1", "Start", "0:00.0 · 6.0s long", "TRANSFORM", "Reset", "Scale", "Rotate", "0°", "Flip", "SPEED", "0.25×", "0.5×", "1×", "1.5×", "2×", "4×", "Mute audio", "Freeze frame", "FADES", "In", "Out", "0.0s"} {
		if !tt.HasExactText(want) {
			t.Fatalf("missing %q in the clip's inspector: %v", want, tt.Texts())
		}
	}
	if !tt.Checked("1×") || tt.Checked("2×") {
		t.Fatalf("initial speed state: 1x=%v 2x=%v", tt.Checked("1×"), tt.Checked("2×"))
	}
	if err := tt.Click("2×"); err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := c.Project().FindClip(id); cl.Speed != 2 || cl.Duration != 3*sec || !tt.Checked("2×") || tt.Checked("1×") {
		t.Fatalf("after 2x click: %+v", cl)
	}
	if err := tt.Click("1×"); err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := c.Project().FindClip(id); cl.Speed != 0 || cl.Duration != 6*sec || !tt.Checked("1×") {
		t.Fatalf("after 1x click: %+v", cl)
	}
	c.Undo()
	c.Undo()
	tt.Frame()
	radioChecked := func(name string) bool {
		for _, a := range tt.AccessAll() {
			if a.Role == gui.RoleRadio && a.Name == name {
				return a.Checked
			}
		}
		return false
	}
	if !named(t, tt, "Reset transform").Disabled || !radioChecked("Fit") || radioChecked("Fill") {
		t.Fatalf("initial transform state: reset disabled=%v, fit=%v, fill=%v", named(t, tt, "Reset transform").Disabled, radioChecked("Fit"), radioChecked("Fill"))
	}
	if err := tt.Click("Fill"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Rotate right"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Flip horizontal"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Flip vertical"); err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := c.Project().FindClip(id); cl.Transform != (timeline.Transform{Scale: timeline.ScaleFill, Rotation: 90, FlipH: true, FlipV: true}) {
		t.Fatalf("after transform clicks: %+v", cl.Transform)
	}
	if named(t, tt, "Reset transform").Disabled || !tt.HasExactText("90°") || !tt.Checked("Fill") || !tt.Checked("Flip horizontal") || !tt.Checked("Flip vertical") {
		t.Fatalf("transform controls did not update: %v", tt.Texts())
	}
	if err := tt.Click("Reset transform"); err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := c.Project().FindClip(id); !cl.Transform.IsZero() || !named(t, tt, "Reset transform").Disabled || !tt.HasExactText("0°") {
		t.Fatalf("after reset: %+v", cl.Transform)
	}
	// Audio clips do not show video transform controls or Freeze frame, but do show SPEED.
	c.ImportAssets([]editor.Media{voice})
	audID := clips(c, "audio-1")[0].ID
	c.Select(audID)
	tt.Frame()
	if tt.HasExactText("TRANSFORM") || !tt.HasExactText("SPEED") || tt.HasExactText("Freeze frame") {
		t.Fatalf("audio clip inspector: %v", tt.Texts())
	}
	c.Undo() // remove voice import so the rest of the test sees the original project
	c.Select(id)
	tt.Frame()
	if tt.HasExactText("INSPECTOR") || tt.HasExactText("Split") || buttons(tt, "Delete") != 1 {
		t.Fatalf("the inspector of a clip offers to split or to delete it: %v", tt.Texts())
	}
	for _, gone := range []string{"Split the clip at the playhead", "Delete the clip"} {
		if _, ok := tt.AccessNamed(gone); ok {
			t.Errorf("the inspector still has %q", gone)
		}
	}
	// it follows the clip as it is dragged
	tt.Drag(timelineAt(t, tt, c, 2*sec, laneVideo), timelineAt(t, tt, c, 14*sec, laneVideo))
	if got := clips(c, "video-1"); len(got) != 2 || got[1].ID != id || !tt.HasExactText(editor.FormatTime(got[1].Start)+" · 6.0s long") {
		t.Fatalf("after a drag: %+v, %v", got, tt.Texts())
	}
	c.Undo()
	tt.Frame()

	// A drag of a fade's slider is one step of history, the clip shows the
	// fade, and the slider follows what the timeline or undo make of it.
	steps := func() (n int) {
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
	before := steps()
	slider := named(t, tt, "Fade in time")
	if slider.Now != 0 || slider.Min != 0 || slider.Max != maxFade {
		t.Fatalf("the fade in slider reads %v of %v to %v", slider.Now, slider.Min, slider.Max)
	}
	b := slider.Bounds
	y := b.Y + b.H/2
	tt.Press(gui.Point{X: b.X + b.W/8, Y: y}, 0)
	for _, f := range []float32{0.2, 0.3, 0.5, 0.4} {
		tt.MoveTo(gui.Point{X: b.X + b.W*f, Y: y})
	}
	tt.Release(gui.Point{X: b.X + b.W*0.4, Y: y})
	in, out := clips(c, "video-1")[0].Fades()
	if in < 1500*timeline.Millisecond || in > 2500*timeline.Millisecond || out != 0 || !tt.HasExactText(c.Length(in)) {
		t.Fatalf("the fade in is %s, the fade out %s: %v", in, out, tt.Texts())
	}
	if got := steps(); got != before+1 {
		t.Fatalf("the drag left %d steps, want one", got-before)
	}
	// the handle of the fade, drawn out on the clip itself
	g := c.Geometry()
	box := named(t, tt, "Timeline")
	_, outX, ok := g.FadeHandles(clips(c, "video-1")[0])
	if !ok {
		t.Fatal("the clip is too narrow for fade handles")
	}
	grip := gui.Point{X: box.Bounds.X + outX, Y: box.Bounds.Y + editor.LaneY(laneVideo) + editor.ClipInset + editor.FadeTop}
	tt.MoveTo(grip)
	if got := tt.Cursor(); got != s.CursorResizeEW {
		t.Errorf("over the handle of a fade the pointer is %v", got)
	}
	tt.Drag(grip, gui.Point{X: grip.X - g.Width(sec), Y: grip.Y})
	if _, out = clips(c, "video-1")[0].Fades(); out != sec {
		t.Fatalf("the handle drew the fade out to %s", out)
	}
	if got := named(t, tt, "Fade out time").Now; got != 1 {
		t.Fatalf("the fade out slider reads %v after the handle was drawn out", got)
	}
	c.Undo()
	c.Undo()
	tt.Frame()
	if in, out := named(t, tt, "Fade in time").Now, named(t, tt, "Fade out time").Now; in != 0 || out != 0 {
		t.Fatalf("after two undos the sliders read %v and %v", in, out)
	}

	// The clip alone is muted, and heard again.
	if tt.Checked("Mute clip") {
		t.Fatal("a new clip is muted")
	}
	if err := tt.Click("Mute clip"); err != nil || !clips(c, "video-1")[0].Muted || !tt.Checked("Mute clip") {
		t.Fatalf("Mute clip: %v, %+v", err, clips(c, "video-1")[0])
	}
	c.Undo()
	tt.Frame()
	if tt.Checked("Mute clip") || clips(c, "video-1")[0].Muted {
		t.Fatal("the switch did not follow undo")
	}
	// Clicking Freeze frame inserts a frozen clip, selects it, shows Frozen frame badge and hides SPEED.
	c.Seek(2 * sec)
	tt.Frame()
	if err := tt.Click("Freeze frame"); err != nil {
		t.Fatal(err)
	}
	if v := clips(c, "video-1"); len(v) != 4 || !v[1].Freeze || !tt.HasExactText("Frozen frame") || tt.HasExactText("SPEED") || !tt.HasExactText("TRANSFORM") {
		t.Fatalf("after Freeze frame click: clips=%d texts=%v", len(v), tt.Texts())
	}
	c.Undo()
	c.Select(id)
	tt.Frame()
	// A picture has fades and no sound or speed; neither has a video whose
	// file holds none.
	c.Select(clips(c, "video-1")[1].ID)
	tt.Frame()
	if _, ok := tt.AccessNamed("Mute clip"); ok || !tt.HasExactText("forest.jpg") || tt.HasExactText("SPEED") {
		t.Fatalf("the inspector of a picture: %v", tt.Texts())
	}
	named(t, tt, "Fade in time")
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

func TestTextIsEditedInTheInspector(t *testing.T) {
	tt, c, _ := window(t, Options{}, video)
	tt.Resize(1440, 900) // the whole inspector of a text, its fades too, is in view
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
	if !tt.HasExactText("PRESET") || !tt.HasExactText("TEXT") || !tt.HasExactText("STYLE") || !tt.HasExactText("FADES") || value() != editor.DefaultText ||
		!tt.Checked("Bottom") || !tt.Checked("Center") || !tt.Checked("White") || !tt.Checked("None") {
		t.Fatalf("a new text in the inspector: %q, %v", value(), tt.Texts())
	}
	base := steps()

	// The words are typed in place. The keys that are shortcuts elsewhere
	// type here: S does not split, Space does not play, C takes no blade.
	if err := tt.Focus("Overlay text"); err != nil {
		t.Fatal(err)
	}
	tt.Key(gui.Cmd, gui.KeyA)
	tt.Type("Sea side sunset, in cinema")
	if words() != "Sea side sunset, in cinema" || c.Playing() || c.Tool() != editor.ToolSelect || !c.Snap() || len(clips(c, "video-1")) != 1 || len(clips(c, "text-1")) != 1 {
		t.Fatalf("typed %q: playing %v, tool %v, %d video clips", words(), c.Playing(), c.Tool(), len(clips(c, "video-1")))
	}
	tt.Key(gui.Cmd, gui.KeyA)
	tt.Type("Sea side sunset")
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
	for _, pick := range []string{"Left", "Top", "Coral", "Accent"} {
		if err := tt.Click(pick); err != nil {
			t.Fatalf("%s: %v", pick, err)
		}
	}
	if got := look(); got != (editor.TextLook{Row: 0, Column: 0, Color: 3, Backdrop: 3}) {
		t.Fatalf("the look is %+v", got)
	}
	if !tt.Checked("Left") || tt.Checked("Center") || !tt.Checked("Top") || !tt.Checked("Coral") || !tt.Checked("Accent") || tt.Checked("None") {
		t.Fatalf("the controls do not show the look: %v", tt.Texts())
	}
	c.Undo() // the backdrop
	c.Undo() // the colour
	tt.Frame()
	if got := look(); got != (editor.TextLook{Row: 0, Column: 0, Color: 0, Backdrop: 0}) || tt.Checked("Accent") || !tt.Checked("White") || !tt.Checked("None") {
		t.Fatalf("after two undos the look is %+v", got)
	}
	// A preset is one click, and the fields stay open to change.
	if err := tt.Click("Lower third"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := look(); got != (editor.TextLook{Row: 2, Column: 0, Color: 0, Backdrop: 3}) {
		t.Fatalf("the look after the preset is %+v", got)
	}
	if err := tt.Click("Right"); err != nil {
		t.Fatal(err)
	}
	if cl, _ := c.SelectedText(); cl.Overlay.Style != timeline.StyleLower || cl.Overlay.Align != timeline.AlignRight || !tt.Checked("Right") || !tt.Checked("Accent") {
		t.Fatalf("a field changed after a preset: %+v", cl.Overlay)
	}
	c.Undo()
	c.Undo() // the alignment, and the preset
	tt.Frame()

	// The words may be of several lines: Enter breaks a line, all of it one
	// step of history.
	was := steps()
	if err := tt.Focus("Overlay text"); err != nil {
		t.Fatal(err)
	}
	tt.Key(gui.Cmd, gui.KeyA)
	tt.Type("Jane Doe")
	tt.Key(0, gui.KeyEnter)
	tt.Type("Director")
	if words() != "Jane Doe\nDirector" || c.Playing() {
		t.Fatalf("two lines typed: %q", words())
	}
	if err := tt.Focus("Fade in time"); err != nil {
		t.Fatal(err)
	}
	if got := steps(); got != was+1 {
		t.Fatalf("two lines are %d steps, not one", got-was)
	}

	// A drag of the size slider is one step, in whole steps of the slider, and the slider follows undo.
	size := named(t, tt, "Text size")
	sb := size.Bounds
	sy := sb.Y + sb.H/2
	tt.Press(gui.Point{X: sb.X + sb.W/4, Y: sy}, 0)
	for _, f := range []float32{0.3, 0.5, 0.7, 0.6} {
		tt.MoveTo(gui.Point{X: sb.X + sb.W*f, Y: sy})
	}
	tt.Release(gui.Point{X: sb.X + sb.W*0.6, Y: sy})
	if cl, _ := c.SelectedText(); cl.Overlay.Size <= 0.05 || cl.Overlay.Size >= timeline.MaxTextSize || math.Abs(cl.Overlay.Size/timeline.TextSizeStep-math.Round(cl.Overlay.Size/timeline.TextSizeStep)) > 1e-6 {
		t.Fatalf("a drag of the size left %v", cl.Overlay.Size)
	}
	if got := steps(); got != was+2 {
		t.Fatalf("the size drag made %d steps, want one", got-was-1)
	}
	c.Undo()
	tt.Frame()
	if got := named(t, tt, "Text size").Now; math.Abs(got-8) > 1e-6 {
		t.Fatalf("after undo the size slider reads %v, want 8", got)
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
	// the slider was dragged to 3.75 s: the clip is 3 s long and fades in for half a second
	cl, _ := c.SelectedText()
	if out := cl.Overlay.FadeOut; out != cl.Duration-cl.Overlay.FadeIn || out != 2500*timeline.Millisecond || !tt.HasExactText("2.5s") {
		t.Fatalf("the fade out is %s: %v", out, tt.Texts())
	}
	if got := named(t, tt, "Fade out time").Now; got != 2.5 {
		t.Fatalf("the slider of the fade out reads %v, not what the clip took", got)
	}
	if got := steps(); got != before+1 {
		t.Fatalf("the drag left %d steps, want one", got-before)
	}

	// Another text selected: its words and its look show.
	c.Seek(4 * sec)
	c.AddText("Chapter two", 0, 0)
	tt.Frame()
	if value() != "Chapter two" || !tt.Checked("Center") || !tt.Checked("Bottom") || !tt.HasExactText("0:04.0 · 3.0s long") {
		t.Fatalf("second clip: %q %v", value(), tt.Texts())
	}
	c.Select(first)
	tt.Frame()
	if value() != "Jane Doe\nDirector" || !tt.Checked("Left") || !tt.Checked("Top") {
		t.Fatalf("first clip again: %q", value())
	}
	// A clip of media has no words to type.
	c.Select(clips(c, "video-1")[0].ID)
	tt.Frame()
	if _, ok := tt.AccessNamed("Overlay text"); ok || !tt.HasExactText("CLIP") {
		t.Fatalf("a video clip is selected: %v", tt.Texts())
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

func TestMixerSliderDragIsOneUndoStep(t *testing.T) {
	tt, c, _ := window(t, Options{}, voice)
	for c.CanUndo() {
		c.Undo()
	}
	c.Redo()
	if err := tt.Click("Mix"); err != nil {
		t.Fatal(err)
	}
	slider := named(t, tt, "Volume of A1")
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
	if got := named(t, tt, "Volume of A1"); got.Now != tr.Volume || got.Min != 0 || got.Max != 2 {
		t.Fatalf("slider reads %v after redo, the track is at %v", got.Now, tr.Volume)
	}
	c.Undo()
	tt.Frame()
	if got := named(t, tt, "Volume of A1"); got.Now != 1 || count(tt, "100%") != 3 {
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
	if !tt.Checked("Mute Music") || tt.Checked("Mute A1") || tt.Checked("Mute V1") {
		t.Fatal("the toggles do not show which track is muted")
	}
	c.Undo()
	tt.Frame()
	if tt.Checked("Mute Music") {
		t.Fatal("the toggle did not follow undo")
	}
	// The text track sounds nothing, and has no row.
	if _, ok := tt.AccessNamed("Volume of Text"); ok {
		t.Fatal("the mixer has a row for the text track")
	}
}

func TestTimelinePointerAndWheel(t *testing.T) {
	tt, c, _ := window(t, Options{}, video, voice)
	// drag the video clip 2 s later
	from, to := timelineAt(t, tt, c, 3*sec, laneVideo), timelineAt(t, tt, c, 5*sec, laneVideo)
	tt.Drag(from, to)
	if v := clips(c, "video-1"); v[0].Start != 2*sec || c.Selected() != v[0].ID {
		t.Fatalf("drag: %+v", v)
	}
	// a drag the system takes away is discarded
	tt.Press(timelineAt(t, tt, c, 3*sec, laneVideo), 0)
	tt.MoveTo(timelineAt(t, tt, c, 9*sec, laneVideo))
	if !c.Dragging() || clips(c, "video-1")[0].Start == 2*sec {
		t.Fatal("no drag under way")
	}
	tt.CancelPress()
	if c.Dragging() || clips(c, "video-1")[0].Start != 2*sec {
		t.Fatalf("cancel kept the drag: %+v", clips(c, "video-1"))
	}
	// and so is one that Escape drops, whatever the pointer does next
	tt.Press(timelineAt(t, tt, c, 3*sec, laneVideo), 0)
	tt.MoveTo(timelineAt(t, tt, c, 9*sec, laneVideo))
	tt.Key(0, gui.KeyEscape)
	tt.MoveTo(timelineAt(t, tt, c, 10*sec, laneVideo))
	tt.Release(timelineAt(t, tt, c, 10*sec, laneVideo))
	if c.Dragging() || clips(c, "video-1")[0].Start != 2*sec || c.Selected() == "" {
		t.Fatalf("Escape kept the drag: %+v", clips(c, "video-1"))
	}
	// the sound goes to the Music lane when dragged there
	tt.Drag(timelineAt(t, tt, c, 4*sec, laneAudio), timelineAt(t, tt, c, 4*sec, laneMusic))
	if len(clips(c, "audio-1")) != 0 || len(clips(c, "music-1")) != 1 {
		t.Fatal("drag from Audio to Music")
	}
	// a press on the ruler moves the playhead
	box := named(t, tt, "Timeline")
	tt.ClickAt(gui.Point{X: box.Bounds.X + c.Geometry().X(6*sec), Y: box.Bounds.Y + 6})
	if c.Playhead() != 6*sec {
		t.Fatalf("playhead %s", c.Playhead())
	}
	// the mark in the header of a track that sounds mutes it, and lets it be heard again
	mark := headerAt(t, tt, editor.HeaderW-editor.MuteW/2-2, laneMusic)
	tt.ClickAt(mark)
	if err := tt.Click("Mix"); err != nil {
		t.Fatal(err)
	}
	if tr, _ := c.Project().Track("music-1"); !tr.Muted || !tt.Checked("Mute Music") {
		t.Fatal("the mark in the header did not mute its track")
	}
	tt.ClickAt(mark)
	if tr, _ := c.Project().Track("music-1"); tr.Muted {
		t.Fatal("the mark in the header did not let its track be heard again")
	}
	// the timeline told the editor how wide it is
	c.Fit()
	if g := c.Geometry(); math.Abs(float64(g.X(8*sec)-(box.Bounds.W-editor.FitPad))) > 0.5 {
		t.Fatalf("Fit: the end of the film is drawn at %v of %v", g.X(8*sec), box.Bounds.W)
	}
	c.ZoomAt(60/c.Geometry().PxPerSec, 0)

	// the pointer shows what a press would take hold of
	edge := timelineAt(t, tt, c, 2*sec, laneVideo)
	in, _, ok := c.Geometry().FadeHandles(clips(c, "video-1")[0])
	if !ok {
		t.Fatal("the clip is too narrow for fade handles")
	}
	for _, tc := range []struct {
		name string
		at   gui.Point
		want s.CursorShape
	}{
		{"the body of a clip", timelineAt(t, tt, c, 5*sec, laneVideo), s.CursorGrab},
		{"the start of a clip", gui.Point{X: edge.X + 3, Y: edge.Y}, s.CursorResizeEW},
		{"the end of a clip", gui.Point{X: timelineAt(t, tt, c, 8*sec, laneVideo).X - 3, Y: edge.Y}, s.CursorResizeEW},
		{"the handle of a fade", gui.Point{X: box.Bounds.X + in, Y: box.Bounds.Y + editor.LaneY(laneVideo) + editor.ClipInset + editor.FadeTop}, s.CursorResizeEW},
		{"the ruler", gui.Point{X: edge.X, Y: box.Bounds.Y + 6}, s.CursorPointer},
		{"the mark that mutes a track", mark, s.CursorPointer},
		{"the name of a track", headerAt(t, tt, 30, laneVideo), s.CursorDefault},
		{"an empty lane", timelineAt(t, tt, c, 3*sec, laneAudio), s.CursorDefault},
	} {
		tt.MoveTo(tc.at)
		if got := tt.Cursor(); got != tc.want {
			t.Errorf("over %s the pointer is %v, want %v", tc.name, got, tc.want)
		}
	}

	// Ctrl and the wheel zoom about the pointer
	at := timelineAt(t, tt, c, 4*sec, laneVideo)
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
	_, c, _ := window(t, Options{}, video, voice, song)
	c.Seek(0)
	c.AddText("Title", 0, 0)
	c.Seek(7500 * timeline.Millisecond)
	v := painter(c)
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
	for lane, want := range []s.Color{colText, colVideo, colAudio, colMusic} {
		if got := low(img, sec, lane); !same(got, want) {
			t.Errorf("lane %d at 1 s is %v, want %v", lane, got, want)
		}
	}
	if got := low(img, 10*sec, laneVideo); same(got, colVideo) {
		t.Error("a clip is drawn where the video lane is empty")
	}
	// the window is light here: the playhead and the ring are those of a light page
	head, ring := s.Hex(palette.PlayheadLight), s.Hex(palette.Light.Text)
	if got := low(img, 7500*timeline.Millisecond, laneVideo); !same(got, head) {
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
	mid := int(editor.LaneY(laneText) + editor.LaneH/2 + 9) // beside the grip of a handle
	if got := img.RGBAAt(int(g.X(0))+2, mid); !same(got, ring) {
		t.Errorf("no handle at the start of the selected clip: %v", got)
	}
	if got := img.RGBAAt(int(g.X(3*sec))-4, mid); !same(got, ring) {
		t.Errorf("no handle at the end of the selected clip: %v", got)
	}
	if got := img.RGBAAt(int(g.X(sec)), int(editor.LaneY(laneText))+editor.ClipInset); !same(got, ring) {
		t.Errorf("no ring along the top of the selected clip: %v", got)
	}
	if got := img.RGBAAt(int(g.X(0))+2, int(editor.LaneY(laneVideo)+editor.LaneH/2+9)); !same(got, colVideo) {
		t.Errorf("a handle on a clip that is not selected: %v", got)
	}
	// A clip too narrow for handles keeps its ring.
	c.Zoom(0.01)
	img = render()
	g = c.Geometry()
	if w := g.Width(3 * sec); editor.Handled(w) {
		t.Fatalf("at the least zoom the text is %v wide", w)
	}
	if got := img.RGBAAt(int(g.X(1500*timeline.Millisecond)), int(editor.LaneY(laneText)+editor.LaneH/2)); !same(got, colText) {
		t.Errorf("a narrow selected clip is covered by handles: %v", got)
	}
	c.ZoomAt(editor.DefaultZoom/c.Geometry().PxPerSec, editor.HeaderW)
	if c.Geometry().PxPerSec != editor.DefaultZoom || c.Geometry().Scroll != 0 {
		t.Fatalf("%+v", c.Geometry())
	}

	// While an edge is snapped, a line shows where to.
	g = c.Geometry()
	c.Seek(0)
	c.Press(g.X(sec), editor.LaneY(laneVideo)+editor.LaneH/2) // the video, 0 s to 6 s: its end to where the sounds end
	c.Move(g.X(3*sec)-4, editor.LaneY(laneVideo)+editor.LaneH/2)
	at, ok := c.SnapGuide()
	if !ok || at != 8*sec {
		t.Fatalf("the drag did not snap to the end of the sounds: %s %v", at, ok)
	}
	img = render()
	guide := gui.LightTheme().Resolve(s.Palette.Accent)
	if got := img.RGBAAt(int(g.X(8*sec)), int(editor.LaneY(laneVideo)+10)); !same(got, guide) {
		t.Errorf("no guide at 8 s: %v, want %v", got, guide)
	}
	c.CancelPointer()
	if got := render().RGBAAt(int(g.X(8*sec))+3, int(editor.LaneY(laneVideo)+10)); same(got, guide) {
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
	c.ScrollBy(-1e9)

	// The header of a track that sounds has the mark that mutes it, lit
	// while it does; the text track has none.
	accent := gui.LightTheme().Resolve(s.Palette.Accent)
	lamp := func(img *image.RGBA, lane int) color.RGBA {
		return img.RGBAAt(editor.HeaderW-editor.MuteW+(editor.MuteW-muteBox)/2, int(editor.LaneY(lane)+editor.LaneH/2))
	}
	img = render()
	for lane := range 4 {
		if got := lamp(img, lane); same(got, accent) {
			t.Errorf("the mark of lane %d is lit though its track sounds: %v", lane, got)
		}
	}
	c.SetMute("audio-1", true)
	img = render()
	if got := lamp(img, laneAudio); !same(got, accent) {
		t.Errorf("the mark of a muted track is %v, want %v", got, accent)
	}
	if got := lamp(img, laneMusic); same(got, accent) {
		t.Errorf("the mark of the track under a muted one is lit: %v", got)
	}
	c.Undo()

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
	if !same(low(img, sec, 0), colMusic) || !same(low(img, sec, 3), colText) {
		t.Fatalf("lanes after reordering: %v %v", low(img, sec, 0), low(img, sec, 3))
	}

	// an empty timeline says what it is for
	e := painter(editor.NewController(&host{}, &clock{}, timeline.New("e")))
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

// A clip that plays a file shows the waveform of the stretch it plays: a
// sound in all of it, a video along its foot.
func TestClipsShowTheirWaveforms(t *testing.T) {
	_, c, _ := window(t, Options{}, video, voice)
	c.Select("")
	v := painter(c)
	render := func() *image.RGBA { return gui.RenderDraw(1000, int(editor.Height(4)), 1, v.paintTimeline) }
	g := c.Geometry()
	// bar is how light the clip of a lane is where the bar of a waveform
	// stands at a time, dy above the foot of the clip.
	bar := func(img *image.RGBA, at timeline.Us, lane int, dy float32) float64 {
		x := editor.HeaderW + int((g.X(at)-editor.HeaderW)/barStep)*barStep
		return light(img.RGBAAt(x, int(editor.LaneY(lane)+editor.LaneH-editor.ClipInset-dy)))
	}
	plainVideo, plainAudio := light(color.RGBA{R: colVideo.R, G: colVideo.G, B: colVideo.B}), light(color.RGBA{R: colAudio.R, G: colAudio.G, B: colAudio.B})
	img := render()
	if got := bar(img, sec, laneVideo, 4); got != plainVideo {
		t.Fatalf("a video whose sound is not read yet shows a waveform: %v", got)
	}
	// The video is loud for its first three seconds and silent after; the
	// voice is loud all along.
	if !c.SetWaveform(asset(t, c, video.Name), loud(3, 6), 50) || !c.SetWaveform(asset(t, c, voice.Name), loud(8, 8), 50) {
		t.Fatal("the waveforms were not taken")
	}
	img = render()
	if loudAt, quietAt := bar(img, sec, laneVideo, 6), bar(img, 5*sec, laneVideo, 6); loudAt < plainVideo+40 || quietAt > plainVideo {
		t.Errorf("the foot of the video is %v where it is loud and %v where it is silent, on %v", loudAt, quietAt, plainVideo)
	}
	// above its foot the video keeps its colour: the picture is what it is
	if got := bar(img, sec, laneVideo, stripH+6); got != plainVideo {
		t.Errorf("the waveform of a video is drawn above its foot: %v", got)
	}
	// a sound shows its waveform in all of the clip under its name
	if mid, top := bar(img, sec, laneAudio, 12), bar(img, sec, laneAudio, editor.LaneH-2*editor.ClipInset-nameBand-1); mid < plainAudio+40 || top < plainAudio+40 {
		t.Errorf("the voice is %v in its middle and %v under its name, on %v", mid, top, plainAudio)
	}

	// Cut from the front, a clip shows what it still plays: the video from
	// its fourth second on is silent.
	c.Seek(4 * sec)
	c.SplitAtPlayhead()
	second := clips(c, "video-1")[1]
	if second.In != 4*sec {
		t.Fatalf("the second part plays from %s", second.In)
	}
	c.Select("")
	img = render()
	if first, rest := bar(img, sec, laneVideo, 6), bar(img, 5*sec, laneVideo, 6); first < plainVideo+40 || rest > plainVideo {
		t.Errorf("after the cut the foot of the video is %v in its first part and %v in its second", first, rest)
	}
	c.Undo()

	// A muted clip, and the clips of a muted track, show their waveforms
	// faintly: they are there, and not heard.
	heard := bar(render(), sec, laneAudio, 12)
	c.SetMute("audio-1", true)
	if faint := bar(render(), sec, laneAudio, 12); faint >= heard || faint <= plainAudio {
		t.Errorf("the waveform of a muted track is %v, of one that sounds %v, on %v", faint, heard, plainAudio)
	}
}

// The fades of a clip are drawn over it: a curve, with what the fade has
// not shown yet darkened, and a handle where each fade ends on the clip
// that is selected or under the pointer.
func TestClipsShowTheirFades(t *testing.T) {
	_, c, _ := window(t, Options{}, video)
	id := clips(c, "video-1")[0].ID
	v := painter(c)
	render := func() *image.RGBA { return gui.RenderDraw(1000, int(editor.Height(4)), 1, v.paintTimeline) }
	g := c.Geometry()
	top, foot := int(editor.LaneY(laneVideo))+editor.ClipInset, int(editor.LaneY(laneVideo)+editor.LaneH)-editor.ClipInset
	plain := light(color.RGBA{R: colVideo.R, G: colVideo.G, B: colVideo.B})
	c.Select("")
	img := render()
	if a, b := light(img.RGBAAt(int(g.X(0))+20, top+8)), light(img.RGBAAt(int(g.X(6*sec))-20, top+8)); a != plain || b != plain {
		t.Fatalf("a clip with no fades is %v and %v at its ends, on %v", a, b, plain)
	}
	c.Select(id)
	c.SetFades(2*sec, sec)
	c.EndEdit()
	c.Select("")
	img = render()
	// what the fade in has not shown yet, and what the fade out has taken
	// away, are darker; the middle of the clip is as it was
	if got := light(img.RGBAAt(int(g.X(0))+20, top+8)); got > plain-20 {
		t.Errorf("the start of a clip that fades in is %v, on %v", got, plain)
	}
	if got := light(img.RGBAAt(int(g.X(6*sec))-12, top+8)); got > plain-20 {
		t.Errorf("the end of a clip that fades out is %v, on %v", got, plain)
	}
	if got := light(img.RGBAAt(int(g.X(3500*timeline.Millisecond)), foot-6)); got != plain {
		t.Errorf("the middle of a clip with fades is %v, on %v", got, plain)
	}
	// under the curve the clip shows: at the foot of the fade's end
	if got := light(img.RGBAAt(int(g.X(2*sec))-8, foot-4)); got != plain {
		t.Errorf("under the curve of its fade the clip is %v, on %v", got, plain)
	}
	// the curve itself is a light line, which crosses the middle of the
	// clip's height in the middle of the fade
	crossed := false
	for x := int(g.X(sec)) - 4; x <= int(g.X(sec))+4; x++ {
		crossed = crossed || light(img.RGBAAt(x, (top+foot)/2)) > plain+60
	}
	if !crossed {
		t.Error("no curve crosses the middle of the fade in")
	}

	// The handles: none on a clip that is neither selected nor under the
	// pointer, one at the end of each fade on one that is, and none while
	// the blade is in hand.
	in, out, ok := g.FadeHandles(clips(c, "video-1")[0])
	if !ok || in != g.X(2*sec) || out != g.X(5*sec) {
		t.Fatalf("the handles of the fades are at %v and %v", in, out)
	}
	knob := func(img *image.RGBA, x float32) bool {
		return same(img.RGBAAt(int(x), top+editor.FadeTop), colOnClip)
	}
	if knob(img, in) || knob(img, out) {
		t.Error("a clip that is not selected shows the handles of its fades")
	}
	c.Select(id)
	if img = render(); !knob(img, in) || !knob(img, out) {
		t.Error("the selected clip does not show the handles of its fades")
	}
	c.Select("")
	v.hot = hover{clip: id}
	if img = render(); !knob(img, in) || !knob(img, out) {
		t.Error("the clip under the pointer does not show the handles of its fades")
	}
	c.SetTool(editor.ToolBlade)
	if img = render(); knob(img, in) || knob(img, out) {
		t.Error("the handles of the fades show with the blade in hand")
	}
	// The blade's line: where it would cut the clip under the pointer.
	v.hot = hover{clip: id, cut: 3500 * timeline.Millisecond, ok: true}
	img = render()
	if got := img.RGBAAt(int(g.X(3500*timeline.Millisecond)), (top+foot)/2); !same(got, s.Hex(palette.PlayheadLight)) {
		t.Errorf("no line where the blade would cut: %v", got)
	}
}

// A file dragged from the list shows where it would land: an outline as
// long as its clip, in the accent where the lane takes it.
func TestDraggedFileShowsWhereItLands(t *testing.T) {
	_, c, _ := window(t, Options{}, video, voice)
	v := painter(c)
	g := c.Geometry()
	accent, danger := gui.LightTheme().Resolve(s.Palette.Accent), gui.LightTheme().Resolve(s.Palette.Danger)
	edge := func(lane int) color.RGBA {
		v.ghost = ghost{on: true, asset: asset(t, c, voice.Name), x: g.X(10 * sec), y: editor.LaneY(lane) + 10}
		img := gui.RenderDraw(1000, int(editor.Height(4)), 1, v.paintTimeline)
		return img.RGBAAt(int(g.X(12*sec)), int(editor.LaneY(lane))+editor.ClipInset)
	}
	if got := edge(laneMusic); !same(got, accent) {
		t.Errorf("the outline of a sound over the music lane is %v, want %v", got, accent)
	}
	if got := edge(laneVideo); !same(got, danger) {
		t.Errorf("the outline of a sound over the video lane is %v, want %v", got, danger)
	}
	v.ghost = ghost{}
	img := gui.RenderDraw(1000, int(editor.Height(4)), 1, v.paintTimeline)
	if got := img.RGBAAt(int(g.X(12*sec)), int(editor.LaneY(laneMusic))+editor.ClipInset); same(got, accent) {
		t.Error("the outline outlived the drag")
	}
}

// The names of long clips end in "…" inside their clip, and a clip that
// starts out of sight still shows its name in what shows of it.
func TestClipNamesStayInsideTheirClips(t *testing.T) {
	long := editor.Media{Key: "k9", Name: "a-very-long-file-name-from-a-camera-2026-12-31.mp4", Kind: timeline.AssetVideo, Duration: 2 * sec, Width: 1280, Height: 720}
	_, c, _ := window(t, Options{}, long)
	v := painter(c)
	c.Escape() // no clip selected: no handle over the end of the clip
	img := gui.RenderDraw(1000, int(editor.Height(4)), 1, v.paintTimeline)
	width := c.Geometry().Width(2 * sec) // 120
	found := false
	for key, l := range v.labels {
		if !strings.HasSuffix(key, "|"+long.Name) || strings.HasSuffix(key, "|0|false|"+long.Name) {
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
	lane := int(editor.LaneY(laneVideo))
	for x := editor.HeaderW + int(width) - clipPad + 2; x < editor.HeaderW+int(width)-3; x++ {
		for y := lane + editor.ClipInset + 3; y < lane+editor.LaneH-editor.ClipInset-3; y++ {
			if got := img.RGBAAt(x, y); !same(got, colVideo) {
				t.Fatalf("the name runs to the end of its clip: %v at %d, %d", got, x, y)
			}
		}
	}
	// scrolled so that the clip starts out of sight, its colour and its
	// name are still drawn from the left edge of the lanes
	c.ScrollBy(60)
	img = gui.RenderDraw(1000, int(editor.Height(4)), 1, v.paintTimeline)
	if got := img.RGBAAt(editor.HeaderW+2, lane+editor.LaneH-8); !same(got, colVideo) {
		t.Fatalf("the clip is not drawn at the left edge of the lanes: %v", got)
	}
	if got := img.RGBAAt(editor.HeaderW-4, lane+editor.LaneH-8); same(got, colVideo) {
		t.Fatal("the clip is drawn over the header column")
	}
}

// The editor says everything in the language chosen, at once, and keeps
// the film it is working on.
func TestLanguageChangesWhatIsWritten(t *testing.T) {
	tt, c, _ := window(t, Options{Chrome: true}, video, voice, song)
	c.Seek(2 * sec)
	c.Select(clips(c, "video-1")[0].ID)
	tt.Frame()
	// english is every sentence the window shows that the catalog has in
	// other words for another language.
	english := func(l i18n.Lang) (out []string) {
		for _, text := range tt.Texts() {
			if i18n.App.Has(text) && i18n.App.T(l, text) != text {
				out = append(out, text)
			}
		}
		return out
	}
	for _, l := range i18n.Langs()[1:] {
		if len(english(l)) < 20 {
			t.Fatalf("in English the window shows only %q of what %s says otherwise", english(l), l)
		}
	}
	for _, tc := range []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.ES, []string{"MEDIOS", "Abrir medios…", "Selección", "Cuchilla", "Imán", "Eliminar", "VÍDEO", "MÚSICA", "Añadir texto", "ES"}},
		{i18n.FR, []string{"MÉDIAS", "Ouvrir des médias…", "Sélection", "Lame", "Aimant", "Supprimer", "VIDÉO", "MUSIQUE", "FR"}},
		{i18n.DE, []string{"MEDIEN", "Medien öffnen…", "Auswahl", "Klinge", "Einrasten", "Löschen", "MUSIK", "DE"}},
		{i18n.PT, []string{"MÍDIA", "Abrir mídia…", "Seleção", "Lâmina", "Encaixe", "Excluir", "VÍDEO", "ÁUDIO", "PT"}},
		{i18n.IT, []string{"MEDIA", "Apri media…", "Selezione", "Lama", "Aggancio", "Elimina", "MUSICA", "IT"}},
		{i18n.CA, []string{"FITXERS", "Obre multimèdia…", "Selecciona", "Fulla", "Imant", "Elimina", "VÍDEO", "MÚSICA", "Afegeix text", "CA"}},
		{i18n.ZHHans, []string{"素材", "打开素材…", "选择", "刀片", "吸附", "删除", "视频", "添加文字", "简"}},
		{i18n.ZHHant, []string{"媒體", "開啟媒體…", "選取", "刀片", "吸附", "刪除", "影片", "新增文字", "繁"}},
		{i18n.JA, []string{"メディア", "メディアを開く…", "選択", "ブレード", "スナップ", "削除", "ビデオ", "テキストを追加", "日"}},
		{i18n.KO, []string{"미디어", "미디어 열기…", "선택", "블레이드", "스냅", "삭제", "비디오", "텍스트 추가", "한"}},
	} {
		c.SetLanguage(tc.lang, false)
		tt.Frame()
		for _, want := range tc.want {
			if !tt.HasExactText(want) {
				t.Errorf("%s: missing %q; have %v", tc.lang, want, tt.Texts())
			}
		}
		if left := english(tc.lang); len(left) > 0 {
			t.Errorf("%s: still in English: %q", tc.lang, left)
		}
		// the tabs of the inspector say the same: the mixer and the tracks are on Mix
		if err := tt.Click(i18n.App.T(tc.lang, "Mix")); err != nil {
			t.Fatalf("%s: %v", tc.lang, err)
		}
		for _, want := range []string{"Audio mixer", "Tracks", "+ Video", "+ Audio"} {
			if want[0] == '+' {
				want = "+ " + i18n.App.T(tc.lang, want[2:])
			} else {
				want = strings.ToUpper(i18n.App.T(tc.lang, want))
			}
			if !tt.HasExactText(want) {
				t.Errorf("%s: the Mix tab misses %q; have %v", tc.lang, want, tt.Texts())
			}
		}
		// what is told of the window is in the language too
		named(t, tt, i18n.App.T(tc.lang, "Timeline"))
		named(t, tt, i18n.App.T(tc.lang, "Preview"))
		// and the film is as it was: its clips, the playhead, the selection, its history
		if st := c.State(); st.Clips != 3 || st.Playhead != 2*sec || st.Selected == "" || !st.CanUndo || st.Language != string(tc.lang) {
			t.Fatalf("%s: the editor is %+v", tc.lang, st)
		}
	}
	// The menu of the bar lists each language by its own name, and
	// choosing one says so in it.
	c.SetLanguage(i18n.IT, false)
	tt.Frame()
	if err := tt.Click("IT"); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, l := range i18n.Langs() {
		names = append(names, l.Name())
	}
	if !slices.Equal(tt.Menu(), names) {
		t.Fatalf("the languages on offer are %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Español"); err != nil || c.Language() != i18n.ES || c.Status() != "Idioma: Español." || !tt.HasText("Idioma: Español.") {
		t.Fatalf("choosing Español: %v, %s, %q", err, c.Language(), c.Status())
	}
	// A menu of the timeline is in the language as well, the name of the
	// key that deletes with it: the rail says it once, the menu once more.
	if got := count(tt, "Supr"); got != 0 {
		t.Fatalf("the key that deletes is named %d times with no menu open", got)
	}
	tt.RightClickAt(timelineAt(t, tt, c, 3*sec, laneVideo))
	if got := offered(tt); len(got) == 0 || got[0] != "Dividir aquí" || !slices.Contains(got, "Separar audio") || !slices.Contains(got, "Eliminar") {
		t.Fatalf("the menu of a clip in Spanish is %q", got)
	}
	if got := count(tt, "Supr"); got != 1 || tt.HasExactText("Delete") || tt.HasExactText("Del") {
		t.Fatalf("the menu names the key that deletes %d times in Spanish: %v", got-1, tt.Texts())
	}
	tt.Key(0, gui.KeyEscape)
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

// TestNamesHaveTheirRoom: what names a row of the inspector, a track or a
// choice is written whole in every language, in the room the view keeps
// for it. A translation that outgrows that room fails here.
func TestNamesHaveTheirRoom(t *testing.T) {
	c := editor.NewController(&host{}, &clock{}, timeline.New("Untitled"))
	t.Cleanup(c.Pause)
	// As many tracks of each kind as a project takes, plus a Captions track: the longest names.
	for _, kind := range timeline.TrackKinds() {
		for range timeline.MaxLanes {
			c.AddTrack(kind)
		}
	}
	c.AddTrack(timeline.TrackCaption)
	if got := len(c.Project().Tracks); got != 4*timeline.MaxLanes+1 {
		t.Fatalf("the project has %d tracks", got)
	}
	v := painter(c)
	for _, l := range i18n.Langs() {
		c.SetLanguage(l, false)
		clear(v.labels)
		say := func(key string) string { return i18n.App.T(l, key) }
		// The names of the inspector's rows have a column as wide as the
		// longest of them.
		column := v.nameColumn()
		for _, key := range []string{"Track", "Start", "End", "In", "Out", "Size", "Position", "Align", "Color", "Backdrop", "Brightness", "Contrast", "Saturation"} {
			if w := width(say(key), 12, s.Regular); w > column || column < nameMin || column > nameMax {
				t.Errorf("%s: %q is %v wide in a column of %v", l, say(key), w, column)
			}
		}
		// The names of the tracks fit the header of their lane, beside the
		// mark that mutes/hides it, and the mixer.
		for _, tr := range c.Project().Tracks {
			name := c.TrackLabel(c.Project(), tr.ID)
			w, room := width(name, trackNameSize, s.Semibold), float32(editor.HeaderW-26-editor.MuteW)
			if !tr.Kind.Overlay() {
				if w > mixerNameMax {
					t.Errorf("%s: the track %q is %v wide, and the mixer has %v for it", l, name, w, float32(mixerNameMax))
				}
			}
			if w > room {
				t.Errorf("%s: the track %q is %v wide, and its header has %v for it", l, name, w, room)
			}
		}
		// The choices fit their panel in each shape of the window: the
		// kinds of media in one row, the places and the sizes of a text
		// and those of the film beside their name or under it.
		for _, sh := range []struct{ media, side float32 }{{mediaW, sideW}, {mediaNarrow, sideNarrow}, {sideNarrow, sideNarrow}} {
			var kinds, rows, columns, backdrops, presets []string
			for _, k := range editor.MediaFilters() {
				kinds = append(kinds, say(k))
			}
			for _, k := range editor.TextRows() {
				rows = append(rows, say(k))
			}
			for _, k := range editor.TextColumns() {
				columns = append(columns, say(k))
			}
			for _, k := range editor.TextBackdrops() {
				backdrops = append(backdrops, say(k))
			}
			for _, k := range editor.TextPresets() {
				presets = append(presets, say(k))
			}
			if _, all := v.needs(11, kinds); all > sh.media-panelEdge {
				t.Errorf("%s: the kinds of media need %v of the %v a panel %v wide has", l, all, sh.media-panelEdge, sh.media)
			}
			for _, labels := range [][]string{presets, rows, columns, backdrops, {"1080p", "720p", "9:16", "1:1", "4:5"}, {say("Fit"), say("Fill")}} {
				if _, all := v.needs(12, labels); all > sh.side-panelEdge {
					t.Errorf("%s: %q need %v of the %v a panel %v wide has", l, labels, all, sh.side-panelEdge, sh.side)
				}
			}
			// Transform and Color legends + Reset button fit on one row in every language.
			resetW := v.wide(say("Reset"), 11, s.Regular) + 2*(1+6) + 2
			for _, secName := range []string{"Transform", "Color"} {
				legendW := v.wide(caps(say(secName)), 9.5, s.Semibold) + 1.1*float32(len([]rune(caps(say(secName)))))
				if legendW+resetW+16 > sh.side-panelEdge {
					t.Errorf("%s: %s (%v) + Reset (%v) exceed %v", l, secName, legendW, resetW, sh.side-panelEdge)
				}
			}
			// PiP preset labels fit on one row in every language.
			pipLabels := []string{say("Full"), say("TL"), say("TR"), say("BL"), say("BR")}
			if _, all := v.needs(10.5, pipLabels); all > sh.side-panelEdge {
				t.Errorf("%s: PiP presets %q need %v of %v", l, pipLabels, all, sh.side-panelEdge)
			}
			// Caption cue quick actions fit on one row in every language.
			cueActs := []string{say("Split"), say("+ Next"), say("Delete")}
			if _, all := v.needs(11, cueActs); all > sh.side-panelEdge {
				t.Errorf("%s: cue actions %q need %v of %v", l, cueActs, all, sh.side-panelEdge)
			}
		}
	}
}

// The view tells the editor where it drew what a test, or the page, may
// want to point at.
func TestPlacesAreTold(t *testing.T) {
	tt, c, _ := window(t, Options{}, video)
	tt.Frame()
	places := c.State().Places
	for name, label := range map[string]string{
		"timeline": "Timeline", "select": "Select", "blade": "Blade", "snap": "Snap", "delete": "Delete",
		"search": "Search media", "overview": "Overview", "guides": "Guides",
		"rail-media": "Media", "rail-titles": "Titles", "tab-clip": "Clip", "tab-mix": "Mix",
		"add:" + asset(t, c, video.Name) + ":video": "Add holiday.mp4 to the timeline: + Video",
	} {
		got, ok := places[name]
		want := named(t, tt, label).UnclippedBounds
		if !ok || got != (editor.Rect{X: want.X, Y: want.Y, W: want.W, H: want.H}) {
			t.Errorf("%s is told at %+v; %s is at %+v", name, got, label, want)
		}
	}
	for _, name := range []string{"filter-all", "filter-video", "filter-image", "filter-audio", "card:" + asset(t, c, video.Name)} {
		if r, ok := places[name]; !ok || r.W <= 0 || r.H <= 0 {
			t.Errorf("%s is told at %+v", name, r)
		}
	}
	// the pills stand in the order they are offered in
	if places["filter-all"].X >= places["filter-video"].X || places["filter-video"].X >= places["filter-image"].X || places["filter-image"].X >= places["filter-audio"].X {
		t.Errorf("the kinds of media stand at %+v", places)
	}
	// the tracks are added from the Mix tab, whose places are told once it is open
	if err := tt.Click("Mix"); err != nil {
		t.Fatal(err)
	}
	places = c.State().Places
	for name, label := range map[string]string{"add-text": "Add text track", "add-video": "Add video track", "add-audio": "Add audio track"} {
		got, ok := places[name]
		want := named(t, tt, label).UnclippedBounds
		if !ok || got != (editor.Rect{X: want.X, Y: want.Y, W: want.W, H: want.H}) {
			t.Errorf("%s is told at %+v; %s is at %+v", name, got, label, want)
		}
	}
	// a click where a place is told does what is there
	blade := places["blade"]
	tt.ClickAt(gui.Point{X: blade.X + blade.W/2, Y: blade.Y + blade.H/2})
	if c.Tool() != editor.ToolBlade {
		t.Fatal("a click at the place told for the blade did not take it")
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
	// the window wears them: its rail is the page's raised face in either look
	tt, _, _ := window(t, Options{})
	for isDark, want := range map[bool]string{false: palette.Light.Raised, true: palette.Dark.Raised} {
		tt.SetDark(isDark)
		if got := tt.Image().RGBAAt(2, 2); !same(got, s.Hex(want)) {
			t.Errorf("dark %v: the rail of the window is %v, want %s", isDark, got, want)
		}
	}
	for kind, want := range map[timeline.TrackKind]string{
		timeline.TrackVideo: palette.ClipVideo, timeline.TrackAudio: palette.ClipAudio,
		timeline.TrackMusic: palette.ClipMusic, timeline.TrackText: palette.ClipText,
		timeline.TrackCaption: palette.ClipCaption, "other": palette.ClipVideo,
	} {
		ratio, err := palette.Contrast(palette.OnClip, want)
		if trackColor(kind) != s.Hex(want) || err != nil || ratio < 4.5 {
			t.Errorf("%s clips are %v: what is written on them has a contrast of %.2f:1", kind, trackColor(kind), ratio)
		}
	}
	// A file has the colour of the clips it makes where it goes by itself.
	for a, want := range map[timeline.Asset]s.Color{
		{Kind: timeline.AssetVideo}: colVideo, {Kind: timeline.AssetImage}: colVideo,
		{Kind: timeline.AssetAudio}: colAudio, {Kind: timeline.AssetAudio, Music: true}: colMusic,
	} {
		if got := assetColor(a); got != want {
			t.Errorf("the colour of %+v is %v", a, got)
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
	if micros(seconds(1234567)) != 1234567 || micros(0.5) != sec/2 || seconds(sec/4) != 0.25 {
		t.Fatal("seconds")
	}
	if caps("Audio mixer") != "AUDIO MIXER" || caps("Vídeo") != "VÍDEO" {
		t.Fatal("caps")
	}
	p, _, _ := timeline.New("n").AddText("text-1", 0, sec, timeline.Overlay{Text: "words"})
	v := painter(editor.NewController(&host{}, &clock{}, p))
	text, _ := p.Track("text-1")
	if v.clipName(p, text.Clips[0]) != "words" || v.clipName(p, timeline.Clip{ID: "c9", AssetID: "gone"}) != "c9" {
		t.Fatal("clip names")
	}
	for kind, want := range map[editor.HitKind]s.CursorShape{
		editor.HitNone: s.CursorDefault, editor.HitLane: s.CursorDefault, editor.HitHeader: s.CursorDefault,
		editor.HitRuler: s.CursorPointer, editor.HitMute: s.CursorPointer, editor.HitClip: s.CursorGrab,
		editor.HitHead: s.CursorResizeEW, editor.HitTail: s.CursorResizeEW, editor.HitFadeIn: s.CursorResizeEW, editor.HitFadeOut: s.CursorResizeEW,
	} {
		if got := cursorOver(kind); got != want {
			t.Errorf("cursorOver(%v) = %v", kind, got)
		}
	}
	// A small picture is drawn from the pixels the host sent, as they are.
	thumb := &editor.Thumb{W: 2, H: 1, RGBA: []byte{255, 0, 0, 255, 0, 0, 255, 128}}
	img := rgba(thumb)
	if img.Bounds() != image.Rect(0, 0, 2, 1) || img.At(0, 0) != (color.NRGBA{R: 255, A: 255}) || img.At(1, 0) != (color.NRGBA{B: 255, A: 128}) {
		t.Fatalf("the picture is %v: %v, %v", img.Bounds(), img.At(0, 0), img.At(1, 0))
	}
}

func TestChangesReachOnlyTheirSignals(t *testing.T) {
	v := &view{}
	sigs := []**gui.Signal[int]{&v.projectRev, &v.playheadSig, &v.selectionSig, &v.statusSig, &v.viewSig, &v.transportSig, &v.mediaSig,
		&v.listSig, &v.toolSig, &v.langSig}
	for _, sp := range sigs {
		*sp = gui.NewSignal(0)
	}
	bits := []editor.Change{editor.ChangedProject, editor.ChangedPlayhead, editor.ChangedSelection, editor.ChangedStatus, editor.ChangedView,
		editor.ChangedTransport, editor.ChangedMedia, editor.ChangedList, editor.ChangedTools, editor.ChangedLanguage}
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
	// The line of the blade goes with the blade, and with nothing else.
	v.hot = hover{clip: "c1", cut: sec, ok: true}
	v.changed(editor.ChangedPlayhead | editor.ChangedProject)
	if !v.hot.ok {
		t.Fatal("the line of the blade went as the playhead moved")
	}
	v.changed(editor.ChangedTools)
	if v.hot.ok || v.hot.clip != "c1" {
		t.Fatalf("after the tool changed the pointer is on %+v", v.hot)
	}
}

// MyGo says a few things itself, as the lines of the menu of a field that
// is typed in. It says them in the editor's words and in the language its
// host has it show, and the window follows the editor as before once that
// language changed.
func TestMyGoSpeaksTheEditorsLanguage(t *testing.T) {
	tt, c, _ := window(t, Options{}, video)
	t.Cleanup(func() { tt.SetLocale("") })
	for _, l := range i18n.Langs() {
		c.SetLanguage(l, false)
		tt.SetLocale(string(l))
		tt.Frame()
		say := func(key string) string { return i18n.App.T(l, key) }
		for name, words := range builtin(l) {
			if strings.ContainsAny(words, "{}'") || words == "" {
				t.Errorf("%s: MyGo would not say %q as it is written: %q", l, name, words)
			}
		}
		if err := tt.Click(say("Search media")); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		tt.Type("holiday")
		if _, ok := tt.AccessNamed(say("Clear the search")); !ok {
			t.Errorf("%s: no button is named %q", l, say("Clear the search"))
		}
		if err := tt.RightClick(say("Search media")); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		want := []string{say("Cut"), say("Copy"), say("Paste"), say("Delete"), "-", say("Select all")}
		if got := tt.Menu(); !slices.Equal(got, want) {
			t.Errorf("%s: the menu of the search field is %q, want %q", l, got, want)
		}
		tt.CloseMenu()
		tt.Key(gui.Cmd, gui.KeyA)
		tt.Key(0, gui.KeyBackspace)
		if c.MediaQuery() != "" || len(clips(c, "video-1")) != 1 {
			t.Fatalf("%s: the search is %q, with %d clips", l, c.MediaQuery(), len(clips(c, "video-1")))
		}
		// the window made anew for the language follows the editor
		c.SetTool(editor.ToolBlade)
		tt.Frame()
		if !tt.Checked(say("Blade")) || tt.Checked(say("Select")) {
			t.Fatalf("%s: the window does not show the tool in hand", l)
		}
		c.SetTool(editor.ToolSelect)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

// A track is soloed by the S beside its volume in the mixer, and the mark
// follows undo and redo.
func TestMixerSolo(t *testing.T) {
	tt, c, _ := window(t, Options{}, video, voice, song)
	if err := tt.Click("Mix"); err != nil {
		t.Fatal(err)
	}
	if tt.Checked("Solo A1") || tt.Checked("Solo Music") {
		t.Fatal("a track starts soloed")
	}
	if err := tt.Click("Solo A1"); err != nil {
		t.Fatal(err)
	}
	if tr, _ := c.Project().Track("audio-1"); !tr.Solo || !tt.Checked("Solo A1") || c.Status() != "A1 is soloed." {
		t.Fatalf("solo %v, %q", tr.Solo, c.Status())
	}
	if err := tt.Click("Solo Music"); err != nil {
		t.Fatal(err)
	}
	if tr, _ := c.Project().Track("music-1"); !tr.Solo {
		t.Fatal("two tracks cannot be soloed together")
	}
	c.Undo()
	tt.Frame()
	if tt.Checked("Solo Music") || !tt.Checked("Solo A1") {
		t.Fatal("the mixer does not follow undo")
	}
	if err := tt.Click("Solo A1"); err != nil {
		t.Fatal(err)
	}
	if c.Project().Soloing() || tt.Checked("Solo A1") || c.Status() != "A1 is no longer soloed." {
		t.Fatalf("%q", c.Status())
	}
	// The name of the button is said in the language spoken.
	c.SetLanguage(i18n.DE, false)
	tt.Frame()
	if _, ok := tt.AccessNamed("Solo A1"); ok {
		t.Fatal("the button is still named in English")
	}
	named(t, tt, "A1 solo schalten")
}

// A clip with sound has a gain slider of 0% to 200% and a Normalize button,
// in its inspector; a picture has neither.
func TestInspectorGainAndNormalize(t *testing.T) {
	tt, c, h := window(t, Options{}, video, voice, photo)
	voiceClip := clips(c, "audio-1")[0].ID
	c.Select(voiceClip)
	tt.Frame()
	slider := named(t, tt, "Gain of the clip")
	if slider.Now != 1 || slider.Min != 0 || slider.Max != maxGain {
		t.Fatalf("the gain slider reads %v of %v to %v", slider.Now, slider.Min, slider.Max)
	}
	steps := func() (n int) {
		for c.CanUndo() {
			c.Undo()
			n++
		}
		for range n {
			c.Redo()
		}
		c.Select(voiceClip)
		tt.Frame()
		return n
	}
	before := steps()
	slider = named(t, tt, "Gain of the clip")
	b := slider.Bounds
	y := b.Y + b.H/2
	tt.Press(gui.Point{X: b.X + b.W/2, Y: y}, 0)
	for _, f := range []float32{0.7, 0.8, 0.95} {
		tt.MoveTo(gui.Point{X: b.X + b.W*f, Y: y})
	}
	tt.Release(gui.Point{X: b.X + b.W*0.95, Y: y})
	_, cl, _ := c.SelectedClip()
	if cl.Gain < 1.7 || cl.Gain > 2 || !tt.HasExactText(fmt.Sprintf("%d%%", editor.GainPercent(cl.Gain))) {
		t.Fatalf("gain %v after dragging the slider to its end: %v", cl.Gain, tt.Texts())
	}
	if got := steps(); got != before+1 {
		t.Fatalf("the drag left %d steps, want one", got-before)
	}
	c.Undo()
	tt.Frame()
	if got := named(t, tt, "Gain of the clip"); got.Now != 1 || !tt.HasExactText("100%") {
		t.Fatalf("the slider reads %v after undo", got.Now)
	}
	if err := tt.Click("Normalize"); err != nil {
		t.Fatal(err)
	}
	if len(h.peaks) != 1 || h.peaks[0] != voiceClip {
		t.Fatalf("the host was asked for %v", h.peaks)
	}
	c.SetPeak(voiceClip, 0.5)
	tt.Frame()
	if got := named(t, tt, "Gain of the clip"); got.Now < 1.78 || got.Now > 1.79 || !tt.HasExactText("178%") {
		t.Fatalf("the slider reads %v after a normalize", got.Now)
	}
	// A picture has no sound to gain, a video has.
	c.Select(clips(c, "video-1")[1].ID)
	tt.Frame()
	if _, ok := tt.AccessNamed("Gain of the clip"); ok {
		t.Fatal("a picture has a gain")
	}
	c.Select(clips(c, "video-1")[0].ID)
	tt.Frame()
	named(t, tt, "Gain of the clip")
	named(t, tt, "Normalize")
}

// The rail has a button that records a voice-over, and turns into a stop
// button, with the time, while one is recorded.
func TestRecordVoiceButton(t *testing.T) {
	tt, c, h := window(t, Options{})
	named(t, tt, "Record voice")
	if !tt.HasExactText("Record voice") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("Record voice"); err != nil {
		t.Fatal(err)
	}
	if !c.Recording() || len(h.voice) != 1 || !h.voice[0] {
		t.Fatalf("%v %v", c.Recording(), h.voice)
	}
	c.SetVoice(true, 3*sec)
	tt.Frame()
	if !tt.HasExactText("Stop 0:03") {
		t.Fatalf("while recording: %v", tt.Texts())
	}
	if err := tt.Click("Record voice"); err != nil {
		t.Fatal(err)
	}
	if c.Recording() || len(h.voice) != 2 || h.voice[1] {
		t.Fatalf("%v %v", c.Recording(), h.voice)
	}
	tt.Frame()
	if !tt.HasExactText("Record voice") || tt.HasExactText("Stop 0:03") {
		t.Fatal(tt.Texts())
	}
}

func TestInspectorColorAndPiP(t *testing.T) {
	tt, c, _ := window(t, Options{}, photo, voice)
	tt.Resize(1440, 900)
	imgID := clips(c, "video-1")[0].ID
	audID := clips(c, "audio-1")[0].ID
	c.Select(imgID)
	tt.Frame()

	// Video/image clip shows PiP presets, Size slider, and COLOR section.
	for _, want := range []string{"PiP", "Full", "TL", "TR", "BL", "BR", "COLOR", "Brightness", "Contrast", "Saturation"} {
		if !tt.HasExactText(want) {
			t.Fatalf("missing %q in image inspector: %v", want, tt.Texts())
		}
	}
	if !tt.Checked("Full frame") || !named(t, tt, "Reset color").Disabled {
		t.Fatalf("initial PiP/Color state unexpected")
	}

	// Clicking Bottom-right PiP preset applies 30% BR inset.
	if err := tt.Click("Bottom-right picture-in-picture"); err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := c.Project().FindClip(imgID); !cl.Transform.IsPiP() || cl.Transform.PosX != 1 || cl.Transform.PosY != 1 || !tt.Checked("Bottom-right picture-in-picture") {
		t.Fatalf("after BR PiP click: %+v", cl.Transform)
	}

	// Dragging PiP size slider coalesces into one undo step.
	steps := func() (n int) {
		for c.CanUndo() {
			c.Undo()
			n++
		}
		for range n {
			c.Redo()
		}
		c.Select(imgID)
		tt.Frame()
		return n
	}
	before := steps()
	sizeSlider := named(t, tt, "Picture-in-picture size")
	sb := sizeSlider.Bounds
	sy := sb.Y + sb.H/2
	tt.Press(gui.Point{X: sb.X + sb.W*0.3, Y: sy}, 0)
	tt.MoveTo(gui.Point{X: sb.X + sb.W*0.5, Y: sy})
	tt.Release(gui.Point{X: sb.X + sb.W*0.5, Y: sy})
	if _, cl, _ := c.Project().FindClip(imgID); cl.Transform.Size < 0.45 || cl.Transform.Size > 0.70 {
		t.Fatalf("PiP size after drag: %+v", cl.Transform)
	}
	if got := steps(); got != before+1 {
		t.Fatalf("PiP size drag created %d undo steps, want 1", got-before)
	}

	// Dragging Saturation slider to left edge sets grayscale (-100) in one undo step.
	before = steps()
	satSlider := named(t, tt, "Clip saturation")
	cb := satSlider.Bounds
	cy := cb.Y + cb.H/2
	tt.Press(gui.Point{X: cb.X + cb.W*0.3, Y: cy}, 0)
	tt.MoveTo(gui.Point{X: cb.X + 2, Y: cy})
	tt.Release(gui.Point{X: cb.X + 2, Y: cy})
	if _, cl, _ := c.Project().FindClip(imgID); cl.Color.Saturation != -100 || named(t, tt, "Reset color").Disabled {
		t.Fatalf("saturation after drag: %+v", cl.Color)
	}
	if got := steps(); got != before+1 {
		t.Fatalf("saturation drag created %d undo steps, want 1", got-before)
	}
	if err := tt.Click("Reset color"); err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := c.Project().FindClip(imgID); !cl.Color.IsZero() || !named(t, tt, "Reset color").Disabled {
		t.Fatalf("after Reset color: %+v", cl.Color)
	}

	// Reset transform clears PiP too.
	if err := tt.Click("Reset transform"); err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := c.Project().FindClip(imgID); !cl.Transform.IsZero() || !tt.Checked("Full frame") {
		t.Fatalf("after Reset transform: %+v", cl.Transform)
	}

	// Audio and text clips hide COLOR and PiP controls.
	c.Select(audID)
	tt.Frame()
	if tt.HasExactText("COLOR") || tt.HasExactText("Brightness") || tt.HasExactText("PiP") {
		t.Fatalf("audio clip inspector showed color/PiP: %v", tt.Texts())
	}
	c.AddText("Hi", 0, 0)
	tt.Frame()
	if tt.HasExactText("Brightness") || tt.HasExactText("PiP") {
		t.Fatalf("text clip inspector showed color/PiP: %v", tt.Texts())
	}

	// Wheel-scrolling the Clip Inspector at 1280x642 (1280x720 browser canvas)
	// in both English and German brings PiP BR into view and clicks BR accurately.
	tt.Resize(1280, 642)
	c.Select(imgID)
	tt.Frame()
	for _, tc := range []struct {
		lang  i18n.Lang
		label string
	}{
		{i18n.EN, "Bottom-right picture-in-picture"},
		{i18n.DE, "Bild-in-Bild unten rechts"},
	} {
		c.ResetTransform(imgID)
		c.SetLanguage(tc.lang, false)
		tt.Frame()
		before := named(t, tt, tc.label).UnclippedBounds.Y
		tt.Wheel(gui.Point{X: 1140, Y: 120}, 0, 120, false, 0)
		tt.Frame()
		after := named(t, tt, tc.label).Bounds.Y
		if !(after < before-50) {
			t.Fatalf("%s: inspector did not scroll: before=%v after=%v", tc.lang, before, after)
		}
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("%s: click %q after scroll: %v", tc.lang, tc.label, err)
		}
		if _, cl, _ := c.Project().FindClip(imgID); !cl.Transform.IsPiP() || cl.Transform.PosX != 1 || cl.Transform.PosY != 1 {
			t.Fatalf("%s: clicked BR but got %+v", tc.lang, cl.Transform)
		}
	}
}

func TestCaptionsCueEditorAndMultiTextUI(t *testing.T) {
	tt, c, _ := window(t, Options{}, photo)
	tt.Resize(1440, 820)
	tt.Frame()

	// Clicking "+ Text" of the Mix tab adds T2 above T1.
	if err := tt.Click("Mix"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Add text track"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := c.State().Tracks; len(got) != 5 || got[0].Label != "T2" || got[1].Label != "T1" {
		t.Fatalf("after + Text: %+v", got)
	}

	// Shift+C adds a caption on the dedicated Captions track and opens the Cue Editor.
	c.Seek(timeline.Second)
	tt.Key(gui.Shift, gui.KeyC)
	tt.Frame()
	if c.CaptionCount() != 1 || c.Project().Tracks[0].Kind != timeline.TrackCaption {
		t.Fatalf("after Shift+C: count=%d tracks=%+v", c.CaptionCount(), c.State().Tracks)
	}
	id1 := c.CaptionItems()[0].ID
	places := c.State().Places
	for _, key := range []string{"text-words", "cue-start-dec", "cue-start-inc", "cue-end-dec", "cue-end-inc", "cue-split", "cue-next", "cue-delete", "cue-row-" + id1} {
		if r, ok := places[key]; !ok || r.W <= 0 || r.H <= 0 {
			t.Errorf("caption inspector missing %q: %+v", key, r)
		}
	}

	// Nudge start -0.1s and end +0.1s via UI buttons.
	clickPlace := func(name string) {
		t.Helper()
		tt.Frame()
		r, ok := c.State().Places[name]
		if !ok {
			t.Fatalf("missing place %q", name)
		}
		tt.ClickAt(gui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Frame()
	}
	clickPlace("cue-start-dec")
	clickPlace("cue-end-inc")
	if got := c.CaptionItems()[0]; got.Start != 900*timeline.Millisecond || got.End != 3100*timeline.Millisecond {
		t.Fatalf("after UI nudges: %+v", got)
	}

	// + Next adds a second cue; clicking cue 1 row seeks & selects cue 1.
	clickPlace("cue-next")
	if c.CaptionCount() != 2 {
		t.Fatalf("after + Next: count=%d", c.CaptionCount())
	}
	clickPlace("cue-row-" + id1)
	if c.Selected() != id1 || c.Playhead() != 900*timeline.Millisecond {
		t.Fatalf("after clicking cue 1 row: sel=%q head=%v", c.Selected(), c.Playhead())
	}

	// Split splits cue 1 into two cues.
	c.SetCaptionText(id1, "First half second half")
	c.EndEdit()
	clickPlace("cue-split")
	if c.CaptionCount() != 3 {
		t.Fatalf("after Split: count=%d", c.CaptionCount())
	}
}
