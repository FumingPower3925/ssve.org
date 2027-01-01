package editor

import (
	"reflect"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// While the playhead is dragged along a film that plays, the film waits
// under the pointer and the host is told to show its frames in silence:
// a film that goes on playing while it is pulled about is what squeals.
func TestScrubbingHoldsTheFilmAndItsSound(t *testing.T) {
	c, h, k := loaded(t)
	g := c.Geometry()
	c.Seek(2 * sec)
	c.TogglePlay()
	if p := h.last(); !p.Playing || p.Scrubbing {
		t.Fatalf("playing: %+v", p)
	}
	shown := len(h.pictures)
	c.Press(g.X(5*sec), 5) // the ruler
	if len(h.pictures) == shown {
		t.Fatal("the host was not told of the press")
	}
	if p := h.pictures[shown]; p.Playing || !p.Scrubbing {
		t.Fatalf("the first picture after the press still sounds: %+v", p)
	}
	if p := h.last(); p.Playing || !p.Scrubbing || p.Frame.T != 5*sec || len(p.Frame.Videos) != 1 {
		t.Fatalf("pressed: %+v", p)
	}
	if !c.Playing() || !c.Scrubbing() || !c.State().Playing {
		t.Fatal("the film stopped: it only waits")
	}
	k.tick(sec) // the clock goes on, the playhead stays under the pointer
	if c.Playhead() != 5*sec {
		t.Fatalf("the film ran away from the pointer to %s", c.Playhead())
	}
	c.Move(g.X(7*sec), 200)
	c.Move(g.X(6*sec), 5)
	k.tick(sec / 2)
	for i, p := range h.pictures[shown:] {
		if p.Playing || !p.Scrubbing {
			t.Fatalf("picture %d of the scrub sounds: %+v", i, p)
		}
	}
	if h.last().Frame.T != 6*sec {
		t.Fatalf("the frame under the pointer: %s", h.last().Frame.T)
	}
	c.Release()
	if p := h.last(); !p.Playing || p.Scrubbing || p.Frame.T != 6*sec || c.Scrubbing() {
		t.Fatalf("let go: %+v", p)
	}
	k.tick(sec / 2)
	if c.Playhead() != 6*sec+sec/2 {
		t.Fatalf("the film plays on from %s", c.Playhead())
	}

	// A film that was not playing does not start when the playhead is let go.
	c.Pause()
	c.Press(g.X(3*sec), 5)
	if p := h.last(); p.Playing || !p.Scrubbing {
		t.Fatalf("%+v", p)
	}
	c.Release()
	if p := h.last(); p.Playing || p.Scrubbing || c.Playing() {
		t.Fatalf("%+v", p)
	}

	// However a scrub ends, the sound comes back.
	c.TogglePlay()
	for name, end := range map[string]func(){
		"the window took the pointer": c.CancelPointer,
		"escape":                      c.Escape,
		"another tool":                func() { c.SetTool(ToolBlade); c.SetTool(ToolSelect) },
		"a press elsewhere":           func() { c.Press(10, laneMid(1)) },
	} {
		c.Press(g.X(4*sec), 5)
		if !c.Scrubbing() || h.last().Playing {
			t.Fatalf("%s: setup", name)
		}
		end()
		if p := h.last(); c.Scrubbing() || !p.Playing || p.Scrubbing {
			t.Errorf("%s: the film stays silent: %+v", name, p)
		}
	}
	c.Press(g.X(4*sec), 5)
	if _, err := c.ExportBegin(); err != nil || c.Scrubbing() {
		t.Fatalf("an export began in the middle of a scrub: %v", err)
	}
}

func TestBladeCutsWhereItIsPressed(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	if _, _, ok := c.Cut(g.X(4*sec), laneMid(1)); ok || c.Tool() != ToolSelect {
		t.Fatal("the selection tool cuts")
	}
	c.SetTool(ToolBlade)
	if c.Tool() != ToolBlade || !strings.HasPrefix(c.Status(), "Blade:") || c.State().Tool != "blade" {
		t.Fatalf("%q", c.Status())
	}
	c.Seek(8 * sec)
	if id, at, ok := c.Cut(g.X(4*sec), laneMid(1)); !ok || id != "c2" || at != 4*sec {
		t.Fatalf("cut of %q at %s, %v", id, at, ok)
	}
	// near the playhead the blade goes to it, as long as edges snap
	if _, at, ok := c.Cut(g.X(8*sec)+5, laneMid(1)); !ok || at != 8*sec {
		t.Fatalf("near the playhead: %s", at)
	}
	c.ToggleSnap()
	if _, at, _ := c.Cut(g.X(8*sec)+5, laneMid(1)); at == 8*sec || c.Snap() || c.State().Snap || c.Status() != "Snapping is off." {
		t.Fatalf("with snapping off: %s, %q", at, c.Status())
	}
	c.ToggleSnap()
	if !c.Snap() || c.Status() != "Snapping is on." {
		t.Fatal(c.Status())
	}
	// where a part would be too short to last, and off the clips, it cuts nothing
	if id, _, ok := c.Cut(g.X(0)+2, laneMid(1)); ok || id != "c2" {
		t.Fatal("a cut at the very start of a clip")
	}
	if _, _, ok := c.Cut(g.X(17*sec), laneMid(1)); ok {
		t.Fatal("a cut beside the clips")
	}

	c.Press(g.X(4*sec), laneMid(1))
	v := clips(c, "video-1")
	if len(v) != 3 || v[0].Duration != 4*sec || v[1].Start != 4*sec || v[1].In != 4*sec || c.Selected() != v[1].ID || c.Dragging() {
		t.Fatalf("the blade's cut: %+v", v)
	}
	c.Move(g.X(9*sec), laneMid(1)) // the blade holds nothing to move
	c.Release()
	if got := clips(c, "video-1"); !reflect.DeepEqual(got, v) {
		t.Fatalf("the blade moved a clip: %+v", got)
	}
	c.Undo() // a cut is one step
	if len(clips(c, "video-1")) != 2 {
		t.Fatal("undo of a cut")
	}
	// it cuts the clip it is on and no other
	c.Press(g.X(6*sec), laneMid(2))
	if len(clips(c, "audio-1")) != 2 || len(clips(c, "video-1")) != 2 {
		t.Fatal("the blade on the audio lane")
	}
	c.Release()
	c.Press(g.X(0)+2, laneMid(1))
	if c.Status() != "Too close to the clip's edge: each part must last at least 0.1s." || len(clips(c, "video-1")) != 2 {
		t.Fatal(c.Status())
	}
	c.Release()
	// beside the clips the blade moves the playhead, as any tool does
	c.Press(g.X(18*sec), laneMid(1))
	c.Release()
	if c.Playhead() != 18*sec {
		t.Fatalf("playhead %s", c.Playhead())
	}
	// while a film is exported it cuts nothing
	s, err := c.ExportBegin()
	if err != nil {
		t.Fatal(err)
	}
	before := c.Project()
	if _, _, ok := c.Cut(g.X(4*sec), laneMid(1)); ok {
		t.Fatal("a cut is on offer during an export")
	}
	c.Press(g.X(4*sec), laneMid(1))
	c.Release()
	if !reflect.DeepEqual(c.Project(), before) {
		t.Fatal("the blade cut during an export")
	}
	c.ExportEnd(s.ID())

	c.Escape() // puts the blade down
	if c.Tool() != ToolSelect || !strings.HasPrefix(c.Status(), "Selection tool:") {
		t.Fatalf("escape: %q", c.Status())
	}
	for _, tc := range []struct {
		name string
		want Tool
	}{{CmdBlade, ToolBlade}, {CmdSelect, ToolSelect}} {
		if err := c.Command(tc.name); err != nil || c.Tool() != tc.want {
			t.Fatalf("%s: %v", tc.name, err)
		}
	}
	if err := c.Command(CmdSnap); err != nil || c.Snap() {
		t.Fatal("the snap command")
	}
	c.SetTool(Tool(7))
	if c.Tool() != ToolSelect {
		t.Fatal("a tool that is none")
	}
}

// With snapping off, a dragged clip goes where the pointer takes it.
func TestSnappingCanBeTurnedOff(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	c.Seek(17 * sec)
	c.ToggleSnap()
	c.Press(g.X(12*sec), laneMid(1)) // the image, 10 s to 15 s
	c.Move(g.X(14*sec)-3, laneMid(1))
	if _, snapped := c.SnapGuide(); snapped {
		t.Fatal("it snapped")
	}
	c.Release()
	if got := clips(c, "video-1")[1].End(); got == 17*sec || got != 15*sec+g.Span(117) {
		t.Fatalf("the clip ends at %s", got)
	}
}

func TestFadeHandlesDrawOutFades(t *testing.T) {
	c, h, _ := loaded(t)
	g := c.Geometry()
	_, cl, _ := c.Project().FindClip("c2")
	in, out, ok := g.FadeHandles(cl)
	if !ok || in != g.X(0)+FadeInset || out != g.X(10*sec)-FadeInset {
		t.Fatalf("handles at %v and %v, %v", in, out, ok)
	}
	top := LaneY(1) + ClipInset + FadeTop
	for x, want := range map[float32]HitKind{in: HitFadeIn, out: HitFadeOut, in + FadeGrab: HitFadeIn, in + FadeGrab + 1: HitClip, g.X(0) + 3: HitHead} {
		if got := g.Hit(c.Project(), x, top); got.Kind != want || got.Clip != "c2" {
			t.Errorf("at %v: %+v, want kind %v", x, got, want)
		}
	}
	if got := g.Hit(c.Project(), in, top+FadeGrab+1); got.Kind != HitClip {
		t.Fatalf("below the handle: %+v", got)
	}

	c.Press(in, top)
	if kind, held := c.Drag(); !held || kind != HitFadeIn || c.Selected() != "c2" {
		t.Fatal("press on the handle of the fade in")
	}
	c.Move(in+g.Width(2*sec), top+90) // however far down the pointer goes
	if got := clips(c, "video-1")[0]; got.FadeIn != 2*sec || got.Start != 0 || got.Duration != 10*sec {
		t.Fatalf("while it is drawn out: %+v", got)
	}
	if _, snapped := c.SnapGuide(); snapped {
		t.Fatal("a fade snapped")
	}
	c.Release()
	if got := clips(c, "video-1")[0]; got.FadeIn != 2*sec || got.FadeOut != 0 {
		t.Fatalf("let go: %+v", got)
	}
	// the handle is now where the fade ends, and the picture comes up along it
	_, cl, _ = c.Project().FindClip("c2")
	if in, _, _ = g.FadeHandles(cl); in != g.X(2*sec) {
		t.Fatalf("the handle of a 2 s fade is at %v", in)
	}
	c.Seek(sec)
	if v := h.last().Frame.Videos; len(v) != 1 || v[0].Alpha != 0.5 {
		t.Fatalf("half way up the fade: %+v", v)
	}
	if a := h.last().Frame.Audio; len(a) != 2 || a[0].TrackID != "audio-1" || a[0].Gain != 1 || a[1].Gain != 0.5 {
		t.Fatalf("its sound fades with it: %+v", a)
	}

	c.Press(out, top)
	c.Move(out-g.Width(3*sec), top)
	c.Release()
	if got := clips(c, "video-1")[0]; got.FadeIn != 2*sec || got.FadeOut != 3*sec {
		t.Fatalf("fade out: %+v", got)
	}
	// the two never cross: each stops where the other begins
	c.Press(in, top)
	c.Move(g.X(60*sec), top)
	c.Release()
	if got := clips(c, "video-1")[0]; got.FadeIn != 7*sec || got.FadeOut != 3*sec {
		t.Fatalf("drawn past the other: %+v", got)
	}
	_, cl, _ = c.Project().FindClip("c2")
	in, out, _ = g.FadeHandles(cl)
	if out-in < 2*FadeGrab {
		t.Fatalf("the handles are on top of each other: %v and %v", in, out)
	}
	c.Press(in, top)
	c.Move(g.X(-9*sec), top)
	c.Release()
	if got := clips(c, "video-1")[0]; got.FadeIn != 0 || got.FadeOut != 3*sec {
		t.Fatalf("drawn back before the clip: %+v", got)
	}
	// each drag was one step
	for range 4 {
		c.Undo()
	}
	if got := clips(c, "video-1")[0]; got.FadeIn != 0 || got.FadeOut != 0 || c.CanUndo() == false {
		t.Fatalf("after four undos: %+v", got)
	}

	// a sound fades by its handles as a picture does, and a text keeps its
	// fades in its overlay
	_, snd, _ := c.Project().FindClip("c4")
	in, _, _ = g.FadeHandles(snd)
	c.Press(in, LaneY(2)+ClipInset+FadeTop)
	c.Move(in+g.Width(4*sec), 0)
	c.Release()
	if got := clips(c, "audio-1")[0]; got.FadeIn != 4*sec {
		t.Fatalf("the sound's fade: %+v", got)
	}
	c.Seek(0)
	c.AddText("Title", 0, 0)
	txt, _ := c.SelectedText()
	in, _, _ = g.FadeHandles(txt)
	c.Press(in, LaneY(0)+ClipInset+FadeTop)
	c.Move(in+g.Width(sec), 0)
	c.Release()
	if got, _ := c.SelectedText(); got.Overlay.FadeIn != sec || got.FadeIn != 0 {
		t.Fatalf("the text's fade: %+v %+v", got, got.Overlay)
	}

	// a clip drawn too narrow has no handles: a press on it takes all of it
	far := Geometry{PxPerSec: MinZoom}
	if _, _, ok := far.FadeHandles(txt); ok {
		t.Fatal("handles on a clip 24 units wide")
	}
	if got := far.Hit(c.Project(), far.X(txt.Start)+12, LaneY(0)+ClipInset+FadeTop); got.Kind != HitClip {
		t.Fatalf("%+v", got)
	}
}

func TestSetFadesOfAnyClip(t *testing.T) {
	c, _, _ := loaded(t)
	c.Select("")
	c.SetFades(sec, sec)
	if c.Status() != "Select a clip first." {
		t.Fatal(c.Status())
	}
	c.Select("c6") // the image, 5 s
	for _, v := range []timeline.Us{sec / 4, sec / 2, sec} {
		c.SetFades(v, 0) // a slider drawn out
	}
	c.EndEdit()
	c.SetFades(sec, 9*sec) // fitted into the clip
	c.EndEdit()
	if got := clips(c, "video-1")[1]; got.FadeIn != sec || got.FadeOut != 4*sec {
		t.Fatalf("%+v", got)
	}
	c.Undo()
	if got := clips(c, "video-1")[1]; got.FadeIn != sec || got.FadeOut != 0 {
		t.Fatalf("one undo takes one drag back: %+v", got)
	}
	c.Undo()
	if got := clips(c, "video-1")[1]; got.FadeIn != 0 {
		t.Fatalf("the first drag was several steps: %+v", got)
	}
	before := c.CanRedo()
	c.SetFades(0, 0) // what it has already
	if c.CanRedo() != before {
		t.Fatal("setting the fades it has made a step")
	}
	c.Redo()
	c.ResetFades("c6")
	if got := clips(c, "video-1")[1]; got.FadeIn != 0 || got.FadeOut != 0 || c.Status() != "Fades removed." {
		t.Fatalf("%+v %q", got, c.Status())
	}
	c.ResetFades("nope")
	if c.Status() != "That is no longer in the project." {
		t.Fatal(c.Status())
	}
}

// The mark at the end of a lane's header mutes its track.
func TestHeaderMutesItsTrack(t *testing.T) {
	c, h, _ := loaded(t)
	c.Seek(sec)
	c.Press(HeaderW-MuteW/2, laneMid(2))
	c.Release()
	if tr, _ := c.Project().Track("audio-1"); !tr.Muted || c.Status() != "A1 is muted." || c.Playhead() != sec || c.Dragging() {
		t.Fatalf("muted %v, %q", tr.Muted, c.Status())
	}
	if a := h.last().Frame.Audio; len(a) != 1 || a[0].TrackID != "video-1" {
		t.Fatalf("what sounds: %+v", a)
	}
	c.Press(HeaderW-MuteW/2, laneMid(2))
	c.Release()
	if tr, _ := c.Project().Track("audio-1"); tr.Muted || c.Status() != "A1 sounds again." {
		t.Fatalf("muted %v, %q", tr.Muted, c.Status())
	}
	c.Press(HeaderW-MuteW/2, laneMid(1))
	if tr, _ := c.Project().Track("video-1"); !tr.Muted || c.Status() != "V1 is muted." {
		t.Fatal(c.Status())
	}
	c.Release()
	steps := 0
	for c.CanUndo() {
		c.Undo()
		steps++
	}
	if steps != 4 { // the import and three presses
		t.Fatalf("%d steps", steps)
	}
	// a press on the eye mark of a text track hides and reveals it
	c.Redo()
	c.Press(HeaderW-MuteW/2, laneMid(0))
	c.Release()
	if tr, _ := c.Project().Track("text-1"); !tr.Muted || c.Status() != "Text is hidden." {
		t.Fatalf("hide text track: muted=%v status=%q", tr.Muted, c.Status())
	}
	c.Press(HeaderW-MuteW/2, laneMid(0))
	c.Release()
	if tr, _ := c.Project().Track("text-1"); tr.Muted || c.Status() != "Text is visible." {
		t.Fatalf("show text track: muted=%v status=%q", tr.Muted, c.Status())
	}
}
