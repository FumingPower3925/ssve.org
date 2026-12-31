<div align="center">
  <img src="docs/assets/logo.svg" width="56" height="56" alt="SSVE logo" />
  <h1>SSVE — Super Simple Video Editor</h1>
  <p><em>Multi-track video editing right in your browser — 100% local, zero uploads, powered by Go, WebAssembly, WebGL 2, and WebCodecs.</em></p>

  <p>
    <a href="https://github.com/FumingPower3925/ssve.org/actions/workflows/ci.yml"><img src="https://github.com/FumingPower3925/ssve.org/actions/workflows/ci.yml/badge.svg" alt="CI status" /></a>
    <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white" alt="Go 1.27.5" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL--3.0-blue" alt="License: AGPL-3.0" /></a>
    <a href="https://ssve.org"><img src="https://img.shields.io/badge/Live-ssve.org-d4902a" alt="Live App: ssve.org" /></a>
  </p>

  <p>
    <a href="https://ssve.org">Try Live</a> ·
    <a href="#features">Features</a> ·
    <a href="#architecture">Architecture</a> ·
    <a href="#quick-start">Quick Start</a> ·
    <a href="#self-hosting">Self-Hosting</a> ·
    <a href="#contributing">Contributing</a> ·
    <a href="#license">License</a>
  </p>
</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/editor-dark.png" />
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/editor-light.png" />
  <img alt="SSVE multi-track browser video editor" src="docs/assets/editor-dark.png" width="100%" />
</picture>

<p align="center"><sub>Multi-track timeline (<code>Text</code>, <code>V2</code>, <code>V1</code>, <code>A1</code>, <code>Music</code>) with live waveforms, corner fade curves, real-time preview, and audio mixer — running locally in WebAssembly and WebGL 2.</sub></p>

<details>
<summary>Preview the landing page (light &amp; dark)</summary>
<br />
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/landing-dark.png" />
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/landing-light.png" />
  <img alt="SSVE landing page" src="docs/assets/landing-dark.png" width="100%" />
</picture>
</details>

---

## Why SSVE

Most web video editors upload your footage to remote servers, require accounts, or ship heavy JavaScript bundles with third-party trackers. SSVE takes the opposite approach:

