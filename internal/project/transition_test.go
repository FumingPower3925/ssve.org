package project

import (
	"bytes"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// joined is a project of a picture and a video that touch, with a
// cross-dissolve between them.
func joined(t *testing.T) (timeline.Project, string) {
	t.Helper()
	p := timeline.New("joined")
	p, pic, err := p.AddAsset(timeline.Asset{Name: "i.png", Kind: timeline.AssetImage, Width: 640, Height: 360})
	if err != nil {
		t.Fatal(err)
	}
	p, vid, err := p.AddAsset(timeline.Asset{Name: "v.mp4", Kind: timeline.AssetVideo, Duration: 8 * timeline.Second, Width: 640, Height: 360})
	if err != nil {
		t.Fatal(err)
	}
	p, _, err = p.AddClip("video-1", pic, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, second, err := p.AddClip("video-1", vid, 5*timeline.Second)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.SetClipTransition(second, timeline.Transition{Kind: timeline.TransitionDissolve, Duration: timeline.Second})
	if err != nil {
		t.Fatal(err)
	}
	return p, second
}

func TestTransitionPersistence(t *testing.T) {
	p, second := joined(t)
	raw, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"transition": {`)) || !bytes.Contains(raw, []byte(`"kind": "dissolve"`)) || !bytes.Contains(raw, []byte(`"duration": 1000000`)) ||
		strings.Count(string(raw), `"transition"`) != 1 {
		t.Fatalf("the transition is not written once:\n%s", raw)
	}
	q, err := Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p, q) {
		t.Fatalf("round trip:\n%+v\n%+v", p, q)
	}
	if q.Version != 2 {
		t.Fatalf("version %d: a transition is written in format 2", q.Version)
	}

	// With the transition taken off nothing of it is written, and the file
	// is what a version before transitions wrote.
	plain, err := p.SetClipTransition(second, timeline.Transition{})
	if err != nil {
		t.Fatal(err)
	}
	rawPlain, err := Save(plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawPlain, []byte(`transition`)) {
		t.Fatalf("a hard cut names a transition:\n%s", rawPlain)
	}
	// And it loads: a file of format 2 (or 1) that has none has none.
	for _, version := range []string{`"version": 2`, `"version": 1`} {
		loaded, err := Load([]byte(strings.Replace(string(rawPlain), `"version": 2`, version, 1)))
		if err != nil {
			t.Fatalf("%s: %v", version, err)
		}
		if _, cl, _ := loaded.FindClip(second); !cl.Transition.IsZero() {
			t.Fatalf("%s: %+v", version, cl.Transition)
		}
	}

	// An empty transition object is a hard cut, and a missing length is the default.
	withEmpty := strings.Replace(string(rawPlain), `"in": 0,`, `"in": 0, "transition": {},`, 1)
	if e, err := Load([]byte(withEmpty)); err != nil || !reflect.DeepEqual(e, plain) {
		t.Fatalf("an empty transition: %v", err)
	}
	noLength := regexp.MustCompile(`"kind": "dissolve",\s*"duration": 1000000`).ReplaceAllString(string(raw), `"kind": "dissolve"`)
	if noLength == string(raw) {
		t.Fatal("the test did not take the length off")
	}
	if l, err := Load([]byte(noLength)); err != nil {
		t.Fatalf("a missing length: %v", err)
	} else if _, cl, _ := l.FindClip(second); cl.Transition != (timeline.Transition{Kind: timeline.TransitionDissolve, Duration: timeline.DefaultTransition}) {
		t.Fatalf("a missing length: %+v", cl.Transition)
	}

	// A length out of range is brought into it, as the command does.
	long := strings.Replace(string(raw), `"duration": 1000000`, `"duration": 60000000`, 1)
	if l, err := Load([]byte(long)); err != nil {
		t.Fatalf("a long transition: %v", err)
	} else if _, cl, _ := l.FindClip(second); cl.Transition.Duration != timeline.MaxTransition {
		t.Fatalf("a long transition: %+v", cl.Transition)
	}

	// What makes no sense is damage, or unknown.
	for name, edit := range map[string]func(string) string{
		"an unknown kind": func(s string) string { return strings.Replace(s, `"dissolve"`, `"wipe"`, 1) },
		"a field of its own": func(s string) string {
			return strings.Replace(s, `"kind": "dissolve"`, `"kind": "dissolve", "curve": "linear"`, 1)
		},
		"a gap before it": func(s string) string { return strings.Replace(s, `"start": 5000000`, `"start": 5000100`, 1) },
	} {
		_, err := Load([]byte(edit(string(raw))))
		if !errors.Is(err, ErrDamaged) && !errors.Is(err, ErrUnknown) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTransitionComposesFromALoadedFile(t *testing.T) {
	p, _ := joined(t)
	raw, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	q, err := Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	f := q.Compose(5 * timeline.Second)
	if len(f.Videos) != 2 || f.Videos[0].Alpha != 1 || !f.Videos[1].Aux || f.Videos[1].Alpha != 0.5 {
		t.Fatalf("frame at the cut: %+v", f.Videos)
	}
}
