package editor

import (
	"fmt"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// TrackLabel is the short name the timeline shows for a track of p. Video
// tracks are numbered from the lowest, V1, which everything above draws
// over; audio tracks from the top, A1. A music track and a text track are
// called what they are, in the editor's language, and numbered from the
// second on. The name a project file gives a track is kept in the file and
// not shown: a label says where the track is, which the name cannot.
func (c *Controller) TrackLabel(p timeline.Project, id string) string {
	tr, ok := p.Track(id)
	if !ok {
		return ""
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
	}
	if above > 0 {
		return fmt.Sprintf("%s %d", c.T("Text"), above+1)
	}
	return c.T("Text")
}

// AddTrack adds an empty track of a kind to the film: a video track above
// the others, whose clips draw over theirs, any other below those of its
// kind.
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
	if kind == timeline.TrackVideo {
		c.say("Added track %s. Its clips draw over the tracks below it.", label)
	} else {
		c.say("Added track %s.", label)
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

// setMute mutes or unmutes a track, and says so.
func (c *Controller) setMute(id string, muted bool) {
	if !c.editable() {
		return
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetMute(id, muted) }) {
		return
	}
	if label := c.TrackLabel(c.ed.Project(), id); muted {
		c.say("%s is muted.", label)
	} else {
		c.say("%s sounds again.", label)
	}
}
