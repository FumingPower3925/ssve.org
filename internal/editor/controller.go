// Package editor is the video editor without its window: the project and its
// history, the playhead, the selection, what a press on the timeline means,
// which media files are at hand, and the export under way.
//
// It changes the project only through the commands of internal/timeline,
// draws nothing, and reaches the platform only through Host. It imports no
// interface toolkit and nothing of the browser, so the whole of it runs
// under an ordinary test. internal/editor/ui draws it; internal/platform
// provides the Host.
//
// A Controller is not safe for concurrent use: everything calls it on one
// goroutine, the one the interface runs on.
package editor

import (
	"errors"
	"fmt"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/export"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// Change says what about the editor changed, so that a view redraws no more
// than that.
type Change uint

// The things that change.
const (
	ChangedProject   Change = 1 << iota // tracks, clips, assets, and what can be undone
	ChangedPlayhead                     // where the playhead is
	ChangedSelection                    // which clip is selected
	ChangedStatus                       // the status message
	ChangedView                         // the timeline's zoom and scroll
	ChangedTransport                    // playing or not, exporting or not
	ChangedMedia                        // which assets have their files
)

// Defaults of a text overlay added from the toolbar.
const (
	DefaultText     = "Your title"
	DefaultFade     = 500 * timeline.Millisecond
	DefaultTextSpan = 3 * timeline.Second
)

// Controller is the editor's state and behaviour.
type Controller struct {
	host  Host
	clock Clock
	ed    *timeline.Editor

	geo      Geometry
	viewW    float32 // how wide the view draws the timeline, 0 before it said
	selected string
	playhead timeline.Us
	status   string

	playing bool
	stop    func() // stops the clock while playing

	drag  *drag
	scrub bool // a press on the ruler or beside the clips is moving the playhead

	// bound holds the assets whose files the host has. A project that was
	// just opened has none: its media must be added again.
	bound map[string]bool
	// saved is the revision of the project that was last saved or opened.
	saved uint64

	session  *export.Session // the export under way, if any
	sessions int             // how many were begun, to name the next

	comp     *timeline.Composer // of the project on show; nil when it changed
	pending  Change
	listener func(Change)
	toolbar  Toolbar // as the host was last told
}

// NewController returns an editor of p that shows itself through h and
// plays by clock. Neither may be nil: an editor always has a host.
func NewController(h Host, clock Clock, p timeline.Project) *Controller {
	if h == nil || clock == nil {
		panic("editor: NewController needs a Host and a Clock")
	}
	c := &Controller{host: h, clock: clock, ed: timeline.NewEditor(p), geo: Geometry{PxPerSec: DefaultZoom}, bound: map[string]bool{}}
	c.saved = c.ed.Revision()
	return c
}

// OnChange has fn called after every change, with what changed. There is
// one listener: the view.
func (c *Controller) OnChange(fn func(Change)) { c.listener = fn }

// ---- what a view reads ----

// Project is the project to show: while a clip is being dragged, the
// project as the drag would leave it.
func (c *Controller) Project() timeline.Project {
	if c.drag != nil {
		return c.drag.cur
	}
	return c.ed.Project()
}

// Playhead is the time the preview shows.
func (c *Controller) Playhead() timeline.Us { return c.playhead }

// Playing reports whether the film is playing.
func (c *Controller) Playing() bool { return c.playing }

// Selected is the ID of the selected clip, "" when there is none.
func (c *Controller) Selected() string { return c.selected }

// Status is the last message for the user.
func (c *Controller) Status() string { return c.status }

// Geometry is the timeline's zoom and scroll.
func (c *Controller) Geometry() Geometry { return c.geo }

// Dragging reports whether a clip is being moved or trimmed.
func (c *Controller) Dragging() bool { return c.drag != nil }

// Exporting reports whether an export is under way. The project cannot be
// changed until it ends.
func (c *Controller) Exporting() bool { return c.session != nil }

// CanUndo and CanRedo report whether there is a change to take back or to
// make again.
func (c *Controller) CanUndo() bool { return c.ed.CanUndo() }

// CanRedo reports whether an undone change can be made again.
func (c *Controller) CanRedo() bool { return c.ed.CanRedo() }

// CanSplit reports whether Split would cut a clip now: the playhead is
// inside one, far enough from both its ends.
func (c *Controller) CanSplit() bool {
	cl, ok := c.splitTarget()
	return ok && c.session == nil && c.playhead-cl.Start >= timeline.MinClip && cl.End()-c.playhead >= timeline.MinClip
}

// CanDelete reports whether there is a selected clip for Delete to remove.
func (c *Controller) CanDelete() bool { return c.session == nil && c.selected != "" }

// Toolbar is which commands would do something now. None does while an
// export runs.
func (c *Controller) Toolbar() Toolbar {
	free := c.session == nil
	return Toolbar{CanUndo: free && c.CanUndo(), CanRedo: free && c.CanRedo(), CanSplit: c.CanSplit(), CanDelete: c.CanDelete()}
}

// Dirty reports whether the project has changes that were not saved.
func (c *Controller) Dirty() bool { return c.ed.Revision() != c.saved }

// Bound reports whether the host has the file of an asset.
func (c *Controller) Bound(assetID string) bool { return c.bound[assetID] }

// Missing lists the assets that clips use and whose files the host does not
// have: they show black and play silence until they are added again.
func (c *Controller) Missing() []timeline.Asset {
	var out []timeline.Asset
	for _, a := range c.ed.Project().UsedAssets() {
		if !c.bound[a.ID] {
			out = append(out, a)
		}
	}
	return out
}

// State is a summary of the editor for the page around it.
type State struct {
	Dirty     bool        `json:"dirty"`
	Exporting bool        `json:"exporting"`
	Playing   bool        `json:"playing"`
	CanUndo   bool        `json:"canUndo"`
	CanRedo   bool        `json:"canRedo"`
	CanSplit  bool        `json:"canSplit"`
	CanDelete bool        `json:"canDelete"`
	Playhead  timeline.Us `json:"playhead"`
	Duration  timeline.Us `json:"duration"`
	Selected  string      `json:"selected"`
	Assets    int         `json:"assets"`
	Clips     int         `json:"clips"`
	// Width and Height are the size of the film, in pixels, and FPS how
	// many frames of it show in a second.
	Width  int     `json:"width"`
	Height int     `json:"height"`
	FPS    float64 `json:"fps"`
	// Missing names the files that clips use and the host does not have.
	Missing []string `json:"missing"`
	Status  string   `json:"status"`
}

// State summarizes the editor.
func (c *Controller) State() State {
	p := c.ed.Project()
	s := State{
		Dirty: c.Dirty(), Exporting: c.Exporting(), Playing: c.playing, CanUndo: c.CanUndo(), CanRedo: c.CanRedo(),
		CanSplit: c.CanSplit(), CanDelete: c.CanDelete(),
		Playhead: c.playhead, Duration: p.Duration(), Selected: c.selected,
		Assets: len(p.Assets), Clips: p.ClipCount(), Width: p.Width, Height: p.Height, Missing: []string{}, Status: c.status,
	}
	if p.FPSDen > 0 {
		s.FPS = float64(p.FPSNum) / float64(p.FPSDen)
	}
	for _, a := range c.Missing() {
		s.Missing = append(s.Missing, a.Name)
	}
	return s
}

// ---- changes and how they are told ----

// touch notes what changed; flush tells it.
func (c *Controller) touch(what Change) {
	c.pending |= what
	if what&ChangedProject != 0 {
		c.comp = nil
	}
}

// flush shows the preview if the picture may have changed, tells the host
// if other commands are available than were, and tells the listener what
// changed. Every method that changes something ends with it.
func (c *Controller) flush() {
	what := c.pending
	if what == 0 {
		return
	}
	c.pending = 0
	if what&(ChangedProject|ChangedPlayhead|ChangedTransport|ChangedMedia) != 0 {
		c.present()
	}
	if what&(ChangedProject|ChangedPlayhead|ChangedSelection|ChangedTransport) != 0 {
		if now := c.Toolbar(); now != c.toolbar {
			c.toolbar = now
			c.host.Toolbar(now)
		}
	}
	if c.listener != nil {
		c.listener(what)
	}
}

// present shows the frame at the playhead. At the very end of the film it
// shows the last frame, as an export does, not the black after it.
func (c *Controller) present() {
	p := c.Project()
	if c.comp == nil {
		c.comp = timeline.NewComposer(p)
	}
	at := max(0, min(c.playhead, p.Duration()-1))
	c.host.Present(Picture{Width: p.Width, Height: p.Height, Frame: c.comp.Frame(at), Playing: c.playing, Empty: p.Duration() == 0})
}

// PlacePreview tells the host where the view drew the preview's place.
func (c *Controller) PlacePreview(x, y, w, h float32) { c.host.PlacePreview(x, y, w, h) }

// Say shows a message to the user.
func (c *Controller) Say(msg string) {
	c.say(msg)
	c.flush()
}

func (c *Controller) say(msg string) {
	c.status = msg
	c.host.Status(msg)
	c.touch(ChangedStatus)
}

func (c *Controller) sayf(format string, args ...any) { c.say(fmt.Sprintf(format, args...)) }

// friendly turns an error of the timeline into a sentence for the user.
func friendly(err error) string {
	switch {
	case errors.Is(err, timeline.ErrOverlap):
		return "That would overlap another clip."
	case errors.Is(err, timeline.ErrWrongTrack):
		return "That media does not fit this track."
	case errors.Is(err, timeline.ErrTooMany):
		return "The project is full: it cannot hold more of these."
	case errors.Is(err, timeline.ErrOutOfRange):
		return "That is too short, too long or out of range."
	case errors.Is(err, timeline.ErrNotFound):
		return "That is no longer in the project."
	}
	return "That did not work: " + err.Error() + "."
}

// editable reports whether the project may change now, and says why not.
// Whatever was being dragged is dropped: the change comes from elsewhere.
func (c *Controller) editable() bool {
	if c.session != nil {
		c.say("An export is running. Wait for it, or cancel it, to keep editing.")
		return false
	}
	c.dropDrag()
	return true
}

// apply runs a command as one step of history, and says why if it fails.
func (c *Controller) apply(cmd timeline.Command) bool {
	if err := c.ed.Apply(cmd); err != nil {
		c.say(friendly(err))
		return false
	}
	c.touch(ChangedProject)
	return true
}

// ---- commands by name ----

// The names Command takes.
const (
	CmdPlay    = "play"    // play, or pause
	CmdSplit   = "split"   // cut the clip under the playhead
	CmdDelete  = "delete"  // remove the selected clip
	CmdUndo    = "undo"    //
	CmdRedo    = "redo"    //
	CmdAddText = "text"    // add a text overlay at the playhead
	CmdOpen    = "open"    // add media files
	CmdSave    = "save"    // save the project file
	CmdLoad    = "load"    // open a project file
	CmdExport  = "export"  // make the film
	CmdZoomIn  = "zoomin"  //
	CmdZoomOut = "zoomout" //
	CmdFit     = "fit"     // zoom so that the whole film shows
	CmdStart   = "start"   // go to the start of the film
	CmdEnd     = "end"     // go to its end
	CmdBack    = "back"    // go back one frame
	CmdForward = "forward" // go on one frame
	CmdHelp    = "help"    // show the keyboard shortcuts
)

// ErrCommand is returned by Command for a name it does not know.
var ErrCommand = errors.New("editor: unknown command")

// Command runs what a toolbar button or a menu asks for, by name.
func (c *Controller) Command(name string) error {
	switch name {
	case CmdPlay:
		c.TogglePlay()
	case CmdSplit:
		c.SplitAtPlayhead()
	case CmdDelete:
		c.DeleteSelected()
	case CmdUndo:
		c.Undo()
	case CmdRedo:
		c.Redo()
	case CmdAddText:
		c.AddText(DefaultText, DefaultFade, DefaultFade)
	case CmdOpen:
		c.OpenMedia()
	case CmdSave:
		c.Save()
	case CmdLoad:
		c.OpenProject()
	case CmdExport:
		c.Export()
	case CmdZoomIn:
		c.Zoom(1.25)
	case CmdZoomOut:
		c.Zoom(0.8)
	case CmdFit:
		c.Fit()
	case CmdStart:
		c.Home()
	case CmdEnd:
		c.End()
	case CmdBack:
		c.StepFrames(-1)
	case CmdForward:
		c.StepFrames(1)
	case CmdHelp:
		c.Help()
	default:
		return fmt.Errorf("%w: %q", ErrCommand, name)
	}
	return nil
}

// ---- playhead, selection, view ----

// Seek moves the playhead, keeping it inside the film.
func (c *Controller) Seek(t timeline.Us) {
	defer c.flush()
	c.seek(t)
}

func (c *Controller) seek(t timeline.Us) {
	t = max(0, min(t, c.Project().Duration()))
	if t != c.playhead {
		c.playhead = t
		c.touch(ChangedPlayhead)
	}
}

// Step moves the playhead by d, and the timeline with it if it must to
// keep it in sight.
func (c *Controller) Step(d timeline.Us) {
	defer c.flush()
	c.seek(c.playhead + d)
	c.reveal()
}

// StepFrames moves the playhead by n frames of the film, to the start of a
// frame: from the middle of one, a step back goes to its start.
func (c *Controller) StepFrames(n int) {
	defer c.flush()
	p := c.Project()
	f := p.FrameAt(c.playhead)
	if n < 0 && p.FrameTimeUs(f) < c.playhead {
		n++
	}
	c.seek(p.FrameTimeUs(max(0, f+int64(n))))
	c.reveal()
}

// Home moves the playhead to the start of the film.
func (c *Controller) Home() {
	defer c.flush()
	c.seek(0)
	c.reveal()
}

// End moves the playhead to the end of the film.
func (c *Controller) End() {
	defer c.flush()
	c.seek(c.Project().Duration())
	c.reveal()
}

// Select chooses a clip; "" chooses none.
func (c *Controller) Select(id string) {
	defer c.flush()
	c.selectClip(id)
}

func (c *Controller) selectClip(id string) {
	if id != c.selected {
		c.selected = id
		c.touch(ChangedSelection)
	}
}

// Zoom scales the timeline about the playhead, or about the middle of the
// view when the playhead is out of sight.
func (c *Controller) Zoom(factor float32) {
	x := max(HeaderW, c.geo.X(c.playhead))
	if c.lanes() > 0 && !c.visible(c.playhead) {
		x = HeaderW + c.lanes()/2
	}
	c.ZoomAt(factor, x)
}

// ZoomAt scales the timeline, keeping the time drawn at x where it is.
func (c *Controller) ZoomAt(factor, x float32) {
	defer c.flush()
	if !(factor > 0) { // also refuses NaN
		return
	}
	at := c.geo.T(x)
	c.geo.PxPerSec = max(MinZoom, min(MaxZoom, c.geo.PxPerSec*factor))
	c.scrollTo(at - c.geo.Span(x-HeaderW))
}

// ScrollBy moves the timeline by px window units.
func (c *Controller) ScrollBy(px float32) {
	defer c.flush()
	c.scrollTo(c.geo.Scroll + c.geo.Span(px))
}

// scrollTo sets the time at the left edge, between the start of the film
// and a little after its end.
func (c *Controller) scrollTo(t timeline.Us) {
	c.geo.Scroll = max(0, min(t, max(0, c.Project().Duration()+ScrollPast)))
	c.touch(ChangedView)
}

// ---- editing ----

// splitTarget is the clip that Split cuts: the selected clip, if the
// playhead is inside it, or else the first video or audio clip under the
// playhead.
func (c *Controller) splitTarget() (timeline.Clip, bool) {
	p, at := c.ed.Project(), c.playhead
	inside := func(cl timeline.Clip) bool { return at > cl.Start && at < cl.End() }
	if _, cl, ok := p.FindClip(c.selected); ok && inside(cl) {
		return cl, true
	}
	for _, tr := range p.Tracks {
		for _, cl := range tr.Clips {
			if tr.Kind != timeline.TrackText && inside(cl) {
				return cl, true
			}
		}
	}
	return timeline.Clip{}, false
}

// SplitAtPlayhead cuts in two the selected clip, if the playhead is inside
// it, or else the first video or audio clip under the playhead.
func (c *Controller) SplitAtPlayhead() {
	defer c.flush()
	if c.drag != nil || !c.editable() {
		return
	}
	at := c.playhead
	target, ok := c.splitTarget()
	if !ok {
		c.say("Put the playhead inside a clip to split it.")
		return
	}
	id := target.ID
	var right string
	err := c.ed.Apply(func(p timeline.Project) (timeline.Project, error) {
		q, r, err := p.SplitClip(id, at)
		right = r
		return q, err
	})
	switch {
	case errors.Is(err, timeline.ErrOutOfRange):
		c.sayf("Too close to the clip's edge: each part must last at least %s.", timeline.MinClip)
	case err != nil:
		c.say(friendly(err))
	default:
		c.touch(ChangedProject)
		c.selectClip(right)
	}
}

// DeleteSelected removes the selected clip.
func (c *Controller) DeleteSelected() {
	defer c.flush()
	if c.drag != nil || !c.editable() {
		return
	}
	id := c.selected
	if id == "" {
		c.say("Select a clip to delete it.")
		return
	}
	if c.apply(func(p timeline.Project) (timeline.Project, error) { return p.DeleteClip(id) }) {
		c.selectClip("")
		c.seek(c.playhead)
	}
}

// Undo takes the last change back.
func (c *Controller) Undo() {
	defer c.flush()
	if c.drag != nil || !c.editable() {
		return
	}
	if !c.ed.Undo() {
		c.say("Nothing to undo.")
		return
	}
	c.afterHistory()
}

// Redo makes again the change that was last taken back.
func (c *Controller) Redo() {
	defer c.flush()
	if c.drag != nil || !c.editable() {
		return
	}
	if !c.ed.Redo() {
		c.say("Nothing to redo.")
		return
	}
	c.afterHistory()
}

// afterHistory puts the selection and the playhead back inside a project
// that undo or redo brought back.
func (c *Controller) afterHistory() {
	c.touch(ChangedProject)
	if _, _, ok := c.ed.Project().FindClip(c.selected); !ok {
		c.selectClip("")
	}
	c.seek(c.playhead)
}

// SetVolume sets a track's volume. A run of calls for one track, as a
// slider makes while it is dragged, is one step of history: EndEdit ends it.
func (c *Controller) SetVolume(trackID string, v float64) {
	defer c.flush()
	if !c.editable() {
		return
	}
	err := c.ed.Coalesce("volume:"+trackID, func(p timeline.Project) (timeline.Project, error) { return p.SetVolume(trackID, v) })
	if err != nil {
		c.say(friendly(err))
		return
	}
	c.touch(ChangedProject)
}

// EndEdit ends a run of changes that make one step of history together:
// the slider was let go, the text field was left.
func (c *Controller) EndEdit() { c.ed.Seal() }

// SetMute mutes or unmutes a track.
func (c *Controller) SetMute(trackID string, muted bool) {
	defer c.flush()
	if !c.editable() {
		return
	}
	c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetMute(trackID, muted) })
}

