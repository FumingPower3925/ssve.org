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
	"maps"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/export"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/subtitles"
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
	ChangedList                         // the pictures and waveforms of the media, and which of it the list shows
	ChangedTools                        // the tool in hand, and whether edges snap
	ChangedLanguage                     // the language everything is said in
)

// Defaults of a text overlay or caption added from the toolbar.
const (
	DefaultText        = "Your title"
	DefaultFade        = 500 * timeline.Millisecond
	DefaultTextSpan    = 3 * timeline.Second
	DefaultCaption     = "New caption"
	DefaultCaptionSpan = 2 * timeline.Second
)

// Tool is what a press on a clip of the timeline does.
type Tool int

// The tools.
const (
	ToolSelect Tool = iota // takes hold of the clip: to move it, trim it, or draw out a fade
	ToolBlade              // cuts the clip in two where it is pressed
)

// Controller is the editor's state and behaviour.
type Controller struct {
	host  Host
	clock Clock
	ed    *timeline.Editor
	lang  i18n.Lang

	geo      Geometry
	viewW    float32 // how wide the view draws the timeline, 0 before it said
	selected string
	playhead timeline.Us
	status   string

	tool    Tool
	snapOff bool // edges do not snap

	// recording is set while a voice-over is recorded; voiceAt is the
	// playhead it began at, where its clip goes, and voiceFor how long it
	// has lasted.
	recording bool
	voiceAt   timeline.Us
	voiceFor  timeline.Us

	playing bool
	stop    func() // stops the clock while playing

	drag  *drag
	scrub bool // a press on the ruler or beside the clips is moving the playhead
	// ov is a press on the overview that goes on; guides says that the
	// monitor shows its guides.
	ov     *overviewDrag
	guides bool

	// extras holds what the host found in the files of the assets: their
	// waveforms and the small pictures of them. filter and query are which
	// of the media the list shows.
	extras map[string]*Extra
	filter MediaFilter
	query  string
	// places is where the view drew what a test or the page may want to
	// point at, by name.
	places map[string]Rect

	// bound holds the assets whose files the host has. A project that was
	// just opened has none: its media must be added again.
	bound map[string]bool
	// saved is the revision of the project that was last saved or opened.
	saved uint64
	// notifiedRev is the revision last reported to Host.ProjectChanged.
	notifiedRev uint64

	session  *export.Session // the export under way, if any
	sessions int             // how many were begun, to name the next

	// agentRevs holds the revisions of the project an AI agent made (see
	// AgentCall), so that the agent may take back its own changes and only
	// those.
	agentRevs map[uint64]bool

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
	c := &Controller{host: h, clock: clock, ed: timeline.NewEditor(p), lang: i18n.EN, geo: Geometry{PxPerSec: DefaultZoom},
		bound: map[string]bool{}, extras: map[string]*Extra{}, places: map[string]Rect{}}
	c.saved = c.ed.Revision()
	c.notifiedRev = c.saved
	return c
}

// OnChange has fn called after every change, with what changed. There is
// one listener: the view.
func (c *Controller) OnChange(fn func(Change)) { c.listener = fn }

// ---- language ----

// Language is the language the editor speaks.
func (c *Controller) Language() i18n.Lang { return c.lang }

// SetLanguage has the editor say everything in another language from now
// on, and say so if announce is set: someone chose it, it was not found to
// be the language of the system as the editor started. The project is not
// touched: only what is written around it changes.
func (c *Controller) SetLanguage(l i18n.Lang, announce bool) {
	defer c.flush()
	if !l.Valid() || l == c.lang {
		return
	}
	c.lang = l
	c.touch(ChangedLanguage)
	if announce {
		c.say("Language: %s.", l.Name())
	}
}

// T is a sentence of the editor in its language, with its places filled in.
func (c *Controller) T(key string, args ...any) string {
	return i18n.App.Sprintf(c.lang, key, args...)
}

// Length renders a length of time as FormatLength does, with the decimal
// mark of the editor's language.
func (c *Controller) Length(d timeline.Us) string {
	return strings.Replace(FormatLength(d), ".", i18n.Decimal(c.lang), 1)
}

// ---- tools ----

// Tool is the tool in hand.
func (c *Controller) Tool() Tool { return c.tool }

