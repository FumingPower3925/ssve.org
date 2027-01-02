//go:build js && wasm

package web

import (
	json "encoding/json/v2"
	"slices"
	"strings"
	"syscall/js"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/mp4mux"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// page stands in for the page's script: an object with the functions the
// host calls, which notes every call.
type page struct {
	obj   js.Value
	calls []string
	last  map[string][]js.Value
	// answer is what startExport returns, and help what help does.
	answer, help any
}

var pageFuncs = []string{"ready", "present", "placePreview", "bind", "reset", "pickMedia", "pickSubtitles", "pickProject", "saveFile", "startExport", "snapshot", "status", "toolbar", "help", "projectChanged", "recordVoice", "measurePeak", "transcribe"}

func newPage(t *testing.T) *page {
	t.Helper()
	p := &page{obj: js.Global().Get("Object").New(), last: map[string][]js.Value{}}
	for _, name := range pageFuncs {
		f := js.FuncOf(func(_ js.Value, args []js.Value) any {
			p.calls = append(p.calls, name)
			p.last[name] = args
			switch name {
			case "startExport", "snapshot":
				return p.answer
			case "help":
				return p.help
			}
			return nil
		})
		t.Cleanup(f.Release)
		p.obj.Set(name, f)
	}
	return p
}

func (p *page) count(name string) int {
	n := 0
	for _, c := range p.calls {
		if c == name {
			n++
		}
	}
	return n
}

type clock struct{}

func (clock) Start(func(timeline.Us)) func() { return func() {} }

// open attaches an editor to a host on a fake page. Calls from the page run
// directly: under a test there is no interface loop to hand them to.
func open(t *testing.T) (*Host, *editor.Controller, *page) {
	t.Helper()
	p := newPage(t)
	h := &Host{page: p.obj, run: func(fn func()) { fn() }}
	c := editor.NewController(h, clock{}, timeline.New("Untitled"))
	h.Attach(c)
	t.Cleanup(func() {
		for _, f := range h.funcs {
			f.Release()
		}
		js.Global().Delete("SSVEGo")
	})
	return h, c, p
}

// ask calls a function of window.SSVEGo and returns its value or its error.
func ask(t *testing.T, name string, args ...any) (js.Value, string) {
	t.Helper()
	res := js.Global().Get("SSVEGo").Call(name, args...)
	if res.Type() != js.TypeObject {
		t.Fatalf("SSVEGo.%s returned %s", name, res.Type())
	}
	if e := res.Get("error"); e.Type() == js.TypeString {
		if !res.Get("value").IsUndefined() {
			t.Fatalf("SSVEGo.%s returned a value and an error", name)
		}
		return js.Undefined(), e.String()
	}
	return res.Get("value"), ""
}

func ok(t *testing.T, name string, args ...any) js.Value {
	t.Helper()
	v, err := ask(t, name, args...)
	if err != "" {
		t.Fatalf("SSVEGo.%s: %s", name, err)
	}
	return v
}

func u8(b ...byte) js.Value { return bytesToJS(b) }

func i32(v ...int32) js.Value { return int32sToJS(v) }

const media = `[
 {"key":"f1","name":"clip.mp4","kind":"video","duration":2000000,"width":640,"height":360,"size":1234,"hash":"s1:aa"},
 {"key":"f2","name":"tone.wav","kind":"audio","duration":3000000,"width":0,"height":0,"size":99,"hash":"s1:bb"},
 {"key":"f3","name":"blip.wav","kind":"audio","duration":5,"width":0,"height":0,"size":9,"hash":""}
]`

func TestHostStartsInOrder(t *testing.T) {
	if NewHost().run == nil {
		t.Fatal("no way to the editor's goroutine")
	}
	h, _, p := open(t)
	// making the host and attaching the editor tell the page nothing: the
	// page must not call an editor whose window does not exist yet
	if len(p.calls) != 0 {
		t.Fatalf("the page was called before Ready: %v", p.calls)
	}
	api := js.Global().Get("SSVEGo")
	want := []string{"addAssets", "agent", "agentCatalog", "command", "exportBegin", "exportCompose", "importSubtitles", "importVoice", "importWords", "inspectProject", "loadProject", "muxAbort", "muxAudio", "muxBegin", "muxFinish", "muxVideo", "notify", "projectJSON", "refuseProject", "restoreProject", "setFormat", "setLanguage", "setPeak", "setThumb", "setWaveform", "soundPlan", "state", "voiceFailed", "voiceState"}
	keys := js.Global().Get("Object").Call("keys", api)
	var got []string
	for i := range keys.Length() {
		got = append(got, keys.Index(i).String())
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("SSVEGo has %v", got)
	}
	h.Ready()
	if !slices.Equal(p.calls, []string{"ready"}) {
		t.Fatalf("%v", p.calls)
	}
}

// TestEditorStartsInTheLanguageOfThePage: the page says which language it
// speaks before the editor has drawn anything, and the editor starts in it
// without a word.
func TestEditorStartsInTheLanguageOfThePage(t *testing.T) {
	for lang, want := range map[any]i18n.Lang{
		"es": i18n.ES, "pt-BR": i18n.PT, "de": i18n.DE, "ja": i18n.JA, "nl": i18n.EN, "": i18n.EN,
		"ca-ES": i18n.CA, "zh-TW": i18n.ZHHant, "zh-Hans": i18n.ZHHans, "ko": i18n.KO, 7: i18n.EN, nil: i18n.EN,
		strings.Repeat("es", 20): i18n.EN,
	} {
		p := newPage(t)
		p.obj.Set("lang", lang)
		h := &Host{page: p.obj, run: func(fn func()) { fn() }}
		c := editor.NewController(h, clock{}, timeline.New("Untitled"))
		h.Attach(c)
		if c.Language() != want || c.Status() != "" || len(p.calls) != 0 {
			t.Errorf("a page in %v: the editor speaks %s, says %q and called %v", lang, c.Language(), c.Status(), p.calls)
		}
		for _, f := range h.funcs {
			f.Release()
		}
		js.Global().Delete("SSVEGo")
	}
}

func TestCallsToThePageNeverPanic(t *testing.T) {
	for name, pg := range map[string]js.Value{
		"no page":           js.Undefined(),
		"null":              js.Null(),
		"not an object":     js.ValueOf("SSVE"),
		"an empty page":     js.Global().Get("Object").New(),
		"a page of strings": js.Global().Get("JSON").Call("parse", `{"ready":"yes","present":1,"startExport":null}`),
	} {
		h := &Host{page: pg, run: func(fn func()) { fn() }}
		h.Ready()
		h.Present(editor.Picture{Frame: timeline.New("x").Compose(0)})
		h.PlacePreview(1, 2, 3, 4)
		h.Bind("a1", "f1")
		h.Reset()
		h.Status("hello")
		h.Toolbar(editor.Toolbar{CanUndo: true})
		h.ProjectChanged()
		if h.RecordVoice(true) != nil || h.MeasurePeak("c1", "a1", 0, 1) != nil || h.Transcribe("en") != nil {
			t.Errorf("%s: an error from a page that is not there", name)
		}
		if h.PickMedia() != nil || h.PickProject() != nil || h.SaveFile("a", "b", []byte{1}) != nil || h.Export() != nil {
			t.Errorf("%s: an error from a page that is not there", name)
		}
		if h.Help() {
			t.Errorf("%s: a list of shortcuts from a page that is not there", name)
		}
	}
	// a page whose script throws is logged and survived
	thrower := js.Global().Get("Function").New("throw new Error('boom')")
	pg := js.Global().Get("Object").New()
	for _, name := range pageFuncs {
		pg.Set(name, thrower)
	}
	h := &Host{page: pg, run: func(fn func()) { fn() }}
	h.Ready()
	h.Status("x")
	h.Present(editor.Picture{})
	h.Toolbar(editor.Toolbar{})
	h.ProjectChanged()
	if err := h.Export(); err != nil {
		t.Fatalf("%v", err)
	}
	if h.Help() {
		t.Fatal("a page that throws showed its shortcuts")
	}
}

func TestHostTalksToThePage(t *testing.T) {
	h, c, p := open(t)
	h.Ready()
	res := ok(t, "addAssets", media)
	if res.Length() != 3 || res.Index(0).Get("id").String() != "a1" || res.Index(1).Get("key").String() != "f2" ||
		res.Index(2).Get("error").String() != "too short, too long or too large" || res.Index(2).Get("id").String() != "" {
		t.Fatalf("%s", js.Global().Get("JSON").Call("stringify", res).String())
	}
	if p.count("bind") != 2 || p.last["bind"][0].String() != "a3" || p.last["bind"][1].String() != "f2" {
		t.Fatalf("bind: %v", p.calls)
	}
	if got := p.last["status"][0].String(); got != "Added 2 file(s). 1 could not be used (blip.wav: too short, too long or too large)." {
		t.Fatal(got)
	}
	// the preview is sent as JSON: the picture's size, the frame, playing or not
	pic := js.Global().Get("JSON").Call("parse", p.last["present"][0])
	if pic.Get("width").Int() != 1280 || pic.Get("height").Int() != 720 || pic.Get("playing").Bool() ||
		pic.Get("frame").Get("videos").Length() != 1 || pic.Get("frame").Get("videos").Index(0).Get("assetId").String() != "a1" ||
		pic.Get("frame").Get("texts").Length() != 0 || pic.Get("frame").Get("audio").Index(0).Get("gain").Float() != 1 {
		t.Fatalf("picture %s", p.last["present"][0].String())
	}
	h.PlacePreview(10, 20, 320, 180)
	if a := p.last["placePreview"]; a[0].Float() != 10 || a[3].Float() != 180 {
		t.Fatal("placePreview")
	}
	// the buttons are told what they can do: undo the import, with nothing to redo
	if a := p.last["toolbar"]; p.count("toolbar") != 1 || len(a) != 2 || !a[0].Bool() || a[1].Bool() {
		t.Fatalf("toolbar: %d calls, the last with %v", p.count("toolbar"), a)
	}
	// and only when that changes: moving the playhead into a clip, where it
	// could be cut, is not the business of the page's buttons
	ok(t, "command", "forward")
	ok(t, "command", "forward")
	ok(t, "command", "forward")
	if st := ok(t, "state"); p.count("toolbar") != 1 || !st.Get("canSplit").Bool() || !st.Get("canDelete").Bool() {
		t.Fatalf("toolbar with the playhead inside a clip: %d calls", p.count("toolbar"))
	}
	ok(t, "command", "start")
	ok(t, "command", "undo")
	if a := p.last["toolbar"]; p.count("toolbar") != 2 || a[0].Bool() || !a[1].Bool() {
		t.Fatalf("toolbar after undo: %d calls, the last with %v", p.count("toolbar"), a)
	}
	ok(t, "command", "redo")
	// the tools of the timeline are commands as any other
	ok(t, "command", "blade")
	ok(t, "command", "snap")
	if st := ok(t, "state"); st.Get("tool").String() != "blade" || st.Get("snap").Bool() {
		t.Fatalf("tools: %s", js.Global().Get("JSON").Call("stringify", st).String())
	}
	ok(t, "command", "select")
	ok(t, "command", "snap")
	if st := ok(t, "state"); st.Get("tool").String() != "select" || !st.Get("snap").Bool() {
		t.Fatal("the tools did not come back")
	}
	// the page has a list of the shortcuts, or else the status line names them
	p.help = true
	ok(t, "command", "help")
	if p.count("help") != 1 || strings.HasPrefix(c.Status(), "Space plays.") {
		t.Fatalf("help: %v, %q", p.calls, c.Status())
	}
	p.help = nil
	ok(t, "command", "help")
	if p.count("help") != 2 || !strings.HasPrefix(c.Status(), "Space plays.") {
		t.Fatalf("help without a list: %q", c.Status())
	}
	// the film takes a size on offer, and no other
	ok(t, "setFormat", 1080, 1920)
	if st := ok(t, "state"); st.Get("width").Int() != 1080 || st.Get("height").Int() != 1920 || c.Format() != 2 {
		t.Fatalf("setFormat: %d by %d", st.Get("width").Int(), st.Get("height").Int())
	}
	ok(t, "setFormat", 1000, 1000)
	if st := ok(t, "state"); st.Get("width").Int() != 1080 || st.Get("status").String() != "1000 × 1000 is not a video size on offer." {
		t.Fatalf("setFormat of a size not on offer: %s", st.Get("status").String())
	}
	ok(t, "setFormat", 1280, 720)

	ok(t, "command", "play")
	if !c.Playing() {
		t.Fatal("command play")
	}
	ok(t, "command", "play")
	ok(t, "command", "open")
	ok(t, "command", "load")
	if p.count("pickMedia") != 1 || p.count("pickProject") != 1 {
		t.Fatalf("%v", p.calls)
	}
	ok(t, "command", "save")
	if a := p.last["saveFile"]; a[0].String() != "project.ssve.json" || a[1].String() != "application/json" || !typed(a[2], "Uint8Array") {
		t.Fatal("saveFile")
	}
	saved, _ := bytesOf(p.last["saveFile"][2], 0, 1<<20)
	if !strings.Contains(string(saved), `"name": "clip.mp4"`) {
		t.Fatalf("saved %s", saved)
	}
	ok(t, "notify", "from the page")
	if c.Status() != "from the page" || p.last["status"][0].String() != "from the page" {
		t.Fatal("notify")
	}
	st := ok(t, "state")
	if st.Get("dirty").Bool() || st.Get("exporting").Bool() || st.Get("assets").Int() != 2 || st.Get("clips").Int() != 2 ||
		st.Get("missing").Length() != 0 || st.Get("duration").Int() != 3000000 || st.Get("status").String() != "from the page" ||
		st.Get("width").Int() != 1280 || st.Get("height").Int() != 720 || st.Get("fps").Float() != 30 ||
		!st.Get("canUndo").Bool() || st.Get("canSplit").Bool() || st.Get("canDelete").Bool() ||
		st.Get("language").String() != "en" || st.Get("listed").Int() != 2 || st.Get("pictures").Int() != 0 || st.Get("waveforms").Int() != 0 {
		t.Fatalf("state %s", js.Global().Get("JSON").Call("stringify", st).String())
	}
	// the lanes of the timeline, top to bottom, with what is on them
	lanes := st.Get("tracks")
	if lanes.Length() != 4 || lanes.Index(0).Get("label").String() != "Text" || lanes.Index(1).Get("label").String() != "V1" ||
		lanes.Index(1).Get("clips").Length() != 1 || lanes.Index(1).Get("clips").Index(0).Get("assetId").String() != "a1" ||
		lanes.Index(2).Get("kind").String() != "audio" || lanes.Index(2).Get("clips").Length() != 1 || lanes.Index(3).Get("label").String() != "Music" {
		t.Fatalf("tracks %s", js.Global().Get("JSON").Call("stringify", lanes).String())
	}

	// what the page found in the files: a waveform, a picture
	if !ok(t, "setWaveform", "a3", u8(0, 128, 255, 64), 50).Bool() || !ok(t, "setWaveform", "a1", u8(), 0).Bool() {
		t.Fatal("a waveform was not taken")
	}
	if x, _ := c.Extra("a3"); len(x.Peaks) != 4 || x.Peaks[2] != 255 || x.PeakRate != 50 || x.Silent {
		t.Fatalf("%+v", x)
	}
	if x, _ := c.Extra("a1"); !x.Silent {
		t.Fatal("a file with no sound is not known as silent")
	}
	if !ok(t, "setThumb", "a1", 2, 1, u8(255, 0, 0, 255, 0, 255, 0, 255)).Bool() {
		t.Fatal("a picture was not taken")
	}
	if x, _ := c.Extra("a1"); x.Picture == nil || x.Picture.W != 2 || x.Picture.H != 1 || x.Picture.RGBA[5] != 255 {
		t.Fatalf("%+v", x.Picture)
	}
	// of an asset that is gone they are not taken, and that is no error
	if ok(t, "setWaveform", "a99", u8(1), 50).Bool() || ok(t, "setThumb", "a99", 1, 1, u8(1, 2, 3, 4)).Bool() {
		t.Fatal("something was taken for an asset the project does not have")
	}
	if st := ok(t, "state"); st.Get("pictures").Int() != 1 || st.Get("waveforms").Int() != 1 {
		t.Fatalf("state %s", js.Global().Get("JSON").Call("stringify", st).String())
	}

	// another language: said aloud when the user chose it, the tracks named in it
	ok(t, "setLanguage", "es", true)
	if st := ok(t, "state"); st.Get("language").String() != "es" || st.Get("status").String() != c.T("Language: %s.", "Español") ||
		st.Get("tracks").Index(0).Get("label").String() != c.T("Text") {
		t.Fatalf("state %s", js.Global().Get("JSON").Call("stringify", st).String())
	}
	ok(t, "notify", "from the page")
	ok(t, "setLanguage", "en-GB")
	if c.Language() != i18n.EN || c.Status() != "from the page" {
		t.Fatalf("%s %q", c.Language(), c.Status())
	}
	for code, want := range map[string]i18n.Lang{"zh-TW": i18n.ZHHant, "zh-CN": i18n.ZHHans, "ja-JP": i18n.JA, "ko": i18n.KO, "ca": i18n.CA} {
		ok(t, "setLanguage", code)
		if c.Language() != want {
			t.Fatalf("setLanguage(%q): the editor speaks %s, not %s", code, c.Language(), want)
		}
	}
	ok(t, "setLanguage", "en")

	// opening the saved project: the page is told to drop its media
	ok(t, "loadProject", bytesToJS(saved))
	if p.count("reset") != 1 {
		t.Fatal("no reset")
	}
	if got := ok(t, "state").Get("missing"); got.Length() != 2 || got.Index(0).String() != "clip.mp4" {
		t.Fatal("nothing missing after a load")
	}
	if _, err := ask(t, "loadProject", u8([]byte(`{"name":"old","textOverlays":[]}`)...)); !strings.HasPrefix(err, "This project was created with an older version of SSVE") {
		t.Fatal(err)
	}
	if _, err := ask(t, "refuseProject", u8([]byte(`{"created":1,"assets":[{"fileData":"AAA`)...), 500<<20); !strings.HasPrefix(err, "This project was created with an older version of SSVE") {
		t.Fatal(err)
	}
	if _, err := ask(t, "refuseProject", u8([]byte(`{"version":1,`)...), 9<<20); !strings.HasPrefix(err, "This project file is too large") {
		t.Fatal(err)
	}
	// the same files again are relinked, not added
	ok(t, "addAssets", media)
	if got := p.last["status"][0].String(); !strings.HasPrefix(got, "Relinked 2 file(s), added 0 file(s).") {
		t.Fatal(got)
	}

	// autosave hooks: projectJSON, inspectProject, restoreProject, and projectChanged
	snapStr := ok(t, "projectJSON").String()
	if !strings.Contains(snapStr, `"name": "clip.mp4"`) {
		t.Fatalf("projectJSON: %s", snapStr)
	}
	sum := ok(t, "inspectProject", u8([]byte(snapStr)...))
	if sum.Get("assets").Int() != 2 || sum.Get("clips").Int() != 2 || sum.Get("duration").Int() != 3000000 {
		t.Fatalf("inspectProject: %s", js.Global().Get("JSON").Call("stringify", sum).String())
	}
	if _, err := ask(t, "inspectProject", u8([]byte("{bad")...)); err == "" {
		t.Fatal("inspectProject accepted invalid JSON")
	}
	changedBefore := p.count("projectChanged")
	ok(t, "restoreProject", u8([]byte(snapStr)...))
	if p.count("projectChanged") != changedBefore || !ok(t, "state").Get("dirty").Bool() {
		t.Fatalf("restoreProject: projectChanged=%d->%d dirty=%v", changedBefore, p.count("projectChanged"), ok(t, "state").Get("dirty").Bool())
	}
	ok(t, "addAssets", media)
	if p.count("projectChanged") == 0 {
		t.Fatal("projectChanged was never called")
	}

	// the page says why it cannot export
	p.answer = "This browser has no H.264 encoder."
	ok(t, "command", "export")
	if c.Status() != "This browser has no H.264 encoder." {
		t.Fatal(c.Status())
	}
	p.answer = nil
	ok(t, "command", "export")
	if p.count("startExport") != 2 || c.Status() == "" {
		t.Fatal("startExport")
	}

	// the page saves the frame under the playhead, or says why it cannot
	ok(t, "command", "snapshot")
	if p.count("snapshot") != 1 {
		t.Fatalf("snapshot was asked %d times", p.count("snapshot"))
	}
	p.answer = "the browser could not make the picture"
	ok(t, "command", "snapshot")
	if p.count("snapshot") != 2 || c.Status() != "The browser could not make the picture." {
		t.Fatalf("snapshot: %d %q", p.count("snapshot"), c.Status())
	}
	p.answer = nil
}

func TestExportThroughTheBridge(t *testing.T) {
	h, c, p := open(t)
	h.Ready()
	if _, err := ask(t, "exportBegin"); err != "Nothing to export yet: add a clip first." {
		t.Fatal(err)
	}
	ok(t, "addAssets", media)
	b := ok(t, "exportBegin")
	id := b.Get("sessionId").String()
	if id != "export-1" || b.Get("width").Int() != 1280 || b.Get("height").Int() != 720 || b.Get("fpsNum").Int() != 30 || b.Get("fpsDen").Int() != 1 ||
		b.Get("frames").Int() != 90 || b.Get("durationUs").Int() != 3000000 || b.Get("audio").Length() != 2 ||
		b.Get("audio").Index(1).Get("assetId").String() != "a3" || b.Get("audio").Index(0).Get("gain").Float() != 1 {
		t.Fatalf("%s", js.Global().Get("JSON").Call("stringify", b).String())
	}
	frozen := js.Global().Get("JSON").Call("parse", b.Get("projectJson"))
	if frozen.Get("assets").Length() != 2 || frozen.Get("version").Int() != 2 {
		t.Fatal("projectJson")
	}
	if !ok(t, "state").Get("exporting").Bool() {
		t.Fatal("not exporting")
	}
	// the editor is locked, and says so
	if _, err := ask(t, "addAssets", media); err != "" {
		t.Fatalf("addAssets answers file by file: %s", err)
	}
	if got := p.last["status"][0].String(); !strings.HasPrefix(got, "An export is running.") {
		t.Fatal(got)
	}
	if _, err := ask(t, "exportBegin"); err != "an export is already running" {
		t.Fatal(err)
	}

	// frames come from the frozen project, by the time of their middle
	f := ok(t, "exportCompose", id, 16666.67)
	if f.Get("t").Int() != 16667 || f.Get("videos").Length() != 1 || f.Get("videos").Index(0).Get("sourceTime").Int() != 16667 {
		t.Fatalf("%s", js.Global().Get("JSON").Call("stringify", f).String())
	}
	if last := ok(t, "exportCompose", id, 1e12); last.Get("t").Int() != 2999999 || last.Get("videos").Length() != 0 || last.Get("audio").Length() != 1 {
		t.Fatal("a time beyond the film is not kept inside it")
	}

	avcc, _ := mp4mux.AVCCFromSPSPPS([]byte{0x67, 0x42, 0xc0, 0x1f, 0xda}, []byte{0x68, 0xce, 0x06, 0xe2})
	color := js.Global().Get("JSON").Call("parse", `{"primaries":"bt709","transfer":"iec61966-2-1","matrix":"bt709","fullRange":true}`)
	audio := js.Global().Get("JSON").Call("parse", `{"codec":"opus","sampleRate":48000,"channels":2}`)
	audio.Set("description", u8([]byte("OpusHead\x01\x02\x38\x01\x80\xbb\x00\x00\x00\x00\x00")...))
	if _, err := ask(t, "muxVideo", id, i32(100, 1)); !strings.Contains(err, "not configured") {
		t.Fatal(err)
	}
	ok(t, "muxBegin", id, bytesToJS(avcc), color, audio)
	var video []int32
	for i := range 90 {
		key := int32(0)
		if i%30 == 0 {
			key = 1
		}
		video = append(video, int32(1000+i), key)
	}
	ok(t, "muxVideo", id, int32sToJS(video[:60])) // in two batches
	ok(t, "muxVideo", id, int32sToJS(video[60:]))
	var sound []int32
	for range 150 {
		sound = append(sound, 200, 20000)
	}
	ok(t, "muxAudio", id, int32sToJS(sound))
	done := ok(t, "muxFinish", id)
	header, order := done.Get("header"), done.Get("order")
	if !typed(header, "Uint8Array") || !typed(order, "Int32Array") {
		t.Fatal("muxFinish types")
	}
	head, _ := bytesOf(header, 0, 1<<20)
	if string(head[4:8]) != "ftyp" || string(head[len(head)-4:]) != "mdat" || !strings.Contains(string(head), "Opus") || !strings.Contains(string(head), "dOps") || !strings.Contains(string(head), "colr") {
		t.Fatal("not the head of an MP4 with Opus sound")
	}
	list, err := argInt32s([]js.Value{order}, 0, 1000)
	if err != nil || !slices.Equal(list, []int32{0, 0, 30, 1, 0, 50, 0, 30, 30, 1, 50, 50, 0, 60, 30, 1, 100, 50}) {
		t.Fatalf("order %v %v", list, err)
	}
	if _, err := ask(t, "muxFinish", id); !strings.Contains(err, "finished") {
		t.Fatal(err)
	}
	// the lock holds until the page lets go, and letting go twice is fine
	if !c.Exporting() {
		t.Fatal("unlocked before muxAbort")
	}
	ok(t, "muxAbort", id)
	ok(t, "muxAbort", id)
	ok(t, "muxAbort", "export-99")
	if c.Exporting() {
		t.Fatal("still locked")
	}
	for _, call := range [][]any{{"exportCompose", id, 0}, {"muxBegin", id, bytesToJS(avcc)}, {"muxVideo", id, i32(1, 1)}, {"muxAudio", id, i32(1, 1)}, {"muxFinish", id}} {
		if _, err := ask(t, call[0].(string), call[1:]...); err != "editor: that export is not running" {
			t.Errorf("%s after the export ended: %q", call[0], err)
		}
	}
	// a film without sound, and an encoder that returns too few frames
	id2 := ok(t, "exportBegin").Get("sessionId").String()
	if id2 != "export-2" {
		t.Fatal(id2)
	}
	ok(t, "muxBegin", id2, bytesToJS(avcc), js.Null(), js.Null())
	if _, err := ask(t, "muxAudio", id2, i32(10, 20000)); !strings.Contains(err, "no audio was configured") {
		t.Fatal(err)
	}
	ok(t, "muxVideo", id2, i32(500, 1))
	if _, err := ask(t, "muxFinish", id2); !strings.Contains(err, "1 of 90") {
		t.Fatal(err)
	}
	ok(t, "muxAbort", id2)
}

// TestMalformedCallsAreRefused sends every function what it must not
// accept. Each must answer with an error; none may take the program down.
func TestMalformedCallsAreRefused(t *testing.T) {
	_, c, _ := open(t)
	ok(t, "addAssets", media)
	id := ok(t, "exportBegin").Get("sessionId").String()
	obj := func(json string) js.Value { return js.Global().Get("JSON").Call("parse", json) }
	long := js.Global().Get("String").New("x").Call("repeat", maxListJSON+1) // a string no call may carry
	avcc, _ := mp4mux.AVCCFromSPSPPS([]byte{0x67, 0x42, 0xc0, 0x1f, 0xda}, []byte{0x68, 0xce, 0x06, 0xe2})
	good := bytesToJS(avcc)
	nan := js.Global().Get("NaN")
	f64 := js.Global().Get("Float64Array").New(2)
	calls := map[string][][]any{
		"agent":       {{}, {"get_project"}, {7, "{}"}, {"get_project", 7}, {"get_project", js.Null()}, {"get_project", obj(`{}`)}, {strings.Repeat("x", 65), "{}"}, {"get_project", strings.Repeat("x", maxAgent+1)}},
		"command":     {{}, {7}, {js.Null()}, {"no-such-command"}, {strings.Repeat("x", 33)}, {obj(`{}`)}},
		"notify":      {{}, {1}, {strings.Repeat("x", maxMessage+1)}, {js.Undefined()}},
		"setFormat":   {{}, {1080}, {"1080", 1920}, {1080, "1920"}, {1080.5, 1920}, {1080, 1919.5}, {0, 0}, {1080, 0}, {-1080, 1920}, {1080, nan}, {1e9, 1e9}, {js.Null(), 1080}},
		"setLanguage": {{}, {7}, {js.Null()}, {""}, {"nl"}, {"xx-ES"}, {strings.Repeat("e", 17)}, {obj(`{}`)}},
		"setWaveform": {{}, {"a1"}, {7, u8(1), 50}, {"a1", "peaks", 50}, {"a1", f64, 50}, {"a1", u8(1)}, {"a1", u8(1), "50"}, {"a1", u8(1), nan}, {"a1", u8(1), -1},
			{"a1", u8(1), editor.MaxPeakRate + 1}, {"a1", js.Global().Get("Uint8Array").New(editor.MaxPeaks + 1), 50}, {strings.Repeat("a", 65), u8(1), 50}},
		"setThumb": {{}, {"a1"}, {"a1", 1, 1}, {7, 1, 1, u8(1, 2, 3, 4)}, {"a1", "1", 1, u8(1, 2, 3, 4)}, {"a1", 1.5, 1, u8(1, 2, 3, 4)}, {"a1", 0, 1, u8()},
			{"a1", 1, -1, u8(1, 2, 3, 4)}, {"a1", editor.MaxThumb + 1, 1, u8(1, 2, 3, 4)}, {"a1", 1, nan, u8(1, 2, 3, 4)}, {"a1", 2, 2, u8(1, 2, 3, 4)},
			{"a1", 1, 1, u8(1, 2, 3)}, {"a1", 1, 1, "rgba"}, {"a1", 1, 1, f64}, {"a1", 1, 1, js.Global().Get("Uint8Array").New(4*editor.MaxThumb*editor.MaxThumb + 1)}},
		"addAssets":       {{}, {5}, {"not json"}, {`{"key":"x"}`}, {`[{"key":"k","surprise":1}]`}, {`[{"key":"k","duration":1.5}]`}, {`[{"key":1}]`}, {long}, {obj(`[]`)}},
		"importWords":     {{}, {5, "en"}, {`[]`}, {`[]`, 7}, {`[]`, strings.Repeat("e", 33)}, {strings.Repeat("x", maxListJSON+1), "en"}},
		"importSubtitles": {{}, {5, u8(1)}, {"a.srt"}, {"a.srt", "not bytes"}, {"a.srt", js.Global().Get("Uint8Array").New(4<<20 + 1)}},
		"loadProject":     {{}, {"a string"}, {js.Global().Get("Uint8Array").New(8<<20 + 1)}, {f64}, {js.Null()}},
		"inspectProject":  {{}, {"a string"}, {js.Global().Get("Uint8Array").New(8<<20 + 1)}, {f64}, {js.Null()}},
		"restoreProject":  {{}, {"a string"}, {js.Global().Get("Uint8Array").New(8<<20 + 1)}, {f64}, {js.Null()}},
		"refuseProject":   {{}, {u8(1)}, {u8(1), "big"}, {u8(1), -1}, {u8(1), nan}, {"head", 5}, {js.Global().Get("Uint8Array").New(1 << 20), 5}},
		"exportCompose":   {{}, {id}, {id, "soon"}, {id, nan}, {id, -1}, {id, 1e300}, {7, 0}, {"export-9", 0}, {strings.Repeat("e", 65), 0}},
		"muxBegin": {{}, {id}, {id, "avcc"}, {id, u8(1, 2, 3)}, {id, js.Global().Get("Uint8Array").New(maxConfig + 1)},
			{id, good, js.Null(), obj(`{}`)}, {id, good, js.Null(), obj(`{"codec":7,"sampleRate":48000,"channels":2}`)},
			{id, good, js.Null(), obj(`{"codec":"opus","sampleRate":"48000","channels":2}`)},
			{id, good, js.Null(), obj(`{"codec":"opus","sampleRate":48000.5,"channels":2}`)},
			{id, good, js.Null(), obj(`{"codec":"opus","sampleRate":48000,"channels":0}`)},
			{id, good, js.Null(), obj(`{"codec":"opus","sampleRate":48000,"channels":1e9}`)},
			{id, good, js.Null(), obj(`{"codec":"flac","sampleRate":48000,"channels":2}`)},
			{"export-9", good}},
		"muxVideo":  {{}, {id}, {id, "list"}, {id, f64}, {id, u8(1, 2, 3, 4)}, {"x", i32(1, 1)}},
		"muxAudio":  {{}, {id}, {id, js.Global().Get("Array").New(2)}, {"x", i32(1, 1)}},
		"muxFinish": {{}, {3}, {"export-9"}, {id}},
		"muxAbort":  {{}, {js.Null()}, {9}},
	}
	for name, list := range calls {
		for i, args := range list {
			if v, err := ask(t, name, args...); err == "" {
				t.Errorf("SSVEGo.%s call %d was accepted: %v", name, i, v)
			}
		}
	}
	// state and exportBegin take no arguments and ignore any they are given
	ok(t, "state", 1, "two", js.Null())
	if _, err := ask(t, "exportBegin", 1); err != "an export is already running" {
		t.Fatal(err)
	}
	// an odd number of numbers, sizes that are not sizes, lengths that are not lengths
	ok(t, "muxBegin", id, good, obj(`{"primaries":7,"fullRange":"yes"}`), obj(`{"codec":"opus","sampleRate":48000,"channels":2,"description":"none"}`))
	for name, lists := range map[string][][]int32{
		"muxVideo": {{1}, {0, 1}, {-5, 1}, {1, 1, 2}},
		"muxAudio": {{1}, {0, 20000}, {-5, 20000}, {10, 0}, {10, -1}, {10, 2000000}},
	} {
		for _, l := range lists {
			if _, err := ask(t, name, id, int32sToJS(l)); err == "" {
				t.Errorf("SSVEGo.%s(%v) was accepted", name, l)
			}
		}
	}
	// a typed array that views part of a larger buffer is read as that part
	buf := js.Global().Get("Int32Array").New(6)
	for i, v := range []int{7, 7, 100, 1, 9, 9} {
		buf.SetIndex(i, v)
	}
	ok(t, "muxVideo", id, buf.Call("subarray", 2, 4))
	if _, err := ask(t, "muxFinish", id); !strings.Contains(err, "1 of 90") {
		t.Fatalf("the view was not read as two numbers: %s", err)
	}
	// after all of that the editor is as it was, and still answers
	if !c.Exporting() || c.Project().ClipCount() != 2 {
		t.Fatal("a malformed call changed the editor")
	}
	ok(t, "muxAbort", id)
	ok(t, "command", "undo")
	if c.Project().ClipCount() != 0 {
		t.Fatal("the editor no longer works")
	}
}

// TestAgentThroughTheBridge: the page lists the tools an agent may be
// offered and runs one as JSON; what a tool refuses is an answer with a
// code, not an exception.
func TestAgentThroughTheBridge(t *testing.T) {
	_, c, _ := open(t)
	var list []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(ok(t, "agentCatalog", 1, "ignored").String()), &list); err != nil || len(list) < 25 {
		t.Fatalf("the catalog: %d tools, %v", len(list), err)
	}
	answer := func(tool, args string) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal([]byte(ok(t, "agent", tool, args).String()), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	ok(t, "addAssets", media)
	before := c.Revision()
	m := answer("add_text", `{"text":"Hello"}`)
	if m["ok"] != true || c.Revision() != before+1 || m["revision"] != float64(before+1) {
		t.Fatalf("add_text: %v, revision %d", m, c.Revision())
	}
	if m := answer("no_such_tool", `{}`); m["ok"] != false {
		t.Errorf("an unknown tool: %v", m)
	}
	if m := answer("undo", `{}`); m["ok"] != true || c.Revision() != before {
		t.Errorf("undo: %v", m)
	}
	if m := answer("undo", `{}`); m["ok"] != false {
		t.Errorf("the agent took back what it did not make: %v", m)
	}
	if m := answer("get_project", `{}`); m["ok"] != true {
		t.Errorf("get_project: %v", m)
	}
}

// TestAPanicIsAnError: whatever goes wrong inside a call, the page gets an
// error and the program lives.
func TestAPanicIsAnError(t *testing.T) {
	h := &Host{page: js.Undefined(), run: func(fn func()) { fn() }}
	h.register() // with no editor attached: every function that reaches for it panics
	t.Cleanup(func() {
		for _, f := range h.funcs {
			f.Release()
		}
		js.Global().Delete("SSVEGo")
	})
	for name, args := range map[string][]any{
		"agent": {"get_project", "{}"}, "command": {"play"}, "state": nil, "notify": {"x"}, "addAssets": {"[]"}, "projectJSON": nil, "restoreProject": {u8([]byte("{}")...)}, "exportBegin": nil, "muxAbort": {"export-1"}, "exportCompose": {"export-1", 0},
		"setFormat": {1080, 1080}, "setLanguage": {"es"}, "setWaveform": {"a1", u8(1), 50}, "setThumb": {"a1", 1, 1, u8(1, 2, 3, 4)},
	} {
		if _, err := ask(t, name, args...); !strings.HasPrefix(err, "internal error in "+name+": ") {
			t.Errorf("%s: %q", name, err)
		}
	}
}

// TestVoiceOverThroughTheBridge: the page starts and ends a recording, and
// hands over the file; a peak answers a measurement.
func TestVoiceOverThroughTheBridge(t *testing.T) {
	_, c, p := open(t)
	c.RecordVoice()
	if p.count("recordVoice") != 1 {
		t.Fatalf("the page was not asked to record: %v", p.calls)
	}
	ok(t, "voiceState", true, 2_500_000)
	if !c.Recording() || c.VoiceElapsed() != 2_500_000 {
		t.Fatalf("recording %v for %v", c.Recording(), c.VoiceElapsed())
	}
	res := ok(t, "importVoice", `{"key":"f9","name":"voiceover-1.wav","kind":"audio","duration":2000000,"size":99,"hash":"s1:cc"}`)
	if res.Get("id").String() == "" {
		t.Fatalf("no asset for the voice-over: %s", js.Global().Get("JSON").Call("stringify", res))
	}
	ok(t, "voiceState", false, 0)
	if c.Recording() {
		t.Fatal("still recording")
	}
	ok(t, "voiceFailed", "denied", "")
	if !strings.Contains(c.State().Status, "microphone") {
		t.Fatalf("status %q", c.State().Status)
	}
	if _, err := ask(t, "importVoice", `{"nope":1}`); err == "" {
		t.Fatal("a malformed voice-over was taken")
	}
	ok(t, "setPeak", "c1", 0.5)
	if _, err := ask(t, "setPeak", "c1", "loud"); err == "" {
		t.Fatal("a peak that is no number was taken")
	}
}

func TestSubtitlesThroughTheBridge(t *testing.T) {
	_, c, p := open(t)
	ok(t, "command", "import-subtitles")
	if p.count("pickSubtitles") != 1 {
		t.Fatalf("pickSubtitles was not called: %v", p.calls)
	}
	srt := []byte("1\n00:00:00,500 --> 00:00:02,500\nBridge caption\n")
	ok(t, "importSubtitles", "sub.srt", u8(srt...))
	if st := ok(t, "state"); st.Get("captions").Int() != 1 {
		t.Fatalf("captions = %d", st.Get("captions").Int())
	}
	// Burn-in OFF hides caption in exportCompose.
	b := ok(t, "exportBegin", false)
	id := b.Get("sessionId").String()
	f := ok(t, "exportCompose", id, 1_000_000)
	if f.Get("texts").Length() != 0 {
		t.Fatalf("caption was not hidden when burnIn=false")
	}
	ok(t, "muxAbort", id)
	// Burn-in ON shows caption in exportCompose.
	b2 := ok(t, "exportBegin", true)
	id2 := b2.Get("sessionId").String()
	f2 := ok(t, "exportCompose", id2, 1_000_000)
	if f2.Get("texts").Length() != 1 || f2.Get("texts").Index(0).Get("text").String() != "Bridge caption" {
		t.Fatalf("caption missing when burnIn=true")
	}
	ok(t, "muxAbort", id2)
	// Export SRT & VTT via command.
	ok(t, "command", "export-srt")
	if a := p.last["saveFile"]; a[0].String() != "captions.srt" {
		t.Fatalf("saveFile name = %q", a[0].String())
	}
	ok(t, "command", "export-vtt")
	if a := p.last["saveFile"]; a[0].String() != "captions.vtt" {
		t.Fatalf("saveFile name = %q", a[0].String())
	}
	// Malformed file returns an error without modifying the project.
	if _, err := ask(t, "importSubtitles", "bad.vtt", u8([]byte("not webvtt")...)); err == "" {
		t.Fatal("malformed vtt was accepted")
	}
	if c.CaptionCount() != 1 {
		t.Fatalf("project modified after failed import")
	}
}

func TestAutoCaptionThroughTheBridge(t *testing.T) {
	h, c, p := open(t)
	// Nothing to caption in an empty film: the page is not asked to hear it.
	ok(t, "command", "auto-caption")
	if p.count("transcribe") != 0 {
		t.Fatalf("the page was asked to transcribe an empty film: %v", p.calls)
	}
	if plan := ok(t, "soundPlan"); plan.Get("durationUs").Int() != 0 || plan.Get("audio").Length() != 0 {
		t.Fatalf("the sound plan of an empty film is %s", js.Global().Get("JSON").Call("stringify", plan).String())
	}
	// The words of the recognizer become captions, in one step.
	words := `[{"text":"Hello","start":0.5,"end":0.54},{"text":"there.","start":0.9,"end":0.94}]`
	ok(t, "importWords", words, "en")
	if c.CaptionCount() != 1 {
		t.Fatalf("captions = %d", c.CaptionCount())
	}
	if plan := ok(t, "soundPlan"); plan.Get("durationUs").Int() <= 0 || plan.Get("audio").Length() != 0 {
		t.Fatalf("captions have a sound: %s", js.Global().Get("JSON").Call("stringify", plan).String())
	}
	// Words that say nothing leave the film as it is, and say so.
	if _, err := ask(t, "importWords", "[]", "en"); err == "" {
		t.Fatal("no words were accepted")
	}
	if c.CaptionCount() != 1 {
		t.Fatalf("captions = %d after a list of no words", c.CaptionCount())
	}
	// The button asks the page, with the language of the editor.
	ok(t, "command", "auto-caption")
	if p.count("transcribe") != 1 || p.last["transcribe"][0].String() != "en" {
		t.Fatalf("the page was not asked to transcribe in English: %v", p.calls)
	}
	// A language an agent names is offered as it is: the page is told so.
	if err := h.TranscribeNamed("auto"); err != nil || p.count("transcribe") != 2 || p.last["transcribe"][0].String() != "auto" || !p.last["transcribe"][1].Bool() {
		t.Fatalf("the page was not asked to transcribe in a language that was named: %v (%v)", p.calls, err)
	}
}
