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
	SourceTime Us        `json:"sourceTime"`
	Alpha      float64   `json:"alpha"`
	Speed      float64   `json:"speed,omitzero"`
	Freeze     bool      `json:"freeze,omitzero"`
	Transform  Transform `json:"transform,omitzero"`
	// SrcWidth, SrcHeight and Matrix hold the affine placement computed by
	// Place when the source asset's dimensions are known.
	SrcWidth  int         `json:"srcWidth,omitzero"`
	SrcHeight int         `json:"srcHeight,omitzero"`
	Matrix    *[6]float64 `json:"matrix,omitempty"`
}

// AudioLayer says which source position plays and how loud: the volume of
// its track, less while the clip fades in or out.
type AudioLayer struct {
	TrackID    string  `json:"trackId"`
	ClipID     string  `json:"clipId"`
	AssetID    string  `json:"assetId"`
	SourceTime Us      `json:"sourceTime"`
	Gain       float64 `json:"gain"`
	Speed      float64 `json:"speed,omitzero"`
}

// TextLayer is a text overlay at its faded opacity.
type TextLayer struct {
	ClipID string `json:"clipId"`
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
	return &Composer{p: p, assets: p.assetIndex(), dstW: width, dstH: height}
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
					f.Texts = append(f.Texts, TextLayer{ClipID: cl.ID, Overlay: *cl.Overlay, Alpha: cl.Level(t)})
				}
			}
			continue
		}
		cl, ok := clipAt(tr.Clips, t)
		if !ok {
			continue
		}
		src, level := cl.SourceTime(t-cl.Start), cl.Level(t)
		asset := c.assets[cl.AssetID]
		image := asset.Kind == AssetImage
		if tr.Kind == TrackVideo {
			if image {
				src = 0
			}
			vl := VideoLayer{
				TrackID: tr.ID, ClipID: cl.ID, AssetID: cl.AssetID, Image: image,
				SourceTime: src, Alpha: level, Speed: cl.Speed, Freeze: cl.Freeze, Transform: cl.Transform,
			}
			if asset.Width > 0 && asset.Height > 0 && c.dstW > 0 && c.dstH > 0 {
				m := Place(float64(asset.Width), float64(asset.Height), float64(c.dstW), float64(c.dstH), cl.Transform).Matrix
				vl.SrcWidth, vl.SrcHeight, vl.Matrix = asset.Width, asset.Height, &m
			}
			f.Videos = append(f.Videos, vl)
		}
		if audible && !image && !cl.Muted && !cl.Freeze {
			f.Audio = append(f.Audio, AudioLayer{TrackID: tr.ID, ClipID: cl.ID, AssetID: cl.AssetID, SourceTime: src, Gain: tr.Volume * level, Speed: cl.Speed})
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
