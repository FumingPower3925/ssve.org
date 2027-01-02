package editor

import (
	"slices"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// Swatch is a colour of text on offer.
type Swatch struct {
	Name  string
	Color string // as an overlay holds it: #rrggbb
}

// What the inspector offers for a text overlay: three presets, three places
// down the frame and three across it, five colours and four backdrops; and
// a size along a slider. A project file may hold other values: they are
// kept, and show as none of these.
var (
	textColors = [...]Swatch{{"White", timeline.DefaultTextColor}, {"Ink", palette.TextInk}, {"Amber", "#fbbf24"}, {"Coral", "#fb7185"}, {"Sky", "#38bdf8"}}
	textStyles = [...]timeline.TextStyle{timeline.StyleTitle, timeline.StyleLower, timeline.StyleCaption}
	textRows   = [...]timeline.VAlign{timeline.VTop, timeline.VMiddle, timeline.VBottom}
	textCols   = [...]timeline.Align{timeline.AlignLeft, timeline.AlignCenter, timeline.AlignRight}
	// textPlates are the backdrops, none first: whether the overlay has one,
	// and which.
	textPlates = [...]struct {
		on    bool
		plate timeline.Plate
	}{{false, timeline.PlateDark}, {true, timeline.PlateDark}, {true, timeline.PlateLight}, {true, timeline.PlateBar}}
)

// TextPresets names the presets on offer: what a click gives a text to
// begin with.
func TextPresets() []string { return []string{"Title", "Lower third", "Caption"} }

// TextRows names the places down the frame on offer, top first.
func TextRows() []string { return []string{"Top", "Middle", "Bottom"} }

// TextColumns names the places across the frame on offer, left first.
func TextColumns() []string { return []string{"Left", "Center", "Right"} }

// TextBackdrops names the backdrops on offer: none, a dark plate, a light
// plate, and a dark card with a bar of the accent.
func TextBackdrops() []string { return []string{"None", "Dark", "Light", "Accent"} }

// TextColors lists the colours of text on offer.
func TextColors() []Swatch { return slices.Clone(textColors[:]) }

// TextLook is how a text overlay looks, in the choices on offer: for each,
// its index, or -1 when the overlay has a value that is none of them.
type TextLook struct {
	Row, Column, Color, Backdrop int
}

// LookOf is the look of an overlay.
func LookOf(o timeline.Overlay) TextLook {
	l := TextLook{Row: -1, Column: -1, Color: -1, Backdrop: -1}
	for i, v := range textRows {
		if o.VAlign == v && near(o.Y, timeline.AnchorY(v)) {
			l.Row = i
		}
	}
	for i, a := range textCols {
		if o.Align == a && near(o.X, timeline.AnchorX(a)) {
			l.Column = i
		}
	}
	for i, sw := range textColors {
		if strings.EqualFold(sw.Color, o.Color) {
			l.Color = i
		}
	}
	for i, b := range textPlates {
		if o.Backdrop == b.on && (!b.on || o.Plate == b.plate) {
			l.Backdrop = i
		}
	}
	return l
}

// near reports whether two numbers are one, allowing for how a file rounds
// them.
func near(a, b float64) bool { d := a - b; return d < 1e-6 && d > -1e-6 }

// fades fits a clip's fades into its length d.
func fades(in, out, d timeline.Us) (timeline.Us, timeline.Us) {
	in = max(0, min(in, d))
	return in, max(0, min(out, d-in))
}

// AddText adds a text overlay at the playhead and selects it.
func (c *Controller) AddText(text string, fadeIn, fadeOut timeline.Us) {
	defer c.flush()
	c.addTextOn("", text, c.playhead, fadeIn, fadeOut, false, -1)
}

// AddTextAt adds a text overlay, with the words and the fades a new one has,
// at a time of the timeline, and selects it.
func (c *Controller) AddTextAt(start timeline.Us) {
	defer c.flush()
	c.addTextOn("", c.T(DefaultText), max(0, min(start, timeline.MaxTime)), DefaultFade, DefaultFade, true, -1)
}

// AddPreset adds a text overlay at the playhead, in one step of history, that
// begins as the i-th preset on offer (TextPresets): a title, a lower third
// or a caption-style line. It is selected, and every field can be changed
// after.
func (c *Controller) AddPreset(i int) {
	defer c.flush()
	c.addTextOn("", c.T(DefaultText), c.playhead, DefaultFade, DefaultFade, false, i)
}

// AddTextOn adds a text overlay onto a specific text track at start and selects it.
func (c *Controller) AddTextOn(trackID string, start timeline.Us) {
	defer c.flush()
	c.addTextOn(trackID, c.T(DefaultText), max(0, min(start, timeline.MaxTime)), DefaultFade, DefaultFade, true, -1)
}

// addTextOn adds a text overlay on trackID (or the topmost text track when empty):
// a new text stands at the bottom of the frame, its middle across it, with the
// shadow every text has.
func (c *Controller) addTextOn(trackID, text string, start, fadeIn, fadeOut timeline.Us, here bool, preset int) {
	if !c.editable() {
		return
	}
	if strings.TrimSpace(text) == "" {
		c.say("A text needs some words: type them first.")
		return
	}
	p := c.ed.Project()
	var tr timeline.Track
	var ok bool
	if trackID != "" {
		tr, ok = p.Track(trackID)
		ok = ok && tr.Kind == timeline.TrackText
	} else {
		tr, ok = p.TrackByKind(timeline.TrackText)
	}
	if !ok {
		c.say("This project has no text track.")
		return
	}
	in, out := fades(fadeIn, fadeOut, DefaultTextSpan)
	o := timeline.Overlay{Text: text, FadeIn: in, FadeOut: out}.WithVAlign(timeline.VBottom).WithAlign(timeline.AlignCenter)
	if preset >= 0 && preset < len(textStyles) {
		o = o.WithPreset(textStyles[preset], p.Width, p.Height)
	}
	var id string
	if c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, nid, err := p.AddText(tr.ID, start, DefaultTextSpan, o)
		id = nid
		return q, err
	}) {
		c.selectClip(id)
		if here {
			c.say("Text added here. Type its words in the Inspector.")
		} else {
			c.say("Text added at the playhead. Type its words in the Inspector.")
		}
	}
}

