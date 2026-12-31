package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
	"github.com/egoist/mygo/ui"
)

type fakeHost struct {
	bound     map[string]string
	previews  int
	last      timeline.Frame
	exported  int
	opened    int
	downloads []string
	caps      string
}

func newFake() *fakeHost { return &fakeHost{bound: map[string]string{}} }

func (f *fakeHost) OpenFiles()               { f.opened++ }
func (f *fakeHost) BindAsset(id, key string) { f.bound[id] = key }
func (f *fakeHost) Preview(_ timeline.Project, fr timeline.Frame, _ bool) {
	f.previews++
	f.last = fr
}
func (f *fakeHost) PreviewRect(x, y, w, h float32)    {}
func (f *fakeHost) Download(name, _ string, _ []byte) { f.downloads = append(f.downloads, name) }
func (f *fakeHost) LoadProjectFile()                  {}
func (f *fakeHost) Export(timeline.Project)           { f.exported++ }
func (f *fakeHost) Capabilities() string              { return f.caps }

func direct(fn func()) { fn() }

func loaded(t *testing.T) (*controller, *fakeHost) {
	t.Helper()
	h := newFake()
	c := newController(h, direct)
	c.ImportAssets([]importedAsset{
		{Key: "k1", Name: "clip.mp4", Kind: "video", Duration: 10000, Width: 640, Height: 360},
		{Key: "k2", Name: "song.mp3", Kind: "audio", Duration: 20000},
		{Key: "k3", Name: "pic.png", Kind: "image"},
		{Key: "k4", Name: "bad", Kind: "nonsense"},
	})
	return c, h
}

func TestImportPlacesClipsAndBindsKeys(t *testing.T) {
	c, h := loaded(t)
	p := c.ed.Project()
	if len(p.Assets) != 3 || h.bound["a1"] != "k1" || h.bound["a3"] != "k2" || len(h.bound) != 3 {
		t.Fatalf("assets %+v bound %v", p.Assets, h.bound)
	}
	v, _ := p.Track(timeline.TrackVideo)
	a, _ := p.Track(timeline.TrackAudio)
	if len(v.Clips) != 2 || v.Clips[1].Start != 10000 || len(a.Clips) != 1 {
		t.Fatalf("placement video=%+v audio=%+v", v.Clips, a.Clips)
	}
	if h.previews == 0 {
		t.Fatal("no preview calls")
	}
}

func TestSplitDeleteUndoRedo(t *testing.T) {
	c, _ := loaded(t)
	c.Select("")
	c.Seek(4000)
	c.SplitAtPlayhead() // finds the clip under the playhead
	v, _ := c.ed.Project().Track(timeline.TrackVideo)
	if len(v.Clips) != 3 || v.Clips[1].Start != 4000 || c.selected != v.Clips[1].ID {
		t.Fatalf("split %+v sel=%s", v.Clips, c.selected)
	}
	c.DeleteSelected()
	if v, _ = c.ed.Project().Track(timeline.TrackVideo); len(v.Clips) != 2 || c.selected != "" {
		t.Fatal("delete")
	}
	c.Undo()
	if v, _ = c.ed.Project().Track(timeline.TrackVideo); len(v.Clips) != 3 {
		t.Fatal("undo delete")
	}
	c.Redo()
	if v, _ = c.ed.Project().Track(timeline.TrackVideo); len(v.Clips) != 2 {
		t.Fatal("redo delete")
	}
	c.Undo()
	c.Undo() // undo the split; selection of a vanished clip clears
	if c.selected != "" {
		t.Fatal("stale selection")
	}
	c.Seek(-5)
	if c.playhead != 0 {
		t.Fatal("seek clamps")
	}
	c.Seek(10_000_000)
	if c.playhead != c.ed.Project().Duration() {
		t.Fatal("seek clamps high")
	}
	c.SplitAtPlayhead() // playhead at the very end: nothing to split
	if c.status != "Put the playhead inside a clip to split it." {
		t.Fatalf("status %q", c.status)
	}
	c.DeleteSelected() // nothing selected: no-op
	c.Undo()
	c.Undo()
	c.Undo()
	for c.ed.CanUndo() {
		c.Undo()
	}
	c.Undo() // nothing left: no-op
	c.Redo()
}

