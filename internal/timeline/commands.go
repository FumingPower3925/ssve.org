package timeline

import (
	"fmt"
	"slices"
)

// Each command returns a changed copy of the project (and the new ID where
// one is made). The receiver is never modified and shares no memory with the
// result, so any project value is a valid undo snapshot. On failure the
// receiver is returned unchanged with an error wrapping one of the Err values.

func notFound(what, id string) error { return fmt.Errorf("%s %q: %w", what, id, ErrNotFound) }

// checkAsset validates everything about an asset but its ID.
func checkAsset(a Asset) error {
	if a.Name == "" || len(a.Name) > MaxName || !validString(a.Name) {
		return fmt.Errorf("%w: asset name", ErrInvalidValue)
	}
	if !a.Kind.Valid() {
		return fmt.Errorf("%w: asset kind %q", ErrInvalidValue, a.Kind)
	}
	switch {
	case a.Kind == AssetImage && a.Duration != 0:
		return fmt.Errorf("%w: an image has no duration", ErrOutOfRange)
	case a.Kind != AssetImage && a.Duration < MinClip:
		return fmt.Errorf("%w: media shorter than %s", ErrOutOfRange, MinClip)
	case a.Duration > MaxTime:
		return fmt.Errorf("%w: media longer than supported", ErrOutOfRange)
	}
	if a.Width < 0 || a.Height < 0 || a.Width > MaxFrame*4 || a.Height > MaxFrame*4 {
		return fmt.Errorf("%w: asset dimensions", ErrOutOfRange)
	}
	if a.Size < 0 {
		return fmt.Errorf("%w: asset size", ErrOutOfRange)
	}
	if !validHash(a.Hash) {
		return fmt.Errorf("%w: asset hash", ErrInvalidValue)
	}
	return nil
}

// AddAsset registers a media file and returns its ID. Images get no duration.
func (p Project) AddAsset(a Asset) (Project, string, error) {
	if a.Kind == AssetImage {
		a.Duration = 0
	}
	if err := checkAsset(a); err != nil {
		return p, "", err
	}
	if len(p.Assets) >= MaxAssets {
		return p, "", fmt.Errorf("%w: assets", ErrTooMany)
	}
	q := p.Clone()
	a.ID = q.newID("a")
	q.Assets = append(q.Assets, a)
	return q, a.ID, nil
}

// RemoveAsset takes an asset out of the project, with every clip that
// plays it.
func (p Project) RemoveAsset(id string) (Project, error) {
	if _, ok := p.Asset(id); !ok {
		return p, notFound("asset", id)
	}
	q := p.Clone()
	q.Assets = slices.DeleteFunc(q.Assets, func(a Asset) bool { return a.ID == id })
	for i := range q.Tracks {
		q.Tracks[i].Clips = slices.DeleteFunc(q.Tracks[i].Clips, func(c Clip) bool { return c.AssetID == id })
	}
	return q, nil
}

// SetFrame sets the size of the film's frame, in pixels.
func (p Project) SetFrame(width, height int) (Project, error) {
	if width <= 0 || height <= 0 || width > MaxFrame || height > MaxFrame {
		return p, fmt.Errorf("%w: frame size %dx%d", ErrInvalidValue, width, height)
	}
	q := p.Clone()
	q.Width, q.Height = width, height
	return q, nil
}

