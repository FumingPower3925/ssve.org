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

	// Legacy Format 2 file with Caption-preset clips on a Text track loads
	// cleanly with zero data loss and preserves save/reload stability.
	v2Legacy := []byte(`{"version":2,"name":"LegacyV2","width":1280,"height":720,"fpsNum":30,"fpsDen":1,"nextId":5,"assets":[],"tracks":[
		{"id":"text-1","name":"Text","kind":"text","volume":1,"muted":false,"clips":[
			{"id":"t1","start":0,"in":0,"duration":2000000,"overlay":{"text":"Old caption preset","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.93,"size":0.05,"color":"#ffffff","backdrop":true,"valign":"bottom","style":"caption"}},
			{"id":"t2","start":2500000,"in":0,"duration":2000000,"overlay":{"text":"Old imported sub","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.93,"size":0.05,"color":"#ffffff","backdrop":true,"valign":"bottom","style":"caption","subtitle":true}}
		]},
		{"id":"video-1","name":"Video","kind":"video","volume":1,"muted":false,"clips":[]}
	]}`)
	v2Loaded, err := Load(v2Legacy)
	if err != nil {
		t.Fatalf("Load legacy v2: %v", err)
	}
	if len(v2Loaded.Tracks) != 2 || v2Loaded.Tracks[0].Kind != timeline.TrackText || len(v2Loaded.Tracks[0].Clips) != 2 {
		t.Fatalf("legacy v2 tracks: %+v", v2Loaded.Tracks)
	}
	if c0 := v2Loaded.Tracks[0].Clips[0].Overlay; c0.Text != "Old caption preset" || c0.Style != timeline.StyleCaption || c0.Subtitle {
		t.Fatalf("legacy v2 clip 0: %+v", c0)
	}
	if c1 := v2Loaded.Tracks[0].Clips[1].Overlay; c1.Text != "Old imported sub" || c1.Style != timeline.StyleCaption || !c1.Subtitle {
		t.Fatalf("legacy v2 clip 1: %+v", c1)
	}
	resaved, err := Save(v2Loaded)
	if err != nil {
		t.Fatalf("resave legacy v2: %v", err)
	}
	reloaded, err := Load(resaved)
	if err != nil {
		t.Fatalf("reload legacy v2: %v", err)
	}
	resaved2, err := Save(reloaded)
	if err != nil || !bytes.Equal(resaved, resaved2) {
		t.Fatalf("legacy v2 save/reload not stable: err=%v", err)
	}

	// Dedicated Captions track + stacked Text tracks + custom track name round-trip cleanly.
	multi := timeline.New("Multi")
	multi, t2, err := multi.AddTrack(timeline.TrackText)
	if err != nil {
		t.Fatal(err)
	}
	multi, err = multi.RenameTrack(t2, "Watermark")
	if err != nil {
		t.Fatal(err)
	}
	multi, capID, err := multi.AddTrack(timeline.TrackCaption)
	if err != nil {
		t.Fatal(err)
	}
	multi, _, err = multi.AddSubtitles(capID, []timeline.SubtitleCue{{Start: 0, Duration: 2 * timeline.Second, Text: "Sub 1"}})
	if err != nil {
		t.Fatal(err)
	}
	multi, _, err = multi.AddText(t2, 0, 2*timeline.Second, timeline.Overlay{Text: "Logo"})
	if err != nil {
		t.Fatal(err)
	}
	multi, err = multi.SetMute(capID, true)
	if err != nil {
		t.Fatal(err)
	}
	rawMulti, err := Save(multi)
	if err != nil {
		t.Fatal(err)
	}
	gotMulti, err := Load(rawMulti)
	if err != nil {
		t.Fatal(err)
	}
	if gotMulti.Tracks[0].Kind != timeline.TrackCaption || !gotMulti.Tracks[0].Muted || len(gotMulti.Tracks[0].Clips) != 1 {
		t.Fatalf("multi caption track: %+v", gotMulti.Tracks[0])
	}
	if gotMulti.Tracks[1].Kind != timeline.TrackText || gotMulti.Tracks[1].Name != "Watermark" {
		t.Fatalf("multi text track: %+v", gotMulti.Tracks[1])
	}
}
