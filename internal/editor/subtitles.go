package editor

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/FumingPower3925/ssve.org/internal/subtitles"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// CaptionCueNudge is the timing step used by the cue editor's -0.1s / +0.1s buttons.
const CaptionCueNudge = 100 * timeline.Millisecond

// CaptionItem describes one timed caption clip on a Captions track for the
// cue list editor, ordered chronologically.
type CaptionItem struct {
	ID       string
	TrackID  string
	Start    timeline.Us
	End      timeline.Us
	Duration timeline.Us
	Text     string
}

// OpenSubtitles asks the host for a subtitle file (.srt or .vtt).
func (c *Controller) OpenSubtitles() {
	defer c.flush()
	if !c.editable() {
		return
	}
	if err := c.host.PickSubtitles(); err != nil {
		c.tell(c.sentence(err))
	}
}

// ensureCaptionTrack returns the first Captions track of p, creating one at
// the top of the timeline if none exists yet.
func ensureCaptionTrack(p timeline.Project) (timeline.Project, string, error) {
	if tr, ok := p.TrackByKind(timeline.TrackCaption); ok {
		return p, tr.ID, nil
	}
	return p.AddTrack(timeline.TrackCaption)
}

// captionDurationFor picks a clean default cue duration at start, stopping
// before the next existing caption cue if one starts within DefaultCaptionSpan.
func captionDurationFor(p timeline.Project, trackID string, start timeline.Us) timeline.Us {
	dur := DefaultCaptionSpan
	if tr, ok := p.Track(trackID); ok {
		for _, cl := range tr.Clips {
			if cl.Start > start && cl.Start-start < dur {
				if gap := cl.Start - start; gap >= timeline.MinClip {
					dur = gap
				}
				break
			}
		}
	}
	return max(timeline.MinClip, min(dur, timeline.MaxTime))
}

// ImportSubtitles parses an SRT or WebVTT file and adds its cues to the
// dedicated Captions track (creating it automatically if needed) in a single
// atomic undo step. If the file is malformed or empty, it reports a localized
// error without modifying the project.
func (c *Controller) ImportSubtitles(name string, data []byte) error {
	defer c.flush()
	if !c.editable() {
		return errors.New(c.status)
	}
	cues, _, err := subtitles.Parse(data, name)
	if err != nil {
		msg := c.subtitleError(err)
		c.tell(msg)
		return errors.New(msg)
	}
	n, err := c.placeCues(cues, c.T("No captions were found in this file."))
	if err != nil {
		return err
	}
	c.say("Imported %d caption(s).", n)
	return nil
}

// placeCues adds cues to the dedicated Captions track (creating it if
// needed) as one undo step, selects the first and answers how many it added.
// Cues that hold no words are left out; if none is left, it says empty and
// changes nothing.
func (c *Controller) placeCues(cues []subtitles.Cue, empty string) (int, error) {
	tlCues := make([]timeline.SubtitleCue, 0, len(cues))
	for _, cue := range cues {
		start := max(0, min(cue.Start, timeline.MaxTime))
		dur := max(cue.End-cue.Start, timeline.MinClip)
		dur = min(dur, timeline.MaxTime)
		text := truncateUTF8(cue.Text, timeline.MaxText)
		if strings.TrimSpace(text) == "" {
			continue
		}
		tlCues = append(tlCues, timeline.SubtitleCue{Start: start, Duration: dur, Text: text})
	}
	if len(tlCues) == 0 {
		c.tell(empty)
		return 0, errors.New(empty)
	}
	first := c.ed.Project().Duration() == 0
	var ids []string
	var applyErr error
	if !c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, tid, err := ensureCaptionTrack(p)
		if err != nil {
			applyErr = err
			return p, err
		}
		q, made, err := q.AddSubtitles(tid, tlCues)
		if err != nil {
			applyErr = err
			return p, err
		}
		ids = made
		return q, nil
	}) {
		return 0, applyErr
	}
	if len(ids) > 0 {
		c.selectClip(ids[0])
	}
	if first {
		c.fit(true)
	}
	return len(ids), nil
}

