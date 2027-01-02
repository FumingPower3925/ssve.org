// Package ui draws the editor in a MyGo window: a bin on the left behind an
// icon rail (media, titles, captions, audio), the monitor the preview
// stands on, a tabbed panel on the right (the clip, the captions, the
// mix), and under them one bar of tools and transport, the overview of the
// whole film and the timeline. It holds no editing state of its own. What it shows it reads from an editor.Controller, and what the user
// does it passes on to it.
package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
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
	listSig      *gui.Signal[int] // the pictures and waveforms of the media, and which of it is listed
	toolSig      *gui.Signal[int] // the tool in hand, and whether edges snap
	langSig      *gui.Signal[int] // the language everything is written in

	// binTab and sideTab are the tab of the bin (see bin) and that of the
	// panel on the right (see side) that show: they are the window's, not
	// the project's, and are kept across a change of language.
	binTab, sideTab *gui.Signal[int]
	// sideFor is the clip the tab of the side was last chosen for.
	sideFor string
	// over is the shape of the pointer over the timeline: it says what a
	// press there would do.
	over *gui.Signal[s.CursorShape]
	// overviewOver is the same over the overview strip.
	overviewOver *gui.Signal[s.CursorShape]
	// renameTrack holds the ID of the track currently being renamed inline,
	// or "" when no rename bar is open.
	renameTrack *gui.Signal[string]
	// hot is what of the timeline the pointer is on, for what is drawn
	// only there: the fade handles of a clip, and the line of the blade.
	hot hover
	// ghost is where a file dragged from the media list would land.
	ghost ghost
	// held says that the press now going down took a slider.
	held bool

	// labels are the shaped texts the window paints itself, kept so that
	// a frame shapes nothing it has drawn before.
	labels map[string]*gui.TextLayout
	// cap and ramp are the paths of the playhead's cap and of a fade,
	// made again for each use in the same memory.
	cap, ramp gui.Path
	// pictures are the small pictures of the media, as the window draws
	// them.
	pictures map[string]picture
	// menu is what the last right click on the timeline offers, until the
	// menu it opens is made of it.
	menu []editor.MenuItem
	// timeline is the box the timeline is drawn in, overview that of the
	// strip above it, and named the parts around it whose places the editor
	// is told.
	timeline gui.Element
	overview gui.Element
	named    map[string]gui.Element

	// mediaIn and sideIn are the widths inside the panel of the media and
	// inside those of the inspector and the mixer, in the shape the window
	// has, and nameW that of the column the names of the inspector's rows
	// stand in, in the language spoken.
	mediaIn, sideIn, nameW float32
}

// hover is what of the timeline the pointer is on.
type hover struct {
	clip string // the clip, "" for none
	// cut is where the blade would cut that clip, while ok is set.
	cut timeline.Us
	ok  bool
}

// ghost is a file being dragged over the timeline.
type ghost struct {
	on    bool
	asset string
	x, y  float32 // where it is, in the timeline's box
}

// picture is a small picture of a file with the bitmap made of it.
type picture struct {
	of  *editor.Thumb
	bmp *gui.Bitmap
}

// dragged is what a card of the media list drags: its file.
type dragged struct{ asset string }

// View returns the function that makes the editor's interface, for the
// Content of a MyGo window.
func View(c *editor.Controller, o Options) func() {
	speakBuiltin()
	return func() {
		// The window follows the system's appearance, or the page's choice
		// of one, in the colours the page has.
		gui.Current().SetThemes(themes())
		v := &view{c: c, o: o, labels: map[string]*gui.TextLayout{}, pictures: map[string]picture{}, named: map[string]gui.Element{}}
		v.projectRev, v.playheadSig, v.selectionSig = gui.NewSignal(0), gui.NewSignal(0), gui.NewSignal(0)
		v.statusSig, v.viewSig, v.transportSig, v.mediaSig = gui.NewSignal(0), gui.NewSignal(0), gui.NewSignal(0), gui.NewSignal(0)
		v.listSig, v.toolSig, v.langSig = gui.NewSignal(0), gui.NewSignal(0), gui.NewSignal(0)
		v.over = gui.NewSignal(s.CursorDefault)
		v.overviewOver = gui.NewSignal(s.CursorDefault)
		v.binTab, v.sideTab = gui.NewSignal(0), gui.NewSignal(0)
		v.renameTrack = gui.NewSignal("")
		c.OnChange(v.changed)
		gui.OnCleanup(func() { c.OnChange(nil) })
		v.build()
	}
}

