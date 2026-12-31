package site

import (
	"bytes"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// parts stand in for the editor: Files does not look inside them.
var parts = Parts{Wasm: []byte("\x00asm, as far as the site knows"), WasmExec: []byte("// wasm_exec.js"), Licenses: []byte("notices")}

func build(t *testing.T) map[string][]byte {
	t.Helper()
	files, err := Files(parts)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// one returns the single file whose name matches pattern.
func one(t *testing.T, files map[string][]byte, pattern string) string {
	t.Helper()
	re := regexp.MustCompile("^" + pattern + "$")
	var found []string
	for name := range files {
		if re.MatchString(name) {
			found = append(found, name)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s: want one file, found %v", pattern, found)
	}
	return found[0]
}

func TestFilesAreTheWholeSite(t *testing.T) {
	files := build(t)
	wasm := one(t, files, `editor/ssve\.[0-9a-f]{8}\.wasm`)
	exec := one(t, files, `editor/wasm_exec\.[0-9a-f]{8}\.js`)
	bridge := one(t, files, `editor/bridge\.[0-9a-f]{8}\.js`)
	landing := one(t, files, `landing\.[0-9a-f]{8}\.js`)
	want := []string{"404.html", "_headers", "apple-touch-icon.png", "editor/index.html", "favicon.ico", "icon.svg", "index.html",
		"licenses.txt", "manifest.webmanifest", "og.png", "robots.txt", "sitemap.xml", wasm, exec, bridge, landing}
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(files)); !slices.Equal(got, want) {
		t.Fatalf("files:\n got %v\nwant %v", got, want)
	}
	for name, data := range files {
		if len(data) == 0 {
			t.Errorf("%s is empty", name)
		}
	}
	if !bytes.Equal(files[wasm], parts.Wasm) || !bytes.Equal(files[exec], parts.WasmExec) || !bytes.Equal(files["licenses.txt"], parts.Licenses) {
		t.Error("the parts given are not in the site as they were given")
	}

	// The pages load exactly those files, by address from the root.
	index, editor := string(files["index.html"]), string(files["editor/index.html"])
	for _, ref := range []string{`src="/` + landing + `"`, `data-wasm="/` + wasm + `"`} {
		if !strings.Contains(index, ref) {
			t.Errorf("index.html lacks %s", ref)
		}
	}
	for _, ref := range []string{`src="/` + exec + `"`, `src="/` + bridge + `"`, `data-wasm="/` + wasm + `"`} {
		if !strings.Contains(editor, ref) {
			t.Errorf("editor/index.html lacks %s", ref)
		}
	}
	if strings.Index(editor, exec) > strings.Index(editor, bridge) {
		t.Error("bridge.js runs before wasm_exec.js, which it needs")
	}
}

func TestFilesNeedTheirParts(t *testing.T) {
	for _, p := range []Parts{{}, {Wasm: parts.Wasm}, {Wasm: parts.Wasm, WasmExec: parts.WasmExec}, {WasmExec: parts.WasmExec, Licenses: parts.Licenses}} {
		if _, err := Files(p); err == nil {
			t.Errorf("Files(%d, %d, %d bytes) built a site", len(p.Wasm), len(p.WasmExec), len(p.Licenses))
		}
	}
}

func TestNamesFollowContent(t *testing.T) {
	a, b := build(t), build(t)
	if !maps.EqualFunc(a, b, bytes.Equal) {
		t.Fatal("the same parts gave two different sites")
	}
	other := parts
	other.Wasm = []byte("\x00asm of another build")
	c, err := Files(other)
	if err != nil {
		t.Fatal(err)
	}
	if one(t, a, `editor/ssve\..*\.wasm`) == one(t, c, `editor/ssve\..*\.wasm`) {
		t.Error("another editor has the same file name")
	}
	if one(t, a, `editor/bridge\..*\.js`) != one(t, c, `editor/bridge\..*\.js`) {
		t.Error("bridge.js changed its name though its content did not")
	}
	if bytes.Equal(a["index.html"], c["index.html"]) || bytes.Equal(a["editor/index.html"], c["editor/index.html"]) {
		t.Error("the pages do not name the new editor")
	}
}

func TestLandingPage(t *testing.T) {
	s := string(build(t)["index.html"])
	for _, want := range []string{
		"<!doctype html>", `<html lang="en">`, `name="viewport"`,
		`<title>SSVE – Super Simple Video Editor</title>`,
		`<meta name="description" content="` + landingDesc + `">`,
		`<link rel="canonical" href="https://ssve.org/">`,
		`<meta property="og:title"`, `<meta property="og:description"`, `<meta property="og:url" content="https://ssve.org/">`,
		`<meta property="og:image" content="https://ssve.org/og.png?v=`, `<meta property="og:image:width" content="1200">`, `<meta property="og:image:height" content="630">`,
		`<meta name="twitter:card" content="summary_large_image">`, `<meta name="twitter:image" content="https://ssve.org/og.png?v=`,
		`<link rel="icon" href="/favicon.ico?v=`, `<link rel="icon" href="/icon.svg?v=`, `<link rel="apple-touch-icon" href="/apple-touch-icon.png?v=`, `<link rel="manifest" href="/manifest.webmanifest?v=`,
		`type="file"`, `multiple`, `accept="video/*,audio/*,image/*"`, `id="engine"`, `id="handoff"`, `href="/editor/"`, `href="#main"`,
		"Your videos never leave this device", "four-track timeline", "Video, Audio, Music and Text", "WebCodecs H.264 + AAC/Opus",
		"Keyboard shortcuts", `<th scope="row">`, "<noscript>",
		"AGPL-3.0", `href="https://github.com/FumingPower3925/ssve.org"`, `href="/licenses.txt"`,
		"[hidden]{display:none!important}", ".sr:focus-visible{", ".btn{display:inline-block;text-decoration:none}",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the landing page lacks %q", want)
		}
	}
	if strings.Contains(s, `name="robots"`) {
		t.Error("the landing page is kept out of search engines")
	}
	if len(s) > 40<<10 {
		t.Errorf("the landing page is %d bytes; it should stay under 40 KiB", len(s))
	}
}

func TestEditorPage(t *testing.T) {
	s := string(build(t)["editor/index.html"])
	for _, want := range []string{
		`<title>Editor – SSVE</title>`, `<meta name="description" content="` + editorDesc + `">`, `<meta name="robots" content="noindex">`,
		`<link rel="canonical" href="https://ssve.org/editor/">`, `<meta property="og:url" content="https://ssve.org/editor/">`,
		`id="mygo"`, `id="loading"`, `<canvas id="preview"`,
		`<div id="status" role="status" aria-live="polite">`,
		`<input id="file-input" type="file" multiple accept="video/*,audio/*,image/*" hidden`,
		`<input id="project-input" type="file" accept=".json,.ssve,application/json" hidden`,
		`<dialog id="shortcuts"`, `<th scope="row">`, "Ctrl Y",
		`<dialog id="export-dialog"`, `<progress id="export-progress"`, `<button id="export-cancel" type="button">Cancel</button>`,
		`<div id="fatal" role="alert" hidden>`, `id="narrow"`, "@media(max-width:759px){#narrow{display:block}}", "<noscript>",
		"AGPL-3.0", `href="https://github.com/FumingPower3925/ssve.org"`, `href="/licenses.txt"`,
		"[hidden]{display:none!important}",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the editor page lacks %q", want)
		}
	}
	// The bar is made of real buttons, each named by what it shows.
	for cmd, label := range map[string]string{"open": "Open media", "text": "Add text", "play": "Play", "split": "Split", "delete": "Delete",
		"undo": "Undo", "redo": "Redo", "save": "Save project", "load": "Load project", "export": "Export MP4"} {
		re := regexp.MustCompile(`<button type="button"[^>]* data-cmd="` + cmd + `">` + label + `</button>`)
		if !re.MatchString(s) {
			t.Errorf("no button %q for the command %q", label, cmd)
		}
	}
	for _, b := range regexp.MustCompile(`<button[^>]*>`).FindAllString(s, -1) {
		if strings.Contains(b, "aria-label") {
			t.Errorf("%s has a name other than what it shows", b)
		}
	}
	if strings.Contains(s, `role="toolbar"`) {
		t.Error(`the bar claims role="toolbar" without the arrow keys of one`)
	}
	if editorDesc == landingDesc {
		t.Error("the editor is described as the landing page is")
	}
}

