package agent

import (
	"errors"
	"math"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// ---- moving the playhead and the selection ----

type seekArgs struct {
	Seconds *float64 `json:"seconds" req:"1" min:"0" max:"1099511.627776" desc:"Time of the film."`
}

func seek(e Env, a *seekArgs) (Plan, error) {
	at, err := seconds("seconds", *a.Seconds)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Effect: EffectSeek, At: at, Out: func() any {
		return map[string]any{"playheadSeconds": toSeconds(e.Playhead())}
	}}, nil
}

type selectArgs struct {
	ClipID *string `json:"clipId" nullable:"1" maxlen:"64" desc:"The clip to select; null or left out selects none."`
}

func selectClip(e Env, a *selectArgs) (Plan, error) {
	id := or(a.ClipID, "")
	if id != "" {
		if _, _, err := clipOf(e.Project(), id); err != nil {
			return Plan{}, err
		}
	}
	return Plan{Effect: EffectSelect, Clip: id, Out: func() any { return map[string]any{"selected": e.Selected()} }}, nil
}

// ---- add_clip ----

type addClipArgs struct {
	RevSel
	AssetID *string  `json:"assetId" req:"1" maxlen:"64" desc:"An asset of get_project whose file is loaded."`
	TrackID *string  `json:"trackId" maxlen:"64" desc:"The track to put it on; by default the video track for a picture, the audio or music track for a sound."`
	Start   *float64 `json:"startSeconds" min:"0" max:"1099511.627776" desc:"Where on the film; by default at the playhead, or the end of the track if there is no room."`
}

func addClip(e Env, a *addClipArgs) (Plan, error) {
	p := e.Project()
	asset, ok := p.Asset(*a.AssetID)
	if !ok {
		return Plan{}, Errorf(CodeNotFound, "no asset %q in the project", *a.AssetID)
	}
	if !e.Bound(asset.ID) {
		return Plan{}, invalid("the file of asset %q is not loaded in the editor: the user must add it again", asset.ID)
	}
	start := e.Playhead()
	if a.Start != nil {
		var err error
		if start, err = seconds("startSeconds", *a.Start); err != nil {
			return Plan{}, err
		}
	}
	var id, track string
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		var tr timeline.Track
		var err error
		if a.TrackID != nil {
			if tr, err = trackOf(p, *a.TrackID); err != nil {
				return p, err
			}
		} else if p, tr, err = withHome(p, homeKind(asset)); err != nil {
			return p, err
		}
		q, cid, err := p.AddClip(tr.ID, asset.ID, start)
		if errors.Is(err, timeline.ErrOverlap) && a.Start == nil {
			q, cid, err = p.AddClip(tr.ID, asset.ID, tr.End())
		}
		id, track = cid, tr.ID
		return q, err
	}
	plan.Out = clipResult(e, &id, &track)
	plan.Touched = func() string { return id }
	plan.Said = Said{Tool: "add_clip", At: start}
	return plan, nil
}

// clipResult answers the clip an edit made or changed.
func clipResult(e Env, id, track *string) func() any {
	return func() any { return clipMembers(e, id, track) }
}

// clipMembers names the clip a change made, and where it is.
func clipMembers(e Env, id, track *string) map[string]any {
	m := map[string]any{"clipId": *id}
	if tr, cl, ok := e.Project().FindClip(*id); ok {
		m["trackId"] = tr.ID
		m["startSeconds"], m["durationSeconds"], m["endSeconds"] = toSeconds(cl.Start), toSeconds(cl.Duration), toSeconds(cl.End())
	} else if *track != "" {
		m["trackId"] = *track
	}
	return m
}

// ---- split_clip ----

type splitArgs struct {
	RevSel
	ClipID *string  `json:"clipId" req:"1" maxlen:"64"`
	At     *float64 `json:"atSeconds" req:"1" min:"0" max:"1099511.627776" desc:"Time of the film, inside the clip."`
}

