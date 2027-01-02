package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/subtitles"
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
	maxFade    = 5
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
	tr, cl, ok := v.c.Project().FindClip(v.c.Selected())
	switch {
	case !ok:
		return ""
	case tr.Kind == timeline.TrackCaption && cl.Overlay != nil:
		return "caption\x00" + cl.ID
	case cl.Overlay != nil:
		return "text\x00" + cl.ID
	}
	// A clip that touches the one before it has a transition to set: the
	// inspector is made anew when that changes.
	if v.c.Project().CanTransition(cl.ID) {
		return "clip\x00" + cl.ID + "\x00joined"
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
			v.unname("format-")
			v.unname("transform-")
			v.unname("color-")
			v.unname("speed-")
			v.unname("gain-")
			v.unname("transition-")
			v.unname("text-")
			v.unname("captions-")
			v.unname("cue-")
			v.nameW = v.nameColumn()
			gui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(panelPad), s.Gap(6))).Children(func() {
				switch {
				case subject == "":
					v.inspectFilm()
				case strings.HasPrefix(subject, "caption"):
					v.inspectCaption()
				case strings.HasPrefix(subject, "text"):
					v.inspectText()
				default:
					gui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(v.inspectClip)
				}
			})
		})
	})
}

// The measures of the inspector's rows, in window units.
const (
	// The column the names of the rows stand in is as wide as the longest
	// of them needs in the language spoken, between these two.
	nameMin = 64
	nameMax = 104
	// segPad is the room either side of the word of a segment.
	segPad = 2
)

// nameColumn is the width of the column of the names of the inspector's
// rows: a name that is short in one language is long in another, and none
// is to be cut.
func (v *view) nameColumn() float32 {
	w := float32(nameMin)
	for _, name := range []string{v.t("Track"), v.t("Start"), v.t("End"), v.t("In"), v.t("Out"),
		v.t("Scale"), v.t("Rotate"), v.t("Flip"), v.t("Type"),
		v.t("Size"), v.t("Position"), v.t("Align"), v.t("Color"), v.t("Backdrop"),
		v.t("Brightness"), v.t("Contrast"), v.t("Saturation")} {
		w = max(w, v.wide(name, 12, s.Regular)+2)
	}
	return min(w, nameMax)
}

// wide is the width a word takes at a size and a weight, in whole units.
func (v *view) wide(word string, size float32, weight s.Weight) float32 {
	return float32(math.Ceil(float64(v.shaped(word, size, weight, 0, false).Width)))
}

// field is a row of the inspector: a name, and the control it names. The
// rows are of one height at least, so that they follow each other evenly
// whatever control each holds.
func (v *view) field(name string, control func()) {
	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.MinHeight(24))).Children(func() {
		gui.Text(name).Style(s.Of(muted, s.Width(v.nameW), s.NoShrink(true), s.SingleLine(true))).TooltipTruncated()
		control()
	})
}

// fact is a row of the inspector that only says something.
func (v *view) fact(name string, value func() string) {
	v.field(name, func() {
		gui.Text(value).Style(s.Of(s.FontSize(12), s.Width(0), s.Grow(1), s.SingleLine(true)))
	})
}

// needs is the width each word of a segmented control needs at a size, its
// own when it is the one chosen, and so heavier, with the room around it,
// and the width the control needs for them all.
func (v *view) needs(size float32, labels []string) (each []float32, all float32) {
	each = make([]float32, len(labels))
	for i, l := range labels {
		each[i] = v.wide(l, size, s.Semibold) + 2*segPad + 2
		all += each[i]
	}
	// The control has an edge and a little room inside it, and a gap
	// between two segments.
	return each, all + 2*(1+2) + 2*float32(max(0, len(labels)-1))
}

// segmented is a segmented control as wide as the room it is given, with
// little enough around the words of its segments that they fit whole in a
// panel. Where room has width for all the words the segments share it
// equally, but for a word longer than its share, which has what it needs;
// where it has not, each word is cut as much as the others. The segment
// chosen is darker than the others in both looks, and its word heavier.
func (v *view) segmented(chosen *gui.Signal[int], size, room float32, labels ...string) *gui.ChoiceElement {
	ch := gui.Segmented(chosen, labels...).FillEqually()
	ch.Style(s.FontSize(size))
	each, all := v.needs(size, labels)
	for i := range labels {
		share := s.MinWidth(each[i])
		if all > room {
			share = s.Grow(each[i])
		}
		ch.Choice(i).Style(s.Padding(4, segPad), share, s.Checked(s.Background(s.Palette.SurfacePressed), s.FontWeight(s.Semibold)))
	}
	return ch
}

// choice is a row of the inspector whose control is a segmented one. It
// stands beside its name where the words of its segments fit there, and
// under it, as wide as the panel, where they do not: in a narrow window,
// or in a language of long words.
func (v *view) choice(name, label string, chosen *gui.Signal[int], labels []string, change func()) *gui.ChoiceElement {
	_, all := v.needs(12, labels)
	var ch *gui.ChoiceElement
	if room := v.sideIn - v.nameW - 8; all <= room {
		v.field(name, func() {
			ch = v.segmented(chosen, 12, room, labels...)
			ch.Label(label).Style(s.Of(s.Width(0), s.Grow(1))).OnChange(change)
		})
		return ch
	}
	gui.Text(name).Style(muted)
	ch = v.segmented(chosen, 12, v.sideIn, labels...)
	ch.Label(label).OnChange(change)
	return ch
}

// The measures of a slider, in window units.
const (
	sliderH = 20 // the room it takes
	knobW   = 14 // across the room its marker is kept clear of the ends by
	trackH  = 12 // the height of its recess
)

// slider is a slider from lo to hi in steps, drawn in the colours of the
// theme as a recess with a fill up to its value and a marker where it is:
// no round knob, as a scrub field of a grading panel has it.
func slider(value *gui.Signal[float64], lo, hi, step float64) gui.Element {
	el := gui.SliderBase(value, lo, hi, gui.SliderOptions{Step: step}).
		Style(s.Of(s.Height(sliderH), s.MinWidth(60), s.Padding(0, knobW/2), s.Radius(2), s.Cursor(s.CursorPointer)))
	el.Draw(func(p *gui.Painter, r gui.Rect) {
		var f float32
		if hi > lo {
			f = float32(max(0, min((value.Peek()-lo)/(hi-lo), 1)))
		}
		// The marker's middle goes from half a knob inside one end to half
		// a knob inside the other: where the pointer sets the value.
		x, y := r.X+knobW/2+(r.W-knobW)*f, r.Y+r.H/2
		well := gui.Rect{X: r.X, Y: y - trackH/2, W: r.W, H: trackH}
		p.Fill(well, colWell, 2)
		p.Border(well, s.Palette.Border, 1, 2)
		p.Fill(gui.Rect{X: well.X + 1, Y: well.Y + 1, W: max(0, x-well.X-1), H: well.H - 2}, s.Palette.TextMuted.Alpha(0.34), 1)
		p.Fill(gui.Rect{X: x - 1, Y: y - trackH/2 - 1, W: 2, H: trackH + 2}, s.Palette.Text, 0)
	})
	gui.Effect(func() { value.Get(); el.Repaint() })
	return el
}

