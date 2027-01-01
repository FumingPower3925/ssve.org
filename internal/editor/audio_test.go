package editor

import (
	"errors"
	"strings"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// The mark before the mute mark of a header solos the track: only the
// soloed tracks are heard, in the preview, and it is one step of history.
func TestHeaderSolosItsTrack(t *testing.T) {
	c, h, _ := loaded(t)
	c.Seek(sec)
	c.Press(HeaderW-MuteW-SoloW/2, laneMid(2))
	c.Release()
	if tr, _ := c.Project().Track("audio-1"); !tr.Solo || c.Status() != "A1 is soloed." || c.Playhead() != sec || c.Dragging() {
		t.Fatalf("solo %v, %q", tr.Solo, c.Status())
	}
	if a := h.last().Frame.Audio; len(a) != 1 || a[0].TrackID != "audio-1" {
		t.Fatalf("what sounds: %+v", a)
	}
	if st := c.State(); !st.Tracks[2].Solo || st.Tracks[1].Solo {
		t.Fatalf("state: %+v", st.Tracks)
	}
	c.SetSolo("audio-1", false)
	if tr, _ := c.Project().Track("audio-1"); tr.Solo || c.Status() != "A1 is no longer soloed." {
		t.Fatalf("solo %v, %q", tr.Solo, c.Status())
	}
	if a := h.last().Frame.Audio; len(a) != 2 {
		t.Fatalf("what sounds: %+v", a)
	}
	c.Undo()
	if tr, _ := c.Project().Track("audio-1"); !tr.Solo {
		t.Fatal("undo did not solo the track again")
	}
	c.Undo()
	c.Redo()
	c.Redo()
	// A text track has no sound to solo: its header does nothing.
	before := c.Project()
	c.Press(HeaderW-MuteW-SoloW/2, laneMid(0))
	c.Release()
	c.SetSolo("text-1", true)
	if c.Project().Tracks[0].Solo || len(c.Project().Tracks) != len(before.Tracks) {
		t.Fatal("a text track was soloed")
	}
	// The menu of a track solos it too.
	items := c.Menu(10, laneMid(1))
	for _, it := range items {
		if it.ID == MenuSoloTrack {
			if it.Label != "Solo track" {
				t.Fatalf("label %q", it.Label)
			}
			it.Run()
		}
	}
	if tr, _ := c.Project().Track("video-1"); !tr.Solo {
		t.Fatal("the menu did not solo the track")
	}
	for _, it := range c.Menu(10, laneMid(1)) {
		if it.ID == MenuSoloTrack && it.Label != "Unsolo track" {
			t.Fatalf("label %q", it.Label)
		}
	}
}

func TestClipGainIsOneStepPerDrag(t *testing.T) {
	c, h, _ := loaded(t)
	c.Select("c4")
	steps := func() (n int) {
		for c.CanUndo() {
			c.Undo()
			n++
		}
		for range n {
			c.Redo()
		}
		return n
	}
	before := steps()
	for _, g := range []float64{1.1, 1.4, 1.75} {
		c.SetClipGain("c4", g)
	}
	c.EndEdit()
	if _, cl, _ := c.Project().FindClip("c4"); cl.Gain != 1.75 {
		t.Fatalf("gain %v", cl.Gain)
	}
	if got := steps(); got != before+1 {
		t.Fatalf("a drag made %d steps", got-before)
	}
	c.Seek(sec)
	if a := h.last().Frame.Audio; len(a) != 2 || a[1].Gain != 1.75 && a[0].Gain != 1.75 {
		t.Fatalf("what sounds: %+v", a)
	}
	c.SetClipGain("c4", 2.5)
	if _, cl, _ := c.Project().FindClip("c4"); cl.Gain != 1.75 || !strings.HasPrefix(c.Status(), "That did not work") {
		t.Fatalf("gain %v, %q", cl.Gain, c.Status())
	}
	c.Undo()
	if _, cl, _ := c.Project().FindClip("c4"); cl.Gain != 0 {
		t.Fatalf("undo left gain %v", cl.Gain)
	}
	// A picture has no sound to gain.
	c.SetClipGain("c6", 1.5)
	if _, cl, _ := c.Project().FindClip("c6"); cl.Gain != 0 {
		t.Fatal("a picture got a gain")
	}
}

func TestNormalizeAsksTheHostAndSetsTheGain(t *testing.T) {
	c, h, _ := loaded(t)
	c.Select("c4")
	c.NormalizeClip("c4")
	if len(h.peaks) != 1 || h.peaks[0] != "c4/a3" || c.Status() != "Measuring the loudest peak of the clip…" {
		t.Fatalf("%v %q", h.peaks, c.Status())
	}
	// -12 dB (a peak of 0.25) reaches +6 dB and stops.
	c.SetPeak("c4", 0.25)
	if _, cl, _ := c.Project().FindClip("c4"); cl.Gain != timeline.MaxGain || c.Status() != "Normalized: the gain of the clip is 200%." {
		t.Fatalf("%v %q", cl.Gain, c.Status())
	}
	c.SetPeak("c4", 0.5)
	if _, cl, _ := c.Project().FindClip("c4"); cl.Gain != 1.782 || c.Status() != "Normalized: the gain of the clip is 178%." {
		t.Fatalf("%v %q", cl.Gain, c.Status())
	}
	c.Undo()
	if _, cl, _ := c.Project().FindClip("c4"); cl.Gain != timeline.MaxGain {
		t.Fatalf("undo: %v", cl.Gain)
	}
	c.SetPeak("c4", 0)
	if c.Status() != "This clip is silent: there is nothing to normalize." {
		t.Fatal(c.Status())
	}
	c.SetPeak("nope", 0.5)
	if c.Status() != "That is no longer in the project." {
		t.Fatal(c.Status())
	}
	// A picture has no sound, and a host that cannot measure says so.
	c.NormalizeClip("c6")
	if len(h.peaks) != 1 || c.Status() != "This clip has no sound to normalize." {
		t.Fatalf("%v %q", h.peaks, c.Status())
	}
	h.fail = errors.New("no decoder")
	c.NormalizeClip("c4")
	if c.Status() != "No decoder." {
		t.Fatal(c.Status())
	}
}

var voiceWAV = Media{Key: "k9", Name: "voiceover-1.wav", Kind: timeline.AssetAudio, Duration: 3 * sec, Size: 288044, Hash: "s1:dd"}

func TestRecordVoiceBecomesAClipOnAnAudioTrack(t *testing.T) {
	c, h, _ := fresh(t)
	c.Seek(0)
	c.RecordVoice()
	if !c.Recording() || len(h.voice) != 1 || !h.voice[0] || !strings.HasPrefix(c.Status(), "Recording 0:00…") || !c.State().Recording {
		t.Fatalf("%v %v %q", c.Recording(), h.voice, c.Status())
	}
	c.SetVoice(true, 3*sec+200*timeline.Millisecond)
	if c.Status() != "Recording 0:03… Press Stop to finish." || c.VoiceElapsed() != 3*sec+200*timeline.Millisecond {
		t.Fatal(c.Status())
	}
	// A film cannot be exported while recording.
	c.Export()
	if h.exports != 0 || c.Status() != "Stop the recording before exporting." {
		t.Fatalf("%d %q", h.exports, c.Status())
	}
	c.RecordVoice()
	if c.Recording() || len(h.voice) != 2 || h.voice[1] || c.Status() != "Saving the recording…" {
		t.Fatalf("%v %v %q", c.Recording(), h.voice, c.Status())
	}
	got := c.ImportVoice(voiceWAV)
	if got.ID == "" || got.Error != "" || got.Key != "k9" || h.bound[got.ID] != "k9" {
		t.Fatalf("%+v %v", got, h.bound)
	}
	p := c.Project()
	a, ok := p.Asset(got.ID)
	if !ok || a.Kind != timeline.AssetAudio || a.Music || a.Name != "voiceover-1.wav" || editorBadge(a) != "AUDIO" {
		t.Fatalf("asset %+v", a)
	}
	tr, _ := p.Track("audio-1")
	if len(tr.Clips) != 1 || tr.Clips[0].Start != 0 || tr.Clips[0].Duration != 3*sec || c.Selected() != tr.Clips[0].ID {
		t.Fatalf("clips %+v", tr.Clips)
	}
	if c.Status() != "Voice-over added to A1 at 0:00.0." {
		t.Fatal(c.Status())
	}
	c.Undo()
	if len(c.Project().Assets) != 0 || len(clips(c, "audio-1")) != 0 {
		t.Fatal("one undo did not take the voice-over away whole")
	}
}

func editorBadge(a timeline.Asset) string { return Badge(a) }

// A voice-over starts at the playhead of the moment it began; where the
// first audio track is taken there it goes on another, made if need be.
func TestVoiceOverFindsRoomAtThePlayhead(t *testing.T) {
	c, _, _ := loaded(t) // a 20 s sound on audio-1 from 0
	c.Seek(5 * sec)
	c.RecordVoice()
	c.Seek(8 * sec) // moved meanwhile: the clip goes where it began
	c.RecordVoice()
	got := c.ImportVoice(voiceWAV)
	if got.ID == "" {
		t.Fatalf("%+v %q", got, c.Status())
	}
	p := c.Project()
	var audio []timeline.Track
	for _, tr := range p.Tracks {
		if tr.Kind == timeline.TrackAudio {
			audio = append(audio, tr)
		}
	}
	if len(audio) != 2 || len(audio[0].Clips) != 1 || len(audio[1].Clips) != 1 || audio[1].Clips[0].Start != 5*sec || audio[1].Clips[0].AssetID != got.ID {
		t.Fatalf("tracks %+v", audio)
	}
	if c.Status() != "Voice-over added to A2 at 0:05.0." {
		t.Fatal(c.Status())
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	// With room at the playhead the first track takes it.
	c.Seek(25 * sec) // the playhead stays inside the film: at its end
	c.RecordVoice()
	c.RecordVoice()
	got = c.ImportVoice(Media{Key: "k10", Name: "voiceover-2.wav", Kind: timeline.AssetAudio, Duration: 2 * sec, Size: 1, Hash: "s1:ee"})
	if tr, _ := c.Project().Track("audio-1"); got.ID == "" || len(tr.Clips) != 2 || tr.Clips[1].Start != 20*sec {
		t.Fatalf("%+v %+v", got, tr.Clips)
	}
}

func TestVoiceOverFailuresAreSaidInWords(t *testing.T) {
	c, h, _ := fresh(t)
	for why, want := range map[string]string{
		VoiceDenied:      "The microphone is blocked. Allow it for this page in the browser to record a voice-over.",
		VoiceMissing:     "No microphone was found.",
		VoiceUnsupported: "This browser cannot record from a microphone.",
		VoiceEmpty:       "Nothing was recorded.",
		VoiceBusy:        "The last recording is still being saved.",
		"boom":           "The recording failed: it broke.",
	} {
		c.RecordVoice()
		if !c.Recording() {
			t.Fatal("not recording")
		}
		c.VoiceFailed(why, "it broke. ")
		if c.Recording() || c.Status() != want {
			t.Errorf("%s: %v %q", why, c.Recording(), c.Status())
		}
	}
	if len(c.Project().Assets) != 0 || c.CanUndo() {
		t.Fatal("a failed recording changed the project")
	}
	// A host that cannot record says why, and nothing is recording.
	h.fail = errors.New("no microphone here")
	c.RecordVoice()
	if c.Recording() || c.Status() != "No microphone here." {
		t.Fatalf("%v %q", c.Recording(), c.Status())
	}
	// A late tick of a recording that has stopped does nothing.
	c.SetVoice(true, 9*sec)
	if c.Recording() || c.VoiceElapsed() != 0 {
		t.Fatal("a tick started a recording")
	}
}

func TestVoiceOverIsRefusedWhileExporting(t *testing.T) {
	c, _, _ := loaded(t)
	if _, err := c.ExportBegin(); err != nil {
		t.Fatal(err)
	}
	c.RecordVoice()
	if c.Recording() {
		t.Fatal("recording began during an export")
	}
	if got := c.ImportVoice(voiceWAV); got.ID != "" || got.Error == "" {
		t.Fatalf("%+v", got)
	}
}
