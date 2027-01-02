package ui

import gui "github.com/egoist/mygo/ui"

// icon parses the drawing of an icon: paths on a square of 24, drawn in
// the colour of the text around it.
func icon(paths string) *gui.SVG {
	return gui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">` + paths + `</svg>`))
}

// stroke is the lines of an icon of strokes.
func stroke(d string) string {
	return `<path d="` + d + `" fill="none" stroke="#000" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>`
}

// line draws an icon of strokes.
func line(d string) *gui.SVG { return icon(stroke(d)) }

// The icons of the transport, of the tools above the timeline and of the
// media list.
var (
	iconPlay    = icon(`<path d="M8 5.2v13.6a.8.8 0 0 0 1.2.7l11-6.8a.8.8 0 0 0 0-1.4l-11-6.8a.8.8 0 0 0-1.2.7z"/>`)
	iconPause   = icon(`<rect x="6.5" y="5" width="4" height="14" rx="1"/><rect x="13.5" y="5" width="4" height="14" rx="1"/>`)
	iconStart   = icon(`<rect x="5" y="5" width="2.6" height="14" rx="1"/><path d="M19.5 6v12a.7.7 0 0 1-1.1.6l-8.6-6a.7.7 0 0 1 0-1.2l8.6-6a.7.7 0 0 1 1.1.6z"/>`)
	iconBack    = line("M14.5 6l-6 6 6 6")
	iconForward = line("M9.5 6l6 6-6 6")
	iconRemove  = line("M7 7l10 10M17 7L7 17")
	// Keeping the frame as a picture: a camera.
	iconSnapshot = icon(stroke("M4 8h3.2l1.5-2.5h6.6L16.8 8H20v11H4z") + stroke("M12 16.6a3.1 3.1 0 1 0 0-6.2 3.1 3.1 0 0 0 0 6.2z"))
	// The whole film between the two edges of the timeline.
	iconFit = line("M4 5v14M20 5v14M8 12h8M10.5 9.5L8 12l2.5 2.5M13.5 9.5L16 12l-2.5 2.5")

	// The arrow that selects, as a pointer is drawn.
	iconSelect = icon(`<path d="M6.2 3.4l11.9 9.4-5.4.7 3 6.3-2.4 1.1-3-6.3-4.1 3.6z"/>`)
	// The blade: a razor blade seen flat, with the slot down its middle.
	iconBlade = icon(stroke("M3.5 8h17v2.3a1.7 1.7 0 0 0 0 3.4V16h-17v-2.3a1.7 1.7 0 0 0 0-3.4z") + stroke("M9 12h6"))
	// Snapping: a magnet, its poles up.
	iconSnap = icon(stroke("M6 4.5v7.5a6 6 0 0 0 12 0V4.5h-4V12a2 2 0 0 1-4 0V4.5z") + stroke("M6 8.2h4M14 8.2h4"))
	// Deleting: a bin.
	iconBin = line("M5 7h14M10 7V4.5h4V7M7 7l.9 12.5h8.2L17 7M10.4 10.5v5.5M13.6 10.5v5.5")
	// Sound, and none: a loudspeaker, and one crossed out.
	iconSound = icon(`<path d="M4 9.5v5h3.4l4.6 4v-13l-4.6 4z"/>` + stroke("M15.5 9a4.5 4.5 0 0 1 0 6M18 6.5a8 8 0 0 1 0 11"))
	iconQuiet = icon(`<path d="M4 9.5v5h3.4l4.6 4v-13l-4.6 4z"/>` + stroke("M15.5 9.5l5 5M20.5 9.5l-5 5"))
	// What stands for a sound with no picture of its own: bars of a
	// waveform, and a note for music.
	iconWave = line("M4 10.5v3M8 7v10M12 9.5v5M16 5v14M20 10.5v3")
	iconNote = icon(stroke("M9 17.5V6l10-2v11.5") + `<path d="M6.5 15a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM16.5 13a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z"/>`)
	// The keys of the rail of the bin: the pool of media (four frames), a
	// title (a T), the captions (a line of subtitles on a screen) and the
	// sound (iconWave, below).
	iconMedia    = icon(stroke("M4 4.5h6.5v6.5H4zM13.5 4.5H20v6.5h-6.5zM4 13H10.5v6.5H4zM13.5 13H20v6.5h-6.5z"))
	iconTitle    = line("M5.5 7V5h13v2M12 5v14M9 19h6")
	iconCaptions = icon(stroke("M3.5 5.5h17v13h-17z") + stroke("M7 10.5h4M13 10.5h4M7 14h2.5M12 14h5"))
	// A picture with no small picture of it yet: a frame of film.
	iconFrame = icon(stroke("M4 5.5h16v13H4zM4 9.5h16M4 14.5h16M8 5.5v4M12 5.5v4M16 5.5v4M8 14.5v4M12 14.5v4M16 14.5v4"))
	// Turning and mirroring a video or image clip in the inspector.
	iconRotateCCW = line("M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5")
	iconRotateCW  = line("M21 12a9 9 0 1 1-3-6.7L21 8M21 3v5h-5")
	iconFlipH     = icon(stroke("M12 4v16") + stroke("M8 7l-4.5 5L8 17V7z") + `<path d="M16 7l4.5 5L16 17V7z"/>`)
	iconFlipV     = icon(stroke("M4 12h16") + stroke("M7 8l5-4.5L17 8H7z") + `<path d="M7 16l5 4.5L17 16H7z"/>`)
	// Freezing a video frame: a simple crystal.
	iconFreeze = line("M12 3v18M4.2 7.5l15.6 9M19.8 7.5l-15.6 9M9.5 5.5L12 8l2.5-2.5M9.5 18.5L12 16l2.5 2.5")
	// Visibility of a text or caption track: an open eye, and one crossed out.
	iconEye    = icon(stroke("M2.5 12s3.5-6 9.5-6 9.5 6 9.5 6-3.5 6-9.5 6-9.5-6-9.5-6z") + `<circle cx="12" cy="12" r="2.6" fill="none" stroke="#000" stroke-width="2"/>`)
	iconEyeOff = icon(stroke("M3 3l18 18") + stroke("M10.6 6.2A9.7 9.7 0 0 1 12 6c6 0 9.5 6 9.5 6a16.8 16.8 0 0 1-3.3 3.8") + stroke("M6.6 7.5A16.8 16.8 0 0 0 2.5 12s3.5 6 9.5 6c1.5 0 2.8-.3 4-.9"))
)
