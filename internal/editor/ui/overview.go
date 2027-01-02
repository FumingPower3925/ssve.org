package ui

import (
	"github.com/FumingPower3925/ssve.org/internal/editor"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// overviewStrip is the strip above the timeline that shows the whole film:
// a block for each clip, the playhead, and the bracket round the part of it
// the timeline shows. A press on the strip moves the timeline there, a drag
// of the bracket moves it along and a drag of one of its edges zooms it.
func (v *view) overviewStrip() {
	c := v.c
	box := gui.Box().Label(v.t("Overview")).
		Value(func() string {
			v.viewSig.Get()
			o := c.Overview()
			return c.Length(o.Scroll) + " – " + c.Length(o.Scroll+o.Span)
		}).
		Style(s.Of(s.Width(s.Fill), s.Height(editor.OverviewH), s.NoShrink(true), s.Background(colWell),
			s.Dynamic(func() s.Attr { return s.Cursor(v.overviewOver.Get()) })))
	v.overview = box
	v.name("overview", box)
	box.Draw(v.paintOverview).
		OnPointer(func(ev gui.PointerEvent) {
			switch ev.Kind {
			case gui.PointerPress:
				if ev.Button == 0 {
					c.OverviewPress(ev.X)
				}
			case gui.PointerMove:
				c.OverviewMove(ev.X)
			case gui.PointerRelease:
				c.OverviewRelease()
				v.overviewHover(ev.X)
			default: // the press was taken away
				c.OverviewRelease()
			}
		}).
		OnPointerMove(func(x, _ float32) { v.overviewHover(x) }).
		OnHover(func(in bool) {
			if !in {
				v.overviewOver.Set(s.CursorDefault)
			}
		})
	gui.Effect(func() {
		v.projectRev.Get()
		v.playheadSig.Get()
		v.viewSig.Get()
		v.listSig.Get()
		box.Repaint()
	})
}

// overviewHover sets the shape of the pointer over the strip, for what a
// press at x would take hold of.
func (v *view) overviewHover(x float32) {
	shape := s.CursorDefault
	if !v.c.OverviewActive() {
		switch v.c.Overview().Hit(x) {
		case editor.OverviewLeft, editor.OverviewRight:
			shape = s.CursorResizeEW
		case editor.OverviewBody:
			shape = s.CursorGrab
		case editor.OverviewTrack:
			shape = s.CursorPointer
		}
	} else {
		shape = s.CursorGrabbing
	}
	v.overviewOver.Set(shape)
}

// The measures of the strip, in window units.
const (
	overviewPad = 4 // above and below the blocks
)

// paintOverview draws the strip: its label in the column of the headers
// and, to the right of it, the film.
func (v *view) paintOverview(p *gui.Painter, r gui.Rect) {
	c := v.c
	c.SetViewport(r.W) // the timeline below is as wide
	proj, o := c.Project(), c.Overview()
	p.Fill(gui.Rect{X: r.X, Y: r.Y, W: editor.HeaderW, H: r.H}, colRaised, 0)
	title := v.shaped(caps(v.t("Overview")), 9.5, s.Semibold, editor.HeaderW-24, false)
	note := v.shaped(v.t("Whole film"), 10, s.Regular, editor.HeaderW-24, true)
	y := r.Y + (r.H-title.Height-note.Height-1)/2
	p.Text(title, r.X+14, y, s.Palette.TextMuted)
	p.Text(note, r.X+14, y+title.Height+1, s.Palette.TextMuted)
	p.Line(r.X+editor.HeaderW-0.5, r.Y, r.X+editor.HeaderW-0.5, r.Y+r.H, 1, s.Palette.Border)
	if o.W <= 0 {
		return
	}
	strip := gui.Rect{X: r.X + editor.HeaderW, Y: r.Y, W: o.W, H: r.H}
	p.Clip(strip, 0, func() {
		// A block for each clip, a row to a track in the order of the lanes.
		n := max(1, len(proj.Tracks))
		row := max(1, min(float32(6), (r.H-2*overviewPad-float32(n-1))/float32(n)))
		for i, tr := range proj.Tracks {
			y := r.Y + overviewPad + float32(i)*(row+1)
			for _, cl := range tr.Clips {
				x0, x1 := r.X+o.X(cl.Start), r.X+o.X(cl.End())
				p.Fill(gui.Rect{X: x0, Y: y, W: max(x1-x0, 1.5), H: row}, trackColor(tr.Kind), 0)
			}
		}
		// What the timeline does not show is dimmed, and what it shows is
		// inside the bracket.
		x0, x1 := o.Bracket()
		x0, x1 = r.X+x0, r.X+x1
		dim := s.Palette.Background.Alpha(0.6)
		p.Fill(gui.Rect{X: strip.X, Y: r.Y, W: x0 - strip.X, H: r.H}, dim, 0)
		p.Fill(gui.Rect{X: x1, Y: r.Y, W: strip.X + strip.W - x1, H: r.H}, dim, 0)
		if at := r.X + o.X(c.Playhead()); at >= strip.X && at <= strip.X+strip.W {
			p.Line(at, r.Y, at, r.Y+r.H, 1, colHead)
		}
		p.Border(gui.Rect{X: x0, Y: r.Y + 0.75, W: x1 - x0, H: r.H - 1.5}, colRing, 1.5, 1)
		if x1-x0 >= 3*editor.OverviewGrab {
			for _, gx := range []float32{x0 + 1, x1 - 4} {
				p.Fill(gui.Rect{X: gx, Y: r.Y + r.H/2 - 6, W: 3, H: 12}, colRing, 1)
			}
		}
	})
}