// t is a sentence of the interface in the editor's language.
func (v *view) t(key string, args ...any) string { return v.c.T(key, args...) }

// changed turns what the controller says changed into the signals that
// the parts of the view follow.
func (v *view) changed(what editor.Change) {
	if what&editor.ChangedTools != 0 {
		v.hot.ok = false // the blade's line goes with the blade
	}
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
		{editor.ChangedList, v.listSig},
		{editor.ChangedTools, v.toolSig},
		{editor.ChangedLanguage, v.langSig},
	} {
		if what&m.bit != 0 {
			m.sig.Set(m.sig.Peek() + 1)
		}
	}
}

// can reports, for a binding to follow, whether something can be done now:
// it is asked again whenever the answer may have changed.
func (v *view) can(ask func() bool) func() bool {
	return func() bool {
		v.projectRev.Get()
		v.playheadSig.Get()
		v.selectionSig.Get()
		v.transportSig.Get()
		return ask()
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
	gui.Shortcut(0, gui.KeyV, once(func() { c.SetTool(editor.ToolSelect) }))
	gui.Shortcut(0, gui.KeyC, once(func() { c.SetTool(editor.ToolBlade) }))
	gui.Shortcut(gui.Shift, gui.KeyC, once(c.AddCaption))
	gui.Shortcut(0, gui.KeyN, once(c.ToggleSnap))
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
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(colSeam), s.Gap(gap))).OnPressInside(v.pressed).Children(func() {
		// Everything that is written is made anew in another language.
		gui.DynamicOn(func() int { return v.langSig.Get() }, func(int) {
			clear(v.labels)
			if v.o.Chrome {
				v.toolbar()
			}
			// The panels are laid out anew when the window gets room for
			// another shape, and only then.
			gui.DynamicOn(func() shape { return shapeOf(size.Get().Width) }, func(sh shape) { v.panels(sh) })
			v.timelinePanel(size)
			if v.o.Chrome {
				gui.Text(func() string { v.statusSig.Get(); return c.Status() }).Style(s.Of(muted, s.SingleLine(true), s.Width(s.Fill), s.Background(s.Palette.Surface), s.Padding(4, panelPad)))
			}
		})
	})
}

// pressed runs after each press of the pointer in the window. What was
// pressed has the keyboard by then, and a button with the keyboard takes
// Space and Enter before the editor does, as a row of choices takes the
// arrows: Space after a click on Snap would switch snapping again and not
// play the film. So a press leaves the keyboard with the editor, unless it
// went to a field to type in, to an open menu, or to a slider, which
// gives the keyboard back as it is let go (hold). A control reached with
// Tab keeps its keys.
func (v *view) pressed() {
	if v.held {
		v.held = false
		return
	}
	v.keys()
}

// keys leaves the keyboard with the editor, unless a field that is typed
// in or an open menu has it.
func (v *view) keys() {
	if c := gui.Current(); !c.FocusTakesText() && !c.FocusSelectsText() && !c.FocusInOverlay() {
		c.Blur()
	}
}

// hold is what a slider does as the pointer takes it and as it lets it go.
// One drag of a slider is one step of history, which ends as the slider is
// let go or as the keyboard leaves it: so the keyboard stays with it for
// as long as it is held, and is the editor's again after.
func (v *view) hold(down bool) {
	v.held = down
	if !down {
		v.c.EndEdit()
		v.keys()
	}
}

// shape is how the panels above the timeline are laid out, which the width
// of the window decides: the bin, the monitor and the panel on the right
// side by side, each at its full width or, in a narrower window, at a
// narrower one.
type shape int

const (
	shapeWide shape = iota
	shapeNarrow
)

// shapeOf is the shape a window of a width has room for.
func shapeOf(width float32) shape {
	if width >= wideFrom {
		return shapeWide
	}
	return shapeNarrow
}

