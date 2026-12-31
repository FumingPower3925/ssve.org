// Package ui draws the editor in a MyGo window: the media list, the stage
// the preview stands on with its transport, the inspector, the mixer and
// the timeline. It holds no editing state of its own. What it shows it
// reads from an editor.Controller, and what the user does it passes on to
// it.
package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// Options say how the editor is drawn.
type Options struct {
	// Chrome puts the toolbar and the status line inside the window. A
	// host that has a page around the window (the browser) shows them
	// there, as real buttons and a live region, and leaves this off.
	Chrome bool
}

// maxListed is how many media files the list shows.
const maxListed = 300

// view is the state of one window's interface.
type view struct {
	c *editor.Controller
	o Options

	// One signal for each thing that changes, so that a moving playhead
	// repaints the timeline and the clock, and remakes nothing.
	projectRev   *gui.Signal[int] // the project: tracks, clips, assets
	playheadSig  *gui.Signal[int] // where the playhead is
	selectionSig *gui.Signal[int] // which clip is selected
	statusSig    *gui.Signal[int] // the status message
	viewSig      *gui.Signal[int] // the timeline's zoom and scroll
	transportSig *gui.Signal[int] // playing, exporting
	mediaSig     *gui.Signal[int] // which assets have their files

	// over is what of the timeline the pointer is on, for its shape.
	over *gui.Signal[editor.HitKind]

	// labels are the shaped texts the window paints itself, kept so that
	// a frame shapes nothing it has drawn before.
	labels map[string]*gui.TextLayout
	// cap is the path of the playhead's cap, made again for each frame in
	// the same memory.
	cap gui.Path
}

// View returns the function that makes the editor's interface, for the
// Content of a MyGo window.
func View(c *editor.Controller, o Options) func() {
	return func() {
		// The window follows the system's appearance, or the page's choice
		// of one, in the colours the page has.
		gui.Current().SetThemes(themes())
		v := &view{c: c, o: o, labels: map[string]*gui.TextLayout{}}
		v.projectRev, v.playheadSig, v.selectionSig = gui.NewSignal(0), gui.NewSignal(0), gui.NewSignal(0)
		v.statusSig, v.viewSig, v.transportSig, v.mediaSig = gui.NewSignal(0), gui.NewSignal(0), gui.NewSignal(0), gui.NewSignal(0)
		v.over = gui.NewSignal(editor.HitNone)
		c.OnChange(v.changed)
		gui.OnCleanup(func() { c.OnChange(nil) })
		v.build()
	}
}

// changed turns what the controller says changed into the signals that
// the parts of the view follow.
func (v *view) changed(what editor.Change) {
	for _, m := range []struct {
		bit editor.Change
		sig *gui.Signal[int]
	}{
		{editor.ChangedProject, v.projectRev},
		{editor.ChangedPlayhead, v.playheadSig},
		{editor.ChangedSelection, v.selectionSig},
		{editor.ChangedStatus, v.statusSig},
		{editor.ChangedView, v.viewSig},
		{editor.ChangedTransport, v.transportSig},
		{editor.ChangedMedia, v.mediaSig},
	} {
		if what&m.bit != 0 {
			m.sig.Set(m.sig.Peek() + 1)
		}
	}
}

// can reports, for a binding to follow, whether a command of the toolbar
// would do something now.
func (v *view) can(pick func(editor.Toolbar) bool) func() bool {
	return func() bool {
		v.projectRev.Get()
		v.playheadSig.Get()
		v.selectionSig.Get()
		v.transportSig.Get()
		return pick(v.c.Toolbar())
	}
}

