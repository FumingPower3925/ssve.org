package editor

import (
	"math"
	"slices"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// What the host may tell of a file. A waveform has a loudness for each
// stretch of the file, some tens of them to the second; a picture of it is
// small, for a card of the media list.
const (
	MaxPeaks    = 1 << 20 // loudnesses in a waveform
	MaxPeakRate = 1000    // of them to the second
	MaxThumb    = 320     // width and height of a small picture, in pixels
)

// Extra is what the host found in the file of an asset, for the view to
// draw. None of it is in the project: it is found again in the file each
// time the file is added.
type Extra struct {
	// Peaks is the waveform of the file's sound: how loud each stretch of it
	// is at its loudest, from 0 to 255, PeakRate stretches to the second.
	Peaks    []byte
	PeakRate float64
	// Silent says that the file was read and has no sound in it, as a video
	// taken without a microphone.
	Silent bool
	// Picture is a small picture of the file, nil when there is none.
	Picture *Thumb
}

// Thumb is a small picture: a frame of a video, or an image made small.
type Thumb struct {
	W, H int
	// RGBA holds the pixels, row after row, four bytes each: red, green,
	// blue and how opaque.
	RGBA []byte
}

// Extra is what is known of the file of an asset. ok is false when nothing
// is: the host has not read the file, or does not have it.
func (c *Controller) Extra(assetID string) (Extra, bool) {
	x := c.extras[assetID]
	if x == nil {
		return Extra{}, false
	}
	return *x, true
}

// extra is the note kept of an asset's file, made on first use. ok is false
// for an asset the project does not have.
func (c *Controller) extra(assetID string) (*Extra, bool) {
	if _, ok := c.ed.Project().Asset(assetID); !ok {
		return nil, false
	}
	x := c.extras[assetID]
	if x == nil {
		x = &Extra{}
		c.extras[assetID] = x
	}
	return x, true
}

// SetWaveform takes the waveform the host found in the file of an asset:
// perSecond loudnesses to the second, each from 0 to 255. No loudness at
// all says that the file has no sound. It reports whether it was taken.
func (c *Controller) SetWaveform(assetID string, peaks []byte, perSecond float64) bool {
	defer c.flush()
	if len(peaks) > MaxPeaks || len(peaks) > 0 && (math.IsNaN(perSecond) || perSecond <= 0 || perSecond > MaxPeakRate) {
		return false
	}
	x, ok := c.extra(assetID)
	if !ok {
		return false
	}
	x.Peaks, x.PeakRate, x.Silent = slices.Clone(peaks), perSecond, len(peaks) == 0
	c.touch(ChangedList)
	return true
}

// SetThumb takes the small picture the host made of the file of an asset:
// w by h pixels of four bytes each. It reports whether it was taken.
func (c *Controller) SetThumb(assetID string, w, h int, rgba []byte) bool {
	defer c.flush()
	if w < 1 || h < 1 || w > MaxThumb || h > MaxThumb || len(rgba) != w*h*4 {
		return false
	}
	x, ok := c.extra(assetID)
	if !ok {
		return false
	}
	x.Picture = &Thumb{W: w, H: h, RGBA: slices.Clone(rgba)}
	c.touch(ChangedList)
	return true
}

// Loudness is how loud the sound of an asset is at its loudest between two
// times of its file, from 0 to 1. ok is false while its waveform is not
// known, and for a file with no sound.
func (x Extra) Loudness(from, to timeline.Us) (level float32, ok bool) {
	if len(x.Peaks) == 0 || x.PeakRate <= 0 {
		return 0, false
	}
	i := int(float64(max(0, from)) * x.PeakRate / float64(timeline.Second))
	j := int(math.Ceil(float64(max(0, to)) * x.PeakRate / float64(timeline.Second)))
	i = min(i, len(x.Peaks)-1)
	j = max(i+1, min(j, len(x.Peaks)))
	var top byte
	for _, v := range x.Peaks[i:j] {
		top = max(top, v)
	}
	return float32(top) / 255, true
}

// MediaFilter is which kinds of media the list shows.
type MediaFilter int

// The filters, in the order the list offers them.
const (
	FilterAll MediaFilter = iota
	FilterVideo
	FilterImage
	FilterAudio
)

// MediaFilters names the filters on offer.
func MediaFilters() []string { return []string{"All", "Video", "Image", "Audio"} }

// MediaFilter is the filter of the media list.
func (c *Controller) MediaFilter() MediaFilter { return c.filter }

// SetMediaFilter has the media list show one kind of media, or all.
func (c *Controller) SetMediaFilter(f MediaFilter) {
	defer c.flush()
	if f < FilterAll || f > FilterAudio || f == c.filter {
		return
	}
	c.filter = f
	c.touch(ChangedList)
}

// MediaQuery is what the media list is searched for.
func (c *Controller) MediaQuery() string { return c.query }

// SetMediaQuery has the media list show only the files whose names hold
// some words, whatever their case. No words show them all.
func (c *Controller) SetMediaQuery(q string) {
	defer c.flush()
	if q == c.query {
		return
	}
	c.query = q
	c.touch(ChangedList)
}

// Listed is the media the list shows: the assets of the project that the
// filter lets through and whose names hold what is searched for.
func (c *Controller) Listed() []timeline.Asset {
	words := strings.Fields(strings.ToLower(c.query))
	var out []timeline.Asset
	for _, a := range c.Project().Assets {
		switch c.filter {
		case FilterVideo:
			if a.Kind != timeline.AssetVideo {
				continue
			}
		case FilterImage:
			if a.Kind != timeline.AssetImage {
				continue
			}
		case FilterAudio:
			if a.Kind != timeline.AssetAudio {
				continue
			}
		}
		name, has := strings.ToLower(a.Name), true
		for _, w := range words {
			has = has && strings.Contains(name, w)
		}
		if has {
			out = append(out, a)
		}
	}
	return out
}

// Badge names what an asset is, as the media list marks it: VIDEO, IMAGE,
// MUSIC, or AUDIO for any other sound.
func Badge(a timeline.Asset) string {
	switch {
	case a.Kind == timeline.AssetVideo:
		return "VIDEO"
	case a.Kind == timeline.AssetImage:
		return "IMAGE"
	case a.Music:
		return "MUSIC"
	}
	return "AUDIO"
}
