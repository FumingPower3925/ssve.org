package ui

import (
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// maxLabels bounds the shaped texts kept: clip names, track titles and the
// ruler's times, which change as the timeline scrolls.
const maxLabels = 512

// shaped returns str laid out on one line at a size and a weight, in the
// type of the interface or in that of what is measured, cut with "…" at
// width (0 for no limit), shaping it only the first time.
func (v *view) shaped(str string, size float32, weight s.Weight, width float32, measured bool) *gui.TextLayout {
	key := strconv.FormatFloat(float64(size), 'g', -1, 32) + "|" + strconv.Itoa(int(weight)) + "|" + strconv.Itoa(int(width)) + "|" + strconv.FormatBool(measured) + "|" + str
	if l, ok := v.labels[key]; ok {
		return l
	}
	if len(v.labels) >= maxLabels {
		clear(v.labels)
	}
	look := s.Of(s.FontSize(size), s.FontWeight(weight), s.SingleLine(true))
	if measured {
		look = s.Of(look, mono)
	}
	l := gui.ShapeText(str, look, width)
	v.labels[key] = l
	return l
}

// label returns str shaped at a size.
func (v *view) label(str string, size float32) *gui.TextLayout {
	return v.shaped(str, size, s.Regular, 0, false)
}

// figure returns str shaped at a size and a weight in the type of what is
// measured: a time, a length, the name of a track.
func (v *view) figure(str string, size float32, weight s.Weight) *gui.TextLayout {
	return v.shaped(str, size, weight, 0, true)
}

// fitted returns str shaped at a size and cut to fit width. Widths are
// taken in steps, so that a clip that grows under the pointer does not
// have its name shaped again for every unit.
func (v *view) fitted(str string, size, width float32) *gui.TextLayout {
	const step = 8
	return v.shaped(str, size, s.Medium, float32(int(width/step))*step, false)
}

// rgba is a small picture as an image of the standard library.
func rgba(t *editor.Thumb) image.Image {
	return &image.NRGBA{Pix: t.RGBA, Stride: 4 * t.W, Rect: image.Rect(0, 0, t.W, t.H)}
}

// The measures of what the timeline draws, in window units.
const (
	clipRound = 2  // the corners of a clip
	clipPad   = 8  // between a clip's edge and its name
	nameRoom  = 96 // what a name keeps of a clip before its length is left out
	nameBand  = 17 // the height, from a clip's top, its name is written in
	capW      = 11 // the playhead's cap
	capH      = 12
	// tickLabel is how far right of its tick a time of the ruler is written:
	// clear of the half of the playhead's cap that is on that side when the
	// playhead stands on the tick.
	tickLabel = 8
	// A waveform is drawn as bars barW wide, one every barStep.
	barW    = 2
	barStep = 3
	// stripH is the height of the band along the bottom of a video clip
	// that its sound is drawn in.
	stripH = 11
	// handleR is the radius of the handle of a fade.
	handleR = 4.5
	// muteBox is the side of the mark in a lane's header that mutes it.
	muteBox = 18
	// trackNameSize is the size the name of a track is written at, in the
	// header of its lane and in the mixer.
	trackNameSize = 11.5
	// The mark of a transition over a cut keeps joinPad from the edges of
	// its clips, and is at least joinMin wide to either side of the cut.
	joinPad = 3
	joinMin = 6
)

// emptyHint is what a timeline with no clip on it says.
const emptyHint = "Clips land here: drag one to move it, drag an end to trim it."

// place tells the editor where the timeline and the parts around it that
// have a name were drawn.
func (v *view) place(r gui.Rect) {
	v.c.Place("timeline", editor.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H})
	for name, el := range v.named {
		b := el.Bounds()
		v.c.Place(name, editor.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H})
	}
}

