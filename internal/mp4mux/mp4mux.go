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
	ErrConfig  = errors.New("mp4mux: invalid configuration")
	ErrSample  = errors.New("mp4mux: invalid sample")
	ErrNoVideo = errors.New("mp4mux: no video samples")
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
	v      VideoConfig
	a      *AudioConfig
	video  []Sample
	audio  []Sample
	vTotal uint64
	aTotal uint64
}

// New checks the configuration and returns a muxer. audio may be nil.
func New(v VideoConfig, audio *AudioConfig) (*Muxer, error) {
	if v.Width == 0 || v.Height == 0 {
		return nil, fmt.Errorf("%w: frame size", ErrConfig)
	}
	if v.Timescale == 0 {
		v.Timescale = 90000
	}
	if err := checkAVCC(v.AVCC); err != nil {
		return nil, err
	}
	v.AVCC = bytes.Clone(v.AVCC)
	if audio != nil {
		// The mp4a sample entry stores the rate as 16.16 fixed point, so it
		// holds at most 65535 Hz; higher rates are carried by the ASC alone.
		if audio.SampleRate == 0 || audio.SampleRate > 65535 || audio.Channels == 0 || len(audio.ASC) < 2 || len(audio.ASC) > 1<<20 {
			return nil, fmt.Errorf("%w: audio", ErrConfig)
		}
		c := *audio
		c.ASC = bytes.Clone(c.ASC)
		audio = &c
	}
	return &Muxer{v: v, a: audio}, nil
}

// checkAVCC validates an AVCDecoderConfigurationRecord: version 1, 4-byte NAL
// lengths (the muxer and WebCodecs both use them), and SPS/PPS lists that fit.
func checkAVCC(r []byte) error {
	bad := func(why string) error { return fmt.Errorf("%w: avcC %s", ErrConfig, why) }
	if len(r) < 7 || r[0] != 1 {
		return bad("record")
	}
	if r[4]&3 != 3 {
		return bad("must use 4-byte NAL lengths")
	}
	p := 5
	sets := func(n int) error {
		for i := 0; i < n; i++ {
			if p+2 > len(r) {
				return bad("truncated")
			}
			l := int(binary.BigEndian.Uint16(r[p:]))
			p += 2 + l
			if l == 0 || p > len(r) {
				return bad("parameter set length")
			}
		}
		return nil
	}
	nSPS := int(r[p] & 0x1f)
	p++
	if nSPS == 0 {
		return bad("has no SPS")
	}
	if err := sets(nSPS); err != nil {
		return err
	}
	if p >= len(r) {
		return bad("truncated")
	}
	nPPS := int(r[p])
	p++
	if nPPS == 0 {
		return bad("has no PPS")
	}
	return sets(nPPS)
}

// maxTotal bounds the summed duration of a track (in its timescale) so every
// derived 64-bit product stays far from overflow.
const maxTotal = 1 << 50

