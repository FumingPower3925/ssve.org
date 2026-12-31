package timeline

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const ms = Millisecond

// IDs of the tracks New makes.
const (
	vt = "video-1"
	at = "audio-1"
	mt = "music-1"
	tt = "text-1"
)

func fixture(t *testing.T) (Project, string, string, string, string) {
	t.Helper()
	p := New("demo")
	p, vid, err := p.AddAsset(Asset{Name: "v.mp4", Kind: AssetVideo, Duration: 10 * Second, Width: 1920, Height: 1080, Size: 4096, Hash: "s1:00ff"})
	if err != nil {
		t.Fatal(err)
	}
	p, img, _ := p.AddAsset(Asset{Name: "i.png", Kind: AssetImage, Duration: 99})
	p, aud, _ := p.AddAsset(Asset{Name: "a.wav", Kind: AssetAudio, Duration: 4 * Second})
	p, mus, _ := p.AddAsset(Asset{Name: "m.mp3", Kind: AssetAudio, Duration: 30 * Second})
	return p, vid, img, aud, mus
}

func track(t *testing.T, p Project, id string) Track {
	t.Helper()
	tr, ok := p.Track(id)
	if !ok {
		t.Fatalf("no track %q", id)
	}
	return tr
}

func TestNewProjectShape(t *testing.T) {
	p := New("n")
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if p.Version != SchemaVersion || p.FPSNum != 30 || p.FPSDen != 1 || p.Assets == nil || len(p.Tracks) != 4 {
		t.Fatalf("%+v", p)
	}
	for i, k := range TrackKinds() {
		tr := p.Tracks[i]
		if tr.Kind != k || tr.ID == "" || tr.Name == "" || tr.Clips == nil || tr.Volume != 1 {
			t.Fatalf("track %d: %+v", i, tr)
		}
		if got, ok := p.TrackByKind(k); !ok || got.ID != tr.ID {
			t.Fatalf("TrackByKind(%s) = %+v", k, got)
		}
	}
	// TrackKinds hands out a fresh slice: a caller cannot reorder the kinds for everyone.
	ks := TrackKinds()
	ks[0] = "broken"
	if TrackKinds()[0] != TrackText {
		t.Fatal("TrackKinds is shared")
	}
	if TrackKind("x").Valid() || !TrackMusic.Valid() || AssetKind("x").Valid() || !AssetImage.Valid() {
		t.Fatal("Valid")
	}
}

func TestAssets(t *testing.T) {
	p, vid, img, _, _ := fixture(t)
	if a, _ := p.Asset(img); a.Duration != 0 {
		t.Fatal("image duration not cleared")
	}
	if a, _ := p.Asset(vid); a.Size != 4096 || a.Hash != "s1:00ff" || a.Width != 1920 {
		t.Fatalf("asset fields lost: %+v", a)
	}
	if _, ok := p.Asset("zz"); ok {
		t.Fatal("found missing asset")
	}
	bad := map[string]Asset{
		"no name":      {Kind: AssetVideo, Duration: Second},
		"bad kind":     {Name: "x", Kind: "bad", Duration: Second},
		"no duration":  {Name: "x", Kind: AssetAudio},
		"too short":    {Name: "x", Kind: AssetAudio, Duration: MinClip - 1},
		"too long":     {Name: "x", Kind: AssetVideo, Duration: MaxTime + 1},
		"neg width":    {Name: "x", Kind: AssetVideo, Duration: Second, Width: -1},
		"huge height":  {Name: "x", Kind: AssetVideo, Duration: Second, Height: MaxFrame*4 + 1},
		"neg size":     {Name: "x", Kind: AssetVideo, Duration: Second, Size: -1},
		"bad hash":     {Name: "x", Kind: AssetVideo, Duration: Second, Hash: "not a hash"},
		"hash no hex":  {Name: "x", Kind: AssetVideo, Duration: Second, Hash: "s1:"},
		"hash upper":   {Name: "x", Kind: AssetVideo, Duration: Second, Hash: "s1:ABCD"},
		"long name":    {Name: strings.Repeat("n", MaxName+1), Kind: AssetVideo, Duration: Second},
		"invalid utf8": {Name: "a\xffb", Kind: AssetVideo, Duration: Second},
	}
	for name, a := range bad {
		if _, _, err := p.AddAsset(a); err == nil {
			t.Errorf("%s: accepted %+v", name, a)
		}
	}
	// The shortest media that can be placed is exactly MinClip long.
	q, id, err := p.AddAsset(Asset{Name: "blip.wav", Kind: AssetAudio, Duration: MinClip})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := q.AddClip(at, id, 0); err != nil {
		t.Fatalf("MinClip-long media must be placeable: %v", err)
	}
}

func TestAssetAndClipCaps(t *testing.T) {
	p := New("caps")
	p.Assets = make([]Asset, MaxAssets)
	if _, _, err := p.AddAsset(Asset{Name: "x", Kind: AssetImage}); !errors.Is(err, ErrTooMany) {
		t.Fatalf("asset cap: %v", err)
	}
	p = New("caps")
	p, img, _ := p.AddAsset(Asset{Name: "i", Kind: AssetImage})
	p.Tracks[0].Clips = make([]Clip, MaxClips)
	if _, _, err := p.AddClip(vt, img, 0); !errors.Is(err, ErrTooMany) {
		t.Fatalf("clip cap: %v", err)
	}
	if _, _, err := p.AddText(tt, 0, Second, Overlay{Text: "x"}); !errors.Is(err, ErrTooMany) {
		t.Fatalf("text cap: %v", err)
	}
	if err := p.Validate(); err == nil {
		t.Fatal("a project of empty clips validated")
	}
	over := New("over")
	over.Tracks[0].Clips = make([]Clip, MaxClips+1)
	if err := over.Validate(); !errors.Is(err, ErrTooMany) {
		t.Fatalf("validate clip cap: %v", err)
	}
	over = New("over")
	over.Assets = make([]Asset, MaxAssets+1)
	if err := over.Validate(); !errors.Is(err, ErrTooMany) {
		t.Fatalf("validate asset cap: %v", err)
	}
	over = New("over")
	over.Tracks = make([]Track, MaxTracks+1)
	if err := over.Validate(); !errors.Is(err, ErrTooMany) {
		t.Fatalf("validate track cap: %v", err)
	}
}

