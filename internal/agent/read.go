package agent

import (
	"strings"
	"unicode/utf8"

	"github.com/FumingPower3925/ssve.org/internal/subtitles"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// ---- get_project ----

type getProjectArgs struct {
	Detail  *string  `json:"detail" enum:"summary,full" def:"summary" desc:"summary lists each clip briefly; full lists every setting of each clip."`
	TrackID *string  `json:"trackId" maxlen:"64" desc:"List only the clips of this track."`
	From    *float64 `json:"fromSeconds" min:"0" max:"1099511.627776" desc:"List only clips that end after this time."`
	To      *float64 `json:"toSeconds" min:"0" max:"1099511.627776" desc:"List only clips that start before this time."`
}

func getProject(e Env, a *getProjectArgs) (Plan, error) {
	full := or(a.Detail, "summary") == "full"
	from, to := timeline.Us(0), timeline.MaxTime
	var err error
	if a.From != nil {
		if from, err = seconds("fromSeconds", *a.From); err != nil {
			return Plan{}, err
		}
	}
	if a.To != nil {
		if to, err = seconds("toSeconds", *a.To); err != nil {
			return Plan{}, err
		}
	}
	if to < from {
		return Plan{}, invalid("toSeconds must not be before fromSeconds")
	}
	p := e.Project()
	if a.TrackID != nil {
		if _, err := trackOf(p, *a.TrackID); err != nil {
			return Plan{}, err
		}
	}
	return Plan{Out: func() any {
		s := e.Status()
		doc := projectDoc{
			Name: p.Name, Width: p.Width, Height: p.Height, FPS: p.FPS(), Duration: toSeconds(p.Duration()), Playhead: toSeconds(e.Playhead()),
			Playing: s.Playing, Selected: e.Selected(), Dirty: s.Dirty, Exporting: s.Exporting, Recording: s.Recording,
			Assets: make([]assetDoc, 0, len(p.Assets)), Tracks: make([]trackDoc, 0, len(p.Tracks)), Missing: []string{}, Total: p.ClipCount(),
		}
		for _, as := range p.Assets {
			doc.Assets = append(doc.Assets, assetDoc{ID: as.ID, Name: as.Name, Kind: string(as.Kind), Duration: toSeconds(as.Duration), FileLoaded: e.Bound(as.ID), Width: as.Width, Height: as.Height, Music: as.Music})
		}
		for _, as := range p.UsedAssets() {
			if !e.Bound(as.ID) {
				doc.Missing = append(doc.Missing, as.Name)
			}
		}
		listed := 0
		for _, tr := range p.Tracks {
			t := trackDoc{ID: tr.ID, Kind: string(tr.Kind), Label: e.TrackLabel(tr.ID), Name: tr.Name, Muted: tr.Muted, Solo: tr.Solo, Volume: tr.Volume, ClipCount: len(tr.Clips), Clips: []clipDoc{}}
			if a.TrackID == nil || *a.TrackID == tr.ID {
				for _, cl := range tr.Clips {
					if cl.End() <= from || cl.Start >= to {
						continue
					}
					if listed >= maxClipsListed {
						doc.Truncated = true
						break
					}
					listed++
					t.Clips = append(t.Clips, clipInfo(tr, cl, full))
				}
			}
			doc.Tracks = append(doc.Tracks, t)
		}
		return doc
	}}, nil
}

// What get_project answers.
type projectDoc struct {
	Name      string     `json:"name"`
	Width     int        `json:"width"`
	Height    int        `json:"height"`
	FPS       float64    `json:"fps"`
	Duration  float64    `json:"durationSeconds"`
	Playhead  float64    `json:"playheadSeconds"`
	Playing   bool       `json:"playing"`
	Selected  string     `json:"selected"`
	Dirty     bool       `json:"dirty"`
	Exporting bool       `json:"exporting"`
	Recording bool       `json:"recording"`
	Assets    []assetDoc `json:"assets"`
	Tracks    []trackDoc `json:"tracks"`
	Missing   []string   `json:"missingFiles"`
	Total     int        `json:"totalClips"`
	Truncated bool       `json:"truncated"`
}

type assetDoc struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	Duration   float64 `json:"durationSeconds"`
	FileLoaded bool    `json:"fileLoaded"`
	Width      int     `json:"width,omitempty"`
	Height     int     `json:"height,omitempty"`
	Music      bool    `json:"music,omitempty"`
}

