package editor

import (
	"errors"
	"math"
	"strconv"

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
	if cl.Freeze {
		return false
	}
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

// Visual reports whether a clip has a picture to scale, rotate or flip:
// it sits on a video track (a video or an image).
func (c *Controller) Visual(cl timeline.Clip) bool {
	tr, _, ok := c.Project().FindClip(cl.ID)
	return ok && tr.Kind == timeline.TrackVideo
}

// SetClipScale sets whether a video or image clip fits inside the frame
// or fills it by cropping its edges.
func (c *Controller) SetClipScale(id string, mode timeline.ScaleMode) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	tr := cl.Transform
	tr.Scale = mode.Normalize()
	if tr == cl.Transform {
		return
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetTransform(id, tr) }) {
		return
	}
	if tr.Scale == timeline.ScaleFill {
		c.say("Clip set to fill the frame.")
	} else {
		c.say("Clip set to fit the frame.")
	}
}

// RotateClip turns a video or image clip 90 degrees clockwise (or
// counter-clockwise when ccw is true).
func (c *Controller) RotateClip(id string, ccw bool) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	tr := cl.Transform.RotateCW()
	if ccw {
		tr = cl.Transform.RotateCCW()
	}
	if c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetTransform(id, tr) }) {
		c.say("Clip rotated to %d°.", tr.Rotation)
	}
}

// FlipClip mirrors a video or image clip horizontally or vertically.
func (c *Controller) FlipClip(id string, vertical bool) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	tr := cl.Transform
	if vertical {
		tr.FlipV = !tr.FlipV
	} else {
		tr.FlipH = !tr.FlipH
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetTransform(id, tr) }) {
		return
	}
	switch {
	case vertical && tr.FlipV:
		c.say("Clip flipped vertically.")
	case vertical:
		c.say("Vertical flip cleared.")
	case tr.FlipH:
		c.say("Clip flipped horizontally.")
	default:
		c.say("Horizontal flip cleared.")
	}
}

// ResetTransform returns a video or image clip to Fit, 0°, unflipped and
// full frame.
func (c *Controller) ResetTransform(id string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	if cl.Transform.IsZero() {
		return
	}
	if c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetTransform(id, timeline.Transform{}) }) {
		c.say("Transform reset.")
	}
}

// SetClipPiPPreset applies a Picture-in-Picture placement preset (full frame
// or one of the four corners) to a video or image clip.
func (c *Controller) SetClipPiPPreset(id string, preset timeline.PiPPreset) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	tr := cl.Transform.WithPiPPreset(preset)
	if tr == cl.Transform {
		return
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetTransform(id, tr) }) {
		return
	}
	switch preset {
	case timeline.PiPFull:
		c.say("Picture-in-picture reset to full frame.")
	case timeline.PiPTL:
		c.say("Picture-in-picture moved to top-left.")
	case timeline.PiPTR:
		c.say("Picture-in-picture moved to top-right.")
	case timeline.PiPBL:
		c.say("Picture-in-picture moved to bottom-left.")
	case timeline.PiPBR:
		c.say("Picture-in-picture moved to bottom-right.")
	}
}

// SetClipPiPSize changes the Picture-in-Picture scale factor of a video or
// image clip (MinPiPSize..1.0, where 1.0 returns to full frame). Calls from
// a slider drag coalesce into one undo step until EndEdit.
func (c *Controller) SetClipPiPSize(id string, size float64) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	s := math.Round(size*100) / 100
	if s >= timeline.MaxPiPSize {
		s = 0
	} else {
		s = max(timeline.MinPiPSize, s)
	}
	tr := cl.Transform
	tr.Size = s
	tr = tr.Normalized()
	if tr == cl.Transform {
		return
	}
	err := c.ed.Coalesce("pip:"+id, func(p timeline.Project) (timeline.Project, error) { return p.SetTransform(id, tr) })
	if err != nil {
		c.tell(c.friendly(err))
		return
	}
	c.touch(ChangedProject)
}

// SetClipColor adjusts brightness, contrast and saturation on a video or
// image clip. Calls from a slider drag coalesce into one undo step until
// EndEdit.
func (c *Controller) SetClipColor(id string, col timeline.Color) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	col = col.Clamped()
	if col == cl.Color {
		return
	}
	err := c.ed.Coalesce("color:"+id, func(p timeline.Project) (timeline.Project, error) { return p.SetClipColor(id, col) })
	if err != nil {
		c.tell(c.friendly(err))
		return
	}
	c.touch(ChangedProject)
}

