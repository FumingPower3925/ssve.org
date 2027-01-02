package editor

import (
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// The overview is a slim strip above the timeline that shows the whole film
// at once, with a bracket round the part of it the timeline below shows.
// The bracket is the timeline's scroll and zoom drawn as a rectangle: a
// press on the strip moves the timeline there, dragging the bracket moves
// it along, and dragging an edge of the bracket zooms it.
const (
	// OverviewH is the height of the strip.
	OverviewH = 32
	// OverviewGrab is how far inside either end of the bracket a press takes
	// that edge, and OverviewMinW the least the bracket is drawn wide, so
	// that a timeline zoomed far in can still be taken hold of.
	OverviewGrab = 6
	OverviewMinW = 2 * OverviewGrab
	// OverviewMin is the least time the strip covers, for a film that is
	// shorter or not yet begun.
	OverviewMin = timeline.Second
)

// Overview maps between the film and the strip. The strip starts at X0 of
// its box and is W wide; it covers the time from 0 to Extent. Scroll and
// Span are the timeline's: the time at its left edge, and how much it shows.
type Overview struct {
	X0, W  float32
	Extent timeline.Us
	Scroll timeline.Us
	Span   timeline.Us
}

// OverviewHitKind is what a point of the strip is on.
type OverviewHitKind int

// The kinds of hit on the strip.
const (
	OverviewNone  OverviewHitKind = iota // off the strip
	OverviewTrack                        // the strip, beside the bracket
	OverviewBody                         // inside the bracket
	OverviewLeft                         // the left edge of the bracket
	OverviewRight                        // the right edge of the bracket
)

// OverviewExtent is the time the strip covers for a project: the whole film,
// and at least a second.
func OverviewExtent(p timeline.Project) timeline.Us { return max(p.Duration(), OverviewMin) }

// Overview returns the strip for the project and the timeline's view. It
// is empty (W 0) before the timeline has said how wide it is drawn.
func (c *Controller) Overview() Overview {
	o := Overview{X0: HeaderW, W: c.lanes(), Extent: OverviewExtent(c.Project()), Scroll: c.geo.Scroll}
	if c.geo.PxPerSec > 0 {
		o.Span = c.geo.Span(c.lanes())
	}
	return o
}

// X is where time t is drawn in the strip's box.
func (o Overview) X(t timeline.Us) float32 {
	if o.Extent <= 0 {
		return o.X0
	}
	return o.X0 + float32(float64(t)*float64(o.W)/float64(o.Extent))
}

// TimeAt is the time drawn at x, between 0 and the extent.
func (o Overview) TimeAt(x float32) timeline.Us {
	if o.W <= 0 {
		return 0
	}
	t := float64(x-o.X0) * float64(o.Extent) / float64(o.W)
	return timeline.Us(max(0, min(t, float64(o.Extent))))
}

// Bracket is where the bracket stands: the part of the strip that the
// timeline shows, kept inside the strip and at least OverviewMinW wide.
func (o Overview) Bracket() (x0, x1 float32) {
	x0, x1 = o.X(o.Scroll), o.X(o.Scroll+o.Span)
	lo, hi := o.X0, o.X0+o.W
	x0, x1 = max(lo, min(x0, hi)), max(lo, min(x1, hi))
	if x1-x0 < OverviewMinW {
		x1 = min(hi, x0+OverviewMinW)
		x0 = max(lo, x1-OverviewMinW)
	}
	return x0, x1
}

// Hit finds what is under x of the strip's box.
func (o Overview) Hit(x float32) OverviewHitKind {
	if o.W <= 0 || x < o.X0 || x > o.X0+o.W {
		return OverviewNone
	}
	x0, x1 := o.Bracket()
	edges := x1-x0 >= 3*OverviewGrab // a bracket drawn narrower has room to be moved only
	switch {
	case x < x0-OverviewGrab/2 || x > x1+OverviewGrab/2:
		return OverviewTrack
	case edges && x <= x0+OverviewGrab:
		return OverviewLeft
	case edges && x >= x1-OverviewGrab:
		return OverviewRight
	}
	return OverviewBody
}

// overviewDrag is a press on the strip that goes on.
type overviewDrag struct {
	kind  OverviewHitKind
	grab  timeline.Us // the time inside the bracket that is held, for a drag of the body
	left  timeline.Us // the left edge of the timeline at the press
	right timeline.Us // the right edge at the press
}

// OverviewPress begins what a press at x of the strip means. Beside the
// bracket it moves the timeline there at once, with the bracket's middle
// at the press, and goes on as a drag of the bracket; on the bracket it
// takes hold of it where it is; at an edge it takes that edge, to zoom by.
func (c *Controller) OverviewPress(x float32) {
	defer c.flush()
	o := c.Overview()
	kind := o.Hit(x)
	if kind == OverviewNone {
		return
	}
	d := &overviewDrag{kind: kind, left: o.Scroll, right: o.Scroll + o.Span}
	switch kind {
	case OverviewTrack:
		d.kind, d.grab = OverviewBody, o.Span/2
		c.scrollTo(o.TimeAt(x) - d.grab)
	case OverviewBody:
		d.grab = o.TimeAt(x) - o.Scroll
	}
	c.ov = d
}

// OverviewMove continues what OverviewPress began: a drag of the bracket
// pans the timeline, a drag of one of its edges zooms it, the other edge
// staying where it is.
func (c *Controller) OverviewMove(x float32) {
	d := c.ov
	if d == nil {
		return
	}
	defer c.flush()
	o := c.Overview()
	t := o.TimeAt(x)
	switch d.kind {
	case OverviewBody:
		c.scrollTo(t - d.grab)
	case OverviewLeft:
		c.viewBetween(t, d.right, false)
	case OverviewRight:
		c.viewBetween(d.left, t, true)
	}
}

// OverviewRelease ends a drag on the strip.
func (c *Controller) OverviewRelease() { c.ov = nil }

// OverviewActive reports whether a press on the strip is going on.
func (c *Controller) OverviewActive() bool { return c.ov != nil }

// viewBetween zooms and scrolls the timeline to show from left to right.
// The edge that is not moved stays where it is, within what the zoom
// reaches: the left one with keepLeft set, else the right one.
func (c *Controller) viewBetween(left, right timeline.Us, keepLeft bool) {
	lanes := c.lanes()
	if lanes <= 0 {
		return
	}
	span := max(right-left, 1)
	zoom := float32(float64(lanes) * float64(timeline.Second) / float64(span))
	c.geo.PxPerSec = max(MinZoom, min(MaxZoom, zoom))
	shown := c.geo.Span(lanes)
	if keepLeft {
		c.scrollTo(left)
		return
	}
	c.scrollTo(right - shown)
}

// ---- the monitor: its guides and its level ----

// Guides reports whether the monitor shows its guides: the title and the
// action safe areas, and the centre of the frame. They are drawn by the host,
// over the picture, and are no part of the film.
func (c *Controller) Guides() bool { return c.guides }

// guideHost is a host that draws the monitor's guides.
type guideHost interface{ Guides(on bool) }

// SetGuides shows or hides the guides of the monitor.
func (c *Controller) SetGuides(on bool) {
	defer c.flush()
	if on == c.guides {
		return
	}
	c.guides = on
	c.touch(ChangedTools)
	if h, ok := c.host.(guideHost); ok {
		h.Guides(on)
	}
}

// levelSpan is the stretch of a file, round the time that is heard, whose
// loudest peak is the level.
const levelSpan = 60 * timeline.Second / 1000

// Level is how loud the film is at the playhead, from 0 to 1: the loudest of
// the peaks of the files that sound there, each as its clip and its track
// set it, as far as the waveforms of the files are known. It is what the
// level bars beside the clock show, and it is 0 for a silent place.
func (c *Controller) Level() float32 {
	if c.comp == nil {
		c.comp = timeline.NewComposer(c.ed.Project())
	}
	var level float64
	for _, a := range c.comp.Frame(min(c.playhead, max(0, c.Project().Duration()-1))).Audio {
		x, ok := c.Extra(a.AssetID)
		if !ok {
			continue
		}
		if l, ok := x.Loudness(max(0, a.SourceTime-levelSpan/2), a.SourceTime+levelSpan/2); ok {
			level += float64(l) * a.Gain
		}
	}
	return float32(max(0, min(level, 1)))
}
