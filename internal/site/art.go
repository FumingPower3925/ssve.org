package site

import (
	"fmt"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/palette"
)

// The small drawings of the pages are written here as SVG inside the page:
// no request, no picture file, and the colours of the page itself (style.go:
// artRules), so that a drawing turns dark and light with it.

// drawing gathers the shapes of one drawing.
type drawing struct{ b strings.Builder }

func (d *drawing) add(format string, args ...any) { fmt.Fprintf(&d.b, format, args...) }

// ruled and tinted say what a shape is painted with: a colour of the page,
// by the name of its rule, or a colour of its own.
func ruled(name string) string   { return `class="` + name + `"` }
func tinted(color string) string { return `fill="` + color + `"` }

// box is a rectangle with corners of radius r.
func (d *drawing) box(paint string, x, y, w, h, r float64) {
	d.add(`<rect %s x="%g" y="%g" width="%g" height="%g"`, paint, x, y, w, h)
	if r > 0 {
		d.add(` rx="%g"`, r)
	}
	d.add("/>")
}

// lostArt draws tracks with nothing on them but the outline of a clip that
// is not there, under the playhead: the 404 page's picture.
func lostArt() string {
	var d drawing
	d.add(`<svg class="strip" viewBox="0 0 320 92" aria-hidden="true">`)
	for i, c := range []string{palette.ClipText, palette.ClipVideo, palette.ClipAudio, palette.ClipMusic} {
		y := 14 + float64(i)*19
		d.box(tinted(c), 6, y+2, 2, 11, 0)
		d.box(ruled("i-c"), 20.5, y+0.5, 299, 14, 2)
	}
	d.box(ruled("i-d"), 132.5, 31.5, 76, 18, 2)
	d.box(ruled("i-p"), 159.25, 4, 1.5, 86, 0)
	d.add(`<path class="i-p" d="M154 0h12v6l-6 6-6-6z"/>`)
	d.add("</svg>")
	return d.b.String()
}

// markShapes is the site's mark on a grid of 32: a strip of film on an
// amber tile, cut in two at a slant, as a splice is. assets/icon.svg and
// the pictures drawn in pictures.go are the same shapes.
const markShapes = `<rect width="32" height="32" rx="6" fill="` + palette.MarkTile + `"/><path d="M6 10h9.5l-3 12H6zM19.5 10H26v12h-9.5z" fill="` + palette.MarkInk + `"/>`

// The small marks of the pages.
const (
	// markArt is the site's icon (assets/icon.svg), beside its name.
	markArt = `<svg viewBox="0 0 32 32" width="22" height="22" aria-hidden="true">` + markShapes + `</svg>`
	// sunArt and moonArt are the monochrome stroke icons of the theme toggle:
	// Sun is shown in dark mode (switch to light), Moon in light mode (switch to dark).
	sunArt  = `<svg class="ico-sun" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>`
	moonArt = `<svg class="ico-moon" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>`
)
