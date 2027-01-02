package palette

import (
	"math"
	"reflect"
	"testing"
)

func ratio(t *testing.T, a, b string) float64 {
	t.Helper()
	r, err := Contrast(a, b)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestEveryColourIsWritten(t *testing.T) {
	for name, c := range map[string]Colors{"light": Light, "dark": Dark} {
		v := reflect.ValueOf(c)
		for i := range v.NumField() {
			if _, _, _, err := RGB(v.Field(i).String()); err != nil {
				t.Errorf("%s: %s: %v", name, v.Type().Field(i).Name, err)
			}
		}
	}
	for _, c := range []string{ClipVideo, ClipAudio, ClipMusic, ClipText, ClipCaption, OnClip, PlayheadLight, PlayheadDark, Plate, PlateLight, TextInk, TextBar, MarkTile, MarkInk} {
		if _, _, _, err := RGB(c); err != nil {
			t.Error(err)
		}
	}
	// The mark is amber with ink on it, and is the one amber of the site:
	// the chrome is neutral, so the accent is not it.
	if r := ratio(t, MarkInk, MarkTile); r < 4.5 {
		t.Errorf("the mark's ink on its tile is %.2f:1", r)
	}
	if MarkTile == Light.Accent || MarkTile == Dark.Accent {
		t.Errorf("the accent of the chrome is the amber of the mark, %s", MarkTile)
	}
	for _, bad := range []string{"", "#fff", "2563eb0", "#25 3eb", "#2563ebff", "#gggggg"} {
		if _, _, _, err := RGB(bad); err == nil {
			t.Errorf("RGB(%q) was read", bad)
		}
		if _, err := Contrast(bad, "#000000"); err == nil {
			t.Errorf("Contrast(%q, …) was computed", bad)
		}
		if _, err := Contrast("#000000", bad); err == nil {
			t.Errorf("Contrast(…, %q) was computed", bad)
		}
	}
	if r, g, b, _ := RGB("#2563eb"); r != 0x25 || g != 0x63 || b != 0xeb {
		t.Fatalf("RGB: %x %x %x", r, g, b)
	}
}

func TestOver(t *testing.T) {
	for _, tc := range []struct {
		top   string
		alpha float64
		under string
		want  string
	}{
		{"#000000", 1, "#ffffff", "#000000"}, {"#000000", 0, "#ffffff", "#ffffff"}, {"#000000", 0.5, "#ffffff", "#808080"},
		{Plate, PlateAlpha, "#ffffff", "#2d2e30"}, {"#ffffff", 2, "#000000", "#ffffff"}, {"#ffffff", -1, "#102030", "#102030"},
	} {
		got, err := Over(tc.top, tc.alpha, tc.under)
		if err != nil || got != tc.want {
			t.Errorf("Over(%s, %v, %s) = %s, %v; want %s", tc.top, tc.alpha, tc.under, got, err, tc.want)
		}
	}
	for _, bad := range [][2]string{{"nope", "#ffffff"}, {"#ffffff", "nope"}} {
		if _, err := Over(bad[0], 0.5, bad[1]); err == nil {
			t.Errorf("Over(%s, …, %s) was computed", bad[0], bad[1])
		}
	}
	if PlateAlpha <= 0 || PlateAlpha > 1 || PlateLightAlpha <= 0 || PlateLightAlpha > 1 {
		t.Errorf("the plates hide %v and %v of the picture", PlateAlpha, PlateLightAlpha)
	}
}

func TestContrast(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want float64
	}{
		{"#000000", "#ffffff", 21}, {"#ffffff", "#000000", 21}, {"#777777", "#777777", 1},
		{"#ffffff", "#48596b", 7.20}, {"#ffffff", "#3d6b63", 6.03}, {"#ffffff", "#6b4e71", 7.11}, {"#ffffff", "#8a6a3b", 4.99},
		{"#16130c", "#d4902a", 6.91},
	} {
		if got := ratio(t, tc.a, tc.b); math.Abs(got-tc.want) > 0.005 {
			t.Errorf("Contrast(%s, %s) = %.3f, want %.2f", tc.a, tc.b, got, tc.want)
		}
	}
}