type trackDoc struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Label     string    `json:"label"`
	Name      string    `json:"name"`
	Muted     bool      `json:"muted"`
	Solo      bool      `json:"solo"`
	Volume    float64   `json:"volume"`
	ClipCount int       `json:"clipCount"`
	Clips     []clipDoc `json:"clips"`
}

// clipDoc is a clip as the agent reads it: the first fields always, the
// rest in detail full, and only where the clip has them.
type clipDoc struct {
	ID       string  `json:"id"`
	Start    float64 `json:"startSeconds"`
	Duration float64 `json:"durationSeconds"`
	End      float64 `json:"endSeconds"`
	AssetID  string  `json:"assetId,omitempty"`
	Text     *string `json:"text,omitempty"`
	Caption  bool    `json:"caption,omitempty"`
	Freeze   bool    `json:"freeze,omitempty"`

	FadeIn     *float64       `json:"fadeInSeconds,omitempty"`
	FadeOut    *float64       `json:"fadeOutSeconds,omitempty"`
	In         *float64       `json:"inSeconds,omitempty"`
	Speed      *float64       `json:"speed,omitempty"`
	Gain       *float64       `json:"gain,omitempty"`
	Muted      *bool          `json:"muted,omitempty"`
	Look       *lookDoc       `json:"look,omitempty"`
	Transform  *transformDoc  `json:"transform,omitempty"`
	Color      *colorDoc      `json:"color,omitempty"`
	Transition *transitionDoc `json:"transition,omitempty"`
}

