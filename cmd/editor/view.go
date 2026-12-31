package main

import (
	"fmt"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	colVideo = s.Hex("#3b82f6")
	colAudio = s.Hex("#22a06b")
	colMusic = s.Hex("#8b5cf6")
	colText  = s.Hex("#d99a1e")
	colHead  = s.Hex("#ef4444")
	colWhite = s.Hex("#ffffff")

	panel     = s.Of(s.Background(s.Palette.Surface), s.Radius(8), s.Padding(10), s.Gap(8))
	heading   = s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	muted     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	rowStyle  = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	smallText = s.Of(s.FontSize(11))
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

func trackTitle(k timeline.TrackKind) string {
	return map[timeline.TrackKind]string{timeline.TrackVideo: "Video", timeline.TrackAudio: "Audio",
		timeline.TrackMusic: "Music", timeline.TrackText: "Text"}[k]
}

// labels caches shaped text so the timeline paints without reshaping.
var labels = map[string]*ui.TextLayout{}

func label(str string, size float32) *ui.TextLayout {
	key := fmt.Sprintf("%v|%s", size, str)
	if l, ok := labels[key]; ok {
		return l
	}
	if len(labels) > 512 {
		clear(labels)
	}
	l := ui.ShapeText(str, s.Of(s.FontSize(size), s.SingleLine(true)), 0)
	labels[key] = l
	return l
}

// view builds the whole editor window.
func (c *controller) view() {
	rev := ui.NewSignal(0)
	c.changed = func() { rev.Set(rev.Peek() + 1) }

	ui.Shortcut(0, ui.KeySpace, c.TogglePlay)
	ui.Shortcut(0, ui.KeyS, c.SplitAtPlayhead)
	ui.Shortcut(0, ui.KeyDelete, c.DeleteSelected)
	ui.Shortcut(0, ui.KeyBackspace, c.DeleteSelected)
	ui.Shortcut(ui.Cmd, ui.KeyZ, c.Undo)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, c.Redo)
	ui.Shortcut(0, ui.KeyLeft, func() { c.Seek(c.playhead - 100) })
	ui.Shortcut(0, ui.KeyRight, func() { c.Seek(c.playhead + 100) })

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(8), s.Gap(8))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Gap(8))).Children(func() {
			c.assetPanel(rev)
			ui.Column().Style(s.Of(s.Grow(1), s.Height(s.Fill), s.Gap(8))).Children(func() {
				c.previewArea(rev)
				c.transport(rev)
			})
			ui.Column().Style(s.Of(s.Width(250), s.Height(s.Fill), s.Gap(8))).Children(func() {
				c.textPanel(rev)
				c.mixerPanel(rev)
			})
		})
		c.timelineView(rev)
		ui.Text(func() string { rev.Get(); return c.status }).Style(muted)
	})
}

func (c *controller) assetPanel(rev *ui.Signal[int]) {
	ui.Column().Style(s.Of(panel, s.Width(220), s.Height(s.Fill))).Children(func() {
		ui.Text("Media").Style(heading)
		ui.Row().Style(rowStyle).Children(func() {
			ui.PrimaryButton("Open clips…").OnClick(c.h.OpenFiles)
		})
		ui.Text("Drop video, audio or image files anywhere in the window.").Style(muted)
		ui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill))).Children(func() {
			ui.Dynamic(func() {
				rev.Get()
				ui.Column().Style(s.Of(s.Gap(4), s.Width(s.Fill))).Children(func() {
					for _, a := range c.ed.Project().Assets {
						track := timeline.TrackVideo
						if a.Kind == timeline.AssetAudio {
							track = timeline.TrackAudio
						}
						ui.Button(fmt.Sprintf("[%s] %s", a.Kind, a.Name)).
							OnClick(func() { c.AddToTimeline(a.ID, track) }).Style(s.Width(s.Fill))
					}
				})
			})
		})
		ui.Text("Click a file to add it at the playhead.").Style(muted)
	})
}

func (c *controller) previewArea(rev *ui.Signal[int]) {
	var lastRect ui.Rect
	box := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Background(s.Hex("#000000")), s.Radius(8)))
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		proj := c.project()
		fit := fitRect(r, float32(proj.Width), float32(proj.Height))
		if fit != lastRect {
			lastRect = fit
			c.h.PreviewRect(fit.X, fit.Y, fit.W, fit.H)
		}
		p.Border(fit, s.Palette.BorderStrong, 1, 0)
		// A native build has no page video: describe what would show.
		f := proj.Compose(c.playhead)
		msg := "Black"
		if f.Video != nil {
			if a, ok := proj.Asset(f.Video.AssetID); ok {
				msg = a.Name
			}
		}
		l := label(msg+"  "+fmtTime(c.playhead), 12)
		p.Text(l, fit.X+10, fit.Y+8, s.Hex("#9aa4b2"))
	})
	ui.Effect(func() { rev.Get(); box.Repaint() })
}

