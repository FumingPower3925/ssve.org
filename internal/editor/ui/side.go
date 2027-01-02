package ui

import (
	"strconv"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// The tabs of the panel on the right.
const (
	sideClip = iota
	sideCaptions
	sideMix
)

// sideNames are the names the parts of the tabs have, to be forgotten when
// a tab goes: the parts of the tab that is made anew are named again.
var sideNames = []string{"format-", "transform-", "color-", "speed-", "gain-", "transition-", "text-", "captions-", "cue-", "solo:", "add-", "track-rename-"}

// side is the panel on the right, in the room of width: three tabs (the
// clip, the captions, the mix) and what the one that shows holds. A press
// on a clip brings up the tab that is about it.
func (v *view) side(width float32) {
	gui.Column().Style(s.Of(s.Width(width), s.Height(s.Fill), s.NoShrink(true), s.Background(colSeam), s.Gap(gap))).Children(func() {
		gui.Row().Style(s.Of(bar, s.Width(s.Fill), s.Height(headH), s.Padding(0))).Children(func() {
			tabs := gui.Tabs(v.sideTab, v.t("Clip"), v.t("Captions"), v.t("Mix")).FillEqually()
			tabs.Label(v.t("Inspector")).Style(s.Of(s.Gap(0), s.Height(s.Fill)))
			for i, name := range []string{"tab-clip", "tab-captions", "tab-mix"} {
				v.name(name, tabs.Choice(i))
				tabs.Choice(i).Style(s.Of(s.Radius(0), s.Padding(0, 6), s.Justify(s.Center), s.FontSize(12.5)))
			}
		})
		// What is selected decides the tab: a caption brings up the cues,
		// any other clip its inspector.
		gui.Watch(func() string { v.selectionSig.Get(); return v.c.Selected() }, func(now, _ string) {
			// the view is made anew with a language, and keeps its tab
			if now == "" {
				v.sideFor = ""
				return
			}
			if now != v.sideFor {
				v.bringUp(now)
			}
		})
		gui.DynamicOn(func() int { return v.sideTab.Get() }, func(tab int) {
			for _, prefix := range sideNames {
				v.unname(prefix)
			}
			switch tab {
			case sideCaptions:
				v.captionsTab()
			case sideMix:
				v.scrolled(v.mixTab)
			default:
				v.inspector(s.Of(s.Height(0), s.Grow(1)))
			}
		})
	})
}

// bringUp shows the tab that is about a clip: the cues for a caption, the
// inspector for any other.
func (v *view) bringUp(id string) {
	v.sideFor = id
	if tr, _, ok := v.c.Project().FindClip(id); ok && tr.Kind == timeline.TrackCaption {
		v.sideTab.Set(sideCaptions)
	} else if ok {
		v.sideTab.Set(sideClip)
	}
}

// scrolled puts what a tab holds in a panel of its own that scrolls.
func (v *view) scrolled(body func()) {
	gui.ScrollView().Style(s.Of(panel, s.Padding(0), s.Width(s.Fill), s.Height(0), s.Grow(1))).Children(func() {
		gui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(panelPad), s.Gap(6))).Children(body)
	})
}

// captionsTab is the captions of the film in one place: what makes them (a
// new one at the playhead, the recognizer, a subtitle file), the editor of the
// cue that is selected, and the list of all the cues.
func (v *view) captionsTab() {
	c := v.c
	v.scrolled(func() {
		legendWith(v.t("Captions"), func() string {
			v.projectRev.Get()
			if n := c.CaptionCount(); n > 0 {
				return strconv.Itoa(n)
			}
			return ""
		})
		v.name("captions-add", gui.Button(v.t("+ Add caption")).Label(v.t("Add caption")).
			Tooltip(v.t("Add a caption at the playhead (Shift+C)")).
			Style(s.Of(tiny, s.Width(s.Fill), s.Padding(4, 8), s.FontWeight(s.Semibold))).
			OnClick(c.AddCaption))
		v.captionsIO()
		gui.DynamicOn(func() string {
			v.selectionSig.Get()
			v.projectRev.Get()
			if tr, cl, ok := c.Project().FindClip(c.Selected()); ok && tr.Kind == timeline.TrackCaption && cl.Overlay != nil {
				return "cue\x00" + cl.ID
			}
			return ""
		}, func(cue string) {
			v.unname("text-words")
			v.unname("cue-start")
			v.unname("cue-end")
			v.unname("cue-split")
			v.unname("cue-next")
			v.unname("cue-delete")
			if strings.HasPrefix(cue, "cue") {
				v.cueEditor()
			}
		})
		v.captionsCueList(6)
	})
}
