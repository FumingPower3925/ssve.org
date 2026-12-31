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
		c.say(sentence(err))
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
// Any other file becomes a new asset, with a clip at the end of its track.
// The whole batch is one step of history. The result says, file by file,
// which asset it is now, or why it was not taken.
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
			out[i].Error = whyNot(err)
			if firstErr == "" {
				firstErr = fmt.Sprintf("%s: %s", m.Name, whyNot(err))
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
		msg = fmt.Sprintf("Relinked %d file(s), added %d file(s).", relinked, added)
	case added > 0:
		msg = fmt.Sprintf("Added %d file(s).", added)
	default:
		msg = "No file was added."
	}
	if failed > 0 {
		msg += fmt.Sprintf(" %d could not be used (%s).", failed, firstErr)
	}
	if left := len(c.Missing()); relinked > 0 && left > 0 {
		msg += fmt.Sprintf(" %d file(s) are still missing.", left)
	}
	c.say(msg)
	return out
}

// whyNot says in a few words why a file could not become an asset.
func whyNot(err error) string {
	switch {
	case errors.Is(err, timeline.ErrTooMany):
		return "the project is full"
	case errors.Is(err, timeline.ErrOutOfRange):
		return "too short, too long or too large"
	}
	return "not media this editor can use"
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

// place adds file m to p as an asset, with a clip at the end of the first
// track that takes it. It returns the asset and the clip ("" if no clip
// could be placed: the asset is in the project all the same).
func place(p timeline.Project, m Media) (q timeline.Project, asset, clip string, err error) {
	q, asset, err = p.AddAsset(timeline.Asset{Name: m.Name, Kind: m.Kind, Duration: m.Duration,
		Width: m.Width, Height: m.Height, Size: m.Size, Hash: m.Hash})
	if err != nil {
		return p, "", "", err
	}
	kind := timeline.TrackVideo
	if m.Kind == timeline.AssetAudio {
		kind = timeline.TrackAudio
	}
	tr, ok := q.TrackByKind(kind)
	if !ok {
		return q, asset, "", nil
	}
	r, clip, err := q.AddClip(tr.ID, asset, tr.End())
	if err != nil {
		return q, asset, "", nil //nolint:nilerr // no room for a clip: the asset is added all the same, as documented
	}
	return r, asset, clip, nil
}

// AddToTimeline puts an asset on the first track of a kind, at the playhead
// or, when there is no room for it there, at the end of the track.
func (c *Controller) AddToTimeline(assetID string, kind timeline.TrackKind) {
	defer c.flush()
	if !c.editable() {
		return
	}
	tr, ok := c.ed.Project().TrackByKind(kind)
	if !ok {
		c.sayf("This project has no %s track.", kind)
		return
	}
	var id string
	put := func(at timeline.Us) error {
		return c.ed.Apply(func(p timeline.Project) (timeline.Project, error) {
			q, cid, err := p.AddClip(tr.ID, assetID, at)
			id = cid
			return q, err
		})
	}
	err := put(c.playhead)
	atEnd := errors.Is(err, timeline.ErrOverlap)
	if atEnd {
		err = put(tr.End())
	}
	if err != nil {
		c.say(friendly(err))
		return
	}
	c.touch(ChangedProject)
	c.selectClip(id)
	if atEnd {
		c.sayf("No room at the playhead: added at the end of the %s track.", tr.Name)
	} else {
		c.sayf("Added to the %s track at the playhead.", tr.Name)
	}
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
		c.say(friendly(timeline.ErrNotFound))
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
		c.sayf("Removed %s. Undo brings it back.", a.Name)
	case 1:
		c.sayf("Removed %s and its clip. Undo brings them back.", a.Name)
	default:
		c.sayf("Removed %s and its %d clips. Undo brings them back.", a.Name, clips)
	}
}

// ---- export ----

// ErrNoExport is returned for a call about an export that is not running:
// it ended, or was cancelled.
var ErrNoExport = errors.New("editor: that export is not running")

// exportable says why the film cannot be made now, or "" when it can.
func (c *Controller) exportable() string {
	if c.ed.Project().Duration() == 0 {
		return "Nothing to export yet: add a clip first."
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
		list += fmt.Sprintf(" and %d more", more)
	}
	return fmt.Sprintf("Cannot export: %d media file(s) are missing (%s). Add them again (Open media) to relink them.", len(missing), list)
}

// Export asks the host to make the film.
func (c *Controller) Export() {
	defer c.flush()
	if c.session != nil {
		c.say("An export is already running.")
		return
	}
	if msg := c.exportable(); msg != "" {
		c.say(msg)
		return
	}
	if err := c.host.Export(); err != nil {
		c.say(sentence(err))
	}
}

// ExportBegin freezes the project for an export and locks it against
// changes until ExportEnd. The film is made from the session returned,
// whatever the editor shows meanwhile.
func (c *Controller) ExportBegin() (*export.Session, error) {
	defer c.flush()
	if c.session != nil {
		return nil, errors.New("an export is already running")
	}
	if msg := c.exportable(); msg != "" {
		c.say(msg)
		return nil, errors.New(msg)
	}
	c.scrub = false
	c.dropDrag()
	c.pause()
	c.ed.Seal()
	c.sessions++
	s, err := export.Begin(fmt.Sprintf("export-%d", c.sessions), c.ed.Project())
	if err != nil {
		c.say(sentence(err))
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
