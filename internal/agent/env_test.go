package agent

import (
	json "encoding/json/v2"
	"slices"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/subtitles"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// world is an editor with no window, for the tests of the tools: a history
// and a playhead, and what the controller does with a plan, in short.
type world struct {
	ed        *timeline.Editor
	playhead  timeline.Us
	selected  string
	bound     map[string]bool
	agentRevs map[uint64]bool
	export    string // why the film cannot be made, "" when it can
	asked     []string
}

func newWorld(t testing.TB) *world {
	t.Helper()
	w := &world{ed: timeline.NewEditor(timeline.New("Film")), bound: map[string]bool{}, agentRevs: map[uint64]bool{}}
	return w
}

// seeded has a 10 s video, a 6 s sound, a picture and a sound not loaded,
// with the video and the picture placed one after the other.
func seeded(t testing.TB) *world {
	t.Helper()
	w := newWorld(t)
	add := func(a timeline.Asset, bound bool) string {
		var id string
		if err := w.ed.Apply(func(p timeline.Project) (timeline.Project, error) {
			q, i, err := p.AddAsset(a)
			id = i
			return q, err
		}); err != nil {
			t.Fatal(err)
		}
		w.bound[id] = bound
		return id
	}
	v := add(timeline.Asset{Name: "beach.mp4", Kind: timeline.AssetVideo, Duration: 10 * timeline.Second, Width: 1920, Height: 1080}, true)
	add(timeline.Asset{Name: "voice.wav", Kind: timeline.AssetAudio, Duration: 6 * timeline.Second}, true)
	img := add(timeline.Asset{Name: "logo.png", Kind: timeline.AssetImage, Width: 400, Height: 400}, true)
	add(timeline.Asset{Name: "gone.mp4", Kind: timeline.AssetVideo, Duration: 4 * timeline.Second}, false)
	for _, id := range []string{v, img} {
		if err := w.ed.Apply(func(p timeline.Project) (timeline.Project, error) {
			tr, _ := p.TrackByKind(timeline.TrackVideo)
			q, _, err := p.AddClip(tr.ID, id, tr.End())
			return q, err
		}); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

func (w *world) Project() timeline.Project { return w.ed.Project() }
func (w *world) Playhead() timeline.Us     { return w.playhead }
func (w *world) Selected() string          { return w.selected }
func (w *world) Revision() uint64          { return w.ed.Revision() }
func (w *world) Status() Status {
	return Status{CanUndo: w.ed.CanUndo(), CanRedo: w.ed.CanRedo(), Language: "en"}
}
func (w *world) Bound(id string) bool        { return w.bound[id] }
func (w *world) TrackLabel(id string) string { return "label-" + id }
func (w *world) Formats() []Format {
	return []Format{{"1080p 16:9", 1920, 1080}, {"720p 16:9", 1280, 720}, {"Vertical 9:16", 1080, 1920}, {"Square 1:1", 1080, 1080}, {"Portrait 4:5", 1080, 1350}}
}
func (w *world) ExportIssue() string { return w.export }
func (w *world) Captions() []Caption {
	var out []Caption
	for _, tr := range w.Project().Tracks {
		for _, cl := range tr.Clips {
			if isCaption(tr, cl) {
				out = append(out, Caption{ID: cl.ID, TrackID: tr.ID, Start: cl.Start, End: cl.End(), Text: cl.Overlay.Text})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Caption) int { return int(a.Start - b.Start) })
	return out
}

// call does what the controller does with a tool and its arguments: it
// runs the tool, refuses a stale revision, applies the edit as one step and
// answers as the page would read it. Undo and redo are limited to the
// agent's own changes, as they are there.
func (w *world) call(tool, args string) map[string]any {
	t, ok := Lookup(tool)
	if !ok {
		return decodeAnswer(Failure(w, Errorf(CodeUnknownTool, "no tool %q", tool)))
	}
	plan, err := t.Run(w, []byte(args))
	if err != nil {
		return decodeAnswer(Failure(w, err))
	}
	if plan.IfRevision != nil && *plan.IfRevision != w.ed.Revision() {
		return decodeAnswer(Failure(w, Errorf(CodeStaleRevision, "stale")))
	}
	extra := map[string]any{}
	switch plan.Effect {
	case EffectSeek:
		w.playhead = max(0, min(plan.At, w.Project().Duration()))
	case EffectSelect:
		w.selected = plan.Clip
	case EffectUndo, EffectRedo:
		n := 0
		for range plan.Steps {
			if plan.Effect == EffectUndo {
				if !w.agentRevs[w.ed.Revision()] || !w.ed.Undo() {
					break
				}
			} else {
				rev, ok := w.ed.PeekRedoRevision()
				if !ok || !w.agentRevs[rev] || !w.ed.Redo() {
					break
				}
			}
			n++
		}
		if n == 0 {
			return decodeAnswer(Failure(w, Errorf(CodeNotAgentEdit, "not an agent edit")))
		}
		extra["steps"] = n
		if _, _, ok := w.Project().FindClip(w.selected); !ok {
			w.selected = ""
		}
	case EffectExport, EffectAutoCaption:
		w.asked = append(w.asked, t.Name)
		extra["status"] = StatusAwaitingUser
	}
	if plan.Edit != nil {
		w.ed.Seal()
		if err := w.ed.Apply(plan.Edit); err != nil {
			return decodeAnswer(Failure(w, err))
		}
		w.agentRevs[w.ed.Revision()] = true
		w.ed.Seal()
		if plan.Touched != nil && !plan.NoSelect {
			if id := plan.Touched(); id != "" {
				w.selected = id
			}
		}
		if _, _, ok := w.Project().FindClip(w.selected); !ok {
			w.selected = ""
		}
	}
	var out any
	if plan.Out != nil {
		out = plan.Out()
	}
	return decodeAnswer(Result(w, out, extra))
}

func decodeAnswer(b []byte) map[string]any {
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		panic("the answer is not JSON: " + string(b))
	}
	return m
}

// code is the error code of an answer, "" when it worked.
func code(m map[string]any) string {
	if m["ok"] == true {
		return ""
	}
	e, _ := m["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func str(m map[string]any, key string) string { s, _ := m[key].(string); return s }

func num(m map[string]any, key string) float64 { f, _ := m[key].(float64); return f }

// must calls a tool that is to work.
func (w *world) must(t testing.TB, tool, args string) map[string]any {
	t.Helper()
	m := w.call(tool, args)
	if code(m) != "" {
		t.Fatalf("%s %s: %v", tool, args, m["error"])
	}
	return m
}

// clipIDs lists the IDs of the clips of the track of a kind.
func (w *world) clipIDs(kind timeline.TrackKind) []string {
	var ids []string
	for _, tr := range w.Project().Tracks {
		if tr.Kind == kind {
			for _, c := range tr.Clips {
				ids = append(ids, c.ID)
			}
		}
	}
	return ids
}

var _ = subtitles.SRT
