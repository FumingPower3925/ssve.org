package project

import (
	"bytes"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

func TestSubtitlePersistenceAndBackwardsCompat(t *testing.T) {
	p := timeline.New("Captions")
	tr, _ := p.TrackByKind(timeline.TrackText)
	p, _, err := p.AddSubtitles(tr.ID, []timeline.SubtitleCue{
		{Start: timeline.Second, Duration: 2 * timeline.Second, Text: "Line 1\nLine 2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Add a plain text clip without Subtitle so we verify omitzero keeps JSON clean.
	p, _, err = p.AddText(tr.ID, 4*timeline.Second, 2*timeline.Second, timeline.Overlay{Text: "Plain"})
	if err != nil {
		t.Fatal(err)
	}

	raw, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(raw, []byte(`"subtitle": true`)) != 1 {
		t.Fatalf("expected exactly one subtitle flag in JSON:\n%s", raw)
	}
	if bytes.Contains(raw, []byte(`"subtitle": false`)) {
		t.Fatalf("subtitle: false should be omitted:\n%s", raw)
	}
	loaded, err := Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	trLoaded, _ := loaded.TrackByKind(timeline.TrackText)
	if len(trLoaded.Clips) != 2 || !trLoaded.Clips[0].Overlay.Subtitle || trLoaded.Clips[1].Overlay.Subtitle {
		t.Fatalf("loaded clips: %+v", trLoaded.Clips)
	}

	// Format 1 file without "subtitle" still loads cleanly.
	v1 := []byte(`{"version":1,"name":"Legacy","width":1280,"height":720,"fpsNum":30,"fpsDen":1,"nextId":3,"assets":[],"tracks":[
		{"id":"video-1","name":"Video","kind":"video","volume":1,"muted":false,"clips":[]},
		{"id":"text-1","name":"Text","kind":"text","volume":1,"muted":false,"clips":[
			{"id":"t1","start":0,"in":0,"duration":2000000,"overlay":{"text":"Hi","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.8,"size":0.08,"color":"#ffffff"}}
		]}
	]}`)
	q, err := Load(v1)
	if err != nil {
		t.Fatalf("Load v1: %v", err)
	}
	if q.Tracks[0].Kind != timeline.TrackText || q.Tracks[0].Clips[0].Overlay.Subtitle {
		t.Fatalf("v1 loaded unexpectedly: %+v", q.Tracks[0])
	}
}