// inspectFilm is the inspector with no clip selected: the size of the film.
func (v *view) inspectFilm() {
	c := v.c
	gui.Text(caps(v.t("Inspector"))).Style(heading)
	format := gui.NewSignal(c.Format())
	gui.Watch(func() int { v.projectRev.Get(); return c.Format() }, func(i, _ int) { format.Set(i) })
	gui.Text(v.t("Video size")).Style(muted)
	presets := []string{"1080p", "720p", "9:16", "1:1", "4:5"}
	pills := v.segmented(format, 12, v.sideIn, presets...)
	pills.Label(v.t("Video size")).
		OnChange(func() {
			if all := editor.Formats(); format.Peek() >= 0 && format.Peek() < len(all) {
				f := all[format.Peek()]
				c.SetFormat(f.Width, f.Height)
			}
			format.Set(c.Format()) // what the project took, if it took it
		})
	for i, key := range presets {
		v.name("format-"+key, pills.Choice(i))
	}
	gui.Text(func() string {
		v.projectRev.Get()
		p := c.Project()
		name := v.t("Custom size")
		if i := c.Format(); i >= 0 {
			name = v.t(editor.Formats()[i].Name)
		}
		rate := fmt.Sprintf("%.4g", float64(p.FPSNum)/float64(max(p.FPSDen, 1)))
		return fmt.Sprintf("%s · %d×%d · %s fps", name, p.Width, p.Height, rate)
	}).Style(s.Of(small, mono, s.FontSize(10.5)))
	gui.Box().Style(hairline)
	gui.Text(v.t("Select a clip on the timeline to change it here. Right-click a clip or a track for everything that can be done with it.")).Style(s.Of(muted, s.LineHeight(1.5)))
}

// captionsIO shows the Auto-caption, Import .srt / .vtt and Export .srt /
// .vtt buttons.
func (v *view) captionsIO() {
	c := v.c
	v.name("captions-auto", gui.Button(v.t("Auto-caption speech…")).Label(v.t("Auto-caption speech…")).
		Tooltip(v.t("Recognize the speech of the film on this device and caption it")).
		Style(s.Of(tiny, s.Width(s.Fill), s.Padding(4, 8))).
		OnClick(c.AutoCaption))
	v.name("captions-import", gui.Button(v.t("Import .srt / .vtt")).Label(v.t("Import .srt / .vtt")).
		Style(s.Of(tiny, s.Width(s.Fill), s.Padding(4, 8))).
		OnClick(c.OpenSubtitles))
	gui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
		v.name("captions-export-srt", gui.Button(v.t("Export .srt")).Label(v.t("Export .srt")).
			Style(s.Of(tiny, s.Width(0), s.Grow(1), s.Padding(4, 4), s.SingleLine(true))).
			OnClick(func() { c.ExportSubtitles(subtitles.SRT) }))
		v.name("captions-export-vtt", gui.Button(v.t("Export .vtt")).Label(v.t("Export .vtt")).
			Style(s.Of(tiny, s.Width(0), s.Grow(1), s.Padding(4, 4), s.SingleLine(true))).
			OnClick(func() { c.ExportSubtitles(subtitles.VTT) }))
	})
}

// cueListKey changes when the list of caption cue IDs (in chronological order)
// or the selected cue changes, so typing inside a cue updates its row text
// reactively without rebuilding the list.
func (v *view) cueListKey() string {
	v.projectRev.Get()
	v.selectionSig.Get()
	var b strings.Builder
	b.WriteString(v.c.Selected())
	b.WriteByte('\x01')
	for _, it := range v.c.CaptionItems() {
		b.WriteString(it.ID)
		b.WriteByte('\x00')
	}
	return b.String()
}

// captionsCueList draws a scrollable list of all cues on the Captions track,
// sorted by start time, with click-to-seek+select and a delete action per cue.
func (v *view) captionsCueList(maxVisible int) {
	c := v.c
	gui.DynamicOn(v.cueListKey, func(string) {
		v.unname("cue-row-")
		v.unname("cue-del-")
		items := c.CaptionItems()
		if len(items) == 0 {
			return
		}
		sel := c.Selected()
		const rowH = 44
		listH := float32(min(len(items), maxVisible))*rowH + float32(max(0, min(len(items), maxVisible)-1))*4
		gui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(listH))).Children(func() {
			gui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
				for idx, item := range items {
					id := item.ID
					num := idx + 1
					active := id == sel
					cardBg := s.Palette.Background
					cardBorder := s.Palette.Border
					if active {
						cardBg = s.Palette.Accent.Alpha(0.14)
						cardBorder = s.Palette.Accent
					}
					row := gui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(4), s.Padding(4, 6), s.Radius(palette.Radius),
						s.Background(cardBg), s.BorderWidth(1), s.BorderColor(cardBorder), s.Align(s.Center)))
					row.Children(func() {
						v.name("cue-row-"+id, gui.Button("").Label(fmt.Sprintf("%s #%d", v.t("Caption"), num)).
							Style(s.Of(s.Width(0), s.Grow(1), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(1))).
							OnClick(func() { c.SelectCue(id) }).
							Children(func() {
								gui.Text(func() string {
									v.projectRev.Get()
									if _, cl, ok := c.Project().FindClip(id); ok {
										return fmt.Sprintf("#%d  %s → %s", num, editor.FormatTime(cl.Start), editor.FormatTime(cl.End()))
									}
									return ""
								}).Style(s.Of(mono, s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Width(s.Fill), s.TextAlign(s.Start)))
								gui.Text(func() string {
									v.projectRev.Get()
									if _, cl, ok := c.Project().FindClip(id); ok && cl.Overlay != nil {
										first, _, _ := strings.Cut(cl.Overlay.Text, "\n")
										return first
									}
									return ""
								}).Style(s.Of(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Width(s.Fill), s.TextAlign(s.Start)))
							}))
						v.name("cue-del-"+id, gui.Button("").Label(v.t("Delete caption")).Tooltip(v.t("Delete caption")).
							Style(s.Of(tiny, s.Padding(2, 3), s.TextColor(s.Palette.TextMuted), s.BorderColor(s.Transparent), s.Background(s.Transparent), s.NoShrink(true))).
							OnClick(func() { c.DeleteClip(id) }).
							Children(func() { gui.Icon(iconRemove).Style(s.Of(s.Width(11), s.Height(11))) }))
					})
				}
			})
		})
	})
}

// when says where on the timeline the selected clip is, and how long.
func (v *view) when() {
	v.fact(v.t("Start"), v.whenIs)
}

// whenIs is where the selected clip starts and how long it is, in words.
func (v *view) whenIs() string {
	_, cl := v.selectedClip()
	return editor.FormatTime(cl.Start) + " · " + v.t("%s long", v.c.Length(cl.Duration))
}

// legend is the name of a part of the inspector, with a line drawn from it
// to the edge of the panel.
func legend(name string) { legendWith(name, nil) }

