package export

import (
	"errors"
	"math"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

func TestPresetBitratesAcrossFormats(t *testing.T) {
	for _, tc := range []struct {
		name         string
		w, h         int
		compact, web int
		high         int
	}{
		{"1080p", 1920, 1080, 3732480, 7464960, 13685760},
		{"720p", 1280, 720, 1658880, 3317760, 6082560},
		{"9:16", 1080, 1920, 3732480, 7464960, 13685760},
		{"4:5", 1080, 1350, 2624400, 5248800, 9622800},
		{"1:1", 1080, 1080, 2099520, 4199040, 7698240},
	} {
		c, w, h := Compact.VideoBitrate(tc.w, tc.h, 30), Web.VideoBitrate(tc.w, tc.h, 30), High.VideoBitrate(tc.w, tc.h, 30)
		if c != tc.compact || w != tc.web || h != tc.high {
			t.Errorf("%s: compact %d, web %d, high %d; want %d, %d, %d", tc.name, c, w, h, tc.compact, tc.web, tc.high)
		}
		if r := float64(c) / float64(w); math.Abs(r-0.5) > 0.01 {
			t.Errorf("%s: compact is %.2f of web, want about a half", tc.name, r)
		}
		if r := float64(h) / float64(w); r < 1.8 || r > 2 {
			t.Errorf("%s: high is %.2f of web, want 1.8 to 2", tc.name, r)
		}
	}
}

func TestPresetFloorAndInvalid(t *testing.T) {
	for _, p := range Presets() {
		if got := p.VideoBitrate(64, 64, 1); got != MinVideoBitrate {
			t.Errorf("%s: a tiny video gets %d, want the floor %d", p, got, MinVideoBitrate)
		}
		for _, bad := range [][3]float64{{0, 10, 30}, {10, 0, 30}, {10, 10, 0}, {-1, 10, 30}, {10, 10, math.NaN()}, {10, 10, math.Inf(1)}} {
			if got := p.VideoBitrate(int(bad[0]), int(bad[1]), bad[2]); got != MinVideoBitrate {
				t.Errorf("%s %v: %d, want the floor", p, bad, got)
			}
		}
	}
	// A preset that is not one is the balanced one, and ParsePreset refuses it.
	if Preset("x").BitsPerPixel() != Web.BitsPerPixel() || Preset("x").SoundBitrate() != Web.SoundBitrate() {
		t.Error("an unknown preset is not the balanced one")
	}
}

func TestParsePreset(t *testing.T) {
	for in, want := range map[string]Preset{"": Web, "compact": Compact, "web": Web, "high": High} {
		if got, err := ParsePreset(in); err != nil || got != want {
			t.Errorf("ParsePreset(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"standard", "HIGH", " web", "ultra"} {
		if _, err := ParsePreset(in); !errors.Is(err, ErrPreset) {
			t.Errorf("ParsePreset(%q): %v", in, err)
		}
	}
	if len(Presets()) != 3 || Presets()[0] != Compact || Presets()[2] != High {
		t.Errorf("presets %v", Presets())
	}
}

func TestPresetSizesGrow(t *testing.T) {
	d := 10 * timeline.Second
	c, w, h := Compact.Bytes(1280, 720, 30, d, true), Web.Bytes(1280, 720, 30, d, true), High.Bytes(1280, 720, 30, d, true)
	if c >= w || w >= h {
		t.Errorf("sizes %d, %d, %d do not grow with the preset", c, w, h)
	}
	if want := int64((3317760 + 128000) * 10 / 8); w != want {
		t.Errorf("web, 10 s with sound: %d, want %d", w, want)
	}
	if silent := Web.Bytes(1280, 720, 30, d, false); silent != int64(3317760*10/8) || silent >= w {
		t.Errorf("without sound: %d", silent)
	}
	if Compact.SoundBitrate() >= Web.SoundBitrate() || Web.SoundBitrate() >= High.SoundBitrate() {
		t.Error("sound bitrates do not grow with the preset")
	}
}

func TestGIFSize(t *testing.T) {
	for _, tc := range []struct{ w, h, gw, gh int }{
		{1920, 1080, 480, 270},
		{1280, 720, 480, 270},
		{1080, 1920, 480, 852},
		{1080, 1350, 480, 600},
		{1080, 1080, 480, 480},
		{320, 240, 320, 240},
		{321, 241, 320, 240},
		{4, 2, 4, 2},
		{0, 10, 2, 2},
	} {
		if gw, gh := GIFSize(tc.w, tc.h); gw != tc.gw || gh != tc.gh {
			t.Errorf("GIFSize(%d, %d) = %d × %d, want %d × %d", tc.w, tc.h, gw, gh, tc.gw, tc.gh)
		}
	}
}

func TestGIFFrames(t *testing.T) {
	for _, tc := range []struct {
		d    timeline.Us
		n    int
		want error
	}{
		{0, 0, ErrEmpty},
		{-1, 0, ErrEmpty},
		{1, 1, nil},
		{timeline.Second, GIFFPS, nil},
		{2500 * timeline.Millisecond, 25, nil},
		{GIFMaxDuration, 30 * GIFFPS, nil},
		{GIFMaxDuration + 1, 0, ErrGIFTooLong},
		{2 * 60 * timeline.Second, 0, ErrGIFTooLong},
	} {
		n, err := GIFFrames(tc.d)
		if n != tc.n || !errors.Is(err, tc.want) {
			t.Errorf("GIFFrames(%d) = %d, %v; want %d, %v", tc.d, n, err, tc.n, tc.want)
		}
	}
}
