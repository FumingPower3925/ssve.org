package export

import (
	"math"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

func TestAudioPlanAndComposeSpeedFreeze(t *testing.T) {
	p := timeline.New("SpeedFreeze")
	p, vid, err := p.AddAsset(timeline.Asset{Name: "v.mp4", Kind: timeline.AssetVideo, Duration: 6 * sec, Width: 640, Height: 360})
	if err != nil {
		t.Fatal(err)
	}
	p, aud, err := p.AddAsset(timeline.Asset{Name: "a.wav", Kind: timeline.AssetAudio, Duration: 4 * sec})
	if err != nil {
		t.Fatal(err)
	}
	p, vc, err := p.AddClip("video-1", vid, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, ac, err := p.AddClip("audio-1", aud, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.SetClipSpeed(vc, 2) // 3s
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.SetClipSpeed(ac, 0.5) // 8s
	if err != nil {
		t.Fatal(err)
	}
	p, freezeID, err := p.FreezeFrameAt(vc, sec, 2*sec)
	if err != nil {
		t.Fatal(err)
	}

	s := begin(t, p)
	plan := s.AudioPlan()
	// Expect left half of video (2x), right half of video (2x), and audio clip (0.5x) — NO freeze clip!
	if len(plan) != 3 {
		t.Fatalf("AudioPlan len=%d, want 3: %+v", len(plan), plan)
	}
	if plan[0].Speed != 2 || plan[0].Duration != sec || plan[0].Start != 0 {
		t.Fatalf("plan[0]=%+v", plan[0])
	}
	if plan[1].Speed != 2 || plan[1].Start != 3*sec || plan[1].In != 2*sec {
		t.Fatalf("plan[1]=%+v", plan[1])
	}
	if plan[2].Speed != 0.5 || plan[2].Duration != 8*sec {
		t.Fatalf("plan[2]=%+v", plan[2])
	}

	// Compose across frozen clip holds exact In (2s) with zero audio from video-1.
	fFrz := s.Compose(2 * sec)
	if len(fFrz.Videos) != 1 || fFrz.Videos[0].ClipID != freezeID || !fFrz.Videos[0].Freeze || fFrz.Videos[0].SourceTime != 2*sec {
		t.Fatalf("compose freeze: %+v", fFrz.Videos)
	}
	if len(fFrz.Audio) != 1 || fFrz.Audio[0].AssetID != aud || fFrz.Audio[0].Speed != 0.5 {
		t.Fatalf("compose freeze audio: %+v", fFrz.Audio)
	}

	// Compose inside right half at 4s (1s after start 3s) -> SourceTime = 2s + 1s*2 = 4s.
	fRight := s.Compose(4 * sec)
	if len(fRight.Videos) != 1 || fRight.Videos[0].SourceTime != 4*sec || fRight.Videos[0].Speed != 2 {
		t.Fatalf("compose right half: %+v", fRight.Videos)
	}
}

func TestResampleAudio(t *testing.T) {
	if got := ResampleAudio(nil, 2); len(got) != 0 {
		t.Fatalf("empty resample: %v", got)
	}

	// Linear ramp 0..99: 2x halves length and samples 0, 2, 4, ...; 0.5x doubles length with exact midpoints.
	ramp := make([]float32, 100)
	for i := range ramp {
		ramp[i] = float32(i)
	}
	same := ResampleAudio(ramp, 1)
	if len(same) != 100 || same[50] != 50 {
		t.Fatalf("1x resample: len=%d mid=%v", len(same), same[50])
	}
	fast := ResampleAudio(ramp, 2)
	if len(fast) != 50 {
		t.Fatalf("2x len=%d, want 50", len(fast))
	}
	for i, v := range fast {
		if math.Abs(float64(v-float32(2*i))) > 1e-5 {
			t.Fatalf("2x[%d] = %v, want %v", i, v, 2*i)
		}
	}
	slow := ResampleAudio(ramp, 0.5)
	if len(slow) != 200 {
		t.Fatalf("0.5x len=%d, want 200", len(slow))
	}
	if math.Abs(float64(slow[1]-0.5)) > 1e-5 || math.Abs(float64(slow[2]-1.0)) > 1e-5 || math.Abs(float64(slow[197]-98.5)) > 1e-5 {
		t.Fatalf("0.5x interpolation: [1]=%v [2]=%v [197]=%v", slow[1], slow[2], slow[197])
	}
	quad := ResampleAudio(ramp, 4)
	if len(quad) != 25 || math.Abs(float64(quad[5]-20)) > 1e-5 {
		t.Fatalf("4x resample: len=%d [5]=%v", len(quad), quad[5])
	}
	quarter := ResampleAudio(ramp, 0.25)
	if len(quarter) != 400 || math.Abs(float64(quarter[1]-0.25)) > 1e-5 {
		t.Fatalf("0.25x resample: len=%d [1]=%v", len(quarter), quarter[1])
	}
}
