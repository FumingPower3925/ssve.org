// Package agent is the tool engine that lets an AI agent, working through
// the browser's WebMCP, edit a project alongside its user. It is pure Go:
// it reads the project through Env, turns each call into a timeline.Command
// (the same pure commands the interface uses) and says what the editor must
// do with it. It imports neither the browser nor the editor, so everything
// here runs under an ordinary test, and the same table could drive a
// program with no window.
//
// The Go side is the one source of truth: Catalog gives every tool, with its
// JSON Schema written from the argument types, and the page registers
// whatever the catalog lists. Nothing that arrives is trusted: the browser
// checks no schema, so every call is decoded strictly (an unknown member is
// refused) and every number and string is held to the range its schema
// states before a command is built.
package agent

import (
	"bytes"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"math"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// MaxArgs is the most bytes of arguments one call may carry.
const MaxArgs = 1 << 20

// The codes of the errors a tool answers with. They are stable: an agent may
// act on them.
const (
	CodeNotFound       = "not_found"       // no such clip, track or asset
	CodeOverlap        = "overlap"         // the clip would overlap another on its track
	CodeOutOfRange     = "out_of_range"    // a time or a length outside what the project allows
	CodeInvalidValue   = "invalid_value"   // an argument that is missing, unknown, or of the wrong kind or range
	CodeExportRunning  = "export_running"  // an export is under way: the project is locked
	CodeRecording      = "recording"       // a voice-over is being recorded
	CodeUserEditing    = "user_is_editing" // the user is dragging a clip or the playhead
	CodeStaleRevision  = "stale_revision"  // ifRevision is not the project's revision any more
	CodeTooMany        = "too_many"        // the project is full
	CodeWrongTrack     = "wrong_track"     // the clip or media does not fit that track or kind
	CodeNotAgentEdit   = "not_agent_edit"  // undo or redo would reach a change the user made
	CodeFramesDisabled = "frames_disabled" // the user has not shared the preview
	CodeAgentDisabled  = "agent_disabled"  // the user has turned agent access off
	CodeUnknownTool    = "unknown_tool"    // no tool of that name
	CodeNothingToUndo  = "nothing_to_undo" // the history has nothing before this
	CodeNothingToRedo  = "nothing_to_redo" // the history has nothing after this
	CodeInternal       = "internal_error"  // a fault, which the editor survived
	CodeUnavailable    = "unavailable"     // the page cannot do that now
)

// StatusAwaitingUser is what request_export and request_auto_caption answer
// when they have opened their dialog: the user must click.
const StatusAwaitingUser = "awaiting_user"

// Limits of what one call may ask.
const (
	maxClipsListed = 500 // clips get_project lists at once
	maxSeconds     = float64(timeline.MaxTime) / 1e6
)

// Codes lists the codes of errors, for tests and for documentation.
func Codes() []string {
	return []string{CodeNotFound, CodeOverlap, CodeOutOfRange, CodeInvalidValue, CodeExportRunning, CodeRecording, CodeUserEditing, CodeStaleRevision,
		CodeTooMany, CodeWrongTrack, CodeNotAgentEdit, CodeFramesDisabled, CodeAgentDisabled, CodeUnknownTool, CodeNothingToUndo, CodeNothingToRedo, CodeInternal, CodeUnavailable}
}

// Error is a refusal, with the code an agent can act on and a sentence that
// says why.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Errorf makes an Error.
func Errorf(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

func invalid(format string, args ...any) *Error { return Errorf(CodeInvalidValue, format, args...) }

// FromError turns any error into an Error: the errors of the timeline by
// what they are, anything else as a fault of the editor.
func FromError(err error) *Error {
	if e, ok := err.(*Error); ok { //nolint:errorlint // one of ours, never wrapped: errors.As would pull in reflection for nothing
		return e
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, timeline.ErrNotFound):
		return Errorf(CodeNotFound, "%s", err)
	case errors.Is(err, timeline.ErrOverlap):
		return Errorf(CodeOverlap, "%s", err)
	case errors.Is(err, timeline.ErrWrongTrack):
		return Errorf(CodeWrongTrack, "%s", err)
	case errors.Is(err, timeline.ErrOutOfRange):
		return Errorf(CodeOutOfRange, "%s", err)
	case errors.Is(err, timeline.ErrTooMany):
		return Errorf(CodeTooMany, "%s", err)
	case errors.Is(err, timeline.ErrInvalidValue), errors.Is(err, timeline.ErrDuplicate), errors.Is(err, timeline.ErrLastTrack):
		return Errorf(CodeInvalidValue, "%s", err)
	}
	return Errorf(CodeInternal, "%s", err)
}

// Kind says what a tool does, which decides what may stop it.
type Kind int

// The kinds of tool.
const (
	Read Kind = iota // reads, and changes nothing
	Nav              // moves the playhead or the selection: no history
	Edit             // one undoable change of the project
	Gate             // asks the user, in a dialog, for something that only a click starts
	Undo             // takes back the agent's own changes, or makes them again
)

// Editing reports whether the tool changes the project or the history, and
// so waits for the user to stop editing and for an export to end.
func (k Kind) Editing() bool { return k == Edit || k == Undo }

// Format is a size of film the editor offers.
type Format struct {
	Name          string
	Width, Height int
}

// Caption is one caption cue of the project.
type Caption struct {
	ID      string
	TrackID string
	Start   timeline.Us
	End     timeline.Us
	Text    string
}

// Status is what the editor is doing, besides what the project holds.
type Status struct {
	Playing   bool
	Exporting bool
	Recording bool
	Dirty     bool
	CanUndo   bool
	CanRedo   bool
	Language  string
}

// Env is the editor as the tools see it. The Controller implements it; the
// tests implement it over a timeline.Editor.
type Env interface {
	// Project is the project as it stands, without a change a user's drag
	// has in hand.
	Project() timeline.Project
	// Playhead is the time the preview shows, and Selected the selected
	// clip's ID, "" for none.
	Playhead() timeline.Us
	Selected() string
	// Revision is the revision of the project: it changes with every
	// change, and comes back with undo and redo.
	Revision() uint64
	Status() Status
	// Bound reports whether the page holds the file of an asset.
	Bound(assetID string) bool
	// TrackLabel is the short name the timeline shows for a track.
	TrackLabel(trackID string) string
	// Captions lists the captions in the order of the film.
	Captions() []Caption
	// Formats lists the sizes of film on offer.
	Formats() []Format
	// ExportIssue says why the film cannot be made now, "" when it can.
	ExportIssue() string
}

// Effect is what the editor does for a tool beyond changing the project.
type Effect int

// The effects.
const (
	EffectNone        Effect = iota
	EffectSeek               // move the playhead to At
	EffectSelect             // select Clip ("" selects none)
	EffectUndo               // take back Steps changes of the agent's
	EffectRedo               // make Steps of them again
	EffectExport             // open the export dialog
	EffectAutoCaption        // open the auto-caption dialog, offering Language
)

// Plan is what a tool makes of a call: a change to apply, or an effect to
// bring about, and what to tell of it. It is built before anything changes;
// Out is read after, so that it can name what the change made.
type Plan struct {
	// Edit, when not nil, is applied as one step of history.
	Edit timeline.Command
	// IfRevision, when not nil, is the revision the project must be at.
	IfRevision *uint64
	Effect     Effect
	At         timeline.Us
	Clip       string
	Steps      int
	Language   string
	// Out answers the members of the result; it is called once, after the
	// edit was made. It may be nil.
	Out func() any
	// Touched is the clip to select after an edit, "" for none.
	Touched func() string
	// NoSelect keeps the selection where it is.
	NoSelect bool
	// Said is what the status line tells of an edit.
	Said Said
}

// Said is what happened, for the editor to say in the language of the user.
type Said struct {
	Tool string
	At   timeline.Us
	N    int
	W, H int
}

// Tool is one thing an agent can do.
type Tool struct {
	Name        string
	Title       string
	Description string
	Kind        Kind
	// Untrusted says that the result holds what the user's project or
	// footage holds (names, texts, captions, pictures), which may try to
	// instruct the agent.
	Untrusted bool
	// Page says that the page answers the call, not Run: the tool needs
	// what only the page has (the preview, the dialogs' state).
	Page bool
	// args is the type of the arguments, of which the schema is made.
	args func() any
	// run decodes the arguments and builds the plan.
	run func(Env, []byte) (Plan, error)
}

// Run decodes the arguments of a call, checks them, and makes a Plan. It
// changes nothing.
func (t *Tool) Run(e Env, args []byte) (Plan, error) {
	if len(args) > MaxArgs {
		return Plan{}, invalid("the arguments are longer than %d bytes", MaxArgs)
	}
	if t.run == nil {
		return Plan{}, Errorf(CodeUnavailable, "%s is answered by the page", t.Name)
	}
	return t.run(e, args)
}

// Lookup finds a tool by name.
func Lookup(name string) (*Tool, bool) {
	for _, t := range tools() {
		if t.Name == name {
			return t, true
		}
	}
	return nil, false
}

// Tools lists every tool in the order the catalog gives them.
func Tools() []*Tool { return tools() }

// tool makes a Tool whose arguments are of type A.
func tool[A any](name, title, desc string, kind Kind, fn func(Env, *A) (Plan, error)) *Tool {
	return &Tool{Name: name, Title: title, Description: desc, Kind: kind, args: func() any { return new(A) },
		run: func(e Env, raw []byte) (Plan, error) {
			a := new(A)
			if err := decode(raw, a); err != nil {
				return Plan{}, err
			}
			return fn(e, a)
		}}
}

// pageTool makes a tool the page answers: it is in the catalog, with its
// schema, but has no handler here.
func pageTool[A any](name, title, desc string, kind Kind, untrusted bool) *Tool {
	return &Tool{Name: name, Title: title, Description: desc, Kind: kind, Page: true, Untrusted: untrusted, args: func() any { return new(A) }}
}

// decode reads the arguments strictly: an object, with no member the tool
// does not have, each within the range its schema states.
func decode(raw []byte, v any) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	if err := json.Unmarshal(raw, v, json.RejectUnknownMembers(true)); err != nil {
		return invalid("arguments: %s", cleanJSONError(err))
	}
	return validate(v)
}

