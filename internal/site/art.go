package site

import (
	"fmt"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/palette"
)

// The drawings of the pages are written here as SVG inside the page: no
// request, no picture file, and the colours of the page itself (style.go:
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

func (d *drawing) dot(paint string, x, y, r float64) {
	d.add(`<circle %s cx="%g" cy="%g" r="%g"/>`, paint, x, y, r)
}

// text writes words. Those marked said are words of the interface, which
// the page says in the language of the visitor (lang.js); the others are
// names of files, figures and the like, the same in every language. The
// mark is written with a value, an empty one: a drawing stays XML.
func (d *drawing) text(name string, x, y float64, anchor, words string, said bool) {
	d.add(`<text class="%s" x="%g" y="%g"`, name, x, y)
	if anchor != "" {
		d.add(` text-anchor="%s"`, anchor)
	}
	if said {
		d.add(` data-t=""`)
	}
	d.add(">%s</text>", words)
}

// wave draws the waveform of a sound as bars standing on the line y, from
// x for width w, none higher than h. The heights are made up, the same in
// every build: seed tells one sound from another.
func (d *drawing) wave(name string, x, y, w, h float64, seed uint32) {
	const step = 4.0
	var path strings.Builder
	top := 0.0 // where the pen was left: at the top of the bar before
	for i := 0; float64(i)*step+2 <= w; i++ {
		seed = seed*1664525 + 1013904223
		// two voices of the sound: a slow swell, and what is said on it
		swell := 0.55 + 0.45*float64((i*7+int(seed>>29))%11)/10
		bar := max(1, float64(int(h*swell*(0.35+0.65*float64(seed>>24)/255)+0.5)))
		if i == 0 {
			fmt.Fprintf(&path, "M%g %gv%g", x+1, y, -bar)
		} else {
			fmt.Fprintf(&path, "m%g %gv%g", step, top, -bar)
		}
		top = bar
	}
	d.add(`<path class="%s" d="%s"/>`, name, path.String())
}

// ramp draws the curve of a fade over a clip: from the foot of the clip at
// x to its top over the width w, which is less than nothing for a fade out
// (it then runs leftwards). The curve is the one a fade follows
// (internal/timeline: Ease).
func (d *drawing) ramp(x, top, w, h float64) {
	d.add(`<path class="i-f" d="M%g %gC%g %g %g %g %g %gL%g %gZ"/>`, x, top+h, x+w/3, top+h, x+2*w/3, top, x+w, top, x, top)
	d.add(`<path class="i-v" d="M%g %gC%g %g %g %g %g %g"/>`, x, top+h, x+w/3, top+h, x+2*w/3, top, x+w, top)
}

// The colours of the picture in the drawing's preview: an evening by the
// sea, which is no part of the interface and so no part of the palette.
const (
	artSky  = "#1f2a3a"
	artSun  = "#f4e3c1"
	artFar  = "#3b4a5c"
	artMid  = "#2a3646"
	artNear = "#1c2532"
)

// The colours a text is offered in, as internal/editor has them.
var artSwatches = []string{"#ffffff", "#fbbf24", "#38bdf8", "#34d399", "#fb7185"}

