package timeline

import (
	"slices"
	"sort"
)

// VideoLayer says which source frame of a video or image to show, and how
// much of it: Alpha is 1 but while the clip fades in or out.
type VideoLayer struct {
	TrackID string `json:"trackId"`
	ClipID  string `json:"clipId"`
	AssetID string `json:"assetId"`
	Image   bool   `json:"image"`
	// SourceTime is the position in the source asset (0 for images).
	SourceTime Us      `json:"sourceTime"`
	Alpha      float64 `json:"alpha"`
	// Aux marks the incoming picture of a cross-dissolve: it is played by
	// a player of its own, even where its file is the outgoing clip's, so
	// that each goes on from where it was.
	Aux       bool      `json:"aux,omitzero"`
	Speed     float64   `json:"speed,omitzero"`
	Freeze    bool      `json:"freeze,omitzero"`
	Transform Transform `json:"transform,omitzero"`
	Color     Color     `json:"color,omitzero"`
	// SrcWidth, SrcHeight, Matrix and Rect hold the affine placement computed
	// by Place when the source asset's dimensions are known. Rect is set only
	// when Transform.IsPiP() is true.
	SrcWidth  int         `json:"srcWidth,omitzero"`
	SrcHeight int         `json:"srcHeight,omitzero"`
	Matrix    *[6]float64 `json:"matrix,omitempty"`
	Rect      *[4]float64 `json:"rect,omitempty"`
}

// AudioLayer says which source position plays and how loud: the volume of
// its track times the gain of the clip, less while the clip fades in or out.
type AudioLayer struct {
	TrackID    string  `json:"trackId"`
	ClipID     string  `json:"clipId"`
	AssetID    string  `json:"assetId"`
	SourceTime Us      `json:"sourceTime"`
	Gain       float64 `json:"gain"`
	Speed      float64 `json:"speed,omitzero"`
}

// TextLayer is a text or caption overlay at its faded opacity.
type TextLayer struct {
	ClipID  string `json:"clipId"`
	Caption bool   `json:"caption,omitzero"`
	Overlay
	Alpha float64 `json:"alpha"`
}

// Frame is the composition plan at one timestamp. Videos and Texts are in
// drawing order, bottom to top: a video track draws over those below it in
// the project, and all text draws over all video. Audio is every sound that
// plays, mixed together. The slices are never nil, so they encode as [].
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
	p          Project
	assets     map[string]Asset
	dstW, dstH int
	solo       bool // some track is soloed: only the soloed tracks are heard
}

// NewComposer indexes p. The project value must not be modified afterwards,
// which commands never do.
func NewComposer(p Project) *Composer {
	return NewComposerForSize(p, p.Width, p.Height)
}

// NewComposerForSize indexes p and computes layer placement matrices for a
// destination frame of width by height pixels (for example, an export whose
// frame size was rounded to even pixels).
func NewComposerForSize(p Project, width, height int) *Composer {
	return &Composer{p: p, assets: p.assetIndex(), dstW: width, dstH: height, solo: p.Soloing()}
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
		audible := c.p.audible(tr, c.solo)
		if tr.Kind.Overlay() {
			if tr.Muted {
				continue // hidden overlay track
			}
			for _, cl := range tr.Clips {
				if cl.Start > t {
					break // in start order: nothing later is showing
				}
				if t < cl.End() && cl.Overlay != nil {
					f.Texts = append(f.Texts, TextLayer{ClipID: cl.ID, Caption: tr.Kind == TrackCaption || (tr.Kind == TrackText && cl.Overlay.IsCaption()), Overlay: *cl.Overlay, Alpha: cl.Level(t)})
				}
			}
			continue
		}
		i, ok := clipIndexAt(tr.Clips, t)
		if !ok {
			continue
		}
		if tr.Kind == TrackVideo {
			c.composeVideo(&f, tr, i, t)
			continue
		}
		cl := tr.Clips[i]
		if audible && !cl.Muted {
			a := c.assets[cl.AssetID]
			if a.Kind != AssetImage {
				s := tr.AudioSpan(i, a)
				f.Audio = append(f.Audio, AudioLayer{TrackID: tr.ID, ClipID: cl.ID, AssetID: cl.AssetID, SourceTime: cl.SourceTime(t - cl.Start), Gain: tr.Volume * cl.EffectiveGain() * s.Level(t), Speed: cl.Speed})
			}
		}
	}
	return f
}