func TestAddClipRules(t *testing.T) {
	p, vid, img, aud, _ := fixture(t)
	p, c1, err := p.AddClip(vt, vid, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip(vt, img, 5*Second); !errors.Is(err, ErrOverlap) {
		t.Fatalf("overlap: %v", err)
	}
	p, c2, err := p.AddClip(vt, img, 10*Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := p.FindClip(c2); c.Duration != DefaultImageDuration {
		t.Fatal("image clip length")
	}
	// A video on a sound track is its sound; a picture has none.
	if q, id, err := p.AddClip(at, vid, 20*Second); err != nil || q.Validate() != nil {
		t.Fatalf("the sound of a video on an audio track: %q %v", id, err)
	}
	if _, _, err := p.AddClip(at, img, 20*Second); !errors.Is(err, ErrWrongTrack) {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip(vt, aud, 99*Second); !errors.Is(err, ErrWrongTrack) {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip(tt, vid, 0); !errors.Is(err, ErrWrongTrack) {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip(vt, "nope", 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip("bogus", vid, 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, _, err := p.AddClip(vt, vid, -1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	// Audio fits either sound track.
	if _, _, err := p.AddClip(mt, aud, 0); err != nil {
		t.Fatalf("audio on the music track: %v", err)
	}
	if c1 == c2 || p.Duration() != 15*Second || p.ClipCount() != 2 {
		t.Fatalf("ids/duration %s %s %d", c1, c2, p.Duration())
	}
}

func TestMoveTrimSplitDelete(t *testing.T) {
	p, vid, _, _, _ := fixture(t)
	orig := p
	p, c, _ := p.AddClip(vt, vid, Second)
	if len(orig.Tracks[1].Clips) != 0 {
		t.Fatal("command mutated receiver")
	}
	p2, err := p.MoveClip(c, 2*Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := p2.FindClip(c); cl.Start != 2*Second {
		t.Fatal("move")
	}
	if _, err := p2.MoveClip(c, -5); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, err := p2.MoveClip("x", 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// trim head later: start+, in+, dur-
	p3, err := p2.TrimClip(c, Head, 1500*ms)
	if err != nil {
		t.Fatal(err)
	}
	_, cl, _ := p3.FindClip(c)
	if cl.Start != 3500*ms || cl.In != 1500*ms || cl.Duration != 8500*ms {
		t.Fatalf("head trim %+v", cl)
	}
	// trim tail earlier
	p4, err := p3.TrimClip(c, Tail, -500*ms)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := p4.FindClip(c); cl.Duration != 8*Second {
		t.Fatalf("tail %+v", cl)
	}
	// cannot extend past the source, nor shrink below MinClip, nor pull the head before the source start
	for _, tc := range []struct {
		e Edge
		d Us
	}{{Tail, 1}, {Tail, -8500 * ms}, {Head, -1501 * ms}, {Head, 8450 * ms}, {Edge(9), 1}} {
		if _, err := p3.TrimClip(c, tc.e, tc.d); err == nil {
			t.Fatalf("accepted trim %+v", tc)
		}
	}
	if _, err := p3.TrimClip("x", Head, 1); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// split
	p5, right, err := p4.SplitClip(c, 5*Second)
	if err != nil {
		t.Fatal(err)
	}
	_, l, _ := p5.FindClip(c)
	_, r, _ := p5.FindClip(right)
	if l.End() != 5*Second || r.Start != 5*Second || r.In != l.In+l.Duration || r.End() != 11500*ms || r.AssetID != l.AssetID {
		t.Fatalf("split %+v %+v", l, r)
	}
	if !strings.HasPrefix(right, "c") {
		t.Fatalf("media split half is named %q", right)
	}
	if len(p5.Tracks[1].Clips) != 2 || p5.Tracks[1].Clips[1].ID != right {
		t.Fatal("split order")
	}
	for _, at := range []Us{3500 * ms, 3550 * ms, 11450 * ms, 11500 * ms, 0} {
		if _, _, err := p4.SplitClip(c, at); !errors.Is(err, ErrOutOfRange) {
			t.Fatalf("split at %d: %v", at, err)
		}
	}
	if _, _, err := p4.SplitClip("x", 5*Second); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// trimming into a neighbour fails
	if _, err := p5.TrimClip(c, Tail, 100*ms); !errors.Is(err, ErrOverlap) {
		t.Fatalf("grow into neighbour: %v", err)
	}
	// delete
	p6, err := p5.DeleteClip(right)
	if err != nil || len(p6.Tracks[1].Clips) != 1 {
		t.Fatal("delete", err)
	}
	if _, err := p6.DeleteClip(right); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if len(p5.Tracks[1].Clips) != 2 {
		t.Fatal("delete mutated its receiver")
	}
	for _, q := range []Project{p2, p3, p4, p5, p6} {
		if err := q.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTrimOverlapAndImage(t *testing.T) {
	p, _, img, _, _ := fixture(t)
	p, a, _ := p.AddClip(vt, img, 0)
	p, _, _ = p.AddClip(vt, img, 6*Second)
	if _, err := p.TrimClip(a, Tail, 1500*ms); !errors.Is(err, ErrOverlap) {
		t.Fatalf("want overlap: %v", err)
	}
	q, err := p.TrimClip(a, Tail, 500*ms) // images are unbounded by source length
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := q.FindClip(a); c.Duration != 5500*ms {
		t.Fatal("image extend")
	}
}

// A head trim on the text track can carry a clip past its neighbour: the
// track must come out in start order, or the saved project would not load.
func TestTrimHeadKeepsTextTrackSorted(t *testing.T) {
	p := New("s")
	p, a, _ := p.AddText(tt, 0, 4*Second, Overlay{Text: "a"})
	p, b, _ := p.AddText(tt, Second, 2*Second, Overlay{Text: "b"})
	q, err := p.TrimClip(a, Head, 2*Second) // a now starts at 2 s, after b
	if err != nil {
		t.Fatal(err)
	}
	clips := track(t, q, tt).Clips
	if len(clips) != 2 || clips[0].ID != b || clips[1].ID != a || clips[1].Start != 2*Second {
		t.Fatalf("not re-sorted: %+v", clips)
	}
	if err := q.Validate(); err != nil {
		t.Fatalf("trimmed project is invalid: %v", err)
	}
	if got := track(t, p, tt).Clips; got[0].ID != a || got[0].Start != 0 {
		t.Fatalf("receiver changed: %+v", got)
	}
}

// The result of a trim must not share its overlay with the receiver, whether
// or not the fades had to shrink.
func TestTrimNeverAliasesOverlay(t *testing.T) {
	p := New("alias")
	p, a, _ := p.AddText(tt, 0, 4*Second, Overlay{Text: "a", FadeIn: 500 * ms, FadeOut: 500 * ms})
	for _, tc := range []struct {
		e Edge
		d Us
	}{{Tail, -Second}, {Head, Second}, {Tail, -3500 * ms}} {
		q, err := p.TrimClip(a, tc.e, tc.d)
		if err != nil {
			t.Fatal(err)
		}
		_, pc, _ := p.FindClip(a)
		_, qc, _ := q.FindClip(a)
		if pc.Overlay == qc.Overlay {
			t.Fatalf("trim %+v: overlay pointer shared between the receiver and the result", tc)
		}
		qc.Overlay.Text = "changed"
		if pc.Overlay.Text != "a" || pc.Overlay.FadeIn != 500*ms {
			t.Fatalf("trim %+v: receiver's overlay changed: %+v", tc, pc.Overlay)
		}
	}
	// Fades shrink to fit on the clone only.
	q, _ := p.TrimClip(a, Tail, -3500*ms)
	_, qc, _ := q.FindClip(a)
	if qc.Overlay.FadeIn+qc.Overlay.FadeOut > qc.Duration || qc.Overlay.FadeIn != 250*ms {
		t.Fatalf("fades %+v for %d", qc.Overlay, qc.Duration)
	}
}

func TestMoveClipToTrack(t *testing.T) {
	p, vid, img, aud, mus := fixture(t)
	p, a, _ := p.AddClip(at, aud, 0)
	p, m, _ := p.AddClip(mt, mus, 0)
	p, v, _ := p.AddClip(vt, vid, 0)
	p, tx, _ := p.AddText(tt, 0, Second, Overlay{Text: "x"})
	_ = img

	// audio -> music, into a gap after the music clip
	q, err := p.MoveClipToTrack(a, mt, 30*Second)
	if err != nil {
		t.Fatal(err)
	}
	if tr, cl, _ := q.FindClip(a); tr.ID != mt || cl.Start != 30*Second || len(track(t, q, at).Clips) != 0 || len(tr.Clips) != 2 {
		t.Fatalf("move to music: track %q clip %+v", tr.ID, cl)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	if tr, _, _ := p.FindClip(a); tr.ID != at {
		t.Fatal("receiver changed")
	}
	// and back again
	back, err := q.MoveClipToTrack(a, at, Second)
	if err != nil {
		t.Fatal(err)
	}
	if tr, cl, _ := back.FindClip(a); tr.ID != at || cl.Start != Second {
		t.Fatalf("move back: %q %+v", tr.ID, cl)
	}
	// collisions and wrong kinds are refused
	if _, err := p.MoveClipToTrack(a, mt, 5*Second); !errors.Is(err, ErrOverlap) {
		t.Fatalf("overlap: %v", err)
	}
	if _, err := p.MoveClipToTrack(a, vt, 60*Second); !errors.Is(err, ErrWrongTrack) {
		t.Fatalf("audio on video: %v", err)
	}
	if _, err := p.MoveClipToTrack(v, at, 60*Second); !errors.Is(err, ErrWrongTrack) {
		t.Fatalf("video on audio: %v", err)
	}
	if _, err := p.MoveClipToTrack(tx, vt, 60*Second); !errors.Is(err, ErrWrongTrack) {
		t.Fatalf("text on video: %v", err)
	}
	if _, err := p.MoveClipToTrack(m, "nope", 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := p.MoveClipToTrack("nope", mt, 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := p.MoveClipToTrack(a, mt, -1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	// the clip's own track is a plain move
	same, err := p.MoveClipToTrack(a, at, 9*Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := same.FindClip(a); cl.Start != 9*Second {
		t.Fatal("same-track move")
	}
	// text moves between text tracks, keeping an overlay of its own
	two := p.Clone()
	two.Tracks = append(two.Tracks, Track{ID: "text-2", Name: "Titles", Kind: TrackText, Volume: 1, Clips: []Clip{}})
	moved, err := two.MoveClipToTrack(tx, "text-2", 2*Second)
	if err != nil {
		t.Fatal(err)
	}
	_, before, _ := two.FindClip(tx)
	tr, after, _ := moved.FindClip(tx)
	if tr.ID != "text-2" || after.Overlay == before.Overlay || after.Overlay.Text != "x" {
		t.Fatalf("text move: %q %+v", tr.ID, after)
	}
	if err := moved.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestTextOverlayAndCompose(t *testing.T) {
	p, vid, img, aud, mus := fixture(t)
	p, vc, _ := p.AddClip(vt, vid, 0)
	p, _, _ = p.AddClip(vt, img, 10*Second)
	p, _, _ = p.AddClip(at, aud, Second)
	p, _, _ = p.AddClip(mt, mus, 0)
	p, tx, err := p.AddText(tt, 2*Second, 4*Second, Overlay{Text: "Hi", FadeIn: Second, FadeOut: Second})
	if err != nil {
		t.Fatal(err)
	}
	_, tc, _ := p.FindClip(tx)
	if tc.Overlay.Size != DefaultTextSize || tc.Overlay.Color != DefaultTextColor || tc.Overlay.Y != 0.85 || !strings.HasPrefix(tx, "t") {
		t.Fatalf("defaults %+v", tc.Overlay)
	}

	c := NewComposer(p)
	if c.Project().Name != "demo" {
		t.Fatal("composer project")
	}
	f := c.Frame(0)
	if len(f.Videos) != 1 || f.Videos[0].SourceTime != 0 || f.Videos[0].Image || f.Videos[0].TrackID != vt || f.Videos[0].ClipID != vc || len(f.Audio) != 2 || len(f.Texts) != 0 {
		t.Fatalf("t=0 %+v", f)
	}
	f = c.Frame(2500 * ms)
	if f.Videos[0].SourceTime != 2500*ms || len(f.Audio) != 3 || len(f.Texts) != 1 {
		t.Fatalf("t=2.5s %+v", f)
	}
	var voice AudioLayer
	for _, a := range f.Audio {
		if a.TrackID == at {
			voice = a
		}
	}
	if voice.SourceTime != 1500*ms || voice.Gain != 1 || voice.AssetID != aud {
		t.Fatalf("audio source %+v", voice)
	}
	// A fade follows the curve of Ease: half way at its middle, and gentle
	// at both ends.
	cases := map[Us]float64{2 * Second: 0, 2250 * ms: Ease(0.25), 2500 * ms: 0.5, 3 * Second: 1, 4 * Second: 1, 5500 * ms: 0.5, 5999 * ms: Ease(0.001)}
	for at, want := range cases {
		got := c.Frame(at).Texts[0].Alpha
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("alpha(%d)=%v want %v", at, got, want)
		}
	}
	if len(c.Frame(6*Second).Texts) != 0 {
		t.Fatal("text should end at 6 s (half-open)")
	}
	f = c.Frame(11 * Second)
	if len(f.Videos) != 1 || !f.Videos[0].Image || f.Videos[0].SourceTime != 0 || f.Videos[0].AssetID != img {
		t.Fatalf("image layer %+v", f.Videos)
	}
	// Clips are half-open: the instant one ends, the next one shows.
	if f := c.Frame(10 * Second); len(f.Videos) != 1 || !f.Videos[0].Image {
		t.Fatalf("boundary %+v", f.Videos)
	}
	if f := c.Frame(10*Second - 1); len(f.Videos) != 1 || f.Videos[0].Image {
		t.Fatalf("just before the boundary %+v", f.Videos)
	}
	if f := p.Compose(20 * Second); len(f.Videos) != 0 || f.Videos == nil || f.Audio == nil || f.Texts == nil {
		t.Fatalf("expected black with empty, non-nil layers: %+v", f)
	}
	if f := p.Compose(-5); len(f.Videos) != 0 {
		t.Fatal("negative time shows something")
	}

	// mute and volume
	m, _ := p.SetMute(mt, true)
	if len(m.Compose(0).Audio) != 1 {
		t.Fatal("mute")
	}
	v, _ := p.SetVolume(vt, 0.5)
	for _, a := range v.Compose(0).Audio {
		if a.TrackID == vt && a.Gain != 0.5 {
			t.Fatal("gain")
		}
	}
	z, _ := p.SetVolume(vt, 0)
	if len(z.Compose(0).Audio) != 1 {
		t.Fatal("zero volume still audible")
	}
	if _, err := p.SetVolume(vt, 3); !errors.Is(err, ErrInvalidValue) {
		t.Fatal(err)
	}
	if _, err := p.SetVolume(vt, math.NaN()); !errors.Is(err, ErrInvalidValue) {
		t.Fatal(err)
	}
	if _, err := p.SetVolume("x", 1); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := p.SetMute("x", true); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

// With two video tracks the higher lane draws over the lower one: Videos is
// bottom to top. Text of two tracks stacks the same way.
func TestComposeLayersBottomToTop(t *testing.T) {
	p, vid, img, _, _ := fixture(t)
	p.Tracks = append([]Track{{ID: "video-2", Name: "Overlay", Kind: TrackVideo, Volume: 1, Clips: []Clip{}}}, p.Tracks...)
	p.Tracks = append(p.Tracks, Track{ID: "text-2", Name: "Captions", Kind: TrackText, Volume: 1, Clips: []Clip{}})
	p, _, _ = p.AddClip(vt, vid, 0)
	p, _, _ = p.AddClip("video-2", img, Second)
	p, _, _ = p.AddText(tt, 0, 5*Second, Overlay{Text: "upper"})
	p, _, _ = p.AddText("text-2", 0, 5*Second, Overlay{Text: "lower"})
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	f := p.Compose(2 * Second)
	if len(f.Videos) != 2 || f.Videos[0].TrackID != vt || f.Videos[1].TrackID != "video-2" || !f.Videos[1].Image {
		t.Fatalf("videos %+v", f.Videos)
	}
	if len(f.Texts) != 2 || f.Texts[0].Text != "lower" || f.Texts[1].Text != "upper" {
		t.Fatalf("texts %+v", f.Texts)
	}
	if len(f.Audio) != 1 || f.Audio[0].TrackID != vt {
		t.Fatalf("a covered video still sounds: %+v", f.Audio)
	}
	if f := p.Compose(500 * ms); len(f.Videos) != 1 {
		t.Fatalf("before the upper clip: %+v", f.Videos)
	}
}

// A clip without its overlay cannot be made by a command, but a frame must
// never panic on one.
func TestComposeGuardsNilOverlay(t *testing.T) {
	p := New("nil")
	p.Tracks[0].Clips = []Clip{{ID: "t1", Start: 0, Duration: Second}}
	if f := p.Compose(10); len(f.Texts) != 0 {
		t.Fatalf("%+v", f.Texts)
	}
	if (Clip{Duration: Second}).Level(0) != 1 {
		t.Fatal("alpha without an overlay")
	}
}

func TestTextEditing(t *testing.T) {
	p := New("x")
	if _, _, err := p.AddText(tt, 0, MinClip-1, Overlay{Text: "a"}); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, _, err := p.AddText(tt, 0, Second, Overlay{Text: "a", FadeIn: 600 * ms, FadeOut: 600 * ms}); err == nil {
		t.Fatal("fades longer than clip")
	}
	if _, _, err := p.AddText(tt, -1, Second, Overlay{}); err == nil {
		t.Fatal("negative start")
	}
	if _, _, err := p.AddText(vt, 0, Second, Overlay{Text: "a"}); !errors.Is(err, ErrWrongTrack) {
		t.Fatalf("text on the video track: %v", err)
	}
	if _, _, err := p.AddText("nope", 0, Second, Overlay{Text: "a"}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	p, a, _ := p.AddText(tt, 0, 2*Second, Overlay{Text: "a", FadeIn: 500 * ms, FadeOut: 500 * ms})
	p, _, _ = p.AddText(tt, Second, 2*Second, Overlay{Text: "b"}) // text clips may stack
	if len(p.Tracks[0].Clips) != 2 {
		t.Fatal("stack")
	}
	q, err := p.SetOverlay(a, Overlay{Text: "A2", Size: 0.1, FadeIn: 100 * ms, Color: "#fff"})
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := q.FindClip(a); c.Overlay.Text != "A2" {
		t.Fatal("set overlay")
	}
	if _, c, _ := p.FindClip(a); c.Overlay.Text != "a" {
		t.Fatal("set overlay mutated original")
	}
	if _, err := p.SetOverlay(a, Overlay{Text: "x", Size: 0.1, FadeIn: 3 * Second, Color: "#fff"}); err == nil {
		t.Fatal("bad fades")
	}
	if _, err := p.SetOverlay("zz", Overlay{Size: 1, Color: "#fff"}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// trimming shrinks fades to fit
	r, err := p.TrimClip(a, Tail, -1200*ms)
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _ := r.FindClip(a); c.Overlay.FadeIn+c.Overlay.FadeOut > c.Duration {
		t.Fatalf("fades %+v", c)
	}
	// splitting text puts the fade-in on the left half and the fade-out on the right
	s, right, err := p.SplitClip(a, Second)
	if err != nil {
		t.Fatal(err)
	}
	_, l, _ := s.FindClip(a)
	_, rr, _ := s.FindClip(right)
	if l.Overlay.FadeOut != 0 || l.Overlay.FadeIn != 500*ms || rr.Overlay.FadeIn != 0 || rr.Overlay.FadeOut != 500*ms || rr.Overlay.Text != "a" {
		t.Fatalf("split fades %+v %+v", l.Overlay, rr.Overlay)
	}
	if l.Overlay == rr.Overlay {
		t.Fatal("shared overlay pointer")
	}
	if !strings.HasPrefix(right, "t") {
		t.Fatalf("the right half of a text clip is named %q, want a t prefix", right)
	}
}

func TestSetOverlayRejectsNonText(t *testing.T) {
	p, vid, _, _, _ := fixture(t)
	p, c, _ := p.AddClip(vt, vid, 0)
	if _, err := p.SetOverlay(c, Overlay{Size: 1, Color: "#fff"}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestOverlayValidation(t *testing.T) {
	p := New("o")
	ok := Overlay{Text: "x", X: 0.5, Y: 0.5, Size: 0.1, Color: "#ffffff"}
	if _, _, err := p.AddText(tt, 0, Second, ok); err != nil {
		t.Fatal(err)
	}
	mut := func(f func(o *Overlay)) Overlay { o := ok; f(&o); return o }
	bad := map[string]Overlay{
		"x below 0":   mut(func(o *Overlay) { o.X = -0.01 }),
		"x above 1":   mut(func(o *Overlay) { o.X = 1.01 }),
		"y below 0":   mut(func(o *Overlay) { o.Y = -3 }),
		"y above 1":   mut(func(o *Overlay) { o.Y = 7 }),
		"size 2":      mut(func(o *Overlay) { o.Size = 2 }),
		"size neg":    mut(func(o *Overlay) { o.Size = -0.1 }),
		"colour name": mut(func(o *Overlay) { o.Color = "red" }),
		"colour css":  mut(func(o *Overlay) { o.Color = "url(x)" }),
		"colour len":  mut(func(o *Overlay) { o.Color = "#ffff" }),
		"colour hex":  mut(func(o *Overlay) { o.Color = "#gggggg" }),
		"long text":   mut(func(o *Overlay) { o.Text = strings.Repeat("x", MaxText+1) }),
		"bad utf8":    mut(func(o *Overlay) { o.Text = "a\xff" }),
		"neg fade":    mut(func(o *Overlay) { o.FadeIn = -1 }),
	}
	for name, o := range bad {
		if _, _, err := p.AddText(tt, 0, Second, o); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, c := range []string{"#fff", "#FFF", "#a1b2c3", "#A1B2C3d4"} {
		if !ValidColor(c) {
			t.Errorf("colour %q refused", c)
		}
	}
	for _, c := range []string{"", "#", "fff", "#ff", "#fffff", "#fffffff", "#ffffffffff", " #fff"} {
		if ValidColor(c) {
			t.Errorf("colour %q accepted", c)
		}
	}
	// The edges of the frame are valid positions.
	if _, _, err := p.AddText(tt, 0, Second, Overlay{Text: "x", X: 1, Y: 0}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.AddText(tt, 0, Second, Overlay{Text: "x", X: 0, Y: 1}); err != nil {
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
		q, id, err := p.AddAsset(Asset{Name: "v", Kind: AssetVideo, Duration: Second})
		vid = id
		return q, err
	}); err != nil {
		t.Fatal(err)
	}
	add := func(p Project) (Project, error) { q, _, err := p.AddClip(vt, vid, 0); return q, err }
	if err := e.Apply(add); err != nil {
		t.Fatal(err)
	}
	if err := e.Apply(add); err == nil {
		t.Fatal("overlap accepted")
	}
	if len(e.Project().Tracks[1].Clips) != 1 {
		t.Fatal("failed command changed project")
	}
	if !e.Undo() || len(e.Project().Tracks[1].Clips) != 0 || !e.CanRedo() {
		t.Fatal("undo")
	}
	if !e.Redo() || len(e.Project().Tracks[1].Clips) != 1 {
		t.Fatal("redo")
	}
	e.Undo()
	_ = e.Apply(func(p Project) (Project, error) { return p.SetMute(mt, true) })
	if e.CanRedo() {
		t.Fatal("redo not cleared by new edit")
	}
	e.Replace(New("fresh"))
	if e.CanUndo() || e.CanRedo() || e.Project().Name != "fresh" {
		t.Fatal("replace")
	}
}

func TestHistoryBoundAndReleasesProjects(t *testing.T) {
	e := NewEditor(New("b"))
	for i := range maxHistory + 20 {
		_ = e.Apply(func(p Project) (Project, error) { return p.SetMute(mt, i%2 == 0) })
	}
	if len(e.undo) != maxHistory {
		t.Fatalf("undo stack %d", len(e.undo))
	}
	n := 0
	for e.Undo() {
		n++
		// The slot a project was popped from must not keep it alive.
		if tail := e.undo[:len(e.undo)+1][len(e.undo)]; tail.p.Tracks != nil || tail.rev != 0 {
			t.Fatal("popped undo slot still holds its project")
		}
	}
	if n != maxHistory {
		t.Fatalf("undo depth %d", n)
	}
	for e.Redo() {
		if tail := e.redo[:len(e.redo)+1][len(e.redo)]; tail.p.Tracks != nil || tail.rev != 0 {
			t.Fatal("popped redo slot still holds its project")
		}
	}
	// A new edit clears redo and releases what it held.
	e.Undo()
	e.Undo()
	held := e.redo[:cap(e.redo)]
	_ = e.Apply(func(p Project) (Project, error) { return p.SetMute(at, true) })
	if e.CanRedo() {
		t.Fatal("redo survived an edit")
	}
	for i, st := range held[:2] {
		if st.p.Tracks != nil {
			t.Fatalf("cleared redo slot %d still holds its project", i)
		}
	}
}

func TestUsedAssetsAndTrackEnd(t *testing.T) {
	p := New("u")
	if got := p.UsedAssets(); got == nil || len(got) != 0 {
		t.Fatalf("%#v", got)
	}
	var ids [3]string
	for i, a := range []Asset{
		{Name: "v.mp4", Kind: AssetVideo, Duration: 2 * Second},
		{Name: "unused.png", Kind: AssetImage},
		{Name: "a.wav", Kind: AssetAudio, Duration: 3 * Second},
	} {
		q, id, err := p.AddAsset(a)
		if err != nil {
			t.Fatal(err)
		}
		p, ids[i] = q, id
	}
	p, _, _ = p.AddClip(vt, ids[0], Second)
	p, _, _ = p.AddClip(vt, ids[0], 4*Second)
	p, _, _ = p.AddClip(mt, ids[2], 0)
	p, _, _ = p.AddText(tt, 0, Second, Overlay{Text: "no media"})
	used := p.UsedAssets()
	if len(used) != 2 || used[0].ID != ids[0] || used[1].ID != ids[2] {
		t.Fatalf("%+v", used)
	}
	if got := track(t, p, vt).End(); got != 6*Second {
		t.Fatalf("video track ends at %s", got)
	}
	if got := track(t, p, at).End(); got != 0 {
		t.Fatalf("empty track ends at %s", got)
	}
	if p.Duration() != 6*Second {
		t.Fatal("duration")
	}
}

func TestRevisionFollowsTheProject(t *testing.T) {
	e := NewEditor(New("r"))
	mute := func(m bool) Command {
		return func(p Project) (Project, error) { return p.SetMute(mt, m) }
	}
	fresh := e.Revision()
	_ = e.Apply(mute(true))
	one := e.Revision()
	_ = e.Apply(mute(false))
	two := e.Revision()
	if fresh == one || one == two || fresh == two {
		t.Fatalf("revisions %d %d %d", fresh, one, two)
	}
	// undo and redo bring the revision back with the project
	e.Undo()
	if e.Revision() != one {
		t.Fatal("undo")
	}
	e.Undo()
	if e.Revision() != fresh {
		t.Fatal("undo to the start")
	}
	e.Redo()
	if e.Revision() != one {
		t.Fatal("redo")
	}
	// a new change after an undo is a revision never seen before
	_ = e.Apply(mute(false))
	if r := e.Revision(); r == fresh || r == one || r == two {
		t.Fatalf("revision %d was used before", r)
	}
	// a failed command changes nothing
	r := e.Revision()
	if err := e.Apply(func(p Project) (Project, error) { return p.SetVolume(mt, -1) }); err == nil || e.Revision() != r {
		t.Fatal("failed command")
	}
	// every value of a coalesced run is a revision of its own
	_ = e.Coalesce("k", mute(true))
	a := e.Revision()
	_ = e.Coalesce("k", mute(false))
	if e.Revision() == a || a == r {
		t.Fatal("coalesced changes share a revision")
	}
	e.Undo()
	if e.Revision() != r {
		t.Fatal("undo of a run")
	}
	e.Replace(New("other"))
	if got := e.Revision(); got == r || got == fresh {
		t.Fatal("a replaced project has an old revision")
	}
}

func TestCoalesceSharesOneUndoStep(t *testing.T) {
	e := NewEditor(New("c"))
	vol := func(v float64) Command {
		return func(p Project) (Project, error) { return p.SetVolume(mt, v) }
	}
	for _, v := range []float64{0.9, 0.8, 0.7, 0.6} { // one drag of a slider
		if err := e.Coalesce("volume:"+mt, vol(v)); err != nil {
			t.Fatal(err)
		}
	}
	if got := track(t, e.Project(), mt).Volume; got != 0.6 {
		t.Fatalf("volume %v", got)
	}
	if len(e.undo) != 1 {
		t.Fatalf("a drag made %d undo steps", len(e.undo))
	}
	if !e.Undo() || track(t, e.Project(), mt).Volume != 1 || e.CanUndo() {
		t.Fatal("one undo must take the whole drag back")
	}
	if !e.Redo() || track(t, e.Project(), mt).Volume != 0.6 {
		t.Fatal("redo of a drag")
	}
	// After Seal, the same slider starts a new step.
	_ = e.Coalesce("volume:"+mt, vol(0.5))
	e.Seal()
	_ = e.Coalesce("volume:"+mt, vol(0.4))
	if len(e.undo) != 3 {
		t.Fatalf("undo steps %d, want 3 (redo, drag, drag after Seal)", len(e.undo))
	}
	// Another key, an Apply and an Undo each end the run.
	_ = e.Coalesce("volume:"+at, vol(0.3))
	_ = e.Coalesce("volume:"+at, func(p Project) (Project, error) { return p.SetVolume(at, 0.2) })
	if len(e.undo) != 4 {
		t.Fatalf("undo steps %d, want 4", len(e.undo))
	}
	_ = e.Apply(func(p Project) (Project, error) { return p.SetMute(at, true) })
	_ = e.Coalesce("volume:"+at, func(p Project) (Project, error) { return p.SetVolume(at, 0.1) })
	if len(e.undo) != 6 {
		t.Fatalf("undo steps %d, want 6", len(e.undo))
	}
	// A failing command changes nothing, and neither does an empty key coalesce.
	if err := e.Coalesce("volume:"+at, vol(9)); err == nil || len(e.undo) != 6 {
		t.Fatal("failed coalesce recorded")
	}
	_ = e.Coalesce("", vol(1.1))
	_ = e.Coalesce("", vol(1.2))
	if len(e.undo) != 8 {
		t.Fatalf("an empty key must not coalesce: %d", len(e.undo))
	}
	// Coalescing after an undo drops the redo branch.
	e.Undo()
	_ = e.Coalesce("k", vol(1.3))
	if e.CanRedo() {
		t.Fatal("redo kept after a coalesced edit")
	}
}

func TestLookups(t *testing.T) {
	p := New("l")
	if _, ok := p.Track(tt); !ok {
		t.Fatal("track")
	}
	if _, ok := p.Track("zz"); ok {
		t.Fatal("bogus track")
	}
	if _, ok := p.TrackByKind("zz"); ok {
		t.Fatal("bogus kind")
	}
	if _, _, ok := p.FindClip("zz"); ok {
		t.Fatal("bogus clip")
	}
	if _, _, ok := p.FindClip(""); ok {
		t.Fatal("empty clip id")
	}
	if p.Duration() != 0 || p.ClipCount() != 0 {
		t.Fatal("empty duration")
	}
}

func TestCloneIndependence(t *testing.T) {
	p := New("c")
	p, _, _ = p.AddText(tt, 0, Second, Overlay{Text: "x"})
	q := p.Clone()
	q.Tracks[0].Clips[0].Overlay.Text = "y"
	q.Tracks[1].Name = "renamed"
	q.Assets = append(q.Assets, Asset{ID: "a9"})
	if p.Tracks[0].Clips[0].Overlay.Text != "x" || p.Tracks[1].Name != "Video" || len(p.Assets) != 0 {
		t.Fatal("clone shares memory with its source")
	}
	var zero Project
	if c := zero.Clone(); c.Assets == nil || c.Tracks == nil {
		t.Fatal("a clone's slices must not be nil")
	}
}

func TestNormalize(t *testing.T) {
	p := Project{Tracks: []Track{{ID: "text-1", Kind: TrackText, Clips: []Clip{{ID: "t2", Start: 50}, {ID: "t1", Start: 10}, {ID: "t3", Start: 10}}}, {ID: "video-1", Kind: TrackVideo}}}
	p.Normalize()
	if p.Assets == nil || p.Tracks[1].Clips == nil {
		t.Fatal("nil slices left")
	}
	got := p.Tracks[0].Clips
	if got[0].ID != "t1" || got[1].ID != "t3" || got[2].ID != "t2" {
		t.Fatalf("not sorted stably: %+v", got)
	}
	var empty Project
	empty.Normalize()
	if empty.Tracks == nil || empty.Assets == nil {
		t.Fatal("nil slices of an empty project")
	}
}

func TestOverflowAndLimits(t *testing.T) {
	p, vid, img, _, _ := fixture(t)
	if _, _, err := p.AddClip(vt, vid, MaxTime+1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, _, err := p.AddText(tt, MaxTime+1, Second, Overlay{Text: "x"}); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, _, err := p.AddText(tt, 0, MaxTime+1, Overlay{Text: "x"}); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	p, c, _ := p.AddClip(vt, img, 0)
	if _, err := p.MoveClip(c, MaxTime+1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, err := p.TrimClip(c, Tail, MaxTime+1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, err := p.TrimClip(c, Tail, -MaxTime-1); !errors.Is(err, ErrOutOfRange) {
		t.Fatal(err)
	}
	// A clip whose end would wrap int64 is refused instead of slipping past the overlap check.
	bad := p.Clone()
	bad.Tracks[1].Clips[0].Start = math.MaxInt64 - 8
	if err := bad.Validate(); !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("overflowing clip: %v", err)
	}
}

func TestNaNAndInf(t *testing.T) {
	p := New("n")
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := p.SetVolume(vt, f); err == nil {
			t.Errorf("volume %v accepted", f)
		}
		if _, _, err := p.AddText(tt, 0, Second, Overlay{Text: "x", Size: f}); err == nil {
			t.Errorf("size %v accepted", f)
		}
		if _, _, err := p.AddText(tt, 0, Second, Overlay{Text: "x", X: f, Y: 0.5}); err == nil {
			t.Errorf("x %v accepted", f)
		}
		if _, _, err := p.AddText(tt, 0, Second, Overlay{Text: "x", X: 0.5, Y: f}); err == nil {
			t.Errorf("y %v accepted", f)
		}
	}
	p, id, _ := p.AddText(tt, 0, Second, Overlay{Text: "x"})
	if _, err := p.SetOverlay(id, Overlay{Size: math.NaN(), Color: "#fff"}); err == nil {
		t.Fatal("NaN overlay accepted")
	}
	bad := p.Clone()
	bad.Tracks[1].Volume = math.NaN()
	if bad.Validate() == nil {
		t.Fatal("NaN volume validated")
	}
}

func TestValidateInvariants(t *testing.T) {
	good, vid, img, aud, _ := fixture(t)
	good, vc, _ := good.AddClip(vt, vid, 0)
	good, _, _ = good.AddClip(vt, img, 10*Second)
	good, _, _ = good.AddClip(at, aud, 0)
	good, tx, _ := good.AddText(tt, 0, Second, Overlay{Text: "x"})
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	type mut func(p *Project)
	clip := func(p *Project, id string) *Clip {
		ti, ci := p.locate(id)
		return &p.Tracks[ti].Clips[ci]
	}
	cases := map[string]struct {
		mut  mut
		want error
	}{
		"version":            {func(p *Project) { p.Version = 7 }, ErrInvalidValue},
		"long name":          {func(p *Project) { p.Name = strings.Repeat("n", MaxName+1) }, ErrInvalidValue},
		"zero width":         {func(p *Project) { p.Width = 0 }, ErrInvalidValue},
		"huge frame":         {func(p *Project) { p.Height = MaxFrame + 1 }, ErrInvalidValue},
		"fps zero":           {func(p *Project) { p.FPSNum = 0 }, ErrInvalidValue},
		"fps den zero":       {func(p *Project) { p.FPSDen = 0 }, ErrInvalidValue},
		"fps too high":       {func(p *Project) { p.FPSNum = 241 }, ErrInvalidValue},
		"fps below one":      {func(p *Project) { p.FPSNum, p.FPSDen = 1, 2 }, ErrInvalidValue},
		"fps den too big":    {func(p *Project) { p.FPSNum, p.FPSDen = 60000, 2002 }, ErrInvalidValue},
		"nextId zero":        {func(p *Project) { p.NextID = 0 }, ErrInvalidValue},
		"nextId huge":        {func(p *Project) { p.NextID = maxNextID + 1 }, ErrInvalidValue},
		"asset id empty":     {func(p *Project) { p.Assets[0].ID = "" }, ErrInvalidValue},
		"asset id chars":     {func(p *Project) { p.Assets[1].ID = "a b" }, ErrInvalidValue},
		"asset id long":      {func(p *Project) { p.Assets[1].ID = strings.Repeat("a", MaxID+1) }, ErrInvalidValue},
		"dup asset":          {func(p *Project) { p.Assets[1].ID = p.Assets[2].ID }, ErrDuplicate},
		"asset kind":         {func(p *Project) { p.Assets[2].Kind = "zip" }, ErrInvalidValue},
		"image with length":  {func(p *Project) { p.Assets[1].Duration = 5 }, ErrOutOfRange},
		"video no length":    {func(p *Project) { p.Assets[3].Kind, p.Assets[3].Duration = AssetVideo, 0 }, ErrOutOfRange},
		"track id":           {func(p *Project) { p.Tracks[2].ID = "" }, ErrInvalidValue},
		"dup track":          {func(p *Project) { p.Tracks[2].ID = p.Tracks[3].ID }, ErrDuplicate},
		"track equals asset": {func(p *Project) { p.Tracks[3].ID = p.Assets[3].ID }, ErrDuplicate},
		"track kind":         {func(p *Project) { p.Tracks[3].Kind = "vid" }, ErrInvalidValue},
		"no video track":     {func(p *Project) { p.Tracks = slices.Delete(p.Tracks, 1, 2) }, ErrInvalidValue},
		"no text track":      {func(p *Project) { p.Tracks = p.Tracks[1:] }, ErrInvalidValue},
		"clip fades":         {func(p *Project) { clip(p, vc).FadeIn, clip(p, vc).FadeOut = 6*Second, 5*Second }, ErrInvalidValue},
		"clip fade negative": {func(p *Project) { clip(p, vc).FadeOut = -1 }, ErrInvalidValue},
		"text clip fade":     {func(p *Project) { clip(p, tx).FadeIn = 1 }, ErrInvalidValue},
		"text clip muted":    {func(p *Project) { clip(p, tx).Muted = true }, ErrInvalidValue},
		"music video":        {func(p *Project) { p.Assets[0].Music = true }, ErrInvalidValue},
		"no tracks":          {func(p *Project) { p.Tracks = nil }, ErrInvalidValue},
		"volume":             {func(p *Project) { p.Tracks[1].Volume = 9 }, ErrInvalidValue},
		"track name":         {func(p *Project) { p.Tracks[1].Name = "a\xff" }, ErrInvalidValue},
		"clip id":            {func(p *Project) { clip(p, vc).ID = "c 1" }, ErrInvalidValue},
		"dup clip":           {func(p *Project) { clip(p, vc).ID = p.Assets[0].ID }, ErrDuplicate},
		"clip neg start":     {func(p *Project) { clip(p, vc).Start = -1 }, ErrOutOfRange},
		"clip too short":     {func(p *Project) { clip(p, vc).Duration = MinClip - 1 }, ErrOutOfRange},
		"clip zero":          {func(p *Project) { clip(p, vc).Duration = 0 }, ErrOutOfRange},
		"clip huge start":    {func(p *Project) { clip(p, tx).Start = MaxTime + 1 }, ErrOutOfRange},
		"missing asset":      {func(p *Project) { clip(p, vc).AssetID = "zz" }, ErrNotFound},
		"wrong track":        {func(p *Project) { clip(p, vc).AssetID = p.Assets[2].ID }, ErrWrongTrack},
		"past source":        {func(p *Project) { clip(p, vc).In = Second }, ErrOutOfRange},
		"image offset":       {func(p *Project) { p.Tracks[1].Clips[1].In = 5 }, ErrOutOfRange},
		"overlay on video":   {func(p *Project) { clip(p, vc).Overlay = &Overlay{} }, ErrWrongTrack},
		"overlap":            {func(p *Project) { p.Tracks[1].Clips[1].Start = 5 * Second }, ErrOverlap},
		"out of order":       {func(p *Project) { c := p.Tracks[1].Clips; c[0], c[1] = c[1], c[0] }, ErrInvalidValue},
		"text no overlay":    {func(p *Project) { clip(p, tx).Overlay = nil }, ErrInvalidValue},
		"text with asset":    {func(p *Project) { clip(p, tx).AssetID = p.Assets[0].ID }, ErrInvalidValue},
		"text with offset":   {func(p *Project) { clip(p, tx).In = 4 }, ErrInvalidValue},
		"text fades":         {func(p *Project) { clip(p, tx).Overlay.FadeIn = 2 * Second }, ErrInvalidValue},
		"text size zero":     {func(p *Project) { clip(p, tx).Overlay.Size = 0 }, ErrInvalidValue},
		"text x":             {func(p *Project) { clip(p, tx).Overlay.X = 1.5 }, ErrInvalidValue},
		"text colour":        {func(p *Project) { clip(p, tx).Overlay.Color = "blue" }, ErrInvalidValue},
	}
	for name, tc := range cases {
		p := good.Clone()
		tc.mut(&p)
		err := p.Validate()
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}
	// Errors say where the problem is.
	p := good.Clone()
	clip(&p, vc).In = Second
	if err := p.Validate(); err == nil || !strings.Contains(err.Error(), `track "video-1"`) || !strings.Contains(err.Error(), `clip "`+vc+`"`) {
		t.Fatalf("error lacks context: %v", err)
	}
	// More than one track of a kind is fine: the format is ready for it.
	multi := good.Clone()
	multi.Tracks = append(multi.Tracks, Track{ID: "video-2", Name: "B-roll", Kind: TrackVideo, Volume: 1, Clips: []Clip{}})
	if err := multi.Validate(); err != nil {
		t.Fatalf("a second video track: %v", err)
	}
}

func TestIDsNeverCollide(t *testing.T) {
	p, vid, _, aud, _ := fixture(t)
	p, c, _ := p.AddClip(vt, vid, 0)
	q := p.Clone()
	q.NextID = 1 // force the counter back onto IDs in use
	q, id, err := q.AddAsset(Asset{Name: "z", Kind: AssetAudio, Duration: Second})
	if err != nil || id == vid || id == aud {
		t.Fatalf("asset id %q err %v", id, err)
	}
	q.NextID = 1
	q, id2, _ := q.AddClip(at, id, 0)
	if id2 == c || id2 == "" {
		t.Fatalf("clip id %q collides", id2)
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	// A counter at its limit wraps to a free ID instead of overflowing.
	q.NextID = maxNextID
	q, id3, err := q.AddAsset(Asset{Name: "w", Kind: AssetImage})
	if err != nil || q.Validate() != nil {
		t.Fatalf("wrapped id %q: %v / %v", id3, err, q.Validate())
	}
	// A track named like a minted ID is skipped too.
	r := New("r")
	r.Tracks[1].ID = "a1"
	r, id4, _ := r.AddAsset(Asset{Name: "w", Kind: AssetImage})
	if id4 == "a1" {
		t.Fatal("asset took a track's id")
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestTrimHeadExtendsImageAndText(t *testing.T) {
	p, _, img, _, _ := fixture(t)
	p, c, _ := p.AddClip(vt, img, 3*Second)
	q, err := p.TrimClip(c, Head, -Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(c); cl.Start != 2*Second || cl.In != 0 || cl.Duration != 6*Second {
		t.Fatalf("image head %+v", cl)
	}
	q, err = q.TrimClip(c, Head, 500*ms)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(c); cl.In != 0 {
		t.Fatalf("image In moved %+v", cl)
	}
	p, tx, _ := p.AddText(tt, 2*Second, Second, Overlay{Text: "x"})
	q, err = p.TrimClip(tx, Head, -500*ms)
	if err != nil {
		t.Fatal(err)
	}
	if _, cl, _ := q.FindClip(tx); cl.Start != 1500*ms || cl.In != 0 {
		t.Fatalf("text head %+v", cl)
	}
	// split keeps In at zero for images and text
	s, r, err := p.SplitClip(c, 5*Second)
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
	p, a, _ := p.AddText(tt, 0, 4*Second, Overlay{Text: "a", FadeIn: 3 * Second, FadeOut: Second})
	p, _, _ = p.AddText(tt, Second, 500*ms, Overlay{Text: "b"})
	s, right, err := p.SplitClip(a, Second)
	if err != nil {
		t.Fatal(err)
	}
	_, l, _ := s.FindClip(a)
	_, r, _ := s.FindClip(right)
	if l.Overlay.FadeIn != Second || r.Overlay.FadeOut != Second {
		t.Fatalf("fades %+v %+v", l.Overlay, r.Overlay)
	}
	clips := s.Tracks[0].Clips
	for i := 1; i < len(clips); i++ {
		if clips[i-1].Start > clips[i].Start {
			t.Fatal("not sorted")
		}
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestFrameTimes(t *testing.T) {
	p := New("f")
	// 30 fps: frames start every 33 333.3 µs; the rounding never accumulates.
	if p.FrameTimeUs(0) != 0 || p.FrameTimeUs(1) != 33333 || p.FrameTimeUs(2) != 66667 || p.FrameTimeUs(3) != 100000 || p.FrameTimeUs(30) != Second || p.FrameTimeUs(900000) != 30000*Second {
		t.Fatalf("30 fps frame times %d %d %d", p.FrameTimeUs(1), p.FrameTimeUs(2), p.FrameTimeUs(30))
	}
	if p.FrameMidpointUs(0) != 16666 || p.FrameMidpointUs(14) != 483333 || p.FrameMidpointUs(15) != 516666 {
		t.Fatalf("midpoints %d %d %d", p.FrameMidpointUs(0), p.FrameMidpointUs(14), p.FrameMidpointUs(15))
	}
	var sum Us
	for i := range int64(3000) {
		d := p.FrameTimeUs(i+1) - p.FrameTimeUs(i)
		if d != 33333 && d != 33334 {
			t.Fatalf("frame %d lasts %d", i, d)
		}
		sum += d
	}
	if sum != 100*Second {
		t.Fatalf("3000 frames last %d µs, want exactly 100 s", sum)
	}
	// NTSC: 30000/1001.
	p.FPSNum, p.FPSDen = 30000, 1001
	if p.FrameTimeUs(1) != 33367 || p.FrameTimeUs(30000) != 1001*Second || p.FrameMidpointUs(0) != 16683 {
		t.Fatalf("NTSC %d %d %d", p.FrameTimeUs(1), p.FrameTimeUs(30000), p.FrameMidpointUs(0))
	}
	if math.Abs(p.FPS()-29.97002997) > 1e-6 {
		t.Fatalf("fps %v", p.FPS())
	}
	// Out-of-range indices and rates give 0, never a wrapped product.
	if p.FrameTimeUs(-4) != 0 || p.FrameTimeUs(math.MaxInt64) < 0 || p.FrameMidpointUs(math.MaxInt64) < 0 {
		t.Fatal("index clamp")
	}
	var zero Project
	if zero.FrameTimeUs(3) != 0 || zero.FrameMidpointUs(3) != 0 || zero.FrameCount() != 0 || zero.FPS() != 0 {
		t.Fatal("an invalid rate must give zeroes")
	}
}

func TestFrameCount(t *testing.T) {
	withLength := func(d Us, num, den int) Project {
		p := New("n")
		p.FPSNum, p.FPSDen = num, den
		p.Tracks[0].Clips = []Clip{{ID: "t1", Duration: d, Overlay: &Overlay{}}}
		return p
	}
	cases := []struct {
		d        Us
		num, den int
		want     int64
	}{
		{Second, 30, 1, 30},
		{Second + 10*ms, 30, 1, 30},          // 30.3 frames: the 31st midpoint is past the end
		{Second + 17*ms, 30, 1, 31},          // 30.51 frames
		{1500 * ms, 30, 1, 45},               //
		{MinClip, 30, 1, 3},                  //
		{MinClip, 1, 1, 1},                   // shorter than half a frame: still one frame
		{1001 * Second, 30000, 1001, 30000},  //
		{10 * Second, 60, 1, 600},            //
		{4 * 3600 * Second, 240, 1, 3456000}, // four hours at the top rate
	}
	for _, tc := range cases {
		p := withLength(tc.d, tc.num, tc.den)
		got := p.FrameCount()
		if got != tc.want {
			t.Errorf("FrameCount(%d µs at %d/%d) = %d, want %d", tc.d, tc.num, tc.den, got, tc.want)
			continue
		}
		// Every frame but a lone sub-half-frame one samples inside the timeline.
		if last := p.FrameMidpointUs(got - 1); got > 1 && last >= tc.d {
			t.Errorf("%d µs at %d/%d: last midpoint %d is past the end", tc.d, tc.num, tc.den, last)
		}
		if next := p.FrameMidpointUs(got); next < tc.d {
			t.Errorf("%d µs at %d/%d: frame %d at %d would still be inside", tc.d, tc.num, tc.den, got, next)
		}
	}
	if New("e").FrameCount() != 0 {
		t.Fatal("empty project has frames")
	}
}

func TestUsString(t *testing.T) {
	for u, want := range map[Us]string{0: "0s", MinClip: "0.1s", 1500 * ms: "1.5s", 90 * Second: "90s", 1: "0.000001s"} {
		if got := u.String(); got != want {
			t.Errorf("%d: %q, want %q", int64(u), got, want)
		}
	}
}

// Commands never change their receiver: checked wholesale by comparing a
// deep copy taken before with the receiver after.
func TestCommandsLeaveReceiverUntouched(t *testing.T) {
	p, vid, img, aud, mus := fixture(t)
	p, vc, _ := p.AddClip(vt, vid, 0)
	p, _, _ = p.AddClip(vt, img, 12*Second)
	p, ac, _ := p.AddClip(at, aud, 0)
	p, _, _ = p.AddClip(mt, mus, 0)
	p, tx, _ := p.AddText(tt, 0, 3*Second, Overlay{Text: "x", FadeIn: Second, FadeOut: Second})
	p, _, _ = p.AddText(tt, Second, Second, Overlay{Text: "y"})
	before := p.Clone()
	cmds := map[string]func() error{
		"AddAsset":        func() error { _, _, err := p.AddAsset(Asset{Name: "n", Kind: AssetImage}); return err },
		"AddClip":         func() error { _, _, err := p.AddClip(vt, img, 30*Second); return err },
		"AddText":         func() error { _, _, err := p.AddText(tt, 0, Second, Overlay{Text: "z"}); return err },
		"SetOverlay":      func() error { _, err := p.SetOverlay(tx, Overlay{Text: "q", Size: 0.2, Color: "#000"}); return err },
		"MoveClip":        func() error { _, err := p.MoveClip(tx, 9*Second); return err },
		"MoveClipToTrack": func() error { _, err := p.MoveClipToTrack(ac, mt, 40*Second); return err },
		"TrimHead":        func() error { _, err := p.TrimClip(tx, Head, 2*Second); return err },
		"TrimTail":        func() error { _, err := p.TrimClip(tx, Tail, -2500*ms); return err },
		"SplitClip":       func() error { _, _, err := p.SplitClip(vc, 4*Second); return err },
		"SplitText":       func() error { _, _, err := p.SplitClip(tx, Second); return err },
		"DeleteClip":      func() error { _, err := p.DeleteClip(vc); return err },
		"SetVolume":       func() error { _, err := p.SetVolume(at, 0.3); return err },
		"SetMute":         func() error { _, err := p.SetMute(at, true); return err },
		"RemoveAsset":     func() error { _, err := p.RemoveAsset(vid); return err },
		"SetFrame":        func() error { _, err := p.SetFrame(1080, 1920); return err },
	}
	for name, run := range cmds {
		if err := run(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(p, before) {
			t.Fatalf("%s changed its receiver", name)
		}
	}
}

func TestRemoveAsset(t *testing.T) {
	p, vid, img, aud, mus := fixture(t)
	p, _, _ = p.AddClip(vt, vid, 0)
	p, ic, _ := p.AddClip(vt, img, 10*Second)
	p, _, _ = p.AddClip(vt, vid, 15*Second)
	p, _, _ = p.AddClip(at, aud, 0)
	p, _, _ = p.AddClip(mt, aud, 0) // the same sound on two tracks
	p, _, _ = p.AddClip(mt, mus, 4*Second)
	p, tx, _ := p.AddText(tt, 0, Second, Overlay{Text: "stays"})

	q, err := p.RemoveAsset(vid)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := q.Asset(vid); ok || len(q.Assets) != 3 {
		t.Fatalf("assets after removing the video: %+v", q.Assets)
	}
	if v := track(t, q, vt).Clips; len(v) != 1 || v[0].ID != ic {
		t.Fatalf("the video's clips, and only they, should be gone: %+v", v)
	}
	if _, _, ok := q.FindClip(tx); !ok || q.ClipCount() != 5 {
		t.Fatalf("%d clips left", q.ClipCount())
	}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	// A sound on two tracks leaves both.
	r, err := q.RemoveAsset(aud)
	if err != nil || len(track(t, r, at).Clips) != 0 || len(track(t, r, mt).Clips) != 1 || r.Validate() != nil {
		t.Fatalf("%v: %+v", err, r.Tracks)
	}
	// An asset no clip plays goes just the same; one that is not there does not.
	bare, id, _ := New("n").AddAsset(Asset{Name: "n.png", Kind: AssetImage})
	if bare, err = bare.RemoveAsset(id); err != nil || len(bare.Assets) != 0 || bare.Assets == nil {
		t.Fatalf("%v %+v", err, bare.Assets)
	}
	for _, missing := range []string{"", "zz", vt, tx} {
		if _, err := p.RemoveAsset(missing); !errors.Is(err, ErrNotFound) {
			t.Errorf("RemoveAsset(%q): %v", missing, err)
		}
	}
	// The removed asset's ID is not given to the next one: the counter went on.
	if _, next, _ := q.AddAsset(Asset{Name: "n.png", Kind: AssetImage}); next == vid {
		t.Fatalf("the ID %q was minted again", next)
	}
}

func TestSetFrame(t *testing.T) {
	p, _, _, _, _ := fixture(t)
	for _, size := range [][2]int{{1920, 1080}, {1080, 1920}, {1080, 1080}, {1, 1}, {MaxFrame, MaxFrame}} {
		q, err := p.SetFrame(size[0], size[1])
		if err != nil || q.Width != size[0] || q.Height != size[1] || q.Validate() != nil {
			t.Errorf("SetFrame(%d, %d): %v, %dx%d", size[0], size[1], err, q.Width, q.Height)
		}
	}
	for _, size := range [][2]int{{0, 720}, {1280, 0}, {-1, -1}, {MaxFrame + 1, 720}, {1280, MaxFrame + 1}} {
		if q, err := p.SetFrame(size[0], size[1]); !errors.Is(err, ErrInvalidValue) || q.Width != 1280 || q.Height != 720 {
			t.Errorf("SetFrame(%d, %d): %v", size[0], size[1], err)
		}
	}
}

func TestFrameAt(t *testing.T) {
	p := New("f")
	for at, want := range map[Us]int64{-5: 0, 0: 0, 1: 0, 33332: 0, 33333: 1, 33334: 1, 66666: 1, 66667: 2, Second - 1: 29, Second: 30, 30000 * Second: 900000} {
		if got := p.FrameAt(at); got != want {
			t.Errorf("30 fps: FrameAt(%d) = %d, want %d", int64(at), got, want)
		}
	}
	// A frame holds its own start and every time up to the next one's, at
	// whatever rate.
	for _, rate := range [][2]int{{30, 1}, {30000, 1001}, {24000, 1001}, {60, 1}, {25, 1}, {1, 1}, {240, 1}} {
		p.FPSNum, p.FPSDen = rate[0], rate[1]
		for i := range int64(2000) {
			start, next := p.FrameTimeUs(i), p.FrameTimeUs(i+1)
			if p.FrameAt(start) != i || p.FrameAt(next-1) != i || p.FrameAt(next) != i+1 {
				t.Fatalf("%d/%d: frame %d from %d to %d: FrameAt gives %d, %d, %d", rate[0], rate[1], i, start, next, p.FrameAt(start), p.FrameAt(next-1), p.FrameAt(next))
			}
		}
	}
	if got := p.FrameAt(math.MaxInt64); got < 0 || got > 1<<30 {
		t.Fatalf("a time beyond every film: frame %d", got)
	}
	var zero Project
	if zero.FrameAt(Second) != 0 {
		t.Fatal("an invalid rate must give frame 0")
	}
}

// A backdrop is part of the overlay: it is copied with it, composed with it
// and kept by every command that changes the clip.
func TestOverlayBackdrop(t *testing.T) {
	p, id, err := New("b").AddText(tt, 0, 4*Second, Overlay{Text: "Title", Backdrop: true, FadeIn: Second})
	if err != nil {
		t.Fatal(err)
	}
	if f := p.Compose(2 * Second); len(f.Texts) != 1 || !f.Texts[0].Backdrop || f.Texts[0].Alpha != 1 {
		t.Fatalf("%+v", f.Texts)
	}
	q, right, _ := p.SplitClip(id, 2*Second)
	for _, half := range []string{id, right} {
		if _, c, _ := q.FindClip(half); !c.Overlay.Backdrop {
			t.Errorf("the half %s lost its backdrop", half)
		}
	}
	q, _ = p.TrimClip(id, Tail, -3500*ms) // too short for its fade, which shrinks
	if _, c, _ := q.FindClip(id); !c.Overlay.Backdrop || c.Overlay.FadeIn != 250*ms {
		t.Fatalf("after a trim: %+v", c.Overlay)
	}
	_, c, _ := p.FindClip(id)
	o := *c.Overlay
	o.Backdrop = false
	q, _ = p.SetOverlay(id, o)
	if _, c, _ := q.FindClip(id); c.Overlay.Backdrop {
		t.Fatal("the backdrop was not taken away")
	}
	if _, c, _ := p.FindClip(id); !c.Overlay.Backdrop {
		t.Fatal("SetOverlay changed its receiver")
	}
	// A text without one is as it always was.
	plain, pid, _ := New("b").AddText(tt, 0, Second, Overlay{Text: "plain"})
	if _, c, _ := plain.FindClip(pid); c.Overlay.Backdrop {
		t.Fatal("a new text has a backdrop")
	}
}

// TrimRange and TrimClip agree: every delta in the range is taken, and the
// first one outside it on either side is not.
func TestTrimRange(t *testing.T) {
	p, vid, img, aud, mus := fixture(t)
	p, v1, _ := p.AddClip(vt, vid, 2*Second)
	p, i1, _ := p.AddClip(vt, img, 12*Second)
	p, v2, _ := p.AddClip(vt, vid, 20*Second)
	p, a1, _ := p.AddClip(at, aud, 0)
	p, m1, _ := p.AddClip(mt, mus, Second)
	p, t1, _ := p.AddText(tt, 0, 3*Second, Overlay{Text: "x", FadeIn: Second, FadeOut: Second})
	p, t2, _ := p.AddText(tt, Second, Second, Overlay{Text: "y"})
	// A video trimmed on both sides has source to grow back into.
	p, _ = p.TrimClip(v2, Head, 3*Second)
	p, _ = p.TrimClip(v2, Tail, -2*Second)

	want := map[string][2][2]Us{ // clip: {head lo, head hi}, {tail lo, tail hi}
		v1: {{0, 10*Second - MinClip}, {MinClip - 10*Second, 0}},                  // its whole source, with the image right after it
		i1: {{0, 5*Second - MinClip}, {MinClip - 5*Second, 6 * Second}},           // an image: only its neighbours hold it
		v2: {{-3 * Second, 5*Second - MinClip}, {MinClip - 5*Second, 2 * Second}}, // back to what was trimmed off
		a1: {{0, 4*Second - MinClip}, {MinClip - 4*Second, 0}},                    // sound is as long as its file
		m1: {{0, 30*Second - MinClip}, {MinClip - 30*Second, 0}},                  // its source starts at the clip's start
		t1: {{0, 3*Second - MinClip}, {MinClip - 3*Second, MaxTime - 3*Second}},   // text is held by nothing
		t2: {{-Second, Second - MinClip}, {MinClip - Second, MaxTime - Second}},   // nor by the text under it
	}
	for id, ranges := range want {
		for e, r := range map[Edge][2]Us{Head: ranges[0], Tail: ranges[1]} {
			lo, hi, err := p.TrimRange(id, e)
			if err != nil || lo != r[0] || hi != r[1] {
				t.Errorf("TrimRange(%s, %d) = %d, %d, %v; want %d, %d", id, e, lo, hi, err, r[0], r[1])
				continue
			}
			if lo > 0 || hi < 0 {
				t.Errorf("TrimRange(%s, %d): the clip as it is lies outside %d..%d", id, e, lo, hi)
			}
			for _, inside := range []Us{lo, hi, 0, lo / 2, hi / 2} {
				if q, err := p.TrimClip(id, e, inside); err != nil || q.Validate() != nil {
					t.Errorf("TrimClip(%s, %d, %d), inside %d..%d: %v", id, e, inside, lo, hi, err)
				}
			}
			for _, outside := range []Us{lo - 1, hi + 1} {
				if _, err := p.TrimClip(id, e, outside); err == nil {
					t.Errorf("TrimClip(%s, %d, %d) was taken, outside %d..%d", id, e, outside, lo, hi)
				}
			}
		}
	}
	if _, _, err := p.TrimRange("zz", Head); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, _, err := p.TrimRange(v1, Edge(7)); !errors.Is(err, ErrInvalidValue) {
		t.Fatal(err)
	}
}
