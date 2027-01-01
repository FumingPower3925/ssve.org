package export

import (
	"bytes"
	"encoding/binary"
	"errors"
	"reflect"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/mp4mux"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

const sec = timeline.Second

// film is a project of 2 s: a video clip with sound, an image after it, a
// music clip under both and a title over the first second.
func film(t *testing.T) timeline.Project {
	t.Helper()
	p := timeline.New("Film")
	must := func(q timeline.Project, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		p = q
	}
	add := func(a timeline.Asset) string {
		t.Helper()
		q, id, err := p.AddAsset(a)
		must(q, err)
		return id
	}
	clip := func(track, asset string, start timeline.Us) string {
		t.Helper()
		q, id, err := p.AddClip(track, asset, start)
		must(q, err)
		return id
	}
	v := add(timeline.Asset{Name: "v.mp4", Kind: timeline.AssetVideo, Duration: sec, Width: 640, Height: 360})
	i := add(timeline.Asset{Name: "i.png", Kind: timeline.AssetImage, Width: 10, Height: 10})
	m := add(timeline.Asset{Name: "m.wav", Kind: timeline.AssetAudio, Duration: 3 * sec})
	clip("video-1", v, 0)
	ic := clip("video-1", i, sec)
	must(p.TrimClip(ic, timeline.Tail, -4*sec)) // the image shows for one second
	mc := clip("music-1", m, 0)
	must(p.TrimClip(mc, timeline.Head, sec/2)) // music from 0.5 s of the file, at 0.5 s
	must(p.TrimClip(mc, timeline.Tail, -sec))  // and for 1.5 s
	must(p.SetVolume("music-1", 0.5))
	q, _, err := p.AddText("text-1", 0, sec, timeline.Overlay{Text: "Title"})
	must(q, err)
	return p
}

func avcc(t *testing.T) []byte {
	t.Helper()
	r, err := mp4mux.AVCCFromSPSPPS([]byte{0x67, 0x42, 0xc0, 0x1f, 0xda}, []byte{0x68, 0xce, 0x06, 0xe2})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func begin(t *testing.T, p timeline.Project) *Session {
	t.Helper()
	s, err := Begin("x1", p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBeginFreezesTheProject(t *testing.T) {
	p := film(t)
	s := begin(t, p)
	if s.ID() != "x1" || s.Duration() != 2*sec || s.Frames() != 60 {
		t.Fatalf("id %q, %s, %d frames", s.ID(), s.Duration(), s.Frames())
	}
	if w, h := s.Size(); w != 1280 || h != 720 {
		t.Fatalf("%dx%d", w, h)
	}
	want, _ := project.Save(p)
	if !bytes.Equal(s.JSON(), want) {
		t.Fatal("the session's project file is not the project's")
	}
	before := s.Compose(sec / 2)
	if len(before.Videos) != 1 || len(before.Texts) != 1 || len(before.Audio) != 2 {
		t.Fatalf("%+v", before)
	}
	// Whatever happens to the value the editor holds, the film stays as it was.
	p.Tracks[1].Clips[0].Start = 7 * sec
	p.Tracks[0].Clips[0].Overlay.Text = "Changed"
	p.Assets[0].Name = "other"
	p.Width = 2
	if after := s.Compose(sec / 2); !reflect.DeepEqual(after, before) {
		t.Fatalf("the frozen project changed:\n%+v\n%+v", before, after)
	}
	if again, _ := project.Load(s.JSON()); !reflect.DeepEqual(again, s.Project()) {
		t.Fatal("JSON is not the frozen project")
	}
	if s.Project().Assets[0].Name != "v.mp4" || s.Duration() != 2*sec {
		t.Fatal("the session shares memory with the editor's project")
	}
}

func TestBeginRefuses(t *testing.T) {
	if _, err := Begin("x", timeline.New("Empty")); !errors.Is(err, ErrEmpty) {
		t.Fatal(err)
	}
	bad := film(t)
	bad.FPSNum = 0
	if _, err := Begin("x", bad); !errors.Is(err, timeline.ErrInvalidValue) {
		t.Fatal(err)
	}
	long := timeline.New("Long")
	long, _, err := long.AddText("text-1", MaxDuration-sec, sec+1, timeline.Overlay{Text: "late"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Begin("x", long); !errors.Is(err, ErrTooLong) {
		t.Fatal(err)
	}
	long, _ = long.TrimClip(long.Tracks[0].Clips[0].ID, timeline.Tail, -1)
	if _, err := Begin("x", long); err != nil {
		t.Fatalf("exactly four hours: %v", err)
	}
	odd := film(t)
	odd.Width, odd.Height = 853, 1
	if w, h := begin(t, odd).Size(); w != 852 || h != 2 {
		t.Fatalf("%dx%d", w, h)
	}
}

func TestComposeStaysInsideTheFilm(t *testing.T) {
	s := begin(t, film(t))
	last := s.Compose(2*sec - 1)
	if len(last.Videos) != 1 || !last.Videos[0].Image {
		t.Fatalf("%+v", last)
	}
	for _, at := range []timeline.Us{2 * sec, 3 * sec, timeline.MaxTime, 1 << 62} {
		if got := s.Compose(at); !reflect.DeepEqual(got, last) {
			t.Fatalf("at %s: %+v", at, got)
		}
	}
	first := s.Compose(0)
	for _, at := range []timeline.Us{-1, -1 << 62} {
		if got := s.Compose(at); !reflect.DeepEqual(got, first) {
			t.Fatalf("at %s: %+v", at, got)
		}
	}
	// every frame of the film is composed at its midpoint, inside the film
	p := s.Project()
	for i := range s.Frames() {
		if at := p.FrameMidpointUs(i); at < 0 || at >= s.Duration() || s.Compose(at).T != at {
			t.Fatalf("frame %d at %s", i, at)
		}
	}
}

// A solo leaves in the mix only the soloed tracks that are not muted, and a
// clip's gain multiplies its track's volume: the film is mixed as it plays.
func TestAudioPlanSoloAndGain(t *testing.T) {
	p := film(t)
	music := p.Tracks[3].Clips[0].ID
	video := p.Tracks[1].Clips[0].ID

	solo, err := p.SetSolo("music-1", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := begin(t, solo).AudioPlan(); len(got) != 1 || got[0].AssetID != "a3" || got[0].Gain != 0.5 {
		t.Fatalf("one solo: %+v", got)
	}
	both, _ := solo.SetSolo("video-1", true)
	if got := begin(t, both).AudioPlan(); len(got) != 2 {
		t.Fatalf("two solos: %+v", got)
	}
	muted, _ := solo.SetMute("music-1", true)
	if got := begin(t, muted).AudioPlan(); got == nil || len(got) != 0 {
		t.Fatalf("solo and mute: %#v", got)
	}
	gained, _ := p.SetClipGain(music, 1.5)
	gained, _ = gained.SetClipGain(video, 2)
	got := begin(t, gained).AudioPlan()
	if len(got) != 2 || got[0].Gain != 2 || got[1].Gain != 0.75 {
		t.Fatalf("gain: %+v", got)
	}
	// The same as the preview has it at that moment of the film.
	for _, l := range gained.Compose(sec).Audio {
		if l.TrackID == "music-1" && l.Gain != 0.75 {
			t.Fatalf("the preview plays the music at %v", l.Gain)
		}
	}
	// The project is saved with them: the session holds the file it made.
	if !bytes.Contains(begin(t, both).JSON(), []byte(`"solo": true`)) || !bytes.Contains(begin(t, gained).JSON(), []byte(`"gain": 1.5`)) {
		t.Fatal("the frozen project does not hold solo or gain")
	}
}

func TestAudioPlan(t *testing.T) {
	p := film(t)
	want := []AudioClip{
		{AssetID: "a1", Start: 0, In: 0, Duration: sec, Gain: 1},
		{AssetID: "a3", Start: sec / 2, In: sec / 2, Duration: 3 * sec / 2, Gain: 0.5},
	}
	if got := begin(t, p).AudioPlan(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	muted, _ := p.SetMute("video-1", true)
	silent, _ := muted.SetVolume("music-1", 0)
	if got := begin(t, muted).AudioPlan(); !reflect.DeepEqual(got, want[1:]) {
		t.Fatalf("%+v", got)
	}
	if got := begin(t, silent).AudioPlan(); got == nil || len(got) != 0 {
		t.Fatalf("%#v", got)
	}
	// A clip's fades go with it, a muted clip is left out, and the sound of
	// a video set apart from its picture plays once, from where it is now.
	video, music := p.Tracks[1].Clips[0].ID, ""
	for _, tr := range p.Tracks {
		if tr.Kind == timeline.TrackMusic {
			music = tr.Clips[0].ID
		}
	}
	faded, err := p.SetFades(music, sec/4, sec/2)
	if err != nil {
		t.Fatal(err)
	}
	apart, sound, err := faded.DetachAudio(video)
	if err != nil {
		t.Fatal(err)
	}
	tr, _, _ := apart.FindClip(sound)
	if tr.Kind != timeline.TrackAudio {
		t.Fatalf("the sound is on a %s track", tr.Kind)
	}
	want = []AudioClip{
		{AssetID: "a1", Start: 0, In: 0, Duration: sec, Gain: 1},
		{AssetID: "a3", Start: sec / 2, In: sec / 2, Duration: 3 * sec / 2, Gain: 0.5, FadeIn: sec / 4, FadeOut: sec / 2},
	}
	if got := begin(t, apart).AudioPlan(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	hushed, _ := apart.SetClipMute(sound, true)
	if got := begin(t, hushed).AudioPlan(); !reflect.DeepEqual(got, want[1:]) {
		t.Fatalf("%+v", got)
	}
}

func TestRate(t *testing.T) {
	for _, c := range []struct{ num, den, scale, frame int }{
		{30, 1, 90000, 3000}, {60, 1, 90000, 1500}, {24, 1, 90000, 3750}, {25, 1, 90000, 3600},
		{30000, 1001, 90000, 3003}, {24000, 1001, 72000, 3003}, {240, 1, 90000, 375},
		{7, 1, 89999, 12857}, {240240, 1001, 240240, 1001}, {1, 1, 90000, 90000},
	} {
		p := timeline.Project{FPSNum: c.num, FPSDen: c.den}
		scale, frame := rate(p)
		if int(scale) != c.scale || int(frame) != c.frame {
			t.Errorf("%d/%d: %d ticks of %d", c.num, c.den, frame, scale)
		}
		// exact: scale/frame is the frame rate
		if int(scale)*c.den != int(frame)*c.num {
			t.Errorf("%d/%d is not %d/%d", scale, frame, c.num, c.den)
		}
	}
}

// boxAt finds the nth box of a type in a header and returns its payload.
func boxAt(t *testing.T, b []byte, typ string, nth int) []byte {
	t.Helper()
	from := 0
	for {
		i := bytes.Index(b[from:], []byte(typ))
		if i < 0 {
			t.Fatalf("no %s box number %d", typ, nth)
		}
		at := from + i
		if nth == 0 {
			size := int(binary.BigEndian.Uint32(b[at-4:]))
			return b[at+4 : at-4+size]
		}
		nth--
		from = at + 4
	}
}

func TestLayout(t *testing.T) {
	s := begin(t, film(t))
	if err := s.AddVideo(10, true); !errors.Is(err, ErrOrder) {
		t.Fatalf("before Configure: %v", err)
	}
	if _, _, err := s.Finish(); !errors.Is(err, ErrOrder) {
		t.Fatalf("before Configure: %v", err)
	}
	head := []byte("OpusHead\x01\x02\x38\x01\x80\xbb\x00\x00\x00\x00\x00")
	v := Video{AVCC: avcc(t), Primaries: "bt709", Transfer: "iec61966-2-1", Matrix: "bt709", FullRange: true}
	if err := s.Configure(v, &Audio{Codec: "opus", SampleRate: 48000, Channels: 2, Description: head}); err != nil {
		t.Fatal(err)
	}
	if err := s.Configure(v, nil); !errors.Is(err, ErrOrder) {
		t.Fatalf("configured twice: %v", err)
	}
	var payload uint64
	for i := range s.Frames() {
		size := uint32(1000 + i)
		if err := s.AddVideo(size, i%30 == 0); err != nil {
			t.Fatal(err)
		}
		payload += uint64(size)
	}
	if err := s.AddVideo(1, false); !errors.Is(err, ErrFrames) {
		t.Fatalf("a 61st frame: %v", err)
	}
	for range 101 { // 20 ms each: 2.02 s
		if err := s.AddAudio(200, 20*timeline.Millisecond); err != nil {
			t.Fatal(err)
		}
		payload += 200
	}
	for _, bad := range []timeline.Us{0, -1, sec + 1} {
		if err := s.AddAudio(200, bad); !errors.Is(err, ErrConfig) {
			t.Fatalf("audio frame of %s: %v", bad, err)
		}
	}
	header, order, err := s.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if string(header[4:8]) != "ftyp" || string(header[len(header)-4:]) != "mdat" {
		t.Fatal("not the head of an MP4 file")
	}
	if got := uint64(binary.BigEndian.Uint32(header[len(header)-8:])); got != 8+payload {
		t.Fatalf("mdat of %d bytes for %d of chunks", got, payload)
	}
	// 60 frames in two chunks of a second, 101 audio frames in three
	want := []mp4mux.ChunkRef{{Track: 0, First: 0, Count: 30}, {Track: 1, First: 0, Count: 50}, {Track: 0, First: 30, Count: 30}, {Track: 1, First: 50, Count: 50}, {Track: 1, First: 100, Count: 1}}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("%+v", order)
	}
	// 30 fps is 3000 ticks of 90000, for every frame
	if md := boxAt(t, header, "mdhd", 0); binary.BigEndian.Uint32(md[12:]) != 90000 || binary.BigEndian.Uint32(md[16:]) != 60*3000 {
		t.Fatalf("video mdhd % x", md)
	}
	if st := boxAt(t, header, "stts", 0); !bytes.Equal(st[4:], []byte{0, 0, 0, 1, 0, 0, 0, 60, 0, 0, 0x0b, 0xb8}) {
		t.Fatalf("video stts % x", st)
	}
	// Opus runs at 48 kHz: 960 samples a frame
	if st := boxAt(t, header, "stts", 1); !bytes.Equal(st[4:], []byte{0, 0, 0, 1, 0, 0, 0, 101, 0, 0, 0x03, 0xc0}) {
		t.Fatalf("audio stts % x", st)
	}
	if d := boxAt(t, header, "dOps", 0); !bytes.Equal(d, []byte{0, 2, 0x01, 0x38, 0, 0, 0xbb, 0x80, 0, 0, 0}) {
		t.Fatalf("dOps % x", d)
	}
	if c := boxAt(t, header, "colr", 0); !bytes.Equal(c, []byte{'n', 'c', 'l', 'x', 0, 1, 0, 13, 0, 1, 0x80}) {
		t.Fatalf("colr % x", c)
	}
	if a := boxAt(t, header, "avc1", 1); binary.BigEndian.Uint16(a[24:]) != 1280 || binary.BigEndian.Uint16(a[26:]) != 720 {
		t.Fatal("frame size")
	}

	// a finished session takes nothing more
	if err := s.AddVideo(1, true); !errors.Is(err, ErrOrder) {
		t.Fatal(err)
	}
	if err := s.AddAudio(1, 20000); !errors.Is(err, ErrOrder) {
		t.Fatal(err)
	}
	if _, _, err := s.Finish(); !errors.Is(err, ErrOrder) {
		t.Fatal(err)
	}
	if err := s.Configure(v, nil); !errors.Is(err, ErrOrder) {
		t.Fatal(err)
	}
}

func TestFinishWantsEveryFrame(t *testing.T) {
	s := begin(t, film(t))
	if err := s.Configure(Video{AVCC: avcc(t)}, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAudio(10, 20000); !errors.Is(err, ErrOrder) {
		t.Fatalf("audio without an audio track: %v", err)
	}
	for i := range s.Frames() - 1 {
		if err := s.AddVideo(100, i == 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Finish(); !errors.Is(err, ErrFrames) {
		t.Fatalf("59 of 60 frames: %v", err)
	}
	if err := s.AddVideo(0, false); !errors.Is(err, mp4mux.ErrSample) {
		t.Fatalf("an empty chunk: %v", err)
	}
	if err := s.AddVideo(100, false); err != nil {
		t.Fatal(err)
	}
	header, order, err := s.Finish()
	if err != nil || len(order) != 2 || bytes.Contains(header, []byte("soun")) {
		t.Fatalf("%v %+v", err, order)
	}
}

func TestAudioConfigurations(t *testing.T) {
	asc := []byte{0x12, 0x10}
	frames := func(a *Audio, length timeline.Us) []byte {
		t.Helper()
		s := begin(t, film(t))
		if err := s.Configure(Video{AVCC: avcc(t)}, a); err != nil {
			t.Fatal(err)
		}
		for i := range s.Frames() {
			if err := s.AddVideo(9, i == 0); err != nil {
				t.Fatal(err)
			}
		}
		for range 3 {
			if err := s.AddAudio(9, length); err != nil {
				t.Fatal(err)
			}
		}
		header, _, err := s.Finish()
		if err != nil {
			t.Fatal(err)
		}
		return header
	}
	// AAC: the encoder reports 1024 samples as whole microseconds
	for _, c := range []struct {
		rate   int
		length timeline.Us
	}{{48000, 21333}, {44100, 23220}, {32000, 32000}} {
		h := frames(&Audio{Codec: "mp4a.40.2", SampleRate: c.rate, Channels: 2, Description: asc}, c.length)
		if st := boxAt(t, h, "stts", 1); !bytes.Equal(st[4:], []byte{0, 0, 0, 1, 0, 0, 0, 3, 0, 0, 4, 0}) {
			t.Errorf("%d Hz: stts % x", c.rate, st)
		}
		if md := boxAt(t, h, "mdhd", 1); int(binary.BigEndian.Uint32(md[12:])) != c.rate {
			t.Errorf("%d Hz: mdhd % x", c.rate, md)
		}
		if !bytes.Contains(h, []byte("mp4a")) || !bytes.Contains(h, []byte("esds")) {
			t.Errorf("%d Hz: no mp4a entry", c.rate)
		}
	}
	// Opus without its header: the page's numbers stand in, and nothing is skipped
	h := frames(&Audio{Codec: "opus", SampleRate: 44100, Channels: 1}, 10*timeline.Millisecond)
	if d := boxAt(t, h, "dOps", 0); !bytes.Equal(d, []byte{0, 1, 0, 0, 0, 0, 0xac, 0x44, 0, 0, 0}) {
		t.Fatalf("dOps % x", d)
	}
	if st := boxAt(t, h, "stts", 1); !bytes.Equal(st[4:], []byte{0, 0, 0, 1, 0, 0, 0, 3, 0, 0, 0x01, 0xe0}) {
		t.Fatalf("stts % x", st)
	}
	if bytes.Contains(h, []byte("elst")) {
		t.Fatal("an edit list with nothing to skip")
	}

	for name, a := range map[string]Audio{
		"codec":       {Codec: "vorbis", SampleRate: 48000, Channels: 2},
		"no codec":    {SampleRate: 48000, Channels: 2},
		"rate":        {Codec: "opus", Channels: 2},
		"huge rate":   {Codec: "opus", SampleRate: 1 << 32, Channels: 2},
		"channels":    {Codec: "opus", SampleRate: 48000},
		"many":        {Codec: "opus", SampleRate: 48000, Channels: 256},
		"opus head":   {Codec: "opus", SampleRate: 48000, Channels: 2, Description: []byte("nonsense")},
		"aac no asc":  {Codec: "mp4a.40.2", SampleRate: 48000, Channels: 2},
		"aac 96 kHz":  {Codec: "mp4a.40.2", SampleRate: 96000, Channels: 2, Description: asc},
		"opus 3 chan": {Codec: "opus", SampleRate: 48000, Channels: 3},
	} {
		s := begin(t, film(t))
		if err := s.Configure(Video{AVCC: avcc(t)}, &a); err == nil {
			t.Errorf("%s: accepted", name)
		}
		// a refused configuration leaves the session unconfigured, not broken
		if err := s.Configure(Video{AVCC: avcc(t)}, nil); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	s := begin(t, film(t))
	if err := s.Configure(Video{AVCC: []byte{1, 2, 3}}, nil); !errors.Is(err, mp4mux.ErrConfig) {
		t.Fatal(err)
	}
}

func TestExportComposeAppliesTransformAndEvenSize(t *testing.T) {
	p := film(t)
	// Odd project dimensions (1081x1351) round down to even (1080x1350) for H.264.
	var err error
	p, err = p.SetFrame(1081, 1351)
	if err != nil {
		t.Fatal(err)
	}
	vidClip := p.Tracks[1].Clips[0].ID
	imgClip := p.Tracks[1].Clips[1].ID
	trV := timeline.Transform{Scale: timeline.ScaleFill, Rotation: 90, FlipH: true}
	trI := timeline.Transform{Scale: timeline.ScaleFit, Rotation: 270, FlipV: true}
	p, err = p.SetTransform(vidClip, trV)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.SetTransform(imgClip, trI)
	if err != nil {
		t.Fatal(err)
	}

	s := begin(t, p)
	w, h := s.Size()
	if w != 1080 || h != 1350 {
		t.Fatalf("export size %dx%d, want 1080x1350", w, h)
	}
	// Video clip at t=0.5s uses the exact export-size Place matrix.
	fv := s.Compose(sec / 2)
	wantV := timeline.Place(640, 360, 1080, 1350, trV).Matrix
	if len(fv.Videos) != 1 || fv.Videos[0].Transform != trV || fv.Videos[0].Matrix == nil || *fv.Videos[0].Matrix != wantV {
		t.Fatalf("video layer: %+v, want matrix %v", fv.Videos, wantV)
	}
	// Image clip at t=1.5s uses the exact export-size Place matrix.
	fi := s.Compose(3 * sec / 2)
	wantI := timeline.Place(10, 10, 1080, 1350, trI).Matrix
	if len(fi.Videos) != 1 || !fi.Videos[0].Image || fi.Videos[0].Transform != trI || fi.Videos[0].Matrix == nil || *fi.Videos[0].Matrix != wantI {
		t.Fatalf("image layer: %+v, want matrix %v", fi.Videos, wantI)
	}
}

func TestExportStackedTextTracksCaptionsAndVisibility(t *testing.T) {
	p := film(t)
	var err error
	var t2, capID string
	if p, t2, err = p.AddTrack(timeline.TrackText); err != nil {
		t.Fatal(err)
	}
	if p, _, err = p.AddText(t2, 0, sec, timeline.Overlay{Text: "Watermark"}); err != nil {
		t.Fatal(err)
	}
	if p, capID, err = p.AddTrack(timeline.TrackCaption); err != nil {
		t.Fatal(err)
	}
	if p, _, err = p.AddSubtitles(capID, []timeline.SubtitleCue{{Start: 0, Duration: sec, Text: "Subtitle"}}); err != nil {
		t.Fatal(err)
	}

	// Burn-in ON: draws bottom-to-top: T1 ("Title"), T2 ("Watermark"), Captions ("Subtitle").
	sOn, err := BeginWithOptions("on", p, Options{HideCaptions: false})
	if err != nil {
		t.Fatal(err)
	}
	fOn := sOn.Compose(sec / 2)
	if len(fOn.Texts) != 3 || fOn.Texts[0].Text != "Title" || fOn.Texts[1].Text != "Watermark" || fOn.Texts[2].Text != "Subtitle" || !fOn.Texts[2].Caption {
		t.Fatalf("burn-in ON order: %+v", fOn.Texts)
	}

	// Burn-in OFF: hides ONLY Captions; T1 and T2 both remain visible.
	sOff, err := BeginWithOptions("off", p, Options{HideCaptions: true})
	if err != nil {
		t.Fatal(err)
	}
	fOff := sOff.Compose(sec / 2)
	if len(fOff.Texts) != 2 || fOff.Texts[0].Text != "Title" || fOff.Texts[1].Text != "Watermark" {
		t.Fatalf("burn-in OFF: %+v", fOff.Texts)
	}

	// Hiding T2 omits only Watermark while keeping T1 and Captions visible.
	pHidden, err := p.SetMute(t2, true)
	if err != nil {
		t.Fatal(err)
	}
	sHid, err := Begin("hid", pHidden)
	if err != nil {
		t.Fatal(err)
	}
	fHid := sHid.Compose(sec / 2)
	if len(fHid.Texts) != 2 || fHid.Texts[0].Text != "Title" || fHid.Texts[1].Text != "Subtitle" {
		t.Fatalf("hidden T2: %+v", fHid.Texts)
	}
}
