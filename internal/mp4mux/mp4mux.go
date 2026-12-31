// Package mp4mux is a dependency-free ISO-BMFF (MP4) muxer for already
// encoded H.264 video and optional AAC or Opus audio, such as the chunks
// produced by the browser's WebCodecs VideoEncoder and AudioEncoder.
//
// Video samples are AVCC (length-prefixed NAL units), as WebCodecs emits with
// avc.format = "avc"; VideoConfig.AVCC is the AVCDecoderConfigurationRecord
// that WebCodecs reports as decoderConfig.description. Audio samples are raw
// AAC frames (AudioConfig.ASC is the AudioSpecificConfig) or Opus packets.
// The output has the moov box before mdat, so it plays while downloading.
//
// A muxer works in one of two ways. Given the samples' bytes (AddVideo,
// AddAudio) it writes the whole file (WriteTo, Bytes). Given only their sizes
// (AddVideoMeta, AddAudioMeta) it lays the file out and returns everything
// before the sample data (Header) with the order the data must follow: the
// caller, which still holds the encoded chunks, appends them itself, and the
// muxer never holds a byte of media. The browser build exports that way.
package mp4mux

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
)

// Errors reported by the muxer.
var (
	ErrConfig   = errors.New("mp4mux: invalid configuration")
	ErrSample   = errors.New("mp4mux: invalid sample")
	ErrNoVideo  = errors.New("mp4mux: no video samples")
	ErrNoData   = errors.New("mp4mux: samples were added without their data")
	ErrTooLarge = errors.New("mp4mux: file too large for memory")
)

// ColorSpace is how the video's colours are coded, as the code points of
// ISO/IEC 23091-2 (ITU-T H.273). The zero value means unspecified, which is
// written as BT.709, limited range.
type ColorSpace struct {
	Primaries, Transfer, Matrix uint16
	FullRange                   bool
}

// BT709 is HD video's colour space, limited range.
var BT709 = ColorSpace{Primaries: 1, Transfer: 1, Matrix: 1}

// ColorSpaceFromNames maps the names of WebCodecs' VideoColorSpace, as
// "bt709" or "smpte170m", to code points. A name it does not know (or "")
// takes BT.709's value for that field.
func ColorSpaceFromNames(primaries, transfer, matrix string, fullRange bool) ColorSpace {
	c := BT709
	c.FullRange = fullRange
	if v, ok := map[string]uint16{"bt709": 1, "bt470bg": 5, "smpte170m": 6, "bt2020": 9, "smpte432": 12}[primaries]; ok {
		c.Primaries = v
	}
	if v, ok := map[string]uint16{"bt709": 1, "smpte170m": 6, "linear": 8, "iec61966-2-1": 13, "pq": 16, "hlg": 18}[transfer]; ok {
		c.Transfer = v
	}
	if v, ok := map[string]uint16{"rgb": 0, "bt709": 1, "bt470bg": 5, "smpte170m": 6, "bt2020-ncl": 9}[matrix]; ok {
		c.Matrix = v
	}
	return c
}

// VideoConfig describes the H.264 track.
type VideoConfig struct {
	Width, Height uint16
	// Timescale is ticks per second for sample durations (default 90000).
	Timescale uint32
	// AVCC is the AVCDecoderConfigurationRecord (the avcC box payload).
	AVCC []byte
	// Color is written as a colr box, so that players need not guess.
	Color ColorSpace
}

// Audio codecs.
const (
	CodecAAC  = "aac"
	CodecOpus = "opus"
)

// OpusTimescale is the timescale of every Opus track: Opus always decodes
// at 48 kHz, whatever rate went in.
const OpusTimescale = 48000

// AudioConfig describes the optional audio track.
type AudioConfig struct {
	// Codec is CodecAAC (also when empty) or CodecOpus.
	Codec string
	// SampleRate is the sampling rate. For AAC it is also the track's
	// timescale; for Opus it is the rate of the original input, kept for
	// information, and the timescale is OpusTimescale.
	SampleRate uint32
	Channels   uint16
	// ASC is the AAC AudioSpecificConfig (AAC only).
	ASC []byte
	// Delay is how many samples, in the track's timescale, the decoder
	// puts out before the first real one: AAC's priming, Opus's pre-skip.
	// It is written as an edit list, so that sound and picture line up.
	Delay uint32
}