// AddCaption inserts a timed caption at the playhead onto the dedicated
// Captions track (creating the track automatically if needed) and selects it.
func (c *Controller) AddCaption() {
	defer c.flush()
	c.addCaptionAt(c.playhead, false)
}

// AddCaptionAt inserts a timed caption at timeline time start onto the
// dedicated Captions track and selects it.
func (c *Controller) AddCaptionAt(start timeline.Us) {
	defer c.flush()
	c.addCaptionAt(max(0, min(start, timeline.MaxTime)), true)
}

func (c *Controller) addCaptionAt(start timeline.Us, here bool) {
	if !c.editable() {
		return
	}
	first := c.ed.Project().Duration() == 0
	var id string
	if !c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, tid, err := ensureCaptionTrack(p)
		if err != nil {
			return p, err
		}
		dur := captionDurationFor(q, tid, start)
		o := timeline.Overlay{Text: c.T(DefaultCaption), Subtitle: true}.WithPreset(timeline.StyleCaption, q.Width, q.Height)
		q, nid, err := q.AddText(tid, start, dur, o)
		if err != nil {
			return p, err
		}
		id = nid
		return q, nil
	}) {
		return
	}
	c.selectClip(id)
	if first {
		c.fit(true)
	}
	if here {
		c.say("Caption added here.")
	} else {
		c.say("Caption added at the playhead.")
	}
}

// AddNextCaption appends a new timed caption immediately after afterClipID
// (or after the last caption cue if empty), seeks the playhead to it, and
// selects it in one undoable step.
func (c *Controller) AddNextCaption(afterClipID string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	p := c.ed.Project()
	start := c.playhead
	if tr, cl, ok := p.FindClip(afterClipID); ok && tr.Kind == timeline.TrackCaption {
		start = min(cl.End(), timeline.MaxTime)
	} else if items := c.CaptionItems(); len(items) > 0 {
		start = min(items[len(items)-1].End, timeline.MaxTime)
	}
	first := p.Duration() == 0
	var id string
	if !c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, tid, err := ensureCaptionTrack(p)
		if err != nil {
			return p, err
		}
		dur := captionDurationFor(q, tid, start)
		o := timeline.Overlay{Text: c.T(DefaultCaption), Subtitle: true}.WithPreset(timeline.StyleCaption, q.Width, q.Height)
		q, nid, err := q.AddText(tid, start, dur, o)
		if err != nil {
			return p, err
		}
		id = nid
		return q, nil
	}) {
		return
	}
	c.selectClip(id)
	c.seek(start)
	c.reveal()
	if first {
		c.fit(true)
	}
	c.say("Added next caption at %s.", FormatTime(start))
}

// splitCaptionText splits multi-line or multi-word cue text cleanly across two
// halves when splitting a caption cue.
func splitCaptionText(text string) (left, right string) {
	if lines := strings.Split(text, "\n"); len(lines) >= 2 {
		mid := len(lines) / 2
		l := strings.TrimSpace(strings.Join(lines[:mid], "\n"))
		r := strings.TrimSpace(strings.Join(lines[mid:], "\n"))
		if l != "" && r != "" {
			return l, r
		}
	}
	if words := strings.Fields(text); len(words) >= 2 {
		mid := len(words) / 2
		return strings.Join(words[:mid], " "), strings.Join(words[mid:], " ")
	}
	return text, text
}

