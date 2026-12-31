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
	body     int // payload start (after header, and version/flags for full boxes)
	kids     []*node
}

var containers = map[string]bool{"moov": true, "trak": true, "mdia": true, "minf": true, "stbl": true, "dinf": true}

// parse walks b[from:to] strictly: every box must fit and the walk must end exactly at `to`.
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
		if n.typ == "dref" {
			n.kids = parse(t, b, n.body+8, n.end)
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
)

// samples fabricates n video samples whose bytes identify them.
func vsamples(n int) []Sample {
	var s []Sample
	for i := 0; i < n; i++ {
		d := bytes.Repeat([]byte{byte(i + 1)}, 10+i)
		s = append(s, Sample{Data: d, Duration: 3000, Key: i%4 == 0})
	}
	return s
}

func asamples(n int) []Sample {
	var s []Sample
	for i := 0; i < n; i++ {
		s = append(s, Sample{Data: bytes.Repeat([]byte{byte(0xA0 + i)}, 5+i), Duration: 1024})
	}
	return s
}

// checkTable reads one track's sample tables and verifies each sample lies at
// its offset in mdat with the right bytes.
func readTrack(t *testing.T, file []byte, trak *node, want []Sample) {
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
	// stsz
	szn := get("stsz")
	if u32at(file, szn.body+4) != 0 {
		t.Fatal("uniform size set")
	}
	count := int(u32at(file, szn.body+8))
	if count != len(want) {
		t.Fatalf("stsz count %d want %d", count, len(want))
	}
	sizes := make([]int, count)
	for i := range sizes {
		sizes[i] = int(u32at(file, szn.body+12+4*i))
		if sizes[i] != len(want[i].Data) {
			t.Fatalf("size[%d]=%d", i, sizes[i])
		}
	}
	// stts
	sttsn := get("stts")
	ne := int(u32at(file, sttsn.body+4))
	total, samples := 0, 0
	for i := 0; i < ne; i++ {
		c := int(u32at(file, sttsn.body+8+8*i))
		d := int(u32at(file, sttsn.body+12+8*i))
		for j := 0; j < c; j++ {
			if int(want[samples+j].Duration) != d {
				t.Fatalf("stts duration mismatch at %d", samples+j)
			}
		}
		samples += c
		total += c * d
	}
	if samples != count {
		t.Fatalf("stts covers %d samples of %d", samples, count)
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
	for i := 0; i < nsc; i++ {
		if u32at(file, stscn.body+16+12*i) != 1 {
			t.Fatal("sample description index != 1")
		}
		ents = append(ents, ent{int(u32at(file, stscn.body+8+12*i)), int(u32at(file, stscn.body+12+12*i))})
	}
	if len(ents) == 0 || ents[0].first != 1 {
		t.Fatal("stsc must start at chunk 1")
	}
	mdat := find(parseTop, "mdat")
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
		for k := 0; k < spc; k++ {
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
	_ = total
}

var parseTop []*node

func build(t *testing.T, v []Sample, a []Sample) ([]byte, []*node) {
	t.Helper()
	var ac *AudioConfig
	if a != nil {
		ac = &AudioConfig{SampleRate: 48000, Channels: 2, ASC: asc}
	}
	m, err := New(vcfg, ac)
	if err != nil {
		t.Fatal(err)
	}
	// interleave adds to show the muxer does not need ordered calls
	for _, s := range v {
		if err := m.AddVideo(s); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range a {
		if err := m.AddAudio(s); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	n, err := m.WriteTo(&buf)
	if err != nil || int(n) != buf.Len() {
		t.Fatalf("WriteTo n=%d len=%d err=%v", n, buf.Len(), err)
	}
	file := buf.Bytes()
	top := parse(t, file, 0, len(file))
	parseTop = top
	return file, top
}

func TestVideoOnlyStructure(t *testing.T) {
	v := vsamples(40) // 40*3000 ticks = 1.33 s -> two chunks
	file, top := build(t, v, nil)
	if got := tree(top, 0); !strings.HasPrefix(got, "ftyp\nmoov\n mvhd\n trak\n  tkhd\n  mdia\n   mdhd\n   hdlr\n   minf\n    vmhd\n    dinf\n") {
		t.Fatalf("tree:\n%s", got)
	}
	if top[0].typ != "ftyp" || top[1].typ != "moov" || top[2].typ != "mdat" || len(top) != 3 {
		t.Fatal("expect ftyp, moov, mdat")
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
	readTrack(t, file, find(top, "moov", "trak"), v)

	// avcC is embedded verbatim inside avc1
	stsd := find(stbl.kids, "stsd")
	if !bytes.Contains(file[stsd.off:stsd.end], append([]byte("avcC"), vcfg.AVCC...)) {
		t.Fatal("avcC missing")
	}
	if !bytes.Contains(file[stsd.off:stsd.end], []byte("avc1")) {
		t.Fatal("avc1 missing")
	}
	// avc1 width/height
	a1 := bytes.Index(file[stsd.off:], []byte("avc1")) + stsd.off
	if binary.BigEndian.Uint16(file[a1+4+6+2+16:]) != 640 || binary.BigEndian.Uint16(file[a1+4+6+2+16+2:]) != 360 {
		t.Fatal("avc1 dimensions")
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
	if find(stbl.kids, "ctts") != nil {
		t.Fatal("unexpected ctts")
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
	// mdat length field is exact and ends at EOF
	if top[2].end != len(file) {
		t.Fatal("trailing bytes")
	}
	// next_track_ID
	if u32at(file, mv.end-4) != 2 {
		t.Fatal("next track id")
	}
}

func TestAudioVideoInterleaved(t *testing.T) {
	v := vsamples(70)  // 2.33 s of video
	a := asamples(120) // 120*1024/48000 = 2.56 s
	file, top := build(t, v, a)
	traks := 0
	var vt, at *node
	for _, k := range find(top, "moov").kids {
		if k.typ == "trak" {
			traks++
			if find(k.kids, "mdia", "hdlr") != nil && bytes.Contains(file[k.off:k.end], []byte("vide")) {
				vt = k
			}
			if bytes.Contains(file[k.off:k.end], []byte("soun")) {
				at = k
			}
		}
	}
	if traks != 2 || vt == nil || at == nil {
		t.Fatal("expected video and audio trak")
	}
	readTrack(t, file, vt, v)
	readTrack(t, file, at, a)
	// audio stbl has no stss; has mp4a + esds with the ASC
	astbl := find(at.kids, "mdia", "minf", "stbl")
	if find(astbl.kids, "stss") != nil {
		t.Fatal("audio must not have stss")
	}
	stsd := find(astbl.kids, "stsd")
	body := file[stsd.off:stsd.end]
	if !bytes.Contains(body, []byte("mp4a")) || !bytes.Contains(body, []byte("esds")) || !bytes.Contains(body, asc) {
		t.Fatal("mp4a/esds/ASC")
	}
	if find(at.kids, "mdia", "minf", "smhd") == nil {
		t.Fatal("smhd")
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
	// sample entry of audio: channel count 2, rate 48000
	m4 := bytes.Index(body, []byte("mp4a"))
	if binary.BigEndian.Uint16(body[m4+4+6+2+8:]) != 2 || binary.BigEndian.Uint32(body[m4+4+6+2+8+2+2+2+2:])>>16 != 48000 {
		t.Fatal("mp4a fields")
	}
}

func TestCompositionOffsets(t *testing.T) {
	v := vsamples(6)
	offs := []int32{6000, 12000, 0, 0, 6000, 0}
	for i := range v {
		v[i].CTSOffset = offs[i]
	}
	file, top := build(t, v, nil)
	stbl := find(top, "moov", "trak", "mdia", "minf", "stbl")
	c := find(stbl.kids, "ctts")
	if c == nil {
		t.Fatal("ctts missing")
	}
	if file[c.off+8] != 1 {
		t.Fatal("ctts version")
	}
	// runs: 6000,12000,0x2,6000,0 -> 5 entries
	if u32at(file, c.body+4) != 5 {
		t.Fatalf("ctts entries %d", u32at(file, c.body+4))
	}
	total := 0
	for i := 0; i < 5; i++ {
		total += int(u32at(file, c.body+8+8*i))
	}
	if total != 6 {
		t.Fatal("ctts sample count")
	}
	readTrack(t, file, find(top, "moov", "trak"), v)
}

func TestFaststartOffsetsAccountForMoov(t *testing.T) {
	file, top := build(t, vsamples(3), nil)
	co := find(top, "moov", "trak", "mdia", "minf", "stbl", "stco")
	if int(u32at(file, co.body+8)) != top[2].body {
		t.Fatalf("first chunk at %d, mdat payload at %d", u32at(file, co.body+8), top[2].body)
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
	for _, a := range []AudioConfig{{Channels: 2, ASC: asc}, {SampleRate: 1, ASC: asc}, {SampleRate: 1, Channels: 1}} {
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
	// the default timescale is applied
	if m.v.Timescale != 90000 {
		t.Fatal("default timescale")
	}
	// the config is copied
	ac := &AudioConfig{SampleRate: 1, Channels: 1, ASC: asc}
	m3, _ := New(good, ac)
	ac.SampleRate = 99
	if m3.a.SampleRate != 1 {
		t.Fatal("audio config aliased")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, fmt.Errorf("disk full") }

func TestWriteToError(t *testing.T) {
	m, _ := New(vcfg, nil)
	_ = m.AddVideo(vsamples(1)[0])
	if _, err := m.WriteTo(failWriter{}); err == nil {
		t.Fatal("expected write error")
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
	dcTag, _ := es[3], 0
	if dcTag != 4 {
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
	m, _ := New(vcfg, nil)
	for i := 0; i < 100; i++ { // 4e11 ticks: over 2^32 in the media timescale and in milliseconds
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
		if v := file[find(top, path...).off+8]; v != 1 {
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
	m.vTotal = maxTotal
	if err := m.AddVideo(Sample{Data: []byte{1}, Duration: 1}); !errors.Is(err, ErrSample) {
		t.Fatalf("total overflow accepted: %v", err)
	}
	ma, _ := New(vcfg, &AudioConfig{SampleRate: 48000, Channels: 2, ASC: asc})
	ma.aTotal = maxTotal
	if err := ma.AddAudio(Sample{Data: []byte{1}, Duration: 1}); !errors.Is(err, ErrSample) {
		t.Fatalf("audio total overflow accepted: %v", err)
	}
}

func TestCo64WhenLarge(t *testing.T) {
	old := co64Limit
	co64Limit = 100 // pretend the file is over 4 GiB
	defer func() { co64Limit = old }()
	v, a := vsamples(40), asamples(60)
	file, top := build(t, v, a)
	if top[2].typ != "mdat" || binary.BigEndian.Uint32(file[top[2].off:]) != 1 {
		t.Fatal("mdat should use a 64-bit size")
	}
	if find(top, "moov", "trak", "mdia", "minf", "stbl", "co64") == nil || find(top, "moov", "trak", "mdia", "minf", "stbl", "stco") != nil {
		t.Fatal("expected co64 instead of stco")
	}
}

func TestEmptyAudioTrackOmitted(t *testing.T) {
	m, _ := New(vcfg, &AudioConfig{SampleRate: 48000, Channels: 2, ASC: asc})
	_ = m.AddVideo(vsamples(1)[0])
	file, _ := m.Bytes()
	top := parse(t, file, 0, len(file))
	n := 0
	for _, k := range find(top, "moov").kids {
		if k.typ == "trak" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d traks", n)
	}
}

func TestConfigValidationAndCopies(t *testing.T) {
	if _, err := New(vcfg, &AudioConfig{SampleRate: 96000, Channels: 2, ASC: asc}); !errors.Is(err, ErrConfig) {
		t.Fatal("96 kHz accepted")
	}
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
	}
	for name, r := range bad {
		if _, err := New(VideoConfig{Width: 1, Height: 1, AVCC: r}, nil); !errors.Is(err, ErrConfig) {
			t.Errorf("%s accepted: %v", name, err)
		}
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