// SetTool takes another tool in hand. What was being dragged is dropped.
func (c *Controller) SetTool(t Tool) {
	defer c.flush()
	if t != ToolSelect && t != ToolBlade || t == c.tool {
		return
	}
	c.endScrub()
	c.dropDrag()
	c.tool = t
	c.touch(ChangedTools)
	if t == ToolBlade {
		c.say("Blade: click a clip to cut it there. Press V for the selection tool.")
	} else {
		c.say("Selection tool: drag a clip to move it, an end to trim it, a corner to fade it.")
	}
}

// Snap reports whether a dragged edge, and the blade, snap to the playhead
// and to the edges of other clips.
func (c *Controller) Snap() bool { return !c.snapOff }

// ToggleSnap turns snapping on or off.
func (c *Controller) ToggleSnap() {
	defer c.flush()
	c.snapOff = !c.snapOff
	c.touch(ChangedTools)
	if c.snapOff {
		c.say("Snapping is off.")
	} else {
		c.say("Snapping is on.")
	}
}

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
	return Toolbar{CanUndo: free && c.CanUndo(), CanRedo: free && c.CanRedo()}
}

// Revision identifies the project as it is now among all the editor has held
// (see timeline.Editor.Revision): a tool that reads the project and later
// edits it can tell whether somebody changed it in between.
func (c *Controller) Revision() uint64 { return c.ed.Revision() }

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
	// Revision is Controller.Revision: it changes with every change of the
	// project, and comes back with undo and redo.
	Revision  uint64 `json:"revision"`
	Dirty     bool   `json:"dirty"`
	Exporting bool   `json:"exporting"`
	// Recording says that a voice-over is being recorded, for VoiceSeconds.
	Recording    bool        `json:"recording"`
	VoiceSeconds float64     `json:"voiceSeconds"`
	Playing      bool        `json:"playing"`
	CanUndo      bool        `json:"canUndo"`
	CanRedo      bool        `json:"canRedo"`
	CanSplit     bool        `json:"canSplit"`
	CanDelete    bool        `json:"canDelete"`
	Playhead     timeline.Us `json:"playhead"`
	Duration     timeline.Us `json:"duration"`
	Selected     string      `json:"selected"`
	Assets       int         `json:"assets"`
	Clips        int         `json:"clips"`
	Captions     int         `json:"captions"`
	// Width and Height are the size of the film, in pixels, and FPS how
	// many frames of it show in a second.
	Width  int     `json:"width"`
	Height int     `json:"height"`
	FPS    float64 `json:"fps"`
	// Missing names the files that clips use and the host does not have.
	Missing []string `json:"missing"`
	Status  string   `json:"status"`
	// Language is the language the editor speaks; Tool the tool in hand,
	// "select" or "blade"; Snap whether edges snap.
	Language string `json:"language"`
	Tool     string `json:"tool"`
	Snap     bool   `json:"snap"`
	// Zoom is how many window units a second of the timeline takes, and
	// Scroll the time at the left edge of its lanes.
	Zoom   float32     `json:"zoom"`
	Scroll timeline.Us `json:"scroll"`
	// Tracks are the lanes of the timeline, top to bottom, with their clips.
	Tracks []TrackState `json:"tracks"`
	// Listed is how many media files the list shows, Pictures how many
	// have a small picture and Waveforms how many a waveform.
	Listed    int `json:"listed"`
	Pictures  int `json:"pictures"`
	Waveforms int `json:"waveforms"`
	// Places is where the view drew the parts of itself that have a name,
	// in window units: "timeline", the buttons of its rail ("select",
	// "blade", "snap", "delete", "add-video", "add-audio"), and of the media
	// list its "search", its "filter-all" and the like, and for each file
	// listed its card ("card:a1") and the buttons that add it to a track
	// ("add:a1:video").
	Places map[string]Rect `json:"places"`
}

// TrackState is a lane of the timeline as State tells it.
type TrackState struct {
	ID     string          `json:"id"`
	Kind   string          `json:"kind"`
	Label  string          `json:"label"`
	Muted  bool            `json:"muted"`
	Solo   bool            `json:"solo"`
	Volume float64         `json:"volume"`
	Clips  []timeline.Clip `json:"clips"`
}

