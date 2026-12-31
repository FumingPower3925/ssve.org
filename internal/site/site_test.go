package site

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/palette"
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
	theme := one(t, files, `theme\.[0-9a-f]{8}\.js`)
	want := []string{"404.html", "_headers", "apple-touch-icon.png", "editor/index.html", "favicon.ico", "icon.svg", "index.html",
		"licenses.txt", "manifest.webmanifest", "og.png", "robots.txt", "sitemap.xml", wasm, exec, bridge, landing, theme}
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
	// The look is set by one script on every page, in its head and waited
	// for: a page is never painted in a look it then leaves.
	for _, name := range []string{"index.html", "editor/index.html", "404.html"} {
		page := string(files[name])
		tag := `<script src="/` + theme + `"></script>`
		if at := strings.Index(page, tag); at < 0 || at > strings.Index(page, "</head>") {
			t.Errorf("%s does not load %s in its head", name, theme)
		}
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
		`<meta name="theme-color" content="` + palette.Light.Background + `" media="(prefers-color-scheme: light)">`,
		`<meta name="theme-color" content="` + palette.Dark.Background + `" media="(prefers-color-scheme: dark)">`,
		`type="file"`, `multiple`, `accept="video/*,audio/*,image/*"`, `id="engine"`, `id="handoff"`, `href="/editor/"`, `href="#main"`,
		`<label id="drop" for="files">`, "Drop video, audio or image files here", `<a class="btn primary big" href="/editor/">Open editor</a>`,
		`<button id="btn-theme" type="button"`, `<span id="theme-name">Auto</span>`,
		`<svg viewBox="0 0 640 420" role="img" aria-label="`, `id="features"`, `id="shortcuts"`,
		"Your videos never leave this device", "four-track timeline", "Video, Audio, Music and Text", "WebCodecs H.264 + AAC/Opus",
		"Keyboard shortcuts", `<th scope="row">`, "<noscript>",
		"AGPL-3.0", `href="https://github.com/FumingPower3925/ssve.org"`, `href="/licenses.txt"`,
		"[hidden]{display:none!important}", ".sr:focus-visible{", ".btn{display:inline-block;text-decoration:none}",
		"@media(prefers-reduced-motion:reduce)", "#drop.over{",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the landing page lacks %q", want)
		}
	}
	// One way in stands out: the others are plain.
	if n := strings.Count(s, `class="btn primary`); n != 1 {
		t.Errorf("the landing page has %d main buttons", n)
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
		`<dialog id="shortcuts"`, `<th scope="row">`, `<kbd>Ctrl</kbd> <kbd>Y</kbd>`, `<kbd>?</kbd>`,
		`<dialog id="export-dialog"`, `<div id="export-options">`, `<div id="export-run" tabindex="-1" hidden>`,
		`<button id="export-close" type="button">Close</button>`, `<button id="export-start" type="button" class="primary" autofocus>Export MP4</button>`,
		`<progress id="export-progress"`, `id="export-percent"`, `id="export-elapsed"`, `id="export-eta"`, `id="export-codec"`,
		`<button id="export-cancel" type="button">Cancel</button>`,
		`<button id="btn-theme" type="button"`, `<span id="theme-name">Auto</span>`, `<button id="btn-shortcuts" type="button"`,
		`<div id="fatal" role="alert" hidden>`, `id="narrow"`, "@media(max-width:759px){#narrow{display:block}}", "<noscript>",
		"AGPL-3.0", `href="https://github.com/FumingPower3925/ssve.org"`, `href="/licenses.txt"`,
		"[hidden]{display:none!important}", "@media(prefers-reduced-motion:reduce)",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the editor page lacks %q", want)
		}
	}
	// The bar is made of real buttons, each named by what it shows.
	for cmd, label := range map[string]string{"open": "Open media", "text": "Add text", "play": "Play", "split": "Split", "delete": "Delete",
		"undo": "Undo", "redo": "Redo", "save": "Save project", "load": "Load project", "export": "Export MP4"} {
		re := regexp.MustCompile(`<button type="button"[^>]* data-cmd="` + cmd + `">` + label + `</button>`)
		tag := re.FindString(s)
		if tag == "" {
			t.Errorf("no button %q for the command %q", label, cmd)
			continue
		}
		// A new project has nothing to undo, redo, split or delete: those
		// buttons start out saying so, and the editor says when that changes.
		idle := cmd == "undo" || cmd == "redo" || cmd == "split" || cmd == "delete"
		if got := strings.Contains(tag, `aria-disabled="true"`); got != idle {
			t.Errorf("%s: aria-disabled is %t, want %t", tag, got, idle)
		}
		// The film is the one thing the bar is there to get to.
		if got := strings.Contains(tag, `class="primary"`); got != (cmd == "export") {
			t.Errorf("%s: a main button is %t", tag, got)
		}
		if strings.Contains(tag, " disabled") {
			t.Errorf("%s cannot be reached with the keyboard", tag)
		}
	}
	// The sizes of film on offer are the editor's, and one quality is chosen.
	for _, f := range editor.Formats() {
		radio := fmt.Sprintf(`<input type="radio" name="export-format" value="%dx%d">`, f.Width, f.Height)
		if !strings.Contains(s, radio) || !strings.Contains(s, "<b>"+f.Name+"</b>") || !strings.Contains(s, fmt.Sprintf("<small>%d × %d</small>", f.Width, f.Height)) {
			t.Errorf("the export does not offer %s, %d by %d", f.Name, f.Width, f.Height)
		}
	}
	if n := strings.Count(s, `name="export-format"`); n != len(editor.Formats()) {
		t.Errorf("the export offers %d sizes; the editor has %d", n, len(editor.Formats()))
	}
	for _, want := range []string{`<input type="radio" name="export-quality" value="standard" checked>`, `<input type="radio" name="export-quality" value="high">`, "<b>Standard</b>", "<b>High</b>"} {
		if !strings.Contains(s, want) {
			t.Errorf("the export lacks %q", want)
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
	for _, want := range []string{`<meta name="robots" content="noindex">`, `href="/"`, `href="/editor/"`, "Page not found", "Error 404",
		`<a class="btn primary" href="/editor/">Open editor</a>`, `<svg class="strip"`} {
		if !strings.Contains(s, want) {
			t.Errorf("the 404 page lacks %q", want)
		}
	}
	for _, not := range []string{`rel="canonical"`, "og:url", "data-wasm", "<button"} {
		if strings.Contains(s, not) {
			t.Errorf("the 404 page has %q", not)
		}
	}
	// Its one script is the one that sets the look: the page is shown for
	// any address, and does nothing but lead back.
	if n := strings.Count(s, "<script"); n != 1 || !regexp.MustCompile(`<script src="/theme\.[0-9a-f]{8}\.js"></script>`).MatchString(s) {
		t.Errorf("the 404 page has %d scripts", n)
	}
}

// styleOf returns the style sheet inside a page.
func styleOf(t *testing.T, page string) string {
	t.Helper()
	from, to := strings.Index(page, "<style>"), strings.Index(page, "</style>")
	if from < 0 || to < from || strings.Count(page, "<style>") != 1 {
		t.Fatal("a page has not one style sheet")
	}
	return page[from+len("<style>") : to]
}

// The pages have no colour of their own: every one in their sheets is the
// palette's, which the editor's own interface is made of too, and which is
// checked for contrast where it is written.
func TestStylesUseThePalette(t *testing.T) {
	known := map[string]bool{}
	for _, c := range []palette.Colors{palette.Light, palette.Dark} {
		v := reflect.ValueOf(c)
		for _, field := range v.Fields() {
			known[field.String()] = true
		}
	}
	for _, c := range []string{palette.ClipVideo, palette.ClipAudio, palette.ClipMusic, palette.ClipText, palette.OnClip, palette.PlayheadLight, palette.PlayheadDark} {
		known[c] = true
	}
	files := build(t)
	used := map[string]bool{}
	for _, name := range []string{"index.html", "editor/index.html", "404.html"} {
		css := styleOf(t, string(files[name]))
		for _, c := range regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`).FindAllString(css, -1) {
			if len(c) == 4 { // #rgb is #rrggbb
				c = "#" + strings.Repeat(c[1:2], 2) + strings.Repeat(c[2:3], 2) + strings.Repeat(c[3:4], 2)
			}
			if !known[strings.ToLower(c)] {
				t.Errorf("%s: %s is no colour of the palette", name, c)
			}
		}
		// Every property a rule reads is one the sheet sets.
		set := map[string]bool{}
		for _, m := range regexp.MustCompile(`(--[a-z]+):`).FindAllStringSubmatch(css, -1) {
			set[m[1]] = true
		}
		for _, m := range regexp.MustCompile(`var\((--[a-z]+)\)`).FindAllStringSubmatch(css, -1) {
			used[m[1]] = true
			if !set[m[1]] {
				t.Errorf("%s reads %s, which is not set", name, m[1])
			}
		}
		for prop := range set {
			if name == "404.html" && !used[prop] {
				t.Errorf("no page reads %s", prop) // the last page: all are counted
			}
		}
		for _, want := range []string{
			"--bg:" + palette.Light.Background, "--bg:" + palette.Dark.Background, "--card:" + palette.Light.Surface, "--card:" + palette.Dark.Surface,
			"--fg:" + palette.Light.Text, "--mut:" + palette.Dark.TextMuted, "--acc:" + palette.Light.Accent, "--focus:" + palette.Dark.Focus,
			fmt.Sprintf("--r:%dpx", palette.Radius), fmt.Sprintf("--rp:%dpx", palette.Panel),
			"@media(prefers-color-scheme:dark){:root{", ":root[data-theme=light]{color-scheme:light;", ":root[data-theme=dark]{color-scheme:dark;",
			"font:16px/1.55 " + font,
		} {
			if !strings.Contains(css, want) {
				t.Errorf("%s: the sheet lacks %q", name, want)
			}
		}
	}
	// The editor's page is in the size of type the editor draws in.
	if css := styleOf(t, string(files["editor/index.html"])); !strings.Contains(css, fmt.Sprintf("font-size:%dpx", palette.FontSize)) {
		t.Errorf("the editor's page is not set in %d px", palette.FontSize)
	}
}

// The shortcuts are listed twice, on the landing page and in the editor's
// dialog: both from one list, each key on a key cap.
func TestShortcutsAreListedOnBothPages(t *testing.T) {
	files := build(t)
	for _, name := range []string{"index.html", "editor/index.html"} {
		s := string(files[name])
		rows := 0
		for _, group := range shortcuts {
			if !strings.Contains(s, "<h3>"+group.name+"</h3>") {
				t.Errorf("%s: no group %q", name, group.name)
			}
			for _, k := range group.list {
				rows++
				if !strings.Contains(s, "<td>"+k.does+"</td>") {
					t.Errorf("%s: no shortcut that does %q", name, k.does)
				}
				if k.keys == "" && k.mouse == "" || k.does == "" {
					t.Errorf("a shortcut of %s is half written: %+v", group.name, k)
				}
			}
		}
		if got := strings.Count(s, `<th scope="row">`); got != rows {
			t.Errorf("%s lists %d shortcuts of %d", name, got, rows)
		}
		for _, want := range []string{
			`<th scope="row"><kbd>Space</kbd></th>`, `<th scope="row"><kbd>Shift</kbd> <kbd>←</kbd> <kbd>→</kbd></th>`,
			`<th scope="row"><kbd>Delete</kbd> or <kbd>Backspace</kbd></th>`, `<th scope="row"><kbd>Ctrl/⌘</kbd> + wheel</th>`,
			`<th scope="row">Drag a clip</th>`, `<th scope="row"><kbd>Ctrl/⌘</kbd> <kbd>S</kbd></th>`, `<th scope="row"><kbd>F6</kbd></th>`,
		} {
			if !strings.Contains(s, want) {
				t.Errorf("%s lacks %s", name, want)
			}
		}
		if strings.Contains(s, "<kbd>or</kbd>") || strings.Contains(s, "<kbd></kbd>") {
			t.Errorf("%s has a key cap that is no key", name)
		}
	}
}

// The drawings are SVG that a browser reads without a complaint, and they
// show what the editor has: its four tracks, in their colours, and the
// colours a text is offered in.
func TestDrawings(t *testing.T) {
	for name, art := range map[string]string{"editor": editorArt(), "lost": lostArt(), "mark": markArt, "theme": themeArt, "drop": dropArt, "check": checkArt} {
		d := xml.NewDecoder(strings.NewReader(art))
		for {
			if _, err := d.Token(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Errorf("%s: %v", name, err)
				break
			}
		}
		if !strings.HasPrefix(art, "<svg ") || !strings.HasSuffix(art, "</svg>") || strings.Contains(art, "url(") || strings.Contains(art, "href") || strings.Contains(art, "<script") {
			t.Errorf("%s is not a drawing that stands alone", name)
		}
	}
	art := editorArt()
	for _, want := range []string{">Video<", ">Audio<", ">Music<", ">Text<", palette.ClipVideo, palette.ClipAudio, palette.ClipMusic, palette.ClipText, `fill="` + palette.Plate + `"`} {
		if !strings.Contains(art, want) {
			t.Errorf("the drawing of the editor lacks %s", want)
		}
	}
	var offered []string
	for _, c := range editor.TextColors() {
		offered = append(offered, c.Color)
	}
	if !slices.Equal(artSwatches, offered) {
		t.Errorf("the drawing shows the text colours %v; the editor offers %v", artSwatches, offered)
	}
	if a, b := editorArt(), editorArt(); a != b {
		t.Error("the drawing differs from one build to the next")
	}
}

// What the page offers of the export is what the editor and the script
// make of it.
func TestExportChoicesMatchTheEditor(t *testing.T) {
	var offered []editor.Format
	for _, f := range formats {
		offered = append(offered, editor.Format{Name: f.name, Width: f.width, Height: f.height})
	}
	if !slices.Equal(offered, editor.Formats()) {
		t.Errorf("the page offers %v; the editor has %v", offered, editor.Formats())
	}
	files := build(t)
	bridge := string(files[one(t, files, `editor/bridge\..*\.js`)])
	for _, q := range qualities {
		if !regexp.MustCompile(`\b` + q.value + `: \{ bpp: `).MatchString(bridge) {
			t.Errorf("bridge.js has no quality %q", q.value)
		}
	}
	// The plate behind a text is the palette's, which checks that every
	// colour of text reads on it.
	r, g, b, err := palette.RGB(palette.Plate)
	if err != nil {
		t.Fatal(err)
	}
	if plate := fmt.Sprintf("const PLATE = 'rgba(%d, %d, %d, %g)';", r, g, b, palette.PlateAlpha); !strings.Contains(bridge, plate) {
		t.Errorf("bridge.js does not draw the plate as %s", plate)
	}
	// What the editor calls on the page, the page has.
	for _, name := range []string{"status", "ready", "toolbar", "help", "bind", "reset", "pickMedia", "pickProject", "saveFile", "placePreview", "present", "startExport"} {
		if !strings.Contains(bridge, "SSVE."+name+" = entry(") {
			t.Errorf("bridge.js has no SSVE.%s", name)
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
	theme := one(t, files, `theme\..*\.js`)
	for _, name := range []string{one(t, files, `editor/bridge\..*\.js`), one(t, files, `landing\..*\.js`), theme} {
		s := string(files[name])
		// What the Content-Security-Policy of _headers refuses: text made
		// into code or markup, and requests to anywhere else.
		for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "new Function", "importScripts", "http://", "https://"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s uses %s", name, bad)
			}
		}
		if !strings.Contains(s, "'use strict'") {
			t.Errorf("%s is not strict", name)
		}
		if name != theme && !strings.Contains(s, "document.currentScript.dataset.wasm") {
			t.Errorf("%s does not take the editor's address from its own tag", name)
		}
	}
	// The look is kept under one name, which the editor's canvas reads too.
	if s := string(files[theme]); !strings.Contains(s, "'ssve-theme'") || !strings.Contains(s, "dataset.mygoTheme") || len(s) > 4<<10 {
		t.Errorf("%s: %d bytes, and not the keeper of the look", theme, len(s))
	}
}

func TestManifestAndCrawlerFiles(t *testing.T) {
	files := build(t)
	var m struct {
		Name       string `json:"name"`
		StartURL   string `json:"start_url"`
		Background string `json:"background_color"`
		Theme      string `json:"theme_color"`
		Icons      []struct {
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
	// An installed editor opens on the colours of its dark look.
	if m.Background != palette.Dark.Background || m.Theme != palette.Dark.Accent {
		t.Errorf("the manifest opens on %s with %s, not on the palette's %s with %s", m.Background, m.Theme, palette.Dark.Background, palette.Dark.Accent)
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