- **0 bytes uploaded** — Verifiable in your browser's DevTools Network tab. Media is read locally from disk, decoded and mixed in the browser, and encoded on your own device. Even the Go/WASM core never holds raw media bytes.
- **No accounts, watermarks, or tracking** — No sign-up, no cookies, no analytics, and no telemetry.
- **Zero external CDNs and strict CSP** — Every page, script, and WebAssembly binary is self-hosted and content-hashed. [`_headers`](internal/site/assets/_headers) enforces `default-src 'self'`, `require-trusted-types-for 'script'`, `frame-ancestors 'none'`, and `Referrer-Policy: no-referrer`.
- **Two direct Go dependencies, zero npm packages** — Built strictly on [`maragu.dev/gomponents`](https://maragu.dev/gomponents) and [`github.com/egoist/mygo`](https://github.com/egoist/mygo), with a plain JavaScript browser bridge and no bundler.
- **Deterministic static output** — Compiled with `-trimpath -buildvcs=false`. Rebuilding from the same commit produces byte-for-byte identical files in `dist/`.

## Features

- **Multi-track timeline** — Starts with `Text`, `V1`, `A1`, and `Music`, with arbitrary additional video, audio, and music tracks. Higher video tracks composite over lower ones; all audio tracks and unmuted video sound mix together through the per-track Audio Mixer (0–200% gain and mute).
- **Direct timeline editing** — Tool rail with Selection (`V`), Blade (`C`, with live cut-line preview under the pointer), Snap (`N`), Delete (`Del`), `+ Video`, and `+ Audio`. Right-click any clip to split here, split at playhead, detach audio onto its own track, mute, duplicate, reset fades, or delete; right-click any track header to add, mute, or remove tracks.
- **Live waveforms and fade curves** — Decoded Web Audio waveforms draw across audio, music, and the lower edge of video clips. Drag top-corner fade handles directly on clips (or use Inspector sliders) to fade picture and sound identically in preview and export.
- **Smart media library** — Import via picker, drag-and-drop, paste, or directly from the landing page. Displays decoded video/image thumbnails and audio waveforms with search and kind filters (`All`, `Video`, `Image`, `Audio`), and automatically distinguishes `AUDIO` from `MUSIC` using filename cues or stereo duration (≥ 30 s).
- **Text overlays** — Titles in 3 sizes (`S`, `M`, `L`), 3 vertical positions (`Bottom`, `Center`, `Top`), and 5 colors, with an optional dark backdrop and independent fade-in/fade-out curves.
- **Hardware-accelerated MP4 export** — Renders frames locally and encodes H.264 video with AAC (or Opus fallback) via WebCodecs, muxed into standard ISO-BMFF MP4 by a pure-Go muxer (`internal/mp4mux`). Supports `1080p 16:9`, `720p 16:9`, `Vertical 9:16`, and `Square 1:1` in Standard or High quality, with live progress and cancellation.
- **Portable JSON projects** — Saves edits as compact `project.ssve.json` files (format v2, strictly parsed with `encoding/json/v2` and backwards-compatible with v1). Media files are matched by content hash when relinked, so project files stay small and never embed raw video.
- **Eleven languages** — English, Català, Español, Français, Deutsch, Português, Italiano, 简体中文, 繁體中文, 日本語, and 한국어, auto-detected from browser preferences (`zh-TW`, `zh-HK`, and `zh-MO` get Traditional Chinese; `zh`, `zh-CN`, and `zh-SG` Simplified) with a live switcher that preserves the open project. Text is drawn with the system's own fonts, so no font ships with the site. Test suites verify translation parity across both `App` and `Page` catalogs.

### Keyboard Shortcuts

| Shortcut | Action |
| --- | --- |
| `Space` | Play or pause |
| `←` / `→` | Step one frame back or forward (`Shift` + `←`/`→` jumps 1 second) |
| `Home` / `End` | Jump to the start or end of the timeline |
| `V` | Selection tool (move, trim, fade) |
| `C` | Blade tool (click to cut at pointer) |
| `S` | Split clip at playhead |
| `N` | Toggle edge and playhead snapping |
| `Delete` / `Backspace` | Delete selected clip |
| `Ctrl/⌘ + Z` | Undo |
| `Ctrl/⌘ + Shift + Z` or `Ctrl + Y` | Redo |
| `Esc` | Cancel drag, exit blade, close menu, or deselect |
| `+` / `−` | Zoom timeline in or out (`Ctrl/⌘ + wheel` zooms at pointer) |
| `F` | Fit entire timeline into view |
| `Ctrl/⌘ + S` | Save project (`project.ssve.json`) |
| `?` or `F1` | Open keyboard shortcuts reference |
| `F6` | Move focus between toolbar and editor |

## Architecture

The landing page preloads and compiles the editor WebAssembly module in the background when device and network conditions allow, so opening `/editor/` starts from cache. Everything runs inside the browser sandbox with no backend service.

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

## Quick Start

### Prerequisites

- **Go 1.27.5 or later** — all that is required to build the site or native development binary (no Node, no npm, no `make`).
- **Node 22+** (or Node 20 with `NODEFLAGS=--experimental-websocket`) and a Chromium binary — only required for running WebAssembly unit tests (`mage testWasm`) and the browser smoke suite (`mage smoke`).

### Build & Development (`Mage`)

Targets live in [`magefiles/`](magefiles/magefile.go) as an isolated Go module. Run them with `mage <target>` if installed, or directly through the pinned tool in `magefiles/go.mod`:

```sh
# Build the complete static site into dist/ and serve it on http://127.0.0.1:8080
go tool -modfile=magefiles/go.mod mage serve
```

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

You can also invoke the site builder directly without Mage:

```sh
go run ./cmd/build                        # build site into dist/
go run ./cmd/build -serve 127.0.0.1:8080  # build and serve locally
go run ./cmd/build -site-only             # rebuild pages/scripts only
```

## Self-Hosting

`dist/` is a self-contained folder of static files with no runtime backend.

### Cloudflare Pages

| Setting | Value |
| --- | --- |
| Build command | `go run ./cmd/build -native=false` |
| Build output directory | `dist` |
| Environment variable | `GO_VERSION=1.27.5` |

### Other Static Hosts

Deploy the contents of `dist/` to any static web server (Caddy, Nginx, S3/CloudFront, etc.) and configure it to match [`dist/_headers`](internal/site/assets/_headers):

- Serve `dist/404.html` with HTTP `404` for unknown paths.
- Send `Cache-Control: no-cache` on HTML pages (`/`, `/editor/`, `/404.html`).
- Send `Cache-Control: public, max-age=31536000, immutable` on content-hashed `.wasm`, `.js`, `.css`, `.png`, `.svg`, and `.ico` files (and `Content-Type: application/wasm` for `.wasm`).
- Apply the security headers from [`internal/site/assets/_headers`](internal/site/assets/_headers), especially the Content-Security-Policy with `script-src 'self' 'wasm-unsafe-eval'` and `require-trusted-types-for 'script'`.

## Browser Support & Known Limits

- **Editing** works in any modern desktop browser supporting WebAssembly and WebGL 2 on viewports at least `760px` wide (below `1000px`, the media library stacks above the inspector to preserve preview space).
- **MP4 export** requires the browser's WebCodecs API (`VideoEncoder` H.264 + `AudioEncoder` AAC, falling back to Opus where AAC encoding is unavailable) — supported in current Chrome, Edge, Safari, and Firefox. Browsers without WebCodecs still edit and save projects normally and report the missing encoder clearly.
- **Export speed & memory** — Video frames are stepped through `<video>` elements rather than `VideoDecoder`, so exporting long videos runs roughly near real time and slows down if the tab is backgrounded. Output is assembled in memory before saving: the editor prompts before exceeding 2 GiB and omits mixed audio (with a notice) if decoded audio sources would exceed 1 GiB.
- **Compositing scope** — Clips fill the frame (higher video tracks cover lower ones; no picture-in-picture) and fades are the only transition.

## Contributing

Contributions that preserve SSVE's small footprint, zero-upload guarantee, and readability are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) for the full contributor guide, architectural boundaries, and CI requirements.

- **Bug reports & feature discussions:** Open an issue at [github.com/FumingPower3925/ssve.org/issues](https://github.com/FumingPower3925/ssve.org/issues) with your browser version, reproduction steps, and (when relevant) a `project.ssve.json` file.
- **Security reports:** Please do not post vulnerability details in public issues; use GitHub's private vulnerability reporting on this repository (see [CONTRIBUTING.md](CONTRIBUTING.md#reporting-a-problem)).

## License

SSVE is free software licensed under the [GNU Affero General Public License, version 3 (AGPL-3.0)](https://www.gnu.org/licenses/agpl-3.0.en.html); see [LICENSE](LICENSE). If you host a modified version for others over a network, the AGPL-3.0 requires offering its source code.

Notices for the Go standard library and compiled third-party dependencies are generated during build and served with the site at `/licenses.txt`.
