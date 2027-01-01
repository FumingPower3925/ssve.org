package editor

import (
	"reflect"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// ids lists what a menu offers, "" for a separator, and "(…)" around what
// is shown and cannot be chosen.
func ids(items []MenuItem) []string {
	out := []string{}
	for _, it := range items {
		switch {
		case it.Separator():
			out = append(out, "")
		case it.Disabled:
			out = append(out, "("+it.ID+")")
		default:
			out = append(out, it.ID)
		}
	}
	return out
}

func label(items []MenuItem, id string) string {
	for _, it := range items {
		if it.ID == id {
			return it.Label
		}
	}
	return ""
}

func TestClipMenu(t *testing.T) {
	c, h, _ := loaded(t)
	g := c.Geometry()
	c.Seek(8 * sec)
	c.Select("")
	items := c.Menu(g.X(4*sec), laneMid(1))
	want := []string{MenuSplitHere, MenuSplitPlayhead, "", MenuDetach, MenuMuteClip, MenuDuplicate, MenuFreezeFrame, "", MenuDelete}
	if !reflect.DeepEqual(ids(items), want) {
		t.Fatalf("menu of a video clip: %q", ids(items))
	}
	if c.Selected() != "c2" {
		t.Fatal("a right click selects the clip it is on")
	}
	for id, text := range map[string]string{MenuSplitHere: "Split here", MenuSplitPlayhead: "Split at playhead", MenuDetach: "Detach audio",
		MenuMuteClip: "Mute clip", MenuDuplicate: "Duplicate clip", MenuFreezeFrame: "Freeze frame", MenuDelete: "Delete"} {
		if label(items, id) != text {
			t.Errorf("%s reads %q", id, label(items, id))
		}
	}
	if last := items[len(items)-1]; !last.Danger || last.Key != "Del" || items[1].Key != "S" {
		t.Fatalf("%+v", last)
	}

	// Split here cuts where the pointer was, not where the playhead is.
	if !Choose(items, MenuSplitHere) {
		t.Fatal("split here")
	}
	v := clips(c, "video-1")
	if len(v) != 3 || v[0].Duration != 4*sec || v[1].Start != 4*sec || c.Selected() != v[1].ID {
		t.Fatalf("%+v", v)
	}
	c.Undo()
	if !Choose(c.Menu(g.X(4*sec), laneMid(1)), MenuSplitPlayhead) || clips(c, "video-1")[1].Start != 8*sec {
		t.Fatalf("split at the playhead: %+v", clips(c, "video-1"))
	}
	c.Undo()
	// With the playhead elsewhere there is no cut at it to offer, and where
	// a part would be too short the cut is shown and cannot be chosen.
	c.Seek(12 * sec)
	items = c.Menu(g.X(0)+1, laneMid(1))
	if got := ids(items); got[0] != "("+MenuSplitHere+")" || got[1] != "" {
		t.Fatalf("%q", got)
	}
	if Choose(items, MenuSplitHere) || len(clips(c, "video-1")) != 2 {
		t.Fatal("a disabled item ran")
	}
	items[0].Run()
	if len(clips(c, "video-1")) != 2 {
		t.Fatal("a disabled item ran")
	}

	// A picture has no sound: nothing to detach or to mute.
	items = c.Menu(g.X(12*sec)+30, laneMid(1))
	if want := []string{MenuSplitHere, MenuSplitPlayhead, "", MenuDuplicate, MenuTransition, "", MenuDelete}; !reflect.DeepEqual(ids(items), want) || c.Selected() != "c6" {
		t.Fatalf("menu of an image: %q", ids(items))
	}
	if !Choose(items, MenuDuplicate) {
		t.Fatal("duplicate")
	}
	if v := clips(c, "video-1"); len(v) != 3 || v[2].Start != 15*sec || v[2].AssetID != "a5" || c.Selected() != v[2].ID || c.Status() != "Clip duplicated." {
		t.Fatalf("%+v %q", v, c.Status())
	}
	c.Undo()

	// Detaching sets the sound apart on an audio track, where there is room.
	c.Select("c2")
	c.SetFades(sec, 0)
	c.EndEdit()
	if !Choose(c.Menu(g.X(4*sec), laneMid(1)), MenuDetach) {
		t.Fatal("detach")
	}
	p := c.Project()
	if len(p.Tracks) != 5 || p.Tracks[3].Kind != timeline.TrackAudio || len(p.Tracks[3].Clips) != 1 {
		t.Fatalf("tracks after detaching: %+v", c.State().Tracks)
	}
	sound := p.Tracks[3].Clips[0]
	if _, pic, _ := p.FindClip("c2"); !pic.Muted || sound.AssetID != "a1" || sound.Start != 0 || sound.Duration != 10*sec || sound.FadeIn != sec ||
		c.Selected() != sound.ID || c.Status() != "Audio detached to A2. The video clip is muted." {
		t.Fatalf("%+v %q", sound, c.Status())
	}
	c.Seek(5 * sec)
	if a := h.last().Frame.Audio; len(a) != 2 || a[0].ClipID != sound.ID || a[1].ClipID != "c4" {
		t.Fatalf("what sounds after detaching: %+v", a)
	}
	// The muted clip has nothing left to detach, and can be heard again.
	items = c.Menu(g.X(4*sec), laneMid(1))
	if got := ids(items); got[3] != "("+MenuDetach+")" || label(items, MenuMuteClip) != "Unmute clip" {
		t.Fatalf("%q %q", got, label(items, MenuMuteClip))
	}
	// The sound is a clip like another: its menu has what a sound's has.
	if got, want := ids(c.Menu(g.X(4*sec), laneMid(3))), []string{MenuSplitHere, MenuSplitPlayhead, "", MenuMuteClip, MenuDuplicate, MenuResetFades, "", MenuDelete}; !reflect.DeepEqual(got, want) {
		t.Fatalf("menu of a detached sound: %q", got)
	}
	if !Choose(c.Menu(g.X(4*sec), laneMid(3)), MenuResetFades) {
		t.Fatal("reset fades")
	}
	if got := c.Project().Tracks[3].Clips[0]; got.FadeIn != 0 {
		t.Fatalf("%+v", got)
	}
	c.Undo()
	c.Undo() // detaching was one step: the sound, its track and the mute go together
	if q := c.Project(); len(q.Tracks) != 4 || q.Tracks[1].Clips[0].Muted || q.ClipCount() != 3 {
		t.Fatalf("undo of detaching: %+v", c.State().Tracks)
	}

	// Muting a clip silences it alone.
	if !Choose(c.Menu(g.X(4*sec), laneMid(1)), MenuMuteClip) || c.Status() != "The clip is muted." {
		t.Fatal(c.Status())
	}
	if a := h.last().Frame.Audio; len(a) != 1 || a[0].ClipID != "c4" {
		t.Fatalf("%+v", a)
	}
	if !Choose(c.Menu(g.X(4*sec), laneMid(1)), MenuMuteClip) || c.Status() != "The clip sounds again." {
		t.Fatal(c.Status())
	}
	if !Choose(c.Menu(g.X(4*sec), laneMid(1)), MenuDelete) || len(clips(c, "video-1")) != 1 || c.Selected() != "" {
		t.Fatal("delete")
	}

	// A video known to have no sound has none to detach or to mute, but can still be frozen.
	c.Undo()
	c.SetWaveform("a1", nil, 0)
	if got, want := ids(c.Menu(g.X(4*sec), laneMid(1))), []string{MenuSplitHere, MenuSplitPlayhead, "", MenuDuplicate, MenuFreezeFrame, MenuResetFades, "", MenuDelete}; !reflect.DeepEqual(got, want) {
		t.Fatalf("menu of a silent video: %q", got)
	}
	// Choosing Freeze frame from the menu inserts a freeze clip and hides Freeze/Detach/Mute on it.
	c.Seek(4 * sec)
	if !Choose(c.Menu(g.X(4*sec), laneMid(1)), MenuFreezeFrame) {
		t.Fatal("freeze frame menu item")
	}
	frz := clips(c, "video-1")[1]
	if !frz.Freeze || frz.Start != 4*sec || frz.Duration != 2*sec {
		t.Fatalf("freeze from menu: %+v", frz)
	}
	if got, want := ids(c.Menu(g.X(5*sec), laneMid(1))), []string{MenuSplitHere, "", MenuDuplicate, MenuTransition, "", MenuDelete}; !reflect.DeepEqual(got, want) {
		t.Fatalf("menu of a freeze clip: %q", got)
	}
	c.Undo()
	c.DetachAudio("c2")
	if c.Status() != "This clip has no sound to detach." {
		t.Fatal(c.Status())
	}
	c.DetachAudio("c6")
	if c.Status() != "This clip has no sound to detach." {
		t.Fatal(c.Status())
	}
}

func TestTrackMenu(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	c.Select("c2")
	items := c.Menu(10, laneMid(2)) // the header of the audio track
	want := []string{MenuAddVideo, MenuAddAudio, MenuAddMusic, "", MenuMuteTrack, MenuSoloTrack, MenuDeleteTrack}
	if !reflect.DeepEqual(ids(items), want) || c.Selected() != "c2" {
		t.Fatalf("menu of a track: %q", ids(items))
	}
	for id, text := range map[string]string{MenuAddVideo: "Add video track", MenuAddAudio: "Add audio track", MenuAddMusic: "Add music track",
		MenuMuteTrack: "Mute track", MenuDeleteTrack: "Delete track"} {
		if label(items, id) != text {
			t.Errorf("%s reads %q", id, label(items, id))
		}
	}
	// beside the clips of a lane it is the same menu
	if got := ids(c.Menu(g.X(40*sec), laneMid(2))); !reflect.DeepEqual(got, want) {
		t.Fatalf("beside the clips: %q", got)
	}
	if !Choose(items, MenuMuteTrack) || label(c.Menu(10, laneMid(2)), MenuMuteTrack) != "Unmute track" {
		t.Fatal("mute track")
	}
	if !Choose(items, MenuAddVideo) {
		t.Fatal("add video track")
	}
	if got := trackLabels(c); !reflect.DeepEqual(got, []string{"Text", "V2", "V1", "A1", "Music"}) {
		t.Fatalf("%q", got)
	}
	// the audio track is now the fourth lane: deleting it takes its clip along
	if !Choose(c.Menu(10, laneMid(3)), MenuDeleteTrack) {
		t.Fatal("delete track")
	}
	if got := trackLabels(c); !reflect.DeepEqual(got, []string{"Text", "V2", "V1", "Music"}) || c.Status() != "Removed track A1 and its 1 clip(s). Undo brings them back." {
		t.Fatalf("%q %q", got, c.Status())
	}
	c.Undo()
	if len(clips(c, "audio-1")) != 1 {
		t.Fatal("undo did not bring the track's clip back")
	}
	// the only text track stays, and has visibility + rename instead of sound mute/solo
	if got, want := ids(c.Menu(10, laneMid(0))), []string{MenuAddText, MenuAddTextTrack, "", MenuAddVideo, MenuAddAudio, MenuAddMusic, "", MenuMuteTrack, MenuRenameTrack, "(" + MenuDeleteTrack + ")"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("menu of the text track: %q", got)
	}
	// below the lanes there is no track to speak of
	if got, want := ids(c.Menu(g.X(sec), LaneY(5)+20)), []string{MenuAddVideo, MenuAddAudio, MenuAddMusic}; !reflect.DeepEqual(got, want) {
		t.Fatalf("below the lanes: %q", got)
	}
	// nothing on the ruler, and nothing while a film is exported
	if got := c.Menu(g.X(sec), 5); got != nil {
		t.Fatalf("on the ruler: %q", ids(got))
	}
	if _, err := c.ExportBegin(); err != nil {
		t.Fatal(err)
	}
	if got := c.Menu(g.X(4*sec), laneMid(2)); got != nil {
		t.Fatalf("during an export: %q", ids(got))
	}
}

// A right click ends what the left button was doing.
func TestMenuDropsADrag(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	c.Press(g.X(12*sec), laneMid(1))
	c.Move(g.X(16*sec), laneMid(1))
	c.Menu(g.X(4*sec), laneMid(1))
	if c.Dragging() || clips(c, "video-1")[1].Start != 10*sec {
		t.Fatal("the drag went on under the menu")
	}
}

func trackLabels(c *Controller) []string {
	var out []string
	for _, tr := range c.State().Tracks {
		out = append(out, tr.Label)
	}
	return out
}

func TestTracksAreNamedByWhereTheyAre(t *testing.T) {
	c, _, _ := fresh(t)
	check := func(status string, want ...string) {
		t.Helper()
		if got := trackLabels(c); !reflect.DeepEqual(got, want) || c.Status() != status {
			t.Fatalf("%q, %q", got, c.Status())
		}
	}
	check("", "Text", "V1", "A1", "Music")
	c.AddTrack(timeline.TrackVideo)
	check("Added track V2. Its clips draw over the tracks below it.", "Text", "V2", "V1", "A1", "Music")
	c.AddTrack(timeline.TrackAudio)
	check("Added track A2.", "Text", "V2", "V1", "A1", "A2", "Music")
	c.AddTrack(timeline.TrackMusic)
	check("Added track Music 2.", "Text", "V2", "V1", "A1", "A2", "Music", "Music 2")
	c.AddTrack(timeline.TrackText)
	check("Added track T2. Its clips draw over the tracks below it.", "T2", "T1", "V2", "V1", "A1", "A2", "Music", "Music 2")
	if s := c.State().Tracks; s[2].Kind != "video" || s[2].Volume != 1 || s[2].Muted || s[2].Clips == nil || s[2].ID == "video-1" {
		t.Fatalf("%+v", s[2])
	}
	c.Undo() // each was a step
	check("Added track T2. Its clips draw over the tracks below it.", "Text", "V2", "V1", "A1", "A2", "Music", "Music 2")

	// What is added without saying where goes to the lowest video track,
	// the first audio track and the first music track.
	c.ImportAssets([]Media{clipMP4, talkMP3, {Key: "k9", Name: "theme.mp3", Kind: timeline.AssetAudio, Duration: 40 * sec}})
	if len(clips(c, "video-1")) != 1 || len(clips(c, "audio-1")) != 1 || len(clips(c, "music-1")) != 1 {
		t.Fatalf("%+v", c.State().Tracks)
	}
	c.AddToTimeline(c.Project().Assets[0].ID, timeline.TrackVideo)
	if v := clips(c, "video-1"); len(v) != 2 || c.Status() != "No room at the playhead: added at the end of V1." {
		t.Fatalf("%+v %q", v, c.Status())
	}

	// A track goes with its clips, in one step, and the selection with it.
	c.Select(clips(c, "music-1")[0].ID)
	c.RemoveTrack("music-1")
	check("Removed track Music and its 1 clip(s). Undo brings them back.", "Text", "V2", "V1", "A1", "A2", "Music")
	if c.Selected() != "" {
		t.Fatal("a clip of a removed track is still selected")
	}
	c.Undo()
	if len(clips(c, "music-1")) != 1 {
		t.Fatal("undo")
	}
	c.Redo()
	c.RemoveTrack(c.State().Tracks[5].ID)
	check("Removed track Music. Undo brings it back.", "Text", "V2", "V1", "A1", "A2")
	// With no music track left, music that is added makes itself one.
	c.AddToTimeline(c.Project().Assets[2].ID, timeline.TrackMusic)
	check("Added to Music at the playhead.", "Text", "V2", "V1", "A1", "A2", "Music")
	c.Undo() // the track and the clip came in one step
	check("Added to Music at the playhead.", "Text", "V2", "V1", "A1", "A2")
	c.ImportAssets([]Media{{Key: "k8", Name: "song.mp3", Kind: timeline.AssetAudio, Duration: 9 * sec}})
	if got := trackLabels(c); !reflect.DeepEqual(got, []string{"Text", "V2", "V1", "A1", "A2", "Music"}) {
		t.Fatalf("after importing music with no music track: %q", got)
	}

	c.RemoveTrack("text-1")
	if c.Status() != "A project keeps one video track and one text track." {
		t.Fatal(c.Status())
	}
	c.RemoveTrack("nope")
	if c.Status() != "That is no longer in the project." {
		t.Fatal(c.Status())
	}
	for range timeline.MaxLanes {
		c.AddTrack(timeline.TrackVideo)
	}
	if c.Status() != "The project is full: it cannot hold more of these." || len(c.Project().Tracks) != 6+timeline.MaxLanes-2 {
		t.Fatalf("%q, %d tracks", c.Status(), len(c.Project().Tracks))
	}
	if got := c.TrackLabel(c.Project(), "nope"); got != "" {
		t.Fatalf("the label of no track: %q", got)
	}
}

func TestDropAsset(t *testing.T) {
	c, _, _ := loaded(t)
	g := c.Geometry()
	c.Seek(30 * sec) // beyond the end: the playhead stays at 20 s
	if !c.DropAsset("a3", g.X(3*sec), laneMid(3)) {
		t.Fatal(c.Status())
	}
	if m := clips(c, "music-1"); len(m) != 1 || m[0].Start != 3*sec || c.Selected() != m[0].ID || c.Status() != "Added to Music at 0:03.0." {
		t.Fatalf("%+v %q", m, c.Status())
	}
	// near the playhead it goes to it
	if !c.DropAsset("a5", g.X(20*sec)+6, laneMid(1)) || clips(c, "video-1")[2].Start != 20*sec {
		t.Fatalf("%+v", clips(c, "video-1"))
	}
	for name, tc := range map[string]struct {
		id   string
		x, y float32
		want string
	}{
		"on a clip":         {"a5", g.X(4 * sec), laneMid(1), "That would overlap another clip."},
		"a sound on video":  {"a3", g.X(40 * sec), laneMid(1), "That media does not fit this track."},
		"a picture on text": {"a5", g.X(40 * sec), laneMid(0), "That media does not fit this track."},
		"on the ruler":      {"a5", g.X(40 * sec), 5, "Drop it on a track of the timeline."},
		"on a header":       {"a5", 10, laneMid(1), "Drop it on a track of the timeline."},
		"no such asset":     {"nope", g.X(40 * sec), laneMid(1), "That is no longer in the project."},
	} {
		before := c.Project()
		if c.DropAsset(tc.id, tc.x, tc.y) || c.Status() != tc.want || !reflect.DeepEqual(before, c.Project()) {
			t.Errorf("%s: %q", name, c.Status())
		}
	}
	// the sound of a video can be dropped among the sounds
	if !c.DropAsset("a1", g.X(40*sec), laneMid(2)) {
		t.Fatal(c.Status())
	}
	if _, err := c.ExportBegin(); err != nil {
		t.Fatal(err)
	}
	if c.DropAsset("a5", g.X(60*sec), laneMid(1)) {
		t.Fatal("a drop during an export")
	}
}
