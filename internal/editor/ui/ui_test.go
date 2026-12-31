package ui

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/editor"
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
	status             string
	bound              map[string]string
	lastPictureVideos  int
	lastPicturePlaying bool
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
func (h *host) Reset()             { h.resets++ }
func (h *host) PickMedia() error   { h.picks++; return nil }
func (h *host) PickProject() error { h.picks++; return nil }
func (h *host) Export() error      { h.exports++; return nil }
func (h *host) Status(msg string)  { h.status = msg }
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

// timelineAt is the point of the window where the timeline draws time at
// on lane.
func timelineAt(t *testing.T, tt *gui.Tester, c *editor.Controller, at timeline.Us, lane int) gui.Point {
	t.Helper()
	box, ok := tt.AccessNamed("Timeline")
	if !ok {
		t.Fatal("no timeline")
	}
	return gui.Point{X: box.Bounds.X + c.Geometry().X(at), Y: box.Bounds.Y + editor.LaneY(lane) + editor.LaneH/2}
}

func TestViewShowsThePanels(t *testing.T) {
	tt, c, h := window(t, Options{Chrome: true})
	for _, want := range []string{"Media", "Open media…", "Text overlay", "Audio mixer", "Play", "Split", "Delete", "Undo", "Redo", "Add text", "Save", "Load", "Export", "Clip audio", "0:00.0 / 0:00.0"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; have %v", want, tt.Texts())
		}
	}
	// the preview's place is told to the host: 16:9, inside the window
	if r := h.rect; r[2] <= 0 || math.Abs(float64(r[2]/r[3])-16.0/9) > 0.01 {
		t.Fatalf("preview at %v", r)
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

	// with a page around the window, the page has the toolbar and the status
	bare, bc, _ := window(t, Options{})
	bc.Say("hello")
	bare.Frame()
	for _, absent := range []string{"Play", "Split", "Export", "hello"} {
		if bare.HasExactText(absent) {
			t.Errorf("%q is drawn in the window though the page shows it", absent)
		}
	}
	if !bare.HasText("Media") || !bare.HasText("0:00.0 / 0:00.0") {
		t.Fatalf("%v", bare.Texts())
	}
}

