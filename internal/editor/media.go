package editor

import (
	"errors"
	"fmt"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/export"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// relinkSlack is how far the length of a file may be from the length the
// project remembers for it to be taken as the same file, when there is no
// fingerprint to compare.
const relinkSlack = 50 * timeline.Millisecond

// OpenMedia asks the host for media files.
func (c *Controller) OpenMedia() {
	defer c.flush()
	if !c.editable() {
		return
	}
	if err := c.host.PickMedia(); err != nil {
		c.tell(c.sentence(err))
	}
}

// same reports whether file m is the media of asset a: by its fingerprint
// where both have one, else by its name and length.
func same(a timeline.Asset, m Media) bool {
	if a.Kind != m.Kind {
		return false
	}
	if a.Hash != "" && m.Hash != "" {
		return a.Hash == m.Hash && (a.Size == 0 || m.Size == 0 || a.Size == m.Size)
	}
	d := a.Duration - m.Duration
	return a.Name == m.Name && max(d, -d) <= relinkSlack
}

// ImportAssets takes the files the host offers. A file that is the media of
// an asset whose file is missing, as every asset of an opened project is, is
// bound to that asset: nothing is added, the clips that use it show again.
// Any other file becomes a new asset, with a clip at the end of its track:
// a picture on the first video track, music on the music track, any other
// sound on the audio track. The whole batch is one step of history. The
// result says, file by file, which asset it is now, or why it was not taken.
func (c *Controller) ImportAssets(list []Media) []Imported {
	defer c.flush()
	out := make([]Imported, len(list))
	for i, m := range list {
		out[i].Key = m.Key
	}
	if len(list) == 0 {
		return out
	}
	if !c.editable() {
		for i := range out {
			out[i].Error = c.status
		}
		return out
	}

	q := c.ed.Project()
	first := q.Duration() == 0 // the film gets its first clip
	taken := map[string]bool{} // assets that get their file from this batch
	added, relinked, lastClip, firstErr := 0, 0, "", ""
	for i, m := range list {
		if id := c.missingAsset(q, m, taken); id != "" {
			taken[id], out[i].ID = true, id
			relinked++
			continue
		}
		next, id, clip, err := place(q, m)
		if err != nil {
			out[i].Error = c.whyNot(err)
			if firstErr == "" {
				firstErr = fmt.Sprintf("%s: %s", m.Name, c.whyNot(err))
			}
			continue
		}
		q, out[i].ID = next, id
		taken[id] = true // it has its file: the next file is not its media
		if clip != "" {
			lastClip = clip
		}
		added++
	}
	if added > 0 {
		_ = c.ed.Apply(func(timeline.Project) (timeline.Project, error) { return q, nil })
		c.touch(ChangedProject)
		if lastClip != "" {
			c.selectClip(lastClip)
		}
		if first {
			c.fit(true) // a long first clip shows whole
		}
	}
	for i, m := range list {
		if id := out[i].ID; id != "" {
			c.bound[id] = true
			c.host.Bind(id, m.Key)
		}
	}
	if added+relinked > 0 {
		c.touch(ChangedMedia)
	}

	failed := len(list) - added - relinked
	var msg string
	switch {
	case relinked > 0:
		msg = c.T("Relinked %d file(s), added %d file(s).", relinked, added)
	case added > 0:
		msg = c.T("Added %d file(s).", added)
	default:
		msg = c.T("No file was added.")
	}
	if failed > 0 {
		msg += " " + c.T("%d could not be used (%s).", failed, firstErr)
	}
	if left := len(c.Missing()); relinked > 0 && left > 0 {
		msg += " " + c.T("%d file(s) are still missing.", left)
	}
	c.tell(msg)
	return out
}

// whyNot says in a few words why a file could not become an asset.
func (c *Controller) whyNot(err error) string {
	switch {
	case errors.Is(err, timeline.ErrTooMany):
		return c.T("the project is full")
	case errors.Is(err, timeline.ErrOutOfRange):
		return c.T("too short, too long or too large")
	}
	return c.T("not media this editor can use")
}

// missingAsset finds the asset of p that file m is the media of, among
// those that have no file yet: first by fingerprint, then by name and length.
func (c *Controller) missingAsset(p timeline.Project, m Media, taken map[string]bool) string {
	for _, exact := range []bool{true, false} {
		for _, a := range p.Assets {
			if c.bound[a.ID] || taken[a.ID] || !same(a, m) {
				continue
			}
			if exact == (a.Hash != "" && m.Hash != "") {
				return a.ID
			}
		}
	}
	return ""
}

// homeKind is the kind of track an asset goes to when nobody says where:
// a video track for a picture, a music track for music, an audio track for
// any other sound.
func homeKind(a timeline.Asset) timeline.TrackKind {
	switch {
	case a.Kind != timeline.AssetAudio:
		return timeline.TrackVideo
	case a.Music:
		return timeline.TrackMusic
	}
	return timeline.TrackAudio
}

// homeTrack is the track of a kind that takes what is added to the film
// without saying where: the lowest video track, which everything above
// draws over, and the first track of any other kind.
func homeTrack(p timeline.Project, kind timeline.TrackKind) (timeline.Track, bool) {
	var found timeline.Track
	ok := false
	for _, t := range p.Tracks {
		if t.Kind == kind && (!ok || kind == timeline.TrackVideo) {
			found, ok = t, true
		}
	}
	return found, ok
}

// withHome is p with a track of a kind to add to, and that track: the home
// track of the kind, or a new one where the project has none left.
func withHome(p timeline.Project, kind timeline.TrackKind) (timeline.Project, timeline.Track, error) {
	if tr, ok := homeTrack(p, kind); ok {
		return p, tr, nil
	}
	q, id, err := p.AddTrack(kind)
	if err != nil {
		return p, timeline.Track{}, err
	}
	tr, _ := q.Track(id)
	return q, tr, nil
}

// place adds file m to p as an asset, with a clip at the end of the track
// its kind goes to. It returns the asset and the clip ("" if no clip could
// be placed: the asset is in the project all the same).
func place(p timeline.Project, m Media) (q timeline.Project, asset, clip string, err error) {
	a := timeline.Asset{Name: m.Name, Kind: m.Kind, Duration: m.Duration,
		Width: m.Width, Height: m.Height, Size: m.Size, Hash: m.Hash}
	a.Music = m.Kind == timeline.AssetAudio && IsMusic(m.Name, m.Duration, m.Channels)
	q, asset, err = p.AddAsset(a)
	if err != nil {
		return p, "", "", err
	}
	r, tr, err := withHome(q, homeKind(a))
	if err != nil {
		return q, asset, "", nil //nolint:nilerr // no track for a clip: the asset is added all the same, as documented
	}
	r, clip, err = r.AddClip(tr.ID, asset, tr.End())
	if err != nil {
		return q, asset, "", nil //nolint:nilerr // no room for a clip: the asset is added all the same, as documented
	}
	return r, asset, clip, nil
}

// AddToTimeline puts an asset on the track of a kind that takes what is
// added, at the playhead or, when there is no room for it there, at the end
// of the track. A project that has no track of the kind left gets one.
func (c *Controller) AddToTimeline(assetID string, kind timeline.TrackKind) {
	defer c.flush()
	if !c.editable() {
		return
	}
	var id, track string
	atEnd := false
	if !c.apply(func(p timeline.Project) (timeline.Project, error) {
		p, tr, err := withHome(p, kind)
		if err != nil {
			return p, err
		}
		track = tr.ID
		q, cid, err := p.AddClip(tr.ID, assetID, c.playhead)
		if atEnd = errors.Is(err, timeline.ErrOverlap); atEnd {
			q, cid, err = p.AddClip(tr.ID, assetID, tr.End())
		}
		id = cid
		return q, err
	}) {
		return
	}
	c.selectClip(id)
	label := c.TrackLabel(c.ed.Project(), track)
	if atEnd {
		c.say("No room at the playhead: added at the end of %s.", label)
	} else {
		c.say("Added to %s at the playhead.", label)
	}
}

// DropAsset puts an asset where it was dropped on the timeline: on the
// track of that lane, at that time. It reports whether a clip was added.
func (c *Controller) DropAsset(assetID string, x, y float32) bool {
	defer c.flush()
	if !c.editable() {
		return false
	}
	p := c.ed.Project()
	i := LaneAt(y, len(p.Tracks))
	if i < 0 || x < HeaderW {
		c.say("Drop it on a track of the timeline.")
		return false
	}
	tr, at := p.Tracks[i], max(0, c.geo.T(x))
	if d := c.geo.X(c.playhead) - x; c.Snap() && d <= SnapPx && d >= -SnapPx {
		at = c.playhead
	}
	var id string
	if !c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, cid, err := p.AddClip(tr.ID, assetID, at)
		id = cid
		return q, err
	}) {
		return false
	}
	c.selectClip(id)
	c.say("Added to %s at %s.", c.TrackLabel(c.ed.Project(), tr.ID), FormatTime(at))
	return true
}

