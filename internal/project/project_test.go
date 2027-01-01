package project

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

const sec = timeline.Second

// sample is a project using every part of the format.
func sample(t testing.TB) timeline.Project {
	t.Helper()
	p := timeline.New("demo")
	step := func(q timeline.Project, _ string, err error) timeline.Project {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return q
	}
	p = step(p.AddAsset(timeline.Asset{Name: "v.mp4", Kind: timeline.AssetVideo, Duration: 10 * sec, Width: 1920, Height: 1080, Size: 123456, Hash: "s1:00ff"}))
	p = step(p.AddAsset(timeline.Asset{Name: "i.png", Kind: timeline.AssetImage}))
	p = step(p.AddAsset(timeline.Asset{Name: "a.wav", Kind: timeline.AssetAudio, Duration: 4 * sec}))
	p = step(p.AddClip("video-1", "a1", 0))
	p = step(p.AddClip("video-1", "a2", 10*sec))
	p = step(p.AddClip("audio-1", "a3", 0))
	p = step(p.AddClip("music-1", "a3", sec))
	p = step(p.AddText("text-1", 0, 3*sec, timeline.Overlay{Text: "héllo \"q\" <b>", FadeIn: 200 * timeline.Millisecond}))
	p = step(p.AddText("text-1", sec, sec, timeline.Overlay{Text: "second", Color: "#ff000080"}))
	q, err := p.SetVolume("music-1", 0.3)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := sample(t)
	data, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	q, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p, q) {
		t.Fatalf("round trip changed the project:\n%+v\n%+v", p, q)
	}
	again, _ := Save(q)
	if !bytes.Equal(data, again) {
		t.Fatalf("saving twice differs:\n%s\n%s", data, again)
	}
	s := string(data)
	for _, want := range []string{
		"{\n  \"version\": 2,", `"fpsNum": 30`, `"fpsDen": 1`, `"id": "video-1"`, `"name": "Video"`, `"kind": "music"`,
		`"size": 123456`, `"hash": "s1:00ff"`, `"duration": 10000000`, `"text": "héllo \"q\" <b>"`, `"color": "#ff000080"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("saved project lacks %s:\n%s", want, s)
		}
	}
	// Unknown sizes and hashes are left out, and a file ends with a newline.
	if strings.Count(s, `"hash"`) != 1 || strings.Count(s, `"size"`) != 3 /* asset size + 2 overlay sizes */ || !strings.HasSuffix(s, "}\n") {
		t.Errorf("omitted fields:\n%s", s)
	}
	if strings.Contains(s, "null") {
		t.Errorf("saved project has a null:\n%s", s)
	}
}

// A project value whose slices are nil still saves "assets": [] and loads.
func TestSaveNeverWritesNull(t *testing.T) {
	p := timeline.New("n")
	p.Assets = nil
	for i := range p.Tracks {
		p.Tracks[i].Clips = nil
	}
	data, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "null") || !strings.Contains(string(data), `"assets": []`) || !strings.Contains(string(data), `"clips": []`) {
		t.Fatalf("%s", data)
	}
	if p.Assets != nil {
		t.Fatal("Save changed its argument")
	}
	q, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if q.Assets == nil || q.Tracks[1].Clips == nil {
		t.Fatal("loaded slices are nil")
	}
}

// A file whose slices are null or missing loads with empty ones.
func TestLoadNormalizesNilSlices(t *testing.T) {
	in := `{"version":1,"name":"n","width":1280,"height":720,"fpsNum":30,"fpsDen":1,"nextId":1,"assets":null,"tracks":[
		{"id":"video-1","name":"Video","kind":"video","volume":1,"muted":false,"clips":null},
		{"id":"audio-1","name":"Audio","kind":"audio","volume":1,"muted":false},
		{"id":"music-1","name":"Music","kind":"music","volume":1,"muted":false,"clips":[]},
		{"id":"text-1","name":"Text","kind":"text","volume":1,"muted":false,"clips":[]}]}`
	p, err := Load([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if p.Assets == nil {
		t.Fatal("assets nil")
	}
	for _, tr := range p.Tracks {
		if tr.Clips == nil {
			t.Fatalf("track %s clips nil", tr.ID)
		}
	}
}

// Text clips saved out of start order (an earlier build could do that) load
// sorted instead of being refused.
func TestLoadSortsClips(t *testing.T) {
	good, _ := Save(sample(t))
	raw := swapClips(t, string(good))
	if raw == string(good) {
		t.Fatal("setup: the clips were not swapped")
	}
	var order []string
	for _, id := range []string{`"id": "t8"`, `"id": "t9"`} {
		if !strings.Contains(raw, id) {
			t.Fatalf("setup: %s not in\n%s", id, raw)
		}
		order = append(order, id)
	}
	if strings.Index(raw, order[0]) < strings.Index(raw, order[1]) {
		t.Fatalf("setup: the later clip should come first in\n%s", raw)
	}
	q, err := Load([]byte(raw))
	if err != nil {
		t.Fatalf("unsorted text clips refused: %v", err)
	}
	clips := q.Tracks[0].Clips
	if len(clips) != 2 || clips[0].ID != "t8" || clips[0].Start > clips[1].Start {
		t.Fatalf("not sorted: %+v", clips)
	}
	// What loads, saves in order.
	again, _ := Save(q)
	if string(again) != string(good) {
		t.Fatalf("normalized project differs from the original:\n%s", again)
	}
}

// swapClips exchanges the two text clips of a saved sample project.
func swapClips(t *testing.T, s string) string {
	t.Helper()
	open := strings.Index(s, `"clips": [`) // of the first track, which holds the texts
	body := s[open+len(`"clips": [`):]
	end := strings.Index(body, "]\n    }")
	if end < 0 {
		t.Fatalf("setup: text track not found in\n%s", s)
	}
	clips := body[:end]
	mid := strings.Index(clips, "},\n        {")
	if mid < 0 {
		t.Fatalf("setup: two clips not found in\n%s", clips)
	}
	first, second := clips[:mid+1], clips[mid+2:]
	return s[:open+len(`"clips": [`)] + second + "," + first + body[end:]
}

func TestLoadIsStrict(t *testing.T) {
	good, _ := Save(sample(t))
	g := string(good)
	if _, err := Load(good); err != nil {
		t.Fatal(err)
	}
	unknown := map[string]string{
		"top-level typo":   strings.Replace(g, `"name": "demo"`, `"name": "demo", "widht": 5`, 1),
		"future field":     strings.Replace(g, `"nextId"`, `"transitions": [], "nextId"`, 1),
		"old fps field":    strings.Replace(g, `"fpsNum": 30`, `"fps": 30, "fpsNum": 30`, 1),
		"asset field":      strings.Replace(g, `"kind": "image"`, `"kind": "image", "thumbnail": "x"`, 1),
		"clip field":       strings.Replace(g, `"in": 0`, `"in": 0, "opacity": 0.5`, 1),
		"overlay field":    strings.Replace(g, `"color": "#ffffff"`, `"color": "#ffffff", "font": "x"`, 1),
		"track field":      strings.Replace(g, `"muted": false`, `"muted": false, "pan": 0.5`, 1),
		"wrong case":       strings.Replace(g, `"nextId"`, `"NextID"`, 1),
		"duplicate member": strings.Replace(g, `"name": "demo"`, `"name": "demo", "name": "x"`, 1),
		"wrong type":       strings.Replace(g, `"width": 1280`, `"width": "1280"`, 1),
		"float time":       strings.Replace(g, `"duration": 10000000`, `"duration": 1.5`, 1),
	}
	for name, in := range unknown {
		if in == g {
			t.Fatalf("%s: setup did not change the file", name)
		}
		if _, err := Load([]byte(in)); !errors.Is(err, ErrUnknown) && !errors.Is(err, ErrNotProject) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	damaged := map[string]string{
		"fps":         strings.Replace(g, `"fpsNum": 30`, `"fpsNum": 0`, 1),
		"volume":      strings.Replace(g, `"volume": 1`, `"volume": 9`, 1),
		"track kind":  strings.Replace(g, `"kind": "music"`, `"kind": "mus"`, 1),
		"dup id":      strings.Replace(g, `"id": "a2"`, `"id": "a1"`, 1),
		"missing ast": strings.Replace(g, `"assetId": "a2"`, `"assetId": "zz"`, 1),
		"overlap":     strings.Replace(g, `"start": 10000000`, `"start": 5`, 1),
		"past source": strings.Replace(g, `"in": 0`, `"in": 99000000`, 1),
		"colour":      strings.Replace(g, `"color": "#ff000080"`, `"color": "javascript:1"`, 1),
		"position":    strings.Replace(g, `"y": 0.85`, `"y": 85`, 1),
		"tiny clip":   strings.Replace(g, `"duration": 3000000`, `"duration": 5`, 1),
		"no tracks":   `{"version":1,"name":"","width":1,"height":1,"fpsNum":1,"fpsDen":1,"nextId":1,"assets":[],"tracks":[]}`,
		"huge start":  strings.Replace(g, `"start": 10000000,`, `"start": 9223372036854775800,`, 1),
	}
	for name, in := range damaged {
		if in == g {
			t.Fatalf("%s: setup did not change the file", name)
		}
		if _, err := Load([]byte(in)); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	// What went wrong is in the message.
	_, err := Load([]byte(unknown["future field"]))
	if err == nil || !strings.Contains(err.Error(), "transitions") {
		t.Errorf("unknown member not named: %v", err)
	}
	_, err = Load([]byte(damaged["missing ast"]))
	if err == nil || !errors.Is(err, timeline.ErrNotFound) || !strings.Contains(err.Error(), `"zz"`) {
		t.Errorf("damage not described: %v", err)
	}
}

func TestLoadTellsFilesApart(t *testing.T) {
	legacy := `{
  "name": "My Holiday",
  "created": "2025-01-02T10:00:00.000Z",
  "lastModified": "2025-01-02T10:05:00.000Z",
  "tracks": [{"id": "video-track", "type": "video", "name": "Video", "clips": [], "volume": 1, "muted": false}],
  "textOverlays": [],
  "exportSettings": {"resolution": "1080p", "quality": "high"},
  "assets": [{"id": "x", "name": "a.mp4", "type": "video", "fileData": "data:video/mp4;base64,AAAA"}]
}`
	cases := []struct {
		name, in string
		want     error
	}{
		{"legacy .ssve", legacy, ErrLegacy},
		{"legacy, minimal", `{"tracks":[],"assets":[]}`, ErrLegacy},
		{"newer format", `{"version": 3, "name": "x", "scenes": []}`, ErrNewer},
		{"version zero", `{"version": 0, "tracks": []}`, ErrNotProject},
		{"negative version", `{"version": -1}`, ErrNotProject},
		{"version as text", `{"version": "1"}`, ErrNotProject},
		{"some other json", `{"hello": "world"}`, ErrNotProject},
		{"empty object", `{}`, ErrNotProject},
		{"array", `[1, 2, 3]`, ErrNotProject},
		{"not json", `{`, ErrNotProject},
		{"empty", ``, ErrNotProject},
		{"text", `hello`, ErrNotProject},
		{"trailing data", `{"version": 1} x`, ErrNotProject},
	}
	for _, tc := range cases {
		_, err := Load([]byte(tc.in))
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	if !strings.HasPrefix(ErrLegacy.Error(), "This project was created with an older version of SSVE") {
		t.Errorf("legacy message: %q", ErrLegacy)
	}
	if _, err := Load([]byte(`{"version": 4}`)); err == nil || !strings.Contains(err.Error(), "file format 4") {
		t.Errorf("newer version not named: %v", err)
	}
	// A byte order mark in front does not hide a good file.
	good, _ := Save(timeline.New("bom"))
	if _, err := Load(append([]byte("\xef\xbb\xbf"), good...)); err != nil {
		t.Errorf("byte order mark: %v", err)
	}
}

// A text's backdrop came after the first files of this format were written.
// Those files have no such member and mean no backdrop, and a file is given
// the member only where a text has one: what was saved before is still
// opened, and saves again as it was, byte for byte.
func TestBackdropIsOptional(t *testing.T) {
	before := `{"version":1,"name":"t","width":1280,"height":720,"fpsNum":30,"fpsDen":1,"nextId":3,"assets":[],"tracks":[` +
		`{"id":"video-1","name":"Video","kind":"video","volume":1,"muted":false,"clips":[]},{"id":"audio-1","name":"Audio","kind":"audio","volume":1,"muted":false,"clips":[]},` +
		`{"id":"music-1","name":"Music","kind":"music","volume":1,"muted":false,"clips":[]},{"id":"text-1","name":"Text","kind":"text","volume":1,"muted":false,"clips":[` +
		`{"id":"t1","start":0,"in":0,"duration":3000000,"overlay":{"text":"Title","fadeIn":500000,"fadeOut":500000,"x":0.5,"y":0.85,"size":0.08,"color":"#ffffff"}},` +
		`{"id":"t2","start":1000000,"in":0,"duration":1000000,"overlay":{"text":"Second","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.5,"size":0.12,"color":"#fbbf24"}}]}]}`
	p, err := Load([]byte(before))
	if err != nil {
		t.Fatalf("a file without backdrops: %v", err)
	}
	texts := p.Tracks[0].Clips
	if len(texts) != 2 || texts[0].Overlay.Backdrop || texts[1].Overlay.Backdrop {
		t.Fatalf("%+v", texts)
	}
	plain, err := Save(p)
	if err != nil || strings.Contains(string(plain), "backdrop") {
		t.Fatalf("%v: a project without a backdrop names one:\n%s", err, plain)
	}
	if sampled, _ := Save(sample(t)); strings.Contains(string(sampled), "backdrop") {
		t.Fatalf("the sample names a backdrop it does not have:\n%s", sampled)
	}

	o := *texts[0].Overlay
	o.Backdrop = true
	q, err := p.SetOverlay("t1", o)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Save(q)
	if err != nil || strings.Count(string(data), `"backdrop": true`) != 1 || strings.Contains(string(data), `"backdrop": false`) {
		t.Fatalf("%v: one text has a backdrop:\n%s", err, data)
	}
	// Nothing else of the file changed.
	if want := strings.Replace(string(plain), "\"color\": \"#ffffff\"", "\"color\": \"#ffffff\",\n            \"backdrop\": true", 1); string(data) != want {
		t.Fatalf("the file with a backdrop:\n%s\nwant:\n%s", data, want)
	}
	r, err := Load(data)
	if err != nil || !reflect.DeepEqual(q, r) {
		t.Fatalf("round trip with a backdrop: %v\n%+v\n%+v", err, q, r)
	}
	// Written as false, by hand, it means the same as left out.
	explicit, err := Load([]byte(strings.Replace(before, `"color":"#ffffff"`, `"color":"#ffffff","backdrop":false`, 1)))
	if err != nil || !reflect.DeepEqual(explicit, p) {
		t.Fatalf("an explicit false: %v", err)
	}
	for name, bad := range map[string]string{
		"text":   strings.Replace(before, `"color":"#ffffff"`, `"color":"#ffffff","backdrop":"yes"`, 1),
		"number": strings.Replace(before, `"color":"#ffffff"`, `"color":"#ffffff","backdrop":1`, 1),
		"typo":   strings.Replace(before, `"color":"#ffffff"`, `"color":"#ffffff","backdrops":true`, 1),
		"twice":  strings.Replace(before, `"color":"#ffffff"`, `"color":"#ffffff","backdrop":true,"backdrop":true`, 1),
	} {
		if _, err := Load([]byte(bad)); !errors.Is(err, ErrUnknown) && !errors.Is(err, ErrNotProject) {
			t.Errorf("a backdrop written as %s: %v", name, err)
		}
	}
}

func TestSizeLimits(t *testing.T) {
	good, _ := Save(timeline.New("big"))
	padded := append(bytes.Clone(good[:len(good)-1]), bytes.Repeat([]byte(" "), MaxSize)...)
	_, err := Load(padded)
	if !errors.Is(err, ErrTooLarge) || !strings.Contains(err.Error(), "8.0 MiB") {
		t.Fatalf("oversize: %v", err)
	}
	// An old project is usually far over the limit, its media being inside:
	// it is still recognised, from its first bytes alone.
	legacyHead := []byte(`{"name":"x","created":"2025","lastModified":"2025","tracks":[],"textOverlays":[],"exportSettings":{},"assets":[{"fileData":"data:video/mp4;base64,AAAAAAAAAAAAAAAAAAAA`)
	if err := Oversize(legacyHead, 500<<20); !errors.Is(err, ErrLegacy) {
		t.Fatalf("large legacy file: %v", err)
	}
	huge := append(bytes.Clone(legacyHead), bytes.Repeat([]byte("A"), MaxSize)...)
	if _, err := Load(huge); !errors.Is(err, ErrLegacy) {
		t.Fatalf("large legacy file through Load: %v", err)
	}
	if err := Oversize(good, 9<<20); !errors.Is(err, ErrTooLarge) || !strings.Contains(err.Error(), "9.0 MiB") {
		t.Fatalf("large project: %v", err)
	}
	if err := Oversize([]byte("garbage"), 9<<20); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("large garbage: %v", err)
	}
	if err := Oversize(nil, 9<<20); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("no head: %v", err)
	}
	// A project too large to be read back is not written either.
	p := timeline.New("big")
	text := strings.Repeat("x", timeline.MaxText)
	for i := range 2200 {
		p.Tracks[0].Clips = append(p.Tracks[0].Clips, timeline.Clip{ID: "t" + string(rune('a'+i%26)) + strings.Repeat("9", i/26+1), Duration: sec,
			Overlay: &timeline.Overlay{Text: text, X: 0.5, Y: 0.5, Size: 0.1, Color: "#fff"}})
	}
	if _, err := Save(p); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversize save: %v", err)
	}
}

func TestTopLevelNames(t *testing.T) {
	cases := map[string][]string{
		`{"a":1,"b":{"c":[1,2,{"d":3}]},"e":"x"}`: {"a", "b", "e"},
		`{"a":1,"b":[1,2`:                         {"a", "b"},
		`{"a":1,"b"`:                              {"a", "b"},
		`{"a"`:                                    {"a"},
		`{`:                                       nil,
		`[1]`:                                     nil,
		``:                                        nil,
		`{"a":1,"a":2}`:                           {"a"},
	}
	for in, want := range cases {
		if got := topLevelNames([]byte(in)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", in, got, want)
		}
	}
}

// FuzzLoad feeds Load arbitrary bytes. It must never panic, and whatever it
// accepts must be valid, save again, and load back as the same project.
func FuzzLoad(f *testing.F) {
	good, err := Save(sample(f))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(good)
	empty, _ := Save(timeline.New("empty"))
	f.Add(empty)
	// Text clips that overlap and start together, saved out of order.
	f.Add([]byte(`{"version":1,"name":"t","width":640,"height":360,"fpsNum":30000,"fpsDen":1001,"nextId":9,"assets":[],"tracks":[` +
		`{"id":"video-1","name":"V","kind":"video","volume":1,"muted":false,"clips":[]},{"id":"audio-1","name":"A","kind":"audio","volume":0.5,"muted":true,"clips":[]},` +
		`{"id":"music-1","name":"M","kind":"music","volume":2,"muted":false,"clips":[]},{"id":"text-1","name":"T","kind":"text","volume":1,"muted":false,"clips":[` +
		`{"id":"t2","start":2000000,"in":0,"duration":1000000,"overlay":{"text":"b","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.85,"size":0.08,"color":"#fff"}},` +
		`{"id":"t1","start":0,"in":0,"duration":4000000,"overlay":{"text":"a","fadeIn":500000,"fadeOut":500000,"x":0,"y":1,"size":1,"color":"#ffffff80"}},` +
		`{"id":"t3","start":0,"in":0,"duration":100000,"overlay":{"text":"","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.5,"size":0.5,"color":"#000000"}}]}]}`))
	// A text with a backdrop, in a frame that stands upright.
	f.Add([]byte(`{"version":1,"name":"b","width":1080,"height":1920,"fpsNum":30,"fpsDen":1,"nextId":2,"assets":[],"tracks":[` +
		`{"id":"video-1","name":"V","kind":"video","volume":1,"muted":false,"clips":[]},{"id":"audio-1","name":"A","kind":"audio","volume":1,"muted":false,"clips":[]},` +
		`{"id":"music-1","name":"M","kind":"music","volume":1,"muted":false,"clips":[]},{"id":"text-1","name":"T","kind":"text","volume":1,"muted":false,"clips":[` +
		`{"id":"t1","start":0,"in":0,"duration":2000000,"overlay":{"text":"a","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.15,"size":0.05,"color":"#38bdf8","backdrop":true}}]}]}`))
	f.Add([]byte(`{"name":"old","created":"x","tracks":[],"textOverlays":[],"assets":[]}`))
	f.Add([]byte(`{"version":3}`))
	f.Add([]byte(`{"version":2}`))
	f.Add([]byte(`{"version":1}`))
	f.Add([]byte(formatOne))
	if two, err := Save(layered(f)); err == nil {
		f.Add(two)
	}
	if tr, err := layered(f).SetTransform("c4", timeline.Transform{Scale: timeline.ScaleFill, Rotation: 90, FlipH: true, Size: 0.3, PosX: 1, PosY: 1}); err == nil {
		if tr, err = tr.SetClipColor("c4", timeline.Color{Brightness: 20, Contrast: -10, Saturation: -100}); err == nil {
			if b, err := Save(tr); err == nil {
				f.Add(b)
			}
		}
	}
	f.Add([]byte(`[]`))
	f.Add([]byte("\xef\xbb\xbf{}"))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Load(data)
		if err != nil {
			return
		}
		if err := p.Validate(); err != nil {
			t.Fatalf("Load accepted an invalid project: %v", err)
		}
		saved, err := Save(p)
		if err != nil {
			if errors.Is(err, ErrTooLarge) {
				return // indentation can push a file that loaded over the limit
			}
			t.Fatalf("a loaded project does not save: %v", err)
		}
		q, err := Load(saved)
		if err != nil {
			t.Fatalf("a saved project does not load: %v\n%s", err, saved)
		}
		if !reflect.DeepEqual(p, q) {
			t.Fatalf("round trip changed the project:\n%+v\n%+v", p, q)
		}
		// Composing any moment of an accepted project is safe.
		c := timeline.NewComposer(p)
		for _, at := range []timeline.Us{0, p.Duration() / 2, p.Duration() - 1, p.Duration()} {
			c.Frame(at)
		}
		p.FrameCount()
	})
}

// formatOne is a project file as the first format wrote it: version 1, one
// track of each kind, no fade and no mute on a clip of media.
const formatOne = `{
  "version": 1,
  "name": "holiday",
  "width": 1920,
  "height": 1080,
  "fpsNum": 30,
  "fpsDen": 1,
  "nextId": 7,
  "assets": [
    {"id": "a1", "name": "beach.mp4", "kind": "video", "duration": 10000000, "width": 1920, "height": 1080, "size": 4096, "hash": "s1:00ff"},
    {"id": "a2", "name": "voice.wav", "kind": "audio", "duration": 4000000}
  ],
  "tracks": [
    {"id": "video-1", "name": "Video", "kind": "video", "volume": 1, "muted": false, "clips": [
      {"id": "c3", "assetId": "a1", "start": 0, "in": 0, "duration": 6000000},
      {"id": "c4", "assetId": "a1", "start": 6000000, "in": 6000000, "duration": 4000000}]},
    {"id": "audio-1", "name": "Audio", "kind": "audio", "volume": 0.8, "muted": false, "clips": [
      {"id": "c5", "assetId": "a2", "start": 1000000, "in": 0, "duration": 4000000}]},
    {"id": "music-1", "name": "Music", "kind": "music", "volume": 1, "muted": true, "clips": []},
    {"id": "text-1", "name": "Text", "kind": "text", "volume": 1, "muted": false, "clips": [
      {"id": "t6", "start": 0, "in": 0, "duration": 3000000, "overlay": {"text": "Title", "fadeIn": 500000, "fadeOut": 500000, "x": 0.5, "y": 0.85, "size": 0.08, "color": "#ffffff", "backdrop": true}}]}
  ]
}`

// A file of the first format still opens, as the project it always was. It
// becomes a project of this format, and is saved as one.
func TestOlderFormatStillOpens(t *testing.T) {
	p, err := Load([]byte(formatOne))
	if err != nil {
		t.Fatalf("a version 1 file: %v", err)
	}
	if p.Version != timeline.SchemaVersion || timeline.SchemaVersion != 2 || timeline.OldestVersion != 1 {
		t.Fatalf("opened as version %d (this format is %d, the oldest read %d)", p.Version, timeline.SchemaVersion, timeline.OldestVersion)
	}
	if p.Name != "holiday" || p.Width != 1920 || len(p.Assets) != 2 || len(p.Tracks) != 4 || p.ClipCount() != 4 {
		t.Fatalf("%+v", p)
	}
	_, cut, _ := p.FindClip("c4")
	_, title, _ := p.FindClip("t6")
	if cut.In != 6*sec || cut.FadeIn != 0 || cut.FadeOut != 0 || cut.Muted || !title.Overlay.Backdrop || title.Overlay.FadeIn != sec/2 {
		t.Fatalf("clips %+v %+v", cut, title.Overlay)
	}
	if tr, _ := p.Track("music-1"); !tr.Muted {
		t.Fatal("the music track was muted")
	}
	// Its tracks lie as this format lays them: the titles on top, then the
	// picture and the sound in the order they had.
	var order []string
	for _, tr := range p.Tracks {
		order = append(order, tr.ID)
	}
	if strings.Join(order, " ") != "text-1 video-1 audio-1 music-1" {
		t.Fatalf("tracks in the order %v", order)
	}
	// It plays as it did: the video with its sound, the voice at its volume.
	f := p.Compose(2 * sec)
	if len(f.Videos) != 1 || f.Videos[0].Alpha != 1 || len(f.Audio) != 2 || len(f.Texts) != 1 {
		t.Fatalf("frame %+v", f)
	}
	data, err := Save(p)
	if err != nil || !strings.HasPrefix(string(data), "{\n  \"version\": 2,") {
		t.Fatalf("%v: saved as:\n%.60s", err, data)
	}
	// Nothing of this format is written for a project that uses none of
	// it: the one fade is the title's, the one mute the music track's.
	s := string(data)
	if strings.Count(s, `"fadeIn"`) != 1 || strings.Count(s, `"fadeOut"`) != 1 || strings.Count(s, `"muted": true`) != 1 || strings.Contains(s, `"music":`) {
		t.Errorf("the saved file names what the project does not use:\n%s", s)
	}
	q, err := Load(data)
	if err != nil || !reflect.DeepEqual(p, q) {
		t.Fatalf("round trip: %v", err)
	}
	// The same file, said to be of a format not yet made, is not read.
	if _, err := Load([]byte(strings.Replace(formatOne, `"version": 1`, `"version": 3`, 1))); !errors.Is(err, ErrNewer) {
		t.Fatalf("version 3: %v", err)
	}
}

// Solo and gain are written only when they are used, so a project that has
// none is the file it was before them, and a file that says "solo" or "gain"
// is read back as such.
func TestSoloAndGainAreOptional(t *testing.T) {
	p := sample(t)
	plain, _ := Save(p)
	if strings.Contains(string(plain), `"solo"`) || strings.Contains(string(plain), `"gain"`) {
		t.Fatalf("a project that uses neither names them:\n%s", plain)
	}
	p, err := p.SetSolo("audio-1", true)
	if err != nil {
		t.Fatal(err)
	}
	voice, _ := p.Track("audio-1")
	p, err = p.SetClipGain(voice.Clips[0].ID, 1.5)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"solo": true`) || !strings.Contains(string(data), `"gain": 1.5`) {
		t.Fatalf("solo and gain are not written:\n%s", data)
	}
	q, err := Load(data)
	if err != nil || !reflect.DeepEqual(p, q) {
		t.Fatalf("round trip: %v", err)
	}
	// A file of the first format, which knows neither, loads with none.
	old, err := Load([]byte(formatOne))
	if err != nil || old.Soloing() {
		t.Fatalf("version 1: %v", err)
	}
	// What they may not be is refused: a solo on the text track, a gain out
	// of range.
	g := string(data)
	for name, in := range map[string]string{
		"solo on text": strings.Replace(string(plain), `"muted": false,`, `"muted": false, "solo": true,`, 1),
		"gain over 2":  strings.Replace(g, `"gain": 1.5`, `"gain": 5`, 1),
		"gain under 0": strings.Replace(g, `"gain": 1.5`, `"gain": -1`, 1),
	} {
		if in == g || in == string(plain) {
			t.Fatalf("%s: setup did not change the file", name)
		}
		if _, err := Load([]byte(in)); err == nil {
			t.Errorf("%s was loaded", name)
		}
	}
}

// layered is a project that uses what the second format added: two video
// tracks, fades, a muted clip, the sound of a video on an audio track, a
// file marked as music, and no music track.
func layered(t testing.TB) timeline.Project {
	t.Helper()
	p := timeline.New("layers")
	step := func(q timeline.Project, _ string, err error) timeline.Project {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return q
	}
	must := func(q timeline.Project, err error) timeline.Project { return step(q, "", err) }
	p = step(p.AddAsset(timeline.Asset{Name: "v.mp4", Kind: timeline.AssetVideo, Duration: 10 * sec}))
	p = step(p.AddAsset(timeline.Asset{Name: "song.mp3", Kind: timeline.AssetAudio, Duration: 60 * sec, Music: true}))
	p = step(p.AddAsset(timeline.Asset{Name: "i.png", Kind: timeline.AssetImage}))
	p = step(p.AddClip("video-1", "a1", 0))
	p = step(p.AddTrack(timeline.TrackVideo))
	p = step(p.AddClip(p.Tracks[1].ID, "a3", 2*sec))
	p = must(p.SetFades(p.Tracks[1].Clips[0].ID, sec, 2*sec))
	p = step(p.DetachAudio(p.Tracks[2].Clips[0].ID))
	p = must(p.RemoveTrack("music-1"))
	return p
}

func TestSecondFormatRoundTrip(t *testing.T) {
	p := layered(t)
	data, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{`"version": 2`, `"fadeIn": 1000000`, `"fadeOut": 2000000`, `"muted": true`, `"music": true`} {
		if !strings.Contains(s, want) {
			t.Errorf("saved project lacks %s:\n%s", want, s)
		}
	}
	if strings.Count(s, `"music": true`) != 1 || strings.Contains(s, `"music": false`) || strings.Contains(s, `"kind": "music"`) {
		t.Errorf("what is music:\n%s", s)
	}
	q, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p, q) {
		t.Fatalf("round trip changed the project:\n%+v\n%+v", p, q)
	}
	// The sound of the video is on the audio track, and the film has no
	// music track: neither is a project of the first format.
	tr, _ := q.Track("audio-1")
	if len(tr.Clips) != 1 || tr.Clips[0].AssetID != "a1" || len(q.Tracks) != 4 {
		t.Fatalf("%+v", q.Tracks)
	}
}

// Clip transforms are omitted when left at the default (Fit, 0°, unflipped)
// so format 1 and format 2 projects without them stay unchanged, and
// non-default transforms round-trip cleanly with strict validation.
func TestTransformPersistenceAndBackwardsCompatibility(t *testing.T) {
	p := sample(t)
	plain, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), `"transform"`) {
		t.Fatalf("default clips should not write transform:\n%s", plain)
	}
	// Format 1 file opens with zero transforms on all clips.
	v1, err := Load([]byte(formatOne))
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range v1.Tracks {
		for _, cl := range tr.Clips {
			if !cl.Transform.IsZero() {
				t.Fatalf("v1 clip %s has non-zero transform %+v", cl.ID, cl.Transform)
			}
		}
	}

	// Non-default transforms round-trip cleanly and omit zero subfields.
	q, err := p.SetFrame(1080, 1350)
	if err != nil {
		t.Fatal(err)
	}
	q, err = q.SetTransform("c4", timeline.Transform{Scale: timeline.ScaleFill, Rotation: 90, FlipH: true})
	if err != nil {
		t.Fatal(err)
	}
	q, err = q.SetTransform("c5", timeline.Transform{Rotation: 270, FlipV: true})
	if err != nil {
		t.Fatal(err)
	}
	data, err := Save(q)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{`"width": 1080`, `"height": 1350`, `"scale": "fill"`, `"rotation": 90`, `"flipH": true`, `"rotation": 270`, `"flipV": true`} {
		if !strings.Contains(s, want) {
			t.Errorf("saved file lacks %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, `"flipH": false`) || strings.Contains(s, `"flipV": false`) || strings.Contains(s, `"scale": "fit"`) {
		t.Errorf("saved file wrote default transform fields:\n%s", s)
	}
	loaded, err := Load(data)
	if err != nil || !reflect.DeepEqual(q, loaded) {
		t.Fatalf("round trip: %v\n%+v\n%+v", err, q, loaded)
	}

	// Explicit default transform written by hand normalizes cleanly and drops on save.
	explicit := strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "transform": {"scale": "fit", "rotation": 0, "flipH": false, "flipV": false},`, 1)
	norm, err := Load([]byte(explicit))
	if err != nil || !reflect.DeepEqual(p, norm) {
		t.Fatalf("explicit default transform: %v", err)
	}
	if again, _ := Save(norm); string(again) != string(plain) {
		t.Fatalf("explicit default did not normalize on save:\n%s", again)
	}

	// Invalid transforms are refused.
	for name, bad := range map[string]string{
		"bad scale":      strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "transform": {"scale": "stretch"},`, 1),
		"bad rotation":   strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "transform": {"rotation": 45},`, 1),
		"rot 360":        strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "transform": {"rotation": 360},`, 1),
		"pip too small":  strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "transform": {"size": 0.05},`, 1),
		"pip too big":    strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "transform": {"size": 1.2},`, 1),
		"pip bad posX":   strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "transform": {"size": 0.3, "posX": 2},`, 1),
		"pip bad posY":   strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "transform": {"size": 0.3, "posY": -1.5},`, 1),
		"audio clip":     strings.Replace(string(plain), `"id": "c6",`, `"id": "c6", "transform": {"flipH": true},`, 1),
		"text clip":      strings.Replace(string(plain), `"id": "t8",`, `"id": "t8", "transform": {"rotation": 90},`, 1),
		"unknown member": strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "transform": {"zoom": 2},`, 1),
	} {
		if bad == string(plain) {
			t.Fatalf("%s: setup did not edit json", name)
		}
		if _, err := Load([]byte(bad)); err == nil {
			t.Errorf("%s: accepted invalid transform", name)
		}
	}
}

