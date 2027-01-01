package timeline_test

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

const sec = timeline.Second

// pair makes a project with two pictures touching at 5 s on the video track,
// and returns the ID of the second, which holds the transition.
func pair(t *testing.T) (timeline.Project, string, string) {
	t.Helper()
	p := timeline.New("T")
	var a, b, c1, c2 string
	var err error
	if p, a, err = p.AddAsset(timeline.Asset{Name: "a.png", Kind: timeline.AssetImage, Width: 640, Height: 360}); err != nil {
		t.Fatal(err)
	}
	if p, b, err = p.AddAsset(timeline.Asset{Name: "b.png", Kind: timeline.AssetImage, Width: 640, Height: 360}); err != nil {
		t.Fatal(err)
	}
	if p, c1, err = p.AddClip("video-1", a, 0); err != nil {
		t.Fatal(err)
	}
	if p, c2, err = p.AddClip("video-1", b, 5*sec); err != nil {
		t.Fatal(err)
	}
	return p, c1, c2
}

// videos makes two videos on the video track touching at 5 s: the first plays
// 2..5 s of its file, the second all of its own.
func videos(t *testing.T) (p timeline.Project, c1, c2 string) {
	t.Helper()
	p = timeline.New("V")
	var a, b string
	var err error
	if p, a, err = p.AddAsset(timeline.Asset{Name: "a.mp4", Kind: timeline.AssetVideo, Duration: 10 * sec, Width: 640, Height: 360}); err != nil {
		t.Fatal(err)
	}
	if p, b, err = p.AddAsset(timeline.Asset{Name: "b.mp4", Kind: timeline.AssetVideo, Duration: 10 * sec, Width: 640, Height: 360}); err != nil {
		t.Fatal(err)
	}
	if p, c1, err = p.AddClip("video-1", a, 0); err != nil {
		t.Fatal(err)
	}
	// The first plays 2..5 s of its file, on the timeline from 2 s to 5 s.
	if p, err = p.TrimClip(c1, timeline.Head, 2*sec); err != nil {
		t.Fatal(err)
	}
	if p, err = p.TrimClip(c1, timeline.Tail, -5*sec); err != nil {
		t.Fatal(err)
	}
	// The second plays all of its file, from 5 s to 15 s: no source before it.
	if p, c2, err = p.AddClip("video-1", b, 5*sec); err != nil {
		t.Fatal(err)
	}
	return p, c1, c2
}

