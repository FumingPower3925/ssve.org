package timeline

import (
	"fmt"
	"math"
)

// TransitionKind says how a video track passes from one clip to the next
// when they touch. The zero value is no transition: a hard cut.
type TransitionKind string

// The transition kinds.
const (
	// TransitionNone is a hard cut. It is the zero value, and is omitted
	// in JSON.
	TransitionNone TransitionKind = ""
	// TransitionDissolve cross-dissolves: the incoming picture comes up
	// over the outgoing one while the outgoing sound gives way to the
	// incoming.
	TransitionDissolve TransitionKind = "dissolve"
	// TransitionDip dips to black: the outgoing clip fades down to black
	// by the cut, and the incoming clip comes up from black after it.
	TransitionDip TransitionKind = "dip"
)

// Valid reports whether k is a kind the editor knows, including none.
func (k TransitionKind) Valid() bool {
	return k == TransitionNone || k == TransitionDissolve || k == TransitionDip
}

// TransitionKinds lists the kinds a person can choose, in the order the
// editor offers them: none first.
func TransitionKinds() []TransitionKind {
	return []TransitionKind{TransitionNone, TransitionDissolve, TransitionDip}
}

// The length of a transition: the time across the cut over which the two
// clips are blended. It is centred on the cut, so half of it lies before
// the cut and half after.
const (
	MinTransition     = 100 * Millisecond
	MaxTransition     = 2 * Second
	DefaultTransition = 500 * Millisecond
)

// TransitionPresets lists the lengths the editor offers.
func TransitionPresets() []Us {
	return []Us{300 * Millisecond, 500 * Millisecond, Second}
}

// Transition is how a video clip is reached from the clip before it. It is
// kept by the incoming clip, and means something only while that clip
// touches the one before it on its track (its Start is that clip's End).
// Its zero value is a hard cut.
//
// The transition is centred on the cut. Across the window
// [cut − d/2, cut + d/2] the outgoing clip runs on past its end and the
// incoming clip runs in before its start, each from its source where the
// source has the frames and holding its last or first frame where it has
// not. No clip is moved or lengthened: a film is as long with a transition
// as without.
type Transition struct {
	Kind TransitionKind `json:"kind,omitempty"`
	// Duration is the length of the window, in the range MinTransition to
	// MaxTransition. What plays is less when a neighbouring clip is short
	// (see Join).
	Duration Us `json:"duration,omitzero"`
}

// IsZero reports whether tr is a hard cut.
func (tr Transition) IsZero() bool { return tr.Kind == TransitionNone && tr.Duration == 0 }

// Valid reports whether tr is a hard cut, or a known kind with a length in
// range.
func (tr Transition) Valid() bool {
	if tr.Kind == TransitionNone {
		return tr.Duration == 0
	}
	return tr.Kind.Valid() && tr.Duration >= MinTransition && tr.Duration <= MaxTransition
}

// Normalized puts tr in the form a project keeps: a hard cut has no
// length, a length of 0 becomes the default, and any other is brought into
// range. A kind the editor does not know is left for Validate to refuse.
func (tr Transition) Normalized() Transition {
	if tr.Kind == TransitionNone {
		return Transition{}
	}
	if tr.Duration == 0 {
		tr.Duration = DefaultTransition
	}
	tr.Duration = max(MinTransition, min(tr.Duration, MaxTransition))
	return tr
}

// Join is a transition as it plays: the cut it is centred on and the
// window it covers, after its length has been held to what the clips on
// either side allow.
type Join struct {
	Kind TransitionKind
	// Cut is where the outgoing clip ends and the incoming one starts.
	Cut Us
	// Length is the window's length: always even, so that the two halves
	// are equal, and at most half the shorter of the two clips. The
	// windows of the two ends of a clip then never meet.
	Length Us
}

// Half is how far the window reaches to either side of the cut.
func (j Join) Half() Us { return j.Length / 2 }

// Start is where the window begins.
func (j Join) Start() Us { return j.Cut - j.Half() }

// End is where the window ends.
func (j Join) End() Us { return j.Cut + j.Half() }

// Contains reports whether t is in the window, which is half-open.
func (j Join) Contains(t Us) bool { return t >= j.Start() && t < j.End() }