// widths are the widths of the bin (without its rail) and of the panel on
// the right in a shape.
func (sh shape) widths() (bin, side float32) {
	if sh == shapeWide {
		return mediaW, sideW
	}
	return mediaNarrow, sideNarrow
}

// panels lays out the bin, the monitor and the panel on the right in a shape.
func (v *view) panels(sh shape) {
	media, side := sh.widths()
	v.mediaIn, v.sideIn = media-panelEdge, side-panelEdge
	gui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Height(0), s.Gap(gap))).Children(func() {
		v.bin(media)
		gui.Column().Style(s.Of(s.Grow(1), s.Width(0), s.Height(s.Fill), s.Gap(gap))).Children(v.monitor)
		v.side(side)
	})
}

// divider is a thin line between two groups of a row.
func divider() {
	gui.Box().Style(s.Of(s.Width(1), s.Height(18), s.Background(s.Palette.Border), s.NoShrink(true)))
}

// toolbar is the row of commands of a window with no page around it, in
// the groups the page has them in.
func (v *view) toolbar() {
	c := v.c
	button := func(label, cmd string) gui.Element {
		return gui.Button(label).Style(compact).OnClick(func() { _ = c.Command(cmd) })
	}
	gui.Row().Style(s.Of(rowStyle, panel, s.Width(s.Fill), s.Padding(8, 12), s.Gap(6))).Children(func() {
		gui.Text("SSVE").Style(s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.LetterSpacing(1.5), s.Padding(0, 6, 0, 0)))
		button(v.t("Add text"), editor.CmdAddText)
		button(v.t("Add caption"), editor.CmdAddCaption)
		divider()
		canUndo := v.can(func() bool { return c.Toolbar().CanUndo })
		canRedo := v.can(func() bool { return c.Toolbar().CanRedo })
		button(v.t("Undo"), editor.CmdUndo).Disabled(func() bool { return !canUndo() })
		button(v.t("Redo"), editor.CmdRedo).Disabled(func() bool { return !canRedo() })
		gui.Spacer()
		// The language: the menu lists each in its own words.
		gui.Button(c.Language().Mark()).Label(v.t("Language")).Tooltip(v.t("Language")).Style(s.Of(compact, mono)).
			Menu(func(m *gui.Menu) {
				for _, l := range i18n.Langs() {
					m.Item(l.Name()).Radio(l == c.Language()).OnClick(func() { c.SetLanguage(l, true) })
				}
			})
		divider()
		button(v.t("Save"), editor.CmdSave)
		button(v.t("Load"), editor.CmdLoad)
		divider()
		gui.PrimaryButton(v.t("Export")).Style(compact).OnClick(c.Export)
	})
}

// ---- media ----

// mediaKey changes when the list of media must be made anew: another
// asset in it, another name, or a file found or lost. The pictures and the
// waveforms of the files are drawn when they come, and remake nothing.
func (v *view) mediaKey() string {
	v.projectRev.Get()
	v.mediaSig.Get()
	v.listSig.Get()
	var b strings.Builder
	fmt.Fprintf(&b, "%d\x01", len(v.c.Project().Assets))
	for _, a := range v.c.Listed() {
		fmt.Fprintf(&b, "%s\x00%s\x00%s\x00%d\x00%d\x00%d\x00%t\x00%t\x01", a.ID, a.Kind, a.Name, a.Duration, a.Width, a.Height, a.Music, v.c.Bound(a.ID))
	}
	return b.String()
}

