package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGoroot(t *testing.T) {
	r, err := goroot()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r, "lib", "wasm", "wasm_exec.js")); err != nil {
		t.Fatalf("wasm_exec.js missing from GOROOT: %v", err)
	}
}

func TestGoBuildReportsFailure(t *testing.T) {
	// ./cmd/editor does not exist relative to a temp dir.
	t.Chdir(t.TempDir())
	if err := goBuild(nil, "x"); err == nil {
		t.Fatal("expected a build error")
	}
}
