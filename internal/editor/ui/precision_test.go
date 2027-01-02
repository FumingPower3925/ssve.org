package ui

import (
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// The rail on the left chooses what the bin holds, and remembers it.
func TestRailChoosesTheBin(t *testing.T) {
	tt, c, _ := window(t, Options{}, video)
	for _, name := range []string{"search", "filter-all"} {
		if _, ok := c.State().Places[name]; !ok {
			t.Fatalf("the Media tab does not tell %q", name)
		}
	}
	for _, tc := range []struct {
		rail    string
		heading string
		place   string
		gone    string
	}{
		{"rail-titles", "Titles", "bin-title-0", "search"},
		{"rail-captions", "Captions", "bin-captions-auto", "bin-title-0"},
		{"rail-audio", "Audio", "bin-record", "bin-captions-auto"},
		{"rail-media", "Media", "search", "bin-record"},
	} {
		tt.Frame()
		r, ok := c.State().Places[tc.rail]
		if !ok {
			t.Fatalf("no place for %s", tc.rail)
		}
		tt.ClickAt(gui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Frame()
		places := c.State().Places
		if _, ok := places[tc.place]; !ok {
			t.Errorf("%s: %q is not told: %v", tc.rail, tc.place, tt.Texts())
		}
		if _, ok := places[tc.gone]; ok {
			t.Errorf("%s: %q is still told", tc.rail, tc.gone)
		}
		if !tt.HasExactText(caps(tc.heading)) {
			t.Errorf("%s: the bin has no heading %q: %v", tc.rail, caps(tc.heading), tt.Texts())
		}
	}
	// a title is added at the playhead with one click, as one step of history
	c.Seek(sec)
	before := c.Project().ClipCount()
	r := placeOf(t, tt, c, "rail-titles")
	tt.ClickAt(r)
	tt.Frame()
	tt.ClickAt(placeOf(t, tt, c, "bin-title-1"))
	tt.Frame()
	if got := c.Project().ClipCount(); got != before+1 {
		t.Fatalf("a click on a title left %d clips, from %d", got, before)
	}
	c.Undo()
	if got := c.Project().ClipCount(); got != before {
		t.Fatalf("one undo left %d clips, from %d", got, before)
	}
}

// placeOf is the middle of a place the editor tells.
func placeOf(t *testing.T, tt *gui.Tester, c *editor.Controller, name string) gui.Point {
	t.Helper()
	tt.Frame()
	r, ok := c.State().Places[name]
	if !ok {
		t.Fatalf("no place for %q", name)
	}
	return gui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

// The tabs on the right, and the one a press on a clip brings up.
func TestSideTabs(t *testing.T) {
	tt, c, _ := window(t, Options{Chrome: true}, video)
	c.Select("")
	tt.Frame()
	for _, tc := range []struct {
		tab  string
		want string
	}{
		{"tab-captions", "CAPTIONS"}, {"tab-mix", "AUDIO MIXER"}, {"tab-clip", "Select a clip on the timeline to change it here. Right-click a clip or a track for everything that can be done with it."},
	} {
		tt.ClickAt(placeOf(t, tt, c, tc.tab))
		tt.Frame()
		if !tt.HasExactText(tc.want) && !tt.HasText(tc.want) {
			t.Errorf("%s: %q is not shown: %v", tc.tab, tc.want, tt.Texts())
		}
	}
	// a caption brings up the cues, any other clip its own inspector
	c.Seek(sec)
	tt.Key(gui.Shift, gui.KeyC)
	tt.Frame()
	if _, ok := c.State().Places["cue-next"]; !ok {
		t.Fatalf("a caption does not bring up the cues: %v", tt.Texts())
	}
	c.Select(clips(c, "video-1")[0].ID)
	tt.Frame()
	if _, ok := c.State().Places["cue-next"]; ok {
		t.Fatal("a video clip leaves the cues on show")
	}
	// the tab that was chosen stays while the selection does not change
	tt.ClickAt(placeOf(t, tt, c, "tab-mix"))
	tt.Frame()
	tt.Frame()
	if !tt.HasExactText("AUDIO MIXER") {
		t.Fatalf("the Mix tab did not stay: %v", tt.Texts())
	}
	// but a press on the clip that is selected brings its inspector back (the
	// Captions track is on top now, a lane more)
	tt.ClickAt(timelineAt(t, tt, c, 3*sec, laneVideo+1))
	tt.Frame()
	if tt.HasExactText("AUDIO MIXER") || !tt.HasExactText("CLIP") {
		t.Fatalf("a press on the selected clip left the Mix tab: %v", tt.Texts())
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

// A press on the overview strip, and a drag of its bracket, move the
// timeline's view; a drag of an edge zooms it.
func TestOverviewStrip(t *testing.T) {
	tt, c, _ := window(t, Options{}, video, voice)
	c.Fit()
	c.ZoomAt(4, 0) // a quarter of the film in view
	tt.Frame()
	r, ok := c.State().Places["overview"]
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("the overview is told at %+v", r)
	}
	o := c.Overview()
	if o.W <= 0 || o.Span <= 0 || o.Span >= o.Extent {
		t.Fatalf("the strip is %+v", o)
	}
	at := func(x float32) gui.Point { return gui.Point{X: r.X + x, Y: r.Y + r.H/2} }
	// a press beside the bracket brings the film under it there
	target := o.X0 + o.W*0.75
	tt.ClickAt(at(target))
	tt.Frame()
	after := c.Overview()
	mid := after.Scroll + after.Span/2
	if d := mid - after.TimeAt(target); d > sec/10 || -d > sec/10 {
		t.Fatalf("a press at %v centred the view on %s, and not on %s", target, mid, after.TimeAt(target))
	}
	if after.Span != o.Span {
		t.Fatalf("a press zoomed the view: %s, from %s", after.Span, o.Span)
	}
	// a drag of the bracket moves it, and only it
	x0, x1 := after.Bracket()
	from := (x0 + x1) / 2
	tt.Drag(at(from), at(from-40))
	tt.Frame()
	moved := c.Overview()
	if moved.Scroll >= after.Scroll || moved.Span != after.Span {
		t.Fatalf("a drag of the bracket left the view at %s, %s wide; it was %s, %s wide", moved.Scroll, moved.Span, after.Scroll, after.Span)
	}
	// a drag of the right edge zooms
	_, x1 = moved.Bracket()
	tt.Drag(at(x1), at(x1+30))
	tt.Frame()
	wider := c.Overview()
	if wider.Span <= moved.Span || wider.Scroll != moved.Scroll {
		t.Fatalf("a drag of the right edge left the view at %s, %s wide; it was %s, %s wide", wider.Scroll, wider.Span, moved.Scroll, moved.Span)
	}
	// and the pointer says what it would take hold of
	x0, x1 = wider.Bracket()
	tt.MoveTo(at((x0 + x1) / 2))
	if got := tt.Cursor(); got != s.CursorGrab {
		t.Errorf("over the bracket the pointer is %v", got)
	}
	tt.MoveTo(at(x1))
	if got := tt.Cursor(); got != s.CursorResizeEW {
		t.Errorf("over an edge of the bracket the pointer is %v", got)
	}
	if c.OverviewActive() {
		t.Error("the strip is still held after a drag")
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("signals read where nothing follows them: %v", got)
	}
}

// The overview draws the playhead, and dims what the bracket leaves out.
func TestOverviewPaints(t *testing.T) {
	tt, c, _ := window(t, Options{}, video)
	c.Fit()
	c.ZoomAt(3, 0)
	c.Seek(2 * sec)
	tt.Frame()
	r := c.State().Places["overview"]
	o := c.Overview()
	img := tt.Image()
	px := int(r.X + o.X(2*sec))
	found := false
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		if same(img.RGBAAt(px, y), s.Hex(palette.PlayheadDark)) || same(img.RGBAAt(px, y), s.Hex(palette.PlayheadLight)) {
			found = true
		}
	}
	if !found {
		t.Errorf("no playhead at %d in the overview at %+v", px, r)
	}
}

// The guides are drawn by the page over the preview: the checkbox asks for them.
func TestGuidesCheckbox(t *testing.T) {
	tt, c, _ := window(t, Options{}, video)
	if c.Guides() || tt.Checked("Guides") {
		t.Fatal("guides are on in a new editor")
	}
	if err := tt.Click("Guides"); err != nil || !c.Guides() || !tt.Checked("Guides") {
		t.Fatalf("Guides: %v, %v", err, c.Guides())
	}
	if err := tt.Click("Guides"); err != nil || c.Guides() {
		t.Fatalf("Guides off: %v, %v", err, c.Guides())
	}
}

// Each kind of track is coloured, and the clip colours stay muted.
func TestMutedClipColours(t *testing.T) {
	for _, kind := range timeline.TrackKinds() {
		col := trackColor(kind)
		if col.R > 0x70 || col.G > 0x70 || col.B > 0x70 {
			t.Errorf("%s clips are %v: a loud colour", kind, col)
		}
	}
}