// timescale is the unit of the track's sample durations.
func (a *AudioConfig) timescale() uint32 {
	if a.Codec == CodecOpus {
		return OpusTimescale
	}
	return a.SampleRate
}

// OpusConfig returns the configuration of an Opus track from the
// identification header ("OpusHead", RFC 7845 section 5.1) an encoder
// reports, as WebCodecs does in decoderConfig.description.
func OpusConfig(head []byte) (AudioConfig, error) {
	bad := func(why string) (AudioConfig, error) {
		return AudioConfig{}, fmt.Errorf("%w: OpusHead %s", ErrConfig, why)
	}
	if len(head) < 19 || string(head[:8]) != "OpusHead" {
		return bad("missing")
	}
	if head[8] > 15 {
		return bad("version")
	}
	if family := head[18]; family != 0 {
		return bad("channel mapping family (only mono and stereo are supported)")
	}
	ch := uint16(head[9])
	if ch < 1 || ch > 2 {
		return bad("channel count")
	}
	rate := binary.LittleEndian.Uint32(head[12:])
	if rate == 0 {
		rate = OpusTimescale
	}
	return AudioConfig{Codec: CodecOpus, Channels: ch, SampleRate: rate, Delay: uint32(binary.LittleEndian.Uint16(head[10:]))}, nil
}

// Sample is one encoded frame. Duration is in the track timescale. CTSOffset
// is composition minus decode time, for video with reordered frames; leave 0
// without B-frames.
type Sample struct {
	Data      []byte
	Duration  uint32
	Key       bool
	CTSOffset int32
}

// meta is what the sample tables say of a sample.
type meta struct {
	size uint32
	dur  uint32
	cts  int32
	key  bool
}

// track is the samples of one track: their tables, and their bytes when the
// muxer was given them.
type track struct {
	samples []meta
	data    [][]byte
	total   uint64 // summed durations
}

// Tracks, as ChunkRef names them.
const (
	TrackVideo = 0
	TrackAudio = 1
)

// ChunkRef is a run of consecutive samples of one track stored together:
// Count samples of Track (TrackVideo or TrackAudio) starting at sample First.
type ChunkRef struct {
	Track, First, Count int
}

// Muxer collects samples and writes the file.
type Muxer struct {
	v VideoConfig
	a *AudioConfig
	t [2]track
	// layout says the samples came without data (AddVideoMeta, AddAudioMeta);
	// set says a first sample fixed that.
	layout, set bool
}

// maxConfig bounds a decoder configuration record.
const maxConfig = 1 << 20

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
	if v.Color == (ColorSpace{}) {
		v.Color = BT709
	}
	if audio != nil {
		c := *audio
		if err := checkAudio(&c); err != nil {
			return nil, err
		}
		audio = &c
	}
	return &Muxer{v: v, a: audio}, nil
}

// checkAudio validates an audio configuration and makes it the muxer's own.
func checkAudio(a *AudioConfig) error {
	bad := func(why string) error { return fmt.Errorf("%w: audio %s", ErrConfig, why) }
	if a.Channels == 0 {
		return bad("channel count")
	}
	switch a.Codec {
	case "", CodecAAC:
		a.Codec = CodecAAC
		// The sample entry stores the rate as 16.16 fixed point, so it holds
		// at most 65535 Hz; higher rates are carried by the ASC alone.
		if a.SampleRate == 0 || a.SampleRate > math.MaxUint16 {
			return bad("sample rate")
		}
		if len(a.ASC) < 2 || len(a.ASC) > maxConfig {
			return bad("AudioSpecificConfig")
		}
		a.ASC = bytes.Clone(a.ASC)
	case CodecOpus:
		if a.Channels > 2 {
			return bad("channel count (Opus tracks are mono or stereo)")
		}
		if a.SampleRate == 0 {
			a.SampleRate = OpusTimescale
		}
		if a.Delay > math.MaxUint16 {
			return bad("pre-skip")
		}
		a.ASC = nil
	default:
		return bad("codec " + a.Codec)
	}
	return nil
}