// RemoveAsset takes a media file out of the project, with every clip that
// uses it, as one step of history. The host keeps the file: Undo brings the
// clips back with their picture and sound.
func (c *Controller) RemoveAsset(assetID string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	p := c.ed.Project()
	a, ok := p.Asset(assetID)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	clips := 0
	for _, tr := range p.Tracks {
		for _, cl := range tr.Clips {
			if cl.AssetID == assetID {
				clips++
			}
		}
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.RemoveAsset(assetID) }) {
		return
	}
	c.afterHistory()
	switch clips {
	case 0:
		c.say("Removed %s. Undo brings it back.", a.Name)
	case 1:
		c.say("Removed %s and its clip. Undo brings them back.", a.Name)
	default:
		c.say("Removed %s and its %d clips. Undo brings them back.", a.Name, clips)
	}
}

// ---- export ----

// ErrNoExport is returned for a call about an export that is not running:
// it ended, or was cancelled.
var ErrNoExport = errors.New("editor: that export is not running")

// exportable says why the film cannot be made now, or "" when it can.
func (c *Controller) exportable() string {
	if c.ed.Project().Duration() == 0 {
		return c.T("Nothing to export yet: add a clip first.")
	}
	missing := c.Missing()
	if len(missing) == 0 {
		return ""
	}
	names := make([]string, 0, 3)
	for _, a := range missing[:min(len(missing), 3)] {
		names = append(names, a.Name)
	}
	list := strings.Join(names, ", ")
	if more := len(missing) - len(names); more > 0 {
		list += c.T(" and %d more", more)
	}
	return c.T("Cannot export: %d media file(s) are missing (%s). Add them again (Open media) to relink them.", len(missing), list)
}

