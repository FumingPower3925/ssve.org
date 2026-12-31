# Contributing to SSVE

Thank you for wanting to help. SSVE is a small project with a narrow aim: a
video editor that runs entirely on the user's device and is simple enough to
be read in an afternoon. Changes that keep it that way are the easiest to
accept.

## Architecture

The landing page preloads and compiles the editor WebAssembly module in the
background when device and network conditions allow, so opening `/editor/`
starts from cache. Everything runs inside the browser sandbox with no backend
service.

```mermaid
flowchart LR
    subgraph Browser["Browser Sandbox (0 bytes uploaded)"]
        Shell["Static HTML Shell<br/>gomponents · internal/site<br/>preloads WASM on /"]
        WASM["Go / WebAssembly Editor<br/>MyGo WebGL 2 UI · internal/editor<br/>Timeline · Project · i18n"]
        Bridge["Plain JS Media Bridge<br/>internal/site/assets/js/bridge.js<br/>HTML5 Video · Web Audio · Canvas"]
        Export["WebCodecs + Pure-Go MP4 Muxer<br/>H.264 + AAC/Opus<br/>internal/export · internal/mp4mux"]
        File["Local ssve-export.mp4<br/>& project.ssve.json"]

        Shell -->|"loads hashed assets"| WASM
        WASM <-->|"typed host calls<br/>no media bytes in Go"| Bridge
        Bridge -->|"encoded chunks"| Export
        Export -->|"downloads locally"| File
    end
```

### Repository Layout

```text
cmd/
  build/             builds dist/ (WASM, hashed assets, icons, licenses.txt) and serves locally
  editor/            wires the editor controller, MyGo UI, and web/desktop host
internal/
  editor/            editing state, pointer/blade tools, context menus, media library, text styles
    ui/              MyGo WebGL 2 interface, panels, timeline painting, layout tests
  timeline/          pure-Go timeline model: tracks, clips, fades, undo/redo, frame composition
  mp4mux/            pure-Go ISO-BMFF MP4 muxer (H.264 + AAC/Opus; never holds media payloads)
  export/            export planning, frame schedule, and muxer chunk sizing
  project/           strict JSON project serialization (encoding/json/v2) with v1 -> v2 upgrade
  i18n/              complete App & Page string catalogs in eleven languages
  palette/           shared light/dark color system (tested to >= 4.5:1 text contrast)
  platform/          browser (web) and native (desktop) host adapters
  site/              gomponents pages, inline CSS/SVG art, icons, dev server, and static assets/
magefiles/           standalone Mage task module (keeps site go.mod at 2 direct dependencies)
scripts/
  smoke.mjs          dependency-free headless Chromium end-to-end verification suite
```

## Build & Development (`Mage`)

Targets live in [`magefiles/`](magefiles/magefile.go) as an isolated Go module.
Run them with `mage <target>` if installed, or directly through the pinned tool
in `magefiles/go.mod`:

| Command (`go tool -modfile=magefiles/go.mod mage ...`) | Description |
| --- | --- |
| `mage -l` | List all available targets |
| `mage build` *(default)* | Compile `cmd/editor` to WASM and build the complete site into `dist/` |
| `mage site` | Rebuild HTML pages and scripts around the existing WASM binary in `dist/` |
| `mage serve` | Build `dist/` and serve it on `127.0.0.1:8080` with production `_headers` |
| `mage native` | Build the desktop development binary as `bin/ssve-editor` (UI/timeline only; no media engine) |
| `mage wasm` | Compile the browser editor binary alone as `bin/ssve.wasm` |
| `mage check` | Run `fmt`, `fix`, `vet`, `test` (`-race`), and `testWasm` in sequence |
| `mage lint` | Run `golangci-lint` v2.16.0 natively, for `js/wasm`, and on `magefiles/` |
| `mage fuzz` | Run `FuzzLoad`, `FuzzCommandsKeepInvariants`, and `FuzzMux` (`FUZZTIME=15s` default) |
| `CHROME=/path/to/chrome mage smoke` | Build into a temp directory and run the full browser suite (`scripts/smoke.mjs`) |
| `mage clean` | Remove `dist/` and `bin/` |

