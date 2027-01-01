// Package export runs one export of a project to an MP4 file.
//
// A Session freezes the project when the export begins. Every frame of the
// film is composed from that copy, so nothing done in the editor meanwhile
// can change it. The session also lays the file out: the encoders (WebCodecs,
// in the browser) keep the encoded chunks and tell the session only their
// sizes; it returns the file's header and the order in which the chunks
// follow it. The bytes of the film never pass through Go.
package export

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/mp4mux"
	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// MaxDuration is the longest film a session exports.
const MaxDuration = 4 * 3600 * timeline.Second

// Errors of a session.
var (
	ErrEmpty   = errors.New("export: there is nothing to export yet")
	ErrTooLong = errors.New("export: a film can be at most four hours long")
	ErrOrder   = errors.New("export: called out of order")
	ErrFrames  = errors.New("export: the encoder did not return one chunk for every frame")
	ErrConfig  = errors.New("export: unsupported encoder configuration")
)

// AudioClip is one stretch of sound in the film's mix: Duration of an
// asset's sound from In, heard at Start, at Gain (its track's volume times
// its clip's gain). It rises to that over
// FadeIn and falls from it over FadeOut, along the curve of timeline.Ease.
type AudioClip struct {
	AssetID  string      `json:"assetId"`
	Start    timeline.Us `json:"start"`
	In       timeline.Us `json:"in"`
	Duration timeline.Us `json:"duration"`
	Gain     float64     `json:"gain"`
	FadeIn   timeline.Us `json:"fadeIn"`
	FadeOut  timeline.Us `json:"fadeOut"`
	Speed    float64     `json:"speed,omitzero"`
}

// Video is the encoded video as its encoder describes it.
type Video struct {
	// AVCC is the decoder configuration record: WebCodecs'
	// decoderConfig.description with avc.format "avc".
	AVCC []byte
	// The colour space by the names of WebCodecs' VideoColorSpace, "" where
	// the encoder gave none.
	Primaries, Transfer, Matrix string
	FullRange                   bool
}

// Audio is the encoded audio as its encoder describes it.
type Audio struct {
	// Codec is the WebCodecs codec string: "mp4a.40.2" (AAC) or "opus".
	Codec      string
	SampleRate int
	Channels   int
	// Description is decoderConfig.description: the AudioSpecificConfig of
	// AAC, the identification header of Opus (which may be missing).
	Description []byte
}

// Options configures an export session. The zero value burns in all captions.
type Options struct {
	// HideCaptions omits caption overlays on the Captions track from composed
	// video frames so the exported MP4/GIF stays clean for sidecar .srt/.vtt
	// files while keeping titles and lower-thirds on Text tracks visible.
	HideCaptions bool
}

// Session is one export, from the moment the project is frozen to the header
// of the finished file.
type Session struct {
	id           string
	comp         *timeline.Composer
	json         []byte
	duration     timeline.Us
	frames       int64
	width        int
	height       int
	hideCaptions bool

	mux        *mp4mux.Muxer
	frameTicks uint32 // length of a frame in the video track's timescale
	audioScale uint32 // the audio track's timescale, 0 without audio
	video      int64  // frames recorded
	finished   bool
}

// Begin freezes p for an export named id with default options (captions burned
// in). The project must be valid and have something to show.
func Begin(id string, p timeline.Project) (*Session, error) {
	return BeginWithOptions(id, p, Options{})
}

// BeginWithOptions freezes p for an export named id with opts.
func BeginWithOptions(id string, p timeline.Project, opts Options) (*Session, error) {
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("export: %w", err)
	}
	d := p.Duration()
	if d <= 0 {
		return nil, ErrEmpty
	}
	if d > MaxDuration {
		return nil, ErrTooLong
	}
	q := p.Clone()
	q.Normalize()
	data, err := project.Save(q)
	if err != nil {
		return nil, fmt.Errorf("export: %w", err)
	}
	// H.264 codes whole macroblock pairs of chroma: sizes are even.
	w, h := max(2, q.Width&^1), max(2, q.Height&^1)
	return &Session{
		id: id, comp: timeline.NewComposerForSize(q, w, h), json: data, duration: d, frames: q.FrameCount(),
		width: w, height: h, hideCaptions: opts.HideCaptions,
	}, nil
}