func TestTransitionHelpers(t *testing.T) {
	var none timeline.Transition
	if !none.IsZero() || !none.Valid() || !none.Normalized().IsZero() {
		t.Fatalf("zero transition: %+v", none)
	}
	for _, tc := range []struct {
		in, want timeline.Transition
	}{
		{timeline.Transition{Kind: timeline.TransitionDissolve}, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: timeline.DefaultTransition}},
		{timeline.Transition{Kind: timeline.TransitionDip, Duration: 5}, timeline.Transition{Kind: timeline.TransitionDip, Duration: timeline.MinTransition}},
		{timeline.Transition{Kind: timeline.TransitionDip, Duration: 30 * sec}, timeline.Transition{Kind: timeline.TransitionDip, Duration: timeline.MaxTransition}},
		{timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec}, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec}},
		{timeline.Transition{Duration: sec}, timeline.Transition{}},
	} {
		if got := tc.in.Normalized(); got != tc.want || (!got.IsZero() && !got.Valid()) {
			t.Errorf("Normalized(%+v) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
	for _, bad := range []timeline.Transition{
		{Kind: "wipe", Duration: sec},
		{Kind: timeline.TransitionDissolve},
		{Kind: timeline.TransitionDissolve, Duration: timeline.MinTransition - 1},
		{Kind: timeline.TransitionDip, Duration: timeline.MaxTransition + 1},
		{Duration: sec},
	} {
		if bad.Valid() {
			t.Errorf("%+v passed Valid", bad)
		}
	}
	for _, k := range timeline.TransitionKinds() {
		if !k.Valid() {
			t.Errorf("offered kind %q is not valid", k)
		}
	}
	for _, d := range timeline.TransitionPresets() {
		if d < timeline.MinTransition || d > timeline.MaxTransition {
			t.Errorf("preset %s is out of range", d)
		}
	}
}

func TestSetClipTransition(t *testing.T) {
	p, c1, c2 := pair(t)
	if !p.CanTransition(c2) || p.CanTransition(c1) || p.CanTransition("nope") {
		t.Fatalf("CanTransition: second %v, first %v", p.CanTransition(c2), p.CanTransition(c1))
	}

	// Errors: the first clip has nothing before it, a track of sound has no
	// transitions, an unknown kind is refused, a missing clip is not found.
	if _, err := p.SetClipTransition(c1, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec}); !errors.Is(err, timeline.ErrInvalidValue) {
		t.Errorf("first clip: %v", err)
	}
	if _, err := p.SetClipTransition(c2, timeline.Transition{Kind: "wipe", Duration: sec}); !errors.Is(err, timeline.ErrInvalidValue) {
		t.Errorf("unknown kind: %v", err)
	}
	if _, err := p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDip, Duration: -1}); !errors.Is(err, timeline.ErrOutOfRange) {
		t.Errorf("negative length: %v", err)
	}
	if _, err := p.SetClipTransition("nope", timeline.Transition{}); !errors.Is(err, timeline.ErrNotFound) {
		t.Errorf("missing clip: %v", err)
	}
	var aud, ac string
	var err error
	if p, aud, err = p.AddAsset(timeline.Asset{Name: "s.wav", Kind: timeline.AssetAudio, Duration: 20 * sec}); err != nil {
		t.Fatal(err)
	}
	if p, ac, err = p.AddClip("audio-1", aud, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := p.SetClipTransition(ac, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec}); !errors.Is(err, timeline.ErrWrongTrack) {
		t.Errorf("sound clip: %v", err)
	}

	// A length of 0 is the default, a long one is brought into range, and the
	// receiver is left as it was.
	before := p.Clone()
	q, err := p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDissolve})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p, before) {
		t.Fatal("SetClipTransition changed its receiver")
	}
	if _, cl, _ := q.FindClip(c2); cl.Transition.Kind != timeline.TransitionDissolve || cl.Transition.Duration != timeline.DefaultTransition {
		t.Fatalf("default length: %+v", cl.Transition)
	}
	q, err = q.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDip, Duration: 9 * sec})
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(c2); cl.Transition != (timeline.Transition{Kind: timeline.TransitionDip, Duration: timeline.MaxTransition}) {
		t.Fatalf("long length: %+v", cl.Transition)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	// Taking it off.
	q, err = q.SetClipTransition(c2, timeline.Transition{})
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(c2); !cl.Transition.IsZero() {
		t.Fatalf("not taken off: %+v", cl.Transition)
	}
}

func TestTransitionUndoRedo(t *testing.T) {
	p, _, c2 := pair(t)
	ed := timeline.NewEditor(p)
	set := func(tr timeline.Transition) {
		t.Helper()
		if err := ed.Apply(func(p timeline.Project) (timeline.Project, error) { return p.SetClipTransition(c2, tr) }); err != nil {
			t.Fatal(err)
		}
	}
	kind := func() timeline.Transition { _, cl, _ := ed.Project().FindClip(c2); return cl.Transition }
	dissolve := timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec}
	dip := timeline.Transition{Kind: timeline.TransitionDip, Duration: timeline.DefaultTransition}
	set(dissolve)
	set(dip)
	if kind() != dip {
		t.Fatalf("after two: %+v", kind())
	}
	ed.Undo()
	if kind() != dissolve {
		t.Fatalf("undo: %+v", kind())
	}
	ed.Undo()
	if !kind().IsZero() {
		t.Fatalf("undo twice: %+v", kind())
	}
	ed.Redo()
	ed.Redo()
	if kind() != dip || ed.Project().Validate() != nil {
		t.Fatalf("redo twice: %+v", kind())
	}
}

