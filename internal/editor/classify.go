package editor

import (
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

// What tells music from a voice or an effect when the name of a file says
// nothing: music is in stereo and lasts.
const musicFrom = 30 * timeline.Second

// The words that tell what a sound file is, as people name such files, in
// the languages the editor speaks. A word of four letters or more counts
// wherever it stands in a word of the name ("mysong", "voiceover"); a
// shorter one only as a whole word ("vo", "fx"), or it would be found in
// words that have nothing to do with it.
var (
	musicWords = []string{
		"music", "musica", "música", "musique", "musik", "song", "cancion", "canción", "chanson", "canzone",
		"bgm", "soundtrack", "beat", "instrumental", "theme", "score", "ost", "melody", "jingle", "remix", "lofi",
	}
	voiceWords = []string{
		"voice", "voz", "voix", "stimme", "voce", "vo", "sfx", "fx", "mic", "narration", "narracion", "narración",
		"narrator", "speech", "interview", "dialog", "podcast", "effect", "foley",
	}
)

// IsMusic guesses whether a sound file is background music, and not a voice
// or an effect, from what can be known without hearing it: its name first
// (soundtrack.mp3 is music, voice-over.wav is not), and where the name says
// nothing, or both, whether it is in stereo and half a minute long or more.
// Whoever adds it can still put it on any sound track.
func IsMusic(name string, duration timeline.Us, channels int) bool {
	music, voice := hints(name)
	if music != voice {
		return music
	}
	return channels >= 2 && duration >= musicFrom
}

// hints reports which kinds of word the name of a file holds.
func hints(name string) (music, voice bool) {
	base := strings.ToLower(strings.TrimSuffix(path.Base(name), path.Ext(name)))
	words := strings.FieldsFunc(base, func(r rune) bool { return !unicode.IsLetter(r) })
	return holds(words, musicWords), holds(words, voiceWords)
}

// holds reports whether one of the words of a name is, or holds, one of the
// words looked for.
func holds(words, look []string) bool {
	return slices.ContainsFunc(words, func(w string) bool {
		return slices.ContainsFunc(look, func(l string) bool {
			return w == l || len(l) >= 4 && strings.Contains(w, l)
		})
	})
}
