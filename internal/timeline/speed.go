package timeline

import (
	"fmt"
	"math"
	"slices"
)

// Playback speed bounds and default freeze-frame length.
const (
	MinSpeed              = 0.25
	MaxSpeed              = 4.0
	DefaultFreezeDuration = 2 * Second
)

// SpeedPresets lists the playback speed presets offered by the editor.
func SpeedPresets() []float64 {
	return []float64{0.25, 0.5, 1, 1.5, 2, 4}
}

// ValidSpeed reports whether s is a supported playback rate (MinSpeed..MaxSpeed).
func ValidSpeed(s float64) bool {
	return finite(s) && s >= MinSpeed && s <= MaxSpeed
}

// NormalizeSpeed collapses 0 and 1.0 to 0 so default 1x speed is omitted in JSON.
func NormalizeSpeed(s float64) float64 {
	if s == 0 || s == 1 {
		return 0
	}
	return s
}

// EffectiveSpeed returns the clip's playback speed: 1.0 when unset or frozen.
func (c Clip) EffectiveSpeed() float64 {
	if c.Freeze || c.Speed == 0 {
		return 1
	}
	return c.Speed
}

// SourceSpan is how much source media time the clip consumes across its
// timeline Duration. Frozen clips hold one frame at In and consume 0 span.
func (c Clip) SourceSpan() Us {
	if c.Freeze {
		return 0
	}
	return scaleUs(c.Duration, c.EffectiveSpeed())
}

// SourceTime maps timeline offset dt (typically t - c.Start) to the exact
// source media timestamp. Frozen clips always sample c.In.
func (c Clip) SourceTime(dt Us) Us {
	if c.Freeze || dt <= 0 {
		return c.In
	}
	return c.In + scaleUs(dt, c.EffectiveSpeed())
}

// scaleUs scales a non-negative duration by speed using int64 truncation,
// preserving exact integer identity at 1x.
func scaleUs(d Us, speed float64) Us {
	if speed == 0 || speed == 1 {
		return d
	}
	return Us(int64(float64(d) * speed))
}

// scaleFloor scales a signed delta by speed using floor so head trims keep
// c.In + SourceSpan bounded by the original source end.
func scaleFloor(delta Us, speed float64) Us {
	if speed == 0 || speed == 1 {
		return delta
	}
	return Us(math.Floor(float64(delta) * speed))
}

// SetClipSpeed changes the playback rate of a video or audio clip (0.25..4)
// and scales its timeline duration to keep the same source span. When the
// clip grows longer and would overlap the next clip on its track, downstream
// clips on that track ripple right by the exact overlap. Fades that no longer
// fit shrink.
func (p Project) SetClipSpeed(id string, speed float64) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	if !ValidSpeed(speed) {
		return p, fmt.Errorf("%w: speed %v", ErrInvalidValue, speed)
	}
	t := p.Tracks[ti]
	c := t.Clips[ci]
	if t.Kind == TrackText || c.Freeze {
		return p, fmt.Errorf("%w: speed applies only to video and audio clips", ErrInvalidValue)
	}
	a, ok := p.Asset(c.AssetID)
	if !ok || !sourceBound(t.Kind, a) {
		return p, fmt.Errorf("%w: speed applies only to video and audio clips", ErrInvalidValue)
	}

	norm := NormalizeSpeed(speed)
	if norm == c.Speed {
		return p.Clone(), nil
	}
	eff := speed
	if norm == 0 {
		eff = 1
	}

	srcSpan := c.SourceSpan()
	newDur := Us(math.Round(float64(srcSpan) / eff))
	newDur = max(MinClip, min(newDur, MaxTime))
	for newDur > MinClip && c.In+scaleUs(newDur, eff) > a.Duration {
		newDur--
	}
	if c.In+scaleUs(newDur, eff) > a.Duration {
		return p, fmt.Errorf("speed: %w", ErrOutOfRange)
	}

	// Ripple downstream clips on the same track if expanding past the next clip.
	var shift Us
	if ci+1 < len(t.Clips) {
		if over := c.Start + newDur - t.Clips[ci+1].Start; over > 0 {
			shift = over
			for j := ci + 1; j < len(t.Clips); j++ {
				if t.Clips[j].Start+shift > MaxTime {
					return p, fmt.Errorf("speed: %w", ErrOutOfRange)
				}
			}
		}
	}

	q := p.Clone()
	qt := &q.Tracks[ti]
	qc := &qt.Clips[ci]
	qc.Speed = norm
	qc.Duration = newDur
	if qc.FadeIn+qc.FadeOut > qc.Duration {
		qc.FadeIn, qc.FadeOut = min(qc.FadeIn, qc.Duration/2), min(qc.FadeOut, qc.Duration/2)
	}
	if shift > 0 {
		for j := ci + 1; j < len(qt.Clips); j++ {
			qt.Clips[j].Start += shift
		}
	}
	q.tidy()
	return q, nil
}

