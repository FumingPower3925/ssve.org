package timeline

import (
	"slices"
	"sort"
)

// VideoLayer says which source frame of a video or image to show.
type VideoLayer struct {
	TrackID string `json:"trackId"`
	ClipID  string `json:"clipId"`
	AssetID string `json:"assetId"`
	Image   bool   `json:"image"`
	// SourceTime is the position in the source asset (0 for images).
	SourceTime Us `json:"sourceTime"`
}

// AudioLayer says which source position plays and how loud.
type AudioLayer struct {
	TrackID    string  `json:"trackId"`
	ClipID     string  `json:"clipId"`
	AssetID    string  `json:"assetId"`
	SourceTime Us      `json:"sourceTime"`
	Gain       float64 `json:"gain"`
}

// TextLayer is a text overlay at its faded opacity.
type TextLayer struct {
	ClipID string `json:"clipId"`
	Overlay
	Alpha float64 `json:"alpha"`
}

// Frame is the composition plan at one timestamp. Videos and Texts are in
// drawing order, bottom to top; all text draws over all video. The slices
// are never nil, so they encode as [].
type Frame struct {
	T      Us           `json:"t"`
	Videos []VideoLayer `json:"videos"`
	Audio  []AudioLayer `json:"audio"`
	Texts  []TextLayer  `json:"texts"`
}

// Composer answers what shows and sounds at a time for one project value.
// It indexes the project's assets once, so make one per project value and
// reuse it for every frame: a preview while the project is unchanged, an
// export from start to end.
type Composer struct {
	p      Project
	assets map[string]Asset
}

// NewComposer indexes p. The project value must not be modified afterwards,
// which commands never do.
func NewComposer(p Project) *Composer {
	return &Composer{p: p, assets: p.assetIndex()}
}

// Project returns the project the composer was made for.
func (c *Composer) Project() Project { return c.p }

// Compose is NewComposer(p).Frame(t), for a single frame.
func (p Project) Compose(t Us) Frame { return NewComposer(p).Frame(t) }

// Frame returns what is on screen and audible at time t. Clips are
// half-open: a clip covers [Start, End).
func (c *Composer) Frame(t Us) Frame {
	f := Frame{T: t, Videos: []VideoLayer{}, Audio: []AudioLayer{}, Texts: []TextLayer{}}
	// Tracks are listed top to bottom; layers are wanted bottom to top.
	for _, tr := range slices.Backward(c.p.Tracks) {
		audible := !tr.Muted && tr.Volume > 0
		if tr.Kind == TrackText {
			for _, cl := range tr.Clips {
				if cl.Start > t {
					break // in start order: nothing later is showing
				}
				if t < cl.End() && cl.Overlay != nil {
					f.Texts = append(f.Texts, TextLayer{ClipID: cl.ID, Overlay: *cl.Overlay, Alpha: alpha(cl, t)})
				}
			}
			continue
		}
		cl, ok := clipAt(tr.Clips, t)
		if !ok {
			continue
		}
		src := cl.In + (t - cl.Start)
		switch tr.Kind {
		case TrackVideo:
			if c.assets[cl.AssetID].Kind == AssetImage {
				f.Videos = append(f.Videos, VideoLayer{TrackID: tr.ID, ClipID: cl.ID, AssetID: cl.AssetID, Image: true})
				continue
			}
			f.Videos = append(f.Videos, VideoLayer{TrackID: tr.ID, ClipID: cl.ID, AssetID: cl.AssetID, SourceTime: src})
			if audible {
				f.Audio = append(f.Audio, AudioLayer{TrackID: tr.ID, ClipID: cl.ID, AssetID: cl.AssetID, SourceTime: src, Gain: tr.Volume})
			}
		case TrackAudio, TrackMusic:
			if audible {
				f.Audio = append(f.Audio, AudioLayer{TrackID: tr.ID, ClipID: cl.ID, AssetID: cl.AssetID, SourceTime: src, Gain: tr.Volume})
			}
		}
	}
	return f
}

// clipAt finds the clip covering t among clips in start order that do not
// overlap, as those of every track but text.
func clipAt(clips []Clip, t Us) (Clip, bool) {
	// The first clip ending after t is the only one that can cover it.
	i := sort.Search(len(clips), func(i int) bool { return clips[i].End() > t })
	if i < len(clips) && clips[i].Start <= t {
		return clips[i], true
	}
	return Clip{}, false
}

// alpha is the fade-in/fade-out opacity of a text clip at t.
func alpha(c Clip, t Us) float64 {
	a := 1.0
	o := c.Overlay
	if o == nil {
		return a
	}
	if o.FadeIn > 0 && t-c.Start < o.FadeIn {
		a = float64(t-c.Start) / float64(o.FadeIn)
	}
	if o.FadeOut > 0 && c.End()-t < o.FadeOut {
		a = min(a, float64(c.End()-t)/float64(o.FadeOut))
	}
	return max(0, min(1, a))
}
