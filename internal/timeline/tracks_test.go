package timeline

import (
	"errors"
	"math"
	"slices"
	"testing"
)

// kinds lists the kinds of a project's tracks, top to bottom.
func kinds(p Project) []TrackKind {
	var out []TrackKind
	for _, t := range p.Tracks {
		out = append(out, t.Kind)
	}
	return out
}

func TestAddTrackPlacesItByKind(t *testing.T) {
	p := New("lanes")
	p, v2, err := p.AddTrack(TrackVideo)
	if err != nil {
		t.Fatal(err)
	}
	// A new video track is the top one: its clips draw over the others.
	if p.Tracks[1].ID != v2 || p.Tracks[2].ID != vt {
		t.Fatalf("video track not on top: %v", kinds(p))
	}
	p, a2, _ := p.AddTrack(TrackAudio)
	p, m2, _ := p.AddTrack(TrackMusic)
	p, t2, _ := p.AddTrack(TrackText)
	p, cap1, _ := p.AddTrack(TrackCaption)
	want := []TrackKind{TrackCaption, TrackText, TrackText, TrackVideo, TrackVideo, TrackAudio, TrackAudio, TrackMusic, TrackMusic}
	if !slices.Equal(kinds(p), want) {
		t.Fatalf("order %v, want %v", kinds(p), want)
	}
	// Caption goes at the very top, new text goes above existing text so it
	// draws over it, and audio/music go below theirs.
	if p.Tracks[0].ID != cap1 || p.Tracks[1].ID != t2 || p.Tracks[6].ID != a2 || p.Tracks[8].ID != m2 {
		t.Fatalf("track order unexpected: %+v", p.Tracks)
	}
	// Removing the caption track is allowed.
	if q, err := p.RemoveTrack(cap1); err != nil || q.Validate() != nil || len(q.Tracks) != len(p.Tracks)-1 {
		t.Fatalf("remove caption track: %v", err)
	}
	// Renaming a track updates its Name; blank resets to default.
	if q, err := p.RenameTrack(t2, "  Watermark  "); err != nil || q.Tracks[1].Name != "Watermark" {
		t.Fatalf("rename track: %v %+v", err, q.Tracks[1])
	} else if q2, err := q.RenameTrack(t2, "   "); err != nil || q2.Tracks[1].Name != "Text" {
		t.Fatalf("reset track name: %v %+v", err, q2.Tracks[1])
	}
	for _, tr := range p.Tracks {
		if tr.Volume != 1 || tr.Muted || tr.Clips == nil || tr.Name == "" {
			t.Fatalf("new track %+v", tr)
		}
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.AddTrack("bogus"); !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("bogus kind: %v", err)
	}

	// The first sound track of a film that has none goes where a new
	// project has it: audio under the video, music under the audio.
	q := New("bare")
	q, _ = q.RemoveTrack(at)
	q, _ = q.RemoveTrack(mt)
	if !slices.Equal(kinds(q), []TrackKind{TrackText, TrackVideo}) {
		t.Fatalf("after removing the sound tracks: %v", kinds(q))
	}
	if err := q.Validate(); err != nil {
		t.Fatalf("a film without sound tracks: %v", err)
	}
	q, _, _ = q.AddTrack(TrackMusic)
	q, _, _ = q.AddTrack(TrackAudio)
	if !slices.Equal(kinds(q), []TrackKind{TrackText, TrackVideo, TrackAudio, TrackMusic}) {
		t.Fatalf("sound tracks back: %v", kinds(q))
	}
}

func TestAddTrackStopsAtMaxLanes(t *testing.T) {
	p := New("many")
	for i := 1; i < MaxLanes; i++ {
		var err error
		if p, _, err = p.AddTrack(TrackVideo); err != nil {
			t.Fatalf("track %d: %v", i+1, err)
		}
	}
	if _, _, err := p.AddTrack(TrackVideo); !errors.Is(err, ErrTooMany) {
		t.Fatalf("one video track too many: %v", err)
	}
	if _, _, err := p.AddTrack(TrackAudio); err != nil {
		t.Fatalf("the limit is for each kind: %v", err)
	}
}

