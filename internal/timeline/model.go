// Package timeline is the pure-Go multi-track editing model: assets, tracks,
// clips, text overlays, undoable commands, JSON persistence and the frame
// composition plan for a timestamp.
package timeline

import (
	"errors"
	"fmt"
	"sort"
)

// Ms is a time in milliseconds.
type Ms int64

// TrackKind identifies one of the fixed tracks of a project.
type TrackKind string

// The four tracks, in drawing order (top to bottom).
const (
	TrackVideo TrackKind = "video" // video and image clips; original audio follows the track volume
	TrackAudio TrackKind = "audio" // extra audio clips (voice-over, effects)
	TrackMusic TrackKind = "music" // background music
	TrackText  TrackKind = "text"  // text overlays
)

// TrackKinds lists the tracks in project order.
var TrackKinds = []TrackKind{TrackVideo, TrackAudio, TrackMusic, TrackText}

// AssetKind is the media type of an asset.
type AssetKind string

// Asset kinds.
const (
	AssetVideo AssetKind = "video"
	AssetImage AssetKind = "image"
	AssetAudio AssetKind = "audio"
)

// DefaultImageDuration is the length of a clip made from an image.
const DefaultImageDuration Ms = 5000

// MinClip is the shortest a clip can be trimmed or split to.
const MinClip Ms = 100

// Errors returned by commands.
var (
	ErrNotFound     = errors.New("timeline: not found")
	ErrOverlap      = errors.New("timeline: clip overlaps another clip on its track")
	ErrWrongTrack   = errors.New("timeline: asset kind does not fit the track")
	ErrOutOfRange   = errors.New("timeline: time or length out of range")
	ErrDuplicate    = errors.New("timeline: duplicate id")
	ErrInvalidValue = errors.New("timeline: invalid value")
)

// Asset is an imported media file known to the project. Duration is the
// source length (0 for images).
type Asset struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Kind     AssetKind `json:"kind"`
	Duration Ms        `json:"duration"`
	Width    int       `json:"width,omitempty"`
	Height   int       `json:"height,omitempty"`
}

// Overlay is the text of a text-track clip.
type Overlay struct {
	Text    string  `json:"text"`
	FadeIn  Ms      `json:"fadeIn"`
	FadeOut Ms      `json:"fadeOut"`
	X       float64 `json:"x"`    // 0..1 of the frame width (centre)
	Y       float64 `json:"y"`    // 0..1 of the frame height (centre)
	Size    float64 `json:"size"` // fraction of the frame height
	Color   string  `json:"color"`
}

// Clip places a part of an asset on a track. Start is on the timeline, In is
// the offset into the source, Duration is the visible length.
type Clip struct {
	ID       string   `json:"id"`
	AssetID  string   `json:"assetId,omitempty"`
	Start    Ms       `json:"start"`
	In       Ms       `json:"in"`
	Duration Ms       `json:"duration"`
	Overlay  *Overlay `json:"overlay,omitempty"`
}

// End is where the clip stops on the timeline.
func (c Clip) End() Ms { return c.Start + c.Duration }

// Track is an ordered lane of clips.
type Track struct {
	Kind   TrackKind `json:"kind"`
	Volume float64   `json:"volume"` // 0..2, 1 is unchanged
	Muted  bool      `json:"muted"`
	Clips  []Clip    `json:"clips"`
}

// Project is the whole editable document. It is a plain value: commands
// return changed copies and never modify their receiver.
type Project struct {
	Version int     `json:"version"`
	Name    string  `json:"name"`
	Width   int     `json:"width"`
	Height  int     `json:"height"`
	FPS     int     `json:"fps"`
	NextID  int     `json:"nextId"`
	Assets  []Asset `json:"assets"`
	Tracks  []Track `json:"tracks"`
}

// New returns an empty 1280x720, 30 fps project with the four tracks.
func New(name string) Project {
	p := Project{Version: 1, Name: name, Width: 1280, Height: 720, FPS: 30, NextID: 1}
	for _, k := range TrackKinds {
		p.Tracks = append(p.Tracks, Track{Kind: k, Volume: 1, Clips: []Clip{}})
	}
	return p
}

// Clone deep-copies the project.
func (p Project) Clone() Project {
	q := p
	q.Assets = append([]Asset(nil), p.Assets...)
	q.Tracks = make([]Track, len(p.Tracks))
	for i, t := range p.Tracks {
		t.Clips = make([]Clip, len(p.Tracks[i].Clips))
		for j, c := range p.Tracks[i].Clips {
			if c.Overlay != nil {
				o := *c.Overlay
				c.Overlay = &o
			}
			t.Clips[j] = c
		}
		q.Tracks[i] = t
	}
	return q
}

