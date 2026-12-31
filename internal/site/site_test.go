package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLandingContent(t *testing.T) {
	b, err := Landing()
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		"<!doctype html>", `<html lang="en">`, `name="viewport"`, `name="description"`,
		`type="file"`, `multiple`, `accept="video/*,audio/*,image/*"`,
		"Your videos never leave this device", "Keyboard shortcuts", `id="engine"`, `src="/landing.js"`, `href="/editor/"`,
	} {
		if !strings.Contains(strings.ToLower(s), strings.ToLower(want)) {
			t.Errorf("landing lacks %q", want)
		}
	}
	if len(b) > 40*1024 {
		t.Errorf("landing is %d bytes, budget 40 KiB", len(b))
	}
	if external(s) {
		t.Error("landing references an external URL")
	}
}

func TestEditorContent(t *testing.T) {
	b, err := Editor()
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{`role="toolbar"`, `id="mygo"`, "Open clips", "Save project", "Load project", "Export MP4", "Shortcuts", "Theme", `src="wasm_exec.js"`, `src="bridge.js"`, `id="status"`, "<dialog"} {
		if !strings.Contains(s, want) {
			t.Errorf("editor lacks %q", want)
		}
	}
	if external(s) {
		t.Error("editor references an external URL")
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"index.html", "landing.js", "editor/index.html", "editor/bridge.js", "_headers"} {
		st, err := os.Stat(filepath.Join(dir, f))
		if err != nil || st.Size() == 0 {
			t.Errorf("%s: %v", f, err)
		}
	}
	if err := Write(filepath.Join(dir, "index.html")); err == nil {
		t.Error("writing below a file should fail")
	}
}

// external reports a URL a browser would fetch; the SVG namespace in the
// inline favicon is an identifier, not a request.
func external(s string) bool {
	s = strings.ReplaceAll(s, "http://www.w3.org/2000/svg", "")
	return strings.Contains(s, "http://") || strings.Contains(s, "https://")
}
