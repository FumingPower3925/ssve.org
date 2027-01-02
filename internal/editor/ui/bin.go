package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// The tabs of the bin on the left, each a key of its icon rail.
const (
	binMedia = iota
	binTitles
	binCaptions
	binAudio
	binTabs
)

// keyToggle is a key of a rail that is down while it is the tab that shows
// or the tool in hand: a click sets it, and a key that is down stays down.
func keyToggle(on *gui.Signal[bool], label, tip string, look s.Attr, set func(), mark func()) gui.Element {
	return gui.Toggle(on, "").Label(label).Tooltip(tip).Style(s.Of(look, pressedOn)).
		OnChange(set).
		Children(mark)
}

// bin is the bin on the left: a slim rail of icons that picks what it
// holds, and what it holds, in the room of width.
func (v *view) bin(width float32) {
	gui.Row().Style(s.Of(s.Width(rail+gap+width), s.Height(s.Fill), s.NoShrink(true), s.Background(colSeam), s.Gap(gap))).Children(func() {
		v.binRail()
		gui.Column().Style(s.Of(panel, s.Width(width), s.Height(s.Fill))).Children(func() {
			gui.DynamicOn(func() int { return v.binTab.Get() }, func(tab int) {
				v.unname("search")
				v.unname("filter-")
				v.unname("card:")
				v.unname("add:")
				v.unname("bin-")
				switch tab {
				case binTitles:
					v.titlesTab()
				case binCaptions:
					v.binCaptionsTab()
				case binAudio:
					v.audioTab()
				default:
					v.mediaTab()
				}
			})
		})
	})
}

// binRail is the column of four icon keys, 36 wide, that picks the tab of the bin.
func (v *view) binRail() {
	gui.Column().Style(s.Of(s.Width(rail), s.Height(s.Fill), s.NoShrink(true), s.Background(colRaised), s.Padding(6, 4), s.Gap(4), s.Align(s.Center))).Children(func() {
		for _, k := range []struct {
			tab  int
			name string
			mark *gui.SVG
			word string
		}{
			{binMedia, "rail-media", iconMedia, v.t("Media")},
			{binTitles, "rail-titles", iconTitle, v.t("Titles")},
			{binCaptions, "rail-captions", iconCaptions, v.t("Captions")},
			{binAudio, "rail-audio", iconWave, v.t("Audio")},
		} {
			on := gui.NewSignal(v.binTab.Peek() == k.tab)
			gui.Watch(func() bool { return v.binTab.Get() == k.tab }, func(now, _ bool) { on.Set(now) })
			word := k.word
			v.name(k.name, keyToggle(on, word, word, s.Of(s.Width(rail-8), s.Height(rail-8), s.Padding(0), s.Justify(s.Center), s.Align(s.Center)),
				func() {
					v.binTab.Set(k.tab)
					on.Set(true) // a key that is down stays down
				},
				func() { gui.Icon(k.mark).Style(s.Of(s.Width(16), s.Height(16))) }))
		}
	})
}

// heading of a tab of the bin: its name, and what it holds in small type.
func (v *view) binHeading(name string, note func() string) {
	gui.Row().Style(rowStyle).Children(func() {
		gui.Text(caps(name)).Style(heading)
		if note != nil {
			gui.Text(note).Style(s.Of(small, mono, s.SingleLine(true)))
		}
		gui.Spacer()
	})
}

// titlesTab adds a title, a lower third or a caption line with one click, at
// the playhead; each is then changed in the panel on the right.
func (v *view) titlesTab() {
	c := v.c
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8))).Children(func() {
		v.binHeading(v.t("Titles"), nil)
		gui.Text(v.t("A text is added at the playhead. Change its words and its look in the Inspector.")).Style(s.Of(muted, s.LineHeight(1.5)))
		for i, n := range editor.TextPresets() {
			key := "bin-title-" + strconv.Itoa(i)
			v.name(key, gui.Button("").Label(v.t("Add %s", v.t(n))).Tooltip(v.t("Add a text at the playhead")).
				Style(s.Of(compact, s.Width(s.Fill), s.Padding(7, 10), s.Gap(8), s.Justify(s.Start), s.Background(colRaised))).
				OnClick(func() { c.AddPreset(i) }).
				Children(func() {
					gui.Icon(iconTitle).Style(s.Of(s.Width(14), s.Height(14), s.NoShrink(true)))
					gui.Text(v.t(n)).Style(s.Of(s.FontWeight(s.Semibold), s.SingleLine(true)))
				}))
		}
		gui.Box().Style(hairline)
		v.name("bin-add-text", gui.Button(v.t("Add text")).Style(s.Of(compact, s.Width(s.Fill), s.Padding(6, 10), s.Justify(s.Start))).OnClick(func() { _ = c.Command(editor.CmdAddText) }))
	})
}