// ---- project files ----

// Save hands the project file to the host.
func (c *Controller) Save() {
	defer c.flush()
	c.ed.Seal()
	data, err := project.Save(c.ed.Project())
	if err == nil {
		err = c.host.SaveFile(project.FileName, project.MIME, data)
	}
	if err != nil {
		c.say(sentence(err))
		return
	}
	c.saved = c.ed.Revision()
	c.sayf("Project saved as %s. It holds the edit, not the media: keep your media files.", project.FileName)
}

// sentence shows an error as a sentence: those of internal/project are
// written as such.
func sentence(err error) string {
	s := err.Error()
	if s == "" {
		return "That did not work."
	}
	if r := s[0]; r >= 'a' && r <= 'z' {
		s = string(r-'a'+'A') + s[1:]
	}
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, ")") {
		s += "."
	}
	return s
}

// OpenProject asks the host for a project file.
func (c *Controller) OpenProject() {
	defer c.flush()
	if !c.editable() {
		return
	}
	if err := c.host.PickProject(); err != nil {
		c.say(sentence(err))
	}
}

// LoadProject replaces the project with a saved one. The media is not in
// the file: every asset is missing until its file is added again.
func (c *Controller) LoadProject(data []byte) error {
	defer c.flush()
	if !c.editable() {
		return errors.New(c.status)
	}
	p, err := project.Load(data)
	if err != nil {
		c.say(err.Error())
		return err
	}
	c.pause()
	c.scrub = false
	c.ed.Replace(p)
	c.saved = c.ed.Revision()
	c.selected, c.playhead, c.geo.Scroll = "", 0, 0
	clear(c.bound)
	c.host.Reset()
	c.touch(ChangedProject | ChangedPlayhead | ChangedSelection | ChangedView | ChangedMedia)
	c.fit(true)
	name := p.Name
	if name == "" {
		name = "Untitled"
	}
	if n := len(p.UsedAssets()); n > 0 {
		c.sayf("Opened %q. Its %d media file(s) are not in the project file: add them again (Open media) to relink them.", name, n)
	} else {
		c.sayf("Opened %q.", name)
	}
	return nil
}

