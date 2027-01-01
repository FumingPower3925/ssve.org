package timeline

// ScaleMode says how a picture or video fills the film's frame when their
// shapes differ. The zero value is ScaleFit, so older project files need no
// field for it.
type ScaleMode string

// The scale modes.
const (
	// ScaleFit shows the whole picture, with black bars if its shape differs
	// from the film's frame. Both "" and "fit" mean ScaleFit; the zero value
	// is omitted in JSON.
	ScaleFit ScaleMode = ""
	// ScaleFill enlarges the picture to cover the whole frame without
	// stretching it, cropping what extends past the edges.
	ScaleFill ScaleMode = "fill"
)

// Valid reports whether m is a scale mode the editor knows.
func (m ScaleMode) Valid() bool {
	return m == ScaleFit || m == ScaleFill || m == "fit"
}

// Normalize collapses an explicit "fit" to the zero value ScaleFit so that
// saved projects omit the default.
func (m ScaleMode) Normalize() ScaleMode {
	if m == "fit" {
		return ScaleFit
	}
	return m
}

// PiP bounds and defaults: Size is a fraction of the film's frame
// (MinPiPSize..MaxPiPSize), where 0 or 1 means full frame (100%). PosX and
// PosY position a PiP inset from -1 (left/top safe margin) to +1
// (right/bottom safe margin), with 0 centered.
const (
	MinPiPSize     = 0.15
	MaxPiPSize     = 1.0
	DefaultPiPSize = 0.30
	PiPMargin      = 0.05
)

// PiPPreset names a quick Picture-in-Picture placement offered by the editor.
type PiPPreset int

// The Picture-in-Picture presets.
const (
	PiPFull PiPPreset = iota // full frame (100%, centered)
	PiPTL                    // top-left corner inset
	PiPTR                    // top-right corner inset
	PiPBL                    // bottom-left corner inset
	PiPBR                    // bottom-right corner inset
)

// Transform is how a video or image clip is framed inside the film: whether
// it fits whole or fills the frame, how many quarter turns clockwise it is
// rotated (0, 90, 180 or 270), whether it is mirrored across either axis,
// and its optional Picture-in-Picture size and placement. Its zero value
// leaves the picture unchanged (Fit, 0°, unflipped, full frame).
type Transform struct {
	Scale    ScaleMode `json:"scale,omitempty"`
	Rotation int       `json:"rotation,omitzero"`
	FlipH    bool      `json:"flipH,omitzero"`
	FlipV    bool      `json:"flipV,omitzero"`
	Size     float64   `json:"size,omitzero"`
	PosX     float64   `json:"posX,omitzero"`
	PosY     float64   `json:"posY,omitzero"`
}

// IsZero reports whether t is the identity transform (Fit, 0°, unflipped,
// full frame).
func (t Transform) IsZero() bool {
	return t.Scale == ScaleFit && t.Rotation == 0 && !t.FlipH && !t.FlipV &&
		t.Size == 0 && t.PosX == 0 && t.PosY == 0
}

// IsPiP reports whether t scales the clip below full frame as a
// Picture-in-Picture inset.
func (t Transform) IsPiP() bool {
	return finite(t.Size) && t.Size >= MinPiPSize && t.Size < MaxPiPSize
}

// EffectiveSize returns the clip's PiP scale factor (MinPiPSize..1.0),
// defaulting to 1.0 (full frame) when unset.
func (t Transform) EffectiveSize() float64 {
	if t.IsPiP() {
		return t.Size
	}
	return MaxPiPSize
}

// Valid reports whether t has a known scale mode, a quarter-turn rotation
// (0, 90, 180 or 270), and valid PiP size and position.
func (t Transform) Valid() bool {
	return t.Scale.Valid() &&
		(t.Rotation == 0 || t.Rotation == 90 || t.Rotation == 180 || t.Rotation == 270) &&
		finite(t.Size) && (t.Size == 0 || (t.Size >= MinPiPSize && t.Size <= MaxPiPSize)) &&
		finite(t.PosX) && t.PosX >= -1 && t.PosX <= 1 &&
		finite(t.PosY) && t.PosY >= -1 && t.PosY <= 1
}

// Normalized returns t with an explicit "fit" and full-frame PiP defaults
// collapsed to zero values so saved projects omit them.
func (t Transform) Normalized() Transform {
	t.Scale = t.Scale.Normalize()
	if t.Size == MaxPiPSize {
		t.Size = 0
	}
	if t.Size == 0 {
		t.PosX, t.PosY = 0, 0
	}
	return t
}

// WithPiPPreset applies a Picture-in-Picture preset to t. Corner presets
// shrink a full-frame clip to DefaultPiPSize and keep an existing custom PiP
// size when moving between corners; PiPFull returns to full frame.
func (t Transform) WithPiPPreset(p PiPPreset) Transform {
	switch p {
	case PiPFull:
		t.Size, t.PosX, t.PosY = 0, 0, 0
	case PiPTL:
		if !t.IsPiP() {
			t.Size = DefaultPiPSize
		}
		t.PosX, t.PosY = -1, -1
	case PiPTR:
		if !t.IsPiP() {
			t.Size = DefaultPiPSize
		}
		t.PosX, t.PosY = 1, -1
	case PiPBL:
		if !t.IsPiP() {
			t.Size = DefaultPiPSize
		}
		t.PosX, t.PosY = -1, 1
	case PiPBR:
		if !t.IsPiP() {
			t.Size = DefaultPiPSize
		}
		t.PosX, t.PosY = 1, 1
	}
	return t.Normalized()
}

