package editor

import (
	"math"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// ---- solo ----

// SetSolo solos or unsolos a track: while any track is soloed, only the
// soloed tracks are heard. It is one step of history.
func (c *Controller) SetSolo(trackID string, solo bool) {
	defer c.flush()
	c.setSolo(trackID, solo)
}

func (c *Controller) setSolo(id string, solo bool) {
	if !c.editable() {
		return
	}
	if !c.apply(func(p timeline.Project) (timeline.Project, error) { return p.SetSolo(id, solo) }) {
		return
	}
	if label := c.TrackLabel(c.ed.Project(), id); solo {
		c.say("%s is soloed.", label)
	} else {
		c.say("%s is no longer soloed.", label)
	}
}

// ---- gain ----

// GainPercent is a clip's gain as the whole percent the inspector shows.
func GainPercent(g float64) int { return int(math.Round(g * 100)) }

// SetClipGain sets the gain of the selected clip's sound, a factor from 0 to
// 2. A run of calls, as a slider makes while it is dragged, is one step of
// history: EndEdit ends it.
func (c *Controller) SetClipGain(id string, gain float64) {
	defer c.flush()
	if !c.editable() {
		return
	}
	err := c.ed.Coalesce("gain:"+id, func(p timeline.Project) (timeline.Project, error) { return p.SetClipGain(id, gain) })
	if err != nil {
		c.tell(c.friendly(err))
		return
	}
	c.touch(ChangedProject)
}

// NormalizeClip asks the host for the loudest sample in the stretch of
// sound a clip plays, to set its gain so that the peak reaches -1 dBFS. The
// answer comes later, through SetPeak.
func (c *Controller) NormalizeClip(id string) {
	defer c.flush()
	if !c.editable() {
		return
	}
	_, cl, ok := c.ed.Project().FindClip(id)
	if !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	if !c.Sounds(cl) {
		c.say("This clip has no sound to normalize.")
		return
	}
	c.ed.Seal()
	if err := c.host.MeasurePeak(id, cl.AssetID, cl.In, cl.SourceSpan()); err != nil {
		c.tell(c.sentence(err))
		return
	}
	c.say("Measuring the loudest peak of the clip…")
}

// SetPeak is the host's answer to NormalizeClip: the loudest sample of the
// clip's sound, of 1, or 0 for a sound that is silent or could not be read.
// The clip's gain is set to bring that to -1 dBFS, within 10% to 200%, as
// one step of history.
func (c *Controller) SetPeak(id string, peak float64) {
	defer c.flush()
	if !c.editable() {
		return
	}
	if _, _, ok := c.ed.Project().FindClip(id); !ok {
		c.tell(c.friendly(timeline.ErrNotFound))
		return
	}
	if _, ok := timeline.PeakGain(peak); !ok {
		c.say("This clip is silent: there is nothing to normalize.")
		return
	}
	var gain float64
	if !c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, g, err := p.NormalizeClip(id, peak)
		gain = g
		return q, err
	}) {
		return
	}
	c.say("Normalized: the gain of the clip is %d%%.", GainPercent(gain))
}

// ---- voice-over ----

// Recording reports whether a voice-over is being recorded.
func (c *Controller) Recording() bool { return c.recording }

// VoiceElapsed is how long the voice-over being recorded has lasted.
func (c *Controller) VoiceElapsed() timeline.Us { return c.voiceFor }

// voiceClock renders the length of a recording as m:ss.
func voiceClock(d timeline.Us) string { return FormatRuler(d, timeline.Second) }

// RecordVoice starts recording a voice-over from the microphone, or, while
// one is being recorded, stops it. The recording becomes an audio file of
// the project, with a clip on an audio track at the playhead of the moment
// it began.
func (c *Controller) RecordVoice() {
	defer c.flush()
	if c.recording {
		c.recording = false
		c.touch(ChangedTransport)
		if err := c.host.RecordVoice(false); err != nil {
			c.tell(c.sentence(err))
			return
		}
		c.say("Saving the recording…")
		return
	}
	if !c.editable() {
		return
	}
	if err := c.host.RecordVoice(true); err != nil {
		c.tell(c.sentence(err))
		return
	}
	c.recording, c.voiceAt, c.voiceFor = true, c.playhead, 0
	c.touch(ChangedTransport)
	c.say("Recording %s… Press Stop to finish.", voiceClock(0))
}

// SetVoice is the host telling how long the voice-over under way has lasted.
func (c *Controller) SetVoice(on bool, elapsed timeline.Us) {
	defer c.flush()
	if !on || !c.recording {
		return
	}
	c.voiceFor = elapsed
	c.say("Recording %s… Press Stop to finish.", voiceClock(elapsed))
}

// The reasons the host gives for a voice-over that was not made.
const (
	VoiceDenied      = "denied"      // the user, or the browser, refused the microphone
	VoiceMissing     = "missing"     // there is no microphone
	VoiceUnsupported = "unsupported" // the browser cannot record
	VoiceEmpty       = "empty"       // nothing was recorded
	VoiceBusy        = "busy"        // the last recording is still being saved
)

// VoiceFailed is the host telling that the recording stopped without a file:
// why is one of the Voice constants, or any other word for a fault, with its
// detail.
func (c *Controller) VoiceFailed(why, detail string) {
	defer c.flush()
	if c.recording {
		c.recording = false
		c.touch(ChangedTransport)
	}
	switch why {
	case VoiceDenied:
		c.say("The microphone is blocked. Allow it for this page in the browser to record a voice-over.")
	case VoiceMissing:
		c.say("No microphone was found.")
	case VoiceUnsupported:
		c.say("This browser cannot record from a microphone.")
	case VoiceEmpty:
		c.say("Nothing was recorded.")
	case VoiceBusy:
		c.say("The last recording is still being saved.")
	default:
		c.say("The recording failed: %s.", strings.TrimRight(detail, ". "))
	}
}

// ImportVoice takes the file of a finished voice-over: an audio asset, with
// a clip at the playhead of the moment the recording began, on the first
// audio track that has room there or, where none has, on a new one. It is
// one step of history. The result says which asset it is, or why it is none.
func (c *Controller) ImportVoice(m Media) Imported {
	defer c.flush()
	out := Imported{Key: m.Key}
	c.recording = false
	c.touch(ChangedTransport)
	if !c.editable() {
		out.Error = c.status
		return out
	}
	m.Kind = timeline.AssetAudio
	at := c.voiceAt
	var id, clip, track string
	if !c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, asset, err := p.AddAsset(timeline.Asset{Name: m.Name, Kind: timeline.AssetAudio, Duration: m.Duration, Size: m.Size, Hash: m.Hash})
		if err != nil {
			return p, err
		}
		tid := ""
		for _, t := range q.Tracks {
			if t.Kind != timeline.TrackAudio {
				continue
			}
			if _, _, err := q.AddClip(t.ID, asset, at); err == nil {
				tid = t.ID
				break
			}
		}
		if tid == "" {
			if q, tid, err = q.AddTrack(timeline.TrackAudio); err != nil {
				return p, err
			}
		}
		q, cid, err := q.AddClip(tid, asset, at)
		if err != nil {
			return p, err
		}
		id, clip, track = asset, cid, tid
		return q, nil
	}) {
		out.Error = c.status
		return out
	}
	out.ID = id
	c.bound[id] = true
	c.host.Bind(id, m.Key)
	c.touch(ChangedMedia)
	c.selectClip(clip)
	c.say("Voice-over added to %s at %s.", c.TrackLabel(c.ed.Project(), track), FormatTime(at))
	return out
}