type lookDoc struct {
	Color    string  `json:"color"`
	Size     float64 `json:"size"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Align    string  `json:"align"`
	VAlign   string  `json:"valign"`
	Backdrop string  `json:"backdrop"`
	Preset   string  `json:"preset,omitempty"`
}

type transformDoc struct {
	Scale    string  `json:"scale"`
	Rotation int     `json:"rotation"`
	FlipH    bool    `json:"flipH"`
	FlipV    bool    `json:"flipV"`
	PipSize  float64 `json:"pipSize,omitempty"`
	PipX     float64 `json:"pipX,omitempty"`
	PipY     float64 `json:"pipY,omitempty"`
}

type colorDoc struct {
	Brightness int `json:"brightness"`
	Contrast   int `json:"contrast"`
	Saturation int `json:"saturation"`
}

type transitionDoc struct {
	Kind    string  `json:"kind"`
	Seconds float64 `json:"seconds"`
}

// clipInfo describes a clip for the agent.
func clipInfo(tr timeline.Track, cl timeline.Clip, full bool) clipDoc {
	d := clipDoc{ID: cl.ID, Start: toSeconds(cl.Start), Duration: toSeconds(cl.Duration), End: toSeconds(cl.End()), AssetID: cl.AssetID, Freeze: cl.Freeze}
	if o := cl.Overlay; o != nil {
		text := o.Text
		if !full {
			text = clip(text, 120)
		}
		d.Text = &text
		d.Caption = isCaption(tr, cl)
	}
	if !full {
		return d
	}
	in, out := cl.Fades()
	d.FadeIn, d.FadeOut = new(toSeconds(in)), new(toSeconds(out))
	if o := cl.Overlay; o == nil {
		d.In, d.Speed, d.Gain, d.Muted = new(toSeconds(cl.In)), new(cl.EffectiveSpeed()), new(cl.EffectiveGain()), new(cl.Muted)
	} else {
		d.Look = &lookDoc{Color: o.Color, Size: o.Size, X: o.X, Y: o.Y, Align: alignName(o.Align), VAlign: valignName(o.VAlign), Backdrop: backdropName(*o)}
		if o.Style != timeline.StylePlain {
			d.Look.Preset = presetName(o.Style)
		}
	}
	if t := cl.Transform; !t.IsZero() {
		d.Transform = &transformDoc{Scale: scaleName(t.Scale), Rotation: t.Rotation, FlipH: t.FlipH, FlipV: t.FlipV}
		if t.IsPiP() {
			d.Transform.PipSize, d.Transform.PipX, d.Transform.PipY = t.Size, t.PosX, t.PosY
		}
	}
	if c := cl.Color; !c.IsZero() {
		d.Color = &colorDoc{Brightness: c.Brightness, Contrast: c.Contrast, Saturation: c.Saturation}
	}
	if tr := cl.Transition; !tr.IsZero() {
		d.Transition = &transitionDoc{Kind: string(tr.Kind), Seconds: toSeconds(tr.Duration)}
	}
	return d
}

// clip cuts text to at most n bytes, at a letter, and marks the cut.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// ---- get_captions ----

type getCaptionsArgs struct {
	Format *string `json:"format" enum:"json,srt,vtt" def:"json" desc:"json gives cues with clip IDs; srt and vtt give the text of a subtitle file."`
}

func getCaptions(e Env, a *getCaptionsArgs) (Plan, error) {
	format := or(a.Format, "json")
	return Plan{Out: func() any {
		caps := e.Captions()
		if format == "json" {
			cues := make([]cueDoc, 0, len(caps))
			for _, c := range caps {
				cues = append(cues, cueDoc{c.ID, c.TrackID, toSeconds(c.Start), toSeconds(c.End), c.Text})
			}
			return struct {
				Format string   `json:"format"`
				Count  int      `json:"count"`
				Cues   []cueDoc `json:"cues"`
			}{"json", len(cues), cues}
		}
		cues := make([]subtitles.Cue, 0, len(caps))
		for _, c := range caps {
			if strings.TrimSpace(c.Text) != "" {
				cues = append(cues, subtitles.Cue{Start: c.Start, End: c.End, Text: c.Text})
			}
		}
		text := ""
		if len(cues) > 0 {
			if format == "vtt" {
				text = subtitles.FormatVTT(cues)
			} else {
				text = subtitles.FormatSRT(cues)
			}
		}
		return struct {
			Format string `json:"format"`
			Count  int    `json:"count"`
			Text   string `json:"text"`
		}{format, len(cues), text}
	}}, nil
}

type cueDoc struct {
	ClipID  string  `json:"clipId"`
	TrackID string  `json:"trackId"`
	Start   float64 `json:"startSeconds"`
	End     float64 `json:"endSeconds"`
	Text    string  `json:"text"`
}

// ---- get_export_options ----

func getExportOptions(e Env, _ *noArgs) (Plan, error) {
	return Plan{Out: func() any {
		p := e.Project()
		type format struct {
			Name    string `json:"name"`
			Width   int    `json:"width"`
			Height  int    `json:"height"`
			Current bool   `json:"current"`
		}
		formats := []format{}
		for _, f := range e.Formats() {
			formats = append(formats, format{f.Name, f.Width, f.Height, f.Width == p.Width && f.Height == p.Height})
		}
		issue := e.ExportIssue()
		return struct {
			Width      int      `json:"width"`
			Height     int      `json:"height"`
			FPS        float64  `json:"fps"`
			Duration   float64  `json:"durationSeconds"`
			Formats    []format `json:"formats"`
			Kinds      []string `json:"kinds"`
			Qualities  []string `json:"qualities"`
			Exportable bool     `json:"exportable"`
			Issue      string   `json:"issue,omitempty"`
			Note       string   `json:"note"`
		}{p.Width, p.Height, p.FPS(), toSeconds(p.Duration()), formats, []string{"mp4", "wav", "gif"}, []string{"compact", "web", "high"}, issue == "", issue,
			"request_export opens the export dialog; the user chooses and starts the export."}
	}}, nil
}

func alignName(a timeline.Align) string {
	if a == timeline.AlignCenter {
		return "center"
	}
	return string(a)
}

func valignName(v timeline.VAlign) string {
	if v == timeline.VMiddle {
		return "middle"
	}
	return string(v)
}

func scaleName(s timeline.ScaleMode) string {
	if s == timeline.ScaleFill {
		return "fill"
	}
	return "fit"
}

func backdropName(o timeline.Overlay) string {
	switch {
	case !o.Backdrop:
		return "none"
	case o.Plate == timeline.PlateLight:
		return "light"
	case o.Plate == timeline.PlateBar:
		return "accent"
	}
	return "dark"
}

func presetName(s timeline.TextStyle) string {
	if s == timeline.StyleLower {
		return "lower_third"
	}
	return string(s)
}
