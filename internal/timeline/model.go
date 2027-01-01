// Package timeline is the pure-Go multi-track editing model: assets, tracks,
// clips, text overlays, undoable commands, validation and the frame
// composition plan for a timestamp. It imports nothing outside the standard
// library and does no I/O; internal/project reads and writes it as JSON.
//
// Every time and length is a whole number of microseconds (Us), and the frame
// rate is a rational (FPSNum/FPSDen), so frame times are exact for 30000/1001
// as much as for 30.
package timeline

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

// Us is a time or a length in microseconds.
type Us int64

// Common lengths.
const (
	Millisecond Us = 1000
	Second      Us = 1_000_000
)

// SchemaVersion is the version of the project format this package describes,
// and OldestVersion the oldest one whose files are still read: a file of
// version 1 is a project of version 2 that uses none of what version 2 added
// (fades and mutes of clips, the sound of a video on an audio track, a film
// without an audio or a music track). The optional members of a clip that
// later commits added (speed, freeze, transform, color, transition, gain, solo) are omitted when
// unused, so they do not change the format: a file without them is the same
// project in either version.
const (
	SchemaVersion = 2
	OldestVersion = 1
)

// TrackKind says what a track holds. A project may have several tracks of
// one kind; the editor starts with one of each.
type TrackKind string

// The track kinds.
const (
	TrackVideo   TrackKind = "video"   // video and image clips; a video's own sound follows the track volume
	TrackAudio   TrackKind = "audio"   // sound clips (voice-over, effects), and the sound of a video set apart from its picture
	TrackMusic   TrackKind = "music"   // background music: an audio track by another name
	TrackText    TrackKind = "text"    // text overlays (titles, lower-thirds, callouts), which may overlap
	TrackCaption TrackKind = "caption" // timed subtitle/caption cues, drawn over video and text overlays
)

// TrackKinds lists the kinds in the order a new project lays its tracks
// out, top to bottom: what is higher draws over what is lower, the titles
// over the pictures, and the sound lies below. A dedicated Captions track is
// added on demand when captions are authored or imported.
func TrackKinds() []TrackKind {
	return []TrackKind{TrackText, TrackVideo, TrackAudio, TrackMusic}
}

// Valid reports whether k is one of the track kinds.
func (k TrackKind) Valid() bool {
	return k == TrackVideo || k == TrackAudio || k == TrackMusic || k == TrackText || k == TrackCaption
}

// Sound reports whether a track of kind k holds sound clips: an audio or a
// music track. A clip moves freely between the two.
func (k TrackKind) Sound() bool { return k == TrackAudio || k == TrackMusic }

// Overlay reports whether a track of kind k holds text/caption overlays
// rather than media assets.
func (k TrackKind) Overlay() bool { return k == TrackText || k == TrackCaption }

// Akin reports whether a clip of a track of kind k may move to a track of
// kind o: between video tracks, between sound tracks, between text tracks,
// or between caption tracks.
func (k TrackKind) Akin(o TrackKind) bool { return k == o || k.Sound() && o.Sound() }

// AssetKind is the media type of an asset.
type AssetKind string

// Asset kinds.
const (
	AssetVideo AssetKind = "video"
	AssetImage AssetKind = "image"
	AssetAudio AssetKind = "audio"
)

// Valid reports whether k is one of the asset kinds.
func (k AssetKind) Valid() bool { return k == AssetVideo || k == AssetImage || k == AssetAudio }

// DefaultImageDuration is the length of a clip made from an image.
const DefaultImageDuration = 5 * Second

// MinClip is the shortest a clip may be, however it came to be: placed,
// trimmed, split or loaded. Media shorter than this cannot be added.
const MinClip = 100 * Millisecond

// Limits keep all arithmetic far from int64 overflow and bound what a loaded
// file can ask the editor to hold or render.
const (
	MaxTime   Us = 1 << 40 // about 12.7 days
	MaxFrame     = 16384   // frame width and height, in pixels
	MaxFPS       = 240     // frames per second
	MaxFPSDen    = 1001    // largest frame rate denominator (30000/1001)
	MaxAssets    = 10_000
	MaxClips     = 10_000 // over all tracks
	MaxTracks    = 64
	// MaxLanes is how many tracks of one kind AddTrack makes: more than a
	// short film needs, and few enough to keep in view.
	MaxLanes  = 8
	MaxName   = 1024 // bytes of a project, asset or track name
	MaxText   = 4096 // bytes of an overlay's text
	MaxID     = 64   // bytes of an ID
	maxVolume = 2.0
	maxNextID = 1 << 53
)

