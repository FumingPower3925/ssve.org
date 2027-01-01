package timeline

import (
	"fmt"
	"math"
	"slices"
	"strings"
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
	if a.Music && a.Kind != AssetAudio {
		return fmt.Errorf("%w: only a sound file is music", ErrInvalidValue)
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
	q.tidy()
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

// AddText adds a text or caption overlay clip to an overlay track and returns
// its ID. A zero Size, an empty Color and a zero position take the defaults.
func (p Project) AddText(trackID string, start, duration Us, o Overlay) (Project, string, error) {
	ti := p.trackIndex(trackID)
	if ti < 0 {
		return p, "", notFound("track", trackID)
	}
	if !p.Tracks[ti].Kind.Overlay() {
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
	if p.Tracks[ti].Kind == TrackCaption {
		o.Subtitle = true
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

// SubtitleCue is one timed caption entry placed on a caption or text track by AddSubtitles.
type SubtitleCue struct {
	Start    Us
	Duration Us
	Text     string
}

// AddSubtitles places timed caption overlays on a caption (or text) track in
// one atomic command and returns the created clip IDs. Each cue uses the
// Caption preset sized for the project's frame and is marked as a subtitle.
func (p Project) AddSubtitles(trackID string, cues []SubtitleCue) (Project, []string, error) {
	ti := p.trackIndex(trackID)
	if ti < 0 {
		return p, nil, notFound("track", trackID)
	}
	if !p.Tracks[ti].Kind.Overlay() {
		return p, nil, fmt.Errorf("subtitles on a %s track: %w", p.Tracks[ti].Kind, ErrWrongTrack)
	}
	if len(cues) == 0 {
		return p, nil, fmt.Errorf("%w: no subtitles", ErrInvalidValue)
	}
	if p.ClipCount()+len(cues) > MaxClips {
		return p, nil, fmt.Errorf("%w: clips", ErrTooMany)
	}
	base := Overlay{Subtitle: true}.WithPreset(StyleCaption, p.Width, p.Height)
	for _, cue := range cues {
		if cue.Start < 0 || cue.Start > MaxTime || cue.Duration < MinClip || cue.Duration > MaxTime {
			return p, nil, fmt.Errorf("subtitle clip: %w", ErrOutOfRange)
		}
		o := base
		o.Text = cue.Text
		if err := validOverlay(o, cue.Duration); err != nil {
			return p, nil, err
		}
	}
	q := p.Clone()
	ids := make([]string, 0, len(cues))
	for _, cue := range cues {
		o := base
		o.Text = cue.Text
		id := q.newID("t")
		q.Tracks[ti].Clips = append(q.Tracks[ti].Clips, Clip{ID: id, Start: cue.Start, Duration: cue.Duration, Overlay: &o})
		ids = append(ids, id)
	}
	sortClips(&q.Tracks[ti])
	return q, ids, nil
}

// SetOverlay replaces the overlay of a text or caption clip.
func (p Project) SetOverlay(id string, o Overlay) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 || !p.Tracks[ti].Kind.Overlay() {
		return p, notFound("text clip", id)
	}
	if p.Tracks[ti].Kind == TrackCaption {
		o.Subtitle = true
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
	q.tidy()
	return q, nil
}

// MoveClipToTrack puts a clip at start on another track of its kind: a
// sound clip moves between audio and music tracks, a video or image clip
// between video tracks, text between text tracks. Moving to the clip's own
// track is MoveClip.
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
	if !p.Tracks[ti].Kind.Akin(dst.Kind) {
		return p, fmt.Errorf("a clip of a %s track on a %s track: %w", p.Tracks[ti].Kind, dst.Kind, ErrWrongTrack)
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
	q.tidy()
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
	if !t.Kind.Overlay() && !c.Freeze {
		if a, _ := q.Asset(c.AssetID); sourceBound(t.Kind, a) {
			limit = a.Duration
		}
	}
	sp := c.EffectiveSpeed()
	switch e {
	case Head:
		c.Start += delta
		if limit >= 0 { // images, text and freeze frames have no advancing source offset
			c.In += scaleFloor(delta, sp)
		}
		c.Duration -= delta
	case Tail:
		c.Duration += delta
	default:
		return p, fmt.Errorf("%w: edge %d", ErrInvalidValue, e)
	}
	if c.Start < 0 || c.Start > MaxTime || c.In < 0 || c.In > MaxTime || c.Duration < MinClip || c.Duration > MaxTime || (limit >= 0 && c.In+c.SourceSpan() > limit) {
		return p, fmt.Errorf("trim: %w", ErrOutOfRange)
	}
	if o := c.Overlay; o != nil && o.FadeIn+o.FadeOut > c.Duration {
		o.FadeIn, o.FadeOut = min(o.FadeIn, c.Duration/2), min(o.FadeOut, c.Duration/2)
	}
	if c.FadeIn+c.FadeOut > c.Duration {
		c.FadeIn, c.FadeOut = min(c.FadeIn, c.Duration/2), min(c.FadeOut, c.Duration/2)
	}
	if overlaps(*t, id, c.Start, c.End()) {
		return p, ErrOverlap
	}
	// A head trim moves Start: text clips may pass one another, so the track
	// is put back in start order (c is not used after this).
	sortClips(t)
	q.tidy()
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
	if !t.Kind.Overlay() && !c.Freeze {
		if a, _ := p.Asset(c.AssetID); sourceBound(t.Kind, a) {
			bound, source = true, a.Duration
		}
	}
	sp := c.EffectiveSpeed()
	// The clips on either side, which only overlay tracks may run into.
	before, after := Us(0), MaxTime+MaxTime
	if !t.Kind.Overlay() {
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
			loSrc := Us(math.Ceil(-float64(c.In) / sp))
			for c.In+scaleFloor(loSrc-1, sp) >= 0 {
				loSrc--
			}
			for c.In+scaleFloor(loSrc, sp) < 0 {
				loSrc++
			}
			lo = max(lo, loSrc)
			headOK := func(d Us) bool {
				in := c.In + scaleFloor(d, sp)
				return in >= 0 && in <= MaxTime && in+scaleUs(c.Duration-d, sp) <= source
			}
			for lo < hi && !headOK(lo) {
				lo++
			}
			for hi > lo && !headOK(hi) {
				hi--
			}
		}
	case Tail:
		lo, hi = MinClip-c.Duration, min(MaxTime-c.Duration, after-c.End())
		if bound {
			maxDur := Us(math.Floor(float64(source-c.In) / sp))
			hiSrc := maxDur - c.Duration
			for c.In+scaleUs(c.Duration+hiSrc+1, sp) <= source {
				hiSrc++
			}
			for c.In+scaleUs(c.Duration+hiSrc, sp) > source {
				hiSrc--
			}
			hi = min(hi, hiSrc)
		}
	default:
		return 0, 0, fmt.Errorf("%w: edge %d", ErrInvalidValue, e)
	}
	return max(lo, -MaxTime), min(hi, MaxTime), nil
}

// SplitClip cuts a clip in two at timeline time at, returning the ID of the
// right half. Both halves must be at least MinClip long. The left half keeps
// the fade in and the right half the fade out: there is no fade at the cut.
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
	right.Transition = Transition{} // the cut of a split is a hard one
	prefix := "c"
	if c.Overlay != nil {
		prefix = "t"
		lo, ro := *c.Overlay, *c.Overlay
		lo.FadeIn, lo.FadeOut = min(lo.FadeIn, left.Duration), 0
		ro.FadeIn, ro.FadeOut = 0, min(ro.FadeOut, right.Duration)
		left.Overlay, right.Overlay = &lo, &ro
	} else {
		left.FadeIn, left.FadeOut = min(c.FadeIn, left.Duration), 0
		right.FadeIn, right.FadeOut = 0, min(c.FadeOut, right.Duration)
		if !c.Freeze {
			if a, ok := p.Asset(c.AssetID); ok && sourceBound(p.Tracks[ti].Kind, a) {
				right.In = c.SourceTime(left.Duration)
				if over := right.In + right.SourceSpan() - a.Duration; over > 0 {
					right.In = max(c.In, right.In-over)
				}
			}
		}
	}
	right.ID = q.newID(prefix)
	q.Tracks[ti].Clips[ci] = left
	q.Tracks[ti].Clips = slices.Insert(q.Tracks[ti].Clips, ci+1, right)
	sortClips(&q.Tracks[ti])
	q.tidy()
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
	q.tidy()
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

// ---- fades, mutes and copies of clips ----

// SetFades sets how long a clip takes to appear and to go. The two together
// may be as long as the clip and no longer. A text clip keeps them in its
// overlay, a clip of media in itself: this sets them wherever they are.
func (p Project) SetFades(id string, in, out Us) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	d := p.Tracks[ti].Clips[ci].Duration
	if in < 0 || out < 0 || in > d || out > d || in+out > d {
		return p, fmt.Errorf("%w: fades longer than the clip", ErrInvalidValue)
	}
	q := p.Clone()
	c := &q.Tracks[ti].Clips[ci]
	if c.Overlay != nil {
		c.Overlay.FadeIn, c.Overlay.FadeOut = in, out
	} else {
		c.FadeIn, c.FadeOut = in, out
	}
	return q, nil
}

// SetClipMute silences the sound of one clip, or lets it be heard again.
// A clip with no sound of its own, as a text or a picture, has none to mute.
func (p Project) SetClipMute(id string, muted bool) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	if !p.sounds(p.Tracks[ti].Clips[ci]) {
		return p, fmt.Errorf("%w: the clip has no sound", ErrInvalidValue)
	}
	q := p.Clone()
	q.Tracks[ti].Clips[ci].Muted = muted
	return q, nil
}

// SetTransform sets how a video or image clip is framed inside the film: its
// scale mode (fit or fill), quarter-turn rotation (0, 90, 180 or 270) and
// horizontal or vertical flip. Only clips on a video track have a picture to
// transform.
func (p Project) SetTransform(id string, tr Transform) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	if p.Tracks[ti].Kind != TrackVideo {
		return p, fmt.Errorf("%w: only a video or image clip can be transformed", ErrWrongTrack)
	}
	if !tr.Valid() {
		return p, fmt.Errorf("%w: transform %+v", ErrInvalidValue, tr)
	}
	q := p.Clone()
	q.Tracks[ti].Clips[ci].Transform = tr.Normalized()
	return q, nil
}

// sounds reports whether a clip has sound of its own: it plays a video or
// a sound file, and is not frozen.
func (p Project) sounds(c Clip) bool {
	a, ok := p.Asset(c.AssetID)
	return ok && c.Overlay == nil && a.Kind != AssetImage && !c.Freeze
}

// DuplicateClip puts a copy of a clip on its track, right after it or, when
// there is no room there, at the end of the track. It returns the copy's ID.
func (p Project) DuplicateClip(id string) (Project, string, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, "", notFound("clip", id)
	}
	if p.ClipCount() >= MaxClips {
		return p, "", fmt.Errorf("%w: clips", ErrTooMany)
	}
	t, c := p.Tracks[ti], p.Tracks[ti].Clips[ci]
	start := c.End()
	if overlaps(t, "", start, start+c.Duration) {
		start = t.End()
	}
	if start > MaxTime {
		return p, "", fmt.Errorf("clip start: %w", ErrOutOfRange)
	}
	q := p.Clone()
	twin := q.Tracks[ti].Clips[ci]
	prefix := "c"
	if twin.Overlay != nil {
		prefix = "t"
		o := *twin.Overlay
		twin.Overlay = &o
	}
	twin.ID, twin.Start = q.newID(prefix), start
	twin.Transition = Transition{} // a copy is joined to nothing
	q.Tracks[ti].Clips = append(q.Tracks[ti].Clips, twin)
	sortClips(&q.Tracks[ti])
	q.tidy()
	return q, twin.ID, nil
}

