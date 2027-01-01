package timeline_test

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

func TestSetClipSpeed(t *testing.T) {
	p := timeline.New("Speed")
	var vid, img, aud string
	var err error
	if p, vid, err = p.AddAsset(timeline.Asset{Name: "clip.mp4", Kind: timeline.AssetVideo, Duration: 6 * timeline.Second, Width: 1280, Height: 720}); err != nil {
		t.Fatal(err)
	}
	if p, img, err = p.AddAsset(timeline.Asset{Name: "pic.png", Kind: timeline.AssetImage, Width: 640, Height: 360}); err != nil {
		t.Fatal(err)
	}
	if p, aud, err = p.AddAsset(timeline.Asset{Name: "vox.wav", Kind: timeline.AssetAudio, Duration: 4 * timeline.Second}); err != nil {
		t.Fatal(err)
	}
	var c1, c2, cAud, cTxt string
	if p, c1, err = p.AddClip("video-1", vid, 0); err != nil {
		t.Fatal(err)
	}
	if p, c2, err = p.AddClip("video-1", img, 6*timeline.Second); err != nil {
		t.Fatal(err)
	}
	if p, cAud, err = p.AddClip("audio-1", aud, 0); err != nil {
		t.Fatal(err)
	}
	if p, cTxt, err = p.AddText("text-1", 0, 2*timeline.Second, timeline.Overlay{Text: "Hi"}); err != nil {
		t.Fatal(err)
	}
	if p, err = p.SetFades(c1, 2*timeline.Second, 2*timeline.Second); err != nil {
		t.Fatal(err)
	}

	// 2x halves timeline duration (6s -> 3s) and shrinks fades that no longer fit.
	q, err := p.SetClipSpeed(c1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	_, cl, _ := q.FindClip(c1)
	if cl.Speed != 2 || cl.EffectiveSpeed() != 2 || cl.Duration != 3*timeline.Second || cl.SourceSpan() != 6*timeline.Second {
		t.Fatalf("2x clip: %+v span=%s", cl, cl.SourceSpan())
	}
	if cl.FadeIn != 1500*timeline.Millisecond || cl.FadeOut != 1500*timeline.Millisecond {
		t.Fatalf("fades after 2x shrink: in=%s out=%s", cl.FadeIn, cl.FadeOut)
	}
	if cl.SourceTime(timeline.Second) != 2*timeline.Second {
		t.Fatalf("SourceTime(1s) at 2x = %s, want 2s", cl.SourceTime(timeline.Second))
	}

	// 0.5x from 2x expands clip to 12s and ripples c2 from 6s -> 12s cleanly.
	r, err := q.SetClipSpeed(c1, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	_, cl1, _ := r.FindClip(c1)
	_, cl2, _ := r.FindClip(c2)
	if cl1.Speed != 0.5 || cl1.Duration != 12*timeline.Second || cl2.Start != 12*timeline.Second {
		t.Fatalf("0.5x ripple: cl1=%+v cl2=%+v", cl1, cl2)
	}
	if cl1.SourceTime(2*timeline.Second) != timeline.Second {
		t.Fatalf("SourceTime(2s) at 0.5x = %s, want 1s", cl1.SourceTime(2*timeline.Second))
	}

	// Back to 1x collapses Speed to 0 and restores 6s duration.
	back, err := r.SetClipSpeed(c1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := back.Validate(); err != nil {
		t.Fatal(err)
	}
	_, clBack, _ := back.FindClip(c1)
	if clBack.Speed != 0 || clBack.EffectiveSpeed() != 1 || clBack.Duration != 6*timeline.Second {
		t.Fatalf("back to 1x: %+v", clBack)
	}

	// Audio clips support speed too (4s at 4x -> 1s; at 0.25x -> 16s).
	qa, err := p.SetClipSpeed(cAud, 4)
	if err != nil {
		t.Fatal(err)
	}
	if _, ca, _ := qa.FindClip(cAud); ca.Duration != timeline.Second || ca.Speed != 4 {
		t.Fatalf("audio 4x: %+v", ca)
	}
	qs, err := qa.SetClipSpeed(cAud, 0.25)
	if err != nil {
		t.Fatal(err)
	}
	if _, ca, _ := qs.FindClip(cAud); ca.Duration != 16*timeline.Second || ca.Speed != 0.25 {
		t.Fatalf("audio 0.25x: %+v", ca)
	}

	// Refusals: bad speed, text clip, image clip, unknown clip.
	for _, bad := range []float64{0, -1, 0.2, 4.1, math.NaN(), math.Inf(1)} {
		if _, err := p.SetClipSpeed(c1, bad); !errors.Is(err, timeline.ErrInvalidValue) {
			t.Errorf("speed %v: err=%v, want ErrInvalidValue", bad, err)
		}
	}
	if _, err := p.SetClipSpeed(c2, 2); !errors.Is(err, timeline.ErrInvalidValue) {
		t.Errorf("image clip speed: %v", err)
	}
	if _, err := p.SetClipSpeed(cTxt, 2); !errors.Is(err, timeline.ErrInvalidValue) {
		t.Errorf("text clip speed: %v", err)
	}
	if _, err := p.SetClipSpeed("nope", 2); !errors.Is(err, timeline.ErrNotFound) {
		t.Errorf("missing clip speed: %v", err)
	}

	// Very short clip (200ms asset) cannot run at 4x because MinClip*4 > asset duration.
	shortP := timeline.New("Short")
	shortP, sv, _ := shortP.AddAsset(timeline.Asset{Name: "s.mp4", Kind: timeline.AssetVideo, Duration: 200 * timeline.Millisecond})
	shortP, sc, _ := shortP.AddClip("video-1", sv, 0)
	if _, err := shortP.SetClipSpeed(sc, 4); !errors.Is(err, timeline.ErrOutOfRange) {
		t.Fatalf("short clip at 4x: %v, want ErrOutOfRange", err)
	}
}

func TestSpeedTrimSplitDetach(t *testing.T) {
	p := timeline.New("SpeedOps")
	p, vid, _ := p.AddAsset(timeline.Asset{Name: "clip.mp4", Kind: timeline.AssetVideo, Duration: 10 * timeline.Second, Width: 1280, Height: 720})
	p, cid, _ := p.AddClip("video-1", vid, 0)
	p, err := p.SetClipSpeed(cid, 2) // 5s on timeline, covers 10s of source
	if err != nil {
		t.Fatal(err)
	}

	// Head trim +1s at 2x advances In by 2s, Start to 1s, Duration to 4s.
	p, err = p.TrimClip(cid, timeline.Head, timeline.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, cl, _ := p.FindClip(cid)
	if cl.Start != timeline.Second || cl.In != 2*timeline.Second || cl.Duration != 4*timeline.Second {
		t.Fatalf("after head trim +1s at 2x: %+v", cl)
	}
	// Tail trim -1s at 2x leaves Duration 3s (covers [2s, 8s) of source).
	p, err = p.TrimClip(cid, timeline.Tail, -timeline.Second)
	if err != nil {
		t.Fatal(err)
	}
	// TrimRange matches TrimClip to the exact microsecond on both edges.
	for _, edge := range []timeline.Edge{timeline.Head, timeline.Tail} {
		lo, hi, err := p.TrimRange(cid, edge)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range []timeline.Us{lo, hi} {
			if q, err := p.TrimClip(cid, edge, d); err != nil || q.Validate() != nil {
				t.Fatalf("edge %d delta %s failed: %v", edge, d, err)
			}
		}
		for _, d := range []timeline.Us{lo - 1, hi + 1} {
			if _, err := p.TrimClip(cid, edge, d); err == nil {
				t.Fatalf("edge %d out-of-range delta %s succeeded", edge, d)
			}
		}
	}

	// Split at t = 2s (1s into the 2x clip): right half keeps Speed=2 and In = 2s + 1s*2 = 4s.
	sp, rightID, err := p.SplitClip(cid, 2*timeline.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Validate(); err != nil {
		t.Fatal(err)
	}
	_, left, _ := sp.FindClip(cid)
	_, right, _ := sp.FindClip(rightID)
	if left.Speed != 2 || right.Speed != 2 || right.In != 4*timeline.Second || right.Duration != 2*timeline.Second {
		t.Fatalf("split 2x: left=%+v right=%+v", left, right)
	}

	// DetachAudio preserves Speed=2 on the detached audio clip.
	det, audID, err := sp.DetachAudio(rightID)
	if err != nil {
		t.Fatal(err)
	}
	if err := det.Validate(); err != nil {
		t.Fatal(err)
	}
	_, aud, _ := det.FindClip(audID)
	if aud.Speed != 2 || aud.In != right.In || aud.Duration != right.Duration || aud.Start != right.Start {
		t.Fatalf("detached audio at 2x: %+v", aud)
	}
}

func TestFreezeFrameAt(t *testing.T) {
	p := timeline.New("Freeze")
	p, vid, _ := p.AddAsset(timeline.Asset{Name: "clip.mp4", Kind: timeline.AssetVideo, Duration: 6 * timeline.Second, Width: 1280, Height: 720})
	p, img, _ := p.AddAsset(timeline.Asset{Name: "pic.png", Kind: timeline.AssetImage, Width: 640, Height: 360})
	p, aud, _ := p.AddAsset(timeline.Asset{Name: "vox.wav", Kind: timeline.AssetAudio, Duration: 4 * timeline.Second})
	p, c1, _ := p.AddClip("video-1", vid, 0)
	p, c2, _ := p.AddClip("video-1", img, 6*timeline.Second)
	p, cAud, _ := p.AddClip("audio-1", aud, 0)
	p, _ = p.SetTransform(c1, timeline.Transform{Scale: timeline.ScaleFill, Rotation: 90, FlipH: true})
	p, _ = p.SetClipSpeed(c1, 2) // 3s on timeline, covers 6s of source
	// Put c2 directly after c1 at 3s.
	p, _ = p.MoveClip(c2, 3*timeline.Second)

	ed := timeline.NewEditor(p)
	before := ed.Project().Clone()

	// Freeze strictly inside c1 at t = 1s (which samples source time 2s at 2x!).
	var freezeID string
	if err := ed.Apply(func(cur timeline.Project) (timeline.Project, error) {
		q, id, err := cur.FreezeFrameAt(c1, timeline.Second, 0)
		freezeID = id
		return q, err
	}); err != nil {
		t.Fatal(err)
	}
	after := ed.Project()
	if err := after.Validate(); err != nil {
		t.Fatal(err)
	}
	vclips := after.Tracks[1].Clips
	if len(vclips) != 4 {
		t.Fatalf("expected 4 clips on video-1 (left, freeze, right, c2), got %d: %+v", len(vclips), vclips)
	}
	left, frz, right, next := vclips[0], vclips[1], vclips[2], vclips[3]
	if left.Start != 0 || left.Duration != timeline.Second || left.Speed != 2 {
		t.Fatalf("left: %+v", left)
	}
	if frz.ID != freezeID || !frz.Freeze || frz.Speed != 0 || frz.Muted || frz.Start != timeline.Second || frz.Duration != 2*timeline.Second || frz.In != 2*timeline.Second || frz.Transform != left.Transform {
		t.Fatalf("freeze: %+v", frz)
	}
	if right.Start != 3*timeline.Second || right.Duration != 2*timeline.Second || right.In != 2*timeline.Second || right.Speed != 2 {
		t.Fatalf("right: %+v", right)
	}
	if next.ID != c2 || next.Start != 5*timeline.Second {
		t.Fatalf("rippled next clip: %+v", next)
	}

	// Composer samples exact frozen frame across the entire 2s freeze clip with zero audio.
	comp := timeline.NewComposer(after)
	for _, ts := range []timeline.Us{timeline.Second, 1500 * timeline.Millisecond, 2999 * timeline.Millisecond} {
		f := comp.Frame(ts)
		if len(f.Videos) != 1 || f.Videos[0].ClipID != freezeID || !f.Videos[0].Freeze || f.Videos[0].SourceTime != 2*timeline.Second {
			t.Fatalf("at %s: videos=%+v", ts, f.Videos)
		}
		for _, a := range f.Audio {
			if a.ClipID == freezeID {
				t.Fatalf("freeze clip emitted audio at %s: %+v", ts, a)
			}
		}
	}
	// Sped right half maps timeline offset dt -> In + dt*2.
	fRight := comp.Frame(4 * timeline.Second) // 1s into right half -> In(2s) + 2s = 4s
	if len(fRight.Videos) != 1 || fRight.Videos[0].SourceTime != 4*timeline.Second || fRight.Videos[0].Speed != 2 {
		t.Fatalf("right half compose at 4s: %+v", fRight.Videos)
	}

	// Freeze clip can be trimmed freely without changing In, and split keeping Freeze & In.
	trimmed, err := after.TrimClip(freezeID, timeline.Tail, -timeline.Second)
	if err != nil {
		t.Fatal(err)
	}
	trimmed, err = trimmed.TrimClip(freezeID, timeline.Head, 500*timeline.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if _, tf, _ := trimmed.FindClip(freezeID); tf.In != 2*timeline.Second || tf.Start != 1500*timeline.Millisecond || tf.Duration != 500*timeline.Millisecond {
		t.Fatalf("trimmed freeze: %+v", tf)
	}
	spFrz, frzRightID, err := after.SplitClip(freezeID, 2*timeline.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, fr, _ := spFrz.FindClip(frzRightID); !fr.Freeze || fr.In != 2*timeline.Second {
		t.Fatalf("split freeze right half: %+v", fr)
	}

	// Freeze clip refuses DetachAudio, SetClipMute, SetClipSpeed, and nested FreezeFrameAt.
	if _, _, err := after.DetachAudio(freezeID); !errors.Is(err, timeline.ErrInvalidValue) {
		t.Errorf("detach audio on freeze: %v", err)
	}
	if _, err := after.SetClipMute(freezeID, true); !errors.Is(err, timeline.ErrInvalidValue) {
		t.Errorf("mute freeze: %v", err)
	}
	if _, err := after.SetClipSpeed(freezeID, 2); !errors.Is(err, timeline.ErrInvalidValue) {
		t.Errorf("speed freeze: %v", err)
	}
	if _, _, err := after.FreezeFrameAt(freezeID, 2*timeline.Second, 0); !errors.Is(err, timeline.ErrInvalidValue) {
		t.Errorf("freeze a freeze clip: %v", err)
	}
	if _, _, err := after.FreezeFrameAt(c2, 5*timeline.Second, 0); !errors.Is(err, timeline.ErrWrongTrack) {
		t.Errorf("freeze an image: %v", err)
	}
	if _, _, err := after.FreezeFrameAt(cAud, timeline.Second, 0); !errors.Is(err, timeline.ErrWrongTrack) {
		t.Errorf("freeze an audio clip: %v", err)
	}

	// Single atomic Undo reverses the entire split + insert + ripple cleanly.
	if !ed.Undo() {
		t.Fatal("undo failed")
	}
	if !reflect.DeepEqual(ed.Project(), before) {
		t.Fatalf("after undo:\n%+v\nwant:\n%+v", ed.Project(), before)
	}
	if !ed.Redo() || !reflect.DeepEqual(ed.Project(), after) {
		t.Fatal("redo did not restore freeze frame")
	}

	// Edge cases: freezing right at start (0) inserts before; freezing right at end inserts after.
	atStart, fidStart, err := before.FreezeFrameAt(c1, 0, timeline.Second)
	if err != nil || atStart.Validate() != nil {
		t.Fatalf("freeze at start: %v", err)
	}
	if cs := atStart.Tracks[1].Clips; len(cs) != 3 || cs[0].ID != fidStart || !cs[0].Freeze || cs[0].Start != 0 || cs[0].In != 0 || cs[1].Start != timeline.Second || cs[2].Start != 4*timeline.Second {
		t.Fatalf("freeze at start layout: %+v", cs)
	}
	atEnd, fidEnd, err := before.FreezeFrameAt(c1, 3*timeline.Second, timeline.Second)
	if err != nil || atEnd.Validate() != nil {
		t.Fatalf("freeze at end: %v", err)
	}
	if cs := atEnd.Tracks[1].Clips; len(cs) != 3 || cs[1].ID != fidEnd || !cs[1].Freeze || cs[1].Start != 3*timeline.Second || cs[1].In != 6*timeline.Second-1 || cs[2].Start != 4*timeline.Second {
		t.Fatalf("freeze at end layout: %+v", cs)
	}
}