// SplitCaption splits caption clip id at the playhead (when strictly inside
// the cue) or at its midpoint, distributing multi-line or multi-word text
// cleanly across the two halves in a single atomic undo step.
func (c *Controller) SplitCaption(id string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	tr, cl, ok := c.ed.Project().FindClip(id)
	if !ok || !isCaption(tr, cl) {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	at := c.playhead
	if at-cl.Start < timeline.MinClip || cl.End()-at < timeline.MinClip {
		at = cl.Start + cl.Duration/2
	}
	if at-cl.Start < timeline.MinClip || cl.End()-at < timeline.MinClip {
		c.say("Too close to the clip's edge: each part must last at least %s.", c.Length(timeline.MinClip))
		return
	}
	leftText, rightText := splitCaptionText(cl.Overlay.Text)
	var rightID string
	if !c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, rid, err := p.SplitClip(id, at)
		if err != nil {
			return p, err
		}
		if _, lcl, ok := q.FindClip(id); ok && lcl.Overlay != nil && lcl.Overlay.Text != leftText {
			lo := *lcl.Overlay
			lo.Text = leftText
			if q, err = q.SetOverlay(id, lo); err != nil {
				return p, err
			}
		}
		if _, rcl, ok := q.FindClip(rid); ok && rcl.Overlay != nil && rcl.Overlay.Text != rightText {
			ro := *rcl.Overlay
			ro.Text = rightText
			if q, err = q.SetOverlay(rid, ro); err != nil {
				return p, err
			}
		}
		rightID = rid
		return q, nil
	}) {
		return
	}
	c.selectClip(rightID)
	c.seek(at)
	c.reveal()
	c.say("Caption split.")
}

// NudgeCueStart shifts a caption cue's start edge by delta (keeping its end
// fixed) in one undoable step, clamped to TrimRange.
func (c *Controller) NudgeCueStart(id string, delta timeline.Us) {
	defer c.flush()
	c.nudgeCueEdge(id, timeline.Head, delta)
}

// NudgeCueEnd shifts a caption cue's end edge by delta (keeping its start
// fixed) in one undoable step, clamped to TrimRange.
func (c *Controller) NudgeCueEnd(id string, delta timeline.Us) {
	defer c.flush()
	c.nudgeCueEdge(id, timeline.Tail, delta)
}

func (c *Controller) nudgeCueEdge(id string, edge timeline.Edge, delta timeline.Us) {
	if !c.editable() || delta == 0 {
		return
	}
	p := c.ed.Project()
	lo, hi, err := p.TrimRange(id, edge)
	if err != nil {
		c.tell(c.friendly(err))
		return
	}
	went := max(lo, min(delta, hi))
	if went == 0 {
		c.say("That is too short, too long or out of range.")
		return
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.TrimClip(id, edge, went) }) {
		return
	}
	if _, cl, ok := c.ed.Project().FindClip(id); ok {
		if edge == timeline.Head {
			c.seek(cl.Start)
		} else if c.playhead >= cl.End() {
			c.seek(max(cl.Start, cl.End()-timeline.Millisecond))
		}
	}
}