## What a change needs

1. **Go 1.27.5 or later**, and nothing else to build. The browser check also
   needs Node 22 (or Node 20 with `--experimental-websocket`) and a Chromium.
2. **All checks pass.** CI runs every one of them on a pull request:

   ```sh
   gofmt -l .                      # prints nothing
   go fix -diff ./...              # prints nothing
   go vet ./... && GOOS=js GOARCH=wasm go vet -tags mygo_noinspector ./...
   go mod tidy -diff               # prints nothing
   go -C magefiles mod tidy -diff  # prints nothing
   go test -race -count=1 ./...
   PATH="$PATH:$(go env GOROOT)/lib/wasm" GOOS=js GOARCH=wasm go test -count=1 ./internal/...
   golangci-lint run ./...         # v2.16.0 (native, js/wasm, and magefiles/)
   go run ./cmd/build -native=false -out dist
   node scripts/smoke.mjs dist /path/to/chrome
   ```

   The same, with [Mage](https://magefile.org): `mage check`, `mage lint`
   and `CHROME=/path/to/chrome mage smoke`. Without `mage` installed,
   `go tool -modfile=magefiles/go.mod mage <target>` runs any target with
   the Mage that `magefiles/go.mod` pins; `mage -l` lists them.

3. **Tests for what changed.** The model, the project files and the muxer are
   pure Go and tested as such, with fuzz tests for everything that reads
   bytes it did not write. The interface is tested in a window without a
   browser (`internal/editor/ui`). What only a browser can show (preview,
   sound, export, the pages and their headers) is covered by
   `scripts/smoke.mjs`, which works the editor with the pointer and the keys.

## Ground rules

- **No uploads, no third parties.** The site makes no request to any other
  origin and its Content-Security-Policy forbids it. No analytics, no fonts
  or scripts from elsewhere, no telemetry.
- **Two direct Go dependencies** (`maragu.dev/gomponents` and
  `github.com/egoist/mygo`) and **no npm packages**. A change that needs a new
  dependency should say why the standard library is not enough.
- **Where code belongs** is shown in the repository layout above. In short:
  the model knows nothing of the interface, the interface nothing of the
  browser, and the JavaScript holds only what must be done with the browser's
  own media APIs. The Go program never holds media bytes.
- **Project files stay readable.** A member added to the format of
  `internal/project` is optional and left out of the file at its zero value,
  so that files written before it open as they did and are written as they
  were, with a test that says so. Any other change to the format needs a new
  version number and a test that files of the version before it are still
  opened, or refused with a message a user can act on.
- **Eleven languages.** English, Català, Español, Français, Deutsch, Português,
  Italiano, 简体中文, 繁體中文, 日本語, and 한국어. A sentence a person can read
  is written in English where it is said and has its translation in every
  language of `internal/i18n` in the same change; the tests fail otherwise.
  What the editor draws must fit in each of them: the tests of
  `internal/editor/ui` measure it.
- **One look.** The colours, corner radii and font size of the pages and of
  the editor come from `internal/palette`, in light and in dark; its test
  holds every pair of text and background to a contrast of at least 4.5:1.
- **Accessibility is part of done.** The pages must work with a keyboard and
  a screen reader; controls are real HTML elements with visible names.

## Reporting a problem

Open an issue at <https://github.com/FumingPower3925/ssve.org/issues> with
the browser and its version, what you did and what happened. A project file
that shows the problem helps a great deal; it holds the names of your media
files but none of their content.

For a security problem, please do not post the details in a public issue. Use
GitHub's private vulnerability reporting on the repository where it is
offered, or open an issue that only asks for a private way to send them.

## Licence

SSVE is under the GNU Affero General Public License, version 3. By
contributing you agree that your contribution is under the same licence.
