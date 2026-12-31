// Command build produces the deployable site and the native editor:
//
//	go run ./cmd/build            # dist/ + bin/ssve-editor
//	go run ./cmd/build -native=false
//
// It generates the static pages, compiles the MyGo editor to WebAssembly,
// copies Go's wasm_exec.js, and builds the same code as a desktop binary.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/site"
)

func main() {
	out := flag.String("out", "dist", "site output directory")
	native := flag.Bool("native", true, "also build the desktop binary into bin/")
	flag.Parse()
	if err := run(*out, *native); err != nil {
		log.Fatal(err)
	}
}

func run(out string, native bool) error {
	if err := site.Write(out); err != nil {
		return err
	}
	wasm := filepath.Join(out, "editor", "ssve.wasm")
	if err := goBuild([]string{"GOOS=js", "GOARCH=wasm"}, wasm, "-tags", "mygo_noinspector", "-ldflags=-s -w", "-trimpath"); err != nil {
		return err
	}
	root, err := goroot()
	if err != nil {
		return err
	}
	exec1, err := os.ReadFile(filepath.Join(root, "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return fmt.Errorf("build: wasm_exec.js: %w", err)
	}
	if err := os.WriteFile(filepath.Join(out, "editor", "wasm_exec.js"), exec1, 0o644); err != nil {
		return err
	}
	if native {
		return goBuild(nil, filepath.Join("bin", "ssve-editor"), "-trimpath", "-ldflags=-s -w")
	}
	return nil
}

func goroot() (string, error) {
	b, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return "", fmt.Errorf("build: go env: %w", err)
	}
	return strings.TrimSpace(string(b)), nil
}

func goBuild(env []string, out string, flags ...string) error {
	args := append([]string{"build"}, flags...)
	args = append(args, "-o", out, "./cmd/editor")
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("build: go %s: %w", strings.Join(args, " "), err)
	}
	return nil
}