// SetCaptionText updates the text of caption clip id (coalesced per clip so
// typing is one undo step), refusing blank text.
func (c *Controller) SetCaptionText(id, text string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	tr, cl, ok := c.ed.Project().FindClip(id)
	if !ok || !tr.Kind.Overlay() || cl.Overlay == nil {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	switch {
	case strings.TrimSpace(text) == "":
		c.say("A text needs some words: type them first.")
		return
	case len(text) > timeline.MaxText:
		c.say("That is more text than one overlay holds.")
		return
	}
	if text == cl.Overlay.Text {
		return
	}
	o := *cl.Overlay
	o.Text = text
	if err := c.ed.Coalesce("text:"+cl.ID, func(p timeline.Project) (timeline.Project, error) {
		return p.SetOverlay(cl.ID, o)
	}); err != nil {
		c.tell(c.friendly(err))
		return
	}
	c.touch(ChangedProject)
}

// SelectCue selects caption clip id, seeks the playhead to its start, and
// reveals it in the timeline viewport.
func (c *Controller) SelectCue(id string) {
	defer c.flush()
	_, cl, ok := c.Project().FindClip(id)
	if !ok {
		return
	}
	c.selectClip(id)
	c.seek(cl.Start)
	c.reveal()
}

// isCaption says whether clip cl of track tr is a caption: every clip of a
// Captions track is, and so is a clip on a Text track that has the Caption
// look (a project saved before Captions had a track of their own keeps its
// captions on the Text track). A title or a lower third never is.
func isCaption(tr timeline.Track, cl timeline.Clip) bool {
	if cl.Overlay == nil {
		return false
	}
	return tr.Kind == timeline.TrackCaption || (tr.Kind == timeline.TrackText && cl.Overlay.IsCaption())
}

// CaptionItems returns every caption (see isCaption) sorted chronologically.
func (c *Controller) CaptionItems() []CaptionItem {
	p := c.Project()
	var out []CaptionItem
	for _, tr := range p.Tracks {
		for _, cl := range tr.Clips {
			if !isCaption(tr, cl) {
				continue
			}
			out = append(out, CaptionItem{
				ID:       cl.ID,
				TrackID:  tr.ID,
				Start:    cl.Start,
				End:      cl.End(),
				Duration: cl.Duration,
				Text:     cl.Overlay.Text,
			})
		}
	}
	slices.SortStableFunc(out, func(a, b CaptionItem) int {
		if d := cmp.Compare(a.Start, b.Start); d != 0 {
			return d
		}
		if d := cmp.Compare(a.End, b.End); d != 0 {
			return d
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

// CaptionCues returns all non-empty captions in chronological order: the
// cues of the Captions track and the captions of the Text track that a
// project made before it keeps. Titles and lower-thirds never leak into
// caption export.
func (c *Controller) CaptionCues() []subtitles.Cue {
	items := c.CaptionItems()
	out := make([]subtitles.Cue, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.Text) == "" {
			continue
		}
		out = append(out, subtitles.Cue{Start: it.Start, End: it.End, Text: it.Text})
	}
	return out
}

// CaptionCount reports how many caption cues are available to export.
func (c *Controller) CaptionCount() int { return len(c.CaptionCues()) }

// HasCaptions reports whether the project has any captions to export.
func (c *Controller) HasCaptions() bool { return c.CaptionCount() > 0 }

// FormatSubtitles formats the project's captions as SRT or WebVTT.
func (c *Controller) FormatSubtitles(format subtitles.Format) (string, error) {
	cues := c.CaptionCues()
	if len(cues) == 0 {
		return "", subtitles.ErrEmpty
	}
	if format == subtitles.VTT {
		return subtitles.FormatVTT(cues), nil
	}
	return subtitles.FormatSRT(cues), nil
}

// ExportSubtitles generates a downloadable .srt or .vtt file from the
// project's captions in chronological order.
func (c *Controller) ExportSubtitles(format subtitles.Format) {
	defer c.flush()
	cues := c.CaptionCues()
	if len(cues) == 0 {
		c.say("There are no captions to export.")
		return
	}
	var out string
	if format == subtitles.VTT {
		out = subtitles.FormatVTT(cues)
	} else {
		out = subtitles.FormatSRT(cues)
	}
	name := subtitles.FileName(format)
	if err := c.host.SaveFile(name, subtitles.MIME(format), []byte(out)); err != nil {
		c.tell(c.sentence(err))
		return
	}
	c.say("Exported %d caption(s) as %s.", len(cues), name)
}

func (c *Controller) subtitleError(err error) string {
	switch {
	case errors.Is(err, subtitles.ErrEmpty):
		return c.T("No captions were found in this file.")
	case errors.Is(err, subtitles.ErrTooLarge):
		return c.T("This subtitle file is too large.")
	case errors.Is(err, subtitles.ErrTooMany):
		return c.T("This subtitle file has too many captions.")
	case errors.Is(err, subtitles.ErrInvalidEncoding):
		return c.T("This subtitle file is not valid UTF-8 text.")
	case errors.Is(err, subtitles.ErrInvalidHeader):
		return c.T("Invalid WebVTT file: missing WEBVTT header.")
	case errors.Is(err, subtitles.ErrInvalidTimestamp):
		return c.T("This subtitle file has an invalid timestamp.")
	case errors.Is(err, subtitles.ErrInvalidRange):
		return c.T("This subtitle file has a caption whose end is not after its start.")
	default:
		return c.T("This subtitle file could not be read.")
	}
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	n := maxBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
