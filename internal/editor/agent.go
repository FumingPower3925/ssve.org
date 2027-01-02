package editor

import (
	"github.com/FumingPower3925/ssve.org/internal/agent"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// An AI agent working in the user's browser (WebMCP) reaches the editor
// through AgentCall, and only through it. Each call is a tool of
// internal/agent: it is decoded and checked there, made into a command of
// the timeline, and applied here as one step of the one history the user's
// own changes are in. The agent is refused while it would get in the user's
// way (an export under way, a voice-over being recorded, a clip or the
// playhead being dragged) and when it holds a revision of the project that
// is out of date. It never reaches what would leave the user's hands
// (opening or saving a file, media, the language, the microphone, or an
// export or a model download without a click).

// maxAgentRevs is how many revisions of the agent's are remembered.
const maxAgentRevs = 4096

// agentEnv is the editor as the tools see it.
type agentEnv struct{ c *Controller }

func (e agentEnv) Project() timeline.Project { return e.c.ed.Project() }
func (e agentEnv) Playhead() timeline.Us     { return e.c.playhead }
func (e agentEnv) Selected() string          { return e.c.selected }
func (e agentEnv) Revision() uint64          { return e.c.ed.Revision() }
func (e agentEnv) Status() agent.Status {
	c := e.c
	return agent.Status{Playing: c.playing, Exporting: c.session != nil, Recording: c.recording, Dirty: c.Dirty(), CanUndo: c.ed.CanUndo(), CanRedo: c.ed.CanRedo(), Language: string(c.lang)}
}
func (e agentEnv) Bound(assetID string) bool { return e.c.bound[assetID] }
func (e agentEnv) TrackLabel(id string) string {
	return e.c.TrackLabel(e.c.ed.Project(), id)
}
func (e agentEnv) Captions() []agent.Caption {
	items := e.c.CaptionItems()
	out := make([]agent.Caption, 0, len(items))
	for _, it := range items {
		out = append(out, agent.Caption{ID: it.ID, TrackID: it.TrackID, Start: it.Start, End: it.End, Text: it.Text})
	}
	return out
}
func (e agentEnv) Formats() []agent.Format {
	list := Formats()
	out := make([]agent.Format, len(list))
	for i, f := range list {
		out[i] = agent.Format{Name: f.Name, Width: f.Width, Height: f.Height}
	}
	return out
}
func (e agentEnv) ExportIssue() string { return e.c.exportable() }

// AgentCatalog lists the tools an agent may be offered, as JSON (see
// agent.Catalog).
func AgentCatalog() []byte { return agent.Catalog() }

// AgentCall runs a tool of an agent with its arguments, a JSON object, and
// answers with JSON: {ok: true, revision, canUndo, canRedo, …} or {ok:
// false, error: {code, message}}. It never panics and it never refuses to
// answer; what it may not do it says so.
func (c *Controller) AgentCall(tool string, args []byte) (answer []byte) {
	env := agentEnv{c}
	defer func() {
		if r := recover(); r != nil {
			answer = agent.Failure(env, agent.Errorf(agent.CodeInternal, "internal error in %s: %v", tool, r))
		}
	}()
	t, ok := agent.Lookup(tool)
	if !ok {
		return agent.Failure(env, agent.Errorf(agent.CodeUnknownTool, "no tool %q", tool))
	}
	if t.Page {
		return agent.Failure(env, agent.Errorf(agent.CodeUnavailable, "%s is answered by the page", tool))
	}
	if err := c.agentGuard(t.Kind); err != nil {
		return agent.Failure(env, err)
	}
	plan, err := t.Run(env, args)
	if err != nil {
		return agent.Failure(env, err)
	}
	if plan.IfRevision != nil && *plan.IfRevision != c.ed.Revision() {
		return agent.Failure(env, agent.Errorf(agent.CodeStaleRevision, "the project is at revision %d, not %d: it changed since you read it", c.ed.Revision(), *plan.IfRevision))
	}
	extra := map[string]any{}
	switch plan.Effect {
	case agent.EffectSeek:
		c.seek(plan.At)
		c.reveal()
		c.agentSay(agent.Said{Tool: "seek", At: c.playhead})
	case agent.EffectSelect:
		c.selectClip(plan.Clip)
	case agent.EffectUndo:
		n, err := c.agentUndo(plan.Steps)
		if err != nil {
			return agent.Failure(env, err)
		}
		extra["steps"] = n
		c.agentSay(agent.Said{Tool: "undo", N: n})
	case agent.EffectRedo:
		n, err := c.agentRedo(plan.Steps)
		if err != nil {
			return agent.Failure(env, err)
		}
		extra["steps"] = n
		c.agentSay(agent.Said{Tool: "redo", N: n})
	case agent.EffectExport:
		if why := c.exportRequest(); why != "" {
			c.flush()
			return agent.Failure(env, agent.Errorf(agent.CodeInvalidValue, "%s", why))
		}
		extra["status"] = agent.StatusAwaitingUser
		extra["message"] = "The export dialog is open. The user chooses the kind and quality and starts the export; poll get_task_status."
		c.agentSay(agent.Said{Tool: "request_export"})
	case agent.EffectAutoCaption:
		if why := c.autoCaptionRequest(plan.Language, plan.Language != ""); why != "" {
			c.flush()
			return agent.Failure(env, agent.Errorf(agent.CodeInvalidValue, "%s", why))
		}
		extra["status"] = agent.StatusAwaitingUser
		extra["message"] = "The auto-caption dialog is open. The user downloads the speech model if needed and runs it; poll get_task_status."
		c.agentSay(agent.Said{Tool: "request_auto_caption"})
	}
	if plan.Edit != nil {
		// A run of a slider's changes ends before the agent's step, and the
		// step is a run of its own: it is never merged into the user's.
		c.ed.Seal()
		if err := c.ed.Apply(plan.Edit); err != nil {
			return agent.Failure(env, err)
		}
		c.markAgent(c.ed.Revision())
		c.ed.Seal()
		c.touch(ChangedProject)
		if plan.Touched != nil && !plan.NoSelect {
			if id := plan.Touched(); id != "" {
				c.selectClip(id)
			}
		}
		c.afterAgentEdit()
		c.agentSay(plan.Said)
	}
	var out any
	if plan.Out != nil {
		out = plan.Out()
	}
	answer = agent.Result(env, out, extra)
	if t.Kind != agent.Read {
		c.flush()
	}
	return answer
}

// agentGuard refuses a tool while the user is in the middle of something the
// tool would disturb. It does not call editable: that drops a drag, and an
// agent must never cancel what the user is doing.
func (c *Controller) agentGuard(kind agent.Kind) error {
	if kind == agent.Read {
		return nil
	}
	if kind != agent.Nav {
		if c.session != nil {
			return agent.Errorf(agent.CodeExportRunning, "an export is running: the project cannot change until it ends")
		}
		if c.recording {
			return agent.Errorf(agent.CodeRecording, "a voice-over is being recorded")
		}
	}
	if c.drag != nil || c.scrub {
		return agent.Errorf(agent.CodeUserEditing, "the user is dragging a clip or the playhead: try again in a moment")
	}
	return nil
}

// markAgent notes that the revision is one the agent made, so that the agent
// may take it back; the oldest are forgotten when there are too many, which
// only means that the agent cannot take those back.
func (c *Controller) markAgent(rev uint64) {
	if c.agentRevs == nil {
		c.agentRevs = map[uint64]bool{}
	}
	c.agentRevs[rev] = true
	if len(c.agentRevs) > maxAgentRevs {
		for r := range c.agentRevs {
			if r+maxAgentRevs/2 < rev {
				delete(c.agentRevs, r)
			}
		}
	}
}

// afterAgentEdit puts the selection and the playhead back inside the project
// an edit left.
func (c *Controller) afterAgentEdit() {
	if _, _, ok := c.ed.Project().FindClip(c.selected); !ok {
		c.selectClip("")
	}
	c.seek(c.playhead)
}

// agentUndo takes back up to steps of the changes the agent made, stopping at
// the first that is the user's.
func (c *Controller) agentUndo(steps int) (int, error) {
	if _, ok := c.ed.PeekUndoRevision(); !ok {
		return 0, agent.Errorf(agent.CodeNothingToUndo, "there is nothing to undo")
	}
	c.ed.Seal()
	n := 0
	for range steps {
		if !c.agentRevs[c.ed.Revision()] || !c.ed.Undo() {
			break
		}
		n++
	}
	if n == 0 {
		return 0, agent.Errorf(agent.CodeNotAgentEdit, "the last change was made by the user: only the user can undo it")
	}
	c.afterHistory()
	return n, nil
}

// agentRedo makes again up to steps of the changes the agent took back.
func (c *Controller) agentRedo(steps int) (int, error) {
	if _, ok := c.ed.PeekRedoRevision(); !ok {
		return 0, agent.Errorf(agent.CodeNothingToRedo, "there is nothing to redo")
	}
	c.ed.Seal()
	n := 0
	for range steps {
		rev, ok := c.ed.PeekRedoRevision()
		if !ok || !c.agentRevs[rev] || !c.ed.Redo() {
			break
		}
		n++
	}
	if n == 0 {
		return 0, agent.Errorf(agent.CodeNotAgentEdit, "the change that was taken back was not made by an agent: only the user can redo it")
	}
	c.afterHistory()
	return n, nil
}

// agentSay tells the user in the status line what the agent did, in the
// language of the editor.
func (c *Controller) agentSay(s agent.Said) {
	switch s.Tool {
	case "seek":
		c.say("Agent: moved the playhead to %s.", FormatTime(s.At))
	case "add_clip":
		c.say("Agent: added a clip at %s.", FormatTime(s.At))
	case "split_clip":
		c.say("Agent: split a clip at %s.", FormatTime(s.At))
	case "trim_clip":
		c.say("Agent: trimmed a clip.")
	case "move_clip":
		c.say("Agent: moved a clip to %s.", FormatTime(s.At))
	case "delete_clip":
		c.say("Agent: deleted a clip.")
	case "duplicate_clip":
		c.say("Agent: duplicated a clip.")
	case "detach_audio":
		c.say("Agent: set the sound of a clip apart.")
	case "freeze_frame":
		c.say("Agent: froze a frame at %s.", FormatTime(s.At))
	case "set_clip":
		c.say("Agent: changed a clip.")
	case "add_text":
		c.say("Agent: added a text at %s.", FormatTime(s.At))
	case "set_text":
		c.say("Agent: changed a text.")
	case "add_captions":
		c.say("Agent: added %d caption(s).", s.N)
	case "import_subtitles":
		c.say("Agent: imported %d caption(s).", s.N)
	case "edit_caption":
		c.say("Agent: edited a caption.")
	case "set_format":
		c.say("Agent: set the video size to %d × %d.", s.W, s.H)
	case "set_track":
		c.say("Agent: changed a track.")
	case "add_track":
		c.say("Agent: added a track.")
	case "remove_track":
		c.say("Agent: removed a track. Undo brings it back.")
	case "undo":
		c.say("Agent: took back %d change(s).", s.N)
	case "redo":
		c.say("Agent: made %d change(s) again.", s.N)
	case "request_export":
		c.say("Agent: asked to export the film. Review the dialog, and start it when you are ready.")
	case "request_auto_caption":
		c.say("Agent: asked to caption the speech. Review the dialog, and run it when you are ready.")
	}
}