// paintTimeline draws the ruler, the lanes with their headers and clips,
// where a dragged file would land, the guide of a snapped drag, the line
// of the blade and the playhead. It tells the editor how wide it draws.
func (v *view) paintTimeline(p *gui.Painter, r gui.Rect) {
	c := v.c
	c.SetViewport(r.W)
	v.place(r)
	proj, g := c.Project(), c.Geometry()
	selected := c.Selected()
	left, right := r.X+editor.HeaderW, r.X+r.W
	p.Clip(r, 0, func() {
		// The ruler stands on a bar of its own; the lanes are recesses, and
		// their headers are on the bar's colour.
		p.Fill(gui.Rect{X: r.X, Y: r.Y, W: r.W, H: editor.RulerH}, colRaised, 0)
		for i, tr := range proj.Tracks {
			y := r.Y + editor.LaneY(i)
			p.Fill(gui.Rect{X: r.X, Y: y, W: editor.HeaderW, H: editor.LaneH}, colRaised, 0)
			p.Fill(gui.Rect{X: left, Y: y, W: r.W - editor.HeaderW, H: editor.LaneH}, colWell, 0)
			v.paintHeader(p, r.X, y, proj, tr)
		}
		p.Line(left-0.5, r.Y, left-0.5, r.Y+r.H, 1, s.Palette.Border)
		p.Line(r.X, r.Y+editor.RulerH-0.5, right, r.Y+editor.RulerH-0.5, 1, s.Palette.Border)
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
				p.Line(x, r.Y+editor.RulerH-5, x, r.Y+editor.RulerH-1, 1, colFaint)
				continue
			}
			p.Line(x, r.Y+editor.RulerH-11, x, r.Y+editor.RulerH-1, 1, colFaint)
			if l := v.figure(editor.FormatRuler(t, step), 10, s.Regular); x+tickLabel+l.Width <= right-8 {
				p.Text(l, x+tickLabel, r.Y+6, s.Palette.TextMuted)
			}
		}
		// The clips, kept inside the lanes.
		lanes := gui.Rect{X: left, Y: r.Y + editor.RulerH, W: r.W - editor.HeaderW, H: r.H - editor.RulerH}
		blade := c.Tool() == editor.ToolBlade
		p.Clip(lanes, 0, func() {
			for i, tr := range proj.Tracks {
				y := r.Y + editor.LaneY(i)
				for j, cl := range tr.Clips {
					cr := gui.Rect{X: r.X + g.X(cl.Start), Y: y + editor.ClipInset, W: max(g.Width(cl.Duration)-1, 2), H: editor.LaneH - 2*editor.ClipInset}
					if cr.X > right || cr.X+cr.W < lanes.X {
						continue // out of sight
					}
					fadeIn, fadeOut := tr.EffectiveFades(j)
					v.paintClip(p, cr, lanes, g, proj, tr, cl, clipLook{
						selected: cl.ID == selected,
						handles:  !blade && (cl.ID == selected || cl.ID == v.hot.clip),
						fadeIn:   fadeIn, fadeOut: fadeOut,
					})
				}
				// Where clips are joined by a transition, a mark over the cut.
				for j := range tr.Clips {
					if join, ok := tr.JoinInto(j); ok {
						v.paintJoin(p, r.X+g.X(join.Cut), y, g.Width(join.Half()), join, lanes)
					}
				}
			}
			v.paintGhost(p, r, lanes, g, proj)
			// Where the blade would cut the clip under the pointer.
			if on, _, ok := proj.FindClip(v.hot.clip); ok && v.hot.ok && blade {
				for i, t := range proj.Tracks {
					if t.ID != on.ID {
						continue
					}
					x, y := r.X+g.X(v.hot.cut), r.Y+editor.LaneY(i)
					p.Line(x, y, x, y+editor.LaneH, 2, colHead)
					p.Fill(gui.Rect{X: x - 3, Y: y, W: 6, H: 3}, colHead, 1)
					p.Fill(gui.Rect{X: x - 3, Y: y + editor.LaneH - 3, W: 6, H: 3}, colHead, 1)
				}
			}
		})
		if proj.ClipCount() == 0 && !v.ghost.on {
			if l := v.label(v.t(emptyHint), 12); l.Width < lanes.W-24 {
				y := r.Y + editor.LaneY(0) + (editor.LaneH-l.Height)/2
				p.Text(l, lanes.X+(lanes.W-l.Width)/2, y, s.Palette.TextMuted)
			}
		}
		// The guide of a drag that snapped: a line where the edge sits.
		if at, ok := c.SnapGuide(); ok {
			if x := r.X + g.X(at); x >= left && x <= right {
				p.Line(x, r.Y+editor.RulerH-6, x, r.Y+r.H-4, 2, s.Palette.Accent)
				p.Fill(gui.Rect{X: x - 4, Y: r.Y + editor.RulerH - 9, W: 8, H: 8}, s.Palette.Accent, 4)
			}
		}
		// The playhead: a needle down the lanes, and a cap in the ruler to
		// take hold of.
		if x := r.X + g.X(c.Playhead()); x >= left && x <= right+capW {
			top := r.Y + 3
			v.cap.Reset().MoveTo(x-capW/2, top+2).QuadTo(x-capW/2, top, x-capW/2+2, top).LineTo(x+capW/2-2, top).
				QuadTo(x+capW/2, top, x+capW/2, top+2).LineTo(x+capW/2, top+capH-7).LineTo(x, top+capH).LineTo(x-capW/2, top+capH-7).Close()
			p.FillPath(&v.cap, colHead)
			p.Line(x, top+capH-2, x, r.Y+r.H-4, 1.5, colHead)
		}
	})
}