// legendWith is a legend that ends with a note, written small after the line.
func legendWith(name string, note func() string) {
	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.MinHeight(16), s.Gap(6))).Children(func() {
		gui.Text(caps(name)).Style(s.Of(heading, s.FontSize(9.5), s.NoShrink(true)))
		gui.Box().Style(s.Of(hairline, s.Width(0), s.Grow(1), s.NoShrink(false)))
		if note != nil {
			gui.Text(note).Style(s.Of(small, mono, s.FontSize(10.5), s.SingleLine(true), s.NoShrink(true)))
		}
	})
}

// fades are the two rows that set how long the selected clip takes to
// appear and to go, under a legend of their own: named by it, each row
// needs one short word, which fits beside its slider in every language.
// Each slider changes the project as it is moved, and follows the project
// when undo, redo or a handle drawn out on the timeline change the clip
// underneath.
func (v *view) fades() {
	c := v.c
	now := func() (in, out timeline.Us) {
		_, cl, _ := c.SelectedClip()
		return cl.Fades()
	}
	in, out := now()
	fadeIn, fadeOut := gui.NewSignal(seconds(in)), gui.NewSignal(seconds(out))
	gui.Watch(func() timeline.Us { v.projectRev.Get(); in, _ := now(); return in }, func(t, _ timeline.Us) { fadeIn.Set(seconds(t)) })
	gui.Watch(func() timeline.Us { v.projectRev.Get(); _, out := now(); return out }, func(t, _ timeline.Us) { fadeOut.Set(seconds(t)) })
	fade := func(name, label string, value *gui.Signal[float64]) {
		v.field(name, func() {
			slider(value, 0, maxFade, fadeStep).Label(label).Style(s.Of(s.Width(0), s.Grow(1))).
				OnChange(func() {
					c.SetFades(micros(fadeIn.Peek()), micros(fadeOut.Peek()))
					in, out := now() // what the project took: a fade never outlasts its clip
					fadeIn.Set(seconds(in))
					fadeOut.Set(seconds(out))
				}).
				OnPress(v.hold).
				OnFocus(func(in bool) {
					if !in {
						c.EndEdit()
					}
				})
			gui.Text(func() string { return c.Length(micros(value.Get())) }).Style(s.Of(small, mono, s.Width(34), s.TextAlign(s.End), s.NoShrink(true)))
		})
	}
	legend(v.t("Fades"))
	fade(v.t("In"), v.t("Fade in time"), fadeIn)
	fade(v.t("Out"), v.t("Fade out time"), fadeOut)
}

// maxGain and gainStep are what the gain slider reaches, as a factor, and
// the step it moves in: 0% to 200%, by whole percents.
const (
	maxGain  = timeline.MaxGain
	gainStep = 0.01
)

// gain shows the gain of the selected clip's sound, 0% to 200% of the sound
// as it was recorded, with a button that sets it so that the clip's
// loudest peak reaches -1 dBFS.
func (v *view) gain() {
	c := v.c
	now := func() float64 {
		_, cl, _ := c.SelectedClip()
		return cl.EffectiveGain()
	}
	level := gui.NewSignal(now())
	gui.Watch(func() float64 { v.projectRev.Get(); return now() }, func(g, _ float64) { level.Set(g) })
	legend(v.t("Gain"))
	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.MinHeight(24))).Children(func() {
		v.name("gain-slider", slider(level, 0, maxGain, gainStep).Label(v.t("Gain of the clip")).Style(s.Of(s.Width(0), s.Grow(1))).
			OnChange(func() {
				c.SetClipGain(c.Selected(), math.Round(level.Peek()*100)/100)
				level.Set(now()) // what the project took
			}).
			OnPress(v.hold).
			OnFocus(func(in bool) {
				if !in {
					c.EndEdit()
				}
			}))
		gui.Text(func() string { return fmt.Sprintf("%d%%", editor.GainPercent(level.Get())) }).
			Style(s.Of(small, mono, s.Width(38), s.TextAlign(s.End), s.NoShrink(true)))
		v.name("gain-normalize", gui.Button(v.t("Normalize")).Label(v.t("Normalize")).
			Tooltip(v.t("Set the gain so that the loudest peak of the clip reaches -1 dBFS")).
			Style(s.Of(tiny, s.Padding(4, 7), s.NoShrink(true))).
			OnClick(func() { c.NormalizeClip(c.Selected()) }))
	})
}