// Progress is how far t is through the window: 0 where it begins, 1/2 at
// the cut and 1 where it ends.
func (j Join) Progress(t Us) float64 {
	if j.Length <= 0 {
		return 1
	}
	return max(0, min(1, float64(t-j.Start())/float64(j.Length)))
}

// Alphas is how much of the outgoing and of the incoming picture shows
// at progress p of the window, each before the clip's own fades. A
// dissolve draws the outgoing picture whole and the incoming one over it at
// the alpha given, so what shows is their blend. A dip fades the outgoing
// picture to nothing by the cut and the incoming one up from nothing after
// it, along the curve of Ease: under each alone lies black.
func (j Join) Alphas(p float64) (out, in float64) {
	if j.Kind == TransitionDip {
		if p < 0.5 {
			return Ease(1 - 2*p), 0
		}
		return 0, Ease(2*p - 1)
	}
	return 1, Ease(p)
}

// joinLength is the length a transition of tr plays between two clips.
func joinLength(tr Transition, prev, next Clip) Us {
	d := min(tr.Duration, MaxTransition, prev.Duration/2, next.Duration/2)
	return max(0, d) &^ 1
}

// JoinInto is the transition that plays into the clip at index i of a
// video track, from the clip before it. It reports false when there is
// none: the clip has no transition, it does not touch the clip before it,
// or the clips are too short for it to have any length.
func (t Track) JoinInto(i int) (Join, bool) {
	if t.Kind != TrackVideo || i <= 0 || i >= len(t.Clips) {
		return Join{}, false
	}
	prev, c := t.Clips[i-1], t.Clips[i]
	if c.Transition.Kind == TransitionNone || !c.Transition.Kind.Valid() || prev.End() != c.Start {
		return Join{}, false
	}
	n := joinLength(c.Transition, prev, c)
	if n <= 0 {
		return Join{}, false
	}
	return Join{Kind: c.Transition.Kind, Cut: c.Start, Length: n}, true
}

// EffectiveFades are the fades of the clip at index i that show: a clip
// gives up the fade at an edge where a transition plays, which takes its
// place.
func (t Track) EffectiveFades(i int) (in, out Us) {
	in, out = t.Clips[i].Fades()
	if _, ok := t.JoinInto(i); ok {
		in = 0
	}
	if _, ok := t.JoinInto(i + 1); ok {
		out = 0
	}
	return in, out
}

// CanTransition reports whether the clip can have a transition: it is on a
// video track and touches the clip before it.
func (p Project) CanTransition(id string) bool {
	ti, ci := p.locate(id)
	if ti < 0 || p.Tracks[ti].Kind != TrackVideo || ci == 0 {
		return false
	}
	t := p.Tracks[ti]
	return t.Clips[ci-1].End() == t.Clips[ci].Start
}

// TransitionLength is the length of the window of the transition into the
// clip as it plays, 0 when there is none.
func (p Project) TransitionLength(id string) Us {
	ti, ci := p.locate(id)
	if ti < 0 {
		return 0
	}
	j, _ := p.Tracks[ti].JoinInto(ci)
	return j.Length
}

// SetClipTransition sets how the clip is reached from the clip before it: a
// cross-dissolve or a dip to black of a length from MinTransition to
// MaxTransition (0 asks for DefaultTransition), or a hard cut for the zero
// Transition. The clip must be on a video track and touch the clip before
// it. The fades of the clips at the cut give way to the transition, and
// come back when it is taken off.
func (p Project) SetClipTransition(id string, tr Transition) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	if p.Tracks[ti].Kind != TrackVideo {
		return p, fmt.Errorf("%w: only a clip of a video track has a transition", ErrWrongTrack)
	}
	if !tr.Kind.Valid() {
		return p, fmt.Errorf("%w: transition %q", ErrInvalidValue, tr.Kind)
	}
	if tr.Duration < 0 || tr.Duration > MaxTime {
		return p, fmt.Errorf("%w: transition length %d", ErrOutOfRange, tr.Duration)
	}
	tr = tr.Normalized()
	if !tr.IsZero() && !p.CanTransition(id) {
		return p, fmt.Errorf("%w: a transition needs a clip right before it", ErrInvalidValue)
	}
	q := p.Clone()
	q.Tracks[ti].Clips[ci].Transition = tr
	return q, nil
}

