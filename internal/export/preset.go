package export

import (
	"errors"
	"fmt"
	"math"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// Preset is how finely an MP4 is encoded: Compact for messages and quick
// sharing, Web for the balanced default, High for the crispest picture.
// The page's script (bridge.js: QUALITY) holds the same numbers; a test of
// the site reads them from there and holds the two to one another.
type Preset string

// The presets, as the page names them.
const (
	Compact Preset = "compact"
	Web     Preset = "web"
	High    Preset = "high"
)

// DefaultPreset is the one an export starts with.
const DefaultPreset = Web

// ErrPreset is returned for a name that is no preset.
var ErrPreset = errors.New("export: unknown quality preset")

// Presets lists them from the smallest file to the largest.
func Presets() []Preset { return []Preset{Compact, Web, High} }

// ParsePreset is the preset a name stands for; the empty name is the default.
func ParsePreset(name string) (Preset, error) {
	if name == "" {
		return DefaultPreset, nil
	}
	for _, p := range Presets() {
		if string(p) == name {
			return p, nil
		}
	}
	return "", fmt.Errorf("%w: %q", ErrPreset, name)
}

// MinVideoBitrate is the fewest bits a second given to any video.
const MinVideoBitrate = 300000

// BitsPerPixel is how many bits the encoder gets for each pixel of each
// frame: Web is the balanced rate, Compact about half of it, High about
// one and four fifths.
func (p Preset) BitsPerPixel() float64 {
	switch p {
	case Compact:
		return 0.06
	case High:
		return 0.22
	}
	return 0.12
}

// SoundBitrate is the bits a second of the film's sound.
func (p Preset) SoundBitrate() int {
	switch p {
	case Compact:
		return 96000
	case High:
		return 192000
	}
	return 128000
}

// VideoBitrate is the bits a second of a video of width by height at fps
// frames a second, in the preset.
func (p Preset) VideoBitrate(width, height int, fps float64) int {
	if width <= 0 || height <= 0 || fps <= 0 || math.IsNaN(fps) || math.IsInf(fps, 0) {
		return MinVideoBitrate
	}
	return max(MinVideoBitrate, int(math.Round(float64(width)*float64(height)*fps*p.BitsPerPixel())))
}

// Bytes is about how large the file of a film of length d is: its video
// and its sound, at the bitrates of the preset.
func (p Preset) Bytes(width, height int, fps float64, d timeline.Us, sound bool) int64 {
	bits := p.VideoBitrate(width, height, fps)
	if sound {
		bits += p.SoundBitrate()
	}
	return int64(math.Round(float64(d) / float64(timeline.Second) * float64(bits) / 8))
}

// The animated GIF: short, small and slow, so that a browser never
// stalls making it. bridge.js: GIF holds the same numbers.
const (
	// GIFMaxDuration is the longest timeline that becomes a GIF.
	GIFMaxDuration = 30 * timeline.Second
	// GIFFPS is the frames a second of a GIF.
	GIFFPS = 10
	// GIFMaxWidth is the widest a GIF is drawn; a narrower film keeps its size.
	GIFMaxWidth = 480
)

// ErrGIFTooLong is returned for a film above GIFMaxDuration.
var ErrGIFTooLong = errors.New("export: a GIF can be at most thirty seconds long")

// GIFSize is the size of the GIF of a film of width by height: at most
// GIFMaxWidth wide, in the shape of the film, each side even.
func GIFSize(width, height int) (w, h int) {
	if width <= 0 || height <= 0 {
		return 2, 2
	}
	if width > GIFMaxWidth {
		height = int(math.Round(float64(height) * GIFMaxWidth / float64(width)))
		width = GIFMaxWidth
	}
	return max(2, width&^1), max(2, height&^1)
}

// GIFFrames is how many frames the GIF of a film of length d has, and
// ErrEmpty or ErrGIFTooLong where it has none.
func GIFFrames(d timeline.Us) (int, error) {
	switch {
	case d <= 0:
		return 0, ErrEmpty
	case d > GIFMaxDuration:
		return 0, ErrGIFTooLong
	}
	return max(1, int(math.Ceil(float64(d)/float64(timeline.Second)*GIFFPS))), nil
}
