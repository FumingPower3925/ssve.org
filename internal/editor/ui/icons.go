package ui

import gui "github.com/egoist/mygo/ui"

// icon parses the drawing of an icon: paths on a square of 24, drawn in
// the colour of the text around it.
func icon(paths string) *gui.SVG {
	return gui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">` + paths + `</svg>`))
}

// line draws an icon of strokes.
func line(d string) *gui.SVG {
	return icon(`<path d="` + d + `" fill="none" stroke="#000" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>`)
}

// The icons of the transport and of the media list.
var (
	iconPlay    = icon(`<path d="M8 5.2v13.6a.8.8 0 0 0 1.2.7l11-6.8a.8.8 0 0 0 0-1.4l-11-6.8a.8.8 0 0 0-1.2.7z"/>`)
	iconPause   = icon(`<rect x="6.5" y="5" width="4" height="14" rx="1"/><rect x="13.5" y="5" width="4" height="14" rx="1"/>`)
	iconStart   = icon(`<rect x="5" y="5" width="2.6" height="14" rx="1"/><path d="M19.5 6v12a.7.7 0 0 1-1.1.6l-8.6-6a.7.7 0 0 1 0-1.2l8.6-6a.7.7 0 0 1 1.1.6z"/>`)
	iconBack    = line("M14.5 6l-6 6 6 6")
	iconForward = line("M9.5 6l6 6-6 6")
	iconRemove  = line("M7 7l10 10M17 7L7 17")
)
