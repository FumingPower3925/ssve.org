package editor

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

const (
	sec = timeline.Second
	ms  = timeline.Millisecond
)

// fakeHost records what the editor asks of its host.
type fakeHost struct {
	pictures     []Picture
	bound        map[string]string
	statuses     []string
	resets       int
	mediaPicks   int
	projectPicks int
	exports      int
	savedName    string
	saved        []byte
	rect         [4]float32
	fail         error // returned by the methods that can fail
}

func newFake() *fakeHost { return &fakeHost{bound: map[string]string{}} }

func (f *fakeHost) Present(p Picture)               { f.pictures = append(f.pictures, p) }
func (f *fakeHost) PlacePreview(x, y, w, h float32) { f.rect = [4]float32{x, y, w, h} }
func (f *fakeHost) Bind(id, key string)             { f.bound[id] = key }
func (f *fakeHost) Reset()                          { f.resets++; clear(f.bound) }
func (f *fakeHost) PickMedia() error                { f.mediaPicks++; return f.fail }
func (f *fakeHost) PickProject() error              { f.projectPicks++; return f.fail }
func (f *fakeHost) Export() error                   { f.exports++; return f.fail }
func (f *fakeHost) Status(msg string)               { f.statuses = append(f.statuses, msg) }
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
	songMP3 = Media{Key: "k2", Name: "song.mp3", Kind: timeline.AssetAudio, Duration: 20 * sec, Size: 2000, Hash: "s1:bb"}
	picPNG  = Media{Key: "k3", Name: "pic.png", Kind: timeline.AssetImage, Width: 800, Height: 600, Size: 3000, Hash: "s1:cc"}
)

// loaded is an editor with a 10 s video (clip c2) followed by an image
// (c6, 5 s) on the video track and a 20 s sound (c4) on the audio track.
func loaded(t *testing.T) (*Controller, *fakeHost, *manual) {
	t.Helper()
	c, h, k := fresh(t)
	got := c.ImportAssets([]Media{clipMP4, songMP3, picPNG})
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
	c.EndVolume()
	if tr, _ := c.Project().Track("audio-1"); tr.Volume != 0.25 {
		t.Fatal("volume")
	}
	c.SetVolume("audio-1", 0.3) // a second drag of the same slider
	c.SetVolume("audio-1", 0.4)
	c.EndVolume()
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
	if c.Status() != "Type some text first." {
		t.Fatal(c.Status())
	}
	c.Seek(sec)
	c.AddText("Hello", sec/2, sec/2)
	cl, ok := c.SelectedText()
	if !ok || cl.Start != sec || cl.Duration != DefaultTextSpan || cl.Overlay.Text != "Hello" || cl.Overlay.FadeIn != sec/2 {
		t.Fatalf("%+v", cl)
	}
	// fades longer than the clip are fitted into it
	c.UpdateSelectedText("Bye", 2*sec, 2*sec)
	cl, _ = c.SelectedText()
	if cl.Overlay.Text != "Bye" || cl.Overlay.FadeIn != 2*sec || cl.Overlay.FadeOut != sec || c.Status() != "Text updated." {
		t.Fatalf("%+v %q", cl.Overlay, c.Status())
	}
	c.UpdateSelectedText("Bye", -sec, 9*sec)
	if cl, _ = c.SelectedText(); cl.Overlay.FadeIn != 0 || cl.Overlay.FadeOut != 3*sec {
		t.Fatalf("%+v", cl.Overlay)
	}
	c.Select("c2")
	if _, ok := c.SelectedText(); ok {
		t.Fatal("a video clip is not text")
	}
	c.UpdateSelectedText("x", 0, 0)
	if c.Status() != "Select a text clip first." {
		t.Fatal(c.Status())
	}
	if err := c.Command(CmdAddText); err != nil {
		t.Fatal(err)
	}
	if cl, ok := c.SelectedText(); !ok || cl.Overlay.Text != DefaultText || cl.Overlay.FadeIn != DefaultFade {
		t.Fatalf("%+v", cl)
	}
}

