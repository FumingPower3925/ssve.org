//go:build js && wasm

package web

import (
	"encoding/binary"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"syscall/js"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/export"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/subtitles"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// What the page sends is checked before it is used. A call with the wrong
// arguments gets an error back; it must never take the editor down, and a
// panic inside a callback from JavaScript would.

// Limits on what one call may carry.
const (
	maxListJSON = 16 << 20 // an import batch, as JSON
	maxMessage  = 4 << 10  // a status message
	maxConfig   = 1 << 20  // a decoder configuration
	maxBatch    = 1 << 22  // numbers in one batch of chunk sizes
	maxAgent    = 1 << 20  // the arguments of one call of an AI agent's tool, as JSON
)

var errArgs = errors.New("invalid arguments")

func bad(i int, what string) error {
	return fmt.Errorf("%w: argument %d must be %s", errArgs, i+1, what)
}

// short reports whether v is a string of at most limit UTF-16 units,
// without copying it: a string as long as memory allows is refused unread.
func short(v js.Value, limit int) bool {
	return v.Type() == js.TypeString && js.Global().Call("Object", v).Length() <= limit
}

func argString(args []js.Value, i, limit int) (string, error) {
	if i >= len(args) || args[i].Type() != js.TypeString {
		return "", bad(i, "a string")
	}
	if !short(args[i], limit) {
		return "", bad(i, fmt.Sprintf("a string of at most %d characters", limit))
	}
	return args[i].String(), nil
}

func argNumber(args []js.Value, i int, lo, hi float64) (float64, error) {
	if i >= len(args) || args[i].Type() != js.TypeNumber {
		return 0, bad(i, "a number")
	}
	f := args[i].Float()
	if math.IsNaN(f) || f < lo || f > hi {
		return 0, bad(i, fmt.Sprintf("a number from %v to %v", lo, hi))
	}
	return f, nil
}

// typed reports whether v is a typed array of the named class.
func typed(v js.Value, class string) bool {
	return v.Type() == js.TypeObject && v.InstanceOf(js.Global().Get(class))
}

func argBytes(args []js.Value, i, limit int) ([]byte, error) {
	if i >= len(args) || !typed(args[i], "Uint8Array") {
		return nil, bad(i, "a Uint8Array")
	}
	return bytesOf(args[i], i, limit)
}

func bytesOf(v js.Value, i, limit int) ([]byte, error) {
	n := v.Get("byteLength").Int()
	if n > limit {
		return nil, bad(i, fmt.Sprintf("at most %d bytes", limit))
	}
	b := make([]byte, n)
	js.CopyBytesToGo(b, v)
	return b, nil
}

// argInt32s reads an Int32Array of at most limit numbers.
func argInt32s(args []js.Value, i, limit int) ([]int32, error) {
	if i >= len(args) || !typed(args[i], "Int32Array") {
		return nil, bad(i, "an Int32Array")
	}
	v := args[i]
	if v.Length() > limit {
		return nil, bad(i, fmt.Sprintf("at most %d numbers", limit))
	}
	raw := make([]byte, 4*v.Length())
	js.CopyBytesToGo(raw, js.Global().Get("Uint8Array").New(v.Get("buffer"), v.Get("byteOffset"), v.Get("byteLength")))
	out := make([]int32, len(raw)/4)
	for k := range out {
		out[k] = int32(binary.LittleEndian.Uint32(raw[4*k:])) // typed arrays are little-endian wherever WebAssembly runs
	}
	return out, nil
}

// member reads a property of an object the page passed, if it has the
// type wanted.
func member(v js.Value, name string, want js.Type) (js.Value, bool) {
	m := v.Get(name)
	return m, m.Type() == want
}

// whole reads a property that must be a whole number from lo to hi.
func whole(v js.Value, name string, lo, hi float64) (int, bool) {
	m, ok := member(v, name, js.TypeNumber)
	if !ok {
		return 0, false
	}
	f := m.Float()
	if !(f >= lo && f <= hi) || f != math.Trunc(f) {
		return 0, false
	}
	return int(f), true
}

func bytesToJS(b []byte) js.Value {
	u8 := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u8, b)
	return u8
}

func int32sToJS(v []int32) js.Value {
	raw := make([]byte, 0, 4*len(v))
	for _, x := range v {
		raw = binary.LittleEndian.AppendUint32(raw, uint32(x))
	}
	return js.Global().Get("Int32Array").New(bytesToJS(raw).Get("buffer"))
}

