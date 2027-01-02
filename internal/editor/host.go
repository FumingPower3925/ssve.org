package editor

import (
	"time"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// Host is what the editor needs from the platform around it: the browser
// page, or a desktop window. The editor calls it on its own goroutine, and a
// host must not call the Controller back before the call returns: what it
// has to report comes later, as its own event.
type Host interface {
	// Present shows a picture in the preview and, while it plays, makes its
	// sound heard. A picture that is being scrubbed is shown in silence.
	Present(Picture)
	// PlacePreview says where in the window the preview is, in window units.
	PlacePreview(x, y, w, h float32)
	// Bind says that the media the host holds under key is that of an asset.
	// A host that can read the file tells what it finds in it, later, with
	// Controller.SetWaveform and Controller.SetThumb.
	Bind(assetID, key string)
	// Reset drops every binding and the media behind it: another project
	// was opened, whose assets know nothing of these files.
	Reset()
	// PickMedia asks the user for media files, which come back through
	// Controller.ImportAssets.
	PickMedia() error
	// PickSubtitles asks the user for a subtitle file (.srt or .vtt), which
	// comes back through Controller.ImportSubtitles.
	PickSubtitles() error
	// Transcribe asks the host to recognize the speech in the sound of the
	// film, on the device, and to say in which language: lang is the
	// language of the editor, which the host may offer as the default. The
	// host answers later, through Controller.ImportWords. A host that cannot
	// answers at once with why.
	Transcribe(lang string) error
	// PickProject asks the user for a project file, which comes back through
	// Controller.LoadProject.
	PickProject() error
	// SaveFile hands the user a file to keep.
	SaveFile(name, mime string, data []byte) error
	// Export starts making the film. The host drives it from there, through
	// Controller.ExportBegin, the session it returns, and ExportEnd.
	Export() error
	// Snapshot saves the frame under the playhead as a PNG image, at the
	// size of the film, for the user to keep. A host that cannot answers
	// with why.
	Snapshot() error
	// Status shows a message where the host has a place for one.
	Status(msg string)
	// Toolbar says which commands would do something now, for a host that
	// has buttons for them. It is told when that changes, and only then.
	Toolbar(Toolbar)
	// Help shows the keyboard shortcuts, and reports whether the host has
	// a list of them to show.
	Help() bool
	// RecordVoice starts recording the microphone (on) or stops it, as a
	// voice-over. The host reports how it goes later, through
	// Controller.SetVoice (recording, and for how long), Controller.VoiceFailed
	// and, when it stops, Controller.ImportVoice with the file it made. A host
	// with no microphone answers with why.
	RecordVoice(on bool) error
	// MeasurePeak asks for the loudest sample, of 1, in the span of the
	// sound of an asset that a clip plays from in. The host answers later,
	// through Controller.SetPeak.
	MeasurePeak(clipID, assetID string, in, span timeline.Us) error
	// ProjectChanged tells the host that the project was edited, so a host
	// that keeps a local autosave can persist it.
	ProjectChanged()
}

// NamedTranscriber is a Host that tells a language an agent named, to be
// offered as it is, from the one the editor speaks, which is only what to
// offer when the user has chosen none: it is asked in place of Transcribe.
type NamedTranscriber interface {
	TranscribeNamed(lang string) error
}

// Picture is what the preview shows: one frame of a project of a size.
type Picture struct {
	Width   int            `json:"width"`
	Height  int            `json:"height"`
	Frame   timeline.Frame `json:"frame"`
	Playing bool           `json:"playing"`
	// Scrubbing says that the playhead is being dragged along the film:
	// the frames follow it, and nothing sounds until it is let go, when a
	// film that was playing plays on from there.
	Scrubbing bool `json:"scrubbing"`
	// Empty says that the film has no clip yet: there is nothing to show,
	// and the view says what to do about it in the preview's place.
	Empty bool `json:"empty"`
}

// Toolbar is which commands would do something now: what a host shows as
// available on the buttons it has for them. Cutting and deleting are not
// among them: they are done on the timeline, where the editor draws their
// buttons itself.
type Toolbar struct {
	CanUndo bool `json:"canUndo"`
	CanRedo bool `json:"canRedo"`
}

// Media is a file the host holds and offers to the project.
type Media struct {
	// Key is the host's name for the file, given back in Host.Bind.
	Key      string             `json:"key"`
	Name     string             `json:"name"`
	Kind     timeline.AssetKind `json:"kind"`
	Duration timeline.Us        `json:"duration"`
	Width    int                `json:"width"`
	Height   int                `json:"height"`
	Size     int64              `json:"size"`
	Hash     string             `json:"hash"`
	// Channels is how many channels the sound of a sound file has, 0 when
	// the host did not find out: it helps to tell music from a voice.
	Channels int `json:"channels,omitzero"`
}

// Imported is what became of one offered file: the asset it is now, or why
// it was not taken.
type Imported struct {
	Key   string `json:"key"`
	ID    string `json:"id"`
	Error string `json:"error"`
}

// Clock drives playback.
type Clock interface {
	// Start has tick called about thirty times a second, on the editor's
	// goroutine, with the time that passed since the call before (or since
	// Start), until the function it returns is called.
	Start(tick func(elapsed timeline.Us)) (stop func())
}

// ticker is the real Clock.
type ticker struct {
	every time.Duration
	run   func(func())
}

// NewTicker returns a Clock that ticks every interval of real time. The
// ticks are made on a goroutine of its own and handed to run, which must
// call them on the goroutine the editor runs on, one at a time.
func NewTicker(every time.Duration, run func(func())) Clock {
	return ticker{every: every, run: run}
}

func (t ticker) Start(tick func(timeline.Us)) (stop func()) {
	done := make(chan struct{})
	go func() {
		tk := time.NewTicker(t.every)
		defer tk.Stop()
		last := time.Now()
		for {
			select {
			case <-done:
				return
			case now := <-tk.C:
				elapsed := timeline.Us(now.Sub(last).Microseconds())
				last = now
				t.run(func() {
					select {
					case <-done: // stopped while this tick waited its turn
					default:
						tick(elapsed)
					}
				})
			}
		}
	}()
	return func() { close(done) }
}
