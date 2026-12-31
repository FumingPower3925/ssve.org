// Package ui draws the editor in a MyGo window: the media list, the place
// of the preview, the text and mixer panels and the timeline. It holds no
// editing state of its own. What it shows it reads from an
// editor.Controller, and what the user does it passes on to it.
package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/editor"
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

// The clip colours, by track kind. White text on each has a contrast of
// at least 4.5:1 (WCAG AA): 5.17, 5.02, 5.70 and 5.02.
var (
	colVideo = s.Hex("#2563eb")
	colAudio = s.Hex("#15803d")
	colMusic = s.Hex("#7c3aed")
	colText  = s.Hex("#b45309")
	colHead  = s.Hex("#ef4444")
	colWhite = s.Hex("#ffffff")

	panel     = s.Of(s.Background(s.Palette.Surface), s.Radius(8), s.Padding(10), s.Gap(8))
	heading   = s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	muted     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	rowStyle  = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	smallText = s.Of(s.FontSize(11))
	warning   = s.Of(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.Warning))
)

func trackColor(k timeline.TrackKind) s.Color {
	switch k {
	case timeline.TrackAudio:
		return colAudio
	case timeline.TrackMusic:
		return colMusic
	case timeline.TrackText:
		return colText
	}
	return colVideo
}

// trackTitle is what a lane and a mixer row call a track: its name, or the
// name of its kind when it has none.
func trackTitle(t timeline.Track) string {
	if t.Name != "" {
		return t.Name
	}
	switch t.Kind {
	case timeline.TrackVideo:
		return "Video"
	case timeline.TrackAudio:
		return "Audio"
	case timeline.TrackMusic:
		return "Music"
	case timeline.TrackText:
		return "Text"
	}
	return string(t.Kind)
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

	// labels are the shaped texts the timeline paints, kept so that a
	// frame shapes nothing it has drawn before.
	labels map[string]*gui.TextLayout
}

// View returns the function that makes the editor's interface, for the
// Content of a MyGo window.
func View(c *editor.Controller, o Options) func() {
	return func() {
		v := &view{c: c, o: o, labels: map[string]*gui.TextLayout{}}
		v.projectRev, v.playheadSig, v.selectionSig = gui.NewSignal(0), gui.NewSignal(0), gui.NewSignal(0)
		v.statusSig, v.viewSig, v.transportSig, v.mediaSig = gui.NewSignal(0), gui.NewSignal(0), gui.NewSignal(0), gui.NewSignal(0)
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

// step is how far an arrow key moves the playhead.
const step = 100 * timeline.Millisecond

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
	gui.Shortcut(0, gui.KeyLeft, func() { c.Step(-step) })
	gui.Shortcut(0, gui.KeyRight, func() { c.Step(step) })

	gui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(8), s.Gap(8))).Children(func() {
		gui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Gap(8))).Children(func() {
			v.mediaPanel()
			gui.Column().Style(s.Of(s.Grow(1), s.Height(s.Fill), s.Gap(8))).Children(func() {
				v.previewArea()
				v.transport()
			})
			gui.Column().Style(s.Of(s.Width(250), s.Height(s.Fill), s.Gap(8))).Children(func() {
				v.textPanel()
				v.mixerPanel()
			})
		})
		v.timelineView()
		if v.o.Chrome {
			gui.Text(func() string { v.statusSig.Get(); return c.Status() }).Style(muted)
		}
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
		fmt.Fprintf(&b, "%s\x00%s\x00%s\x00%t\x01", a.ID, a.Kind, a.Name, v.c.Bound(a.ID))
	}
	return b.String()
}

func (v *view) mediaPanel() {
	c := v.c
	gui.Column().Style(s.Of(panel, s.Width(250), s.Height(s.Fill))).Children(func() {
		gui.Text("Media").Style(heading)
		gui.Row().Style(rowStyle).Children(func() {
			gui.PrimaryButton("Open media…").OnClick(c.OpenMedia)
		})
		gui.Text("Drop or paste video, audio or image files anywhere in the window.").Style(muted)
		gui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill))).Children(func() {
			gui.DynamicOn(v.mediaKey, func(string) {
				gui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
					assets := c.Project().Assets
					for _, a := range assets[:min(len(assets), maxListed)] {
						v.mediaRow(a)
					}
					if more := len(assets) - maxListed; more > 0 {
						gui.Text(fmt.Sprintf("… and %d more", more)).Style(muted)
					}
				})
			})
		})
		gui.Text("A file is added at the playhead, or at the end of its track when there is no room there.").Style(muted)
	})
}