func (v *view) build() {
	c := v.c
	// A key held down repeats: the keys that act once per press ignore it.
	once := func(fn func()) func() {
		return func() {
			if !gui.Current().ShortcutRepeated() {
				fn()
			}
		}
	}
	gui.Shortcut(0, gui.KeySpace, once(c.TogglePlay))
	gui.Shortcut(0, gui.KeyS, once(c.SplitAtPlayhead))
	gui.Shortcut(0, gui.KeyDelete, once(c.DeleteSelected))
	gui.Shortcut(0, gui.KeyBackspace, once(c.DeleteSelected))
	gui.Shortcut(gui.Cmd, gui.KeyZ, c.Undo)
	gui.Shortcut(gui.Cmd|gui.Shift, gui.KeyZ, c.Redo)
	gui.Shortcut(gui.Cmd, gui.KeyY, c.Redo)
	gui.Shortcut(gui.Cmd, gui.KeyS, once(c.Save))
	gui.Shortcut(0, gui.KeyLeft, func() { c.StepFrames(-1) })
	gui.Shortcut(0, gui.KeyRight, func() { c.StepFrames(1) })
	gui.Shortcut(gui.Shift, gui.KeyLeft, func() { c.Step(-timeline.Second) })
	gui.Shortcut(gui.Shift, gui.KeyRight, func() { c.Step(timeline.Second) })
	gui.Shortcut(0, gui.KeyHome, c.Home)
	gui.Shortcut(0, gui.KeyEnd, c.End)
	gui.Shortcut(0, gui.KeyEscape, c.Escape)
	gui.Shortcut(0, gui.KeyEqual, func() { c.Zoom(1.25) })
	gui.Shortcut(gui.Shift, gui.KeyEqual, func() { c.Zoom(1.25) }) // + on most keyboards
	gui.Shortcut(0, gui.KeyMinus, func() { c.Zoom(0.8) })
	gui.Shortcut(0, gui.KeyF, once(c.Fit))
	gui.Shortcut(gui.Shift, gui.KeySlash, once(c.Help)) // ?
	gui.Shortcut(0, gui.KeyF1, once(c.Help))

	size := gui.Current().Size()
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(gap), s.Gap(gap))).Children(func() {
		if v.o.Chrome {
			v.toolbar()
		}
		// The panels are laid out anew when the window gets room for
		// another shape, and only then.
		gui.DynamicOn(func() shape { return shapeOf(size.Get().Width) }, v.panels)
		v.timelineView()
		if v.o.Chrome {
			gui.Text(func() string { v.statusSig.Get(); return c.Status() }).Style(s.Of(muted, s.SingleLine(true), s.Width(s.Fill)))
		}
	})
}

// shape is how the panels above the timeline are laid out, which the width
// of the window decides.
type shape int

const (
	// shapeWide has the media, the stage and the inspector with the mixer
	// side by side, each at its full width.
	shapeWide shape = iota
	// shapeMedium is the same with narrower sides.
	shapeMedium
	// shapeStacked has the stage beside one column of media, inspector and
	// mixer: a window too narrow for three columns.
	shapeStacked
)

// shapeOf is the shape a window of a width has room for.
func shapeOf(width float32) shape {
	switch {
	case width >= wideFrom:
		return shapeWide
	case width >= mediumFrom:
		return shapeMedium
	}
	return shapeStacked
}

// panels lays out the media, the stage with its transport, the inspector
// and the mixer in a shape.
func (v *view) panels(sh shape) {
	media, side := float32(mediaW), float32(sideW)
	if sh != shapeWide {
		media, side = mediaNarrow, sideNarrow
	}
	gui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Gap(gap))).Children(func() {
		if sh != shapeStacked {
			v.mediaPanel(s.Of(s.Width(media), s.Height(s.Fill)))
		}
		gui.Column().Style(s.Of(s.Grow(1), s.Width(0), s.Height(s.Fill), s.Gap(gap))).Children(func() {
			v.stage()
			v.transport(sh)
		})
		gui.Column().Style(s.Of(s.Width(side), s.Height(s.Fill), s.Gap(gap))).Children(func() {
			if sh == shapeStacked {
				// The media and the inspector share what the mixer
				// leaves of the column, two parts to three.
				v.mediaPanel(s.Of(s.Width(s.Fill), s.Height(0), s.Grow(2)))
				v.inspector(s.Of(s.Height(0), s.Grow(3)))
			} else {
				v.inspector(s.Grow(1))
			}
			v.mixerPanel()
		})
	})
}

// divider is a thin line between two groups of a row.
func divider() {
	gui.Box().Style(s.Of(s.Width(1), s.Height(18), s.Background(s.Palette.Border)))
}

