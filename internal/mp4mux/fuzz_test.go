package mp4mux

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// FuzzMux builds a file from a program of samples and checks it the way
// build does: the boxes nest exactly, every sample is where the tables say,
// and the header laid out from the sizes alone, with the data appended in the
// order it names, is the same file.
//
// The first byte chooses the audio track (none, AAC, Opus) and its delay, the
// second the limits, and every three bytes after that are one sample: which
// track, how long it lasts, whether it is a key frame and how it is reordered.
func FuzzMux(f *testing.F) {
	f.Add([]byte{0, 0, 0x80, 30, 1, 0, 30, 2, 0, 30, 3})
	f.Add([]byte{1, 0, 0x80, 30, 1, 1, 10, 2, 0x81, 30, 9, 1, 10, 0, 1, 10, 0})
	f.Add([]byte{2, 0, 0x80, 200, 5, 3, 96, 1, 3, 96, 1, 0x40, 200, 7, 3, 96, 0})
	f.Add([]byte{0x12, 1, 0x80, 255, 255, 1, 255, 255, 0x82, 1, 1})
	f.Add([]byte{0x0a, 2, 0, 1, 1})
	f.Fuzz(func(t *testing.T, in []byte) {
		if len(in) < 2 {
			return
		}
		var ac *AudioConfig
		delay := uint32(in[0]>>2) * 128
		switch in[0] & 3 {
		case 1:
			ac = &AudioConfig{SampleRate: 44100, Channels: 2, ASC: asc, Delay: delay}
		case 2:
			ac = &AudioConfig{Codec: CodecOpus, Channels: 1, Delay: delay}
		}
		oldCo64 := co64Limit
		defer func() { co64Limit = oldCo64 }()
		if in[1]&1 != 0 {
			co64Limit = 600 // most files then take 64-bit offsets
		}
		v := vcfg
		v.Timescale = 3000 // so that a handful of samples fills several chunks
		var vs, as []Sample
		for i := 2; i+3 <= len(in) && i < 2+3*200; i += 3 {
			op, d, n := in[i], in[i+1], in[i+2]
			s := Sample{Data: bytes.Repeat([]byte{byte(i)}, 1+int(n)%40), Duration: 1 + uint32(d)*20}
			if op&1 != 0 && ac != nil {
				as = append(as, s)
				continue
			}
			s.Key = op&0x80 != 0 || len(vs) == 0
			s.CTSOffset = int32(op>>1&3) * 100
			vs = append(vs, s)
		}
		if len(vs) == 0 {
			return
		}
		build(t, v, ac, vs, as)
	})
}

// FuzzNewAVCC gives New arbitrary decoder configuration records. One it
// accepts must hold, read independently, at least one SPS and one PPS that
// fit, and must be written into the file as it came.
func FuzzNewAVCC(f *testing.F) {
	f.Add(vcfg.AVCC)
	f.Add(append(bytes.Clone(vcfg.AVCC), 0xfc, 0xf8, 0xf8, 0))
	f.Add([]byte{1, 0x42, 0xc0, 0x1f, 0xff, 0xe2, 0, 1, 0x67, 0, 1, 0x67, 2, 0, 1, 0x68, 0, 1, 0x68})
	f.Add([]byte{1, 0, 0, 0, 0xff, 0xe1, 0, 0})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, r []byte) {
		m, err := New(VideoConfig{Width: 16, Height: 16, AVCC: r}, nil)
		if err != nil {
			return
		}
		if len(r) < 7 || r[0] != 1 || r[4]&3 != 3 {
			t.Fatalf("accepted % x", r)
		}
		p := 5
		for list := range 2 {
			n := int(r[p])
			if list == 0 {
				n &= 0x1f
			}
			p++
			if n == 0 {
				t.Fatalf("accepted a record with an empty list % x", r)
			}
			for range n {
				l := int(binary.BigEndian.Uint16(r[p:])) // panics if the record was cut short
				p += 2 + l
				if l == 0 || p > len(r) {
					t.Fatalf("accepted a parameter set that does not fit % x", r)
				}
			}
			if list == 0 && p >= len(r) {
				t.Fatalf("accepted a record without a PPS count % x", r)
			}
		}
		if err := m.AddVideo(Sample{Data: []byte{1, 2, 3}, Duration: 1, Key: true}); err != nil {
			t.Fatal(err)
		}
		file, err := m.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		top := parse(t, file, 0, len(file))
		c := find(top, "moov", "trak", "mdia", "minf", "stbl", "stsd", "avc1", "avcC")
		if c == nil || !bytes.Equal(file[c.body:c.end], r) {
			t.Fatal("the record is not in the file as given")
		}
	})
}

// FuzzAnnexB checks the converter on arbitrary bytes: the output is a run of
// length-prefixed NAL units, none empty, none holding a start code, each one
// found in the input and all of them in the input's order.
func FuzzAnnexB(f *testing.F) {
	f.Add([]byte{0, 0, 0, 1, 0x67, 1, 2, 0, 0, 1, 0x68, 3, 0, 0, 0, 1, 0x65, 9, 9, 9})
	f.Add([]byte{0, 0, 1})
	f.Add([]byte{0, 0, 0, 0, 1, 5, 0, 0, 0, 0, 0, 1, 6, 0, 0})
	f.Add([]byte{9, 9, 0, 0, 1, 0, 0, 1, 0, 0, 0, 1})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, in []byte) {
		out := AnnexBToAVCC(in)
		if !bytes.Contains(in, []byte{0, 0, 1}) {
			if len(out) != 0 {
				t.Fatalf("no start code in % x gave % x", in, out)
			}
			return
		}
		rest, from := out, 0
		for len(rest) > 0 {
			if len(rest) < 4 {
				t.Fatalf("truncated length in % x", out)
			}
			n := int(binary.BigEndian.Uint32(rest))
			if n == 0 || n > len(rest)-4 {
				t.Fatalf("bad NAL length %d in % x", n, out)
			}
			nal := rest[4 : 4+n]
			if bytes.Contains(nal, []byte{0, 0, 1}) {
				t.Fatalf("NAL % x holds a start code", nal)
			}
			at := bytes.Index(in[from:], nal)
			if at < 0 {
				t.Fatalf("NAL % x is not in the input after byte %d", nal, from)
			}
			from += at + n
			rest = rest[4+n:]
		}
		// nothing is added: each NAL trades a start code of 3 or 4 bytes for
		// a length of 4
		if len(out) > len(in)+len(in)/3 {
			t.Fatalf("%d bytes from %d", len(out), len(in))
		}
	})
}
