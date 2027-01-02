package editor

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/agent"
	"github.com/FumingPower3925/ssve.org/internal/export"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// ask runs a tool of the agent and decodes what it answered.
func ask(t *testing.T, c *Controller, tool, args string) map[string]any {
	t.Helper()
	if args == "" {
		args = "{}"
	}
	var m map[string]any
	if err := json.Unmarshal(c.AgentCall(tool, []byte(args)), &m); err != nil {
		t.Fatalf("%s: the answer is not JSON: %v", tool, err)
	}
	return m
}

func okay(t *testing.T, c *Controller, tool, args string) map[string]any {
	t.Helper()
	m := ask(t, c, tool, args)
	if m["ok"] != true {
		t.Fatalf("%s %s: %v", tool, args, m)
	}
	return m
}

func codeOf(m map[string]any) string {
	if m["ok"] == true {
		return "ok"
	}
	e, _ := m["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

func saved(t *testing.T, c *Controller) []byte {
	t.Helper()
	b, err := project.Save(c.Project())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAgentEditIsOneUndoStepAndRoundTrips(t *testing.T) {
	c, _, _ := loaded(t)
	before := saved(t, c)
	rev := c.Revision()
	for _, call := range []struct{ tool, args string }{
		{"add_text", `{"text":"Hello","startSeconds":1,"durationSeconds":2}`},
		{"split_clip", `{"clipId":"c2","atSeconds":4}`},
		{"set_clip", `{"clipId":"c2","speed":2,"muted":true}`},
		{"add_track", `{"kind":"video"}`},
	} {
		n := c.ed.Revision()
		m := okay(t, c, call.tool, call.args)
		if c.Revision() != n+1 || m["revision"] != float64(n+1) {
			t.Errorf("%s: the revision went from %d to %d, and the answer says %v", call.tool, n, c.Revision(), m["revision"])
		}
		c.ed.Seal()
		after := saved(t, c)
		c.Undo()
		if c.Revision() != n {
			t.Errorf("%s took more than one step to take back", call.tool)
		}
		c.Redo()
		if !bytes.Equal(saved(t, c), after) {
			t.Errorf("%s: undo and redo do not give the project back", call.tool)
		}
	}
	for range 4 {
		c.Undo()
	}
	if !bytes.Equal(saved(t, c), before) || c.Revision() != rev {
		t.Error("the project is not as it began after taking all of it back")
	}
	if !strings.HasPrefix(c.Status(), "Agent: ") {
		t.Errorf("status %q", c.Status())
	}
}

func TestAgentSelectsWhatItMadeUnlessToldNot(t *testing.T) {
	c, _, _ := loaded(t)
	okay(t, c, "add_text", `{"text":"One"}`)
	if c.Selected() == "" {
		t.Error("the new text is not selected")
	}
	c.selectClip("")
	okay(t, c, "add_text", `{"text":"Two","select":false}`)
	if c.Selected() != "" {
		t.Errorf("selected %q", c.Selected())
	}
}

func TestAgentRefusalsChangeNothing(t *testing.T) {
	cases := map[string]struct {
		set  func(*Controller)
		want string
		tool string
		args string
	}{
		"export":      {func(c *Controller) { c.session = &export.Session{} }, "export_running", "add_text", `{"text":"x"}`},
		"recording":   {func(c *Controller) { c.recording = true }, "recording", "add_text", `{"text":"x"}`},
		"drag":        {func(c *Controller) { c.drag = &drag{clip: "c2", cur: c.ed.Project()} }, "user_is_editing", "delete_clip", `{"clipId":"c2"}`},
		"scrub":       {func(c *Controller) { c.scrub = true }, "user_is_editing", "seek", `{"seconds":1}`},
		"export undo": {func(c *Controller) { c.session = &export.Session{} }, "export_running", "undo", ``},
		"export gate": {func(c *Controller) { c.session = &export.Session{} }, "export_running", "request_export", ``},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c, h, _ := loaded(t)
			okay(t, c, "add_text", `{"text":"seed"}`)
			c.ed.Seal()
			before, rev := saved(t, c), c.Revision()
			tc.set(c)
			m := ask(t, c, tc.tool, tc.args)
			if codeOf(m) != tc.want {
				t.Fatalf("got %v, want %s", m, tc.want)
			}
			if !bytes.Equal(saved(t, c), before) || c.Revision() != rev || h.exports != 0 {
				t.Error("a refused call changed something")
			}
		})
	}
}

func TestAgentRefusedEditDoesNotDropTheDrag(t *testing.T) {
	c, _, _ := loaded(t)
	c.drag = &drag{clip: "c2", cur: c.ed.Project()}
	for _, tool := range []string{"add_text", "delete_clip", "undo", "request_export", "request_auto_caption"} {
		args := `{"text":"x"}`
		if tool == "delete_clip" {
			args = `{"clipId":"c2"}`
		}
		if got := codeOf(ask(t, c, tool, args)); got != "user_is_editing" {
			t.Errorf("%s: %s", tool, got)
		}
		if c.drag == nil {
			t.Fatalf("%s dropped the drag", tool)
		}
	}
	// What only looks is allowed while the user drags.
	if got := codeOf(ask(t, c, "get_project", ``)); got != "ok" {
		t.Errorf("get_project: %s", got)
	}
	if c.drag == nil {
		t.Error("a read dropped the drag")
	}
}

func TestAgentStaleRevision(t *testing.T) {
	c, _, _ := loaded(t)
	rev := c.Revision()
	okay(t, c, "add_text", `{"text":"a"}`)
	before := saved(t, c)
	m := ask(t, c, "add_text", `{"text":"b","ifRevision":`+itoa(rev)+`}`)
	if codeOf(m) != "stale_revision" {
		t.Fatalf("%v", m)
	}
	if !bytes.Equal(saved(t, c), before) {
		t.Error("a stale edit changed the project")
	}
	okay(t, c, "add_text", `{"text":"b","ifRevision":`+itoa(c.Revision())+`}`)
	// The user's own change makes the agent's view out of date too.
	seen := c.Revision()
	c.SplitAt("c2", 3*sec)
	if codeOf(ask(t, c, "add_text", `{"text":"c","ifRevision":`+itoa(seen)+`}`)) != "stale_revision" {
		t.Error("an edit of an old revision was taken after the user's change")
	}
}

func itoa(n uint64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestAgentUndoIsScopedToTheAgent(t *testing.T) {
	c, _, _ := loaded(t)
	if got := codeOf(ask(t, c, "undo", ``)); got != "not_agent_edit" {
		t.Errorf("undo of the user's import: %s", got)
	}
	okay(t, c, "add_text", `{"text":"a"}`)
	okay(t, c, "add_text", `{"text":"b"}`)
	m := okay(t, c, "undo", `{"steps":5}`)
	if m["steps"] != float64(2) {
		t.Errorf("undid %v steps, want 2: the user's step must stay", m["steps"])
	}
	if codeOf(ask(t, c, "undo", ``)) != "not_agent_edit" {
		t.Error("the agent went past its own changes")
	}
	m = okay(t, c, "redo", `{"steps":1}`)
	if m["steps"] != float64(1) {
		t.Errorf("redo %v", m)
	}
	okay(t, c, "redo", ``)
	if got := codeOf(ask(t, c, "redo", ``)); got != "nothing_to_redo" {
		t.Errorf("redo at the end: %s", got)
	}
	// A change of the user's on top of the agent's cannot be taken by it.
	okay(t, c, "add_text", `{"text":"c"}`)
	c.SplitAt("c2", 3*sec)
	n := c.Revision()
	if got := codeOf(ask(t, c, "undo", ``)); got != "not_agent_edit" || c.Revision() != n {
		t.Errorf("undo of the user's split: %s", got)
	}
	// Undone by the user, a change of the agent's cannot be redone by it
	// once the user made another.
	c.Undo()
	c.Undo()
	c.SplitAt("c2", 5*sec)
	if got := codeOf(ask(t, c, "redo", ``)); got != "nothing_to_redo" {
		t.Errorf("redo after a new change: %s", got)
	}
}

func TestAgentUserUndoneRedoIsNotTheAgents(t *testing.T) {
	c, _, _ := loaded(t)
	c.SplitAt("c2", 3*sec)
	c.Undo()
	if got := codeOf(ask(t, c, "redo", ``)); got != "not_agent_edit" {
		t.Errorf("redo of the user's split: %s", got)
	}
}

func TestAgentGatesOpenDialogsAndNothingElse(t *testing.T) {
	c, h, _ := loaded(t)
	before := saved(t, c)
	rev := c.Revision()
	m := okay(t, c, "request_export", ``)
	if m["status"] != "awaiting_user" || h.exports != 1 || c.session != nil {
		t.Errorf("export: %v, %d asks, session %v", m, h.exports, c.session)
	}
	m = okay(t, c, "request_auto_caption", `{"language":"ca"}`)
	if m["status"] != "awaiting_user" || len(h.transcribes) != 1 || h.transcribes[0] != "ca" {
		t.Errorf("caption: %v %v", m, h.transcribes)
	}
	if !bytes.Equal(saved(t, c), before) || c.Revision() != rev {
		t.Error("a request changed the project")
	}
	// An empty film has nothing to export or caption.
	e, eh, _ := fresh(t)
	if got := codeOf(ask(t, e, "request_export", ``)); got != "invalid_value" || eh.exports != 0 {
		t.Errorf("export of nothing: %s, %d", got, eh.exports)
	}
	if got := codeOf(ask(t, e, "request_auto_caption", ``)); got != "invalid_value" || len(eh.transcribes) != 0 {
		t.Errorf("caption of nothing: %s, %v", got, eh.transcribes)
	}
}

func TestAgentReadsDoNotTellTheView(t *testing.T) {
	c, h, _ := loaded(t)
	n, s := h.changed, len(h.statuses)
	for _, tool := range []string{"get_project", "get_captions", "get_export_options"} {
		okay(t, c, tool, ``)
	}
	if h.changed != n || len(h.statuses) != s {
		t.Error("a read told the view something changed")
	}
}

func TestAgentCallNeverPanics(t *testing.T) {
	c, _, _ := loaded(t)
	for _, tc := range []struct{ tool, args, code string }{
		{"nope", `{}`, "unknown_tool"},
		{"get_frame", `{}`, "unavailable"},
		{"add_text", ``, "invalid_value"},
		{"add_text", `null`, "invalid_value"},
		{"add_text", `[1]`, "invalid_value"},
		{"add_text", `{"text":`, "invalid_value"},
		{"add_text", `{"text":"x","bogus":1}`, "invalid_value"},
		{"add_text", `{"text":5}`, "invalid_value"},
		{"delete_clip", `{"clipId":"zz"}`, "not_found"},
		{"seek", `{"seconds":1e999}`, "invalid_value"},
	} {
		if got := codeOf(ask(t, c, tc.tool, tc.args)); got != tc.code {
			t.Errorf("%s %s: %s, want %s", tc.tool, tc.args, got, tc.code)
		}
	}
}

func TestAgentNavigation(t *testing.T) {
	c, _, _ := loaded(t)
	rev := c.Revision()
	okay(t, c, "seek", `{"seconds":2.5}`)
	if c.Playhead() != 2500*timeline.Millisecond {
		t.Errorf("playhead %d", c.Playhead())
	}
	okay(t, c, "select_clip", `{"clipId":"c2"}`)
	if c.Selected() != "c2" {
		t.Errorf("selected %q", c.Selected())
	}
	if c.Revision() != rev || c.ed.CanUndo() && c.ed.Revision() != rev {
		t.Error("navigation made history")
	}
	// Navigation is allowed while an export runs; edits are not.
	c.session = &export.Session{}
	okay(t, c, "seek", `{"seconds":1}`)
	if got := codeOf(ask(t, c, "add_text", `{"text":"x"}`)); got != "export_running" {
		t.Errorf("%s", got)
	}
}

func TestAgentRevisionsAreBounded(t *testing.T) {
	c, _, _ := loaded(t)
	for i := range 3 * maxAgentRevs {
		c.markAgent(uint64(i))
	}
	if len(c.agentRevs) > maxAgentRevs {
		t.Errorf("%d revisions kept", len(c.agentRevs))
	}
	if !c.agentRevs[uint64(3*maxAgentRevs-1)] {
		t.Error("the newest revision was forgotten")
	}
}

func TestAgentCatalogIsTheAgentsOwn(t *testing.T) {
	if !bytes.Equal(AgentCatalog(), agent.Catalog()) {
		t.Error("the catalog differs")
	}
}

func TestAgentSayingsAreLocalized(t *testing.T) {
	c, _, _ := loaded(t)
	c.SetLanguage("es", false)
	okay(t, c, "add_text", `{"text":"hola"}`)
	if !strings.HasPrefix(c.Status(), "Agente: ") {
		t.Errorf("status %q", c.Status())
	}
}

// namingHost is a host that can tell a language an agent named from the one
// the editor speaks.
type namingHost struct {
	*fakeHost
	named []string
}

func (n *namingHost) TranscribeNamed(lang string) error {
	n.named = append(n.named, lang)
	return nil
}

func TestAgentNamesTheLanguageOfTheSpeechToAHostThatCanTellIt(t *testing.T) {
	h := &namingHost{fakeHost: newFake()}
	c := NewController(h, &manual{}, timeline.New("Untitled"))
	t.Cleanup(c.Pause)
	c.ImportAssets([]Media{clipMP4})
	// An agent that asks for the language to be detected names it.
	if m := okay(t, c, "request_auto_caption", `{"language":"auto"}`); m["status"] != "awaiting_user" {
		t.Errorf("caption: %v", m)
	}
	if len(h.named) != 1 || h.named[0] != "auto" || len(h.transcribes) != 0 {
		t.Errorf("named %v, and the editor's own language offered %v", h.named, h.transcribes)
	}
	// One that names none leaves the page to offer what it would, and so does the user.
	okay(t, c, "request_auto_caption", ``)
	c.AutoCaption()
	if len(h.named) != 1 || len(h.transcribes) != 2 {
		t.Errorf("named %v, offered %v", h.named, h.transcribes)
	}
}
