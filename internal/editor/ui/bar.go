package ui

import (
	"math"
	"strconv"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// barWordsFrom is the window width from which the keys of the bar say their
// words; in a narrower one they are marks alone, which the tooltips name.
const barWordsFrom = 1280

// The level bars beside the clock: how many there are, and the room each has.
const (
	levelBars  = 10
	levelBarW  = 3
	levelBarGp = 2
	levelW     = levelBars*(levelBarW+levelBarGp) - levelBarGp
	levelH     = 10
)

// keycap is the key that does what a key of the bar does, written small
// after its name.
func keycap(key string) {
	gui.Text(key).Style(s.Of(mono, s.FontSize(9.5), s.Opacity(0.62), s.SingleLine(true)))
}

// bar is the one bar of tools and transport above the timeline, flush with
// it, 36 high: at its left the tool in hand and whether edges snap, in the
// middle the transport with the clock and the level of the sound, and at
// its right what is kept of the film and how the timeline is seen.
func (v *view) bar(size gui.Reader[gui.Size]) {
	gui.DynamicOn(func() bool { return size.Get().Width >= barWordsFrom }, func(words bool) {
		gui.Row().Style(s.Of(bar, s.Width(s.Fill), s.Height(railH), s.Padding(0, 6), s.Gap(4))).Children(func() {
			gui.Row().Style(s.Of(rowStyle, s.Grow(1), s.Width(0), s.Gap(2), s.Justify(s.Start))).Children(func() { v.toolsLeft(words) })
			gui.Row().Style(s.Of(rowStyle, s.NoShrink(true), s.Gap(4))).Children(v.transportMiddle)
			gui.Row().Style(s.Of(rowStyle, s.Grow(1), s.Width(0), s.Gap(2), s.Justify(s.End))).Children(func() { v.toolsRight(words) })
		})
	})
}

// toolsLeft is the tool in hand, and whether edges snap. A tool in hand
// shows lit, as a key that is down, and snapping does while it is on.
func (v *view) toolsLeft(words bool) {
	c := v.c
	// lamp is a key that is down while it holds: a click runs do, and the
	// lamp then shows what the editor made of it.
	lamp := func(name string, mark *gui.SVG, label, key, tip string, is func() bool, do func()) {
		on := gui.NewSignal(is())
		gui.Watch(func() bool { v.toolSig.Get(); return is() }, func(now, _ bool) { on.Set(now) })
		v.name(name, gui.Toggle(on, "").Label(label).Tooltip(tip).
			Style(s.Of(compact, s.Padding(4, 8), s.Gap(6), s.NoShrink(true), pressedOn)).
			OnChange(func() {
				do()
				on.Set(is())
			}).
			Children(func() {
				gui.Icon(mark).Style(s.Of(s.Width(14), s.Height(14)))
				if words {
					gui.Text(label).Style(s.SingleLine(true))
					keycap(key)
				}
			}))
	}
	holds := func(t editor.Tool) func() bool { return func() bool { return c.Tool() == t } }
	lamp("select", iconSelect, v.t("Select"), "V", v.t("Selection tool: move clips, trim their ends, draw out their fades (V)"),
		holds(editor.ToolSelect), func() { c.SetTool(editor.ToolSelect) })
	lamp("blade", iconBlade, v.t("Blade"), "C", v.t("Blade: click a clip to cut it there (C)"),
		holds(editor.ToolBlade), func() { c.SetTool(editor.ToolBlade) })
	lamp("snap", iconSnap, v.t("Snap"), "N", v.t("Snap edges and cuts to the playhead and to other clips (N)"), c.Snap, c.ToggleSnap)
}

// transportMiddle is to the start, a frame back, play or pause, a frame on,
// the clock, and the bars that show the level of the sound.
func (v *view) transportMiddle() {
	c := v.c
	glyph := func(svg *gui.SVG, label, tip string, do func()) {
		gui.Button("").Label(label).Tooltip(tip).Style(s.Of(compact, s.Padding(5, 6), s.Width(28))).OnClick(do).
			Children(func() { gui.Icon(svg).Style(s.Of(s.Width(15), s.Height(15))) })
	}
	playing := func() bool { v.transportSig.Get(); return c.Playing() }
	name := func() string {
		if playing() {
			return v.t("Pause")
		}
		return v.t("Play")
	}
	glyph(iconStart, v.t("Go to start"), v.t("Go to the start (Home)"), c.Home)
	glyph(iconBack, v.t("Step back"), v.t("Back one frame (Left)"), func() { c.StepFrames(-1) })
	gui.Button("").Label(name).Tooltip(v.t("Play or pause (Space)")).Style(s.Of(compact, s.Padding(5, 10), s.Width(38), s.Background(colActive), s.FontWeight(s.Semibold))).
		OnClick(c.TogglePlay).
		Children(func() {
			gui.Icon(func() *gui.SVG {
				if playing() {
					return iconPause
				}
				return iconPlay
			}).Style(s.Of(s.Width(14), s.Height(14)))
		})
	glyph(iconForward, v.t("Step forward"), v.t("Forward one frame (Right)"), func() { c.StepFrames(1) })
	gui.Box().Style(s.Width(4))
	v.clock()
	v.levelBars()
}

// toolsRight is what is kept of the film (a snapshot of the frame, a
// recording of a voice-over, the one place a clip is deleted from), and how
// the timeline is seen: all of it, or nearer.
func (v *view) toolsRight(words bool) {
	c := v.c
	canDelete := v.can(c.CanDelete)
	v.name("delete", gui.Button("").Label(v.t("Delete")).Tooltip(v.t("Delete the selected clip (Delete)")).
		Style(s.Of(compact, s.Padding(4, 7), s.NoShrink(true))).
		Disabled(func() bool { return !canDelete() }).
		OnClick(c.DeleteSelected).
		Children(func() { gui.Icon(iconBin).Style(s.Of(s.Width(15), s.Height(15))) }))
	gui.Button("").Label(v.t("Snapshot")).Tooltip(v.t("Save this frame as a PNG image")).
		Style(s.Of(compact, s.Padding(4, 8), s.Gap(6), s.NoShrink(true))).OnClick(c.Snapshot).
		Children(func() {
			gui.Icon(iconSnapshot).Style(s.Of(s.Width(15), s.Height(15)))
			if words {
				gui.Text(v.t("Snapshot")).Style(s.SingleLine(true))
			}
		})
	v.recordButton(words)
	gui.Box().Style(s.Width(6))
	gui.Button("").Label(v.t("Fit the timeline")).Tooltip(v.t("Show the whole timeline (F)")).
		Style(s.Of(compact, s.Padding(4, 8), s.Gap(6), s.NoShrink(true))).OnClick(c.Fit).
		Children(func() {
			gui.Icon(iconFit).Style(s.Of(s.Width(15), s.Height(15)))
			if words {
				gui.Text(v.t("Fit")).Style(s.SingleLine(true))
			}
		})
	gui.Button("−").Label(v.t("Zoom out")).Tooltip(v.t("Zoom out (-)")).Style(s.Of(compact, s.Padding(4, 0), s.Width(24), s.NoShrink(true))).OnClick(func() { c.Zoom(0.8) })
	gui.Button("+").Label(v.t("Zoom in")).Tooltip(v.t("Zoom in (+)")).Style(s.Of(compact, s.Padding(4, 0), s.Width(24), s.NoShrink(true))).OnClick(func() { c.Zoom(1.25) })
}

// recordButton is the button that records a voice-over from the microphone
// and, while one is recorded, stops it: its mark is the red tally of a
// recording, and it says Stop with the time of the recording.
func (v *view) recordButton(word bool) {
	c := v.c
	on := func() bool { v.transportSig.Get(); v.statusSig.Get(); return c.Recording() }
	v.name("record-voice", gui.Button("").Label(v.t("Record voice")).
		Tooltip(v.t("Record a voice-over from the microphone, at the playhead")).
		Style(s.Of(compact, s.Padding(4, 8), s.Gap(6), s.NoShrink(true))).
		OnClick(c.RecordVoice).
		Children(func() {
			gui.Box().Style(s.Of(s.Width(9), s.Height(9), s.Radius(4.5), s.NoShrink(true), s.Dynamic(func() s.Attr {
				if on() {
					return s.Background(colHead)
				}
				return s.Background(colHead.Alpha(0.6))
			})))
			if !word {
				gui.Text(func() string {
					if on() {
						return editor.FormatRuler(c.VoiceElapsed(), timeline.Second)
					}
					return ""
				}).Style(s.Of(mono, s.FontSize(11), s.SingleLine(true)))
				return
			}
			gui.Text(func() string {
				if on() {
					return v.t("Stop") + " " + editor.FormatRuler(c.VoiceElapsed(), timeline.Second)
				}
				return v.t("Record")
			}).Style(s.SingleLine(true))
		}))
}

// levelBars shows how loud the film is where the playhead is: a row of
// small bars that light from the left as it gets louder, the last two in
// the vermilion of the playhead where it nears the top.
func (v *view) levelBars() {
	c := v.c
	box := gui.Box().Label(v.t("Level")).
		Value(func() string { v.playheadSig.Get(); v.projectRev.Get(); return levelWord(c.Level()) }).
		Style(s.Of(s.Width(levelW), s.Height(levelH), s.NoShrink(true), s.Margin(0, 0, 0, 6)))
	box.Draw(func(p *gui.Painter, r gui.Rect) {
		lit := int(levelScale(c.Level())*levelBars + 0.5)
		for i := range levelBars {
			bar := gui.Rect{X: r.X + float32(i)*(levelBarW+levelBarGp), Y: r.Y, W: levelBarW, H: r.H}
			switch {
			case i >= lit:
				p.Fill(bar, colFaint.Alpha(0.45), 0)
			case i >= levelBars-2:
				p.Fill(bar, colHead, 0)
			default:
				p.Fill(bar, s.Palette.TextMuted, 0)
			}
		}
	})
	gui.Effect(func() {
		v.playheadSig.Get()
		v.projectRev.Get()
		v.listSig.Get() // a waveform came
		box.Repaint()
	})
}

// levelScale spreads a level (a peak, from 0 to 1) over the bars as a
// meter does, by its loudness in decibels from -48 dB up to 0: a quiet
// sound still lights some.
func levelScale(level float32) float32 {
	if level <= 0 {
		return 0
	}
	db := 20 * math.Log10(float64(level))
	return float32(max(0, min(1, (db+48)/48)))
}

// levelWord is the level as a screen reader is told it: a whole percent.
func levelWord(level float32) string {
	return strconv.Itoa(int(level*100+0.5)) + "%"
}
