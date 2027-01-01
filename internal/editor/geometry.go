package editor

import (
	"fmt"
	"math"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// The timeline's measures, in window units. It has a header column, a ruler
// along the top and one lane for each track, in the project's track order.
const (
	HeaderW   = 140
	RulerH    = 28
	LaneH     = 44
	LaneGap   = 4
	ClipInset = 3 // between a lane's edge and its clips, above and below
	EdgeGrab  = 8 // how far inside either end of a clip a press takes the edge: the width of its handle
	SnapPx    = 8 // how near an edge snaps to the playhead or to another clip

	// A clip has a handle for each of its fades, on its top edge where the
	// fade ends. FadeGrab is how far from the handle's middle a press takes
	// it, FadeTop how far below the clip's top that middle is, FadeInset
	// how far inside the clip's end the handle of a fade of no length is
	// (clear of the handle that trims), and FadeRoom the width a clip needs
	// to have fade handles at all.
	FadeGrab  = 7
	FadeTop   = 7
	FadeInset = EdgeGrab + FadeGrab
	FadeRoom  = 64

	// MuteW is the width, at the end of a lane's header, of the mark that
	// mutes its track.
	MuteW = 26
	// SoloW is the width of the mark that solos it, just before the mute.
	SoloW = 22

	MinZoom     = 8 // window units to the second
	MaxZoom     = 600
	DefaultZoom = 60

	// ScrollPast is how far beyond the end of the film the timeline scrolls.
	ScrollPast = 60 * timeline.Second

	// FitPad is the room Fit leaves after the end of the film. FollowPad is
	// how far from the right edge the playhead is held while the film plays,
	// and how much is shown around it when a key moves it out of sight.
	FitPad    = 32
	FollowPad = 96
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
	HitNone    HitKind = iota // beside the ruler, or between lanes
	HitRuler                  // the ruler
	HitLane                   // a lane, beside its clips
	HitClip                   // the body of a clip
	HitHead                   // the start edge of a clip
	HitTail                   // the end edge of a clip
	HitFadeIn                 // the handle of a clip's fade in
	HitFadeOut                // the handle of a clip's fade out
	HitHeader                 // the header of a lane: the name of its track
	HitMute                   // the mark in a lane's header that mutes its track
	HitSolo                   // the mark in a lane's header that solos its track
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
	if x < 0 || y < 0 {
		return h
	}
	i := LaneAt(y, len(p.Tracks))
	if x < HeaderW {
		if i >= 0 {
			h.Lane, h.Track, h.Kind = i, p.Tracks[i].ID, HitHeader
			if p.Tracks[i].Kind.Overlay() {
				if x >= HeaderW-MuteW {
					h.Kind = HitMute
				}
			} else {
				switch {
				case x >= HeaderW-MuteW:
					h.Kind = HitMute
				case x >= HeaderW-MuteW-SoloW:
					h.Kind = HitSolo
				}
			}
		}
		return h
	}
	if y < RulerH {
		h.Kind = HitRuler
		return h
	}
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
		in, out, fades := g.FadeHandles(c)
		top := LaneY(i) + ClipInset + FadeTop
		switch {
		case !Handled(x1 - x0): // too narrow for handles: all of it moves
		case x-x0 <= EdgeGrab:
			h.Kind = HitHead
		case x1-x <= EdgeGrab:
			h.Kind = HitTail
		case fades && y <= top+FadeGrab && x >= in-FadeGrab && x <= in+FadeGrab:
			h.Kind = HitFadeIn
		case fades && y <= top+FadeGrab && x >= out-FadeGrab && x <= out+FadeGrab:
			h.Kind = HitFadeOut
		}
	}
	return h
}

// FadeHandles is where along the timeline the middles of a clip's two fade
// handles are: each where its fade ends, kept inside the handles that trim
// the clip and apart from the other, so that each can always be taken. ok
// is false for a clip drawn too narrow to have them.
func (g Geometry) FadeHandles(c timeline.Clip) (in, out float32, ok bool) {
	x0, x1 := g.X(c.Start), g.X(c.End())
	if x1-x0 < FadeRoom {
		return 0, 0, false
	}
	fadeIn, fadeOut := c.Fades()
	lo, hi := x0+FadeInset, x1-FadeInset
	in = max(lo, min(x0+g.Width(fadeIn), hi))
	out = min(hi, max(x1-g.Width(fadeOut), lo))
	if out-in < 2*FadeGrab { // the fades meet: the handles stand on either side of where they do
		mid := max(lo+FadeGrab, min((in+out)/2, hi-FadeGrab))
		in, out = mid-FadeGrab, mid+FadeGrab
	}
	return in, out, true
}

// Handled reports whether a clip drawn so wide has handles at its ends to
// trim it by. A narrower one has room only to be moved.
func Handled(width float32) bool { return width > 3*EdgeGrab }

// RulerTicks picks the spacing of the ruler's ticks for a zoom: the labelled
// ones, at least 70 window units apart, and the small ones between them.
func RulerTicks(pxPerSec float32) (label, tick timeline.Us) {
	const s = timeline.Second
	for _, step := range [...][2]timeline.Us{
		{s / 10, s / 50}, {s / 5, s / 20}, {s / 2, s / 10}, {s, s / 5}, {2 * s, s / 2}, {5 * s, s},
		{10 * s, 2 * s}, {30 * s, 5 * s}, {60 * s, 10 * s}, {300 * s, 60 * s},
	} {
		if float64(step[0])*float64(pxPerSec)/float64(s) >= 70 {
			return step[0], step[1]
		}
	}
	return 600 * s, 120 * s
}

// FormatTime renders a time as m:ss.d.
func FormatTime(t timeline.Us) string {
	t = max(0, t) / (timeline.Second / 10) // tenths of a second
	return fmt.Sprintf("%d:%02d.%d", t/600, t/10%60, t%10)
}

// FormatClock renders a time as mm:ss.d, as a transport shows it: every
// time under a hundred minutes is as many characters as another.
func FormatClock(t timeline.Us) string {
	t = max(0, t) / (timeline.Second / 10)
	return fmt.Sprintf("%02d:%02d.%d", t/600, t/10%60, t%10)
}

// FormatRuler renders a time for a ruler whose labels are step apart: as
// m:ss, with the tenths only where the labels are closer than a second.
func FormatRuler(t, step timeline.Us) string {
	if step < timeline.Second {
		return FormatTime(t)
	}
	t = max(0, t) / timeline.Second
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}

// FormatLength renders a length of time in few characters: 4.5s, and 1:05
// from a minute on.
func FormatLength(d timeline.Us) string {
	tenths := (max(0, d) + timeline.Second/20) / (timeline.Second / 10) // to the nearest tenth
	if tenths < 600 {
		return fmt.Sprintf("%d.%ds", tenths/10, tenths%10)
	}
	return fmt.Sprintf("%d:%02d", tenths/600, tenths/10%60)
}
