# Super Simple Video Editor (SSVE)

A private video editor that runs in the browser, written in Go. Nothing is
uploaded: editing, preview and MP4 export all happen on your device, and the
site makes no third-party requests. It is served at <https://ssve.org>.

| Part | Made with |
| --- | --- |
| Landing page, editor page and 404 page (static, accessible HTML) | Go + [gomponents](https://maragu.dev/gomponents), `internal/site` |
| The editor: media, preview, transport, timeline, inspector, mixer | Go + [MyGo](https://github.com/egoist/mygo), drawn with WebGL 2 from WebAssembly, `internal/editor` |
| Timeline model: clips, tracks, undo and redo, frame composition | pure Go, `internal/timeline` |
| Project files (JSON, read strictly with `encoding/json/v2`) | pure Go, `internal/project` |
| MP4 muxer: H.264 with AAC or Opus, into ISO-BMFF | pure Go, `internal/mp4mux` and `internal/export` |
| Media in the page: file picking, preview, WebCodecs encoding | plain JavaScript without a build step, `internal/site/assets/js` |

The landing page compiles the editor in the background when the connection
and the device allow it, so the editor opens with its engine already cached.

Direct Go dependencies: `maragu.dev/gomponents` and `github.com/egoist/mygo`.
There are no npm packages, no bundler and no CDN.

## Build

Go 1.27.5 or later is all that is needed.

```sh
go run ./cmd/build                        # the whole site, in dist/
go run ./cmd/build -serve 127.0.0.1:8080  # build it, then serve it as its host would
go run ./cmd/build -site-only             # the pages and scripts again, around the editor already in dist/
go run ./cmd/build -native                # also the desktop editor, as bin/ssve-editor
```

`cmd/build` is the one place where the site is put together. It compiles
`cmd/editor` for `js/wasm`, takes `wasm_exec.js` from the Go installation that
compiled it, names every script and the WebAssembly file by a hash of its
content (`ssve.<hash>.wasm`, `bridge.<hash>.js`, …) and writes those names
into the pages, draws the icons and the social card, collects the licences of
everything linked into the editor into `licenses.txt`, and replaces the output
folder in one step. It refuses an output folder that is not a previous build
(`/`, `.`, a folder with a `go.mod`, …).

The same commands, and the checks below, are [Mage](https://magefile.org)
targets in `magefiles/`, a module of its own that leaves the two dependencies
of the site alone. With `mage` installed, run `mage <target>` from the root of
the repository; without it, `go tool -modfile=magefiles/go.mod mage <target>`
does the same with the Mage that `magefiles/go.mod` pins.

```sh
mage -l                  # list the targets
mage                     # mage build: the whole site, in dist/
mage site                # the pages and scripts again, around the editor already in dist/
mage serve               # build the site, then serve it on 127.0.0.1:8080
mage native              # the desktop editor, as bin/ssve-editor
mage wasm                # the editor alone for the browser, as bin/ssve.wasm
mage check               # fmt, fix, vet, test and testWasm, one after the other
mage lint                # golangci-lint v2.16.0, natively, for WebAssembly and on magefiles/
mage fuzz                # each fuzz test for 15s (FUZZTIME=1m mage fuzz for longer)
mage smoke               # the site in a real browser: CHROME=/path/to/chrome mage smoke
mage clean               # remove dist/ and bin/
```

## Checks

```sh
gofmt -l . && go vet ./... && GOOS=js GOARCH=wasm go vet -tags mygo_noinspector ./...
go fix -diff ./... && GOOS=js GOARCH=wasm go fix -diff ./cmd/editor
go -C magefiles vet -tags mage ./... && go -C magefiles fix -diff -tags mage ./...
go test -race -count=1 ./...
PATH="$PATH:$(go env GOROOT)/lib/wasm" GOOS=js GOARCH=wasm go test -count=1 ./internal/...   # needs Node
go test -run='^$' -fuzz=FuzzLoad -fuzztime=15s ./internal/project
go test -run='^$' -fuzz=FuzzCommandsKeepInvariants -fuzztime=15s ./internal/timeline
go test -run='^$' -fuzz=FuzzMux -fuzztime=15s ./internal/mp4mux
```

`mage check` runs the first five lines, and `mage fuzz` the last three.
[golangci-lint](https://golangci-lint.run) v2.16.0 checks the code further,
with the settings of `.golangci.yml` (`mage lint` runs the three):

```sh
golangci-lint run ./...
GOOS=js GOARCH=wasm golangci-lint run --build-tags=mygo_noinspector ./...
cd magefiles && golangci-lint run --build-tags=mage ./...
```

The built site is also checked in a real browser, with no dependencies beyond
Node and a Chromium (Chrome, Chromium or `chrome-headless-shell`):

```sh
node scripts/smoke.mjs dist /path/to/chrome   # Node 22 or later; Node 20: node --experimental-websocket scripts/smoke.mjs …
CHROME=/path/to/chrome mage smoke             # the same on a fresh build; Node 20: NODEFLAGS=--experimental-websocket
```

It serves `dist/` with the headers of `dist/_headers`, so the real
Content-Security-Policy is in force, and then: checks the headers and the 404
page; starts the editor; chooses a look on the landing page and hands a file
over from it; presses the keys of the editor; closes and cancels an export;
exports a film of pictures, and that film with a sound file; plays the results
and looks at their pictures and sound; saves the project, opens it in a new
page and links its media again; sends the editor calls it must refuse; and
exports a film with a clip on each of the four tracks, one a text on a
backdrop, as a square film. Any error on a page fails it. CI
(`.github/workflows/ci.yml`) runs all of the above.

## Deploying on Cloudflare Pages

The site is a folder of static files. On Cloudflare Pages:

| Setting | Value |
| --- | --- |
| Build command | `go run ./cmd/build -native=false` |
| Build output directory | `dist` |
| Environment variable | `GO_VERSION=1.27.5` |

Nothing else is configured there. `dist/_headers` carries the
Content-Security-Policy and the other security headers, `no-cache` for the
pages, a year of `immutable` caching for the files named by their content, and
`X-Robots-Tag: noindex` for the `*.pages.dev` preview addresses.
`dist/404.html` is what Pages answers, with status 404, for a path that does
not exist. Any other static host works the same way if it is given the same
headers; `go run ./cmd/build -serve 127.0.0.1:8080` is such a host for local
use.

## Layout

```text
cmd/
  editor/            the program: wires the editor, its interface and its host together
  build/             builds the site (and, with -native, the desktop editor); serves it
magefiles/           the Mage targets, a module of their own (go.mod with Mage as a tool)
internal/
  palette/           the colours and sizes the pages and the editor share
  timeline/          the model: tracks, clips, commands, undo and redo, composing a frame
  project/           project files: JSON, read strictly, with limits
  mp4mux/            the MP4 muxer: lays the file out, never holds the media
  export/            an export session: what to encode, and the muxer fed with chunk sizes
  editor/            the editor behind the interface: controller, geometry, pointer, media, text
  editor/ui/         the MyGo interface: its panels, what it paints, its look
  platform/web/      the host in a browser: the calls between Go and the page
  platform/desktop/  the host in a desktop window
  site/              the pages (gomponents), their styles and drawings, the icons, the dev server and assets/
    assets/          _headers, robots.txt, sitemap.xml, icon.svg, manifest, js/bridge.js, js/landing.js, js/theme.js
scripts/
  smoke.mjs          the browser check
```

## Using the editor

Add files with the Open media button, by dropping or pasting them on the page,
or from the landing page. A new file gets a clip at the end of its track:
Video for videos and pictures, Audio for sound. The media list shows each file
with its kind and its length, and has a button for each track it can go on
(`+ Video`, `+ Audio`, `+ Music`), which adds it at the playhead, and Remove,
which takes the file and its clips away; Undo brings them back. Add text puts
a text on the Text track.

- Space plays and pauses. Left and Right step a frame, with Shift a second;
  Home and End go to the ends of the film. S splits the clip at the playhead,
  Delete removes the selected clip, Escape cancels a drag or deselects.
  Ctrl/Cmd+Z undoes, Ctrl/Cmd+Shift+Z (or Ctrl+Y) redoes and Ctrl/Cmd+S saves.
  `?` lists every shortcut. The bar above the editor has a button for most of
  these; the buttons under the preview move the playhead and zoom the
  timeline.
- Drag a clip to move it, and its ends to trim it: the selected clip shows a
  handle at each end. Clips snap to the playhead and to each other, and a line
  shows where. Click the ruler to move the playhead; + and - zoom the
  timeline, F fits the whole film in it and Ctrl/Cmd + wheel zooms at the
  pointer.
- A text has one of three sizes, three positions and five colours and, if
  wanted, a dark backdrop that keeps it readable over any picture; it fades
  in and out. The mixer sets the volume of the sound of the video clips, of
  the Audio track and of the Music track, or mutes it.
- Save writes the project as a small JSON file, without the media. After Load,
  add the same files again and they are linked to their clips.
- Export asks for the format of the film (1080p or 720p in 16:9, vertical
  9:16 or square 1:1) and for its quality. It then renders every frame,
  encodes it with the browser's H.264 encoder (WebCodecs), mixes the sound and
  encodes it as AAC or, where the browser has no AAC encoder, Opus, and writes
  an MP4. It shows how far it is, and can be cancelled. A browser without
  WebCodecs says so, and still edits and saves.
- The pages are light or dark as the system is. The Theme button of their bar
  chooses one of the two, for the landing page and the editor alike.

Projects saved by the earlier version of SSVE (`.ssve` files) cannot be
opened; the editor says so.

## Known limits

- Export steps through each `<video>` frame by frame instead of decoding with
  `VideoDecoder`, so a film of long videos takes about as long as it plays,
  and it slows down in a background tab.
- The film is put together in memory before it is saved, and the sound of the
  whole timeline is decoded to be mixed. The editor asks before making a film
  above 2 GiB and leaves the sound out, saying so, when its sources would need
  more than 1 GiB decoded.
- One video shows at a time (no picture-in-picture) and there are no
  transitions.
- The editor is laid out for screens at least 760 pixels wide. Below 1000
  pixels the media list moves above the inspector, to leave the preview its
  room.

## The desktop build

`go run ./cmd/build -native` (or `go build ./cmd/editor`) makes the same
editor as a desktop program. It is a development tool, not a product: it has
the timeline, the interface and project files, but no media engine. Importing
media, the preview and the MP4 export use the browser's decoders and encoders
and exist only in the web build.

## Licence

SSVE is free software under the GNU Affero General Public License, version 3
(AGPL-3.0); see `LICENSE`. If you run a changed version for others to use over
a network, that licence asks you to offer them its source.

The licences of the Go standard library and of the libraries built into the
editor are served with the site at `/licenses.txt`.
