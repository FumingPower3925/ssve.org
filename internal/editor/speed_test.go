package editor

import (
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

func TestControllerSpeedAndFreeze(t *testing.T) {
	c, h, _ := loaded(t)
	v := clips(c, "video-1")
	vidID, imgID := v[0].ID, v[1].ID
	audID := clips(c, "audio-1")[0].ID

	if !c.Speedable(v[0]) || c.Speedable(v[1]) || !c.Speedable(clips(c, "audio-1")[0]) {
		t.Fatal("Speedable classification mismatch")
	}
	if !c.Freezable(v[0]) || c.Freezable(v[1]) || c.Freezable(clips(c, "audio-1")[0]) {
		t.Fatal("Freezable classification mismatch")
	}

	// Set video clip to 2x: 10s -> 5s.
	c.SetClipSpeed(vidID, 2)
	if c.Status() != "Clip speed set to 2×." {
		t.Fatalf("status=%q", c.Status())
	}
	if cl := clips(c, "video-1")[0]; cl.Speed != 2 || cl.Duration != 5*sec {
		t.Fatalf("after 2x: %+v", cl)
	}

	// Freeze frame at playhead = 2s (inside 5s 2x clip -> source 4s).
	c.Seek(2 * sec)
	c.FreezeFrame(vidID)
	if c.Status() != "Freeze frame inserted (2.0s)." {
		t.Fatalf("freeze status=%q", c.Status())
	}
	after := clips(c, "video-1")
	if len(after) != 4 {
		t.Fatalf("expected 4 clips on video-1 after freeze, got %d: %+v", len(after), after)
	}
	frz := after[1]
	if !frz.Freeze || frz.In != 4*sec || frz.Start != 2*sec || frz.Duration != 2*sec || c.Selected() != frz.ID {
		t.Fatalf("freeze clip=%+v selected=%q", frz, c.Selected())
	}
	if c.Sounds(frz) || c.Speedable(frz) || c.Freezable(frz) {
		t.Fatal("freeze clip should not sound, be speedable, or be freezable")
	}
	// Present emitted frozen video layer with zero audio from video-1.
	pic := h.last()
	if len(pic.Frame.Videos) != 1 || !pic.Frame.Videos[0].Freeze || pic.Frame.Videos[0].SourceTime != 4*sec {
		t.Fatalf("present freeze frame: %+v", pic.Frame)
	}

	// Undo restores the 2x clip cleanly in one step.
	c.Undo()
	if got := clips(c, "video-1"); len(got) != 2 || got[0].Duration != 5*sec || got[0].Speed != 2 {
		t.Fatalf("after undo freeze: %+v", got)
	}

	// Non-video clips refuse FreezeFrame cleanly.
	c.FreezeFrame(imgID)
	if c.Status() != "Only a video clip can be frozen." {
		t.Fatalf("freeze image status=%q", c.Status())
	}
	c.FreezeFrame(audID)
	if c.Status() != "Only a video clip can be frozen." {
		t.Fatalf("freeze audio status=%q", c.Status())
	}

	// FormatSpeed covers all presets.
	wantLabels := []string{"0.25×", "0.5×", "1×", "1.5×", "2×", "4×"}
	for i, sp := range timeline.SpeedPresets() {
		if got := FormatSpeed(sp); got != wantLabels[i] {
			t.Errorf("FormatSpeed(%v) = %q, want %q", sp, got, wantLabels[i])
		}
	}
}