func TestColorAndPiPPersistenceAndBackwardsCompatibility(t *testing.T) {
	p := sample(t)
	plain, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), `"brightness"`) || strings.Contains(string(plain), `"saturation"`) || strings.Contains(string(plain), `"posX"`) {
		t.Fatalf("default clips wrote color or PiP:\n%s", plain)
	}
	// Format 1 opens with zero Color and full-frame Transform on every clip.
	v1, err := Load([]byte(formatOne))
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range v1.Tracks {
		for _, cl := range tr.Clips {
			if !cl.Color.IsZero() || cl.Transform.IsPiP() {
				t.Fatalf("v1 clip %s has unexpected color/pip: %+v %+v", cl.ID, cl.Color, cl.Transform)
			}
		}
	}

	// Non-default Color and PiP round-trip cleanly and omit default subfields.
	q, err := p.SetClipColor("c4", timeline.Color{Brightness: 25, Saturation: -100})
	if err != nil {
		t.Fatal(err)
	}
	q, err = q.SetTransform("c5", (timeline.Transform{}).WithPiPPreset(timeline.PiPBR))
	if err != nil {
		t.Fatal(err)
	}
	data, err := Save(q)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{`"brightness": 25`, `"saturation": -100`, `"size": 0.3`, `"posX": 1`, `"posY": 1`} {
		if !strings.Contains(s, want) {
			t.Errorf("saved file lacks %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, `"contrast": 0`) {
		t.Errorf("saved file wrote zero contrast:\n%s", s)
	}
	loaded, err := Load(data)
	if err != nil || !reflect.DeepEqual(q, loaded) {
		t.Fatalf("round trip: %v\n%+v\n%+v", err, q, loaded)
	}

	// Explicit default Color and full-frame PiP normalize cleanly and drop on save.
	explicit := strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "color": {"brightness": 0, "contrast": 0, "saturation": 0}, "transform": {"size": 1, "posX": 0.5, "posY": -0.5},`, 1)
	norm, err := Load([]byte(explicit))
	if err != nil || !reflect.DeepEqual(p, norm) {
		t.Fatalf("explicit default color/pip: %v", err)
	}
	if again, _ := Save(norm); string(again) != string(plain) {
		t.Fatalf("explicit defaults did not normalize on save:\n%s", again)
	}

	// Invalid Color entries are refused strictly.
	for name, bad := range map[string]string{
		"brightness high": strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "color": {"brightness": 101},`, 1),
		"contrast low":    strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "color": {"contrast": -101},`, 1),
		"saturation high": strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "color": {"saturation": 200},`, 1),
		"audio clip":      strings.Replace(string(plain), `"id": "c6",`, `"id": "c6", "color": {"saturation": -100},`, 1),
		"text clip":       strings.Replace(string(plain), `"id": "t8",`, `"id": "t8", "color": {"brightness": 10},`, 1),
		"unknown field":   strings.Replace(string(plain), `"id": "c4",`, `"id": "c4", "color": {"hue": 90},`, 1),
	} {
		if bad == string(plain) {
			t.Fatalf("%s: setup did not edit json", name)
		}
		if _, err := Load([]byte(bad)); err == nil {
			t.Errorf("%s: accepted invalid color", name)
		}
	}
}