// toolbar is the row of commands of a window with no page around it, in
// the groups the page has them in.
func (v *view) toolbar() {
	c := v.c
	button := func(label, cmd string) gui.Element {
		return gui.Button(label).Style(compact).OnClick(func() { _ = c.Command(cmd) })
	}
	not := func(pick func(editor.Toolbar) bool) func() bool {
		can := v.can(pick)
		return func() bool { return !can() }
	}
	gui.Row().Style(s.Of(rowStyle, panel, s.Width(s.Fill), s.Padding(8, 12), s.Gap(6))).Children(func() {
		gui.Text("SSVE").Style(s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.Padding(0, 6, 0, 0)))
		button("Add text", editor.CmdAddText)
		divider()
		button("Undo", editor.CmdUndo).Disabled(not(func(t editor.Toolbar) bool { return t.CanUndo }))
		button("Redo", editor.CmdRedo).Disabled(not(func(t editor.Toolbar) bool { return t.CanRedo }))
		divider()
		button("Split", editor.CmdSplit).Disabled(not(func(t editor.Toolbar) bool { return t.CanSplit }))
		button("Delete", editor.CmdDelete).Disabled(not(func(t editor.Toolbar) bool { return t.CanDelete }))
		gui.Spacer()
		button("Save", editor.CmdSave)
		button("Load", editor.CmdLoad)
		divider()
		gui.PrimaryButton("Export").Style(compact).OnClick(c.Export)
	})
}

// ---- media ----

// mediaKey changes when the list of media must be made anew: another
// asset, another name, or a file found or lost.
func (v *view) mediaKey() string {
	v.projectRev.Get()
	v.mediaSig.Get()
	var b strings.Builder
	for _, a := range v.c.Project().Assets {
		fmt.Fprintf(&b, "%s\x00%s\x00%s\x00%d\x00%d\x00%d\x00%t\x01", a.ID, a.Kind, a.Name, a.Duration, a.Width, a.Height, v.c.Bound(a.ID))
	}
	return b.String()
}

// mediaPanel lists the files of the project, in the room that place gives
// it.
func (v *view) mediaPanel(place s.Attr) {
	c := v.c
	gui.Column().Style(s.Of(panel, place)).Children(func() {
		gui.Row().Style(rowStyle).Children(func() {
			gui.Text("Media").Style(heading)
			gui.Text(func() string {
				v.projectRev.Get()
				if n := len(c.Project().Assets); n > 0 {
					return fmt.Sprint(n)
				}
				return ""
			}).Style(small)
			gui.Spacer()
			gui.Button("Open media…").Style(compact).OnClick(c.OpenMedia)
		})
		gui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill))).Children(func() {
			gui.DynamicOn(v.mediaKey, func(string) {
				assets := c.Project().Assets
				if len(assets) == 0 {
					gui.Text("Drop video, picture or sound files anywhere in the window, or paste them. They stay on this device.").Style(s.Of(muted, s.LineHeight(1.5)))
					return
				}
				gui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
					for _, a := range assets[:min(len(assets), maxListed)] {
						v.mediaCard(a)
					}
					if more := len(assets) - maxListed; more > 0 {
						gui.Text(fmt.Sprintf("… and %d more", more)).Style(muted)
					}
				})
			})
		})
	})
}

// kindTag is the small coloured name of a kind of media.
func kindTag(k timeline.AssetKind) {
	col := colVideo
	if k == timeline.AssetAudio {
		col = colAudio
	}
	gui.Text(strings.ToUpper(string(k))).Style(s.Of(s.FontSize(9), s.FontWeight(s.Bold), s.LetterSpacing(0.4), s.TextColor(colOnClip),
		s.Background(col), s.Radius(4), s.Padding(2, 5), s.NoShrink(true)))
}

// assetMeta says how long and how large a file is, as far as that is known.
func assetMeta(a timeline.Asset) string {
	var parts []string
	if a.Kind != timeline.AssetImage && a.Duration > 0 {
		parts = append(parts, editor.FormatLength(a.Duration))
	}
	if a.Width > 0 && a.Height > 0 {
		parts = append(parts, fmt.Sprintf("%d × %d", a.Width, a.Height))
	}
	if len(parts) == 0 {
		return "Picture"
	}
	return strings.Join(parts, " · ")
}