// binCaptionsTab has the ways of making captions in one place and how many
// there are: the cue list itself is proofread in the Captions tab on the right.
func (v *view) binCaptionsTab() {
	c := v.c
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8))).Children(func() {
		v.binHeading(v.t("Captions"), func() string {
			v.projectRev.Get()
			if n := c.CaptionCount(); n > 0 {
				return strconv.Itoa(n)
			}
			return ""
		})
		v.name("bin-captions-auto", gui.Button(v.t("Auto-caption speech…")).Label(v.t("Auto-caption speech…")).
			Tooltip(v.t("Recognize the speech of the film on this device and caption it")).
			Style(s.Of(compact, s.Width(s.Fill), s.Padding(7, 10), s.Justify(s.Start), s.Background(colRaised), s.FontWeight(s.Semibold))).
			OnClick(c.AutoCaption))
		v.name("bin-captions-add", gui.Button(v.t("+ Add caption")).Label(v.t("Add caption")).
			Tooltip(v.t("Add a caption at the playhead (Shift+C)")).
			Style(s.Of(compact, s.Width(s.Fill), s.Padding(7, 10), s.Justify(s.Start))).
			OnClick(c.AddCaption))
		v.name("bin-captions-import", gui.Button(v.t("Import .srt / .vtt")).Label(v.t("Import .srt / .vtt")).
			Style(s.Of(compact, s.Width(s.Fill), s.Padding(7, 10), s.Justify(s.Start))).
			OnClick(c.OpenSubtitles))
		gui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
			v.name("bin-captions-srt", gui.Button(v.t("Export .srt")).Label(v.t("Export .srt")).
				Style(s.Of(compact, s.Width(0), s.Grow(1), s.Padding(6, 4), s.SingleLine(true))).
				OnClick(func() { _ = c.Command(editor.CmdExportSRT) }))
			v.name("bin-captions-vtt", gui.Button(v.t("Export .vtt")).Label(v.t("Export .vtt")).
				Style(s.Of(compact, s.Width(0), s.Grow(1), s.Padding(6, 4), s.SingleLine(true))).
				OnClick(func() { _ = c.Command(editor.CmdExportVTT) }))
		})
		gui.Box().Style(hairline)
		gui.Text(func() string {
			v.projectRev.Get()
			if c.CaptionCount() > 0 {
				return "" // the heading counts them, and the Inspector lists them
			}
			return v.t("No captions yet. Add one, import a subtitle file, or auto-caption the speech.")
		}).Style(s.Of(muted, s.LineHeight(1.5)))
	})
}

// audioTab records a voice-over and lists the sounds of the project: what
// the Audio filter of the media list would show, each to be added to an
// audio or a music track.
func (v *view) audioTab() {
	c := v.c
	gui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8))).Children(func() {
		v.binHeading(v.t("Audio"), nil)
		v.name("bin-record", gui.Button("").Label(v.t("Record voice")).
			Tooltip(v.t("Record a voice-over from the microphone, at the playhead")).
			Style(s.Of(compact, s.Width(s.Fill), s.Padding(7, 10), s.Gap(8), s.Justify(s.Start), s.Background(colRaised))).
			OnClick(c.RecordVoice).
			Children(func() {
				gui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true), s.Background(colHead)))
				gui.Text(func() string {
					v.transportSig.Get()
					v.statusSig.Get()
					if c.Recording() {
						return v.t("Stop") + " " + editor.FormatRuler(c.VoiceElapsed(), timeline.Second)
					}
					return v.t("Record voice")
				}).Style(s.Of(s.FontWeight(s.Semibold), s.SingleLine(true)))
			}))
		gui.Box().Style(hairline)
		gui.ScrollView().Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))).Children(func() {
			gui.DynamicOn(v.audioKey, func(string) {
				v.unname("bin-card:")
				var sounds []timeline.Asset
				for _, a := range c.Project().Assets {
					if a.Kind == timeline.AssetAudio {
						sounds = append(sounds, a)
					}
				}
				if len(sounds) == 0 {
					gui.Text(v.t("No sound yet. Record a voice-over, or open an audio file.")).Style(s.Of(muted, s.LineHeight(1.5)))
					return
				}
				gui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
					for _, a := range sounds {
						v.soundRow(a)
					}
				})
			})
		})
	})
}

// soundRow is one sound of the Audio tab: its picture, its name and length,
// and the one button that puts it on the track it goes to.
func (v *view) soundRow(a timeline.Asset) {
	c := v.c
	kind, word := timeline.TrackAudio, v.t("+ Audio")
	if a.Music {
		kind, word = timeline.TrackMusic, v.t("+ Music")
	}
	row := gui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(6), s.Radius(2), s.Align(s.Center),
		s.Background(colWell), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.BorderColor(s.Palette.BorderStrong))))
	row.Drag(dragged{asset: a.ID})
	row.Children(func() {
		v.thumb(a)
		gui.Column().Style(s.Of(s.Width(0), s.Grow(1), s.Gap(3))).Children(func() {
			gui.Text(a.Name).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true), s.Width(s.Fill))).TooltipTruncated()
			gui.Text(v.assetMeta(a)).Style(s.Of(small, mono, s.FontSize(10.5), s.SingleLine(true)))
		})
		v.name("bin-card:"+a.ID, gui.Button(word).Label(v.t("Add %s to the timeline: %s", a.Name, word)).
			Style(s.Of(tiny, s.FontWeight(s.Semibold), s.NoShrink(true))).
			OnClick(func() { c.AddToTimeline(a.ID, kind) }))
	})
}

// audioKey changes when the list of sounds of the Audio tab must be made
// anew. It follows the sounds of the project, whatever the Media tab lists.
func (v *view) audioKey() string {
	v.projectRev.Get()
	v.mediaSig.Get()
	v.listSig.Get() // a waveform came
	var b strings.Builder
	for _, a := range v.c.Project().Assets {
		if a.Kind == timeline.AssetAudio {
			fmt.Fprintf(&b, "%s\x00%s\x00%d\x00%t\x00%t\x01", a.ID, a.Name, a.Duration, a.Music, v.c.Bound(a.ID))
		}
	}
	return b.String()
}