// transform shows the scale (Fit/Fill), 90° rotation, horizontal/vertical
// flip and Reset controls of a selected video or image clip.
func (v *view) transform() {
	c := v.c
	now := func() timeline.Transform {
		_, cl, _ := c.SelectedClip()
		return cl.Transform
	}
	scaleOf := func(tr timeline.Transform) int {
		if tr.Scale == timeline.ScaleFill {
			return 1
		}
		return 0
	}
	first := now()

	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.MinHeight(20))).Children(func() {
		gui.Text(caps(v.t("Transform"))).Style(s.Of(heading, s.FontSize(9.5), s.NoShrink(true)))
		gui.Box().Style(s.Of(hairline, s.Width(0), s.Grow(1), s.NoShrink(false)))
		v.name("transform-reset", gui.Button(v.t("Reset")).Label(v.t("Reset transform")).
			Tooltip(v.t("Reset scale, rotation, flip and picture-in-picture")).
			Style(s.Of(tiny, s.Padding(1, 6), s.NoShrink(true))).
			Disabled(func() bool { v.projectRev.Get(); return now().IsZero() }).
			OnClick(func() { c.ResetTransform(c.Selected()) }))
	})

	scale := gui.NewSignal(scaleOf(first))
	gui.Watch(func() int { v.projectRev.Get(); return scaleOf(now()) }, func(i, _ int) { scale.Set(i) })
	ch := v.choice(v.t("Scale"), v.t("Clip scale"), scale, []string{v.t("Fit"), v.t("Fill")}, func() {
		mode := timeline.ScaleFit
		if scale.Peek() == 1 {
			mode = timeline.ScaleFill
		}
		c.SetClipScale(c.Selected(), mode)
		scale.Set(scaleOf(now()))
	})
	v.name("transform-fit", ch.Choice(0))
	v.name("transform-fill", ch.Choice(1))

	v.field(v.t("Rotate"), func() {
		v.name("transform-rot-ccw", gui.Button("").Label(v.t("Rotate left")).Tooltip(v.t("Rotate 90° counter-clockwise")).
			Style(s.Of(tiny, s.Padding(4, 7), s.NoShrink(true))).
			OnClick(func() { c.RotateClip(c.Selected(), true) }).
			Children(func() { gui.Icon(iconRotateCCW).Style(s.Of(s.Width(13), s.Height(13))) }))
		v.name("transform-rot-cw", gui.Button("").Label(v.t("Rotate right")).Tooltip(v.t("Rotate 90° clockwise")).
			Style(s.Of(tiny, s.Padding(4, 7), s.NoShrink(true))).
			OnClick(func() { c.RotateClip(c.Selected(), false) }).
			Children(func() { gui.Icon(iconRotateCW).Style(s.Of(s.Width(13), s.Height(13))) }))
		gui.Spacer()
		gui.Text(func() string { v.projectRev.Get(); return fmt.Sprintf("%d°", now().Rotation) }).
			Style(s.Of(small, mono, s.Width(34), s.TextAlign(s.End), s.NoShrink(true)))
	})

	flipH := gui.NewSignal(first.FlipH)
	flipV := gui.NewSignal(first.FlipV)
	gui.Watch(func() bool { v.projectRev.Get(); return now().FlipH }, func(on, _ bool) { flipH.Set(on) })
	gui.Watch(func() bool { v.projectRev.Get(); return now().FlipV }, func(on, _ bool) { flipV.Set(on) })
	v.field(v.t("Flip"), func() {
		v.name("transform-flip-h", gui.Toggle(flipH, "").Label(v.t("Flip horizontal")).Tooltip(v.t("Flip left and right")).
			Style(s.Of(tiny, s.Padding(4, 7), s.Gap(4), s.NoShrink(true), pressedOn)).
			OnChange(func() {
				c.FlipClip(c.Selected(), false)
				flipH.Set(now().FlipH)
			}).
			Children(func() {
				gui.Icon(iconFlipH).Style(s.Of(s.Width(13), s.Height(13)))
				gui.Text("H").Style(s.Of(mono, s.FontSize(10.5), s.SingleLine(true)))
			}))
		v.name("transform-flip-v", gui.Toggle(flipV, "").Label(v.t("Flip vertical")).Tooltip(v.t("Flip top and bottom")).
			Style(s.Of(tiny, s.Padding(4, 7), s.Gap(4), s.NoShrink(true), pressedOn)).
			OnChange(func() {
				c.FlipClip(c.Selected(), true)
				flipV.Set(now().FlipV)
			}).
			Children(func() {
				gui.Icon(iconFlipV).Style(s.Of(s.Width(13), s.Height(13)))
				gui.Text("V").Style(s.Of(mono, s.FontSize(10.5), s.SingleLine(true)))
			}))
	})

	type pipChoice struct {
		preset timeline.PiPPreset
		key    string
		text   string
		tip    string
	}
	pips := []pipChoice{
		{timeline.PiPFull, "full", v.t("Full"), v.t("Full frame")},
		{timeline.PiPTL, "tl", v.t("TL"), v.t("Top-left picture-in-picture")},
		{timeline.PiPTR, "tr", v.t("TR"), v.t("Top-right picture-in-picture")},
		{timeline.PiPBL, "bl", v.t("BL"), v.t("Bottom-left picture-in-picture")},
		{timeline.PiPBR, "br", v.t("BR"), v.t("Bottom-right picture-in-picture")},
	}
	pipLabels := make([]string, len(pips))
	for i, pc := range pips {
		pipLabels[i] = pc.text
	}
	eachPiP, allPiP := v.needs(10.5, pipLabels)
	drawPiP := func(w s.Attr) {
		gui.Row().Style(s.Of(w, s.Gap(2))).Children(func() {
			for i, pc := range pips {
				choice := pc
				on := gui.NewSignal(first.PiPPreset() == choice.preset)
				gui.Watch(func() bool { v.projectRev.Get(); return now().PiPPreset() == choice.preset }, func(active, _ bool) { on.Set(active) })
				v.name("transform-pip-"+choice.key,
					gui.Toggle(on, "").Label(choice.tip).Tooltip(choice.tip).
						Style(s.Of(tiny, s.Padding(3, 2), s.Width(0), s.Grow(eachPiP[i]), pressedOn)).
						OnChange(func() {
							c.SetClipPiPPreset(c.Selected(), choice.preset)
							on.Set(now().PiPPreset() == choice.preset)
						}).
						Children(func() {
							gui.Text(choice.text).Style(s.Of(mono, s.FontSize(10.5), s.SingleLine(true)))
						}))
			}
		})
	}
	if room := v.sideIn - v.nameW - 8; allPiP <= room {
		v.field(v.t("PiP"), func() { drawPiP(s.Of(s.Width(0), s.Grow(1))) })
	} else {
		gui.Text(v.t("PiP")).Style(muted)
		drawPiP(s.Width(s.Fill))
	}

	pipPct := func(tr timeline.Transform) float64 {
		return math.Round(tr.EffectiveSize() * 100)
	}
	pipSize := gui.NewSignal(pipPct(first))
	gui.Watch(func() float64 { v.projectRev.Get(); return pipPct(now()) }, func(x, _ float64) { pipSize.Set(x) })
	v.field(v.t("Size"), func() {
		v.name("transform-pip-size", slider(pipSize, 20, 100, 1).Label(v.t("Picture-in-picture size")).
			Style(s.Of(s.Width(0), s.Grow(1))).
			OnChange(func() {
				c.SetClipPiPSize(c.Selected(), pipSize.Peek()/100)
				pipSize.Set(pipPct(now()))
			}).
			OnPress(v.hold).
			OnFocus(func(in bool) {
				if !in {
					c.EndEdit()
				}
			}))
		gui.Text(func() string { return fmt.Sprintf("%d%%", int(math.Round(pipSize.Get()))) }).
			Style(s.Of(small, mono, s.Width(38), s.TextAlign(s.End), s.NoShrink(true)))
	})
}

// color shows brightness, contrast and saturation sliders plus a Reset
// button for a selected video or image clip.
func (v *view) color() {
	c := v.c
	now := func() timeline.Color {
		_, cl, _ := c.SelectedClip()
		return cl.Color
	}
	first := now()

	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.MinHeight(20))).Children(func() {
		gui.Text(caps(v.t("Color"))).Style(s.Of(heading, s.FontSize(9.5), s.NoShrink(true)))
		gui.Box().Style(s.Of(hairline, s.Width(0), s.Grow(1), s.NoShrink(false)))
		v.name("color-reset", gui.Button(v.t("Reset")).Label(v.t("Reset color")).
			Tooltip(v.t("Reset brightness, contrast and saturation")).
			Style(s.Of(tiny, s.Padding(1, 6), s.NoShrink(true))).
			Disabled(func() bool { v.projectRev.Get(); return now().IsZero() }).
			OnClick(func() { c.ResetColor(c.Selected()) }))
	})

	bright := gui.NewSignal(float64(first.Brightness))
	contrast := gui.NewSignal(float64(first.Contrast))
	sat := gui.NewSignal(float64(first.Saturation))
	gui.Watch(func() int { v.projectRev.Get(); return now().Brightness }, func(x, _ int) { bright.Set(float64(x)) })
	gui.Watch(func() int { v.projectRev.Get(); return now().Contrast }, func(x, _ int) { contrast.Set(float64(x)) })
	gui.Watch(func() int { v.projectRev.Get(); return now().Saturation }, func(x, _ int) { sat.Set(float64(x)) })

	channel := func(key, name, label string, val *gui.Signal[float64]) {
		v.field(name, func() {
			v.name("color-"+key, slider(val, timeline.MinColor, timeline.MaxColor, 1).Label(label).
				Style(s.Of(s.Width(0), s.Grow(1))).
				OnChange(func() {
					c.SetClipColor(c.Selected(), timeline.Color{
						Brightness: int(math.Round(bright.Peek())),
						Contrast:   int(math.Round(contrast.Peek())),
						Saturation: int(math.Round(sat.Peek())),
					})
					cur := now()
					bright.Set(float64(cur.Brightness))
					contrast.Set(float64(cur.Contrast))
					sat.Set(float64(cur.Saturation))
				}).
				OnPress(v.hold).
				OnFocus(func(in bool) {
					if !in {
						c.EndEdit()
					}
				}))
			gui.Text(func() string { return fmt.Sprintf("%d%%", 100+int(math.Round(val.Get()))) }).
				Style(s.Of(small, mono, s.Width(38), s.TextAlign(s.End), s.NoShrink(true)))
		})
	}
	channel("brightness", v.t("Brightness"), v.t("Clip brightness"), bright)
	channel("contrast", v.t("Contrast"), v.t("Clip contrast"), contrast)
	channel("saturation", v.t("Saturation"), v.t("Clip saturation"), sat)
}