// AddClip places a whole asset on a track at start and returns the clip's ID.
func (p Project) AddClip(trackID, assetID string, start Us) (Project, string, error) {
	ti := p.trackIndex(trackID)
	if ti < 0 {
		return p, "", notFound("track", trackID)
	}
	a, ok := p.Asset(assetID)
	if !ok {
		return p, "", notFound("asset", assetID)
	}
	if !Fits(p.Tracks[ti].Kind, a.Kind) {
		return p, "", fmt.Errorf("%s on a %s track: %w", a.Kind, p.Tracks[ti].Kind, ErrWrongTrack)
	}
	if start < 0 || start > MaxTime {
		return p, "", fmt.Errorf("clip start: %w", ErrOutOfRange)
	}
	if p.ClipCount() >= MaxClips {
		return p, "", fmt.Errorf("%w: clips", ErrTooMany)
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

// AddText adds a text overlay clip to a text track and returns its ID. A
// zero Size, an empty Color and a zero position take the defaults.
func (p Project) AddText(trackID string, start, duration Us, o Overlay) (Project, string, error) {
	ti := p.trackIndex(trackID)
	if ti < 0 {
		return p, "", notFound("track", trackID)
	}
	if p.Tracks[ti].Kind != TrackText {
		return p, "", fmt.Errorf("text on a %s track: %w", p.Tracks[ti].Kind, ErrWrongTrack)
	}
	if start < 0 || start > MaxTime || duration < MinClip || duration > MaxTime {
		return p, "", fmt.Errorf("text clip: %w", ErrOutOfRange)
	}
	if p.ClipCount() >= MaxClips {
		return p, "", fmt.Errorf("%w: clips", ErrTooMany)
	}
	if o.Size == 0 {
		o.Size = DefaultTextSize
	}
	if o.Color == "" {
		o.Color = DefaultTextColor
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
		return p, notFound("text clip", id)
	}
	if err := validOverlay(o, p.Tracks[ti].Clips[ci].Duration); err != nil {
		return p, err
	}
	q := p.Clone()
	q.Tracks[ti].Clips[ci].Overlay = &o
	return q, nil
}

// MoveClip puts a clip at a new start on its own track.
func (p Project) MoveClip(id string, start Us) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	if start < 0 || start > MaxTime {
		return p, fmt.Errorf("clip start: %w", ErrOutOfRange)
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

// MoveClipToTrack puts a clip at start on another track that takes its
// media: an audio clip moves between audio and music tracks, a video or
// image clip between video tracks, text between text tracks. Moving to the
// clip's own track is MoveClip.
func (p Project) MoveClipToTrack(id, trackID string, start Us) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	di := p.trackIndex(trackID)
	if di < 0 {
		return p, notFound("track", trackID)
	}
	if di == ti {
		return p.MoveClip(id, start)
	}
	if start < 0 || start > MaxTime {
		return p, fmt.Errorf("clip start: %w", ErrOutOfRange)
	}
	c, dst := p.Tracks[ti].Clips[ci], p.Tracks[di]
	if c.Overlay != nil {
		if dst.Kind != TrackText {
			return p, fmt.Errorf("text on a %s track: %w", dst.Kind, ErrWrongTrack)
		}
	} else {
		a, ok := p.Asset(c.AssetID)
		if !ok {
			return p, notFound("asset", c.AssetID)
		}
		if !Fits(dst.Kind, a.Kind) {
			return p, fmt.Errorf("%s on a %s track: %w", a.Kind, dst.Kind, ErrWrongTrack)
		}
	}
	if overlaps(dst, "", start, start+c.Duration) {
		return p, ErrOverlap
	}
	q := p.Clone()
	moved := q.Tracks[ti].Clips[ci] // the clone's own copy, overlay included
	moved.Start = start
	q.Tracks[ti].Clips = slices.Delete(q.Tracks[ti].Clips, ci, ci+1)
	q.Tracks[di].Clips = append(q.Tracks[di].Clips, moved)
	sortClips(&q.Tracks[di])
	return q, nil
}

// Edge selects which side of a clip a trim moves.
type Edge int

// Trim edges.
const (
	Head Edge = iota // the start; moves Start and, for video and audio, In
	Tail             // the end; changes Duration
)

// TrimClip moves an edge by delta (positive = later). Trimming the head later
// shortens the clip from the front; trimming the tail later extends it, up to
// the source length for video and audio. Fades that no longer fit shrink.
func (p Project) TrimClip(id string, e Edge, delta Us) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	if delta > MaxTime || delta < -MaxTime {
		return p, fmt.Errorf("trim: %w", ErrOutOfRange)
	}
	// Work on the clone from the start: the clip changed below is the
	// clone's, and so is its overlay.
	q := p.Clone()
	t := &q.Tracks[ti]
	c := &t.Clips[ci]
	limit := Us(-1) // source length, when bounded
	if t.Kind != TrackText {
		if a, _ := q.Asset(c.AssetID); sourceBound(t.Kind, a) {
			limit = a.Duration
		}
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
		return p, fmt.Errorf("%w: edge %d", ErrInvalidValue, e)
	}
	if c.Start < 0 || c.Start > MaxTime || c.In < 0 || c.Duration < MinClip || c.Duration > MaxTime || (limit >= 0 && c.In+c.Duration > limit) {
		return p, fmt.Errorf("trim: %w", ErrOutOfRange)
	}
	if o := c.Overlay; o != nil && o.FadeIn+o.FadeOut > c.Duration {
		o.FadeIn, o.FadeOut = min(o.FadeIn, c.Duration/2), min(o.FadeOut, c.Duration/2)
	}
	if overlaps(*t, id, c.Start, c.End()) {
		return p, ErrOverlap
	}
	// A head trim moves Start: text clips may pass one another, so the track
	// is put back in start order (c is not used after this).
	sortClips(t)
	return q, nil
}

// TrimRange is how far an edge of a clip can be moved: TrimClip takes every
// delta from lo to hi, and none outside them. A clip never grows past its
// source, into its neighbour or before the start, nor shrinks below MinClip.
func (p Project) TrimRange(id string, e Edge) (lo, hi Us, err error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return 0, 0, notFound("clip", id)
	}
	t, c := p.Tracks[ti], p.Tracks[ti].Clips[ci]
	bound := false // by the length of its source
	var source Us
	if t.Kind != TrackText {
		if a, _ := p.Asset(c.AssetID); sourceBound(t.Kind, a) {
			bound, source = true, a.Duration
		}
	}
	// The clips on either side, which only text may run into.
	before, after := Us(0), MaxTime+MaxTime
	if t.Kind != TrackText {
		if ci > 0 {
			before = t.Clips[ci-1].End()
		}
		if ci+1 < len(t.Clips) {
			after = t.Clips[ci+1].Start
		}
	}
	switch e {
	case Head:
		lo, hi = max(-c.Start, before-c.Start, c.Duration-MaxTime), min(c.Duration-MinClip, MaxTime-c.Start)
		if bound {
			lo = max(lo, -c.In)
		}
	case Tail:
		lo, hi = MinClip-c.Duration, min(MaxTime-c.Duration, after-c.End())
		if bound {
			hi = min(hi, source-c.In-c.Duration)
		}
	default:
		return 0, 0, fmt.Errorf("%w: edge %d", ErrInvalidValue, e)
	}
	return max(lo, -MaxTime), min(hi, MaxTime), nil
}

