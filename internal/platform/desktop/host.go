//go:build !(js && wasm)

// Package desktop is the editor's host in a desktop window. It has no
// media engine: the preview and the MP4 export are made with the browser's
// decoders and encoders (internal/platform/web). What it does is keep
// project files, so that the timeline can be worked on and tested natively.
package desktop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
	"github.com/egoist/mygo"
)

// What this host cannot do.
var (
	ErrNoMedia     = errors.New("media files can only be opened in the browser build of SSVE")
	ErrNoSubtitles = errors.New("subtitle files can only be opened in the browser build of SSVE")
	ErrNoSpeech    = errors.New("captioning speech needs the browser build of SSVE (it recognizes the speech on the device, in the page)")
	ErrNoVoice     = errors.New("voice-over recording needs the browser build of SSVE (it records from the microphone of the browser)")
	ErrNoPeak      = errors.New("normalizing needs the browser build of SSVE (it measures the decoded sound of the media)")
	ErrNoExport    = errors.New("MP4 export needs the browser build (WebCodecs): this desktop build edits and saves projects only")
	ErrNoSnapshot  = errors.New("saving a frame as a PNG needs the browser build of SSVE")
)

// Host is a desktop window with no page around it.
type Host struct {
	c *editor.Controller
	// dir is where project files are read and written.
	dir string
	// post runs a function later, on the goroutine the editor runs on.
	post func(func())
	// env reads a variable of the environment.
	env func(string) string
}

var _ editor.Host = (*Host)(nil)

// NewHost returns the host. Project files live in the working directory.
func NewHost() *Host {
	return &Host{dir: ".", post: func(fn func()) { go mygo.RunOnMain(fn) }, env: os.Getenv}
}

// Attach gives the host its editor, which from then on speaks the language
// of the system where it is one of its own.
func (h *Host) Attach(c *editor.Controller) {
	h.c = c
	c.SetLanguage(language(h.env), false)
}

// language is the language the system is set to, as its environment tells
// it: the first of LC_ALL, LC_MESSAGES and LANG that is set decides, and a
// language the editor does not speak leaves it English.
func language(env func(string) string) i18n.Lang {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := env(name); v != "" {
			return i18n.Pick(v)
		}
	}
	return i18n.EN
}

// Ready is called once the window exists. A desktop window has nothing
// waiting for it.
func (h *Host) Ready() {}

// Present implements editor.Host: there is no preview to draw.
func (h *Host) Present(editor.Picture) {}

// PlacePreview implements editor.Host.
func (h *Host) PlacePreview(x, y, w, ht float32) {}

// Bind implements editor.Host.
func (h *Host) Bind(assetID, key string) {}

// Reset implements editor.Host.
func (h *Host) Reset() {}

// Status implements editor.Host: the window shows the status itself.
func (h *Host) Status(string) {}

// Toolbar implements editor.Host: the window draws its own toolbar.
func (h *Host) Toolbar(editor.Toolbar) {}

// Help implements editor.Host: a desktop window has no list of the
// shortcuts, so the editor names the main ones in its status line.
func (h *Host) Help() bool { return false }

// ProjectChanged implements editor.Host.
func (h *Host) ProjectChanged() {}

// RecordVoice implements editor.Host: a desktop window has no microphone
// to record from.
func (h *Host) RecordVoice(bool) error { return ErrNoVoice }

// MeasurePeak implements editor.Host: a desktop window has no decoder.
func (h *Host) MeasurePeak(string, string, timeline.Us, timeline.Us) error { return ErrNoPeak }

// PickMedia implements editor.Host.
func (h *Host) PickMedia() error { return ErrNoMedia }

// PickSubtitles implements editor.Host.
func (h *Host) PickSubtitles() error { return ErrNoSubtitles }

// Transcribe implements editor.Host: a desktop window has no speech recognizer.
func (h *Host) Transcribe(string) error { return ErrNoSpeech }

// Export implements editor.Host.
func (h *Host) Export() error { return ErrNoExport }

// Snapshot implements editor.Host.
func (h *Host) Snapshot() error { return ErrNoSnapshot }

func (h *Host) path() string { return filepath.Join(h.dir, project.FileName) }

// PickProject implements editor.Host: it opens the project file of the
// working directory.
func (h *Host) PickProject() error {
	f, err := os.Open(h.path())
	if err != nil {
		return fmt.Errorf("there is no %s in the working directory to open", project.FileName)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, project.MaxSize+1))
	if err != nil {
		return fmt.Errorf("%s could not be read: %w", project.FileName, err)
	}
	// The editor takes the file as an event of its own, after this call.
	h.post(func() {
		if len(data) > project.MaxSize {
			size := int64(len(data))
			if st, err := os.Stat(h.path()); err == nil {
				size = st.Size()
			}
			_ = h.c.RefuseProject(data[:project.SniffLen], size)
			return
		}
		_ = h.c.LoadProject(data)
	})
	return nil
}

// SaveFile implements editor.Host: it writes the file into the working
// directory, whole or not at all.
func (h *Host) SaveFile(name, _ string, data []byte) error {
	dst := filepath.Join(h.dir, filepath.Base(name))
	tmp, err := os.CreateTemp(h.dir, ".ssve-*")
	if err != nil {
		return fmt.Errorf("%s could not be saved: %w", name, err)
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), dst)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("%s could not be saved: %w", name, err)
	}
	return nil
}
