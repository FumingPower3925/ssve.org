package site

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func decode(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func rgba(img image.Image, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

func TestFaviconIsAnIconFile(t *testing.T) {
	ico, _, _, err := pictures()
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint16(ico[0:]) != 0 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		t.Fatalf("not an icon file: % x", ico[:6])
	}
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	if n != len(icoSizes) {
		t.Fatalf("%d images, want %d", n, len(icoSizes))
	}
	end := 6 + 16*n
	for i := range n {
		e := ico[6+16*i:]
		size, offset := int(binary.LittleEndian.Uint32(e[8:])), int(binary.LittleEndian.Uint32(e[12:]))
		if int(e[0]) != icoSizes[i] || int(e[1]) != icoSizes[i] || binary.LittleEndian.Uint16(e[4:]) != 1 || binary.LittleEndian.Uint16(e[6:]) != 32 {
			t.Errorf("entry %d: % x", i, e[:16])
		}
		if offset != end || offset+size > len(ico) {
			t.Fatalf("entry %d: image at %d (%d bytes) in a file of %d; the last ended at %d", i, offset, size, len(ico), end)
		}
		end = offset + size
		img := decode(t, ico[offset:end])
		if b := img.Bounds(); b.Dx() != icoSizes[i] || b.Dy() != icoSizes[i] {
			t.Errorf("entry %d is %v", i, b)
		}
		// Blue inside, see-through at the rounded corner, white in the triangle.
		s := icoSizes[i]
		if c := rgba(img, s/8, s/2); c != blue {
			t.Errorf("entry %d: left of the triangle is %v", i, c)
		}
		if c := rgba(img, 0, 0); c.A != 0 {
			t.Errorf("entry %d: the corner is %v", i, c)
		}
		if c := rgba(img, s/2, s/2); c != white {
			t.Errorf("entry %d: the middle is %v", i, c)
		}
	}
	if end != len(ico) {
		t.Errorf("%d bytes after the last image", len(ico)-end)
	}
}

func TestTouchIconFillsItsSquare(t *testing.T) {
	_, touch, _, err := pictures()
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, touch)
	if b := img.Bounds(); b.Dx() != 180 || b.Dy() != 180 {
		t.Fatalf("size %v", b)
	}
	for _, p := range [][2]int{{0, 0}, {179, 0}, {0, 179}, {179, 179}} {
		if c := rgba(img, p[0], p[1]); c != blue {
			t.Errorf("corner %v is %v: a phone shows black where an icon is see-through", p, c)
		}
	}
	if c := rgba(img, 90, 90); c != white {
		t.Errorf("the middle is %v", c)
	}
}

func TestCard(t *testing.T) {
	_, _, og, err := pictures()
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, og)
	if b := img.Bounds(); b.Dx() != 1200 || b.Dy() != 630 {
		t.Fatalf("size %v, want 1200x630", b)
	}
	if c := rgba(img, 5, 5); c != night {
		t.Errorf("the background is %v", c)
	}
	if c := rgba(img, 100, 210); c != blue { // the mark
		t.Errorf("the mark is %v", c)
	}
	seen := map[color.NRGBA]bool{}
	for y := range 630 {
		for x := range 1200 {
			seen[rgba(img, x, y)] = true
		}
	}
	for _, c := range append([]color.NRGBA{white, snow, mist, slate}, lanes...) {
		if !seen[c] {
			t.Errorf("nothing on the card is %v", c)
		}
	}
	if len(og) > 100<<10 {
		t.Errorf("og.png is %d bytes", len(og))
	}
	again, _ := card()
	if !bytes.Equal(og, again) {
		t.Error("the card is not drawn the same twice")
	}
}

func TestWriteRefusesWhatItCannotDraw(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 16))
	if _, err := write(img, 0, 0, 1, white, "é"); err == nil {
		t.Error("a letter with no glyph was drawn")
	}
	end, err := write(img, 2, 1, 2, white, "A.")
	if err != nil || end != 2+2*6*2 {
		t.Fatalf("end %d, %v", end, err)
	}
	if rgba(img, 2+2*2, 1) != white || rgba(img, 2, 1).A != 0 { // the top of the A: " ### "
		t.Error("the A is not where it should be")
	}
}

func TestShapes(t *testing.T) {
	r := roundRect(0, 0, 10, 10, 3)
	for p, want := range map[[2]float64]bool{{5, 5}: true, {0.2, 0.2}: false, {1.5, 1.5}: true, {9.9, 5}: true, {10, 5}: false, {-1, 5}: false} {
		if got := r.in(p[0], p[1]); got != want {
			t.Errorf("roundRect%v = %v", p, got)
		}
	}
	if r.x0 != 0 || r.y1 != 10 {
		t.Errorf("roundRect lies in %v", r)
	}
	tri := triangle(0, 0, 10, 5, 0, 10)
	if tri.x0 != 0 || tri.x1 != 10 || tri.y0 != 0 || tri.y1 != 10 {
		t.Errorf("triangle lies in %v, %v, %v, %v", tri.x0, tri.y0, tri.x1, tri.y1)
	}
	for p, want := range map[[2]float64]bool{{1, 5}: true, {9, 5}: true, {9, 1}: false, {-1, 5}: false} {
		if got := tri.in(p[0], p[1]); got != want {
			t.Errorf("triangle%v = %v", p, got)
		}
	}
}
