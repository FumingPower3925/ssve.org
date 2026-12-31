package mp4mux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// node is a parsed box.
type node struct {
	typ      string
	off, end int // whole box [off,end)
	body     int // payload start, after the size and type
	kids     []*node
}

var containers = map[string]bool{"moov": true, "trak": true, "mdia": true, "minf": true, "stbl": true, "dinf": true, "edts": true}

// children says where the boxes inside a box start, for the boxes that have
// fields before them; -1 when there are none.
func children(typ string) int {
	switch typ {
	case "dref", "stsd":
		return 8 // version, flags, entry count
	case "avc1":
		return 78 // the visual sample entry
	case "mp4a", "Opus":
		return 28 // the audio sample entry
	}
	return -1
}

// parse walks b[from:to] strictly: every box must fit and the walk must end
// exactly at to.
func parse(t *testing.T, b []byte, from, to int) []*node {
	t.Helper()
	var out []*node
	for p := from; p < to; {
		if p+8 > to {
			t.Fatalf("truncated box header at %d", p)
		}
		size := int(binary.BigEndian.Uint32(b[p:]))
		n := &node{typ: string(b[p+4 : p+8]), off: p, end: p + size, body: p + 8}
		if size == 1 { // 64-bit largesize
			size = int(binary.BigEndian.Uint64(b[p+8:]))
			n.end, n.body = p+size, p+16
		}
		if size < 8 || n.end > to {
			t.Fatalf("box %q at %d has bad size %d", n.typ, p, size)
		}
		if containers[n.typ] {
			n.kids = parse(t, b, n.body, n.end)
		}
		if skip := children(n.typ); skip >= 0 {
			n.kids = parse(t, b, n.body+skip, n.end)
		}
		out = append(out, n)
		p = n.end
	}
	return out
}

func find(ns []*node, path ...string) *node {
	for _, n := range ns {
		if n.typ == path[0] {
			if len(path) == 1 {
				return n
			}
			if f := find(n.kids, path[1:]...); f != nil {
				return f
			}
		}
	}
	return nil
}

func u16at(b []byte, p int) uint16 { return binary.BigEndian.Uint16(b[p:]) }
func u32at(b []byte, p int) uint32 { return binary.BigEndian.Uint32(b[p:]) }

func tree(ns []*node, depth int) string {
	var sb strings.Builder
	for _, n := range ns {
		sb.WriteString(strings.Repeat(" ", depth) + n.typ + "\n")
		sb.WriteString(tree(n.kids, depth+1))
	}
	return sb.String()
}

var (
	sps  = []byte{0x67, 0x42, 0xc0, 0x1f, 0xda, 0x01, 0x40, 0x16, 0xe8}
	pps  = []byte{0x68, 0xce, 0x06, 0xe2}
	asc  = []byte{0x12, 0x10}
	vcfg = func() VideoConfig {
		avcc, _ := AVCCFromSPSPPS(sps, pps)
		return VideoConfig{Width: 640, Height: 360, AVCC: avcc}
	}()
	aac  = &AudioConfig{SampleRate: 48000, Channels: 2, ASC: asc}
	opus = &AudioConfig{Codec: CodecOpus, SampleRate: 44100, Channels: 2, Delay: 312}
)

// vsamples fabricates n video samples whose bytes identify them.
func vsamples(n int) []Sample {
	var s []Sample
	for i := range n {
		d := bytes.Repeat([]byte{byte(i + 1)}, 10+i)
		s = append(s, Sample{Data: d, Duration: 3000, Key: i%4 == 0})
	}
	return s
}

func asamples(n int, dur uint32) []Sample {
	var s []Sample
	for i := range n {
		s = append(s, Sample{Data: bytes.Repeat([]byte{byte(0xA0 + i)}, 5+i), Duration: dur})
	}
	return s
}

// traks returns the video track and the audio track (nil without one).
func traks(t *testing.T, file []byte, top []*node) (video, audio *node) {
	t.Helper()
	for _, k := range find(top, "moov").kids {
		if k.typ != "trak" {
			continue
		}
		h := find(k.kids, "mdia", "hdlr")
		if h == nil {
			t.Fatal("trak without hdlr")
		}
		switch kind := string(file[h.body+8 : h.body+12]); kind {
		case "vide":
			video = k
		case "soun":
			audio = k
		default:
			t.Fatalf("handler %q", kind)
		}
	}
	return video, audio
}

