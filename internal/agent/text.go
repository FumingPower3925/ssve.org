package agent

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/subtitles"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// Look is how a text overlay looks: what add_text and set_text share.
type Look struct {
	Color    *string  `json:"color" maxlen:"9" desc:"#rgb, #rrggbb or #rrggbbaa."`
	Size     *float64 `json:"size" min:"0.02" max:"0.2" desc:"Height of the text as a fraction of the film's height."`
	Preset   *string  `json:"preset" enum:"title,lower_third,caption" desc:"Start from a look: a centered title, a lower third at the bottom left, or a subtitle bar. Other fields then change it."`
	Align    *string  `json:"align" enum:"left,center,right" desc:"Where the text stands across the frame."`
	VAlign   *string  `json:"valign" enum:"top,middle,bottom" desc:"Where the text stands down the frame."`
	Backdrop *string  `json:"backdrop" enum:"none,dark,light,accent" desc:"A plate behind the text."`
	FadeIn   *float64 `json:"fadeInSeconds" min:"0" max:"1099511.627776"`
	FadeOut  *float64 `json:"fadeOutSeconds" min:"0" max:"1099511.627776"`
}

func (l *Look) any() bool {
	return l.Color != nil || l.Size != nil || l.Preset != nil || l.Align != nil || l.VAlign != nil || l.Backdrop != nil || l.FadeIn != nil || l.FadeOut != nil
}

// apply gives the overlay the look asked for, in a film of width by height.
func (l *Look) apply(o timeline.Overlay, width, height int) (timeline.Overlay, error) {
	if l.Preset != nil {
		style := timeline.StyleTitle
		switch *l.Preset {
		case "lower_third":
			style = timeline.StyleLower
		case "caption":
			style = timeline.StyleCaption
		}
		o = o.WithPreset(style, width, height)
	}
	wasLight := o.Backdrop && o.Plate == timeline.PlateLight
	if l.Color != nil {
		if !timeline.ValidColor(*l.Color) {
			return o, invalid("color %q is not #rgb, #rrggbb or #rrggbbaa", *l.Color)
		}
		o.Color = *l.Color
	}
	if l.Size != nil {
		o.Size = timeline.RoundSize(*l.Size)
	}
	if l.Align != nil {
		a := timeline.AlignCenter
		switch *l.Align {
		case "left":
			a = timeline.AlignLeft
		case "right":
			a = timeline.AlignRight
		}
		o = o.WithAlign(a)
	}
	if l.VAlign != nil {
		v := timeline.VMiddle
		switch *l.VAlign {
		case "top":
			v = timeline.VTop
		case "bottom":
			v = timeline.VBottom
		}
		o = o.WithVAlign(v)
	}
	if l.Backdrop != nil {
		switch *l.Backdrop {
		case "none":
			o.Backdrop, o.Plate = false, timeline.PlateDark
		case "dark":
			o.Backdrop, o.Plate = true, timeline.PlateDark
		case "light":
			o.Backdrop, o.Plate = true, timeline.PlateLight
		case "accent":
			o.Backdrop, o.Plate = true, timeline.PlateBar
		}
		// Ink on a dark plate, or white on a light one, cannot be read: a
		// colour that was not asked for follows the plate, as in the editor.
		light := o.Backdrop && o.Plate == timeline.PlateLight
		switch {
		case l.Color != nil:
		case light && strings.EqualFold(o.Color, timeline.DefaultTextColor):
			o.Color = palette.TextInk
		case wasLight && !light && strings.EqualFold(o.Color, palette.TextInk):
			o.Color = timeline.DefaultTextColor
		}
	}
	if l.FadeIn != nil {
		in, err := seconds("fadeInSeconds", *l.FadeIn)
		if err != nil {
			return o, err
		}
		o.FadeIn = in
	}
	if l.FadeOut != nil {
		out, err := seconds("fadeOutSeconds", *l.FadeOut)
		if err != nil {
			return o, err
		}
		o.FadeOut = out
	}
	return o, nil
}

// blank reports whether a text has no words in it.
func blank(text string) bool { return strings.TrimSpace(text) == "" }

const errNoWords = "a text needs some words"

// ---- add_text ----

type addTextArgs struct {
	RevSel
	Text     *string  `json:"text" req:"1" minlen:"1" maxlen:"4096" desc:"The words; a new line starts another line."`
	Start    *float64 `json:"startSeconds" min:"0" max:"1099511.627776" desc:"Where it appears; by default at the playhead."`
	Duration *float64 `json:"durationSeconds" min:"0.1" max:"3600" def:"3"`
	TrackID  *string  `json:"trackId" maxlen:"64" desc:"A text track; by default the top one."`
	Look
}

