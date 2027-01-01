package timeline_test

import (
	"reflect"
	"testing"

	"github.com/FumingPower3925/ssve.org/internal/project"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// Opcodes of the fuzzed command language: a program is a list of four-byte
// instructions, an opcode and three arguments.
const (
	opAddAsset = iota
	opAddClip
	opAddText
	opSetOverlay
	opMoveClip
	opMoveClipToTrack
	opTrimClip
	opSplitClip
	opDeleteClip
	opSetVolume
	opSetMute
	opRemoveAsset
	opSetFrame
	opUndo
	opRedo
	opSetFades
	opSetClipMute
	opDuplicateClip
	opDetachAudio
	opAddTrack
	opRemoveTrack
	opSetTransform
	opSetClipSpeed
	opFreezeFrame
	opSetClipTransition
	opSetSolo
	opSetClipGain
	opNormalizeClip
	opAddSubtitles
	opSetClipColor
	opRenameTrack
	opCount
)

const (
	quarter = 250 * timeline.Millisecond
	tenth   = 100 * timeline.Millisecond
	// maxSteps bounds a program: long enough to build any state worth
	// testing, short enough that the fuzzer runs thousands a second.
	maxSteps = 64
)

// pick chooses the n-th item of ids, or an ID nothing has when there is none.
func pick(ids []string, n byte) string {
	if len(ids) == 0 {
		return "missing"
	}
	return ids[int(n)%len(ids)]
}

func ids(p timeline.Project) (assets, tracks, clips []string) {
	for _, a := range p.Assets {
		assets = append(assets, a.ID)
	}
	for _, t := range p.Tracks {
		tracks = append(tracks, t.ID)
		for _, c := range t.Clips {
			clips = append(clips, c.ID)
		}
	}
	return assets, tracks, clips
}

// run applies one instruction to p as a command.
func run(p timeline.Project, op, a, b, c byte) (timeline.Project, error) {
	assets, tracks, clips := ids(p)
	switch op % opCount {
	case opAddAsset:
		kind := []timeline.AssetKind{timeline.AssetVideo, timeline.AssetImage, timeline.AssetAudio, "bogus"}[a%4]
		q, _, err := p.AddAsset(timeline.Asset{Name: "f", Kind: kind, Duration: timeline.Us(b) * tenth, Size: int64(c)})
		return q, err
	case opAddClip:
		q, _, err := p.AddClip(pick(tracks, a), pick(assets, b), timeline.Us(c)*quarter)
		return q, err
	case opAddText:
		track := a // now and then any track; else the first text track
		if a < 250 {
			for i, t := range p.Tracks {
				if t.Kind == timeline.TrackText {
					track = byte(i)
					break
				}
			}
		}
		q, _, err := p.AddText(pick(tracks, track), timeline.Us(a)*quarter, timeline.Us(b%41)*tenth,
			timeline.Overlay{Text: "t", FadeIn: timeline.Us(c&15) * tenth, FadeOut: timeline.Us(c>>4) * tenth})
		return q, err
	case opSetOverlay:
		return p.SetOverlay(pick(clips, a), timeline.Overlay{Text: "o", X: float64(b) / 200, Y: float64(c) / 200, Size: 0.1, Color: "#fff",
			FadeIn: timeline.Us(b&7) * tenth, FadeOut: timeline.Us(c&7) * tenth, Backdrop: b&8 != 0})
	case opMoveClip:
		return p.MoveClip(pick(clips, a), timeline.Us(b)*quarter+timeline.Us(c)*timeline.Millisecond)
	case opMoveClipToTrack:
		return p.MoveClipToTrack(pick(clips, a), pick(tracks, b), timeline.Us(c)*quarter)
	case opTrimClip:
		return p.TrimClip(pick(clips, a), timeline.Edge(b%3), timeline.Us(int8(c))*tenth)
	case opSplitClip:
		q, _, err := p.SplitClip(pick(clips, a), timeline.Us(b)*quarter+timeline.Us(c)*10*timeline.Millisecond)
		return q, err
	case opDeleteClip:
		return p.DeleteClip(pick(clips, a))
	case opSetVolume:
		return p.SetVolume(pick(tracks, a), float64(b)/100)
	case opSetMute:
		return p.SetMute(pick(tracks, a), b&1 == 1)
	case opRemoveAsset:
		return p.RemoveAsset(pick(assets, a))
	case opSetFrame:
		return p.SetFrame(int(b)*64, int(c)*64)
	case opSetFades:
		return p.SetFades(pick(clips, a), timeline.Us(b)*tenth, timeline.Us(c)*tenth)
	case opSetClipMute:
		return p.SetClipMute(pick(clips, a), b&1 == 1)
	case opDuplicateClip:
		q, _, err := p.DuplicateClip(pick(clips, a))
		return q, err
	case opDetachAudio:
		q, _, err := p.DetachAudio(pick(clips, a))
		return q, err
	case opAddTrack:
		kind := []timeline.TrackKind{timeline.TrackVideo, timeline.TrackAudio, timeline.TrackMusic, timeline.TrackText, timeline.TrackCaption, "bogus"}[a%6]
		q, _, err := p.AddTrack(kind)
		return q, err
	case opRenameTrack:
		name := []string{"", "  ", "Lower Thirds", "Captions", "Watermark"}[b%5]
		return p.RenameTrack(pick(tracks, a), name)
	case opRemoveTrack:
		return p.RemoveTrack(pick(tracks, a))
	case opSetTransform:
		scale := []timeline.ScaleMode{timeline.ScaleFit, timeline.ScaleFill, "fit", "bogus"}[b&3]
		rot := []int{0, 90, 180, 270, 45}[int(b>>2)%5]
		size := []float64{0, 0.3, 0.5, 1.0, 0.05}[int(c>>2)%5]
		pos := []float64{-1, 0, 1, 1.5}[int(c>>5)%4]
		return p.SetTransform(pick(clips, a), timeline.Transform{Scale: scale, Rotation: rot, FlipH: c&1 != 0, FlipV: c&2 != 0, Size: size, PosX: pos, PosY: -pos})
	case opSetClipColor:
		return p.SetClipColor(pick(clips, a), timeline.Color{Brightness: int(int8(b)), Contrast: int(int8(c)), Saturation: int(int8(b ^ c))})
	case opSetClipSpeed:
		sp := []float64{0.25, 0.5, 1, 1.5, 2, 4, 0, 8}[b%8]
		return p.SetClipSpeed(pick(clips, a), sp)
	case opFreezeFrame:
		q, _, err := p.FreezeFrameAt(pick(clips, a), timeline.Us(b)*quarter, timeline.Us(c%25)*tenth)
		return q, err
	case opSetClipTransition:
		kind := []timeline.TransitionKind{timeline.TransitionNone, timeline.TransitionDissolve, timeline.TransitionDip, "bogus"}[b%4]
		return p.SetClipTransition(pick(clips, a), timeline.Transition{Kind: kind, Duration: timeline.Us(c) * tenth})
	case opSetSolo:
		return p.SetSolo(pick(tracks, a), b&1 == 1)
	case opSetClipGain:
		return p.SetClipGain(pick(clips, a), float64(b)/100) // 0 to 2.55: some are refused
	case opNormalizeClip:
		q, _, err := p.NormalizeClip(pick(clips, a), float64(b)/200)
		return q, err
	case opAddSubtitles:
		track := a
		if a < 250 {
			for i, t := range p.Tracks {
				if t.Kind == timeline.TrackCaption {
					track = byte(i)
					break
				}
			}
			if track == a {
				for i, t := range p.Tracks {
					if t.Kind == timeline.TrackText {
						track = byte(i)
						break
					}
				}
			}
		}
		cues := []timeline.SubtitleCue{
			{Start: timeline.Us(a) * quarter, Duration: timeline.Us(b%41) * tenth, Text: "sub"},
		}
		q, _, err := p.AddSubtitles(pick(tracks, track), cues)
		return q, err
	}
	return p, nil
}

// overlays collects the overlay pointers of a project.
func overlays(p timeline.Project) map[*timeline.Overlay]bool {
	m := map[*timeline.Overlay]bool{}
	for _, t := range p.Tracks {
		for _, c := range t.Clips {
			if c.Overlay != nil {
				m[c.Overlay] = true
			}
		}
	}
	return m
}

// FuzzCommandsKeepInvariants runs random programs of commands, undo and redo
// against an editor. After every step the project must be valid, the command
// must have left its receiver untouched and share no overlay with it, and at
// the end the project must survive saving and loading unchanged.
func FuzzCommandsKeepInvariants(f *testing.F) {
	// Two text clips that overlap, then a head trim that carries the first
	// past the second: once this left the track unsorted and the saved
	// project unloadable.
	f.Add([]byte{
		opAddText, 0, 40, 0x11, // t1: 0 s, 4 s long, fades
		opAddText, 4, 20, 0, // t2: 1 s, 2 s long
		opTrimClip, 0, 0, 20, // head of t1 +2 s
		opSplitClip, 1, 10, 0,
		opTrimClip, 1, 1, 0xf6, // tail -1 s
	})
	// Text clips starting together, moved, split and deleted.
	f.Add([]byte{
		opAddText, 0, 30, 0, opAddText, 0, 30, 0x22, opAddText, 0, 10, 0,
		opMoveClip, 0, 8, 0, opSplitClip, 1, 4, 0, opDeleteClip, 2, 0, 0, opUndo, 0, 0, 0, opRedo, 0, 0, 0,
	})
	// Media on every track: place, move between the sound tracks, trim, split.
	f.Add([]byte{
		opAddAsset, 0, 100, 1, opAddAsset, 1, 0, 2, opAddAsset, 2, 40, 3, opAddAsset, 2, 200, 4,
		opAddClip, 0, 0, 0, opAddClip, 0, 1, 40, opAddClip, 1, 2, 0, opAddClip, 2, 3, 0,
		opMoveClipToTrack, 2, 2, 100, opMoveClipToTrack, 2, 1, 50, opTrimClip, 0, 0, 10, opTrimClip, 0, 1, 0xfb,
		opSplitClip, 0, 12, 0, opSetVolume, 1, 50, 0, opSetMute, 2, 1, 0, opUndo, 0, 0, 0, opUndo, 0, 0, 0, opRedo, 0, 0, 0,
	})
	f.Add([]byte{opSetVolume, 0, 250, 0, opAddAsset, 3, 9, 9, opAddClip, 9, 9, 9, opTrimClip, 0, 2, 1})
	// A file on two tracks, a text with a backdrop and another frame size:
	// the file is removed, with its clips, and that is undone.
	f.Add([]byte{
		opAddAsset, 2, 60, 1, opAddAsset, 0, 80, 2, opAddClip, 1, 0, 0, opAddClip, 2, 0, 8, opAddClip, 0, 1, 0,
		opAddText, 0, 30, 0, opSetOverlay, 3, 8, 100, opSetFrame, 0, 17, 30, opRemoveAsset, 0, 0, 0, opSplitClip, 0, 8, 0,
		opUndo, 0, 0, 0, opUndo, 0, 0, 0, opRedo, 0, 0, 0, opRemoveAsset, 1, 0, 0, opSetFrame, 0, 0, 5,
	})

	// Two video tracks with a picture over a video, fades on both, the
	// video's sound set apart and muted, copies, and the tracks removed.
	f.Add([]byte{
		opAddAsset, 0, 100, 1, opAddAsset, 1, 0, 2, opAddAsset, 2, 60, 3, opAddTrack, 0, 0, 0,
		opAddClip, 1, 0, 0, opAddClip, 0, 1, 8, opSetFades, 0, 10, 5, opSetFades, 1, 20, 20,
		opDetachAudio, 1, 0, 0, opSetClipMute, 2, 1, 0, opDuplicateClip, 0, 0, 0, opSplitClip, 1, 10, 0,
		opTrimClip, 1, 1, 0xce, opAddTrack, 1, 0, 0, opMoveClipToTrack, 2, 3, 4, opRemoveTrack, 0, 0, 0,
		opUndo, 0, 0, 0, opRemoveTrack, 2, 0, 0, opRemoveTrack, 2, 0, 0, opDetachAudio, 0, 0, 0, opUndo, 0, 0, 0, opRedo, 0, 0, 0,
	})

	// Speed changes, trims, splits, detach audio, and freeze frames with ripple + undo/redo.
	f.Add([]byte{
		opAddAsset, 0, 100, 1, opAddAsset, 2, 60, 2,
		opAddClip, 1, 0, 0, opAddClip, 2, 1, 0,
		opSetClipSpeed, 0, 4, 0, opTrimClip, 0, 0, 5, opSplitClip, 0, 6, 0,
		opFreezeFrame, 0, 3, 20, opTrimClip, 1, 1, 0xf6, opSetClipSpeed, 2, 1, 0,
		opDetachAudio, 2, 0, 0, opUndo, 0, 0, 0, opUndo, 0, 0, 0, opRedo, 0, 0, 0,
	})

	// Transitions between adjacent clips of a video track, then the clips
	// moved, trimmed, split, copied, frozen, sped up and deleted, and undone.
	f.Add([]byte{
		opAddAsset, 1, 0, 0, opAddAsset, 0, 100, 1, opAddClip, 1, 0, 0, opAddClip, 1, 1, 20, opAddClip, 1, 0, 40,
		opSetClipTransition, 1, 1, 5, opSetClipTransition, 2, 2, 40, opSplitClip, 1, 24, 0, opSetFades, 1, 3, 3,
		opFreezeFrame, 1, 25, 10, opSetClipSpeed, 1, 4, 0, opDuplicateClip, 2, 0, 0, opTrimClip, 0, 1, 0xf6,
		opMoveClip, 2, 30, 0, opUndo, 0, 0, 0, opSetClipTransition, 1, 0, 0, opUndo, 0, 0, 0, opRedo, 0, 0, 0, opDeleteClip, 1, 0, 0,
	})

	// Solo and gain on tracks and clips of sound, then split, detached,
	// copied, removed and undone.
	f.Add([]byte{
		opAddAsset, 0, 100, 1, opAddAsset, 2, 60, 2, opAddClip, 1, 0, 0, opAddClip, 2, 1, 0,
		opSetSolo, 2, 1, 0, opSetSolo, 3, 1, 0, opSetClipGain, 0, 150, 0, opSetClipGain, 1, 200, 0,
		opNormalizeClip, 1, 90, 0, opNormalizeClip, 0, 0, 0, opSplitClip, 1, 6, 0, opDetachAudio, 0, 0, 0,
		opDuplicateClip, 1, 0, 0, opSetClipGain, 1, 100, 0, opSetSolo, 2, 0, 0, opRemoveTrack, 2, 0, 0, opUndo, 0, 0, 0, opRedo, 0, 0, 0,
	})

	f.Fuzz(func(t *testing.T, program []byte) {
		ed := timeline.NewEditor(timeline.New("fuzz"))
		for i := 0; i+4 <= len(program) && i < 4*maxSteps; i += 4 {
			op, a, b, c := program[i], program[i+1], program[i+2], program[i+3]
			switch op % opCount {
			case opUndo:
				ed.Undo()
			case opRedo:
				ed.Redo()
			default:
				p := ed.Project()
				before := p.Clone()
				var out timeline.Project
				err := ed.Apply(func(p timeline.Project) (timeline.Project, error) {
					q, err := run(p, op, a, b, c)
					out = q
					return q, err
				})
				if !reflect.DeepEqual(p, before) {
					t.Fatalf("step %d (op %d %d %d %d) changed its receiver", i/4, op%opCount, a, b, c)
				}
				if err != nil {
					if !reflect.DeepEqual(out, before) {
						t.Fatalf("step %d (op %d): a failed command returned a changed project: %v", i/4, op%opCount, err)
					}
					continue
				}
				mine := overlays(p)
				for o := range overlays(out) {
					if mine[o] {
						t.Fatalf("step %d (op %d %d %d %d): the result shares an overlay with its receiver", i/4, op%opCount, a, b, c)
					}
				}
			}
			if err := ed.Project().Validate(); err != nil {
				t.Fatalf("step %d (op %d %d %d %d) left an invalid project: %v", i/4, op%opCount, a, b, c, err)
			}
		}

		p := ed.Project()
		saved, err := project.Save(p)
		if err != nil {
			t.Fatalf("save: %v", err)
		}
		q, err := project.Load(saved)
		if err != nil {
			t.Fatalf("a project made by commands does not load: %v\n%s", err, saved)
		}
		if !reflect.DeepEqual(p, q) {
			t.Fatalf("save and load changed the project:\n%+v\n%+v", p, q)
		}
		// Every moment composes, and frame times are monotonic.
		c := timeline.NewComposer(p)
		n := min(p.FrameCount(), 64)
		for i := range n {
			if p.FrameMidpointUs(i) < p.FrameTimeUs(i) || p.FrameTimeUs(i+1) <= p.FrameTimeUs(i) {
				t.Fatalf("frame %d: start %d, midpoint %d, next %d", i, p.FrameTimeUs(i), p.FrameMidpointUs(i), p.FrameTimeUs(i+1))
			}
			checkFrame(t, p, c.Frame(p.FrameMidpointUs(i)))
		}
		for _, tr := range p.Tracks {
			for i, cl := range tr.Clips {
				// The instants around every transition compose, and what they
				// show is in range.
				if j, ok := tr.JoinInto(i); ok {
					for _, at := range []timeline.Us{j.Start() - 1, j.Start(), j.Cut - 1, j.Cut, j.Cut + 1, j.End() - 1, j.End(), cl.Start} {
						checkFrame(t, p, c.Frame(max(0, at)))
					}
				}
			}
		}
		// What TrimRange says can be trimmed can be, and not a microsecond more.
		_, _, every := ids(p)
		for _, id := range every[:min(len(every), 16)] {
			for _, e := range []timeline.Edge{timeline.Head, timeline.Tail} {
				lo, hi, err := p.TrimRange(id, e)
				if err != nil || lo > 0 || hi < 0 {
					t.Fatalf("TrimRange(%s, %d) = %d, %d, %v", id, e, lo, hi, err)
				}
				for _, delta := range []timeline.Us{lo, hi} {
					if q, err := p.TrimClip(id, e, delta); err != nil || q.Validate() != nil {
						t.Fatalf("TrimClip(%s, %d, %d) at the end of its range %d..%d: %v", id, e, delta, lo, hi, err)
					}
				}
				for _, delta := range []timeline.Us{lo - 1, hi + 1} {
					if _, err := p.TrimClip(id, e, delta); err == nil {
						t.Fatalf("TrimClip(%s, %d, %d) was taken, outside %d..%d", id, e, delta, lo, hi)
					}
				}
			}
		}
		// Every snapshot still in the history is valid too.
		for ed.Undo() {
			if err := ed.Project().Validate(); err != nil {
				t.Fatalf("an undo snapshot went bad: %v", err)
			}
		}
	})
}

// checkFrame holds a composed frame to what every consumer of it relies on:
// alphas and gains in range, no source time before the start of a file, and
// at most the two pictures of a transition from one video track.
func checkFrame(t *testing.T, p timeline.Project, f timeline.Frame) {
	t.Helper()
	perTrack := map[string]int{}
	for _, v := range f.Videos {
		perTrack[v.TrackID]++
		if !(v.Alpha >= 0 && v.Alpha <= 1) || v.SourceTime < 0 {
			t.Fatalf("t=%d: video layer out of range: %+v", f.T, v)
		}
	}
	for id, n := range perTrack {
		if n > 2 {
			t.Fatalf("t=%d: %d pictures from track %s", f.T, n, id)
		}
	}
	for _, a := range f.Audio {
		if !(a.Gain >= 0 && a.Gain <= 2*timeline.MaxGain) || a.SourceTime < 0 {
			t.Fatalf("t=%d: audio layer out of range: %+v", f.T, a)
		}
	}
}