// FreezeFrameAt inserts a frozen still clip of duration freezeDur (defaulting
// to DefaultFreezeDuration when 0) sampling the exact source frame of clipID
// at timeline time at.
//
// When at lies strictly inside clipID (at least MinClip from both ends), the
// clip is split at at, the frozen clip is placed at [at, at+freezeDur), and
// the right half and any clips after it on the same track ripple right by
// freezeDur. When at is near the start or end edge, the frozen clip is placed
// immediately before or after clipID and clips after it ripple right by
// freezeDur. The frozen clip inherits the clip's Transform, emits zero audio,
// and returns its new clip ID.
func (p Project) FreezeFrameAt(clipID string, at, freezeDur Us) (Project, string, error) {
	if freezeDur == 0 {
		freezeDur = DefaultFreezeDuration
	}
	if freezeDur < MinClip || freezeDur > MaxTime {
		return p, "", fmt.Errorf("freeze: %w", ErrOutOfRange)
	}
	ti, ci := p.locate(clipID)
	if ti < 0 {
		return p, "", notFound("clip", clipID)
	}
	t := p.Tracks[ti]
	c := t.Clips[ci]
	a, ok := p.Asset(c.AssetID)
	if !ok || t.Kind != TrackVideo || a.Kind != AssetVideo {
		return p, "", fmt.Errorf("%w: only a video clip can be frozen", ErrWrongTrack)
	}
	if c.Freeze {
		return p, "", fmt.Errorf("%w: clip is already a freeze frame", ErrInvalidValue)
	}
	if at < c.Start || at > c.End() {
		return p, "", fmt.Errorf("freeze: %w", ErrOutOfRange)
	}

	srcTime := c.SourceTime(at - c.Start)
	if a.Duration > 0 && srcTime >= a.Duration {
		srcTime = a.Duration - 1
	}

	strictlyInside := at-c.Start >= MinClip && c.End()-at >= MinClip
	if strictlyInside {
		if p.ClipCount()+2 > MaxClips {
			return p, "", fmt.Errorf("%w: clips", ErrTooMany)
		}
		if at+freezeDur > MaxTime {
			return p, "", fmt.Errorf("freeze: %w", ErrOutOfRange)
		}
		for j := ci + 1; j < len(t.Clips); j++ {
			if t.Clips[j].Start+freezeDur > MaxTime {
				return p, "", fmt.Errorf("freeze: %w", ErrOutOfRange)
			}
		}
		q := p.Clone()
		qt := &q.Tracks[ti]
		left, right := c, c
		left.Duration = at - c.Start
		left.FadeIn, left.FadeOut = min(c.FadeIn, left.Duration), 0

		right.ID = q.newID("c")
		right.Start = at + freezeDur
		right.Duration = c.End() - at
		right.FadeIn, right.FadeOut = 0, min(c.FadeOut, right.Duration)
		right.Transition = Transition{}
		right.In = c.SourceTime(left.Duration)
		if over := right.In + right.SourceSpan() - a.Duration; over > 0 {
			right.In = max(c.In, right.In-over)
		}

		freeze := Clip{
			ID:        q.newID("c"),
			AssetID:   c.AssetID,
			Start:     at,
			In:        srcTime,
			Duration:  freezeDur,
			Freeze:    true,
			Transform: c.Transform,
			Color:     c.Color,
		}

		for j := ci + 1; j < len(qt.Clips); j++ {
			qt.Clips[j].Start += freezeDur
		}
		qt.Clips[ci] = left
		qt.Clips = slices.Insert(qt.Clips, ci+1, freeze, right)
		q.tidy()
		return q, freeze.ID, nil
	}

	// Near or at an edge: insert before (near start) or after (near end).
	if p.ClipCount()+1 > MaxClips {
		return p, "", fmt.Errorf("%w: clips", ErrTooMany)
	}
	beforeStart := at-c.Start < MinClip
	if beforeStart {
		for j := ci; j < len(t.Clips); j++ {
			if t.Clips[j].Start+freezeDur > MaxTime {
				return p, "", fmt.Errorf("freeze: %w", ErrOutOfRange)
			}
		}
		q := p.Clone()
		qt := &q.Tracks[ti]
		freeze := Clip{
			ID:        q.newID("c"),
			AssetID:   c.AssetID,
			Start:     c.Start,
			In:        srcTime,
			Duration:  freezeDur,
			Freeze:    true,
			Transform: c.Transform,
			Color:     c.Color,
		}
		// The still is now what the clip before is joined to.
		freeze.Transition, qt.Clips[ci].Transition = qt.Clips[ci].Transition, Transition{}
		for j := ci; j < len(qt.Clips); j++ {
			qt.Clips[j].Start += freezeDur
		}
		qt.Clips = slices.Insert(qt.Clips, ci, freeze)
		q.tidy()
		return q, freeze.ID, nil
	}

	// Near or at the end edge.
	if c.End() > MaxTime {
		return p, "", fmt.Errorf("freeze: %w", ErrOutOfRange)
	}
	for j := ci + 1; j < len(t.Clips); j++ {
		if t.Clips[j].Start+freezeDur > MaxTime {
			return p, "", fmt.Errorf("freeze: %w", ErrOutOfRange)
		}
	}
	q := p.Clone()
	qt := &q.Tracks[ti]
	freeze := Clip{
		ID:        q.newID("c"),
		AssetID:   c.AssetID,
		Start:     c.End(),
		In:        srcTime,
		Duration:  freezeDur,
		Freeze:    true,
		Transform: c.Transform,
		Color:     c.Color,
	}
	for j := ci + 1; j < len(qt.Clips); j++ {
		qt.Clips[j].Start += freezeDur
	}
	qt.Clips = slices.Insert(qt.Clips, ci+1, freeze)
	q.tidy()
	return q, freeze.ID, nil
}