func TestShortcuts(t *testing.T) {
	tt, c, _ := window(t, Options{}, video)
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
	tt.Key(0, gui.KeyRight)
	tt.Key(0, gui.KeyRight)
	tt.Key(0, gui.KeyLeft)
	if c.Playhead() != step {
		t.Fatalf("arrows: %s", c.Playhead())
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
	c.Select(clips(c, "video-1")[1].ID)
	tt.KeyPress(0, gui.KeyDelete)
	tt.KeyRepeat(0, gui.KeyDelete)
	tt.KeyRelease(0, gui.KeyDelete)
	if len(clips(c, "video-1")) != 1 || c.Status() == "Select a clip to delete it." {
		t.Fatalf("Delete should remove the clip, once: %d clips, %q", len(clips(c, "video-1")), c.Status())
	}
	c.Select(clips(c, "video-1")[0].ID)
	tt.Key(0, gui.KeyBackspace)
	if len(clips(c, "video-1")) != 0 {
		t.Fatal("Backspace")
	}
}

func TestMediaListButtonsAndMissingBadge(t *testing.T) {
	tt, c, h := window(t, Options{}, video, song)
	for _, want := range []string{"[video] holiday.mp4", "[audio] song.mp3", "+ Video", "+ Audio", "+ Music"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
	if tt.HasText("[missing]") {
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
	// a project that was opened has none of its files
	c.Save()
	if err := c.LoadProject(h.saved); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "[missing]"); n != 2 {
		t.Fatalf("%d files shown as missing: %v", n, tt.Texts())
	}
	c.ImportAssets([]editor.Media{song})
	tt.Frame()
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "[missing]"); n != 1 || len(c.Project().Assets) != 2 {
		t.Fatalf("after relinking one: %d missing, %d assets", n, len(c.Project().Assets))
	}
}

func TestTextPanelFollowsSelectionAndUndo(t *testing.T) {
	tt, c, _ := window(t, Options{}, video)
	value := func() string {
		info, ok := tt.AccessNamed("Overlay text")
		if !ok {
			t.Fatal("no text field")
		}
		return info.Value
	}
	if value() != editor.DefaultText {
		t.Fatalf("field shows %q", value())
	}
	if err := tt.Click("Add at playhead"); err != nil {
		t.Fatal(err)
	}
	first, ok := c.SelectedText()
	if !ok || first.Overlay.Text != editor.DefaultText || first.Overlay.FadeIn != editor.DefaultFade {
		t.Fatalf("%+v", first)
	}
	c.UpdateSelectedText("Chapter one", sec, 0)
	tt.Frame()
	if value() != "Chapter one" || !tt.HasText("Fade in: 1.0s") || !tt.HasText("Fade out: 0.0s") {
		t.Fatalf("after update: %q %v", value(), tt.Texts())
	}
	// undo changes the clip under the form: the form follows
	c.Undo()
	tt.Frame()
	if value() != editor.DefaultText || !tt.HasText("Fade in: 0.5s") {
		t.Fatalf("after undo: %q", value())
	}
	c.Redo()
	tt.Frame()
	if value() != "Chapter one" {
		t.Fatalf("after redo: %q", value())
	}
	// another text clip selected: its words show
	c.Seek(4 * sec)
	c.AddText("Chapter two", 0, 0)
	tt.Frame()
	if value() != "Chapter two" {
		t.Fatalf("second clip: %q", value())
	}
	c.Select(first.ID)
	tt.Frame()
	if value() != "Chapter one" {
		t.Fatalf("first clip again: %q", value())
	}
	// with a video clip selected the form keeps its words, to add them again
	c.Select(clips(c, "video-1")[0].ID)
	tt.Frame()
	if value() != "Chapter one" {
		t.Fatalf("no text selected: %q", value())
	}
	if err := tt.Click("Update"); err != nil || c.Status() != "Select a text clip first." {
		t.Fatalf("%v %q", err, c.Status())
	}
}

func TestMixerSliderDragIsOneUndoStep(t *testing.T) {
	tt, c, _ := window(t, Options{}, song)
	for c.CanUndo() {
		c.Undo()
	}
	c.Redo()
	slider, ok := tt.AccessNamed("Audio volume")
	if !ok {
		t.Fatalf("no slider: %v", tt.Texts())
	}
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
	if got, _ := tt.AccessNamed("Audio volume"); got.Now != tr.Volume || got.Min != 0 || got.Max != 2 {
		t.Fatalf("slider reads %v after redo, the track is at %v", got.Now, tr.Volume)
	}
	c.Undo()
	tt.Frame()
	if got, _ := tt.AccessNamed("Audio volume"); got.Now != 1 {
		t.Fatalf("slider reads %v after undo", got.Now)
	}
	c.Redo()
	if err := tt.Click("Mute"); err != nil {
		t.Fatal(err)
	}
	muted := 0
	for _, tr := range c.Project().Tracks {
		if tr.Muted {
			muted++
		}
	}
	if muted != 1 {
		t.Fatalf("%d tracks muted", muted)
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
	// the sound goes to the Music lane when dragged there
	tt.Drag(timelineAt(t, tt, c, 4*sec, 1), timelineAt(t, tt, c, 4*sec, 2))
	if len(clips(c, "audio-1")) != 0 || len(clips(c, "music-1")) != 1 {
		t.Fatal("drag from Audio to Music")
	}
	// a press on the ruler moves the playhead
	box, _ := tt.AccessNamed("Timeline")
	tt.ClickAt(gui.Point{X: box.Bounds.X + c.Geometry().X(6*sec), Y: box.Bounds.Y + 6})
	if c.Playhead() != 6*sec {
		t.Fatalf("playhead %s", c.Playhead())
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
	render := func() func(at timeline.Us, lane int) color.RGBA {
		img := gui.RenderDraw(1000, int(editor.Height(4)), 1, v.paintTimeline)
		if img == nil || img.Bounds().Dx() != 1000 {
			t.Fatal("no image")
		}
		return func(at timeline.Us, lane int) color.RGBA {
			return img.RGBAAt(int(c.Geometry().X(at)), int(editor.LaneY(lane)+editor.LaneH-8))
		}
	}
	px := render()
	same := func(got color.RGBA, want s.Color) bool {
		return got.R == want.R && got.G == want.G && got.B == want.B
	}
	for lane, want := range []s.Color{colVideo, colAudio, colMusic, colText} {
		at := sec
		if lane == 2 {
			at = 9 * sec
		}
		if got := px(at, lane); !same(got, want) {
			t.Errorf("lane %d at %s is %v, want %v", lane, at, got, want)
		}
	}
	if got := px(10*sec, 0); same(got, colVideo) {
		t.Error("a clip is drawn where the video lane is empty")
	}
	if got := px(7500*timeline.Millisecond, 0); !same(got, colHead) {
		t.Errorf("no playhead at 7.5 s: %v", got)
	}
	// every text is shaped once: painting again, or with the playhead
	// elsewhere, shapes nothing new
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
	px = render()
	if !same(px(sec, 0), colText) || !same(px(sec, 3), colVideo) {
		t.Fatalf("lanes after reordering: %v %v", px(sec, 0), px(sec, 3))
	}
}

// luminance is the relative luminance of WCAG 2.
func luminance(c s.Color) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

func TestClipColoursMeetAA(t *testing.T) {
	white := luminance(colWhite)
	for kind, want := range map[timeline.TrackKind]float64{
		timeline.TrackVideo: 5.17, timeline.TrackAudio: 5.02, timeline.TrackMusic: 5.70, timeline.TrackText: 5.02,
	} {
		ratio := (white + 0.05) / (luminance(trackColor(kind)) + 0.05)
		if ratio < 4.5 || math.Abs(ratio-want) > 0.01 {
			t.Errorf("%s: white text has a contrast of %.2f:1, want %.2f", kind, ratio, want)
		}
	}
	if trackColor("other") != colVideo {
		t.Fatal("unknown kind")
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