// Errors returned by commands and by Validate. They are wrapped with what
// they are about: test with errors.Is.
var (
	ErrNotFound     = errors.New("not found")
	ErrOverlap      = errors.New("clip overlaps another clip on its track")
	ErrWrongTrack   = errors.New("media does not fit the track")
	ErrOutOfRange   = errors.New("time or length out of range")
	ErrDuplicate    = errors.New("duplicate id")
	ErrInvalidValue = errors.New("invalid value")
	ErrTooMany      = errors.New("too many items")
	ErrLastTrack    = errors.New("a film keeps one video track and one text track")
)

// Asset is an imported media file known to the project. Duration is the
// source length (0 for images). Size and Hash identify the file so that it
// can be found again after the project is saved and loaded: the project file
// holds no media.
type Asset struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Kind     AssetKind `json:"kind"`
	Duration Us        `json:"duration"`
	Width    int       `json:"width,omitzero"`
	Height   int       `json:"height,omitzero"`
	// Size is the file's length in bytes, 0 when unknown.
	Size int64 `json:"size,omitzero"`
	// Hash is a fingerprint of the file's contents, "" when unknown: a
	// scheme, a colon and lower-case hex, as "s1:9f86d0…" (s1 is SHA-256 of
	// the whole file up to 2 MiB, else of its first and last MiB).
	Hash string `json:"hash,omitempty"`
	// Music says that a sound file is background music and not a voice or
	// an effect: it is shown as such, and goes to a music track when it is
	// added to the film. Only an audio asset has it.
	Music bool `json:"music,omitzero"`
}

// Overlay is the text of a text-track clip.
type Overlay struct {
	Text    string  `json:"text"`
	FadeIn  Us      `json:"fadeIn"`
	FadeOut Us      `json:"fadeOut"`
	X       float64 `json:"x"`     // centre, 0..1 of the frame width
	Y       float64 `json:"y"`     // centre, 0..1 of the frame height
	Size    float64 `json:"size"`  // text height as a fraction of the frame height
	Color   string  `json:"color"` // #rgb, #rrggbb or #rrggbbaa
	// Backdrop puts a dark rounded plate behind the text, so that it reads
	// over any picture. It is written to a project file only when it is
	// set: a file that has none means none, as every file did before there
	// was one.
	Backdrop bool `json:"backdrop,omitzero"`
	// Plate says what the backdrop is, when there is one: the dark plate
	// of the first files, a light one, or a card with an accent bar.
	Plate Plate `json:"plate,omitempty"`
	// Align and VAlign say where the block of lines stands: X and Y are
	// its middle, or its edge for the sides (see Align and VAlign). A
	// block of several lines, or longer than the frame has room for, is
	// broken into lines at the spaces and kept inside the frame.
	Align  Align  `json:"align,omitempty"`
	VAlign VAlign `json:"valign,omitempty"`
	// Style is the preset the look began from (see TextStyle).
	Style TextStyle `json:"style,omitempty"`
	// Subtitle marks an overlay imported from or authored as a timed
	// subtitle/caption cue. Omitted when false so older files stay unchanged.
	Subtitle bool `json:"subtitle,omitzero"`
}

// Clip places a part of an asset on a track. Start is on the timeline, In is
// the offset into the source, Duration is the visible length.
type Clip struct {
	ID       string `json:"id"`
	AssetID  string `json:"assetId,omitempty"`
	Start    Us     `json:"start"`
	In       Us     `json:"in"`
	Duration Us     `json:"duration"`
	// FadeIn and FadeOut are how long a clip of media takes to appear and
	// to go: its picture from and to nothing, its sound from and to silence.
	// A text clip keeps its fades in its overlay. They are written to a
	// project file only when they are set, as Muted is.
	FadeIn  Us `json:"fadeIn,omitzero"`
	FadeOut Us `json:"fadeOut,omitzero"`
	// Muted silences the clip's own sound, whatever its track plays.
	Muted bool `json:"muted,omitzero"`
	// Gain scales the clip's own sound, on top of its track's volume and its
	// fades: 0.0..2.0, where 1 is the sound as it was recorded and 2 is
	// +6 dB. Zero means unity and is omitted in JSON, as is 1 (see
	// NormalizeGain).
	Gain float64 `json:"gain,omitzero"`
	// Speed is the playback rate of a video or audio clip (0.25..4). Zero
	// means normal 1x speed and is omitted in JSON.
	Speed float64 `json:"speed,omitzero"`
	// Freeze holds the single video frame at In across Duration with zero
	// audio. Only a video clip on a video track may have it.
	Freeze bool `json:"freeze,omitzero"`
	// Transform frames a video or image clip inside the film (fit or fill,
	// quarter-turn rotation, horizontal/vertical flip, Picture-in-Picture
	// size and placement). It is omitted when left at the default.
	Transform Transform `json:"transform,omitzero"`
	// Color holds per-clip brightness, contrast and saturation offsets
	// (-100..+100) for a video or image clip. Omitted when neutral.
	Color Color `json:"color,omitzero"`
	// Transition is how a clip of a video track is reached from the clip
	// before it, when they touch: a cross-dissolve or a dip to black
	// centred on the cut. It is omitted when there is none, as in every
	// file written before there were transitions.
	Transition Transition `json:"transition,omitzero"`
	Overlay    *Overlay   `json:"overlay,omitempty"`
}

