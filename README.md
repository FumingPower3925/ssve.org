# Super Simple Video Editor (SSVE)

A private video editor that runs in the browser, written in Go. Nothing is
uploaded: editing, preview and MP4 export all happen on your device, and the
site makes no third-party requests. It is served at <https://ssve.org>.

| Part | Made with |
| --- | --- |
| Landing page, editor page and 404 page (static, accessible HTML) | Go + [gomponents](https://maragu.dev/gomponents), `internal/site` |
| The editor: media, preview, transport, timeline, inspector, mixer | Go + [MyGo](https://github.com/egoist/mygo), drawn with WebGL 2 from WebAssembly, `internal/editor` |
| Timeline model: clips, tracks, fades, undo and redo, frame composition | pure Go, `internal/timeline` |
| What the pages and the editor say, in six languages | pure Go, `internal/i18n` |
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
page and links its media again; sends the editor calls it must refuse;
exports a film with a clip on each of the four tracks, one a text on a
backdrop, as a square film; and opens a project of the first format.

It then cuts a film by hand, with the pointer and the keys alone: it filters
and searches the media list, adds and removes tracks from the rail and from
the menus of a right click, cuts with the blade at the pointer and at the
playhead, with snapping and without, deletes, duplicates, detaches the sound
of a video, drags a file onto a track and a clip along it, and draws fades
out of the corners of clips. It checks that nothing sounds while the playhead
is dragged along a playing film, exports the film and measures its pictures
and each of its sounds, fade by fade, and reads the saved project. Last, it
changes the language in the editor and on the landing page, and lets the
browser ask for one. Any error on a page fails it. CI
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
  timeline/          the model: tracks, clips, fades, commands, undo and redo, composing a frame
  project/           project files: JSON, read strictly, with limits
  i18n/              every sentence of the editor and of the pages, in six languages
  mp4mux/            the MP4 muxer: lays the file out, never holds the media
  export/            an export session: what to encode, and the muxer fed with chunk sizes
  editor/            the editor behind the interface: controller, geometry, pointer, tools, menus, media, text
  editor/ui/         the MyGo interface: its panels, what it paints, its look
  platform/web/      the host in a browser: the calls between Go and the page
  platform/desktop/  the host in a desktop window
  site/              the pages (gomponents), their styles and drawings, the icons, the dev server and assets/
    assets/          _headers, robots.txt, sitemap.xml, icon.svg, manifest, js/bridge.js, js/landing.js, js/theme.js, js/lang.js
scripts/
  smoke.mjs          the browser check
```

## Using the editor

Add files with the Open media button, by dropping or pasting them on the page,
or from the landing page. A new file gets a clip at the end of its track:
Video for videos and pictures, Audio for a voice or an effect, Music for
music. What a sound file is, the editor guesses from its name (`soundtrack`,
`song`, `bgm` against `voice`, `sfx`, `narration`) and, where the name says
nothing, from its sound: music is in stereo and lasts half a minute or more.

The media list shows each file with a small picture of it (a frame of a
video, the picture itself, the waveform of a sound), its kind (`VIDEO`,
`IMAGE`, `AUDIO` or `MUSIC`) and its length. Its search box and the pills
above it (All, Video, Image, Audio) narrow the list as they are used. A file
has a button for each track it can go on (`+ Video`, or `+ Audio` and
`+ Music`), which adds it at the playhead, and Remove, which takes the file
and its clips away; Undo brings them back. A file can also be dragged from
the list onto any track that takes it. Add text puts a text on the Text
track.

- **Tracks.** A film starts with a Text, a video (`V1`), an audio (`A1`) and
  a Music track. `+ Video` and `+ Audio`, in the rail above the timeline, add
  more, and a right click on the name of a track offers the same, a music
  track, to mute the track, and to delete it. A video track draws over those
  below it: `V2` covers `V1` wherever it has a clip. Every sound track and
  the sound of every video clip are mixed, in the preview and in the film;
  the mixer sets the volume of each track, or mutes it.
- **Tools.** The rail has the selection tool (V) and the blade (C). With the
  blade a line shows under the pointer where a click would cut the clip, and
  the click cuts it there. With Snap (N) on, a clip that is moved or trimmed
  stops at the playhead and at the ends of other clips, and a cut beside the
  playhead is made at it. Delete, in the rail, removes the selected clip, as
  the Delete and Backspace keys do.
- **Clips.** Drag a clip to move it, onto another track that takes it too (a
  sound from Audio to Music, a picture over another), and its ends to trim
  it: the selected clip shows a handle at each end. A right click on a clip
  offers to split it there or at the playhead, to detach the sound of a video
  (it becomes a clip of its own on an audio track, and the video clip is
  muted), to mute the clip, to duplicate it, to take its fades away and to
  delete it. A clip that sounds shows its waveform, a video clip along its
  lower edge.
- **Fades.** Every clip fades in and out: drag the handle at a top corner of
  the clip, or use the sliders of the inspector. A picture alone fades from
  and to black, one over another fades over it, and a sound fades with its
  clip. The preview and the exported film show and sound the same.
- **Keys.** Space plays and pauses. Left and Right step a frame, with Shift a
  second; Home and End go to the ends of the film. S splits the clip at the
  playhead, Escape cancels a drag, puts the blade down or deselects.
  Ctrl/Cmd+Z undoes, Ctrl/Cmd+Shift+Z (or Ctrl+Y) redoes and Ctrl/Cmd+S
  saves. `?` lists every shortcut. Click the ruler, or drag along it, to move
  the playhead: while it is dragged along a playing film the sound waits. +
  and - zoom the timeline, F fits the whole film in it and Ctrl/Cmd + wheel
  zooms at the pointer.
- **Text.** A text has one of three sizes, three positions and five colours
  and, if wanted, a dark backdrop that keeps it readable over any picture.
- **Projects.** Save writes the project as a small JSON file, without the
  media. After Load, add the same files again and they are linked to their
  clips.
- **Export** asks for the format of the film (1080p or 720p in 16:9, vertical
  9:16 or square 1:1) and for its quality. It then renders every frame,
  encodes it with the browser's H.264 encoder (WebCodecs), mixes the sound and
  encodes it as AAC or, where the browser has no AAC encoder, Opus, and writes
  an MP4. It shows how far it is, and can be cancelled. A browser without
  WebCodecs says so, and still edits and saves.
- **Look and language.** The pages are light or dark as the system is; the
  Theme button of their bar chooses one of the two. They speak English,
  Spanish, French, German, Portuguese and Italian: the first of these that
  the browser asks for, or the one chosen in the bar. Both choices are kept
  in the browser, for the landing page and the editor alike, and changing the
  language leaves the project as it is.

Project files are of format 2. Those of format 1, written before tracks
could be added and clips faded, open as they were and are saved in format 2.
Projects saved by the earlier version of SSVE (`.ssve` files) cannot be
opened; the editor says so.

## Languages

Every sentence a person can read is in `internal/i18n`, in two catalogs: `App`
for what the editor says and draws, `Page` for what the pages say. A sentence
is known by its English text, which is what the code writes
(`c.say("Snapping is on.")`, `words("Keyboard shortcuts")`), and each other
language has one table of translations for each catalog. The tests of that
package and of `internal/site` read the code and the pages: a sentence
without a translation in every language fails them, as does a translation
nothing asks for, or one whose `%s` and `{0}` do not match the English.

The pages are written in English and say in their markup what is to be said
(`data-t`, `data-ta`); `lang.js`, which the build fills with the `Page`
tables, says it in the visitor's language before the page is shown. The
editor takes the language from the page as it starts and whenever it changes.

## Known limits

- Export steps through each `<video>` frame by frame instead of decoding with
  `VideoDecoder`, so a film of long videos takes about as long as it plays,
  and it slows down in a background tab.
- The film is put together in memory before it is saved, and the sound of the
  whole timeline is decoded to be mixed. The editor asks before making a film
  above 2 GiB and leaves the sound out, saying so, when its sources would need
  more than 1 GiB decoded.
- A picture always fills the frame: a higher video track covers the lower
  ones (no picture-in-picture), and a fade is the only transition.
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