// checkAVCC validates an AVCDecoderConfigurationRecord: version 1, 4-byte NAL
// lengths (the muxer and WebCodecs both use them), and SPS/PPS lists that fit.
func checkAVCC(r []byte) error {
	bad := func(why string) error { return fmt.Errorf("%w: avcC %s", ErrConfig, why) }
	if len(r) < 7 || r[0] != 1 {
		return bad("record")
	}
	if len(r) > maxConfig {
		return bad("too long")
	}
	if r[4]&3 != 3 {
		return bad("must use 4-byte NAL lengths")
	}
	p := 5
	sets := func(n int) error {
		for range n {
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

// add appends a sample to a track, with its data or, when data is nil and
// withData is false, without.
func (m *Muxer) add(ti int, what string, s meta, data []byte, withData bool) error {
	if s.size == 0 || s.dur == 0 {
		return fmt.Errorf("%w: %s sample without size or duration", ErrSample, what)
	}
	t := &m.t[ti]
	if m.set && m.layout == withData {
		return fmt.Errorf("%w: samples with and without data in one file", ErrSample)
	}
	if ti == TrackVideo && len(t.samples) == 0 && !s.key {
		return fmt.Errorf("%w: first video sample must be a key frame", ErrSample)
	}
	if t.total+uint64(s.dur) > maxTotal {
		return fmt.Errorf("%w: %s longer than supported", ErrSample, what)
	}
	if len(t.samples) >= math.MaxInt32 {
		return fmt.Errorf("%w: too many %s samples", ErrSample, what)
	}
	m.set, m.layout = true, !withData
	t.total += uint64(s.dur)
	t.samples = append(t.samples, s)
	if withData {
		t.data = append(t.data, bytes.Clone(data))
	}
	return nil
}

func sizeOf(data []byte) (uint32, bool) {
	if uint64(len(data)) > math.MaxUint32 {
		return 0, false
	}
	return uint32(len(data)), true
}

// AddVideo appends a video sample, with its data, in decode order.
func (m *Muxer) AddVideo(s Sample) error {
	n, ok := sizeOf(s.Data)
	if !ok {
		return fmt.Errorf("%w: video sample too large", ErrSample)
	}
	return m.add(TrackVideo, "video", meta{size: n, dur: s.Duration, cts: s.CTSOffset, key: s.Key}, s.Data, true)
}

// AddAudio appends an audio frame with its data.
func (m *Muxer) AddAudio(s Sample) error {
	if m.a == nil {
		return fmt.Errorf("%w: no audio track configured", ErrSample)
	}
	n, ok := sizeOf(s.Data)
	if !ok {
		return fmt.Errorf("%w: audio sample too large", ErrSample)
	}
	return m.add(TrackAudio, "audio", meta{size: n, dur: s.Duration, key: true}, s.Data, true)
}

// AddVideoMeta appends a video sample of size bytes without its data, in
// decode order, for Header.
func (m *Muxer) AddVideoMeta(size, dur uint32, key bool, cts int32) error {
	return m.add(TrackVideo, "video", meta{size: size, dur: dur, cts: cts, key: key}, nil, false)
}

// AddAudioMeta appends an audio frame of size bytes without its data, for Header.
func (m *Muxer) AddAudioMeta(size, dur uint32) error {
	if m.a == nil {
		return fmt.Errorf("%w: no audio track configured", ErrSample)
	}
	return m.add(TrackAudio, "audio", meta{size: size, dur: dur, key: true}, nil, false)
}

// chunk is a ChunkRef with where it goes.
type chunk struct {
	ChunkRef
	size   uint64
	start  float64 // seconds, for interleaving
	offset uint64
}

// chunks groups each track's samples into runs of about a second and
// interleaves the tracks by time.
func (m *Muxer) chunks() []chunk {
	var out []chunk
	add := func(ti int, ts uint32) {
		var t, ticks uint64
		c := chunk{Track: ti}
		for i, s := range m.t[ti].samples {
			if c.Count == 0 {
				c.First, c.start = i, float64(t)/float64(ts)
			}
			c.Count++
			c.size += uint64(s.size)
			ticks += uint64(s.dur)
			t += uint64(s.dur)
			if ticks >= uint64(ts) { // about one second per chunk
				out = append(out, c)
				c, ticks = chunk{Track: ti}, 0
			}
		}
		if c.Count > 0 {
			out = append(out, c)
		}
	}
	add(TrackVideo, m.v.Timescale)
	if m.hasAudio() {
		add(TrackAudio, m.a.timescale())
	}
	// The sort is stable, so each track's chunks stay in order, and video
	// goes before the audio that starts with it.
	slices.SortStableFunc(out, func(a, b chunk) int { return cmp.Compare(a.start, b.start) })
	return out
}

// co64Limit is the file size from which chunk offsets need 64 bits. A
// variable so tests can reach the co64 path without a 4 GiB file.
var co64Limit uint64 = math.MaxUint32

// maxBytes is the largest file Bytes builds in memory. A variable so tests
// can reach the limit without the memory.
var maxBytes uint64 = math.MaxInt

func (m *Muxer) hasAudio() bool { return m.a != nil && len(m.t[TrackAudio].samples) > 0 }

// plan lays the file out: everything before the sample data, the chunks in
// file order, and the size of the whole file.
func (m *Muxer) plan() (header []byte, chunks []chunk, total uint64, err error) {
	if len(m.t[TrackVideo].samples) == 0 {
		return nil, nil, 0, ErrNoVideo
	}
	chunks = m.chunks()
	ftyp := box("ftyp", []byte("isom"), u32(512), []byte("isomiso2avc1mp41"))
	var payload uint64
	for _, c := range chunks {
		payload += c.size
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
		off += chunks[i].size
	}
	header = slices.Concat(ftyp, m.moov(chunks, use64))
	if use64 { // size 1 announces a 64-bit largesize after the type
		header = append(header, u32(1)...)
		header = append(header, "mdat"...)
		header = append(header, u64(mdatHead+payload)...)
	} else {
		header = append(header, u32(uint32(mdatHead+payload))...)
		header = append(header, "mdat"...)
	}
	return header, chunks, off, nil
}

// Header returns the file up to and including the mdat box header, and the
// order in which the samples' data must follow it. Appending the bytes of
// the samples each ChunkRef names, in order, completes the file. It is the
// whole of what a muxer given no data (AddVideoMeta, AddAudioMeta) produces,
// and takes a few bytes per sample.
func (m *Muxer) Header() (header []byte, order []ChunkRef, err error) {
	header, chunks, _, err := m.plan()
	if err != nil {
		return nil, nil, err
	}
	order = make([]ChunkRef, len(chunks))
	for i, c := range chunks {
		order[i] = c.ChunkRef
	}
	return header, order, nil
}

// WriteTo writes the MP4 file, streaming the samples: nothing but the header
// is assembled in memory. The samples must have been added with their data.
func (m *Muxer) WriteTo(w io.Writer) (int64, error) {
	header, chunks, _, err := m.plan()
	if err != nil {
		return 0, err
	}
	if m.layout {
		return 0, ErrNoData
	}
	n, err := w.Write(header)
	written := int64(n)
	if err != nil {
		return written, err
	}
	for _, c := range chunks {
		for _, d := range m.t[c.Track].data[c.First : c.First+c.Count] {
			n, err := w.Write(d)
			written += int64(n)
			if err != nil {
				return written, err
			}
		}
	}
	return written, nil
}

// Bytes returns the complete file. The samples must have been added with
// their data.
func (m *Muxer) Bytes() ([]byte, error) {
	_, _, total, err := m.plan()
	if err != nil {
		return nil, err
	}
	if m.layout {
		return nil, ErrNoData
	}
	if total > maxBytes { // also keeps the conversion below from wrapping where int is 32 bits
		return nil, fmt.Errorf("%w: %d bytes", ErrTooLarge, total)
	}
	var out bytes.Buffer
	out.Grow(int(total))
	if _, err := m.WriteTo(&out); err != nil {
		return nil, err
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

// movieTimescale is the unit of mvhd, tkhd and edit list durations.
const movieTimescale = 1000

func (m *Muxer) moov(chunks []chunk, use64 bool) []byte {
	// maxTotal keeps these products below 2^60.
	movieDur := m.t[TrackVideo].total * movieTimescale / uint64(m.v.Timescale)
	trak := [][]byte{m.videoTrak(chunks, movieDur, use64)}
	nextID := uint32(2)
	if m.hasAudio() {
		ad := m.audioPlayed() * movieTimescale / uint64(m.a.timescale())
		movieDur = max(movieDur, ad)
		trak = append(trak, m.audioTrak(chunks, ad, use64))
		nextID = 3
	}
	mvhd := header("mvhd", 0, movieDur, func(big bool) [][]byte {
		return [][]byte{dur(0, big), dur(0, big), u32(movieTimescale), dur(movieDur, big),
			u32(0x00010000), u16(0x0100), make([]byte, 10), identity(), make([]byte, 24), u32(nextID)}
	})
	return box("moov", append([][]byte{mvhd}, trak...)...)
}

// audioDelay is the delay that can be cut: never the whole track.
func (m *Muxer) audioDelay() uint64 {
	if d := uint64(m.a.Delay); d < m.t[TrackAudio].total {
		return d
	}
	return 0
}

// audioPlayed is the length of the audio that plays, in its timescale: the
// track without the decoder's delay.
func (m *Muxer) audioPlayed() uint64 { return m.t[TrackAudio].total - m.audioDelay() }

func identity() []byte {
	var b bytes.Buffer
	for _, v := range []uint32{0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000} {
		b.Write(u32(v))
	}
	return b.Bytes()
}

func tkhd(id uint32, d uint64, vol uint16, w, h uint32) []byte {
	return header("tkhd", 7, d, func(big bool) [][]byte {
		return [][]byte{dur(0, big), dur(0, big), u32(id), u32(0), dur(d, big),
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

// edts is an edit list of one edit: play played (movie timescale) of the
// media starting at skip (media timescale), which drops a decoder's delay.
func edts(played, skip uint64) []byte {
	big := played > math.MaxUint32 || skip > math.MaxInt32
	v := byte(0)
	if big {
		v = 1
	}
	return box("edts", fullBox("elst", v, 0, u32(1), dur(played, big), dur(skip, big), u16(1), u16(0)))
}

type run struct{ n, v uint32 }

// appendRun appends v to run-length coded values.
func appendRun(rs []run, v uint32) []run {
	if k := len(rs) - 1; k >= 0 && rs[k].v == v {
		rs[k].n++
		return rs
	}
	return append(rs, run{1, v})
}

func runBytes(rs []run) []byte {
	out := make([]byte, 0, 8*len(rs))
	for _, r := range rs {
		out = binary.BigEndian.AppendUint32(out, r.n)
		out = binary.BigEndian.AppendUint32(out, r.v)
	}
	return out
}

// sampleTables builds the boxes every track has: stts, then stss and ctts
// where they say something, stsc, stsz and stco.
func (m *Muxer) sampleTables(ti int, chunks []chunk, use64 bool) [][]byte {
	samples := m.t[ti].samples
	var durs, offs []run
	sizes := make([]byte, 0, 4*len(samples))
	var keys []byte
	nKey, hasCTS := 0, false
	for i, s := range samples {
		durs = appendRun(durs, s.dur)
		offs = appendRun(offs, uint32(s.cts))
		sizes = binary.BigEndian.AppendUint32(sizes, s.size)
		hasCTS = hasCTS || s.cts != 0
		if s.key {
			keys = binary.BigEndian.AppendUint32(keys, uint32(i+1))
			nKey++
		}
	}
	parts := [][]byte{fullBox("stts", 0, 0, u32(uint32(len(durs))), runBytes(durs))}
	if ti == TrackVideo { // every audio frame is a sync sample: no stss says so
		parts = append(parts, fullBox("stss", 0, 0, u32(uint32(nKey)), keys))
	}
	if hasCTS {
		parts = append(parts, fullBox("ctts", 1, 0, u32(uint32(len(offs))), runBytes(offs)))
	}
	return append(parts, stscBox(chunks, ti), fullBox("stsz", 0, 0, u32(0), u32(uint32(len(samples))), sizes), stcoBox(chunks, ti, use64))
}

func (m *Muxer) videoTrak(chunks []chunk, movieDur uint64, use64 bool) []byte {
	c := m.v.Color
	full := byte(0)
	if c.FullRange {
		full = 0x80
	}
	colr := box("colr", []byte("nclx"), u16(c.Primaries), u16(c.Transfer), u16(c.Matrix), []byte{full})
	avc1 := box("avc1", make([]byte, 6), u16(1), make([]byte, 16), u16(m.v.Width), u16(m.v.Height),
		u32(0x00480000), u32(0x00480000), u32(0), u16(1), make([]byte, 32), u16(0x0018), u16(0xffff),
		box("avcC", m.v.AVCC), colr)
	stsd := fullBox("stsd", 0, 0, u32(1), avc1)
	stbl := box("stbl", append([][]byte{stsd}, m.sampleTables(TrackVideo, chunks, use64)...)...)
	minf := box("minf", fullBox("vmhd", 0, 1, make([]byte, 8)), dinf(), stbl)
	mdia := box("mdia", mdhd(m.v.Timescale, m.t[TrackVideo].total), hdlr("vide", "VideoHandler"), minf)
	return box("trak", tkhd(1, movieDur, 0, uint32(m.v.Width), uint32(m.v.Height)), mdia)
}

// audioEntry is the sample entry of the audio track: mp4a with the AAC
// configuration in esds, or Opus with dOps.
func (m *Muxer) audioEntry() []byte {
	a := m.a
	entry := func(typ string, rate uint32, config []byte) []byte {
		return box(typ, make([]byte, 6), u16(1), make([]byte, 8), u16(a.Channels), u16(16), u16(0), u16(0), u32(rate<<16), config)
	}
	if a.Codec == CodecOpus {
		// OpusSpecificBox: version, channels, pre-skip, input rate, output
		// gain 0 and channel mapping family 0, big-endian unlike OpusHead.
		dops := box("dOps", []byte{0, byte(a.Channels)}, u16(uint16(a.Delay)), u32(a.SampleRate), u16(0), []byte{0})
		return entry("Opus", OpusTimescale, dops)
	}
	return entry("mp4a", a.SampleRate, fullBox("esds", 0, 0, esDescriptor(a.ASC)))
}

func (m *Muxer) audioTrak(chunks []chunk, played uint64, use64 bool) []byte {
	stsd := fullBox("stsd", 0, 0, u32(1), m.audioEntry())
	tables := append([][]byte{stsd}, m.sampleTables(TrackAudio, chunks, use64)...)
	if m.a.Codec == CodecOpus {
		tables = append(tables, m.rollGroup()...)
	}
	stbl := box("stbl", tables...)
	minf := box("minf", fullBox("smhd", 0, 0, u16(0), u16(0)), dinf(), stbl)
	mdia := box("mdia", mdhd(m.a.timescale(), m.t[TrackAudio].total), hdlr("soun", "SoundHandler"), minf)
	parts := [][]byte{tkhd(2, played, 0x0100, 0, 0)}
	if d := m.audioDelay(); d > 0 {
		parts = append(parts, edts(played, d))
	}
	return box("trak", append(parts, mdia)...)
}

// opusPreRoll is how much an Opus decoder must decode before its output is
// right: 80 ms, in samples at 48 kHz.
const opusPreRoll = 3840

// rollGroup says how many frames before the one sought a player must decode
// first (the "roll" sample group), which an Opus track has to state: an sgpd
// box with the one distance, and an sbgp box giving it to every sample.
func (m *Muxer) rollGroup() [][]byte {
	samples := m.t[TrackAudio].samples
	frame := uint64(samples[0].dur)
	distance := min((opusPreRoll+frame-1)/frame, math.MaxInt16)
	roll := u16(uint16(-int16(distance)))
	return [][]byte{
		fullBox("sgpd", 1, 0, []byte("roll"), u32(2), u32(1), roll),
		fullBox("sbgp", 0, 0, []byte("roll"), u32(1), u32(uint32(len(samples))), u32(1)),
	}
}

// stscBox maps chunks to sample counts, run-length coded.
func stscBox(all []chunk, track int) []byte {
	var raw []byte
	n, last, idx := 0, -1, 0
	for _, c := range all {
		if c.Track != track {
			continue
		}
		idx++
		if c.Count != last {
			raw = binary.BigEndian.AppendUint32(raw, uint32(idx))
			raw = binary.BigEndian.AppendUint32(raw, uint32(c.Count))
			raw = binary.BigEndian.AppendUint32(raw, 1)
			n++
			last = c.Count
		}
	}
	return fullBox("stsc", 0, 0, u32(uint32(n)), raw)
}

// stcoBox lists chunk offsets: stco (32-bit), or co64 when the file is large.
func stcoBox(all []chunk, track int, use64 bool) []byte {
	var raw []byte
	n := 0
	for _, c := range all {
		if c.Track != track {
			continue
		}
		if use64 {
			raw = binary.BigEndian.AppendUint64(raw, c.offset)
		} else {
			raw = binary.BigEndian.AppendUint32(raw, uint32(c.offset))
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
