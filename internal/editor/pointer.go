package editor

import "github.com/FumingPower3925/ssve.org/internal/timeline"

// drag is a clip being moved or trimmed, or a fade of it being drawn out.
// Nothing changes in the project until the pointer is let go: cur is the
// project as it would then be.
type drag struct {
	kind  HitKind
	clip  string
	x0    float32
	start timeline.Us // the clip's start when it was pressed
	// in and out are the clip's fades when it was pressed.
	in, out timeline.Us
	cur     timeline.Project
	// guide is the time the moving edge has snapped to, while snapped is
	// set: the view draws a line there.
	guide   timeline.Us
	snapped bool
	// refused is set while the pointer is where the clip has no room.
	refused bool
}

// Press begins what a press at (x, y) of the timeline means: moving the
// playhead, muting a track, cutting a clip with the blade, or selecting a
// clip and starting to move it, trim it or draw out one of its fades.
func (c *Controller) Press(x, y float32) {
	defer c.flush()
	c.endScrub()
	c.dropDrag()
	p := c.ed.Project()
	h := c.geo.Hit(p, x, y)
	switch h.Kind {
	case HitClip, HitHead, HitTail, HitFadeIn, HitFadeOut:
		if c.tool == ToolBlade {
			if id, at, ok := c.Cut(x, y); ok {
				c.split(id, at)
			} else if c.session == nil {
				c.say("Too close to the clip's edge: each part must last at least %s.", c.Length(timeline.MinClip))
			}
			return
		}
		c.selectClip(h.Clip)
		if c.session != nil {
			return // while exporting, a press selects and no more
		}
		_, cl, _ := p.FindClip(h.Clip)
		in, out := cl.Fades()
		c.drag = &drag{kind: h.Kind, clip: h.Clip, x0: x, start: cl.Start, in: in, out: out, cur: p}
	case HitMute:
		if tr, ok := p.Track(h.Track); ok {
			c.setMute(tr.ID, !tr.Muted)
		}
	case HitSolo:
		if tr, ok := p.Track(h.Track); ok {
			c.setSolo(tr.ID, !tr.Solo)
		}
	case HitHeader:
	default:
		if x < HeaderW {
			return // the corner above the headers
		}
		if h.Kind == HitLane {
			c.selectClip("")
		}
		c.scrub = true
		c.touch(ChangedTransport) // what plays falls silent at once
		c.seek(h.T)
	}
}

// endScrub lets go of the playhead. A film that was playing plays on, with
// its sound, from where the playhead was left.
func (c *Controller) endScrub() {
	if c.scrub {
		c.scrub = false
		c.touch(ChangedTransport)
	}
}

// Scrubbing reports whether a press is moving the playhead along the film.
func (c *Controller) Scrubbing() bool { return c.scrub }

// Cut is where the blade would cut at (x, y) of the timeline: the clip
// there and the time, which is that of the playhead when the blade is near
// it and edges snap. ok is false with another tool in hand, while a film is
// exported, off the clips, and where a part would be too short to last.
func (c *Controller) Cut(x, y float32) (id string, at timeline.Us, ok bool) {
	if c.tool != ToolBlade || c.session != nil {
		return "", 0, false
	}
	p := c.ed.Project()
	h := c.geo.Hit(p, x, y)
	if h.Clip == "" {
		return "", 0, false
	}
	_, cl, _ := p.FindClip(h.Clip)
	at = c.geo.T(x)
	if d := c.geo.X(c.playhead) - x; c.Snap() && d <= SnapPx && d >= -SnapPx {
		at = c.playhead
	}
	return cl.ID, at, at-cl.Start >= timeline.MinClip && cl.End()-at >= timeline.MinClip
}

// Move continues what Press began.
func (c *Controller) Move(x, y float32) {
	defer c.flush()
	if c.scrub {
		c.seek(c.geo.T(x))
		return
	}
	d := c.drag
	if d == nil {
		return
	}
	base := c.ed.Project()
	free := c.geo.Span(x - d.x0)
	delta, guide, snapped := c.snap(base, d, free)
	q, went, err := dragged(base, d, delta, y)
	if snapped && (err != nil || went != delta) {
		// Where it would snap to, the clip cannot go: it follows the
		// pointer instead.
		snapped = false
		q, _, err = dragged(base, d, free, y)
	}
	d.refused = err != nil
	if err != nil {
		return // the clip stays where it last fitted
	}
	d.cur, d.guide, d.snapped = q, guide, snapped
	c.touch(ChangedProject)
}