// tidy clears the transitions that no longer have a clip touching before
// them, as after a clip has moved, shrunk or gone, so that one never
// comes back to life beside a new neighbour.
func (p *Project) tidy() {
	for i := range p.Tracks {
		t := &p.Tracks[i]
		for j := range t.Clips {
			c := &t.Clips[j]
			if c.Transition.IsZero() {
				continue
			}
			if t.Kind != TrackVideo || j == 0 || t.Clips[j-1].End() != c.Start {
				c.Transition = Transition{}
			}
		}
	}
}

// ---- how a transition plays ----

// sourceAt is the time of the source that plays at timeline time t, for a
// time that may lie outside the clip: the source runs on past the clip's
// end and back before its start at the clip's speed, and holds its last
// frame and its first where it has no more. A still and a picture hold
// where they are.
func (c Clip) sourceAt(a Asset, t Us) Us {
	if c.Freeze {
		return c.In
	}
	if a.Kind == AssetImage {
		return 0
	}
	dt := t - c.Start
	s := c.In
	if dt > 0 {
		s += scaleUs(dt, c.EffectiveSpeed())
	} else if dt < 0 {
		s += scaleFloor(dt, c.EffectiveSpeed())
	}
	s = max(0, s)
	if a.Duration > 0 && s >= a.Duration {
		s = a.Duration - 1
	}
	return s
}

// AudioSpan is the stretch of a clip's source that sounds, laid on the
// timeline: the clip's own, or, where a cross-dissolve plays at one of its
// ends, the clip with as much of its source beyond the end, or before the
// start, as the source holds up to half the window. Its fades are those of
// the clip where it has not a transition, and at an end with one the ramp
// that takes the sound out or in across the window. In is the source time
// at Start, and the source plays on from it at the clip's speed.
type AudioSpan struct {
	Start, In, Duration Us
	FadeIn, FadeOut     Us
}

// End is where the span stops.
func (s AudioSpan) End() Us { return s.Start + s.Duration }

// Contains reports whether the span sounds at t.
func (s AudioSpan) Contains(t Us) bool { return t >= s.Start && t < s.End() }

// Level is how much of the sound plays at t, along the curve of Ease.
func (s AudioSpan) Level(t Us) float64 {
	a := 1.0
	if s.FadeIn > 0 && t-s.Start < s.FadeIn {
		a = float64(t-s.Start) / float64(s.FadeIn)
	}
	if s.FadeOut > 0 && s.End()-t < s.FadeOut {
		a = min(a, float64(s.End()-t)/float64(s.FadeOut))
	}
	return Ease(a)
}

// AudioSpan is the sound of the clip at index i of the track, whose asset
// is a. Across a dissolve the outgoing sound falls and the incoming sound
// rises along Ease over the window (a crossfade whose two halves add up to
// whole), and across a dip each is faded to silence by the cut and up from
// silence after it, as its picture is.
func (t Track) AudioSpan(i int, a Asset) AudioSpan {
	c := t.Clips[i]
	s := AudioSpan{Start: c.Start, In: c.In, Duration: c.Duration}
	s.FadeIn, s.FadeOut = t.EffectiveFades(i)
	speed := c.EffectiveSpeed()
	if j, ok := t.JoinInto(i); ok {
		s.FadeIn = j.Half()
		if j.Kind == TransitionDissolve {
			// Lead in with the source there is before the clip.
			lead := min(j.Half(), Us(math.Floor(float64(c.In)/speed)))
			lead = max(0, lead)
			s.Start -= lead
			s.Duration += lead
			s.In = max(0, c.In-scaleUs(lead, speed))
			s.FadeIn = j.Half() + lead
		}
	}
	if j, ok := t.JoinInto(i + 1); ok {
		s.FadeOut = j.Half()
		if j.Kind == TransitionDissolve {
			// Carry on with the source there is after the clip.
			left := max(0, a.Duration-(c.In+c.SourceSpan()))
			tail := min(j.Half(), Us(math.Floor(float64(left)/speed)))
			tail = max(0, tail)
			s.Duration += tail
			s.FadeOut = j.Half() + tail
		}
	}
	return s
}
