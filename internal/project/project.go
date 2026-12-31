// Package project reads and writes SSVE project files: the JSON form of a
// timeline.Project. A project file holds the edit, never the media; assets
// carry a size and a hash so the media can be found again.
//
// Reading is strict. A member this version does not know (a typo, or a field
// of a later format) is an error instead of being dropped silently, and the
// file must pass timeline.Project.Validate before it is used. The errors of
// Load are sentences meant to be shown to the person who opened the file.
//
// Files are written in the format of timeline.SchemaVersion. Those of every
// format since timeline.OldestVersion are read.
package project

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"

	"github.com/FumingPower3925/ssve.org/internal/timeline"
)

const (
	// MaxSize is the largest project file Load reads and Save writes.
	MaxSize = 8 << 20
	// FileName and MIME are what a saved project is offered as.
	FileName = "project.ssve.json"
	MIME     = "application/json"
	// SniffLen is how much of a file too large to load is worth passing to
	// Oversize to tell what it is.
	SniffLen = 64 << 10
)

// Errors of Load and Save. Their text is shown to people as it is, so each
// is a full sentence; test for them with errors.Is.
var (
	ErrLegacy     = errors.New("This project was created with an older version of SSVE, which saved a different kind of file (.ssve, with the media inside it). This version cannot open it: start a new project and add your media files again.")
	ErrNewer      = errors.New("This project was saved by a newer version of SSVE. Reload the page to update the editor, then open it again.")
	ErrNotProject = errors.New("This file is not an SSVE project.")
	ErrTooLarge   = errors.New("This project file is too large.")
	ErrUnknown    = errors.New("This project file has something this version of SSVE does not understand.")
	ErrDamaged    = errors.New("This project file is damaged.")
)

// Save encodes the project as indented JSON. Clips are written in start
// order and no slice is written as null, whatever state the value is in.
func Save(p timeline.Project) ([]byte, error) {
	q := p.Clone()
	q.Normalize()
	b, err := json.Marshal(q, jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("project: save: %w", err)
	}
	b = append(b, '\n')
	if len(b) > MaxSize {
		return nil, fmt.Errorf("%w (%s; the limit is %s)", ErrTooLarge, mib(int64(len(b))), mib(MaxSize))
	}
	return b, nil
}

// Load decodes, normalizes and validates a project written by Save.
func Load(data []byte) (timeline.Project, error) {
	var none timeline.Project
	if len(data) > MaxSize {
		return none, Oversize(data[:SniffLen], int64(len(data)))
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // a byte order mark some editors add

	// What kind of file is this? Read the version alone first, leniently, so
	// that a file of another version gets an explanation of its own.
	var head struct {
		Version *int64 `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return none, fmt.Errorf("%w (%w)", ErrNotProject, err)
	}
	switch {
	case head.Version == nil && looksLegacy(topLevelNames(data)):
		return none, ErrLegacy
	case head.Version == nil:
		return none, fmt.Errorf("%w (it has no version)", ErrNotProject)
	case *head.Version > timeline.SchemaVersion:
		return none, fmt.Errorf("%w (file format %d; this version reads format %d)", ErrNewer, *head.Version, timeline.SchemaVersion)
	case *head.Version < timeline.OldestVersion:
		return none, fmt.Errorf("%w (file format %d)", ErrNotProject, *head.Version)
	}

	var p timeline.Project
	if err := json.Unmarshal(data, &p, json.RejectUnknownMembers(true)); err != nil {
		return none, fmt.Errorf("%w (%w)", ErrUnknown, err)
	}
	// A file of an older format holds a project of this one that uses
	// nothing the newer formats added: it is that project from here on, and
	// is saved as one. Format 1 kept its text track below the others; since
	// format 2 the tracks lie in the order they draw, the titles on top.
	if *head.Version < 2 {
		slices.SortStableFunc(p.Tracks, func(a, b timeline.Track) int {
			return cmp.Compare(btoi(a.Kind != timeline.TrackText), btoi(b.Kind != timeline.TrackText))
		})
	}
	p.Version = timeline.SchemaVersion
	p.Normalize()
	if err := p.Validate(); err != nil {
		return none, fmt.Errorf("%w (%w)", ErrDamaged, err)
	}
	return p, nil
}

// Oversize explains why a file of size bytes, too large to be loaded, cannot
// be opened, judging by its first bytes: a project of the old format, whose
// files hold their media and so are often huge, or simply too large a file.
// head need not be a whole JSON value.
func Oversize(head []byte, size int64) error {
	head = bytes.TrimPrefix(head[:min(len(head), SniffLen)], []byte("\xef\xbb\xbf"))
	names := topLevelNames(head)
	if !slices.Contains(names, "version") && looksLegacy(names) {
		return ErrLegacy
	}
	return fmt.Errorf("%w (%s; the limit is %s)", ErrTooLarge, mib(size), mib(MaxSize))
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func mib(n int64) string { return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20)) }

// legacyNames are top-level members of the old .ssve format; none of them
// alone is in this one without a version.
var legacyNames = []string{"created", "lastModified", "textOverlays", "exportSettings", "tracks", "assets"}

func looksLegacy(names []string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return slices.Contains(legacyNames, n) })
}

// topLevelNames lists the member names of the JSON object data starts with,
// as far as data goes: it may be cut short or malformed further on.
func topLevelNames(data []byte) []string {
	d := jsontext.NewDecoder(bytes.NewReader(data))
	if tok, err := d.ReadToken(); err != nil || tok.Kind() != '{' {
		return nil
	}
	var names []string
	for len(names) < 64 && d.PeekKind() == '"' {
		tok, err := d.ReadToken()
		if err != nil {
			break
		}
		names = append(names, tok.String())
		if d.SkipValue() != nil {
			break
		}
	}
	return names
}