// State summarizes the editor.
func (c *Controller) State() State {
	p := c.ed.Project()
	s := State{
		Revision: c.ed.Revision(), Dirty: c.Dirty(), Exporting: c.Exporting(), Recording: c.recording, VoiceSeconds: float64(c.voiceFor) / float64(timeline.Second), Playing: c.playing, CanUndo: c.CanUndo(), CanRedo: c.CanRedo(),
		CanSplit: c.CanSplit(), CanDelete: c.CanDelete(),
		Playhead: c.playhead, Duration: p.Duration(), Selected: c.selected,
		Assets: len(p.Assets), Clips: p.ClipCount(), Captions: c.CaptionCount(), Width: p.Width, Height: p.Height, Missing: []string{}, Status: c.status,
		Language: string(c.lang), Tool: "select", Snap: c.Snap(), Zoom: c.geo.PxPerSec, Scroll: c.geo.Scroll,
		Tracks: []TrackState{}, Listed: len(c.Listed()), Places: map[string]Rect{},
	}
	if c.tool == ToolBlade {
		s.Tool = "blade"
	}
	if p.FPSDen > 0 {
		s.FPS = float64(p.FPSNum) / float64(p.FPSDen)
	}
	for _, a := range c.Missing() {
		s.Missing = append(s.Missing, a.Name)
	}
	for _, t := range p.Tracks {
		s.Tracks = append(s.Tracks, TrackState{ID: t.ID, Kind: string(t.Kind), Label: c.TrackLabel(p, t.ID), Muted: t.Muted, Solo: t.Solo, Volume: t.Volume, Clips: t.Clips})
	}
	for _, a := range p.Assets {
		if x := c.extras[a.ID]; x != nil {
			if x.Picture != nil {
				s.Pictures++
			}
			if len(x.Peaks) > 0 {
				s.Waveforms++
			}
		}
	}
	maps.Copy(s.Places, c.places)
	return s
}

// Rect is a place in the window, in window units.
type Rect struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
	W float32 `json:"w"`
	H float32 `json:"h"`
}

// Place notes where the view drew a part of itself that has a name. State
// tells it on: a test, or the page, can point at the timeline, at a button
// of its rail or at a card of the media list without knowing how the window
// is laid out.
func (c *Controller) Place(name string, r Rect) { c.places[name] = r }

// Unplace forgets the place of a part the view no longer draws.
func (c *Controller) Unplace(name string) { delete(c.places, name) }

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
	if what&(ChangedProject|ChangedTransport) != 0 {
		if now := c.Toolbar(); now != c.toolbar {
			c.toolbar = now
			c.host.Toolbar(now)
		}
	}
	if what&ChangedProject != 0 && c.drag == nil {
		if rev := c.ed.Revision(); rev != c.notifiedRev {
			c.notifiedRev = rev
			c.host.ProjectChanged()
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
	c.host.Present(Picture{Width: p.Width, Height: p.Height, Frame: c.comp.Frame(at), Playing: c.playing && !c.scrub,
		Scrubbing: c.scrub, Empty: p.Duration() == 0})
}

// PlacePreview tells the host where the view drew the preview's place.
func (c *Controller) PlacePreview(x, y, w, h float32) { c.host.PlacePreview(x, y, w, h) }

// Say shows a message to the user, as it is: the page says its own in the
// language it speaks.
func (c *Controller) Say(msg string) {
	c.tell(msg)
	c.flush()
}

// tell shows a message as it is.
func (c *Controller) tell(msg string) {
	c.status = msg
	c.host.Status(msg)
	c.touch(ChangedStatus)
}

// say shows a sentence of the editor in its language, with its places
// filled in.
func (c *Controller) say(key string, args ...any) { c.tell(c.T(key, args...)) }

// friendly turns an error of the timeline into a sentence for the user.
func (c *Controller) friendly(err error) string {
	switch {
	case errors.Is(err, timeline.ErrOverlap):
		return c.T("That would overlap another clip.")
	case errors.Is(err, timeline.ErrLastTrack):
		return c.T("A project keeps one video track and one text track.")
	case errors.Is(err, timeline.ErrWrongTrack):
		return c.T("That media does not fit this track.")
	case errors.Is(err, timeline.ErrTooMany):
		return c.T("The project is full: it cannot hold more of these.")
	case errors.Is(err, timeline.ErrOutOfRange):
		return c.T("That is too short, too long or out of range.")
	case errors.Is(err, timeline.ErrNotFound):
		return c.T("That is no longer in the project.")
	}
	return c.T("That did not work: %s.", err.Error())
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
		c.tell(c.friendly(err))
		return false
	}
	c.touch(ChangedProject)
	return true
}

