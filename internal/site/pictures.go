package site

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
)

// The pictures of the site are drawn here, so that building it needs no
// image file and no tool: the icon at the sizes a browser asks for, and the
// card shown where a link to the site is shared.

var (
	blue  = color.NRGBA{0x25, 0x63, 0xeb, 0xff}
	white = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	night = color.NRGBA{0x0f, 0x12, 0x18, 0xff}
	slate = color.NRGBA{0x18, 0x1d, 0x27, 0xff}
	mist  = color.NRGBA{0x9a, 0xa4, 0xb2, 0xff}
	snow  = color.NRGBA{0xe8, 0xeb, 0xf0, 0xff}
	// The colors of the four tracks, as the editor draws them.
	lanes = []color.NRGBA{{0x25, 0x63, 0xeb, 0xff}, {0x15, 0x80, 0x3d, 0xff}, {0x7c, 0x3a, 0xed, 0xff}, {0xb4, 0x53, 0x09, 0xff}}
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

// triangle is the figure between three points.
func triangle(ax, ay, bx, by, cx, cy float64) shape {
	side := func(px, py, qx, qy, x, y float64) float64 { return (qx-px)*(y-py) - (qy-py)*(x-px) }
	return shape{min(ax, bx, cx), min(ay, by, cy), max(ax, bx, cx), max(ay, by, cy), func(x, y float64) bool {
		d1, d2, d3 := side(ax, ay, bx, by, x, y), side(bx, by, cx, cy, x, y), side(cx, cy, ax, ay, x, y)
		return (d1 >= 0 && d2 >= 0 && d3 >= 0) || (d1 <= 0 && d2 <= 0 && d3 <= 0)
	}}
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

// mark draws the site's mark, a play triangle on a blue tile, into the
// square of side size at (x0, y0). The tile's corners are rounded by the
// fraction round of its side: none for the icon a phone rounds itself.
func mark(img *image.NRGBA, x0, y0, size, round float64) {
	u := size / 32 // the mark is designed on a grid of 32, as assets/icon.svg
	fill(img, roundRect(x0, y0, x0+size, y0+size, round*size), blue)
	fill(img, triangle(x0+12*u, y0+9*u, x0+24*u, y0+16*u, x0+12*u, y0+23*u), white)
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
		b, err := iconPNG(size, 7.0/32)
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
// its four tracks.
func card() ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, cardW, cardH))
	for i := range img.Pix {
		img.Pix[i] = []uint8{night.R, night.G, night.B, 0xff}[i%4]
	}
	mark(img, 90, 110, 200, 7.0/32)
	for _, line := range []struct {
		y, dot int
		c      color.NRGBA
		text   string
	}{
		{118, 16, white, "SSVE"},
		{252, 5, snow, "SUPER SIMPLE VIDEO EDITOR"},
		{310, 3, mist, "EDIT IN YOUR BROWSER. NOTHING IS UPLOADED."},
	} {
		end, err := write(img, 340, line.y, line.dot, line.c, line.text)
		if err != nil {
			return nil, err
		}
		if end > cardW-60 {
			return nil, fmt.Errorf("site: %q does not fit the card", line.text)
		}
	}
	// A timeline: a panel, and on each of the four tracks its clips, as
	// [start, end) in sixtieths of the panel's width.
	const left, top, width, lane, gap = 90.0, 392.0, 1020.0, 30.0, 12.0
	fill(img, roundRect(left-24, top-24, left+width+24, top+4*lane+3*gap+24, 18), slate)
	clips := [][][2]float64{{{0, 22}, {23, 41}, {42, 60}}, {{0, 22}, {30, 52}}, {{4, 58}}, {{8, 20}, {44, 56}}}
	for i, track := range clips {
		y := top + float64(i)*(lane+gap)
		for _, c := range track {
			fill(img, roundRect(left+c[0]*width/60, y, left+c[1]*width/60, y+lane, 6), lanes[i])
		}
	}
	fill(img, roundRect(left+26*width/60-2, top-14, left+26*width/60+2, top+4*lane+3*gap+14, 2), white) // the playhead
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
