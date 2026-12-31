package main

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// host is what the editor needs from the page around it. In the browser it
// is web/bridge.js; natively it is a stub.
type host interface {
	// OpenFiles asks for media files; they come back through controller.ImportAssets.
	OpenFiles()
	// BindAsset tells the host which imported file an asset ID is.
	BindAsset(id, key string)
	// Preview shows a composed frame.
	Preview(p timeline.Project, f timeline.Frame, playing bool)
	// PreviewRect says where, in window DIPs, the preview sits.
	PreviewRect(x, y, w, h float32)
	// Download hands bytes to the user as a file.
	Download(name, mime string, data []byte)
	// LoadProjectFile asks for a project file; it comes back through controller.LoadProject.
	LoadProjectFile()
	// Export renders and encodes the project to MP4 and downloads it.
	Export(p timeline.Project)
	// Capabilities describes what the host can do ("" when everything works).
	Capabilities() string
}

// importedAsset is what the host reports about a picked file.
type importedAsset struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Duration int64  `json:"duration"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// controller is the editor's state and behaviour, free of any drawing.
type controller struct {
	h        host
	ed       *timeline.Editor
	geo      geometry
	selected string
	playhead timeline.Ms
	playing  bool
	status   string

	// drag in progress: the project it started from and what it moves.
	drag  *dragState
	scrub bool // a press on the ruler or an empty lane is scrubbing the playhead

	changed   func() // called after any change; set by the view
	runOnMain func(func())

	mu   sync.Mutex
	stop chan struct{}
}

type dragState struct {
	kind  hitKind
	clip  string
	x0    float32
	start timeline.Ms // clip start when the drag began
	cur   timeline.Project
}

func newController(h host, runOnMain func(func())) *controller {
	return &controller{h: h, ed: timeline.NewEditor(timeline.New("Untitled")), geo: geometry{PxPerSec: 60},
		runOnMain: runOnMain, changed: func() {}}
}

// project is what to draw: the drag preview if one is under way.
func (c *controller) project() timeline.Project {
	if c.drag != nil {
		return c.drag.cur
	}
	return c.ed.Project()
}

func (c *controller) notify(format string, args ...any) {
	c.status = fmt.Sprintf(format, args...)
	c.refresh()
}

func (c *controller) refresh() {
	p := c.project()
	if c.h != nil {
		c.h.Preview(p, p.Compose(c.playhead), c.playing)
	}
	c.changed()
}

func (c *controller) apply(cmd func(timeline.Project) (timeline.Project, error)) bool {
	if err := c.ed.Apply(cmd); err != nil {
		c.notify("%s", friendly(err))
		return false
	}
	c.refresh()
	return true
}

func friendly(err error) string {
	switch {
	case errors.Is(err, timeline.ErrOverlap):
		return "That would overlap another clip."
	case errors.Is(err, timeline.ErrOutOfRange):
		return "Out of range."
	case errors.Is(err, timeline.ErrWrongTrack):
		return "That media does not fit this track."
	}
	return err.Error()
}

// ImportAssets registers picked files and appends each to its track's end.
func (c *controller) ImportAssets(list []importedAsset) {
	added := 0
	for _, a := range list {
		var id string
		ok := c.apply(func(p timeline.Project) (timeline.Project, error) {
			q, nid, err := p.AddAsset(timeline.Asset{Name: a.Name, Kind: timeline.AssetKind(a.Kind),
				Duration: timeline.Ms(a.Duration), Width: a.Width, Height: a.Height})
			id = nid
			return q, err
		})
		if !ok {
			continue
		}
		if c.h != nil {
			c.h.BindAsset(id, a.Key)
		}
		track := timeline.TrackVideo
		if a.Kind == string(timeline.AssetAudio) {
			track = timeline.TrackAudio
		}
		c.apply(func(p timeline.Project) (timeline.Project, error) {
			tr, _ := p.Track(track)
			var end timeline.Ms
			for _, cl := range tr.Clips {
				end = max(end, cl.End())
			}
			q, cid, err := p.AddClip(track, id, end)
			if err == nil {
				c.selected = cid
			}
			return q, err
		})
		added++
	}
	if len(list) > 0 && c.ed.Project().Width > 0 {
		c.notify("Added %d file(s).", added)
	}
}

// AddToTimeline places an asset on the track it belongs to at the playhead
// (or the end of the track if the playhead is inside a clip).
func (c *controller) AddToTimeline(assetID string, track timeline.TrackKind) {
	c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, cid, err := p.AddClip(track, assetID, c.playhead)
		if err == nil {
			c.selected = cid
		}
		return q, err
	})
}

// Seek moves the playhead.
func (c *controller) Seek(t timeline.Ms) {
	c.playhead = max(0, min(t, c.project().Duration()))
	c.refresh()
}

// Select chooses a clip ("" clears).
func (c *controller) Select(id string) { c.selected = id; c.refresh() }

// SplitAtPlayhead cuts the selected clip, or the clip under the playhead.
func (c *controller) SplitAtPlayhead() {
	id := c.selected
	if _, cl, ok := c.ed.Project().FindClip(id); !ok || c.playhead <= cl.Start || c.playhead >= cl.End() {
		id = ""
		for _, tr := range c.ed.Project().Tracks {
			for _, cl := range tr.Clips {
				if id == "" && c.playhead > cl.Start && c.playhead < cl.End() && tr.Kind != timeline.TrackText {
					id = cl.ID
				}
			}
		}
	}
	if id == "" {
		c.notify("Put the playhead inside a clip to split it.")
		return
	}
	c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, right, err := p.SplitClip(id, c.playhead)
		if err == nil {
			c.selected = right
		}
		return q, err
	})
}

// DeleteSelected removes the selected clip.
func (c *controller) DeleteSelected() {
	if c.selected == "" {
		return
	}
	id := c.selected
	if c.apply(func(p timeline.Project) (timeline.Project, error) { return p.DeleteClip(id) }) {
		c.selected = ""
		c.refresh()
	}
}

// Undo and Redo step through history.
func (c *controller) Undo() {
	if c.ed.Undo() {
		c.afterHistory()
	}
}

// Redo re-applies an undone change.
func (c *controller) Redo() {
	if c.ed.Redo() {
		c.afterHistory()
	}
}

func (c *controller) afterHistory() {
	if _, _, ok := c.ed.Project().FindClip(c.selected); !ok {
		c.selected = ""
	}
	c.playhead = min(c.playhead, c.ed.Project().Duration())
	c.refresh()
}

// SetVolume and SetMute adjust a track without flooding history.
func (c *controller) SetVolume(k timeline.TrackKind, v float64) {
	if err := c.ed.Tweak(func(p timeline.Project) (timeline.Project, error) { return p.SetVolume(k, v) }); err == nil {
		c.refresh()
	}
}

// SetMute mutes or unmutes a track.
func (c *controller) SetMute(k timeline.TrackKind, m bool) {
	c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetMute(k, m) })
}

// AddText adds an overlay at the playhead.
func (c *controller) AddText(text string, fadeIn, fadeOut timeline.Ms) {
	if text == "" {
		c.notify("Type some text first.")
		return
	}
	c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, id, err := p.AddText(c.playhead, 3000, timeline.Overlay{Text: text, FadeIn: fadeIn, FadeOut: fadeOut})
		if err == nil {
			c.selected = id
		}
		return q, err
	})
}

// UpdateSelectedText changes the text and fades of the selected overlay.
func (c *controller) UpdateSelectedText(text string, fadeIn, fadeOut timeline.Ms) {
	id := c.selected
	k, cl, ok := c.ed.Project().FindClip(id)
	if !ok || k != timeline.TrackText {
		c.notify("Select a text clip first.")
		return
	}
	o := *cl.Overlay
	o.Text, o.FadeIn, o.FadeOut = text, min(fadeIn, cl.Duration), min(fadeOut, cl.Duration-min(fadeIn, cl.Duration))
	c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetOverlay(id, o) })
}

// SaveJSON returns the project file contents.
func (c *controller) SaveJSON() ([]byte, error) { return timeline.Save(c.ed.Project()) }

// LoadProject replaces the project with a saved one.
func (c *controller) LoadProject(data []byte) error {
	p, err := timeline.Load(data)
	if err != nil {
		c.notify("Could not open the project: %v", err)
		return err
	}
	if c.playing {
		c.pause()
	}
	c.drag, c.scrub = nil, false
	c.ed.Replace(p)
	c.selected, c.playhead = "", 0
	c.notify("Project %q loaded. Re-add its media files to preview them.", p.Name)
	return nil
}

// ---- pointer interaction on the timeline ----

// PointerDown starts whatever the press at (x, y) means.
func (c *controller) PointerDown(x, y float32) {
	p := c.ed.Project()
	h := c.geo.hitTest(p, x, y)
	switch h.Kind {
	case hitRuler, hitLane, hitNone:
		if h.Kind == hitLane {
			c.selected = ""
		}
		if x >= headerW {
			c.scrub = true
			c.Seek(h.T)
		}
	case hitClip, hitHead, hitTail:
		c.selected = h.Clip
		_, cl, _ := p.FindClip(h.Clip)
		c.drag = &dragState{kind: h.Kind, clip: h.Clip, x0: x, start: cl.Start, cur: p}
		c.refresh()
	}
}

// PointerMove continues a drag, or scrubs when the press began on the ruler.
func (c *controller) PointerMove(x, y float32) {
	if c.scrub {
		c.Seek(c.geo.t(x))
		return
	}
	d := c.drag
	if d == nil {
		return
	}
	base := c.ed.Project()
	delta := c.snapDelta(base, d, timeline.Ms(float64(x-d.x0)*1000/float64(c.geo.PxPerSec)))
	if q, err := c.dragCommand(base, d, delta); err == nil {
		d.cur = q
		c.refresh()
	}
}

func (c *controller) dragCommand(base timeline.Project, d *dragState, delta timeline.Ms) (timeline.Project, error) {
	switch d.kind {
	case hitHead:
		return base.TrimClip(d.clip, timeline.Head, delta)
	case hitTail:
		return base.TrimClip(d.clip, timeline.Tail, delta)
	}
	return base.MoveClip(d.clip, max(0, d.start+delta))
}

// snapDelta pulls a moving edge to the playhead or another clip's edge when
// it comes within snapPx. A moved clip has two moving edges, its start and end.
func (c *controller) snapDelta(p timeline.Project, d *dragState, delta timeline.Ms) timeline.Ms {
	_, cl, ok := p.FindClip(d.clip)
	if !ok {
		return delta
	}
	reach := timeline.Ms(float64(snapPx) * 1000 / float64(c.geo.PxPerSec))
	var edges []timeline.Ms
	switch d.kind {
	case hitTail:
		edges = []timeline.Ms{cl.End() + delta}
	case hitHead:
		edges = []timeline.Ms{cl.Start + delta}
	default:
		edges = []timeline.Ms{cl.Start + delta, cl.End() + delta}
	}
	targets := []timeline.Ms{c.playhead}
	for _, tr := range p.Tracks {
		for _, o := range tr.Clips {
			if o.ID != d.clip {
				targets = append(targets, o.Start, o.End())
			}
		}
	}
	best, bestDist := delta, reach+1
	for _, e := range edges {
		for _, t := range targets {
			if dist := abs(e - t); dist <= reach && dist < bestDist {
				best, bestDist = delta+(t-e), dist
			}
		}
	}
	return best
}

func abs(m timeline.Ms) timeline.Ms {
	if m < 0 {
		return -m
	}
	return m
}

// PointerUp commits a drag as one undoable change.
func (c *controller) PointerUp() {
	c.scrub = false
	d := c.drag
	if d == nil {
		return
	}
	c.drag = nil
	final := d.cur
	if sameClips(final, c.ed.Project()) {
		c.refresh()
		return
	}
	_ = c.ed.Apply(func(timeline.Project) (timeline.Project, error) { return final, nil })
	c.refresh()
}

func sameClips(a, b timeline.Project) bool {
	for i := range a.Tracks {
		if len(a.Tracks[i].Clips) != len(b.Tracks[i].Clips) {
			return false
		}
		for j, cl := range a.Tracks[i].Clips {
			o := b.Tracks[i].Clips[j]
			if cl.ID != o.ID || cl.Start != o.Start || cl.In != o.In || cl.Duration != o.Duration {
				return false
			}
		}
	}
	return true
}

// Zoom changes the timeline scale, keeping it within sane bounds.
func (c *controller) Zoom(factor float32) {
	c.geo.PxPerSec = max(8, min(600, c.geo.PxPerSec*factor))
	c.refresh()
}

// ---- transport ----

// TogglePlay starts or pauses playback; at the end it restarts from 0.
func (c *controller) TogglePlay() {
	if c.playing {
		c.pause()
		return
	}
	if c.project().Duration() == 0 {
		c.notify("Add a clip to play.")
		return
	}
	if c.playhead >= c.project().Duration() {
		c.playhead = 0
	}
	c.playing = true
	c.mu.Lock()
	c.stop = make(chan struct{})
	stop := c.stop
	c.mu.Unlock()
	c.refresh()
	go func() {
		tk := time.NewTicker(33 * time.Millisecond)
		defer tk.Stop()
		last := time.Now()
		for {
			select {
			case <-stop:
				return
			case now := <-tk.C:
				dt := timeline.Ms(now.Sub(last).Milliseconds())
				last = last.Add(time.Duration(dt) * time.Millisecond)
				c.runOnMain(func() { c.Tick(dt) })
			}
		}
	}()
}

// Tick advances the playhead by dt while playing and stops at the end.
func (c *controller) Tick(dt timeline.Ms) {
	if !c.playing {
		return
	}
	end := c.project().Duration()
	c.playhead += dt
	if c.playhead >= end {
		c.playhead = end
		c.pause()
		return
	}
	c.refresh()
}

func (c *controller) pause() {
	c.mu.Lock()
	if c.stop != nil {
		close(c.stop)
		c.stop = nil
	}
	c.mu.Unlock()
	c.playing = false
	c.refresh()
}

// Export hands the project to the host.
func (c *controller) Export() {
	p := c.ed.Project()
	if p.Duration() == 0 {
		c.notify("Nothing to export yet.")
		return
	}
	if msg := c.h.Capabilities(); msg != "" {
		c.notify("%s", msg)
		return
	}
	c.notify("Exporting…")
	c.h.Export(p)
}