// mediaTab lists the files of the project in the bin: a field to search
// them by name, the kinds to show, and a card each.
func (v *view) mediaTab() {
	c := v.c
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8))).Children(func() {
		gui.Row().Style(rowStyle).Children(func() {
			gui.Text(caps(v.t("Media"))).Style(heading)
			gui.Text(func() string {
				v.projectRev.Get()
				v.listSig.Get()
				all, listed := len(c.Project().Assets), len(c.Listed())
				switch {
				case all == 0:
					return ""
				case listed != all:
					return fmt.Sprintf("%d/%d", listed, all)
				}
				return fmt.Sprint(all)
			}).Style(s.Of(small, mono))
			gui.Spacer()
			v.name("bin-open", gui.Button(v.t("Open media…")).Style(compact).OnClick(c.OpenMedia))
		})
		query := gui.NewSignal(c.MediaQuery())
		v.name("search", gui.SearchField(query).Placeholder(v.t("Search media")).Label(v.t("Search media")).Style(s.Of(s.Width(s.Fill), s.FontSize(12), s.Background(colWell))))
		gui.Watch(func() string { return query.Get() }, func(now, _ string) { c.SetMediaQuery(now) })
		filter := gui.NewSignal(int(c.MediaFilter()))
		kinds := editor.MediaFilters()
		names := make([]string, len(kinds))
		for i, n := range kinds {
			names[i] = v.t(n)
		}
		pills := v.segmented(filter, 11, v.mediaIn, names...)
		pills.Label(v.t("Kind of media")).Style(s.Width(s.Fill)).
			OnChange(func() { c.SetMediaFilter(editor.MediaFilter(filter.Peek())) })
		for i, n := range kinds {
			v.name("filter-"+strings.ToLower(n), pills.Choice(i))
		}
		gui.ScrollView().Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))).Children(func() {
			gui.DynamicOn(v.mediaKey, func(string) {
				v.unname("card:")
				v.unname("add:")
				all, listed := c.Project().Assets, c.Listed()
				switch {
				case len(all) == 0:
					gui.Text(v.t("Drop video, picture or sound files anywhere in the window, or paste them. They stay on this device.")).Style(s.Of(muted, s.LineHeight(1.5)))
					return
				case len(listed) == 0:
					gui.Text(v.t("No file of the list matches.")).Style(s.Of(muted, s.LineHeight(1.5)))
					return
				}
				gui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
					for _, a := range listed[:min(len(listed), maxListed)] {
						v.mediaCard(a)
					}
					if more := len(listed) - maxListed; more > 0 {
						gui.Text(v.t("… and %d more", more)).Style(muted)
					}
				})
			})
		})
	})
}

// badge is the small name of what a file is, on the colour of its clips.
func (v *view) badge(a timeline.Asset) {
	gui.Text(v.t(editor.Badge(a))).Style(s.Of(mono, s.FontSize(9), s.FontWeight(s.Bold), s.LetterSpacing(0.6), s.TextColor(colOnClip),
		s.Background(assetColor(a)), s.Radius(2), s.Padding(1.5, 4), s.NoShrink(true), s.SingleLine(true)))
}

// assetMeta says how long and how large a file is, as far as that is known.
func (v *view) assetMeta(a timeline.Asset) string {
	var parts []string
	if a.Kind != timeline.AssetImage && a.Duration > 0 {
		parts = append(parts, v.c.Length(a.Duration))
	}
	if a.Width > 0 && a.Height > 0 {
		parts = append(parts, fmt.Sprintf("%d×%d", a.Width, a.Height))
	}
	return strings.Join(parts, " · ")
}

// The measures of the small picture of a file on its card.
const (
	thumbW = 64
	thumbH = 40
)

// bitmap is the small picture of an asset as the window draws it, made
// once of each picture the host sends.
func (v *view) bitmap(assetID string) *gui.Bitmap {
	x, _ := v.c.Extra(assetID)
	if x.Picture == nil {
		delete(v.pictures, assetID)
		return nil
	}
	if had, ok := v.pictures[assetID]; ok && had.of == x.Picture {
		return had.bmp
	}
	bmp := gui.NewBitmap(rgba(x.Picture))
	v.pictures[assetID] = picture{of: x.Picture, bmp: bmp}
	return bmp
}