func splitClip(e Env, a *splitArgs) (Plan, error) {
	at, err := seconds("atSeconds", *a.At)
	if err != nil {
		return Plan{}, err
	}
	id := *a.ClipID
	var right string
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		q, r, err := p.SplitClip(id, at)
		right = r
		return q, err
	}
	plan.Out = func() any {
		m := clipMembers(e, &right, new(string))
		m["leftClipId"], m["rightClipId"] = id, right
		return m
	}
	plan.Touched = func() string { return right }
	plan.Said = Said{Tool: "split_clip", At: at}
	return plan, nil
}

// ---- trim_clip ----

type trimArgs struct {
	RevSel
	ClipID *string  `json:"clipId" req:"1" maxlen:"64"`
	Edge   *string  `json:"edge" req:"1" enum:"head,tail" desc:"head is the start of the clip, tail its end."`
	To     *float64 `json:"toSeconds" req:"1" min:"0" max:"1099511.627776" desc:"Where the edge goes, as a time of the film."`
}

func trimClip(e Env, a *trimArgs) (Plan, error) {
	to, err := seconds("toSeconds", *a.To)
	if err != nil {
		return Plan{}, err
	}
	id, edge := *a.ClipID, timeline.Tail
	if *a.Edge == "head" {
		edge = timeline.Head
	}
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		_, cl, err := clipOf(p, id)
		if err != nil {
			return p, err
		}
		at := cl.End()
		if edge == timeline.Head {
			at = cl.Start
		}
		delta := to - at
		lo, hi, err := p.TrimRange(id, edge)
		if err != nil {
			return p, err
		}
		if delta < lo || delta > hi {
			return p, Errorf(CodeOutOfRange, "the %s of this clip can be moved to between %g and %g seconds", *a.Edge, toSeconds(at+lo), toSeconds(at+hi))
		}
		return p.TrimClip(id, edge, delta)
	}
	plan.Out = clipResult(e, &id, new(string))
	plan.Touched = func() string { return id }
	plan.Said = Said{Tool: "trim_clip"}
	return plan, nil
}

// ---- move_clip ----

type moveArgs struct {
	RevSel
	ClipID  *string  `json:"clipId" req:"1" maxlen:"64"`
	Start   *float64 `json:"startSeconds" req:"1" min:"0" max:"1099511.627776"`
	TrackID *string  `json:"trackId" maxlen:"64" desc:"Another track of the clip's kind; by default it stays on its track."`
}

func moveClip(e Env, a *moveArgs) (Plan, error) {
	start, err := seconds("startSeconds", *a.Start)
	if err != nil {
		return Plan{}, err
	}
	id := *a.ClipID
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		tr, _, err := clipOf(p, id)
		if err != nil {
			return p, err
		}
		if a.TrackID == nil || *a.TrackID == tr.ID {
			return p.MoveClip(id, start)
		}
		return p.MoveClipToTrack(id, *a.TrackID, start)
	}
	plan.Out = clipResult(e, &id, new(string))
	plan.Touched = func() string { return id }
	plan.Said = Said{Tool: "move_clip", At: start}
	return plan, nil
}

// ---- delete_clip, duplicate_clip, detach_audio ----

type clipArgs struct {
	RevSel
	ClipID *string `json:"clipId" req:"1" maxlen:"64"`
}

func deleteClip(e Env, a *clipArgs) (Plan, error) {
	id := *a.ClipID
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) { return p.DeleteClip(id) }
	plan.Out = func() any { return map[string]any{"deletedClipId": id} }
	plan.Said = Said{Tool: "delete_clip"}
	return plan, nil
}

func duplicateClip(e Env, a *clipArgs) (Plan, error) {
	id := *a.ClipID
	var twin string
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		q, t, err := p.DuplicateClip(id)
		twin = t
		return q, err
	}
	plan.Out = clipResult(e, &twin, new(string))
	plan.Touched = func() string { return twin }
	plan.Said = Said{Tool: "duplicate_clip"}
	return plan, nil
}

func detachAudio(e Env, a *clipArgs) (Plan, error) {
	id := *a.ClipID
	var sound string
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		q, s, err := p.DetachAudio(id)
		sound = s
		return q, err
	}
	plan.Out = func() any {
		m := clipMembers(e, &sound, new(string))
		m["audioClipId"], m["videoClipId"] = sound, id
		return m
	}
	plan.Touched = func() string { return sound }
	plan.Said = Said{Tool: "detach_audio"}
	return plan, nil
}

