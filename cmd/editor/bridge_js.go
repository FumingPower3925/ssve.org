//go:build js && wasm

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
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
	api    js.Value
	funcs  []js.Func // held for the life of the page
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

func (h *jsHost) Download(name, mime string, data []byte) { h.call("download", name, mime, toU8(data)) }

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

// Argument checks for callbacks from JavaScript. They return an error rather
// than panicking: a panic inside a js.FuncOf callback ends the Go runtime.

var errArgs = errors.New("invalid arguments")

func argString(args []js.Value, i int) (string, error) {
	if i >= len(args) || args[i].Type() != js.TypeString {
		return "", fmt.Errorf("%w: argument %d must be a string", errArgs, i)
	}
	return args[i].String(), nil
}

func argInt(args []js.Value, i int, lo, hi int) (int, error) {
	if i >= len(args) || args[i].Type() != js.TypeNumber {
		return 0, fmt.Errorf("%w: argument %d must be a number", errArgs, i)
	}
	f := args[i].Float()
	if math.IsNaN(f) || f < float64(lo) || f > float64(hi) || f != math.Trunc(f) {
		return 0, fmt.Errorf("%w: argument %d out of range", errArgs, i)
	}
	return int(f), nil
}

func argBool(args []js.Value, i int) (bool, error) {
	if i >= len(args) || args[i].Type() != js.TypeBoolean {
		return false, fmt.Errorf("%w: argument %d must be a boolean", errArgs, i)
	}
	return args[i].Bool(), nil
}

// argBytes reads a Uint8Array argument; optional ones may be absent, undefined or null.
func argBytes(args []js.Value, i int, optional bool) ([]byte, error) {
	if i >= len(args) || args[i].IsUndefined() || args[i].IsNull() {
		if optional {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: argument %d must be a Uint8Array", errArgs, i)
	}
	v := args[i]
	if v.Type() != js.TypeObject || !v.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil, fmt.Errorf("%w: argument %d must be a Uint8Array", errArgs, i)
	}
	b := make([]byte, v.Get("length").Int())
	js.CopyBytesToGo(b, v)
	return b, nil
}

func toU8(b []byte) js.Value {
	u8 := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u8, b)
	return u8
}

// register publishes window.SSVEGo. Every callback hops to MyGo's main
// thread, recovers from panics, and validates what JavaScript passed.
func (h *jsHost) register() {
	c := h.c
	// on wraps fn. fn returns the value for JavaScript; failures come back as
	// an error, which JavaScript sees as a string (or null where a value is expected).
	on := func(name string, valueOnOK bool, fn func(a []js.Value) (any, error)) {
		f := js.FuncOf(func(_ js.Value, args []js.Value) (out any) {
			mygo.RunOnMain(func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("SSVEGo.%s: recovered: %v", name, r)
						out = fmt.Sprintf("internal error: %v", r)
						if valueOnOK {
							out = nil
						}
					}
				}()
				v, err := fn(args)
				switch {
				case err != nil && valueOnOK:
					log.Printf("SSVEGo.%s: %v", name, err)
					out = nil
				case err != nil:
					out = err.Error()
				default:
					out = v
				}
			})
			return out
		})
		h.funcs = append(h.funcs, f)
		h.api.Set(name, f)
	}
	h.api = js.Global().Get("Object").New()

	// addAssets(json): files the page picked, probed for duration and size.
	on("addAssets", false, func(a []js.Value) (any, error) {
		str, err := argString(a, 0)
		if err != nil {
			return nil, err
		}
		var list []importedAsset
		if err := json.Unmarshal([]byte(str), &list); err != nil {
			return nil, err
		}
		c.ImportAssets(list)
		return nil, nil
	})
	on("projectJSON", true, func([]js.Value) (any, error) {
		b, err := c.SaveJSON()
		return string(b), err
	})
	// compose(ms) -> JSON of what is on screen and audible at that time.
	on("compose", true, func(a []js.Value) (any, error) {
		ms, err := argInt(a, 0, 0, int(timeline.MaxTime))
		if err != nil {
			return nil, err
		}
		b, err := json.Marshal(c.ed.Project().Compose(timeline.Ms(ms)))
		return string(b), err
	})
	on("loadProject", false, func(a []js.Value) (any, error) {
		str, err := argString(a, 0)
		if err != nil {
			return nil, err
		}
		if err := c.LoadProject([]byte(str)); err != nil {
			return nil, err
		}
		return nil, nil
	})
	on("togglePlay", false, func([]js.Value) (any, error) { c.TogglePlay(); return nil, nil })
	on("undo", false, func([]js.Value) (any, error) { c.Undo(); return nil, nil })
	on("redo", false, func([]js.Value) (any, error) { c.Redo(); return nil, nil })
	on("notify", false, func(a []js.Value) (any, error) {
		str, err := argString(a, 0)
		if err != nil {
			return nil, err
		}
		c.notify("%s", str)
		return nil, nil
	})
	// Export session: muxBegin(w, h, timescale, avcc, sampleRate, channels, asc|null)
	on("muxBegin", false, func(a []js.Value) (any, error) {
		w, err := argInt(a, 0, 1, math.MaxUint16)
		if err != nil {
			return nil, err
		}
		ht, err := argInt(a, 1, 1, math.MaxUint16)
		if err != nil {
			return nil, err
		}
		ts, err := argInt(a, 2, 1, math.MaxInt32)
		if err != nil {
			return nil, err
		}
		avcc, err := argBytes(a, 3, false)
		if err != nil {
			return nil, err
		}
		sr, err := argInt(a, 4, 0, math.MaxUint16)
		if err != nil {
			return nil, err
		}
		ch, err := argInt(a, 5, 0, math.MaxUint16)
		if err != nil {
			return nil, err
		}
		asc, err := argBytes(a, 6, true)
		if err != nil {
			return nil, err
		}
		return nil, h.export.begin(uint16(w), uint16(ht), uint32(ts), avcc, uint32(sr), uint16(ch), asc)
	})
	on("muxVideo", false, func(a []js.Value) (any, error) {
		data, err := argBytes(a, 0, false)
		if err != nil {
			return nil, err
		}
		d, err := argInt(a, 1, 1, math.MaxInt32)
		if err != nil {
			return nil, err
		}
		key, err := argBool(a, 2)
		if err != nil {
			return nil, err
		}
		cts, err := argInt(a, 3, math.MinInt32, math.MaxInt32)
		if err != nil {
			return nil, err
		}
		return nil, h.export.video(data, uint32(d), key, int32(cts))
	})
	on("muxAudio", false, func(a []js.Value) (any, error) {
		data, err := argBytes(a, 0, false)
		if err != nil {
			return nil, err
		}
		d, err := argInt(a, 1, 1, math.MaxInt32)
		if err != nil {
			return nil, err
		}
		return nil, h.export.audio(data, uint32(d))
	})
	on("muxFinish", true, func([]js.Value) (any, error) {
		b, err := h.export.finish()
		if err != nil {
			c.notify("Export failed: %v", err)
			return nil, err
		}
		return toU8(b), nil
	})
	js.Global().Set("SSVEGo", h.api)
	h.call("ready")
}
