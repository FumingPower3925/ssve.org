package site

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/export"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/palette"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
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
	lang := one(t, files, `lang\.[0-9a-f]{8}\.js`)
	worker := one(t, files, `editor/asr-worker\.[0-9a-f]{8}\.js`)
	recognizer := one(t, files, `editor/tinyasr\.[0-9a-f]{8}\.wasm`)
	models := one(t, files, `editor/asr-models\.[0-9a-f]{8}\.json`)
	want := []string{"404.html", "_headers", "apple-touch-icon.png", "editor/index.html", "favicon.ico", "icon.svg", "index.html",
		"licenses.txt", "manifest.webmanifest", "og.png", "robots.txt", "sitemap.xml", wasm, exec, bridge, landing, theme, lang, worker, recognizer, models}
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
	for _, ref := range []string{`src="/` + exec + `"`, `src="/` + bridge + `"`, `data-wasm="/` + wasm + `"`,
		`data-asr-worker="/` + worker + `"`, `data-asr-wasm="/` + recognizer + `"`, `data-asr-models="/` + models + `"`} {
		if !strings.Contains(editor, ref) {
			t.Errorf("editor/index.html lacks %s", ref)
		}
	}
	if strings.Index(editor, exec) > strings.Index(editor, bridge) {
		t.Error("bridge.js runs before wasm_exec.js, which it needs")
	}
	// The language and the look are set by two scripts on every page, in its
	// head and waited for: a page is never read in a language, nor painted
	// in a look, that it then leaves. The look asks the language for the
	// name it shows, and so comes second.
	for _, name := range []string{"index.html", "editor/index.html", "404.html"} {
		page := string(files[name])
		first, second := strings.Index(page, `<script src="/`+lang+`"></script>`), strings.Index(page, `<script src="/`+theme+`"></script>`)
		if first < 0 || second < first || second > strings.Index(page, "</head>") {
			t.Errorf("%s does not load %s and then %s in its head", name, lang, theme)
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
		`<meta name="description" content="` + landingDesc + `" data-ta="content">`,
		`<link rel="canonical" href="https://ssve.org/">`,
		`<meta property="og:title"`, `<meta property="og:description"`, `<meta property="og:url" content="https://ssve.org/">`,
		`<meta property="og:image" content="https://ssve.org/og.png?v=`, `<meta property="og:image:width" content="1200">`, `<meta property="og:image:height" content="630">`,
		`<meta name="twitter:card" content="summary_large_image">`, `<meta name="twitter:image" content="https://ssve.org/og.png?v=`,
		`<link rel="icon" href="/favicon.ico?v=`, `<link rel="icon" href="/icon.svg?v=`, `<link rel="apple-touch-icon" href="/apple-touch-icon.png?v=`, `<link rel="manifest" href="/manifest.webmanifest?v=`,
		`<meta name="theme-color" content="` + palette.Light.Background + `" media="(prefers-color-scheme: light)">`,
		`<meta name="theme-color" content="` + palette.Dark.Background + `" media="(prefers-color-scheme: dark)">`,
		`type="file"`, `multiple`, `accept="video/*,audio/*,image/*"`, `id="engine"`, `id="handoff"`, `href="/editor/"`, `href="#main"`,
		`<label id="drop" for="files">`, "Drop video, audio or image files here", `<a class="btn primary big" href="/editor/" data-t>Open editor</a>`,
		`<button id="btn-theme" type="button"`, `<span id="theme-name">Auto</span>`, `<select id="lang" autocomplete="off">`,
		`<h1 data-t>Simple video editing, right in your browser.</h1>`, `<ul class="wrap slate">`,
		`<svg viewBox="0 0 640 432" role="img" aria-label="`, `id="features"`, `id="shortcuts"`,
		"Your videos never leave this device", "Video, Audio, Music and Text", "WebCodecs H.264 + AAC/Opus",
		"Keyboard shortcuts", `<th scope="row">`, "<noscript>",
		"AGPL-3.0", `href="https://github.com/FumingPower3925/ssve.org"`, `href="/licenses.txt"`,
		"[hidden]{display:none!important}", ".sr:focus-visible{", ".btn{display:inline-block;text-decoration:none}",
		"@media(prefers-reduced-motion:reduce)", "#drop.over{", "html[data-wait] body{visibility:hidden}",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the landing page lacks %q", want)
		}
	}
	// One way in stands out: the others are plain.
	if n := strings.Count(s, `class="btn primary`); n != 1 {
		t.Errorf("the landing page has %d main buttons", n)
	}
	// What the editor does is told in rows, numbered in their order, and
	// what the site keeps from doing in a short list.
	rows := regexp.MustCompile(`<li><span class="n">(\d\d)</span><span class="k" data-t>[^<]+</span><h3 data-t>[^<]+</h3><p data-t>[^<]+</p></li>`).FindAllStringSubmatch(s, -1)
	for i, row := range rows {
		if row[1] != fmt.Sprintf("%02d", i+1) {
			t.Errorf("row %d of what the editor does is numbered %s", i+1, row[1])
		}
	}
	if len(rows) != 6 || strings.Count(s, `<span class="n">`) != len(rows) {
		t.Errorf("the landing page tells what the editor does in %d rows", len(rows))
	}
	if n := len(regexp.MustCompile(`<li><h3 data-t>No [^<]+</h3><p data-t>[^<]+</p></li>`).FindAllString(s, -1)); n != 4 {
		t.Errorf("the landing page has %d principles", n)
	}
	// The line of facts names the kinds of track in the order of the
	// timeline, from the top one down.
	var kinds []string
	for _, k := range timeline.TrackKinds() {
		kinds = append(kinds, strings.ToUpper(string(k)[:1])+string(k)[1:])
	}
	if want := `<b data-t>` + strings.Join(kinds, " · ") + `</b>`; !strings.Contains(s, want) {
		t.Errorf("the landing page lacks %s", want)
	}
	// It holds facts alone, each a name and what it is.
	line := regexp.MustCompile(`<ul class="wrap slate">(.*?)</ul>`).FindStringSubmatch(s)
	if line == nil {
		t.Fatal("the landing page has no line of facts")
	}
	if facts := regexp.MustCompile(`<li><span data-t>[^<]+</span> <b data-t>[^<]+</b></li>`).FindAllString(line[1], -1); len(facts) != 4 || strings.Join(facts, "") != line[1] {
		t.Errorf("the line of facts holds %d facts in %s", len(facts), line[1])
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
		`<title data-t>Editor – SSVE</title>`, `<meta name="description" content="` + editorDesc + `" data-ta="content">`, `<meta name="robots" content="noindex">`,
		`<link rel="canonical" href="https://ssve.org/editor/">`, `<meta property="og:url" content="https://ssve.org/editor/">`,
		`id="mygo"`, `<div id="loading" data-t>Loading the editor…</div>`, `<canvas id="preview"`,
		`<div id="status" role="status" aria-live="polite">`,
		`<div id="recovery" role="region" aria-label="Session recovery" data-ta="aria-label" hidden>`,
		`<span id="recovery-text"></span>`,
		`<button id="recovery-restore" type="button" class="primary" data-t>Restore session</button>`,
		`<button id="recovery-discard" type="button" data-t>Discard</button>`,
		`<div id="autosave"><span id="autosave-dot" aria-hidden="true"></span><span id="autosave-text"></span><button id="autosave-clear" type="button" class="link-btn" hidden title="Remove the locally saved session from this browser" data-ta="title" data-t>Clear local autosave</button></div>`,
		`<input id="file-input" type="file" multiple accept="video/*,audio/*,image/*" hidden`,
		`<input id="subtitle-input" type="file" accept=".srt,.vtt,text/vtt,application/x-subrip" hidden`,
		`<input id="project-input" type="file" accept=".json,.ssve,application/json" hidden`,
		`<dialog id="shortcuts"`, `<th scope="row">`, `<kbd data-t>Ctrl</kbd> <kbd>Y</kbd>`, `<kbd>?</kbd>`,
		`<dialog id="export-dialog"`, `<div id="export-options">`, `<div id="export-run" tabindex="-1" hidden>`,
		`<input id="export-burn-captions" type="checkbox" checked>`,
		`<button id="export-srt" type="button" data-t>Export .srt</button>`,
		`<button id="export-vtt" type="button" data-t>Export .vtt</button>`,
		`<button id="export-close" type="button" data-t>Close</button>`, `<button id="export-start" type="button" class="primary" autofocus>Export MP4</button>`,
		`<progress id="export-progress"`, `id="export-percent"`, `id="export-elapsed"`, `id="export-eta"`, `id="export-codec"`,
		`<button id="export-cancel" type="button" data-t>Cancel</button>`,
		`<button id="btn-theme" type="button"`, `<span id="theme-name">Auto</span>`, `<button id="btn-shortcuts" type="button"`,
		`<select id="lang" autocomplete="off">`,
		`<div id="fatal" role="alert" hidden>`, `id="narrow"`, "@media(max-width:759px){#narrow{display:block}}", "<noscript>",
		"AGPL-3.0", `href="https://github.com/FumingPower3925/ssve.org"`, `href="/licenses.txt"`,
		"[hidden]{display:none!important}", "@media(prefers-reduced-motion:reduce)", "html[data-wait] body{visibility:hidden}",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the editor page lacks %q", want)
		}
	}
	// The bar is made of real buttons, each named by what it shows.
	bar := map[string]string{editor.CmdOpen: "Open media", editor.CmdAddText: "Add text", editor.CmdAddCaption: "Add caption", editor.CmdPlay: "Play", editor.CmdUndo: "Undo", editor.CmdRedo: "Redo",
		editor.CmdSave: "Save project", editor.CmdLoad: "Load project", editor.CmdExport: "Export…"}
	for cmd, label := range bar {
		re := regexp.MustCompile(`<button type="button"[^>]* data-cmd="` + cmd + `">` + label + `</button>`)
		tag := re.FindString(s)
		if tag == "" {
			t.Errorf("no button %q for the command %q", label, cmd)
			continue
		}
		// A new project has nothing to undo or redo: those buttons start out
		// saying so, and the editor says when that changes.
		idle := cmd == editor.CmdUndo || cmd == editor.CmdRedo
		if got := strings.Contains(tag, `aria-disabled="true"`); got != idle {
			t.Errorf("%s: aria-disabled is %t, want %t", tag, got, idle)
		}
		// The film is the one thing the bar is there to get to.
		if got := strings.Contains(tag, `class="primary"`); got != (cmd == editor.CmdExport) {
			t.Errorf("%s: a main button is %t", tag, got)
		}
		// What a script writes into a button is not also said by lang.js,
		// which would write over it: the button that plays is the script's.
		if got := strings.Contains(tag, " data-t "); got != (cmd != editor.CmdPlay) {
			t.Errorf("%s: its words are marked to be said: %t", tag, got)
		}
		if !strings.Contains(tag, ` data-ta="title"`) {
			t.Errorf("%s: what it does is not said in the visitor's language", tag)
		}
		if strings.Contains(tag, " disabled") {
			t.Errorf("%s cannot be reached with the keyboard", tag)
		}
	}
	// Those are all its commands. Cutting and deleting are done on the
	// timeline, where the editor draws their buttons: the bar has neither.
	for _, m := range regexp.MustCompile(` data-cmd="([^"]*)"`).FindAllStringSubmatch(s, -1) {
		if _, ok := bar[m[1]]; !ok {
			t.Errorf("the page has a button for the command %q", m[1])
		}
	}
	if n := strings.Count(s, " data-cmd="); n != len(bar) {
		t.Errorf("the page has %d buttons for the %d commands of its bar", n, len(bar))
	}
	// The sizes of film on offer are the editor's, and one quality is chosen.
	for _, f := range editor.Formats() {
		radio := fmt.Sprintf(`<input type="radio" name="export-format" value="%dx%d">`, f.Width, f.Height)
		if !strings.Contains(s, radio) || !strings.Contains(s, "<b data-t>"+f.Name+"</b>") || !strings.Contains(s, fmt.Sprintf("<small>%d × %d</small>", f.Width, f.Height)) {
			t.Errorf("the export does not offer %s, %d by %d", f.Name, f.Width, f.Height)
		}
	}
	if n := strings.Count(s, `name="export-format"`); n != len(editor.Formats()) {
		t.Errorf("the export offers %d sizes; the editor has %d", n, len(editor.Formats()))
	}
	for _, want := range []string{
		`<input type="radio" name="export-quality" value="compact">`, `<input type="radio" name="export-quality" value="web" checked>`, `<input type="radio" name="export-quality" value="high">`,
		"<b data-t>Compact</b>", "<b data-t>Web</b>", "<b data-t>High</b>",
		`<input type="radio" name="export-kind" value="mp4" checked>`, `<input type="radio" name="export-kind" value="wav">`, `<input type="radio" name="export-kind" value="gif">`,
		"<b data-t>Video</b>", "<b data-t>Audio only</b>", "<b data-t>Animated GIF</b>",
	} {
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

// Both pages that have a bar offer the languages in it, each by its own
// name and marked as that language, with English chosen until lang.js says
// otherwise.
func TestLanguagePicker(t *testing.T) {
	files := build(t)
	var options strings.Builder
	for _, l := range i18n.Langs() {
		chosen := ""
		if l == i18n.EN {
			chosen = " selected"
		}
		fmt.Fprintf(&options, `<option value="%s" lang="%s"%s>%s</option>`, l, l, chosen, l.Name())
	}
	want := `<label class="pick"><span class="vh" data-t>Language</span><select id="lang" autocomplete="off">` + options.String() + `</select></label>`
	for _, name := range []string{"index.html", "editor/index.html"} {
		if s := string(files[name]); strings.Count(s, want) != 1 || strings.Count(s, `<select id="lang"`) != 1 {
			t.Errorf("%s does not offer the languages once, as %s", name, want)
		}
	}
	// The page for an address that is not there follows the choice, and
	// offers none.
	if s := string(files["404.html"]); strings.Contains(s, "<select") {
		t.Error("the 404 page offers languages")
	}
}

func TestNotFoundPage(t *testing.T) {
	s := string(build(t)["404.html"])
	for _, want := range []string{`<title data-t>Page not found – SSVE</title>`, `<meta name="robots" content="noindex">`, `href="/"`, `href="/editor/"`,
		`<h1 data-t>Page not found</h1>`, `<p class="code" data-t>Error 404</p>`,
		`<a class="btn primary" href="/editor/" data-t>Open editor</a>`, `<svg class="strip"`} {
		if !strings.Contains(s, want) {
			t.Errorf("the 404 page lacks %q", want)
		}
	}
	for _, not := range []string{`rel="canonical"`, "og:url", "data-wasm", "<button"} {
		if strings.Contains(s, not) {
			t.Errorf("the 404 page has %q", not)
		}
	}
	// Its scripts are the two that set the language and the look: the page
	// is shown for any address, and does nothing but lead back.
	if n := strings.Count(s, "<script"); n != 2 || !regexp.MustCompile(`<script src="/lang\.[0-9a-f]{8}\.js"></script><script src="/theme\.[0-9a-f]{8}\.js"></script></head>`).MatchString(s) {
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
// dialog: both from one list, each key on a key cap, and what a keyboard
// writes in its own language marked to be said in the visitor's.
func TestShortcutsAreListedOnBothPages(t *testing.T) {
	files := build(t)
	for _, name := range []string{"index.html", "editor/index.html"} {
		s := string(files[name])
		rows := 0
		for _, group := range shortcuts {
			if !strings.Contains(s, "<h3 data-t>"+group.name+"</h3>") {
				t.Errorf("%s: no group %q", name, group.name)
			}
			for _, k := range group.list {
				rows++
				if !strings.Contains(s, "<td data-t>"+k.does+"</td>") {
					t.Errorf("%s: no shortcut that does %q", name, k.does)
				}
				if k.keys == "" && k.mouse == "" || k.does == "" {
					t.Errorf("a shortcut of %s is half written: %+v", group.name, k)
				}
			}
		}
		if got := strings.Count(s, `<th scope="row"`); got != rows {
			t.Errorf("%s lists %d shortcuts of %d", name, got, rows)
		}
		for _, want := range []string{
			`<th scope="row"><kbd data-t>Space</kbd></th>`, `<th scope="row"><kbd data-t>Shift</kbd> <kbd>←</kbd> <kbd>→</kbd></th>`,
			`<th scope="row"><kbd>V</kbd></th>`, `<th scope="row"><kbd>C</kbd></th>`, `<th scope="row"><kbd>N</kbd></th>`,
			`<th scope="row"><kbd data-t>Delete</kbd> <span data-t>or</span> <kbd data-t>Backspace</kbd></th>`,
			`<th scope="row"><kbd data-t>Ctrl/⌘</kbd> + <span data-t>wheel</span></th>`,
			`<th scope="row" data-t>Drag a clip</th>`, `<th scope="row" data-t>Drag a top corner of a clip</th>`, `<th scope="row" data-t>Right-click a clip or a track</th>`,
			`<th scope="row"><kbd data-t>Ctrl/⌘</kbd> <kbd>S</kbd></th>`, `<th scope="row"><kbd>F6</kbd></th>`,
		} {
			if !strings.Contains(s, want) {
				t.Errorf("%s lacks %s", name, want)
			}
		}
		if strings.Contains(s, "<kbd>or</kbd>") || strings.Contains(s, "<kbd></kbd>") || strings.Contains(s, "<kbd data-t>or</kbd>") {
			t.Errorf("%s has a key cap that is no key", name)
		}
		// A key with a name is said in the visitor's language; a letter or a
		// sign is the same on every keyboard.
		for _, m := range regexp.MustCompile(`<kbd( data-t)?>([^<]*)</kbd>`).FindAllStringSubmatch(s, -1) {
			if said := m[1] != ""; said != namedKeys[m[2]] {
				t.Errorf("%s: the key %q is marked to be said: %t", name, m[2], said)
			}
		}
	}
	for k := range namedKeys {
		if !strings.Contains(string(files["index.html"]), "<kbd data-t>"+k+"</kbd>") {
			t.Errorf("no shortcut is pressed with %q, which is listed as a key with a name", k)
		}
	}
}

// The drawings are SVG that a browser reads without a complaint, and they
// show what the editor has: its kinds of track, in their colours and in the
// order of the timeline, and the colours a text is offered in.
func TestDrawings(t *testing.T) {
	for name, art := range map[string]string{"editor": editorArt(), "lost": lostArt(), "mark": markArt, "theme": themeArt, "drop": dropArt} {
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
	for _, want := range []string{">Text<", ">V2<", ">V1<", ">A1<", ">Music<", palette.ClipVideo, palette.ClipAudio, palette.ClipMusic, palette.ClipText,
		`fill="` + palette.Plate + `"`, `class="i-q"`, `class="i-f"`, `class="i-v"`, `class="i-p"`} {
		if !strings.Contains(art, want) {
			t.Errorf("the drawing of the editor lacks %s", want)
		}
	}
	// The tracks stand as the timeline has them: text over the pictures,
	// the pictures over what is heard, and the music last.
	above := -1
	for _, lane := range []string{">Text<", ">V2<", ">V1<", ">A1<", ">Music<"} {
		at := strings.LastIndex(art, lane)
		if at < above {
			t.Errorf("the drawing has the track %s above the one before it", lane)
		}
		above = at
	}
	colors := map[timeline.TrackKind]string{timeline.TrackText: palette.ClipText, timeline.TrackVideo: palette.ClipVideo, timeline.TrackAudio: palette.ClipAudio, timeline.TrackMusic: palette.ClipMusic}
	lost, last := lostArt(), -1
	for _, k := range timeline.TrackKinds() {
		at := strings.Index(lost, colors[k])
		if at < 0 || at < last {
			t.Errorf("the 404 page's drawing lacks the %s track, or has it out of its place", k)
		}
		last = at
	}
	// The mark is one shape wherever it is drawn: in the pages, and in the
	// icon a browser fetches.
	if icon := string(build(t)["icon.svg"]); !strings.Contains(icon, markShapes) || !strings.Contains(markArt, markShapes) || !strings.Contains(art, markShapes) {
		t.Error("the mark of the site is drawn in more than one way")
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
	// The qualities are the presets of the export package, with its numbers.
	if len(qualities) != len(export.Presets()) {
		t.Errorf("the page offers %d qualities; the export package has %d presets", len(qualities), len(export.Presets()))
	}
	for i, q := range qualities {
		if i >= len(export.Presets()) || q.value != string(export.Presets()[i]) {
			t.Errorf("quality %q is not preset %d of the export package", q.value, i)
			continue
		}
		p := export.Presets()[i]
		want := fmt.Sprintf(`%s: { bpp: %g, sound: %d }`, q.value, p.BitsPerPixel(), p.SoundBitrate())
		if !strings.Contains(bridge, want) {
			t.Errorf("bridge.js does not say %q", want)
		}
	}
	if q := string(export.DefaultPreset); !strings.Contains(string(files["editor/index.html"]), `name="export-quality" value="`+q+`" checked`) {
		t.Errorf("the dialog does not start on the quality %q", q)
	}
	gif := fmt.Sprintf(`const GIF = { fps: %d, maxWidth: %d, maxSeconds: %d };`, export.GIFFPS, export.GIFMaxWidth, export.GIFMaxDuration/timeline.Second)
	if !strings.Contains(bridge, gif) {
		t.Errorf("bridge.js does not say %q", gif)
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
	lr, lg, lb, err := palette.RGB(palette.PlateLight)
	if err != nil {
		t.Fatal(err)
	}
	if plate := fmt.Sprintf("const PLATE_LIGHT = 'rgba(%d, %d, %d, %g)';", lr, lg, lb, palette.PlateLightAlpha); !strings.Contains(bridge, plate) {
		t.Errorf("bridge.js does not draw the light plate as %s", plate)
	}
	if bar := "const BAR = '" + palette.TextBar + "';"; !strings.Contains(bridge, bar) {
		t.Errorf("bridge.js does not draw the bar as %s", bar)
	}
	// The safe margin of a text is the timeline's, and its placeholders are
	// the same in the page as in the model.
	if inset := fmt.Sprintf("const INSET = %g,", timeline.TextInset); !strings.Contains(bridge, inset) {
		t.Errorf("bridge.js does not keep the text inside %s", inset)
	}
	// What the editor calls on the page, the page has.
	for _, name := range []string{"status", "ready", "toolbar", "help", "bind", "reset", "pickMedia", "pickSubtitles", "pickProject", "saveFile", "placePreview", "present", "startExport", "snapshot", "projectChanged", "transcribe"} {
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
	theme, lang := one(t, files, `theme\..*\.js`), one(t, files, `lang\..*\.js`)
	worker := one(t, files, `editor/asr-worker\..*\.js`)
	for _, name := range []string{one(t, files, `editor/bridge\..*\.js`), one(t, files, `landing\..*\.js`), theme, lang, worker} {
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
		// The two scripts of a page's head load no editor; the others take
		// its address from their own tag.
		if name != theme && name != lang && name != worker && !strings.Contains(s, "document.currentScript.dataset.wasm") {
			t.Errorf("%s does not take the editor's address from its own tag", name)
		}
	}
	// The look is kept under one name, which the editor's canvas reads too.
	if s := string(files[theme]); !strings.Contains(s, "'ssve-theme'") || !strings.Contains(s, "dataset.mygoTheme") || len(s) > 4<<10 {
		t.Errorf("%s: %d bytes, and not the keeper of the look", theme, len(s))
	}
}

// js finds the one value a script names name, which the site wrote into it
// as JSON, and reads it into v.
func js(t *testing.T, script, name string, v any) {
	t.Helper()
	found := regexp.MustCompile(`(?m)^  const `+name+` = (\{.*\}); // `).FindAllStringSubmatch(script, -1)
	if len(found) != 1 {
		t.Fatalf("the script names %s %d times", name, len(found))
	}
	if err := json.Unmarshal([]byte(found[0][1]), v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// The script of the languages is js/lang.js with what the site speaks
// written into it: the names of the languages, and all the pages say.
func TestLanguageScript(t *testing.T) {
	files := build(t)
	name := one(t, files, `lang\..*\.js`)
	s := string(files[name])
	for _, mark := range []string{langNames, langTables, "/*NAMES*/", "/*TABLES*/"} {
		if strings.Contains(s, mark) {
			t.Errorf("%s still has %s, where the site writes what it speaks", name, mark)
		}
	}
	var names map[string]string
	var tables map[string]map[string]string
	js(t, s, "NAMES", &names)
	js(t, s, "TABLES", &tables)
	for _, l := range i18n.Langs() {
		if names[string(l)] != l.Name() {
			t.Errorf("%s names %s %q", name, l, names[string(l)])
		}
		table, ok := tables[string(l)]
		if l == i18n.EN {
			if ok {
				t.Error("English, which every page is written in, has a table")
			}
			continue
		}
		if !maps.Equal(table, i18n.Page.Table(l)) || len(table) == 0 {
			t.Errorf("%s does not say in %s what the catalog of the pages has", name, l)
		}
	}
	if len(names) != len(i18n.Langs()) || len(tables) != len(i18n.Langs())-1 {
		t.Errorf("%s has %d languages and %d tables; the site speaks %d", name, len(names), len(tables), len(i18n.Langs()))
	}
	// The choice is kept under one name, and the other scripts ask this one.
	for _, want := range []string{"const KEY = 'ssve-lang';", "window.SSVELang = {", "navigator.languages", "navigator.language]", "root.lang = lang", "root.dataset.wait = ''", "delete root.dataset.wait"} {
		if !strings.Contains(s, want) {
			t.Errorf("%s lacks %q", name, want)
		}
	}
	for _, other := range []string{one(t, files, `editor/bridge\..*\.js`), one(t, files, `landing\..*\.js`), one(t, files, `theme\..*\.js`)} {
		if !strings.Contains(string(files[other]), "window.SSVELang") {
			t.Errorf("%s does not ask %s what to say", other, name)
		}
	}
	// It is waited for by every page: all the site says, in eleven languages,
	// and still small (about 45 KiB as it is sent, compressed).
	if len(s) > 256<<10 {
		t.Errorf("%s is %d bytes", name, len(s))
	}
	// A script with no place for the languages, or with two, is refused.
	for _, bad := range []string{"(() => {})();", "const NAMES = " + langNames + ";", "const NAMES = " + langNames + "; const TABLES = " + langTables + ", MORE = " + langTables + ";"} {
		if _, err := langScript([]byte(bad)); err == nil {
			t.Errorf("langScript(%q) made a script", bad)
		}
	}
}

// tag is an element's opening tag: its name and its attributes as written.
var tag = regexp.MustCompile(`<([a-z][a-z0-9]*)((?:\s[^<>]*)?)>`)

// marked reports whether the attributes of a tag have the mark name, bare
// or with an empty value.
func marked(attrs, name string) bool {
	return regexp.MustCompile(`\s` + name + `(?:=""|\s|$)`).MatchString(attrs + " ")
}

// saidBy lists what a page asks lang.js to say in the visitor's language:
// the words of every element marked data-t, and the attributes that a
// data-ta names. An element whose words are said holds nothing but words:
// they are written over as a whole.
func saidBy(t *testing.T, name, page string) []string {
	t.Helper()
	var out []string
	elements, attributes := 0, 0
	for _, m := range tag.FindAllStringSubmatchIndex(page, -1) {
		element, attrs, rest := page[m[2]:m[3]], page[m[4]:m[5]], page[m[1]:]
		if marked(attrs, "data-t") {
			elements++
			end := strings.Index(rest, "<")
			if end <= 0 || !strings.HasPrefix(rest[end:], "</"+element+">") {
				t.Errorf("%s: <%s%s> is to be said, and holds other than words", name, element, attrs)
				continue
			}
			out = append(out, html.UnescapeString(rest[:end]))
		}
		if said := regexp.MustCompile(`\sdata-ta="([^"]*)"`).FindStringSubmatch(attrs); said != nil {
			attributes++
			if said[1] == "" {
				t.Errorf("%s: <%s%s> names no attribute to say", name, element, attrs)
			}
			for attr := range strings.FieldsSeq(said[1]) {
				value := regexp.MustCompile(`\s` + regexp.QuoteMeta(attr) + `="([^"]*)"`).FindStringSubmatch(attrs)
				if value == nil || value[1] == "" {
					t.Errorf("%s: <%s%s> has no %s to say", name, element, attrs, attr)
					continue
				}
				out = append(out, html.UnescapeString(value[1]))
			}
		}
	}
	// Every mark was read: none stands where the reading above misses it.
	if n := len(regexp.MustCompile(`\sdata-t(?:=""|\s|>)`).FindAllString(page, -1)); n != elements {
		t.Errorf("%s: %d marks data-t, %d of them read", name, n, elements)
	}
	if n := strings.Count(page, " data-ta="); n != attributes {
		t.Errorf("%s: %d marks data-ta, %d of them read", name, n, attributes)
	}
	return out
}

// quotedJS is a string of a script as it is written between single quotes.
const quotedJS = `'((?:[^'\\\n]|\\.)*)'`

// saidByScript lists what a script says through lang.js: the sentences it
// writes where it says them, as t('…') or, for the landing page, as
// tell(el, '…'). A call that passes a sentence on from somewhere else must
// be one of passed, by what it starts with; where those come from is for
// the caller to know.
func saidByScript(t *testing.T, name, script string, passed ...string) []string {
	t.Helper()
	var out []string
	written := 0
	for _, re := range []*regexp.Regexp{regexp.MustCompile(`\bt\(` + quotedJS), regexp.MustCompile(`\btell\(\s*[a-z]+,\s*` + quotedJS)} {
		for _, m := range re.FindAllStringSubmatch(script, -1) {
			if strings.Contains(m[1], `\`) {
				t.Errorf("%s: %s is written with an escape, which hides the sentence it is", name, m[0])
				continue
			}
			if strings.HasPrefix(m[0], "t(") {
				written++
			}
			out = append(out, m[1])
		}
	}
	var forwards []string
	for _, m := range regexp.MustCompile(`\bt\(([A-Za-z][\w.\[\]]*)`).FindAllStringSubmatch(script, -1) {
		forwards = append(forwards, m[1])
	}
	if !slices.Equal(forwards, passed) {
		t.Errorf("%s passes on %q to be said; %q are known", name, forwards, passed)
	}
	if n := len(regexp.MustCompile(`\bt\(`).FindAllString(script, -1)); n != written+len(forwards) {
		t.Errorf("%s asks for %d sentences, of which %d are read", name, n, written+len(forwards))
	}
	if n, m := len(regexp.MustCompile(`\btell\(\s*[a-z]+,`).FindAllString(script, -1)), len(regexp.MustCompile(`\btell\(\s*[a-z]+,\s*`+quotedJS).FindAllString(script, -1)); n != m {
		t.Errorf("%s tells %d things, of which %d are sentences written there", name, n, m)
	}
	return out
}

// Whatever a page or one of its scripts says in the visitor's language is
// in the catalog of the pages, which holds nothing else: a sentence nobody
// says is not carried to every visitor.
func TestThePagesSayWhatTheCatalogHas(t *testing.T) {
	files := build(t)
	said := map[string]string{} // a sentence, and one place that says it
	for _, name := range []string{"index.html", "editor/index.html", "404.html"} {
		for _, s := range saidBy(t, name, string(files[name])) {
			said[s] = name
		}
	}
	assets := map[string]string{}
	for _, name := range []string{"bridge", "landing", "theme", "lang"} {
		b, err := asset("js/" + name + ".js")
		if err != nil {
			t.Fatal(err)
		}
		assets[name] = string(b)
	}
	// The editor's script passes on what its own t is asked; the landing
	// page's what tell was given, to say it and to say it again in another
	// language; the script of the look the names of the looks; and the
	// script of the languages what the pages are marked with.
	for _, s := range saidByScript(t, "bridge.js", assets["bridge"], "key") {
		said[s] = "bridge.js"
	}
	for _, s := range saidByScript(t, "landing.js", assets["landing"], "msg", "msg") {
		said[s] = "landing.js"
	}
	if got := saidByScript(t, "theme.js", assets["theme"], "NAMES[theme]"); len(got) > 0 {
		t.Errorf("theme.js says %q of its own", got)
	}
	if got := saidByScript(t, "lang.js", assets["lang"], "texts.get", "keys[name]"); len(got) > 0 {
		t.Errorf("lang.js says %q of its own", got)
	}
	looks := regexp.MustCompile(`const NAMES = \{ '': '(\w+)', light: '(\w+)', dark: '(\w+)' \};`).FindStringSubmatch(assets["theme"])
	if looks == nil {
		t.Fatal("theme.js does not name its three looks")
	}
	for _, s := range looks[1:] {
		said[s] = "theme.js"
	}
	if said["Auto"] == "" || !strings.Contains(string(files["index.html"]), `<span id="theme-name">Auto</span>`) {
		t.Error("the look a page starts with is not one theme.js names")
	}

	for s, by := range said {
		if strings.TrimSpace(s) != s || s == "" {
			t.Errorf("%s says %q, which is not words alone", by, s)
		}
		if !i18n.Page.Has(s) {
			t.Errorf("%s says %q, which the catalog of the pages lacks", by, s)
		}
	}
	for _, s := range i18n.Page.Keys() {
		if said[s] == "" {
			t.Errorf("the catalog of the pages has %q, which no page says", s)
		}
	}
	// What a script writes itself, it does not also leave for lang.js to
	// write over.
	editorPage := string(files["editor/index.html"])
	for _, id := range []string{"btn-play", "status", "autosave-text", "recovery-text", "theme-name", "export-start", "export-step", "export-summary", "export-plan", "fatal-text"} {
		m := regexp.MustCompile(`<[a-z]+\b[^<>]*\sid="` + id + `"[^<>]*>`).FindString(editorPage)
		if m == "" || marked(strings.TrimSuffix(m, ">"), "data-t") {
			t.Errorf("the editor page's #%s is %q: a script writes it, and lang.js must not", id, m)
		}
	}
	for _, id := range []string{"engine", "handoff", "theme-name"} {
		m := regexp.MustCompile(`<[a-z]+\b[^<>]*\sid="` + id + `"[^<>]*>`).FindString(string(files["index.html"]))
		if m == "" || marked(strings.TrimSuffix(m, ">"), "data-t") {
			t.Errorf("the landing page's #%s is %q: a script writes it, and lang.js must not", id, m)
		}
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