// ---- freeze_frame ----

type freezeArgs struct {
	RevSel
	ClipID   *string  `json:"clipId" req:"1" maxlen:"64" desc:"A clip of a video track."`
	At       *float64 `json:"atSeconds" req:"1" min:"0" max:"1099511.627776" desc:"The time of the film whose picture is held; inside the clip."`
	Duration *float64 `json:"durationSeconds" min:"0.1" max:"600" def:"2" desc:"How long the still lasts."`
}

func freezeFrame(e Env, a *freezeArgs) (Plan, error) {
	at, err := seconds("atSeconds", *a.At)
	if err != nil {
		return Plan{}, err
	}
	dur := timeline.Us(0)
	if a.Duration != nil {
		if dur, err = seconds("durationSeconds", *a.Duration); err != nil {
			return Plan{}, err
		}
	}
	id := *a.ClipID
	var still string
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		q, s, err := p.FreezeFrameAt(id, at, dur)
		still = s
		return q, err
	}
	plan.Out = func() any {
		m := clipMembers(e, &still, new(string))
		m["freezeClipId"] = still
		return m
	}
	plan.Touched = func() string { return still }
	plan.Said = Said{Tool: "freeze_frame", At: at}
	return plan, nil
}

// ---- set_clip ----

type colorArgs struct {
	Brightness *int `json:"brightness" min:"-100" max:"100" desc:"0 is as recorded."`
	Contrast   *int `json:"contrast" min:"-100" max:"100"`
	Saturation *int `json:"saturation" min:"-100" max:"100" desc:"-100 is gray."`
}

type transformArgs struct {
	Scale    *string `json:"scale" enum:"fit,fill" desc:"fit shows the whole picture; fill covers the frame and crops."`
	Rotation *int    `json:"rotation" enum:"0,90,180,270" desc:"Quarter turns clockwise, in degrees."`
	FlipH    *bool   `json:"flipH"`
	FlipV    *bool   `json:"flipV"`
}

type pipArgs struct {
	Preset *string  `json:"preset" enum:"full,top_left,top_right,bottom_left,bottom_right" desc:"full returns to the full frame; a corner makes a small inset."`
	Size   *float64 `json:"size" min:"0.15" max:"1" desc:"Size of the inset as a fraction of the frame; 1 is full frame."`
	PosX   *float64 `json:"posX" min:"-1" max:"1" desc:"-1 left edge, 1 right edge."`
	PosY   *float64 `json:"posY" min:"-1" max:"1" desc:"-1 top edge, 1 bottom edge."`
}

type transitionArgs struct {
	Kind    *string  `json:"kind" req:"1" enum:"none,dissolve,dip" desc:"How the clip is reached from the clip right before it on its track."`
	Seconds *float64 `json:"seconds" min:"0.1" max:"2" def:"0.5"`
}

type setClipArgs struct {
	RevSel
	ClipID     *string         `json:"clipId" req:"1" maxlen:"64"`
	Speed      *float64        `json:"speed" min:"0.25" max:"4" desc:"Playback rate of a video or audio clip; 1 is normal. It changes the clip's length."`
	Gain       *float64        `json:"gain" min:"0" max:"2" desc:"Loudness of the clip's own sound; 1 is as recorded."`
	Muted      *bool           `json:"muted" desc:"Silence the clip's own sound."`
	FadeIn     *float64        `json:"fadeInSeconds" min:"0" max:"1099511.627776"`
	FadeOut    *float64        `json:"fadeOutSeconds" min:"0" max:"1099511.627776"`
	Color      *colorArgs      `json:"color" desc:"For a clip of a video track."`
	Transform  *transformArgs  `json:"transform" desc:"For a clip of a video track."`
	PiP        *pipArgs        `json:"pip" desc:"Picture-in-picture placement, for a clip of a video track."`
	Transition *transitionArgs `json:"transition" desc:"For a clip of a video track that touches the clip before it."`
}

