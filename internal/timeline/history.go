package timeline

import "slices"

// maxHistory bounds the undo stack.
const maxHistory = 200

// Command is a pure change to a project, as the methods of Project are.
type Command func(Project) (Project, error)

// state is a project value in the history, with the revision it was given
// when it was made.
type state struct {
	p   Project
	rev uint64
}

// Editor wraps a Project with undo and redo. Because commands are pure,
// history is a stack of project values.
type Editor struct {
	cur  state
	undo []state
	redo []state
	// run is the key of the coalescing run the last change belongs to, ""
	// when there is none.
	run string
	// revs counts the states made, to number the next one.
	revs uint64
}

// NewEditor starts editing p.
func NewEditor(p Project) *Editor { return &Editor{cur: state{p: p}} }

// Project returns the current project value.
func (e *Editor) Project() Project { return e.cur.p }

// Revision identifies the current project value among all this editor has
// held: every change makes a new one, and undo and redo bring back the
// revision along with the project. Comparing it with the revision that was
// last saved tells whether there are unsaved changes.
func (e *Editor) Revision() uint64 { return e.cur.rev }

func (e *Editor) next(p Project) state {
	e.revs++
	return state{p: p, rev: e.revs}
}

// Apply runs a command; on success it is recorded for undo and redo is cleared.
func (e *Editor) Apply(cmd Command) error {
	next, err := cmd(e.cur.p)
	if err != nil {
		return err
	}
	e.push()
	e.cur, e.run = e.next(next), ""
	return nil
}

// Coalesce runs a command like Apply, but consecutive calls with the same
// key share one undo step: a slider dragged through fifty values undoes in
// one. The run ends with Seal, or with any other change to the history.
func (e *Editor) Coalesce(key string, cmd Command) error {
	next, err := cmd(e.cur.p)
	if err != nil {
		return err
	}
	if key == "" || e.run != key {
		e.push()
	}
	e.cur, e.run = e.next(next), key
	e.dropRedo()
	return nil
}

// Seal ends the coalescing run, so that the next Coalesce with the same key
// starts a new undo step: call it when the gesture ends.
func (e *Editor) Seal() { e.run = "" }

// push records the current project for undo, forgetting the oldest step
// beyond maxHistory, and clears redo.
func (e *Editor) push() {
	e.undo = append(e.undo, e.cur)
	if len(e.undo) > maxHistory {
		e.undo = slices.Delete(e.undo, 0, 1) // zeroes the slot it frees
	}
	e.dropRedo()
}

func (e *Editor) dropRedo() {
	clear(e.redo) // release the projects before the slice
	e.redo = e.redo[:0]
}

// pop removes and returns the last state of a stack, zeroing its slot so
// that the stack's array does not keep the project alive.
func pop(s *[]state) state {
	n := len(*s) - 1
	p := (*s)[n]
	(*s)[n] = state{}
	*s = (*s)[:n]
	return p
}

// PeekUndoRevision is the revision that Undo would bring back, without
// undoing anything; ok is false when there is nothing to undo.
func (e *Editor) PeekUndoRevision() (rev uint64, ok bool) {
	if len(e.undo) == 0 {
		return 0, false
	}
	return e.undo[len(e.undo)-1].rev, true
}

// PeekRedoRevision is the revision that Redo would bring back, without
// redoing anything; ok is false when there is nothing to redo.
func (e *Editor) PeekRedoRevision() (rev uint64, ok bool) {
	if len(e.redo) == 0 {
		return 0, false
	}
	return e.redo[len(e.redo)-1].rev, true
}

// CanUndo reports whether there is a change to undo.
func (e *Editor) CanUndo() bool { return len(e.undo) > 0 }

// CanRedo reports whether an undone change can be redone.
func (e *Editor) CanRedo() bool { return len(e.redo) > 0 }

// Undo reverts the last change.
func (e *Editor) Undo() bool {
	if !e.CanUndo() {
		return false
	}
	e.redo = append(e.redo, e.cur)
	e.cur, e.run = pop(&e.undo), ""
	return true
}

// Redo re-applies the last undone change.
func (e *Editor) Redo() bool {
	if !e.CanRedo() {
		return false
	}
	e.undo = append(e.undo, e.cur)
	e.cur, e.run = pop(&e.redo), ""
	return true
}

// Replace swaps in another project, as a loaded one, and clears history.
func (e *Editor) Replace(p Project) {
	e.cur, e.undo, e.redo, e.run = e.next(p), nil, nil, ""
}
