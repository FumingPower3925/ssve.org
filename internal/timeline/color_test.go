package timeline

import (
	"errors"
	"testing"
)

func TestColorHelpers(t *testing.T) {
	var zero Color
	if !zero.IsZero() || !zero.Valid() {
		t.Fatalf("zero color: %+v", zero)
	}
	for _, good := range []Color{
		{Brightness: -100}, {Brightness: 100},
		{Contrast: -50, Saturation: 50},
		{Brightness: -100, Contrast: 100, Saturation: -100},
	} {
		if good.IsZero() || !good.Valid() || good.Clamped() != good {
			t.Errorf("valid color %+v failed helpers", good)
		}
	}
	for _, bad := range []Color{
		{Brightness: -101}, {Brightness: 101},
		{Contrast: -200}, {Contrast: 105},
		{Saturation: -101}, {Saturation: 999},
	} {
		if bad.Valid() {
			t.Errorf("invalid color %+v passed Valid", bad)
		}
		clamped := bad.Clamped()
		if !clamped.Valid() {
			t.Errorf("clamped %+v is still invalid", clamped)
		}
	}
}

func TestSetClipColorAndCompose(t *testing.T) {
	p := New("c")
	p, vid, _ := p.AddAsset(Asset{Name: "v.mp4", Kind: AssetVideo, Duration: 10 * Second, Width: 1280, Height: 720})
	p, img, _ := p.AddAsset(Asset{Name: "i.png", Kind: AssetImage, Width: 800, Height: 600})
	p, aud, _ := p.AddAsset(Asset{Name: "a.wav", Kind: AssetAudio, Duration: 5 * Second})
	p, vc, _ := p.AddClip("video-1", vid, 0)
	p, v2, _ := p.AddTrack(TrackVideo)
	p, ic, _ := p.AddClip(v2, img, 0)
	p, ac, _ := p.AddClip("audio-1", aud, 0)
	p, tc, _ := p.AddText("text-1", 0, 2*Second, Overlay{Text: "hi"})

	wantV := Color{Brightness: 25, Contrast: -15, Saturation: -100}
	wantI := Color{Brightness: -20, Contrast: 40, Saturation: 60}
	var err error
	if p, err = p.SetClipColor(vc, wantV); err != nil {
		t.Fatal(err)
	}
	if p, err = p.SetClipColor(ic, wantI); err != nil {
		t.Fatal(err)
	}

	// Split, Duplicate and FreezeFrame preserve Color.
	q, right, err := p.SplitClip(vc, 4*Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(right); cl.Color != wantV {
		t.Fatalf("split lost color: %+v", cl.Color)
	}
	q, twin, err := p.DuplicateClip(ic)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(twin); cl.Color != wantI {
		t.Fatalf("duplicate lost color: %+v", cl.Color)
	}
	q, frozen, err := p.FreezeFrameAt(vc, 3*Second, 2*Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(frozen); cl.Color != wantV {
		t.Fatalf("freeze frame lost color: %+v", cl.Color)
	}

	// DetachAudio does not copy Color onto the detached audio clip.
	q, soundID, err := p.DetachAudio(vc)
	if err != nil {
		t.Fatal(err)
	}
	if _, scl, _ := q.FindClip(soundID); !scl.Color.IsZero() {
		t.Fatalf("detached audio got color: %+v", scl.Color)
	}
	if err := q.Validate(); err != nil {
		t.Fatalf("detached project invalid: %v", err)
	}

	// Refusals: missing clip, non-video tracks, out-of-range values.
	if _, err := p.SetClipColor("nope", wantV); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	for _, id := range []string{ac, tc} {
		if _, err := p.SetClipColor(id, wantV); !errors.Is(err, ErrWrongTrack) {
			t.Fatalf("non-video %s: %v", id, err)
		}
	}
	for _, bad := range []Color{{Brightness: 101}, {Contrast: -101}, {Saturation: 200}} {
		if _, err := p.SetClipColor(vc, bad); !errors.Is(err, ErrInvalidValue) {
			t.Fatalf("invalid %+v: %v", bad, err)
		}
	}

	// Composer emits Color on each video layer.
	f := p.Compose(Second)
	if len(f.Videos) != 2 || f.Videos[0].Color != wantV || f.Videos[1].Color != wantI {
		t.Fatalf("composed video layers: %+v", f.Videos)
	}

	// Validate rejects non-zero color on audio or text tracks, and out-of-range on video.
	badAudio := p.Clone()
	badAudio.Tracks[3].Clips[0].Color = Color{Saturation: -50}
	if err := badAudio.Validate(); !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("audio color passed Validate: %v", err)
	}
	badText := p.Clone()
	badText.Tracks[0].Clips[0].Color = Color{Brightness: 10}
	if err := badText.Validate(); !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("text color passed Validate: %v", err)
	}
	badRange := p.Clone()
	badRange.Tracks[2].Clips[0].Color = Color{Contrast: 150}
	if err := badRange.Validate(); !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("out-of-range color passed Validate: %v", err)
	}
}
