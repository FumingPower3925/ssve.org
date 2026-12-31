package timeline

// VideoLayer says which source frame to show.
type VideoLayer struct {
	ClipID  string `json:"clipId"`
	AssetID string `json:"assetId"`
	Image   bool   `json:"image"`
	// SourceTime is the position in the source asset (0 for images).
	SourceTime Ms `json:"sourceTime"`
}

// AudioLayer says which source sample position plays and how loud.
type AudioLayer struct {
	Track      TrackKind `json:"track"`
	ClipID     string    `json:"clipId"`
	AssetID    string    `json:"assetId"`
	SourceTime Ms        `json:"sourceTime"`
	Gain       float64   `json:"gain"`
}

// TextLayer is a text overlay at its faded opacity.
type TextLayer struct {
	ClipID string `json:"clipId"`
	Overlay
	Alpha float64 `json:"alpha"`
}

// Frame is the composition plan at one timestamp.
type Frame struct {
	T     Ms           `json:"t"`
	Video *VideoLayer  `json:"video"` // null: black
	Audio []AudioLayer `json:"audio"`
	Texts []TextLayer  `json:"texts"`
}

// Compose returns what is on screen and audible at time t (clips are
// half-open: [Start, End)).
func (p Project) Compose(t Ms) Frame {
	f := Frame{T: t, Audio: []AudioLayer{}, Texts: []TextLayer{}} // never nil: they encode as []
	for _, tr := range p.Tracks {
		for _, c := range tr.Clips {
			if t < c.Start || t >= c.End() {
				continue
			}
			src := c.In + (t - c.Start)
			switch tr.Kind {
			case TrackVideo:
				a, _ := p.Asset(c.AssetID)
				if a.Kind == AssetImage {
					f.Video = &VideoLayer{ClipID: c.ID, AssetID: c.AssetID, Image: true}
				} else {
					f.Video = &VideoLayer{ClipID: c.ID, AssetID: c.AssetID, SourceTime: src}
					if !tr.Muted && tr.Volume > 0 {
						f.Audio = append(f.Audio, AudioLayer{tr.Kind, c.ID, c.AssetID, src, tr.Volume})
					}
				}
			case TrackAudio, TrackMusic:
				if !tr.Muted && tr.Volume > 0 {
					f.Audio = append(f.Audio, AudioLayer{tr.Kind, c.ID, c.AssetID, src, tr.Volume})
				}
			case TrackText:
				f.Texts = append(f.Texts, TextLayer{ClipID: c.ID, Overlay: *c.Overlay, Alpha: alpha(c, t)})
			}
		}
	}
	return f
}

// alpha is the fade-in/fade-out opacity of a text clip at t.
func alpha(c Clip, t Ms) float64 {
	a := 1.0
	o := c.Overlay
	if o.FadeIn > 0 && t-c.Start < o.FadeIn {
		a = float64(t-c.Start) / float64(o.FadeIn)
	}
	if o.FadeOut > 0 && c.End()-t < o.FadeOut {
		a = min(a, float64(c.End()-t)/float64(o.FadeOut))
	}
	return max(0, min(1, a))
}
