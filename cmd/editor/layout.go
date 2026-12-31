package main

import (
	"fmt"
	"math"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// Timeline geometry in DIPs. The timeline draws a header column, a ruler and
// one lane per track.
const (
	headerW  = 84
	rulerH   = 24
	laneH    = 40
	laneGap  = 4
	edgeGrab = 6 // pixels either side of a clip edge that grab the trim handle
	snapPx   = 8
)

var laneOrder = timeline.TrackKinds

type geometry struct {
	PxPerSec float32
	Scroll   timeline.Ms // time at the left edge of the lane area
}

func (g geometry) x(t timeline.Ms) float32 {
	return headerW + float32(t-g.Scroll)*g.PxPerSec/1000
}

func (g geometry) t(x float32) timeline.Ms {
	return g.Scroll + timeline.Ms(math.Round(float64(x-headerW)*1000/float64(g.PxPerSec)))
}

func laneY(i int) float32 { return rulerH + float32(i)*(laneH+laneGap) }

func timelineHeight() float32 { return laneY(len(laneOrder)) + 4 }

type hitKind int

const (
	hitNone hitKind = iota
	hitRuler
	hitClip
	hitHead
	hitTail
	hitLane // empty lane area
)

type hit struct {
	Kind  hitKind
	Clip  string
	Track timeline.TrackKind
	T     timeline.Ms
}

// hitTest finds what is under (x, y) of the timeline box.
func (g geometry) hitTest(p timeline.Project, x, y float32) hit {
	h := hit{T: max(0, g.t(x))}
	if x < headerW || y < 0 {
		return h
	}
	if y < rulerH {
		h.Kind = hitRuler
		return h
	}
	for i, k := range laneOrder {
		if y < laneY(i) || y >= laneY(i)+laneH {
			continue
		}
		h.Track, h.Kind = k, hitLane
		tr, _ := p.Track(k)
		for _, c := range tr.Clips {
			x0, x1 := g.x(c.Start), g.x(c.End())
			if x < x0 || x > x1 {
				continue
			}
			h.Clip, h.Kind = c.ID, hitClip
			switch {
			case x-x0 <= edgeGrab && x1-x0 > 3*edgeGrab:
				h.Kind = hitHead
			case x1-x <= edgeGrab && x1-x0 > 3*edgeGrab:
				h.Kind = hitTail
			}
		}
		return h
	}
	return h
}

// rulerStep picks the spacing of labelled ruler ticks for a zoom.
func rulerStep(pxPerSec float32) timeline.Ms {
	for _, s := range []timeline.Ms{100, 250, 500, 1000, 2000, 5000, 10000, 30000, 60000, 300000} {
		if float32(s)*pxPerSec/1000 >= 70 {
			return s
		}
	}
	return 600000
}

// fmtTime renders m:ss.d.
func fmtTime(t timeline.Ms) string {
	if t < 0 {
		t = 0
	}
	return fmt.Sprintf("%d:%02d.%d", t/60000, t/1000%60, t%1000/100)
}