// paintHeader draws the header of a lane at (x, y): a bar of the colour of
// its clips, the name of its track and, for an overlay track, an eye toggle
// that shows or hides it, or for a track that sounds, the marks that solo
// and mute it, lit while they do.
func (v *view) paintHeader(p *gui.Painter, x, y float32, proj timeline.Project, tr timeline.Track) {
	barCol := trackColor(tr.Kind)
	if tr.Kind.Overlay() && tr.Muted {
		barCol = barCol.Alpha(0.45)
	}
	p.Fill(gui.Rect{X: x + 8, Y: y + 9, W: 2, H: editor.LaneH - 18}, barCol, 1)
	col := s.Palette.Text
	if tr.Muted {
		col = s.Palette.TextMuted
	}
	room := float32(editor.HeaderW - 20 - 6 - editor.MuteW)
	if !tr.Kind.Overlay() {
		room -= editor.SoloW
	}
	title := v.shaped(v.c.TrackLabel(proj, tr.ID), trackNameSize, s.Semibold, float32(int(room)), false)
	p.Text(title, x+19, y+(editor.LaneH-title.Height)/2, col)
	box := gui.Rect{X: x + editor.HeaderW - editor.MuteW + (editor.MuteW-muteBox)/2 - 2, Y: y + (editor.LaneH-muteBox)/2, W: muteBox, H: muteBox}
	mark := gui.Rect{X: box.X + 3, Y: box.Y + 3, W: muteBox - 6, H: muteBox - 6}
	if tr.Kind.Overlay() {
		if tr.Muted {
			p.Fill(box, s.Palette.Accent, 2)
			p.Icon(iconEyeOff, mark, s.Palette.AccentText)
			return
		}
		p.Border(box, s.Palette.BorderStrong, 1, 2)
		p.Icon(iconEye, mark, s.Palette.TextMuted)
		return
	}
	// The mark that solos the track stands before the one that mutes it.
	sbox := gui.Rect{X: x + editor.HeaderW - editor.MuteW - editor.SoloW + (editor.SoloW-muteBox)/2 - 2, Y: y + (editor.LaneH-muteBox)/2, W: muteBox, H: muteBox}
	letter := v.shaped("S", 10.5, s.Semibold, muteBox, false)
	lx, ly := sbox.X+(sbox.W-letter.Width)/2, sbox.Y+(sbox.H-letter.Height)/2
	if tr.Solo {
		p.Fill(sbox, s.Palette.Accent, 2)
		p.Text(letter, lx, ly, s.Palette.AccentText)
	} else {
		p.Border(sbox, s.Palette.BorderStrong, 1, 2)
		p.Text(letter, lx, ly, s.Palette.TextMuted)
	}
	if tr.Muted {
		p.Fill(box, s.Palette.Accent, 2)
		p.Icon(iconQuiet, mark, s.Palette.AccentText)
		return
	}
	p.Border(box, s.Palette.BorderStrong, 1, 2)
	p.Icon(iconSound, mark, s.Palette.TextMuted)
}

// clipLook is how a clip is drawn besides what it is.
type clipLook struct {
	selected bool
	// handles says that the clip shows the handles of its fades: it is
	// selected, or under the pointer.
	handles bool
	// fadeIn and fadeOut are the fades that show: those of the clip, less
	// any an adjoining transition has taken the place of.
	fadeIn, fadeOut timeline.Us
}

