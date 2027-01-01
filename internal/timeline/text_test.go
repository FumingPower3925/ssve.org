package timeline

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

// Each preset makes an overlay that is valid in every shape of film, stands
// inside the safe margins, and keeps the words and the fades of the text.
func TestPresetsFitEveryFrame(t *testing.T) {
	base := Overlay{Text: "Jane Doe\nDirector", FadeIn: 300 * ms, FadeOut: 400 * ms, X: 0.3, Y: 0.2, Size: 0.08, Color: "#fbbf24", Backdrop: true, Plate: PlateLight, Align: AlignRight, VAlign: VTop}
	for _, frame := range []struct {
		name string
		w, h int
	}{{"16:9", 1920, 1080}, {"720p", 1280, 720}, {"9:16", 1080, 1920}, {"1:1", 1080, 1080}, {"4:5", 1080, 1350}, {"unknown", 0, 0}} {
		for _, style := range []TextStyle{StyleTitle, StyleLower, StyleCaption} {
			o := base.WithPreset(style, frame.w, frame.h)
			if o.Style != style || o.Text != base.Text || o.FadeIn != base.FadeIn || o.FadeOut != base.FadeOut || o.Color != DefaultTextColor {
				t.Errorf("%s %s: %+v", frame.name, style, o)
			}
			if err := validOverlay(o, 3*Second); err != nil {
				t.Errorf("%s %s: %v", frame.name, style, err)
			}
			if o.Size < MinTextSize || o.Size > MaxTextSize || math.Abs(o.Size/TextSizeStep-math.Round(o.Size/TextSizeStep)) > 1e-6 {
				t.Errorf("%s %s: size %v is off the steps of the slider", frame.name, style, o.Size)
			}
			// A side stands at the safe margin, whatever the shape of the frame.
			if o.Align != AlignCenter && (o.X != TextInset && o.X != 1-TextInset) || o.VAlign != VMiddle && (o.Y != TextInset && o.Y != 1-TextInset) {
				t.Errorf("%s %s stands at %v, %v", frame.name, style, o.X, o.Y)
			}
			if o.Align == AlignCenter && o.X != 0.5 || o.VAlign == VMiddle && o.Y != 0.5 {
				t.Errorf("%s %s is not in the middle: %v, %v", frame.name, style, o.X, o.Y)
			}
		}
	}
	title := base.WithPreset(StyleTitle, 1920, 1080)
	if title.Align != AlignCenter || title.VAlign != VMiddle || title.Backdrop || title.Plate != PlateDark {
		t.Errorf("a title: %+v", title)
	}
	lower := base.WithPreset(StyleLower, 1920, 1080)
	if lower.Align != AlignLeft || lower.VAlign != VBottom || !lower.Backdrop || lower.Plate != PlateBar {
		t.Errorf("a lower third: %+v", lower)
	}
	caption := base.WithPreset(StyleCaption, 1920, 1080)
	if caption.Align != AlignCenter || caption.VAlign != VBottom || !caption.Backdrop || caption.Plate != PlateDark {
		t.Errorf("a caption: %+v", caption)
	}
	// What is not a preset changes nothing but the style.
	if o := base.WithPreset("banner", 1920, 1080); o != func() Overlay { b := base; b.Style = "banner"; return b }() {
		t.Errorf("an unknown preset changed the look: %+v", o)
	}
	// A narrow film gets smaller type than a wide one, but not as small as
	// the same fraction of the width would have it.
	wide, square, portrait := base.WithPreset(StyleTitle, 1920, 1080), base.WithPreset(StyleTitle, 1080, 1080), base.WithPreset(StyleTitle, 1080, 1920)
	if !(portrait.Size < square.Size && square.Size < wide.Size) {
		t.Errorf("a title is %v, %v and %v tall in a wide, a square and a tall film", wide.Size, square.Size, portrait.Size)
	}
	across := func(o Overlay, w, h int) float64 { return o.Size * float64(h) / float64(w) }
	if r := across(portrait, 1080, 1920) / across(wide, 1920, 1080); r < 1.5 || r > 2.2 {
		t.Errorf("a title is %v times as big across in a tall film as in a wide one", r)
	}
}

