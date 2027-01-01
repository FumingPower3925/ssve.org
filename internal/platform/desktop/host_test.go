//go:build !(js && wasm)

package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/editor"
	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

type clock struct{}

func (clock) Start(func(timeline.Us)) func() { return func() {} }

// open returns a host that keeps its files in a directory of the test and
// runs what it posts when the test says.
func open(t *testing.T) (*Host, *editor.Controller, *[]func()) {
	t.Helper()
	var posted []func()
	h := NewHost()
	h.dir, h.post = t.TempDir(), func(fn func()) { posted = append(posted, fn) }
	h.env = func(string) string { return "" } // whatever the machine of the test is set to
	c := editor.NewController(h, clock{}, timeline.New("Desk"))
	h.Attach(c)
	h.Ready()
	return h, c, &posted
}

func TestSaveAndOpenAProject(t *testing.T) {
	h, c, posted := open(t)
	c.OpenProject()
	if c.Status() != "There is no project.ssve.json in the working directory to open." || len(*posted) != 0 {
		t.Fatalf("%q", c.Status())
	}
	c.AddText("Hello", 0, 0)
	c.Save()
	if c.Dirty() || !strings.HasPrefix(c.Status(), "Project saved as project.ssve.json.") {
		t.Fatalf("%q", c.Status())
	}
	saved, err := os.ReadFile(filepath.Join(h.dir, project.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := project.Load(saved); err != nil || p.ClipCount() != 1 {
		t.Fatalf("%v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(h.dir, ".ssve-*")); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}

	// opening is an event of its own: nothing changes before it is run
	c.AddText("More", 0, 0)
	c.OpenProject()
	if c.Project().ClipCount() != 2 || len(*posted) != 1 {
		t.Fatalf("the host called the editor back inside its own call (%d posted)", len(*posted))
	}
	(*posted)[0]()
	if c.Project().ClipCount() != 1 || c.Dirty() || c.Status() != "Opened “Desk”." {
		t.Fatalf("%d clips, %q", c.Project().ClipCount(), c.Status())
	}
}

func TestRefusesWhatIsNotAProject(t *testing.T) {
	h, c, posted := open(t)
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(h.dir, project.FileName), data, 0o644); err != nil {
			t.Fatal(err)
		}
		*posted = nil
		c.OpenProject()
		if len(*posted) != 1 {
			t.Fatalf("%q", c.Status())
		}
		(*posted)[0]()
	}
	write([]byte("nonsense"))
	if !strings.HasPrefix(c.Status(), project.ErrNotProject.Error()) {
		t.Fatal(c.Status())
	}
	// a project of the old format, which held its media, is told apart
	// from a file that is merely too large
	old := append([]byte(`{"name":"old","created":"2024","assets":[{"fileData":"`), make([]byte, project.MaxSize)...)
	write(old)
	if c.Status() != project.ErrLegacy.Error() {
		t.Fatal(c.Status())
	}
	write(append([]byte(`{"version":1,"name":"`), make([]byte, project.MaxSize+5)...))
	if !strings.HasPrefix(c.Status(), project.ErrTooLarge.Error()) || !strings.Contains(c.Status(), "8.0 MiB") {
		t.Fatal(c.Status())
	}
	if c.Project().Name != "Desk" {
		t.Fatal("a refused file replaced the project")
	}
}

func TestWhatADesktopCannotDo(t *testing.T) {
	h, c, _ := open(t)
	c.OpenMedia()
	if c.Status() != "Media files can only be opened in the browser build of SSVE." {
		t.Fatal(c.Status())
	}
	c.OpenSubtitles()
	if c.Status() != "Subtitle files can only be opened in the browser build of SSVE." {
		t.Fatal(c.Status())
	}
	c.AddText("Hello", 0, 0)
	c.Export()
	if c.Status() != "MP4 export needs the browser build (WebCodecs): this desktop build edits and saves projects only." {
		t.Fatal(c.Status())
	}
	if !errors.Is(h.PickMedia(), ErrNoMedia) || !errors.Is(h.PickSubtitles(), ErrNoSubtitles) || !errors.Is(h.Export(), ErrNoExport) || !errors.Is(h.Transcribe("en"), ErrNoSpeech) {
		t.Fatal("errors")
	}
	// saving where nothing can be written says so and leaves the project unsaved
	h.dir = filepath.Join(h.dir, "missing")
	c.Save()
	if !c.Dirty() || !strings.HasPrefix(c.Status(), "Project.ssve.json could not be saved") {
		t.Fatalf("%q", c.Status())
	}
	// the calls that have nothing to do on a desktop do nothing
	h.Present(editor.Picture{})
	h.PlacePreview(1, 2, 3, 4)
	h.Bind("a1", "k")
	h.Reset()
	h.Status("x")
	h.Toolbar(editor.Toolbar{CanUndo: true})
	// and with no list of the shortcuts to show, the status line names them
	c.Help()
	if h.Help() || !strings.HasPrefix(c.Status(), "Space plays.") {
		t.Fatalf("help: %q", c.Status())
	}
}

func TestLanguageOfTheSystem(t *testing.T) {
	for _, tc := range []struct {
		env  map[string]string
		want i18n.Lang
	}{
		{nil, i18n.EN},
		{map[string]string{"LANG": "es_ES.UTF-8"}, i18n.ES},
		{map[string]string{"LANG": "pt_BR"}, i18n.PT},
		{map[string]string{"LANG": "ja_JP.UTF-8"}, i18n.JA},
		{map[string]string{"LANG": "nl_NL.UTF-8"}, i18n.EN},
		{map[string]string{"LANG": "ca_ES.UTF-8"}, i18n.CA},
		{map[string]string{"LANG": "ko_KR.UTF-8"}, i18n.KO},
		{map[string]string{"LANG": "zh_TW.UTF-8"}, i18n.ZHHant},
		{map[string]string{"LANG": "zh_CN.UTF-8"}, i18n.ZHHans},
		{map[string]string{"LANG": "zh_CN"}, i18n.ZHHans},
		{map[string]string{"LANG": "de_DE.UTF-8", "LC_MESSAGES": "fr_FR.UTF-8"}, i18n.FR},
		// what is set first decides, also when it is no language of the editor
		{map[string]string{"LANG": "it_IT.UTF-8", "LC_ALL": "C"}, i18n.EN},
	} {
		if got := language(func(name string) string { return tc.env[name] }); got != tc.want {
			t.Errorf("%v: %s, want %s", tc.env, got, tc.want)
		}
	}
	// the editor starts in it, and says nothing about that
	h := NewHost()
	h.dir, h.env = t.TempDir(), func(name string) string { return map[string]string{"LANG": "it_IT.UTF-8"}[name] }
	c := editor.NewController(h, clock{}, timeline.New("Desk"))
	h.Attach(c)
	if c.Language() != i18n.IT || c.Status() != "" {
		t.Fatalf("%s %q", c.Language(), c.Status())
	}
}