// paintClip draws one clip in cr: its block, the waveform of its sound,
// its name with its length after it where there is room, its fades and,
// on the selected one, a ring and a handle at each end to trim it by. The
// name starts at what shows of the clip, so that one that begins out of
// sight still says what it is. The name comes first: the length is written
// only beside a whole name, or a long piece of one.
func (v *view) paintClip(p *gui.Painter, cr, lanes gui.Rect, g editor.Geometry, proj timeline.Project, tr timeline.Track, cl timeline.Clip, look clipLook) {
	col := trackColor(tr.Kind)
	fillCol := col
	if tr.Kind.Overlay() && tr.Muted {
		fillCol = col.Alpha(0.45)
	}
	round := min(clipRound, cr.W/2)
	p.Fill(cr, fillCol, round)
	a, _ := proj.Asset(cl.AssetID)
	// A clip that plays a file shows the sound of the stretch it plays: a
	// video along its bottom, under its name, a sound in all of it.
	sounds := cl.Overlay == nil && a.Kind != timeline.AssetImage && !cl.Freeze
	silent := cl.Muted || tr.Muted || (!tr.Kind.Overlay() && proj.Soloing() && !tr.Solo)
	p.Clip(cr, round, func() {
		if x, ok := v.c.Extra(a.ID); ok && sounds && len(x.Peaks) > 0 {
			ink := colOnClip.Alpha(0.5)
			if silent {
				ink = colOnClip.Alpha(0.2)
			}
			span := cl.SourceSpan()
			if tr.Kind == timeline.TrackVideo {
				band := gui.Rect{X: cr.X, Y: cr.Y + cr.H - stripH - 1, W: cr.W, H: stripH + 1}
				p.Fill(band, colShade.Alpha(0.22), 0)
				v.paintWave(p, gui.Rect{X: cr.X, Y: band.Y + 1, W: cr.W, H: stripH - 1}, lanes, x, cl.In, span, ink, false)
			} else {
				v.paintWave(p, gui.Rect{X: cr.X, Y: cr.Y + nameBand, W: cr.W, H: cr.H - nameBand - 3}, lanes, x, cl.In, span, ink, true)
			}
		}
		v.paintFades(p, cr, g, look.fadeIn, look.fadeOut)
	})
	// A crisp edge to the block, a little lighter than its face.
	p.Border(cr, colOnClip.Alpha(0.18), 1, round)

	// The name and the length stand clear of the handles: those that trim,
	// at the ends of the selected clip, and those of the fades, which a
	// clip wide enough to have them shows under the pointer. They stand
	// between the fades, where the clip shows whole, while that leaves
	// them room.
	in, out, fades := g.FadeHandles(cl)
	from, to := max(cr.X, lanes.X)+clipPad, min(cr.X+cr.W, lanes.X+lanes.W)-clipPad
	if fades {
		off := cr.X - g.X(cl.Start)
		from, to = max(from, cr.X+editor.FadeInset+editor.FadeGrab+2), min(to, cr.X+cr.W-editor.FadeInset-editor.FadeGrab-2)
		if f, t := max(from, in+off+editor.FadeGrab+2), min(to, out+off-editor.FadeGrab-2); t-f >= nameRoom {
			from, to = f, t
		}
	}
	p.Clip(cr, round, func() {
		room := to - from
		if room < 14 {
			return
		}
		name := v.clipName(proj, cl)
		l := v.shaped(name, 11, s.Medium, 0, false)
		length := v.figure(v.c.Length(cl.Duration), 10, s.Regular)
		mid := cr.Y + nameBand/2 + 1
		if cl.Overlay != nil || a.Kind == timeline.AssetImage || cl.Freeze {
			mid = cr.Y + cr.H/2 // nothing under the name: it stands in the middle
		}
		var badge *gui.TextLayout
		var badgeW float32
		switch {
		case cl.Freeze:
			badge = v.shaped(v.t("Freeze"), 9.5, s.Semibold, 0, false)
			badgeW = badge.Width + 8
		case cl.Speed != 0:
			badge = v.figure(editor.FormatSpeed(cl.Speed), 9.5, s.Semibold)
			badgeW = badge.Width + 8
		}
		rightEdge := to
		badgeReserve := float32(0)
		if badgeW > 0 {
			badgeReserve = badgeW + 6
		}
		if beside := room - length.Width - 10 - badgeReserve; beside >= min(l.Width, nameRoom) {
			p.Text(length, rightEdge-length.Width, mid-length.Height/2, colOnClip.Alpha(0.86))
			rightEdge -= length.Width + 8
			room = rightEdge - from
		}
		if badge != nil && room >= badgeW {
			// When too little room stays beside the badge for readable clip
			// text, center the badge alone instead of showing a lone ellipsis.
			if room-badgeW-6 < 24 {
				pill := gui.Rect{X: from + (room-badgeW)/2, Y: mid - 7, W: badgeW, H: 14}
				p.Fill(pill, colShade.Alpha(0.38), 3)
				if cl.Freeze {
					p.Border(pill, colOnClip.Alpha(0.45), 1, 3)
				}
				p.Text(badge, pill.X+4, mid-badge.Height/2, colOnClip)
				return
			}
			pill := gui.Rect{X: rightEdge - badgeW, Y: mid - 7, W: badgeW, H: 14}
			p.Fill(pill, colShade.Alpha(0.38), 3)
			if cl.Freeze {
				p.Border(pill, colOnClip.Alpha(0.45), 1, 3)
			}
			p.Text(badge, pill.X+4, mid-badge.Height/2, colOnClip)
			rightEdge = pill.X - 6
			room = rightEdge - from
		}
		if room < 14 {
			return
		}
		if silent && sounds && room > 30 {
			p.Icon(iconQuiet, gui.Rect{X: from, Y: mid - 6, W: 12, H: 12}, colOnClip.Alpha(0.86))
			from, room = from+16, room-16
		}
		if l.Width > room {
			l = v.fitted(name, 11, room)
		}
		p.Text(l, from, mid-l.Height/2, colOnClip)
	})
	if look.handles && fades {
		v.paintFadeHandles(p, cr, g, cl, col)
	}
	if !look.selected {
		return
	}
	p.Border(cr, colRing, 2, round)
	if !editor.Handled(cr.W) {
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

// paintJoin marks the transition over the cut at x of the lane at y: a
// bowtie for a cross-dissolve, two triangles meeting at the cut, and a
// diamond for a dip to black, each as wide as the window the transition
// plays over (half is its width on either side of the cut, and at least a
// little, so that a short one can still be seen).
func (v *view) paintJoin(p *gui.Painter, x, y, half float32, join timeline.Join, lanes gui.Rect) {
	half = max(half, joinMin)
	if x+half < lanes.X || x-half > lanes.X+lanes.W {
		return
	}
	top, bottom := y+editor.ClipInset+joinPad, y+editor.LaneH-editor.ClipInset-joinPad
	mid := (top + bottom) / 2
	v.ramp.Reset()
	if join.Kind == timeline.TransitionDip {
		v.ramp.MoveTo(x-half, mid).LineTo(x, top).LineTo(x+half, mid).LineTo(x, bottom).Close()
	} else {
		v.ramp.MoveTo(x-half, top).LineTo(x, mid).LineTo(x-half, bottom).Close().
			MoveTo(x+half, top).LineTo(x, mid).LineTo(x+half, bottom).Close()
	}
	p.FillPath(&v.ramp, colShade.Alpha(0.42))
	p.StrokePath(&v.ramp, 1.25, colOnClip.Alpha(0.95))
}

// paintWave draws, in area, the waveform of the stretch of a file that
// starts at from and lasts span: a bar for each few units, as tall as the
// file is loud there. Mirrored, the bars grow both ways from the middle,
// as a sound is drawn; else up from the bottom. Only what is inside seen
// is drawn.
func (v *view) paintWave(p *gui.Painter, area, seen gui.Rect, x editor.Extra, from, span timeline.Us, ink s.Color, mirrored bool) {
	if area.W <= 0 || area.H <= 2 || span <= 0 {
		return
	}
	per := float64(span) / float64(area.W) // of the file's time to a unit
	first := max(0, int((seen.X-area.X)/barStep))
	for i := first; ; i++ {
		bx := area.X + float32(i)*barStep
		if bx+barW > area.X+area.W || bx > seen.X+seen.W {
			break
		}
		t0 := from + timeline.Us(float64(bx-area.X)*per)
		level, ok := x.Loudness(t0, t0+timeline.Us(barStep*per))
		if !ok {
			return
		}
		// The root of the loudness: what is quiet still shows its shape,
		// much as it is still heard.
		h := max(1, float32(math.Sqrt(float64(level)))*area.H)
		if mirrored {
			p.Fill(gui.Rect{X: bx, Y: area.Y + (area.H-h)/2, W: barW, H: h}, ink, 0)
		} else {
			p.Fill(gui.Rect{X: bx, Y: area.Y + area.H - h, W: barW, H: h}, ink, 0)
		}
	}
}

// paintFades draws the fades of a clip over it: what a fade has not shown
// yet is darkened, under the curve the clip comes up along, which is that
// of timeline.Ease.
func (v *view) paintFades(p *gui.Painter, cr gui.Rect, g editor.Geometry, in, out timeline.Us) {
	top, bottom := cr.Y, cr.Y+cr.H
	ramp := func(x0, w float32) { // w is negative for the fade at the end, which is drawn leftwards
		if w > -2 && w < 2 {
			return
		}
		// A cubic whose handles stand a third and two thirds along is
		// exactly 3x² − 2x³.
		x1 := x0 + w
		v.ramp.Reset().MoveTo(x0, top).LineTo(x0, bottom).CubeTo(x0+w/3, bottom, x0+2*w/3, top, x1, top).Close()
		p.FillPath(&v.ramp, colShade.Alpha(0.4))
		v.ramp.Reset().MoveTo(x0, bottom).CubeTo(x0+w/3, bottom, x0+2*w/3, top, x1, top)
		p.StrokePath(&v.ramp, 1.5, colOnClip.Alpha(0.9))
	}
	ramp(cr.X, min(g.Width(in), cr.W))
	ramp(cr.X+cr.W, -min(g.Width(out), cr.W))
}

// paintFadeHandles draws the two handles a clip's fades are drawn out by,
// on its top edge: each where its fade ends.
func (v *view) paintFadeHandles(p *gui.Painter, cr gui.Rect, g editor.Geometry, cl timeline.Clip, col s.Color) {
	in, out, ok := g.FadeHandles(cl)
	if !ok {
		return
	}
	// The clip is drawn a unit short of its length: so are its handles.
	off := cr.X - g.X(cl.Start)
	for _, x := range []float32{in + off, out + off} {
		k := gui.Rect{X: x - handleR, Y: cr.Y + editor.FadeTop - handleR, W: 2 * handleR, H: 2 * handleR}
		p.Fill(k, colOnClip, handleR)
		p.Border(k, col, 1.5, handleR)
	}
}

// paintGhost draws where a file dragged from the media list would land: an
// outline as long as its clip would be, on the lane under the pointer.
func (v *view) paintGhost(p *gui.Painter, r, lanes gui.Rect, g editor.Geometry, proj timeline.Project) {
	if !v.ghost.on {
		return
	}
	a, ok := proj.Asset(v.ghost.asset)
	i := editor.LaneAt(v.ghost.y, len(proj.Tracks))
	if !ok || i < 0 || v.ghost.x < editor.HeaderW {
		return
	}
	d := a.Duration
	if a.Kind == timeline.AssetImage {
		d = timeline.DefaultImageDuration
	}
	cr := gui.Rect{X: r.X + v.ghost.x, Y: r.Y + editor.LaneY(i) + editor.ClipInset, W: max(g.Width(d)-1, 2), H: editor.LaneH - 2*editor.ClipInset}
	col := s.Palette.Accent
	if !timeline.Fits(proj.Tracks[i].Kind, a.Kind) {
		col = s.Palette.Danger
	}
	p.Fill(cr, col.Alpha(0.18), clipRound)
	p.Border(cr, col, 1.5, clipRound)
}

// clipName is what a clip is labelled with: its text, or its file's name.
func (v *view) clipName(p timeline.Project, c timeline.Clip) string {
	if c.Overlay != nil { // a text of several lines is labelled by its first
		first, _, _ := strings.Cut(c.Overlay.Text, "\n")
		return first
	}
	if a, ok := p.Asset(c.AssetID); ok {
		return a.Name
	}
	return c.ID
}