// dragged is the project with the dragged clip moved or trimmed by delta,
// or its fade made longer by it, and how far it went: an edge stops where
// its clip can be trimmed no further, a moved clip at the start of the
// film, and a fade where it would meet the other.
func dragged(base timeline.Project, d *drag, delta timeline.Us, y float32) (q timeline.Project, went timeline.Us, err error) {
	switch d.kind {
	case HitHead, HitTail:
		e := timeline.Head
		if d.kind == HitTail {
			e = timeline.Tail
		}
		lo, hi, err := base.TrimRange(d.clip, e)
		if err != nil {
			return base, 0, err
		}
		went = max(lo, min(delta, hi))
		q, err = base.TrimClip(d.clip, e, went)
		return q, went, err
	case HitFadeIn, HitFadeOut:
		_, cl, ok := base.FindClip(d.clip)
		if !ok {
			return base, 0, timeline.ErrNotFound
		}
		in, out := d.in, d.out
		if d.kind == HitFadeIn {
			in = max(0, min(d.in+delta, cl.Duration-out))
			went = in - d.in
		} else {
			out = max(0, min(d.out-delta, cl.Duration-in))
			went = d.out - out
		}
		q, err = base.SetFades(d.clip, in, out)
		return q, went, err
	}
	start := max(0, d.start+delta)
	went = start - d.start
	// Over another lane of the clip's kind the clip changes track: this is
	// how a sound goes from Audio to Music, and a picture over another.
	if i := LaneAt(y, len(base.Tracks)); i >= 0 {
		if q, err := base.MoveClipToTrack(d.clip, base.Tracks[i].ID, start); err == nil {
			return q, went, nil
		}
	}
	q, err = base.MoveClip(d.clip, start)
	return q, went, err
}

// snap pulls a moving edge to the playhead or to an edge of another clip
// when it comes within SnapPx of it. A moved clip has two moving edges. It
// returns the delta to use, and the time snapped to if there is one.
// Nothing snaps while snapping is off, and a fade never does.
func (c *Controller) snap(p timeline.Project, d *drag, delta timeline.Us) (to, guide timeline.Us, snapped bool) {
	_, cl, ok := p.FindClip(d.clip)
	if !ok || c.snapOff || d.kind == HitFadeIn || d.kind == HitFadeOut {
		return delta, 0, false
	}
	reach := c.geo.Span(SnapPx)
	var edges []timeline.Us
	switch d.kind {
	case HitTail:
		edges = []timeline.Us{cl.End() + delta}
	case HitHead:
		edges = []timeline.Us{cl.Start + delta}
	default:
		edges = []timeline.Us{cl.Start + delta, cl.End() + delta}
	}
	targets := []timeline.Us{c.playhead}
	for _, tr := range p.Tracks {
		for _, o := range tr.Clips {
			if o.ID != d.clip {
				targets = append(targets, o.Start, o.End())
			}
		}
	}
	to, nearest := delta, reach+1
	for _, e := range edges {
		for _, t := range targets {
			if dist := max(e-t, t-e); dist <= reach && dist < nearest {
				to, nearest, guide, snapped = delta+(t-e), dist, t, true
			}
		}
	}
	return to, guide, snapped
}

// SnapGuide is the time a dragged edge has snapped to: where the view draws
// a line, for as long as the edge stays there.
func (c *Controller) SnapGuide() (timeline.Us, bool) {
	if c.drag == nil || !c.drag.snapped {
		return 0, false
	}
	return c.drag.guide, true
}

// Drag is what the pointer holds of a clip: its body, HitClip, one of its
// edges or one of its fade handles. ok is false when it holds none.
func (c *Controller) Drag() (kind HitKind, ok bool) {
	if c.drag == nil {
		return HitNone, false
	}
	return c.drag.kind, true
}

// Release ends a press. What a drag changed becomes one step of history.
func (c *Controller) Release() {
	defer c.flush()
	c.endScrub()
	d := c.drag
	if d == nil {
		return
	}
	c.drag = nil
	c.touch(ChangedProject)
	if d.refused {
		c.say("No room for the clip there: it stays where it last fitted.")
	}
	final := d.cur
	if sameClips(final, c.ed.Project()) {
		return
	}
	_ = c.ed.Apply(func(timeline.Project) (timeline.Project, error) { return final, nil })
}

// CancelPointer ends a press that the window took away (the pointer was
// captured elsewhere, the window lost focus): a drag is discarded.
func (c *Controller) CancelPointer() {
	defer c.flush()
	c.endScrub()
	c.dropDrag()
}

// Escape takes back what is under way: a drag is dropped and the clip goes
// back where it was; with no drag, the blade is put down; with the
// selection tool in hand, the selection is dropped.
func (c *Controller) Escape() {
	defer c.flush()
	switch {
	case c.drag != nil || c.scrub:
		c.endScrub()
		c.dropDrag()
	case c.tool == ToolBlade:
		c.tool = ToolSelect
		c.touch(ChangedTools)
		c.say("Selection tool: drag a clip to move it, an end to trim it, a corner to fade it.")
	default:
		c.selectClip("")
	}
}