// composeVideo adds to f what the video track tr shows and sounds at t,
// where its clip at index i covers t: that clip alone, or, in the window of
// a transition at either of its ends, the two clips the transition joins.
func (c *Composer) composeVideo(f *Frame, tr Track, i int, t Us) {
	audible := c.p.audible(tr, c.solo)
	var join Join
	out, in := i, -1 // the outgoing and the incoming clip of a transition, when one plays
	if j, ok := tr.JoinInto(i); ok && t < j.End() {
		join, out, in = j, i-1, i
	} else if j, ok := tr.JoinInto(i + 1); ok && t >= j.Start() {
		join, out, in = j, i, i+1
	}
	layer := func(k int, alpha float64, aux bool) {
		cl := tr.Clips[k]
		asset := c.assets[cl.AssetID]
		image := asset.Kind == AssetImage
		// A clip outside its own time is still played where a transition
		// runs it on or in early: from its source as far as there is any.
		src := cl.SourceTime(t - cl.Start)
		if t < cl.Start || t >= cl.End() {
			src = cl.sourceAt(asset, t)
		}
		if image {
			src = 0
		}
		vl := VideoLayer{
			TrackID: tr.ID, ClipID: cl.ID, AssetID: cl.AssetID, Image: image, Aux: aux,
			SourceTime: src, Alpha: alpha, Speed: cl.Speed, Freeze: cl.Freeze, Transform: cl.Transform, Color: cl.Color,
		}
		if asset.Width > 0 && asset.Height > 0 && c.dstW > 0 && c.dstH > 0 {
			pl := Place(float64(asset.Width), float64(asset.Height), float64(c.dstW), float64(c.dstH), cl.Transform)
			vl.SrcWidth, vl.SrcHeight, vl.Matrix = asset.Width, asset.Height, &pl.Matrix
			if cl.Transform.IsPiP() {
				vl.Rect = &pl.Rect
			}
		}
		f.Videos = append(f.Videos, vl)
	}
	// own is the clip's own fades, less any at an edge a transition has.
	own := func(k int) float64 {
		fin, fout := tr.EffectiveFades(k)
		return tr.Clips[k].levelWith(t, fin, fout)
	}
	if in < 0 {
		layer(i, own(i), false)
	} else {
		p := join.Progress(t)
		aOut, aIn := join.Alphas(p)
		switch {
		case join.Kind == TransitionDip && t < join.Cut:
			layer(out, own(out)*aOut, false)
		case join.Kind == TransitionDip:
			layer(in, own(in)*aIn, false)
		default: // a dissolve: the outgoing picture whole, the incoming over it
			layer(out, own(out)*aOut, false)
			layer(in, own(in)*aIn, true)
		}
	}
	if !audible {
		return
	}
	// The sound of the clips near t whose stretch of it covers t: the
	// clip itself and, in a dissolve, the neighbour it runs into or out of.
	for k := max(0, i-1); k <= min(len(tr.Clips)-1, i+1); k++ {
		cl := tr.Clips[k]
		a := c.assets[cl.AssetID]
		if cl.Muted || cl.Freeze || a.Kind == AssetImage {
			continue
		}
		s := tr.AudioSpan(k, a)
		if !s.Contains(t) {
			continue
		}
		src := s.In + scaleUs(t-s.Start, cl.EffectiveSpeed())
		f.Audio = append(f.Audio, AudioLayer{TrackID: tr.ID, ClipID: cl.ID, AssetID: cl.AssetID, SourceTime: src, Gain: tr.Volume * cl.EffectiveGain() * s.Level(t), Speed: cl.Speed})
	}
}

// clipIndexAt finds the index of the clip covering t among clips in start
// order that do not overlap, as those of every track but text.
func clipIndexAt(clips []Clip, t Us) (int, bool) {
	// The first clip ending after t is the only one that can cover it.
	i := sort.Search(len(clips), func(i int) bool { return clips[i].End() > t })
	return i, i < len(clips) && clips[i].Start <= t
}