func TestMixerAndText(t *testing.T) {
	c, _ := loaded(t)
	c.SetVolume(timeline.TrackAudio, 0.25)
	c.SetMute(timeline.TrackMusic, true)
	p := c.ed.Project()
	if tr, _ := p.Track(timeline.TrackAudio); tr.Volume != 0.25 {
		t.Fatal("volume")
	}
	if tr, _ := p.Track(timeline.TrackMusic); !tr.Muted {
		t.Fatal("mute")
	}
	c.SetVolume(timeline.TrackAudio, 7) // invalid: ignored
	if tr, _ := c.ed.Project().Track(timeline.TrackAudio); tr.Volume != 0.25 {
		t.Fatal("bad volume accepted")
	}
	c.AddText("", 0, 0)
	if c.status != "Type some text first." {
		t.Fatal(c.status)
	}
	c.Seek(1000)
	c.AddText("Hello", 500, 500)
	tx := c.selected
	if k, _, _ := c.ed.Project().FindClip(tx); k != timeline.TrackText {
		t.Fatal("text not selected")
	}
	c.UpdateSelectedText("Bye", 4000, 4000)
	_, cl, _ := c.ed.Project().FindClip(tx)
	if cl.Overlay.Text != "Bye" || cl.Overlay.FadeIn+cl.Overlay.FadeOut > cl.Duration {
		t.Fatalf("overlay %+v", cl.Overlay)
	}
	c.Select("a1")
	c.UpdateSelectedText("x", 0, 0)
	if c.status != "Select a text clip first." {
		t.Fatal(c.status)
	}
}

func TestSaveLoad(t *testing.T) {
	c, _ := loaded(t)
	data, err := c.SaveJSON()
	if err != nil {
		t.Fatal(err)
	}
	c2 := newController(newFake(), direct)
	if err := c2.LoadProject(data); err != nil || len(c2.ed.Project().Assets) != 3 {
		t.Fatal("load", err)
	}
	if err := c2.LoadProject([]byte("{")); err == nil || c2.status == "" {
		t.Fatal("bad project accepted")
	}
}

