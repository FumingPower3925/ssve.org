package ui

import (
	"image"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	gui "github.com/egoist/mygo/ui"
)

// A clip that touches the one before it has a TRANSITION section in its
// inspector: a kind and a length, each undoable.
func TestTransitionIsSetInTheInspector(t *testing.T) {
	tt, c, _ := window(t, Options{}, video, photo)
	first, second := clips(c, "video-1")[0], clips(c, "video-1")[1]
	if second.Start != first.End() {
		t.Fatalf("the clips do not touch: %+v %+v", first, second)
	}
	c.Select(first.ID)
	tt.Frame()
	if tt.HasExactText("TRANSITION") || tt.HasExactText("Dissolve") {
		t.Fatalf("the first clip, with nothing before it, has a transition: %v", tt.Texts())
	}
	c.Select(second.ID)
	tt.Frame()
	for _, want := range []string{"TRANSITION", "Type", "None", "Dissolve", "Dip to black", "0.3s", "0.5s", "1.0s"} {
		if !tt.HasExactText(want) {
			t.Fatalf("missing %q in the inspector of a joined clip: %v", want, tt.Texts())
		}
	}
	now := func() timeline.Transition { _, cl, _ := c.Project().FindClip(second.ID); return cl.Transition }
	// on says whether an element of that name, of the several there may be
	// (a length is also the note of the legend), is pressed.
	on := func(name string) bool {
		for _, a := range tt.AccessAll() {
			if a.Name == name && a.Checked {
				return true
			}
		}
		return false
	}
	radio := func(name string) bool {
		for _, a := range tt.AccessAll() {
			if a.Role == gui.RoleRadio && a.Name == name {
				return a.Checked
			}
		}
		return false
	}
	if !radio("None") || radio("Dissolve") || radio("Dip to black") {
		t.Fatalf("a clip with a hard cut: none %v, dissolve %v, dip %v", radio("None"), radio("Dissolve"), radio("Dip to black"))
	}
	if err := tt.Click("Dissolve"); err != nil {
		t.Fatal(err)
	}
	if got := now(); got != (timeline.Transition{Kind: timeline.TransitionDissolve, Duration: timeline.DefaultTransition}) || !radio("Dissolve") || radio("None") {
		t.Fatalf("after Dissolve: %+v", got)
	}
	tt.Frame()
	if !tt.HasExactText("0.5s") || !on("0.5s") {
		t.Fatalf("the length of the dissolve: %v", tt.Texts())
	}
	if err := tt.Click("1.0s"); err != nil {
		t.Fatal(err)
	}
	if got := now(); got.Duration != timeline.Second || got.Kind != timeline.TransitionDissolve || !on("1.0s") || on("0.5s") {
		t.Fatalf("after 1.0s: %+v", got)
	}
	if err := tt.Click("Dip to black"); err != nil {
		t.Fatal(err)
	}
	if got := now(); got != (timeline.Transition{Kind: timeline.TransitionDip, Duration: timeline.Second}) || !radio("Dip to black") {
		t.Fatalf("after Dip to black: %+v", got)
	}
	c.Undo()
	tt.Frame()
	if got := now(); got.Kind != timeline.TransitionDissolve || !radio("Dissolve") {
		t.Fatalf("after undo: %+v", got)
	}
	if err := tt.Click("None"); err != nil {
		t.Fatal(err)
	}
	if !now().IsZero() || !radio("None") {
		t.Fatalf("after None: %+v", now())
	}
}

// A transition is marked over its cut on the timeline, and the fades it
// takes the place of are not drawn.
func TestTransitionIsDrawnOverItsCut(t *testing.T) {
	_, c, _ := window(t, Options{}, video, photo)
	first, second := clips(c, "video-1")[0], clips(c, "video-1")[1]
	c.Select("")
	v := painter(c)
	render := func() *image.RGBA { return gui.RenderDraw(1200, int(editor.Height(4)), 1, v.paintTimeline) }
	g := c.Geometry()
	x := int(g.X(first.End()))
	mid := int(editor.LaneY(laneVideo) + editor.LaneH/2)
	before := render()
	c.SetTransition(second.ID, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: timeline.Second})
	bowtie := render()
	// The mark is a light outline and a dark fill over the two clips, at the cut.
	changed := 0
	for dx := -int(g.Width(500 * timeline.Millisecond)); dx <= int(g.Width(500*timeline.Millisecond)); dx++ {
		if before.RGBAAt(x+dx, mid) != bowtie.RGBAAt(x+dx, mid) {
			changed++
		}
	}
	if changed < 3 {
		t.Fatalf("a dissolve leaves %d pixels of the lane's middle changed", changed)
	}
	// Far from the cut nothing changed.
	if before.RGBAAt(x-int(g.Width(3*timeline.Second)), mid) != bowtie.RGBAAt(x-int(g.Width(3*timeline.Second)), mid) {
		t.Error("the mark reaches far from the cut")
	}
	c.SetTransition(second.ID, timeline.Transition{Kind: timeline.TransitionDip, Duration: timeline.Second})
	diamond := render()
	same := true
	for dx := -int(g.Width(500 * timeline.Millisecond)); dx <= int(g.Width(500*timeline.Millisecond)) && same; dx++ {
		for dy := -10; dy <= 10; dy++ {
			if bowtie.RGBAAt(x+dx, mid+dy) != diamond.RGBAAt(x+dx, mid+dy) {
				same = false
				break
			}
		}
	}
	if same {
		t.Error("a dip to black is marked as a dissolve is")
	}
}
