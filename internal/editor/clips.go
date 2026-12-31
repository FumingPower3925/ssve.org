package editor

import (
	"errors"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// SelectedClip is the selected clip and the track it is on. ok is false
// when no clip is selected.
func (c *Controller) SelectedClip() (timeline.Track, timeline.Clip, bool) {
	return c.Project().FindClip(c.selected)
}

// Sounds reports whether a clip has sound of its own to fade, mute and set
// apart: it plays a video or a sound file. A video whose file is known to
// have no sound in it has none either.
func (c *Controller) Sounds(cl timeline.Clip) bool {
	a, ok := c.Project().Asset(cl.AssetID)
	if !ok || cl.Overlay != nil || a.Kind == timeline.AssetImage {
		return false
	}
	x := c.extras[a.ID]
	return x == nil || !x.Silent
}

// SetFades changes how long the selected clip takes to appear and to go,
// fitted into its length: a text or a picture from and to nothing, a sound
// from and to silence. The calls a slider makes while it is dragged are one
// step of history, which EndEdit ends.
func (c *Controller) SetFades(fadeIn, fadeOut timeline.Us) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(c.selected)
	if !ok {
		c.say("Select a clip first.")
		return
	}
	in, out := fades(fadeIn, fadeOut, cl.Duration)
	if was, wasOut := cl.Fades(); in == was && out == wasOut {
		return
	}
	err := c.ed.Coalesce("fade:"+cl.ID, func(p timeline.Project) (timeline.Project, error) { return p.SetFades(cl.ID, in, out) })
	if err != nil {
		c.tell(c.friendly(err))
		return
	}
	c.touch(ChangedProject)
}

// ResetFades takes both fades off a clip.
func (c *Controller) ResetFades(id string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	if c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetFades(id, 0, 0) }) {
		c.say("Fades removed.")
	}
}

// SetClipMute silences the sound of one clip, or lets it be heard again,
// whatever its track plays.
func (c *Controller) SetClipMute(id string, muted bool) {
	defer c.flush()
	if !c.editable() {
		return
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetClipMute(id, muted) }) {
		return
	}
	if muted {
		c.say("The clip is muted.")
	} else {
		c.say("The clip sounds again.")
	}
}

// Duplicate puts a copy of a clip on its track, right after it or, where
// there is no room, at the end of the track, and selects the copy.
func (c *Controller) Duplicate(id string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	var twin string
	if c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, nid, err := p.DuplicateClip(id)
		twin = nid
		return q, err
	}) {
		c.selectClip(twin)
		c.say("Clip duplicated.")
	}
}

// DetachAudio sets the sound of a video clip apart from its picture: the
// sound becomes a clip of its own on an audio track, at the same time, and
// the video clip is muted. Both can then be moved, trimmed and faded apart.
// It is one step of history, and selects the sound.
func (c *Controller) DetachAudio(id string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	if _, cl, ok := c.ed.Project().FindClip(id); ok && !c.Sounds(cl) {
		c.say("This clip has no sound to detach.")
		return
	}
	var sound string
	err := c.ed.Apply(func(p timeline.Project) (timeline.Project, error) {
		q, nid, err := p.DetachAudio(id)
		sound = nid
		return q, err
	})
	switch {
	case errors.Is(err, timeline.ErrWrongTrack), errors.Is(err, timeline.ErrInvalidValue):
		c.say("This clip has no sound to detach.")
	case err != nil:
		c.tell(c.friendly(err))
	default:
		c.touch(ChangedProject)
		c.selectClip(sound)
		tr, _, _ := c.ed.Project().FindClip(sound)
		c.say("Audio detached to %s. The video clip is muted.", c.TrackLabel(c.ed.Project(), tr.ID))
	}
}

// DeleteClip removes a clip.
func (c *Controller) DeleteClip(id string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	if c.apply(func(p timeline.Project) (timeline.Project, error) { return p.DeleteClip(id) }) {
		if c.selected == id {
			c.selectClip("")
		}
		c.seek(c.playhead)
	}
}
