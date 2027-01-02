// Package palette is the one place where the colours of SSVE are written
// down. The pages (internal/site) put them into their style sheets and the
// editor's own interface (internal/editor/ui) makes its theme of them, so
// the two cannot drift apart: the bar above the editor and a panel drawn
// inside it are the same grey because both read the same line of this file.
//
// The colours are those of a grading suite. The dark appearance is the room
// with the lights down: a calibrated, achromatic charcoal, never blue, in
// which panels, wells and seams are told apart by a few percent of
// lightness alone. The light one is a matte studio alabaster, warm paper
// with ink on it. Nothing in the chrome is coloured: what acts is ivory in
// the dark and ink in the light, and what marks a place on the film, the
// playhead and the tally of a recording, is the one vermilion of the
// grease pencil a cut was once marked with. The clips are muted, as the
// leaders of reels are, so that the picture in the preview stays the
// brightest thing in the window.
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
	// Raised is a bar standing above the panels (the header, the tool
	// bar), Well a recess that is written or measured in (a field, a lane
	// of the timeline), and Active a control that is chosen: a machined
	// key that is down.
	Background, Surface, SurfaceHover, SurfacePressed string
	Raised, Well, Active                              string
	// Border is the seam between panels and the outline of controls;
	// BorderStrong where the outline is all there is to see, as around the
	// film in an empty preview. Faint is a mark that is not text (a tick
	// of the ruler, an empty slot) and is seen at 3:1.
	Border, BorderStrong, Faint string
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
		Background: "#e9e8e3", Surface: "#f3f2ee", SurfaceHover: "#eceae4", SurfacePressed: "#dedcd4",
		Raised: "#efeeea", Well: "#e1dfd8", Active: "#dedcd4",
		Border: "#cfcbc2", BorderStrong: "#aaa59a", Faint: "#77736a",
		Text: "#161615", TextMuted: "#5a5852",
		Accent: "#161615", AccentHover: "#2b2a28", AccentPressed: "#3c3b38", AccentText: "#f3f2ee",
		Link:   "#161615",
		Danger: "#b3361a", Warning: "#8a5a0b", Success: "#2f6b4c",
		Focus: "#161615",
		Matte: "#0c0c0d", MatteText: "#9898a0",
	}
	Dark = Colors{
		Background: "#0c0c0d", Surface: "#131315", SurfaceHover: "#1d1d21", SurfacePressed: "#28282d",
		Raised: "#19191c", Well: "#0e0e10", Active: "#28282d",
		Border: "#242428", BorderStrong: "#3c3c42", Faint: "#686870",
		Text: "#ececee", TextMuted: "#9898a0",
		Accent: "#e8e6df", AccentHover: "#f4f2ec", AccentPressed: "#d2d0c8", AccentText: "#0c0c0d",
		Link:   "#e8e6df",
		Danger: "#f0714c", Warning: "#e0b040", Success: "#7fbf9a",
		Focus: "#e8e6df",
		Matte: "#0c0c0d", MatteText: "#9898a0",
	}
)

// The colours of the clips of each kind of track, the same in both
// appearances, and of the text on them: graphite for the picture, a grey
// with a breath of green for a voice, of plum for music, of sand for a
// title and of steel for a caption. They are muted on purpose, and told
// apart by a little hue and by their place in the timeline. The playhead
// is a pair of its own (Study: #e04f33 on the dark, #d14229 on the
// alabaster), and what the blade marks is drawn in it too.
const (
	ClipVideo   = "#464b53"
	ClipAudio   = "#3e4f49"
	ClipMusic   = "#4d4654"
	ClipText    = "#5d5443"
	ClipCaption = "#3d4c55"
	OnClip      = "#ffffff"

	PlayheadLight = "#d14229"
	PlayheadDark  = "#e04f33"
)

// The site's mark is a strip of film on a tile, cut in two: the tile is
// amber, as it has always been, and the film the ink that is written on
// it. The mark is the one amber of the site, and the lower third of a film
// keeps it for its bar.
const (
	MarkTile = "#d4902a"
	MarkInk  = "#16130c"
)

// Plate is the dark plate a text of the film can stand on, and PlateAlpha
// how much of the picture behind it the plate hides: enough for every
// colour a text is offered in to read on it over the brightest picture.
const (
	Plate      = "#08090c"
	PlateAlpha = 0.85
)

// PlateLight is the light plate a dark text can stand on, and PlateLightAlpha
// how much of the picture behind it it hides; TextInk is that dark text, and
// TextBar the accent bar that stands at the edge of a lower third. The bar
// is the accent of the site, as its mark has it.
const (
	PlateLight      = "#f7f5ef"
	PlateLightAlpha = 0.88
	TextInk         = MarkInk
	TextBar         = MarkTile
)

// What the pages and the editor's interface share besides colours.
const (
	// Radius rounds the corners of controls, Panel those of panels and
	// dialogs: barely, as the edges of milled metal are.
	Radius = 2
	Panel  = 3
	// FontSize is the size of interface text.
	FontSize = 13
	// Mono is the type of what is measured: times, sizes, the names of
	// tracks. The first of these fonts that a system has is used.
	Mono = "ui-monospace, SFMono-Regular, JetBrains Mono, Menlo, Consolas, Liberation Mono, DejaVu Sans Mono, monospace"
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