// mediaRow is one file of the list: its name, whether its file is missing,
// and a button for each track it can go on.
func (v *view) mediaRow(a timeline.Asset) {
	c := v.c
	add := func(label string, kind timeline.TrackKind) {
		gui.Button(label).Style(smallText).
			Label(fmt.Sprintf("Add %s to the %s track", a.Name, kind)).
			OnClick(func() { c.AddToTimeline(a.ID, kind) })
	}
	gui.Column().Style(s.Of(s.Gap(2), s.Width(s.Fill))).Children(func() {
		gui.Row().Style(s.Of(rowStyle, s.Gap(4))).Children(func() {
			gui.Text(fmt.Sprintf("[%s] %s", a.Kind, a.Name)).Style(s.Of(smallText, s.Grow(1), s.SingleLine(true)))
			if !c.Bound(a.ID) {
				gui.Text("[missing]").Style(warning)
			}
		})
		gui.Row().Style(s.Of(rowStyle, s.Gap(4))).Children(func() {
			if a.Kind == timeline.AssetAudio {
				add("+ Audio", timeline.TrackAudio)
				add("+ Music", timeline.TrackMusic)
			} else {
				add("+ Video", timeline.TrackVideo)
			}
		})
	})
}

// ---- preview and transport ----

// fitRect letterboxes a w:h frame inside r.
func fitRect(r gui.Rect, w, h float32) gui.Rect {
	if w <= 0 || h <= 0 || r.W <= 0 || r.H <= 0 {
		return r
	}
	k := min(r.W/w, r.H/h)
	fw, fh := w*k, h*k
	return gui.Rect{X: r.X + (r.W-fw)/2, Y: r.Y + (r.H-fh)/2, W: fw, H: fh}
}

// previewArea keeps the place of the preview, which the host draws: the
// page puts its canvas there. In a window with no page around it, it says
// what would show.
func (v *view) previewArea() {
	c := v.c
	var placed gui.Rect
	box := gui.Box().Label("Preview").Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Background(s.Hex("#000000")), s.Radius(8)))
	box.Draw(func(p *gui.Painter, r gui.Rect) {
		proj := c.Project()
		fit := fitRect(r, float32(proj.Width), float32(proj.Height))
		if fit != placed {
			placed = fit
			c.PlacePreview(fit.X, fit.Y, fit.W, fit.H)
		}
		p.Border(fit, s.Palette.BorderStrong, 1, 0)
		if v.o.Chrome {
			p.Text(v.label(v.showing(proj), 12), fit.X+10, fit.Y+8, s.Hex("#9aa4b2"))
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

func (v *view) transport() {
	c := v.c
	gui.Row().Style(s.Of(rowStyle, panel, s.Width(s.Fill))).Children(func() {
		if v.o.Chrome {
			gui.PrimaryButton(func() string {
				v.transportSig.Get()
				if c.Playing() {
					return "Pause"
				}
				return "Play"
			}).OnClick(c.TogglePlay)
			for _, b := range []struct{ label, cmd string }{
				{"Split", editor.CmdSplit}, {"Delete", editor.CmdDelete}, {"Undo", editor.CmdUndo}, {"Redo", editor.CmdRedo},
				{"Add text", editor.CmdAddText}, {"Save", editor.CmdSave}, {"Load", editor.CmdLoad}, {"Export", editor.CmdExport},
			} {
				gui.Button(b.label).OnClick(func() { _ = c.Command(b.cmd) })
			}
		}
		gui.Spacer()
		gui.Button("−").Label("Zoom out").OnClick(func() { c.Zoom(0.8) })
		gui.Button("+").Label("Zoom in").OnClick(func() { c.Zoom(1.25) })
		gui.Text(func() string {
			v.playheadSig.Get()
			v.projectRev.Get()
			return editor.FormatTime(c.Playhead()) + " / " + editor.FormatTime(c.Project().Duration())
		}).Style(s.Of(heading, s.Width(120)))
	})
}

// ---- text ----

// seconds and micros convert between a slider's seconds and the model's time.
func seconds(t timeline.Us) float64 { return float64(t) / float64(timeline.Second) }

func micros(sec float64) timeline.Us {
	return timeline.Us(math.Round(sec * float64(timeline.Second)))
}

func (v *view) textPanel() {
	c := v.c
	text := gui.NewSignal(editor.DefaultText)
	fadeIn := gui.NewSignal(seconds(editor.DefaultFade))
	fadeOut := gui.NewSignal(seconds(editor.DefaultFade))
	// The form shows the selected text clip, and follows it when undo, redo
	// or another project change what it says.
	gui.Watch(func() string {
		v.selectionSig.Get()
		v.projectRev.Get()
		cl, ok := c.SelectedText()
		if !ok {
			return ""
		}
		return fmt.Sprintf("%s\x00%d\x00%d\x00%s", cl.ID, cl.Overlay.FadeIn, cl.Overlay.FadeOut, cl.Overlay.Text)
	}, func(key, _ string) {
		if cl, ok := c.SelectedText(); ok && key != "" {
			text.Set(cl.Overlay.Text)
			fadeIn.Set(seconds(cl.Overlay.FadeIn))
			fadeOut.Set(seconds(cl.Overlay.FadeOut))
		}
	})
	gui.Column().Style(panel).Children(func() {
		gui.Text("Text overlay").Style(heading)
		gui.TextInput(text).Label("Overlay text")
		gui.Text(func() string { return fmt.Sprintf("Fade in: %.1fs", fadeIn.Get()) }).Style(muted)
		gui.Slider(fadeIn, 0, 2).Label("Fade in")
		gui.Text(func() string { return fmt.Sprintf("Fade out: %.1fs", fadeOut.Get()) }).Style(muted)
		gui.Slider(fadeOut, 0, 2).Label("Fade out")
		gui.Row().Style(rowStyle).Children(func() {
			gui.PrimaryButton("Add at playhead").OnClick(func() {
				c.AddText(text.Peek(), micros(fadeIn.Peek()), micros(fadeOut.Peek()))
			})
			gui.Button("Update").Label("Update the selected text").OnClick(func() {
				c.UpdateSelectedText(text.Peek(), micros(fadeIn.Peek()), micros(fadeOut.Peek()))
			})
		})
	})
}

// ---- mixer ----

// mixerKey changes when the tracks the mixer has a row for change.
func (v *view) mixerKey() string {
	v.projectRev.Get()
	var b strings.Builder
	for _, t := range v.c.Project().Tracks {
		if t.Kind != timeline.TrackText {
			fmt.Fprintf(&b, "%s\x00%s\x00%s\x01", t.ID, t.Kind, t.Name)
		}
	}
	return b.String()
}

func (v *view) mixerPanel() {
	gui.Column().Style(s.Of(panel, s.Grow(1))).Children(func() {
		gui.Text("Audio mixer").Style(heading)
		gui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill))).Children(func() {
			gui.DynamicOn(v.mixerKey, func(string) {
				gui.Column().Style(s.Of(s.Gap(8), s.Width(s.Fill))).Children(func() {
					for _, t := range v.c.Project().Tracks {
						if t.Kind != timeline.TrackText {
							v.mixerRow(t)
						}
					}
				})
			})
		})
	})
}

