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

func (d *drawing) text(name string, x, y float64, anchor, words string) {
	d.add(`<text class="%s" x="%g" y="%g"`, name, x, y)
	if anchor != "" {
		d.add(` text-anchor="%s"`, anchor)
	}
	d.add(">%s</text>", words)
}

// The colours of the picture in the drawing's preview: an evening by the
// sea, which is no part of the interface and so no part of the palette.
const (
	artSky  = "#0b2a40"
	artSun  = "#f3f6fa"
	artFar  = "#175a73"
	artMid  = "#0f4257"
	artNear = "#0b3345"
)

// The colours a text is offered in, as internal/editor has them.
var artSwatches = []string{"#ffffff", "#fbbf24", "#38bdf8", "#34d399", "#fb7185"}

// editorArt draws the editor in small: its bar, the media, the preview on
// its matte with the transport under it, the inspector and the mixer, and
// the four tracks with a film on them. It is what the landing page shows of
// the editor before it is opened.
func editorArt() string {
	const (
		lanes   = 72.0 // where the tracks start, after their names
		perSec  = 25.0 // one second of film
		laneTop = 280.0
		laneGap = 32.0
	)
	var d drawing
	d.add(`<svg viewBox="0 0 640 420" role="img" aria-label="The SSVE editor: a preview above a timeline with video, audio, music and text tracks">`)

	// The bar: the name, the commands in their groups, and Export.
	d.box(ruled("i-c"), 8.5, 8.5, 623, 33, 8)
	d.box(tinted(palette.ClipVideo), 18, 17, 16, 16, 4)
	d.add(`<path fill="#fff" d="M23.5 21l7 4-7 4z"/>`)
	d.text("i-t", 39, 28.5, "", "SSVE")
	for _, b := range [][2]float64{{80, 50}, {134, 40}, {190, 28}, {222, 28}, {266, 26}, {296, 32}, {448, 52}, {504, 52}} {
		d.box(ruled("i-h"), b[0], 17, b[1], 16, 4)
	}
	for _, x := range []float64{72, 182, 258, 564} {
		d.box(ruled("i-l"), x, 18, 1, 14, 0)
	}
	d.box(ruled("i-a"), 572, 17, 50, 16, 4)

	// The media: three files, each with its kind, its name and its length.
	d.box(ruled("i-c"), 8.5, 50.5, 123, 199, 8)
	d.text("i-t", 19, 66, "", "Media")
	for i, m := range []struct {
		kind       string
		name, meta float64
	}{{palette.ClipVideo, 54, 40}, {palette.ClipAudio, 60, 22}, {palette.ClipAudio, 48, 26}} {
		y := 74 + float64(i)*42
		d.box(ruled("i-w"), 18.5, y+0.5, 103, 35, 6)
		d.box(tinted(m.kind), 25, y+8, 20, 8, 2.5)
		d.box(ruled("i-s"), 50, y+9, m.name, 6, 3)
		d.box(ruled("i-l"), 25, y+22, m.meta, 5, 2.5)
	}

	// The preview: the film on its matte, with a title on a backdrop.
	d.box(ruled("i-m"), 140.5, 50.5, 351, 159, 8)
	d.box(tinted(artSky), 192, 60, 248, 140, 2)
	d.dot(tinted(artSun), 262, 104, 15)
	d.add(`<path fill="%s" d="M192 150Q232 128 272 142T352 134T440 146V200H192Z"/>`, artFar)
	d.add(`<path fill="%s" d="M192 172Q246 150 306 168T440 164V200H192Z"/>`, artMid)
	d.add(`<path fill="%s" d="M192 186Q270 170 340 184T440 180V200H192Z"/>`, artNear)
	d.add(`<rect fill="%s" fill-opacity="%g" x="266" y="168" width="100" height="20" rx="6"/>`, palette.Plate, palette.PlateAlpha)
	d.add(`<text fill="#fff" font-size="10" font-weight="600" x="316" y="181.5" text-anchor="middle">Your title</text>`)

	// The transport: to the start, a frame back, play, a frame on, the time
	// and the zoom.
	d.box(ruled("i-c"), 140.5, 218.5, 351, 31, 8)
	for _, b := range [][2]float64{{150, 18}, {172, 18}, {194, 46}, {244, 18}, {420, 26}, {450, 14}, {468, 14}} {
		d.box(ruled("i-h"), b[0], 226, b[1], 16, 4)
	}
	d.add(`<path class="i-k" d="M202 230l6.5 4-6.5 4z"/>`)
	d.text("i-t", 213, 237.2, "", "Play")
	d.add(`<text class="i-t" x="274" y="237.2">00:10.4<tspan class="i-u"> / 00:21.0</tspan></text>`)

	// The inspector of a text: its words, size, place, colour and fade.
	d.box(ruled("i-c"), 500.5, 50.5, 131, 121, 8)
	d.text("i-t", 511, 66, "", "Text")
	d.box(ruled("i-w"), 510.5, 73.5, 111, 15, 4)
	d.box(ruled("i-s"), 516, 78.5, 44, 5, 2.5)
	for i, row := range []struct{ label, chosen float64 }{{20, 571}, {30, 546}} {
		y := 94 + float64(i)*18
		d.box(ruled("i-l"), 511, y+4.5, row.label, 5, 2.5)
		d.box(ruled("i-w"), 544.5, y+0.5, 77, 13, 4)
		d.box(ruled("i-c"), row.chosen+0.5, y+2.5, 24, 9, 3)
	}
	d.box(ruled("i-l"), 511, 135.5, 24, 5, 2.5)
	for i, c := range artSwatches {
		paint := tinted(c)
		if i == 0 {
			paint = ruled("i-e") // white, which needs an edge on a white panel
		}
		d.dot(paint, 550+float64(i)*14, 138, 4.5)
	}
	d.dot(ruled("i-r"), 550, 138, 7.25)
	d.box(ruled("i-l"), 511, 154.5, 22, 5, 2.5)
	d.box(ruled("i-l"), 544, 155.5, 62, 3, 1.5)
	d.box(ruled("i-a"), 544, 155.5, 22, 3, 1.5)
	d.dot(ruled("i-g"), 566, 157, 3.75)

	// The mixer: a volume and a mute for each track that sounds.
	d.box(ruled("i-c"), 500.5, 180.5, 131, 69, 8)
	d.text("i-t", 511, 196, "", "Audio mixer")
	for i, row := range []struct{ label, level float64 }{{30, 28}, {18, 24}, {20, 15}} {
		y := 208 + float64(i)*14
		d.box(ruled("i-l"), 511, y-2.5, row.label, 5, 2.5)
		d.box(ruled("i-l"), 548, y-1.5, 50, 3, 1.5)
		d.box(ruled("i-a"), 548, y-1.5, row.level, 3, 1.5)
		d.dot(ruled("i-g"), 548+row.level, y, 3.5)
		d.box(ruled("i-h"), 606, y-5, 16, 10, 3)
	}

	// The timeline: the ruler, the four tracks and the playhead.
	d.box(ruled("i-c"), 8.5, 258.5, 623, 153, 8)
	var ticks strings.Builder
	for half := 0; half <= 44; half++ { // a tick each half second, a longer one each two
		x := lanes + float64(half)*perSec/2
		if half%4 == 0 {
			fmt.Fprintf(&ticks, "M%g 269v6", x)
		} else {
			fmt.Fprintf(&ticks, "M%g 272v3", x)
		}
	}
	d.add(`<path class="i-x" d="%s"/>`, ticks.String())
	for sec := 0; sec <= 20; sec += 4 {
		d.text("i-u", lanes+float64(sec)*perSec+4, 268, "", fmt.Sprintf("0:%02d", sec))
	}
	type clip struct {
		name          string
		start, length float64 // seconds
		selected      bool
	}
	for i, lane := range []struct {
		name, color string
		clips       []clip
	}{
		{"Video", palette.ClipVideo, []clip{{name: "holiday.mp4", length: 15}, {name: "forest.jpg", start: 15, length: 5}}},
		{"Audio", palette.ClipAudio, []clip{{name: "voice-over.wav", length: 9}}},
		{"Music", palette.ClipMusic, []clip{{name: "soundtrack.wav", length: 21}}},
		{"Text", palette.ClipText, []clip{{name: "Opening", start: 1.5, length: 3}, {name: "Your title", start: 8, length: 3.4, selected: true}}},
	} {
		y := laneTop + float64(i)*laneGap
		d.dot(tinted(lane.color), 22, y+14, 3.5)
		d.text("i-t", 31, y+17.2, "", lane.name)
		d.box(ruled("i-b"), lanes, y, 550, 28, 5)
		for _, c := range lane.clips {
			x, w := lanes+c.start*perSec, c.length*perSec-1
			d.box(tinted(lane.color), x, y+2, w, 24, 5)
			if !c.selected {
				d.text("i-n", x+8, y+17, "", c.name)
				continue
			}
			// The selected clip: a ring around it, and at each end a handle
			// to trim it by, with a grip in the clip's colour.
			d.box(ruled("i-r"), x+0.75, y+2.75, w-1.5, 22.5, 4.25)
			d.add(`<path class="i-k" d="M%g %gh-1a5 5 0 0 0-5 5v14a5 5 0 0 0 5 5h1zM%g %gh1a5 5 0 0 1 5 5v14a5 5 0 0 1-5 5h-1z"/>`,
				x+6, y+2, x+w-6, y+2)
			d.box(tinted(lane.color), x+2.4, y+9, 1.2, 10, 0.6)
			d.box(tinted(lane.color), x+w-3.6, y+9, 1.2, 10, 0.6)
			d.text("i-n", x+11, y+17, "", c.name)
		}
	}
	// The playhead: a needle down the tracks, and its cap in the ruler.
	head := lanes + 10.4*perSec
	d.box(ruled("i-p"), head-0.75, 266, 1.5, 142, 0)
	d.add(`<path class="i-p" d="M%g 261.5h10v7.5l-5 5-5-5z"/>`, head-5)
	d.add("</svg>")
	return d.b.String()
}

