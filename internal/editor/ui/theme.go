package ui

import (
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// The measures of the window, in window units.
const (
	gap    = 8   // between the panels, and around them
	mediaW = 264 // the media list
	sideW  = 288 // the inspector and the mixer
	// A window narrower than wideFrom has narrower sides; one narrower than
	// mediumFrom has no room for three columns (view.go: shape).
	wideFrom    = 1180
	mediumFrom  = 1000
	mediaNarrow = 232
	sideNarrow  = 256
	// railH is the height of the row of tools above the timeline.
	railH = 38
	// panelPad is the room inside the edge of a panel, and panelEdge what
	// the edge and that room take of a panel's width.
	panelPad  = 12
	panelEdge = 2 * (1 + panelPad)
)

// The colours that are no token of the theme: the clips, by the kind of
// their track, what is written on them, the playhead, and the matte the
// preview stands on, which is dark in both looks. All of them are those of
// internal/palette, which checks their contrast.
var (
	colVideo   = s.Hex(palette.ClipVideo)
	colAudio   = s.Hex(palette.ClipAudio)
	colMusic   = s.Hex(palette.ClipMusic)
	colText    = s.Hex(palette.ClipText)
	colCaption = s.Hex(palette.ClipCaption)
	colOnClip  = s.Hex(palette.OnClip)
	// colHead is the playhead, and what the blade marks.
	colHead  = s.LightDark(s.Hex(palette.PlayheadLight), s.Hex(palette.PlayheadDark))
	colMatte = s.LightDark(s.Hex(palette.Light.Matte), s.Hex(palette.Dark.Matte))
	colOnMat = s.LightDark(s.Hex(palette.Light.MatteText), s.Hex(palette.Dark.MatteText))
	colFilm  = s.Hex("#000000")
	// colRing outlines the selected clip and fills its handles: the ink of
	// the page, which stands out from every clip colour and from the lane.
	colRing = s.LightDark(s.Hex(palette.Light.Text), s.Hex("#ffffff"))
	// colKnob is the face of a slider's knob, white in both looks.
	colKnob = s.Hex("#ffffff")
	// colShade darkens the part of a clip that a fade has not shown yet.
	colShade = s.Hex("#000000")
)

// The styles the panels share.
var (
	panel = s.Of(s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Radius(palette.Panel), s.Padding(panelPad), s.Gap(10))
	// heading is the name of a panel, set as the legend engraved beside a
	// control of a machine: small capitals, spaced out.
	heading  = s.Of(s.FontSize(10.5), s.FontWeight(s.Semibold), s.LetterSpacing(1.1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	muted    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	small    = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	mono     = s.Font(palette.Mono)
	rowStyle = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	// compact and tiny are the sizes of a control inside a panel.
	compact = s.Of(s.FontSize(12), s.Padding(4, 10))
	tiny    = s.Of(s.FontSize(11), s.Padding(3, 8))
	// pressedOn shows a toggle that is on as a lamp that is lit.
	pressedOn = s.Checked(s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	// soloOn shows a solo that is on as an amber lamp, the accent of the site.
	soloOn = s.Checked(s.Background(s.Hex(palette.MarkTile)), s.BorderColor(s.Hex(palette.MarkTile)), s.TextColor(s.Hex(palette.MarkInk)))
	// hairline is a line between two parts of a panel.
	hairline = s.Of(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border), s.NoShrink(true))
)

// caps is a word as a heading has it.
func caps(word string) string { return strings.ToUpper(word) }

// themes are the window's two looks, in the colours of internal/palette:
// those of the page around the window, so that the two read as one surface.
func themes() (light, dark *gui.Theme) {
	return themeOf(gui.LightTheme(), palette.Light), themeOf(gui.DarkTheme(), palette.Dark)
}

func themeOf(t *gui.Theme, c palette.Colors) *gui.Theme {
	t.Background, t.Surface, t.SurfaceHover, t.SurfacePressed = s.Hex(c.Background), s.Hex(c.Surface), s.Hex(c.SurfaceHover), s.Hex(c.SurfacePressed)
	t.Border, t.BorderStrong = s.Hex(c.Border), s.Hex(c.BorderStrong)
	t.Text, t.TextMuted = s.Hex(c.Text), s.Hex(c.TextMuted)
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = s.Hex(c.Accent), s.Hex(c.AccentHover), s.Hex(c.AccentPressed), s.Hex(c.AccentText)
	t.Danger, t.Warning, t.Success = s.Hex(c.Danger), s.Hex(c.Warning), s.Hex(c.Success)
	t.Focus, t.Selection = s.Hex(c.Focus), s.Hex(c.Accent).Alpha(0.3)
	t.Radius, t.FontSize = palette.Radius, palette.FontSize
	return t
}

func trackColor(k timeline.TrackKind) s.Color {
	switch k {
	case timeline.TrackAudio:
		return colAudio
	case timeline.TrackMusic:
		return colMusic
	case timeline.TrackText:
		return colText
	case timeline.TrackCaption:
		return colCaption
	}
	return colVideo
}

// assetColor is the colour of what an asset is: that of the clips it makes
// on the track it goes to by itself.
func assetColor(a timeline.Asset) s.Color {
	switch {
	case a.Kind != timeline.AssetAudio:
		return colVideo
	case a.Music:
		return colMusic
	}
	return colAudio
}