// thumb is the small picture of a file on its card: a frame of a video, a
// picture made small, the waveform of a sound. Until the host has read the
// file, and for a file it does not have, a mark of what the file is.
func (v *view) thumb(a timeline.Asset) {
	box := gui.Box().Style(s.Of(s.Width(thumbW), s.Height(thumbH), s.NoShrink(true)))
	box.Draw(func(p *gui.Painter, r gui.Rect) {
		const round = 3
		p.Clip(r, round, func() {
			if bmp := v.bitmap(a.ID); bmp != nil {
				p.Fill(r, colFilm, 0)
				p.Image(bmp, r, gui.Cover)
				return
			}
			mark := iconFrame
			if a.Kind == timeline.AssetAudio {
				p.Fill(r, assetColor(a), 0)
				if x, ok := v.c.Extra(a.ID); ok && len(x.Peaks) > 0 {
					v.paintWave(p, gui.Rect{X: r.X + 4, Y: r.Y + 5, W: r.W - 8, H: r.H - 10}, r, x, 0, a.Duration, colOnClip.Alpha(0.85), true)
					return
				}
				if mark = iconWave; a.Music {
					mark = iconNote
				}
				p.Icon(mark, gui.Rect{X: r.X + (r.W-18)/2, Y: r.Y + (r.H-18)/2, W: 18, H: 18}, colOnClip.Alpha(0.85))
				return
			}
			p.Fill(r, colMatte, 0)
			p.Icon(mark, gui.Rect{X: r.X + (r.W-18)/2, Y: r.Y + (r.H-18)/2, W: 18, H: 18}, colOnMat)
		})
		p.Border(r, s.Palette.Border, 1, round)
	})
	gui.Effect(func() { v.listSig.Get(); box.Repaint() })
}

