// Package mp4mux is a dependency-free ISO-BMFF (MP4) muxer for already
// encoded H.264 video and optional AAC audio, such as the chunks produced
// by the browser's WebCodecs VideoEncoder and AudioEncoder.
//
// Video samples are AVCC (length-prefixed NAL units), as WebCodecs emits with
// avc.format = "avc"; Config.AVCC is the AVCDecoderConfigurationRecord that
// WebCodecs reports as decoderConfig.description. Audio samples are raw AAC
// frames and AudioConfig.ASC is the AudioSpecificConfig. The output has the
// moov box before mdat so it plays while downloading.
package mp4mux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
)

// Errors reported by the muxer.
var (
	ErrConfig   = errors.New("mp4mux: invalid configuration")
	ErrSample   = errors.New("mp4mux: invalid sample")
	ErrNoVideo  = errors.New("mp4mux: no video samples")
	ErrTooLarge = errors.New("mp4mux: output exceeds 4 GiB")
)

// VideoConfig describes the H.264 track.
type VideoConfig struct {
	Width, Height uint16
	// Timescale is ticks per second for sample durations (default 90000).
	Timescale uint32
	// AVCC is the AVCDecoderConfigurationRecord (the avcC box payload).
	AVCC []byte
}

// AudioConfig describes the optional AAC track.
type AudioConfig struct {
	SampleRate uint32
	Channels   uint16
	// ASC is the AAC AudioSpecificConfig.
	ASC []byte
}

// Sample is one encoded frame. Duration is in the track timescale (the
// sample rate for audio). CTSOffset is composition minus decode time, for
// video with reordered frames; leave 0 without B-frames.
type Sample struct {
	Data      []byte
	Duration  uint32
	Key       bool
	CTSOffset int32
}

// Muxer collects samples and writes the file.
type Muxer struct {
	v     VideoConfig
	a     *AudioConfig
	video []Sample
	audio []Sample
}

// New checks the configuration and returns a muxer. audio may be nil.
func New(v VideoConfig, audio *AudioConfig) (*Muxer, error) {
	if v.Width == 0 || v.Height == 0 {
		return nil, fmt.Errorf("%w: frame size", ErrConfig)
	}
	if v.Timescale == 0 {
		v.Timescale = 90000
	}
	if len(v.AVCC) < 7 || v.AVCC[0] != 1 {
		return nil, fmt.Errorf("%w: avcC record", ErrConfig)
	}
	if audio != nil {
		if audio.SampleRate == 0 || audio.Channels == 0 || len(audio.ASC) < 2 {
			return nil, fmt.Errorf("%w: audio", ErrConfig)
		}
		c := *audio
		audio = &c
	}
	return &Muxer{v: v, a: audio}, nil
}

// AddVideo appends a video sample in decode order.
func (m *Muxer) AddVideo(s Sample) error {
	if len(s.Data) == 0 || s.Duration == 0 {
		return fmt.Errorf("%w: video", ErrSample)
	}
	if len(m.video) == 0 && !s.Key {
		return fmt.Errorf("%w: first video sample must be a key frame", ErrSample)
	}
	m.video = append(m.video, s)
	return nil
}

// AddAudio appends an AAC frame.
func (m *Muxer) AddAudio(s Sample) error {
	if m.a == nil {
		return fmt.Errorf("%w: no audio track configured", ErrSample)
	}
	if len(s.Data) == 0 || s.Duration == 0 {
		return fmt.Errorf("%w: audio", ErrSample)
	}
	s.Key = true
	m.audio = append(m.audio, s)
	return nil
}

// WriteTo writes the MP4 file.
func (m *Muxer) WriteTo(w io.Writer) (int64, error) {
	b, err := m.Bytes()
	if err != nil {
		return 0, err
	}
	n, err := w.Write(b)
	return int64(n), err
}

// chunk is a run of consecutive samples of one track stored together.
type chunk struct {
	track  int // 0 video, 1 audio
	first  int // index of the first sample
	count  int
	size   int
	start  float64 // seconds, for interleaving
	offset uint32
}