func TestRemoveTrack(t *testing.T) {
	p, vid, _, aud, _ := fixture(t)
	p, _, _ = p.AddClip(vt, vid, 0)
	p, _, _ = p.AddClip(at, aud, 0)
	for _, id := range []string{vt, tt} {
		if _, err := p.RemoveTrack(id); !errors.Is(err, ErrLastTrack) {
			t.Fatalf("removing the last track %s: %v", id, err)
		}
	}
	if _, err := p.RemoveTrack("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	q, err := p.RemoveTrack(at)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := q.Track(at); ok || q.ClipCount() != 1 {
		t.Fatalf("the track and its clips stay: %+v", q.Tracks)
	}
	if _, ok := p.Track(at); !ok || p.ClipCount() != 2 {
		t.Fatal("receiver changed")
	}
	// With a second video track, either may go, but not both.
	p, v2, _ := p.AddTrack(TrackVideo)
	q, err = p.RemoveTrack(vt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.RemoveTrack(v2); !errors.Is(err, ErrLastTrack) {
		t.Fatalf("the video track left: %v", err)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSetFades(t *testing.T) {
	p, vid, img, aud, _ := fixture(t)
	p, v, _ := p.AddClip(vt, vid, 0)
	p, i, _ := p.AddClip(vt, img, 10*Second)
	p, a, _ := p.AddClip(at, aud, 0)
	p, tx, _ := p.AddText(tt, 0, 2*Second, Overlay{Text: "x"})
	for _, id := range []string{v, i, a} {
		q, err := p.SetFades(id, Second, 500*ms)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		_, c, _ := q.FindClip(id)
		if in, out := c.Fades(); c.FadeIn != Second || c.FadeOut != 500*ms || in != Second || out != 500*ms {
			t.Fatalf("%s: %+v", id, c)
		}
		if err := q.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	// A text keeps its fades in its overlay, and SetFades sets them there.
	q, err := p.SetFades(tx, 300*ms, 700*ms)
	if err != nil {
		t.Fatal(err)
	}
	_, c, _ := q.FindClip(tx)
	if c.FadeIn != 0 || c.FadeOut != 0 || c.Overlay.FadeIn != 300*ms || c.Overlay.FadeOut != 700*ms {
		t.Fatalf("text fades %+v %+v", c, c.Overlay)
	}
	if _, pc, _ := p.FindClip(tx); pc.Overlay.FadeIn != 0 {
		t.Fatal("receiver's overlay changed")
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	// Together they are as long as the clip at most.
	if _, err := p.SetFades(a, 2*Second, 2*Second); err != nil {
		t.Fatalf("fades that fill the clip: %v", err)
	}
	for _, bad := range [][2]Us{{-1, 0}, {0, -1}, {3 * Second, 2 * Second}, {5 * Second, 0}} {
		if _, err := p.SetFades(a, bad[0], bad[1]); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("fades %v: %v", bad, err)
		}
	}
	if _, err := p.SetFades("nope", 0, 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestTrimAndSplitKeepFadesInsideTheClip(t *testing.T) {
	p, vid, _, _, _ := fixture(t)
	p, v, _ := p.AddClip(vt, vid, 0)
	p, _ = p.SetFades(v, 2*Second, 3*Second)

	q, err := p.TrimClip(v, Tail, -7*Second) // 3 s left for 5 s of fades
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := q.FindClip(v); c.FadeIn != 1500*ms || c.FadeOut != 1500*ms {
		t.Fatalf("fades after the trim: %v %v", c.FadeIn, c.FadeOut)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}

	// A cut has no fade: the left part keeps the fade in, the right part
	// the fade out, each as long as its part at most.
	q, right, err := p.SplitClip(v, Second)
	if err != nil {
		t.Fatal(err)
	}
	_, l, _ := q.FindClip(v)
	_, r, _ := q.FindClip(right)
	if l.FadeIn != Second || l.FadeOut != 0 || r.FadeIn != 0 || r.FadeOut != 3*Second {
		t.Fatalf("fades after the cut: left %v/%v right %v/%v", l.FadeIn, l.FadeOut, r.FadeIn, r.FadeOut)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSetClipMute(t *testing.T) {
	p, vid, img, aud, _ := fixture(t)
	p, v, _ := p.AddClip(vt, vid, 0)
	p, i, _ := p.AddClip(vt, img, 10*Second)
	p, a, _ := p.AddClip(at, aud, 0)
	p, tx, _ := p.AddText(tt, 0, Second, Overlay{Text: "x"})
	for _, id := range []string{v, a} {
		q, err := p.SetClipMute(id, true)
		if err != nil {
			t.Fatal(err)
		}
		if _, c, _ := q.FindClip(id); !c.Muted {
			t.Fatalf("%s is not muted", id)
		}
		for _, layer := range q.Compose(Second).Audio {
			if layer.ClipID == id {
				t.Fatalf("a muted clip sounds: %+v", layer)
			}
		}
		if q, _ = q.SetClipMute(id, false); len(q.Compose(Second).Audio) != 2 {
			t.Fatalf("unmuted, it does not sound: %+v", q.Compose(Second).Audio)
		}
	}
	// A muted video still shows.
	q, _ := p.SetClipMute(v, true)
	if f := q.Compose(Second); len(f.Videos) != 1 || f.Videos[0].ClipID != v {
		t.Fatalf("a muted video does not show: %+v", f.Videos)
	}
	for _, id := range []string{i, tx} {
		if _, err := p.SetClipMute(id, true); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("muting a clip with no sound (%s): %v", id, err)
		}
	}
	if _, err := p.SetClipMute("nope", true); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestDuplicateClip(t *testing.T) {
	p, vid, _, aud, _ := fixture(t)
	p, v, _ := p.AddClip(vt, vid, 0)
	p, _ = p.SetFades(v, Second, Second)
	p, _ = p.SetClipMute(v, true)

	q, twin, err := p.DuplicateClip(v)
	if err != nil {
		t.Fatal(err)
	}
	_, c, _ := q.FindClip(twin)
	if c.Start != 10*Second || c.Duration != 10*Second || c.AssetID != vid || c.FadeIn != Second || !c.Muted || twin == v {
		t.Fatalf("the copy: %+v", c)
	}
	// With no room right after it, the copy goes to the end of the track.
	q, far, _ := q.AddClip(vt, vid, 40*Second)
	q, _ = q.TrimClip(twin, Tail, -5*Second) // a gap of 25 s after the copy: room for it
	q, third, err := q.DuplicateClip(v)
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := q.FindClip(third); c.Start != 50*Second {
		t.Fatalf("no room after the clip: copy at %v, want the end of the track", c.Start)
	}
	_ = far
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}

	// A text's copy has an overlay of its own.
	p, tx, _ := p.AddText(tt, 0, Second, Overlay{Text: "x"})
	q, twin, err = p.DuplicateClip(tx)
	if err != nil {
		t.Fatal(err)
	}
	_, a, _ := q.FindClip(tx)
	_, b, _ := q.FindClip(twin)
	if a.Overlay == b.Overlay || b.Overlay.Text != "x" || b.Start != Second || twin[0] != 't' {
		t.Fatalf("text copy %+v %+v", b, b.Overlay)
	}
	_ = aud
	if _, _, err := p.DuplicateClip("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestDetachAudio(t *testing.T) {
	p, vid, img, aud, _ := fixture(t)
	p, v, _ := p.AddClip(vt, vid, 2*Second)
	p, _ = p.TrimClip(v, Head, Second) // starts at 3 s, one second into its file
	p, _ = p.SetFades(v, 500*ms, 250*ms)

	q, sound, err := p.DetachAudio(v)
	if err != nil {
		t.Fatal(err)
	}
	tr, s, ok := q.FindClip(sound)
	_, pic, _ := q.FindClip(v)
	if !ok || tr.ID != at || s.AssetID != vid || s.Start != 3*Second || s.In != Second || s.Duration != 9*Second || s.FadeIn != 500*ms || s.FadeOut != 250*ms || s.Muted {
		t.Fatalf("the sound's clip: track %q %+v", tr.ID, s)
	}
	if !pic.Muted {
		t.Fatal("the video clip still sounds")
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	// The film sounds as before: once, from the audio track.
	f := q.Compose(5 * Second)
	if len(f.Videos) != 1 || len(f.Audio) != 1 || f.Audio[0].ClipID != sound || f.Audio[0].TrackID != at || f.Audio[0].SourceTime != 3*Second {
		t.Fatalf("after detaching: %+v", f)
	}
	if _, pc, _ := p.FindClip(v); pc.Muted || p.ClipCount() != 1 {
		t.Fatal("receiver changed")
	}
	// A muted clip has no sound left to detach.
	if _, _, err := q.DetachAudio(v); !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("detaching twice: %v", err)
	}

	// With the audio track taken, the sound goes to a new audio track, and
	// never among the music; the next one finds room on the track just made.
	busy, _, _ := p.AddClip(at, aud, 4*Second)
	q, sound, err = busy.DetachAudio(v)
	if err != nil {
		t.Fatal(err)
	}
	tr, _, _ = q.FindClip(sound)
	if tr.Kind != TrackAudio || tr.ID == at || len(q.Tracks) != 5 || kinds(q)[2] != TrackAudio {
		t.Fatalf("with the audio track taken, the sound is on %q of %v", tr.ID, kinds(q))
	}
	if _, pic, _ := q.FindClip(v); !pic.Muted {
		t.Fatal("the video clip still sounds after a track was added")
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	q, w, _ := q.AddClip(vt, vid, 40*Second)
	q, sound, err = q.DetachAudio(w)
	if tr, _, _ := q.FindClip(sound); err != nil || tr.ID != at || len(q.Tracks) != 5 {
		t.Fatalf("a sound with room on the first audio track is on %q: %v", tr.ID, err)
	}
	// With every audio track there can be taken, there is nowhere to put it.
	full := busy
	for full.kindCount(TrackAudio) < MaxLanes {
		var id string
		full, id, _ = full.AddTrack(TrackAudio)
		full, _, _ = full.AddClip(id, aud, 4*Second)
	}
	if got, _, err := full.DetachAudio(v); !errors.Is(err, ErrTooMany) || got.ClipCount() != full.ClipCount() {
		t.Fatalf("with no audio track to be had: %v", err)
	}

	// Only a video has sound to detach.
	p, i, _ := p.AddClip(vt, img, 20*Second)
	p, a, _ := p.AddClip(at, aud, 20*Second)
	for _, id := range []string{i, a} {
		if _, _, err := p.DetachAudio(id); !errors.Is(err, ErrWrongTrack) {
			t.Errorf("detaching from %s: %v", id, err)
		}
	}
	if _, _, err := p.DetachAudio("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

// The sound of a video on a sound track moves between sound tracks and
// never back among the pictures; a picture never goes among the sounds.
func TestClipsMoveAmongTracksOfTheirKind(t *testing.T) {
	p, vid, _, _, _ := fixture(t)
	p, v, _ := p.AddClip(vt, vid, 0)
	p, sound, _ := p.DetachAudio(v)
	p, v2, _ := p.AddTrack(TrackVideo)

	if q, err := p.MoveClipToTrack(v, v2, Second); err != nil {
		t.Fatalf("video to another video track: %v", err)
	} else if tr, _, _ := q.FindClip(v); tr.ID != v2 {
		t.Fatalf("the clip is on %q", tr.ID)
	}
	if _, err := p.MoveClipToTrack(v, mt, 0); !errors.Is(err, ErrWrongTrack) {
		t.Fatalf("a video clip on a music track: %v", err)
	}
	if q, err := p.MoveClipToTrack(sound, mt, 0); err != nil {
		t.Fatalf("a video's sound to the music track: %v", err)
	} else if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveClipToTrack(sound, v2, 0); !errors.Is(err, ErrWrongTrack) {
		t.Fatalf("a video's sound on a video track: %v", err)
	}
}

func TestComposeLayersVideoTracksAndFades(t *testing.T) {
	p, vid, img, aud, _ := fixture(t)
	p, base, _ := p.AddClip(vt, vid, 0)
	p, v2, _ := p.AddTrack(TrackVideo)
	p, over, _ := p.AddClip(v2, img, 2*Second) // a picture over the video, from 2 s to 7 s
	p, _ = p.SetFades(over, Second, 2*Second)
	p, voice, _ := p.AddClip(at, aud, 0)
	p, _ = p.SetFades(voice, 2*Second, Second)
	p, _ = p.SetVolume(at, 0.5)

	f := p.Compose(Second)
	if len(f.Videos) != 1 || f.Videos[0].ClipID != base || f.Videos[0].Alpha != 1 {
		t.Fatalf("under the lower track alone: %+v", f.Videos)
	}
	// The upper track draws last, over the lower one, at its fade's level.
	f = p.Compose(2500 * ms)
	if len(f.Videos) != 2 || f.Videos[0].ClipID != base || f.Videos[1].ClipID != over || !f.Videos[1].Image {
		t.Fatalf("two layers, bottom to top: %+v", f.Videos)
	}
	if f.Videos[0].Alpha != 1 || f.Videos[1].Alpha != 0.5 {
		t.Fatalf("alpha: base %v, overlay %v", f.Videos[0].Alpha, f.Videos[1].Alpha)
	}
	if got := p.Compose(6 * Second).Videos[1].Alpha; got != 0.5 {
		t.Fatalf("half way out: %v", got)
	}
	if got := p.Compose(4 * Second).Videos[1].Alpha; got != 1 {
		t.Fatalf("between the fades: %v", got)
	}
	// The voice rises to the volume of its track, and falls from it.
	gain := func(at Us) float64 {
		for _, a := range p.Compose(at).Audio {
			if a.ClipID == voice {
				return a.Gain
			}
		}
		return -1
	}
	for at, want := range map[Us]float64{0: 0, Second: 0.25, 2 * Second: 0.5, 3500 * ms: 0.25, 500 * ms: 0.5 * Ease(0.25)} {
		if got := gain(at); math.Abs(got-want) > 1e-12 {
			t.Errorf("gain at %v: %v, want %v", at, got, want)
		}
	}
	// A picture has no sound, whatever its track plays.
	for _, a := range p.Compose(3 * Second).Audio {
		if a.ClipID == over {
			t.Fatalf("a picture sounds: %+v", a)
		}
	}
}

func TestEase(t *testing.T) {
	for x, want := range map[float64]float64{-1: 0, 0: 0, 0.5: 0.5, 1: 1, 2: 1} {
		if got := Ease(x); got != want {
			t.Errorf("Ease(%v) = %v, want %v", x, got, want)
		}
	}
	last := 0.0
	for i := 1; i <= 100; i++ {
		x := float64(i) / 100
		got := Ease(x)
		if got <= last || math.Abs(got+Ease(1-x)-1) > 1e-12 {
			t.Fatalf("Ease(%v) = %v: not rising, or not even about its middle", x, got)
		}
		last = got
	}
	if Ease(0.1) >= 0.1 || Ease(0.9) <= 0.9 {
		t.Fatal("the curve is not gentle at its ends")
	}
}
