package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/FumingPower3925/ssve.org/internal/site"
)

// fake is a site around something that is not an editor: these tests do
// not compile one.
func fake(t *testing.T, wasm string) map[string][]byte {
	t.Helper()
	files, err := site.Files(site.Parts{Wasm: []byte(wasm), WasmExec: []byte("// wasm_exec.js"), Licenses: []byte("notices")})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSafeOut(t *testing.T) {
	work := t.TempDir()
	t.Chdir(work)
	t.Setenv("HOME", filepath.Join(work, "home", "me"))
	write(t, filepath.Join(work, "module", "go.mod"), "module x\n")
	write(t, filepath.Join(work, "notes", "todo.txt"), "do not lose me\n")
	write(t, filepath.Join(work, "file"), "a file\n")
	if err := os.MkdirAll(filepath.Join(work, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(work, "home", "me"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replace(filepath.Join(work, "dist"), fake(t, "one")); err != nil {
		t.Fatal(err)
	}

	for _, out := range []string{"", " ", "/", ".", "..", "../..", "./", work, filepath.Dir(work), "module", "notes", "file", "home/me", "home", "dist/.."} {
		if got, err := safeOut(out); err == nil {
			t.Errorf("safeOut(%q) = %q: it would have been replaced", out, got)
		}
	}
	for _, out := range []string{"dist", "./dist", "new", "new/deeper", "empty", "home/me/site", filepath.Join(work, "dist")} {
		got, err := safeOut(out)
		if err != nil {
			t.Errorf("safeOut(%q): %v", out, err)
			continue
		}
		if !filepath.IsAbs(got) || !strings.HasPrefix(got, work+string(filepath.Separator)) {
			t.Errorf("safeOut(%q) = %q", out, got)
		}
	}
	// Nothing was touched by asking.
	if b, err := os.ReadFile(filepath.Join(work, "notes", "todo.txt")); err != nil || string(b) != "do not lose me\n" {
		t.Errorf("notes: %q, %v", b, err)
	}
}

func TestReplace(t *testing.T) {
	parent := t.TempDir()
	out := filepath.Join(parent, "sub", "dist")
	first, second := fake(t, "one"), fake(t, "two")
	if err := replace(out, first); err != nil {
		t.Fatal(err)
	}
	same := func(want map[string][]byte) {
		t.Helper()
		n := 0
		err := filepath.WalkDir(out, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(out, p)
			b, err := os.ReadFile(p)
			if err != nil || !bytes.Equal(b, want[filepath.ToSlash(rel)]) {
				t.Errorf("%s is not as built (%v)", rel, err)
			}
			if st, _ := d.Info(); st.Mode().Perm() != 0o644 {
				t.Errorf("%s has mode %v", rel, st.Mode())
			}
			n++
			return nil
		})
		if err != nil || n != len(want) {
			t.Errorf("%d files, want %d (%v)", n, len(want), err)
		}
	}
	same(first)
	if st, err := os.Stat(out); err != nil || st.Mode().Perm() != 0o755 {
		t.Errorf("the folder has mode %v (%v): a server could not read it", st.Mode(), err)
	}
	// A second build takes the place of the first, whole: the editor of
	// the first is gone with it.
	if err := replace(out, second); err != nil {
		t.Fatal(err)
	}
	same(second)
	if left, _ := os.ReadDir(filepath.Dir(out)); len(left) != 1 {
		t.Errorf("left beside the site: %v", left)
	}

	// A build that fails leaves the last one as it was, and nothing else.
	bad := map[string][]byte{"index.html": []byte("x"), "../escape.txt": []byte("x")}
	if err := replace(out, bad); err == nil {
		t.Fatal("a file outside the site was written")
	}
	same(second)
	if left, _ := os.ReadDir(filepath.Dir(out)); len(left) != 1 {
		t.Errorf("left beside the site after a failed build: %v", left)
	}
	if _, err := os.Stat(filepath.Join(parent, "sub", "escape.txt")); err == nil {
		t.Error("escape.txt was written")
	}
}

func TestLicenses(t *testing.T) {
	ctx := t.Context()
	root, err := moduleRoot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	goroot, err := goEnv(ctx, root, "GOROOT")
	if err != nil {
		t.Fatal(err)
	}
	b, err := licenses(ctx, root, goroot)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		"AGPL-3.0", site.Repo, site.Origin,
		"Go, its standard library and runtime (go1.", "Redistribution and use in source and binary forms",
		"github.com/egoist/mygo v", "maragu.dev/gomponents v", "golang.org/x/text v", "github.com/go-text/typesetting v",
		"MIT License", "Permission is hereby granted, free of charge",
		// The speech recognizer of the auto-captions, its models and what they rest on.
		"https://github.com/dkaraush/tinyasr", "82df8aaa266baacd80f54f80459028dd24e55b31", "Apache License, Version 2.0 (tinyasr and its models)",
		"Apache License\n                           Version 2.0, January 2004", "Silero VAD (MIT License)", "Copyright (c) 2020-present Silero Team",
		"YODAS v3", "CC BY 3.0", "https://creativecommons.org/licenses/by/3.0/",
		// The Catalan pack of Softcatalà and the corpora it was trained on.
		"softcatala/tinyasr-ca (Apache License 2.0)", "https://huggingface.co/softcatala/tinyasr-ca", "ParlamentParla v3", "Barcelona Supercomputing Center",
		"CC BY 4.0", "https://creativecommons.org/licenses/by/4.0/", "Common Voice Catalan 28",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("licenses.txt lacks %q", want)
		}
	}
	if strings.Contains(s, "github.com/FumingPower3925/ssve.org v") || strings.Contains(s, "\r") {
		t.Error("licenses.txt lists the site itself, or has carriage returns")
	}
	again, err := licenses(ctx, root, goroot)
	if err != nil || !bytes.Equal(b, again) {
		t.Errorf("licenses.txt is not the same twice (%v)", err)
	}
	// Each module is there once, in order.
	var last string
	for _, m := range regexp.MustCompile(`(?m)^={78}\n(\S+) v\S+\n={78}$`).FindAllStringSubmatch(s, -1) {
		if m[1] <= last {
			t.Errorf("%s comes after %s", m[1], last)
		}
		last = m[1]
	}
	if last == "" {
		t.Error("no module is listed")
	}
}

func TestNoticeNames(t *testing.T) {
	for name, want := range map[string]bool{"LICENSE": true, "LICENSE.txt": true, "LICENCE.md": true, "license-MIT": true, "COPYING": true, "NOTICE": true, "NOTICE.md": true,
		"LICENSES": false, "licenser.go": false, "PATENTS": false, "README.md": false, "notices.go": false} {
		if got := notice.MatchString(name); got != want {
			t.Errorf("notice(%q) = %v", name, got)
		}
	}
}

func TestSiteOnly(t *testing.T) {
	ctx := t.Context()
	out := filepath.Join(t.TempDir(), "dist")
	if err := replace(out, fake(t, "the editor of an earlier build")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(out, "stale.txt"), "from an earlier build\n")
	var log bytes.Buffer
	if err := run(ctx, options{out: out, siteOnly: true}, &log); err != nil {
		t.Fatal(err)
	}
	// The editor is kept, under the name of its content; the rest is new.
	wasm, _ := filepath.Glob(filepath.Join(out, "editor", "ssve.*.wasm"))
	if len(wasm) != 1 {
		t.Fatalf("editors: %v", wasm)
	}
	if b, _ := os.ReadFile(wasm[0]); string(b) != "the editor of an earlier build" {
		t.Errorf("the editor was not kept: %q", b)
	}
	if _, err := os.Stat(filepath.Join(out, "stale.txt")); err == nil {
		t.Error("a file of the earlier build is still there")
	}
	root, _ := moduleRoot(ctx)
	goroot, _ := goEnv(ctx, root, "GOROOT")
	want, err := os.ReadFile(filepath.Join(goroot, "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		t.Fatal(err)
	}
	exec, _ := filepath.Glob(filepath.Join(out, "editor", "wasm_exec.*.js"))
	if len(exec) != 1 {
		t.Fatalf("wasm_exec.js: %v", exec)
	}
	if got, _ := os.ReadFile(exec[0]); !bytes.Equal(got, want) {
		t.Error("wasm_exec.js is not the one of this Go toolchain")
	}
	page, _ := os.ReadFile(filepath.Join(out, "editor", "index.html"))
	for _, f := range []string{wasm[0], exec[0]} {
		if !bytes.Contains(page, []byte(`"/editor/`+filepath.Base(f)+`"`)) {
			t.Errorf("the editor's page does not load %s", filepath.Base(f))
		}
	}
	if b, _ := os.ReadFile(filepath.Join(out, "licenses.txt")); !bytes.Contains(b, []byte("github.com/egoist/mygo v")) {
		t.Error("licenses.txt is not the real one")
	}
	for _, want := range []string{"site: " + out, "editor/" + filepath.Base(wasm[0]), "index.html", "gzip"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the report lacks %q:\n%s", want, log.String())
		}
	}

	// With no earlier build there is no editor to keep.
	if err := run(ctx, options{out: filepath.Join(t.TempDir(), "dist"), siteOnly: true}, io.Discard); err == nil || !strings.Contains(err.Error(), "-site-only") {
		t.Errorf("a site was built around no editor: %v", err)
	}
	// A folder that must not be replaced is refused before anything is built.
	if err := run(ctx, options{out: "."}, io.Discard); err == nil {
		t.Error("the folder the build runs in was taken as -out")
	}
}

// lines gives each line written to it to a channel.
type lines chan string

func (l lines) Write(p []byte) (int, error) {
	for s := range strings.Lines(string(p)) {
		l <- s
	}
	return len(p), nil
}

func TestServe(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dist")
	files := fake(t, "an editor")
	if err := replace(out, files); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	said := make(lines, 4)
	done := make(chan error, 1)
	go func() { done <- serve(ctx, "127.0.0.1:0", out, said) }()
	var base string
	select {
	case line := <-said:
		base = regexp.MustCompile(`http://127\.0\.0\.1:\d+`).FindString(line)
	case err := <-done:
		t.Fatalf("serve ended: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("serve said nothing")
	}
	if base == "" {
		t.Fatal("serve did not say where it listens")
	}
	for path, want := range map[string]struct {
		status int
		body   string
		cache  string
	}{
		"/":        {http.StatusOK, "index.html", "no-cache"},
		"/editor/": {http.StatusOK, "editor/index.html", "no-cache"},
		"/nope":    {http.StatusNotFound, "404.html", ""},
		"/og.png":  {http.StatusOK, "og.png", "public, max-age=31536000, immutable"},
	} {
		res, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != want.status || !bytes.Equal(body, files[want.body]) || res.Header.Get("Cache-Control") != want.cache {
			t.Errorf("%s: status %d, %d bytes, Cache-Control %q", path, res.StatusCode, len(body), res.Header.Get("Cache-Control"))
		}
		if !strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("%s: no Content-Security-Policy", path)
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve ended with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop")
	}

	// It does not serve what is not a site, nor on an address it cannot have.
	if err := serve(t.Context(), "127.0.0.1:0", t.TempDir(), io.Discard); err == nil {
		t.Error("a folder with no _headers was served")
	}
	if err := serve(t.Context(), "256.0.0.1:1", out, io.Discard); err == nil {
		t.Error("serve listened on 256.0.0.1")
	}
}

func TestGoToolSaysWhatFailed(t *testing.T) {
	_, err := goTool(t.Context(), t.TempDir(), nil, "build", "./nope")
	if err == nil || !strings.Contains(err.Error(), "go build ./nope") || !strings.Contains(err.Error(), "\n") {
		t.Fatalf("err = %v", err)
	}
	t.Chdir(t.TempDir())
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")
	if root, err := moduleRoot(t.Context()); err == nil {
		t.Errorf("a module was found outside one: %s", root)
	}
}

func TestBuiltEditor(t *testing.T) {
	out := t.TempDir()
	if _, err := builtEditor(out); err == nil {
		t.Error("an editor was found in an empty folder")
	}
	write(t, filepath.Join(out, "editor", "ssve.11111111.wasm"), "one")
	if b, err := builtEditor(out); err != nil || string(b) != "one" {
		t.Errorf("%q, %v", b, err)
	}
	write(t, filepath.Join(out, "editor", "ssve.22222222.wasm"), "two")
	if _, err := builtEditor(out); err == nil {
		t.Error("one of two editors was chosen")
	}
}

// Mage compiles the editor by itself for a quick check (mage native, mage
// wasm). It must do so as this command does.
func TestMagefileCompilesTheSameWay(t *testing.T) {
	root, err := moduleRoot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "magefiles", "magefile.go"))
	if err != nil {
		t.Fatal(err)
	}
	quoted := make([]string, len(buildFlags))
	for i, f := range buildFlags {
		quoted[i] = strconv.Quote(f)
	}
	want := "var buildFlags = []string{" + strings.Join(quoted, ", ") + "}"
	if !strings.Contains(string(b), want) {
		t.Errorf("magefiles/magefile.go does not compile with %s", want)
	}
}
