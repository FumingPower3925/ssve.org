package ui

import (
	"strconv"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// maxLabels bounds the shaped texts kept: clip names, track titles and the
// ruler's times, which change as the timeline scrolls.
const maxLabels = 512

// label returns str shaped at a size, shaping it only the first time.
func (v *view) label(str string, size float32) *gui.TextLayout {
	key := strconv.FormatFloat(float64(size), 'g', -1, 32) + "|" + str
	if l, ok := v.labels[key]; ok {
		return l
	}
	if len(v.labels) >= maxLabels {
		clear(v.labels)
	}
	l := gui.ShapeText(str, s.Of(s.FontSize(size), s.SingleLine(true)), 0)
	v.labels[key] = l
	return l
}

// paintTimeline draws the ruler, the lanes with their clips, and the
// playhead.
func (v *view) paintTimeline(p *gui.Painter, r gui.Rect) {
	c := v.c
	proj, g := c.Project(), c.Geometry()
	selected := c.Selected()
	p.Clip(r, 8, func() {
		// The lanes and their headers.
		for i, tr := range proj.Tracks {
			y := r.Y + editor.LaneY(i)
			p.Fill(gui.Rect{X: r.X + editor.HeaderW, Y: y, W: r.W - editor.HeaderW, H: editor.LaneH}, s.Palette.Background, 4)
			title := trackTitle(tr)
			if tr.Muted {
				title += " (muted)"
			}
			p.Text(v.label(title, 11), r.X+8, y+editor.LaneH/2-7, s.Palette.TextMuted)
		}
		// The ruler.
		step := editor.RulerStep(g.PxPerSec)
		for t := g.Scroll / step * step; g.X(t) < r.W; t += step {
			x := r.X + g.X(t)
			if x < r.X+editor.HeaderW {
				continue
			}
			p.Line(x, r.Y+editor.RulerH-8, x, r.Y+editor.RulerH, 1, s.Palette.TextMuted)
			p.Text(v.label(editor.FormatTime(t), 10), x+3, r.Y+4, s.Palette.TextMuted)
		}
		// The clips, kept inside the lanes.
		lanes := gui.Rect{X: r.X + editor.HeaderW, Y: r.Y + editor.RulerH, W: r.W - editor.HeaderW, H: r.H - editor.RulerH}
		p.Clip(lanes, 0, func() {
			for i, tr := range proj.Tracks {
				y := r.Y + editor.LaneY(i)
				for _, cl := range tr.Clips {
					cr := gui.Rect{X: r.X + g.X(cl.Start), Y: y + 2, W: g.Width(cl.Duration), H: editor.LaneH - 4}
					if cr.X > r.X+r.W || cr.X+cr.W < lanes.X {
						continue // out of sight
					}
					p.Fill(cr, trackColor(tr.Kind), 4)
					name := clipName(proj, cl)
					p.Clip(cr, 4, func() { p.Text(v.label(name, 11), cr.X+6, cr.Y+cr.H/2-7, colWhite) })
					if cl.ID == selected {
						p.Border(cr, colWhite, 2, 4)
						p.Fill(gui.Rect{X: cr.X, Y: cr.Y, W: 4, H: cr.H}, colWhite, 2)
						p.Fill(gui.Rect{X: cr.X + cr.W - 4, Y: cr.Y, W: 4, H: cr.H}, colWhite, 2)
					}
				}
			}
		})
		// The playhead.
		if x := r.X + g.X(c.Playhead()); x >= r.X+editor.HeaderW {
			p.Line(x, r.Y, x, r.Y+r.H, 2, colHead)
		}
	})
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