func TestTimelineDragMoveTrimSnap(t *testing.T) {
	c, _ := loaded(t)
	c.geo = geometry{PxPerSec: 100}
	p := c.ed.Project()
	// First video clip is 0..10 s: x from headerW to headerW+1000. Click inside it.
	y := laneY(0) + laneH/2
	if h := c.geo.hitTest(p, headerW+500, y); h.Kind != hitClip || h.Clip != "c2" {
		t.Fatalf("hit %+v", h)
	}
	if h := c.geo.hitTest(p, headerW+2, y); h.Kind != hitHead {
		t.Fatalf("head %+v", h)
	}
	if h := c.geo.hitTest(p, headerW+998, y); h.Kind != hitTail {
		t.Fatalf("tail %+v", h)
	}
	if h := c.geo.hitTest(p, headerW+500, laneY(3)+5); h.Kind != hitLane || h.Track != timeline.TrackText {
		t.Fatalf("lane %+v", h)
	}
	if h := c.geo.hitTest(p, headerW+500, 5); h.Kind != hitRuler {
		t.Fatalf("ruler %+v", h)
	}
	if h := c.geo.hitTest(p, 10, y); h.Kind != hitNone {
		t.Fatalf("header %+v", h)
	}
	if h := c.geo.hitTest(p, headerW+500, 9999); h.Kind != hitNone {
		t.Fatalf("below %+v", h)
	}

	// Trim the tail of the first clip in by 2 s, in one undoable step.
	before := len(c.ed.Project().Tracks[0].Clips)
	c.PointerDown(headerW+998, y)
	c.PointerMove(headerW+998-200, y)
	if _, cl, _ := c.project().FindClip("c2"); cl.Duration != 8000 {
		t.Fatalf("preview trim %+v", cl)
	}
	if _, cl, _ := c.ed.Project().FindClip("c2"); cl.Duration != 10000 {
		t.Fatal("history changed before release")
	}
	c.PointerUp()
	if _, cl, _ := c.ed.Project().FindClip("c2"); cl.Duration != 8000 || c.selected != "c2" {
		t.Fatalf("trim %+v", cl)
	}
	c.Undo()
	if _, cl, _ := c.ed.Project().FindClip("c2"); cl.Duration != 10000 {
		t.Fatal("undo trim")
	}
	if len(c.ed.Project().Tracks[0].Clips) != before {
		t.Fatal("clip count")
	}

	// Move the image clip (10..15 s) to the left edge of the video: collisions are refused,
	// a gap-free move onto 16 s snaps to nothing, and a small move near the end of clip 1 snaps to it.
	c.PointerDown(headerW+1200, y)
	c.PointerMove(headerW+1200-3, y) // 30 ms early: snaps to 10 s
	c.PointerUp()
	if _, cl, _ := c.ed.Project().FindClip("c6"); cl.Start != 10000 {
		t.Fatalf("snap %+v", cl)
	}
	c.PointerDown(headerW+1200, y)
	c.PointerMove(headerW+300, y) // would overlap clip 1: preview keeps the last valid state
	c.PointerUp()
	if _, cl, _ := c.ed.Project().FindClip("c6"); cl.Start != 10000 {
		t.Fatalf("overlap accepted %+v", cl)
	}
	c.PointerMove(0, 0) // no drag: ignored
	c.PointerUp()

	// Head trim of a clip, moving clip forward to a gap.
	c.PointerDown(headerW+1002, y) // head of image clip (starts at 1000 px)
	c.PointerMove(headerW+1002+50, y)
	c.PointerUp()
	if _, cl, _ := c.ed.Project().FindClip("c6"); cl.Start != 10500 || cl.Duration != 4500 {
		t.Fatalf("head trim %+v", cl)
	}
}

func TestScrubOnRuler(t *testing.T) {
	c, _ := loaded(t)
	c.geo = geometry{PxPerSec: 100}
	c.PointerDown(headerW+250, 5)
	c.PointerMove(headerW+400, 5)
	if c.playhead != 4000 {
		t.Fatalf("playhead %d", c.playhead)
	}
	c.PointerUp()
	c.PointerMove(headerW+900, 5)
	if c.playhead != 4000 {
		t.Fatal("scrub continued after release")
	}
	// click on an empty lane clears selection and seeks
	c.Select("c2")
	c.PointerDown(headerW+300, laneY(3)+4)
	c.PointerUp()
	if c.selected != "" || c.playhead != 3000 {
		t.Fatalf("lane click sel=%q head=%d", c.selected, c.playhead)
	}
	c.PointerDown(5, 5) // header area: nothing
	c.PointerUp()
}

func TestZoomBounds(t *testing.T) {
	c, _ := loaded(t)
	for i := 0; i < 50; i++ {
		c.Zoom(2)
	}
	if c.geo.PxPerSec != 600 {
		t.Fatal(c.geo.PxPerSec)
	}
	for i := 0; i < 50; i++ {
		c.Zoom(0.5)
	}
	if c.geo.PxPerSec != 8 {
		t.Fatal(c.geo.PxPerSec)
	}
}

func TestPlayback(t *testing.T) {
	c, _ := loaded(t)
	c.Seek(c.ed.Project().Duration())
	c.TogglePlay() // at the end: restarts
	if !c.playing || c.playhead != 0 {
		t.Fatal("play from end")
	}
	c.Tick(500)
	if c.playhead != 500 {
		t.Fatal("tick")
	}
	c.TogglePlay()
	if c.playing {
		t.Fatal("pause")
	}
	c.Tick(500) // not playing: ignored
	if c.playhead != 500 {
		t.Fatal("tick while paused")
	}
	c.TogglePlay()
	c.Tick(10_000_000)
	if c.playing || c.playhead != c.ed.Project().Duration() {
		t.Fatal("stop at end")
	}
	empty := newController(newFake(), direct)
	empty.TogglePlay()
	if empty.playing || empty.status != "Add a clip to play." {
		t.Fatal("play empty")
	}
}

