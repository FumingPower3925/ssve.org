package timeline

import (
	"fmt"
	"strconv"
	"unicode/utf8"
)

// Defaults of a new text overlay.
const (
	DefaultTextSize  = 0.08
	DefaultTextColor = "#ffffff"
)

// String renders the time in seconds, as "1.5s".
func (u Us) String() string {
	return strconv.FormatFloat(float64(u)/float64(Second), 'f', -1, 64) + "s"
}

func validString(s string) bool { return utf8.ValidString(s) }

// validID accepts what the editor mints (a1, c2, t3, video-1) and anything
// like it: a letter or digit, then letters, digits, '.', '_' or '-'.
func validID(id string) bool {
	if id == "" || len(id) > MaxID {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case i > 0 && (c == '.' || c == '_' || c == '-'):
		default:
			return false
		}
	}
	return true
}

// ValidColor reports whether s is a CSS hex colour: #rgb, #rrggbb or #rrggbbaa.
func ValidColor(s string) bool {
	if len(s) != 4 && len(s) != 7 && len(s) != 9 {
		return false
	}
	if s[0] != '#' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// validHash accepts "" (unknown) or scheme:hex, as "s1:9f86d0…".
func validHash(h string) bool {
	if h == "" {
		return true
	}
	if len(h) > 160 {
		return false
	}
	colon := -1
	for i := 0; i < len(h); i++ {
		c := h[i]
		switch {
		case c == ':' && colon < 0 && i > 0:
			colon = i
		case colon < 0 && (c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-'):
		case colon >= 0 && (c >= '0' && c <= '9' || c >= 'a' && c <= 'f'):
		default:
			return false
		}
	}
	return colon > 0 && colon < len(h)-1
}

// validOverlay checks an overlay against its clip length.
func validOverlay(o Overlay, d Us) error {
	if len(o.Text) > MaxText || !validString(o.Text) {
		return fmt.Errorf("%w: overlay text", ErrInvalidValue)
	}
	if !finite(o.X) || !finite(o.Y) || o.X < 0 || o.X > 1 || o.Y < 0 || o.Y > 1 {
		return fmt.Errorf("%w: overlay position must be within 0..1", ErrInvalidValue)
	}
	if !finite(o.Size) || o.Size <= 0 || o.Size > 1 {
		return fmt.Errorf("%w: overlay size", ErrInvalidValue)
	}
	if !ValidColor(o.Color) {
		return fmt.Errorf("%w: overlay colour %q (want #rgb, #rrggbb or #rrggbbaa)", ErrInvalidValue, o.Color)
	}
	if err := validLook(o); err != nil {
		return err
	}
	if o.FadeIn < 0 || o.FadeOut < 0 || o.FadeIn > d || o.FadeOut > d || o.FadeIn+o.FadeOut > d {
		return fmt.Errorf("%w: overlay fades longer than the clip", ErrInvalidValue)
	}
	return nil
}

// Validate checks every structural invariant of a project. Commands keep
// them; a loaded file must pass before it is used.
func (p Project) Validate() error {
	if p.Version != SchemaVersion {
		return fmt.Errorf("%w: version %d", ErrInvalidValue, p.Version)
	}
	if len(p.Name) > MaxName || !validString(p.Name) {
		return fmt.Errorf("%w: project name", ErrInvalidValue)
	}
	if p.Width <= 0 || p.Height <= 0 || p.Width > MaxFrame || p.Height > MaxFrame {
		return fmt.Errorf("%w: frame size %dx%d", ErrInvalidValue, p.Width, p.Height)
	}
	if !p.validRate() {
		return fmt.Errorf("%w: frame rate %d/%d", ErrInvalidValue, p.FPSNum, p.FPSDen)
	}
	if p.NextID < 1 || p.NextID > maxNextID {
		return fmt.Errorf("%w: nextId %d", ErrInvalidValue, p.NextID)
	}
	if len(p.Assets) > MaxAssets {
		return fmt.Errorf("%w: %d assets", ErrTooMany, len(p.Assets))
	}
	if len(p.Tracks) > MaxTracks {
		return fmt.Errorf("%w: %d tracks", ErrTooMany, len(p.Tracks))
	}
	if n := p.ClipCount(); n > MaxClips {
		return fmt.Errorf("%w: %d clips", ErrTooMany, n)
	}

	seen := make(map[string]struct{}, len(p.Assets)+len(p.Tracks)+p.ClipCount())
	claim := func(what, id string) error {
		if !validID(id) {
			return fmt.Errorf("%s %q: %w: id", what, id, ErrInvalidValue)
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("%s %q: %w", what, id, ErrDuplicate)
		}
		seen[id] = struct{}{}
		return nil
	}
	assets := make(map[string]Asset, len(p.Assets))
	for _, a := range p.Assets {
		if err := claim("asset", a.ID); err != nil {
			return err
		}
		if err := checkAsset(a); err != nil {
			return fmt.Errorf("asset %q: %w", a.ID, err)
		}
		assets[a.ID] = a
	}

	kinds := map[TrackKind]bool{}
	for _, t := range p.Tracks {
		if err := claim("track", t.ID); err != nil {
			return err
		}
		if !t.Kind.Valid() {
			return fmt.Errorf("track %q: %w: kind %q", t.ID, ErrInvalidValue, t.Kind)
		}
		kinds[t.Kind] = true
		if len(t.Name) > MaxName || !validString(t.Name) {
			return fmt.Errorf("track %q: %w: name", t.ID, ErrInvalidValue)
		}
		if !finite(t.Volume) || t.Volume < 0 || t.Volume > maxVolume {
			return fmt.Errorf("track %q: %w: volume %v", t.ID, ErrInvalidValue, t.Volume)
		}
		if t.Solo && t.Kind == TrackText {
			return fmt.Errorf("track %q: %w: a text track has no sound to solo", t.ID, ErrInvalidValue)
		}
		for i, c := range t.Clips {
			if err := claim("clip", c.ID); err != nil {
				return err
			}
			if err := p.checkClip(t, c, assets); err != nil {
				return fmt.Errorf("track %q: clip %q: %w", t.ID, c.ID, err)
			}
			if i == 0 {
				if !c.Transition.IsZero() {
					return fmt.Errorf("track %q: clip %q: %w: a transition needs a clip right before it", t.ID, c.ID, ErrInvalidValue)
				}
				continue
			}
			prev := t.Clips[i-1]
			if !c.Transition.IsZero() && prev.End() != c.Start {
				return fmt.Errorf("track %q: clip %q: %w: a transition needs a clip right before it", t.ID, c.ID, ErrInvalidValue)
			}
			if prev.Start > c.Start {
				return fmt.Errorf("track %q: clip %q: %w: not in start order", t.ID, c.ID, ErrInvalidValue)
			}
			if t.Kind != TrackText && prev.End() > c.Start {
				return fmt.Errorf("track %q: clip %q: %w", t.ID, c.ID, ErrOverlap)
			}
		}
	}
	// A film has a picture and a place for its titles; its sound tracks may
	// all have been removed.
	for _, k := range []TrackKind{TrackVideo, TrackText} {
		if !kinds[k] {
			return fmt.Errorf("%w: no %s track", ErrInvalidValue, k)
		}
	}
	return nil
}

// checkClip validates one clip of track t on its own.
func (p Project) checkClip(t Track, c Clip, assets map[string]Asset) error {
	if c.Start < 0 || c.In < 0 || c.Start > MaxTime || c.In > MaxTime {
		return fmt.Errorf("%w: start or offset", ErrOutOfRange)
	}
	if c.Duration < MinClip || c.Duration > MaxTime {
		return fmt.Errorf("%w: length %s (shortest is %s)", ErrOutOfRange, c.Duration, MinClip)
	}
	if t.Kind == TrackText {
		if c.Overlay == nil || c.AssetID != "" || c.In != 0 {
			return fmt.Errorf("%w: a text clip has an overlay and no media", ErrInvalidValue)
		}
		if c.FadeIn != 0 || c.FadeOut != 0 || c.Muted || c.Speed != 0 || c.Freeze || c.Gain != 0 {
			return fmt.Errorf("%w: a text clip keeps its fades in its overlay, and has no sound, speed or freeze", ErrInvalidValue)
		}
		if !c.Transform.IsZero() {
			return fmt.Errorf("%w: only a video or image clip can be transformed", ErrInvalidValue)
		}
		if !c.Color.IsZero() {
			return fmt.Errorf("%w: only a video or image clip can have color adjustments", ErrInvalidValue)
		}
		if !c.Transition.IsZero() {
			return fmt.Errorf("%w: only a clip of a video track has a transition", ErrInvalidValue)
		}
		return validOverlay(*c.Overlay, c.Duration)
	}
	if c.Overlay != nil {
		return fmt.Errorf("%w: an overlay on a %s track", ErrWrongTrack, t.Kind)
	}
	if t.Kind != TrackVideo && !c.Transform.IsZero() {
		return fmt.Errorf("%w: only a video or image clip can be transformed", ErrInvalidValue)
	}
	if t.Kind == TrackVideo && !c.Transform.Valid() {
		return fmt.Errorf("%w: clip transform", ErrInvalidValue)
	}
	if t.Kind != TrackVideo && !c.Color.IsZero() {
		return fmt.Errorf("%w: only a video or image clip can have color adjustments", ErrInvalidValue)
	}
	if t.Kind == TrackVideo && !c.Color.Valid() {
		return fmt.Errorf("%w: clip color", ErrInvalidValue)
	}
	if !c.Transition.IsZero() {
		if t.Kind != TrackVideo {
			return fmt.Errorf("%w: only a clip of a video track has a transition", ErrInvalidValue)
		}
		if !c.Transition.Valid() {
			return fmt.Errorf("%w: transition %q of %s", ErrInvalidValue, c.Transition.Kind, c.Transition.Duration)
		}
	}
	if c.FadeIn < 0 || c.FadeOut < 0 || c.FadeIn > c.Duration || c.FadeOut > c.Duration || c.FadeIn+c.FadeOut > c.Duration {
		return fmt.Errorf("%w: fades longer than the clip", ErrInvalidValue)
	}
	if c.Gain != 0 && !ValidGain(c.Gain) {
		return fmt.Errorf("%w: clip gain %v", ErrInvalidValue, c.Gain)
	}
	a, ok := assets[c.AssetID]
	if !ok {
		return notFound("asset", c.AssetID)
	}
	if !Fits(t.Kind, a.Kind) {
		return fmt.Errorf("%s on a %s track: %w", a.Kind, t.Kind, ErrWrongTrack)
	}
	if c.Freeze {
		if t.Kind != TrackVideo || a.Kind != AssetVideo {
			return fmt.Errorf("%w: only a video clip can be frozen", ErrInvalidValue)
		}
		if c.Speed != 0 {
			return fmt.Errorf("%w: a frozen clip has no playback speed", ErrInvalidValue)
		}
		if c.Muted || c.Gain != 0 {
			return fmt.Errorf("%w: a frozen clip has no sound to mute or to gain", ErrInvalidValue)
		}
		if c.In > a.Duration {
			return fmt.Errorf("%w: freeze frame runs past the end of its source", ErrOutOfRange)
		}
		return nil
	}
	if c.Gain != 0 && a.Kind == AssetImage {
		return fmt.Errorf("%w: a picture has no sound to gain", ErrInvalidValue)
	}
	if c.Speed != 0 {
		if !sourceBound(t.Kind, a) || !ValidSpeed(c.Speed) {
			return fmt.Errorf("%w: clip speed %v", ErrInvalidValue, c.Speed)
		}
	}
	if sourceBound(t.Kind, a) {
		if c.In+c.SourceSpan() > a.Duration {
			return fmt.Errorf("%w: runs past the end of its source", ErrOutOfRange)
		}
	} else if c.In != 0 {
		return fmt.Errorf("%w: an image has no source offset", ErrOutOfRange)
	}
	return nil
}
