package timeline

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
)

func must[T any](t *testing.T, v T, err error) T {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func fixture(t *testing.T) (Project, string, string, string, string) {
	t.Helper()
	p := New("demo")
	p, vid, err := p.AddAsset(Asset{Name: "v.mp4", Kind: AssetVideo, Duration: 10000})
	if err != nil {
		t.Fatal(err)
	}
	p, img, _ := p.AddAsset(Asset{Name: "i.png", Kind: AssetImage, Duration: 99})
	p, aud, _ := p.AddAsset(Asset{Name: "a.wav", Kind: AssetAudio, Duration: 4000})
	p, mus, _ := p.AddAsset(Asset{Name: "m.mp3", Kind: AssetAudio, Duration: 30000})
	return p, vid, img, aud, mus
}

func TestAssets(t *testing.T) {
	p, _, img, _, _ := fixture(t)
	if a, _ := p.Asset(img); a.Duration != 0 {
		t.Fatal("image duration not cleared")
	}
	if _, ok := p.Asset("zz"); ok {
		t.Fatal("found missing asset")
	}
	for _, a := range []Asset{{Kind: AssetVideo, Duration: 1}, {Name: "x", Kind: "bad"}, {Name: "x", Kind: AssetAudio}} {
		if _, _, err := p.AddAsset(a); err == nil {
			t.Fatalf("accepted %+v", a)
		}
	}
}

func TestAddClipRules(t *testing.T) {
	p, vid, img, aud, _ := fixture(t)
	p, c1, err := p.AddClip(TrackVideo, vid, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip(TrackVideo, img, 5000); !errors.Is(err, ErrOverlap) {
		t.Fatalf("overlap: %v", err)
	}
	p, c2, err := p.AddClip(TrackVideo, img, 10000)
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := p.FindClip(c2); c.Duration != DefaultImageDuration {
		t.Fatal("image clip length")
	}
	if _, _, err := p.AddClip(TrackAudio, vid, 0); !errors.Is(err, ErrWrongTrack) {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip(TrackVideo, aud, 99999); !errors.Is(err, ErrWrongTrack) {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip(TrackText, vid, 0); !errors.Is(err, ErrWrongTrack) {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip(TrackVideo, "nope", 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip("bogus", vid, 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip(TrackVideo, vid, -1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if c1 == c2 || p.Duration() != 15000 {
		t.Fatalf("ids/duration %s %s %d", c1, c2, p.Duration())
	}
}

func TestMoveTrimSplitDelete(t *testing.T) {
	p, vid, _, _, _ := fixture(t)
	orig := p
	p, c, _ := p.AddClip(TrackVideo, vid, 1000)
	if len(orig.Tracks[0].Clips) != 0 {
		t.Fatal("command mutated receiver")
	}
	// move
	p2 := must(t, p, nil)
	p2, err := p2.MoveClip(c, 2000)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := p2.FindClip(c); cl.Start != 2000 {
		t.Fatal("move")
	}
	if _, err := p2.MoveClip(c, -5); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, err := p2.MoveClip("x", 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// trim head later: start+, in+, dur-
	p3, err := p2.TrimClip(c, Head, 1500)
	if err != nil {
		t.Fatal(err)
	}
	_, cl, _ := p3.FindClip(c)
	if cl.Start != 3500 || cl.In != 1500 || cl.Duration != 8500 {
		t.Fatalf("head trim %+v", cl)
	}
	// trim tail earlier
	p4, err := p3.TrimClip(c, Tail, -500)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := p4.FindClip(c); cl.Duration != 8000 {
		t.Fatalf("tail %+v", cl)
	}
	// cannot extend past the source, nor shrink below MinClip, nor pull head before source start
	for _, tc := range []struct {
		e Edge
		d Ms
	}{{Tail, 1}, {Tail, -8500}, {Head, -1501}, {Head, 8450}, {Edge(9), 1}} {
		if _, err := p3.TrimClip(c, tc.e, tc.d); err == nil {
			t.Fatalf("accepted trim %+v", tc)
		}
	}
	if _, err := p3.TrimClip("x", Head, 1); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// split
	p5, right, err := p4.SplitClip(c, 5000)
	if err != nil {
		t.Fatal(err)
	}
	_, l, _ := p5.FindClip(c)
	_, r, _ := p5.FindClip(right)
	if l.End() != 5000 || r.Start != 5000 || r.In != l.In+l.Duration || r.End() != 11500 || r.AssetID != l.AssetID {
		t.Fatalf("split %+v %+v", l, r)
	}
	if len(p5.Tracks[0].Clips) != 2 || p5.Tracks[0].Clips[1].ID != right {
		t.Fatal("split order")
	}
	for _, at := range []Ms{3500, 3550, 11450, 11500, 0} {
		if _, _, err := p4.SplitClip(c, at); !errors.Is(err, ErrOutOfRange) {
			t.Fatalf("split at %d: %v", at, err)
		}
	}
	if _, _, err := p4.SplitClip("x", 5000); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// trimming into a neighbour fails
	if _, err := p5.TrimClip(c, Tail, 100); !errors.Is(err, ErrOutOfRange) && !errors.Is(err, ErrOverlap) {
		t.Fatalf("grow into neighbour: %v", err)
	}
	// delete
	p6, err := p5.DeleteClip(right)
	if err != nil || len(p6.Tracks[0].Clips) != 1 {
		t.Fatal("delete", err)
	}
	if _, err := p6.DeleteClip(right); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestTrimOverlapAndImage(t *testing.T) {
	p, _, img, _, _ := fixture(t)
	p, a, _ := p.AddClip(TrackVideo, img, 0)
	p, _, _ = p.AddClip(TrackVideo, img, 6000)
	if _, err := p.TrimClip(a, Tail, 1500); !errors.Is(err, ErrOverlap) {
		t.Fatalf("want overlap: %v", err)
	}
	q, err := p.TrimClip(a, Tail, 500) // images are unbounded by source length
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := q.FindClip(a); c.Duration != 5500 {
		t.Fatal("image extend")
	}
}

func TestTextOverlayAndCompose(t *testing.T) {
	p, vid, img, aud, mus := fixture(t)
	p, _, _ = p.AddClip(TrackVideo, vid, 0)
	p, _, _ = p.AddClip(TrackVideo, img, 10000)
	p, _, _ = p.AddClip(TrackAudio, aud, 1000)
	p, _, _ = p.AddClip(TrackMusic, mus, 0)
	p, tx, err := p.AddText(2000, 4000, Overlay{Text: "Hi", FadeIn: 1000, FadeOut: 1000})
	if err != nil {
		t.Fatal(err)
	}
	_, tc, _ := p.FindClip(tx)
	if tc.Overlay.Size != 0.08 || tc.Overlay.Color != "#ffffff" || tc.Overlay.Y != 0.85 {
		t.Fatalf("defaults %+v", tc.Overlay)
	}

	f := p.Compose(0)
	if f.Video == nil || f.Video.SourceTime != 0 || f.Video.Image || len(f.Audio) != 2 || len(f.Texts) != 0 {
		t.Fatalf("t=0 %+v", f)
	}
	f = p.Compose(2500)
	if f.Video.SourceTime != 2500 || len(f.Audio) != 3 || len(f.Texts) != 1 {
		t.Fatalf("t=2500 %+v", f)
	}
	if f.Audio[1].Track != TrackAudio || f.Audio[1].SourceTime != 1500 {
		t.Fatalf("audio source %+v", f.Audio[1])
	}
	cases := map[Ms]float64{2000: 0, 2500: 0.5, 3000: 1, 4000: 1, 5500: 0.5, 5999: 0.001}
	for at, want := range cases {
		got := p.Compose(at).Texts[0].Alpha
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("alpha(%d)=%v want %v", at, got, want)
		}
	}
	if len(p.Compose(6000).Texts) != 0 {
		t.Fatal("text should end at 6000 (half-open)")
	}
	f = p.Compose(11000)
	if f.Video == nil || !f.Video.Image || f.Video.SourceTime != 0 {
		t.Fatalf("image layer %+v", f.Video)
	}
	if p.Compose(20000).Video != nil {
		t.Fatal("expected black")
	}

	// mute and volume
	m, _ := p.SetMute(TrackMusic, true)
	if len(m.Compose(0).Audio) != 1 {
		t.Fatal("mute")
	}
	v, _ := p.SetVolume(TrackVideo, 0.5)
	if v.Compose(0).Audio[0].Gain != 0.5 {
		t.Fatal("gain")
	}
	z, _ := p.SetVolume(TrackVideo, 0)
	if len(z.Compose(0).Audio) != 1 {
		t.Fatal("zero volume still audible")
	}
	if _, err := p.SetVolume(TrackVideo, 3); !errors.Is(err, ErrInvalidValue) {
		t.Fatal(err)
	}
	if _, err := p.SetVolume(TrackVideo, math.NaN()); !errors.Is(err, ErrInvalidValue) {
		t.Fatal(err)
	}
	if _, err := p.SetVolume("x", 1); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := p.SetMute("x", true); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestTextEditing(t *testing.T) {
	p := New("x")
	if _, _, err := p.AddText(0, 50, Overlay{Text: "a"}); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, _, err := p.AddText(0, 1000, Overlay{Text: "a", FadeIn: 600, FadeOut: 600}); err == nil {
		t.Fatal("fades longer than clip")
	}
	if _, _, err := p.AddText(-1, 1000, Overlay{}); err == nil {
		t.Fatal("negative start")
	}
	p, a, _ := p.AddText(0, 2000, Overlay{Text: "a", FadeIn: 500, FadeOut: 500})
	p, b, _ := p.AddText(1000, 2000, Overlay{Text: "b"}) // text clips may stack
	if len(p.Tracks[3].Clips) != 2 {
		t.Fatal("stack")
	}
	q, err := p.SetOverlay(a, Overlay{Text: "A2", Size: 0.1, FadeIn: 100})
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := q.FindClip(a); c.Overlay.Text != "A2" {
		t.Fatal("set overlay")
	}
	if _, c, _ := p.FindClip(a); c.Overlay.Text != "a" {
		t.Fatal("set overlay mutated original")
	}
	if _, err := p.SetOverlay(a, Overlay{Text: "x", Size: 0.1, FadeIn: 3000}); err == nil {
		t.Fatal("bad fades")
	}
	if _, err := p.SetOverlay("zz", Overlay{Size: 1}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// trimming shrinks fades to fit
	r, err := p.TrimClip(a, Tail, -1200)
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := r.FindClip(a); c.Overlay.FadeIn+c.Overlay.FadeOut > c.Duration {
		t.Fatalf("fades %+v", c)
	}
	// splitting text splits the fade-out onto the right half only
	s, right, err := p.SplitClip(a, 1000)
	if err != nil {
		t.Fatal(err)
	}
	_, l, _ := s.FindClip(a)
	_, rr, _ := s.FindClip(right)
	if l.Overlay.FadeOut != 0 || l.Overlay.FadeIn != 500 || rr.Overlay.FadeIn != 0 || rr.Overlay.FadeOut != 500 || rr.Overlay.Text != "a" {
		t.Fatalf("split fades %+v %+v", l.Overlay, rr.Overlay)
	}
	if l.Overlay == rr.Overlay {
		t.Fatal("shared overlay pointer")
	}
	if _, err := p.SetOverlay("c9", Overlay{Size: 1}); err == nil {
		t.Fatal("expected error")
	}
	_ = b
}

func TestSetOverlayRejectsNonText(t *testing.T) {
	p, vid, _, _, _ := fixture(t)
	p, c, _ := p.AddClip(TrackVideo, vid, 0)
	if _, err := p.SetOverlay(c, Overlay{Size: 1}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestEditorUndoRedo(t *testing.T) {
	e := NewEditor(New("u"))
	if e.CanUndo() || e.CanRedo() || e.Undo() || e.Redo() {
		t.Fatal("empty history")
	}
	var vid string
	if err := e.Apply(func(p Project) (Project, error) {
		q, id, err := p.AddAsset(Asset{Name: "v", Kind: AssetVideo, Duration: 1000})
		vid = id
		return q, err
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Apply(func(p Project) (Project, error) { q, _, err := p.AddClip(TrackVideo, vid, 0); return q, err }); err != nil {
		t.Fatal(err)
	}
	if err := e.Apply(func(p Project) (Project, error) { q, _, err := p.AddClip(TrackVideo, vid, 0); return q, err }); err == nil {
		t.Fatal("overlap accepted")
	}
	if len(e.Project().Tracks[0].Clips) != 1 {
		t.Fatal("failed command changed project")
	}
	if !e.Undo() || len(e.Project().Tracks[0].Clips) != 0 || !e.CanRedo() {
		t.Fatal("undo")
	}
	if !e.Redo() || len(e.Project().Tracks[0].Clips) != 1 {
		t.Fatal("redo")
	}
	e.Undo()
	_ = e.Apply(func(p Project) (Project, error) { return p.SetMute(TrackMusic, true) })
	if e.CanRedo() {
		t.Fatal("redo not cleared by new edit")
	}
	e.Replace(New("fresh"))
	if e.CanUndo() || e.Project().Name != "fresh" {
		t.Fatal("replace")
	}
}

func TestHistoryBound(t *testing.T) {
	e := NewEditor(New("b"))
	for i := 0; i < maxHistory+20; i++ {
		_ = e.Apply(func(p Project) (Project, error) { return p.SetMute(TrackMusic, i%2 == 0) })
	}
	n := 0
	for e.Undo() {
		n++
	}
	if n != maxHistory {
		t.Fatalf("undo depth %d", n)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p, vid, img, aud, mus := fixture(t)
	p, _, _ = p.AddClip(TrackVideo, vid, 0)
	p, _, _ = p.AddClip(TrackVideo, img, 10000)
	p, _, _ = p.AddClip(TrackAudio, aud, 0)
	p, _, _ = p.AddClip(TrackMusic, mus, 0)
	p, _, _ = p.AddText(0, 3000, Overlay{Text: "héllo \"q\"", FadeIn: 200})
	p, _ = p.SetVolume(TrackMusic, 0.3)
	data, err := Save(p)
	if err != nil {
		t.Fatal(err)
	}
	q, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	d2, _ := Save(q)
	if string(data) != string(d2) {
		t.Fatalf("round trip differs:\n%s\n%s", data, d2)
	}
	if q.Compose(500).Texts[0].Text != "héllo \"q\"" {
		t.Fatal("text lost")
	}
}

func TestLoadRejects(t *testing.T) {
	good, _ := Save(New("g"))
	if _, err := Load(good); err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		"not json":    "{",
		"version":     strings.Replace(string(good), `"version": 1`, `"version": 7`, 1),
		"fps":         strings.Replace(string(good), `"fps": 30`, `"fps": 0`, 1),
		"volume":      strings.Replace(string(good), `"volume": 1`, `"volume": 9`, 1),
		"track kind":  strings.Replace(string(good), `"video"`, `"vid"`, 1),
		"dup track":   strings.Replace(string(good), `"audio"`, `"video"`, 1),
		"missing":     `{"version":1,"width":1,"height":1,"fps":1,"assets":[],"tracks":[]}`,
		"dup asset":   `{"version":1,"width":1,"height":1,"fps":1,"assets":[{"id":"a","name":"n","kind":"audio","duration":1},{"id":"a","name":"n","kind":"audio","duration":1}],"tracks":[]}`,
		"missing ast": clipJSON(`{"id":"c1","assetId":"zz","start":0,"in":0,"duration":10}`),
		"bad clip":    clipJSON(`{"id":"c1","assetId":"a1","start":0,"in":0,"duration":0}`),
		"overlap":     clipJSON(`{"id":"c1","assetId":"a1","start":0,"in":0,"duration":10},{"id":"c2","assetId":"a1","start":5,"in":0,"duration":10}`),
		"dup clip":    clipJSON(`{"id":"a1","assetId":"a1","start":0,"in":0,"duration":10}`),
	}
	for name, in := range bad {
		if _, err := Load([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Load([]byte(`{"version":1,"width":1,"height":1,"fps":1,"assets":[],"tracks":[{"kind":"text","volume":1,"clips":[{"id":"t1","start":0,"in":0,"duration":5}]},{"kind":"video","volume":1},{"kind":"audio","volume":1},{"kind":"music","volume":1}]}`)); err == nil {
		t.Error("text clip without overlay accepted")
	}
}

func clipJSON(clips string) string {
	return `{"version":1,"width":1,"height":1,"fps":1,"assets":[{"id":"a1","name":"n","kind":"video","duration":100}],"tracks":[` +
		`{"kind":"video","volume":1,"clips":[` + clips + `]},{"kind":"audio","volume":1},{"kind":"music","volume":1},{"kind":"text","volume":1}]}`
}

func TestLookups(t *testing.T) {
	p := New("l")
	if _, ok := p.Track(TrackText); !ok {
		t.Fatal("track")
	}
	if _, ok := p.Track("zz"); ok {
		t.Fatal("bogus track")
	}
	if _, _, ok := p.FindClip("zz"); ok {
		t.Fatal("bogus clip")
	}
	if p.Duration() != 0 {
		t.Fatal("empty duration")
	}
}

func TestCloneIndependence(t *testing.T) {
	p := New("c")
	p, _, _ = p.AddText(0, 1000, Overlay{Text: "x"})
	q := p.Clone()
	q.Tracks[3].Clips[0].Overlay.Text = "y"
	if p.Tracks[3].Clips[0].Overlay.Text != "x" {
		t.Fatal("overlay shared")
	}
}

func TestTweakAndFrameJSON(t *testing.T) {
	e := NewEditor(New("t"))
	if err := e.Tweak(func(p Project) (Project, error) { return p.SetVolume(TrackMusic, 0.4) }); err != nil {
		t.Fatal(err)
	}
	if e.CanUndo() || e.Project().Tracks[2].Volume != 0.4 {
		t.Fatal("tweak must change the project without history")
	}
	if err := e.Tweak(func(p Project) (Project, error) { return p.SetVolume(TrackMusic, 9) }); err == nil {
		t.Fatal("tweak error ignored")
	}
	if err := e.Apply(func(p Project) (Project, error) { return p.SetVolume(TrackMusic, 9) }); err == nil {
		t.Fatal("apply error ignored")
	}
	p, _, _ := New("j").AddText(0, 1000, Overlay{Text: "x"})
	b, err := json.Marshal(p.Compose(10))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"t":10`, `"video":null`, `"audio":[]`, `"texts":[{"clipId":"t1","text":"x"`, `"alpha":1`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("frame json lacks %s: %s", want, b)
		}
	}
}

func TestOverflowAndLimits(t *testing.T) {
	p, vid, img, _, _ := fixture(t)
	if _, _, err := p.AddClip(TrackVideo, vid, MaxTime+1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, _, err := p.AddText(MaxTime+1, 1000, Overlay{Text: "x"}); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, _, err := p.AddText(0, MaxTime+1, Overlay{Text: "x"}); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, _, err := p.AddAsset(Asset{Name: "n", Kind: AssetVideo, Duration: MaxTime + 1}); err == nil {
		t.Fatal("huge asset accepted")
	}
	if _, _, err := p.AddAsset(Asset{Name: "n", Kind: AssetVideo, Duration: 1, Width: -1}); err == nil {
		t.Fatal("negative width accepted")
	}
	p, c, _ := p.AddClip(TrackVideo, img, 0)
	if _, err := p.MoveClip(c, MaxTime+1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, err := p.TrimClip(c, Tail, MaxTime+1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, err := p.TrimClip(c, Tail, -MaxTime-1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	// A crafted file whose end would wrap int64 is refused instead of bypassing the overlap check.
	data := clipJSON(`{"id":"c1","assetId":"a1","start":9223372036854775800,"in":0,"duration":1000}`)
	if _, err := Load([]byte(data)); err == nil {
		t.Fatal("overflowing clip accepted")
	}
	_ = vid
}

func TestNaNAndInf(t *testing.T) {
	p := New("n")
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := p.SetVolume(TrackVideo, f); err == nil {
			t.Errorf("volume %v accepted", f)
		}
		if _, _, err := p.AddText(0, 1000, Overlay{Text: "x", Size: f}); err == nil {
			t.Errorf("size %v accepted", f)
		}
		if _, _, err := p.AddText(0, 1000, Overlay{Text: "x", X: f, Y: 0.5}); err == nil {
			t.Errorf("x %v accepted", f)
		}
		if _, _, err := p.AddText(0, 1000, Overlay{Text: "x", X: 0.5, Y: f}); err == nil {
			t.Errorf("y %v accepted", f)
		}
	}
	p, id, _ := p.AddText(0, 1000, Overlay{Text: "x"})
	if _, err := p.SetOverlay(id, Overlay{Size: math.NaN()}); err == nil {
		t.Fatal("NaN overlay accepted")
	}
	bad := p.Clone()
	bad.Tracks[0].Volume = math.NaN()
	if bad.Validate() == nil {
		t.Fatal("NaN volume validated")
	}
	if _, _, err := p.AddText(0, 1000, Overlay{Text: "x", Size: 2}); err == nil {
		t.Fatal("size > 1 accepted")
	}
	if _, _, err := p.AddText(0, 1000, Overlay{Text: strings.Repeat("x", 5000)}); err == nil {
		t.Fatal("huge text accepted")
	}
}

func TestLoadInvariants(t *testing.T) {
	asset := func(a string) string {
		return `{"version":1,"width":1280,"height":720,"fps":30,"nextId":1,"assets":[` + a + `],"tracks":[` +
			`{"kind":"video","volume":1,"clips":[{"id":"c9","assetId":"a1","start":0,"in":0,"duration":10}]},{"kind":"audio","volume":1},{"kind":"music","volume":1},{"kind":"text","volume":1}]}`
	}
	good := asset(`{"id":"a1","name":"n","kind":"video","duration":100}`)
	if _, err := Load([]byte(good)); err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		"asset kind":      asset(`{"id":"a1","name":"n","kind":"zip","duration":100}`),
		"asset no name":   asset(`{"id":"a1","name":"","kind":"video","duration":100}`),
		"video no length": asset(`{"id":"a1","name":"n","kind":"video","duration":0}`),
		"image length":    asset(`{"id":"a1","name":"n","kind":"image","duration":5}`),
		"neg width":       asset(`{"id":"a1","name":"n","kind":"video","duration":100,"width":-3}`),
		"wrong track":     asset(`{"id":"a1","name":"n","kind":"audio","duration":100}`),
		"past source":     strings.Replace(good, `"duration":10}`, `"duration":101}`, 1),
		"huge frame":      strings.Replace(good, `"width":1280`, `"width":99999`, 1),
		"huge fps":        strings.Replace(good, `"fps":30`, `"fps":9999`, 1),
		"nextId 0":        strings.Replace(good, `"nextId":1`, `"nextId":-4`, 1),
		"huge start":      strings.Replace(good, `"start":0`, `"start":1099511627777`, 1),
	}
	for name, in := range bad {
		if _, err := Load([]byte(in)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for name, in := range map[string]string{
		"text with asset": textJSON(`"assetId":"a1","overlay":{"text":"x","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.5,"size":0.1,"color":"#fff"}`),
		"text with in":    textJSON(`"in":4,"overlay":{"text":"x","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.5,"size":0.1,"color":"#fff"}`),
		"text bad fades":  textJSON(`"overlay":{"text":"x","fadeIn":60,"fadeOut":60,"x":0.5,"y":0.5,"size":0.1,"color":"#fff"}`),
		"text size 0":     textJSON(`"overlay":{"text":"x","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.5,"size":0,"color":"#fff"}`),
		"unsorted text":   `{"version":1,"width":1,"height":1,"fps":1,"nextId":1,"assets":[],"tracks":[{"kind":"video","volume":1},{"kind":"audio","volume":1},{"kind":"music","volume":1},{"kind":"text","volume":1,"clips":[` + tc("t1", 50) + `,` + tc("t2", 10) + `]}]}`,
	} {
		if _, err := Load([]byte(in)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// nextId missing in an old file: normalised, and new IDs never collide with loaded ones.
	p, err := Load([]byte(strings.Replace(good, `"nextId":1,`, ``, 1)))
	if err != nil {
		t.Fatal(err)
	}
	p, id, err := p.AddAsset(Asset{Name: "z", Kind: AssetAudio, Duration: 10})
	if err != nil || id == "a1" || id == "c9" {
		t.Fatalf("id %q err %v", id, err)
	}
	q := p.Clone()
	q.NextID = 9 // force the counter onto an existing clip ID
	q, id2, _ := q.AddClip(TrackAudio, id, 0)
	_ = q
	if id2 == "c9" {
		t.Fatal("collision")
	}
}

func tc(id string, start int) string {
	return `{"id":"` + id + `","start":` + itoa(start) + `,"in":0,"duration":10,"overlay":{"text":"x","fadeIn":0,"fadeOut":0,"x":0.5,"y":0.5,"size":0.1,"color":"#fff"}}`
}

func itoa(n int) string { return strconv.Itoa(n) }

func textJSON(fields string) string {
	return `{"version":1,"width":1,"height":1,"fps":1,"nextId":1,"assets":[{"id":"a1","name":"n","kind":"video","duration":100}],"tracks":[{"kind":"video","volume":1},{"kind":"audio","volume":1},{"kind":"music","volume":1},{"kind":"text","volume":1,"clips":[{"id":"t1","start":0,"duration":100,` + fields + `}]}]}`
}

func TestTrimHeadExtendsImageAndText(t *testing.T) {
	p, _, img, _, _ := fixture(t)
	p, c, _ := p.AddClip(TrackVideo, img, 3000)
	q, err := p.TrimClip(c, Head, -1000)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(c); cl.Start != 2000 || cl.In != 0 || cl.Duration != 6000 {
		t.Fatalf("image head %+v", cl)
	}
	q, err = q.TrimClip(c, Head, 500)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(c); cl.In != 0 {
		t.Fatalf("image In moved %+v", cl)
	}
	p, tx, _ := p.AddText(2000, 1000, Overlay{Text: "x"})
	q, err = p.TrimClip(tx, Head, -500)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(tx); cl.Start != 1500 || cl.In != 0 {
		t.Fatalf("text head %+v", cl)
	}
	// split keeps In at zero for images and text
	s, r, err := p.SplitClip(c, 5000)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := s.FindClip(r); cl.In != 0 {
		t.Fatalf("split image In %+v", cl)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSplitTextClampsAndSorts(t *testing.T) {
	p := New("s")
	p, a, _ := p.AddText(0, 4000, Overlay{Text: "a", FadeIn: 3000, FadeOut: 1000})
	p, _, _ = p.AddText(1000, 500, Overlay{Text: "b"})
	s, right, err := p.SplitClip(a, 1000)
	if err != nil {
		t.Fatal(err)
	}
	_, l, _ := s.FindClip(a)
	_, r, _ := s.FindClip(right)
	if l.Overlay.FadeIn != 1000 || r.Overlay.FadeOut != 1000 {
		t.Fatalf("fades %+v %+v", l.Overlay, r.Overlay)
	}
	for i := 1; i < len(s.Tracks[3].Clips); i++ {
		if s.Tracks[3].Clips[i-1].Start > s.Tracks[3].Clips[i].Start {
			t.Fatal("not sorted")
		}
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
}