// toJS turns a Go value into a JavaScript one by way of JSON.
func toJS(v any) (js.Value, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return js.Undefined(), err
	}
	return js.Global().Get("JSON").Call("parse", string(b)), nil
}

// begun is what exportBegin answers.
type begun struct {
	SessionID   string             `json:"sessionId"`
	ProjectJSON string             `json:"projectJson"`
	Width       int                `json:"width"`
	Height      int                `json:"height"`
	FPSNum      int                `json:"fpsNum"`
	FPSDen      int                `json:"fpsDen"`
	Frames      int64              `json:"frames"`
	DurationUs  timeline.Us        `json:"durationUs"`
	Audio       []export.AudioClip `json:"audio"`
}

// register offers the editor to the page as window.SSVEGo. Every function
// answers with an object: {value} when it worked, {error} with a message
// when it did not. Each runs on the editor's goroutine and recovers from a
// panic, which would otherwise end the program.
func (h *Host) register() {
	c := h.c
	h.api = js.Global().Get("Object").New()
	on := func(name string, fn func(a []js.Value) (any, error)) {
		f := js.FuncOf(func(_ js.Value, args []js.Value) any {
			res := js.Global().Get("Object").New()
			h.run(func() {
				defer func() {
					if r := recover(); r != nil {
						warn("SSVEGo.%s: recovered: %v", name, r)
						res.Set("error", fmt.Sprintf("internal error in %s: %v", name, r))
					}
				}()
				v, err := fn(args)
				if err != nil {
					res.Set("error", err.Error())
					return
				}
				res.Set("value", v)
			})
			return res
		})
		h.funcs = append(h.funcs, f)
		h.api.Set(name, f)
	}
	session := func(a []js.Value) (*export.Session, error) {
		id, err := argString(a, 0, 64)
		if err != nil {
			return nil, err
		}
		return c.ExportSession(id)
	}

	// command(name) runs what a toolbar button asks for.
	on("command", func(a []js.Value) (any, error) {
		name, err := argString(a, 0, 32)
		if err != nil {
			return nil, err
		}
		return nil, c.Command(name)
	})
	// agentCatalog() lists the tools an AI agent may be offered, as JSON. It
	// reads nothing of the project.
	on("agentCatalog", func([]js.Value) (any, error) { return string(editor.AgentCatalog()), nil })
	// agent(tool, argumentsJSON) runs one tool of an AI agent and answers
	// with JSON: {ok: true, …} or {ok: false, error: {code, message}}. What a
	// tool refuses is an answer, not an exception: only a call that is not
	// a call is an error. The page offers the tools only to a browser the user
	// let an agent work in.
	on("agent", func(a []js.Value) (any, error) {
		tool, err := argString(a, 0, 64)
		if err != nil {
			return nil, err
		}
		args, err := argString(a, 1, maxAgent)
		if err != nil {
			return nil, err
		}
		return string(c.AgentCall(tool, []byte(args))), nil
	})
	// state() summarizes the editor: dirty, exporting, what is missing…
	on("state", func([]js.Value) (any, error) { return toJS(c.State()) })
	// notify(message) shows a message as the editor's status.
	on("notify", func(a []js.Value) (any, error) {
		msg, err := argString(a, 0, maxMessage)
		if err != nil {
			return nil, err
		}
		c.Say(msg)
		return nil, nil
	})
	// setLanguage(code, announce) has the editor speak another language
	// ("es"), and say so when announce is true: the page changed it, it did
	// not just find out which one the browser reads.
	on("setLanguage", func(a []js.Value) (any, error) {
		code, err := argString(a, 0, 16)
		if err != nil {
			return nil, err
		}
		l, ok := i18n.Parse(code)
		if !ok {
			return nil, bad(0, "the code of a language the editor speaks")
		}
		h.speak(l, len(a) > 1 && a[1].Truthy())
		return nil, nil
	})
	// setWaveform(assetId, Uint8Array, perSecond) tells the waveform the
	// page found in the file of an asset: how loud each stretch of its
	// sound is, from 0 to 255, perSecond stretches to the second. An empty
	// array says that the file has no sound. It answers whether the editor
	// took it: it does not for an asset that is gone.
	on("setWaveform", func(a []js.Value) (any, error) {
		id, err := argString(a, 0, 64)
		if err != nil {
			return nil, err
		}
		peaks, err := argBytes(a, 1, editor.MaxPeaks)
		if err != nil {
			return nil, err
		}
		rate := 0.0
		if len(peaks) > 0 {
			if rate, err = argNumber(a, 2, 0, editor.MaxPeakRate); err != nil {
				return nil, err
			}
		}
		return c.SetWaveform(id, peaks, rate), nil
	})
	// setThumb(assetId, width, height, Uint8Array) tells the small picture
	// the page made of the file of an asset: width by height pixels of
	// four bytes each (red, green, blue, how opaque). It answers whether
	// the editor took it.
	on("setThumb", func(a []js.Value) (any, error) {
		id, err := argString(a, 0, 64)
		if err != nil {
			return nil, err
		}
		var size [2]int
		for i := range size {
			n, err := argNumber(a, i+1, 1, editor.MaxThumb)
			if err != nil || n != math.Trunc(n) {
				return nil, bad(i+1, fmt.Sprintf("a whole number from 1 to %d", editor.MaxThumb))
			}
			size[i] = int(n)
		}
		rgba, err := argBytes(a, 3, 4*editor.MaxThumb*editor.MaxThumb)
		if err != nil {
			return nil, err
		}
		if len(rgba) != 4*size[0]*size[1] {
			return nil, bad(3, "four bytes for each pixel")
		}
		return c.SetThumb(id, size[0], size[1], rgba), nil
	})
	// setFormat(width, height) gives the film one of the sizes on offer,
	// in pixels. Another size is refused in the status line.
	on("setFormat", func(a []js.Value) (any, error) {
		var size [2]int
		for i := range size {
			n, err := argNumber(a, i, 1, timeline.MaxFrame)
			if err != nil || n != math.Trunc(n) {
				return nil, bad(i, fmt.Sprintf("a whole number from 1 to %d", timeline.MaxFrame))
			}
			size[i] = int(n)
		}
		c.SetFormat(size[0], size[1])
		return nil, nil
	})
	// addAssets(json) offers files the page holds: a JSON array of
	// {key, name, kind, duration, width, height, size, hash, channels},
	// times in microseconds. It answers [{key, id, error}], one for each.
	on("addAssets", func(a []js.Value) (any, error) {
		str, err := argString(a, 0, maxListJSON)
		if err != nil {
			return nil, err
		}
		var list []editor.Media
		if err := json.Unmarshal([]byte(str), &list, json.RejectUnknownMembers(true)); err != nil {
			return nil, fmt.Errorf("%w: %w", errArgs, err)
		}
		if len(list) > timeline.MaxAssets {
			return nil, fmt.Errorf("%w: more than %d files at once", errArgs, timeline.MaxAssets)
		}
		return toJS(c.ImportAssets(list))
	})
	// voiceState(on, microseconds) tells that a voice-over is being recorded,
	// and for how long it has lasted.
	on("voiceState", func(a []js.Value) (any, error) {
		us, err := argNumber(a, 1, 0, float64(timeline.MaxTime))
		if err != nil {
			return nil, err
		}
		c.SetVoice(len(a) > 0 && a[0].Truthy(), timeline.Us(math.Round(us)))
		return nil, nil
	})
	// voiceFailed(why, detail) tells that no voice-over was made: why is
	// "denied", "missing", "unsupported", "empty", "busy" or anything else
	// for a fault, which detail describes.
	on("voiceFailed", func(a []js.Value) (any, error) {
		why, err := argString(a, 0, 32)
		if err != nil {
			return nil, err
		}
		detail := ""
		if len(a) > 1 && a[1].Type() == js.TypeString && short(a[1], maxMessage) {
			detail = a[1].String()
		}
		c.VoiceFailed(why, detail)
		return nil, nil
	})
	// importVoice(json) takes the file of a finished voice-over, as
	// addAssets takes one file: {key, name, duration, size, hash}. It puts
	// the sound on an audio track at the playhead of the moment the
	// recording began, and answers {key, id, error}.
	on("importVoice", func(a []js.Value) (any, error) {
		str, err := argString(a, 0, maxListJSON)
		if err != nil {
			return nil, err
		}
		var m editor.Media
		if err := json.Unmarshal([]byte(str), &m, json.RejectUnknownMembers(true)); err != nil {
			return nil, fmt.Errorf("%w: %w", errArgs, err)
		}
		return toJS(c.ImportVoice(m))
	})
	// setPeak(clipId, peak) answers measurePeak: the loudest sample of the
	// sound of a clip, of 1, or 0 when it is silent.
	on("setPeak", func(a []js.Value) (any, error) {
		id, err := argString(a, 0, 64)
		if err != nil {
			return nil, err
		}
		peak, err := argNumber(a, 1, 0, 1e6)
		if err != nil {
			return nil, err
		}
		c.SetPeak(id, peak)
		return nil, nil
	})
	// importSubtitles(name, bytes) parses an .srt or .vtt file and adds its
	// cues to the text track in one undo step.
	on("importSubtitles", func(a []js.Value) (any, error) {
		name, err := argString(a, 0, timeline.MaxName)
		if err != nil {
			return nil, err
		}
		data, err := argBytes(a, 1, subtitles.MaxSize)
		if err != nil {
			return nil, err
		}
		return nil, c.ImportSubtitles(name, data)
	})
	// importWords(json, lang) answers transcribe: the words the recognizer
	// heard ([{text, start, end, join}], the times in seconds on the
	// timeline), which the editor groups into captions and adds to the
	// Captions track in one undo step.
	on("importWords", func(a []js.Value) (any, error) {
		str, err := argString(a, 0, maxListJSON)
		if err != nil {
			return nil, err
		}
		lang, err := argString(a, 1, 32)
		if err != nil {
			return nil, err
		}
		return nil, c.ImportWords([]byte(str), lang)
	})
	// loadProject(bytes) opens a project file.
	on("loadProject", func(a []js.Value) (any, error) {
		data, err := argBytes(a, 0, project.MaxSize)
		if err != nil {
			return nil, err
		}
		return nil, c.LoadProject(data)
	})
	// projectJSON() returns the current project encoded in the project file format.
	on("projectJSON", func([]js.Value) (any, error) {
		data, err := c.ProjectJSON()
		if err != nil {
			return nil, err
		}
		return string(data), nil
	})
	// inspectProject(bytes) validates a serialized project without loading it.
	on("inspectProject", func(a []js.Value) (any, error) {
		data, err := argBytes(a, 0, project.MaxSize)
		if err != nil {
			return nil, err
		}
		summary, err := editor.InspectProject(data)
		if err != nil {
			return nil, err
		}
		return toJS(summary)
	})
	// restoreProject(bytes) loads a locally autosaved project.
	on("restoreProject", func(a []js.Value) (any, error) {
		data, err := argBytes(a, 0, project.MaxSize)
		if err != nil {
			return nil, err
		}
		return nil, c.RestoreProject(data)
	})
	// refuseProject(head, size) explains why a file too large to be a
	// project was not opened, from its first bytes. It always fails.
	on("refuseProject", func(a []js.Value) (any, error) {
		head, err := argBytes(a, 0, project.SniffLen)
		if err != nil {
			return nil, err
		}
		size, err := argNumber(a, 1, 0, 1<<53)
		if err != nil {
			return nil, err
		}
		return nil, c.RefuseProject(head, int64(size))
	})

	// soundPlan() is the sound of the film, as the export would mix it, for
	// the recognizer of auto-captioning: {durationUs, audio}. It locks nothing.
	on("soundPlan", func([]js.Value) (any, error) {
		d, plan := c.SoundPlan()
		return toJS(struct {
			DurationUs timeline.Us        `json:"durationUs"`
			Audio      []export.AudioClip `json:"audio"`
		}{d, plan})
	})
	// exportBegin(burnIn) freezes the project and locks the editor until muxAbort.
	// When burnIn is false, caption overlays are omitted from composed frames.
	on("exportBegin", func(a []js.Value) (any, error) {
		burnIn := true
		if len(a) > 0 && a[0].Type() == js.TypeBoolean {
			burnIn = a[0].Bool()
		}
		s, err := c.ExportBeginWithOptions(export.Options{HideCaptions: !burnIn})
		if err != nil {
			return nil, err
		}
		p := s.Project()
		w, ht := s.Size()
		return toJS(begun{SessionID: s.ID(), ProjectJSON: string(s.JSON()), Width: w, Height: ht, FPSNum: p.FPSNum, FPSDen: p.FPSDen,
			Frames: s.Frames(), DurationUs: s.Duration(), Audio: s.AudioPlan()})
	})
	// exportCompose(sessionId, timeUs) is what the film shows at a time.
	on("exportCompose", func(a []js.Value) (any, error) {
		s, err := session(a)
		if err != nil {
			return nil, err
		}
		at, err := argNumber(a, 1, 0, float64(timeline.MaxTime))
		if err != nil {
			return nil, err
		}
		return toJS(s.Compose(timeline.Us(math.Round(at))))
	})
	// muxBegin(sessionId, avcc, color, audio) says what the encoders make:
	// the video's decoder configuration, its colour space ({primaries,
	// transfer, matrix, fullRange} or null), and the audio ({codec,
	// sampleRate, channels, description} or null).
	on("muxBegin", func(a []js.Value) (any, error) {
		s, err := session(a)
		if err != nil {
			return nil, err
		}
		v := export.Video{}
		if v.AVCC, err = argBytes(a, 1, maxConfig); err != nil {
			return nil, err
		}
		if len(a) > 2 && a[2].Type() == js.TypeObject {
			for name, dst := range map[string]*string{"primaries": &v.Primaries, "transfer": &v.Transfer, "matrix": &v.Matrix} {
				if m, ok := member(a[2], name, js.TypeString); ok && short(m, 32) {
					*dst = m.String()
				}
			}
			if m, ok := member(a[2], "fullRange", js.TypeBoolean); ok {
				v.FullRange = m.Bool()
			}
		}
		var audio *export.Audio
		if len(a) > 3 && a[3].Type() == js.TypeObject {
			audio = &export.Audio{}
			codec, ok := member(a[3], "codec", js.TypeString)
			if !ok || !short(codec, 32) {
				return nil, bad(3, "an audio configuration with a codec")
			}
			audio.Codec = codec.String()
			for name, dst := range map[string]*int{"sampleRate": &audio.SampleRate, "channels": &audio.Channels} {
				if *dst, ok = whole(a[3], name, 1, 1e6); !ok {
					return nil, bad(3, "an audio configuration with a "+name)
				}
			}
			if d := a[3].Get("description"); typed(d, "Uint8Array") {
				if audio.Description, err = bytesOf(d, 3, maxConfig); err != nil {
					return nil, err
				}
			}
		}
		return nil, s.Configure(v, audio)
	})
	// muxVideo(sessionId, Int32Array) records encoded frames, in order:
	// for each its size in bytes, then 1 for a key frame or 0.
	on("muxVideo", func(a []js.Value) (any, error) {
		s, err := session(a)
		if err != nil {
			return nil, err
		}
		list, err := argInt32s(a, 1, maxBatch)
		if err != nil || len(list)%2 != 0 {
			return nil, bad(1, "an Int32Array of size and key pairs")
		}
		for i := 0; i < len(list); i += 2 {
			if list[i] <= 0 {
				return nil, bad(1, "an Int32Array of positive sizes")
			}
			if err := s.AddVideo(uint32(list[i]), list[i+1] != 0); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	// muxAudio(sessionId, Int32Array) records encoded audio frames, in
	// order: for each its size in bytes, then its length in microseconds.
	on("muxAudio", func(a []js.Value) (any, error) {
		s, err := session(a)
		if err != nil {
			return nil, err
		}
		list, err := argInt32s(a, 1, maxBatch)
		if err != nil || len(list)%2 != 0 {
			return nil, bad(1, "an Int32Array of size and length pairs")
		}
		for i := 0; i < len(list); i += 2 {
			if list[i] <= 0 {
				return nil, bad(1, "an Int32Array of positive sizes")
			}
			if err := s.AddAudio(uint32(list[i]), timeline.Us(list[i+1])); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	// muxFinish(sessionId) answers {header, order}: the head of the MP4
	// file, and the chunks that follow it as [track, first, count, …].
	on("muxFinish", func(a []js.Value) (any, error) {
		s, err := session(a)
		if err != nil {
			return nil, err
		}
		header, order, err := s.Finish()
		if err != nil {
			return nil, err
		}
		flat := make([]int32, 0, 3*len(order))
		for _, o := range order {
			flat = append(flat, int32(o.Track), int32(o.First), int32(o.Count))
		}
		out := js.Global().Get("Object").New()
		out.Set("header", bytesToJS(header))
		out.Set("order", int32sToJS(flat))
		return out, nil
	})
	// muxAbort(sessionId) ends the export, finished or not, and unlocks the
	// editor. Ending one that is over does nothing.
	on("muxAbort", func(a []js.Value) (any, error) {
		id, err := argString(a, 0, 64)
		if err != nil {
			return nil, err
		}
		c.ExportEnd(id)
		return nil, nil
	})
	js.Global().Set("SSVEGo", h.api)
}
