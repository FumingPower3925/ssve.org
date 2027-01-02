package ui

import (
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// The measures of the window, in window units. The panels are flush: one
// seam of gap between two of them, the colour of a border.
const (
	gap    = 1   // the seam between the panels
	rail   = 36  // the icon rail of the bin on the left
	mediaW = 240 // the bin beside the rail
	sideW  = 296 // the inspector, with its tabs
	// A window narrower than wideFrom has narrower sides; the panels keep
	// their shape down to the 760 units the editor is made for.
	wideFrom    = 1180
	mediaNarrow = 224
	sideNarrow  = 268
	// railH is the height of the bar of tools and transport above the
	// timeline, headH that of the bar of a panel (the tabs, the monitor's
	// title) and footH that of the line under the monitor.
	railH = 36
	headH = 32
	footH = 26
	// panelPad is the room inside the edge of a panel, and panelEdge what
	// that room takes of a panel's width.
	panelPad  = 10
	panelEdge = 2 * panelPad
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
	// The steps of the chrome besides those of the theme: the bars above
	// the panels, the recesses that are written or measured in, the key
	// that is down, the seam between panels and the marks that are not text.
	colRaised = s.LightDark(s.Hex(palette.Light.Raised), s.Hex(palette.Dark.Raised))
	colWell   = s.LightDark(s.Hex(palette.Light.Well), s.Hex(palette.Dark.Well))
	colActive = s.LightDark(s.Hex(palette.Light.Active), s.Hex(palette.Dark.Active))
	colSeam   = s.LightDark(s.Hex(palette.Light.Border), s.Hex(palette.Dark.Border))
	colFaint  = s.LightDark(s.Hex(palette.Light.Faint), s.Hex(palette.Dark.Faint))
	// colShade darkens the part of a clip that a fade has not shown yet.
	colShade = s.Hex("#000000")
)

// The styles the panels share.
var (
	panel = s.Of(s.Background(s.Palette.Surface), s.Padding(panelPad), s.Gap(8))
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
	// pressedOn shows a toggle that is on as a machined key that is down.
	pressedOn = s.Checked(s.Background(colActive), s.BorderColor(s.Palette.BorderStrong), s.TextColor(s.Palette.Text))
	// soloOn shows a solo that is on as the ivory key of the accent.
	soloOn = s.Checked(s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	// hairline is a line between two parts of a panel.
	hairline = s.Of(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border), s.NoShrink(true))
	// bar is a bar standing above the panels: the tabs, the title of the monitor.
	bar = s.Of(s.Background(colRaised), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(0, panelPad), s.NoShrink(true))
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