// editorArt draws the editor in small, as a figure of it: its bar, the
// media with their pictures, the preview on its matte with the transport
// under it, the inspector and the mixer, and under the rail of tools the
// tracks with a film on them, its waveforms and its fades. It is what the
// landing page shows of the editor before it is opened.
func editorArt() string {
	const (
		lanes   = 68.0 // where the tracks start, after their names
		perSec  = 26.0 // one second of film
		laneTop = 291.0
		laneH   = 22.0
		laneGap = 3.0
	)
	var d drawing
	d.add(`<svg viewBox="0 0 640 432" role="img" aria-label="The SSVE editor: a preview above a tool rail and a timeline with text, video, audio and music tracks" data-ta="aria-label">`)

	// The bar: the name, the commands in their groups, and Export.
	d.box(ruled("i-c"), 8.5, 8.5, 623, 29, 3)
	d.add(`<g transform="translate(17 15) scale(.5)">%s</g>`, markShapes)
	d.text("i-t", 38, 26.5, "", "SSVE", false)
	for _, b := range [][2]float64{{76, 48}, {128, 38}, {180, 26}, {210, 26}, {452, 50}, {506, 50}} {
		d.box(ruled("i-h"), b[0], 16, b[1], 14, 2)
	}
	for _, x := range []float64{68, 172, 562} {
		d.box(ruled("i-l"), x, 16, 1, 14, 0)
	}
	d.box(ruled("i-a"), 570, 16, 54, 14, 2)

	// The media: a search, the kinds, and three files with a picture each,
	// what kind they are and how long.
	d.box(ruled("i-c"), 8.5, 44.5, 123, 193, 3)
	d.text("i-o", 17, 58, "", "MEDIA", true)
	d.box(ruled("i-w"), 16.5, 64.5, 107, 13, 2)
	d.dot(ruled("i-x"), 24, 70.5, 2.5)
	d.box(ruled("i-l"), 31, 69, 34, 4, 2)
	for i, w := range []float64{20, 26, 26, 26} {
		x := 17 + []float64{0, 23, 52, 81}[i]
		if i == 0 {
			d.box(ruled("i-h"), x, 83, w, 10, 2)
		}
		d.box(ruled("i-s"), x+5, 86.5, w-10, 3, 1.5)
	}
	for i, m := range []struct {
		kind       string
		name, meta float64
	}{{palette.ClipVideo, 44, 30}, {palette.ClipAudio, 50, 18}, {palette.ClipMusic, 46, 22}} {
		y := 100 + float64(i)*44
		d.box(ruled("i-w"), 16.5, y+0.5, 107, 37, 2)
		if i == 0 { // a frame of the film
			d.box(tinted(artSky), 21, y+5, 38, 24, 1)
			d.dot(tinted(artSun), 47, y+14, 4)
			d.add(`<path fill="%s" d="M21 %gq10-7 19-2t19-1v10h-38z"/>`, artMid, y+22)
		} else { // its waveform, on the colour of its kind
			d.box(tinted(m.kind), 21, y+5, 38, 24, 1)
			d.wave("i-q", 24, y+24, 32, 14, uint32(11+i))
		}
		d.box(ruled("i-s"), 65, y+7, m.name, 5, 2.5)
		d.box(tinted(m.kind), 65, y+17, 16, 7, 1.5)
		d.box(ruled("i-l"), 85, y+18.5, m.meta, 4, 2)
	}

	// The preview: the film on its matte, with a title on a backdrop.
	d.box(ruled("i-m"), 138.5, 44.5, 355, 161, 3)
	d.box(tinted(artSky), 192, 52, 248, 140, 0)
	d.dot(tinted(artSun), 262, 100, 14)
	d.add(`<path fill="%s" d="M192 146Q232 124 272 138T352 130T440 142V192H192Z"/>`, artFar)
	d.add(`<path fill="%s" d="M192 166Q246 144 306 162T440 158V192H192Z"/>`, artMid)
	d.add(`<path fill="%s" d="M192 180Q270 164 340 178T440 174V192H192Z"/>`, artNear)
	d.add(`<rect fill="%s" fill-opacity="%g" x="266" y="162" width="100" height="20" rx="5"/>`, palette.Plate, palette.PlateAlpha)
	d.add(`<text fill="#fff" font-size="10" font-weight="600" x="316" y="175.5" text-anchor="middle" data-t="">Your title</text>`)

	// The transport: to the start, a frame back, play, a frame on, the time
	// and the zoom.
	d.box(ruled("i-c"), 138.5, 211.5, 355, 26, 3)
	// Play is drawn as its mark alone: its word is as long as its language
	// has it, and a drawing cannot make room for that.
	for _, b := range [][2]float64{{147, 16}, {167, 16}, {187, 26}, {217, 16}, {424, 24}, {452, 14}, {470, 14}} {
		d.box(ruled("i-h"), b[0], 217.5, b[1], 14, 2)
	}
	d.add(`<path class="i-k" d="M197.5 221l6 3.5-6 3.5z"/>`)
	d.add(`<text class="i-g" x="245" y="227.7">00:10.4<tspan class="i-o"> / 00:21.0</tspan></text>`)

	// The inspector of a clip: its name, its track, and its two fades.
	d.box(ruled("i-c"), 500.5, 44.5, 131, 99, 3)
	d.text("i-o", 509, 58, "", "CLIP", true)
	d.text("i-t", 509, 72, "", "holiday.mp4", false)
	for i, row := range []struct{ label, level float64 }{{22, 20}, {28, 34}} {
		y := 86 + float64(i)*18
		d.box(ruled("i-l"), 509, y, row.label, 4, 2)
		d.box(ruled("i-l"), 548, y+0.5, 60, 3, 1.5)
		d.box(ruled("i-a"), 548, y+0.5, row.level, 3, 1.5)
		d.dot(ruled("i-e"), 548+row.level, y+2, 3.5)
	}
	d.box(ruled("i-l"), 509, 122, 18, 4, 2)
	d.box(ruled("i-h"), 548, 118, 22, 12, 6)
	d.dot(ruled("i-s"), 554, 124, 4)

	// The mixer: a volume and a mute for each track that sounds.
	d.box(ruled("i-c"), 500.5, 149.5, 131, 88, 3)
	d.text("i-o", 509, 163, "", "AUDIO MIXER", true)
	for i, row := range []struct {
		name, color string
		level       float64
		said        bool
	}{{"V1", palette.ClipVideo, 22, false}, {"A1", palette.ClipAudio, 18, false}, {"Music", palette.ClipMusic, 12, true}} {
		y := 179 + float64(i)*19
		// The sliders start clear of the longest name a language has for
		// the music.
		d.box(tinted(row.color), 509, y-5, 2, 10, 0)
		d.text("i-t", 515, y+3, "", row.name, row.said)
		d.box(ruled("i-l"), 566, y-1.5, 34, 3, 1.5)
		d.box(ruled("i-a"), 566, y-1.5, row.level, 3, 1.5)
		d.dot(ruled("i-e"), 566+row.level, y, 3.5)
		d.box(ruled("i-h"), 608, y-6, 15, 12, 2)
	}

	// The timeline: the rail of its tools, the ruler, the tracks and the
	// playhead.
	d.box(ruled("i-c"), 8.5, 244.5, 623, 179, 3)
	for i, b := range []struct {
		x, w float64
		lit  bool
	}{{15, 40, true}, {58, 38, false}, {101, 36, true}, {142, 42, false}, {546, 38, false}, {587, 38, false}} {
		paint := ruled("i-h")
		if b.lit {
			paint = ruled("i-a") // a tool in hand, and snapping on, are lit
		}
		d.box(paint, b.x, 249.5, b.w, 13, 2)
		mark := ruled("i-s")
		if b.lit {
			mark = ruled("i-j")
		}
		d.box(mark, b.x+6, 254.5, b.w-12, 3, 1.5)
		if i == 2 || i == 3 {
			d.box(ruled("i-l"), b.x-3.5, 250, 1, 12, 0)
		}
	}
	d.box(ruled("i-l"), 9, 267, 622, 1, 0)
	var ticks strings.Builder
	for half := 0; half <= 42; half++ { // a tick each half second, a longer one each two
		x := lanes + float64(half)*perSec/2
		if half%4 == 0 {
			fmt.Fprintf(&ticks, "M%g 280v7", x)
		} else {
			fmt.Fprintf(&ticks, "M%g 284v3", x)
		}
	}
	d.add(`<path class="i-x" d="%s"/>`, ticks.String())
	for sec := 0; sec <= 20; sec += 4 {
		d.text("i-o", lanes+float64(sec)*perSec+3, 279, "", fmt.Sprintf("0:%02d", sec), false)
	}
	type clip struct {
		name          string
		start, length float64 // seconds
		in, out       float64 // its fades, in seconds
		wave          uint32  // the seed of its waveform, 0 for none
		selected      bool
		said          bool
	}
	for i, lane := range []struct {
		name, color string
		said        bool
		clips       []clip
	}{
		{"Text", palette.ClipText, true, []clip{{name: "Opening", start: 1.5, length: 3, said: true}, {name: "Your title", start: 8, length: 3.4, said: true}}},
		{"V2", palette.ClipVideo, false, []clip{{name: "logo.png", start: 16.5, length: 4, in: 1}}},
		{"V1", palette.ClipVideo, false, []clip{{name: "holiday.mp4", length: 15, in: 1.2, out: 1.5, wave: 3, selected: true}, {name: "forest.jpg", start: 15, length: 5.5}}},
		{"A1", palette.ClipAudio, false, []clip{{name: "voice-over.wav", start: 0.5, length: 9, wave: 5}}},
		{"Music", palette.ClipMusic, true, []clip{{name: "soundtrack.wav", length: 21, out: 2.5, wave: 7}}},
	} {
		y := laneTop + float64(i)*(laneH+laneGap)
		d.box(tinted(lane.color), 15, y+3, 2, laneH-6, 0)
		d.text("i-t", 22, y+14.2, "", lane.name, lane.said)
		d.box(ruled("i-b"), lanes, y, 556, laneH, 0)
		for _, c := range lane.clips {
			x, w := lanes+c.start*perSec, c.length*perSec-1
			d.box(tinted(lane.color), x, y+1, w, laneH-2, 2)
			if c.wave != 0 {
				h := laneH - 13 // under the name of the clip
				if lane.color == palette.ClipVideo {
					h = 6 // the sound of a video lies along the foot of its clip
				}
				d.wave("i-q", x+2, y+laneH-2, w-4, h, c.wave)
			}
			if c.in > 0 {
				d.ramp(x, y+1, c.in*perSec, laneH-2)
			}
			if c.out > 0 {
				d.ramp(x+w, y+1, -c.out*perSec, laneH-2)
			}
			// The name stands after the fade the clip comes in with, as
			// the editor writes it.
			at := x + 6
			if c.in > 0 {
				at += c.in*perSec + 2
			}
			d.text("i-n", at, y+9.5, "", c.name, c.said)
			if !c.selected {
				continue
			}
			// The selected clip: a ring around it and, at its top corners,
			// the handles its fades are drawn out by.
			d.box(ruled("i-r"), x+0.75, y+1.75, w-1.5, laneH-3.5, 1.5)
			d.dot(ruled("i-e"), x+c.in*perSec, y+3.5, 2.5)
			d.dot(ruled("i-e"), x+w-c.out*perSec, y+3.5, 2.5)
		}
	}
	// The playhead: a needle down the tracks, and its cap in the ruler.
	head := lanes + 10.4*perSec
	d.box(ruled("i-p"), head-0.75, 277, 1.5, 139, 0)
	d.add(`<path class="i-p" d="M%g 273h10v7l-5 5-5-5z"/>`, head-5)
	d.add("</svg>")
	return d.b.String()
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
	// themeArt is a disc half in light and half in shade.
	themeArt = `<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><circle cx="8" cy="8" r="6.25" fill="none" stroke="currentColor" stroke-width="1.5"/><path d="M8 1.75a6.25 6.25 0 0 1 0 12.5z" fill="currentColor"/></svg>`
	// dropArt is an arrow into a tray.
	dropArt = `<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="square" aria-hidden="true"><path d="M12 4v10m-4-4 4 4 4-4M5 16v4h14v-4"/></svg>`
)
