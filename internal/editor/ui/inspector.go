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

// seconds and micros convert between a slider's seconds and the model's time.
func seconds(t timeline.Us) float64 { return float64(t) / float64(timeline.Second) }

func micros(sec float64) timeline.Us {
	return timeline.Us(math.Round(sec * float64(timeline.Second)))
}

// What the sliders reach, and the steps they move in: a fade in seconds, a
// volume as a factor, where 1 is the sound as it was recorded.
const (
	maxFade    = 2
	fadeStep   = 0.1
	maxVolume  = 2
	volumeStep = 0.05
)

// ---- inspector ----

// subject says what the inspector is about: the film, when no clip is
// selected, or the selected clip, which is one of media or a text. It
// changes when the inspector must be made anew.
func (v *view) subject() string {
	v.selectionSig.Get()
	v.projectRev.Get()
	_, cl, ok := v.c.Project().FindClip(v.c.Selected())
	switch {
	case !ok:
		return ""
	case cl.Overlay != nil:
		return "text\x00" + cl.ID
	}
	return "clip\x00" + cl.ID
}

// selectedClip is the selected clip as the project has it now, with the
// track it is on. A binding that calls it follows the project.
func (v *view) selectedClip() (timeline.Track, timeline.Clip) {
	v.projectRev.Get()
	tr, cl, _ := v.c.Project().FindClip(v.c.Selected())
	return tr, cl
}

// inspector shows what is selected, and what can be done with it, in the
// room that place gives it.
func (v *view) inspector(place s.Attr) {
	gui.ScrollView().Style(s.Of(panel, s.Padding(0), s.Width(s.Fill), place)).Children(func() {
		gui.DynamicOn(v.subject, func(subject string) {
			gui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(8))).Children(func() {
				switch {
				case subject == "":
					v.inspectFilm()
				case strings.HasPrefix(subject, "text"):
					v.inspectText()
				default:
					v.inspectClip()
				}
			})
		})
	})
}

// field is a row of the inspector: a name, and the control it names. The
// rows are of one height at least, so that they follow each other evenly
// whatever control each holds.
func field(name string, control func()) {
	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.MinHeight(24))).Children(func() {
		gui.Text(name).Style(s.Of(muted, s.Width(64), s.NoShrink(true)))
		control()
	})
}

// fact is a row of the inspector that only says something.
func fact(name string, value func() string) {
	field(name, func() {
		gui.Text(value).Style(s.Of(s.FontSize(12), s.Width(0), s.Grow(1), s.SingleLine(true)))
	})
}

// segmented is a segmented control as wide as the room it is given, with
// little enough around the words of its segments that they fit whole in the
// inspector, beside the name of their row. The segment chosen is darker
// than the others in both looks, and its word heavier.
func segmented(chosen *gui.Signal[int], labels ...string) *gui.ChoiceElement {
	ch := gui.Segmented(chosen, labels...).FillEqually()
	ch.Style(s.FontSize(12))
	for i := range labels {
		ch.Choice(i).Style(s.Padding(4, 2), s.Checked(s.Background(s.Palette.SurfacePressed), s.FontWeight(s.Semibold)))
	}
	return ch
}

// The measures of a slider, in window units.
const (
	sliderH = 20 // the room it takes
	knobW   = 14 // across its knob
	trackH  = 4
)

// slider is a slider from lo to hi in steps, drawn in the colours of the
// theme: a track, filled up to its value, and a round knob with an edge in
// the accent, which stands out on a light panel as on a dark one.
func slider(value *gui.Signal[float64], lo, hi, step float64) gui.Element {
	el := gui.SliderBase(value, lo, hi, gui.SliderOptions{Step: step}).
		Style(s.Of(s.Height(sliderH), s.MinWidth(60), s.Padding(0, knobW/2), s.Radius(sliderH/2), s.Cursor(s.CursorPointer)))
	el.Draw(func(p *gui.Painter, r gui.Rect) {
		var f float32
		if hi > lo {
			f = float32(max(0, min((value.Peek()-lo)/(hi-lo), 1)))
		}
		// The knob's middle goes from half a knob inside one end to half a
		// knob inside the other: where the pointer sets the value.
		x, y := r.X+knobW/2+(r.W-knobW)*f, r.Y+r.H/2
		p.Fill(gui.Rect{X: r.X, Y: y - trackH/2, W: r.W, H: trackH}, s.Palette.SurfacePressed, trackH/2)
		p.Fill(gui.Rect{X: r.X, Y: y - trackH/2, W: x - r.X, H: trackH}, s.Palette.Accent, trackH/2)
		k := gui.Rect{X: x - knobW/2, Y: y - knobW/2, W: knobW, H: knobW}
		p.Fill(k, colKnob, knobW/2)
		p.Border(k, s.Palette.Accent, 2, knobW/2)
	})
	gui.Effect(func() { value.Get(); el.Repaint() })
	return el
}

