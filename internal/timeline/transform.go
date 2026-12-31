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

// Transform is how a video or image clip is framed inside the film: whether
// it fits whole or fills the frame, how many quarter turns clockwise it is
// rotated (0, 90, 180 or 270), and whether it is mirrored across either axis.
// Its zero value leaves the picture unchanged (Fit, 0°, unflipped).
type Transform struct {
	Scale    ScaleMode `json:"scale,omitempty"`
	Rotation int       `json:"rotation,omitzero"`
	FlipH    bool      `json:"flipH,omitzero"`
	FlipV    bool      `json:"flipV,omitzero"`
}

// IsZero reports whether t is the identity transform (Fit, 0°, unflipped).
func (t Transform) IsZero() bool {
	return t.Scale == ScaleFit && t.Rotation == 0 && !t.FlipH && !t.FlipV
}

// Valid reports whether t has a known scale mode and a quarter-turn rotation
// (0, 90, 180 or 270).
func (t Transform) Valid() bool {
	return t.Scale.Valid() && (t.Rotation == 0 || t.Rotation == 90 || t.Rotation == 180 || t.Rotation == 270)
}

// Normalized returns t with an explicit "fit" collapsed to the zero value.
func (t Transform) Normalized() Transform {
	t.Scale = t.Scale.Normalize()
	return t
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
// destination coordinates (centered in the frame; under Fill it extends
// beyond [0, dstW] × [0, dstH] and is clipped by the frame).
// SrcX, SrcY, SrcW, SrcH is the visible sub-rectangle of the source that
// falls inside [0, dstW] × [0, dstH].
type Placement struct {
	Matrix                 [6]float64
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
// and right and Flip V always mirrors top and bottom. Both live preview and
// MP4 export use this geometry.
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
	k := min(dstW/effW, dstH/effH)
	if t.Scale == ScaleFill {
		k = max(dstW/effW, dstH/effH)
	}
	sx, sy := 1.0, 1.0
	if t.FlipH {
		sx = -1
	}
	if t.FlipV {
		sy = -1
	}
	a, b := sx*k*cos, sy*k*sin
	c, d := -sx*k*sin, sy*k*cos
	e := dstW/2 - (a*srcW+c*srcH)/2
	f := dstH/2 - (b*srcW+d*srcH)/2

	w, h := effW*k, effH*k
	sw, sh := min(srcW, dstW/k), min(srcH, dstH/k)
	if rot == 90 || rot == 270 {
		sw, sh = min(srcW, dstH/k), min(srcH, dstW/k)
	}
	return Placement{
		Matrix:     [6]float64{a, b, c, d, e, f},
		Scale:      k,
		EffectiveW: effW,
		EffectiveH: effH,
		X:          (dstW - w) / 2,
		Y:          (dstH - h) / 2,
		W:          w,
		H:          h,
		SrcX:       (srcW - sw) / 2,
		SrcY:       (srcH - sh) / 2,
		SrcW:       sw,
		SrcH:       sh,
	}
}