// mediaCard is one file of the list: its kind and name, how long and how
// large it is, whether its file is missing, a button for each track it can
// go on, and one to take it out of the project.
func (v *view) mediaCard(a timeline.Asset) {
	c := v.c
	add := func(label string, kind timeline.TrackKind) {
		gui.Button(label).Style(tiny).
			Label(fmt.Sprintf("Add %s to the %s track", a.Name, kind)).
			OnClick(func() { c.AddToTimeline(a.ID, kind) })
	}
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Padding(8), s.Radius(8),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
		gui.Row().Style(s.Of(rowStyle, s.Gap(6))).Children(func() {
			kindTag(a.Kind)
			gui.Text(a.Name).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.Width(0), s.Grow(1), s.SingleLine(true))).TooltipTruncated()
		})
		gui.Row().Style(s.Of(rowStyle, s.Gap(6))).Children(func() {
			gui.Text(assetMeta(a)).Style(s.Of(small, s.Width(0), s.Grow(1), s.SingleLine(true)))
			if !c.Bound(a.ID) {
				gui.Text("missing").Style(s.Of(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Warning),
					s.BorderWidth(1), s.BorderColor(s.Palette.Warning), s.Radius(8), s.Padding(1, 6), s.NoShrink(true))).
					Tooltip("Add this file again to relink it")
			}
		})
		gui.Row().Style(s.Of(rowStyle, s.Gap(6))).Children(func() {
			if a.Kind == timeline.AssetAudio {
				add("+ Audio", timeline.TrackAudio)
				add("+ Music", timeline.TrackMusic)
			} else {
				add("+ Video", timeline.TrackVideo)
			}
			gui.Spacer()
			gui.Button("").Label("Remove " + a.Name).Tooltip("Remove from the project").Style(s.Of(tiny, s.Padding(3, 5), s.TextColor(s.Palette.TextMuted))).
				OnClick(func() { c.RemoveAsset(a.ID) }).
				Children(func() { gui.Icon(iconRemove).Style(s.Of(s.Width(13), s.Height(13))) })
		})
	})
}

// ---- stage and transport ----

// fitRect letterboxes a w:h frame inside r.
func fitRect(r gui.Rect, w, h float32) gui.Rect {
	if w <= 0 || h <= 0 || r.W <= 0 || r.H <= 0 {
		return r
	}
	k := min(r.W/w, r.H/h)
	fw, fh := w*k, h*k
	return gui.Rect{X: r.X + (r.W-fw)/2, Y: r.Y + (r.H-fh)/2, W: fw, H: fh}
}

// inset is r with a margin of m inside every edge, as far as there is room.
func inset(r gui.Rect, m float32) gui.Rect {
	m = max(0, min(m, r.W/2, r.H/2))
	return gui.Rect{X: r.X + m, Y: r.Y + m, W: r.W - 2*m, H: r.H - 2*m}
}

// The words of a stage with no film on it.
const (
	stageHint = "Drop video, images, or audio anywhere to start"
	stageMore = "Or choose Open media. Your files stay on this device."
)

// stage is the dark matte the preview stands on. The frame of the film is
// drawn in it, and the host is told where: the page puts its canvas there.
// With no film yet, the frame says how to start one; in a window with no
// page around it, it says what would show.
func (v *view) stage() {
	c := v.c
	var placed gui.Rect
	box := gui.Box().Label("Preview").
		Value(func() string {
			v.projectRev.Get()
			if c.Project().Duration() == 0 {
				return stageHint
			}
			return ""
		}).
		Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Background(colMatte), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border)))
	box.Draw(func(p *gui.Painter, r gui.Rect) {
		proj := c.Project()
		fit := fitRect(inset(r, 14), float32(proj.Width), float32(proj.Height))
		if fit != placed {
			placed = fit
			c.PlacePreview(fit.X, fit.Y, fit.W, fit.H)
		}
		p.Fill(fit, colFilm, 4)
		p.Border(fit, colOnMat.Alpha(0.28), 1, 4)
		switch {
		case proj.Duration() == 0:
			v.paintStageHint(p, fit)
		case v.o.Chrome:
			p.Text(v.label(v.showing(proj), 12), fit.X+10, fit.Y+8, colOnMat)
		}
	})
	gui.Effect(func() {
		v.projectRev.Get() // the frame size is the project's
		if v.o.Chrome {
			v.playheadSig.Get()
		}
		box.Repaint()
	})
}

