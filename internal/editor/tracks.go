package editor

import (
	"fmt"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// TrackLabel is the short name the timeline shows for a track of p. If the
// track has a custom user name (different from the default kind name), that
// name is shown. Otherwise video tracks are numbered bottom-up as V1, V2…,
// multiple text tracks bottom-up as T1, T2… (or localized "Text" when alone),
// audio tracks top-down as A1, A2…, and music and captions tracks by their
// localized names.
func (c *Controller) TrackLabel(p timeline.Project, id string) string {
	tr, ok := p.Track(id)
	if !ok {
		return ""
	}
	if name := strings.TrimSpace(tr.Name); name != "" && name != timeline.DefaultTrackName(tr.Kind) {
		return name
	}
	above, below := 0, 0 // tracks of its kind above and below it
	seen := false
	for _, t := range p.Tracks {
		switch {
		case t.ID == id:
			seen = true
		case t.Kind != tr.Kind:
		case seen:
			below++
		default:
			above++
		}
	}
	switch tr.Kind {
	case timeline.TrackVideo:
		return fmt.Sprintf("V%d", below+1)
	case timeline.TrackAudio:
		return fmt.Sprintf("A%d", above+1)
	case timeline.TrackMusic:
		if above > 0 {
			return fmt.Sprintf("%s %d", c.T("Music"), above+1)
		}
		return c.T("Music")
	case timeline.TrackCaption:
		if above+below > 0 {
			return fmt.Sprintf("%s %d", c.T("Captions"), above+1)
		}
		return c.T("Captions")
	}
	if above+below > 0 {
		return fmt.Sprintf("T%d", below+1)
	}
	return c.T("Text")
}

// AddTrack adds an empty track of a kind to the film: a caption track at the
// top, a video or text track above the others of its kind so its clips draw
// over theirs, and audio/music below those of their kind.
func (c *Controller) AddTrack(kind timeline.TrackKind) {
	defer c.flush()
	if !c.editable() {
		return
	}
	var id string
	if !c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, tid, err := p.AddTrack(kind)
		id = tid
		return q, err
	}) {
		return
	}
	label := c.TrackLabel(c.ed.Project(), id)
	if kind == timeline.TrackVideo || kind == timeline.TrackText {
		c.say("Added track %s. Its clips draw over the tracks below it.", label)
	} else {
		c.say("Added track %s.", label)
	}
}

// RenameTrack sets a custom name for track id (or restores the default label
// when name is blank), as one undoable step.
func (c *Controller) RenameTrack(id, name string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	p := c.ed.Project()
	tr, ok := p.Track(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	trimmed := strings.TrimSpace(name)
	want := trimmed
	if want == "" {
		want = timeline.DefaultTrackName(tr.Kind)
	}
	if tr.Name == want {
		return
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.RenameTrack(id, trimmed) }) {
		return
	}
	label := c.TrackLabel(c.ed.Project(), id)
	if trimmed == "" || trimmed == timeline.DefaultTrackName(tr.Kind) {
		c.say("Track name reset to %s.", label)
	} else {
		c.say("Renamed track to %s.", label)
	}
}

// RemoveTrack takes a track out of the film with the clips on it, as one
// step of history. The last video track and the last text track stay.
func (c *Controller) RemoveTrack(id string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	p := c.ed.Project()
	tr, ok := p.Track(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	label := c.TrackLabel(p, id)
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.RemoveTrack(id) }) {
		return
	}
	c.afterHistory()
	if n := len(tr.Clips); n > 0 {
		c.say("Removed track %s and its %d clip(s). Undo brings them back.", label, n)
	} else {
		c.say("Removed track %s. Undo brings it back.", label)
	}
}

// setMute mutes or unmutes an audio/video/music track, or hides/shows an
// overlay (text/caption) track, and says so.
func (c *Controller) setMute(id string, muted bool) {
	if !c.editable() {
		return
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetMute(id, muted) }) {
		return
	}
	p := c.ed.Project()
	tr, _ := p.Track(id)
	label := c.TrackLabel(p, id)
	if tr.Kind.Overlay() {
		if muted {
			c.say("%s is hidden.", label)
		} else {
			c.say("%s is visible.", label)
		}
		return
	}
	if muted {
		c.say("%s is muted.", label)
	} else {
		c.say("%s sounds again.", label)
	}
}
