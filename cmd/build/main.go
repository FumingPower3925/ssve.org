// Command build makes the site of ssve.org, ready to be served: the pages,
// the editor compiled to WebAssembly, and everything they load, each file
// that changes named by the hash of its content.
//
//	go run ./cmd/build                         # the site, in dist/
//	go run ./cmd/build -out public             # … in another folder
//	go run ./cmd/build -site-only              # pages and scripts again, around the editor already built
//	go run ./cmd/build -serve 127.0.0.1:8080   # … then serve it, as its host would
//	go run ./cmd/build -native                 # … and bin/ssve-editor, the same editor as a desktop program
//
// The site is built aside and takes the place of the folder only when it is
// whole: a build that fails leaves the last one as it was.
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/FumingPower3925/ssve.org/internal/site"
)

// buildFlags are how the editor is compiled, for the browser and for the
// desktop alike: the same from any folder (-trimpath) and any commit
// (-buildvcs=false), without symbols, and with MyGo's inspector and
// development aids left out. magefiles/magefile.go compiles with the same.
var buildFlags = []string{"-trimpath", "-buildvcs=false", "-tags", "mygo_noinspector", "-ldflags=-s -w -X github.com/egoist/mygo.production=1"}

// editor is the package of the editor, from the root of the module.
const editor = "./cmd/editor"

type options struct {
	out      string // the folder the site goes to
	native   bool   // also build the desktop editor
	siteOnly bool   // keep the editor already in out
	serve    string // the address to serve the site on, or ""
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("build: ")
	var o options
	flag.StringVar(&o.out, "out", "dist", "the folder to build the site in; what it holds is replaced")
	flag.BoolVar(&o.native, "native", false, "also build the desktop editor, as bin/ssve-editor")
	flag.BoolVar(&o.siteOnly, "site-only", false, "build the pages and scripts again and keep the editor already in -out")
	flag.StringVar(&o.serve, "serve", "", "after building, serve the site on this `address`, as 127.0.0.1:8080")
	flag.Parse()
	if flag.NArg() > 0 {
		log.Fatalf("unexpected argument %q", flag.Arg(0))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, o, os.Stdout)
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, o options, w io.Writer) error {
	root, err := moduleRoot(ctx)
	if err != nil {
		return err
	}
	out, err := safeOut(o.out)
	if err != nil {
		return err
	}
	var parts site.Parts
	if o.siteOnly {
		parts.Wasm, err = builtEditor(out)
	} else {
		parts.Wasm, err = compileEditor(ctx, root)
	}
	if err != nil {
		return err
	}
	goroot, err := goEnv(ctx, root, "GOROOT")
	if err != nil {
		return err
	}
	// wasm_exec.js is the half of the Go runtime that is JavaScript: it must
	// be the one of the toolchain that compiled the editor.
	if parts.WasmExec, err = os.ReadFile(filepath.Join(goroot, "lib", "wasm", "wasm_exec.js")); err != nil {
		return fmt.Errorf("wasm_exec.js: %w", err)
	}
	if parts.Licenses, err = licenses(ctx, root, goroot); err != nil {
		return err
	}
	files, err := site.Files(parts)
	if err != nil {
		return err
	}
	if err := replace(out, files); err != nil {
		return err
	}
	report(w, out, files)

	if o.native {
		bin := filepath.Join(root, "bin", "ssve-editor")
		if runtime.GOOS == "windows" {
			bin += ".exe"
		}
		if err := goBuild(ctx, root, nil, bin); err != nil {
			return err
		}
		fmt.Fprintf(w, "desktop editor: %s\n", bin)
	}
	if o.serve != "" {
		return serve(ctx, o.serve, out, w)
	}
	return nil
}

// goTool runs the go command in dir and returns what it prints.
func goTool(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, bytes.TrimSpace(stderr.Bytes()))
	}
	return out, nil
}

func goEnv(ctx context.Context, dir, name string) (string, error) {
	out, err := goTool(ctx, dir, nil, "env", name)
	return strings.TrimSpace(string(out)), err
}

// moduleRoot finds the folder of the module the build runs in.
func moduleRoot(ctx context.Context) (string, error) {
	mod, err := goEnv(ctx, "", "GOMOD")
	if err != nil {
		return "", err
	}
	if mod == "" || mod == os.DevNull {
		return "", errors.New("run it inside the ssve.org module")
	}
	return filepath.Dir(mod), nil
}

// goBuild compiles the editor to the file out, for the platform env names
// or else this one.
func goBuild(ctx context.Context, root string, env []string, out string) error {
	args := slices.Concat([]string{"build"}, buildFlags, []string{"-o", out, editor})
	_, err := goTool(ctx, root, env, args...)
	return err
}

// compileEditor compiles the editor for the browser and returns it.
func compileEditor(ctx context.Context, root string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "ssve-build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	wasm := filepath.Join(dir, "ssve.wasm")
	if err := goBuild(ctx, root, []string{"GOOS=js", "GOARCH=wasm"}, wasm); err != nil {
		return nil, err
	}
	return os.ReadFile(wasm)
}

// builtEditor returns the editor of the site already built in out.
func builtEditor(out string) ([]byte, error) {
	found, err := filepath.Glob(filepath.Join(out, "editor", "ssve.*.wasm"))
	if err != nil {
		return nil, err
	}
	if len(found) != 1 {
		return nil, fmt.Errorf("-site-only needs the one editor of an earlier build in %s; found %d", filepath.Join(out, "editor"), len(found))
	}
	return os.ReadFile(found[0])
}

// report lists what was built and how large it is, as it is and as a
// server sends it compressed.
func report(w io.Writer, out string, files map[string][]byte) {
	fmt.Fprintf(w, "site: %s\n", out)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		var z bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
		_, _ = zw.Write(files[name])
		_ = zw.Close()
		fmt.Fprintf(w, "  %-34s %10d bytes %10d gzip\n", name, len(files[name]), z.Len())
	}
}

// serve serves the site in dir on addr until ctx ends.
func serve(ctx context.Context, addr, dir string, w io.Writer) error {
	h, err := site.Handler(os.DirFS(dir))
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
	fmt.Fprintf(w, "serving %s on http://%s (Ctrl+C to stop)\n", dir, ln.Addr())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(end); err != nil {
		return err
	}
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
