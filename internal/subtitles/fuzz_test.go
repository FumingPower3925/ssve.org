package subtitles

import (
	"reflect"
	"testing"
)

func FuzzParseSRT(f *testing.F) {
	f.Add([]byte("1\n00:00:01,000 --> 00:00:03,000\nHello world\n"))
	f.Add([]byte("\xef\xbb\xbf1\r\n00:00:01.500 --> 00:00:02.500\r\n<i>Line 1</i>\r\nLine 2\r\n"))
	f.Add([]byte("00:00:01,000 --> 00:00:01,000\nBad\n"))
	f.Add([]byte(""))

	f.Fuzz(func(t *testing.T, data []byte) {
		cues, err := ParseSRT(data)
		if err != nil {
			return
		}
		if len(cues) == 0 || len(cues) > MaxCues {
			t.Fatalf("unexpected cue count %d", len(cues))
		}
		for i, c := range cues {
			if c.Start < 0 || c.End <= c.Start {
				t.Fatalf("cue %d invalid range: %+v", i, c)
			}
		}
		formatted := FormatSRT(cues)
		again, err := ParseSRT([]byte(formatted))
		if err != nil {
			t.Fatalf("FormatSRT produced unparseable output: %v\n%s", err, formatted)
		}
		// Re-formatting a second time must be idempotent and match exact timestamps.
		if again2, err := ParseSRT([]byte(FormatSRT(again))); err != nil || !reflect.DeepEqual(again, again2) {
			t.Fatalf("SRT second round-trip diverged: err=%v\n%#v\nvs\n%#v", err, again, again2)
		}
	})
}

func FuzzParseVTT(f *testing.F) {
	f.Add([]byte("WEBVTT\n\n00:01.000 --> 00:03.500\nHello\n"))
	f.Add([]byte("\xef\xbb\xbfWEBVTT - Title\r\n\r\nNOTE ignore\r\n\r\ncue1\r\n00:00:01.000 --> 00:00:02.000 align:start\r\n<v A>Hi &amp; bye</v>\r\n"))
	f.Add([]byte("WEBVTT\n00:01.000 --> 00:02.000\nMissing blank\n"))
	f.Add([]byte("not webvtt"))

	f.Fuzz(func(t *testing.T, data []byte) {
		cues, err := ParseVTT(data)
		if err != nil {
			return
		}
		if len(cues) == 0 || len(cues) > MaxCues {
			t.Fatalf("unexpected cue count %d", len(cues))
		}
		for i, c := range cues {
			if c.Start < 0 || c.End <= c.Start {
				t.Fatalf("cue %d invalid range: %+v", i, c)
			}
		}
		formatted := FormatVTT(cues)
		again, err := ParseVTT([]byte(formatted))
		if err != nil {
			t.Fatalf("FormatVTT produced unparseable output: %v\n%s", err, formatted)
		}
		if again2, err := ParseVTT([]byte(FormatVTT(again))); err != nil || !reflect.DeepEqual(again, again2) {
			t.Fatalf("VTT second round-trip diverged: err=%v\n%#v\nvs\n%#v", err, again, again2)
		}
	})
}