// AddVideo appends a video sample in decode order.
func (m *Muxer) AddVideo(s Sample) error {
	if len(s.Data) == 0 || s.Duration == 0 {
		return fmt.Errorf("%w: video", ErrSample)
	}
	if len(m.video) == 0 && !s.Key {
		return fmt.Errorf("%w: first video sample must be a key frame", ErrSample)
	}
	if m.vTotal+uint64(s.Duration) > maxTotal {
		return fmt.Errorf("%w: video longer than supported", ErrSample)
	}
	m.vTotal += uint64(s.Duration)
	s.Data = bytes.Clone(s.Data)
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
	if m.aTotal+uint64(s.Duration) > maxTotal {
		return fmt.Errorf("%w: audio longer than supported", ErrSample)
	}
	m.aTotal += uint64(s.Duration)
	s.Key = true
	s.Data = bytes.Clone(s.Data)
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
	offset uint64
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

// co64Limit is the file size from which chunk offsets need 64 bits. A
// variable so tests can reach the co64 path without a 4 GiB buffer.
var co64Limit uint64 = math.MaxUint32

func (m *Muxer) hasAudio() bool { return m.a != nil && len(m.audio) > 0 }

// Bytes returns the complete file.
func (m *Muxer) Bytes() ([]byte, error) {
	if len(m.video) == 0 {
		return nil, ErrNoVideo
	}
	chunks := m.layout()
	ftyp := box("ftyp", []byte("isom"), u32(512), []byte("isomiso2avc1mp41"))
	var payload uint64
	for _, c := range chunks {
		payload += uint64(c.size)
	}
	// moov has the same length whatever the offsets are, so size it first
	// (with 32-bit offsets), and switch to co64 and a 64-bit mdat size only
	// if the file would not fit.
	use64 := false
	moovLen := uint64(len(m.moov(chunks, false)))
	if uint64(len(ftyp))+moovLen+8+payload > co64Limit {
		use64 = true
		moovLen = uint64(len(m.moov(chunks, true)))
	}
	mdatHead := uint64(8)
	if use64 {
		mdatHead = 16
	}
	off := uint64(len(ftyp)) + moovLen + mdatHead
	for i := range chunks {
		chunks[i].offset = off
		off += uint64(chunks[i].size)
	}
	moov := m.moov(chunks, use64)

	var out bytes.Buffer
	out.Grow(len(ftyp) + len(moov) + int(mdatHead+payload))
	out.Write(ftyp)
	out.Write(moov)
	if use64 { // size 1 announces a 64-bit largesize after the type
		out.Write(u32(1))
		out.WriteString("mdat")
		out.Write(binary.BigEndian.AppendUint64(nil, mdatHead+payload))
	} else {
		out.Write(u32(uint32(mdatHead + payload)))
		out.WriteString("mdat")
	}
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

func u64(v uint64) []byte { return binary.BigEndian.AppendUint64(nil, v) }

// dur writes a duration as 32 bits in a version 0 box, or 64 in version 1.
func dur(v uint64, big bool) []byte {
	if big {
		return u64(v)
	}
	return u32(uint32(v))
}

// header builds a header box of version 0, or version 1 when a duration needs
// 64 bits; fields is called with the width of times and durations.
func header(typ string, flags uint32, d uint64, fields func(big bool) [][]byte) []byte {
	big := d > math.MaxUint32
	v := byte(0)
	if big {
		v = 1
	}
	return fullBox(typ, v, flags, fields(big)...)
}

func (m *Muxer) moov(chunks []chunk, use64 bool) []byte {
	// maxTotal keeps these products below 2^60.
	movieMs := sumDur(m.video) * 1000 / uint64(m.v.Timescale)
	trak := [][]byte{m.videoTrak(chunks, movieMs, use64)}
	nextID := uint32(2)
	if m.hasAudio() {
		ad := sumDur(m.audio) * 1000 / uint64(m.a.SampleRate)
		movieMs = max(movieMs, ad)
		trak = append(trak, m.audioTrak(chunks, ad, use64))
		nextID = 3
	}
	mvhd := header("mvhd", 0, movieMs, func(big bool) [][]byte {
		return [][]byte{dur(0, big), dur(0, big), u32(1000), dur(movieMs, big),
			u32(0x00010000), u16(0x0100), make([]byte, 10), identity(), make([]byte, 24), u32(nextID)}
	})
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
	return header("tkhd", 7, durMs, func(big bool) [][]byte {
		return [][]byte{dur(0, big), dur(0, big), u32(id), u32(0), dur(durMs, big),
			make([]byte, 8), u16(0), u16(0), u16(vol), u16(0), identity(), u32(w << 16), u32(h << 16)}
	})
}

func mdhd(ts uint32, d uint64) []byte {
	return header("mdhd", 0, d, func(big bool) [][]byte {
		return [][]byte{dur(0, big), dur(0, big), u32(ts), dur(d, big), u16(0x55c4), u16(0)}
	})
}

func hdlr(kind, name string) []byte {
	return fullBox("hdlr", 0, 0, u32(0), []byte(kind), make([]byte, 12), []byte(name+"\x00"))
}

func dinf() []byte {
	url := fullBox("url ", 0, 1)
	return box("dinf", fullBox("dref", 0, 0, u32(1), url))
}

func (m *Muxer) videoTrak(chunks []chunk, movieMs uint64, use64 bool) []byte {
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
	parts = append(parts, stscBox(chunks, 0), fullBox("stsz", 0, 0, u32(0), u32(uint32(len(m.video))), sizes), stcoBox(chunks, 0, use64))
	stbl := box("stbl", parts...)
	minf := box("minf", fullBox("vmhd", 0, 1, make([]byte, 8)), dinf(), stbl)
	mdia := box("mdia", mdhd(m.v.Timescale, sumDur(m.video)), hdlr("vide", "VideoHandler"), minf)
	return box("trak", tkhd(1, movieMs, 0, uint32(m.v.Width), uint32(m.v.Height)), mdia)
}

func (m *Muxer) audioTrak(chunks []chunk, durMs uint64, use64 bool) []byte {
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
		stcoBox(chunks, 1, use64))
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

// stcoBox lists chunk offsets: stco (32-bit), or co64 when the file is large.
func stcoBox(all []chunk, track int, use64 bool) []byte {
	var raw []byte
	n := 0
	for _, c := range all {
		if c.track != track {
			continue
		}
		if use64 {
			raw = append(raw, u64(c.offset)...)
		} else {
			raw = append(raw, u32(uint32(c.offset))...)
		}
		n++
	}
	if use64 {
		return fullBox("co64", 0, 0, u32(uint32(n)), raw)
	}
	return fullBox("stco", 0, 0, u32(uint32(n)), raw)
}

// expandable encodes a descriptor size as ISO 14496-1 expandable class
// sizes: base-128, most significant group first, bit 7 set on all but the last.
func expandable(n int) []byte {
	out := []byte{byte(n & 0x7f)}
	for n >>= 7; n > 0; n >>= 7 {
		out = append([]byte{byte(n&0x7f) | 0x80}, out...)
	}
	return out
}

func descriptor(tag byte, parts ...[]byte) []byte {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := append([]byte{tag}, expandable(n)...)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// esDescriptor builds the ES_Descriptor of an AAC-LC track.
func esDescriptor(asc []byte) []byte {
	dsi := descriptor(0x05, asc)
	dec := descriptor(0x04, []byte{0x40, 0x15, 0, 0, 0}, u32(0), u32(0), dsi) // object type 0x40 (AAC), audio stream
	sl := descriptor(0x06, []byte{0x02})
	return descriptor(0x03, u16(0), []byte{0}, dec, sl)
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
	if len(sps) < 4 || len(pps) == 0 || len(sps) > math.MaxUint16 || len(pps) > math.MaxUint16 {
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