func TestJoinLengthAndProgress(t *testing.T) {
	p, c1, c2 := pair(t)
	p, _ = p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec})
	tr, _ := p.Track("video-1")
	j, ok := tr.JoinInto(1)
	if !ok || j.Cut != 5*sec || j.Length != sec || j.Start() != 4500*timeline.Millisecond || j.End() != 5500*timeline.Millisecond {
		t.Fatalf("join: %+v %v", j, ok)
	}
	for _, tc := range []struct {
		at   timeline.Us
		want float64
	}{{4 * sec, 0}, {4500 * timeline.Millisecond, 0}, {4750 * timeline.Millisecond, 0.25}, {5 * sec, 0.5}, {5500 * timeline.Millisecond, 1}, {9 * sec, 1}} {
		if got := j.Progress(tc.at); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("Progress(%s) = %v, want %v", tc.at, got, tc.want)
		}
	}
	if j.Contains(4499999) || !j.Contains(4500000) || !j.Contains(5499999) || j.Contains(5500000) {
		t.Error("the window is not half-open at its ends")
	}
	if _, ok := tr.JoinInto(0); ok {
		t.Error("the first clip has a join")
	}

	// A short clip holds a long transition to half of itself, and an odd
	// length is made even. Shorter clips cannot be made than MinClip, so the
	// second is trimmed to 300 ms: the transition is 150 ms at most.
	q, err := p.TrimClip(c2, timeline.Tail, -(5*sec - 300*timeline.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	q, err = q.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: 2 * sec})
	if err != nil {
		t.Fatal(err)
	}
	tr, _ = q.Track("video-1")
	if j, ok := tr.JoinInto(1); !ok || j.Length != 150*timeline.Millisecond {
		t.Fatalf("short clip join: %+v %v", j, ok)
	}
	if got := q.TransitionLength(c2); got != 150*timeline.Millisecond {
		t.Fatalf("TransitionLength = %s", got)
	}
	// Either end of a clip keeps a quarter of it: the windows never meet.
	_ = c1
	q, err = p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: 2*sec + 1})
	if err != nil {
		t.Fatal(err)
	}
	tr, _ = q.Track("video-1")
	if j, _ := tr.JoinInto(1); j.Length%2 != 0 || j.Length > timeline.MaxTransition {
		t.Fatalf("odd length: %+v", j)
	}
}

// layers summarises a frame's pictures as "clip:alpha" for a quick look.
func alphaOf(f timeline.Frame, clip string) (float64, bool) {
	for _, v := range f.Videos {
		if v.ClipID == clip {
			return v.Alpha, true
		}
	}
	return 0, false
}

func TestDissolveAlphas(t *testing.T) {
	p, c1, c2 := pair(t)
	p, _ = p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec})
	c := timeline.NewComposer(p)

	// Outside the window, one picture at full alpha and no auxiliary one.
	for _, at := range []timeline.Us{0, 4 * sec, 4499999, 5500000, 7 * sec} {
		f := c.Frame(at)
		if len(f.Videos) != 1 || f.Videos[0].Alpha != 1 || f.Videos[0].Aux {
			t.Errorf("t=%s outside the window: %+v", at, f.Videos)
		}
	}
	// In the window both pictures: the outgoing one whole, beneath; the
	// incoming one over it, at the eased progress of the window.
	for _, tc := range []struct {
		at   timeline.Us
		want float64
	}{{4500 * timeline.Millisecond, 0}, {4750 * timeline.Millisecond, timeline.Ease(0.25)}, {5 * sec, 0.5}, {5250 * timeline.Millisecond, timeline.Ease(0.75)}, {5499999, 1}} {
		f := c.Frame(tc.at)
		if len(f.Videos) != 2 {
			t.Fatalf("t=%s: %d pictures", tc.at, len(f.Videos))
		}
		out, in := f.Videos[0], f.Videos[1]
		if out.ClipID != c1 || in.ClipID != c2 || out.Alpha != 1 || out.Aux || !in.Aux || math.Abs(in.Alpha-tc.want) > 1e-5 {
			t.Errorf("t=%s: out %+v, in %+v, want in alpha %v", tc.at, out, in, tc.want)
		}
	}
	// Both pictures are placed by their own matrices.
	f := c.Frame(5 * sec)
	if f.Videos[0].Matrix == nil || f.Videos[1].Matrix == nil {
		t.Error("a picture of the window has no matrix")
	}
}

