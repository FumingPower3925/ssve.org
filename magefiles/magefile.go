//go:build mage

// How to run them, from the root of the repository or from magefiles/:
//
//	mage -l                                       # list the targets
//	mage                                          # the site, in dist/ (mage build)
//	go tool -modfile=magefiles/go.mod mage check  # any target, without installing mage
//
// Everything goes through the Go toolchain: cmd/build makes the site, the
// rest are plain go commands. Every target runs in the root of the
// repository, whichever folder mage was started in.

// The tasks of ssve.org.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

// Default is the target of a plain "mage".
var Default = Build

// module is the path of the module the targets work on.
const module = "github.com/FumingPower3925/ssve.org"

// buildFlags are the flags cmd/build compiles the editor with (a test of
// cmd/build holds the two together).
var buildFlags = []string{"-trimpath", "-buildvcs=false", "-tags", "mygo_noinspector", "-ldflags=-s -w -X github.com/egoist/mygo.production=1"}

// wasm is the environment of the go command for the browser build.
var wasm = map[string]string{"GOOS": "js", "GOARCH": "wasm"}

// golangciLint is the version of golangci-lint the configuration is
// written for, and the one CI runs.
const golangciLint = "v2.16.0"

func init() {
	root, err := repoRoot()
	if err == nil {
		err = os.Chdir(root)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "mage:", err)
		os.Exit(1)
	}
}

// repoRoot returns the folder of the ssve.org module that holds the
// working folder, so that mage works from magefiles/ or any other folder
// below the root.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if b, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil && modulePath(b) == module {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("run it inside the %s module", module)
		}
		dir = parent
	}
}

// modulePath returns the path the go.mod file gomod declares, or "".
func modulePath(gomod []byte) string {
	for line := range strings.Lines(string(gomod)) {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "module" {
			return strings.Trim(f[1], `"`)
		}
	}
	return ""
}

// Build builds the whole site, with the editor in WebAssembly, in dist/.
func Build() error {
	return buildSite("-native=false", "-out", "dist")
}

// Site builds the pages and scripts again, around the editor already in dist/.
func Site() error {
	return buildSite("-site-only")
}

// Serve builds the site and serves it on 127.0.0.1:8080, as its host would.
func Serve() error {
	return buildSite("-serve", "127.0.0.1:8080")
}

// Native builds the editor as a desktop program, in bin/.
func Native() error {
	out := filepath.Join("bin", "ssve-editor")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	return compileEditor(nil, out)
}

// Wasm builds the editor alone for the browser, as bin/ssve.wasm: does it build, how large is it.
func Wasm() error {
	return compileEditor(wasm, filepath.Join("bin", "ssve.wasm"))
}

// Test runs the tests natively, with the race detector.
func Test() error {
	return sh.RunV("go", "test", "-race", "-count=1", "./...")
}

// TestWasm runs the tests of internal/ in WebAssembly, under Node.
func TestWasm() error {
	goroot, err := sh.Output("go", "env", "GOROOT")
	if err != nil {
		return err
	}
	env := map[string]string{
		"GOOS":   "js",
		"GOARCH": "wasm",
		"PATH":   os.Getenv("PATH") + string(os.PathListSeparator) + filepath.Join(goroot, "lib", "wasm"),
	}
	return sh.RunWithV(env, "go", "test", "-count=1", "./internal/...")
}

// Fuzz runs each fuzz test for FUZZTIME (15s if unset).
func Fuzz() error {
	fuzztime := cmp.Or(os.Getenv("FUZZTIME"), "15s")
	for _, f := range []struct{ name, pkg string }{
		{"FuzzLoad", "./internal/project"},
		{"FuzzCommandsKeepInvariants", "./internal/timeline"},
		{"FuzzMux", "./internal/mp4mux"},
		{"FuzzParseSRT", "./internal/subtitles"},
		{"FuzzParseVTT", "./internal/subtitles"},
		{"FuzzSegment", "./internal/subtitles"},
		{"FuzzAgentToolsKeepInvariants", "./internal/agent"},
	} {
		if err := sh.RunV("go", "test", "-run=^$", "-fuzz=^"+f.name+"$", "-fuzztime="+fuzztime, f.pkg); err != nil {
			return err
		}
	}
	return nil
}

