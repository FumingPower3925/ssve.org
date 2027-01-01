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
	if c.recording {
		c.say("Stop the recording before captioning.")
		return
	}
	if c.Project().Duration() == 0 {
		c.say("Add a clip with speech first: there is nothing to caption yet.")
		return
	}
	if err := c.host.Transcribe(string(c.lang)); err != nil {
		c.tell(c.sentence(err))
	}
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
