package editor

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/FumingPower3925/ssve.org/internal/subtitles"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// OpenSubtitles asks the host for a subtitle file (.srt or .vtt).
func (c *Controller) OpenSubtitles() {
	defer c.flush()
	if !c.editable() {
		return
	}
	if err := c.host.PickSubtitles(); err != nil {
		c.tell(c.sentence(err))
	}
}

// ImportSubtitles parses an SRT or WebVTT file and adds its cues to the text
// track as caption overlays in a single atomic undo step. If the file is
// malformed or empty, it reports a localized error without modifying the
// project.
func (c *Controller) ImportSubtitles(name string, data []byte) error {
	defer c.flush()
	if !c.editable() {
		return errors.New(c.status)
	}
	cues, _, err := subtitles.Parse(data, name)
	if err != nil {
		msg := c.subtitleError(err)
		c.tell(msg)
		return errors.New(msg)
	}
	p := c.ed.Project()
	tr, ok := p.TrackByKind(timeline.TrackText)
	if !ok {
		c.say("This project has no text track.")
		return errors.New(c.status)
	}
	tlCues := make([]timeline.SubtitleCue, 0, len(cues))
	for _, cue := range cues {
		start := max(0, min(cue.Start, timeline.MaxTime))
		dur := max(cue.End-cue.Start, timeline.MinClip)
		dur = min(dur, timeline.MaxTime)
		text := truncateUTF8(cue.Text, timeline.MaxText)
		if strings.TrimSpace(text) == "" {
			continue
		}
		tlCues = append(tlCues, timeline.SubtitleCue{Start: start, Duration: dur, Text: text})
	}
	if len(tlCues) == 0 {
		msg := c.T("No captions were found in this file.")
		c.tell(msg)
		return errors.New(msg)
	}
	first := p.Duration() == 0
	var ids []string
	var applyErr error
	if !c.apply(func(p timeline.Project) (timeline.Project, error) {
		q, made, err := p.AddSubtitles(tr.ID, tlCues)
		ids, applyErr = made, err
		return q, err
	}) {
		return applyErr
	}
	if len(ids) > 0 {
		c.selectClip(ids[0])
	}
	if first {
		c.fit(true)
	}
	c.say("Imported %d caption(s).", len(ids))
	return nil
}

// CaptionCues returns all caption cues in chronological order. If any text
// clips are marked as captions (imported subtitles or Caption preset), those
// are returned; otherwise every non-empty text overlay clip is included.
func (c *Controller) CaptionCues() []subtitles.Cue {
	p := c.Project()
	var captions, all []subtitles.Cue
	for _, tr := range p.Tracks {
		if tr.Kind != timeline.TrackText {
			continue
		}
		for _, cl := range tr.Clips {
			if cl.Overlay == nil || strings.TrimSpace(cl.Overlay.Text) == "" {
				continue
			}
			cue := subtitles.Cue{Start: cl.Start, End: cl.End(), Text: cl.Overlay.Text}
			all = append(all, cue)
			if cl.Overlay.IsCaption() {
				captions = append(captions, cue)
			}
		}
	}
	out := captions
	if len(out) == 0 {
		out = all
	}
	slices.SortStableFunc(out, func(a, b subtitles.Cue) int {
		if d := cmp.Compare(a.Start, b.Start); d != 0 {
			return d
		}
		return cmp.Compare(a.End, b.End)
	})
	return out
}

// CaptionCount reports how many caption cues are available to export.
func (c *Controller) CaptionCount() int { return len(c.CaptionCues()) }

// HasCaptions reports whether the project has any captions to export.
func (c *Controller) HasCaptions() bool { return c.CaptionCount() > 0 }

// FormatSubtitles formats the project's captions as SRT or WebVTT.
func (c *Controller) FormatSubtitles(format subtitles.Format) (string, error) {
	cues := c.CaptionCues()
	if len(cues) == 0 {
		return "", subtitles.ErrEmpty
	}
	if format == subtitles.VTT {
		return subtitles.FormatVTT(cues), nil
	}
	return subtitles.FormatSRT(cues), nil
}

// ExportSubtitles generates a downloadable .srt or .vtt file from the
// project's captions in chronological order.
func (c *Controller) ExportSubtitles(format subtitles.Format) {
	defer c.flush()
	cues := c.CaptionCues()
	if len(cues) == 0 {
		c.say("There are no captions to export.")
		return
	}
	var out string
	if format == subtitles.VTT {
		out = subtitles.FormatVTT(cues)
	} else {
		out = subtitles.FormatSRT(cues)
	}
	name := subtitles.FileName(format)
	if err := c.host.SaveFile(name, subtitles.MIME(format), []byte(out)); err != nil {
		c.tell(c.sentence(err))
		return
	}
	c.say("Exported %d caption(s) as %s.", len(cues), name)
}

func (c *Controller) subtitleError(err error) string {
	switch {
	case errors.Is(err, subtitles.ErrEmpty):
		return c.T("No captions were found in this file.")
	case errors.Is(err, subtitles.ErrTooLarge):
		return c.T("This subtitle file is too large.")
	case errors.Is(err, subtitles.ErrTooMany):
		return c.T("This subtitle file has too many captions.")
	case errors.Is(err, subtitles.ErrInvalidEncoding):
		return c.T("This subtitle file is not valid UTF-8 text.")
	case errors.Is(err, subtitles.ErrInvalidHeader):
		return c.T("Invalid WebVTT file: missing WEBVTT header.")
	case errors.Is(err, subtitles.ErrInvalidTimestamp):
		return c.T("This subtitle file has an invalid timestamp.")
	case errors.Is(err, subtitles.ErrInvalidRange):
		return c.T("This subtitle file has a caption whose end is not after its start.")
	default:
		return c.T("This subtitle file could not be read.")
	}
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	n := maxBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
