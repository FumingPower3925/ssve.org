package site

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"strings"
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
		// The tile above the strip of film, see-through at its rounded
		// corner; the ink of the strip's left half; and the tile again in
		// the cut between the halves.
		s := icoSizes[i]
		if c := rgba(img, s/2, s/8); c != tile {
			t.Errorf("entry %d: above the strip is %v", i, c)
		}
		if c := rgba(img, 0, 0); c.A != 0 {
			t.Errorf("entry %d: the corner is %v", i, c)
		}
		if c := rgba(img, s*9/32, s/2); c != ink {
			t.Errorf("entry %d: the strip is %v", i, c)
		}
		if c := rgba(img, s/2-1, s/2); c != tile {
			t.Errorf("entry %d: the cut is %v", i, c)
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
		if c := rgba(img, p[0], p[1]); c != tile {
			t.Errorf("corner %v is %v: a phone shows black where an icon is see-through", p, c)
		}
	}
	if c := rgba(img, 50, 90); c != ink {
		t.Errorf("the strip is %v", c)
	}
	if c := rgba(img, 90, 90); c != tile {
		t.Errorf("the cut is %v", c)
	}
}

// The mark is drawn from the shapes of the icon a browser fetches: the two
// halves of the strip are the path of assets/icon.svg, corner for corner.
func TestMarkIsTheIcon(t *testing.T) {
	const path = `d="M6 10h9.5l-3 12H6zM19.5 10H26v12h-9.5z"`
	if !strings.Contains(markShapes, path) || !strings.Contains(markShapes, `rx="6"`) || markRound != 6.0/32 {
		t.Fatalf("the mark is no longer %s on a tile rounded by 6 of 32: draw the pictures anew", path)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 320, 320))
	mark(img, 0, 0, 320, markRound)
	// Each corner of the path, a little way inside the half it belongs to.
	for _, p := range [][2]int{{7, 11}, {14, 11}, {11, 21}, {7, 21}, {20, 11}, {25, 11}, {25, 21}, {18, 21}} {
		if c := rgba(img, p[0]*10, p[1]*10); c != ink {
			t.Errorf("(%d, %d) of the mark is %v", p[0], p[1], c)
		}
	}
	// And a little way outside: above and under the strip, at its ends, and
	// along the slant of the cut.
	for _, p := range [][2]int{{16, 9}, {16, 23}, {5, 16}, {27, 16}, {17, 11}, {16, 16}, {15, 21}} {
		if c := rgba(img, p[0]*10, p[1]*10); c != tile {
			t.Errorf("(%d, %d) of the mark is %v", p[0], p[1], c)
		}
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
	if c := rgba(img, 100, 210); c != tile { // the mark
		t.Errorf("the mark is %v", c)
	}
	seen := map[color.NRGBA]bool{}
	for y := range 630 {
		for x := range 1200 {
			seen[rgba(img, x, y)] = true
		}
	}
	for _, c := range append([]color.NRGBA{ink, snow, mist, panel, hair, flame}, lanes...) {
		if !seen[c] {
			t.Errorf("nothing on the card is %v", c)
		}
	}
	// The four kinds of track, one colour each.
	if len(lanes) != 4 || lanes[0] == lanes[1] || lanes[1] == lanes[2] || lanes[2] == lanes[3] {
		t.Errorf("the tracks of the card are %v", lanes)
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
	if _, err := write(img, 0, 0, 1, snow, "é"); err == nil {
		t.Error("a letter with no glyph was drawn")
	}
	end, err := write(img, 2, 1, 2, snow, "A.")
	if err != nil || end != 2+2*6*2 {
		t.Fatalf("end %d, %v", end, err)
	}
	if rgba(img, 2+2*2, 1) != snow || rgba(img, 2, 1).A != 0 { // the top of the A: " ### "
		t.Error("the A is not where it should be")
	}
}

// A colour the palette does not have is painted as nothing, which the
// tests of the pictures do not let pass; its own are painted in full.
func TestTone(t *testing.T) {
	if c := tone("#102030"); c != (color.NRGBA{0x10, 0x20, 0x30, 0xff}) {
		t.Errorf("tone(#102030) = %v", c)
	}
	if c := tone("no colour"); c.A != 0 {
		t.Errorf("tone of no colour = %v", c)
	}
	for name, c := range map[string]color.NRGBA{"tile": tile, "ink": ink, "night": night, "panel": panel, "hair": hair, "mist": mist, "snow": snow, "flame": flame} {
		if c.A != 0xff {
			t.Errorf("%s is %v", name, c)
		}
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
	// A figure of four corners, one side at a slant; its points may go
	// around either way.
	around := [4][2]float64{{0, 0}, {10, 0}, {7, 10}, {0, 10}}
	back := [4][2]float64{around[3], around[2], around[1], around[0]}
	for _, q := range []shape{quad(around), quad(back)} {
		if q.x0 != 0 || q.x1 != 10 || q.y0 != 0 || q.y1 != 10 {
			t.Errorf("quad lies in %v, %v, %v, %v", q.x0, q.y0, q.x1, q.y1)
		}
		for p, want := range map[[2]float64]bool{{1, 5}: true, {9, 1}: true, {8, 5}: true, {9, 5}: false, {9, 9}: false, {7.2, 9}: true, {-1, 5}: false, {5, 11}: false} {
			if got := q.in(p[0], p[1]); got != want {
				t.Errorf("quad%v = %v", p, got)
			}
		}
	}
}
