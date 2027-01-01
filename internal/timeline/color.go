package timeline

import "fmt"

// Color bounds: percentage offsets from neutral (-100..+100), so 0 is 100%
// (unchanged), -100 is 0% (grayscale for saturation) and +100 is 200%.
const (
	MinColor = -100
	MaxColor = 100
)

// Color holds per-clip brightness, contrast and saturation adjustments for a
// video or image clip. Its zero value leaves the picture unchanged and is
// omitted from project files.
type Color struct {
	Brightness int `json:"brightness,omitzero"`
	Contrast   int `json:"contrast,omitzero"`
	Saturation int `json:"saturation,omitzero"`
}

// IsZero reports whether c leaves the clip's picture unchanged.
func (c Color) IsZero() bool {
	return c.Brightness == 0 && c.Contrast == 0 && c.Saturation == 0
}

// Valid reports whether every channel of c is within MinColor..MaxColor.
func (c Color) Valid() bool {
	return c.Brightness >= MinColor && c.Brightness <= MaxColor &&
		c.Contrast >= MinColor && c.Contrast <= MaxColor &&
		c.Saturation >= MinColor && c.Saturation <= MaxColor
}

// Clamped returns c with each adjustment clamped to MinColor..MaxColor.
func (c Color) Clamped() Color {
	c.Brightness = max(MinColor, min(MaxColor, c.Brightness))
	c.Contrast = max(MinColor, min(MaxColor, c.Contrast))
	c.Saturation = max(MinColor, min(MaxColor, c.Saturation))
	return c
}

// SetClipColor sets per-clip color adjustments (brightness, contrast and
// saturation) on a video or image clip. Only clips on a video track have a
// picture to adjust.
func (p Project) SetClipColor(id string, col Color) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	if p.Tracks[ti].Kind != TrackVideo {
		return p, fmt.Errorf("%w: only a video or image clip can have color adjustments", ErrWrongTrack)
	}
	if !col.Valid() {
		return p, fmt.Errorf("%w: color %+v", ErrInvalidValue, col)
	}
	q := p.Clone()
	q.Tracks[ti].Clips[ci].Color = col
	return q, nil
}