// ResetColor resets a video or image clip's brightness, contrast and
// saturation back to neutral.
func (c *Controller) ResetColor(id string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	if cl.Color.IsZero() {
		return
	}
	if c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetClipColor(id, timeline.Color{}) }) {
		c.say("Color reset.")
	}
}

// FormatSpeed formats a playback speed factor as a compact label such as "0.5×" or "2×".
func FormatSpeed(speed float64) string {
	if speed == 0 {
		speed = 1
	}
	return strconv.FormatFloat(speed, 'f', -1, 64) + "×"
}

// Speedable reports whether a clip supports playback rate changes: a non-freeze
// video or audio clip.
func (c *Controller) Speedable(cl timeline.Clip) bool {
	if cl.Overlay != nil || cl.Freeze {
		return false
	}
	a, ok := c.Project().Asset(cl.AssetID)
	return ok && a.Kind != timeline.AssetImage
}

// Freezable reports whether a clip can have a freeze frame inserted: a
// non-freeze video clip on a video track.
func (c *Controller) Freezable(cl timeline.Clip) bool {
	if cl.Overlay != nil || cl.Freeze {
		return false
	}
	tr, _, ok := c.Project().FindClip(cl.ID)
	if !ok || tr.Kind != timeline.TrackVideo {
		return false
	}
	a, ok := c.Project().Asset(cl.AssetID)
	return ok && a.Kind == timeline.AssetVideo
}

// SetClipSpeed changes the playback rate of a video or audio clip.
func (c *Controller) SetClipSpeed(id string, speed float64) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	if timeline.NormalizeSpeed(speed) == cl.Speed {
		return
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetClipSpeed(id, speed) }) {
		return
	}
	c.seek(c.playhead)
	c.say("Clip speed set to %s.", FormatSpeed(speed))
}

// FreezeFrame inserts a freeze frame in clip id at the playhead (when the
// playhead is on the clip) or at the clip's midpoint.
func (c *Controller) FreezeFrame(id string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	at := c.playhead
	if at < cl.Start || at > cl.End() {
		at = cl.Start + cl.Duration/2
	}
	c.freezeFrameAt(id, at)
}

// FreezeFrameAt inserts a freeze frame in clip id at timeline time at.
func (c *Controller) FreezeFrameAt(id string, at timeline.Us) {
	defer c.flush()
	if !c.editable() {
		return
	}
	c.freezeFrameAt(id, at)
}

func (c *Controller) freezeFrameAt(id string, at timeline.Us) {
	var freezeID string
	err := c.ed.Apply(func(p timeline.Project) (timeline.Project, error) {
		q, nid, err := p.FreezeFrameAt(id, at, timeline.DefaultFreezeDuration)
		freezeID = nid
		return q, err
	})
	switch {
	case errors.Is(err, timeline.ErrWrongTrack), errors.Is(err, timeline.ErrInvalidValue):
		c.say("Only a video clip can be frozen.")
	case err != nil:
		c.tell(c.friendly(err))
	default:
		c.touch(ChangedProject)
		c.selectClip(freezeID)
		if _, cl, ok := c.ed.Project().FindClip(freezeID); ok {
			c.seek(cl.Start)
		}
		c.say("Freeze frame inserted (%s).", c.Length(timeline.DefaultFreezeDuration))
	}
}

// CanTransition reports whether a clip can have a transition: it is on a
// video track and touches the clip before it.
func (c *Controller) CanTransition(cl timeline.Clip) bool {
	return c.Project().CanTransition(cl.ID)
}

// SetTransition gives the clip the transition tr from the clip before it:
// a cross-dissolve or a dip to black, or a hard cut for the zero value. A
// transition without a length has the default one.
func (c *Controller) SetTransition(id string, tr timeline.Transition) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	if !c.ed.Project().CanTransition(id) {
		c.say("A transition needs a clip right before this one.")
		return
	}
	tr = tr.Normalized()
	if tr == cl.Transition {
		return
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetClipTransition(id, tr) }) {
		return
	}
	c.seek(c.playhead)
	switch tr.Kind {
	case timeline.TransitionDissolve:
		c.say("Cross-dissolve added (%s).", c.Length(tr.Duration))
	case timeline.TransitionDip:
		c.say("Dip to black added (%s).", c.Length(tr.Duration))
	default:
		c.say("Transition removed.")
	}
}