// paintStageHint writes in the middle of an empty frame how to start.
func (v *view) paintStageHint(p *gui.Painter, fit gui.Rect) {
	width := fit.W - 32
	if width < 80 {
		return
	}
	title := gui.ShapeText(stageHint, s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.MaxLines(3)), width)
	more := gui.ShapeText(stageMore, s.Of(s.FontSize(12), s.MaxLines(2)), width)
	y := fit.Y + (fit.H-title.Height-8-more.Height)/2
	p.Text(title, fit.X+(fit.W-title.Width)/2, y, s.Hex("#ffffff").Alpha(0.92))
	p.Text(more, fit.X+(fit.W-more.Width)/2, y+title.Height+8, colOnMat)
}

// showing names what the preview would show at the playhead.
func (v *view) showing(p timeline.Project) string {
	f := p.Compose(min(v.c.Playhead(), max(0, p.Duration()-1)))
	if len(f.Videos) == 0 {
		return "Black (the preview and the export need the browser build)"
	}
	top := f.Videos[len(f.Videos)-1]
	if a, ok := p.Asset(top.AssetID); ok {
		return a.Name
	}
	return top.AssetID
}

// transport is the bar under the stage: to the start, a frame back, play
// or pause, a frame on, the time, and the zoom of the timeline. Where the
// window leaves it less room it says less: the zoom goes unnamed, and in
// the narrowest shape play shows its mark alone.
func (v *view) transport(sh shape) {
	c := v.c
	glyph := func(svg *gui.SVG, label, tip string, do func()) {
		gui.Button("").Label(label).Tooltip(tip).Style(s.Of(compact, s.Padding(5, 7))).OnClick(do).
			Children(func() { gui.Icon(svg).Style(s.Of(s.Width(16), s.Height(16))) })
	}
	playing := func() bool { v.transportSig.Get(); return c.Playing() }
	name := func() string {
		if playing() {
			return "Pause"
		}
		return "Play"
	}
	gui.Row().Style(s.Of(rowStyle, panel, s.Width(s.Fill), s.Padding(8, 12), s.Gap(6))).Children(func() {
		glyph(iconStart, "Go to start", "Go to the start (Home)", c.Home)
		glyph(iconBack, "Step back", "Back one frame (Left)", func() { c.StepFrames(-1) })
		playW := float32(84)
		if sh == shapeStacked {
			playW = 40
		}
		gui.Button("").Label(name).Tooltip("Play or pause (Space)").Style(s.Of(compact, s.Padding(5, 10), s.Width(playW), s.FontWeight(s.Semibold))).
			OnClick(c.TogglePlay).
			Children(func() {
				gui.Icon(func() *gui.SVG {
					if playing() {
						return iconPause
					}
					return iconPlay
				}).Style(s.Of(s.Width(14), s.Height(14)))
				if sh != shapeStacked {
					gui.Text(name)
				}
			})
		glyph(iconForward, "Step forward", "Forward one frame (Right)", func() { c.StepFrames(1) })
		gui.Box().Style(s.Width(6))
		v.clock()
		gui.Spacer()
		if sh == shapeWide {
			gui.Text("Zoom").Style(small)
		}
		gui.Button("Fit").Label("Fit the film").Tooltip("Show the whole film (F)").Style(compact).OnClick(c.Fit)
		gui.Button("−").Label("Zoom out").Tooltip("Zoom out (-)").Style(s.Of(compact, s.Width(30))).OnClick(func() { c.Zoom(0.8) })
		gui.Button("+").Label("Zoom in").Tooltip("Zoom in (+)").Style(s.Of(compact, s.Width(30))).OnClick(func() { c.Zoom(1.25) })
	})
}