// inspectFilm is the inspector with no clip selected: the size of the film.
func (v *view) inspectFilm() {
	c := v.c
	gui.Text("Inspector").Style(heading)
	format := gui.NewSignal(c.Format())
	gui.Watch(func() int { v.projectRev.Get(); return c.Format() }, func(i, _ int) { format.Set(i) })
	gui.Text("Film size").Style(muted)
	segmented(format, "1080p", "720p", "9:16", "1:1").Label("Film size").
		OnChange(func() {
			if all := editor.Formats(); format.Peek() >= 0 && format.Peek() < len(all) {
				f := all[format.Peek()]
				c.SetFormat(f.Width, f.Height)
			}
			format.Set(c.Format()) // what the project took, if it took it
		})
	gui.Text(func() string {
		v.projectRev.Get()
		p := c.Project()
		name := "Custom size"
		if i := c.Format(); i >= 0 {
			name = editor.Formats()[i].Name
		}
		rate := fmt.Sprintf("%.4g", float64(p.FPSNum)/float64(max(p.FPSDen, 1)))
		return fmt.Sprintf("%s · %d × %d · %s fps", name, p.Width, p.Height, rate)
	}).Style(small)
	gui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border)))
	gui.Text("Select a clip on the timeline to trim it, split it or change its text here.").Style(s.Of(muted, s.LineHeight(1.5)))
}

// clipActions are the two things done to any selected clip.
func (v *view) clipActions() {
	c := v.c
	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.Gap(6))).Children(func() {
		canSplit := v.can(func(t editor.Toolbar) bool { return t.CanSplit })
		gui.Button("Split").Label("Split the clip at the playhead").Tooltip("Cut it in two at the playhead (S)").
			Style(s.Of(compact, s.Grow(1))).
			Disabled(func() bool { return !canSplit() }).
			OnClick(c.SplitAtPlayhead)
		canDelete := v.can(func(t editor.Toolbar) bool { return t.CanDelete })
		gui.Button("Delete").Label("Delete the clip").Tooltip("Remove it from the timeline (Delete)").
			Style(s.Of(compact, s.Grow(1), s.TextColor(s.Palette.Danger))).
			Disabled(func() bool { return !canDelete() }).
			OnClick(c.DeleteSelected)
	})
}

// when says where on the timeline the selected clip is, and how long.
func (v *view) when() {
	fact("Start", func() string {
		_, cl := v.selectedClip()
		return editor.FormatTime(cl.Start) + " · " + editor.FormatLength(cl.Duration) + " long"
	})
}

// inspectClip is the inspector of a clip of media: what it is and where.
func (v *view) inspectClip() {
	gui.Text("Clip").Style(heading)
	gui.Text(func() string {
		_, cl := v.selectedClip()
		return clipName(v.c.Project(), cl)
	}).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true), s.Width(s.Fill))).TooltipTruncated()
	fact("Track", func() string { tr, _ := v.selectedClip(); return trackTitle(tr) })
	v.when()
	v.clipActions()
	gui.Text("Drag the clip to move it, or one of its ends to trim it.").Style(s.Of(small, s.LineHeight(1.5)))
}