// RefuseProject explains why a file too large to be a project was not
// opened, from its first bytes and its size.
func (c *Controller) RefuseProject(head []byte, size int64) error {
	defer c.flush()
	err := project.Oversize(head, size)
	c.say(err.Error())
	return err
}

// ---- the size of the film ----

// Format is a size of film that the editor offers.
type Format struct {
	Name          string
	Width, Height int
}

// Formats lists the sizes of film on offer.
func Formats() []Format {
	return []Format{{"1080p 16:9", 1920, 1080}, {"720p 16:9", 1280, 720}, {"Vertical 9:16", 1080, 1920}, {"Square 1:1", 1080, 1080}}
}

// Format is which of Formats the film has, or -1 for another size, as a
// project file may ask for.
func (c *Controller) Format() int {
	p := c.Project()
	for i, f := range Formats() {
		if f.Width == p.Width && f.Height == p.Height {
			return i
		}
	}
	return -1
}

// SetFormat gives the film one of the sizes on offer. The preview takes
// its shape at once, and the export is made in it.
func (c *Controller) SetFormat(width, height int) {
	defer c.flush()
	if !c.editable() {
		return
	}
	if p := c.ed.Project(); p.Width == width && p.Height == height {
		return
	}
	for _, f := range Formats() {
		if f.Width != width || f.Height != height {
			continue
		}
		if c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetFrame(width, height) }) {
			c.sayf("The film is now %s, %d × %d.", f.Name, width, height)
		}
		return
	}
	c.sayf("%d × %d is not a size of film on offer.", width, height)
}

// ---- help ----

// Help shows the keyboard shortcuts: the list the host has of them or,
// where it has none, the main ones in the status line.
func (c *Controller) Help() {
	defer c.flush()
	if !c.host.Help() {
		c.say("Space plays. S splits, Delete removes. Ctrl+Z undoes, Ctrl+Shift+Z redoes. Left and Right step a frame, with Shift a second. Home and End go to the ends. + and - zoom, F fits. Escape deselects.")
	}
}