// Text needs 4.5:1 against what it is on (WCAG 2 AA, 1.4.3); a mark that
// is not text, as a focus ring or the playhead, needs 3:1 (1.4.11).
func TestColoursMeetAA(t *testing.T) {
	for name, c := range map[string]Colors{"light": Light, "dark": Dark} {
		faces := map[string]string{"Background": c.Background, "Surface": c.Surface, "SurfaceHover": c.SurfaceHover, "SurfacePressed": c.SurfacePressed,
			"Raised": c.Raised, "Well": c.Well, "Active": c.Active}
		for what, text := range map[string]string{"Text": c.Text, "TextMuted": c.TextMuted} {
			for on, face := range faces {
				if r := ratio(t, text, face); r < 4.5 {
					t.Errorf("%s: %s on %s is %.2f:1", name, what, on, r)
				}
			}
		}
		for what, text := range map[string]string{"Link": c.Link, "Danger": c.Danger, "Warning": c.Warning, "Success": c.Success} {
			for _, on := range []string{"Background", "Surface"} {
				if r := ratio(t, text, faces[on]); r < 4.5 {
					t.Errorf("%s: %s on %s is %.2f:1", name, what, on, r)
				}
			}
		}
		for what, accent := range map[string]string{"Accent": c.Accent, "AccentHover": c.AccentHover, "AccentPressed": c.AccentPressed} {
			if r := ratio(t, c.AccentText, accent); r < 4.5 {
				t.Errorf("%s: AccentText on %s is %.2f:1", name, what, r)
			}
		}
		if r := ratio(t, c.MatteText, c.Matte); r < 4.5 {
			t.Errorf("%s: MatteText on Matte is %.2f:1", name, r)
		}
		for _, on := range []string{"Background", "Surface", "Well", "Raised"} {
			if r := ratio(t, c.Focus, faces[on]); r < 3 {
				t.Errorf("%s: the focus ring on %s is %.2f:1", name, on, r)
			}
			if r := ratio(t, c.Faint, faces[on]); r < 3 {
				t.Errorf("%s: the faint marks on %s are %.2f:1", name, on, r)
			}
		}
		// The recess is below the panel and the bar above it: in the dark
		// the wells are the darker, in the light the wells are.
		if c.Well == c.Surface || c.Raised == c.Surface || c.Active == c.Surface {
			t.Errorf("%s: a recess, a bar or a key that is down is the colour of a panel", name)
		}
		// The steps of a control's face are told apart by eye, not by
		// contrast, but they must be steps: each differs from the one before.
		if c.Surface == c.SurfaceHover || c.SurfaceHover == c.SurfacePressed || c.Background == c.Surface || c.Border == c.BorderStrong {
			t.Errorf("%s: two steps of the face are the same colour", name)
		}
	}
	for what, clip := range map[string]string{"video": ClipVideo, "audio": ClipAudio, "music": ClipMusic, "text": ClipText, "caption": ClipCaption} {
		if r := ratio(t, OnClip, clip); r < 4.5 {
			t.Errorf("text on a %s clip is %.2f:1", what, r)
		}
	}
	// The playhead and the warning that marks a snap are drawn over the
	// lanes, which are Background, and over the ruler, which is Surface.
	for _, pair := range [][2]string{{PlayheadLight, Light.Background}, {PlayheadLight, Light.Surface}, {PlayheadLight, Light.Well}, {PlayheadDark, Dark.Background}, {PlayheadDark, Dark.Surface}, {PlayheadDark, Dark.Well}} {
		if r := ratio(t, pair[0], pair[1]); r < 3 {
			t.Errorf("the playhead %s on %s is %.2f:1", pair[0], pair[1], r)
		}
	}
}