func (c *Controller) dropDrag() {
	if c.drag != nil {
		c.drag = nil
		c.touch(ChangedProject)
	}
}

// sameClips reports whether two projects have the same clips in the same
// places on the same tracks, with the same fades.
func sameClips(a, b timeline.Project) bool {
	if len(a.Tracks) != len(b.Tracks) {
		return false
	}
	for i := range a.Tracks {
		if len(a.Tracks[i].Clips) != len(b.Tracks[i].Clips) {
			return false
		}
		for j, cl := range a.Tracks[i].Clips {
			o := b.Tracks[i].Clips[j]
			in, out := cl.Fades()
			oin, oout := o.Fades()
			if cl.ID != o.ID || cl.Start != o.Start || cl.In != o.In || cl.Duration != o.Duration || in != oin || out != oout {
				return false
			}
		}
	}
	return true
}

// ---- transport ----

// TogglePlay plays the film, or pauses it. At the end it starts over.
func (c *Controller) TogglePlay() {
	defer c.flush()
	if c.playing {
		c.pause()
		return
	}
	end := c.Project().Duration()
	if end == 0 {
		c.say("Add a clip to play.")
		return
	}
	if c.playhead >= end {
		c.playhead = 0
		c.touch(ChangedPlayhead)
	}
	c.reveal()
	c.playing = true
	c.touch(ChangedTransport)
	c.stop = c.clock.Start(c.tick)
}

// Pause stops playing.
func (c *Controller) Pause() {
	defer c.flush()
	c.pause()
}

func (c *Controller) pause() {
	if !c.playing {
		return
	}
	c.playing = false
	stop := c.stop
	c.stop = nil
	stop()
	c.touch(ChangedTransport)
}

// tick moves the playhead on by the time that passed, and stops at the end.
// A tick that arrives after a pause does nothing, and neither does one that
// arrives while the playhead is held: the film waits for it to be let go.
func (c *Controller) tick(elapsed timeline.Us) {
	if !c.playing || c.scrub {
		return
	}
	defer c.flush()
	end := c.Project().Duration()
	seen := c.visible(c.playhead)
	c.playhead = min(c.playhead+max(0, min(elapsed, timeline.MaxTime)), end)
	c.touch(ChangedPlayhead)
	if seen {
		c.follow()
	}
	if c.playhead >= end {
		c.pause()
	}
}

// ---- keeping the playhead in view ----

// SetViewport tells the editor how wide the view draws the timeline, header
// column included, so that it can fit the film to it and keep the playhead
// in sight.
func (c *Controller) SetViewport(width float32) {
	if width > 0 {
		c.viewW = width
	}
}

// lanes is the width the clips are drawn in, 0 before the view said.
func (c *Controller) lanes() float32 { return max(0, c.viewW-HeaderW) }

// visible reports whether time t is drawn inside the view.
func (c *Controller) visible(t timeline.Us) bool {
	x := c.geo.X(t)
	return c.lanes() > 0 && x >= HeaderW && x <= c.viewW
}

// pad is the room kept between the playhead and the edge it moves towards.
func (c *Controller) pad() float32 { return min(FollowPad, c.lanes()/4) }

// follow scrolls the timeline under a playing film, so that the playhead
// never comes nearer the right edge than the pad: it moves smoothly, by as
// much as the playhead went too far.
func (c *Controller) follow() {
	if over := c.geo.X(c.playhead) - (c.viewW - c.pad()); c.lanes() > 0 && over > 0 {
		c.scrollTo(c.geo.Scroll + c.geo.Span(over))
	}
}

// reveal scrolls the timeline, when the playhead is out of sight, to where
// it shows with some of the film around it.
func (c *Controller) reveal() {
	if c.lanes() == 0 || c.visible(c.playhead) {
		return
	}
	if c.geo.X(c.playhead) < HeaderW {
		c.scrollTo(c.playhead - c.geo.Span(c.pad()))
		return
	}
	c.scrollTo(c.playhead - c.geo.Span(c.lanes()-c.pad()))
}

// Fit zooms the timeline so that the whole film shows, from its start.
func (c *Controller) Fit() {
	defer c.flush()
	c.fit(false)
}

// fit zooms to the whole film. With onlyOut it never zooms in: a film that
// already shows whole is left as it is.
func (c *Controller) fit(onlyOut bool) {
	d, room := c.Project().Duration(), c.lanes()-FitPad
	zoom := float32(DefaultZoom)
	if d > 0 && room > 0 {
		zoom = max(MinZoom, min(MaxZoom, float32(float64(room)*float64(timeline.Second)/float64(d))))
	}
	if onlyOut && (zoom >= c.geo.PxPerSec || d == 0) {
		return
	}
	c.geo.PxPerSec = zoom
	c.scrollTo(0)
}
