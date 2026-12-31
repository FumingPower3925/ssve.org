// Package palette is the one place where the colours of SSVE are written
// down. The pages (internal/site) put them into their style sheets and the
// editor's own interface (internal/editor/ui) makes its theme of them, so
// the two cannot drift apart: the bar above the editor and a panel drawn
// inside it are the same grey because both read the same line of this file.
//
// Every pair of colours that carries text is checked against WCAG AA
// (4.5:1) by this package's test.
package palette

import (
	"fmt"
	"math"
	"strconv"
)

// Colors are the colours of one appearance, each as "#rrggbb".
type Colors struct {
	// Background is behind everything; Surface is the face of panels, bars
	// and dialogs, and of controls on Background. SurfaceHover and
	// SurfacePressed are a control under the pointer and held down.
	Background, Surface, SurfaceHover, SurfacePressed string
	// Border outlines panels and controls; BorderStrong where the outline
	// is all there is to see, as around the film in an empty preview.
	Border, BorderStrong string
	// Text and TextMuted are text on Background and on any Surface.
	Text, TextMuted string
	// Accent fills the one main action and what is chosen; AccentText is
	// text on it, also while it is hovered or pressed.
	Accent, AccentHover, AccentPressed, AccentText string
	// Link is the accent as text on Background and Surface.
	Link string
	// Danger, Warning and Success are text and marks on Background and
	// Surface.
	Danger, Warning, Success string
	// Focus is the ring around what has the keyboard.
	Focus string
	// Matte surrounds the film in the preview, MatteText is text on it.
	// It is dark in both appearances, as the wall of a cutting room.
	Matte, MatteText string
}

// Light and Dark are the two appearances.
var (
	Light = Colors{
		Background: "#f3f4f7", Surface: "#ffffff", SurfaceHover: "#eef0f4", SurfacePressed: "#e2e5eb",
		Border: "#dde1e8", BorderStrong: "#c2c8d3",
		Text: "#14171c", TextMuted: "#566070",
		Accent: "#2563eb", AccentHover: "#1d4ed8", AccentPressed: "#1e40af", AccentText: "#ffffff",
		Link:   "#1d4ed8",
		Danger: "#b91c1c", Warning: "#b45309", Success: "#15803d",
		Focus: "#2563eb",
		Matte: "#1b1e24", MatteText: "#aab2c0",
	}
	Dark = Colors{
		Background: "#0e1014", Surface: "#16191f", SurfaceHover: "#1e222a", SurfacePressed: "#272c36",
		Border: "#252a33", BorderStrong: "#3a4150",
		Text: "#e6e9ef", TextMuted: "#9aa3b2",
		Accent: "#2563eb", AccentHover: "#2f6cf0", AccentPressed: "#1d4ed8", AccentText: "#ffffff",
		Link:   "#8ab4ff",
		Danger: "#f87171", Warning: "#fbbf24", Success: "#4ade80",
		Focus: "#6ea0ff",
		Matte: "#08090c", MatteText: "#9aa3b2",
	}
)

// The colours of the clips of each kind of track, the same in both
// appearances, and of the text on them. The playhead is a pair of its own.
const (
	ClipVideo = "#2563eb"
	ClipAudio = "#15803d"
	ClipMusic = "#7c3aed"
	ClipText  = "#b45309"
	OnClip    = "#ffffff"

	PlayheadLight = "#dc2626"
	PlayheadDark  = "#ef4444"
)

// Plate is the dark plate a text of the film can stand on, and PlateAlpha
// how much of the picture behind it the plate hides: enough for every
// colour a text is offered in to read on it over the brightest picture.
const (
	Plate      = "#08090c"
	PlateAlpha = 0.85
)

// What the pages and the editor's interface share besides colours.
const (
	// Radius rounds the corners of controls, Panel those of panels and
	// dialogs.
	Radius = 6
	Panel  = 10
	// FontSize is the size of interface text.
	FontSize = 13
)

// RGB reads a colour written as "#rrggbb".
func RGB(hex string) (r, g, b uint8, err error) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, 0, 0, fmt.Errorf("palette: %q is not #rrggbb", hex)
	}
	n, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("palette: %q is not #rrggbb", hex)
	}
	return uint8(n >> 16), uint8(n >> 8), uint8(n), nil
}

// Over is the colour seen where top hides the fraction alpha of under, both
// written as "#rrggbb".
func Over(top string, alpha float64, under string) (string, error) {
	tr, tg, tb, err := RGB(top)
	if err != nil {
		return "", err
	}
	ur, ug, ub, err := RGB(under)
	if err != nil {
		return "", err
	}
	alpha = min(max(alpha, 0), 1)
	mix := func(t, u uint8) uint8 { return uint8(math.Round(alpha*float64(t) + (1-alpha)*float64(u))) }
	return fmt.Sprintf("#%02x%02x%02x", mix(tr, ur), mix(tg, ug), mix(tb, ub)), nil
}

// luminance is the relative luminance of WCAG 2.
func luminance(r, g, b uint8) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// Contrast is the contrast ratio of WCAG 2 between two colours written as
// "#rrggbb": from 1, for the same colour twice, to 21, for black on white.
func Contrast(a, b string) (float64, error) {
	ar, ag, ab, err := RGB(a)
	if err != nil {
		return 0, err
	}
	br, bg, bb, err := RGB(b)
	if err != nil {
		return 0, err
	}
	la, lb := luminance(ar, ag, ab), luminance(br, bg, bb)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05), nil
}
