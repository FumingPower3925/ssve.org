package site

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/FumingPower3925/ssve.org/internal/palette"
)

// The pictures of the site are drawn here, so that building it needs no
// image file and no tool: the icon at the sizes a browser asks for, and the
// card shown where a link to the site is shared. Their colours are those of
// internal/palette, in its dark look.

// tone is a colour of the palette as a picture paints it.
func tone(hex string) color.NRGBA {
	r, g, b, err := palette.RGB(hex)
	if err != nil {
		return color.NRGBA{} // see-through, which the tests of the pictures do not let pass
	}
	return color.NRGBA{r, g, b, 0xff}
}

var (
	tile  = tone(palette.MarkTile)
	ink   = tone(palette.MarkInk)
	night = tone(palette.Dark.Background)
	panel = tone(palette.Dark.Surface)
	hair  = tone(palette.Dark.Border)
	mist  = tone(palette.Dark.TextMuted)
	snow  = tone(palette.Dark.Text)
	flame = tone(palette.PlayheadDark)
	// The colours of the four kinds of track, from the top one down, as the
	// editor draws them.
	lanes = []color.NRGBA{tone(palette.ClipText), tone(palette.ClipVideo), tone(palette.ClipAudio), tone(palette.ClipMusic)}
)

// shape is a figure: the box it lies in, and whether a point is inside it.
type shape struct {
	x0, y0, x1, y1 float64
	in             func(x, y float64) bool
}

// roundRect is a rectangle with corners of radius r.
func roundRect(x0, y0, x1, y1, r float64) shape {
	return shape{x0, y0, x1, y1, func(x, y float64) bool {
		if x < x0 || x >= x1 || y < y0 || y >= y1 {
			return false
		}
		cx := min(max(x, x0+r), x1-r)
		cy := min(max(y, y0+r), y1-r)
		dx, dy := x-cx, y-cy
		return dx*dx+dy*dy <= r*r
	}}
}

// quad is the figure between four points that go around it one way, none of
// its corners turned inwards.
func quad(p [4][2]float64) shape {
	s := shape{p[0][0], p[0][1], p[0][0], p[0][1], nil}
	for _, q := range p[1:] {
		s.x0, s.y0, s.x1, s.y1 = min(s.x0, q[0]), min(s.y0, q[1]), max(s.x1, q[0]), max(s.y1, q[1])
	}
	s.in = func(x, y float64) bool {
		left, right := false, false
		for i, a := range p {
			b := p[(i+1)%len(p)]
			switch d := (b[0]-a[0])*(y-a[1]) - (b[1]-a[1])*(x-a[0]); {
			case d > 0:
				left = true
			case d < 0:
				right = true
			}
		}
		return !left || !right // on one side of every edge: inside
	}
	return s
}

// fill paints a figure over img in color c, smoothing its edge: each pixel
// is covered by as much as the figure covers of 16 points inside it.
func fill(img *image.NRGBA, s shape, c color.NRGBA) {
	const n = 4
	b := img.Bounds().Intersect(image.Rect(int(math.Floor(s.x0)), int(math.Floor(s.y0)), int(math.Ceil(s.x1)), int(math.Ceil(s.y1))))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			hit := 0
			for j := range n {
				for i := range n {
					if s.in(float64(x)+(float64(i)+0.5)/n, float64(y)+(float64(j)+0.5)/n) {
						hit++
					}
				}
			}
			if hit > 0 {
				over(img, x, y, c, float64(hit)/(n*n))
			}
		}
	}
}

// over blends color c, covering the fraction a of the pixel, onto img.
func over(img *image.NRGBA, x, y int, c color.NRGBA, a float64) {
	d := img.NRGBAAt(x, y)
	sa, da := a*float64(c.A)/255, float64(d.A)/255
	oa := sa + da*(1-sa)
	if oa == 0 {
		return
	}
	mix := func(s, d uint8) uint8 { return uint8((float64(s)*sa+float64(d)*da*(1-sa))/oa + 0.5) }
	img.SetNRGBA(x, y, color.NRGBA{mix(c.R, d.R), mix(c.G, d.G), mix(c.B, d.B), uint8(oa*255 + 0.5)})
}

