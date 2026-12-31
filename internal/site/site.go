// Package site makes the static site of ssve.org: the landing page, the page
// around the editor, the 404 page, and every file they need. The pages are
// gomponents; the scripts and the other files kept as they are live in
// assets/.
//
// Nothing here touches a disk or a network. Files returns the whole site,
// which cmd/build writes, and Handler serves one as its host would.
package site

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

//go:embed all:assets
var assets embed.FS

const (
	// Origin is where the site is published.
	Origin = "https://ssve.org"
	// Repo is where the source code of the site is published, as its
	// license asks of whoever serves it.
	Repo = "https://github.com/FumingPower3925/ssve.org"
)

// Parts is what the site is built around.
type Parts struct {
	Wasm     []byte // the editor, compiled for js/wasm
	WasmExec []byte // wasm_exec.js of the Go toolchain that compiled it
	Licenses []byte // the notices of the software the editor is made of
}

// refs are the addresses the pages load their files from. A file that
// changes from build to build has the hash of its content in its name, or
// after it where the name is one that others ask for (/favicon.ico).
type refs struct {
	wasm, wasmExec, bridge, landing, theme string
	favicon, icon, touch, og, manifest     string
}

// hash8 is what tells one version of a file from the next.
func hash8(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:4])
}

// hashed is name with the hash of data before its extension.
func hashed(name, ext string, data []byte) string { return name + "." + hash8(data) + ext }

func asset(name string) ([]byte, error) {
	b, err := assets.ReadFile("assets/" + name)
	if err != nil {
		return nil, fmt.Errorf("site: %w", err)
	}
	return b, nil
}

// Files returns every file of the site by its path from the site's root:
// "index.html", "editor/index.html", "_headers" and so on. The same input
// gives the same files, byte for byte.
func Files(in Parts) (map[string][]byte, error) {
	if len(in.Wasm) == 0 || len(in.WasmExec) == 0 || len(in.Licenses) == 0 {
		return nil, errors.New("site: the editor, its wasm_exec.js and the license notices are all needed")
	}
	static := map[string][]byte{}
	for _, name := range []string{"js/bridge.js", "js/landing.js", "js/theme.js", "_headers", "robots.txt", "sitemap.xml", "icon.svg", "manifest.webmanifest"} {
		b, err := asset(name)
		if err != nil {
			return nil, err
		}
		static[name] = b
	}
	ico, touch, og, err := pictures()
	if err != nil {
		return nil, err
	}

	r := refs{
		wasm:     "/editor/" + hashed("ssve", ".wasm", in.Wasm),
		wasmExec: "/editor/" + hashed("wasm_exec", ".js", in.WasmExec),
		bridge:   "/editor/" + hashed("bridge", ".js", static["js/bridge.js"]),
		landing:  "/" + hashed("landing", ".js", static["js/landing.js"]),
		theme:    "/" + hashed("theme", ".js", static["js/theme.js"]),
		favicon:  "/favicon.ico?v=" + hash8(ico),
		icon:     "/icon.svg?v=" + hash8(static["icon.svg"]),
		touch:    "/apple-touch-icon.png?v=" + hash8(touch),
		og:       "/og.png?v=" + hash8(og),
	}
	// The manifest names the icons as the pages do, so that a new icon is
	// not hidden by the old one in a cache.
	manifest := static["manifest.webmanifest"]
	for plain, versioned := range map[string]string{`"/icon.svg"`: r.icon, `"/apple-touch-icon.png"`: r.touch} {
		if !bytes.Contains(manifest, []byte(plain)) {
			return nil, fmt.Errorf("site: manifest.webmanifest does not name %s", plain)
		}
		manifest = bytes.ReplaceAll(manifest, []byte(plain), []byte(`"`+versioned+`"`))
	}
	r.manifest = "/manifest.webmanifest?v=" + hash8(manifest)

	files := map[string][]byte{
		"_headers":             static["_headers"],
		"robots.txt":           static["robots.txt"],
		"sitemap.xml":          static["sitemap.xml"],
		"icon.svg":             static["icon.svg"],
		"manifest.webmanifest": manifest,
		"favicon.ico":          ico,
		"apple-touch-icon.png": touch,
		"og.png":               og,
		"licenses.txt":         in.Licenses,
		r.wasm[1:]:             in.Wasm,
		r.wasmExec[1:]:         in.WasmExec,
		r.bridge[1:]:           static["js/bridge.js"],
		r.landing[1:]:          static["js/landing.js"],
		r.theme[1:]:            static["js/theme.js"],
	}
	for name, page := range map[string]func(refs) ([]byte, error){"index.html": landingPage, "editor/index.html": editorPage, "404.html": notFoundPage} {
		b, err := page(r)
		if err != nil {
			return nil, fmt.Errorf("site: %s: %w", name, err)
		}
		files[name] = b
	}
	for name := range files {
		if strings.Contains(name, "?") {
			return nil, fmt.Errorf("site: %q is not a file name", name)
		}
	}
	return files, nil
}
