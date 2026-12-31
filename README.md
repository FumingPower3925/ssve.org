# Super Simple Video Editor (SSVE)

A private, in-browser video editor written in Go. Nothing is uploaded: editing,
preview and MP4 export all run on your device, and the site makes no
third-party requests.

This branch is a prototype rewrite of the earlier Next.js/React/ffmpeg.wasm
version. It keeps the same idea (three-track timeline, text overlays, local
export) with a Figma-style split:

| Part | Technology |
| --- | --- |
| Landing page and editor chrome (static HTML, accessible, SEO-friendly) | Go + [gomponents](https://maragu.dev/gomponents) |
| GPU editor: assets, preview, timeline, text panel, mixer | Go + [MyGo](https://github.com/egoist/mygo) `ui`, drawn with WebGL 2 from WebAssembly |
| Timeline model (clips, tracks, undo/redo, JSON projects, frame composition) | pure Go, `internal/timeline` |
| MP4 muxer (H.264 + AAC into ISO-BMFF) | pure Go, `internal/mp4mux` |
| Preview sync, file picking, WebCodecs encode | `web/bridge.js`, plain JavaScript, no build step |

The landing page starts compiling `editor/ssve.wasm` in the background, so the
editor opens with its engine already cached. The same `cmd/editor` code also
builds as a native desktop app.

Go dependencies (direct): `maragu.dev/gomponents` and `github.com/egoist/mygo`.
There are no npm packages and no CDN fetches.

## Build

Requires Go 1.27.

```sh
go run ./cmd/build      # dist/ (site + wasm + wasm_exec.js) and bin/ssve-editor (desktop)
make test               # go test -race -count=1 ./...
make vet                # go vet for native and js/wasm
make serve              # build, then serve dist/ on http://localhost:8080
```

Individual steps:

```sh
go run ./cmd/sitegen -out dist
GOOS=js GOARCH=wasm go build -tags mygo_noinspector -ldflags="-s -w" -o dist/editor/ssve.wasm ./cmd/editor
go build ./cmd/editor    # native desktop editor
```

Serve `dist/` with `application/wasm` for `.wasm` (`public/_headers` carries a
strict CSP and cache headers for Netlify / Cloudflare Pages).

Browser smoke check (no dependencies; needs a Chromium headless shell):

```sh
node --experimental-websocket scripts/smoke.mjs dist /path/to/chrome-headless-shell
```

It loads `/` and `/editor/`, imports an image, runs the WebCodecs export, plays
the resulting MP4 back and fails on any page error, console error or failed
request.

## Layout

```
cmd/editor     MyGo editor (js/wasm and native); bridge_js.go / bridge_native.go
cmd/sitegen    writes the static pages to dist/
cmd/build      sitegen + wasm + wasm_exec.js + native binary
internal/site  gomponents pages
internal/timeline, internal/mp4mux   the tested core
web/           bridge.js, landing.js
public/        _headers
scripts/       smoke.mjs
```

## Using the editor

Open clips (button, drag and drop, or from the landing page), click a file to
add it at the playhead, then:

- Space plays and pauses, S splits at the playhead, Delete removes the
  selected clip, arrow keys nudge the playhead, Ctrl/Cmd+Z and Ctrl/Cmd+Shift+Z
  undo and redo.
- Drag a clip to move it and its edges to trim; clips snap to the playhead and
  to each other. Click the ruler to move the playhead; Ctrl/Cmd + wheel zooms.
- Text overlays have fade-in and fade-out; the mixer sets volume and mute per
  track.
- Save and load projects as JSON (media files are re-added after loading).
- Export MP4 renders every frame, encodes it with the browser's H.264
  encoder (WebCodecs), mixes audio to AAC, and muxes the chunks with
  `internal/mp4mux`. Browsers without WebCodecs get a notice and can still
  edit and save.

## Status

Working: the whole flow above, verified in headless Chromium. Known limits of
the prototype: export seeks `<video>` elements frame by frame instead of
decoding with `VideoDecoder`, so it is slower than real time; there is one
video layer (no picture-in-picture); no transitions; the editor layout targets
desktop widths; loaded projects need their media re-added.

## License

See `LICENSE`.
