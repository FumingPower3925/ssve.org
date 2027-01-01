package timeline

import (
	"fmt"
	"math"
)

// The looks of a text overlay beyond its words, its size and its colour.
// Every one of them has a zero value that is what an overlay of the first
// files looked like, and none is written to a project file unless it is
// set, so that a file from before these existed opens as it always did.

// Align is where the lines of a text, and the block they make, stand
// across the frame. X is the middle of the block for AlignCenter, and its
// left or right edge for the others.
type Align string

// The horizontal places.
const (
	AlignCenter Align = ""
	AlignLeft   Align = "left"
	AlignRight  Align = "right"
)

// Valid reports whether a is a horizontal place the editor knows.
func (a Align) Valid() bool { return a == AlignCenter || a == AlignLeft || a == AlignRight }

// VAlign is where the block of a text stands down the frame. Y is the
// middle of the block for VMiddle, and its top or bottom edge for the
// others.
type VAlign string

// The vertical places.
const (
	VMiddle VAlign = ""
	VTop    VAlign = "top"
	VBottom VAlign = "bottom"
)

// Valid reports whether v is a vertical place the editor knows.
func (v VAlign) Valid() bool { return v == VMiddle || v == VTop || v == VBottom }

// Plate is the kind of backdrop a text has when Backdrop is set: the dark
// plate of the first files, a light one, or a dark card with a bar of the
// accent at its left edge.
type Plate string

// The backdrops.
const (
	PlateDark  Plate = ""
	PlateLight Plate = "light"
	PlateBar   Plate = "bar"
)

// Valid reports whether p is a backdrop the editor knows.
func (p Plate) Valid() bool { return p == PlateDark || p == PlateLight || p == PlateBar }

// TextStyle is the preset a text was given last: a one-click start for a
// title, a lower third or a caption. The look it set stays open to change
// field by field; the style only says how the lines after the first are
// drawn (smaller, for the subtitle of a title or the role under a name).
type TextStyle string

// The styles.
const (
	StylePlain   TextStyle = ""
	StyleTitle   TextStyle = "title"
	StyleLower   TextStyle = "lower"
	StyleCaption TextStyle = "caption"
)

// Valid reports whether s is a style the editor knows.
func (s TextStyle) Valid() bool {
	return s == StylePlain || s == StyleTitle || s == StyleLower || s == StyleCaption
}

// Sub is the size of the lines after the first, as a fraction of the size
// of the first: a second line of a title or a lower third is a subtitle.
func (s TextStyle) Sub() float64 {
	if s == StyleTitle || s == StyleLower {
		return 0.6
	}
	return 1
}

// TextInset is how far from the edges of the frame a text placed at one of
// its sides stands, as a fraction of the frame's width for the left and
// right, and of its height for the top and bottom: the safe margin, the
// same in every shape of frame.
const TextInset = 0.07

// Text sizes are a fraction of the frame height; a slider offers these.
const (
	MinTextSize  = 0.02
	MaxTextSize  = 0.2
	TextSizeStep = 0.005
)

// AnchorX is the X of an overlay placed at a horizontal place.
func AnchorX(a Align) float64 {
	switch a {
	case AlignLeft:
		return TextInset
	case AlignRight:
		return 1 - TextInset
	}
	return 0.5
}

// AnchorY is the Y of an overlay placed at a vertical place.
func AnchorY(v VAlign) float64 {
	switch v {
	case VTop:
		return TextInset
	case VBottom:
		return 1 - TextInset
	}
	return 0.5
}

// WithAlign places o at a horizontal place, keeping it where it is
// vertically.
func (o Overlay) WithAlign(a Align) Overlay {
	o.Align, o.X = a, AnchorX(a)
	return o
}

// WithVAlign places o at a vertical place, keeping it where it is
// horizontally.
func (o Overlay) WithVAlign(v VAlign) Overlay {
	o.VAlign, o.Y = v, AnchorY(v)
	return o
}

// RoundSize rounds a text size to a step of TextSizeStep, within the
// limits of MinTextSize and MaxTextSize.
func RoundSize(size float64) float64 {
	if !finite(size) {
		return DefaultTextSize
	}
	n := math.Round(size / TextSizeStep)
	return math.Round(max(MinTextSize, min(MaxTextSize, n*TextSizeStep))*1e4) / 1e4
}

// presetSize is the size a preset has in a frame of width by height, given
// the size it has in a frame of 16:9. A narrower frame shows fewer letters
// across, so the text is made smaller, but by the square root of how much
// narrower the frame is only: a title in a vertical film is then about as
// big across the picture as one in a wide film, and not lost in it.
func presetSize(wide float64, width, height int) float64 {
	k := 1.0
	if width > 0 && height > 0 {
		if r := float64(width) / float64(height) / (16.0 / 9.0); r < 1 {
			k = math.Sqrt(r)
		}
	}
	return RoundSize(wide * k)
}

// WithPreset gives o the look of a preset in a frame of width by height:
// where it stands, its size, its colour and its backdrop. Its words and its
// fades are kept. A style that is not a preset only clears the style.
func (o Overlay) WithPreset(s TextStyle, width, height int) Overlay {
	o.Style = s
	switch s {
	case StyleTitle:
		o.Align, o.VAlign = AlignCenter, VMiddle
		o.Size, o.Backdrop, o.Plate = presetSize(0.10, width, height), false, PlateDark
	case StyleLower:
		o.Align, o.VAlign = AlignLeft, VBottom
		o.Size, o.Backdrop, o.Plate = presetSize(0.055, width, height), true, PlateBar
	case StyleCaption:
		o.Align, o.VAlign = AlignCenter, VBottom
		o.Size, o.Backdrop, o.Plate = presetSize(0.05, width, height), true, PlateDark
	default:
		return o
	}
	o.X, o.Y = AnchorX(o.Align), AnchorY(o.VAlign)
	o.Color = DefaultTextColor
	return o
}

// IsCaption reports whether o is a timed subtitle/caption overlay (either
// imported as a subtitle or styled with the Caption preset).
func (o Overlay) IsCaption() bool { return o.Subtitle || o.Style == StyleCaption }

// validLook checks the looks of an overlay that have a few values.
func validLook(o Overlay) error {
	switch {
	case !o.Align.Valid():
		return fmt.Errorf("%w: overlay alignment %q", ErrInvalidValue, o.Align)
	case !o.VAlign.Valid():
		return fmt.Errorf("%w: overlay vertical alignment %q", ErrInvalidValue, o.VAlign)
	case !o.Plate.Valid():
		return fmt.Errorf("%w: overlay backdrop %q", ErrInvalidValue, o.Plate)
	case !o.Style.Valid():
		return fmt.Errorf("%w: overlay style %q", ErrInvalidValue, o.Style)
	}
	return nil
}