func TestDipAlphas(t *testing.T) {
	p, c1, c2 := pair(t)
	p, _ = p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDip, Duration: sec})
	c := timeline.NewComposer(p)
	for _, tc := range []struct {
		at   timeline.Us
		clip string
		want float64
	}{
		{4 * sec, c1, 1}, {4500 * timeline.Millisecond, c1, 1}, {4750 * timeline.Millisecond, c1, timeline.Ease(0.5)},
		{4999999, c1, 0}, {5 * sec, c2, 0}, {5250 * timeline.Millisecond, c2, timeline.Ease(0.5)}, {5500 * timeline.Millisecond, c2, 1}, {6 * sec, c2, 1},
	} {
		f := c.Frame(tc.at)
		if len(f.Videos) != 1 || f.Videos[0].ClipID != tc.clip || f.Videos[0].Aux || math.Abs(f.Videos[0].Alpha-tc.want) > 1e-5 {
			t.Errorf("t=%s: %+v, want %s at %v", tc.at, f.Videos, tc.clip, tc.want)
		}
	}
	// Black at the cut: what shows there has no alpha.
	if a, ok := alphaOf(c.Frame(5*sec), c2); !ok || a != 0 {
		t.Errorf("at the cut: %v %v", a, ok)
	}
}

func TestTransitionSupersedesFades(t *testing.T) {
	p, c1, c2 := pair(t)
	var err error
	if p, err = p.SetFades(c1, 0, 2*sec); err != nil {
		t.Fatal(err)
	}
	if p, err = p.SetFades(c2, 2*sec, 0); err != nil {
		t.Fatal(err)
	}
	c := timeline.NewComposer(p)
	// Without a transition the fades are what they were: 4.5 s is within
	// the first clip's fade out.
	if a, _ := alphaOf(c.Frame(4500*timeline.Millisecond), c1); a >= 1 {
		t.Fatalf("a fade out at 4.5 s: %v", a)
	}
	p, _ = p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec})
	c = timeline.NewComposer(p)
	f := c.Frame(5250 * timeline.Millisecond)
	if out, _ := alphaOf(f, c1); out != 1 {
		t.Errorf("outgoing alpha with a transition: %v", out)
	}
	if in, _ := alphaOf(f, c2); math.Abs(in-timeline.Ease(0.75)) > 1e-5 {
		t.Errorf("incoming alpha with a transition: %v", in)
	}
	// The fade gives way wholly, even beyond the window; it is not lost,
	// and comes back at once when the transition is taken off.
	if a, _ := alphaOf(c.Frame(6*sec), c2); a != 1 {
		t.Errorf("the fade in of the incoming clip shows beside the transition: %v", a)
	}
	p, _ = p.SetClipTransition(c2, timeline.Transition{})
	back := timeline.NewComposer(p)
	if a, _ := alphaOf(back.Frame(4500*timeline.Millisecond), c1); a >= 1 {
		t.Errorf("the fade out did not come back: %v", a)
	}
	if a, _ := alphaOf(back.Frame(6*sec), c2); a >= 1 {
		t.Errorf("the fade in did not come back: %v", a)
	}
}