// SelectedText is the selected clip if it is a text overlay.
func (c *Controller) SelectedText() (timeline.Clip, bool) {
	_, cl, ok := c.ed.Project().FindClip(c.selected)
	return cl, ok && cl.Overlay != nil
}

// restyle changes the selected overlay, unless change refuses to by
// returning why, as a sentence in the editor's language. With a key, a run
// of calls with that key is one step of history, which EndEdit ends.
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
		c.tell(why)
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
		c.tell(c.friendly(err))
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
			return c.T("A text needs some words: type them first.")
		case len(text) > timeline.MaxText:
			return c.T("That is more text than one overlay holds.")
		}
		o.Text = text
		return ""
	})
}

// SetTextSize gives the selected overlay a size, as a fraction of the
// frame height, rounded to a step of the slider and kept within its reach.
// The calls that dragging the slider makes are one step of history, which
// EndEdit ends.
func (c *Controller) SetTextSize(size float64) {
	defer c.flush()
	c.restyle("size", func(o *timeline.Overlay, _ timeline.Us) string {
		o.Size = timeline.RoundSize(size)
		return ""
	})
}

// ApplyTextPreset gives the selected overlay the i-th preset on offer: its
// place, size, colour and backdrop for the shape of the film. Its words and
// fades stay. Every field can be changed after.
func (c *Controller) ApplyTextPreset(i int) {
	defer c.flush()
	if i < 0 || i >= len(textStyles) {
		return
	}
	p := c.ed.Project()
	c.restyle("", func(o *timeline.Overlay, _ timeline.Us) string {
		*o = o.WithPreset(textStyles[i], p.Width, p.Height)
		return ""
	})
}

// SetTextRow puts the selected overlay at the i-th place down the frame,
// keeping where it is across it.
func (c *Controller) SetTextRow(i int) {
	defer c.flush()
	if i < 0 || i >= len(textRows) {
		return
	}
	c.restyle("", func(o *timeline.Overlay, _ timeline.Us) string {
		*o = o.WithVAlign(textRows[i])
		return ""
	})
}

// SetTextColumn puts the selected overlay at the i-th place across the
// frame, and aligns its lines there, keeping where it is down the frame.
func (c *Controller) SetTextColumn(i int) {
	defer c.flush()
	if i < 0 || i >= len(textCols) {
		return
	}
	c.restyle("", func(o *timeline.Overlay, _ timeline.Us) string {
		*o = o.WithAlign(textCols[i])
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

// SetTextBackdrop gives the selected overlay the i-th backdrop on offer.
// Ink on a dark plate, or white on a light one, cannot be read: a text in
// one of the two colours is given the other when its plate changes to the
// kind that needs it, as one step.
func (c *Controller) SetTextBackdrop(i int) {
	defer c.flush()
	if i < 0 || i >= len(textPlates) {
		return
	}
	c.restyle("", func(o *timeline.Overlay, _ timeline.Us) string {
		was := o.Backdrop && o.Plate == timeline.PlateLight
		b := textPlates[i]
		o.Backdrop, o.Plate = b.on, b.plate
		light := b.on && b.plate == timeline.PlateLight
		switch {
		case light && strings.EqualFold(o.Color, timeline.DefaultTextColor):
			o.Color = palette.TextInk
		case was && !light && strings.EqualFold(o.Color, palette.TextInk):
			o.Color = timeline.DefaultTextColor
		}
		return ""
	})
}
