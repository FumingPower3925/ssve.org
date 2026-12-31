package ui

import (
	"strconv"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// maxLabels bounds the shaped texts kept: clip names, track titles and the
// ruler's times, which change as the timeline scrolls.
const maxLabels = 512

// shaped returns str laid out on one line at a size and a weight, cut
// with "…" at width (0 for no limit), shaping it only the first time.
func (v *view) shaped(str string, size float32, weight s.Weight, width float32) *gui.TextLayout {
	key := strconv.FormatFloat(float64(size), 'g', -1, 32) + "|" + strconv.Itoa(int(weight)) + "|" + strconv.Itoa(int(width)) + "|" + str
	if l, ok := v.labels[key]; ok {
		return l
	}
	if len(v.labels) >= maxLabels {
		clear(v.labels)
	}
	l := gui.ShapeText(str, s.Of(s.FontSize(size), s.FontWeight(weight), s.SingleLine(true)), width)
	v.labels[key] = l
	return l
}

// label returns str shaped at a size.
func (v *view) label(str string, size float32) *gui.TextLayout {
	return v.shaped(str, size, s.Regular, 0)
}

// bold returns str shaped at a size, in the weight of what matters most.
func (v *view) bold(str string, size float32) *gui.TextLayout {
	return v.shaped(str, size, s.Semibold, 0)
}

// fitted returns str shaped at a size and cut to fit width. Widths are
// taken in steps, so that a clip that grows under the pointer does not
// have its name shaped again for every unit.
func (v *view) fitted(str string, size, width float32) *gui.TextLayout {
	const step = 8
	return v.shaped(str, size, s.Medium, float32(int(width/step))*step)
}

// The measures of what the timeline draws, in window units.
const (
	clipInset = 3  // between a lane's edge and its clips, above and below
	clipRound = 6  // the corners of a clip
	clipPad   = 10 // between a clip's edge and its name
	nameRoom  = 96 // what a name keeps of a clip before its length is left out
	capW      = 13 // the playhead's cap
	capH      = 15
	// tickLabel is how far right of its tick a time of the ruler is written:
	// clear of the half of the playhead's cap that is on that side when the
	// playhead stands on the tick.
	tickLabel = 8
)

// emptyHint is what a timeline with no clip on it says.
const emptyHint = "Clips land here: drag one to move it, drag an end to trim it."

// paintTimeline draws the ruler, the lanes with their clips, the guide of
// a snapped drag and the playhead. It tells the editor how wide it draws.
func (v *view) paintTimeline(p *gui.Painter, r gui.Rect) {
	c := v.c
	c.SetViewport(r.W)
	proj, g := c.Project(), c.Geometry()
	selected := c.Selected()
	left, right := r.X+editor.HeaderW, r.X+r.W
	p.Clip(r, palette.Panel, func() {
		// The lanes and their headers.
		for i, tr := range proj.Tracks {
			y := r.Y + editor.LaneY(i)
			p.Fill(gui.Rect{X: left, Y: y, W: r.W - editor.HeaderW - 6, H: editor.LaneH}, s.Palette.Background, 6)
			p.Fill(gui.Rect{X: r.X + 14, Y: y + editor.LaneH/2 - 4, W: 8, H: 8}, trackColor(tr.Kind), 4)
			title := v.fitted(trackTitle(tr), 12, editor.HeaderW-36)
			if tr.Muted {
				p.Text(title, r.X+30, y+editor.LaneH/2-title.Height+1, s.Palette.TextMuted)
				p.Text(v.label("muted", 10), r.X+30, y+editor.LaneH/2+1, s.Palette.Warning)
			} else {
				p.Text(title, r.X+30, y+(editor.LaneH-title.Height)/2, s.Palette.Text)
			}
		}
		// The ruler: a small tick at every step, a longer one with its
		// time at every labelled step. A time that would be cut by the
		// right edge is left out.
		step, tick := editor.RulerTicks(g.PxPerSec)
		for t := g.Scroll / tick * tick; ; t += tick {
			x := r.X + g.X(t)
			if x > right-6 {
				break
			}
			if x < left {
				continue
			}
			if t%step != 0 {
				p.Line(x, r.Y+editor.RulerH-5, x, r.Y+editor.RulerH-1, 1, s.Palette.BorderStrong)
				continue
			}
			p.Line(x, r.Y+editor.RulerH-11, x, r.Y+editor.RulerH-1, 1, s.Palette.TextMuted)
			if l := v.label(editor.FormatRuler(t, step), 10); x+tickLabel+l.Width <= right-8 {
				p.Text(l, x+tickLabel, r.Y+5, s.Palette.TextMuted)
			}
		}
		// The clips, kept inside the lanes.
		lanes := gui.Rect{X: left, Y: r.Y + editor.RulerH, W: r.W - editor.HeaderW, H: r.H - editor.RulerH}
		p.Clip(lanes, 0, func() {
			for i, tr := range proj.Tracks {
				y := r.Y + editor.LaneY(i)
				for _, cl := range tr.Clips {
					cr := gui.Rect{X: r.X + g.X(cl.Start), Y: y + clipInset, W: max(g.Width(cl.Duration)-1, 2), H: editor.LaneH - 2*clipInset}
					if cr.X > right || cr.X+cr.W < lanes.X {
						continue // out of sight
					}
					v.paintClip(p, cr, lanes, trackColor(tr.Kind), clipName(proj, cl), cl, cl.ID == selected)
				}
			}
		})
		if proj.ClipCount() == 0 {
			if l := v.label(emptyHint, 12); l.Width < lanes.W-24 {
				y := r.Y + editor.LaneY(0) + (editor.LaneH-l.Height)/2
				p.Text(l, lanes.X+(lanes.W-6-l.Width)/2, y, s.Palette.TextMuted)
			}
		}
		// The guide of a drag that snapped: a line where the edge sits.
		if at, ok := c.SnapGuide(); ok {
			if x := r.X + g.X(at); x >= left && x <= right {
				p.Line(x, r.Y+editor.RulerH-6, x, r.Y+r.H-4, 2, s.Palette.Warning)
				p.Fill(gui.Rect{X: x - 4, Y: r.Y + editor.RulerH - 9, W: 8, H: 8}, s.Palette.Warning, 4)
			}
		}
		// The playhead: a needle down the lanes, and a cap in the ruler to
		// take hold of.
		if x := r.X + g.X(c.Playhead()); x >= left && x <= right+capW {
			top := r.Y + 3
			v.cap.Reset().MoveTo(x-capW/2, top+3).QuadTo(x-capW/2, top, x-capW/2+3, top).LineTo(x+capW/2-3, top).
				QuadTo(x+capW/2, top, x+capW/2, top+3).LineTo(x+capW/2, top+capH-7).LineTo(x, top+capH).LineTo(x-capW/2, top+capH-7).Close()
			p.FillPath(&v.cap, colHead)
			p.Line(x, top+capH-2, x, r.Y+r.H-4, 2, colHead)
		}
	})
}

// paintClip draws one clip in cr: its block, its name with its length
// after it where there is room, and, on the selected one, a ring and a
// handle at each end to trim it by. The name starts at what shows of the
// clip, so that one that begins out of sight still says what it is. The
// name comes first: the length is written only beside a whole name, or a
// long piece of one.
func (v *view) paintClip(p *gui.Painter, cr, lanes gui.Rect, col s.Color, name string, cl timeline.Clip, selected bool) {
	round := min(clipRound, cr.W/2)
	p.Fill(cr, col, round)
	handles := selected && editor.Handled(cr.W)
	from, to := max(cr.X, lanes.X)+clipPad, min(cr.X+cr.W, lanes.X+lanes.W)-clipPad
	if handles {
		from, to = max(from, cr.X+editor.EdgeGrab+6), min(to, cr.X+cr.W-editor.EdgeGrab-6)
	}
	p.Clip(cr, round, func() {
		room := to - from
		if room < 14 {
			return
		}
		l := v.shaped(name, 11, s.Medium, 0)
		length := v.label(editor.FormatLength(cl.Duration), 10)
		if beside := room - length.Width - 10; beside >= min(l.Width, nameRoom) {
			p.Text(length, to-length.Width, cr.Y+(cr.H-length.Height)/2, colOnClip.Alpha(0.86))
			room = beside
		}
		if l.Width > room {
			l = v.fitted(name, 11, room)
		}
		p.Text(l, from, cr.Y+(cr.H-l.Height)/2, colOnClip)
	})
	if !selected {
		return
	}
	p.Border(cr, colRing, 2, round)
	if !handles {
		return
	}
	// A handle is a tab of the ring's colour, with a grip in the clip's.
	for _, x := range []float32{cr.X, cr.X + cr.W - editor.EdgeGrab} {
		radii := [4]float32{round, 0, 0, round}
		if x != cr.X {
			radii = [4]float32{0, round, round, 0}
		}
		p.FillRadii(gui.Rect{X: x, Y: cr.Y, W: editor.EdgeGrab, H: cr.H}, radii, colRing)
		p.Fill(gui.Rect{X: x + editor.EdgeGrab/2 - 1, Y: cr.Y + cr.H/2 - 6, W: 2, H: 12}, col, 1)
	}
}

// clipName is what a clip is labelled with: its text, or its file's name.
func clipName(p timeline.Project, c timeline.Clip) string {
	if c.Overlay != nil {
		return c.Overlay.Text
	}
	if a, ok := p.Asset(c.AssetID); ok {
		return a.Name
	}
	return c.ID
}