func TestTransitionSourceHandlesAndHolds(t *testing.T) {
	p, c1, c2 := videos(t)
	tr, _ := p.Track("video-1")
	if tr.Clips[0].Start != 2*sec || tr.Clips[0].In != 2*sec || tr.Clips[0].Duration != 3*sec || tr.Clips[1].Start != 5*sec {
		t.Fatalf("setup: %+v", tr.Clips)
	}
	p, err := p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec})
	if err != nil {
		t.Fatal(err)
	}
	c := timeline.NewComposer(p)
	// Before the cut the incoming clip has no source before its start: it
	// holds its first frame. The outgoing clip plays its own source.
	f := c.Frame(4750 * timeline.Millisecond)
	if len(f.Videos) != 2 || f.Videos[0].ClipID != c1 || f.Videos[1].ClipID != c2 {
		t.Fatalf("layers: %+v", f.Videos)
	}
	if f.Videos[0].SourceTime != 4750*timeline.Millisecond || f.Videos[1].SourceTime != 0 {
		t.Errorf("before the cut: out %s, in %s", f.Videos[0].SourceTime, f.Videos[1].SourceTime)
	}
	// After the cut the outgoing clip runs on into the rest of its file.
	f = c.Frame(5250 * timeline.Millisecond)
	if f.Videos[0].SourceTime != 5250*timeline.Millisecond || f.Videos[1].SourceTime != 250*timeline.Millisecond {
		t.Errorf("after the cut: out %s, in %s", f.Videos[0].SourceTime, f.Videos[1].SourceTime)
	}

	// Where the incoming clip has source before it, it plays that, and where
	// the outgoing one has none after it, it holds its last frame.
	q := timeline.New("H")
	var a, b string
	q, a, _ = q.AddAsset(timeline.Asset{Name: "a.mp4", Kind: timeline.AssetVideo, Duration: 4 * sec, Width: 640, Height: 360})
	q, b, _ = q.AddAsset(timeline.Asset{Name: "b.mp4", Kind: timeline.AssetVideo, Duration: 10 * sec, Width: 640, Height: 360})
	q, x, _ := q.AddClip("video-1", a, 0)
	q, y, _ := q.AddClip("video-1", b, 4*sec)
	if q, err = q.TrimClip(y, timeline.Head, 3*sec); err != nil { // In 3 s, starting at 7 s
		t.Fatal(err)
	}
	if q, err = q.MoveClip(y, 4*sec); err != nil {
		t.Fatal(err)
	}
	if q, err = q.SetClipTransition(y, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec}); err != nil {
		t.Fatal(err)
	}
	c = timeline.NewComposer(q)
	f = c.Frame(4250 * timeline.Millisecond) // the first ends at 4 s with its file
	if f.Videos[0].ClipID != x || f.Videos[0].SourceTime != 4*sec-1 {
		t.Errorf("outgoing clip past its file: %+v", f.Videos[0])
	}
	if f.Videos[1].ClipID != y || f.Videos[1].SourceTime != 3*sec+250*timeline.Millisecond {
		t.Errorf("incoming clip: %+v", f.Videos[1])
	}
	f = c.Frame(3750 * timeline.Millisecond)
	if f.Videos[1].SourceTime != 3*sec-250*timeline.Millisecond {
		t.Errorf("incoming clip before its start plays the source before it: %s", f.Videos[1].SourceTime)
	}
}

