//go:build !(js && wasm)

package platform

import "github.com/FumingPower3925/ssve.org/internal/platform/desktop"

// Chrome reports whether the editor's window must draw its own toolbar and
// status line. A desktop window has nothing around it that could.
const Chrome = true

// NewHost returns the host of this build: a desktop window.
func NewHost() Host { return desktop.NewHost() }
