package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A build replaces a folder. The folder is named on a command line, where
// a slip is easy, so it is replaced only if nothing else can be lost.

// inside reports whether path is dir or below it.
func inside(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// isSite reports whether dir holds a site this command built.
func isSite(dir string) bool {
	for _, name := range []string{"_headers", "index.html", filepath.Join("editor", "index.html")} {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || !st.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// safeOut returns the folder to build in, as an absolute path, or says why
// the one named must not be replaced: it is the root, the folder the build
// runs in or one around it, a home folder, a Go module, not a folder, or
// holds something that is not a site built here.
func safeOut(out string) (string, error) {
	if strings.TrimSpace(out) == "" {
		return "", errors.New("-out names no folder")
	}
	abs, err := filepath.Abs(out)
	if err != nil {
		return "", err
	}
	refuse := func(why string) (string, error) {
		return "", fmt.Errorf("-out %s: %s; it would be replaced, so it is refused", out, why)
	}
	if filepath.Dir(abs) == abs {
		return refuse("is the root of the file system")
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if inside(abs, wd) {
		return refuse("is the folder the build runs in, or one around it")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && inside(abs, home) {
		return refuse("is a home folder, or one around it")
	}
	if _, err := os.Lstat(filepath.Join(abs, "go.mod")); err == nil {
		return refuse("holds a Go module")
	}
	st, err := os.Lstat(abs)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return abs, nil
	case err != nil:
		return "", err
	case !st.IsDir():
		return refuse("is not a folder")
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return "", err
	}
	if len(entries) > 0 && !isSite(abs) {
		return refuse("is not empty and does not hold a site built by this command")
	}
	return abs, nil
}

// replace writes files to a new folder beside out and puts it in the place
// of out. Until that last step out is untouched; if the step fails, what
// was there is put back.
func replace(out string, files map[string][]byte) (err error) {
	parent := filepath.Dir(out)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, "."+filepath.Base(out)+".new-")
	if err != nil {
		return err
	}
	defer func() {
		if rmErr := os.RemoveAll(tmp); err == nil && rmErr != nil { // tmp is gone already when all went well
			err = rmErr
		}
	}()
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("%q is not a file of the site", name)
		}
		p := filepath.Join(tmp, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, files[name], 0o644); err != nil {
			return err
		}
	}

	old := tmp + ".old"
	had := true
	if err := os.Rename(out, old); errors.Is(err, os.ErrNotExist) {
		had = false
	} else if err != nil {
		return err
	}
	if err := os.Rename(tmp, out); err != nil {
		if had {
			err = errors.Join(err, os.Rename(old, out))
		}
		return err
	}
	if had {
		return os.RemoveAll(old)
	}
	return nil
}