// End is where the clip stops on the timeline.
func (c Clip) End() Us { return c.Start + c.Duration }

// Fades are the clip's fades wherever it keeps them: a text clip in its
// overlay, a clip of media in itself.
func (c Clip) Fades() (in, out Us) {
	if c.Overlay != nil {
		return c.Overlay.FadeIn, c.Overlay.FadeOut
	}
	return c.FadeIn, c.FadeOut
}

// Level is how much of the clip shows and sounds at time t of the timeline:
// 0 where a fade starts, 1 between the fades, along the curve of Ease.
func (c Clip) Level(t Us) float64 {
	in, out := c.Fades()
	return c.levelWith(t, in, out)
}

// levelWith is Level for fades of lengths in and out, which are not always
// the clip's own: a transition takes the place of the fade at its edge.
func (c Clip) levelWith(t, in, out Us) float64 {
	a := 1.0
	if in > 0 && t-c.Start < in {
		a = float64(t-c.Start) / float64(in)
	}
	if out > 0 && c.End()-t < out {
		a = min(a, float64(c.End()-t)/float64(out))
	}
	return Ease(a)
}

// Ease is the curve of a fade: how much shows when the fraction x of the
// fade has passed. It leaves 0 and reaches 1 gently (3x² − 2x³), which
// reads as a softer fade than a straight line and has no click in sound.
// The page mixes an export's sound along the same curve (bridge.js: ease).
func Ease(x float64) float64 {
	x = max(0, min(1, x))
	return x * x * (3 - 2*x)
}

// Track is a lane of clips, ordered by start.
type Track struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Kind   TrackKind `json:"kind"`
	Volume float64   `json:"volume"` // 0..2, 1 is unchanged
	Muted  bool      `json:"muted"`
	// Solo makes the track one of those that are heard alone: while any
	// track is soloed, the tracks that are not are silent. It is written to
	// a project file only when it is set, so a file of either format that
	// has none is the same project.
	Solo  bool   `json:"solo,omitzero"`
	Clips []Clip `json:"clips"`
}

// Project is the whole editable document. It is a plain value: commands
// return changed copies and never modify their receiver.
//
// Tracks are in lane order, top to bottom. Where video tracks overlap in
// time, a track higher in the list draws over those below it; text draws
// over all video.
type Project struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	// FPSNum/FPSDen is the frame rate: 30/1, 60/1, 30000/1001.
	FPSNum int     `json:"fpsNum"`
	FPSDen int     `json:"fpsDen"`
	NextID int     `json:"nextId"`
	Assets []Asset `json:"assets"`
	Tracks []Track `json:"tracks"`
}

// New returns an empty 1280x720, 30 fps project with one track of each kind.
func New(name string) Project {
	p := Project{Version: SchemaVersion, Name: name, Width: 1280, Height: 720, FPSNum: 30, FPSDen: 1, NextID: 1,
		Assets: []Asset{}, Tracks: []Track{}}
	for _, k := range TrackKinds() {
		p.Tracks = append(p.Tracks, Track{ID: string(k) + "-1", Name: kindName(k), Kind: k, Volume: 1, Clips: []Clip{}})
	}
	return p
}

func kindName(k TrackKind) string {
	switch k {
	case TrackVideo:
		return "Video"
	case TrackAudio:
		return "Audio"
	case TrackMusic:
		return "Music"
	case TrackText:
		return "Text"
	case TrackCaption:
		return "Captions"
	}
	return string(k)
}

// DefaultTrackName returns the canonical default name for a track kind.
func DefaultTrackName(k TrackKind) string { return kindName(k) }

