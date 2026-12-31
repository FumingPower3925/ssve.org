// Package platform gives the editor the host of the build it is compiled
// for: the browser page (internal/platform/web) when built for js/wasm, a
// desktop window (internal/platform/desktop) otherwise. It exists so that
// the program itself has one main for both.
package platform

import "github.com/FumingPower3925/ssve.org/internal/editor"

// Host is an editor.Host that is made before the editor it serves.
type Host interface {
	editor.Host
	// Attach gives the host its editor. Until then the host does nothing.
	Attach(c *editor.Controller)
	// Ready tells the host that the editor's window exists and that the
	// editor takes calls.
	Ready()
}
