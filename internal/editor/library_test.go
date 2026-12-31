package editor

import (
	"reflect"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

func TestIsMusic(t *testing.T) {
	const minute = 60 * sec
	for _, tc := range []struct {
		name     string
		duration timeline.Us
		channels int
		want     bool
	}{
		{"soundtrack.wav", 21 * sec, 1, true},
		{"voice-over.wav", 9 * sec, 2, false},
		{"Holiday_BGM_final.mp3", 5 * sec, 0, true},
		{"MySong2.m4a", 5 * sec, 1, true},
		{"music/intro theme.ogg", sec, 0, true},
		{"Canción de verano.mp3", sec, 1, true},
		{"VO take 3.wav", 3 * minute, 2, false}, // a short word counts as a whole word
		{"favourite.wav", 10 * sec, 2, false},   // and not inside another
		{"favourite.wav", 3 * minute, 2, true},  // nothing in the name: stereo and long
		{"recording-0042.wav", 3 * minute, 1, false},
		{"recording-0042.wav", 29 * sec, 2, false},
		{"recording-0042.wav", 30 * sec, 2, true},
		{"recording-0042.wav", 3 * minute, 0, false}, // channels unknown
		{"sfx_whoosh.wav", 3 * minute, 2, false},
		{"Interview (mic 2).wav", 40 * minute, 2, false},
		{"narración.mp3", 2 * minute, 2, false},
		{"voice over music bed.wav", 10 * sec, 2, false}, // the name says both: the sound decides
		{"voice over music bed.wav", 2 * minute, 2, true},
		{"", 2 * minute, 2, true},
		{".mp3", sec, 2, false},
	} {
		if got := IsMusic(tc.name, tc.duration, tc.channels); got != tc.want {
			t.Errorf("IsMusic(%q, %s, %d) = %v", tc.name, tc.duration, tc.channels, got)
		}
	}
}

// Music goes to the music track when it is added, any other sound to the
// audio track, and each is marked as what it is.
func TestImportTellsMusicFromOtherSound(t *testing.T) {
	c, _, _ := fresh(t)
	c.ImportAssets([]Media{
		{Key: "k1", Name: "soundtrack.wav", Kind: timeline.AssetAudio, Duration: 21 * sec, Channels: 2},
		{Key: "k2", Name: "voice-over.wav", Kind: timeline.AssetAudio, Duration: 9 * sec, Channels: 1},
		{Key: "k3", Name: "take.wav", Kind: timeline.AssetAudio, Duration: 90 * sec, Channels: 2},
		clipMP4, picPNG,
	})
	p := c.Project()
	var badges []string
	for _, a := range p.Assets {
		badges = append(badges, Badge(a))
	}
	if want := []string{"MUSIC", "AUDIO", "MUSIC", "VIDEO", "IMAGE"}; !reflect.DeepEqual(badges, want) {
		t.Fatalf("%q", badges)
	}
	if a, m := clips(c, "audio-1"), clips(c, "music-1"); len(a) != 1 || a[0].AssetID != p.Assets[1].ID || len(m) != 2 || m[1].Start != 21*sec {
		t.Fatalf("audio %+v music %+v", a, m)
	}
	// what it is is kept with the project
	c.Save()
	h := c.host.(*fakeHost)
	if err := c.LoadProject(h.saved); err != nil {
		t.Fatal(err)
	}
	if q := c.Project(); !q.Assets[0].Music || q.Assets[1].Music || !q.Assets[2].Music {
		t.Fatalf("%+v", q.Assets)
	}
	// and it can still go on any sound track
	c.AddToTimeline(p.Assets[0].ID, timeline.TrackAudio)
	if a := clips(c, "audio-1"); len(a) != 2 {
		t.Fatalf("%+v", a)
	}
}

func TestWaveformsAndPictures(t *testing.T) {
	c, h, _ := loaded(t)
	var got []Change
	c.OnChange(func(what Change) { got = append(got, what) })
	if _, ok := c.Extra("a1"); ok {
		t.Fatal("something is known of a file nobody read")
	}
	shown := len(h.pictures)
	peaks := []byte{0, 51, 255, 102, 0, 0, 204, 10}
	if !c.SetWaveform("a1", peaks, 2) {
		t.Fatal("waveform refused")
	}
	peaks[2] = 1 // the editor keeps its own
	x, ok := c.Extra("a1")
	if !ok || x.Silent || x.PeakRate != 2 || x.Peaks[2] != 255 {
		t.Fatalf("%+v", x)
	}
	if len(got) != 1 || got[0] != ChangedList || len(h.pictures) != shown {
		t.Fatalf("changes %v, %d pictures shown again", got, len(h.pictures)-shown)
	}
	for _, tc := range []struct {
		from, to timeline.Us
		want     float32
	}{{0, sec / 2, 0}, {0, sec, 0.2}, {sec, sec + sec/2, 1}, {sec / 2, 3 * sec, 1}, {2 * sec, 3 * sec, 0}, {3 * sec, 3*sec + 1, 0.8},
		{3*sec + sec/2, 4 * sec, 10.0 / 255}, {90 * sec, 99 * sec, 10.0 / 255}, {-sec, 0, 0}, {sec, sec, 1}} {
		if lv, ok := x.Loudness(tc.from, tc.to); !ok || lv != tc.want {
			t.Errorf("loudness from %s to %s: %v, %v", tc.from, tc.to, lv, ok)
		}
	}
	if _, ok := (Extra{}).Loudness(0, sec); ok {
		t.Fatal("the loudness of no waveform")
	}
	// no loudness at all says the file is silent
	if !c.SetWaveform("a1", nil, 0) {
		t.Fatal("silence refused")
	}
	if x, _ := c.Extra("a1"); !x.Silent || len(x.Peaks) != 0 {
		t.Fatalf("%+v", x)
	}
	if _, v, _ := c.Project().FindClip("c2"); c.Sounds(v) {
		t.Fatal("a silent video sounds")
	}
	if _, a, _ := c.Project().FindClip("c4"); !c.Sounds(a) {
		t.Fatal("a sound file does not sound")
	}
	if _, i, _ := c.Project().FindClip("c6"); c.Sounds(i) {
		t.Fatal("a picture sounds")
	}
	for name, bad := range map[string]func() bool{
		"no such asset":  func() bool { return c.SetWaveform("nope", []byte{1}, 50) },
		"no rate":        func() bool { return c.SetWaveform("a3", []byte{1}, 0) },
		"a rate of NaN":  func() bool { return c.SetWaveform("a3", []byte{1}, nan()) },
		"too fine":       func() bool { return c.SetWaveform("a3", []byte{1}, MaxPeakRate+1) },
		"too long":       func() bool { return c.SetWaveform("a3", make([]byte, MaxPeaks+1), 50) },
		"picture: asset": func() bool { return c.SetThumb("nope", 1, 1, make([]byte, 4)) },
		"picture: size":  func() bool { return c.SetThumb("a1", 2, 2, make([]byte, 15)) },
		"picture: none":  func() bool { return c.SetThumb("a1", 0, 2, nil) },
		"picture: large": func() bool { return c.SetThumb("a1", MaxThumb+1, 1, make([]byte, 4*(MaxThumb+1))) },
	} {
		if bad() {
			t.Errorf("%s was taken", name)
		}
	}
	if _, ok := c.Extra("a3"); ok {
		t.Fatal("a refused waveform left a note")
	}

	px := []byte{1, 2, 3, 255, 4, 5, 6, 255}
	if !c.SetThumb("a5", 2, 1, px) {
		t.Fatal("picture refused")
	}
	px[0] = 9
	if x, _ := c.Extra("a5"); x.Picture == nil || x.Picture.W != 2 || x.Picture.H != 1 || x.Picture.RGBA[0] != 1 {
		t.Fatalf("%+v", x.Picture)
	}
	c.SetWaveform("a3", []byte{9, 9}, 50)
	if s := c.State(); s.Pictures != 1 || s.Waveforms != 1 {
		t.Fatalf("the state counts %d pictures and %d waveforms", s.Pictures, s.Waveforms)
	}
	// another project knows nothing of these files
	c.Save()
	if err := c.LoadProject(h.saved); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Extra("a5"); ok || c.State().Pictures != 0 {
		t.Fatal("the pictures outlived their project")
	}
}

func TestMediaListFiltersAndSearches(t *testing.T) {
	c, h, _ := loaded(t)
	c.ImportAssets([]Media{{Key: "k4", Name: "Beach Walk.MOV", Kind: timeline.AssetVideo, Duration: 4 * sec}})
	names := func() []string {
		out := []string{}
		for _, a := range c.Listed() {
			out = append(out, a.Name)
		}
		return out
	}
	is := func(what string, want ...string) {
		t.Helper()
		if got := names(); !reflect.DeepEqual(got, append([]string{}, want...)) || c.State().Listed != len(want) {
			t.Fatalf("%s: %q", what, got)
		}
	}
	if !reflect.DeepEqual(MediaFilters(), []string{"All", "Video", "Image", "Audio"}) || c.MediaFilter() != FilterAll || c.MediaQuery() != "" {
		t.Fatal("the filters on offer")
	}
	is("everything", "clip.mp4", "talk.mp3", "pic.png", "Beach Walk.MOV")
	var got []Change
	c.OnChange(func(what Change) { got = append(got, what) })
	shown := len(h.pictures)
	c.SetMediaFilter(FilterVideo)
	is("video", "clip.mp4", "Beach Walk.MOV")
	c.SetMediaFilter(FilterVideo) // the same again says nothing
	if len(got) != 1 || got[0] != ChangedList || len(h.pictures) != shown {
		t.Fatalf("changes %v", got)
	}
	c.SetMediaFilter(FilterImage)
	is("images", "pic.png")
	c.SetMediaFilter(FilterAudio)
	is("sound", "talk.mp3")
	c.SetMediaFilter(MediaFilter(9))
	if c.MediaFilter() != FilterAudio {
		t.Fatal("a filter that is none")
	}
	c.SetMediaFilter(FilterAll)
	c.SetMediaQuery("  BEACH ")
	is("a search, whatever the case", "Beach Walk.MOV")
	c.SetMediaQuery("walk beach") // every word, in any order
	is("two words", "Beach Walk.MOV")
	c.SetMediaQuery("mp")
	is("part of a name", "clip.mp4", "talk.mp3")
	c.SetMediaFilter(FilterAudio)
	is("a search within a kind", "talk.mp3")
	c.SetMediaQuery("zebra")
	is("nothing found")
	c.SetMediaQuery("")
	c.SetMediaFilter(FilterAll)
	is("everything again", "clip.mp4", "talk.mp3", "pic.png", "Beach Walk.MOV")
	if c.CanUndo() != true || c.Dirty() != true {
		t.Fatal("setup")
	}
	steps := 0
	for c.CanUndo() {
		c.Undo()
		steps++
	}
	if steps != 2 {
		t.Fatalf("looking through the list made %d steps of history", steps-2)
	}
}