// ID names the session. Calls about another session are stale.
func (s *Session) ID() string { return s.id }

// Project is the frozen project.
func (s *Session) Project() timeline.Project { return s.comp.Project() }

// JSON is the frozen project as a project file.
func (s *Session) JSON() []byte { return s.json }

// Duration is the length of the film.
func (s *Session) Duration() timeline.Us { return s.duration }

// Frames is how many frames the film has. Frame i shows the project at
// FrameMidpointUs(i).
func (s *Session) Frames() int64 { return s.frames }

// Size is the frame size of the encoded film: the project's, made even.
func (s *Session) Size() (width, height int) { return s.width, s.height }

// Compose says what the film shows at time t, which is kept inside the film.
func (s *Session) Compose(t timeline.Us) timeline.Frame {
	f := s.comp.Frame(max(0, min(t, s.duration-1)))
	if s.hideCaptions && len(f.Texts) > 0 {
		f.Texts = slices.DeleteFunc(f.Texts, func(tl timeline.TextLayer) bool { return tl.Caption })
		if f.Texts == nil {
			f.Texts = []timeline.TextLayer{}
		}
	}
	return f
}

// AudioPlan lists every stretch of sound in the film, in track order: the
// clips of unmuted video, audio and music tracks that have sound and are
// not muted themselves. Where a cross-dissolve joins two clips of a video
// track each stretch runs on past its end, or in before its start, as far
// as its source goes, and its fade is the ramp of the transition, as
// timeline.Track.AudioSpan has it: the preview sounds the same.
func (s *Session) AudioPlan() []AudioClip { return AudioPlanOf(s.comp.Project()) }

// AudioPlanOf is the plan of the sound of p, a project as a session holds it
// (frozen, and normalized). Auto-captioning lists the sound of the film
// with it without starting an export, which would lock the editor.
func AudioPlanOf(p timeline.Project) []AudioClip {
	plan := []AudioClip{}
	for _, t := range p.Tracks {
		if !p.Audible(t) {
			continue
		}
		for i, c := range t.Clips {
			a, ok := p.Asset(c.AssetID)
			if !ok || a.Kind == timeline.AssetImage || c.Muted || c.Freeze {
				continue
			}
			span := t.AudioSpan(i, a)
			plan = append(plan, AudioClip{AssetID: c.AssetID, Start: span.Start, In: span.In, Duration: span.Duration, Gain: t.Volume * c.EffectiveGain(), FadeIn: span.FadeIn, FadeOut: span.FadeOut, Speed: c.Speed})
		}
	}
	return plan
}

// ResampleAudio resamples mono PCM samples at playback rate speed using linear
// interpolation, matching the browser export audio mixdown. At 2x, output length
// is halved and samples advance twice as fast; at 0.5x, output length doubles.
func ResampleAudio(src []float32, speed float64) []float32 {
	if len(src) == 0 {
		return []float32{}
	}
	if !timeline.ValidSpeed(speed) || speed == 1 {
		out := make([]float32, len(src))
		copy(out, src)
		return out
	}
	n := max(1, int(math.Round(float64(len(src))/speed)))
	out := make([]float32, n)
	for i := range n {
		pos := float64(i) * speed
		idx := int(math.Floor(pos))
		if idx >= len(src) {
			break
		}
		next := min(idx+1, len(src)-1)
		frac := float32(pos - float64(idx))
		out[i] = src[idx] + (src[next]-src[idx])*frac
	}
	return out
}

// rate picks the video track's timescale and the length of a frame in it,
// so that the frame rate is exact: 30 fps is 3000 ticks of 90000, 30000/1001
// is 3003.
func rate(p timeline.Project) (timescale, frame uint32) {
	k := max(1, 90000/p.FPSNum)
	return uint32(p.FPSNum * k), uint32(p.FPSDen * k)
}