func (m *Muxer) layout() []chunk {
	var out []chunk
	add := func(track int, s []Sample, ts uint32) {
		var t uint64
		c := chunk{track: track}
		var chunkTicks uint64
		for i, x := range s {
			if c.count == 0 {
				c.first, c.start = i, float64(t)/float64(ts)
			}
			c.count++
			c.size += len(x.Data)
			chunkTicks += uint64(x.Duration)
			t += uint64(x.Duration)
			if chunkTicks >= uint64(ts) { // about one second per chunk
				out = append(out, c)
				c, chunkTicks = chunk{track: track}, 0
			}
		}
		if c.count > 0 {
			out = append(out, c)
		}
	}
	add(0, m.video, m.v.Timescale)
	if m.a != nil {
		add(1, m.audio, m.a.SampleRate)
	}
	// Interleave by start time; the sort is stable, so each track's chunks stay in order.
	sort.SliceStable(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out
}

// Bytes returns the complete file.
func (m *Muxer) Bytes() ([]byte, error) {
	if len(m.video) == 0 {
		return nil, ErrNoVideo
	}
	chunks := m.layout()
	ftyp := box("ftyp", []byte("isom"), u32(512), []byte("isomiso2avc1mp41"))
	var mdatSize uint64 = 8
	for _, c := range chunks {
		mdatSize += uint64(c.size)
	}
	// moov has the same length whatever the offsets are, so size it first.
	moovLen := len(m.moov(chunks))
	base := uint64(len(ftyp) + moovLen + 8)
	if base+mdatSize > math.MaxUint32 {
		return nil, ErrTooLarge
	}
	off := uint32(base)
	for i := range chunks {
		chunks[i].offset = off
		off += uint32(chunks[i].size)
	}
	moov := m.moov(chunks)

	var out bytes.Buffer
	out.Grow(len(ftyp) + len(moov) + int(mdatSize))
	out.Write(ftyp)
	out.Write(moov)
	out.Write(u32(uint32(mdatSize)))
	out.WriteString("mdat")
	for _, c := range chunks {
		src := m.video
		if c.track == 1 {
			src = m.audio
		}
		for _, s := range src[c.first : c.first+c.count] {
			out.Write(s.Data)
		}
	}
	return out.Bytes(), nil
}

func (m *Muxer) moov(chunks []chunk) []byte {
	vDur := sumDur(m.video)
	movieMs := vDur * 1000 / uint64(m.v.Timescale)
	trak := [][]byte{m.videoTrak(chunks, movieMs)}
	nextID := uint32(2)
	if m.a != nil {
		if d := sumDur(m.audio) * 1000 / uint64(m.a.SampleRate); d > movieMs {
			movieMs = d
		}
		trak = append(trak, m.audioTrak(chunks, sumDur(m.audio)*1000/uint64(m.a.SampleRate)))
		nextID = 3
	}
	mvhd := fullBox("mvhd", 0, 0,
		u32(0), u32(0), u32(1000), u32(uint32(movieMs)),
		u32(0x00010000), u16(0x0100), make([]byte, 10), identity(), make([]byte, 24), u32(nextID))
	return box("moov", append([][]byte{mvhd}, trak...)...)
}

func sumDur(s []Sample) uint64 {
	var t uint64
	for _, x := range s {
		t += uint64(x.Duration)
	}
	return t
}

func identity() []byte {
	var b bytes.Buffer
	for _, v := range []uint32{0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000} {
		b.Write(u32(v))
	}
	return b.Bytes()
}

func tkhd(id uint32, durMs uint64, vol uint16, w, h uint32) []byte {
	return fullBox("tkhd", 0, 7, u32(0), u32(0), u32(id), u32(0), u32(uint32(durMs)),
		make([]byte, 8), u16(0), u16(0), u16(vol), u16(0), identity(), u32(w<<16), u32(h<<16))
}

func mdhd(ts uint32, dur uint64) []byte {
	return fullBox("mdhd", 0, 0, u32(0), u32(0), u32(ts), u32(uint32(dur)), u16(0x55c4), u16(0))
}

func hdlr(kind, name string) []byte {
	return fullBox("hdlr", 0, 0, u32(0), []byte(kind), make([]byte, 12), []byte(name+"\x00"))
}

func dinf() []byte {
	url := fullBox("url ", 0, 1)
	return box("dinf", fullBox("dref", 0, 0, u32(1), url))
}

func (m *Muxer) videoTrak(chunks []chunk, movieMs uint64) []byte {
	avc1 := box("avc1", make([]byte, 6), u16(1), make([]byte, 16), u16(m.v.Width), u16(m.v.Height),
		u32(0x00480000), u32(0x00480000), u32(0), u16(1), make([]byte, 32), u16(0x0018), u16(0xffff),
		box("avcC", m.v.AVCC))
	stsd := fullBox("stsd", 0, 0, u32(1), avc1)

	// stts: run-length durations.
	type run struct{ n, v uint32 }
	var runs []run
	for _, s := range m.video {
		if k := len(runs) - 1; k >= 0 && runs[k].v == s.Duration {
			runs[k].n++
		} else {
			runs = append(runs, run{1, s.Duration})
		}
	}
	stts := []byte{}
	for _, r := range runs {
		stts = append(stts, append(u32(r.n), u32(r.v)...)...)
	}
	var stss []byte
	nKey := 0
	for i, s := range m.video {
		if s.Key {
			stss = append(stss, u32(uint32(i+1))...)
			nKey++
		}
	}
	sizes := make([]byte, 0, 4*len(m.video))
	hasCTS := false
	for _, s := range m.video {
		sizes = append(sizes, u32(uint32(len(s.Data)))...)
		hasCTS = hasCTS || s.CTSOffset != 0
	}
	parts := [][]byte{stsd,
		fullBox("stts", 0, 0, u32(uint32(len(runs))), stts),
		fullBox("stss", 0, 0, u32(uint32(nKey)), stss)}
	if hasCTS {
		var cr []run
		var raw []byte
		for _, s := range m.video {
			if k := len(cr) - 1; k >= 0 && cr[k].v == uint32(s.CTSOffset) {
				cr[k].n++
			} else {
				cr = append(cr, run{1, uint32(s.CTSOffset)})
			}
		}
		for _, r := range cr {
			raw = append(raw, append(u32(r.n), u32(r.v)...)...)
		}
		parts = append(parts, fullBox("ctts", 1, 0, u32(uint32(len(cr))), raw))
	}
	parts = append(parts, stscBox(chunks, 0), fullBox("stsz", 0, 0, u32(0), u32(uint32(len(m.video))), sizes), stcoBox(chunks, 0))
	stbl := box("stbl", parts...)
	minf := box("minf", fullBox("vmhd", 0, 1, make([]byte, 8)), dinf(), stbl)
	mdia := box("mdia", mdhd(m.v.Timescale, sumDur(m.video)), hdlr("vide", "VideoHandler"), minf)
	return box("trak", tkhd(1, movieMs, 0, uint32(m.v.Width), uint32(m.v.Height)), mdia)
}

func (m *Muxer) audioTrak(chunks []chunk, durMs uint64) []byte {
	a := m.a
	esds := fullBox("esds", 0, 0, esDescriptor(a.ASC))
	mp4a := box("mp4a", make([]byte, 6), u16(1), make([]byte, 8), u16(a.Channels), u16(16), u16(0), u16(0),
		u32(a.SampleRate<<16), esds)
	stsd := fullBox("stsd", 0, 0, u32(1), mp4a)
	type run struct{ n, v uint32 }
	var runs []run
	sizes := make([]byte, 0, 4*len(m.audio))
	for _, s := range m.audio {
		if k := len(runs) - 1; k >= 0 && runs[k].v == s.Duration {
			runs[k].n++
		} else {
			runs = append(runs, run{1, s.Duration})
		}
		sizes = append(sizes, u32(uint32(len(s.Data)))...)
	}
	var stts []byte
	for _, r := range runs {
		stts = append(stts, append(u32(r.n), u32(r.v)...)...)
	}
	stbl := box("stbl", stsd,
		fullBox("stts", 0, 0, u32(uint32(len(runs))), stts),
		stscBox(chunks, 1),
		fullBox("stsz", 0, 0, u32(0), u32(uint32(len(m.audio))), sizes),
		stcoBox(chunks, 1))
	minf := box("minf", fullBox("smhd", 0, 0, u16(0), u16(0)), dinf(), stbl)
	mdia := box("mdia", mdhd(a.SampleRate, sumDur(m.audio)), hdlr("soun", "SoundHandler"), minf)
	return box("trak", tkhd(2, durMs, 0x0100, 0, 0), mdia)
}

// stscBox maps chunks to sample counts, run-length coded.
func stscBox(all []chunk, track int) []byte {
	var raw []byte
	n, last, idx := 0, -1, 0
	for _, c := range all {
		if c.track != track {
			continue
		}
		idx++
		if c.count != last {
			raw = append(raw, append(append(u32(uint32(idx)), u32(uint32(c.count))...), u32(1)...)...)
			n++
			last = c.count
		}
	}
	return fullBox("stsc", 0, 0, u32(uint32(n)), raw)
}

func stcoBox(all []chunk, track int) []byte {
	var raw []byte
	n := 0
	for _, c := range all {
		if c.track == track {
			raw = append(raw, u32(c.offset)...)
			n++
		}
	}
	return fullBox("stco", 0, 0, u32(uint32(n)), raw)
}

// esDescriptor builds the ES_Descriptor of an AAC-LC track.
func esDescriptor(asc []byte) []byte {
	dec := append([]byte{0x40, 0x15, 0, 0, 0}, append(u32(0), u32(0)...)...) // object type 0x40, audio stream
	dec = append(dec, 0x05, byte(len(asc)))
	dec = append(dec, asc...)
	decCfg := append([]byte{0x04, byte(len(dec))}, dec...)
	sl := []byte{0x06, 0x01, 0x02}
	es := append(append(u16(0), 0), append(decCfg, sl...)...)
	return append([]byte{0x03, byte(len(es))}, es...)
}

func u16(v uint16) []byte { return binary.BigEndian.AppendUint16(nil, v) }
func u32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

func box(typ string, parts ...[]byte) []byte {
	n := 8
	for _, p := range parts {
		n += len(p)
	}
	b := make([]byte, 0, n)
	b = binary.BigEndian.AppendUint32(b, uint32(n))
	b = append(b, typ...)
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

func fullBox(typ string, version byte, flags uint32, parts ...[]byte) []byte {
	head := []byte{version, byte(flags >> 16), byte(flags >> 8), byte(flags)}
	return box(typ, append([][]byte{head}, parts...)...)
}

// AVCCFromSPSPPS builds an avcC record from one SPS and one PPS (without
// start codes or length prefixes).
func AVCCFromSPSPPS(sps, pps []byte) ([]byte, error) {
	if len(sps) < 4 || len(pps) == 0 {
		return nil, fmt.Errorf("%w: SPS/PPS", ErrConfig)
	}
	b := []byte{1, sps[1], sps[2], sps[3], 0xff, 0xe1}
	b = append(b, u16(uint16(len(sps)))...)
	b = append(b, sps...)
	b = append(b, 1)
	b = append(b, u16(uint16(len(pps)))...)
	return append(b, pps...), nil
}

// AnnexBToAVCC converts start-code delimited NAL units to 4-byte
// length-prefixed ones.
func AnnexBToAVCC(in []byte) []byte {
	var out []byte
	sc, n := nextStart(in, 0)
	for sc >= 0 {
		body := sc + n
		next, nn := nextStart(in, body)
		end := next
		if next < 0 {
			end = len(in)
		}
		nal := in[body:end]
		if next >= 0 { // trailing_zero_8bits before the next start code
			nal = bytes.TrimRight(nal, "\x00")
		}
		if len(nal) > 0 {
			out = append(out, u32(uint32(len(nal)))...)
			out = append(out, nal...)
		}
		sc, n = next, nn
	}
	return out
}

// nextStart returns the index and length (3 or 4) of the next start code at or after i.
func nextStart(b []byte, i int) (int, int) {
	for ; i+3 <= len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 {
			if b[i+2] == 1 {
				return i, 3
			}
			if i+4 <= len(b) && b[i+2] == 0 && b[i+3] == 1 {
				return i, 4
			}
		}
	}
	return -1, 0
}