// markRound is how far the corners of the mark's tile are rounded, as a
// fraction of its side.
const markRound = 6.0 / 32

// mark draws the site's mark, a strip of film cut in two at a slant on an
// amber tile, into the square of side size at (x0, y0). The tile's corners
// are rounded by the fraction round of its side: none for the icon a phone
// rounds itself.
func mark(img *image.NRGBA, x0, y0, size, round float64) {
	u := size / 32 // the mark is designed on a grid of 32, as assets/icon.svg
	fill(img, roundRect(x0, y0, x0+size, y0+size, round*size), tile)
	for _, half := range [][4][2]float64{
		{{6, 10}, {15.5, 10}, {12.5, 22}, {6, 22}},
		{{19.5, 10}, {26, 10}, {26, 22}, {16.5, 22}},
	} {
		for i := range half {
			half[i] = [2]float64{x0 + half[i][0]*u, y0 + half[i][1]*u}
		}
		fill(img, quad(half), ink)
	}
}

func encode(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, fmt.Errorf("site: %w", err)
	}
	return b.Bytes(), nil
}

// iconPNG is the mark as a PNG of side size.
func iconPNG(size int, round float64) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	mark(img, 0, 0, float64(size), round)
	return encode(img)
}

// icoSizes are the sizes in favicon.ico: a tab, a tab on a dense screen, a
// shortcut.
var icoSizes = []int{16, 32, 48}

// favicon is the mark as an ICO file holding PNG images, which every
// browser in use reads.
func favicon() ([]byte, error) {
	var images [][]byte
	for _, size := range icoSizes {
		b, err := iconPNG(size, markRound)
		if err != nil {
			return nil, err
		}
		images = append(images, b)
	}
	// ICONDIR, then one ICONDIRENTRY of 16 bytes for each image, then the images.
	out := binary.LittleEndian.AppendUint16(nil, 0)
	out = binary.LittleEndian.AppendUint16(out, 1) // an icon
	out = binary.LittleEndian.AppendUint16(out, uint16(len(images)))
	offset := 6 + 16*len(images)
	for i, b := range images {
		out = append(out, byte(icoSizes[i]), byte(icoSizes[i]), 0, 0)
		out = binary.LittleEndian.AppendUint16(out, 1)  // planes
		out = binary.LittleEndian.AppendUint16(out, 32) // bits per pixel
		out = binary.LittleEndian.AppendUint32(out, uint32(len(b)))
		out = binary.LittleEndian.AppendUint32(out, uint32(offset))
		offset += len(b)
	}
	for _, b := range images {
		out = append(out, b...)
	}
	return out, nil
}

// glyphs is a 5×7 alphabet: seven rows for each letter, the left dot of a
// row in bit 4.
var glyphs = map[rune][7]uint8{
	'A': {0x0e, 0x11, 0x11, 0x1f, 0x11, 0x11, 0x11}, 'B': {0x1e, 0x11, 0x11, 0x1e, 0x11, 0x11, 0x1e},
	'C': {0x0e, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0e}, 'D': {0x1e, 0x11, 0x11, 0x11, 0x11, 0x11, 0x1e},
	'E': {0x1f, 0x10, 0x10, 0x1e, 0x10, 0x10, 0x1f}, 'F': {0x1f, 0x10, 0x10, 0x1e, 0x10, 0x10, 0x10},
	'G': {0x0e, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0f}, 'H': {0x11, 0x11, 0x11, 0x1f, 0x11, 0x11, 0x11},
	'I': {0x0e, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0e}, 'J': {0x07, 0x02, 0x02, 0x02, 0x02, 0x12, 0x0c},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11}, 'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1f},
	'M': {0x11, 0x1b, 0x15, 0x15, 0x11, 0x11, 0x11}, 'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0e, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0e}, 'P': {0x1e, 0x11, 0x11, 0x1e, 0x10, 0x10, 0x10},
	'Q': {0x0e, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0d}, 'R': {0x1e, 0x11, 0x11, 0x1e, 0x14, 0x12, 0x11},
	'S': {0x0f, 0x10, 0x10, 0x0e, 0x01, 0x01, 0x1e}, 'T': {0x1f, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0e}, 'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0a, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x15, 0x0a}, 'X': {0x11, 0x11, 0x0a, 0x04, 0x0a, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0a, 0x04, 0x04, 0x04, 0x04}, 'Z': {0x1f, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1f},
	'.': {0, 0, 0, 0, 0, 0x0c, 0x0c}, ',': {0, 0, 0, 0, 0x0c, 0x04, 0x08}, '-': {0, 0, 0, 0x1f, 0, 0, 0},
	' ': {},
}