// Configure tells the session what the encoders produce, once, before any
// chunk. audio is nil for a film without sound.
func (s *Session) Configure(v Video, audio *Audio) error {
	if s.mux != nil || s.finished {
		return fmt.Errorf("%w: configured twice", ErrOrder)
	}
	p := s.comp.Project()
	timescale, frame := rate(p)
	vc := mp4mux.VideoConfig{
		Width: uint16(s.width), Height: uint16(s.height), Timescale: timescale, AVCC: v.AVCC,
		Color: mp4mux.ColorSpaceFromNames(v.Primaries, v.Transfer, v.Matrix, v.FullRange),
	}
	var ac *mp4mux.AudioConfig
	if audio != nil {
		c, err := audioConfig(*audio)
		if err != nil {
			return err
		}
		ac = &c
	}
	m, err := mp4mux.New(vc, ac)
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	s.mux, s.frameTicks = m, frame
	if ac != nil {
		s.audioScale = ac.SampleRate
		if ac.Codec == mp4mux.CodecOpus {
			s.audioScale = mp4mux.OpusTimescale
		}
	}
	return nil
}

func audioConfig(a Audio) (mp4mux.AudioConfig, error) {
	if a.SampleRate < 1 || a.SampleRate > math.MaxInt32 || a.Channels < 1 || a.Channels > 255 {
		return mp4mux.AudioConfig{}, fmt.Errorf("%w: %d Hz, %d channels", ErrConfig, a.SampleRate, a.Channels)
	}
	switch {
	case a.Codec == "opus" && len(a.Description) > 0:
		c, err := mp4mux.OpusConfig(a.Description)
		if err != nil {
			return c, fmt.Errorf("export: %w", err)
		}
		return c, nil
	case a.Codec == "opus":
		return mp4mux.AudioConfig{Codec: mp4mux.CodecOpus, SampleRate: uint32(a.SampleRate), Channels: uint16(a.Channels)}, nil
	case strings.HasPrefix(a.Codec, "mp4a.40."):
		return mp4mux.AudioConfig{Codec: mp4mux.CodecAAC, SampleRate: uint32(a.SampleRate), Channels: uint16(a.Channels), ASC: a.Description}, nil
	}
	return mp4mux.AudioConfig{}, fmt.Errorf("%w: audio codec %q", ErrConfig, a.Codec)
}

func (s *Session) open() error {
	switch {
	case s.finished:
		return fmt.Errorf("%w: the export has finished", ErrOrder)
	case s.mux == nil:
		return fmt.Errorf("%w: not configured", ErrOrder)
	}
	return nil
}

// AddVideo records the next encoded frame, in order: its size in bytes and
// whether it is a key frame. Its length is the film's frame length.
func (s *Session) AddVideo(size uint32, key bool) error {
	if err := s.open(); err != nil {
		return err
	}
	if s.video >= s.frames {
		return fmt.Errorf("%w: more than the film's %d", ErrFrames, s.frames)
	}
	if err := s.mux.AddVideoMeta(size, s.frameTicks, key, 0); err != nil {
		return fmt.Errorf("export: %w", err)
	}
	s.video++
	return nil
}

// AddAudio records the next encoded audio frame, in order: its size in bytes
// and its length, as the encoder reported it.
func (s *Session) AddAudio(size uint32, length timeline.Us) error {
	if err := s.open(); err != nil {
		return err
	}
	if s.audioScale == 0 {
		return fmt.Errorf("%w: no audio was configured", ErrOrder)
	}
	if length <= 0 || length > timeline.Second {
		return fmt.Errorf("%w: audio frame of %s", ErrConfig, length)
	}
	// An encoder reports whole microseconds for a whole number of samples
	// (1024 at 48 kHz is 21333): rounding gives the samples back.
	ticks := (int64(length)*int64(s.audioScale) + int64(timeline.Second)/2) / int64(timeline.Second)
	if err := s.mux.AddAudioMeta(size, uint32(max(1, ticks))); err != nil {
		return fmt.Errorf("export: %w", err)
	}
	return nil
}

// Finish ends the session and returns the file up to its sample data, and
// the order in which the encoded chunks must follow: appended to the header
// in that order they are the MP4 file.
func (s *Session) Finish() (header []byte, order []mp4mux.ChunkRef, err error) {
	if err := s.open(); err != nil {
		return nil, nil, err
	}
	if s.video != s.frames {
		return nil, nil, fmt.Errorf("%w: %d of %d", ErrFrames, s.video, s.frames)
	}
	header, order, err = s.mux.Header()
	if err != nil {
		return nil, nil, fmt.Errorf("export: %w", err)
	}
	s.finished, s.mux = true, nil
	return header, order, nil
}
