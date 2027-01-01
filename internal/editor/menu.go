package editor

import (
	"github.com/FumingPower3925/ssve.org/internal/subtitles"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// MenuItem is a line of the menu that a right click on the timeline opens.
type MenuItem struct {
	// ID names what the line does, whatever the language: "split-here".
	// A separator has none.
	ID string
	// Label is the line as it reads, in the editor's language.
	Label string
	// Key is the key that does the same, as a keyboard has it written.
	Key string
	// Disabled says that the line is shown and cannot be chosen now.
	Disabled bool
	// Danger marks a line that removes something.
	Danger bool
	// TrackID names the track a track-level UI action (such as RenameTrack) acts on.
	TrackID string
	run     func()
}

// Separator reports whether the item is a line between groups of items.
func (m MenuItem) Separator() bool { return m.ID == "" }

// Run does what the item says, unless it is disabled.
func (m MenuItem) Run() {
	if m.run != nil && !m.Disabled {
		m.run()
	}
}

// The IDs of the menu's lines.
const (
	MenuSplitHere      = "split-here"
	MenuSplitPlayhead  = "split-playhead"
	MenuDetach         = "detach-audio"
	MenuMuteClip       = "mute-clip"
	MenuDuplicate      = "duplicate"
	MenuFreezeFrame    = "freeze-frame"
	MenuTransition     = "transition"
	MenuResetFades     = "reset-fades"
	MenuDelete         = "delete"
	MenuAddText        = "add-text"
	MenuAddTextTrack   = "add-text-track"
	MenuAddCaption     = "add-caption"
	MenuImportCaptions = "import-captions"
	MenuExportSRT      = "export-srt"
	MenuExportVTT      = "export-vtt"
	MenuAddVideo       = "add-video-track"
	MenuAddAudio       = "add-audio-track"
	MenuAddMusic       = "add-music-track"
	MenuMuteTrack      = "mute-track"
	MenuSoloTrack      = "solo-track"
	MenuRenameTrack    = "rename-track"
	MenuDeleteTrack    = "delete-track"
)

// Menu is what a right click at (x, y) of the timeline offers. On a clip,
// which it selects: to cut it there or at the playhead, to set its sound
// apart, mute it, copy it, take its fades off, delete it. On the header of
// a track, or beside its clips: to add a track, and to mute or delete that
// one; on a text track, also to add a text there. It offers nothing on the ruler, nor while a film is exported.
func (c *Controller) Menu(x, y float32) []MenuItem {
	defer c.flush()
	if c.session != nil || x < 0 || y < RulerH {
		return nil
	}
	c.endScrub()
	c.dropDrag()
	p := c.ed.Project()
	h := c.geo.Hit(p, x, y)
	if h.Clip != "" {
		c.selectClip(h.Clip)
		return c.clipMenu(p, h.Clip, c.geo.T(x))
	}
	at := c.geo.T(x)
	if x < HeaderW { // on the header of the track, which has no time: the playhead's
		at = c.playhead
	}
	return c.trackMenu(p, h.Track, at)
}

// MenuOf is the menu of a clip when there is no click to say where on it:
// it was asked for from the keyboard. What it offers to cut, it cuts at
// the playhead. It is nil for no clip, and while a film is exported.
func (c *Controller) MenuOf(id string) []MenuItem {
	p := c.ed.Project()
	if _, _, ok := p.FindClip(id); !ok || c.session != nil {
		return nil
	}
	return c.clipMenu(p, id, c.playhead)
}

// Choose runs the item of a menu that has an ID, and reports whether there
// was one to run.
func Choose(items []MenuItem, id string) bool {
	for _, it := range items {
		if it.ID == id && !it.Disabled && it.run != nil {
			it.run()
			return true
		}
	}
	return false
}

// cuttable reports whether a cut at a time leaves two parts long enough.
func cuttable(cl timeline.Clip, at timeline.Us) bool {
	return at-cl.Start >= timeline.MinClip && cl.End()-at >= timeline.MinClip
}

func (c *Controller) clipMenu(p timeline.Project, id string, at timeline.Us) []MenuItem {
	tr, cl, _ := p.FindClip(id)
	a, _ := p.Asset(cl.AssetID)
	items := []MenuItem{{ID: MenuSplitHere, Label: c.T("Split here"), Disabled: !cuttable(cl, at),
		run: func() { c.SplitAt(id, at) }}}
	if head := c.playhead; head != at && head > cl.Start && head < cl.End() {
		items = append(items, MenuItem{ID: MenuSplitPlayhead, Label: c.T("Split at playhead"), Key: "S",
			Disabled: !cuttable(cl, head), run: func() { c.SplitAt(id, head) }})
	}
	items = append(items, MenuItem{})
	if c.Sounds(cl) {
		if tr.Kind == timeline.TrackVideo && a.Kind == timeline.AssetVideo {
			items = append(items, MenuItem{ID: MenuDetach, Label: c.T("Detach audio"), Disabled: cl.Muted,
				run: func() { c.DetachAudio(id) }})
		}
		label := c.T("Mute clip")
		if cl.Muted {
			label = c.T("Unmute clip")
		}
		items = append(items, MenuItem{ID: MenuMuteClip, Label: label, run: func() { c.SetClipMute(id, !cl.Muted) }})
	}
	items = append(items, MenuItem{ID: MenuDuplicate, Label: c.T("Duplicate clip"), run: func() { c.Duplicate(id) }})
	if c.Freezable(cl) {
		freezeAt := at
		if head := c.playhead; head >= cl.Start && head <= cl.End() {
			freezeAt = head
		} else if freezeAt < cl.Start || freezeAt > cl.End() {
			freezeAt = cl.Start + cl.Duration/2
		}
		items = append(items, MenuItem{ID: MenuFreezeFrame, Label: c.T("Freeze frame"), run: func() { c.FreezeFrameAt(id, freezeAt) }})
	}
	if c.CanTransition(cl) {
		if cl.Transition.IsZero() {
			items = append(items, MenuItem{ID: MenuTransition, Label: c.T("Add cross-dissolve"),
				run: func() { c.SetTransition(id, timeline.Transition{Kind: timeline.TransitionDissolve}) }})
		} else {
			items = append(items, MenuItem{ID: MenuTransition, Label: c.T("Remove transition"),
				run: func() { c.SetTransition(id, timeline.Transition{}) }})
		}
	}
	if in, out := cl.Fades(); in > 0 || out > 0 {
		items = append(items, MenuItem{ID: MenuResetFades, Label: c.T("Reset fades"), run: func() { c.ResetFades(id) }})
	}
	return append(items, MenuItem{},
		MenuItem{ID: MenuDelete, Label: c.T("Delete"), Key: "Del", Danger: true, run: func() { c.DeleteClip(id) }})
}

// MenuItem includes TargetTrack when a track-level menu item acts on a
// specific track (such as RenameTrack, which the view opens inline).
func (c *Controller) trackMenu(p timeline.Project, id string, at timeline.Us) []MenuItem {
	full := func(k timeline.TrackKind) bool {
		n := 0
		for _, t := range p.Tracks {
			if t.Kind == k {
				n++
			}
		}
		return n >= timeline.MaxLanes || len(p.Tracks) >= timeline.MaxTracks
	}
	tr, ok := p.Track(id)
	var items []MenuItem
	if ok && tr.Kind == timeline.TrackText {
		items = append(items,
			MenuItem{ID: MenuAddText, Label: c.T("Add text here"), run: func() { c.AddTextOn(id, at) }},
			MenuItem{ID: MenuAddTextTrack, Label: c.T("Add text track"), Disabled: full(timeline.TrackText), run: func() { c.AddTrack(timeline.TrackText) }},
			MenuItem{},
		)
	} else if ok && tr.Kind == timeline.TrackCaption {
		items = append(items,
			MenuItem{ID: MenuAddCaption, Label: c.T("Add caption here"), run: func() { c.AddCaptionAt(at) }},
			MenuItem{},
			MenuItem{ID: MenuImportCaptions, Label: c.T("Import captions…"), run: func() { c.OpenSubtitles() }},
			MenuItem{ID: MenuExportSRT, Label: c.T("Export .srt"), Disabled: !c.HasCaptions(), run: func() { c.ExportSubtitles(subtitles.SRT) }},
			MenuItem{ID: MenuExportVTT, Label: c.T("Export .vtt"), Disabled: !c.HasCaptions(), run: func() { c.ExportSubtitles(subtitles.VTT) }},
			MenuItem{},
		)
	}
	items = append(items, []MenuItem{
		{ID: MenuAddVideo, Label: c.T("Add video track"), Disabled: full(timeline.TrackVideo), run: func() { c.AddTrack(timeline.TrackVideo) }},
		{ID: MenuAddAudio, Label: c.T("Add audio track"), Disabled: full(timeline.TrackAudio), run: func() { c.AddTrack(timeline.TrackAudio) }},
		{ID: MenuAddMusic, Label: c.T("Add music track"), Disabled: full(timeline.TrackMusic), run: func() { c.AddTrack(timeline.TrackMusic) }},
	}...)
	if !ok {
		return items
	}
	items = append(items, MenuItem{})
	if tr.Kind.Overlay() {
		vis := c.T("Hide track")
		if tr.Muted {
			vis = c.T("Show track")
		}
		items = append(items,
			MenuItem{ID: MenuMuteTrack, Label: vis, run: func() { c.SetMute(id, !tr.Muted) }},
			MenuItem{ID: MenuRenameTrack, Label: c.T("Rename track"), TrackID: id},
		)
	} else {
		label := c.T("Mute track")
		if tr.Muted {
			label = c.T("Unmute track")
		}
		items = append(items, MenuItem{ID: MenuMuteTrack, Label: label, run: func() { c.SetMute(id, !tr.Muted) }})
		solo := c.T("Solo track")
		if tr.Solo {
			solo = c.T("Unsolo track")
		}
		items = append(items, MenuItem{ID: MenuSoloTrack, Label: solo, run: func() { c.SetSolo(id, !tr.Solo) }})
	}
	_, err := p.RemoveTrack(id)
	return append(items, MenuItem{ID: MenuDeleteTrack, Label: c.T("Delete track"), Danger: true, Disabled: err != nil,
		run: func() { c.RemoveTrack(id) }})
}