// PiPPreset reports which preset matches t, or -1 for a custom PiP placement.
func (t Transform) PiPPreset() PiPPreset {
	if !t.IsPiP() {
		return PiPFull
	}
	switch {
	case t.PosX == -1 && t.PosY == -1:
		return PiPTL
	case t.PosX == 1 && t.PosY == -1:
		return PiPTR
	case t.PosX == -1 && t.PosY == 1:
		return PiPBL
	case t.PosX == 1 && t.PosY == 1:
		return PiPBR
	default:
		return -1
	}
}

// Swapped reports whether t rotates the source by a quarter turn (90° or
// 270°), exchanging its effective width and height.
func (t Transform) Swapped() bool {
	return t.Rotation == 90 || t.Rotation == 270
}

// RotateCW returns t turned 90 degrees clockwise.
func (t Transform) RotateCW() Transform {
	t.Rotation = (t.Rotation + 90) % 360
	return t
}

// RotateCCW returns t turned 90 degrees counter-clockwise.
func (t Transform) RotateCCW() Transform {
	t.Rotation = (t.Rotation + 270) % 360
	return t
}

// Placement describes how a source picture of (srcW, srcH) sits inside a
// destination frame of (dstW, dstH) under a Transform.
//
// Matrix is the 2D affine transform [a, b, c, d, e, f] mapping a source
// pixel (u, v) to destination coordinates (+X right, +Y down):
//
//	x = a*u + c*v + e
//	y = b*u + d*v + f
//
// X, Y, W, H is the axis-aligned bounding box of the drawn image in
// destination coordinates (under Fill it extends beyond Rect and is clipped
// to Rect). Rect is the destination box [x, y, w, h]: [0, 0, dstW, dstH] for
// full-frame clips, or the positioned PiP inset rectangle when t.IsPiP().
// SrcX, SrcY, SrcW, SrcH is the visible sub-rectangle of the source that
// falls inside Rect.
type Placement struct {
	Matrix                 [6]float64
	Rect                   [4]float64
	Scale                  float64
	EffectiveW, EffectiveH float64
	X, Y, W, H             float64
	SrcX, SrcY, SrcW, SrcH float64
}

// Apply maps source pixel (u, v) into destination coordinates using Matrix.
func (pl Placement) Apply(u, v float64) (x, y float64) {
	m := pl.Matrix
	return m[0]*u + m[2]*v + m[4], m[1]*u + m[3]*v + m[5]
}

// Place computes the exact aspect-preserving placement of a source picture
// of (srcW, srcH) inside a destination frame of (dstW, dstH) under t.
//
// Rotation is applied clockwise around the source center, followed by
// horizontal/vertical flip in screen space so Flip H always mirrors left
// and right and Flip V always mirrors top and bottom. When t.IsPiP() is
// true, the picture is scaled to t.Size and placed within [0, dstW] × [0, dstH]
// using a PiPMargin (5%) safe inset and PosX/PosY (-1..+1). Live preview,
// MP4 export, GIF export and PNG snapshot all use this geometry.
func Place(srcW, srcH, dstW, dstH float64, t Transform) Placement {
	if !finite(srcW) || !finite(srcH) || !finite(dstW) || !finite(dstH) || srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 {
		return Placement{}
	}
	rot := ((t.Rotation % 360) + 360) % 360
	var cos, sin, effW, effH float64
	switch rot {
	case 90:
		cos, sin, effW, effH = 0, 1, srcH, srcW
	case 180:
		cos, sin, effW, effH = -1, 0, srcW, srcH
	case 270:
		cos, sin, effW, effH = 0, -1, srcH, srcW
	default:
		cos, sin, effW, effH = 1, 0, srcW, srcH
	}

	boxX, boxY, boxW, boxH := 0.0, 0.0, dstW, dstH
	var k float64
	if t.IsPiP() {
		sz := t.Size
		if t.Scale == ScaleFill {
			boxW, boxH = dstW*sz, dstH*sz
			k = max(boxW/effW, boxH/effH)
		} else {
			k = min(dstW/effW, dstH/effH) * sz
			boxW, boxH = effW*k, effH*k
		}
		mx := min(dstW*PiPMargin, max(0, (dstW-boxW)/2))
		my := min(dstH*PiPMargin, max(0, (dstH-boxH)/2))
		px := max(-1.0, min(1.0, t.PosX))
		py := max(-1.0, min(1.0, t.PosY))
		boxX = mx + (px+1)/2*(dstW-2*mx-boxW)
		boxY = my + (py+1)/2*(dstH-2*my-boxH)
	} else {
		k = min(dstW/effW, dstH/effH)
		if t.Scale == ScaleFill {
			k = max(dstW/effW, dstH/effH)
		}
	}

	sx, sy := 1.0, 1.0
	if t.FlipH {
		sx = -1
	}
	if t.FlipV {
		sy = -1
	}
	cx, cy := boxX+boxW/2, boxY+boxH/2
	a, b := sx*k*cos, sy*k*sin
	c, d := -sx*k*sin, sy*k*cos
	e := cx - (a*srcW+c*srcH)/2
	f := cy - (b*srcW+d*srcH)/2

	w, h := effW*k, effH*k
	sw, sh := min(srcW, boxW/k), min(srcH, boxH/k)
	if rot == 90 || rot == 270 {
		sw, sh = min(srcW, boxH/k), min(srcH, boxW/k)
	}
	return Placement{
		Matrix:     [6]float64{a, b, c, d, e, f},
		Rect:       [4]float64{boxX, boxY, boxW, boxH},
		Scale:      k,
		EffectiveW: effW,
		EffectiveH: effH,
		X:          cx - w/2,
		Y:          cy - h/2,
		W:          w,
		H:          h,
		SrcX:       (srcW - sw) / 2,
		SrcY:       (srcH - sh) / 2,
		SrcW:       sw,
		SrcH:       sh,
	}
}
