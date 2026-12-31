package editor

import (
	"slices"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// Swatch is a colour of text on offer.
type Swatch struct {
	Name  string
	Color string // as an overlay holds it: #rrggbb
}

// What the inspector offers for a text overlay: three sizes, three places
// and five colours. A project file may hold other values: they are kept,
// and show as none of these.
var (
	textSizes  = [...]float64{0.05, timeline.DefaultTextSize, 0.12} // of the frame height
	textRows   = [...]float64{0.85, 0.5, 0.15}                      // the centre, down the frame
	textColors = [...]Swatch{{"White", "#ffffff"}, {"Amber", "#fbbf24"}, {"Sky", "#38bdf8"}, {"Mint", "#34d399"}, {"Coral", "#fb7185"}}
)

// TextSizes names the sizes of text on offer, smallest first.
func TextSizes() []string { return []string{"S", "M", "L"} }

// TextPositions names the places for a text on offer.
func TextPositions() []string { return []string{"Bottom", "Center", "Top"} }

// TextColors lists the colours of text on offer.
func TextColors() []Swatch { return slices.Clone(textColors[:]) }

// TextLook is how a text overlay looks, in the choices on offer: for each,
// its index, or -1 when the overlay has a value that is none of them.
type TextLook struct {
	Size, Position, Color int
	Backdrop              bool
}

// near finds v among the choices, allowing for how a file rounds numbers.
func near(choices []float64, v float64) int {
	for i, c := range choices {
		if d := c - v; d < 1e-6 && d > -1e-6 {
			return i
		}
	}
	return -1
}

// LookOf is the look of an overlay.
func LookOf(o timeline.Overlay) TextLook {
	l := TextLook{Size: near(textSizes[:], o.Size), Position: -1, Color: -1, Backdrop: o.Backdrop}
	if d := o.X - 0.5; d < 1e-6 && d > -1e-6 {
		l.Position = near(textRows[:], o.Y)
	}
	for i, sw := range textColors {
		if strings.EqualFold(sw.Color, o.Color) {
			l.Color = i
		}
	}
	return l
}

// fades fits a text's fades into a clip of length d.
func fades(in, out, d timeline.Us) (timeline.Us, timeline.Us) {
	in = max(0, min(in, d))
	return in, max(0, min(out, d-in))
}

// blank is what is said to text with nothing to show in it.
const blank = "A text needs some words: type them first."

// AddText adds a text overlay at the playhead and selects it.
func (c *Controller) AddText(text string, fadeIn, fadeOut timeline.Us) {
	defer c.flush()
	if !c.editable() {
		return
	}
	if strings.TrimSpace(text) == "" {
		c.say(blank)
		return
	}
	tr, ok := c.ed.Project().TrackByKind(timeline.TrackText)
	if !ok {
		c.say("This project has no text track.")
		return
	}
	in, out := fades(fadeIn, fadeOut, DefaultTextSpan)
	var id string
	if c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, nid, err := p.AddText(tr.ID, c.playhead, DefaultTextSpan, timeline.Overlay{Text: text, FadeIn: in, FadeOut: out})
		id = nid
		return q, err
	}) {
		c.selectClip(id)
		c.say("Text added at the playhead. Type its words in the Inspector.")
	}
}

// SelectedText is the selected clip if it is a text overlay.
func (c *Controller) SelectedText() (timeline.Clip, bool) {
	_, cl, ok := c.ed.Project().FindClip(c.selected)
	return cl, ok && cl.Overlay != nil
}

// restyle changes the selected overlay, unless change refuses to by
// returning why. With a key, a run of calls with that key is one step of
// history, which EndEdit ends.
func (c *Controller) restyle(key string, change func(o *timeline.Overlay, d timeline.Us) (refusal string)) {
	if !c.editable() {
		return
	}
	cl, ok := c.SelectedText()
	if !ok {
		c.say("Select a text clip first.")
		return
	}
	o := *cl.Overlay
	if why := change(&o, cl.Duration); why != "" {
		c.say(why)
		return
	}
	if o == *cl.Overlay {
		return
	}
	cmd := func(p timeline.Project) (timeline.Project, error) { return p.SetOverlay(cl.ID, o) }
	if key == "" {
		c.apply(cmd)
		return
	}
	if err := c.ed.Coalesce(key+":"+cl.ID, cmd); err != nil {
		c.say(friendly(err))
		return
	}
	c.touch(ChangedProject)
}

// SetText changes the words of the selected overlay. The calls that typing
// makes are one step of history, which EndEdit ends. Blank text is refused,
// as AddText refuses it: the overlay keeps the words it had.
func (c *Controller) SetText(text string) {
	defer c.flush()
	c.restyle("text", func(o *timeline.Overlay, _ timeline.Us) string {
		switch {
		case strings.TrimSpace(text) == "":
			return blank
		case len(text) > timeline.MaxText:
			return "That is more text than one overlay holds."
		}
		o.Text = text
		return ""
	})
}

// SetTextFades changes how long the selected overlay takes to appear and to
// go, fitted into its clip. The calls a slider makes while it is dragged are
// one step of history, which EndEdit ends.
func (c *Controller) SetTextFades(fadeIn, fadeOut timeline.Us) {
	defer c.flush()
	c.restyle("fade", func(o *timeline.Overlay, d timeline.Us) string {
		o.FadeIn, o.FadeOut = fades(fadeIn, fadeOut, d)
		return ""
	})
}

// SetTextSize gives the selected overlay the i-th size on offer.
func (c *Controller) SetTextSize(i int) {
	defer c.flush()
	if i < 0 || i >= len(textSizes) {
		return
	}
	c.restyle("", func(o *timeline.Overlay, _ timeline.Us) string {
		o.Size = textSizes[i]
		return ""
	})
}

// SetTextPosition puts the selected overlay at the i-th place on offer,
// across the middle of the frame.
func (c *Controller) SetTextPosition(i int) {
	defer c.flush()
	if i < 0 || i >= len(textRows) {
		return
	}
	c.restyle("", func(o *timeline.Overlay, _ timeline.Us) string {
		o.X, o.Y = 0.5, textRows[i]
		return ""
	})
}

// SetTextColor gives the selected overlay the i-th colour on offer.
func (c *Controller) SetTextColor(i int) {
	defer c.flush()
	if i < 0 || i >= len(textColors) {
		return
	}
	c.restyle("", func(o *timeline.Overlay, _ timeline.Us) string {
		o.Color = textColors[i].Color
		return ""
	})
}

// SetTextBackdrop puts a dark plate behind the selected overlay, or takes
// it away.
func (c *Controller) SetTextBackdrop(on bool) {
	defer c.flush()
	c.restyle("", func(o *timeline.Overlay, _ timeline.Us) string {
		o.Backdrop = on
		return ""
	})
}