// DetachAudio sets the sound of a video clip apart from its picture: a clip
// of the same stretch of the same file goes on an audio track, at the same
// time and with the same fades, and the video clip is muted. The sound goes
// to the first audio track with room for it, and to a new audio track when
// none has: never among the music, which it is not. It returns the ID of
// the sound's clip.
func (p Project) DetachAudio(id string) (Project, string, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, "", notFound("clip", id)
	}
	c := p.Tracks[ti].Clips[ci]
	if a, _ := p.Asset(c.AssetID); p.Tracks[ti].Kind != TrackVideo || a.Kind != AssetVideo {
		return p, "", fmt.Errorf("%w: only a video clip has sound to detach", ErrWrongTrack)
	}
	if c.Freeze {
		return p, "", fmt.Errorf("%w: a frozen clip has no sound", ErrInvalidValue)
	}
	if c.Muted {
		return p, "", fmt.Errorf("%w: the clip is muted", ErrInvalidValue)
	}
	if p.ClipCount() >= MaxClips {
		return p, "", fmt.Errorf("%w: clips", ErrTooMany)
	}
	q := p.Clone()
	room := func(t Track) bool { return t.Kind == TrackAudio && !overlaps(t, "", c.Start, c.End()) }
	di := slices.IndexFunc(q.Tracks, room)
	if di < 0 {
		var err error
		if q, _, err = q.AddTrack(TrackAudio); err != nil {
			return p, "", err
		}
		// The new track may have moved the video's.
		ti, ci = q.locate(id)
		di = slices.IndexFunc(q.Tracks, func(t Track) bool { return room(t) && len(t.Clips) == 0 })
	}
	sound := Clip{ID: q.newID("c"), AssetID: c.AssetID, Start: c.Start, In: c.In, Duration: c.Duration, FadeIn: c.FadeIn, FadeOut: c.FadeOut, Speed: c.Speed, Gain: c.Gain}
	q.Tracks[di].Clips = append(q.Tracks[di].Clips, sound)
	sortClips(&q.Tracks[di])
	q.Tracks[ti].Clips[ci].Muted = true
	return q, sound.ID, nil
}