// Export asks the host to make the film.
func (c *Controller) Export() {
	defer c.flush()
	if why := c.exportRequest(); why != "" {
		c.tell(why)
	}
}

// exportRequest has the host offer to export the film, and answers in the
// language of the editor why it did not, or "" when it did.
func (c *Controller) exportRequest() string {
	if c.session != nil {
		return c.T("An export is already running.")
	}
	if c.recording {
		return c.T("Stop the recording before exporting.")
	}
	if msg := c.exportable(); msg != "" {
		return msg
	}
	if err := c.host.Export(); err != nil {
		return c.sentence(err)
	}
	return ""
}

// Snapshot asks the host to save the frame under the playhead as a PNG. A
// film with nothing in it has no frame to keep.
func (c *Controller) Snapshot() {
	defer c.flush()
	if c.session != nil {
		c.say("An export is already running.")
		return
	}
	if c.ed.Project().Duration() == 0 {
		c.say("Nothing to snapshot yet: add a clip first.")
		return
	}
	if err := c.host.Snapshot(); err != nil {
		c.tell(c.sentence(err))
	}
}

// ExportBegin freezes the project for an export with default options (captions
// burned in) and locks it against changes until ExportEnd.
func (c *Controller) ExportBegin() (*export.Session, error) {
	return c.ExportBeginWithOptions(export.Options{})
}

// ExportBeginWithOptions freezes the project for an export with opts and locks
// it against changes until ExportEnd. The film is made from the session
// returned, whatever the editor shows meanwhile.
func (c *Controller) ExportBeginWithOptions(opts export.Options) (*export.Session, error) {
	defer c.flush()
	if c.session != nil {
		return nil, errors.New("an export is already running")
	}
	if msg := c.exportable(); msg != "" {
		c.tell(msg)
		return nil, errors.New(msg)
	}
	c.endScrub()
	c.dropDrag()
	c.pause()
	c.ed.Seal()
	c.sessions++
	s, err := export.BeginWithOptions(fmt.Sprintf("export-%d", c.sessions), c.ed.Project(), opts)
	if err != nil {
		c.tell(c.sentence(err))
		return nil, err
	}
	c.session = s
	c.touch(ChangedTransport)
	c.say("Exporting…")
	return s, nil
}

// ExportSession returns the export under way if id names it.
func (c *Controller) ExportSession(id string) (*export.Session, error) {
	if c.session == nil || c.session.ID() != id {
		return nil, ErrNoExport
	}
	return c.session, nil
}

// ExportEnd ends the export named id, finished or not, and unlocks the
// project. It does nothing for another id: ending twice is harmless.
func (c *Controller) ExportEnd(id string) {
	defer c.flush()
	if c.session == nil || c.session.ID() != id {
		return
	}
	c.session = nil
	c.touch(ChangedTransport)
}