// fitRect letterboxes a w:h frame inside r.
func fitRect(r ui.Rect, w, h float32) ui.Rect {
	if w <= 0 || h <= 0 || r.W <= 0 || r.H <= 0 {
		return r
	}
	k := min(r.W/w, r.H/h)
	fw, fh := w*k, h*k
	return ui.Rect{X: r.X + (r.W-fw)/2, Y: r.Y + (r.H-fh)/2, W: fw, H: fh}
}

func (c *controller) transport(rev *ui.Signal[int]) {
	ui.Row().Style(s.Of(rowStyle, panel, s.Width(s.Fill))).Children(func() {
		ui.PrimaryButton(func() string {
			rev.Get()
			if c.playing {
				return "Pause"
			}
			return "Play"
		}).OnClick(c.TogglePlay)
		ui.Button("Split (S)").OnClick(c.SplitAtPlayhead)
		ui.Button("Delete").OnClick(c.DeleteSelected)
		ui.Button("Undo").OnClick(c.Undo)
		ui.Button("Redo").OnClick(c.Redo)
		ui.Spacer()
		ui.Button("−").OnClick(func() { c.Zoom(0.8) })
		ui.Button("+").OnClick(func() { c.Zoom(1.25) })
		ui.Text(func() string {
			rev.Get()
			return fmtTime(c.playhead) + " / " + fmtTime(c.project().Duration())
		}).Style(s.Of(heading, s.Width(110)))
	})
}

func (c *controller) textPanel(rev *ui.Signal[int]) {
	text := ui.NewSignal("Your title")
	fadeIn := ui.NewSignal(500.0)
	fadeOut := ui.NewSignal(500.0)
	// Selecting a text clip loads it into the form.
	ui.Watch(func() string {
		rev.Get()
		if k, cl, ok := c.ed.Project().FindClip(c.selected); ok && k == timeline.TrackText {
			return cl.ID
		}
		return ""
	}, func(id, _ string) {
		if _, cl, ok := c.ed.Project().FindClip(id); ok {
			text.Set(cl.Overlay.Text)
			fadeIn.Set(float64(cl.Overlay.FadeIn))
			fadeOut.Set(float64(cl.Overlay.FadeOut))
		}
	})
	ui.Column().Style(panel).Children(func() {
		ui.Text("Text overlay").Style(heading)
		ui.TextInput(text).Label("Overlay text")
		ui.Text(func() string { return fmt.Sprintf("Fade in: %.1fs", fadeIn.Get()/1000) }).Style(muted)
		ui.Slider(fadeIn, 0, 2000).Label("Fade in")
		ui.Text(func() string { return fmt.Sprintf("Fade out: %.1fs", fadeOut.Get()/1000) }).Style(muted)
		ui.Slider(fadeOut, 0, 2000).Label("Fade out")
		ui.Row().Style(rowStyle).Children(func() {
			ui.PrimaryButton("Add at playhead").OnClick(func() {
				c.AddText(text.Peek(), timeline.Ms(fadeIn.Peek()), timeline.Ms(fadeOut.Peek()))
			})
			ui.Button("Update").OnClick(func() {
				c.UpdateSelectedText(text.Peek(), timeline.Ms(fadeIn.Peek()), timeline.Ms(fadeOut.Peek()))
			})
		})
	})
}

