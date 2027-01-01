package export

import (
	"math"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// TestTransitionAudioPlanAndCompose holds the export to what the preview
// plays: the film is composed from the same frames, and the sound of a
// cross-dissolve is planned as the two ramps that the composer gains.
func TestTransitionAudioPlanAndCompose(t *testing.T) {
	p := timeline.New("Transitions")
	p, vid, err := p.AddAsset(timeline.Asset{Name: "v.mp4", Kind: timeline.AssetVideo, Duration: 20 * sec, Width: 640, Height: 360})
	if err != nil {
		t.Fatal(err)
	}
	p, first, err := p.AddClip("video-1", vid, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, second, err := p.SplitClip(first, 10*sec)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.SetClipTransition(second, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec})
	if err != nil {
		t.Fatal(err)
	}
	s := begin(t, p)
	plan := s.AudioPlan()
	if len(plan) != 2 {
		t.Fatalf("plan %+v", plan)
	}
	// The first stretch runs on half a window, and comes down over the whole of it.
	if a := plan[0]; a.Start != 0 || a.In != 0 || a.Duration != 10*sec+sec/2 || a.FadeIn != 0 || a.FadeOut != sec {
		t.Errorf("outgoing %+v", a)
	}
	// The second leads in half a window with the source before it, and comes up over the whole of it.
	if a := plan[1]; a.Start != 10*sec-sec/2 || a.In != 10*sec-sec/2 || a.Duration != 10*sec+sec/2 || a.FadeIn != sec || a.FadeOut != 0 {
		t.Errorf("incoming %+v", a)
	}
	// The plan and the composer agree at the middle of the window: each gain is
	// the level of the stretch at that time.
	f := s.Compose(10 * sec)
	if len(f.Audio) != 2 || len(f.Videos) != 2 {
		t.Fatalf("frame at the cut: %+v", f)
	}
	for i, a := range plan {
		at := 10 * sec
		u := float64(at-a.Start) / float64(sec)
		var want float64
		if i == 0 {
			want = timeline.Ease(float64(a.Start+a.Duration-at) / float64(a.FadeOut))
		} else {
			want = timeline.Ease(u / (float64(a.FadeIn) / float64(sec)))
		}
		if math.Abs(f.Audio[i].Gain-want) > 1e-9 || math.Abs(want-0.5) > 1e-9 {
			t.Errorf("gain %d = %v, plan says %v", i, f.Audio[i].Gain, want)
		}
	}
	// A dip plans plain fades: nothing runs on.
	p, err = p.SetClipTransition(second, timeline.Transition{Kind: timeline.TransitionDip, Duration: sec})
	if err != nil {
		t.Fatal(err)
	}
	plan = begin(t, p).AudioPlan()
	if plan[0].Duration != 10*sec || plan[0].FadeOut != sec/2 || plan[1].Start != 10*sec || plan[1].FadeIn != sec/2 {
		t.Errorf("dip plan %+v", plan)
	}
	// The length of the film is the clips' and not more.
	if s := begin(t, p); s.Duration() != 20*sec || s.Frames() != 600 {
		t.Errorf("the film is %s, %d frames", s.Duration(), s.Frames())
	}
}