func TestPlacesAndSizes(t *testing.T) {
	o := Overlay{Text: "x", X: 0.5, Y: 0.5, Size: 0.08, Color: "#fff"}
	for a, x := range map[Align]float64{AlignLeft: 0.07, AlignCenter: 0.5, AlignRight: 0.93} {
		if got := o.WithAlign(a); got.X != x || got.Align != a || got.Y != 0.5 {
			t.Errorf("%q: %+v", a, got)
		}
	}
	for v, y := range map[VAlign]float64{VTop: 0.07, VMiddle: 0.5, VBottom: 0.93} {
		if got := o.WithVAlign(v); got.Y != y || got.VAlign != v || got.X != 0.5 {
			t.Errorf("%q: %+v", v, got)
		}
	}
	for in, want := range map[float64]float64{0: MinTextSize, -1: MinTextSize, 0.0801: 0.08, 0.0826: 0.085, 0.3: MaxTextSize, 1e9: MaxTextSize,
		math.NaN(): DefaultTextSize, math.Inf(1): DefaultTextSize} {
		if got := RoundSize(in); math.Abs(got-want) > 1e-9 {
			t.Errorf("RoundSize(%v) = %v, want %v", in, got, want)
		}
	}
	if StylePlain.Sub() != 1 || StyleCaption.Sub() != 1 || StyleTitle.Sub() >= 1 || StyleLower.Sub() >= 1 {
		t.Error("only a title and a lower third have a smaller second line")
	}
}

// A text with a look is checked as a text is, and a look the editor does
// not know is refused by every command that would put it in the project.
func TestTextLooksAreValidated(t *testing.T) {
	p := New("n")
	ok := Overlay{Text: "x", Size: 0.08, X: 0.5, Y: 0.5, Color: "#fff", Align: AlignRight, VAlign: VBottom, Plate: PlateBar, Backdrop: true, Style: StyleLower}
	p, id, err := p.AddText(tt, 0, 3*Second, ok)
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Overlay){
		"align":  func(o *Overlay) { o.Align = "justify" },
		"valign": func(o *Overlay) { o.VAlign = "baseline" },
		"plate":  func(o *Overlay) { o.Plate = "glass" },
		"style":  func(o *Overlay) { o.Style = "banner" },
		"case":   func(o *Overlay) { o.Align = "Left" },
	} {
		bad := ok
		mutate(&bad)
		if _, err := p.SetOverlay(id, bad); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("SetOverlay with a bad %s: %v", name, err)
		}
		if _, _, err := p.AddText(tt, 0, Second, bad); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("AddText with a bad %s: %v", name, err)
		}
		q := p.Clone()
		c := &q.Tracks[0].Clips[0]
		mutate(c.Overlay)
		if err := q.Validate(); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("Validate with a bad %s: %v", name, err)
		}
	}
	// A plate that is named for a text without a backdrop is not an error:
	// there is none to draw.
	loose := ok
	loose.Backdrop = false
	if _, err := p.SetOverlay(id, loose); err != nil {
		t.Error(err)
	}
	// Splitting and copying a text keeps its look.
	q, right, err := p.SplitClip(id, Second)
	if err != nil {
		t.Fatal(err)
	}
	_, cl, _ := q.FindClip(right)
	if *cl.Overlay != ok {
		t.Errorf("the second half of a split: %+v", cl.Overlay)
	}
	_, left, _ := q.FindClip(id)
	if *left.Overlay != ok || left.Overlay == cl.Overlay {
		t.Errorf("the first half of a split: %+v", left.Overlay)
	}
	q, dup, err := p.DuplicateClip(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, cp, _ := q.FindClip(dup); *cp.Overlay != ok {
		t.Errorf("a copy: %+v", cp.Overlay)
	}
}