func TestExportGate(t *testing.T) {
	c, h := loaded(t)
	h.caps = "no WebCodecs"
	c.Export()
	if h.exported != 0 || c.status != "no WebCodecs" {
		t.Fatal("capability gate")
	}
	h.caps = ""
	c.Export()
	if h.exported != 1 {
		t.Fatal("export")
	}
	e := newController(newFake(), direct)
	e.Export()
	if e.status != "Nothing to export yet." {
		t.Fatal(e.status)
	}
}

func TestAddToTimelineOverlapMessage(t *testing.T) {
	c, _ := loaded(t)
	c.Seek(1000)
	c.AddToTimeline("a1", timeline.TrackVideo)
	if c.status != "That would overlap another clip." {
		t.Fatalf("status %q", c.status)
	}
	if friendly(timeline.ErrOutOfRange) == "" || friendly(timeline.ErrWrongTrack) == "" || friendly(timeline.ErrNotFound) == "" {
		t.Fatal("friendly")
	}
}

func TestGeometryHelpers(t *testing.T) {
	g := geometry{PxPerSec: 50, Scroll: 2000}
	if g.t(g.x(7300)) != 7300 {
		t.Fatal("x/t inverse")
	}
	if rulerStep(10) < 5000 || rulerStep(600) != 250 || rulerStep(0.001) != 600000 {
		t.Fatalf("ruler step %d %d", rulerStep(10), rulerStep(600))
	}
	if fmtTime(65_300) != "1:05.3" || fmtTime(-4) != "0:00.0" {
		t.Fatal(fmtTime(65_300))
	}
	r := fitRect(ui.Rect{W: 200, H: 200}, 16, 9)
	if r.W != 200 || r.H != 112.5 || r.Y != 43.75 {
		t.Fatalf("%+v", r)
	}
	if fitRect(ui.Rect{W: 5, H: 5}, 0, 0).W != 5 {
		t.Fatal("degenerate fit")
	}
	if trackTitle(timeline.TrackMusic) != "Music" || trackColor(timeline.TrackText) != colText || trackColor(timeline.TrackAudio) != colAudio ||
		trackColor(timeline.TrackMusic) != colMusic || trackColor("x") != colVideo {
		t.Fatal("track helpers")
	}
	if timelineHeight() <= rulerH {
		t.Fatal("height")
	}
}

