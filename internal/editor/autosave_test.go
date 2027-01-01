package editor

import (
	"errors"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/i18n"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

func TestAutosaveHooks(t *testing.T) {
	c, h, _ := fresh(t)
	if h.changed != 0 {
		t.Fatalf("new controller fired ProjectChanged %d times", h.changed)
	}

	// Non-project changes do not fire ProjectChanged.
	c.Seek(sec)
	c.SetLanguage(i18n.ES, false)
	c.SetLanguage(i18n.EN, false)
	c.SetTool(ToolBlade)
	c.SetTool(ToolSelect)
	c.ToggleSnap()
	c.ToggleSnap()
	if h.changed != 0 {
		t.Fatalf("non-project changes fired ProjectChanged %d times", h.changed)
	}

	// Importing media and editing the project fire ProjectChanged.
	c.ImportAssets([]Media{clipMP4})
	if h.changed != 1 {
		t.Fatalf("import fired ProjectChanged %d times, want 1", h.changed)
	}
	c.SetFormat(1080, 1350)
	c.AddText("Autosave title", DefaultFade, DefaultFade)
	if h.changed != 3 {
		t.Fatalf("format + text fired ProjectChanged %d times, want 3", h.changed)
	}

	// Coalesced edits keep their undo run intact across ProjectJSON snapshots.
	beforeSnap := h.changed
	c.SetVolume("video-1", 0.7)
	raw, err := c.ProjectJSON()
	if err != nil || len(raw) == 0 {
		t.Fatalf("ProjectJSON: len=%d err=%v", len(raw), err)
	}
	if !c.Dirty() {
		t.Fatal("ProjectJSON marked the project clean")
	}
	c.SetVolume("video-1", 0.4)
	c.EndEdit()
	if h.changed != beforeSnap+2 {
		t.Fatalf("volume edits fired ProjectChanged %d times", h.changed-beforeSnap)
	}
	c.Undo()
	if tr, _ := c.Project().Track("video-1"); tr.Volume != 1 {
		t.Fatalf("ProjectJSON broke volume coalescing: volume after one undo = %v, want 1", tr.Volume)
	}

	// Snapshot the full project with transform, speed, transition, text and 4:5 format.
	c.SetClipScale(clips(c, "video-1")[0].ID, timeline.ScaleFill)
	c.RotateClip(clips(c, "video-1")[0].ID, false)
	c.FlipClip(clips(c, "video-1")[0].ID, false)
	c.SetClipSpeed(clips(c, "video-1")[0].ID, 2)
	c.ImportAssets([]Media{picPNG})
	c.SetTransition(clips(c, "video-1")[1].ID, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: sec})
	snap, err := c.ProjectJSON()
	if err != nil {
		t.Fatalf("ProjectJSON: %v", err)
	}

	// InspectProject validates and summarizes without mutating anything.
	sum, err := InspectProject(snap)
	if err != nil {
		t.Fatalf("InspectProject: %v", err)
	}
	if sum.Assets != 2 || sum.Clips != 3 || sum.Duration != 10*sec {
		t.Fatalf("InspectProject summary = %+v", sum)
	}
	if _, err := InspectProject([]byte("{corrupt")); !errors.Is(err, project.ErrNotProject) {
		t.Fatalf("InspectProject(corrupt) = %v, want ErrNotProject", err)
	}
	if _, err := InspectProject([]byte(`{"version":999}`)); !errors.Is(err, project.ErrNewer) {
		t.Fatalf("InspectProject(newer) = %v, want ErrNewer", err)
	}

	// RestoreProject restores into a fresh controller without firing ProjectChanged,
	// leaves Dirty true, resets host media, and keeps every edit intact.
	c2, h2, _ := fresh(t)
	if err := c2.RestoreProject(snap); err != nil {
		t.Fatalf("RestoreProject: %v", err)
	}
	if h2.changed != 0 {
		t.Fatalf("RestoreProject fired ProjectChanged %d times, want 0", h2.changed)
	}
	if h2.resets != 1 {
		t.Fatalf("RestoreProject resets = %d, want 1", h2.resets)
	}
	if !c2.Dirty() {
		t.Fatal("RestoreProject should leave the restored session dirty")
	}
	if c2.Status() != "" {
		t.Fatalf("RestoreProject emitted unexpected status %q", c2.Status())
	}
	p2 := c2.Project()
	if p2.Width != 1080 || p2.Height != 1350 || p2.ClipCount() != 3 || len(p2.Assets) != 2 {
		t.Fatalf("restored project mismatch: %dx%d clips=%d assets=%d", p2.Width, p2.Height, p2.ClipCount(), len(p2.Assets))
	}
	vclips := clips(c2, "video-1")
	if vclips[0].Transform != (timeline.Transform{Scale: timeline.ScaleFill, Rotation: 90, FlipH: true}) || vclips[0].Speed != 2 {
		t.Fatalf("restored clip 0 = %+v", vclips[0])
	}
	if vclips[1].Transition.Kind != timeline.TransitionDissolve || vclips[1].Transition.Duration != sec {
		t.Fatalf("restored clip 1 transition = %+v", vclips[1].Transition)
	}
	if len(c2.Missing()) != 2 {
		t.Fatalf("missing before relink = %d, want 2", len(c2.Missing()))
	}

	// Relinking the cached media binds both assets without adding duplicate clips.
	got := c2.ImportAssets([]Media{clipMP4, picPNG})
	if len(got) != 2 || got[0].ID == "" || got[1].ID == "" || len(c2.Missing()) != 0 || c2.Project().ClipCount() != 3 {
		t.Fatalf("relink after restore: got=%+v missing=%d clips=%d", got, len(c2.Missing()), c2.Project().ClipCount())
	}

	// Corrupted data leaves the current project untouched.
	before := c2.Project().ClipCount()
	if err := c2.RestoreProject([]byte("not json")); !errors.Is(err, project.ErrNotProject) {
		t.Fatalf("RestoreProject(corrupt) = %v, want ErrNotProject", err)
	}
	if c2.Project().ClipCount() != before {
		t.Fatal("failed RestoreProject mutated the project")
	}

	// RestoreProject refuses while exporting.
	sess, err := c2.ExportBegin()
	if err != nil {
		t.Fatalf("ExportBegin: %v", err)
	}
	defer c2.ExportEnd(sess.ID())
	if err := c2.RestoreProject(snap); err == nil {
		t.Fatal("RestoreProject succeeded while exporting")
	}
}