// Changes to the look of a text are steps of history that undo and redo.
func TestTextLookHistory(t *testing.T) {
	p, id, err := New("n").AddText(tt, 0, 3*Second, Overlay{Text: "x"})
	if err != nil {
		t.Fatal(err)
	}
	e := NewEditor(p)
	look := func() Overlay {
		_, c, _ := e.Project().FindClip(id)
		return *c.Overlay
	}
	first := look()
	preset := first.WithPreset(StyleLower, 1920, 1080)
	if err := e.Apply(func(p Project) (Project, error) { return p.SetOverlay(id, preset) }); err != nil {
		t.Fatal(err)
	}
	for i, size := range []float64{0.06, 0.07, 0.08} {
		o := look()
		o.Size = size
		if err := e.Coalesce("size:"+id, func(p Project) (Project, error) { return p.SetOverlay(id, o) }); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	e.Seal()
	if err := e.Apply(func(p Project) (Project, error) { return p.SetFades(id, 500*ms, 500*ms) }); err != nil {
		t.Fatal(err)
	}
	if o := look(); o.Size != 0.08 || o.Style != StyleLower || o.FadeIn != 500*ms {
		t.Fatalf("%+v", o)
	}
	e.Undo() // the fades
	if o := look(); o.FadeIn != 0 || o.Size != 0.08 {
		t.Fatalf("after undoing the fades: %+v", o)
	}
	e.Undo() // the whole drag of the size
	if o := look(); o != preset {
		t.Fatalf("after undoing the drag: %+v, want %+v", o, preset)
	}
	e.Undo() // the preset
	if o := look(); o != first {
		t.Fatalf("after undoing the preset: %+v", o)
	}
	e.Redo()
	if o := look(); o != preset {
		t.Fatalf("after redo: %+v", o)
	}
	if e.Undo(); e.Undo() {
		t.Fatal("more to undo than was done")
	}
}

// The composer gives the look of a text to the drawing, and the opacity of
// its fades, which the backdrop shares: both are drawn at the same alpha.
func TestComposeTextWithLooksAndFades(t *testing.T) {
	o := Overlay{Text: "Jane Doe\nDirector", FadeIn: Second, FadeOut: Second, Color: "#fff"}.WithPreset(StyleLower, 1920, 1080)
	p, _, err := New("n").AddText(tt, 2*Second, 4*Second, o)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err = p.AddText(tt, 3*Second, 2*Second, Overlay{Text: "plain"})
	if err != nil {
		t.Fatal(err)
	}
	c := NewComposer(p)
	if f := c.Frame(Second); len(f.Texts) != 0 {
		t.Fatalf("before the text: %+v", f.Texts)
	}
	for _, tc := range []struct {
		at    Us
		alpha float64
		texts int
	}{
		{2 * Second, 0, 1}, {2*Second + Second/2, Ease(0.5), 1}, {3 * Second, 1, 2}, {5*Second + Second/2, Ease(0.5), 1}, {6*Second - 1, Ease(1e-6), 1},
	} {
		f := c.Frame(tc.at)
		if len(f.Texts) != tc.texts {
			t.Fatalf("at %s: %d texts, want %d", tc.at, len(f.Texts), tc.texts)
		}
		// The first text of the frame is the lower third, which started first.
		if got := f.Texts[0]; math.Abs(got.Alpha-tc.alpha) > 1e-5 || got.Overlay != o {
			t.Errorf("at %s: alpha %v, want %v; %+v", tc.at, got.Alpha, tc.alpha, got)
		}
	}
	if f := c.Frame(6 * Second); len(f.Texts) != 0 {
		t.Errorf("after the text: %+v", f.Texts)
	}
	// What the page draws from is the frame as JSON: the looks are in it,
	// and only where the text has them.
	f := c.Frame(3 * Second)
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Texts []map[string]any `json:"texts"`
	}
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	lower, plain := back.Texts[0], back.Texts[1]
	for k, want := range map[string]any{"align": "left", "valign": "bottom", "plate": "bar", "style": "lower", "backdrop": true, "alpha": float64(1), "text": "Jane Doe\nDirector"} {
		if lower[k] != want {
			t.Errorf("the lower third has %s = %v, want %v\n%s", k, lower[k], want, data)
		}
	}
	for _, k := range []string{"align", "valign", "plate", "style", "backdrop"} {
		if _, has := plain[k]; has {
			t.Errorf("a plain text names %s:\n%s", k, data)
		}
	}
	if !strings.Contains(string(data), `"x":0.07`) || !strings.Contains(string(data), `"y":0.93`) {
		t.Errorf("the lower third is not at the margin:\n%s", data)
	}
}
