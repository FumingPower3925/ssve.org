package timeline

import (
	"fmt"
	"math"
)

// The range of a clip's gain, a factor on top of its track's volume: 1 is
// the sound as it was recorded, 2 (+6 dB) the loudest.
const (
	// MaxGain is the loudest gain of a clip.
	MaxGain = 2.0
	// MinGain is what a request for a gain of 0% is kept as: in a project
	// file a gain of 0 says that there is none set, which is unity, so the
	// softest gain that is kept is one nobody can hear (-60 dB).
	MinGain = 0.001
	// NormalizeTarget is the peak a clip is brought to by Normalize: -1 dBFS.
	NormalizeTarget = 0.891
	// NormalizeMin and NormalizeMax bound the gain Normalize chooses.
	NormalizeMin = 0.1
	NormalizeMax = MaxGain
)

// ValidGain reports whether g is a gain a clip may be given: a factor from
// 0 to MaxGain.
func ValidGain(g float64) bool { return finite(g) && g >= 0 && g <= MaxGain }

// NormalizeGain collapses a gain of 1 to 0, so that the default is omitted
// from a project file: 0 and 1 both mean unity.
func NormalizeGain(g float64) float64 {
	if g == 1 {
		return 0
	}
	return g
}

// EffectiveGain is the factor the clip's sound is scaled by, apart from its
// track's volume and its fades: 1 when none is set.
func (c Clip) EffectiveGain() float64 {
	if c.Gain == 0 {
		return 1
	}
	return max(0, min(c.Gain, MaxGain))
}

// PeakGain is the gain that brings a sound whose loudest sample is peak (of
// 1, as decoded) to NormalizeTarget, within NormalizeMin and NormalizeMax.
// ok is false for a sound with no peak to speak of, which is silent.
func PeakGain(peak float64) (gain float64, ok bool) {
	if !finite(peak) || peak < 1e-5 {
		return 1, false
	}
	return max(NormalizeMin, min(NormalizeMax, NormalizeTarget/peak)), true
}

// Soloing reports whether any track is soloed: then only the soloed tracks
// are heard.
func (p Project) Soloing() bool {
	for _, t := range p.Tracks {
		if t.Solo {
			return true
		}
	}
	return false
}

// Audible reports whether track t of p is heard at all: it is not muted, its
// volume is above nothing and, if any track is soloed, it is one of them.
// A track of text is never heard.
func (p Project) Audible(t Track) bool {
	return p.audible(t, p.Soloing())
}

func (p Project) audible(t Track, soloing bool) bool {
	return !t.Kind.Overlay() && !t.Muted && t.Volume > 0 && (!soloing || t.Solo)
}

// SetSolo solos or unsolos a track: while any track is soloed, only the
// soloed tracks are heard (unless they are muted themselves). A text or
// caption track has no sound to solo.
func (p Project) SetSolo(trackID string, solo bool) (Project, error) {
	ti := p.trackIndex(trackID)
	if ti < 0 {
		return p, notFound("track", trackID)
	}
	if p.Tracks[ti].Kind.Overlay() {
		return p, fmt.Errorf("%w: a text track has no sound to solo", ErrWrongTrack)
	}
	q := p.Clone()
	q.Tracks[ti].Solo = solo
	return q, nil
}

// SetClipGain sets the gain of one clip's sound, 0..MaxGain as a factor of
// the sound as it was recorded. A gain of 0 is kept as MinGain and one of 1
// as none at all. A clip with no sound of its own has no gain.
func (p Project) SetClipGain(id string, gain float64) (Project, error) {
	ti, ci := p.locate(id)
	if ti < 0 {
		return p, notFound("clip", id)
	}
	if !ValidGain(gain) {
		return p, fmt.Errorf("%w: gain %v", ErrInvalidValue, gain)
	}
	if !p.sounds(p.Tracks[ti].Clips[ci]) {
		return p, fmt.Errorf("%w: the clip has no sound", ErrInvalidValue)
	}
	if gain == 0 {
		gain = MinGain
	}
	q := p.Clone()
	q.Tracks[ti].Clips[ci].Gain = NormalizeGain(gain)
	return q, nil
}

// NormalizeClip sets the gain of a clip so that the loudest sample of its
// sound, which is peak (of 1, in the source as decoded), comes to
// NormalizeTarget. It returns ErrInvalidValue for a silent clip.
func (p Project) NormalizeClip(id string, peak float64) (Project, float64, error) {
	g, ok := PeakGain(peak)
	if !ok {
		return p, 0, fmt.Errorf("%w: the clip is silent", ErrInvalidValue)
	}
	q, err := p.SetClipGain(id, math.Round(g*1000)/1000)
	if err != nil {
		return p, 0, err
	}
	_, c, _ := q.FindClip(id)
	return q, c.EffectiveGain(), nil
}