// lostArt draws four tracks with nothing on them but the outline of a clip
// that is not there, under the playhead: the 404 page's picture.
func lostArt() string {
	var d drawing
	d.add(`<svg class="strip" viewBox="0 0 320 92" aria-hidden="true">`)
	for i, c := range []string{palette.ClipVideo, palette.ClipAudio, palette.ClipMusic, palette.ClipText} {
		y := 14 + float64(i)*19
		d.dot(tinted(c), 8, y+7.5, 3)
		d.box(ruled("i-c"), 20.5, y+0.5, 299, 14, 4)
	}
	d.box(ruled("i-d"), 132.5, 12.5, 76, 18, 4)
	d.box(ruled("i-p"), 159.25, 4, 1.5, 86, 0)
	d.add(`<path class="i-p" d="M154 0h12v6l-6 6-6-6z"/>`)
	d.add("</svg>")
	return d.b.String()
}

// The small marks of the pages.
const (
	// markArt is the site's icon (assets/icon.svg), beside its name.
	markArt = `<svg viewBox="0 0 32 32" width="22" height="22" aria-hidden="true"><rect width="32" height="32" rx="7" fill="` + palette.ClipVideo + `"/><path d="M12 9l12 7-12 7z" fill="#fff"/></svg>`
	// themeArt is a disc half in light and half in shade.
	themeArt = `<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><circle cx="8" cy="8" r="6.25" fill="none" stroke="currentColor" stroke-width="1.5"/><path d="M8 1.75a6.25 6.25 0 0 1 0 12.5z" fill="currentColor"/></svg>`
	// dropArt is an arrow into a tray.
	dropArt = `<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 4v10m-4-4 4 4 4-4M5 16v2a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-2"/></svg>`
	// checkArt is a tick.
	checkArt = `<svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m3.5 8.5 3 3 6-7"/></svg>`
)