// Vet runs go vet natively, for WebAssembly, and on the magefiles.
func Vet() error {
	return errors.Join(
		sh.RunV("go", "vet", "./..."),
		sh.RunWithV(wasm, "go", "vet", "-tags", "mygo_noinspector", "./..."),
		sh.RunV("go", "-C", "magefiles", "vet", "-tags", "mage", "./..."),
	)
}

// Fix fails if go fix would change anything, natively, for WebAssembly or in the magefiles.
func Fix() error {
	return errors.Join(
		sh.RunV("go", "fix", "-diff", "./..."),
		sh.RunWithV(wasm, "go", "fix", "-diff", "./cmd/editor"),
		sh.RunV("go", "-C", "magefiles", "fix", "-diff", "-tags", "mage", "./..."),
	)
}

// Fmt fails if a Go file is not formatted with gofmt, and names it.
func Fmt() error {
	out, err := sh.Output("gofmt", "-l", ".")
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("not formatted with gofmt:\n%s", out)
	}
	return nil
}

// Lint runs golangci-lint natively, for WebAssembly, and on the magefiles.
//
// It runs the golangci-lint found on PATH, or the one GOLANGCI_LINT names;
// .golangci.yml is written for the version in golangciLint.
func Lint(ctx context.Context) error {
	bin := cmp.Or(os.Getenv("GOLANGCI_LINT"), "golangci-lint")
	if _, err := exec.LookPath(bin); err != nil {
		return fmt.Errorf("golangci-lint %s is needed: https://golangci-lint.run/docs/welcome/install/ (%w)", golangciLint, err)
	}
	// magefiles/ is a module of its own: golangci-lint lints it from
	// there, and finds the configuration of the root on its own.
	inMagefiles := exec.CommandContext(ctx, bin, "run", "--build-tags=mage", "./...")
	inMagefiles.Dir = "magefiles"
	inMagefiles.Stdout, inMagefiles.Stderr = os.Stdout, os.Stderr
	return errors.Join(
		sh.RunV(bin, "run", "./..."),
		sh.RunWithV(wasm, bin, "run", "--build-tags=mygo_noinspector", "./..."),
		inMagefiles.Run(),
	)
}

// Check runs every check that needs only Go and Node: Fmt, Fix, Vet, Test and TestWasm.
func Check() {
	mg.SerialDeps(Fmt, Fix, Vet, Test, TestWasm)
}

// Smoke builds the site in a temporary folder and checks it in a real browser.
//
// CHROME names the Chromium to drive (chrome-headless-shell if unset) and
// NODEFLAGS any flags for Node (--experimental-websocket on Node 20).
func Smoke() error {
	tmp, err := os.MkdirTemp("", "ssve-smoke-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	out := filepath.Join(tmp, "dist")
	if err := buildSite("-native=false", "-out", out); err != nil {
		return err
	}
	chrome := cmp.Or(os.Getenv("CHROME"), "chrome-headless-shell")
	return sh.RunV("node", slices.Concat(strings.Fields(os.Getenv("NODEFLAGS")), []string{filepath.Join("scripts", "smoke.mjs"), out, chrome})...)
}

// Clean removes dist/ and bin/.
func Clean() error {
	return errors.Join(sh.Rm("dist"), sh.Rm("bin"))
}

// buildSite runs cmd/build with args.
func buildSite(args ...string) error {
	return sh.RunV("go", slices.Concat([]string{"run", "./cmd/build"}, args)...)
}

// compileEditor compiles the editor to the file out, for the platform env
// names or else this one.
func compileEditor(env map[string]string, out string) error {
	return sh.RunWithV(env, "go", slices.Concat([]string{"build"}, buildFlags, []string{"-o", out, "./cmd/editor"})...)
}