func (c *controller) mixerPanel(rev *ui.Signal[int]) {
	ui.Column().Style(s.Of(panel, s.Grow(1))).Children(func() {
		ui.Text("Audio mixer").Style(heading)
		for _, k := range []timeline.TrackKind{timeline.TrackVideo, timeline.TrackAudio, timeline.TrackMusic} {
			vol := ui.NewSignal(1.0)
			// Watch also runs once as it is made: only act on real changes.
			ui.Watch(vol.Get, func(v, _ float64) {
				if tr, _ := c.ed.Project().Track(k); tr.Volume != v {
					c.SetVolume(k, v)
				}
			})
			mute := ui.NewSignal(false)
			ui.Watch(mute.Get, func(m, _ bool) {
				if tr, _ := c.ed.Project().Track(k); tr.Muted != m {
					c.SetMute(k, m)
				}
			})
			// Undo, redo and loading change the project underneath: follow it.
			ui.Effect(func() {
				rev.Get()
				tr, _ := c.ed.Project().Track(k)
				vol.Set(tr.Volume)
				mute.Set(tr.Muted)
			})
			name := trackTitle(k)
			if k == timeline.TrackVideo {
				name = "Clip audio"
			}
			ui.Row().Style(rowStyle).Children(func() {
				ui.Text(name).Style(s.Of(smallText, s.Width(64)))
				ui.Slider(vol, 0, 2).Label(name + " volume").Style(s.Grow(1))
				ui.Switch(mute, "Mute").Style(smallText)
			})
		}
	})
}

func (c *controller) timelineView(rev *ui.Signal[int]) {
	box := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(timelineHeight()), s.Background(s.Palette.Surface), s.Radius(8)))
	box.Draw(func(p *ui.Painter, r ui.Rect) { c.paintTimeline(p, r) }).
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					c.PointerDown(ev.X, ev.Y)
				}
			case ui.PointerMove:
				c.PointerMove(ev.X, ev.Y)
			default:
				c.PointerUp()
			}
		}).
		OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.Mods&ui.Cmd != 0 {
				c.Zoom(1 - ev.DY/200)
			} else {
				c.geo.Scroll = max(0, c.geo.Scroll+timeline.Ms((ev.DX+ev.DY)*1000/c.geo.PxPerSec))
				c.refresh()
			}
			return true
		})
	ui.Effect(func() { rev.Get(); box.Repaint() })
}

func (c *controller) paintTimeline(p *ui.Painter, r ui.Rect) {
	proj := c.project()
	g := c.geo
	p.Clip(r, 8, func() {
		// Lane backgrounds and headers.
		for i, k := range laneOrder {
			y := r.Y + laneY(i)
			p.Fill(ui.Rect{X: r.X + headerW, Y: y, W: r.W - headerW, H: laneH}, s.Palette.Background, 4)
			tr, _ := proj.Track(k)
			title := trackTitle(k)
			if tr.Muted {
				title += " (muted)"
			}
			p.Text(label(title, 11), r.X+8, y+laneH/2-7, s.Palette.TextMuted)
		}
		// Ruler.
		step := rulerStep(g.PxPerSec)
		first := g.Scroll / step * step
		for t := first; g.x(t) < r.W; t += step {
			x := r.X + g.x(t)
			if x < r.X+headerW {
				continue
			}
			p.Line(x, r.Y+rulerH-8, x, r.Y+rulerH, 1, s.Palette.TextMuted)
			p.Text(label(fmtTime(t), 10), x+3, r.Y+4, s.Palette.TextMuted)
		}
		// Clips.
		lanes := ui.Rect{X: r.X + headerW, Y: r.Y + rulerH, W: r.W - headerW, H: r.H - rulerH}
		p.Clip(lanes, 0, func() {
			for i, k := range laneOrder {
				tr, _ := proj.Track(k) // lanes are fixed; the file's track order does not matter
				y := r.Y + laneY(i)
				for _, cl := range tr.Clips {
					cr := ui.Rect{X: r.X + g.x(cl.Start), Y: y + 2, W: float32(cl.Duration) * g.PxPerSec / 1000, H: laneH - 4}
					p.Fill(cr, trackColor(tr.Kind), 4)
					name := clipName(proj, cl)
					p.Clip(cr, 4, func() { p.Text(label(name, 11), cr.X+6, cr.Y+cr.H/2-7, colWhite) })
					if cl.ID == c.selected {
						p.Border(cr, colWhite, 2, 4)
						p.Fill(ui.Rect{X: cr.X, Y: cr.Y, W: 4, H: cr.H}, colWhite, 2)
						p.Fill(ui.Rect{X: cr.X + cr.W - 4, Y: cr.Y, W: 4, H: cr.H}, colWhite, 2)
					}
				}
			}
		})
		// Playhead.
		if x := r.X + g.x(c.playhead); x >= r.X+headerW {
			p.Line(x, r.Y, x, r.Y+r.H, 2, colHead)
		}
	})
}

func clipName(p timeline.Project, c timeline.Clip) string {
	if c.Overlay != nil {
		return c.Overlay.Text
	}
	if a, ok := p.Asset(c.AssetID); ok {
		return a.Name
	}
	return c.ID
}