// The clock's type, and the room it is given: two times of up to a
// hundred minutes with what stands between them.
const (
	clockSize = 13
	clockW    = 132
)

// clock shows the playhead and the length of the film as mm:ss.d, each
// digit in a slot as wide as the widest, so that the time does not shake
// as it runs: a canvas in a browser has no tabular figures to ask for.
func (v *view) clock() {
	c := v.c
	read := func() string {
		return editor.FormatClock(c.Playhead()) + " / " + editor.FormatClock(c.Project().Duration())
	}
	box := gui.Box().Label("Time").
		Value(func() string { v.playheadSig.Get(); v.projectRev.Get(); return read() }).
		Style(s.Of(s.Width(clockW), s.Height(20), s.NoShrink(true)))
	box.Draw(func(p *gui.Painter, r gui.Rect) {
		var slot float32
		for d := '0'; d <= '9'; d++ {
			slot = max(slot, v.bold(string(d), clockSize).Width)
		}
		x, now := r.X, true
		for _, ch := range read() {
			if ch == '/' {
				now = false
			}
			l, col := v.bold(string(ch), clockSize), s.Palette.Text
			if !now {
				l, col = v.label(string(ch), clockSize), s.Palette.TextMuted
			}
			w := l.Width
			switch {
			case ch >= '0' && ch <= '9':
				w = slot
			case ch == ' ':
				w = slot / 2
			}
			p.Text(l, x+(w-l.Width)/2, r.Y+(r.H-l.Height)/2, col)
			x += w
		}
	})
	gui.Effect(func() {
		v.playheadSig.Get()
		v.projectRev.Get()
		box.Repaint()
	})
}

// ---- timeline ----

// maxLanes is how many lanes show without scrolling.
const maxLanes = 6

func (v *view) timelineView() {
	c := v.c
	lanes := func() int { v.projectRev.Get(); return len(c.Project().Tracks) }
	gui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Dynamic(func() s.Attr {
		return s.Height(editor.Height(min(lanes(), maxLanes)))
	}))).Children(func() {
		box := gui.Box().Label("Timeline").Style(s.Of(s.Width(s.Fill), s.Background(s.Palette.Surface), s.Radius(palette.Panel),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Dynamic(func() s.Attr { return s.Height(editor.Height(lanes())) }),
			s.Dynamic(func() s.Attr { return s.Cursor(cursorOver(v.over.Get())) })))
		box.Draw(v.paintTimeline).
			OnPointer(func(ev gui.PointerEvent) {
				switch ev.Kind {
				case gui.PointerPress:
					if ev.Button == 0 {
						c.Press(ev.X, ev.Y)
					}
				case gui.PointerMove:
					c.Move(ev.X, ev.Y)
				case gui.PointerRelease:
					c.Release()
					v.hover(ev.X, ev.Y)
				default: // the press was taken away: nothing it did counts
					c.CancelPointer()
				}
			}).
			OnPointerMove(v.hover).
			OnHover(func(in bool) {
				if !in {
					v.over.Set(editor.HitNone)
				}
			}).
			OnScroll(func(ev gui.ScrollEvent) bool {
				if ev.Mods&(gui.Cmd|gui.Ctrl) != 0 {
					c.ZoomAt(float32(math.Exp(float64(-ev.DY)*0.0015)), ev.X)
				} else {
					c.ScrollBy(ev.DX + ev.DY)
				}
				return true
			})
		gui.Effect(func() {
			v.projectRev.Get()
			v.playheadSig.Get()
			v.selectionSig.Get()
			v.viewSig.Get()
			box.Repaint()
		})
	})
}

// hover notes what of the timeline the pointer is on.
func (v *view) hover(x, y float32) {
	v.over.Set(v.c.Geometry().Hit(v.c.Project(), x, y).Kind)
}

// cursorOver is the shape of the pointer over a part of the timeline: it
// says what a press there would take hold of.
func cursorOver(k editor.HitKind) s.CursorShape {
	switch k {
	case editor.HitHead, editor.HitTail:
		return s.CursorResizeEW
	case editor.HitClip:
		return s.CursorGrab
	case editor.HitRuler:
		return s.CursorPointer
	}
	return s.CursorDefault
}
