package timeline

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"math"
	"testing"
)

// mixture is a project with a video that has sound, a voice on the audio
// track and a piece of music, all playing at 1 s: the three tracks that sound.
func mixture(t *testing.T) (Project, string, string, string) {
	t.Helper()
	p, vid, _, aud, mus := fixture(t)
	p, vc, err := p.AddClip(vt, vid, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, ac, err := p.AddClip(at, aud, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, mc, err := p.AddClip(mt, mus, 0)
	if err != nil {
		t.Fatal(err)
	}
	return p, vc, ac, mc
}

// heard maps the track of each sound that plays at t to its gain.
func heard(p Project, at Us) map[string]float64 {
	out := map[string]float64{}
	for _, l := range p.Compose(at).Audio {
		out[l.TrackID] = l.Gain
	}
	return out
}

func TestSoloSemantics(t *testing.T) {
	p, _, _, _ := mixture(t)
	if p.Soloing() {
		t.Fatal("a new project is soloing")
	}
	// No solo: every track sounds.
	if got := heard(p, Second); len(got) != 3 {
		t.Fatalf("without a solo: %v", got)
	}
	// One solo: only that track.
	one, err := p.SetSolo(at, true)
	if err != nil {
		t.Fatal(err)
	}
	if !one.Soloing() || !mustTrack(t, one, at).Solo || mustTrack(t, p, at).Solo {
		t.Fatal("SetSolo changed the wrong project or track")
	}
	if got := heard(one, Second); len(got) != 1 || got[at] != 1 {
		t.Fatalf("one solo: %v", got)
	}
	// Several solos: exactly those.
	two, _ := one.SetSolo(mt, true)
	if got := heard(two, Second); len(got) != 2 || got[at] != 1 || got[mt] != 1 || got[vt] != 0 {
		t.Fatalf("two solos: %v", got)
	}
	// A soloed track that is muted is silent, and so are the others.
	muted, _ := one.SetMute(at, true)
	if got := heard(muted, Second); len(got) != 0 {
		t.Fatalf("solo and mute: %v", got)
	}
	// The volume of a soloed track still applies.
	loud, _ := one.SetVolume(at, 0.5)
	if got := heard(loud, Second); got[at] != 0.5 || len(got) != 1 {
		t.Fatalf("solo and volume: %v", got)
	}
	// Taking the solo off brings the others back.
	off, _ := two.SetSolo(at, false)
	off, _ = off.SetSolo(mt, false)
	if off.Soloing() || len(heard(off, Second)) != 3 {
		t.Fatal("unsolo did not bring the others back")
	}
	for _, id := range []string{tt, "nope"} {
		if _, err := p.SetSolo(id, true); err == nil {
			t.Errorf("SetSolo(%q) was taken", id)
		}
	}
	if _, err := p.SetSolo(tt, true); !errors.Is(err, ErrWrongTrack) {
		t.Errorf("solo on text: %v", err)
	}
	if _, err := p.SetSolo("nope", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("solo on nothing: %v", err)
	}
	// Audible answers the same.
	if !one.Audible(mustTrack(t, one, at)) || one.Audible(mustTrack(t, one, vt)) || one.Audible(mustTrack(t, one, tt)) {
		t.Error("Audible disagrees with Compose")
	}
}

func mustTrack(t *testing.T, p Project, id string) Track {
	t.Helper()
	tr, ok := p.Track(id)
	if !ok {
		t.Fatalf("no track %q", id)
	}
	return tr
}

func TestSoloAcrossTransitionSound(t *testing.T) {
	// The sound a video track plays while a dissolve joins two clips is
	// silenced by a solo elsewhere, as any other.
	p, vid, _, _, _ := fixture(t)
	p, c1, _ := p.AddClip(vt, vid, 0)
	p, err := p.TrimClip(c1, Tail, -2*Second) // its source runs on past the cut
	if err != nil {
		t.Fatal(err)
	}
	p, c2, _ := p.AddClip(vt, vid, 8*Second)
	p, err = p.SetClipTransition(c2, Transition{Kind: TransitionDissolve, Duration: Second})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(p.Compose(8 * Second).Audio); n != 2 {
		t.Fatalf("a dissolve sounds %d clips, want 2", n)
	}
	p, _ = p.SetSolo(at, true)
	if n := len(p.Compose(8 * Second).Audio); n != 0 {
		t.Fatalf("a solo elsewhere left %d sounds", n)
	}
}

func TestClipGain(t *testing.T) {
	p, vc, ac, mc := mixture(t)
	for _, id := range []string{vc, ac, mc} {
		if _, c, _ := p.FindClip(id); c.Gain != 0 || c.EffectiveGain() != 1 {
			t.Fatalf("a new clip has gain %v (%v)", c.Gain, c.EffectiveGain())
		}
	}
	q, err := p.SetClipGain(ac, 1.5)
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := q.FindClip(ac); c.Gain != 1.5 || c.EffectiveGain() != 1.5 {
		t.Fatalf("gain 1.5 was kept as %v", c.Gain)
	}
	if _, c, _ := p.FindClip(ac); c.Gain != 0 {
		t.Fatal("SetClipGain changed its receiver")
	}
	// Effective gain is the product of volume, gain and fade.
	q, _ = q.SetVolume(at, 0.5)
	if g := heard(q, Second)[at]; !approx(g, 0.75) {
		t.Fatalf("volume 0.5 × gain 1.5 = %v", g)
	}
	q, _ = q.SetFades(ac, Second, 0)
	if g := heard(q, 500*Millisecond)[at]; !approx(g, 0.75*Ease(0.5)) {
		t.Fatalf("with a fade: %v", g)
	}
	// Unity is kept as nothing: 1 and 0 say the same thing.
	u, _ := q.SetClipGain(ac, 1)
	if _, c, _ := u.FindClip(ac); c.Gain != 0 {
		t.Fatalf("gain 1 kept as %v", c.Gain)
	}
	// Zero is kept as the softest gain, not as unity.
	z, err := p.SetClipGain(ac, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := z.FindClip(ac); c.Gain != MinGain || c.EffectiveGain() >= 0.01 {
		t.Fatalf("gain 0 kept as %v", c.Gain)
	}
	if err := z.Validate(); err != nil {
		t.Fatal(err)
	}
	// The video's own sound takes a gain too; a muted or blocked clip stays silent.
	v, _ := p.SetClipGain(vc, 2)
	if g := heard(v, Second)[vt]; g != 2 {
		t.Fatalf("video gain 2: %v", g)
	}
	m, _ := v.SetClipMute(vc, true)
	if _, ok := heard(m, Second)[vt]; ok {
		t.Fatal("a muted clip with gain is heard")
	}
	s, _ := v.SetSolo(at, true)
	if _, ok := heard(s, Second)[vt]; ok {
		t.Fatal("a clip blocked by another track's solo is heard")
	}
	// Bad values and clips with no sound.
	for _, g := range []float64{-0.1, 2.0001, math.NaN(), math.Inf(1)} {
		if _, err := p.SetClipGain(ac, g); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("gain %v: %v", g, err)
		}
	}
	if _, err := p.SetClipGain("nope", 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("gain of nothing: %v", err)
	}
	p, _, img, _, _ := func() (Project, string, string, string, string) { return fixture(t) }()
	p, ic, _ := p.AddClip(vt, img, 0)
	p, xc, _ := p.AddText(tt, 0, Second, Overlay{Text: "x"})
	for _, id := range []string{ic, xc} {
		if _, err := p.SetClipGain(id, 1.2); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("gain of a clip with no sound %s: %v", id, err)
		}
	}
}

func TestGainSurvivesEditing(t *testing.T) {
	p, vc, ac, _ := mixture(t)
	p, _ = p.SetClipGain(ac, 1.5)
	p, _ = p.SetClipGain(vc, 0.5)
	// Split keeps it on both halves, a copy keeps it, detach carries it to the sound.
	q, right, err := p.SplitClip(ac, Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{ac, right} {
		if _, c, _ := q.FindClip(id); c.Gain != 1.5 {
			t.Fatalf("a half of a split has gain %v", c.Gain)
		}
	}
	d, twin, _ := p.DuplicateClip(ac)
	if _, c, _ := d.FindClip(twin); c.Gain != 1.5 {
		t.Fatalf("a copy has gain %v", c.Gain)
	}
	det, sound, err := p.DetachAudio(vc)
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := det.FindClip(sound); c.Gain != 0.5 {
		t.Fatalf("detached sound has gain %v", c.Gain)
	}
	if err := det.Validate(); err != nil {
		t.Fatal(err)
	}
	// A frozen frame has no gain, whatever clip it was made from.
	fz, fid, err := p.FreezeFrameAt(vc, 3*Second, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := fz.FindClip(fid); c.Gain != 0 {
		t.Fatalf("a freeze frame has gain %v", c.Gain)
	}
	if err := fz.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPeakGainAndNormalize(t *testing.T) {
	for _, tc := range []struct {
		peak float64
		want float64
		ok   bool
	}{
		{1, NormalizeTarget, true},
		{0.5, NormalizeTarget / 0.5, true},
		{0.25, NormalizeMax, true}, // a quiet clip stops at +6 dB
		{0.001, NormalizeMax, true},
		{10, NormalizeMin, true}, // a hot one stops at 0.1
		{0.891, 1, true},
		{0, 1, false},
		{1e-9, 1, false},
		{math.NaN(), 1, false},
		{math.Inf(1), 1, false},
		{-1, 1, false},
	} {
		g, ok := PeakGain(tc.peak)
		if ok != tc.ok || !approx(g, tc.want) {
			t.Errorf("PeakGain(%v) = %v, %v; want %v, %v", tc.peak, g, ok, tc.want, tc.ok)
		}
	}
	// -12 dB (0.251) is brought to about 0.891 by about 3.55×, stopped at 2.
	p, _, ac, _ := mixture(t)
	q, g, err := p.NormalizeClip(ac, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if !approx(g, 1.782) {
		t.Fatalf("normalize of a peak of 0.5: %v", g)
	}
	if _, c, _ := q.FindClip(ac); c.Gain != g {
		t.Fatalf("stored %v, returned %v", c.Gain, g)
	}
	if peak := 0.5 * g; math.Abs(peak-NormalizeTarget) > 0.001 {
		t.Fatalf("normalized peak %v", peak)
	}
	_, g, _ = p.NormalizeClip(ac, 0.2512)
	if g != MaxGain {
		t.Fatalf("a -12 dB clip: %v", g)
	}
	// A peak of the target leaves the gain at unity, which is no gain.
	q, g, _ = p.NormalizeClip(ac, NormalizeTarget)
	if _, c, _ := q.FindClip(ac); g != 1 || c.Gain != 0 {
		t.Fatalf("already normal: %v %v", g, c.Gain)
	}
	if _, _, err := p.NormalizeClip(ac, 0); !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("a silent clip: %v", err)
	}
	if _, _, err := p.NormalizeClip("nope", 0.5); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no clip: %v", err)
	}
}

func TestSoloAndGainUndoRedo(t *testing.T) {
	p, _, ac, _ := mixture(t)
	ed := NewEditor(p)
	if err := ed.Apply(func(p Project) (Project, error) { return p.SetSolo(at, true) }); err != nil {
		t.Fatal(err)
	}
	if err := ed.Apply(func(p Project) (Project, error) { return p.SetClipGain(ac, 1.8) }); err != nil {
		t.Fatal(err)
	}
	got := func() (bool, float64) {
		tr, c, _ := ed.Project().FindClip(ac)
		return tr.Solo, c.Gain
	}
	if s, g := got(); !s || g != 1.8 {
		t.Fatalf("after: %v %v", s, g)
	}
	ed.Undo()
	if s, g := got(); !s || g != 0 {
		t.Fatalf("one undone: %v %v", s, g)
	}
	ed.Undo()
	if s, g := got(); s || g != 0 {
		t.Fatalf("two undone: %v %v", s, g)
	}
	ed.Redo()
	ed.Redo()
	if s, g := got(); !s || g != 1.8 {
		t.Fatalf("redone: %v %v", s, g)
	}
	// A slider's run of gains is one step.
	for _, g := range []float64{1.1, 1.2, 1.3} {
		if err := ed.Coalesce("gain:"+ac, func(p Project) (Project, error) { return p.SetClipGain(ac, g) }); err != nil {
			t.Fatal(err)
		}
	}
	ed.Undo()
	if _, g := got(); g != 1.8 {
		t.Fatalf("a run of gains undid to %v", g)
	}
}

func TestSoloAndGainFormat(t *testing.T) {
	// Defaults are not written: a project that uses neither is the same
	// file as before they existed, in either format.
	p, _, ac, _ := mixture(t)
	p.Normalize()
	plain, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plain, []byte(`"solo"`)) || bytes.Contains(plain, []byte(`"gain"`)) {
		t.Fatalf("defaults are written: %s", plain)
	}
	// A gain of 1 is normalized away; one that says otherwise is kept.
	p.Tracks[2].Clips[0].Gain = 1
	p.Normalize()
	if p.Tracks[2].Clips[0].Gain != 0 {
		t.Fatal("Normalize kept a gain of 1")
	}
	q, _ := p.SetSolo(at, true)
	q, _ = q.SetClipGain(ac, 1.25)
	data, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"solo":true`)) || !bytes.Contains(data, []byte(`"gain":1.25`)) {
		t.Fatalf("solo and gain are not written: %s", data)
	}
	var back Project
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	back.Normalize()
	if err := back.Validate(); err != nil {
		t.Fatal(err)
	}
	if !back.Tracks[2].Solo || back.Tracks[2].Clips[0].Gain != 1.25 {
		t.Fatal("solo and gain did not survive a round trip")
	}
	// A file without either (format 1 or 2) loads with none.
	var old Project
	if err := json.Unmarshal(plain, &old); err != nil {
		t.Fatal(err)
	}
	if old.Soloing() || old.Tracks[2].Clips[0].Gain != 0 {
		t.Fatal("a file without solo or gain has some")
	}
}

func TestSoloAndGainValidation(t *testing.T) {
	p, vc, ac, _ := mixture(t)
	bad := func(what string, edit func(*Project)) {
		t.Helper()
		q := p.Clone()
		edit(&q)
		if err := q.Validate(); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("%s: %v", what, err)
		}
	}
	clipOf := func(q *Project, id string) *Clip {
		ti, ci := q.locate(id)
		return &q.Tracks[ti].Clips[ci]
	}
	bad("solo on text", func(q *Project) { q.Tracks[0].Solo = true })
	bad("negative gain", func(q *Project) { clipOf(q, ac).Gain = -0.5 })
	bad("gain over 2", func(q *Project) { clipOf(q, ac).Gain = 2.5 })
	bad("NaN gain", func(q *Project) { clipOf(q, vc).Gain = math.NaN() })
	bad("gain on text", func(q *Project) {
		r, id, _ := q.AddText(tt, 0, Second, Overlay{Text: "x"})
		*q = r
		clipOf(q, id).Gain = 1.5
	})
	bad("gain on a picture", func(q *Project) {
		r, img, _ := q.AddAsset(Asset{Name: "i.png", Kind: AssetImage})
		r, id, _ := r.AddClip(vt, img, 20*Second)
		*q = r
		clipOf(q, id).Gain = 1.5
	})
	bad("gain on a freeze frame", func(q *Project) {
		r, id, _ := q.FreezeFrameAt(vc, 3*Second, 0)
		*q = r
		clipOf(q, id).Gain = 1.5
	})
	for _, g := range []float64{0, MinGain, 1, 2} {
		q := p.Clone()
		clipOf(&q, ac).Gain = g
		if err := q.Validate(); err != nil {
			t.Errorf("gain %v: %v", g, err)
		}
	}
}

func TestSoloAndGainLeaveOthersAlone(t *testing.T) {
	p, _, ac, _ := mixture(t)
	q, _ := p.SetSolo(at, true)
	q, _ = q.SetClipGain(ac, 1.3)
	r, _ := q.SetSolo(at, false)
	r, _ = r.SetClipGain(ac, 1)
	if !projectsEqual(p, r) {
		t.Fatal("undoing solo and gain by hand left a trace")
	}
}

func projectsEqual(a, b Project) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}
