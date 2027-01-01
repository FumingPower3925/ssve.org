package project

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

func TestSpeedAndFreezePersistence(t *testing.T) {
	p := timeline.New("SpeedProject")
	p, vid, err := p.AddAsset(timeline.Asset{Name: "v.mp4", Kind: timeline.AssetVideo, Duration: 6 * timeline.Second, Width: 1280, Height: 720})
	if err != nil {
		t.Fatal(err)
	}
	p, aud, err := p.AddAsset(timeline.Asset{Name: "a.wav", Kind: timeline.AssetAudio, Duration: 4 * timeline.Second})
	if err != nil {
		t.Fatal(err)
	}
	p, vc, err := p.AddClip("video-1", vid, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, ac, err := p.AddClip("audio-1", aud, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Default 1x clips omit both "speed" and "freeze" in JSON for full backwards compatibility.
	rawDefault, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawDefault, []byte(`"speed"`)) || bytes.Contains(rawDefault, []byte(`"freeze"`)) {
		t.Fatalf("default clips serialized speed or freeze:\n%s", rawDefault)
	}

	// Explicit "speed": 1 in JSON normalizes to 0 and re-saves without "speed".
	withOne := strings.Replace(string(rawDefault), `"in": 0,`, `"in": 0, "speed": 1,`, 1)
	loadedOne, err := Load([]byte(withOne))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loadedOne, p) {
		t.Fatalf("speed:1 did not normalize to default:\n%+v\n%+v", loadedOne, p)
	}
	resaved, err := Save(loadedOne)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resaved, rawDefault) {
		t.Fatalf("re-saved project differed from default:\n%s\nvs\n%s", resaved, rawDefault)
	}

	// Sped clips and freeze frames round-trip cleanly.
	p, err = p.SetClipSpeed(vc, 2)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.SetClipSpeed(ac, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err = p.FreezeFrameAt(vc, timeline.Second, 2*timeline.Second)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"speed": 2`)) || !bytes.Contains(raw, []byte(`"speed": 0.5`)) || !bytes.Contains(raw, []byte(`"freeze": true`)) {
		t.Fatalf("expected speed and freeze in JSON:\n%s", raw)
	}
	got, err := Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, p) {
		t.Fatalf("round-trip mismatch:\n%+v\n%+v", got, p)
	}

	// Invalid speed/freeze combinations are refused as ErrDamaged.
	badCases := map[string]string{
		"speed too low":  strings.Replace(string(raw), `"speed": 2`, `"speed": 0.1`, 1),
		"speed too high": strings.Replace(string(raw), `"speed": 2`, `"speed": 8`, 1),
		"freeze + speed": strings.Replace(string(raw), `"freeze": true`, `"freeze": true, "speed": 2`, 1),
		"freeze + muted": strings.Replace(string(raw), `"freeze": true`, `"freeze": true, "muted": true`, 1),
	}
	for name, body := range badCases {
		if _, err := Load([]byte(body)); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: got %v, want ErrDamaged", name, err)
		}
	}
}