func TestTransitionAtSpeed(t *testing.T) {
	p := timeline.New("S")
	var a string
	p, a, _ = p.AddAsset(timeline.Asset{Name: "a.mp4", Kind: timeline.AssetVideo, Duration: 20 * sec, Width: 640, Height: 360})
	p, x, _ := p.AddClip("video-1", a, 0)
	p, err := p.SetClipSpeed(x, 2) // 20 s of source in 10 s
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.TrimClip(x, timeline.Tail, -5*sec) // 5 s long on the timeline, 10 s of source
	if err != nil {
		t.Fatal(err)
	}
	p, y, _ := p.AddClip("video-1", a, 5*sec)
	p, err = p.TrimClip(y, timeline.Head, 5*sec) // the second starts at 10 s
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.MoveClip(y, 5*sec)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.SetClipTransition(y, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec})
	if err != nil {
		t.Fatal(err)
	}
	f := timeline.NewComposer(p).Frame(5250 * timeline.Millisecond)
	if len(f.Videos) != 2 {
		t.Fatalf("layers %+v", f.Videos)
	}
	// The outgoing clip runs at 2x past its end: 0.25 s of timeline is 0.5 s of source.
	if f.Videos[0].SourceTime != 10*sec+500*timeline.Millisecond || f.Videos[0].Speed != 2 {
		t.Errorf("outgoing at 2x: %+v", f.Videos[0])
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestTransitionWithTransformsAndFreeze(t *testing.T) {
	p, _, c2 := videos(t)
	var err error
	if p, err = p.SetTransform(c2, timeline.Transform{Scale: timeline.ScaleFill, Rotation: 90, FlipH: true}); err != nil {
		t.Fatal(err)
	}
	if p, err = p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec}); err != nil {
		t.Fatal(err)
	}
	f := timeline.NewComposer(p).Frame(5 * sec)
	if len(f.Videos) != 2 {
		t.Fatalf("layers %+v", f.Videos)
	}
	want := timeline.Transform{Scale: timeline.ScaleFill, Rotation: 90, FlipH: true}
	if !f.Videos[0].Transform.IsZero() || f.Videos[1].Transform != want {
		t.Errorf("transforms: %+v / %+v", f.Videos[0].Transform, f.Videos[1].Transform)
	}
	if m := timeline.Place(640, 360, 1280, 720, want).Matrix; *f.Videos[1].Matrix != m {
		t.Errorf("incoming matrix %v, want %v", *f.Videos[1].Matrix, m)
	}

	// A freeze frame joined to the clip before it holds its still through the transition.
	p, frozen, err := p.FreezeFrameAt(c2, 8*sec, sec)
	if err != nil {
		t.Fatal(err)
	}
	if p, err = p.SetClipTransition(frozen, timeline.Transition{Kind: timeline.TransitionDip, Duration: 300 * timeline.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	f = timeline.NewComposer(p).Frame(8*sec + 100*timeline.Millisecond)
	if len(f.Videos) != 1 || !f.Videos[0].Freeze || f.Videos[0].ClipID != frozen || f.Videos[0].Alpha <= 0 || f.Videos[0].Alpha >= 1 {
		t.Errorf("the still: %+v", f.Videos)
	}
}

func TestDissolveAudioCrossfade(t *testing.T) {
	p := timeline.New("A")
	var a string
	var err error
	p, a, _ = p.AddAsset(timeline.Asset{Name: "a.mp4", Kind: timeline.AssetVideo, Duration: 30 * sec, Width: 640, Height: 360})
	p, x, _ := p.AddClip("video-1", a, 0)
	if p, err = p.TrimClip(x, timeline.Tail, -22*sec); err != nil { // 0..8 s
		t.Fatal(err)
	}
	p, y, _ := p.AddClip("video-1", a, 8*sec)
	if p, err = p.SetClipTransition(y, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec}); err != nil {
		t.Fatal(err)
	}
	tr, _ := p.Track("video-1")
	ast, _ := p.Asset(a)
	// The outgoing sound runs half a second on and falls over the whole
	// window; the incoming clip has no source before it (In is 0), so it
	// comes in from the cut and not before.
	so, si := tr.AudioSpan(0, ast), tr.AudioSpan(1, ast)
	if so.Start != 0 || so.End() != 8500*timeline.Millisecond || so.FadeOut != sec {
		t.Errorf("outgoing span %+v", so)
	}
	if si.Start != 8*sec || si.In != 0 || si.FadeIn != 500*timeline.Millisecond {
		t.Errorf("incoming span (no handle) %+v", si)
	}
	f := timeline.NewComposer(p).Frame(8250 * timeline.Millisecond)
	if len(f.Audio) != 2 {
		t.Fatalf("audio layers at 8.25 s: %+v", f.Audio)
	}
	for _, l := range f.Audio {
		if l.Gain < 0 || l.Gain > 1 {
			t.Errorf("gain out of range: %+v", l)
		}
	}
	if f = timeline.NewComposer(p).Frame(7700 * timeline.Millisecond); len(f.Audio) != 1 {
		t.Errorf("audio layers before the window: %+v", f.Audio)
	}
}