// readTrack reads one track's sample tables and verifies each sample lies at
// its offset in mdat with the right bytes.
func readTrack(t *testing.T, file []byte, top []*node, trak *node, want []Sample) {
	t.Helper()
	stbl := find(trak.kids, "mdia", "minf", "stbl")
	if stbl == nil {
		t.Fatal("no stbl")
	}
	get := func(typ string) *node {
		n := find(stbl.kids, typ)
		if n == nil {
			t.Fatalf("missing %s", typ)
		}
		return n
	}
	szn := get("stsz")
	if u32at(file, szn.body+4) != 0 {
		t.Fatal("uniform size set")
	}
	count := int(u32at(file, szn.body+8))
	if count != len(want) {
		t.Fatalf("stsz count %d want %d", count, len(want))
	}
	if szn.end != szn.body+12+4*count {
		t.Fatal("stsz length")
	}
	sizes := make([]int, count)
	for i := range sizes {
		sizes[i] = int(u32at(file, szn.body+12+4*i))
		if sizes[i] != len(want[i].Data) {
			t.Fatalf("size[%d]=%d", i, sizes[i])
		}
	}
	sttsn := get("stts")
	ne := int(u32at(file, sttsn.body+4))
	if sttsn.end != sttsn.body+8+8*ne {
		t.Fatal("stts length")
	}
	samples := 0
	for i := range ne {
		c := int(u32at(file, sttsn.body+8+8*i))
		d := u32at(file, sttsn.body+12+8*i)
		if c == 0 || samples+c > count {
			t.Fatalf("stts run %d of %d samples", i, c)
		}
		for j := range c {
			if want[samples+j].Duration != d {
				t.Fatalf("stts duration mismatch at %d", samples+j)
			}
		}
		samples += c
	}
	if samples != count {
		t.Fatalf("stts covers %d samples of %d", samples, count)
	}
	if c := find(stbl.kids, "ctts"); c != nil {
		n, s := int(u32at(file, c.body+4)), 0
		for i := range n {
			run := int(u32at(file, c.body+8+8*i))
			for j := range run {
				if got := int32(u32at(file, c.body+12+8*i)); got != want[s+j].CTSOffset {
					t.Fatalf("ctts[%d]=%d", s+j, got)
				}
			}
			s += run
		}
		if s != count {
			t.Fatalf("ctts covers %d samples of %d", s, count)
		}
	} else {
		for i, s := range want {
			if s.CTSOffset != 0 {
				t.Fatalf("sample %d has a composition offset and there is no ctts", i)
			}
		}
	}
	if ss := find(stbl.kids, "stss"); ss != nil {
		var keys []int
		for i, s := range want {
			if s.Key {
				keys = append(keys, i+1)
			}
		}
		if int(u32at(file, ss.body+4)) != len(keys) {
			t.Fatalf("stss lists %d key frames of %d", u32at(file, ss.body+4), len(keys))
		}
		for i, k := range keys {
			if int(u32at(file, ss.body+8+4*i)) != k {
				t.Fatalf("stss[%d]", i)
			}
		}
	}
	// stsc + stco -> sample offsets
	stscn := get("stsc")
	stcon := find(stbl.kids, "stco")
	wide := false
	if stcon == nil {
		stcon, wide = get("co64"), true
	}
	nsc := int(u32at(file, stscn.body+4))
	nco := int(u32at(file, stcon.body+4))
	type ent struct{ first, spc int }
	var ents []ent
	for i := range nsc {
		if u32at(file, stscn.body+16+12*i) != 1 {
			t.Fatal("sample description index != 1")
		}
		ents = append(ents, ent{int(u32at(file, stscn.body+8+12*i)), int(u32at(file, stscn.body+12+12*i))})
	}
	if len(ents) == 0 || ents[0].first != 1 {
		t.Fatal("stsc must start at chunk 1")
	}
	mdat := find(top, "mdat")
	s := 0
	for ci := 1; ci <= nco; ci++ {
		spc := 0
		for _, e := range ents {
			if e.first <= ci {
				spc = e.spc
			}
		}
		var off int
		if wide {
			off = int(binary.BigEndian.Uint64(file[stcon.body+8+8*(ci-1):]))
		} else {
			off = int(u32at(file, stcon.body+8+4*(ci-1)))
		}
		for range spc {
			if s >= count {
				t.Fatalf("chunks name more than %d samples", count)
			}
			if off < mdat.body || off+sizes[s] > mdat.end {
				t.Fatalf("sample %d [%d,%d) outside mdat [%d,%d)", s, off, off+sizes[s], mdat.body, mdat.end)
			}
			if !bytes.Equal(file[off:off+sizes[s]], want[s].Data) {
				t.Fatalf("sample %d bytes differ at offset %d", s, off)
			}
			off += sizes[s]
			s++
		}
	}
	if s != count {
		t.Fatalf("chunks cover %d samples of %d", s, count)
	}
}