// transition shows the kind (none, cross-dissolve, dip to black) and the
// length of the transition into the selected clip from the clip before it.
// Its lengths are presets, as the speeds are: a length a file brought that
// is none of them shows none pressed.
func (v *view) transition() {
	c := v.c
	now := func() timeline.Transition {
		_, cl, _ := c.SelectedClip()
		return cl.Transition
	}
	follow := func() timeline.Transition { v.projectRev.Get(); return now() }
	kinds := timeline.TransitionKinds()
	indexOf := func(k timeline.TransitionKind) int {
		for i, kind := range kinds {
			if kind == k {
				return i
			}
		}
		return 0
	}
	legendWith(v.t("Transition"), func() string {
		v.projectRev.Get()
		if l := c.Project().TransitionLength(c.Selected()); l > 0 {
			return c.Length(l)
		}
		return ""
	})
	kind := gui.NewSignal(indexOf(now().Kind))
	gui.Watch(func() int { return indexOf(follow().Kind) }, func(i, _ int) { kind.Set(i) })
	labels := []string{v.t("None"), v.t("Dissolve"), v.t("Dip to black")}
	ch := v.choice(v.t("Type"), v.t("Transition type"), kind, labels, func() {
		c.SetTransition(c.Selected(), timeline.Transition{Kind: kinds[kind.Peek()], Duration: now().Duration})
		kind.Set(indexOf(now().Kind))
	})
	for i, name := range []string{"none", "dissolve", "dip"} {
		v.name("transition-"+name, ch.Choice(i))
	}

	presets := timeline.TransitionPresets()
	names := make([]string, len(presets))
	for i, d := range presets {
		names[i] = c.Length(d)
	}
	each, _ := v.needs(10.5, names)
	gui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(3))).Children(func() {
		for i, d := range presets {
			length := d
			on := gui.NewSignal(now().Duration == length)
			gui.Watch(func() bool { return follow().Duration == length }, func(active, _ bool) { on.Set(active) })
			v.name("transition-"+strconv.FormatFloat(float64(length)/float64(timeline.Second), 'f', -1, 64),
				gui.Toggle(on, "").Label(names[i]).Tooltip(v.t("Transition length")).
					Style(s.Of(tiny, s.Padding(3, 2), s.Width(0), s.Grow(each[i]), pressedOn)).
					Disabled(func() bool { return follow().Kind == timeline.TransitionNone }).
					OnChange(func() {
						c.SetTransition(c.Selected(), timeline.Transition{Kind: now().Kind, Duration: length})
						on.Set(now().Duration == length)
					}).
					Children(func() {
						gui.Text(names[i]).Style(s.Of(mono, s.FontSize(10.5), s.SingleLine(true)))
					}))
		}
	})
}

// speed shows playback rate presets (0.25x..4x), a clip mute toggle (when the
// clip has sound), and a Freeze frame action button (for video clips).
func (v *view) speed(cl timeline.Clip) {
	c := v.c
	nowSpeed := func() float64 {
		_, cur, _ := c.SelectedClip()
		return cur.EffectiveSpeed()
	}
	legend(v.t("Speed"))
	presets := timeline.SpeedPresets()
	labels := make([]string, len(presets))
	for i, sp := range presets {
		labels[i] = editor.FormatSpeed(sp)
	}
	each, _ := v.needs(10.5, labels)
	gui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(3))).Children(func() {
		for i, sp := range presets {
			rate := sp
			lbl := labels[i]
			on := gui.NewSignal(nowSpeed() == rate)
			gui.Watch(func() bool { v.projectRev.Get(); return nowSpeed() == rate }, func(active, _ bool) { on.Set(active) })
			v.name("speed-"+strconv.FormatFloat(rate, 'f', -1, 64),
				gui.Toggle(on, "").Label(lbl).Tooltip(v.t("Playback speed")).
					Style(s.Of(tiny, s.Padding(3, 2), s.Width(0), s.Grow(each[i]), pressedOn)).
					OnChange(func() {
						c.SetClipSpeed(c.Selected(), rate)
						on.Set(nowSpeed() == rate)
					}).
					Children(func() {
						gui.Text(lbl).Style(s.Of(mono, s.FontSize(10.5), s.SingleLine(true)))
					}))
		}
	})

	hasSound := c.Sounds(cl)
	canFreeze := c.Freezable(cl)
	if !hasSound && !canFreeze {
		return
	}
	drawMute := func() {
		muted := func() bool { _, cur, _ := c.SelectedClip(); return cur.Muted }
		mute := gui.NewSignal(muted())
		gui.Watch(func() bool { v.projectRev.Get(); return muted() }, func(on, _ bool) { mute.Set(on) })
		v.name("speed-mute", gui.Toggle(mute, "").Label(v.t("Mute clip")).
			Tooltip(v.t("Silence this clip alone, whatever its track plays")).
			Style(s.Of(tiny, s.Padding(4, 7), s.Gap(4), s.NoShrink(true), pressedOn)).
			OnChange(func() {
				c.SetClipMute(c.Selected(), mute.Peek())
				mute.Set(muted())
			}).
			Children(func() {
				gui.Icon(func() *gui.SVG {
					if mute.Get() {
						return iconQuiet
					}
					return iconSound
				}).Style(s.Of(s.Width(13), s.Height(13)))
				gui.Text(v.t("Mute audio")).Style(s.Of(s.FontSize(11), s.SingleLine(true)))
			}))
	}
	drawFreeze := func() {
		v.name("speed-freeze", gui.Button("").Label(v.t("Freeze frame")).
			Tooltip(v.t("Hold the current frame as a still clip")).
			Style(s.Of(tiny, s.Padding(4, 7), s.Gap(4), s.NoShrink(true))).
			OnClick(func() { c.FreezeFrame(c.Selected()) }).
			Children(func() {
				gui.Icon(iconFreeze).Style(s.Of(s.Width(13), s.Height(13)))
				gui.Text(v.t("Freeze frame")).Style(s.Of(s.FontSize(11), s.SingleLine(true)))
			}))
	}
	muteW := v.wide(v.t("Mute audio"), 11, s.Regular) + 34
	freezeW := v.wide(v.t("Freeze frame"), 11, s.Regular) + 34
	if hasSound && canFreeze && muteW+freezeW+6 <= v.sideIn {
		gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.Gap(6))).Children(func() {
			drawMute()
			drawFreeze()
		})
		return
	}
	if hasSound {
		gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill))).Children(drawMute)
	}
	if canFreeze {
		gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill))).Children(drawFreeze)
	}
}

