package editor

import (
	"math"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// A film of 40 s in a timeline that is 1000 units wide beside its headers:
// 25 units to the second shows 40 s whole, 100 shows a quarter of it.
func overviewFilm(t *testing.T) *Controller {
	t.Helper()
	c, _, _ := fresh(t)
	c.ImportAssets([]Media{talkMP3})           // 20 s of sound, on the audio track
	c.AddToTimeline("a1", timeline.TrackAudio) // 20 s more, after the first
	if d := c.Project().Duration(); d != 40*sec {
		t.Fatalf("the film lasts %v, want 40 s", d)
	}
	c.SetViewport(HeaderW + 1000)
	return c
}

func within(a, b, tol float32) bool { return float32(math.Abs(float64(a-b))) <= tol }

func TestOverviewExtentIsTheWholeFilm(t *testing.T) {
	c, _, _ := fresh(t)
	if got := OverviewExtent(c.Project()); got != OverviewMin {
		t.Errorf("an empty film has an extent of %v, want %v", got, OverviewMin)
	}
	c = overviewFilm(t)
	o := c.Overview()
	if o.Extent != 40*sec || o.X0 != HeaderW || o.W != 1000 {
		t.Errorf("overview = %+v, want 40 s across 1000 units from %d", o, HeaderW)
	}
	// Before the timeline has said how wide it is drawn, there is no strip.
	c2, _, _ := fresh(t)
	if o := c2.Overview(); o.W != 0 || o.Hit(HeaderW+5) != OverviewNone {
		t.Errorf("an undrawn timeline has a strip: %+v", o)
	}
}

func TestOverviewMapsTimeToUnitsAndBack(t *testing.T) {
	o := Overview{X0: 140, W: 1000, Extent: 40 * sec}
	for _, tc := range []struct {
		t timeline.Us
		x float32
	}{{0, 140}, {10 * sec, 390}, {20 * sec, 640}, {40 * sec, 1140}} {
		if got := o.X(tc.t); !within(got, tc.x, 0.001) {
			t.Errorf("X(%v) = %v, want %v", tc.t, got, tc.x)
		}
		if got := o.TimeAt(tc.x); got < tc.t-1000 || got > tc.t+1000 {
			t.Errorf("T(%v) = %v, want %v", tc.x, got, tc.t)
		}
	}
	// Off the strip, the time is the nearest end of the film.
	if got := o.TimeAt(-50); got != 0 {
		t.Errorf("T(-50) = %v", got)
	}
	if got := o.TimeAt(5000); got != 40*sec {
		t.Errorf("T(5000) = %v", got)
	}
}

func TestOverviewBracketIsTheTimelinesView(t *testing.T) {
	c := overviewFilm(t)
	c.Fit()
	o := c.Overview()
	if x0, x1 := o.Bracket(); !within(x0, 140, 0.01) || !within(x1, 1140, 0.01) {
		t.Errorf("a timeline fitted to the film has a bracket of %v..%v, want the whole strip", x0, x1)
	}
	// Zoomed to show a quarter of the film, the bracket is a quarter of the strip.
	c.ZoomAt(1, HeaderW) // no change
	c.geo.PxPerSec = 100
	c.scrollTo(10 * sec)
	o = c.Overview()
	x0, x1 := o.Bracket()
	if !within(x0, 390, 0.01) || !within(x1, 640, 0.01) {
		t.Errorf("bracket = %v..%v, want 390..640 (10 s to 20 s of 40)", x0, x1)
	}
	// The bracket stays on the strip when the timeline scrolls past the end.
	c.scrollTo(39 * sec)
	x0, x1 = c.Overview().Bracket()
	if x1 != 1140 || x1-x0 < OverviewMinW {
		t.Errorf("bracket past the end = %v..%v", x0, x1)
	}
	// And is never narrower than it can be taken by, however far in the timeline is.
	tiny := Overview{X0: 140, W: 1000, Extent: 40 * sec, Scroll: 5 * sec, Span: 100 * timeline.Millisecond}
	if x0, x1 := tiny.Bracket(); x1-x0 != OverviewMinW {
		t.Errorf("a timeline zoomed right in has a bracket %v wide, want %d", x1-x0, OverviewMinW)
	}
}

func TestOverviewHitsTheStrip(t *testing.T) {
	o := Overview{X0: 140, W: 1000, Extent: 40 * sec, Scroll: 10 * sec, Span: 10 * sec} // bracket 390..640
	for _, tc := range []struct {
		x    float32
		want OverviewHitKind
	}{
		{100, OverviewNone}, {1200, OverviewNone},
		{141, OverviewTrack}, {300, OverviewTrack}, {386, OverviewTrack}, {1100, OverviewTrack},
		{390, OverviewLeft}, {395, OverviewLeft}, {396, OverviewLeft},
		{450, OverviewBody}, {500, OverviewBody}, {620, OverviewBody},
		{634, OverviewRight}, {640, OverviewRight},
	} {
		if got := o.Hit(tc.x); got != tc.want {
			t.Errorf("Hit(%v) = %d, want %d", tc.x, got, tc.want)
		}
	}
	// A bracket too narrow to have edges is all body.
	narrow := Overview{X0: 140, W: 1000, Extent: 40 * sec, Scroll: 10 * sec, Span: 100 * timeline.Millisecond}
	if x0, _ := narrow.Bracket(); narrow.Hit(x0+1) != OverviewBody || narrow.Hit(x0+OverviewMinW-1) != OverviewBody {
		t.Errorf("a narrow bracket has edges")
	}
}

func TestOverviewPressPansTheTimelineAtOnce(t *testing.T) {
	c := overviewFilm(t)
	c.geo.PxPerSec = 100 // shows 10 s of 40
	c.scrollTo(0)
	// A press on the strip at 30 s puts the bracket's middle there.
	c.OverviewPress(c.Overview().X(30 * sec))
	if got, want := c.Geometry().Scroll, 25*sec; math.Abs(float64(got-want)) > 1000 {
		t.Errorf("after a press at 30 s the timeline starts at %v, want %v", got, want)
	}
	if !c.OverviewActive() {
		t.Error("a press on the strip is not a drag")
	}
	// Dragging on carries it along.
	c.OverviewMove(c.Overview().X(20 * sec))
	if got, want := c.Geometry().Scroll, 15*sec; math.Abs(float64(got-want)) > 1000 {
		t.Errorf("after a drag to 20 s the timeline starts at %v, want %v", got, want)
	}
	c.OverviewRelease()
	if c.OverviewActive() {
		t.Error("the drag goes on after the release")
	}
	c.OverviewMove(0) // a move with no press does nothing
	if got := c.Geometry().Scroll; math.Abs(float64(got-15*sec)) > 1000 {
		t.Errorf("a move with no press scrolled to %v", got)
	}
	// A press off the strip is nothing.
	c.OverviewPress(10)
	if c.OverviewActive() {
		t.Error("a press beside the strip took hold")
	}
	// The timeline never scrolls to before the film.
	c.OverviewPress(c.Overview().X(1 * sec))
	if c.Geometry().Scroll != 0 {
		t.Errorf("a press near the start scrolled to %v", c.Geometry().Scroll)
	}
	c.OverviewRelease()
}

func TestOverviewDraggingTheBracketKeepsTheGrab(t *testing.T) {
	c := overviewFilm(t)
	c.geo.PxPerSec = 100
	c.scrollTo(10 * sec) // bracket 390..640
	o := c.Overview()
	c.OverviewPress(o.X(12 * sec)) // 2 s inside the bracket
	c.OverviewMove(o.X(22 * sec))  // moved 10 s on
	if got, want := c.Geometry().Scroll, 20*sec; math.Abs(float64(got-want)) > 1000 {
		t.Errorf("a drag of the body moved the timeline to %v, want %v", got, want)
	}
	if got := c.Geometry().PxPerSec; got != 100 {
		t.Errorf("panning changed the zoom to %v", got)
	}
	c.OverviewRelease()
}

func TestOverviewEdgesZoomTheTimeline(t *testing.T) {
	c := overviewFilm(t)
	c.geo.PxPerSec = 100
	c.scrollTo(10 * sec) // shows 10 s..20 s; bracket 390..640
	o := c.Overview()

	// Dragging the right edge out to 30 s keeps the left edge at 10 s and shows 20 s.
	c.OverviewPress(o.X(20*sec) - 1)
	if c.ov.kind != OverviewRight {
		t.Fatalf("a press at the right edge took %d", c.ov.kind)
	}
	c.OverviewMove(o.X(30 * sec))
	if g := c.Geometry(); math.Abs(float64(g.Scroll-10*sec)) > 1000 || !within(g.PxPerSec, 50, 0.01) {
		t.Errorf("right edge dragged to 30 s: scroll %v, zoom %v; want 10 s and 50", g.Scroll, g.PxPerSec)
	}
	c.OverviewRelease()

	// Dragging the left edge in to 15 s keeps the right edge at 30 s and shows 15 s.
	o = c.Overview()
	c.OverviewPress(o.X(10 * sec))
	if c.ov.kind != OverviewLeft {
		t.Fatalf("a press at the left edge took %d", c.ov.kind)
	}
	c.OverviewMove(o.X(15 * sec))
	g := c.Geometry()
	if math.Abs(float64(g.Scroll-15*sec)) > 1000 || !within(g.PxPerSec, 1000.0/15, 0.01) {
		t.Errorf("left edge dragged to 15 s: scroll %v, zoom %v; want 15 s and %v", g.Scroll, g.PxPerSec, 1000.0/15)
	}
	if right := g.Scroll + g.Span(1000); math.Abs(float64(right-30*sec)) > 2000 {
		t.Errorf("the right edge moved to %v, want 30 s", right)
	}
	// The zoom stays where the editor's zoom reaches.
	c.OverviewMove(o.X(30 * sec)) // to the right edge: a span of nothing
	if got := c.Geometry().PxPerSec; got != MaxZoom {
		t.Errorf("zoom = %v, want the greatest, %d", got, MaxZoom)
	}
	c.OverviewMove(0) // far to the left, past the film's start
	if got := c.Geometry().PxPerSec; got < MinZoom || got > MaxZoom {
		t.Errorf("zoom = %v is not one the editor reaches", got)
	}
	c.OverviewRelease()
}

func TestOverviewFollowsTheTimeline(t *testing.T) {
	c := overviewFilm(t)
	c.Fit()
	whole := c.Overview()
	c.Zoom(4)
	zoomed := c.Overview()
	if zoomed.Span >= whole.Span {
		t.Errorf("zooming in did not narrow the bracket: %v then %v", whole.Span, zoomed.Span)
	}
	c.ScrollBy(200)
	if moved := c.Overview(); moved.Scroll <= zoomed.Scroll {
		t.Errorf("scrolling on did not move the bracket: %v then %v", zoomed.Scroll, moved.Scroll)
	}
	before := c.Overview()
	c.Fit()
	if after := c.Overview(); after.Scroll != 0 || after.Span <= before.Span {
		t.Errorf("Fit left the bracket at %v for %v", after.Scroll, after.Span)
	}
}

func TestGuidesAreTheHostsToDraw(t *testing.T) {
	c, h, _ := fresh(t)
	gh := &guidesHost{fakeHost: h}
	c.host = gh
	if c.Guides() {
		t.Error("the guides are on in a new editor")
	}
	c.SetGuides(true)
	c.SetGuides(true) // no second call for no change
	if !c.Guides() || len(gh.guides) != 1 || !gh.guides[0] {
		t.Errorf("guides on: %v, host told %v", c.Guides(), gh.guides)
	}
	c.SetGuides(false)
	if c.Guides() || len(gh.guides) != 2 || gh.guides[1] {
		t.Errorf("guides off: %v, host told %v", c.Guides(), gh.guides)
	}
	// A host that does not draw them is not asked.
	c2, _, _ := fresh(t)
	c2.SetGuides(true)
	if !c2.Guides() {
		t.Error("a host without guides refused them")
	}
}

type guidesHost struct {
	*fakeHost
	guides []bool
}

func (g *guidesHost) Guides(on bool) { g.guides = append(g.guides, on) }

func TestLevelFollowsTheSoundUnderThePlayhead(t *testing.T) {
	c, _, _ := fresh(t)
	c.ImportAssets([]Media{talkMP3}) // 20 s of talk, on the audio track
	if got := c.Level(); got != 0 {
		t.Errorf("level with no waveform known = %v", got)
	}
	// A waveform that is quiet for a second, then loud.
	peaks := make([]byte, 40)
	for i := range peaks {
		peaks[i] = 25
		if i >= 20 {
			peaks[i] = 200
		}
	}
	c.SetWaveform("a1", peaks, 20)
	c.Seek(500 * timeline.Millisecond)
	quiet := c.Level()
	c.Seek(1500 * timeline.Millisecond)
	loud := c.Level()
	if !(quiet > 0 && loud > quiet && loud <= 1) {
		t.Errorf("level = %v then %v, want quiet < loud <= 1", quiet, loud)
	}
	// A muted track is not heard, so it shows no level.
	c.SetMute("audio-1", true)
	if got := c.Level(); got != 0 {
		t.Errorf("level of a muted track = %v", got)
	}
	// Nor is there any level past the end of the film.
	c.SetMute("audio-1", false)
	c.Seek(10 * 60 * sec)
	if got := c.Level(); got > 1 {
		t.Errorf("level past the end = %v", got)
	}
}