func TestExportSession(t *testing.T) {
	var e exportSession
	if err := e.video([]byte{1}, 1, true, 0); err != errNoSession {
		t.Fatal(err)
	}
	if err := e.audio([]byte{1}, 1); err != errNoSession {
		t.Fatal(err)
	}
	if _, err := e.finish(); err != errNoSession {
		t.Fatal(err)
	}
	if err := e.begin(0, 0, 0, nil, 0, 0, nil); err == nil {
		t.Fatal("bad config accepted")
	}
	avcc := []byte{1, 0x42, 0xc0, 0x1f, 0xff, 0xe1, 0, 1, 0x67, 1, 0, 1, 0x68}
	if err := e.begin(320, 180, 90000, avcc, 48000, 2, []byte{0x12, 0x10}); err != nil {
		t.Fatal(err)
	}
	if err := e.video([]byte{0, 0, 0, 1, 0x65}, 3000, true, 0); err != nil {
		t.Fatal(err)
	}
	if err := e.audio([]byte{9, 9, 9}, 1024); err != nil {
		t.Fatal(err)
	}
	b, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(b) < 8 || string(b[4:8]) != "ftyp" || !bytes.Contains(b, []byte("moov")) || !bytes.Contains(b, []byte("mp4a")) {
		t.Fatal("not an mp4")
	}
	if _, err := e.finish(); err != errNoSession {
		t.Fatal("session should end after finish")
	}
	// silent export
	if err := e.begin(320, 180, 90000, avcc, 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.audio([]byte{1}, 1); err == nil {
		t.Fatal("audio accepted without audio config")
	}
}

func TestViewRendersAndReacts(t *testing.T) {
	h := newFake()
	c := newController(h, direct)
	tt := ui.NewTester(c.view, 1280, 800)
	defer tt.Close()
	for _, want := range []string{"Media", "Text overlay", "Audio mixer", "Play"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; have %v", want, tt.Texts())
		}
	}
	c.ImportAssets([]importedAsset{{Key: "k", Name: "holiday.mp4", Kind: "video", Duration: 6000, Width: 1280, Height: 720}})
	tt.Frame()
	if !tt.HasText("holiday.mp4") {
		t.Fatalf("asset not listed: %v", tt.Texts())
	}
	tt.Key(0, ui.KeySpace)
	if !c.playing {
		t.Fatal("space should play")
	}
	tt.Key(0, ui.KeySpace)
	if c.playing {
		t.Fatal("space should pause")
	}
	tt.Key(0, ui.KeyRight)
	if c.playhead != 100 {
		t.Fatalf("right arrow: %d", c.playhead)
	}
	tt.Key(0, ui.KeyS)
	tt.Frame()
	if v, _ := c.ed.Project().Track(timeline.TrackVideo); len(v.Clips) != 2 {
		t.Fatalf("S should split: %+v", v.Clips)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if v, _ := c.ed.Project().Track(timeline.TrackVideo); len(v.Clips) != 1 {
		t.Fatal("undo shortcut")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	tt.Key(0, ui.KeyDelete)
	tt.Frame()
	if err := tt.Click("Open clips…"); err != nil || h.opened != 1 {
		t.Fatalf("open clips: %v opened=%d", err, h.opened)
	}
	if err := tt.Click("Add at playhead"); err != nil {
		t.Fatal(err)
	}
	if k, _, _ := c.ed.Project().FindClip(c.selected); k != timeline.TrackText {
		t.Fatal("add text button")
	}
}

func TestLoadProjectStopsPlaybackAndDrag(t *testing.T) {
	c, _ := loaded(t)
	data, _ := c.SaveJSON()
	c.TogglePlay()
	c.PointerDown(headerW+500, laneY(0)+laneH/2)
	if !c.playing || c.drag == nil {
		t.Fatal("setup")
	}
	if err := c.LoadProject(data); err != nil {
		t.Fatal(err)
	}
	if c.playing || c.drag != nil || c.scrub || c.playhead != 0 {
		t.Fatalf("state after load: playing=%v drag=%v", c.playing, c.drag)
	}
}

func TestPaintTimelineFollowsLaneOrderNotFileOrder(t *testing.T) {
	c, _ := loaded(t)
	data, _ := c.SaveJSON()
	var raw map[string]any
	_ = json.Unmarshal(data, &raw)
	tr := raw["tracks"].([]any)
	for i, j := 0, len(tr)-1; i < j; i, j = i+1, j-1 {
		tr[i], tr[j] = tr[j], tr[i]
	}
	rev, _ := json.Marshal(raw)
	if err := c.LoadProject(rev); err != nil {
		t.Fatal(err)
	}
	img := ui.RenderDraw(900, int(timelineHeight()), 1, func(p *ui.Painter, r ui.Rect) { c.paintTimeline(p, r) })
	if img == nil || img.Bounds().Dx() != 900 {
		t.Fatal("no image")
	}
	// The video clip must paint in the first lane (blue), whatever the file's order.
	x, y := int(headerW+100), int(laneY(0)+laneH/2)
	px := img.RGBAAt(x, y)
	if px.B < px.R || px.B < 150 {
		t.Fatalf("first lane pixel %v is not the video colour", px)
	}
}
