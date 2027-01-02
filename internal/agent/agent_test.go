package agent

import (
	"bytes"
	json "encoding/json/v2"
	"flag"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

var update = flag.Bool("update", false, "write the golden catalog")

// catalogEntry is a tool as the catalog lists it, read back.
type catalogEntry struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations struct {
		ReadOnly  bool `json:"readOnlyHint"`
		Untrusted bool `json:"untrustedContentHint"`
	} `json:"annotations"`
	Page bool `json:"page"`
}

func readCatalog(t testing.TB) []catalogEntry {
	t.Helper()
	var list []catalogEntry
	if err := json.Unmarshal(Catalog(), &list, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	return list
}

func TestCatalogIsTheGoldenOne(t *testing.T) {
	var pretty bytes.Buffer
	var v any
	if err := json.Unmarshal(Catalog(), &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	pretty.Write(b)
	pretty.WriteByte('\n')
	const golden = "testdata/catalog.golden.json"
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, pretty.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (go test ./internal/agent -update writes it)", err)
	}
	if !bytes.Equal(want, pretty.Bytes()) {
		t.Errorf("the catalog is not the golden one: if the change is meant, go test ./internal/agent -update")
	}
}

// walk visits every schema object of a schema.
func walk(t *testing.T, where string, s map[string]any, visit func(where string, s map[string]any)) {
	t.Helper()
	visit(where, s)
	if props, ok := s["properties"].(map[string]any); ok {
		for name, p := range props {
			walk(t, where+"."+name, p.(map[string]any), visit)
		}
	}
	if items, ok := s["items"].(map[string]any); ok {
		walk(t, where+"[]", items, visit)
	}
}

func TestEverySchemaIsStrictAndConcise(t *testing.T) {
	names := map[string]bool{}
	for _, e := range readCatalog(t) {
		if names[e.Name] {
			t.Errorf("%s is listed twice", e.Name)
		}
		names[e.Name] = true
		if strings.ToLower(e.Name) != e.Name || strings.ContainsAny(e.Name, " -") {
			t.Errorf("%q is not a snake_case name", e.Name)
		}
		if e.Title == "" || e.Description == "" || len(e.Description) > 400 {
			t.Errorf("%s: a title and a description of at most 400 bytes are wanted, got %d", e.Name, len(e.Description))
		}
		if e.InputSchema["type"] != "object" {
			t.Errorf("%s: the schema is not an object", e.Name)
		}
		walk(t, e.Name, e.InputSchema, func(where string, s map[string]any) {
			if s["type"] == "object" && s["additionalProperties"] != false {
				t.Errorf("%s accepts members it does not name", where)
			}
			if req, ok := s["required"].([]any); ok {
				props := s["properties"].(map[string]any)
				for _, r := range req {
					if _, ok := props[r.(string)]; !ok {
						t.Errorf("%s requires %v, which it does not have", where, r)
					}
				}
			}
		})
		tool, _ := Lookup(e.Name)
		if e.Annotations.ReadOnly != (tool.Kind == Read) {
			t.Errorf("%s: readOnlyHint is %v", e.Name, e.Annotations.ReadOnly)
		}
		if e.Page != tool.Page {
			t.Errorf("%s: page is %v", e.Name, e.Page)
		}
	}
	for _, want := range []string{"get_project", "get_captions", "get_export_options", "get_frame", "get_task_status", "seek", "select_clip", "add_clip", "split_clip", "trim_clip",
		"move_clip", "delete_clip", "duplicate_clip", "detach_audio", "freeze_frame", "set_clip", "add_text", "set_text", "add_captions", "edit_caption", "import_subtitles",
		"set_format", "set_track", "add_track", "remove_track", "undo", "redo", "request_export", "request_auto_caption"} {
		if !names[want] {
			t.Errorf("the catalog has no %s", want)
		}
	}
	for _, not := range []string{"load_project", "loadProject", "restore_project", "remove_asset", "pick_media", "save", "save_project", "set_language", "record_voice", "command"} {
		if names[not] {
			t.Errorf("the catalog offers %s, which an agent must not have", not)
		}
	}
	if len(names) != 29 {
		t.Errorf("%d tools", len(names))
	}
	// Only the tools that read what the user made or shot say their answers are not to be trusted.
	for _, name := range []string{"get_project", "get_captions", "get_frame"} {
		tool, _ := Lookup(name)
		if !tool.Untrusted {
			t.Errorf("%s does not carry untrustedContentHint", name)
		}
	}
}

// sample makes a value the schema accepts.
func sample(s map[string]any) any {
	typ := s["type"]
	if list, ok := typ.([]any); ok {
		typ = list[0]
	}
	if e, ok := s["enum"].([]any); ok {
		return e[0]
	}
	switch typ {
	case "string":
		n := 1
		if m, ok := s["minLength"].(float64); ok {
			n = max(n, int(m))
		}
		return strings.Repeat("a", n)
	case "boolean":
		return true
	case "integer", "number":
		if m, ok := s["minimum"].(float64); ok {
			return m
		}
		return 1
	case "array":
		return []any{sample(s["items"].(map[string]any))}
	case "object":
		out := map[string]any{}
		for name, p := range s["properties"].(map[string]any) {
			out[name] = sample(p.(map[string]any))
		}
		return out
	}
	panic(fmt.Sprint("no sample for ", typ))
}

// Every property the catalog promises is one the handler reads, and every
// one it does not promise is refused.
func TestEverySchemaPropertyIsDecoded(t *testing.T) {
	for _, e := range readCatalog(t) {
		tool, _ := Lookup(e.Name)
		props := e.InputSchema["properties"].(map[string]any)
		for name, p := range props {
			args := map[string]any{name: sample(p.(map[string]any))}
			required, _ := e.InputSchema["required"].([]any)
			for _, r := range required {
				args[r.(string)] = sample(props[r.(string)].(map[string]any))
			}
			raw, _ := json.Marshal(args)
			if err := decode(raw, tool.args()); err != nil {
				t.Errorf("%s: the property %s is in the schema, and %s is refused: %v", e.Name, name, raw, err)
			}
			args["surprise"] = 1
			raw, _ = json.Marshal(args)
			if err := decode(raw, tool.args()); err == nil {
				t.Errorf("%s: %s was accepted with a member it does not have", e.Name, raw)
			}
		}
		// Nothing but what the schema names is a member of the arguments.
		rt := reflect.TypeOf(tool.args()).Elem()
		if got, _ := properties(rt); len(got) != len(props) {
			t.Errorf("%s: %d members in the arguments, %d in the schema", e.Name, len(got), len(props))
		}
	}
}

// ---- the tools, one by one ----

func TestReadTools(t *testing.T) {
	w := seeded(t)
	m := w.must(t, "get_project", ``)
	if num(m, "width") != 1280 || num(m, "durationSeconds") != 15 || num(m, "totalClips") != 2 || m["truncated"] != false {
		t.Fatalf("get_project: %v", m)
	}
	assets := m["assets"].([]any)
	if len(assets) != 4 || assets[3].(map[string]any)["fileLoaded"] != false || assets[0].(map[string]any)["fileLoaded"] != true {
		t.Errorf("assets: %v", assets)
	}
	if missing := m["missingFiles"].([]any); len(missing) != 0 {
		t.Errorf("a file nobody plays is not missing: %v", missing)
	}
	rev := num(m, "revision")
	// summary is brief, full is complete, and a window or a track narrows the list.
	clips := func(m map[string]any) []any {
		for _, tr := range m["tracks"].([]any) {
			if tr.(map[string]any)["kind"] == "video" {
				return tr.(map[string]any)["clips"].([]any)
			}
		}
		return nil
	}
	if c := clips(m)[0].(map[string]any); c["speed"] != nil || c["startSeconds"] != float64(0) || c["endSeconds"] != float64(10) {
		t.Errorf("a brief clip: %v", c)
	}
	full := w.must(t, "get_project", `{"detail":"full"}`)
	if c := clips(full)[0].(map[string]any); c["speed"] != float64(1) || c["gain"] != float64(1) || c["fadeInSeconds"] != float64(0) {
		t.Errorf("a full clip: %v", c)
	}
	if n := len(clips(w.must(t, "get_project", `{"fromSeconds":10}`))); n != 1 {
		t.Errorf("from 10 s: %d clips", n)
	}
	if n := len(clips(w.must(t, "get_project", `{"toSeconds":10}`))); n != 1 {
		t.Errorf("to 10 s: %d clips", n)
	}
	if n := len(clips(w.must(t, "get_project", `{"trackId":"text-1"}`))); n != 0 {
		t.Errorf("another track: %d clips", n)
	}
	for args, want := range map[string]string{`{"detail":"x"}`: CodeInvalidValue, `{"trackId":"nope"}`: CodeNotFound, `{"fromSeconds":5,"toSeconds":1}`: CodeInvalidValue, `{"fromSeconds":-1}`: CodeOutOfRange,
		`{"extra":1}`: CodeInvalidValue, `[]`: CodeInvalidValue, `{"detail":1}`: CodeInvalidValue, `{"trackId":"` + strings.Repeat("x", 65) + `"}`: CodeInvalidValue} {
		if got := code(w.call("get_project", args)); got != want {
			t.Errorf("get_project %s: %q, want %q", args, got, want)
		}
	}
	if num(w.must(t, "get_project", `{}`), "revision") != rev {
		t.Error("reading changed the revision")
	}
	if w.ed.CanUndo() != true || len(w.agentRevs) != 0 {
		t.Error("reading left a mark")
	}

	// A project of more than 500 clips is listed in part, and says so.
	big := newWorld(t)
	for i := range 520 {
		at := fmt.Sprintf(`{"text":"t%d","startSeconds":%d,"durationSeconds":1}`, i, i)
		big.must(t, "add_text", at)
	}
	m = big.must(t, "get_project", ``)
	n := 0
	for _, tr := range m["tracks"].([]any) {
		n += len(tr.(map[string]any)["clips"].([]any))
	}
	if n != 500 || m["truncated"] != true || num(m, "totalClips") != 520 {
		t.Errorf("a long project: listed %d, truncated %v, of %v", n, m["truncated"], m["totalClips"])
	}
	// Text in a brief clip is cut; in a full one it is whole.
	long := strings.Repeat("é", 200)
	big.must(t, "add_text", `{"text":"`+long+`","startSeconds":600}`)
	for _, tc := range []struct {
		detail string
		short  bool
	}{{"summary", true}, {"full", false}} {
		m = big.must(t, "get_project", `{"detail":"`+tc.detail+`","fromSeconds":600}`)
		for _, tr := range m["tracks"].([]any) {
			for _, c := range tr.(map[string]any)["clips"].([]any) {
				if text := str(c.(map[string]any), "text"); (len(text) < len(long)) != tc.short {
					t.Errorf("%s: text of %d bytes", tc.detail, len(text))
				}
			}
		}
	}

	m = w.must(t, "get_export_options", `{}`)
	if num(m, "width") != 1280 || len(m["formats"].([]any)) != 5 || m["exportable"] != true {
		t.Errorf("get_export_options: %v", m)
	}
	w.export = "Nothing to export yet: add a clip first."
	if m = w.must(t, "get_export_options", ``); m["exportable"] != false || str(m, "issue") == "" {
		t.Errorf("an export that cannot be made: %v", m)
	}
	if code(w.call("get_export_options", `{"x":1}`)) != CodeInvalidValue {
		t.Error("get_export_options took an argument")
	}
}

func TestCaptionsToolsReadAndWrite(t *testing.T) {
	w := seeded(t)
	if m := w.must(t, "get_captions", ``); num(m, "count") != 0 || len(m["cues"].([]any)) != 0 {
		t.Errorf("no captions: %v", m)
	}
	if m := w.must(t, "get_captions", `{"format":"srt"}`); m["text"] != "" || num(m, "count") != 0 {
		t.Errorf("no captions as srt: %v", m)
	}
	m := w.must(t, "add_captions", `{"cues":[{"startSeconds":1,"endSeconds":2.5,"text":"Hello"},{"startSeconds":3,"endSeconds":4,"text":"Second\nline"}]}`)
	ids := m["clipIds"].([]any)
	if num(m, "count") != 2 || len(ids) != 2 || w.selected != ids[0] {
		t.Fatalf("add_captions: %v selected %q", m, w.selected)
	}
	if w.Project().Tracks[0].Kind != timeline.TrackCaption {
		t.Errorf("no Captions track at the top: %v", w.Project().Tracks[0].Kind)
	}
	m = w.must(t, "get_captions", ``)
	if cues := m["cues"].([]any); len(cues) != 2 || cues[0].(map[string]any)["endSeconds"] != 2.5 {
		t.Errorf("get_captions: %v", m)
	}
	srt := str(w.must(t, "get_captions", `{"format":"srt"}`), "text")
	vtt := str(w.must(t, "get_captions", `{"format":"vtt"}`), "text")
	if !strings.Contains(srt, "00:00:01,000 --> 00:00:02,500\nHello") || !strings.HasPrefix(vtt, "WEBVTT") || !strings.Contains(vtt, "00:00:01.000 --> 00:00:02.500") {
		t.Errorf("srt %q vtt %q", srt, vtt)
	}
	// One undo step, and the whole of it goes.
	before := w.ed.CanUndo()
	w.must(t, "undo", ``)
	if len(w.Captions()) != 0 || !before {
		t.Errorf("undo left %d captions", len(w.Captions()))
	}
	w.must(t, "redo", ``)
	first := ids[0].(string)
	w.must(t, "edit_caption", `{"clipId":"`+first+`","text":"Changed","startSeconds":0.5,"endSeconds":2}`)
	if c := w.Captions()[0]; c.Text != "Changed" || c.Start != 500000 || c.End != 2000000 {
		t.Errorf("edit_caption: %+v", c)
	}
	// Moving a caption wholly later or earlier never goes through a time it cannot hold.
	w.must(t, "edit_caption", `{"clipId":"`+first+`","startSeconds":8,"endSeconds":9}`)
	w.must(t, "edit_caption", `{"clipId":"`+first+`","startSeconds":0,"endSeconds":0.2}`)
	for args, want := range map[string]string{
		`{"clipId":"` + first + `"}`:                                    CodeInvalidValue,
		`{"clipId":"` + first + `","text":"  "}`:                        CodeInvalidValue,
		`{"clipId":"` + first + `","startSeconds":5,"endSeconds":5.05}`: CodeOutOfRange,
		`{"clipId":"nope","text":"x"}`:                                  CodeNotFound,
		`{"clipId":"c5","text":"x"}`:                                    CodeWrongTrack,
		`{"clipId":"` + first + `","text":"x","extra":1}`:               CodeInvalidValue,
		`{"text":"x"}`: CodeInvalidValue,
		`{"clipId":"` + first + `","startSeconds":-1}`:                          CodeOutOfRange,
		`{"clipId":"` + first + `","endSeconds":99999999999}`:                   CodeOutOfRange,
		`{"clipId":"` + first + `","text":"` + strings.Repeat("x", 4097) + `"}`: CodeInvalidValue,
	} {
		if got := code(w.call("edit_caption", args)); got != want {
			t.Errorf("edit_caption %s: %q, want %q", args[:min(len(args), 60)], got, want)
		}
	}
	for args, want := range map[string]string{
		`{}`:          CodeInvalidValue,
		`{"cues":[]}`: CodeInvalidValue,
		`{"cues":[{"startSeconds":1,"endSeconds":1.05,"text":"x"}]}`:    CodeOutOfRange,
		`{"cues":[{"startSeconds":1,"endSeconds":2,"text":" "}]}`:       CodeInvalidValue,
		`{"cues":[{"startSeconds":1,"endSeconds":2}]}`:                  CodeInvalidValue,
		`{"cues":[{"startSeconds":1,"endSeconds":2,"text":"x","z":1}]}`: CodeInvalidValue,
		`{"cues":[{"startSeconds":"1","endSeconds":2,"text":"x"}]}`:     CodeInvalidValue,
		`{"cues":"x"}`: CodeInvalidValue,
	} {
		if got := code(w.call("add_captions", args)); got != want {
			t.Errorf("add_captions %s: %q, want %q", args, got, want)
		}
	}
	// 1000 cues are the most of one call.
	var cues []string
	for i := range 1001 {
		cues = append(cues, fmt.Sprintf(`{"startSeconds":%d,"endSeconds":%d.5,"text":"c"}`, i, i))
	}
	if got := code(w.call("add_captions", `{"cues":[`+strings.Join(cues, ",")+`]}`)); got != CodeInvalidValue {
		t.Errorf("1001 cues: %q", got)
	}
	if got := code(w.call("add_captions", `{"cues":[`+strings.Join(cues[:1000], ",")+`]}`)); got != "" {
		t.Errorf("1000 cues: %q", got)
	}
}

func TestImportSubtitlesIsOneStepAndTakesTextNotPaths(t *testing.T) {
	w := seeded(t)
	srt := "1\n00:00:01,000 --> 00:00:02,000\nHello\n\n2\n00:00:03,000 --> 00:00:04,000\nWorld\n"
	raw, _ := json.Marshal(map[string]any{"content": srt, "name": "talk.srt"})
	m := w.must(t, "import_subtitles", string(raw))
	if num(m, "count") != 2 || len(w.Captions()) != 2 {
		t.Fatalf("import_subtitles: %v", m)
	}
	w.must(t, "undo", ``)
	if len(w.Captions()) != 0 {
		t.Error("one undo left captions")
	}
	vtt := "WEBVTT\n\n00:01.000 --> 00:02.000\nA cue\n"
	raw, _ = json.Marshal(map[string]any{"content": vtt})
	if w.must(t, "import_subtitles", string(raw)); len(w.Captions()) != 1 {
		t.Error("a WebVTT text was not read by its header")
	}
	for name, args := range map[string]map[string]any{
		"not subtitles":  {"content": "just some words"},
		"a path":         {"content": "/etc/passwd", "name": "x.srt"},
		"empty":          {"content": ""},
		"unknown member": {"content": srt, "file": "/etc/passwd"},
		"bad times":      {"content": "1\n00:00:05,000 --> 00:00:02,000\nx\n", "name": "a.srt"},
		"no text":        {},
	} {
		raw, _ := json.Marshal(args)
		if got := code(w.call("import_subtitles", string(raw))); got != CodeInvalidValue {
			t.Errorf("%s: %q", name, got)
		}
	}
	if len(w.Captions()) != 1 {
		t.Error("a refused import changed the project")
	}
}

func TestPlayheadAndSelection(t *testing.T) {
	w := seeded(t)
	rev := w.Revision()
	if m := w.must(t, "seek", `{"seconds":4.2}`); num(m, "playheadSeconds") != 4.2 || w.playhead != 4200000 {
		t.Errorf("seek: %v", m)
	}
	if m := w.must(t, "seek", `{"seconds":999}`); num(m, "playheadSeconds") != 15 {
		t.Errorf("seek past the end: %v", m)
	}
	w.must(t, "select_clip", `{"clipId":"c5"}`)
	if w.selected != "c5" {
		t.Error("select_clip did not select")
	}
	w.must(t, "select_clip", `{"clipId":null}`)
	w.must(t, "select_clip", `{"clipId":"c6"}`)
	w.must(t, "select_clip", `{}`)
	if w.selected != "" || w.Revision() != rev || len(w.agentRevs) != 0 {
		t.Errorf("selection or the playhead made a step of history: selected %q", w.selected)
	}
	for tool, args := range map[string]map[string]string{
		"seek":        {`{}`: CodeInvalidValue, `{"seconds":-1}`: CodeOutOfRange, `{"seconds":"1"}`: CodeInvalidValue, `{"seconds":2000000}`: CodeOutOfRange, `{"seconds":1,"x":2}`: CodeInvalidValue, `{"seconds":1e999}`: CodeInvalidValue},
		"select_clip": {`{"clipId":"nope"}`: CodeNotFound, `{"clipId":5}`: CodeInvalidValue, `{"clipId":"a","x":1}`: CodeInvalidValue},
	} {
		for a, want := range args {
			if got := code(w.call(tool, a)); got != want {
				t.Errorf("%s %s: %q, want %q", tool, a, got, want)
			}
		}
	}
}

// Every edit is one step, and one undo brings the project back as it was,
// byte for byte in the project file.
func TestEachEditIsOneUndoStep(t *testing.T) {
	cases := []struct{ tool, args string }{
		{"add_clip", `{"assetId":"a2"}`},
		{"add_clip", `{"assetId":"a3","startSeconds":20}`},
		{"split_clip", `{"clipId":"c5","atSeconds":4}`},
		{"trim_clip", `{"clipId":"c5","edge":"tail","toSeconds":8}`},
		{"trim_clip", `{"clipId":"c5","edge":"head","toSeconds":2}`},
		{"move_clip", `{"clipId":"c6","startSeconds":12}`},
		{"delete_clip", `{"clipId":"c5"}`},
		{"duplicate_clip", `{"clipId":"c6"}`},
		{"detach_audio", `{"clipId":"c5"}`},
		{"freeze_frame", `{"clipId":"c5","atSeconds":3,"durationSeconds":1}`},
		{"set_clip", `{"clipId":"c5","speed":2,"gain":0.5,"muted":true,"fadeInSeconds":1,"fadeOutSeconds":1,"color":{"brightness":10,"saturation":-100},"transform":{"scale":"fill","rotation":90,"flipH":true},"pip":{"preset":"bottom_right","size":0.4}}`},
		{"add_text", `{"text":"Hello","startSeconds":1,"durationSeconds":2,"preset":"lower_third","color":"#ff0000","backdrop":"light"}`},
		{"add_captions", `{"cues":[{"startSeconds":0,"endSeconds":1,"text":"a"},{"startSeconds":1,"endSeconds":2,"text":"b"}]}`},
		{"set_format", `{"preset":"Vertical 9:16"}`},
		{"set_format", `{"width":1080,"height":1080}`},
		{"add_track", `{"kind":"audio"}`},
		{"set_track", `{"trackId":"video-1","name":"Main","volume":0.5,"muted":true}`},
		{"remove_track", `{"trackId":"audio-1"}`},
	}
	for _, tc := range cases {
		w := seeded(t)
		w.must(t, "add_text", `{"text":"Base"}`)
		w.must(t, "add_track", `{"kind":"audio"}`)
		before, _ := project.Save(w.Project())
		undo0, rev0 := w.agentRevsCount(), w.Revision()
		w.must(t, tc.tool, tc.args)
		if w.Revision() == rev0 {
			t.Errorf("%s did not change the project", tc.tool)
		}
		if w.Project().Validate() != nil {
			t.Errorf("%s left an invalid project: %v", tc.tool, w.Project().Validate())
		}
		w.must(t, "undo", ``)
		after, _ := project.Save(w.Project())
		if !bytes.Equal(before, after) {
			t.Errorf("%s %s: one undo did not bring the project back", tc.tool, tc.args)
		}
		if w.Revision() != rev0 || w.agentRevsCount() != undo0+1 {
			t.Errorf("%s: revisions %d -> %d", tc.tool, rev0, w.Revision())
		}
		w.must(t, "redo", ``)
		if w.Revision() == rev0 {
			t.Errorf("%s: redo did not bring the edit back", tc.tool)
		}
	}
}

func (w *world) agentRevsCount() int { return len(w.agentRevs) }

func TestAddClip(t *testing.T) {
	w := seeded(t)
	m := w.must(t, "add_clip", `{"assetId":"a2"}`)
	if tr, _, _ := w.Project().FindClip(str(m, "clipId")); tr.Kind != timeline.TrackAudio || num(m, "startSeconds") != 0 || num(m, "durationSeconds") != 6 {
		t.Errorf("a sound goes to the audio track at the playhead: %v", m)
	}
	if w.selected != str(m, "clipId") {
		t.Error("the new clip is not selected")
	}
	// No room at the playhead: the end of the track, unless a time was asked for.
	w.playhead = 2 * timeline.Second
	m = w.must(t, "add_clip", `{"assetId":"a2"}`)
	if num(m, "startSeconds") != 6 {
		t.Errorf("no room at the playhead: %v", m)
	}
	if got := code(w.call("add_clip", `{"assetId":"a2","startSeconds":2}`)); got != CodeOverlap {
		t.Errorf("an explicit time with no room: %q", got)
	}
	w.must(t, "add_clip", `{"assetId":"a3","trackId":"video-1","startSeconds":30,"select":false}`)
	if w.selected != str(m, "clipId") {
		t.Error("select:false selected a clip")
	}
	for args, want := range map[string]string{
		`{}`: CodeInvalidValue, `{"assetId":"nope"}`: CodeNotFound, `{"assetId":"a4"}`: CodeInvalidValue, `{"assetId":"a1","trackId":"text-1"}`: CodeWrongTrack,
		`{"assetId":"a1","trackId":"nope"}`: CodeNotFound, `{"assetId":"a1","startSeconds":-0.5}`: CodeOutOfRange, `{"assetId":"a1","path":"/etc/passwd"}`: CodeInvalidValue,
		`{"assetId":"a1","startSeconds":"0"}`: CodeInvalidValue, `{"assetId":"a1","startSeconds":1099512}`: CodeOutOfRange, `{"assetId":7}`: CodeInvalidValue,
	} {
		if got := code(w.call("add_clip", args)); got != want {
			t.Errorf("add_clip %s: %q, want %q", args, got, want)
		}
	}
	// A project with no sound track gets one.
	w = seeded(t)
	for _, id := range []string{"audio-1", "music-1"} {
		w.must(t, "remove_track", `{"trackId":"`+id+`"}`)
	}
	m = w.must(t, "add_clip", `{"assetId":"a2"}`)
	if tr, _, _ := w.Project().FindClip(str(m, "clipId")); tr.Kind != timeline.TrackAudio {
		t.Errorf("no audio track was made: %v", tr.Kind)
	}
}

func TestClipEdits(t *testing.T) {
	w := seeded(t)
	m := w.must(t, "split_clip", `{"clipId":"c5","atSeconds":4}`)
	right := str(m, "rightClipId")
	if str(m, "leftClipId") != "c5" || right == "" || w.selected != right {
		t.Fatalf("split_clip: %v selected %q", m, w.selected)
	}
	for args, want := range map[string]string{`{"clipId":"c5","atSeconds":4.05}`: CodeOutOfRange, `{"clipId":"c5","atSeconds":0}`: CodeOutOfRange, `{"clipId":"nope","atSeconds":1}`: CodeNotFound,
		`{"clipId":"c5"}`: CodeInvalidValue, `{"atSeconds":1}`: CodeInvalidValue, `{"clipId":"c5","atSeconds":1,"x":1}`: CodeInvalidValue, `{"clipId":"c5","atSeconds":1e12}`: CodeOutOfRange} {
		if got := code(w.call("split_clip", args)); got != want {
			t.Errorf("split_clip %s: %q, want %q", args, got, want)
		}
	}
	// A boundary: a part of exactly 0.1 s is allowed.
	w.must(t, "split_clip", `{"clipId":"c5","atSeconds":0.1}`)

	w = seeded(t)
	// trim: the tail of a video cannot grow past its media; the answer says how far it can go.
	w.must(t, "trim_clip", `{"clipId":"c5","edge":"tail","toSeconds":5}`)
	m = w.call("trim_clip", `{"clipId":"c5","edge":"tail","toSeconds":11}`)
	if code(m) != CodeOutOfRange || !strings.Contains(m["error"].(map[string]any)["message"].(string), "seconds") {
		t.Errorf("trim past the media: %v", m)
	}
	w.must(t, "trim_clip", `{"clipId":"c5","edge":"tail","toSeconds":10}`)
	w.must(t, "trim_clip", `{"clipId":"c5","edge":"head","toSeconds":0.5}`)
	if _, c, _ := w.Project().FindClip("c5"); c.Start != 500000 || c.In != 500000 {
		t.Errorf("head trim: %+v", c)
	}
	for args, want := range map[string]string{`{"clipId":"c5","edge":"middle","toSeconds":1}`: CodeInvalidValue, `{"clipId":"c5","edge":"head"}`: CodeInvalidValue,
		`{"clipId":"c5","edge":"tail","toSeconds":0.55}`: CodeOutOfRange, `{"clipId":"nope","edge":"tail","toSeconds":1}`: CodeNotFound, `{"clipId":"c5","edge":"tail","toSeconds":1,"x":0}`: CodeInvalidValue} {
		if got := code(w.call("trim_clip", args)); got != want {
			t.Errorf("trim_clip %s: %q, want %q", args, got, want)
		}
	}

	// move: within a track, refused over a neighbour, and between tracks of a kind.
	w = seeded(t)
	if got := code(w.call("move_clip", `{"clipId":"c6","startSeconds":5}`)); got != CodeOverlap {
		t.Errorf("a move onto a neighbour: %q", got)
	}
	w.must(t, "move_clip", `{"clipId":"c6","startSeconds":10.5}`)
	w.must(t, "add_track", `{"kind":"video"}`)
	vt := w.clipTrackOf("c6")
	other := ""
	for _, tr := range w.Project().Tracks {
		if tr.Kind == timeline.TrackVideo && tr.ID != vt {
			other = tr.ID
		}
	}
	w.must(t, "move_clip", `{"clipId":"c6","startSeconds":1,"trackId":"`+other+`"}`)
	if w.clipTrackOf("c6") != other {
		t.Error("the clip did not change track")
	}
	for args, want := range map[string]string{`{"clipId":"c6","startSeconds":1,"trackId":"text-1"}`: CodeWrongTrack, `{"clipId":"c6","startSeconds":1,"trackId":"nope"}`: CodeNotFound,
		`{"clipId":"c6"}`: CodeInvalidValue, `{"clipId":"c6","startSeconds":-1}`: CodeOutOfRange} {
		if got := code(w.call("move_clip", args)); got != want {
			t.Errorf("move_clip %s: %q, want %q", args, got, want)
		}
	}

	// delete clears a selection it takes away; duplicate, detach and freeze.
	w = seeded(t)
	w.must(t, "select_clip", `{"clipId":"c6"}`)
	w.must(t, "delete_clip", `{"clipId":"c6"}`)
	if w.selected != "" || code(w.call("delete_clip", `{"clipId":"c6"}`)) != CodeNotFound {
		t.Error("delete")
	}
	m = w.must(t, "duplicate_clip", `{"clipId":"c5"}`)
	if num(m, "startSeconds") != 10 || w.selected != str(m, "clipId") {
		t.Errorf("duplicate_clip: %v", m)
	}
	m = w.must(t, "detach_audio", `{"clipId":"c5"}`)
	if tr, _, _ := w.Project().FindClip(str(m, "audioClipId")); tr.Kind != timeline.TrackAudio {
		t.Errorf("detach_audio: %v", m)
	}
	if got := code(w.call("detach_audio", `{"clipId":"c5"}`)); got != CodeInvalidValue {
		t.Errorf("detaching twice: %q", got)
	}
	pics := seeded(t)
	if got := code(pics.call("detach_audio", `{"clipId":"c6"}`)); got != CodeWrongTrack {
		t.Errorf("detaching a picture: %q", got)
	}
	if got := code(pics.call("freeze_frame", `{"clipId":"c6","atSeconds":11}`)); got != CodeWrongTrack {
		t.Errorf("freezing a picture: %q", got)
	}
	m = w.must(t, "freeze_frame", `{"clipId":"c5","atSeconds":5}`)
	if _, c, _ := w.Project().FindClip(str(m, "freezeClipId")); !c.Freeze || c.Duration != 2*timeline.Second {
		t.Errorf("freeze_frame: %+v", c)
	}
	for args, want := range map[string]string{`{"clipId":"c5","atSeconds":99}`: CodeOutOfRange, `{"clipId":"c5","atSeconds":1,"durationSeconds":0.01}`: CodeOutOfRange,
		`{"clipId":"c5","atSeconds":1,"durationSeconds":601}`: CodeOutOfRange, `{"clipId":"nope","atSeconds":1}`: CodeNotFound, `{"clipId":"c5"}`: CodeInvalidValue} {
		if got := code(w.call("freeze_frame", args)); got != want {
			t.Errorf("freeze_frame %s: %q, want %q", args, got, want)
		}
	}
}

func (w *world) clipTrackOf(id string) string {
	tr, _, _ := w.Project().FindClip(id)
	return tr.ID
}

func TestSetClipIsOneStepAndPatches(t *testing.T) {
	w := seeded(t)
	w.must(t, "split_clip", `{"clipId":"c5","atSeconds":5}`) // c5, then c7 touching it
	m := w.must(t, "set_clip", `{"clipId":"c7","speed":2,"gain":0.5,"muted":false,"fadeInSeconds":0.5,"transition":{"kind":"dissolve","seconds":1},"color":{"contrast":20},"transform":{"rotation":90},"pip":{"preset":"top_left"}}`)
	_, c, _ := w.Project().FindClip("c7")
	if c.Speed != 2 || c.Gain != 0.5 || c.FadeIn != 500000 || c.Transition.Kind != timeline.TransitionDissolve || c.Transition.Duration != timeline.Second ||
		c.Color.Contrast != 20 || c.Color.Brightness != 0 || c.Transform.Rotation != 90 || c.Transform.PosX != -1 || !c.Transform.IsPiP() {
		t.Errorf("set_clip: %+v (%v)", c, m)
	}
	// A patch keeps what it does not name.
	w.must(t, "set_clip", `{"clipId":"c7","color":{"brightness":-5},"transform":{"flipV":true},"fadeOutSeconds":0.25}`)
	_, c, _ = w.Project().FindClip("c7")
	if c.Color.Contrast != 20 || c.Color.Brightness != -5 || c.Transform.Rotation != 90 || !c.Transform.FlipV || c.FadeIn != 500000 || c.FadeOut != 250000 || c.Speed != 2 {
		t.Errorf("the patch lost something: %+v", c)
	}
	w.must(t, "set_clip", `{"clipId":"c7","transition":{"kind":"none"},"pip":{"preset":"full"},"transform":{"scale":"fit","rotation":0,"flipV":false}}`)
	_, c, _ = w.Project().FindClip("c7")
	if !c.Transition.IsZero() || !c.Transform.IsZero() {
		t.Errorf("reset: %+v", c)
	}
	// A patch that fails in its last part changes nothing of the first.
	rev := w.Revision()
	if got := code(w.call("set_clip", `{"clipId":"c5","speed":3,"transition":{"kind":"dissolve"}}`)); got != CodeInvalidValue || w.Revision() != rev {
		t.Errorf("a patch that half worked: %q", got)
	}
	if _, c, _ = w.Project().FindClip("c5"); c.Speed != 0 {
		t.Error("speed was kept")
	}
	for args, want := range map[string]string{
		`{"clipId":"c5"}`: CodeInvalidValue, `{"clipId":"c5","speed":0.2}`: CodeOutOfRange, `{"clipId":"c5","speed":4.1}`: CodeOutOfRange, `{"clipId":"c5","gain":2.1}`: CodeOutOfRange,
		`{"clipId":"c5","gain":-0.1}`: CodeOutOfRange, `{"clipId":"c5","color":{"brightness":101}}`: CodeOutOfRange, `{"clipId":"c5","color":{"hue":1}}`: CodeInvalidValue,
		`{"clipId":"c5","transform":{"rotation":45}}`: CodeInvalidValue, `{"clipId":"c5","transform":{"scale":"stretch"}}`: CodeInvalidValue,
		`{"clipId":"c5","pip":{"size":0.1}}`: CodeOutOfRange, `{"clipId":"c5","pip":{"preset":"middle"}}`: CodeInvalidValue, `{"clipId":"c5","transition":{"seconds":1}}`: CodeInvalidValue,
		`{"clipId":"c5","transition":{"kind":"wipe"}}`: CodeInvalidValue, `{"clipId":"c5","transition":{"kind":"dip","seconds":3}}`: CodeOutOfRange, `{"clipId":"c5","fadeInSeconds":-1}`: CodeOutOfRange,
		`{"clipId":"c5","fadeInSeconds":11}`: CodeInvalidValue, `{"clipId":"nope","speed":2}`: CodeNotFound, `{"clipId":"c5","muted":"yes"}`: CodeInvalidValue, `{"clipId":"c5","speed":2,"extra":1}`: CodeInvalidValue,
		`{"clipId":"c6","speed":2}`: CodeInvalidValue, `{"clipId":"c6","muted":true}`: CodeInvalidValue,
	} {
		if got := code(w.call("set_clip", args)); got != want {
			t.Errorf("set_clip %s: %q, want %q", args, got, want)
		}
	}
	// Speed 1 and gain 1 are the defaults and stay out of the file.
	w.must(t, "set_clip", `{"clipId":"c5","speed":1,"gain":1}`)
	if _, c, _ = w.Project().FindClip("c5"); c.Speed != 0 || c.Gain != 0 {
		t.Errorf("defaults: %+v", c)
	}
}

func TestTextTools(t *testing.T) {
	w := seeded(t)
	m := w.must(t, "add_text", `{"text":"Title","startSeconds":2,"durationSeconds":4,"preset":"title","size":0.1,"color":"#ff8800","fadeInSeconds":1,"fadeOutSeconds":1}`)
	id := str(m, "clipId")
	_, c, _ := w.Project().FindClip(id)
	o := c.Overlay
	if c.Start != 2000000 || c.Duration != 4000000 || o.Text != "Title" || o.Style != timeline.StyleTitle || o.Size != 0.1 || o.Color != "#ff8800" || o.FadeIn != timeline.Second || w.selected != id {
		t.Errorf("add_text: %+v %+v", c, o)
	}
	w.playhead = 7 * timeline.Second
	m = w.must(t, "add_text", `{"text":"Lower","preset":"lower_third","backdrop":"light"}`)
	_, c, _ = w.Project().FindClip(str(m, "clipId"))
	if c.Start != 7000000 || c.Duration != 3000000 || c.Overlay.Plate != timeline.PlateLight || strings.EqualFold(c.Overlay.Color, "#ffffff") {
		t.Errorf("a light plate wants dark ink: %+v", c.Overlay)
	}
	w.must(t, "set_text", `{"clipId":"`+id+`","text":"New words","backdrop":"dark","align":"left","valign":"top","preset":"caption"}`)
	_, c, _ = w.Project().FindClip(id)
	if c.Overlay.Text != "New words" || !c.Overlay.Backdrop || c.Overlay.Align != timeline.AlignLeft || c.Overlay.VAlign != timeline.VTop {
		t.Errorf("set_text: %+v", c.Overlay)
	}
	// Words only: the look stays.
	w.must(t, "set_text", `{"clipId":"`+id+`","text":"Again"}`)
	if _, c, _ = w.Project().FindClip(id); c.Overlay.Align != timeline.AlignLeft || c.Overlay.Text != "Again" {
		t.Error("the look changed with the words")
	}
	for args, want := range map[string]string{
		`{}`: CodeInvalidValue, `{"text":""}`: CodeInvalidValue, `{"text":"  \n"}`: CodeInvalidValue, `{"text":"x","startSeconds":-1}`: CodeOutOfRange, `{"text":"x","durationSeconds":0.05}`: CodeOutOfRange,
		`{"text":"x","durationSeconds":3601}`: CodeOutOfRange, `{"text":"x","trackId":"video-1"}`: CodeWrongTrack, `{"text":"x","trackId":"nope"}`: CodeNotFound, `{"text":"x","color":"red"}`: CodeInvalidValue,
		`{"text":"x","color":"#12345"}`: CodeInvalidValue, `{"text":"x","size":0.5}`: CodeOutOfRange, `{"text":"x","size":0.01}`: CodeOutOfRange, `{"text":"x","preset":"banner"}`: CodeInvalidValue,
		`{"text":"x","align":"middle"}`: CodeInvalidValue, `{"text":"x","backdrop":"gold"}`: CodeInvalidValue, `{"text":"x","durationSeconds":1,"fadeInSeconds":2}`: CodeInvalidValue,
		`{"text":"` + strings.Repeat("x", 4097) + `"}`: CodeInvalidValue, `{"text":"\ud800"}`: CodeInvalidValue, `{"text":"x","font":"Comic"}`: CodeInvalidValue,
	} {
		if got := code(w.call("add_text", args)); got != want {
			t.Errorf("add_text %s: %q, want %q", args[:min(len(args), 70)], got, want)
		}
	}
	w.must(t, "add_text", `{"text":"`+strings.Repeat("x", 4096)+`"}`)
	for args, want := range map[string]string{
		`{"clipId":"` + id + `"}`: CodeInvalidValue, `{"clipId":"nope","text":"x"}`: CodeNotFound, `{"clipId":"c5","text":"x"}`: CodeWrongTrack, `{"clipId":"` + id + `","text":" "}`: CodeInvalidValue,
		`{"clipId":"` + id + `","color":"#zzz"}`: CodeInvalidValue, `{"text":"x"}`: CodeInvalidValue, `{"clipId":"` + id + `","fadeInSeconds":9,"fadeOutSeconds":9}`: CodeInvalidValue,
	} {
		if got := code(w.call("set_text", args)); got != want {
			t.Errorf("set_text %s: %q, want %q", args, got, want)
		}
	}
}

func TestFormatAndTracks(t *testing.T) {
	w := seeded(t)
	for args, want := range map[string]string{`{}`: CodeInvalidValue, `{"preset":"4K"}`: CodeInvalidValue, `{"width":1920}`: CodeInvalidValue, `{"width":1920,"height":1081}`: CodeInvalidValue,
		`{"preset":"720p 16:9","width":1280,"height":720}`: CodeInvalidValue, `{"width":0,"height":720}`: CodeOutOfRange, `{"width":20000,"height":720}`: CodeOutOfRange} {
		if got := code(w.call("set_format", args)); got != want {
			t.Errorf("set_format %s: %q, want %q", args, got, want)
		}
	}
	w.must(t, "set_format", `{"preset":"Portrait 4:5"}`)
	if p := w.Project(); p.Width != 1080 || p.Height != 1350 {
		t.Errorf("set_format: %dx%d", p.Width, p.Height)
	}
	m := w.must(t, "add_track", `{"kind":"music"}`)
	id := str(m, "trackId")
	if id == "" || str(m, "label") == "" {
		t.Errorf("add_track: %v", m)
	}
	w.must(t, "set_track", `{"trackId":"`+id+`","solo":true,"volume":2,"name":"Score"}`)
	tr, _ := w.Project().Track(id)
	if !tr.Solo || tr.Volume != 2 || tr.Name != "Score" {
		t.Errorf("set_track: %+v", tr)
	}
	for args, want := range map[string]string{`{"trackId":"` + id + `"}`: CodeInvalidValue, `{"trackId":"nope","muted":true}`: CodeNotFound, `{"trackId":"` + id + `","volume":2.1}`: CodeOutOfRange,
		`{"trackId":"text-1","solo":true}`: CodeWrongTrack, `{"trackId":"` + id + `","name":"` + strings.Repeat("n", 1025) + `"}`: CodeInvalidValue, `{"muted":true}`: CodeInvalidValue} {
		if got := code(w.call("set_track", args)); got != want {
			t.Errorf("set_track %s: %q, want %q", args[:min(len(args), 50)], got, want)
		}
	}
	for args, want := range map[string]string{`{}`: CodeInvalidValue, `{"kind":"photo"}`: CodeInvalidValue, `{"kind":7}`: CodeInvalidValue} {
		if got := code(w.call("add_track", args)); got != want {
			t.Errorf("add_track %s: %q, want %q", args, got, want)
		}
	}
	// Eight lanes of a kind are the most.
	for range 7 {
		w.must(t, "add_track", `{"kind":"audio"}`)
	}
	if got := code(w.call("add_track", `{"kind":"audio"}`)); got != CodeTooMany {
		t.Errorf("a ninth audio track: %q", got)
	}
	w.must(t, "add_track", `{"kind":"video"}`)
	m = w.must(t, "remove_track", `{"trackId":"video-1"}`)
	if num(m, "removedClips") != 2 {
		t.Errorf("remove_track: %v", m)
	}
	if got := code(w.call("remove_track", `{"trackId":"text-1"}`)); got != CodeInvalidValue {
		t.Errorf("the last text track: %q", got)
	}
	if got := code(w.call("remove_track", `{"trackId":"video-1"}`)); got != CodeNotFound {
		t.Errorf("a track twice: %q", got)
	}
}

func TestUndoAndRedoAreTheAgentsOwn(t *testing.T) {
	w := seeded(t)
	if got := code(w.call("undo", ``)); got != CodeNotAgentEdit {
		t.Errorf("undoing what the user made: %q", got)
	}
	w.must(t, "add_text", `{"text":"One"}`)
	w.must(t, "add_text", `{"text":"Two","startSeconds":5}`)
	if m := w.must(t, "undo", `{"steps":2}`); num(m, "steps") != 2 {
		t.Errorf("two steps: %v", m)
	}
	if got := code(w.call("undo", ``)); got != CodeNotAgentEdit {
		t.Errorf("undo past the agent's work: %q", got)
	}
	if m := w.must(t, "redo", `{"steps":20}`); num(m, "steps") != 2 {
		t.Errorf("redo: %v", m)
	}
	// The user edits after the agent: the agent may not undo that, nor what is under it.
	userEdit := func() {
		if err := w.ed.Apply(func(p timeline.Project) (timeline.Project, error) { return p.SetVolume("audio-1", 0.5) }); err != nil {
			t.Fatal(err)
		}
	}
	userEdit()
	if got := code(w.call("undo", ``)); got != CodeNotAgentEdit {
		t.Errorf("undoing the user's edit: %q", got)
	}
	// The user undoes their edit themselves; the agent may then take back its own.
	w.ed.Undo()
	w.must(t, "undo", ``)
	for args, want := range map[string]string{`{"steps":0}`: CodeOutOfRange, `{"steps":21}`: CodeOutOfRange, `{"steps":"1"}`: CodeInvalidValue, `{"n":1}`: CodeInvalidValue} {
		if got := code(w.call("undo", args)); got != want {
			t.Errorf("undo %s: %q, want %q", args, got, want)
		}
	}
	// A user edit clears what could be redone, and what is left is the user's.
	w2 := seeded(t)
	w2.must(t, "add_text", `{"text":"x"}`)
	w2.must(t, "undo", ``)
	if err := w2.ed.Apply(func(p timeline.Project) (timeline.Project, error) { return p.SetVolume("audio-1", 0.5) }); err != nil {
		t.Fatal(err)
	}
	if got := code(w2.call("redo", ``)); got != CodeNotAgentEdit {
		t.Errorf("redo after the user edited: %q", got)
	}
}

func TestRevisionsRefuseAStaleEdit(t *testing.T) {
	w := seeded(t)
	m := w.must(t, "get_project", ``)
	rev := uint64(num(m, "revision"))
	w.must(t, "add_text", fmt.Sprintf(`{"text":"a","ifRevision":%d}`, rev))
	if got := code(w.call("add_text", fmt.Sprintf(`{"text":"b","ifRevision":%d}`, rev))); got != CodeStaleRevision {
		t.Errorf("a stale revision: %q", got)
	}
	if n := len(w.clipIDs(timeline.TrackText)); n != 1 {
		t.Errorf("the stale edit changed the project: %d texts", n)
	}
	if got := code(w.call("add_text", `{"text":"b","ifRevision":-1}`)); got != CodeInvalidValue {
		t.Errorf("a negative revision: %q", got)
	}
}

func TestGatedToolsOnlyAsk(t *testing.T) {
	w := seeded(t)
	for tool, args := range map[string]string{"request_export": `{}`, "request_auto_caption": `{"language":"ca"}`} {
		rev := w.Revision()
		m := w.must(t, tool, args)
		if m["status"] != StatusAwaitingUser || w.Revision() != rev {
			t.Errorf("%s: %v", tool, m)
		}
	}
	if len(w.asked) != 2 {
		t.Errorf("asked %v", w.asked)
	}
	p, _ := Lookup("request_auto_caption")
	if plan, err := p.Run(w, []byte(`{"language":"zh-Hans"}`)); err != nil || plan.Language != "zh-Hans" || plan.Effect != EffectAutoCaption {
		t.Errorf("the language of the request: %+v %v", plan, err)
	}
	// "auto" asks for the language to be detected: the dialog offers it as it does a language.
	if plan, err := p.Run(w, []byte(`{"language":"auto"}`)); err != nil || plan.Language != "auto" || plan.Effect != EffectAutoCaption {
		t.Errorf("the request to detect the language: %+v %v", plan, err)
	}
	if m := w.must(t, "request_auto_caption", `{"language":"auto"}`); m["status"] != StatusAwaitingUser {
		t.Errorf("auto: %v", m)
	}
	for tool, args := range map[string]string{"request_export": `{"kind":"mp4"}`, "request_auto_caption": `{"language":"en US"}`} {
		if got := code(w.call(tool, args)); got != CodeInvalidValue {
			t.Errorf("%s %s: %q", tool, args, got)
		}
	}
	if got := code(w.call("request_auto_caption", `{"language":"`+strings.Repeat("e", 17)+`"}`)); got != CodeInvalidValue {
		t.Errorf("a long language: %q", got)
	}
	// The page answers these; Run refuses them.
	for _, name := range []string{"get_frame", "get_task_status"} {
		tool, _ := Lookup(name)
		if !tool.Page {
			t.Errorf("%s is not the page's", name)
		}
		if _, err := tool.Run(w, nil); FromError(err).Code != CodeUnavailable {
			t.Errorf("%s ran here: %v", name, err)
		}
	}
}

func TestMalformedArguments(t *testing.T) {
	w := seeded(t)
	rev := w.Revision()
	for _, tool := range Tools() {
		if tool.Page {
			continue
		}
		for _, args := range []string{`{`, `[]`, `7`, `"x"`, `{"a":}`, "{\"a\":1}{\"b\":2}", `{"clipId":"c5","clipId":"c6"}`, strings.Repeat("{", 100), `{"x":` + strings.Repeat("[", 200) + `}`} {
			if m := w.call(tool.Name, args); m["ok"] == true {
				t.Errorf("%s accepted %q", tool.Name, args)
			}
		}
		// Too much is refused before it is read.
		huge := `{"text":"` + strings.Repeat("x", MaxArgs) + `"}`
		if _, err := tool.Run(w, []byte(huge)); err == nil || FromError(err).Code != CodeInvalidValue {
			t.Errorf("%s read %d bytes", tool.Name, len(huge))
		}
	}
	if w.Revision() != rev {
		t.Error("malformed arguments changed the project")
	}
	if got := code(w.call("no_such_tool", `{}`)); got != CodeUnknownTool {
		t.Errorf("an unknown tool: %q", got)
	}
}

func TestSecondsAreRounded(t *testing.T) {
	for _, tc := range []struct {
		in   float64
		want timeline.Us
	}{{0, 0}, {1, 1000000}, {0.0000004, 0}, {0.0000005, 1}, {4.2, 4200000}, {1099511.627776, timeline.MaxTime}} {
		if got, err := seconds("x", tc.in); err != nil || got != tc.want {
			t.Errorf("seconds(%v) = %v, %v", tc.in, got, err)
		}
	}
	for _, bad := range []float64{-0.0000001, 1099511.627777, math.NaN(), math.Inf(1)} {
		if _, err := seconds("x", bad); err == nil {
			t.Errorf("seconds(%v) was taken", bad)
		}
	}
	if toSeconds(4200000) != 4.2 {
		t.Error("toSeconds")
	}
}

func TestErrorsMapToStableCodes(t *testing.T) {
	for err, want := range map[error]string{
		fmt.Errorf("x: %w", timeline.ErrNotFound): CodeNotFound, timeline.ErrOverlap: CodeOverlap, timeline.ErrWrongTrack: CodeWrongTrack, timeline.ErrOutOfRange: CodeOutOfRange,
		timeline.ErrTooMany: CodeTooMany, timeline.ErrInvalidValue: CodeInvalidValue, timeline.ErrDuplicate: CodeInvalidValue, timeline.ErrLastTrack: CodeInvalidValue,
		fmt.Errorf("a fault"): CodeInternal, Errorf(CodeRecording, "x"): CodeRecording,
	} {
		if got := FromError(err).Code; got != want {
			t.Errorf("%v -> %q, want %q", err, got, want)
		}
	}
	if FromError(nil) != nil {
		t.Error("no error is an error")
	}
	seen := map[string]bool{}
	for _, c := range Codes() {
		if seen[c] || c != strings.ToLower(c) {
			t.Errorf("code %q", c)
		}
		seen[c] = true
	}
	for _, c := range []string{"not_found", "overlap", "out_of_range", "invalid_value", "export_running", "recording", "user_is_editing", "stale_revision", "too_many", "wrong_track", "not_agent_edit", "frames_disabled", "agent_disabled"} {
		if !seen[c] {
			t.Errorf("the code %s is not listed", c)
		}
	}
}

func TestResultsAreDeterministicJSON(t *testing.T) {
	w := seeded(t)
	a, b := Result(w, map[string]any{"z": 1, "a": []int{1}}), Result(w, map[string]any{"a": []int{1}, "z": 1})
	if !bytes.Equal(a, b) || !strings.HasPrefix(string(a), `{"ok":true,"revision":`) || !strings.HasSuffix(string(a), `"a":[1],"z":1}`) {
		t.Errorf("%s / %s", a, b)
	}
	if f := Failure(nil, Errorf(CodeRecording, "a voice-over is being recorded")); string(f) != `{"error":{"code":"recording","message":"a voice-over is being recorded"},"ok":false}` {
		t.Errorf("%s", f)
	}
}

func TestEveryToolKeepsTheOriginalProjectUntouched(t *testing.T) {
	// A command is pure: it must leave the project it was given as it was.
	w := seeded(t)
	w.must(t, "add_text", `{"text":"x"}`)
	for _, tc := range []struct{ tool, args string }{
		{"split_clip", `{"clipId":"c5","atSeconds":4}`}, {"set_clip", `{"clipId":"c5","speed":2}`}, {"set_text", `{"clipId":"t7","text":"y"}`},
		{"delete_clip", `{"clipId":"c5"}`}, {"add_captions", `{"cues":[{"startSeconds":0,"endSeconds":1,"text":"a"}]}`}, {"remove_track", `{"trackId":"audio-1"}`},
	} {
		tool, _ := Lookup(tc.tool)
		plan, err := tool.Run(w, []byte(tc.args))
		if err != nil {
			t.Fatalf("%s: %v", tc.tool, err)
		}
		p := w.Project()
		before, _ := project.Save(p)
		if _, err := plan.Edit(p); err != nil {
			t.Fatalf("%s: %v", tc.tool, err)
		}
		if after, _ := project.Save(p); !bytes.Equal(before, after) {
			t.Errorf("%s changed the project it was given", tc.tool)
		}
	}
}

func TestMain(m *testing.M) {
	flag.Parse()
	os.Exit(m.Run())
}