// inspectClip is the inspector of a clip of media: what it is and where,
// for one with a picture how it is framed, for video or audio its playback
// speed, mute and freeze frame controls, and its fades.
func (v *view) inspectClip() {
	c := v.c
	tr, cl, _ := c.SelectedClip()
	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill))).Children(func() {
		gui.Text(caps(v.t("Clip"))).Style(heading)
		if cl.Freeze {
			gui.Spacer()
			gui.Row().Style(s.Of(rowStyle, s.Gap(4), s.Padding(2, 6), s.Radius(3),
				s.Background(s.Palette.Accent.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent), s.NoShrink(true))).Children(func() {
				gui.Icon(iconFreeze).Style(s.Of(s.Width(11), s.Height(11), s.TextColor(s.Palette.Accent)))
				gui.Text(v.t("Frozen frame")).Style(s.Of(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.SingleLine(true)))
				gui.Text(editor.FormatTime(cl.In)).Style(s.Of(mono, s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
			})
		}
	})
	gui.Text(func() string {
		_, cur := v.selectedClip()
		return v.clipName(c.Project(), cur)
	}).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true), s.Width(s.Fill))).TooltipTruncated()
	v.fact(v.t("Track"), func() string { tr, _ := v.selectedClip(); return c.TrackLabel(c.Project(), tr.ID) })
	v.when()
	if tr.Kind == timeline.TrackVideo {
		v.transform()
	}
	if tr.Kind == timeline.TrackVideo && c.CanTransition(cl) {
		v.transition()
	}
	if c.Speedable(cl) {
		v.speed(cl)
	}
	v.fades()
	if tr.Kind == timeline.TrackVideo {
		v.color()
	}
	if c.Sounds(cl) {
		v.gain()
	}
	gui.Box().Style(hairline)
	gui.Text(v.t("Drag the clip to move it, an end to trim it, a top corner to fade it. Right-click it to split, duplicate or delete it.")).Style(s.Of(small, s.LineHeight(1.5)))
}

// captionOf is the selected caption as the project has it, for a handler to
// read (now), for a binding to follow (overlay and look), and as it was when
// its panel was made (first, chosen).
type captionOf struct {
	now     func() timeline.Overlay
	overlay func() timeline.Overlay
	look    func() editor.TextLook
	first   timeline.Overlay
	chosen  editor.TextLook
}

func (v *view) selectedCaption() captionOf {
	c := v.c
	now := func() timeline.Overlay {
		if cl, ok := c.SelectedText(); ok {
			return *cl.Overlay
		}
		return timeline.Overlay{}
	}
	overlay := func() timeline.Overlay { v.projectRev.Get(); return now() }
	look := func() editor.TextLook { return editor.LookOf(overlay()) }
	first := now()
	return captionOf{now: now, overlay: overlay, look: look, first: first, chosen: editor.LookOf(first)}
}

// inspectCaption is what the Clip tab holds for a caption clip: the look of
// its words, and the fades. The words and the timing of a cue are proofread
// in the Captions tab, which a selected caption brings up (cueEditor).
func (v *view) inspectCaption() {
	id := v.c.Selected()
	sel := v.selectedCaption()
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
		legendWith(v.t("Caption"), func() string { return v.cuePlace(id) })
		v.inspectOverlayStyle(sel.now, sel.overlay, sel.look, sel.first, sel.chosen)
	})
}

// cuePlace says which cue of the captions the clip id is, and how long it lasts.
func (v *view) cuePlace(id string) string {
	v.projectRev.Get()
	items := v.c.CaptionItems()
	pos := 0
	for i, it := range items {
		if it.ID == id {
			pos = i + 1
			break
		}
	}
	_, cl := v.selectedClip()
	if pos > 0 {
		return fmt.Sprintf("#%d/%d · %s", pos, len(items), v.c.Length(cl.Duration))
	}
	return v.c.Length(cl.Duration)
}

// cueEditor is the fast subtitle authoring and proofreading editor for the
// selected cue: live inline cue text, -0.1s/+0.1s start and end nudges, and
// the Split, + Next and Delete cue actions.
func (v *view) cueEditor() {
	c := v.c
	id := c.Selected()
	sel := v.selectedCaption()
	now, overlay, first := sel.now, sel.overlay, sel.first
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
		legendWith(v.t("Caption"), func() string { return v.cuePlace(id) })

		words := gui.NewSignal(first.Text)
		gui.Watch(func() string { return overlay().Text }, func(now, _ string) { words.Set(now) })
		v.name("text-words", gui.TextArea(words).Placeholder(v.t(editor.DefaultCaption)).MaxLength(1000).Lines(2, 4).
			OnChange(func() { c.SetCaptionText(id, words.Peek()) }).
			Label(v.t("Caption text")).Style(s.Of(s.Width(s.Fill), s.FontSize(13), s.MinHeight(0), s.Background(colWell))).
			OnFocus(func(in bool) {
				if !in {
					c.EndEdit()
					words.Set(now().Text)
				}
			}))

		// Compact timing nudge controls: Start and End with -0.1s / +0.1s buttons.
		decLbl := "-" + c.Length(editor.CaptionCueNudge)
		incLbl := "+" + c.Length(editor.CaptionCueNudge)
		nudgeLabelW := max(v.wide(v.t("Start"), 11, s.Regular), v.wide(v.t("End"), 11, s.Regular)) + 4
		nudgeRow := func(label, keyPrefix string, timeFn func() string, onDec, onInc func()) {
			gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.Gap(4), s.MinHeight(24))).Children(func() {
				gui.Text(label).Style(s.Of(small, s.Width(nudgeLabelW), s.NoShrink(true), s.SingleLine(true)))
				v.name(keyPrefix+"-dec", gui.Button(decLbl).Label(label+" "+decLbl).
					Style(s.Of(tiny, mono, s.Padding(3, 5), s.NoShrink(true), s.SingleLine(true))).
					OnClick(onDec))
				gui.Text(timeFn).Style(s.Of(mono, s.FontSize(11), s.Width(0), s.Grow(1), s.TextAlign(s.Center), s.SingleLine(true)))
				v.name(keyPrefix+"-inc", gui.Button(incLbl).Label(label+" "+incLbl).
					Style(s.Of(tiny, mono, s.Padding(3, 5), s.NoShrink(true), s.SingleLine(true))).
					OnClick(onInc))
			})
		}
		nudgeRow(v.t("Start"), "cue-start", func() string {
			_, cl := v.selectedClip()
			return editor.FormatTime(cl.Start)
		}, func() { c.NudgeCueStart(id, -editor.CaptionCueNudge) }, func() { c.NudgeCueStart(id, editor.CaptionCueNudge) })
		nudgeRow(v.t("End"), "cue-end", func() string {
			_, cl := v.selectedClip()
			return editor.FormatTime(cl.End())
		}, func() { c.NudgeCueEnd(id, -editor.CaptionCueNudge) }, func() { c.NudgeCueEnd(id, editor.CaptionCueNudge) })

		// Quick cue authoring actions: Split, + Next, Delete.
		actLabels := []string{v.t("Split"), v.t("+ Next"), v.t("Delete")}
		eachAct, _ := v.needs(11, actLabels)
		gui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
			v.name("cue-split", gui.Button(actLabels[0]).Label(v.t("Split caption")).
				Tooltip(v.t("Split this caption into two cues")).
				Style(s.Of(tiny, s.Padding(4, 2), s.Width(0), s.Grow(eachAct[0]), s.SingleLine(true))).
				OnClick(func() { c.SplitCaption(id) }))
			v.name("cue-next", gui.Button(actLabels[1]).Label(v.t("Add next caption")).
				Tooltip(v.t("Add a new caption right after this one")).
				Style(s.Of(tiny, s.Padding(4, 2), s.Width(0), s.Grow(eachAct[1]), s.SingleLine(true))).
				OnClick(func() { c.AddNextCaption(id) }))
			v.name("cue-delete", gui.Button(actLabels[2]).Label(v.t("Delete caption")).
				Tooltip(v.t("Delete this caption")).
				Style(s.Of(tiny, s.Padding(4, 2), s.Width(0), s.Grow(eachAct[2]), s.SingleLine(true))).
				OnClick(func() { c.DeleteClip(id) }))
		})
	})
}