func TestNotFoundPage(t *testing.T) {
	s := string(build(t)["404.html"])
	for _, want := range []string{`<meta name="robots" content="noindex">`, `href="/"`, `href="/editor/"`, "Page not found"} {
		if !strings.Contains(s, want) {
			t.Errorf("the 404 page lacks %q", want)
		}
	}
	for _, not := range []string{`rel="canonical"`, "og:url", "<script"} {
		if strings.Contains(s, not) {
			t.Errorf("the 404 page has %q", not)
		}
	}
}

// fetched lists what a browser showing a page fetches from somewhere else
// than the site itself: scripts, styles, pictures, fonts. A link the visitor
// may follow, or an address named for others (canonical, Open Graph), is not
// fetched.
func fetched(html string) []string {
	var out []string
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`(?i)\ssrc(?:set)?\s*=\s*["']?\s*([^"'\s>]+)`),
		regexp.MustCompile(`(?i)<link\b[^>]*\brel="(?:stylesheet|icon|apple-touch-icon|manifest|preload|modulepreload|prefetch|preconnect|dns-prefetch)"[^>]*\bhref="([^"]*)"`),
		regexp.MustCompile(`(?i)<link\b[^>]*\bhref="([^"]*)"[^>]*\brel="(?:stylesheet|icon|apple-touch-icon|manifest|preload|modulepreload|prefetch|preconnect|dns-prefetch)"`),
		regexp.MustCompile(`(?i)@import\s*(?:url\()?\s*["']?([^"')\s;]+)`),
		regexp.MustCompile(`(?i)url\(\s*["']?([^"')\s]+)`),
		regexp.MustCompile(`(?i)<(?:iframe|object|embed|form)\b[^>]*\b(?:src|data|action)="([^"]*)"`),
	} {
		for _, m := range re.FindAllStringSubmatch(html, -1) {
			if u := m[1]; !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") {
				out = append(out, u)
			}
		}
	}
	return out
}