// The looks of a text that came with the titles and lower thirds (its
// backdrop kind, alignment, vertical place and style) are written only where
// a text has them: a project of either format that has none opens as it
// always did and saves as it was, and one that has them keeps them.
func TestTextLooksAreOptional(t *testing.T) {
	names := []string{`"plate"`, `"align"`, `"valign"`, `"style"`}
	p1, err := Load([]byte(formatOne))
	if err != nil {
		t.Fatalf("the first format: %v", err)
	}
	for _, tr := range p1.Tracks {
		for _, cl := range tr.Clips {
			if o := cl.Overlay; o != nil && (o.Plate != "" || o.Align != "" || o.VAlign != "" || o.Style != "") {
				t.Fatalf("the first format: a text has a look it never had: %+v", o)
			}
		}
	}
	saved, err := Save(p1)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if strings.Contains(string(saved), n) {
			t.Errorf("the first format saves with %s:\n%s", n, saved)
		}
	}
	plain, err := Save(sample(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if strings.Contains(string(plain), n) {
			t.Errorf("the sample names %s", n)
		}
	}
	// A lower third, and a title with its subtitle, round-trip whole.
	p := sample(t)
	lower := timeline.Overlay{Text: "Jane Doe\nDirector", FadeIn: 300 * timeline.Millisecond, FadeOut: 300 * timeline.Millisecond, Color: "#ffffff"}.WithPreset(timeline.StyleLower, 1080, 1920)
	title := timeline.Overlay{Text: "Catalan col·legi\n日本語 한국어 中文", Color: "#fbbf24"}.WithPreset(timeline.StyleTitle, 1920, 1080)
	title.Color = "#fbbf24"
	p, _, err = p.AddText("text-1", sec, 2*sec, lower)
	if err != nil {
		t.Fatal(err)
	}
	p, id, err := p.AddText("text-1", 2*sec, 2*sec, title)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.SetFrame(1080, 1920)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"plate": "bar"`, `"align": "left"`, `"valign": "bottom"`, `"style": "lower"`, `"style": "title"`, `"backdrop": true`} {
		if strings.Count(string(data), want) != 1 {
			t.Errorf("the file should have %s once:\n%s", want, data)
		}
	}
	// The title is centered in the middle, the defaults, and so writes none of them.
	if _, cl, _ := p.FindClip(id); cl.Overlay.Align != "" || cl.Overlay.VAlign != "" || cl.Overlay.Plate != "" || cl.Overlay.Backdrop {
		t.Fatalf("a title: %+v", cl.Overlay)
	}
	back, err := Load(data)
	if err != nil || !reflect.DeepEqual(p, back) {
		t.Fatalf("round trip: %v\n%+v\n%+v", err, p, back)
	}
	if again, _ := Save(back); !bytes.Equal(again, data) {
		t.Fatal("the file does not save as it was")
	}
	// A look this version does not know is refused, as a member is.
	for name, bad := range map[string]string{
		"align":     strings.Replace(string(data), `"align": "left"`, `"align": "justify"`, 1),
		"valign":    strings.Replace(string(data), `"valign": "bottom"`, `"valign": "baseline"`, 1),
		"plate":     strings.Replace(string(data), `"plate": "bar"`, `"plate": "glass"`, 1),
		"style":     strings.Replace(string(data), `"style": "lower"`, `"style": "banner"`, 1),
		"not text":  strings.Replace(string(data), `"align": "left"`, `"align": 1`, 1),
		"misspelt":  strings.Replace(string(data), `"align": "left"`, `"aligned": "left"`, 1),
		"uppercase": strings.Replace(string(data), `"align": "left"`, `"align": "Left"`, 1),
	} {
		if bad == string(data) {
			t.Fatalf("%s: setup did not edit the file", name)
		}
		if _, err := Load([]byte(bad)); err == nil {
			t.Errorf("a text look %s was accepted", name)
		}
	}
	// A file of the first format with a look is a file of this one: the
	// looks are not what made the second format.
	first := strings.Replace(string(data), `"version": 2`, `"version": 1`, 1)
	if _, err := Load([]byte(first)); err != nil {
		t.Errorf("looks in a file of the first format: %v", err)
	}
}
