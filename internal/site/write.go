package site

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/FumingPower3925/ssve.org/public"
	"github.com/FumingPower3925/ssve.org/web"
)

// Write generates the whole static site (everything except the WebAssembly
// binary and wasm_exec.js, which the build step adds) under out.
func Write(out string) error {
	landing, err := Landing()
	if err != nil {
		return err
	}
	editor, err := Editor()
	if err != nil {
		return err
	}
	files := map[string][]byte{
		"index.html":        landing,
		"landing.js":        web.Landing,
		"editor/index.html": editor,
		"editor/bridge.js":  web.Bridge,
		"_headers":          public.Headers,
	}
	for name, data := range files {
		p := filepath.Join(out, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fmt.Errorf("site: %w", err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return fmt.Errorf("site: %w", err)
		}
	}
	return nil
}
