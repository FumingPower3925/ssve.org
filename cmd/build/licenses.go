package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/FumingPower3925/ssve.org/internal/site"
)

// The editor is made of other people's software, which is given to every
// visitor with the site. Their licenses ask that their notices go with it:
// /licenses.txt holds them, gathered from the modules themselves so that
// the file follows go.mod without anyone copying a text by hand.

// notice matches the name of a file that holds a license or its notices.
var notice = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice)([-_.].*)?$`)

// module is one module the site is built from.
type module struct {
	path, version, dir string
	dirs               []string // the folders of its packages that are used
}

// usedModules lists the modules, other than this one, that the packages of
// this module are compiled with for the browser: what is in the editor that
// is served, and what makes its pages.
func usedModules(ctx context.Context, root string) ([]module, error) {
	const format = `{{with .Module}}{{if not .Main}}{{.Path}}{{"\t"}}{{.Version}}{{"\t"}}{{.Dir}}{{"\t"}}{{$.Dir}}{{end}}{{end}}`
	out, err := goTool(ctx, root, []string{"GOOS=js", "GOARCH=wasm"}, "list", "-deps", "-tags", "mygo_noinspector", "-f", format, "./...")
	if err != nil {
		return nil, err
	}
	byPath := map[string]*module{}
	for line := range strings.Lines(string(out)) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) != 4 {
			continue
		}
		m := byPath[f[0]]
		if m == nil {
			m = &module{path: f[0], version: f[1], dir: f[2]}
			byPath[f[0]] = m
		}
		m.dirs = append(m.dirs, f[3])
	}
	mods := make([]module, 0, len(byPath))
	for _, m := range byPath {
		mods = append(mods, *m)
	}
	slices.SortFunc(mods, func(a, b module) int { return strings.Compare(a.path, b.path) })
	return mods, nil
}

// notices returns the license files of a folder, in name order.
func notices(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.Type().IsRegular() && notice.MatchString(e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out, nil
}

// licenses writes /licenses.txt: where the source of the site is, then the
// notices of Go and of every module used. A module that says nothing of
// its license stops the build: it cannot be given on.
func licenses(ctx context.Context, root, goroot string) ([]byte, error) {
	version, err := goEnv(ctx, root, "GOVERSION")
	if err != nil {
		return nil, err
	}
	mods, err := usedModules(ctx, root)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	rule := strings.Repeat("=", 78)
	fmt.Fprintf(&b, "SSVE – Super Simple Video Editor\n%s\n\n", site.Origin)
	fmt.Fprintf(&b, "SSVE is free software under the GNU Affero General Public License, version 3\n(AGPL-3.0). The source code of this site, with the full text of that license,\nis at %s\n\n", site.Repo)
	b.WriteString("The editor this site serves is built from that source and from the software\nbelow, each part under its own license.\n")
	section := func(title string, files []string) error {
		fmt.Fprintf(&b, "\n%s\n%s\n%s\n", rule, title, rule)
		for _, f := range files {
			text, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			fmt.Fprintf(&b, "\n%s\n", bytes.TrimSpace(bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))))
		}
		return nil
	}
	if err := section("Go, its standard library and runtime ("+version+")\nhttps://go.dev", []string{filepath.Join(goroot, "LICENSE")}); err != nil {
		return nil, err
	}
	for _, m := range mods {
		var files []string
		for _, dir := range slices.Concat([]string{m.dir}, m.dirs) {
			found, err := notices(dir)
			if err != nil {
				return nil, err
			}
			for _, f := range found {
				if !slices.Contains(files, f) {
					files = append(files, f)
				}
			}
		}
		if len(files) == 0 {
			return nil, fmt.Errorf("module %s has no license file: its notices cannot be given with the site", m.path)
		}
		if err := section(m.path+" "+m.version, files); err != nil {
			return nil, err
		}
	}
	// The speech recognizer is not a Go module: its notices are kept with
	// it (internal/site/assets/asr).
	speech, err := site.SpeechNotices()
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(&b, "\n%s\nTinyASR speech recognizer, its models, the Catalan model of Softcatalà, Silero VAD, YODAS v3,\nParlamentParla v3 and Common Voice\nhttps://github.com/dkaraush/tinyasr\n%s\n\n%s\n", rule, rule, bytes.ReplaceAll(speech, []byte("\r\n"), []byte("\n")))
	return b.Bytes(), nil
}
