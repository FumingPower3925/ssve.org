// Command editor is the SSVE video editor: a MyGo GPU interface that runs as
// a native desktop app or, built for js/wasm, inside the page's #mygo element.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	c := newController(nil, mygo.RunOnMain)
	c.h = newHost(c)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "SSVE – Super Simple Video Editor",
			Width:   1280,
			Height:  800,
			Content: ui.View(c.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
