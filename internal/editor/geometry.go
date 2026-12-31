package editor

import (
	"fmt"
	"math"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// The timeline's measures, in window units. It has a header column, a ruler
// along the top and one lane for each track, in the project's track order.
const (
	HeaderW  = 84
	RulerH   = 24
	LaneH    = 40
	LaneGap  = 4
	EdgeGrab = 6 // how far either side of a clip's edge a press takes the edge
	SnapPx   = 8 // how near an edge snaps to the playhead or to another clip

	MinZoom     = 8 // window units to the second
	MaxZoom     = 600
	DefaultZoom = 60

	// ScrollPast is how far beyond the end of the film the timeline scrolls.
	ScrollPast = 60 * timeline.Second
)

// Geometry maps between times and positions along the timeline.
type Geometry struct {
	PxPerSec float32
	Scroll   timeline.Us // the time at the left edge of the lanes
}

// X is where time t is drawn.
func (g Geometry) X(t timeline.Us) float32 {
	return HeaderW + float32(float64(t-g.Scroll)*float64(g.PxPerSec)/float64(timeline.Second))
}

// T is the time drawn at x.
func (g Geometry) T(x float32) timeline.Us { return g.Scroll + g.Span(x-HeaderW) }

// Span is the length of time that px window units cover.
func (g Geometry) Span(px float32) timeline.Us {
	if g.PxPerSec <= 0 {
		return 0
	}
	us := math.Round(float64(px) * float64(timeline.Second) / float64(g.PxPerSec))
	return timeline.Us(max(-float64(timeline.MaxTime), min(us, float64(timeline.MaxTime))))
}

// Width is how many window units a length of time covers.
func (g Geometry) Width(d timeline.Us) float32 {
	return float32(float64(d) * float64(g.PxPerSec) / float64(timeline.Second))
}

// LaneY is the top of lane i.
func LaneY(i int) float32 { return RulerH + float32(i)*(LaneH+LaneGap) }

// Height is the height of a timeline of so many lanes.
func Height(lanes int) float32 { return LaneY(lanes) + 4 }

// LaneAt is the lane that y lies in, or -1.
func LaneAt(y float32, lanes int) int {
	for i := range lanes {
		if y >= LaneY(i) && y < LaneY(i)+LaneH {
			return i
		}
	}
	return -1
}

// HitKind is what a point of the timeline is on.
type HitKind int

// Hit kinds.
const (
	HitNone  HitKind = iota // the header column, or between lanes
	HitRuler                // the ruler
	HitLane                 // a lane, beside its clips
	HitClip                 // the body of a clip
	HitHead                 // the start edge of a clip
	HitTail                 // the end edge of a clip
)

// Hit is what lies under a point of the timeline.
type Hit struct {
	Kind  HitKind
	Clip  string      // the clip, for HitClip, HitHead and HitTail
	Track string      // the track of the lane
	Lane  int         // the lane, -1 outside the lanes
	T     timeline.Us // the time at the point, never negative
}

// Hit finds what is under (x, y) of the timeline.
func (g Geometry) Hit(p timeline.Project, x, y float32) Hit {
	h := Hit{T: max(0, g.T(x)), Lane: -1}
	if x < HeaderW || y < 0 {
		return h
	}
	if y < RulerH {
		h.Kind = HitRuler
		return h
	}
	i := LaneAt(y, len(p.Tracks))
	if i < 0 {
		return h
	}
	tr := p.Tracks[i]
	h.Lane, h.Track, h.Kind = i, tr.ID, HitLane
	for _, c := range tr.Clips { // where text clips overlap, the one drawn last is on top
		x0, x1 := g.X(c.Start), g.X(c.End())
		if x < x0 || x > x1 {
			continue
		}
		h.Clip, h.Kind = c.ID, HitClip
		switch {
		case x1-x0 <= 3*EdgeGrab: // too narrow for handles: all of it moves
		case x-x0 <= EdgeGrab:
			h.Kind = HitHead
		case x1-x <= EdgeGrab:
			h.Kind = HitTail
		}
	}
	return h
}

// RulerStep picks the spacing of the ruler's labelled ticks for a zoom.
func RulerStep(pxPerSec float32) timeline.Us {
	const s = timeline.Second
	for _, step := range []timeline.Us{s / 10, s / 4, s / 2, s, 2 * s, 5 * s, 10 * s, 30 * s, 60 * s, 300 * s} {
		if float64(step)*float64(pxPerSec)/float64(s) >= 70 {
			return step
		}
	}
	return 600 * s
}

// FormatTime renders a time as m:ss.d.
func FormatTime(t timeline.Us) string {
	t = max(0, t) / (timeline.Second / 10) // tenths of a second
	return fmt.Sprintf("%d:%02d.%d", t/600, t/10%60, t%10)
}