// inspectText is the inspector of a text overlay, in four parts: a preset to
// begin from, the words, the style (size, place, colour, backdrop) and the
// fades. Each control changes the project as the user moves it, and follows
// the project when undo, redo or a drag change the clip underneath.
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

	// The parts of a text's inspector stand closer than those of the other
	// inspectors', so that more of it is in view without scrolling.
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() { v.inspectTextParts(now, overlay, look, first, chosen) })
}

// inspectTextParts is what inspectText shows: the preset, the words, the
// style and the fades.
func (v *view) inspectTextParts(now func() timeline.Overlay, overlay func() timeline.Overlay, look func() editor.TextLook, first timeline.Overlay, chosen editor.TextLook) {
	c := v.c
	legend(v.t("Preset"))
	presets := editor.TextPresets()
	tips := []string{
		v.t("A large centered headline; a second line is its subtitle"),
		v.t("A name at the bottom left on a bar; a second line is its role"),
		v.t("A subtitle bar at the bottom center"),
	}
	for i, n := range presets {
		presets[i] = v.t(n)
	}
	each, _ := v.needs(11, presets)
	gui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
		for i, n := range presets {
			v.name("text-preset-"+strconv.Itoa(i), gui.Button(n).Label(n).Tooltip(tips[i]).
				Style(s.Of(tiny, s.Padding(4, 2), s.Width(0), s.Grow(each[i]), s.SingleLine(true))).
				OnClick(func() { c.ApplyTextPreset(i) }))
		}
	})

	legendWith(v.t("Text"), v.whenIs)
	words := gui.NewSignal(first.Text)
	gui.Watch(func() string { return overlay().Text }, func(now, _ string) { words.Set(now) })
	v.name("text-words", gui.TextArea(words).Placeholder(v.t(editor.DefaultText)).MaxLength(1000).Lines(1, 4).
		OnChange(func() { c.SetText(words.Peek()) }).
		Label(v.t("Overlay text")).Style(s.Of(s.Width(s.Fill), s.FontSize(13), s.MinHeight(0))).
		OnFocus(func(in bool) {
			if !in { // the typing is one step of history, and blank words are not kept
				c.EndEdit()
				words.Set(now().Text)
			}
		}))

	v.inspectOverlayStyle(now, overlay, look, first, chosen)
}

// inspectOverlayStyle draws the shared Style (size, position, alignment,
// color, backdrop) and Fades controls for both text and caption overlays.
func (v *view) inspectOverlayStyle(now func() timeline.Overlay, overlay func() timeline.Overlay, look func() editor.TextLook, first timeline.Overlay, chosen editor.TextLook) {
	c := v.c
	legend(v.t("Style"))
	size := gui.NewSignal(first.Size * 100)
	gui.Watch(func() float64 { return overlay().Size * 100 }, func(x, _ float64) { size.Set(x) })
	v.field(v.t("Size"), func() {
		slider(size, timeline.MinTextSize*100, timeline.MaxTextSize*100, timeline.TextSizeStep*100).Label(v.t("Text size")).
			Style(s.Of(s.Width(0), s.Grow(1))).
			OnChange(func() {
				c.SetTextSize(size.Peek() / 100)
				size.Set(now().Size * 100) // what the project took
			}).
			OnPress(v.hold).
			OnFocus(func(in bool) {
				if !in {
					c.EndEdit()
				}
			})
		gui.Text(func() string { return fmt.Sprintf("%.1f%%", size.Get()) }).
			Style(s.Of(small, mono, s.Width(38), s.TextAlign(s.End), s.NoShrink(true)))
	})

	words3 := func(names []string) []string {
		out := make([]string, len(names))
		for i, n := range names {
			out[i] = v.t(n)
		}
		return out
	}
	row := gui.NewSignal(chosen.Row)
	gui.Watch(func() int { return look().Row }, func(i, _ int) { row.Set(i) })
	v.nameAll("text-row-", v.choice(v.t("Position"), v.t("Text position"), row, words3(editor.TextRows()), func() {
		c.SetTextRow(row.Peek())
		row.Set(editor.LookOf(now()).Row)
	}), 3)
	column := gui.NewSignal(chosen.Column)
	gui.Watch(func() int { return look().Column }, func(i, _ int) { column.Set(i) })
	v.nameAll("text-column-", v.choice(v.t("Align"), v.t("Text alignment"), column, words3(editor.TextColumns()), func() {
		c.SetTextColumn(column.Peek())
		column.Set(editor.LookOf(now()).Column)
	}), 3)

	colour := gui.NewSignal(chosen.Color)
	gui.Watch(func() int { return look().Color }, func(i, _ int) { colour.Set(i) })
	v.field(v.t("Color"), func() {
		swatches := gui.SegmentedBase(colour)
		swatches.Group.Label(v.t("Text color")).Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))).
			OnChange(func() {
				c.SetTextColor(colour.Peek())
				colour.Set(editor.LookOf(now()).Color)
			}).
			Children(func() {
				for i, sw := range editor.TextColors() {
					// The one chosen has a ring around it, in the page's ink.
					name := v.t(sw.Name)
					v.name("text-color-"+strconv.Itoa(i), swatches.Segment().Label(name).Tooltip(name).Style(s.Of(s.Width(24), s.Height(24), s.Radius(12), s.Padding(3),
						s.BorderWidth(2), s.BorderColor(s.Transparent), s.Checked(s.BorderColor(s.Palette.Text)),
						s.Cursor(s.CursorPointer))).Children(func() {
						gui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(7), s.Background(s.Hex(sw.Color)),
							s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong)))
					}))
				}
			})
	})

	plate := gui.NewSignal(chosen.Backdrop)
	gui.Watch(func() int { return look().Backdrop }, func(i, _ int) { plate.Set(i) })
	v.nameAll("text-backdrop-", v.choice(v.t("Backdrop"), v.t("Text backdrop"), plate, words3(editor.TextBackdrops()), func() {
		c.SetTextBackdrop(plate.Peek())
		plate.Set(editor.LookOf(now()).Backdrop)
	}), 4)

	v.fades()
}

