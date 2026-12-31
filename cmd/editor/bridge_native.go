//go:build !(js && wasm)

package main

import (
	"os"
	"path/filepath"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// nativeHost is the desktop stub: there is no page, so there is no video
// preview or WebCodecs export; projects save next to the working directory.
type nativeHost struct{ c *controller }

func newHost(c *controller) host { return nativeHost{c} }

func (nativeHost) OpenFiles()                                     {}
func (nativeHost) BindAsset(id, key string)                       {}
func (nativeHost) Preview(timeline.Project, timeline.Frame, bool) {}
func (nativeHost) PreviewRect(x, y, w, h float32)                 {}
func (nativeHost) LoadProjectFile()                               {}
func (nativeHost) Export(timeline.Project)                        {}

func (nativeHost) Download(name, _ string, data []byte) {
	_ = os.WriteFile(filepath.Base(name), data, 0o644)
}

func (nativeHost) Capabilities() string {
	return "MP4 export needs the browser build (WebCodecs); this desktop build edits and saves projects only."
}