// fill gives a muxer its samples, with their data or without.
func fill(t *testing.T, m *Muxer, v, a []Sample, withData bool) {
	t.Helper()
	var err error
	for _, s := range v {
		if withData {
			err = m.AddVideo(s)
		} else {
			err = m.AddVideoMeta(uint32(len(s.Data)), s.Duration, s.Key, s.CTSOffset)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range a {
		if withData {
			err = m.AddAudio(s)
		} else {
			err = m.AddAudioMeta(uint32(len(s.Data)), s.Duration)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// build muxes the samples and checks the result every way the package can
// produce it: WriteTo, Bytes, and a header laid out from the sizes alone with
// the data appended in the order it names.
func build(t *testing.T, v VideoConfig, ac *AudioConfig, vs, as []Sample) ([]byte, []*node) {
	t.Helper()
	m, err := New(v, ac)
	if err != nil {
		t.Fatal(err)
	}
	fill(t, m, vs, as, true)
	var buf bytes.Buffer
	n, err := m.WriteTo(&buf)
	if err != nil || int(n) != buf.Len() {
		t.Fatalf("WriteTo n=%d len=%d err=%v", n, buf.Len(), err)
	}
	file := buf.Bytes()
	if again, err := m.Bytes(); err != nil || !bytes.Equal(again, file) {
		t.Fatalf("Bytes differs from WriteTo (err=%v)", err)
	}

	l, err := New(v, ac)
	if err != nil {
		t.Fatal(err)
	}
	fill(t, l, vs, as, false)
	head, order, err := l.Header()
	if err != nil {
		t.Fatal(err)
	}
	joined := bytes.Clone(head)
	next := [2]int{}
	for _, c := range order {
		src := vs
		if c.Track == TrackAudio {
			src = as
		}
		if c.First != next[c.Track] || c.Count <= 0 || c.First+c.Count > len(src) {
			t.Fatalf("chunk %+v does not follow sample %d of its track", c, next[c.Track])
		}
		for _, s := range src[c.First : c.First+c.Count] {
			joined = append(joined, s.Data...)
		}
		next[c.Track] += c.Count
	}
	if next[TrackVideo] != len(vs) || next[TrackAudio] != len(as) {
		t.Fatalf("the order names %v samples of %d and %d", next, len(vs), len(as))
	}
	if !bytes.Equal(joined, file) {
		t.Fatal("the header with the data appended in order is not the file")
	}
	if h2, _, _ := m.Header(); !bytes.Equal(h2, head) {
		t.Fatal("the header depends on whether the muxer holds the data")
	}

	top := parse(t, file, 0, len(file))
	if len(top) != 3 || top[0].typ != "ftyp" || top[1].typ != "moov" || top[2].typ != "mdat" {
		t.Fatalf("expected ftyp, moov, mdat:\n%s", tree(top, 0))
	}
	if top[2].body != len(head) {
		t.Fatalf("the header is %d bytes and the sample data starts at %d", len(head), top[2].body)
	}
	vt, at := traks(t, file, top)
	if vt == nil {
		t.Fatal("no video track")
	}
	readTrack(t, file, top, vt, vs)
	if (at != nil) != (len(as) > 0) {
		t.Fatalf("audio track present=%v with %d audio samples", at != nil, len(as))
	}
	if at != nil {
		readTrack(t, file, top, at, as)
	}
	return file, top
}

func TestVideoOnlyStructure(t *testing.T) {
	v := vsamples(40) // 40*3000 ticks = 1.33 s -> two chunks
	file, top := build(t, vcfg, nil, v, nil)
	if got := tree(top, 0); !strings.HasPrefix(got, "ftyp\nmoov\n mvhd\n trak\n  tkhd\n  mdia\n   mdhd\n   hdlr\n   minf\n    vmhd\n    dinf\n") {
		t.Fatalf("tree:\n%s", got)
	}
	if string(file[8:12]) != "isom" || !bytes.Contains(file[:top[0].end], []byte("avc1")) {
		t.Fatal("ftyp brands")
	}
	stbl := find(top, "moov", "trak", "mdia", "minf", "stbl")
	var order []string
	for _, k := range stbl.kids {
		order = append(order, k.typ)
	}
	if strings.Join(order, ",") != "stsd,stts,stss,stsc,stsz,stco" {
		t.Fatalf("stbl order %v", order)
	}
	if find(top, "moov", "trak", "edts") != nil {
		t.Fatal("video track has an edit list")
	}

	// the sample entry: avc1 holding avcC, verbatim, and colr
	a1 := find(stbl.kids, "stsd", "avc1")
	if a1 == nil || len(a1.kids) != 2 {
		t.Fatalf("avc1 children:\n%s", tree(stbl.kids, 0))
	}
	if u16at(file, a1.body+24) != 640 || u16at(file, a1.body+26) != 360 {
		t.Fatal("avc1 dimensions")
	}
	if c := find(a1.kids, "avcC"); c == nil || !bytes.Equal(file[c.body:c.end], vcfg.AVCC) {
		t.Fatal("avcC")
	}
	// BT.709, limited range, when the configuration names no colour space
	if c := find(a1.kids, "colr"); c == nil || !bytes.Equal(file[c.body:c.end], []byte{'n', 'c', 'l', 'x', 0, 1, 0, 1, 0, 1, 0}) {
		t.Fatal("colr")
	}
	// stss lists 1-based key frames
	ss := find(stbl.kids, "stss")
	nk := int(u32at(file, ss.body+4))
	if nk != 10 || u32at(file, ss.body+8) != 1 || u32at(file, ss.body+12) != 5 {
		t.Fatalf("stss entries=%d", nk)
	}
	// stts is run-length coded into a single entry
	if u32at(file, find(stbl.kids, "stts").body+4) != 1 {
		t.Fatal("stts not run-length coded")
	}
	// two chunks: 30 samples, then 10
	if u32at(file, find(stbl.kids, "stco").body+4) != 2 {
		t.Fatal("chunk count")
	}
	// durations: mvhd (ms) and mdhd (ticks) and tkhd agree
	mv := find(top, "moov", "mvhd")
	if u32at(file, mv.body+4+8) != 1000 || u32at(file, mv.body+4+12) != 1333 {
		t.Fatalf("mvhd ts/duration %d/%d", u32at(file, mv.body+12), u32at(file, mv.body+16))
	}
	md := find(top, "moov", "trak", "mdia", "mdhd")
	if u32at(file, md.body+12) != 90000 || u32at(file, md.body+16) != 120000 {
		t.Fatal("mdhd")
	}
	if tk := find(top, "moov", "trak", "tkhd"); u32at(file, tk.body+4+16) != 1333 {
		t.Fatal("tkhd duration")
	}
	if top[2].end != len(file) {
		t.Fatal("trailing bytes")
	}
	if u32at(file, mv.end-4) != 2 {
		t.Fatal("next track id")
	}
}

func TestAudioVideoInterleaved(t *testing.T) {
	v := vsamples(70)        // 2.33 s of video
	a := asamples(120, 1024) // 120*1024/48000 = 2.56 s
	file, top := build(t, vcfg, aac, v, a)
	vt, at := traks(t, file, top)
	if at == nil {
		t.Fatal("no audio track")
	}
	// audio stbl has no stss; has mp4a + esds with the ASC
	astbl := find(at.kids, "mdia", "minf", "stbl")
	if find(astbl.kids, "stss") != nil {
		t.Fatal("audio must not have stss")
	}
	if find(astbl.kids, "sgpd") != nil || find(astbl.kids, "sbgp") != nil {
		t.Fatal("AAC has no roll group")
	}
	m4 := find(astbl.kids, "stsd", "mp4a")
	if m4 == nil || len(m4.kids) != 1 || m4.kids[0].typ != "esds" {
		t.Fatalf("sample entry:\n%s", tree(astbl.kids, 0))
	}
	if !bytes.Contains(file[m4.kids[0].body:m4.end], asc) {
		t.Fatal("ASC")
	}
	// channel count 2, 16 bits, rate 48000
	if u16at(file, m4.body+16) != 2 || u16at(file, m4.body+18) != 16 || u32at(file, m4.body+24) != 48000<<16 {
		t.Fatal("mp4a fields")
	}
	if find(at.kids, "mdia", "minf", "smhd") == nil {
		t.Fatal("smhd")
	}
	if find(at.kids, "edts") != nil {
		t.Fatal("edit list without a delay")
	}
	// movie duration is the longer track: 2.56 s -> 2560 ms
	mv := find(top, "moov", "mvhd")
	if got := u32at(file, mv.body+4+12); got != 2560 {
		t.Fatalf("movie duration %d", got)
	}
	if u32at(file, mv.end-4) != 3 {
		t.Fatal("next track id")
	}
	// mdat is interleaved: the first chunk (video, t=0) precedes the first audio chunk (t=0) and
	// the second video chunk (t=1s) comes after the first audio chunk
	vco := find(vt.kids, "mdia", "minf", "stbl", "stco")
	aco := find(at.kids, "mdia", "minf", "stbl", "stco")
	v0, v1, a0 := u32at(file, vco.body+8), u32at(file, vco.body+12), u32at(file, aco.body+8)
	if !(v0 < a0 && a0 < v1) {
		t.Fatalf("not interleaved: v0=%d a0=%d v1=%d", v0, a0, v1)
	}
}

func TestOpusTrack(t *testing.T) {
	v := vsamples(30)      // one second
	a := asamples(50, 960) // 50 frames of 20 ms: one second
	file, top := build(t, vcfg, opus, v, a)
	_, at := traks(t, file, top)
	if at == nil {
		t.Fatal("no audio track")
	}
	stbl := find(at.kids, "mdia", "minf", "stbl")
	op := find(stbl.kids, "stsd", "Opus")
	if op == nil || len(op.kids) != 1 || op.kids[0].typ != "dOps" {
		t.Fatalf("sample entry:\n%s", tree(stbl.kids, 0))
	}
	// two channels, 16 bits, and always 48 kHz whatever went in
	if u16at(file, op.body+16) != 2 || u16at(file, op.body+18) != 16 || u32at(file, op.body+24) != 48000<<16 {
		t.Fatal("Opus sample entry fields")
	}
	// dOps: version 0, 2 channels, pre-skip 312, input rate 44100, gain 0, mapping family 0
	d := op.kids[0]
	want := []byte{0, 2, 0x01, 0x38, 0x00, 0x00, 0xac, 0x44, 0, 0, 0}
	if !bytes.Equal(file[d.body:d.end], want) {
		t.Fatalf("dOps % x", file[d.body:d.end])
	}
	// the media runs at 48 kHz for its whole length
	md := find(at.kids, "mdia", "mdhd")
	if u32at(file, md.body+12) != 48000 || u32at(file, md.body+16) != 48000 {
		t.Fatalf("mdhd %d/%d", u32at(file, md.body+12), u32at(file, md.body+16))
	}
	// the edit list starts playback after the pre-skip: 47688 samples play, 993 ms
	el := find(at.kids, "edts", "elst")
	if el == nil {
		t.Fatal("no edit list")
	}
	if file[el.body] != 0 || u32at(file, el.body+4) != 1 || u32at(file, el.body+8) != 993 || u32at(file, el.body+12) != 312 || u32at(file, el.body+16) != 1<<16 {
		t.Fatalf("elst % x", file[el.body:el.end])
	}
	if tk := find(at.kids, "tkhd"); u32at(file, tk.body+4+16) != 993 {
		t.Fatal("tkhd duration counts the pre-skip")
	}
	// the video is the longer track now: the movie lasts 1000 ms
	if mv := find(top, "moov", "mvhd"); u32at(file, mv.body+4+12) != 1000 {
		t.Fatal("movie duration")
	}
	// every sample needs the four before it (80 ms) decoded first
	sg, sb := find(stbl.kids, "sgpd"), find(stbl.kids, "sbgp")
	if sg == nil || sb == nil {
		t.Fatal("no roll group")
	}
	if !bytes.Equal(file[sg.body:sg.end], []byte{1, 0, 0, 0, 'r', 'o', 'l', 'l', 0, 0, 0, 2, 0, 0, 0, 1, 0xff, 0xfc}) {
		t.Fatalf("sgpd % x", file[sg.body:sg.end])
	}
	if !bytes.Equal(file[sb.body:sb.end], []byte{0, 0, 0, 0, 'r', 'o', 'l', 'l', 0, 0, 0, 1, 0, 0, 0, 50, 0, 0, 0, 1}) {
		t.Fatalf("sbgp % x", file[sb.body:sb.end])
	}
}

func TestEditListForAACPriming(t *testing.T) {
	primed := *aac
	primed.Delay = 1024
	a := asamples(10, 1024)
	file, top := build(t, vcfg, &primed, vsamples(3), a)
	_, at := traks(t, file, top)
	el := find(at.kids, "edts", "elst")
	if el == nil {
		t.Fatal("no edit list")
	}
	// 9 of the 10 frames play: 9216 samples at 48 kHz are 192 ms
	if u32at(file, el.body+8) != 192 || u32at(file, el.body+12) != 1024 {
		t.Fatalf("elst % x", file[el.body:el.end])
	}
	// a delay as long as the track cannot be cut: the track plays whole
	primed.Delay = 10 * 1024
	file, top = build(t, vcfg, &primed, vsamples(3), a)
	if _, at = traks(t, file, top); find(at.kids, "edts") != nil {
		t.Fatal("the edit list cuts the whole track")
	}
	if tk := find(at.kids, "tkhd"); u32at(file, tk.body+4+16) != 213 {
		t.Fatal("tkhd duration")
	}
	// long tracks need the 64-bit form
	if e := edts(1<<33, 7); e[8+8] != 1 || len(e) != 8+12+4+8+8+4 {
		t.Fatalf("version 1 elst % x", e)
	}
}

func TestColorSpace(t *testing.T) {
	c := vcfg
	c.Color = ColorSpaceFromNames("smpte170m", "iec61966-2-1", "bt470bg", true)
	if c.Color != (ColorSpace{Primaries: 6, Transfer: 13, Matrix: 5, FullRange: true}) {
		t.Fatalf("%+v", c.Color)
	}
	file, top := build(t, c, nil, vsamples(2), nil)
	col := find(top, "moov", "trak", "mdia", "minf", "stbl", "stsd", "avc1", "colr")
	if !bytes.Equal(file[col.body:col.end], []byte{'n', 'c', 'l', 'x', 0, 6, 0, 13, 0, 5, 0x80}) {
		t.Fatalf("colr % x", file[col.body:col.end])
	}
	for _, names := range [][3]string{{}, {"bt709", "bt709", "bt709"}, {"no", "such", "name"}} {
		if got := ColorSpaceFromNames(names[0], names[1], names[2], false); got != BT709 {
			t.Errorf("%v: %+v", names, got)
		}
	}
	if got := ColorSpaceFromNames("bt2020", "pq", "rgb", false); got != (ColorSpace{Primaries: 9, Transfer: 16, Matrix: 0}) {
		t.Fatalf("%+v", got)
	}
}

func TestOpusConfig(t *testing.T) {
	head := []byte("OpusHead\x01\x02\x38\x01\x44\xac\x00\x00\x00\x00\x00")
	c, err := OpusConfig(head)
	if err != nil {
		t.Fatal(err)
	}
	if c.Codec != CodecOpus || c.Channels != 2 || c.SampleRate != 44100 || c.Delay != 312 || c.ASC != nil {
		t.Fatalf("%+v", c)
	}
	if _, err := New(vcfg, &c); err != nil {
		t.Fatal(err)
	}
	mut := func(i int, v byte) []byte { b := bytes.Clone(head); b[i] = v; return b }
	for name, b := range map[string][]byte{
		"empty":          nil,
		"short":          head[:18],
		"magic":          mut(0, 'o'),
		"version":        mut(8, 16),
		"no channels":    mut(9, 0),
		"three channels": mut(9, 3),
		"mapping family": mut(18, 1),
	} {
		if _, err := OpusConfig(b); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// an input rate of 0 means unknown: 48 kHz stands in
	zero := bytes.Clone(head)
	copy(zero[12:], []byte{0, 0, 0, 0})
	if c, err := OpusConfig(zero); err != nil || c.SampleRate != 48000 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestCompositionOffsets(t *testing.T) {
	v := vsamples(6)
	offs := []int32{6000, 12000, 0, 0, 6000, -3000}
	for i := range v {
		v[i].CTSOffset = offs[i]
	}
	file, top := build(t, vcfg, nil, v, nil)
	stbl := find(top, "moov", "trak", "mdia", "minf", "stbl")
	c := find(stbl.kids, "ctts")
	if c == nil {
		t.Fatal("ctts missing")
	}
	if file[c.body] != 1 {
		t.Fatal("ctts version")
	}
	// runs: 6000,12000,0x2,6000,-3000 -> 5 entries
	if u32at(file, c.body+4) != 5 {
		t.Fatalf("ctts entries %d", u32at(file, c.body+4))
	}
}

func TestFaststartOffsetsAccountForMoov(t *testing.T) {
	file, top := build(t, vcfg, nil, vsamples(3), nil)
	co := find(top, "moov", "trak", "mdia", "minf", "stbl", "stco")
	if int(u32at(file, co.body+8)) != top[2].body {
		t.Fatalf("first chunk at %d, mdat payload at %d", u32at(file, co.body+8), top[2].body)
	}
}

func TestLayoutOnly(t *testing.T) {
	m, _ := New(vcfg, aac)
	if _, _, err := m.Header(); !errors.Is(err, ErrNoVideo) {
		t.Fatal(err)
	}
	if err := m.AddVideoMeta(0, 1, true, 0); !errors.Is(err, ErrSample) {
		t.Fatal("empty sample accepted")
	}
	if err := m.AddVideoMeta(1, 0, true, 0); !errors.Is(err, ErrSample) {
		t.Fatal("sample without duration accepted")
	}
	if err := m.AddVideoMeta(1, 1, false, 0); !errors.Is(err, ErrSample) {
		t.Fatal("first frame is not a key frame")
	}
	if err := m.AddVideoMeta(1<<31, 3000, true, 0); err != nil {
		t.Fatal(err)
	}
	if err := m.AddAudioMeta(7, 1024); err != nil {
		t.Fatal(err)
	}
	// a muxer holds samples with their data or without, never both
	if err := m.AddVideo(Sample{Data: []byte{1}, Duration: 1}); !errors.Is(err, ErrSample) {
		t.Fatalf("mixed: %v", err)
	}
	if err := m.AddAudio(Sample{Data: []byte{1}, Duration: 1}); !errors.Is(err, ErrSample) {
		t.Fatalf("mixed: %v", err)
	}
	// and without the data there is no file to write, only its header
	if _, err := m.Bytes(); !errors.Is(err, ErrNoData) {
		t.Fatal(err)
	}
	if n, err := m.WriteTo(&bytes.Buffer{}); !errors.Is(err, ErrNoData) || n != 0 {
		t.Fatal(n, err)
	}
	head, order, err := m.Header()
	if err != nil {
		t.Fatal(err)
	}
	// 2 GiB of video and 7 bytes of audio in 600-odd bytes of header
	if len(head) > 2000 || len(order) != 2 || order[0] != (ChunkRef{TrackVideo, 0, 1}) || order[1] != (ChunkRef{TrackAudio, 0, 1}) {
		t.Fatalf("%d bytes, %+v", len(head), order)
	}
	if size := u32at(head, len(head)-8); string(head[len(head)-4:]) != "mdat" || size != 8+1<<31+7 {
		t.Fatalf("mdat header: %d %q", size, head[len(head)-4:])
	}

	d, _ := New(vcfg, aac)
	_ = d.AddVideo(Sample{Data: []byte{1}, Duration: 1, Key: true})
	if err := d.AddVideoMeta(1, 1, true, 0); !errors.Is(err, ErrSample) {
		t.Fatalf("mixed: %v", err)
	}
	if err := d.AddAudioMeta(1, 1); !errors.Is(err, ErrSample) {
		t.Fatalf("mixed: %v", err)
	}
	if err := New0(t).AddAudioMeta(1, 1); !errors.Is(err, ErrSample) {
		t.Fatal("audio without a track")
	}
}

// New0 returns a muxer without an audio track.
func New0(t *testing.T) *Muxer {
	t.Helper()
	m, err := New(vcfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestLayoutOfHugeFile lays out a file far beyond what would fit in memory.
func TestLayoutOfHugeFile(t *testing.T) {
	m, _ := New(vcfg, opus)
	for i := range 3 * 30 {
		if err := m.AddVideoMeta(60<<20, 3000, i%30 == 0, 0); err != nil { // 5.4 GiB
			t.Fatal(err)
		}
	}
	for range 3 * 50 {
		if err := m.AddAudioMeta(200, 960); err != nil {
			t.Fatal(err)
		}
	}
	head, order, err := m.Header()
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != 6 {
		t.Fatalf("%+v", order)
	}
	top := parse(t, head[:len(head)-16], 0, len(head)-16)
	if len(top) != 2 || top[1].typ != "moov" {
		t.Fatal(tree(top, 0))
	}
	// over 4 GiB: 64-bit chunk offsets and a 64-bit mdat size
	payload := uint64(90*(60<<20) + 150*200)
	if u32at(head, len(head)-16) != 1 || string(head[len(head)-12:len(head)-8]) != "mdat" || binary.BigEndian.Uint64(head[len(head)-8:]) != 16+payload {
		t.Fatalf("mdat header % x", head[len(head)-16:])
	}
	co := find(top, "moov", "trak", "mdia", "minf", "stbl", "co64")
	if co == nil || binary.BigEndian.Uint64(head[co.body+8:]) != uint64(len(head)) {
		t.Fatal("co64")
	}
	// the second video chunk follows the first video and the first audio chunk
	if got := binary.BigEndian.Uint64(head[co.body+16:]); got != uint64(len(head))+30*(60<<20)+50*200 {
		t.Fatalf("second chunk at %d", got)
	}
}

func TestBytesRefusesWhatCannotFit(t *testing.T) {
	old := maxBytes
	defer func() { maxBytes = old }()
	m := New0(t)
	_ = m.AddVideo(vsamples(1)[0])
	file, err := m.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	maxBytes = uint64(len(file))
	if _, err := m.Bytes(); err != nil {
		t.Fatal(err)
	}
	maxBytes--
	if _, err := m.Bytes(); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	var buf bytes.Buffer // streaming has no such limit
	if _, err := m.WriteTo(&buf); err != nil || !bytes.Equal(buf.Bytes(), file) {
		t.Fatal(err)
	}
}

func TestConfigAndSampleErrors(t *testing.T) {
	good := vcfg
	bad := []VideoConfig{{Height: 1, AVCC: good.AVCC}, {Width: 1, AVCC: good.AVCC}, {Width: 1, Height: 1}, {Width: 1, Height: 1, AVCC: []byte{2, 0, 0, 0, 0, 0, 0}}}
	for i, c := range bad {
		if _, err := New(c, nil); !errors.Is(err, ErrConfig) {
			t.Errorf("bad config %d: %v", i, err)
		}
	}
	for _, a := range []AudioConfig{
		{Channels: 2, ASC: asc},
		{SampleRate: 1, ASC: asc},
		{SampleRate: 1, Channels: 1},
		{SampleRate: 96000, Channels: 2, ASC: asc},
		{SampleRate: 48000, Channels: 2, ASC: make([]byte, maxConfig+1)},
		{Codec: "mp3", SampleRate: 48000, Channels: 2, ASC: asc},
		{Codec: CodecOpus},
		{Codec: CodecOpus, Channels: 3},
		{Codec: CodecOpus, Channels: 2, Delay: 1 << 16},
	} {
		if _, err := New(good, &a); !errors.Is(err, ErrConfig) {
			t.Errorf("bad audio %+v: %v", a, err)
		}
	}
	m, _ := New(good, nil)
	if _, err := m.Bytes(); !errors.Is(err, ErrNoVideo) {
		t.Fatal(err)
	}
	if _, err := m.WriteTo(&bytes.Buffer{}); !errors.Is(err, ErrNoVideo) {
		t.Fatal(err)
	}
	for _, s := range []Sample{{Duration: 1, Key: true}, {Data: []byte{1}, Key: true}, {Data: []byte{1}, Duration: 1}} {
		if err := m.AddVideo(s); !errors.Is(err, ErrSample) {
			t.Errorf("accepted %+v", s)
		}
	}
	if err := m.AddAudio(Sample{Data: []byte{1}, Duration: 1}); !errors.Is(err, ErrSample) {
		t.Fatal("audio without track")
	}
	m2, _ := New(good, &AudioConfig{SampleRate: 48000, Channels: 1, ASC: asc})
	if err := m2.AddAudio(Sample{}); !errors.Is(err, ErrSample) {
		t.Fatal("empty audio sample")
	}
	// the defaults are applied: timescale, colour space, codec, Opus input rate
	if m.v.Timescale != 90000 || m.v.Color != BT709 || m2.a.Codec != CodecAAC {
		t.Fatal("defaults")
	}
	if m4, err := New(good, &AudioConfig{Codec: CodecOpus, Channels: 1, ASC: asc}); err != nil || m4.a.SampleRate != 48000 || m4.a.ASC != nil || m4.a.timescale() != 48000 {
		t.Fatalf("Opus defaults: %v", err)
	}
	// the config is copied
	ac := &AudioConfig{SampleRate: 1, Channels: 1, ASC: asc}
	m3, _ := New(good, ac)
	ac.SampleRate = 99
	if m3.a.SampleRate != 1 || ac.Codec != "" {
		t.Fatal("audio config aliased")
	}
}

// failAfter fails once it has taken n bytes.
type failAfter struct{ n int }

func (w *failAfter) Write(p []byte) (int, error) {
	if len(p) > w.n {
		n := w.n
		w.n = 0
		return n, fmt.Errorf("disk full")
	}
	w.n -= len(p)
	return len(p), nil
}

func TestWriteToError(t *testing.T) {
	m := New0(t)
	fill(t, m, vsamples(3), nil, true)
	file, _ := m.Bytes()
	for _, limit := range []int{0, 10, len(file) - 20, len(file) - 1} {
		n, err := m.WriteTo(&failAfter{limit})
		if err == nil || int(n) != limit {
			t.Fatalf("limit %d: wrote %d, err %v", limit, n, err)
		}
	}
	if n, err := m.WriteTo(&failAfter{len(file)}); err != nil || int(n) != len(file) {
		t.Fatal(n, err)
	}
}

func TestAVCCFromSPSPPS(t *testing.T) {
	r, err := AVCCFromSPSPPS(sps, pps)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{1, 0x42, 0xc0, 0x1f, 0xff, 0xe1, 0, byte(len(sps))}
	want = append(append(want, sps...), 1, 0, byte(len(pps)))
	want = append(want, pps...)
	if !bytes.Equal(r, want) {
		t.Fatalf("got % x", r)
	}
	if _, err := AVCCFromSPSPPS(nil, pps); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if _, err := AVCCFromSPSPPS(sps, nil); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
}

func TestAnnexBToAVCC(t *testing.T) {
	in := []byte{0, 0, 0, 1, 0x67, 1, 2, 0, 0, 1, 0x68, 3, 0, 0, 0, 1, 0x65, 9, 9, 9}
	want := []byte{0, 0, 0, 3, 0x67, 1, 2, 0, 0, 0, 2, 0x68, 3, 0, 0, 0, 4, 0x65, 9, 9, 9}
	if got := AnnexBToAVCC(in); !bytes.Equal(got, want) {
		t.Fatalf("got % x\nwant % x", got, want)
	}
	if len(AnnexBToAVCC([]byte{1, 2, 3})) != 0 || len(AnnexBToAVCC(nil)) != 0 {
		t.Fatal("no start code should give nothing")
	}
	if got := AnnexBToAVCC([]byte{0, 0, 1}); len(got) != 0 {
		t.Fatalf("empty NAL: % x", got)
	}
}

func TestEsDescriptor(t *testing.T) {
	d := esDescriptor(asc)
	if d[0] != 0x03 || int(d[1]) != len(d)-2 {
		t.Fatalf("ES length: % x", d)
	}
	if !bytes.Contains(d, []byte{0x05, 0x02, 0x12, 0x10}) {
		t.Fatal("decoder specific info")
	}
}

func TestEsDescriptorLongASC(t *testing.T) {
	asc := bytes.Repeat([]byte{0xAB}, 300)
	d := esDescriptor(asc)
	// parse the nested expandable sizes back
	read := func(b []byte) (tag byte, body []byte) {
		tag = b[0]
		n, i := 0, 1
		for {
			n = n<<7 | int(b[i]&0x7f)
			i++
			if b[i-1]&0x80 == 0 {
				break
			}
		}
		if i+n != len(b) {
			t.Fatalf("tag %x: size %d does not match remaining %d", tag, n, len(b)-i)
		}
		return tag, b[i:]
	}
	tag, es := read(d)
	if tag != 3 || d[1]&0x80 == 0 {
		t.Fatalf("ES tag=%x first size byte %x", tag, d[1])
	}
	// ES: id(2) flags(1) then DecoderConfig then SLConfig
	if dcTag := es[3]; dcTag != 4 {
		t.Fatalf("expected DecoderConfigDescriptor, got %x", dcTag)
	}
	if !bytes.Contains(d, asc) {
		t.Fatal("ASC missing")
	}
	for _, n := range []int{0, 1, 127, 128, 16383, 16384, 2097152} {
		e := expandable(n)
		v := 0
		for _, c := range e {
			v = v<<7 | int(c&0x7f)
		}
		if v != n || e[len(e)-1]&0x80 != 0 {
			t.Errorf("expandable(%d)=%x", n, e)
		}
	}
}

func TestLongDurationsUseVersion1(t *testing.T) {
	m := New0(t)
	for i := range 100 { // 4e11 ticks: over 2^32 in the media timescale and in milliseconds
		if err := m.AddVideo(Sample{Data: []byte{1}, Duration: 4_000_000_000, Key: i == 0}); err != nil {
			t.Fatal(err)
		}
	}
	file, err := m.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	top := parse(t, file, 0, len(file))
	for _, path := range [][]string{{"moov", "mvhd"}, {"moov", "trak", "tkhd"}, {"moov", "trak", "mdia", "mdhd"}} {
		if v := file[find(top, path...).body]; v != 1 {
			t.Errorf("%v version %d, want 1", path, v)
		}
	}
	md := find(top, "moov", "trak", "mdia", "mdhd")
	if got := binary.BigEndian.Uint64(file[md.body+4+16+4:]); got != 400_000_000_000 {
		t.Fatalf("mdhd duration %d", got)
	}
	mv := find(top, "moov", "mvhd")
	if got := binary.BigEndian.Uint64(file[mv.body+4+16+4:]); got != 400_000_000_000*1000/90000 {
		t.Fatalf("mvhd duration %d", got)
	}
	if err := m.AddVideo(Sample{Data: []byte{1}, Duration: 1}); err != nil {
		t.Fatal(err)
	}
	m.t[TrackVideo].total = maxTotal
	if err := m.AddVideo(Sample{Data: []byte{1}, Duration: 1}); !errors.Is(err, ErrSample) {
		t.Fatalf("total overflow accepted: %v", err)
	}
	ma, _ := New(vcfg, aac)
	ma.t[TrackAudio].total = maxTotal
	if err := ma.AddAudio(Sample{Data: []byte{1}, Duration: 1}); !errors.Is(err, ErrSample) {
		t.Fatalf("audio total overflow accepted: %v", err)
	}
}

func TestCo64WhenLarge(t *testing.T) {
	old := co64Limit
	co64Limit = 100 // pretend the file is over 4 GiB
	defer func() { co64Limit = old }()
	file, top := build(t, vcfg, aac, vsamples(40), asamples(60, 1024))
	if binary.BigEndian.Uint32(file[top[2].off:]) != 1 {
		t.Fatal("mdat should use a 64-bit size")
	}
	if find(top, "moov", "trak", "mdia", "minf", "stbl", "co64") == nil || find(top, "moov", "trak", "mdia", "minf", "stbl", "stco") != nil {
		t.Fatal("expected co64 instead of stco")
	}
}

func TestEmptyAudioTrackOmitted(t *testing.T) {
	for _, ac := range []*AudioConfig{aac, opus} {
		file, top := build(t, vcfg, ac, vsamples(1), nil)
		if mv := find(top, "moov", "mvhd"); u32at(file, mv.end-4) != 2 {
			t.Fatal("next track id")
		}
	}
}

func TestConfigValidationAndCopies(t *testing.T) {
	good := vcfg.AVCC
	mut := func(f func(b []byte) []byte) []byte { return f(bytes.Clone(good)) }
	bad := map[string][]byte{
		"2-byte lengths": mut(func(b []byte) []byte { b[4] = 0xfd; return b }),
		"no SPS":         mut(func(b []byte) []byte { b[5] = 0xe0; return b }),
		"SPS too long":   mut(func(b []byte) []byte { b[7] = 0xff; return b }),
		"SPS empty":      mut(func(b []byte) []byte { b[6], b[7] = 0, 0; return b }),
		"truncated":      good[:len(good)-2],
		"no PPS bytes":   good[:6+2+len(sps)],
		"zero PPS":       mut(func(b []byte) []byte { b[6+2+len(sps)] = 0; return b }),
		"PPS truncated":  good[:len(good)-1],
		"count only":     {1, 0, 0, 0, 0xff, 0xe1, 0, 0},
		"sps list cut":   {1, 0x42, 0xc0, 0x1f, 0xff, 0xe2, 0, 1, 0x67},
		"over 1 MiB":     append(bytes.Clone(good), make([]byte, maxConfig)...),
	}
	for name, r := range bad {
		if _, err := New(VideoConfig{Width: 1, Height: 1, AVCC: r}, nil); !errors.Is(err, ErrConfig) {
			t.Errorf("%s accepted: %v", name, err)
		}
	}
	// what follows the parameter sets (the High profile's extension) is kept
	ext := append(bytes.Clone(good), 0xfc, 0xf8, 0xf8, 0)
	if _, err := New(VideoConfig{Width: 1, Height: 1, AVCC: ext}, nil); err != nil {
		t.Fatal(err)
	}
	// copies: mutating inputs after New/Add must not change the output
	avcc := bytes.Clone(good)
	ascIn := bytes.Clone(asc)
	m, _ := New(VideoConfig{Width: 2, Height: 2, AVCC: avcc}, &AudioConfig{SampleRate: 8000, Channels: 1, ASC: ascIn})
	data := []byte{9, 9, 9}
	_ = m.AddVideo(Sample{Data: data, Duration: 1, Key: true})
	_ = m.AddAudio(Sample{Data: []byte{7}, Duration: 1})
	before, _ := m.Bytes()
	avcc[0], ascIn[0], data[0] = 0, 0, 0
	after, _ := m.Bytes()
	if !bytes.Equal(before, after) {
		t.Fatal("output changed after the caller modified its slices")
	}
	if _, err := AVCCFromSPSPPS(make([]byte, 70000), pps); !errors.Is(err, ErrConfig) {
		t.Fatal("oversized SPS accepted")
	}
	if _, err := AVCCFromSPSPPS(sps, make([]byte, 70000)); !errors.Is(err, ErrConfig) {
		t.Fatal("oversized PPS accepted")
	}
}
