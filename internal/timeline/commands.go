package timeline

import "fmt"

// Each command returns a changed copy of the project (and the new ID where
// one is made); the receiver is never modified, so any value is a valid
// undo snapshot.

// AddAsset registers a media file. Images get no duration.
func (p Project) AddAsset(a Asset) (Project, string, error) {
	q := p.Clone()
	if a.Name == "" || (a.Kind != AssetVideo && a.Kind != AssetImage && a.Kind != AssetAudio) {
		return p, "", fmt.Errorf("%w: asset", ErrInvalidValue)
	}
	if a.Kind != AssetImage && (a.Duration <= 0 || a.Duration > MaxTime) {
		return p, "", fmt.Errorf("%w: asset duration", ErrOutOfRange)
	}
	if a.Width < 0 || a.Height < 0 || a.Width > MaxFrame*4 || a.Height > MaxFrame*4 {
		return p, "", fmt.Errorf("%w: asset size", ErrOutOfRange)
	}
	if a.Kind == AssetImage {
		a.Duration = 0
	}
	a.ID = q.newID("a")
	q.Assets = append(q.Assets, a)
	return q, a.ID, nil
}

// AddClip places a whole asset on a track at start.
func (p Project) AddClip(kind TrackKind, assetID string, start Ms) (Project, string, error) {
	ti := p.trackIndex(kind)
	if ti < 0 {
		return p, "", ErrNotFound
	}
	a, ok := p.Asset(assetID)
	if !ok {
		return p, "", ErrNotFound
	}
	if !fits(kind, a.Kind) {
		return p, "", ErrWrongTrack
	}
	if start < 0 || start > MaxTime {
		return p, "", ErrOutOfRange
	}
	d := a.Duration
	if a.Kind == AssetImage {
		d = DefaultImageDuration
	}
	if overlaps(p.Tracks[ti], "", start, start+d) {
		return p, "", ErrOverlap
	}
	q := p.Clone()
	c := Clip{ID: q.newID("c"), AssetID: assetID, Start: start, Duration: d}
	q.Tracks[ti].Clips = append(q.Tracks[ti].Clips, c)
	sortClips(&q.Tracks[ti])
	return q, c.ID, nil
}

// AddText adds a text overlay clip.
func (p Project) AddText(start, duration Ms, o Overlay) (Project, string, error) {
	ti := p.trackIndex(TrackText)
	if ti < 0 {
		return p, "", ErrNotFound
	}
	if start < 0 || start > MaxTime || duration < MinClip || duration > MaxTime {
		return p, "", ErrOutOfRange
	}
	if o.Size == 0 {
		o.Size = 0.08
	}
	if o.Color == "" {
		o.Color = "#ffffff"
	}
	if o.X == 0 && o.Y == 0 {
		o.X, o.Y = 0.5, 0.85
	}
	if err := validOverlay(o, duration); err != nil {
		return p, "", err
	}
	q := p.Clone()
	c := Clip{ID: q.newID("t"), Start: start, Duration: duration, Overlay: &o}
	q.Tracks[ti].Clips = append(q.Tracks[ti].Clips, c)
	sortClips(&q.Tracks[ti])
	return q, c.ID, nil
}

// SetOverlay replaces the overlay of a text clip.
func (p Project) SetOverlay(id string, o Overlay) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 || p.Tracks[ti].Kind != TrackText {
		return p, ErrNotFound
	}
	if err := validOverlay(o, p.Tracks[ti].Clips[ci].Duration); err != nil {
		return p, err
	}
	q := p.Clone()
	q.Tracks[ti].Clips[ci].Overlay = &o
	return q, nil
}

// MoveClip puts a clip at a new start on its own track.
func (p Project) MoveClip(id string, start Ms) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, ErrNotFound
	}
	if start < 0 || start > MaxTime {
		return p, ErrOutOfRange
	}
	c := p.Tracks[ti].Clips[ci]
	if overlaps(p.Tracks[ti], id, start, start+c.Duration) {
		return p, ErrOverlap
	}
	q := p.Clone()
	q.Tracks[ti].Clips[ci].Start = start
	sortClips(&q.Tracks[ti])
	return q, nil
}

// Edge selects which side of a clip a trim moves.
type Edge int