func setClip(e Env, a *setClipArgs) (Plan, error) {
	if a.Speed == nil && a.Gain == nil && a.Muted == nil && a.FadeIn == nil && a.FadeOut == nil && a.Color == nil && a.Transform == nil && a.PiP == nil && a.Transition == nil {
		return Plan{}, invalid("give at least one of speed, gain, muted, fadeInSeconds, fadeOutSeconds, color, transform, pip, transition")
	}
	var fadeIn, fadeOut timeline.Us
	var err error
	if a.FadeIn != nil {
		if fadeIn, err = seconds("fadeInSeconds", *a.FadeIn); err != nil {
			return Plan{}, err
		}
	}
	if a.FadeOut != nil {
		if fadeOut, err = seconds("fadeOutSeconds", *a.FadeOut); err != nil {
			return Plan{}, err
		}
	}
	tr := timeline.Transition{}
	if t := a.Transition; t != nil && *t.Kind != "none" {
		tr.Kind = timeline.TransitionKind(*t.Kind)
		if t.Seconds != nil {
			tr.Duration = timeline.Us(math.Round(*t.Seconds * 1e6))
		}
	}
	id := *a.ClipID
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		if _, _, err := clipOf(p, id); err != nil {
			return p, err
		}
		cur := func() timeline.Clip { _, c, _ := p.FindClip(id); return c }
		var err error
		if a.Speed != nil {
			if p, err = p.SetClipSpeed(id, *a.Speed); err != nil {
				return p, err
			}
		}
		if a.Gain != nil {
			if p, err = p.SetClipGain(id, *a.Gain); err != nil {
				return p, err
			}
		}
		if a.Muted != nil {
			if p, err = p.SetClipMute(id, *a.Muted); err != nil {
				return p, err
			}
		}
		if a.FadeIn != nil || a.FadeOut != nil {
			in, out := cur().Fades()
			if a.FadeIn != nil {
				in = fadeIn
			}
			if a.FadeOut != nil {
				out = fadeOut
			}
			if p, err = p.SetFades(id, in, out); err != nil {
				return p, err
			}
		}
		if c := a.Color; c != nil {
			col := cur().Color
			col.Brightness, col.Contrast, col.Saturation = or(c.Brightness, col.Brightness), or(c.Contrast, col.Contrast), or(c.Saturation, col.Saturation)
			if p, err = p.SetClipColor(id, col); err != nil {
				return p, err
			}
		}
		if a.Transform != nil || a.PiP != nil {
			t := cur().Transform
			if x := a.Transform; x != nil {
				if x.Scale != nil {
					t.Scale = timeline.ScaleFit
					if *x.Scale == "fill" {
						t.Scale = timeline.ScaleFill
					}
				}
				t.Rotation = or(x.Rotation, t.Rotation)
				t.FlipH, t.FlipV = or(x.FlipH, t.FlipH), or(x.FlipV, t.FlipV)
			}
			if x := a.PiP; x != nil {
				if x.Preset != nil {
					t = t.WithPiPPreset(pipPreset(*x.Preset))
				}
				if x.Size != nil {
					t.Size = math.Round(*x.Size*100) / 100
					if t.Size >= timeline.MaxPiPSize {
						t.Size = 0
					}
				}
				t.PosX, t.PosY = or(x.PosX, t.PosX), or(x.PosY, t.PosY)
			}
			if p, err = p.SetTransform(id, t.Normalized()); err != nil {
				return p, err
			}
		}
		if a.Transition != nil {
			if p, err = p.SetClipTransition(id, tr); err != nil {
				return p, err
			}
		}
		return p, nil
	}
	plan.Out = clipResult(e, &id, new(string))
	plan.Touched = func() string { return id }
	plan.Said = Said{Tool: "set_clip"}
	return plan, nil
}

func pipPreset(name string) timeline.PiPPreset {
	switch name {
	case "top_left":
		return timeline.PiPTL
	case "top_right":
		return timeline.PiPTR
	case "bottom_left":
		return timeline.PiPBL
	case "bottom_right":
		return timeline.PiPBR
	}
	return timeline.PiPFull
}