// Duration is the end of the last clip of any track.
func (p Project) Duration() Ms {
	var d Ms
	for _, t := range p.Tracks {
		for _, c := range t.Clips {
			d = max(d, c.End())
		}
	}
	return d
}

// Asset finds an asset by ID.
func (p Project) Asset(id string) (Asset, bool) {
	for _, a := range p.Assets {
		if a.ID == id {
			return a, true
		}
	}
	return Asset{}, false
}

// Track returns the track of a kind.
func (p Project) Track(k TrackKind) (Track, bool) {
	i := p.trackIndex(k)
	if i < 0 {
		return Track{}, false
	}
	return p.Tracks[i], true
}

func (p Project) trackIndex(k TrackKind) int {
	for i, t := range p.Tracks {
		if t.Kind == k {
			return i
		}
	}
	return -1
}

// FindClip locates a clip by ID.
func (p Project) FindClip(id string) (TrackKind, Clip, bool) {
	for _, t := range p.Tracks {
		for _, c := range t.Clips {
			if c.ID == id {
				return t.Kind, c, true
			}
		}
	}
	return "", Clip{}, false
}

func (p Project) locate(id string) (ti, ci int) {
	for i, t := range p.Tracks {
		for j, c := range t.Clips {
			if c.ID == id {
				return i, j
			}
		}
	}
	return -1, -1
}

func (p *Project) newID(prefix string) string {
	id := fmt.Sprintf("%s%d", prefix, p.NextID)
	p.NextID++
	return id
}

// overlaps reports whether [start,end) collides with a clip of the track other than skip.
func overlaps(t Track, skip string, start, end Ms) bool {
	if t.Kind == TrackText {
		return false // overlays may stack
	}
	for _, c := range t.Clips {
		if c.ID != skip && start < c.End() && c.Start < end {
			return true
		}
	}
	return false
}

func sortClips(t *Track) {
	sort.SliceStable(t.Clips, func(i, j int) bool { return t.Clips[i].Start < t.Clips[j].Start })
}

func fits(k TrackKind, a AssetKind) bool {
	switch k {
	case TrackVideo:
		return a == AssetVideo || a == AssetImage
	case TrackAudio, TrackMusic:
		return a == AssetAudio
	}
	return false
}

// Validate checks structural invariants; Load runs it.
func (p Project) Validate() error {
	if p.Width <= 0 || p.Height <= 0 || p.FPS <= 0 {
		return fmt.Errorf("%w: frame size/fps", ErrInvalidValue)
	}
	seen := map[string]bool{}
	for _, a := range p.Assets {
		if a.ID == "" || seen[a.ID] {
			return fmt.Errorf("%w: asset %q", ErrDuplicate, a.ID)
		}
		seen[a.ID] = true
	}
	kinds := map[TrackKind]bool{}
	for _, t := range p.Tracks {
		if kinds[t.Kind] || (t.Kind != TrackVideo && t.Kind != TrackAudio && t.Kind != TrackMusic && t.Kind != TrackText) {
			return fmt.Errorf("%w: track %q", ErrInvalidValue, t.Kind)
		}
		kinds[t.Kind] = true
		if t.Volume < 0 || t.Volume > 2 {
			return fmt.Errorf("%w: volume %v", ErrInvalidValue, t.Volume)
		}
		for i, c := range t.Clips {
			if c.ID == "" || seen[c.ID] {
				return fmt.Errorf("%w: clip %q", ErrDuplicate, c.ID)
			}
			seen[c.ID] = true
			if c.Start < 0 || c.In < 0 || c.Duration <= 0 {
				return fmt.Errorf("%w: clip %q", ErrOutOfRange, c.ID)
			}
			if t.Kind == TrackText {
				if c.Overlay == nil {
					return fmt.Errorf("%w: text clip %q has no overlay", ErrInvalidValue, c.ID)
				}
			} else if _, ok := p.Asset(c.AssetID); !ok {
				return fmt.Errorf("%w: asset %q of clip %q", ErrNotFound, c.AssetID, c.ID)
			}
			if i > 0 && t.Kind != TrackText && t.Clips[i-1].End() > c.Start {
				return fmt.Errorf("%w: clip %q", ErrOverlap, c.ID)
			}
		}
	}
	for _, k := range TrackKinds {
		if !kinds[k] {
			return fmt.Errorf("%w: missing track %q", ErrInvalidValue, k)
		}
	}
	return nil
}