func addText(e Env, a *addTextArgs) (Plan, error) {
	if blank(*a.Text) {
		return Plan{}, invalid(errNoWords)
	}
	start, dur := e.Playhead(), 3*timeline.Second
	var err error
	if a.Start != nil {
		if start, err = seconds("startSeconds", *a.Start); err != nil {
			return Plan{}, err
		}
	}
	if a.Duration != nil {
		if dur, err = seconds("durationSeconds", *a.Duration); err != nil {
			return Plan{}, err
		}
	}
	var id string
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		var tr timeline.Track
		if a.TrackID != nil {
			var err error
			if tr, err = trackOf(p, *a.TrackID); err != nil {
				return p, err
			}
			if tr.Kind != timeline.TrackText {
				return p, Errorf(CodeWrongTrack, "track %q is a %s track: a text goes on a text track (captions: add_captions)", tr.ID, tr.Kind)
			}
		} else {
			var ok bool
			if tr, ok = p.TrackByKind(timeline.TrackText); !ok {
				return p, Errorf(CodeNotFound, "the project has no text track")
			}
		}
		o := timeline.Overlay{Text: *a.Text}.WithVAlign(timeline.VBottom).WithAlign(timeline.AlignCenter)
		o, err := a.apply(o, p.Width, p.Height)
		if err != nil {
			return p, err
		}
		q, nid, err := p.AddText(tr.ID, start, dur, o)
		id = nid
		return q, err
	}
	plan.Out = clipResult(e, &id, new(string))
	plan.Touched = func() string { return id }
	plan.Said = Said{Tool: "add_text", At: start}
	return plan, nil
}

// ---- set_text ----

type setTextArgs struct {
	RevSel
	ClipID *string `json:"clipId" req:"1" maxlen:"64" desc:"A text or caption clip."`
	Text   *string `json:"text" minlen:"1" maxlen:"4096"`
	Look
}

func setText(e Env, a *setTextArgs) (Plan, error) {
	if a.Text == nil && !a.any() {
		return Plan{}, invalid("give at least one of text, color, size, preset, align, valign, backdrop, fadeInSeconds, fadeOutSeconds")
	}
	if a.Text != nil && blank(*a.Text) {
		return Plan{}, invalid(errNoWords)
	}
	id := *a.ClipID
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		_, cl, err := clipOf(p, id)
		if err != nil {
			return p, err
		}
		if cl.Overlay == nil {
			return p, Errorf(CodeWrongTrack, "clip %q is not a text or caption", id)
		}
		o := *cl.Overlay
		if a.Text != nil {
			o.Text = *a.Text
		}
		if o, err = a.apply(o, p.Width, p.Height); err != nil {
			return p, err
		}
		return p.SetOverlay(id, o)
	}
	plan.Out = clipResult(e, &id, new(string))
	plan.Touched = func() string { return id }
	plan.Said = Said{Tool: "set_text"}
	return plan, nil
}

// ---- captions ----

type cueArgs struct {
	Start *float64 `json:"startSeconds" req:"1" min:"0" max:"1099511.627776"`
	End   *float64 `json:"endSeconds" req:"1" min:"0" max:"1099511.627776" desc:"At least 0.1 s after the start."`
	Text  *string  `json:"text" req:"1" minlen:"1" maxlen:"4096"`
}

type addCaptionsArgs struct {
	RevSel
	Cues []cueArgs `json:"cues" req:"1" minitems:"1" maxitems:"1000"`
}

func addCaptions(e Env, a *addCaptionsArgs) (Plan, error) {
	cues := make([]timeline.SubtitleCue, 0, len(a.Cues))
	for i, c := range a.Cues {
		start, err := seconds("cues.startSeconds", *c.Start)
		if err != nil {
			return Plan{}, err
		}
		end, err := seconds("cues.endSeconds", *c.End)
		if err != nil {
			return Plan{}, err
		}
		if end-start < timeline.MinClip {
			return Plan{}, Errorf(CodeOutOfRange, "cue %d must end at least %s after it starts", i, timeline.MinClip)
		}
		if blank(*c.Text) {
			return Plan{}, invalid("cue %d: %s", i, errNoWords)
		}
		cues = append(cues, timeline.SubtitleCue{Start: start, Duration: end - start, Text: *c.Text})
	}
	return captionsPlan(e, a.RevSel, cues, "add_captions"), nil
}

// captionsPlan adds cues to the Captions track as one change.
func captionsPlan(e Env, r RevSel, cues []timeline.SubtitleCue, tool string) Plan {
	var ids []string
	plan := r.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		q, tid, err := ensureCaptionTrack(p)
		if err != nil {
			return p, err
		}
		q, made, err := q.AddSubtitles(tid, cues)
		ids = made
		return q, err
	}
	plan.Out = func() any {
		return map[string]any{"count": len(ids), "clipIds": ids}
	}
	plan.Touched = func() string {
		if len(ids) > 0 {
			return ids[0]
		}
		return ""
	}
	plan.Said = Said{Tool: tool, N: len(cues)}
	return plan
}