// Trim edges.
const (
	Head Edge = iota // the start; moves In and Start
	Tail             // the end; changes Duration
)

// TrimClip moves an edge by delta (positive = later). Trimming the head later
// shortens the clip from the front; trimming the tail later extends it, up to
// the source length for video and audio.
func (p Project) TrimClip(id string, e Edge, delta Ms) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, ErrNotFound
	}
	t := p.Tracks[ti]
	c := t.Clips[ci]
	var limit Ms = -1 // source length, when bounded
	if t.Kind != TrackText {
		if a, _ := p.Asset(c.AssetID); sourceBound(t.Kind, a) {
			limit = a.Duration
		}
	}
	if delta > MaxTime || delta < -MaxTime {
		return p, ErrOutOfRange
	}
	switch e {
	case Head:
		c.Start += delta
		if limit >= 0 { // images and text have no source offset to move
			c.In += delta
		}
		c.Duration -= delta
	case Tail:
		c.Duration += delta
	default:
		return p, ErrInvalidValue
	}
	if c.Start < 0 || c.Start > MaxTime || c.In < 0 || c.Duration < MinClip || c.Duration > MaxTime || (limit >= 0 && c.In+c.Duration > limit) {
		return p, ErrOutOfRange
	}
	if c.Overlay != nil && c.Overlay.FadeIn+c.Overlay.FadeOut > c.Duration {
		o := *c.Overlay
		o.FadeIn, o.FadeOut = min(o.FadeIn, c.Duration/2), min(o.FadeOut, c.Duration/2)
		c.Overlay = &o
	}
	if overlaps(t, id, c.Start, c.End()) {
		return p, ErrOverlap
	}
	q := p.Clone()
	q.Tracks[ti].Clips[ci] = c
	return q, nil
}

// SplitClip cuts a clip in two at timeline time at, returning the ID of the
// right half. Both halves must be at least MinClip long.
func (p Project) SplitClip(id string, at Ms) (Project, string, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, "", ErrNotFound
	}
	c := p.Tracks[ti].Clips[ci]
	if at-c.Start < MinClip || c.End()-at < MinClip {
		return p, "", ErrOutOfRange
	}
	q := p.Clone()
	left, right := c, c
	left.Duration = at - c.Start
	right.ID = q.newID("c")
	if c.Overlay != nil {
		lo, ro := *c.Overlay, *c.Overlay
		lo.FadeIn = min(lo.FadeIn, left.Duration)
		lo.FadeOut = 0
		ro.FadeIn = 0
		ro.FadeOut = min(ro.FadeOut, c.End()-at)
		left.Overlay, right.Overlay = &lo, &ro
	}
	right.Start = at
	if a, _ := p.Asset(c.AssetID); c.Overlay == nil && sourceBound(p.Tracks[ti].Kind, a) {
		right.In = c.In + left.Duration
	}
	right.Duration = c.End() - at
	clips := q.Tracks[ti].Clips
	clips[ci] = left
	q.Tracks[ti].Clips = append(clips[:ci+1], append([]Clip{right}, clips[ci+1:]...)...)
	sortClips(&q.Tracks[ti])
	return q, right.ID, nil
}

// DeleteClip removes a clip.
func (p Project) DeleteClip(id string) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, ErrNotFound
	}
	q := p.Clone()
	cl := q.Tracks[ti].Clips
	q.Tracks[ti].Clips = append(cl[:ci], cl[ci+1:]...)
	return q, nil
}

// SetVolume sets a track's gain (0..2).
func (p Project) SetVolume(kind TrackKind, v float64) (Project, error) {
	ti := p.trackIndex(kind)
	if ti < 0 {
		return p, ErrNotFound
	}
	if !finite(v) || v < 0 || v > maxVolume {
		return p, ErrInvalidValue
	}
	q := p.Clone()
	q.Tracks[ti].Volume = v
	return q, nil
}

// SetMute mutes or unmutes a track.
func (p Project) SetMute(kind TrackKind, m bool) (Project, error) {
	ti := p.trackIndex(kind)
	if ti < 0 {
		return p, ErrNotFound
	}
	q := p.Clone()
	q.Tracks[ti].Muted = m
	return q, nil
}