func TestDissolveAudioWithHandles(t *testing.T) {
	// Two neighbouring stretches of one 20 s file: 0..10 s and 10..20 s,
	// joined at 10 s. The handles are whole, so the crossfade is exact: the
	// outgoing gain is 1 − Ease(p) and the incoming Ease(p).
	p := timeline.New("H")
	var a string
	p, a, _ = p.AddAsset(timeline.Asset{Name: "a.mp4", Kind: timeline.AssetVideo, Duration: 20 * sec, Width: 640, Height: 360})
	p, x, _ := p.AddClip("video-1", a, 0)
	p, y, err := p.SplitClip(x, 10*sec)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.SetClipTransition(y, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec})
	if err != nil {
		t.Fatal(err)
	}
	c := timeline.NewComposer(p)
	for _, at := range []timeline.Us{9500 * timeline.Millisecond, 9750 * timeline.Millisecond, 10 * sec, 10250 * timeline.Millisecond, 10499999} {
		f := c.Frame(at)
		if len(f.Audio) != 2 {
			t.Fatalf("t=%s: %d audio layers", at, len(f.Audio))
		}
		pr := float64(at-9500*timeline.Millisecond) / float64(sec)
		var out, in float64 = -1, -1
		for _, l := range f.Audio {
			if l.ClipID == x {
				out = l.Gain
			} else {
				in = l.Gain
			}
			if l.SourceTime != at { // both play the one file: the cut is seamless
				t.Errorf("t=%s: %s plays the source at %s", at, l.ClipID, l.SourceTime)
			}
		}
		if math.Abs(out-(1-timeline.Ease(pr))) > 1e-4 || math.Abs(in-timeline.Ease(pr)) > 1e-4 {
			t.Errorf("t=%s: out %v in %v, want %v and %v", at, out, in, 1-timeline.Ease(pr), timeline.Ease(pr))
		}
	}
	// The dip fades each side to silence by the cut, and has no overlap.
	p, err = p.SetClipTransition(y, timeline.Transition{Kind: timeline.TransitionDip, Duration: sec})
	if err != nil {
		t.Fatal(err)
	}
	c = timeline.NewComposer(p)
	if f := c.Frame(9750 * timeline.Millisecond); len(f.Audio) != 1 || math.Abs(f.Audio[0].Gain-timeline.Ease(0.5)) > 1e-4 {
		t.Errorf("dip, before the cut: %+v", f.Audio)
	}
	if f := c.Frame(10250 * timeline.Millisecond); len(f.Audio) != 1 || f.Audio[0].ClipID != y || math.Abs(f.Audio[0].Gain-timeline.Ease(0.5)) > 1e-4 {
		t.Errorf("dip, after the cut: %+v", f.Audio)
	}
}

