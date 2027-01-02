package editor

import (
	"errors"

	"github.com/FumingPower3925/ssve.org/internal/export"
	"github.com/FumingPower3925/ssve.org/internal/subtitles"
	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// AutoCaption asks the host to recognize the speech in the sound of the film
// and caption it. The recognition is the host's business (the browser does
// it on the device, with no upload): the words it hears come back through
// ImportWords. The language the editor speaks is offered as the language of
// the speech.
func (c *Controller) AutoCaption() {
	defer c.flush()
	if !c.editable() {
		return
	}
	if why := c.autoCaptionRequest(string(c.lang), false); why != "" {
		c.tell(why)
	}
}

// autoCaptionRequest has the host offer to caption the speech in the film
// in lang, and answers in the language of the editor why it did not, or ""
// when it did. A language that is named (by an agent) is offered as it is by a
// host that can tell it from the editor's.
func (c *Controller) autoCaptionRequest(lang string, named bool) string {
	if c.session != nil {
		return c.T("An export is running. Wait for it, or cancel it, to keep editing.")
	}
	if c.recording {
		return c.T("Stop the recording before captioning.")
	}
	if c.Project().Duration() == 0 {
		return c.T("Add a clip with speech first: there is nothing to caption yet.")
	}
	var err error
	if n, ok := c.host.(NamedTranscriber); ok && named {
		err = n.TranscribeNamed(lang)
	} else {
		err = c.host.Transcribe(lang)
	}
	if err != nil {
		return c.sentence(err)
	}
	return ""
}

// ImportWords takes the words a speech recognizer heard in the film, as the
// JSON the recognizer gives (subtitles.ParseWords), at the times they were
// said on the timeline. They are grouped into captions by
// subtitles.SegmentWords, for the language of the speech, and added to the
// Captions track (which is made if the film has none) in one undo step, so
// that one Undo takes them all away. Nothing changes if no speech was heard.
func (c *Controller) ImportWords(data []byte, lang string) error {
	defer c.flush()
	if !c.editable() {
		return errors.New(c.status)
	}
	words, err := subtitles.ParseWords(data)
	if err != nil {
		msg := c.T("No speech was found to caption.")
		c.tell(msg)
		return errors.New(msg)
	}
	n, err := c.placeCues(subtitles.SegmentWords(words, lang), c.T("No speech was found to caption."))
	if err != nil {
		return err
	}
	c.say("Captioned the speech: %d caption(s) added.", n)
	return nil
}

// SoundPlan is what a speech recognizer must listen to: the length of the
// film and every stretch of sound in it, as the export would mix it
// (export.AudioPlanOf). Unlike an export it takes nothing from the editor,
// which stays free while the sound is mixed.
func (c *Controller) SoundPlan() (timeline.Us, []export.AudioClip) {
	q := c.ed.Project().Clone()
	q.Normalize()
	return q.Duration(), export.AudioPlanOf(q)
}