// mixerRow is the volume and the mute of one track. The slider and the
// switch change the project as the user moves them, and follow the project
// when undo, redo or another project change it underneath.
func (v *view) mixerRow(t timeline.Track) {
	c, id := v.c, t.ID
	now := func() timeline.Track {
		tr, _ := c.Project().Track(id)
		return tr
	}
	vol := gui.NewSignal(t.Volume)
	mute := gui.NewSignal(t.Muted)
	gui.Watch(func() float64 { v.projectRev.Get(); return now().Volume }, func(x, _ float64) { vol.Set(x) })
	gui.Watch(func() bool { v.projectRev.Get(); return now().Muted }, func(m, _ bool) { mute.Set(m) })
	name := trackTitle(t)
	if t.Kind == timeline.TrackVideo {
		name = "Clip audio"
	}
	gui.Row().Style(rowStyle).Children(func() {
		gui.Text(name).Style(s.Of(smallText, s.Width(64)))
		gui.Slider(vol, 0, 2).Label(name + " volume").Style(s.Grow(1)).
			OnChange(func() {
				c.SetVolume(id, vol.Peek())
				vol.Set(now().Volume) // what the project took, if it took it
			}).
			// One drag of the slider is one step of history.
			OnPress(func(down bool) {
				if !down {
					c.EndVolume()
				}
			}).
			OnFocus(func(in bool) {
				if !in {
					c.EndVolume()
				}
			})
		gui.Switch(mute, "Mute").Label("Mute " + name).Style(smallText).OnChange(func() {
			c.SetMute(id, mute.Peek())
			mute.Set(now().Muted)
		})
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
		box := gui.Box().Label("Timeline").Style(s.Of(s.Width(s.Fill), s.Background(s.Palette.Surface), s.Radius(8), s.Dynamic(func() s.Attr {
			return s.Height(editor.Height(lanes()))
		})))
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
				default: // the press was taken away: nothing it did counts
					c.CancelPointer()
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