type editCaptionArgs struct {
	RevSel
	ClipID *string  `json:"clipId" req:"1" maxlen:"64" desc:"A caption clip of get_captions."`
	Text   *string  `json:"text" minlen:"1" maxlen:"4096"`
	Start  *float64 `json:"startSeconds" min:"0" max:"1099511.627776"`
	End    *float64 `json:"endSeconds" min:"0" max:"1099511.627776"`
}

func editCaption(e Env, a *editCaptionArgs) (Plan, error) {
	if a.Text == nil && a.Start == nil && a.End == nil {
		return Plan{}, invalid("give at least one of text, startSeconds, endSeconds")
	}
	if a.Text != nil && blank(*a.Text) {
		return Plan{}, invalid(errNoWords)
	}
	var start, end timeline.Us
	var err error
	if a.Start != nil {
		if start, err = seconds("startSeconds", *a.Start); err != nil {
			return Plan{}, err
		}
	}
	if a.End != nil {
		if end, err = seconds("endSeconds", *a.End); err != nil {
			return Plan{}, err
		}
	}
	id := *a.ClipID
	plan := a.plan()
	plan.Edit = func(p timeline.Project) (timeline.Project, error) {
		tr, cl, err := clipOf(p, id)
		if err != nil {
			return p, err
		}
		if !isCaption(tr, cl) {
			return p, Errorf(CodeWrongTrack, "clip %q is not a caption", id)
		}
		if a.Text != nil {
			o := *cl.Overlay
			o.Text = *a.Text
			if p, err = p.SetOverlay(id, o); err != nil {
				return p, err
			}
		}
		newStart, newEnd := cl.Start, cl.End()
		if a.Start != nil {
			newStart = start
		}
		if a.End != nil {
			newEnd = end
		}
		if newEnd-newStart < timeline.MinClip {
			return p, Errorf(CodeOutOfRange, "a caption must last at least %s", timeline.MinClip)
		}
		// Each edge moves in turn; the one that leaves room goes first, so
		// that the caption never gets shorter than the least a clip may be.
		trimHead := func(p timeline.Project) (timeline.Project, error) {
			_, c, _ := p.FindClip(id)
			if c.Start == newStart {
				return p, nil
			}
			return p.TrimClip(id, timeline.Head, newStart-c.Start)
		}
		trimTail := func(p timeline.Project) (timeline.Project, error) {
			_, c, _ := p.FindClip(id)
			if c.End() == newEnd {
				return p, nil
			}
			return p.TrimClip(id, timeline.Tail, newEnd-c.End())
		}
		steps := []func(timeline.Project) (timeline.Project, error){trimTail, trimHead}
		if newEnd-cl.Start < timeline.MinClip {
			steps = []func(timeline.Project) (timeline.Project, error){trimHead, trimTail}
		}
		for _, step := range steps {
			if p, err = step(p); err != nil {
				return p, err
			}
		}
		return p, nil
	}
	plan.Out = func() any {
		m := clipMembers(e, &id, new(string))
		if _, cl, ok := e.Project().FindClip(id); ok && cl.Overlay != nil {
			m["text"] = cl.Overlay.Text
		}
		return m
	}
	plan.Touched = func() string { return id }
	plan.Said = Said{Tool: "edit_caption"}
	return plan, nil
}

type importArgs struct {
	RevSel
	Content *string `json:"content" req:"1" minlen:"1" maxlen:"1000000" desc:"The text of an SRT or WebVTT file."`
	Name    *string `json:"name" maxlen:"1024" desc:"A file name such as talk.vtt, which tells the format; otherwise the WEBVTT header does."`
}

func importSubtitles(e Env, a *importArgs) (Plan, error) {
	cues, _, err := subtitles.Parse([]byte(*a.Content), or(a.Name, ""))
	if err != nil {
		if errors.Is(err, subtitles.ErrTooMany) {
			return Plan{}, Errorf(CodeTooMany, "%s", err)
		}
		return Plan{}, invalid("%s", err)
	}
	tl := make([]timeline.SubtitleCue, 0, len(cues))
	for _, cue := range cues {
		start := max(0, min(cue.Start, timeline.MaxTime))
		dur := min(max(cue.End-cue.Start, timeline.MinClip), timeline.MaxTime)
		text := cutText(cue.Text, timeline.MaxText)
		if strings.TrimSpace(text) == "" {
			continue
		}
		tl = append(tl, timeline.SubtitleCue{Start: start, Duration: dur, Text: text})
	}
	if len(tl) == 0 {
		return Plan{}, invalid("no captions were found in the text")
	}
	return captionsPlan(e, a.RevSel, tl, "import_subtitles"), nil
}

// cutText cuts s to at most n bytes without breaking a letter.
func cutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
