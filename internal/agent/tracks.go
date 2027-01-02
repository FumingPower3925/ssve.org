package agent

import (
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// ---- set_format ----

type formatArgs struct {
	RevSel
	Preset *string `json:"preset" enum:"1080p 16:9,720p 16:9,Vertical 9:16,Square 1:1,Portrait 4:5" desc:"One of the sizes on offer."`
	Width  *int    `json:"width" min:"1" max:"16384" desc:"With height: a size on offer, as get_export_options lists them."`
	Height *int    `json:"height" min:"1" max:"16384"`
}

func setFormat(e Env, a *formatArgs) (Plan, error) {
	if (a.Preset != nil) == (a.Width != nil || a.Height != nil) || (a.Preset == nil) && (a.Width == nil || a.Height == nil) {
		return Plan{}, invalid("give either preset, or width and height")
	}
	var w, h int
	for _, f := range e.Formats() {
		if a.Preset != nil && f.Name == *a.Preset || a.Preset == nil && f.Width == *a.Width && f.Height == *a.Height {
			w, h = f.Width, f.Height
		}
	}
	if w == 0 {
		names := make([]string, 0, 5)
		for _, f := range e.Formats() {
			names = append(names, f.Name)
		}
		return Plan{}, invalid("that is not a size on offer; the sizes are %s", strings.Join(names, ", "))
	}
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) { return p.SetFrame(w, h) }
	plan.Out = func() any { return map[string]any{"width": w, "height": h} }
	plan.Said = Said{Tool: "set_format", W: w, H: h}
	return plan, nil
}

// ---- set_track ----

type setTrackArgs struct {
	RevSel
	TrackID *string  `json:"trackId" req:"1" maxlen:"64"`
	Name    *string  `json:"name" maxlen:"1024" desc:"A new name; blank returns to the default."`
	Volume  *float64 `json:"volume" min:"0" max:"2" desc:"1 is as recorded."`
	Muted   *bool    `json:"muted" desc:"Mute a sound track, or hide a text track."`
	Solo    *bool    `json:"solo" desc:"Hear only this track (and the other soloed ones)."`
}

func setTrack(e Env, a *setTrackArgs) (Plan, error) {
	if a.Name == nil && a.Volume == nil && a.Muted == nil && a.Solo == nil {
		return Plan{}, invalid("give at least one of name, volume, muted, solo")
	}
	id := *a.TrackID
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		if _, err := trackOf(p, id); err != nil {
			return p, err
		}
		var err error
		if a.Name != nil {
			if p, err = p.RenameTrack(id, *a.Name); err != nil {
				return p, err
			}
		}
		if a.Volume != nil {
			if p, err = p.SetVolume(id, *a.Volume); err != nil {
				return p, err
			}
		}
		if a.Muted != nil {
			if p, err = p.SetMute(id, *a.Muted); err != nil {
				return p, err
			}
		}
		if a.Solo != nil {
			if p, err = p.SetSolo(id, *a.Solo); err != nil {
				return p, err
			}
		}
		return p, nil
	}
	plan.Out = func() any {
		m := map[string]any{"trackId": id}
		if tr, ok := e.Project().Track(id); ok {
			m["name"], m["volume"], m["muted"], m["solo"] = tr.Name, tr.Volume, tr.Muted, tr.Solo
		}
		return m
	}
	plan.Said = Said{Tool: "set_track"}
	return plan, nil
}

// ---- add_track, remove_track ----

type addTrackArgs struct {
	RevSel
	Kind *string `json:"kind" req:"1" enum:"text,video,audio,music,caption"`
}

func addTrack(e Env, a *addTrackArgs) (Plan, error) {
	var id string
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		q, tid, err := p.AddTrack(timeline.TrackKind(*a.Kind))
		id = tid
		return q, err
	}
	plan.Out = func() any { return map[string]any{"trackId": id, "label": e.TrackLabel(id)} }
	plan.Said = Said{Tool: "add_track"}
	return plan, nil
}

type removeTrackArgs struct {
	RevSel
	TrackID *string `json:"trackId" req:"1" maxlen:"64"`
}

func removeTrack(e Env, a *removeTrackArgs) (Plan, error) {
	id := *a.TrackID
	removed := 0
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		tr, err := trackOf(p, id)
		if err != nil {
			return p, err
		}
		removed = len(tr.Clips)
		return p.RemoveTrack(id)
	}
	plan.Out = func() any { return map[string]any{"removedTrackId": id, "removedClips": removed} }
	plan.Said = Said{Tool: "remove_track", N: removed}
	return plan, nil
}

// ---- undo, redo ----

type historyArgs struct {
	Rev
	Steps *int `json:"steps" min:"1" max:"20" def:"1" desc:"How many changes."`
}

func undo(_ Env, a *historyArgs) (Plan, error) {
	p := a.plan()
	p.Effect, p.Steps = EffectUndo, or(a.Steps, 1)
	p.Said = Said{Tool: "undo"}
	return p, nil
}

func redo(_ Env, a *historyArgs) (Plan, error) {
	p := a.plan()
	p.Effect, p.Steps = EffectRedo, or(a.Steps, 1)
	p.Said = Said{Tool: "redo"}
	return p, nil
}

// ---- the two that wait for a click ----

func requestExport(_ Env, _ *noArgs) (Plan, error) {
	return Plan{Effect: EffectExport, Said: Said{Tool: "request_export"}}, nil
}

type autoCaptionArgs struct {
	Language *string `json:"language" maxlen:"16" desc:"The language of the speech, as a code such as en, es or ca, or auto to have it detected; the dialog offers it, and the user can change it."`
}

func requestAutoCaption(_ Env, a *autoCaptionArgs) (Plan, error) {
	lang := or(a.Language, "")
	for i := range len(lang) {
		c := lang[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' {
			return Plan{}, invalid("language must be a code such as en or zh-Hans")
		}
	}
	return Plan{Effect: EffectAutoCaption, Language: lang, Said: Said{Tool: "request_auto_caption"}}, nil
}
