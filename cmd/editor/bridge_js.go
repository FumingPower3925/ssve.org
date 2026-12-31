//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
	"github.com/egoist/mygo"
)

// jsHost talks to web/bridge.js (window.SSVE) and exposes the editor to it
// as window.SSVEGo. Every callback from JavaScript hops to MyGo's main
// thread before touching editor state.
type jsHost struct {
	c      *controller
	b      js.Value
	export exportSession
}

func newHost(c *controller) host {
	h := &jsHost{c: c, b: js.Global().Get("SSVE")}
	h.register()
	return h
}

func (h *jsHost) call(name string, args ...any) js.Value {
	if h.b.IsUndefined() || h.b.IsNull() {
		return js.Undefined()
	}
	return h.b.Call(name, args...)
}

func (h *jsHost) OpenFiles()               { h.call("openFiles") }
func (h *jsHost) LoadProjectFile()         { h.call("loadProjectFile") }
func (h *jsHost) BindAsset(id, key string) { h.call("bindAsset", id, key) }

func (h *jsHost) PreviewRect(x, y, w, hh float32) { h.call("setPreviewRect", x, y, w, hh) }

func (h *jsHost) Preview(p timeline.Project, f timeline.Frame, playing bool) {
	msg, err := json.Marshal(struct {
		W       int            `json:"w"`
		H       int            `json:"h"`
		Frame   timeline.Frame `json:"frame"`
		Playing bool           `json:"playing"`
	}{p.Width, p.Height, f, playing})
	if err == nil {
		h.call("preview", string(msg))
	}
}

func (h *jsHost) Download(name, mime string, data []byte) {
	u8 := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(u8, data)
	h.call("download", name, mime, u8)
}

func (h *jsHost) Export(p timeline.Project) {
	b, err := json.Marshal(p)
	if err == nil {
		h.call("exportMP4", string(b))
	}
}

func (h *jsHost) Capabilities() string {
	if v := h.call("capabilities"); v.Type() == js.TypeString {
		return v.String()
	}
	return ""
}

func bytesOf(v js.Value) []byte {
	if v.IsUndefined() || v.IsNull() {
		return nil
	}
	b := make([]byte, v.Get("length").Int())
	js.CopyBytesToGo(b, v)
	return b
}

// register publishes window.SSVEGo.
func (h *jsHost) register() {
	c := h.c
	on := func(fn func(args []js.Value) any) js.Func {
		return js.FuncOf(func(_ js.Value, args []js.Value) any {
			var out any
			mygo.RunOnMain(func() { out = fn(args) })
			return out
		})
	}
	errStr := func(err error) any {
		if err != nil {
			return err.Error()
		}
		return nil
	}
	api := map[string]any{
		// addAssets(json): files the page picked, probed for duration and size.
		"addAssets": on(func(a []js.Value) any {
			var list []importedAsset
			if err := json.Unmarshal([]byte(a[0].String()), &list); err != nil {
				return err.Error()
			}
			c.ImportAssets(list)
			return nil
		}),
		"projectJSON": on(func([]js.Value) any {
			b, err := c.SaveJSON()
			if err != nil {
				return nil
			}
			return string(b)
		}),
		// compose(ms) -> JSON of what is on screen and audible at that time.
		"compose": on(func(a []js.Value) any {
			b, err := json.Marshal(c.ed.Project().Compose(timeline.Ms(a[0].Int())))
			if err != nil {
				return nil
			}
			return string(b)
		}),
		"loadProject": on(func(a []js.Value) any { return errStr(c.LoadProject([]byte(a[0].String()))) }),
		"togglePlay":  on(func([]js.Value) any { c.TogglePlay(); return nil }),
		"undo":        on(func([]js.Value) any { c.Undo(); return nil }),
		"redo":        on(func([]js.Value) any { c.Redo(); return nil }),
		"notify":      on(func(a []js.Value) any { c.notify("%s", a[0].String()); return nil }),
		// Export session: begin(w,h,timescale,avcc,sampleRate,channels,asc)
		"muxBegin": on(func(a []js.Value) any {
			return errStr(h.export.begin(uint16(a[0].Int()), uint16(a[1].Int()), uint32(a[2].Int()), bytesOf(a[3]),
				uint32(a[4].Int()), uint16(a[5].Int()), bytesOf(a[6])))
		}),
		"muxVideo": on(func(a []js.Value) any {
			return errStr(h.export.video(bytesOf(a[0]), uint32(a[1].Int()), a[2].Bool(), int32(a[3].Int())))
		}),
		"muxAudio": on(func(a []js.Value) any { return errStr(h.export.audio(bytesOf(a[0]), uint32(a[1].Int()))) }),
		"muxFinish": on(func([]js.Value) any {
			b, err := h.export.finish()
			if err != nil {
				c.notify("Export failed: %v", err)
				return nil
			}
			u8 := js.Global().Get("Uint8Array").New(len(b))
			js.CopyBytesToJS(u8, b)
			return u8
		}),
	}
	obj := js.Global().Get("Object").New()
	for k, v := range api {
		obj.Set(k, v)
	}
	js.Global().Set("SSVEGo", obj)
	h.call("ready")
}