// ---- commands by name ----

// The names Command takes.
const (
	CmdPlay            = "play"             // play, or pause
	CmdSplit           = "split"            // cut the clip under the playhead
	CmdDelete          = "delete"           // remove the selected clip
	CmdUndo            = "undo"             //
	CmdRedo            = "redo"             //
	CmdAddText         = "text"             // add a text overlay at the playhead
	CmdAddCaption      = "caption"          // add a caption at the playhead on the Captions track
	CmdOpen            = "open"             // add media files
	CmdSave            = "save"             // save the project file
	CmdLoad            = "load"             // open a project file
	CmdExport          = "export"           // make the film, a sound file or a GIF
	CmdSnapshot        = "snapshot"         // save the frame under the playhead as a PNG
	CmdZoomIn          = "zoomin"           //
	CmdZoomOut         = "zoomout"          //
	CmdFit             = "fit"              // zoom so that the whole film shows
	CmdStart           = "start"            // go to the start of the film
	CmdEnd             = "end"              // go to its end
	CmdBack            = "back"             // go back one frame
	CmdForward         = "forward"          // go on one frame
	CmdHelp            = "help"             // show the keyboard shortcuts
	CmdSelect          = "select"           // take the selection tool
	CmdBlade           = "blade"            // take the blade
	CmdSnap            = "snap"             // turn snapping on or off
	CmdImportSubtitles = "import-subtitles" // import an .srt or .vtt file
	CmdAutoCaption     = "auto-caption"     // caption the speech of the film, on this device
	CmdExportSRT       = "export-srt"       // export captions as .srt
	CmdExportVTT       = "export-vtt"       // export captions as .vtt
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
		c.AddText(c.T(DefaultText), DefaultFade, DefaultFade)
	case CmdAddCaption:
		c.AddCaption()
	case CmdOpen:
		c.OpenMedia()
	case CmdSave:
		c.Save()
	case CmdLoad:
		c.OpenProject()
	case CmdExport:
		c.Export()
	case CmdSnapshot:
		c.Snapshot()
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
	case CmdSelect:
		c.SetTool(ToolSelect)
	case CmdBlade:
		c.SetTool(ToolBlade)
	case CmdSnap:
		c.ToggleSnap()
	case CmdImportSubtitles:
		c.OpenSubtitles()
	case CmdAutoCaption:
		c.AutoCaption()
	case CmdExportSRT:
		c.ExportSubtitles(subtitles.SRT)
	case CmdExportVTT:
		c.ExportSubtitles(subtitles.VTT)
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
			if !tr.Kind.Overlay() && inside(cl) {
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
	target, ok := c.splitTarget()
	if !ok {
		c.say("Put the playhead inside a clip to split it.")
		return
	}
	c.split(target.ID, c.playhead)
}

// SplitAt cuts a clip in two at a time of the timeline, as the blade and
// the clip's menu do, and selects the part after the cut.
func (c *Controller) SplitAt(id string, at timeline.Us) {
	defer c.flush()
	if c.drag != nil || !c.editable() {
		return
	}
	c.split(id, at)
}

func (c *Controller) split(id string, at timeline.Us) bool {
	var right string
	err := c.ed.Apply(func(p timeline.Project) (timeline.Project, error) {
		q, r, err := p.SplitClip(id, at)
		right = r
		return q, err
	})
	switch {
	case errors.Is(err, timeline.ErrOutOfRange):
		c.say("Too close to the clip's edge: each part must last at least %s.", c.Length(timeline.MinClip))
	case err != nil:
		c.tell(c.friendly(err))
	default:
		c.touch(ChangedProject)
		c.selectClip(right)
		return true
	}
	return false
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
		c.tell(c.friendly(err))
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
	c.setMute(trackID, muted)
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
		c.tell(c.sentence(err))
		return
	}
	c.saved = c.ed.Revision()
	c.say("Project saved as %s. It holds the edit, not the media: keep your media files.", project.FileName)
}

// ProjectJSON returns the current project encoded in the project file format
// without marking it saved or ending a coalesced undo run.
func (c *Controller) ProjectJSON() ([]byte, error) {
	return project.Save(c.ed.Project())
}

// ProjectSummary describes a serialized project without opening it.
type ProjectSummary struct {
	Name     string      `json:"name"`
	Assets   int         `json:"assets"`
	Clips    int         `json:"clips"`
	Duration timeline.Us `json:"duration"`
}