func TestTransitionsTidy(t *testing.T) {
	has := func(p timeline.Project, id string) bool {
		_, cl, ok := p.FindClip(id)
		return ok && !cl.Transition.IsZero()
	}
	set := func() (timeline.Project, string, string) {
		p, c1, c2 := pair(t)
		p, err := p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec})
		if err != nil {
			t.Fatal(err)
		}
		return p, c1, c2
	}
	kept := func(what string, p timeline.Project, err error, id string, want bool) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if err := p.Validate(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if has(p, id) != want {
			t.Errorf("%s: transition kept = %v, want %v", what, has(p, id), want)
		}
	}

	p, c1, c2 := set()
	q, err := p.MoveClip(c2, 6*sec)
	kept("move away", q, err, c2, false)
	q, err = p.MoveClip(c2, 5*sec)
	kept("move in place", q, err, c2, true)
	q, err = p.TrimClip(c1, timeline.Tail, -sec)
	kept("trim the outgoing tail", q, err, c2, false)
	q, err = p.TrimClip(c1, timeline.Head, sec)
	kept("trim the outgoing head", q, err, c2, true)
	q, err = p.TrimClip(c2, timeline.Head, sec)
	kept("trim the incoming head", q, err, c2, false)
	q, err = p.TrimClip(c2, timeline.Tail, -sec)
	kept("trim the incoming tail", q, err, c2, true)
	q, err = p.DeleteClip(c1)
	kept("delete the outgoing clip", q, err, c2, false)

	// A split, a copy: the new clip is joined to nothing.
	q, right, err := p.SplitClip(c2, 7*sec)
	kept("split", q, err, right, false)
	if !has(q, c2) {
		t.Error("the left half lost its transition")
	}
	q, twin, err := p.DuplicateClip(c2)
	kept("duplicate", q, err, twin, false)

	// A file, whatever made it, holds to the rules.
	bad := func(what string, edit func(*timeline.Project)) {
		t.Helper()
		p, _, _ := set()
		edit(&p)
		if p.Validate() == nil {
			t.Errorf("%s was accepted", what)
		}
	}
	bad("an unknown kind", func(p *timeline.Project) {
		p.Tracks[1].Clips[1].Transition = timeline.Transition{Kind: "wipe", Duration: sec}
	})
	bad("a length out of range", func(p *timeline.Project) {
		p.Tracks[1].Clips[1].Transition = timeline.Transition{Kind: timeline.TransitionDissolve, Duration: 1}
	})
	bad("a transition with a gap before it", func(p *timeline.Project) { p.Tracks[1].Clips[1].Start += 1000 })
	bad("a transition on the first clip", func(p *timeline.Project) {
		p.Tracks[1].Clips[0].Transition = timeline.Transition{Kind: timeline.TransitionDip, Duration: sec}
	})
	bad("a transition on a sound clip", func(p *timeline.Project) {
		p.Assets = append(p.Assets, timeline.Asset{ID: "s9", Name: "s", Kind: timeline.AssetAudio, Duration: 9 * sec})
		p.Tracks[2].Clips = append(p.Tracks[2].Clips, timeline.Clip{ID: "c99", AssetID: "s9", Duration: 3 * sec})
		p.Tracks[2].Clips = append(p.Tracks[2].Clips, timeline.Clip{ID: "c98", AssetID: "s9", Start: 3 * sec, Duration: 3 * sec,
			Transition: timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec}})
	})
}

func TestFreezeTakesTheTransition(t *testing.T) {
	p, _, c2 := videos(t)
	p, err := p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDip, Duration: sec})
	if err != nil {
		t.Fatal(err)
	}
	// A freeze frame at the very start of the clip goes before it and is what
	// the transition now leads into.
	q, frozen, err := p.FreezeFrameAt(c2, 5*sec, 2*sec)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	_, fz, _ := q.FindClip(frozen)
	_, cl, _ := q.FindClip(c2)
	if fz.Transition.Kind != timeline.TransitionDip || !cl.Transition.IsZero() {
		t.Errorf("still %+v, clip %+v", fz.Transition, cl.Transition)
	}
	// Inside the clip the left half keeps its cut, the still and the right half have none.
	q, frozen, err = p.FreezeFrameAt(c2, 8*sec, 2*sec)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	_, fz, _ = q.FindClip(frozen)
	_, cl, _ = q.FindClip(c2)
	if !fz.Transition.IsZero() || cl.Transition.Kind != timeline.TransitionDip {
		t.Errorf("still %+v, clip %+v", fz.Transition, cl.Transition)
	}
}

func TestSpeedChangeKeepsTransitionsValid(t *testing.T) {
	p, c1, c2 := videos(t)
	p, err := p.SetClipTransition(c2, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: 500 * timeline.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	// Speeding up the outgoing clip shortens it and leaves a gap.
	q, err := p.SetClipSpeed(c1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(c2); !cl.Transition.IsZero() {
		t.Errorf("a transition across a gap: %+v", cl.Transition)
	}
	// Slowing it down pushes the next clip along and keeps them touching.
	q, err = p.SetClipSpeed(c1, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(c2); cl.Transition.IsZero() {
		t.Error("the transition was lost though the clips still touch")
	}
}