// Clone deep-copies the project. Its slices are never nil.
func (p Project) Clone() Project {
	q := p
	q.Assets = make([]Asset, len(p.Assets))
	copy(q.Assets, p.Assets)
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

// Normalize makes a decoded project regular without changing what it means:
// nil slices become empty ones and every track's clips are put in start
// order, which a hand-edited file may not have.
func (p *Project) Normalize() {
	if p.Assets == nil {
		p.Assets = []Asset{}
	}
	if p.Tracks == nil {
		p.Tracks = []Track{}
	}
	for i := range p.Tracks {
		if p.Tracks[i].Clips == nil {
			p.Tracks[i].Clips = []Clip{}
		}
		for j := range p.Tracks[i].Clips {
			p.Tracks[i].Clips[j].Transform = p.Tracks[i].Clips[j].Transform.Normalized()
			p.Tracks[i].Clips[j].Speed = NormalizeSpeed(p.Tracks[i].Clips[j].Speed)
			p.Tracks[i].Clips[j].Gain = NormalizeGain(p.Tracks[i].Clips[j].Gain)
			p.Tracks[i].Clips[j].Transition = p.Tracks[i].Clips[j].Transition.Normalized()
		}
		sortClips(&p.Tracks[i])
	}
}

// Duration is the end of the last clip of any track.
func (p Project) Duration() Us {
	var d Us
	for _, t := range p.Tracks {
		d = max(d, t.End())
	}
	return d
}

// UsedAssets lists the assets that at least one clip plays, in the order of
// Assets: the media a preview or an export of the project needs.
func (p Project) UsedAssets() []Asset {
	used := make(map[string]bool, len(p.Assets))
	for _, t := range p.Tracks {
		for _, c := range t.Clips {
			if c.AssetID != "" {
				used[c.AssetID] = true
			}
		}
	}
	out := []Asset{}
	for _, a := range p.Assets {
		if used[a.ID] {
			out = append(out, a)
		}
	}
	return out
}

// End is where the last clip of the track stops.
func (t Track) End() Us {
	var d Us
	for _, c := range t.Clips {
		d = max(d, c.End())
	}
	return d
}

// ClipCount is the number of clips over all tracks.
func (p Project) ClipCount() int {
	n := 0
	for _, t := range p.Tracks {
		n += len(t.Clips)
	}
	return n
}

// ---- frame rate ----

// FPS is the frame rate as a float, for display and encoder hints.
func (p Project) FPS() float64 {
	if p.FPSNum <= 0 || p.FPSDen <= 0 {
		return 0
	}
	return float64(p.FPSNum) / float64(p.FPSDen)
}

func (p Project) validRate() bool {
	return p.FPSNum >= 1 && p.FPSDen >= 1 && p.FPSDen <= MaxFPSDen && p.FPSNum >= p.FPSDen && p.FPSNum <= MaxFPS*p.FPSDen
}

// maxFrameIndex bounds frame indices so that the products below stay under
// 2^63: MaxTime at MaxFPS is under 2^29 frames.
const maxFrameIndex = 1 << 30

func clampFrame(i int64) int64 { return max(0, min(i, maxFrameIndex)) }

// FrameTimeUs is when frame i starts, rounded to the nearest microsecond.
// It is computed from the index, not accumulated, so it never drifts: the
// length of frame i is FrameTimeUs(i+1) - FrameTimeUs(i).
func (p Project) FrameTimeUs(i int64) Us {
	if !p.validRate() {
		return 0
	}
	num, den := int64(p.FPSNum), int64(p.FPSDen)
	return Us((2*clampFrame(i)*int64(Second)*den + num) / (2 * num))
}

// FrameMidpointUs is the middle of frame i, where an export samples the
// timeline: a clip boundary that falls on a frame boundary then never
// depends on rounding.
func (p Project) FrameMidpointUs(i int64) Us {
	if !p.validRate() {
		return 0
	}
	num, den := int64(p.FPSNum), int64(p.FPSDen)
	return Us((2*clampFrame(i) + 1) * int64(Second) * den / (2 * num))
}

// FrameAt is the index of the frame that shows at time t: the last one
// that starts at or before it. A time before the start is in frame 0.
func (p Project) FrameAt(t Us) int64 {
	if t <= 0 || !p.validRate() {
		return 0
	}
	num, den := int64(p.FPSNum), int64(p.FPSDen)
	i := clampFrame(int64(min(t, MaxTime)) * num / (int64(Second) * den))
	// Frame starts are rounded to the microsecond: the division above may
	// be one frame off at a boundary.
	for i > 0 && p.FrameTimeUs(i) > t {
		i--
	}
	for i < maxFrameIndex && p.FrameTimeUs(i+1) <= t {
		i++
	}
	return i
}

// FrameCount is the number of frames an export of the project has: the
// frames whose midpoint lies before Duration, and at least one when the
// project is not empty.
func (p Project) FrameCount() int64 {
	d := int64(min(p.Duration(), MaxTime))
	if d <= 0 || !p.validRate() {
		return 0
	}
	num, den := int64(p.FPSNum), int64(p.FPSDen)
	// midpoint(i) < d  <=>  (2i+1)·den·1e6 < 2·num·d
	a, b := 2*num*d-int64(Second)*den, 2*int64(Second)*den
	if a <= 0 {
		return 1
	}
	return (a + b - 1) / b
}

// ---- lookups ----

// Asset finds an asset by ID.
func (p Project) Asset(id string) (Asset, bool) {
	for _, a := range p.Assets {
		if a.ID == id {
			return a, true
		}
	}
	return Asset{}, false
}

// Track finds a track by ID.
func (p Project) Track(id string) (Track, bool) {
	i := p.trackIndex(id)
	if i < 0 {
		return Track{}, false
	}
	return p.Tracks[i], true
}

// TrackByKind returns the first (topmost) track of a kind.
func (p Project) TrackByKind(k TrackKind) (Track, bool) {
	for _, t := range p.Tracks {
		if t.Kind == k {
			return t, true
		}
	}
	return Track{}, false
}

func (p Project) trackIndex(id string) int {
	for i, t := range p.Tracks {
		if t.ID == id {
			return i
		}
	}
	return -1
}

// FindClip locates a clip by ID, with the track it is on.
func (p Project) FindClip(id string) (Track, Clip, bool) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return Track{}, Clip{}, false
	}
	return p.Tracks[ti], p.Tracks[ti].Clips[ci], true
}

