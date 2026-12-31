//go:build js && wasm

package platform

import "github.com/FumingPower3925/ssve.org/internal/platform/web"

// Chrome reports whether the editor's window must draw its own toolbar and
// status line. In a browser the page around the window has them, as real
// buttons and a live region.
const Chrome = false

// NewHost returns the host of this build: the browser page.
func NewHost() Host { return web.NewHost() }