func TestDragMovesTrimsAndSnaps(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry() // 60 units a second
	// press the middle of the image clip (10 s to 15 s) and move it 2 s later
	c.Press(g.X(12*sec), laneMid(0))
	if !c.Dragging() || c.Selected() != "c6" {
		t.Fatal("press on a clip")
	}
	c.Move(g.X(14*sec), laneMid(0))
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
	c.Press(g.X(12*sec), laneMid(0))
	c.Move(g.X(6*sec), laneMid(0))
	c.Release()
	if clips(c, "video-1")[1].Start != 10*sec {
		t.Fatalf("overlap accepted: %+v", clips(c, "video-1"))
	}
	// a drag that ends where it began leaves no step behind
	before := c.CanRedo()
	c.Press(g.X(12*sec), laneMid(0))
	c.Move(g.X(13*sec), laneMid(0))
	c.Move(g.X(12*sec), laneMid(0))
	c.Release()
	if c.CanRedo() != before {
		t.Fatal("an empty drag cleared redo")
	}

	// trim the tail of the video (ends at 10 s) back to 7 s
	c.Press(g.X(10*sec)-2, laneMid(0))
	c.Move(g.X(7*sec)-2, laneMid(0))
	c.Release()
	if v := clips(c, "video-1")[0]; v.Duration != 7*sec || v.In != 0 {
		t.Fatalf("tail trim: %+v", v)
	}
	// trim its head from 0 to 2 s: the source offset follows
	c.Press(g.X(0)+2, laneMid(0))
	c.Move(g.X(2*sec)+2, laneMid(0))
	c.Release()
	if v := clips(c, "video-1")[0]; v.Start != 2*sec || v.In != 2*sec || v.Duration != 5*sec {
		t.Fatalf("head trim: %+v", v)
	}
	// moving the image so that its start comes within reach of the video's
	// end (7 s) snaps to it: 8 units are 0.133 s
	c.Press(g.X(12*sec), laneMid(0))
	c.Move(g.X(12*sec)-g.Width(3*sec)+5, laneMid(0))
	c.Release()
	if got := clips(c, "video-1")[1].Start; got != 7*sec {
		t.Fatalf("snap to the neighbour: %s", got)
	}
	// and the playhead is a snap target too
	c.Seek(16 * sec)
	c.Press(g.X(9*sec), laneMid(0))
	c.Move(g.X(9*sec)+g.Width(4*sec)-4, laneMid(0)) // its end (12 s) to just short of 16 s
	c.Release()
	if got := clips(c, "video-1")[1].End(); got != 16*sec {
		t.Fatalf("snap to the playhead: %s", got)
	}
}