// write draws text in the 5×7 alphabet with dots of side dot, its top left
// corner at (x, y), and returns where it ends. A letter the alphabet lacks
// is an error: the card must not silently lose one.
func write(img *image.NRGBA, x, y, dot int, c color.NRGBA, text string) (int, error) {
	for _, ch := range text {
		rows, ok := glyphs[ch]
		if !ok {
			return x, fmt.Errorf("site: no glyph for %q", ch)
		}
		for row, bits := range rows {
			for col := range 5 {
				if bits&(0x10>>col) == 0 {
					continue
				}
				for dy := range dot {
					for dx := range dot {
						img.SetNRGBA(x+col*dot+dx, y+row*dot+dy, c)
					}
				}
			}
		}
		x += 6 * dot
	}
	return x, nil
}

// Size of the card shown with a shared link, as Open Graph recommends.
const (
	cardW = 1200
	cardH = 630
)

// card is og.png: the mark, the name, what the site is, and a timeline with
// the four kinds of track.
func card() ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, cardW, cardH))
	for i := range img.Pix {
		img.Pix[i] = []uint8{night.R, night.G, night.B, 0xff}[i%4]
	}
	mark(img, 90, 104, 176, markRound)
	for _, line := range []struct {
		y, dot int
		c      color.NRGBA
		text   string
	}{
		{104, 16, snow, "SSVE"},
		{236, 5, snow, "SUPER SIMPLE VIDEO EDITOR"},
		{290, 3, mist, "A CUTTING ROOM IN YOUR BROWSER. NO UPLOADS."},
	} {
		end, err := write(img, 310, line.y, line.dot, line.c, line.text)
		if err != nil {
			return nil, err
		}
		if end > cardW-60 {
			return nil, fmt.Errorf("site: %q does not fit the card", line.text)
		}
	}
	// A timeline: a panel with a hairline around it and, on each of the
	// four tracks, its clips as [start, end) in sixtieths of its width.
	const left, top, width, lane, gap, pad = 114.0, 394.0, 972.0, 30.0, 10.0, 24.0
	bottom := top + 4*lane + 3*gap
	fill(img, roundRect(left-pad-1, top-pad-1, left+width+pad+1, bottom+pad+1, 9), hair)
	fill(img, roundRect(left-pad, top-pad, left+width+pad, bottom+pad, 8), panel)
	clips := [][][2]float64{{{8, 20}, {44, 56}}, {{0, 22}, {23, 41}, {42, 60}}, {{0, 22}, {30, 52}}, {{4, 58}}}
	for i, track := range clips {
		y := top + float64(i)*(lane+gap)
		for _, c := range track {
			fill(img, roundRect(left+c[0]*width/60, y, left+c[1]*width/60, y+lane, 4), lanes[i])
		}
	}
	at := left + 26*width/60 // the playhead, with its handle above the tracks
	fill(img, roundRect(at-1.5, top-pad+6, at+1.5, bottom+pad-6, 0), flame)
	fill(img, quad([4][2]float64{{at - 8, top - pad + 2}, {at + 8, top - pad + 2}, {at + 8, top - pad + 10}, {at, top - pad + 20}}), flame)
	fill(img, quad([4][2]float64{{at - 8, top - pad + 2}, {at, top - pad + 2}, {at, top - pad + 20}, {at - 8, top - pad + 10}}), flame)
	return encode(img)
}

// pictures draws favicon.ico, apple-touch-icon.png and og.png.
func pictures() (ico, touch, og []byte, err error) {
	if ico, err = favicon(); err != nil {
		return nil, nil, nil, err
	}
	// A phone rounds the icon itself and shows no transparency: the tile
	// fills the square.
	if touch, err = iconPNG(180, 0); err != nil {
		return nil, nil, nil, err
	}
	if og, err = card(); err != nil {
		return nil, nil, nil, err
	}
	return ico, touch, og, nil
}