func TestPagesFetchNothingFromElsewhere(t *testing.T) {
	files := build(t)
	for _, name := range []string{"index.html", "editor/index.html", "404.html"} {
		s := string(files[name])
		if got := fetched(s); len(got) > 0 {
			t.Errorf("%s fetches %v", name, got)
		}
		// Every address outside the site is one the page only names or links to.
		for _, u := range regexp.MustCompile(`https?://[^"'\s<>)]+`).FindAllString(s, -1) {
			if !strings.HasPrefix(u, Origin+"/") && !strings.HasPrefix(u, Repo) {
				t.Errorf("%s names %s", name, u)
			}
		}
		if strings.Contains(s, "<script>") || regexp.MustCompile(`(?i)\son[a-z]+\s*=`).MatchString(s) {
			t.Errorf("%s has a script inside it, which the site's Content-Security-Policy stops", name)
		}
	}
	// The check itself catches what it is for.
	for _, bad := range []string{
		`<script src="https://cdn.example/x.js"></script>`, `<img src=//cdn.example/x.png>`, `<link rel="stylesheet" href="https://fonts.example/css">`,
		`<link href="https://fonts.example/css" rel="stylesheet">`, `<style>@import "https://fonts.example/css";</style>`,
		`<style>body{background:url(https://cdn.example/x.png)}</style>`, `<style>@font-face{src:url("//cdn.example/f.woff2")}</style>`,
		`<iframe src="https://example.com/"></iframe>`, `<img srcset="https://cdn.example/x.png 2x">`,
	} {
		if len(fetched(bad)) == 0 {
			t.Errorf("fetched(%s) found nothing", bad)
		}
	}
	for _, fine := range []string{`<a href="https://github.com/FumingPower3925/ssve.org">source</a>`, `<link rel="canonical" href="https://ssve.org/">`,
		`<meta property="og:image" content="https://ssve.org/og.png">`, `<script src="/landing.js"></script>`, `<link rel="icon" href="/favicon.ico?v=1">`} {
		if got := fetched(fine); len(got) > 0 {
			t.Errorf("fetched(%s) = %v", fine, got)
		}
	}
}

func TestScriptsKeepToThePolicy(t *testing.T) {
	files := build(t)
	for _, name := range []string{one(t, files, `editor/bridge\..*\.js`), one(t, files, `landing\..*\.js`)} {
		s := string(files[name])
		// What the Content-Security-Policy of _headers refuses: text made
		// into code or markup, and requests to anywhere else.
		for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "new Function", "importScripts", "http://", "https://"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s uses %s", name, bad)
			}
		}
		if !strings.Contains(s, "'use strict'") || !strings.Contains(s, "document.currentScript.dataset.wasm") {
			t.Errorf("%s is not strict, or does not take the editor's address from its own tag", name)
		}
	}
}

func TestManifestAndCrawlerFiles(t *testing.T) {
	files := build(t)
	var m struct {
		Name     string `json:"name"`
		StartURL string `json:"start_url"`
		Icons    []struct {
			Src   string `json:"src"`
			Type  string `json:"type"`
			Sizes string `json:"sizes"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(files["manifest.webmanifest"], &m); err != nil {
		t.Fatalf("manifest.webmanifest: %v", err)
	}
	if m.Name != siteName || m.StartURL != "/editor/" || len(m.Icons) != 2 {
		t.Fatalf("manifest: %+v", m)
	}
	for _, icon := range m.Icons {
		if !regexp.MustCompile(`^/(icon\.svg|apple-touch-icon\.png)\?v=[0-9a-f]{8}$`).MatchString(icon.Src) {
			t.Errorf("manifest icon %q is not named with its hash", icon.Src)
		}
		if !strings.Contains(string(files["index.html"]), `"`+icon.Src+`"`) {
			t.Errorf("the pages name %s otherwise than the manifest", icon.Src)
		}
	}
	if s := string(files["robots.txt"]); !strings.Contains(s, "Sitemap: "+Origin+"/sitemap.xml") || strings.Contains(s, "Disallow") {
		t.Errorf("robots.txt: %s", s)
	}
	if s := string(files["sitemap.xml"]); !strings.Contains(s, "<loc>"+Origin+"/</loc>") || strings.Contains(s, "/editor/") {
		t.Errorf("sitemap.xml lists other than the landing page: %s", s)
	}
	if s := string(files["icon.svg"]); !strings.HasPrefix(s, "<svg ") || strings.Contains(s, "<script") {
		t.Errorf("icon.svg: %s", s)
	}
}
