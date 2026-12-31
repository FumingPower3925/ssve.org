package editor

import "github.com/FumingPower3925/ssve.org/internal/timeline"

// drag is a clip being moved or trimmed. Nothing changes in the project
// until the pointer is let go: cur is the project as it would then be.
type drag struct {
	kind  HitKind
	clip  string
	x0    float32
	start timeline.Us // the clip's start when it was pressed
	cur   timeline.Project
}

// Press begins what a press at (x, y) of the timeline means: moving the
// playhead, or selecting a clip and starting to move or trim it.
func (c *Controller) Press(x, y float32) {
	defer c.flush()
	c.scrub = false
	c.dropDrag()
	p := c.ed.Project()
	h := c.geo.Hit(p, x, y)
	switch h.Kind {
	case HitClip, HitHead, HitTail:
		c.selectClip(h.Clip)
		if c.session != nil {
			return // while exporting, a press selects and no more
		}
		_, cl, _ := p.FindClip(h.Clip)
		c.drag = &drag{kind: h.Kind, clip: h.Clip, x0: x, start: cl.Start, cur: p}
	default:
		if h.Kind == HitLane {
			c.selectClip("")
		}
		if x >= HeaderW {
			c.scrub = true
			c.seek(h.T)
		}
	}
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
	delta := c.snap(base, d, c.geo.Span(x-d.x0))
	q, err := dragged(base, d, delta, y)
	if err != nil {
		return // the clip stays where it last fitted
	}
	d.cur = q
	c.touch(ChangedProject)
}

// dragged is the project with the dragged clip moved or trimmed by delta.
func dragged(base timeline.Project, d *drag, delta timeline.Us, y float32) (timeline.Project, error) {
	switch d.kind {
	case HitHead:
		return base.TrimClip(d.clip, timeline.Head, delta)
	case HitTail:
		return base.TrimClip(d.clip, timeline.Tail, delta)
	}
	start := max(0, d.start+delta)
	// Over another lane that takes the clip's media the clip changes track:
	// this is how a sound goes from Audio to Music.
	if i := LaneAt(y, len(base.Tracks)); i >= 0 {
		if q, err := base.MoveClipToTrack(d.clip, base.Tracks[i].ID, start); err == nil {
			return q, nil
		}
	}
	return base.MoveClip(d.clip, start)
}

// snap pulls a moving edge to the playhead or to an edge of another clip
// when it comes within SnapPx of it. A moved clip has two moving edges.
func (c *Controller) snap(p timeline.Project, d *drag, delta timeline.Us) timeline.Us {
	_, cl, ok := p.FindClip(d.clip)
	if !ok {
		return delta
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
	best, bestDist := delta, reach+1
	for _, e := range edges {
		for _, t := range targets {
			if dist := max(e-t, t-e); dist <= reach && dist < bestDist {
				best, bestDist = delta+(t-e), dist
			}
		}
	}
	return best
}

// Release ends a press. What a drag changed becomes one step of history.
func (c *Controller) Release() {
	defer c.flush()
	c.scrub = false
	d := c.drag
	if d == nil {
		return
	}
	c.drag = nil
	c.touch(ChangedProject)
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
	c.scrub = false
	c.dropDrag()
}

func (c *Controller) dropDrag() {
	if c.drag != nil {
		c.drag = nil
		c.touch(ChangedProject)
	}
}

// sameClips reports whether two projects have the same clips in the same
// places on the same tracks.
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
			if cl.ID != o.ID || cl.Start != o.Start || cl.In != o.In || cl.Duration != o.Duration {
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
// A tick that arrives after a pause does nothing.
func (c *Controller) tick(elapsed timeline.Us) {
	if !c.playing {
		return
	}
	defer c.flush()
	end := c.Project().Duration()
	c.playhead = min(c.playhead+max(0, min(elapsed, timeline.MaxTime)), end)
	c.touch(ChangedPlayhead)
	if c.playhead >= end {
		c.pause()
	}
}