// InspectProject validates a serialized project and summarizes it without
// changing the editor.
func InspectProject(data []byte) (ProjectSummary, error) {
	p, err := project.Load(data)
	if err != nil {
		return ProjectSummary{}, err
	}
	return ProjectSummary{
		Name:     p.Name,
		Assets:   len(p.Assets),
		Clips:    p.ClipCount(),
		Duration: p.Duration(),
	}, nil
}

// sentence shows an error as a sentence in the editor's language: those the
// editor knows by what they are, any other by what it says.
func (c *Controller) sentence(err error) string {
	// What stands in brackets after an error of a project file says where
	// in the file the trouble is: it is kept, as it is.
	detail := ""
	if s := err.Error(); strings.HasSuffix(s, ")") {
		if i := strings.Index(s, ". ("); i >= 0 {
			detail = s[i+1:]
		}
	}
	for _, known := range []error{project.ErrLegacy, project.ErrNewer, project.ErrNotProject, project.ErrTooLarge, project.ErrUnknown, project.ErrDamaged} {
		if errors.Is(err, known) {
			return c.T(known.Error()) + detail
		}
	}
	if errors.Is(err, export.ErrTooLong) {
		return c.T("A video can be at most four hours long.")
	}
	s := err.Error()
	if s == "" {
		return c.T("That did not work.")
	}
	s = c.T(s) // what a host says, where the catalog has it in this language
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
		c.tell(c.sentence(err))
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
		c.tell(c.sentence(err))
		return err
	}
	c.pause()
	c.endScrub()
	c.ed.Replace(p)
	c.saved = c.ed.Revision()
	c.selected, c.playhead, c.geo.Scroll = "", 0, 0
	clear(c.bound)
	clear(c.extras)
	c.host.Reset()
	c.touch(ChangedProject | ChangedPlayhead | ChangedSelection | ChangedView | ChangedMedia)
	c.fit(true)
	name := p.Name
	if name == "" {
		name = c.T("Untitled")
	}
	if n := len(p.UsedAssets()); n > 0 {
		c.say("Opened “%s”. Its %d media file(s) are not in the project file: add them again (Open media) to relink them.", name, n)
	} else {
		c.say("Opened “%s”.", name)
	}
	return nil
}

// RestoreProject replaces the project with a locally autosaved one. Unlike
// LoadProject, it leaves the project dirty until saved to a file, does not
// fire ProjectChanged for the restore itself, and emits no file-open status
// so the host can relink cached media first.
func (c *Controller) RestoreProject(data []byte) error {
	defer c.flush()
	if !c.editable() {
		return errors.New(c.status)
	}
	p, err := project.Load(data)
	if err != nil {
		return err
	}
	c.pause()
	c.endScrub()
	c.ed.Replace(p)
	c.notifiedRev = c.ed.Revision()
	c.selected, c.playhead, c.geo.Scroll = "", 0, 0
	clear(c.bound)
	clear(c.extras)
	c.host.Reset()
	c.touch(ChangedProject | ChangedPlayhead | ChangedSelection | ChangedView | ChangedMedia)
	c.fit(true)
	return nil
}

// RefuseProject explains why a file too large to be a project was not
// opened, from its first bytes and its size.
func (c *Controller) RefuseProject(head []byte, size int64) error {
	defer c.flush()
	err := project.Oversize(head, size)
	c.tell(c.sentence(err))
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
	return []Format{
		{"1080p 16:9", 1920, 1080},
		{"720p 16:9", 1280, 720},
		{"Vertical 9:16", 1080, 1920},
		{"Square 1:1", 1080, 1080},
		{"Portrait 4:5", 1080, 1350},
	}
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
			c.say("The video is now %s, %d × %d.", c.T(f.Name), width, height)
		}
		return
	}
	c.say("%d × %d is not a video size on offer.", width, height)
}

// ---- help ----

// Help shows the keyboard shortcuts: the list the host has of them or,
// where it has none, the main ones in the status line.
func (c *Controller) Help() {
	defer c.flush()
	if !c.host.Help() {
		c.say("Space plays. V selects, C cuts, N snaps. S splits, Delete removes. Shift+C adds a caption. Ctrl+Z undoes, Ctrl+Shift+Z redoes. Left and Right step a frame, with Shift a second. Home and End go to the ends. + and - zoom, F fits. Escape deselects.")
	}
}
