package editor

import (
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

func TestControllerTransitions(t *testing.T) {
	c, h, _ := loaded(t)
	v := clips(c, "video-1")
	first, second := v[0], v[1] // a video, then a picture touching it at 10 s
	if c.CanTransition(first) || !c.CanTransition(second) || c.CanTransition(clips(c, "audio-1")[0]) {
		t.Fatal("CanTransition classification mismatch")
	}

	// The right-click menu of the second clip offers a cross-dissolve; the first has nothing to join to.
	g := c.Geometry()
	if got := label(c.Menu(g.X(4*sec), laneMid(1)), MenuTransition); got != "" {
		t.Fatalf("the first clip offers %q", got)
	}
	items := c.Menu(g.X(12*sec), laneMid(1))
	if label(items, MenuTransition) != "Add cross-dissolve" || c.Selected() != second.ID {
		t.Fatalf("menu of the second: %q, selected %q", ids(items), c.Selected())
	}
	if !Choose(items, MenuTransition) {
		t.Fatal("add cross-dissolve")
	}
	if cl := clips(c, "video-1")[1]; cl.Transition != (timeline.Transition{Kind: timeline.TransitionDissolve, Duration: timeline.DefaultTransition}) {
		t.Fatalf("after the menu: %+v", cl.Transition)
	}
	if c.Status() != "Cross-dissolve added (0.5s)." {
		t.Fatalf("status %q", c.Status())
	}
	// At the cut the preview is composed with both pictures.
	c.Seek(10 * sec)
	if f := h.last().Frame; len(f.Videos) != 2 || !f.Videos[1].Aux || f.Videos[1].Alpha != 0.5 {
		t.Fatalf("preview at the cut: %+v", f.Videos)
	}
	// The same line now takes it off again.
	items = c.Menu(g.X(12*sec), laneMid(1))
	if label(items, MenuTransition) != "Remove transition" || !Choose(items, MenuTransition) || !clips(c, "video-1")[1].Transition.IsZero() || c.Status() != "Transition removed." {
		t.Fatalf("remove: %q %q", ids(items), c.Status())
	}

	// The inspector's setter: a dip, of a length, then another length, each one undoable.
	c.SetTransition(second.ID, timeline.Transition{Kind: timeline.TransitionDip, Duration: sec})
	c.SetTransition(second.ID, timeline.Transition{Kind: timeline.TransitionDip, Duration: sec}) // no change, no step
	c.SetTransition(second.ID, timeline.Transition{Kind: timeline.TransitionDip, Duration: 300 * timeline.Millisecond})
	if cl := clips(c, "video-1")[1]; cl.Transition.Duration != 300*timeline.Millisecond || c.Status() != "Dip to black added (0.3s)." {
		t.Fatalf("%+v %q", cl.Transition, c.Status())
	}
	c.Undo()
	if cl := clips(c, "video-1")[1]; cl.Transition != (timeline.Transition{Kind: timeline.TransitionDip, Duration: sec}) {
		t.Fatalf("after undo: %+v", cl.Transition)
	}
	c.Undo()
	if !clips(c, "video-1")[1].Transition.IsZero() {
		t.Fatal("the second undo did not take the transition off")
	}
	c.Redo()
	if clips(c, "video-1")[1].Transition.Kind != timeline.TransitionDip {
		t.Fatal("redo")
	}

	// Moving the clip away leaves nothing to keep it, and it cannot be asked for there.
	c.apply(func(p timeline.Project) (timeline.Project, error) { return p.MoveClip(second.ID, 20*sec) })
	if cl := clips(c, "video-1")[1]; !cl.Transition.IsZero() {
		t.Fatalf("after the move: %+v", cl.Transition)
	}
	c.SetTransition(second.ID, timeline.Transition{Kind: timeline.TransitionDissolve})
	if c.Status() != "A transition needs a clip right before this one." || !clips(c, "video-1")[1].Transition.IsZero() {
		t.Fatalf("status %q", c.Status())
	}
	if label(c.Menu(g.X(22*sec), laneMid(1)), MenuTransition) != "" {
		t.Fatal("a clip with a gap before it offers a transition")
	}
}
