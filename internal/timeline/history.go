package timeline

import (
	"encoding/json"
	"fmt"
)

// maxHistory bounds the undo stack.
const maxHistory = 200

// Editor wraps a Project with undo and redo. Because commands are pure,
// history is a stack of project values.
type Editor struct {
	cur  Project
	undo []Project
	redo []Project
}

// NewEditor starts editing p.
func NewEditor(p Project) *Editor { return &Editor{cur: p} }

// Project returns the current project value.
func (e *Editor) Project() Project { return e.cur }

// Apply runs a command; on success it is recorded for undo and redo is cleared.
func (e *Editor) Apply(cmd func(Project) (Project, error)) error {
	next, err := cmd(e.cur)
	if err != nil {
		return err
	}
	e.undo = append(e.undo, e.cur)
	if len(e.undo) > maxHistory {
		e.undo = e.undo[1:]
	}
	e.cur, e.redo = next, nil
	return nil
}

// Tweak runs a command like Apply but does not record it: for continuous
// adjustments such as dragging a volume slider, which would flood history.
func (e *Editor) Tweak(cmd func(Project) (Project, error)) error {
	next, err := cmd(e.cur)
	if err != nil {
		return err
	}
	e.cur = next
	return nil
}

// CanUndo and CanRedo report whether there is history to step through.
func (e *Editor) CanUndo() bool { return len(e.undo) > 0 }

// CanRedo reports whether an undone change can be redone.
func (e *Editor) CanRedo() bool { return len(e.redo) > 0 }

// Undo reverts the last change.
func (e *Editor) Undo() bool {
	if !e.CanUndo() {
		return false
	}
	e.redo = append(e.redo, e.cur)
	e.cur, e.undo = e.undo[len(e.undo)-1], e.undo[:len(e.undo)-1]
	return true
}

// Redo re-applies the last undone change.
func (e *Editor) Redo() bool {
	if !e.CanRedo() {
		return false
	}
	e.undo = append(e.undo, e.cur)
	e.cur, e.redo = e.redo[len(e.redo)-1], e.redo[:len(e.redo)-1]
	return true
}

// Replace swaps in a loaded project and clears history.
func (e *Editor) Replace(p Project) { e.cur, e.undo, e.redo = p, nil, nil }

// Save encodes the project as JSON.
func Save(p Project) ([]byte, error) { return json.MarshalIndent(p, "", "  ") }

// Load decodes and validates a project saved by Save.
func Load(data []byte) (Project, error) {
	var p Project
	if err := json.Unmarshal(data, &p); err != nil {
		return Project{}, fmt.Errorf("timeline: load: %w", err)
	}
	if p.Version != 1 {
		return Project{}, fmt.Errorf("timeline: unsupported project version %d", p.Version)
	}
	for i := range p.Tracks {
		if p.Tracks[i].Clips == nil {
			p.Tracks[i].Clips = []Clip{}
		}
	}
	if p.NextID == 0 { // files from before the counter existed
		p.NextID = 1
	}
	if err := p.Validate(); err != nil {
		return Project{}, err
	}
	return p, nil
}