// inspectText is the inspector of a text overlay: its words and its look.
// Each control changes the project as the user moves it, and follows the
// project when undo, redo or a drag change the clip underneath.
func (v *view) inspectText() {
	c := v.c
	// now is the overlay as the project has it, for a handler to read;
	// overlay and look are the same for a binding, which follows the project.
	now := func() timeline.Overlay {
		if cl, ok := c.SelectedText(); ok {
			return *cl.Overlay
		}
		return timeline.Overlay{}
	}
	overlay := func() timeline.Overlay { v.projectRev.Get(); return now() }
	look := func() editor.TextLook { return editor.LookOf(overlay()) }
	first := now()
	chosen := editor.LookOf(first)

	gui.Text("Text").Style(heading)

	words := gui.NewSignal(first.Text)
	gui.Watch(func() string { return overlay().Text }, func(now, _ string) { words.Set(now) })
	gui.TextInput(words).Placeholder(editor.DefaultText).MaxLength(1000).
		OnChange(func() { c.SetText(words.Peek()) }).
		Label("Overlay text").Style(s.Of(s.Width(s.Fill), s.FontSize(13))).
		OnFocus(func(in bool) {
			if !in { // the typing is one step of history, and blank words are not kept
				c.EndEdit()
				words.Set(now().Text)
			}
		})

	size := gui.NewSignal(chosen.Size)
	gui.Watch(func() int { return look().Size }, func(i, _ int) { size.Set(i) })
	field("Size", func() {
		segmented(size, editor.TextSizes()...).Label("Text size").Style(s.Of(s.Width(0), s.Grow(1))).
			OnChange(func() {
				c.SetTextSize(size.Peek())
				size.Set(editor.LookOf(now()).Size)
			})
	})

	place := gui.NewSignal(chosen.Position)
	gui.Watch(func() int { return look().Position }, func(i, _ int) { place.Set(i) })
	field("Position", func() {
		segmented(place, editor.TextPositions()...).Label("Text position").Style(s.Of(s.Width(0), s.Grow(1))).
			OnChange(func() {
				c.SetTextPosition(place.Peek())
				place.Set(editor.LookOf(now()).Position)
			})
	})

	colour := gui.NewSignal(chosen.Color)
	gui.Watch(func() int { return look().Color }, func(i, _ int) { colour.Set(i) })
	field("Color", func() {
		swatches := gui.SegmentedBase(colour)
		swatches.Group.Label("Text color").Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))).
			OnChange(func() {
				c.SetTextColor(colour.Peek())
				colour.Set(editor.LookOf(now()).Color)
			}).
			Children(func() {
				for _, sw := range editor.TextColors() {
					// The one chosen has a ring around it, in the page's ink.
					swatches.Segment().Label(sw.Name).Tooltip(sw.Name).Style(s.Of(s.Width(24), s.Height(24), s.Radius(12), s.Padding(3),
						s.BorderWidth(2), s.BorderColor(s.Transparent), s.Checked(s.BorderColor(s.Palette.Text)),
						s.Cursor(s.CursorPointer))).Children(func() {
						gui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(7), s.Background(s.Hex(sw.Color)),
							s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong)))
					})
				}
			})
	})

	plate := gui.NewSignal(first.Backdrop)
	gui.Watch(func() bool { return overlay().Backdrop }, func(on, _ bool) { plate.Set(on) })
	field("Backdrop", func() {
		gui.Switch(plate, "").Label("Readable backdrop").Tooltip("A dark plate behind the words, to read them over any picture").
			OnChange(func() {
				c.SetTextBackdrop(plate.Peek())
				plate.Set(now().Backdrop)
			})
		gui.Text(func() string {
			if plate.Get() {
				return "On"
			}
			return "Off"
		}).Style(small)
	})

	fadeIn, fadeOut := gui.NewSignal(seconds(first.FadeIn)), gui.NewSignal(seconds(first.FadeOut))
	gui.Watch(func() timeline.Us { return overlay().FadeIn }, func(t, _ timeline.Us) { fadeIn.Set(seconds(t)) })
	gui.Watch(func() timeline.Us { return overlay().FadeOut }, func(t, _ timeline.Us) { fadeOut.Set(seconds(t)) })
	fade := func(name string, value *gui.Signal[float64]) {
		field(name, func() {
			slider(value, 0, maxFade, fadeStep).Label(name + " time").Style(s.Of(s.Width(0), s.Grow(1))).
				OnChange(func() {
					c.SetTextFades(micros(fadeIn.Peek()), micros(fadeOut.Peek()))
					o := now() // what the project took: a fade never outlasts its clip
					fadeIn.Set(seconds(o.FadeIn))
					fadeOut.Set(seconds(o.FadeOut))
				}).
				// One drag of the slider is one step of history.
				OnPress(func(down bool) {
					if !down {
						c.EndEdit()
					}
				}).
				OnFocus(func(in bool) {
					if !in {
						c.EndEdit()
					}
				})
			gui.Text(func() string { return fmt.Sprintf("%.1fs", value.Get()) }).Style(s.Of(small, s.Width(30), s.TextAlign(s.End), s.NoShrink(true)))
		})
	}
	fade("Fade in", fadeIn)
	fade("Fade out", fadeOut)

	v.when()
	v.clipActions()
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
	gui.Column().Style(s.Of(panel, s.Width(s.Fill))).Children(func() {
		gui.Text("Audio mixer").Style(heading)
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
}

// mixerRow is the volume and the mute of one track. The slider and the
// toggle change the project as the user moves them, and follow the project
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
	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.Gap(6))).Children(func() {
		gui.Text(name).Style(s.Of(s.FontSize(12), s.Width(62), s.NoShrink(true), s.SingleLine(true)))
		slider(vol, 0, maxVolume, volumeStep).Label(name + " volume").Style(s.Of(s.Width(0), s.Grow(1), s.Dynamic(func() s.Attr {
			if mute.Get() {
				return s.Opacity(0.45)
			}
			return s.Opacity(1)
		}))).
			OnChange(func() {
				// A whole number of hundredths: what the row says beside it.
				c.SetVolume(id, math.Round(vol.Peek()*100)/100)
				vol.Set(now().Volume) // what the project took, if it took it
			}).
			// One drag of the slider is one step of history.
			OnPress(func(down bool) {
				if !down {
					c.EndEdit()
				}
			}).
			OnFocus(func(in bool) {
				if !in {
					c.EndEdit()
				}
			})
		gui.Text(func() string { return fmt.Sprintf("%d%%", int(math.Round(vol.Get()*100))) }).
			Style(s.Of(small, s.Width(34), s.TextAlign(s.End), s.NoShrink(true)))
		gui.Toggle(mute, "Mute").Label("Mute " + name).Style(s.Of(tiny, pressedOn)).OnChange(func() {
			c.SetMute(id, mute.Peek())
			mute.Set(now().Muted)
		})
	})
}