// mediaCard is one file of the list: a small picture of it, its name, what
// it is, how long and how large, whether its file is missing, a button for
// each kind of track it can go on, and one to take it out of the project.
// The card can be dragged onto a track of the timeline.
func (v *view) mediaCard(a timeline.Asset) {
	c := v.c
	add := func(label string, kind timeline.TrackKind, first bool) {
		look := s.Of(tiny, s.FontWeight(s.Semibold))
		if !first { // the other place it can go is offered more quietly
			look = s.Of(tiny, s.TextColor(s.Palette.TextMuted), s.BorderColor(s.Transparent), s.Background(s.Transparent))
		}
		v.name("add:"+a.ID+":"+string(kind), gui.Button(label).Style(look).
			Label(v.t("Add %s to the timeline: %s", a.Name, label)).
			OnClick(func() { c.AddToTimeline(a.ID, kind) }))
	}
	card := gui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(6), s.Radius(palette.Radius), s.Align(s.Start),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.BorderColor(s.Palette.BorderStrong))))
	card.Drag(dragged{asset: a.ID})
	v.name("card:"+a.ID, card)
	card.Children(func() {
		v.thumb(a)
		gui.Column().Style(s.Of(s.Width(0), s.Grow(1), s.Gap(4))).Children(func() {
			gui.Row().Style(s.Of(rowStyle, s.Gap(4))).Children(func() {
				gui.Text(a.Name).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.Width(0), s.Grow(1), s.SingleLine(true))).TooltipTruncated()
				gui.Button("").Label(v.t("Remove %s", a.Name)).Tooltip(v.t("Remove from the project")).
					Style(s.Of(tiny, s.Padding(2, 3), s.TextColor(s.Palette.TextMuted), s.BorderColor(s.Transparent), s.Background(s.Transparent))).
					OnClick(func() { c.RemoveAsset(a.ID) }).
					Children(func() { gui.Icon(iconRemove).Style(s.Of(s.Width(12), s.Height(12))) })
			})
			gui.Row().Style(s.Of(rowStyle, s.Gap(6))).Children(func() {
				v.badge(a)
				gui.Text(v.assetMeta(a)).Style(s.Of(small, mono, s.FontSize(10.5), s.Width(0), s.Grow(1), s.SingleLine(true)))
				if !c.Bound(a.ID) {
					gui.Text(v.t("missing")).Style(s.Of(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Warning),
						s.BorderWidth(1), s.BorderColor(s.Palette.Warning), s.Radius(2), s.Padding(0, 5), s.NoShrink(true))).
						Tooltip(v.t("Add this file again to relink it"))
				}
			})
			gui.Row().Style(s.Of(rowStyle, s.Gap(4))).Children(func() {
				switch {
				case a.Kind != timeline.AssetAudio:
					add(v.t("+ Video"), timeline.TrackVideo, true)
				case a.Music:
					add(v.t("+ Music"), timeline.TrackMusic, true)
					add(v.t("+ Audio"), timeline.TrackAudio, false)
				default:
					add(v.t("+ Audio"), timeline.TrackAudio, true)
					add(v.t("+ Music"), timeline.TrackMusic, false)
				}
			})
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
	box := gui.Box().Label(v.t("Preview")).
		Value(func() string {
			v.projectRev.Get()
			if c.Project().Duration() == 0 {
				return v.t(stageHint)
			}
			return ""
		}).
		Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill), s.Background(colMatte)))
	box.Draw(func(p *gui.Painter, r gui.Rect) {
		proj := c.Project()
		fit := fitRect(inset(r, 14), float32(proj.Width), float32(proj.Height))
		if fit != placed {
			placed = fit
			c.PlacePreview(fit.X, fit.Y, fit.W, fit.H)
		}
		p.Fill(fit, colFilm, 0)
		p.Border(fit, colOnMat.Alpha(0.28), 1, 0)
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

// monitor is the column of the middle: the title of the monitor with the
// size and the rate of the film, the stage the preview stands on, and under
// it a line that names what is shown and has the switch for the guides.
func (v *view) monitor() {
	c := v.c
	gui.Row().Style(s.Of(bar, s.Width(s.Fill), s.Height(headH))).Children(func() {
		gui.Text(caps(v.t("Preview"))).Style(s.Of(heading, s.NoShrink(true)))
		gui.Spacer()
		gui.Text(func() string {
			v.projectRev.Get()
			p := c.Project()
			rate := fmt.Sprintf("%.4g", float64(p.FPSNum)/float64(max(p.FPSDen, 1)))
			return fmt.Sprintf("%s · %d×%d · %s fps", v.t("Timeline"), p.Width, p.Height, rate)
		}).Style(s.Of(small, mono, s.SingleLine(true)))
	})
	v.stage()
	gui.Row().Style(s.Of(bar, s.Width(s.Fill), s.Height(footH))).Children(func() {
		gui.Text(func() string {
			v.projectRev.Get()
			v.playheadSig.Get()
			if p := c.Project(); p.Duration() > 0 {
				return v.showing(p)
			}
			return ""
		}).Style(s.Of(small, mono, s.SingleLine(true), s.Width(0), s.Grow(1)))
		on := gui.NewSignal(c.Guides())
		gui.Watch(func() bool { v.toolSig.Get(); return c.Guides() }, func(now, _ bool) { on.Set(now) })
		v.name("guides", gui.Checkbox(on, v.t("Guides")).Tooltip(v.t("Show the title and action safe areas, and the centre of the frame")).
			Style(s.Of(s.FontSize(12), s.NoShrink(true))).
			OnChange(func() { c.SetGuides(on.Peek()) }))
	})
}

// paintStageHint writes in the middle of an empty frame how to start.
func (v *view) paintStageHint(p *gui.Painter, fit gui.Rect) {
	width := fit.W - 32
	if width < 80 {
		return
	}
	title := gui.ShapeText(v.t(stageHint), s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.MaxLines(3)), width)
	more := gui.ShapeText(v.t(stageMore), s.Of(s.FontSize(12), s.MaxLines(2)), width)
	y := fit.Y + (fit.H-title.Height-8-more.Height)/2
	p.Text(title, fit.X+(fit.W-title.Width)/2, y, s.Hex("#ffffff").Alpha(0.92))
	p.Text(more, fit.X+(fit.W-more.Width)/2, y+title.Height+8, colOnMat)
}

// showing names what the preview would show at the playhead.
func (v *view) showing(p timeline.Project) string {
	f := p.Compose(min(v.c.Playhead(), max(0, p.Duration()-1)))
	if len(f.Videos) == 0 {
		return v.t("Black (the preview and the export need the browser build)")
	}
	top := f.Videos[len(f.Videos)-1]
	if a, ok := p.Asset(top.AssetID); ok {
		return a.Name
	}
	return top.AssetID
}

// The clock's type, and the room it is given: two times of up to a
// hundred minutes with what stands between them.
const (
	clockSize = 13
	clockW    = 148
)

// clock shows the playhead and the length of the film as mm:ss.d, in the
// type of what is measured, each digit in a slot as wide as the widest, so
// that the time does not shake as it runs whatever font the system has.
func (v *view) clock() {
	c := v.c
	read := func() string {
		return editor.FormatClock(c.Playhead()) + " / " + editor.FormatClock(c.Project().Duration())
	}
	box := gui.Box().Label(v.t("Time")).
		Value(func() string { v.playheadSig.Get(); v.projectRev.Get(); return read() }).
		Style(s.Of(s.Width(clockW), s.Height(20), s.NoShrink(true)))
	box.Draw(func(p *gui.Painter, r gui.Rect) {
		var slot float32
		for d := '0'; d <= '9'; d++ {
			slot = max(slot, v.figure(string(d), clockSize, s.Semibold).Width)
		}
		x, now := r.X, true
		for _, ch := range read() {
			if ch == '/' {
				now = false
			}
			l, col := v.figure(string(ch), clockSize, s.Semibold), s.Palette.Text
			if !now {
				l, col = v.figure(string(ch), clockSize, s.Regular), s.Palette.TextMuted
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

// timelinePanel is the timeline under its bar of tools and transport and
// the overview of the whole film, in one frame.
func (v *view) timelinePanel(size gui.Reader[gui.Size]) {
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Background(colSeam), s.Gap(gap), s.NoShrink(true))).Children(func() {
		v.bar(size)
		gui.DynamicOn(func() string { return v.renameTrack.Get() }, v.trackRenameBar)
		v.overviewStrip()
		v.timelineView()
	})
}

// startTrackRename opens the inline track rename bar for trackID.
func (v *view) startTrackRename(trackID string) {
	v.renameTrack.Set(trackID)
}

// trackRenameBar shows a compact inline bar for renaming a track, or nothing
// when no rename is active.
func (v *view) trackRenameBar(trackID string) {
	v.unname("track-rename-")
	if trackID == "" {
		return
	}
	p := v.c.Project()
	if _, ok := p.Track(trackID); !ok {
		return
	}
	cur := v.c.TrackLabel(p, trackID)
	draft := gui.NewSignal(cur)
	commit := func() {
		v.c.RenameTrack(trackID, draft.Peek())
		v.renameTrack.Set("")
		v.keys()
	}
	cancel := func() {
		v.renameTrack.Set("")
		v.keys()
	}
	gui.Box().Style(hairline)
	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.Padding(6, 10), s.Gap(6), s.Background(s.Palette.Background))).Children(func() {
		gui.Text(v.t("Rename track")).Style(s.Of(muted, s.NoShrink(true), s.SingleLine(true)))
		inp := gui.TextInput(draft).Placeholder(cur).MaxLength(64).
			OnSubmit(commit).
			Label(v.t("Track name")).
			Style(s.Of(s.Width(220), s.FontSize(12)))
		v.name("track-rename-input", inp)
		v.name("track-rename-save", gui.Button(v.t("Save")).Style(s.Of(tiny, s.NoShrink(true))).OnClick(commit))
		v.name("track-rename-cancel", gui.Button(v.t("Cancel")).Style(s.Of(tiny, s.NoShrink(true))).OnClick(cancel))
		gui.Spacer()
	})
}

// name keeps an element whose place the editor is told under a name.
func (v *view) name(name string, el gui.Element) gui.Element {
	v.named[name] = el
	return el
}

// unname forgets the elements named with a prefix: the cards of a media
// list that is made anew.
func (v *view) unname(prefix string) {
	for name := range v.named {
		if strings.HasPrefix(name, prefix) {
			delete(v.named, name)
			v.c.Unplace(name)
		}
	}
}

func (v *view) timelineView() {
	c := v.c
	lanes := func() int { v.projectRev.Get(); return len(c.Project().Tracks) }
	gui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Background(s.Palette.Surface), s.Dynamic(func() s.Attr {
		return s.Height(editor.Height(min(lanes(), maxLanes)))
	}))).Children(func() {
		box := gui.Box().Label(v.t("Timeline")).Style(s.Of(s.Width(s.Fill), s.Background(s.Palette.Surface),
			s.Dynamic(func() s.Attr { return s.Height(editor.Height(lanes())) }),
			s.Dynamic(func() s.Attr { return s.Cursor(v.over.Get()) })))
		v.timeline = box
		box.Draw(v.paintTimeline).
			OnPointer(func(ev gui.PointerEvent) {
				switch ev.Kind {
				case gui.PointerPress:
					if ev.Button == 0 {
						c.Press(ev.X, ev.Y)
						// a press on a clip brings up what is about it, the tab chosen before or not
						if id := c.Selected(); id != "" {
							v.bringUp(id)
						}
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
					v.leave()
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
		// A right click opens the menu of what it is on. The editor is asked
		// what that is as the button goes down, where the pointer is.
		box.OnMenuPress(func(at gui.Point) {
			if x, y, ok := box.WindowToLocal(at.X, at.Y); ok {
				v.menu = c.Menu(x, y)
			}
		}).PopoverMenu(v.buildMenu)
		// A card of the media list dropped on a lane puts its file there.
		local := func(at gui.Point) (x, y float32) {
			x, y, _ = box.WindowToLocal(at.X, at.Y)
			return x, y
		}
		box.OnDrop(func(d dragged, at gui.Point) {
			v.ghost = ghost{}
			x, y := local(at)
			c.DropAsset(d.asset, x, y)
			box.Repaint()
		})
		box.OnDragMove(func(d dragged, at gui.Point) {
			x, y := local(at)
			v.ghost = ghost{on: true, asset: d.asset, x: x, y: y}
			box.Repaint()
		})
		box.OnDragOver(func(_ dragged, over bool) {
			if !over {
				v.ghost = ghost{}
				box.Repaint()
			}
		})
		gui.Effect(func() {
			v.projectRev.Get()
			v.playheadSig.Get()
			v.selectionSig.Get()
			v.viewSig.Get()
			v.toolSig.Get()
			v.listSig.Get()  // a waveform came
			v.mediaSig.Get() // the cards of the media list were made anew: their places are told
			v.binTab.Get()   // so are those of the tab the bin or the side has come to show
			v.sideTab.Get()
			box.Repaint()
		})
	})
}

// buildMenu makes the menu a right click opened, of what the editor said
// that click offers. Opened from the keyboard, with no click to go by, it
// is the menu of the selected clip.
func (v *view) buildMenu(m *gui.Menu) {
	items := v.menu
	v.menu = nil
	if items == nil {
		items = v.c.MenuOf(v.c.Selected())
	}
	m.MaxWidth(300)
	for _, it := range items {
		if it.Separator() {
			m.Separator()
			continue
		}
		onClick := it.Run
		if it.ID == editor.MenuRenameTrack && it.TrackID != "" {
			tid := it.TrackID
			onClick = func() { v.startTrackRename(tid) }
		}
		mi := m.Item(it.Label).ID(it.ID).Disabled(it.Disabled).OnClick(onClick)
		if it.Danger {
			mi.Danger()
		}
		// The key that does the same is named as the rail of tools names
		// it, in the language spoken.
		switch it.Key {
		case "S":
			mi.Trailing("S")
		case "Del":
			mi.Trailing(v.t("Del"))
		}
	}
}

// hover notes what of the timeline the pointer is on: the shape it takes
// says what a press there would do, and the clip under it shows the
// handles of its fades or, with the blade in hand, where it would be cut.
func (v *view) hover(x, y float32) {
	c := v.c
	h := c.Geometry().Hit(c.Project(), x, y)
	now, shape := hover{clip: h.Clip}, cursorOver(h.Kind)
	if c.Tool() == editor.ToolBlade && h.Clip != "" {
		_, now.cut, now.ok = c.Cut(x, y)
		if shape = s.CursorNotAllowed; now.ok {
			shape = s.CursorCrosshair
		}
	}
	v.over.Set(shape)
	if now != v.hot {
		v.hot = now
		v.timeline.Repaint()
	}
}

// leave notes that the pointer left the timeline.
func (v *view) leave() {
	v.over.Set(s.CursorDefault)
	if v.hot != (hover{}) {
		v.hot = hover{}
		v.timeline.Repaint()
	}
}

// cursorOver is the shape of the pointer over a part of the timeline, with
// the selection tool in hand: it says what a press there would take hold of.
func cursorOver(k editor.HitKind) s.CursorShape {
	switch k {
	case editor.HitHead, editor.HitTail, editor.HitFadeIn, editor.HitFadeOut:
		return s.CursorResizeEW
	case editor.HitClip:
		return s.CursorGrab
	case editor.HitRuler, editor.HitMute, editor.HitSolo:
		return s.CursorPointer
	}
	return s.CursorDefault
}
