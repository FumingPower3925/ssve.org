package timeline

import (
	"errors"
	"math"
	"testing"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestTransformHelpers(t *testing.T) {
	var id Transform
	if !id.IsZero() || !id.Valid() || id.Swapped() {
		t.Fatalf("zero transform: %+v", id)
	}
	if explicit := (Transform{Scale: "fit"}); !explicit.Valid() || !explicit.Normalized().IsZero() {
		t.Fatalf("explicit fit: %+v", explicit)
	}
	tr := id
	for _, want := range []int{90, 180, 270, 0} {
		tr = tr.RotateCW()
		if tr.Rotation != want || tr.Swapped() != (want == 90 || want == 270) {
			t.Fatalf("RotateCW -> %+v, want %d", tr, want)
		}
	}
	for _, want := range []int{270, 180, 90, 0} {
		tr = tr.RotateCCW()
		if tr.Rotation != want {
			t.Fatalf("RotateCCW -> %+v, want %d", tr, want)
		}
	}
	for _, bad := range []Transform{
		{Scale: "stretch"},
		{Scale: "cover"},
		{Rotation: 45},
		{Rotation: -90},
		{Rotation: 360},
	} {
		if bad.Valid() {
			t.Errorf("invalid transform passed Valid: %+v", bad)
		}
	}
}

func TestPlaceFitAndFill(t *testing.T) {
	// Landscape 16:9 (1920x1080) in Vertical 9:16 (1080x1920).
	fit := Place(1920, 1080, 1080, 1920, Transform{Scale: ScaleFit})
	if !approx(fit.Scale, 1080.0/1920.0) || !approx(fit.X, 0) || !approx(fit.Y, 656.25) || !approx(fit.W, 1080) || !approx(fit.H, 607.5) {
		t.Fatalf("16:9 Fit in 9:16: %+v", fit)
	}
	if !approx(fit.SrcX, 0) || !approx(fit.SrcY, 0) || !approx(fit.SrcW, 1920) || !approx(fit.SrcH, 1080) {
		t.Fatalf("16:9 Fit source rect: %+v", fit)
	}

	fill := Place(1920, 1080, 1080, 1920, Transform{Scale: ScaleFill})
	if !approx(fill.Scale, 1920.0/1080.0) || !approx(fill.Y, 0) || !approx(fill.H, 1920) || !approx(fill.W, 3413.3333333333) {
		t.Fatalf("16:9 Fill in 9:16: %+v", fill)
	}
	if !approx(fill.SrcW, 607.5) || !approx(fill.SrcH, 1080) || !approx(fill.SrcX, 656.25) || !approx(fill.SrcY, 0) {
		t.Fatalf("16:9 Fill source crop: %+v", fill)
	}
	if cx, cy := fill.Apply(960, 540); !approx(cx, 540) || !approx(cy, 960) {
		t.Fatalf("center mapped to (%v, %v)", cx, cy)
	}

	// Landscape 16:9 (1920x1080) in Portrait 4:5 (1080x1350).
	pFit := Place(1920, 1080, 1080, 1350, Transform{Scale: ScaleFit})
	if !approx(pFit.W, 1080) || !approx(pFit.H, 607.5) || !approx(pFit.Y, (1350-607.5)/2) {
		t.Fatalf("16:9 Fit in 4:5: %+v", pFit)
	}
	pFill := Place(1920, 1080, 1080, 1350, Transform{Scale: ScaleFill})
	if !approx(pFill.H, 1350) || !approx(pFill.W, 2400) || !approx(pFill.SrcW, 864) || !approx(pFill.SrcH, 1080) {
		t.Fatalf("16:9 Fill in 4:5: %+v", pFill)
	}

	// Landscape 16:9 rotated 90° CW in Vertical 9:16: effective size is 1080x1920,
	// so both Fit and Fill match the canvas 1:1 without bars or crop.
	for _, mode := range []ScaleMode{ScaleFit, ScaleFill} {
		r := Place(1920, 1080, 1080, 1920, Transform{Scale: mode, Rotation: 90})
		if !approx(r.Scale, 1) || !approx(r.EffectiveW, 1080) || !approx(r.EffectiveH, 1920) ||
			!approx(r.X, 0) || !approx(r.Y, 0) || !approx(r.W, 1080) || !approx(r.H, 1920) ||
			!approx(r.SrcW, 1920) || !approx(r.SrcH, 1080) {
			t.Fatalf("16:9 rotated 90° (%q) in 9:16: %+v", mode, r)
		}
	}

	// Landscape 16:9 rotated 90° CW in 16:9: pillarboxed in Fit, vertically cropped in Fill.
	rFit := Place(1920, 1080, 1920, 1080, Transform{Scale: ScaleFit, Rotation: 90})
	if !approx(rFit.W, 607.5) || !approx(rFit.H, 1080) || !approx(rFit.X, 656.25) || !approx(rFit.Y, 0) {
		t.Fatalf("16:9 rotated 90° Fit in 16:9: %+v", rFit)
	}
	rFill := Place(1920, 1080, 1920, 1080, Transform{Scale: ScaleFill, Rotation: 90})
	if !approx(rFill.W, 1920) || !approx(rFill.H, 3413.3333333333) || !approx(rFill.SrcW, 607.5) || !approx(rFill.SrcH, 1080) {
		t.Fatalf("16:9 rotated 90° Fill in 16:9: %+v", rFill)
	}
}

func TestPlaceRotationAndFlipCorners(t *testing.T) {
	// Square 100x100 into 100x100 so corners map cleanly to (0,0), (100,0), (0,100), (100,100).
	type pt struct{ x, y float64 }
	tl, tr, bl, br := pt{0, 0}, pt{100, 0}, pt{0, 100}, pt{100, 100}
	cases := []struct {
		name           string
		tr             Transform
		wantTL, wantTR pt
		wantBL, wantBR pt
	}{
		{"identity", Transform{}, tl, tr, bl, br},
		{"rot 90 CW", Transform{Rotation: 90}, tr, br, tl, bl},
		{"rot 180", Transform{Rotation: 180}, br, bl, tr, tl},
		{"rot 270 CW", Transform{Rotation: 270}, bl, tl, br, tr},
		{"flip H", Transform{FlipH: true}, tr, tl, br, bl},
		{"flip V", Transform{FlipV: true}, bl, br, tl, tr},
		{"flip H+V = 180", Transform{FlipH: true, FlipV: true}, br, bl, tr, tl},
		{"rot 90 + flip H", Transform{Rotation: 90, FlipH: true}, tl, bl, tr, br},
		{"rot 90 + flip V", Transform{Rotation: 90, FlipV: true}, br, tr, bl, tl},
		{"rot 90 + flip H+V = 270", Transform{Rotation: 90, FlipH: true, FlipV: true}, bl, tl, br, tr},
	}
	for _, tc := range cases {
		pl := Place(100, 100, 100, 100, tc.tr)
		check := func(label string, src, want pt) {
			t.Helper()
			gx, gy := pl.Apply(src.x, src.y)
			if !approx(gx, want.x) || !approx(gy, want.y) {
				t.Errorf("%s %s: (%v,%v) -> (%v,%v), want (%v,%v)", tc.name, label, src.x, src.y, gx, gy, want.x, want.y)
			}
		}
		check("TL", tl, tc.wantTL)
		check("TR", tr, tc.wantTR)
		check("BL", bl, tc.wantBL)
		check("BR", br, tc.wantBR)
		check("center", pt{50, 50}, pt{50, 50})
	}

	// Non-square: FlipH + FlipV + 90° equals 270° matrix exactly.
	a := Place(853, 481, 1080, 1350, Transform{Scale: ScaleFill, Rotation: 90, FlipH: true, FlipV: true})
	b := Place(853, 481, 1080, 1350, Transform{Scale: ScaleFill, Rotation: 270})
	for i := range a.Matrix {
		if !approx(a.Matrix[i], b.Matrix[i]) {
			t.Fatalf("matrix[%d]: %v vs %v", i, a.Matrix, b.Matrix)
		}
	}
}

func TestPlaceEdgeCases(t *testing.T) {
	nan := math.NaN()
	inf := math.Inf(1)
	for _, args := range [][4]float64{
		{0, 100, 100, 100}, {100, 0, 100, 100}, {100, 100, 0, 100}, {100, 100, 100, 0},
		{-10, 100, 100, 100}, {100, 100, -1, 100}, {nan, 100, 100, 100}, {100, inf, 100, 100},
	} {
		if pl := Place(args[0], args[1], args[2], args[3], Transform{Scale: ScaleFill, Rotation: 90}); pl != (Placement{}) {
			t.Errorf("Place(%v) = %+v, want zero", args, pl)
		}
	}
	// Odd source and destination dimensions preserve aspect ratio cleanly.
	pl := Place(853, 481, 1081, 1351, Transform{Scale: ScaleFill, Rotation: 270, FlipH: true})
	if !(pl.Scale > 0) || !approx(pl.W/pl.H, 481.0/853.0) || pl.W < 1081-1e-6 || pl.H < 1351-1e-6 {
		t.Fatalf("odd fill: %+v", pl)
	}
}

func TestSetTransformCommandAndCompose(t *testing.T) {
	p := New("t")
	p, vid, _ := p.AddAsset(Asset{Name: "v.mp4", Kind: AssetVideo, Duration: 10 * Second, Width: 1920, Height: 1080})
	p, img, _ := p.AddAsset(Asset{Name: "i.png", Kind: AssetImage, Width: 800, Height: 600})
	p, aud, _ := p.AddAsset(Asset{Name: "a.wav", Kind: AssetAudio, Duration: 5 * Second})
	p, vc, _ := p.AddClip("video-1", vid, 0)
	p, v2, _ := p.AddTrack(TrackVideo)
	p, ic, _ := p.AddClip(v2, img, 0)
	p, ac, _ := p.AddClip("audio-1", aud, 0)
	p, tc, _ := p.AddText("text-1", 0, 2*Second, Overlay{Text: "hi"})

	wantV := Transform{Scale: ScaleFill, Rotation: 90, FlipH: true}
	wantI := Transform{Scale: ScaleFit, Rotation: 180, FlipV: true}
	var err error
	if p, err = p.SetTransform(vc, wantV); err != nil {
		t.Fatal(err)
	}
	if p, err = p.SetTransform(ic, wantI); err != nil {
		t.Fatal(err)
	}
	// Explicit "fit" normalizes to zero ScaleFit.
	if q, err := p.SetTransform(ic, Transform{Scale: "fit", Rotation: 180, FlipV: true}); err != nil {
		t.Fatal(err)
	} else if _, cl, _ := q.FindClip(ic); cl.Transform != wantI {
		t.Fatalf("explicit fit not normalized: %+v", cl.Transform)
	}

	// Split and Duplicate preserve transforms.
	q, right, err := p.SplitClip(vc, 4*Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(right); cl.Transform != wantV {
		t.Fatalf("split lost transform: %+v", cl.Transform)
	}
	q, twin, err := p.DuplicateClip(ic)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(twin); cl.Transform != wantI {
		t.Fatalf("duplicate lost transform: %+v", cl.Transform)
	}

	// DetachAudio does not copy video transform onto the detached sound clip.
	q, soundID, err := p.DetachAudio(vc)
	if err != nil {
		t.Fatal(err)
	}
	if _, scl, _ := q.FindClip(soundID); !scl.Transform.IsZero() {
		t.Fatalf("detached audio got transform: %+v", scl.Transform)
	}
	if err := q.Validate(); err != nil {
		t.Fatalf("detached project invalid: %v", err)
	}

	// Refusals: missing clip, non-video tracks, invalid transform.
	if _, err := p.SetTransform("nope", wantV); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	for _, id := range []string{ac, tc} {
		if _, err := p.SetTransform(id, wantV); !errors.Is(err, ErrWrongTrack) {
			t.Fatalf("non-video %s: %v", id, err)
		}
	}
	for _, bad := range []Transform{{Scale: "bogus"}, {Rotation: 45}} {
		if _, err := p.SetTransform(vc, bad); !errors.Is(err, ErrInvalidValue) {
			t.Fatalf("invalid %+v: %v", bad, err)
		}
	}

	// Composer emits matching Transform, source dimensions and Place Matrix for both tracks.
	p, _ = p.SetFrame(1080, 1920)
	f := p.Compose(Second)
	if len(f.Videos) != 2 {
		t.Fatalf("expected 2 composited video layers, got %d", len(f.Videos))
	}
	wantMV := Place(1920, 1080, 1080, 1920, wantV).Matrix
	wantMI := Place(800, 600, 1080, 1920, wantI).Matrix
	if f.Videos[0].Transform != wantV || f.Videos[0].SrcWidth != 1920 || f.Videos[0].SrcHeight != 1080 || f.Videos[0].Matrix == nil || *f.Videos[0].Matrix != wantMV || f.Videos[0].Rect != nil {
		t.Fatalf("bottom layer: %+v", f.Videos[0])
	}
	if f.Videos[1].Transform != wantI || f.Videos[1].SrcWidth != 800 || f.Videos[1].SrcHeight != 600 || f.Videos[1].Matrix == nil || *f.Videos[1].Matrix != wantMI || f.Videos[1].Rect != nil {
		t.Fatalf("top layer: %+v", f.Videos[1])
	}
}

func TestPiPHelpersAndPlace(t *testing.T) {
	// Zero transform is full frame.
	var id Transform
	if id.IsPiP() || id.EffectiveSize() != 1 || id.PiPPreset() != PiPFull {
		t.Fatalf("identity PiP state: %+v", id)
	}
	// Size == 1 normalizes to full frame and zeroes PosX/PosY.
	if full := (Transform{Size: 1, PosX: 1, PosY: -1}).Normalized(); !full.IsZero() {
		t.Fatalf("size=1 did not normalize to zero: %+v", full)
	}
	// Invalid PiP sizes and positions fail Valid.
	for _, bad := range []Transform{
		{Size: -0.1}, {Size: 0.05}, {Size: 1.01}, {Size: math.NaN()}, {Size: math.Inf(1)},
		{Size: 0.3, PosX: -1.1}, {Size: 0.3, PosX: 1.1}, {Size: 0.3, PosY: -1.5}, {Size: 0.3, PosY: 2},
		{Size: 0.3, PosX: math.NaN()}, {Size: 0.3, PosY: math.Inf(-1)},
	} {
		if bad.Valid() {
			t.Errorf("invalid PiP transform passed Valid: %+v", bad)
		}
	}

	// Presets cycle corners, keep custom PiP size when switching corners, and Full resets.
	tr := id.WithPiPPreset(PiPBR)
	if !tr.IsPiP() || !approx(tr.Size, DefaultPiPSize) || tr.PosX != 1 || tr.PosY != 1 || tr.PiPPreset() != PiPBR {
		t.Fatalf("PiPBR: %+v", tr)
	}
	tr.Size = 0.45
	tr = tr.WithPiPPreset(PiPTL)
	if !approx(tr.Size, 0.45) || tr.PosX != -1 || tr.PosY != -1 || tr.PiPPreset() != PiPTL {
		t.Fatalf("PiPTL keeping custom size: %+v", tr)
	}
	tr = tr.WithPiPPreset(PiPTR)
	if tr.PiPPreset() != PiPTR || tr.PosX != 1 || tr.PosY != -1 {
		t.Fatalf("PiPTR: %+v", tr)
	}
	tr = tr.WithPiPPreset(PiPBL)
	if tr.PiPPreset() != PiPBL || tr.PosX != -1 || tr.PosY != 1 {
		t.Fatalf("PiPBL: %+v", tr)
	}
	centered := Transform{Size: 0.4}
	if centered.PiPPreset() != -1 {
		t.Fatalf("centered custom PiP preset = %v, want -1", centered.PiPPreset())
	}
	if back := tr.WithPiPPreset(PiPFull); !back.IsZero() || back.PiPPreset() != PiPFull {
		t.Fatalf("PiPFull: %+v", back)
	}

	// Exact geometry for 16:9 source in 1280x720 canvas at 30% PiP in all 4 corners (5% margin).
	// Expected box size: 384x216; marginX=64, marginY=36.
	corners := []struct {
		preset       PiPPreset
		wantX, wantY float64
	}{
		{PiPTL, 64, 36},
		{PiPTR, 1280 - 64 - 384, 36},
		{PiPBL, 64, 720 - 36 - 216},
		{PiPBR, 1280 - 64 - 384, 720 - 36 - 216},
	}
	for _, tc := range corners {
		pl := Place(640, 360, 1280, 720, (Transform{}).WithPiPPreset(tc.preset))
		if !approx(pl.Rect[0], tc.wantX) || !approx(pl.Rect[1], tc.wantY) || !approx(pl.Rect[2], 384) || !approx(pl.Rect[3], 216) {
			t.Errorf("preset %d rect = %v, want [%v %v 384 216]", tc.preset, pl.Rect, tc.wantX, tc.wantY)
		}
		if !approx(pl.X, tc.wantX) || !approx(pl.Y, tc.wantY) || !approx(pl.W, 384) || !approx(pl.H, 216) {
			t.Errorf("preset %d bounds = (%v,%v,%v,%v)", tc.preset, pl.X, pl.Y, pl.W, pl.H)
		}
		cx, cy := pl.Apply(320, 180)
		if !approx(cx, tc.wantX+192) || !approx(cy, tc.wantY+108) {
			t.Errorf("preset %d center = (%v,%v), want (%v,%v)", tc.preset, cx, cy, tc.wantX+192, tc.wantY+108)
		}
	}

	// PiP combined with Fill, Rotation 90° and FlipH: clip Rect stays inside frame, image covers Rect.
	pipRot := Transform{Scale: ScaleFill, Rotation: 90, FlipH: true, Size: 0.30, PosX: 1, PosY: 1}
	pl := Place(1280, 720, 1280, 720, pipRot)
	if !approx(pl.Rect[0], 832) || !approx(pl.Rect[1], 468) || !approx(pl.Rect[2], 384) || !approx(pl.Rect[3], 216) {
		t.Fatalf("PiP Fill+Rot90 rect = %v", pl.Rect)
	}
	if pl.W < pl.Rect[2]-1e-6 || pl.H < pl.Rect[3]-1e-6 {
		t.Fatalf("PiP Fill did not cover its clip rect: W=%v H=%v rect=%v", pl.W, pl.H, pl.Rect)
	}
	// Very large PiP (95%) clamps its margin so it never overflows the canvas.
	big := Place(1280, 720, 1280, 720, Transform{Size: 0.95, PosX: 1, PosY: 1})
	if big.Rect[0] < -1e-6 || big.Rect[1] < -1e-6 || big.Rect[0]+big.Rect[2] > 1280+1e-6 || big.Rect[1]+big.Rect[3] > 720+1e-6 {
		t.Fatalf("large PiP overflowed canvas: %v", big.Rect)
	}

	// Composer emits Rect on PiP layer and nil Rect on full-frame layer underneath.
	p := New("pip")
	p, a1, _ := p.AddAsset(Asset{Name: "bg.png", Kind: AssetImage, Width: 1280, Height: 720})
	p, a2, _ := p.AddAsset(Asset{Name: "fg.png", Kind: AssetImage, Width: 640, Height: 360})
	p, _, _ = p.AddClip("video-1", a1, 0)
	p, v2, _ := p.AddTrack(TrackVideo)
	p, fg, _ := p.AddClip(v2, a2, 0)
	p, err := p.SetTransform(fg, (Transform{}).WithPiPPreset(PiPBR))
	if err != nil {
		t.Fatal(err)
	}
	f := p.Compose(Second)
	if len(f.Videos) != 2 || f.Videos[0].Rect != nil || f.Videos[1].Rect == nil {
		t.Fatalf("composed PiP layers: %+v", f.Videos)
	}
	if !approx(f.Videos[1].Rect[0], 832) || !approx(f.Videos[1].Rect[1], 468) || !approx(f.Videos[1].Rect[2], 384) || !approx(f.Videos[1].Rect[3], 216) {
		t.Fatalf("composed PiP rect = %v", *f.Videos[1].Rect)
	}
}