func (p Project) locate(id string) (ti, ci int) {
	if id == "" {
		return -1, -1
	}
	for i, t := range p.Tracks {
		for j, c := range t.Clips {
			if c.ID == id {
				return i, j
			}
		}
	}
	return -1, -1
}

// assetIndex maps asset IDs to assets, for work that looks many of them up.
func (p Project) assetIndex() map[string]Asset {
	m := make(map[string]Asset, len(p.Assets))
	for _, a := range p.Assets {
		m[a.ID] = a
	}
	return m
}

// newID mints an ID no asset, track or clip has, advancing the shared counter.
func (p *Project) newID(prefix string) string {
	for {
		if p.NextID < 1 || p.NextID >= maxNextID {
			p.NextID = 1
		}
		id := fmt.Sprintf("%s%d", prefix, p.NextID)
		p.NextID++
		if !p.hasID(id) {
			return id
		}
	}
}

func (p Project) hasID(id string) bool {
	for _, a := range p.Assets {
		if a.ID == id {
			return true
		}
	}
	for _, t := range p.Tracks {
		if t.ID == id {
			return true
		}
		for _, c := range t.Clips {
			if c.ID == id {
				return true
			}
		}
	}
	return false
}

// ---- shared rules ----

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

// sourceBound reports whether a clip's In and Duration are limited by its
// asset's length: text, captions and images have no source to run out of.
func sourceBound(k TrackKind, a Asset) bool { return !k.Overlay() && a.Kind != AssetImage }

// overlaps reports whether [start,end) collides with a clip of the track other than skip.
func overlaps(t Track, skip string, start, end Us) bool {
	if t.Kind.Overlay() {
		return false // overlays and multi-speaker captions may overlap
	}
	for _, c := range t.Clips {
		if c.ID != skip && start < c.End() && c.Start < end {
			return true
		}
	}
	return false
}

// sortClips puts a track's clips in start order, keeping the order of clips
// that start together.
func sortClips(t *Track) {
	slices.SortStableFunc(t.Clips, func(a, b Clip) int { return cmp.Compare(a.Start, b.Start) })
}

// Fits reports whether an asset of kind a may be placed on a track of kind k.
// A sound track takes a video too: what plays there is the video's sound,
// which Detach sets apart from its picture.
func Fits(k TrackKind, a AssetKind) bool {
	switch k {
	case TrackVideo:
		return a == AssetVideo || a == AssetImage
	case TrackAudio, TrackMusic:
		return a == AssetAudio || a == AssetVideo
	}
	return false
}

// kindCount is how many tracks of a kind the project has.
func (p Project) kindCount(k TrackKind) int {
	n := 0
	for _, t := range p.Tracks {
		if t.Kind == k {
			n++
		}
	}
	return n
}