// cleanJSONError trims the noise of the JSON decoder's messages.
func cleanJSONError(err error) string {
	s := err.Error()
	const lead = "json: "
	if len(s) > len(lead) && s[:len(lead)] == lead {
		s = s[len(lead):]
	}
	return s
}

// ---- results ----

// Result is the answer of a tool that worked: the members every answer has,
// and those the tool made, each given as anything that is written as a JSON
// object (nil gives none).
func Result(e Env, parts ...any) []byte {
	s := e.Status()
	b := marshal(struct {
		OK       bool   `json:"ok"`
		Revision uint64 `json:"revision"`
		CanUndo  bool   `json:"canUndo"`
		CanRedo  bool   `json:"canRedo"`
	}{true, e.Revision(), s.CanUndo, s.CanRedo})
	for _, part := range parts {
		if part == nil {
			continue
		}
		p := marshal(part)
		if len(p) < 3 || p[0] != '{' { // nothing to add, or not an object
			continue
		}
		b = append(append(b[:len(b)-1], ','), p[1:]...)
	}
	return b
}

// Failure is the answer of a tool that did not work.
func Failure(e Env, err error) []byte {
	m := map[string]any{"ok": false, "error": FromError(err)}
	if e != nil {
		addState(e, m)
	}
	return marshal(m)
}

func addState(e Env, m map[string]any) {
	s := e.Status()
	m["revision"] = e.Revision()
	m["canUndo"] = s.CanUndo
	m["canRedo"] = s.CanRedo
}

func marshal(v any) []byte {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return []byte(`{"ok":false,"error":{"code":"` + CodeInternal + `","message":"the answer could not be written"}}`)
	}
	return b
}

// ---- numbers ----

// seconds turns seconds of the API into microseconds, refusing what is not a
// time the project can hold.
func seconds(name string, s float64) (timeline.Us, error) {
	if math.IsNaN(s) || math.IsInf(s, 0) || s < 0 || s > maxSeconds {
		return 0, Errorf(CodeOutOfRange, "%s must be from 0 to %g seconds", name, maxSeconds)
	}
	return timeline.Us(math.Round(s * 1e6)), nil
}

// toSeconds turns microseconds into seconds for the API.
func toSeconds(u timeline.Us) float64 { return float64(u) / 1e6 }

// or gives the value a pointer holds, or def when it is nil.
func or[T any](p *T, def T) T {
	if p == nil {
		return def
	}
	return *p
}
