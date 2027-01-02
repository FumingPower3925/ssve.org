//go:build js && wasm

// Package web is the editor's host in a browser, and the only package that
// imports syscall/js. It talks to the page's script (window.SSVE, in
// internal/site/assets/js/bridge.js), which holds the media files, draws the
// preview and runs the encoders, and it offers the editor to that script as
// window.SSVEGo.
package web

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"syscall/js"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	"github.com/egoist/mygo"
)

// Host is the page around the editor's window.
type Host struct {
	c    *editor.Controller
	page js.Value // window.SSVE
	api  js.Value // window.SSVEGo
	// run calls a function on the goroutine the editor runs on and waits
	// for it. A call from the page arrives on a goroutine of its own.
	run   func(func())
	funcs []js.Func // held for as long as the page lasts
}

var _ editor.Host = (*Host)(nil)

// NewHost returns the host. It touches nothing of the page yet: the editor
// that Attach gives it does not exist at this point.
func NewHost() *Host {
	return &Host{page: js.Global().Get("SSVE"), run: mygo.RunOnMain}
}

// Attach gives the host its editor and offers it to the page as
// window.SSVEGo. The page does not call it before Ready. The editor starts
// in the language the page speaks (SSVE.lang), so that its window is never
// seen in another one.
func (h *Host) Attach(c *editor.Controller) {
	h.c = c
	if h.page.Type() == js.TypeObject {
		if v := h.page.Get("lang"); short(v, 16) {
			if l, ok := i18n.Parse(v.String()); ok {
				h.speak(l, false)
			}
		}
	}
	h.register()
}

// speak has the editor speak a language, and say so when announce is set.
// MyGo is told the same language: it writes it on the page (<html lang>),
// which it would otherwise call English as it starts, and says what it
// says itself in it, as the menu of a field that is typed in.
func (h *Host) speak(l i18n.Lang, announce bool) {
	h.c.SetLanguage(l, announce)
	mygo.App.SetLocale(string(l))
}

// Ready tells the page that the editor is on screen and takes calls. Call
// it once the window exists.
func (h *Host) Ready() { h.call("ready") }

// call calls a function of the page's script. A page without it (another
// version of the script, or none) and a script that throws leave the editor
// running: the call is logged and yields undefined.
func (h *Host) call(name string, args ...any) (out js.Value) {
	out = js.Undefined()
	if h.page.Type() != js.TypeObject || h.page.Get(name).Type() != js.TypeFunction {
		return out
	}
	defer func() {
		if r := recover(); r != nil {
			warn("SSVE.%s: %v", name, r)
			out = js.Undefined()
		}
	}()
	return h.page.Call(name, args...)
}

// warn reports a fault on the browser's console. It does not use the log
// package: writing to standard error may need the event loop, and a call
// from the page holds that until it returns.
func warn(format string, args ...any) {
	defer func() { _ = recover() }()
	js.Global().Get("console").Call("error", fmt.Sprintf(format, args...))
}

// Present implements editor.Host.
func (h *Host) Present(p editor.Picture) {
	b, err := json.Marshal(p)
	if err != nil {
		warn("SSVE.present: %v", err)
		return
	}
	h.call("present", string(b))
}

// Guides draws or hides the guides of the monitor, which the page draws over
// the picture (editor: Controller.SetGuides).
func (h *Host) Guides(on bool) { h.call("guides", on) }

// PlacePreview implements editor.Host.
func (h *Host) PlacePreview(x, y, w, ht float32) { h.call("placePreview", x, y, w, ht) }

// Bind implements editor.Host.
func (h *Host) Bind(assetID, key string) { h.call("bind", assetID, key) }

// Reset implements editor.Host.
func (h *Host) Reset() { h.call("reset") }

// PickMedia implements editor.Host.
func (h *Host) PickMedia() error {
	h.call("pickMedia")
	return nil
}

// PickSubtitles implements editor.Host.
func (h *Host) PickSubtitles() error {
	h.call("pickSubtitles")
	return nil
}

// Transcribe implements editor.Host: the page opens its dialog to caption the
// speech, and answers, in its own time, with the words it heard. It answers
// at once only with why it cannot.
func (h *Host) Transcribe(lang string) error {
	if why := h.call("transcribe", lang); why.Type() == js.TypeString && why.String() != "" {
		return errors.New(why.String())
	}
	return nil
}

// TranscribeNamed implements editor.NamedTranscriber: the same, for a
// language an agent named, which the page offers in place of the one the user
// chose last.
func (h *Host) TranscribeNamed(lang string) error {
	if why := h.call("transcribe", lang, true); why.Type() == js.TypeString && why.String() != "" {
		return errors.New(why.String())
	}
	return nil
}

// PickProject implements editor.Host.
func (h *Host) PickProject() error {
	h.call("pickProject")
	return nil
}

// SaveFile implements editor.Host.
func (h *Host) SaveFile(name, mime string, data []byte) error {
	h.call("saveFile", name, mime, bytesToJS(data))
	return nil
}

// Export implements editor.Host. The page answers with why it cannot
// export, as when the browser has no encoder, or with nothing and starts.
func (h *Host) Export() error {
	if why := h.call("startExport"); why.Type() == js.TypeString && why.String() != "" {
		return errors.New(why.String())
	}
	return nil
}

// Snapshot implements editor.Host. The page answers with why it cannot
// save the frame, or with nothing and saves it.
func (h *Host) Snapshot() error {
	if why := h.call("snapshot"); why.Type() == js.TypeString && why.String() != "" {
		return errors.New(why.String())
	}
	return nil
}

// Status implements editor.Host.
func (h *Host) Status(msg string) { h.call("status", msg) }

// Toolbar implements editor.Host: the page shows on its buttons which
// commands would do something.
func (h *Host) Toolbar(t editor.Toolbar) { h.call("toolbar", t.CanUndo, t.CanRedo) }

// Help implements editor.Host: the page has a dialog that lists the
// shortcuts, and answers true when it opens it.
func (h *Host) Help() bool { return h.call("help").Truthy() }

// RecordVoice implements editor.Host: the page records from the microphone
// and answers, in its own time, how it goes. It answers at once only with why
// it cannot.
func (h *Host) RecordVoice(on bool) error {
	if why := h.call("recordVoice", on); why.Type() == js.TypeString && why.String() != "" {
		return errors.New(why.String())
	}
	return nil
}

// MeasurePeak implements editor.Host: the page decodes the sound and
// answers, in its own time, with its loudest sample.
func (h *Host) MeasurePeak(clipID, assetID string, in, span timeline.Us) error {
	if why := h.call("measurePeak", clipID, assetID, float64(in), float64(span)); why.Type() == js.TypeString && why.String() != "" {
		return errors.New(why.String())
	}
	return nil
}

// ProjectChanged implements editor.Host: the page schedules a local autosave.
func (h *Host) ProjectChanged() { h.call("projectChanged") }