// SplitClip cuts a clip in two at timeline time at, returning the ID of the
// right half. Both halves must be at least MinClip long.
func (p Project) SplitClip(id string, at Us) (Project, string, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, "", notFound("clip", id)
	}
	c := p.Tracks[ti].Clips[ci]
	if at-c.Start < MinClip || c.End()-at < MinClip {
		return p, "", fmt.Errorf("split: %w", ErrOutOfRange)
	}
	if p.ClipCount() >= MaxClips {
		return p, "", fmt.Errorf("%w: clips", ErrTooMany)
	}
	q := p.Clone()
	left, right := c, c
	left.Duration = at - c.Start
	right.Start, right.Duration = at, c.End()-at
	prefix := "c"
	if c.Overlay != nil {
		prefix = "t"
		lo, ro := *c.Overlay, *c.Overlay
		lo.FadeIn, lo.FadeOut = min(lo.FadeIn, left.Duration), 0
		ro.FadeIn, ro.FadeOut = 0, min(ro.FadeOut, right.Duration)
		left.Overlay, right.Overlay = &lo, &ro
	} else if a, _ := p.Asset(c.AssetID); sourceBound(p.Tracks[ti].Kind, a) {
		right.In = c.In + left.Duration
	}
	right.ID = q.newID(prefix)
	q.Tracks[ti].Clips[ci] = left
	q.Tracks[ti].Clips = slices.Insert(q.Tracks[ti].Clips, ci+1, right)
	sortClips(&q.Tracks[ti])
	return q, right.ID, nil
}

// DeleteClip removes a clip.
func (p Project) DeleteClip(id string) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	q := p.Clone()
	q.Tracks[ti].Clips = slices.Delete(q.Tracks[ti].Clips, ci, ci+1)
	return q, nil
}

// SetVolume sets a track's gain (0..2).
func (p Project) SetVolume(trackID string, v float64) (Project, error) {
	ti := p.trackIndex(trackID)
	if ti < 0 {
		return p, notFound("track", trackID)
	}
	if !finite(v) || v < 0 || v > maxVolume {
		return p, fmt.Errorf("%w: volume %v", ErrInvalidValue, v)
	}
	q := p.Clone()
	q.Tracks[ti].Volume = v
	return q, nil
}

// SetMute mutes or unmutes a track.
func (p Project) SetMute(trackID string, m bool) (Project, error) {
	ti := p.trackIndex(trackID)
	if ti < 0 {
		return p, notFound("track", trackID)
	}
	q := p.Clone()
	q.Tracks[ti].Muted = m
	return q, nil
}
