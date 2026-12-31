// Command editor is the SSVE video editor: a MyGo interface that runs in a
// browser, built for js/wasm, inside the page's #mygo element, or natively
// as a desktop window.
//
// It only wires the parts together: the editor (internal/editor), its
// interface (internal/editor/ui) and the host of this build
// (internal/platform).
package main

import (
	"log"
	"time"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/editor/ui"
	"github.com/FumingPower3925/ssve.org/internal/platform"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

// frame is how often playback moves the playhead: about thirty times a second.
const frame = 33 * time.Millisecond

func main() {
	// The host exists before the editor, and the editor is never without
	// one. The host hears of the editor before anything can call it, and
	// tells the page it is ready only once the window is there.
	h := platform.NewHost()
	c := editor.NewController(h, editor.NewTicker(frame, mygo.RunOnMain), timeline.New("Untitled"))
	h.Attach(c)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "SSVE – Super Simple Video Editor",
			Width:   1280,
			Height:  800,
			Content: mygoui.View(ui.View(c, ui.Options{Chrome: platform.Chrome})),
		})
		h.Ready()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