// ---- tracks ----

// AddTrack adds an empty track of a kind and returns its ID. A caption track
// sits at the very top so subtitles draw over video and text overlays. A new
// text track goes above the other text tracks (below any captions), and a new
// video track goes above the other video tracks, so higher tracks draw over
// lower ones. Audio and music tracks go below the others of their kind.
func (p Project) AddTrack(kind TrackKind) (Project, string, error) {
	if !kind.Valid() {
		return p, "", fmt.Errorf("%w: track kind %q", ErrInvalidValue, kind)
	}
	if len(p.Tracks) >= MaxTracks || p.kindCount(kind) >= MaxLanes {
		return p, "", fmt.Errorf("%w: %s tracks", ErrTooMany, kind)
	}
	// last is where the last track of each kind is, -1 for none.
	last := map[TrackKind]int{TrackCaption: -1, TrackText: -1, TrackVideo: -1, TrackAudio: -1, TrackMusic: -1}
	firstText, firstVideo := -1, -1
	for i, t := range p.Tracks {
		if t.Kind == TrackText && firstText < 0 {
			firstText = i
		}
		if t.Kind == TrackVideo && firstVideo < 0 {
			firstVideo = i
		}
		last[t.Kind] = i
	}
	var at int
	switch {
	case kind == TrackCaption:
		if last[TrackCaption] >= 0 {
			at = last[TrackCaption] + 1
		}
	case kind == TrackText:
		if firstText >= 0 {
			at = firstText
		} else {
			at = last[TrackCaption] + 1
		}
	case kind == TrackVideo:
		if firstVideo >= 0 {
			at = firstVideo
		} else {
			at = max(last[TrackCaption], last[TrackText]) + 1
		}
	case last[kind] >= 0:
		at = last[kind] + 1
	case kind == TrackAudio:
		at = max(last[TrackCaption], last[TrackText], last[TrackVideo]) + 1
	case kind == TrackMusic:
		at = max(last[TrackCaption], last[TrackText], last[TrackVideo], last[TrackAudio]) + 1
	default:
		at = 0
	}
	q := p.Clone()
	t := Track{ID: q.newID("k"), Name: kindName(kind), Kind: kind, Volume: 1, Clips: []Clip{}}
	q.Tracks = slices.Insert(q.Tracks, at, t)
	return q, t.ID, nil
}

// RenameTrack gives a track a custom name. A blank name restores the track's
// default name for its kind.
func (p Project) RenameTrack(id, name string) (Project, error) {
	ti := p.trackIndex(id)
	if ti < 0 {
		return p, notFound("track", id)
	}
	name = strings.TrimSpace(name)
	if len(name) > MaxName || !validString(name) {
		return p, fmt.Errorf("%w: track name", ErrInvalidValue)
	}
	if name == "" {
		name = kindName(p.Tracks[ti].Kind)
	}
	q := p.Clone()
	q.Tracks[ti].Name = name
	return q, nil
}

// RemoveTrack takes a track out of the project, with its clips. The last
// video track and the last text track stay: a film has a picture, and a
// place for its titles.
func (p Project) RemoveTrack(id string) (Project, error) {
	ti := p.trackIndex(id)
	if ti < 0 {
		return p, notFound("track", id)
	}
	if k := p.Tracks[ti].Kind; (k == TrackVideo || k == TrackText) && p.kindCount(k) == 1 {
		return p, fmt.Errorf("the last %s track: %w", k, ErrLastTrack)
	}
	q := p.Clone()
	q.Tracks = slices.Delete(q.Tracks, ti, ti+1)
	return q, nil
}