func TestDragBetweenAudioAndMusic(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	c.Press(g.X(5*sec), laneMid(1)) // the sound, on the Audio lane
	c.Move(g.X(6*sec), laneMid(2))  // to the Music lane, 1 s later
	if a, m := clips(c, "audio-1"), clips(c, "music-1"); len(a) != 0 || len(m) != 1 || m[0].Start != sec {
		t.Fatalf("audio %+v music %+v", a, m)
	}
	c.Move(g.X(6*sec), laneMid(0)) // a sound does not go on the Video lane: it stays on its own
	if a, m := clips(c, "audio-1"), clips(c, "music-1"); len(a) != 1 || len(m) != 0 || a[0].Start != sec {
		t.Fatalf("audio %+v music %+v", a, m)
	}
	c.Move(g.X(5*sec), laneMid(2))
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
	c.Press(g.X(18*sec), laneMid(0)) // the lane, beside the clips
	if c.Selected() != "" || c.Playhead() != 18*sec {
		t.Fatal("press on an empty lane")
	}
	c.Release()
	c.Press(10, laneMid(0)) // the header column does nothing
	if c.Playhead() != 18*sec || c.Dragging() {
		t.Fatal("press on the header")
	}
	c.Release()

	// a drag the window takes away is discarded
	c.Press(g.X(12*sec), laneMid(0))
	c.Move(g.X(17*sec), laneMid(0))
	c.CancelPointer()
	if c.Dragging() || clips(c, "video-1")[1].Start != 10*sec {
		t.Fatal("cancel kept the drag")
	}
	c.Release()
	if clips(c, "video-1")[1].Start != 10*sec {
		t.Fatal("release after cancel committed it")
	}
	// so is one that a new press interrupts
	c.Press(g.X(12*sec), laneMid(0))
	c.Move(g.X(17*sec), laneMid(0))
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
	if c.Status() != "No room at the playhead: added at the end of the Video track." {
		t.Fatal(c.Status())
	}
	// music is reachable: the same sound goes on the Music track
	c.AddToTimeline("a3", timeline.TrackMusic)
	if m := clips(c, "music-1"); len(m) != 1 || m[0].Start != sec || c.Status() != "Added to the Music track at the playhead." {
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
	if c.Status() != "This project has no nonsense track." {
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
	c.ImportAssets([]Media{clipMP4, songMP3, picPNG})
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
	c.Press(c.Geometry().X(sec), laneMid(0))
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
	want := `Opened "Untitled". Its 3 media file(s) are not in the project file: add them again (Open media) to relink them.`
	if c.Status() != want {
		t.Fatal(c.Status())
	}
	if got := c.State().Missing; !reflect.DeepEqual(got, []string{"clip.mp4", "song.mp3", "pic.png"}) {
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
	if err := c.LoadProject(empty); err != nil || c.Status() != `Opened "Untitled".` {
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
	if h.exports != 0 || c.Status() != "Cannot export: 3 media file(s) are missing (clip.mp4, song.mp3, pic.png). Add them again (Open media) to relink them." {
		t.Fatal(c.Status())
	}
	if _, err := c.ExportBegin(); err == nil || c.Exporting() {
		t.Fatal("exported with missing media")
	}

	// the same files again, under the host's new keys, and one new file
	again := func(m Media, key string) Media { m.Key = key; return m }
	extra := Media{Key: "n4", Name: "extra.mp4", Kind: timeline.AssetVideo, Duration: 2 * sec, Hash: "s1:dd"}
	got := c.ImportAssets([]Media{again(songMP3, "n2"), extra, again(clipMP4, "n1")})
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
	c.Press(c.Geometry().X(12*sec), laneMid(0))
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
		"update":  func() { c.UpdateSelectedText("x", 0, 0) },
		"add":     func() { c.AddToTimeline("a1", timeline.TrackVideo) },
		"import":  func() { c.ImportAssets([]Media{picPNG}) },
		"load":    func() { _ = c.LoadProject(h.saved) },
		"open":    c.OpenMedia,
		"project": c.OpenProject,
		"drag": func() {
			c.Press(c.Geometry().X(12*sec), laneMid(0))
			c.Move(c.Geometry().X(14*sec), laneMid(0))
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
		{CmdZoomIn, func() bool { return c.Geometry().PxPerSec == 75 }},
		{CmdZoomOut, func() bool { return c.Geometry().PxPerSec == 60 }},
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
	check("mute", ChangedProject, true, func() { c.SetMute("audio-1", true) })
	check("play", ChangedTransport, true, c.TogglePlay)
	check("pause", ChangedTransport, true, c.Pause)
	check("failed undo", ChangedStatus, false, func() {
		for c.CanRedo() {
			c.Redo()
		}
		got = nil
		c.Redo()
	})
	check("press on a clip", ChangedSelection, false, func() { c.Press(c.Geometry().X(12*sec)-c.Geometry().Width(c.Geometry().Scroll), laneMid(0)) })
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
	if RulerStep(10) != 10*sec || RulerStep(600) != sec/4 || RulerStep(0.001) != 600*sec || RulerStep(70) != sec {
		t.Fatalf("ruler step %s %s", RulerStep(10), RulerStep(600))
	}
	for at, want := range map[timeline.Us]string{65300 * ms: "1:05.3", -4: "0:00.0", 0: "0:00.0", 99 * ms: "0:00.0", 3600 * sec: "60:00.0"} {
		if got := FormatTime(at); got != want {
			t.Errorf("FormatTime(%d) = %q", at, got)
		}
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
		{"header", 10, laneMid(0), Hit{Lane: -1}},
		{"above", g.X(sec), -3, Hit{T: sec, Lane: -1}},
		{"between lanes", g.X(sec), LaneY(1) - 2, Hit{T: sec, Lane: -1}},
		{"body", g.X(5 * sec), laneMid(0), Hit{Kind: HitClip, Clip: "c2", Track: "video-1", T: 5 * sec}},
		{"head", g.X(0) + 3, laneMid(0), Hit{Kind: HitHead, Clip: "c2", Track: "video-1", T: 50 * ms}},
		{"tail", g.X(15*sec) - 3, laneMid(0), Hit{Kind: HitTail, Clip: "c6", Track: "video-1", T: 15*sec - 50*ms}},
		{"empty lane", g.X(17 * sec), laneMid(0), Hit{Kind: HitLane, Track: "video-1", T: 17 * sec}},
		{"audio", g.X(17 * sec), laneMid(1), Hit{Kind: HitClip, Clip: "c4", Track: "audio-1", Lane: 1, T: 17 * sec}},
		{"text lane", g.X(sec), laneMid(3), Hit{Kind: HitLane, Track: "text-1", Lane: 3, T: sec}},
	} {
		if got := g.Hit(p, tc.x, tc.y); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
	// a clip too narrow for handles moves as a whole
	far := Geometry{PxPerSec: MinZoom}
	short, _, _ := timeline.New("s").AddText("text-1", 0, sec, timeline.Overlay{Text: "t"})
	if got := far.Hit(short, far.X(0)+1, laneMid(3)); got.Kind != HitClip {
		t.Fatalf("%+v", got)
	}
	// of two overlapping texts the later one is on top
	two, _, _ := short.AddText("text-1", sec/2, sec, timeline.Overlay{Text: "u"})
	wide := Geometry{PxPerSec: 200}
	if got := wide.Hit(two, wide.X(750*ms), laneMid(3)); got.Clip != two.Tracks[3].Clips[1].ID {
		t.Fatalf("%+v", got)
	}
}

func TestFriendlyAndSentence(t *testing.T) {
	for _, err := range []error{timeline.ErrOverlap, timeline.ErrWrongTrack, timeline.ErrTooMany, timeline.ErrOutOfRange, timeline.ErrNotFound, errors.New("x")} {
		if s := friendly(fmt.Errorf("wrapped: %w", err)); s == "" || !strings.HasSuffix(s, ".") {
			t.Errorf("%v: %q", err, s)
		}
	}
	for in, want := range map[string]string{"": "That did not work.", "disk full": "Disk full.", "Already fine.": "Already fine.", "it failed (code 3)": "It failed (code 3)", "éa": "éa."} {
		if got := sentence(errors.New(in)); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if whyNot(timeline.ErrTooMany) != "the project is full" {
		t.Fatal("whyNot")
	}
}
