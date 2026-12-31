package main

import (
	"errors"

	"github.com/FumingPower3925/ssve.org/internal/mp4mux"
)

// exportSession turns the encoded chunks that WebCodecs produces into an MP4.
// The browser calls begin once the encoders report their configuration, then
// video and audio for every chunk, and finish for the bytes.
type exportSession struct {
	m *mp4mux.Muxer
}

var errNoSession = errors.New("export: no session in progress")

// begin starts a session. asc may be nil for a silent video.
func (e *exportSession) begin(w, h uint16, timescale uint32, avcc []byte, sampleRate uint32, channels uint16, asc []byte) error {
	var audio *mp4mux.AudioConfig
	if len(asc) > 0 {
		audio = &mp4mux.AudioConfig{SampleRate: sampleRate, Channels: channels, ASC: asc}
	}
	m, err := mp4mux.New(mp4mux.VideoConfig{Width: w, Height: h, Timescale: timescale, AVCC: avcc}, audio)
	if err != nil {
		return err
	}
	e.m = m
	return nil
}

func (e *exportSession) video(data []byte, dur uint32, key bool, cts int32) error {
	if e.m == nil {
		return errNoSession
	}
	return e.m.AddVideo(mp4mux.Sample{Data: data, Duration: dur, Key: key, CTSOffset: cts})
}

func (e *exportSession) audio(data []byte, dur uint32) error {
	if e.m == nil {
		return errNoSession
	}
	return e.m.AddAudio(mp4mux.Sample{Data: data, Duration: dur})
}

// finish returns the file and ends the session.
func (e *exportSession) finish() ([]byte, error) {
	if e.m == nil {
		return nil, errNoSession
	}
	b, err := e.m.Bytes()
	e.m = nil
	return b, err
}