// nameAll names the segments of a segmented control by a prefix and their
// index, for the tests that press them.
func (v *view) nameAll(prefix string, ch *gui.ChoiceElement, n int) {
	for i := range n {
		v.name(prefix+strconv.Itoa(i), ch.Choice(i))
	}
}

// ---- mixer ----

// mixerRows is how many rows of the mixer show without scrolling. The
// names of its tracks have a column between mixerNameMin and mixerNameMax
// wide.
const (
	mixerRows    = 8
	mixerNameMin = 30
	mixerNameMax = 84
)

// mixerKey changes when the tracks the mixer has a row for change.
func (v *view) mixerKey() string {
	v.projectRev.Get()
	var b strings.Builder
	for _, t := range v.c.Project().Tracks {
		if !t.Kind.Overlay() {
			fmt.Fprintf(&b, "%s\x00%s\x01", t.ID, v.c.TrackLabel(v.c.Project(), t.ID))
		}
	}
	return b.String()
}

// mixTab has the volume, the solo and the mute of every track that sounds:
// the video tracks, for the sound of their clips, and the audio and music
// tracks. More tracks than it has room for scroll. Under them are the
// buttons that add a track.
func (v *view) mixTab() {
	const rowH, rowGap = 26, 6
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		legend(v.t("Audio mixer"))
		gui.DynamicOn(v.mixerKey, func(string) {
			var rows []timeline.Track
			for _, t := range v.c.Project().Tracks {
				if !t.Kind.Overlay() {
					rows = append(rows, t)
				}
			}
			// The names of the tracks stand in a column as wide as the
			// longest of them needs.
			names := float32(mixerNameMin)
			for _, t := range rows {
				names = max(names, v.wide(v.c.TrackLabel(v.c.Project(), t.ID), trackNameSize, s.Semibold)+2)
			}
			names = min(names, mixerNameMax)
			n := float32(min(len(rows), mixerRows))
			gui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(n*rowH+max(0, n-1)*rowGap))).Children(func() {
				gui.Column().Style(s.Of(s.Gap(rowGap), s.Width(s.Fill))).Children(func() {
					for _, t := range rows {
						v.mixerRow(t, rowH, names)
					}
				})
			})
		})
		legend(v.t("Tracks"))
		c := v.c
		gui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
			add := func(name, word, label, tip string, kind timeline.TrackKind) {
				v.name(name, gui.Button(word).Label(label).Tooltip(tip).
					Style(s.Of(compact, s.Width(0), s.Grow(1), s.Padding(5, 4), s.SingleLine(true))).
					OnClick(func() { c.AddTrack(kind) }))
			}
			add("add-text", v.t("+ Text"), v.t("Add text track"), v.t("Add a text track above the others"), timeline.TrackText)
			add("add-video", v.t("+ Video"), v.t("Add video track"), v.t("Add a video track above the others"), timeline.TrackVideo)
			add("add-audio", v.t("+ Audio"), v.t("Add audio track"), v.t("Add an audio track"), timeline.TrackAudio)
		})
	})
}

// mixerRow is the volume, the solo and the mute of one track, its name in a column
// names wide. The slider and the toggle change the project as the user
// moves them, and follow the project when undo, redo or another project
// change it underneath.
func (v *view) mixerRow(t timeline.Track, height, names float32) {
	c, id := v.c, t.ID
	now := func() timeline.Track {
		tr, _ := c.Project().Track(id)
		return tr
	}
	vol := gui.NewSignal(t.Volume)
	mute := gui.NewSignal(t.Muted)
	solo := gui.NewSignal(t.Solo)
	gui.Watch(func() float64 { v.projectRev.Get(); return now().Volume }, func(x, _ float64) { vol.Set(x) })
	gui.Watch(func() bool { v.projectRev.Get(); return now().Solo }, func(on, _ bool) { solo.Set(on) })
	gui.Watch(func() bool { v.projectRev.Get(); return now().Muted }, func(m, _ bool) { mute.Set(m) })
	name := c.TrackLabel(c.Project(), id)
	gui.Row().Style(s.Of(rowStyle, s.Width(s.Fill), s.Height(height), s.Gap(6))).Children(func() {
		gui.Box().Style(s.Of(s.Width(3), s.Height(12), s.Radius(1.5), s.Background(trackColor(t.Kind)), s.NoShrink(true)))
		gui.Text(name).Style(s.Of(s.FontSize(trackNameSize), s.FontWeight(s.Semibold), s.Width(names), s.NoShrink(true), s.SingleLine(true))).TooltipTruncated()
		slider(vol, 0, maxVolume, volumeStep).Label(v.t("Volume of %s", name)).Style(s.Of(s.Width(0), s.Grow(1), s.Dynamic(func() s.Attr {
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
			OnPress(v.hold).
			OnFocus(func(in bool) {
				if !in {
					c.EndEdit()
				}
			})
		gui.Text(func() string { return fmt.Sprintf("%d%%", int(math.Round(vol.Get()*100))) }).
			Style(s.Of(small, mono, s.Width(34), s.TextAlign(s.End), s.NoShrink(true)))
		v.name("solo:"+id, gui.Toggle(solo, "").Label(v.t("Solo %s", name)).Tooltip(v.t("Solo %s", name)).
			Style(s.Of(tiny, s.Padding(4, 0), s.Width(20), s.NoShrink(true), s.FontWeight(s.Semibold), soloOn)).
			OnChange(func() {
				c.SetSolo(id, solo.Peek())
				solo.Set(now().Solo)
			}).
			Children(func() {
				gui.Text("S").Style(s.Of(s.FontSize(11), s.FontWeight(s.Semibold), s.SingleLine(true), s.Width(s.Fill), s.TextAlign(s.Center)))
			}))
		gui.Toggle(mute, "").Label(v.t("Mute %s", name)).Tooltip(v.t("Mute %s", name)).Style(s.Of(tiny, s.Padding(4, 5), pressedOn)).
			OnChange(func() {
				c.SetMute(id, mute.Peek())
				mute.Set(now().Muted)
			}).
			Children(func() {
				gui.Icon(func() *gui.SVG {
					if mute.Get() {
						return iconQuiet
					}
					return iconSound
				}).Style(s.Of(s.Width(13), s.Height(13)))
			})
	})
}
