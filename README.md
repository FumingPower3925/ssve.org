<div align="center">
  <img src="docs/assets/logo.svg" width="56" height="56" alt="SSVE logo" />
  <h1>SSVE — Super Simple Video Editor</h1>
  <p><em>Fast multi-track video editing right in your browser — 100% local, zero uploads, no accounts.</em></p>

  <p>
    <a href="https://ssve.org"><img src="https://img.shields.io/badge/Try%20Live-ssve.org-d4902a" alt="Try Live: ssve.org" /></a>
    <a href="https://github.com/FumingPower3925/ssve.org/actions/workflows/ci.yml"><img src="https://github.com/FumingPower3925/ssve.org/actions/workflows/ci.yml/badge.svg" alt="CI status" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL--3.0-blue" alt="License: AGPL-3.0" /></a>
  </p>

  <p>
    <a href="https://ssve.org">Open ssve.org</a> ·
    <a href="#features">Features</a> ·
    <a href="#run-locally">Run Locally</a> ·
    <a href="CONTRIBUTING.md">Contributing</a> ·
    <a href="#license">License</a>
  </p>
</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/editor-dark.png" />
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/editor-light.png" />
  <img alt="SSVE multi-track browser video editor" src="docs/assets/editor-dark.png" width="100%" />
</picture>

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

## Features

<table>
  <tr>
    <td width="42%" valign="middle">
      <h3>Cut, split, and detach audio right on the timeline</h3>
      <p>Switch between <strong>Select</strong> (<code>V</code>), <strong>Blade</strong> (<code>C</code>), and <strong>Snap</strong> (<code>N</code>) for frame-accurate cuts with a live cut-line preview. Right-click any clip or track to split, mute, duplicate, or detach a video's audio onto its own track. Solo a track, set a clip's gain (0–200%) or Normalize it to −1 dBFS, and record a voice-over from your microphone onto an audio track — it all happens in the browser, in the preview and in the exported MP4 alike.</p>
    </td>
    <td width="58%" valign="middle">
      <img src="docs/assets/demos/blade-and-detach.gif" alt="Selecting the Blade tool, splitting a video clip, and detaching its audio onto track A2" width="100%" />
    </td>
  </tr>
  <tr>
    <td width="58%" valign="middle">
      <img src="docs/assets/demos/waveforms-and-fades.gif" alt="Dragging fade-in and fade-out handles directly on a timeline clip with live waveforms and preview scrubbing" width="100%" />
    </td>
    <td width="42%" valign="middle">
      <h3>See every waveform, curve every fade</h3>
      <p>Decoded audio waveforms draw directly inside clips so you can time edits cleanly. Drag top-corner fade handles to shape smooth fade-in and fade-out curves applied identically in live preview and MP4 export.</p>
    </td>
  </tr>
  <tr>
    <td width="42%" valign="middle">
      <h3>Multi-track, 11 languages, zero uploads</h3>
      <p>Stack unlimited video, audio, music, and text tracks with automatic <code>AUDIO</code> / <code>MUSIC</code> detection, one-click Title, Lower third and Caption presets for text (multi-line, aligned, on a pill or accent bar, with fades), dark and light themes, and instant switching across 11 languages. Export H.264 MP4s locally with WebCodecs in Compact, Web or High quality, or keep a PNG snapshot of any frame, the audio mix as a WAV file, or a short looping GIF — <strong>0 bytes ever leave your browser</strong>.</p>
    </td>
    <td width="58%" valign="middle">
      <img src="docs/assets/demos/multitrack-and-languages.gif" alt="Filtering audio and music cards, adding tracks, toggling light and dark themes, and switching languages live" width="100%" />
    </td>
  </tr>
</table>

---

## AI agent access (WebMCP)

In a browser that lets a page offer tools to an AI agent (WebMCP: `document.modelContext` in Chrome behind `--enable-features=WebMCP`, or `window.toolManager` in the newer draft), the editor can be edited live alongside you. It is **off in every new tab**: turn on "AI agent access" in the footer and the editor's tools are offered to the agent, turn it off (or leave the page) and they are taken back at once. Nothing is offered, and the control is not shown, in a browser without WebMCP.

- The agent reads the project (`get_project`, `get_captions`, `get_export_options`) and edits it with tools such as `add_clip`, `split_clip`, `trim_clip`, `set_clip`, `add_text`, `import_subtitles` or `set_format`, all in seconds. Every tool call is one step of your own Undo history; `undo` and `redo` for the agent only reach its own steps, and an optional `ifRevision` refuses an edit made on a project that has since changed.
- It is refused while you drag a clip, record a voice-over or export, and it cannot open, save or delete files, reach the microphone or use the network.
- Exporting and auto-captioning are only ever *asked* of you (`request_export`, `request_auto_caption`): the dialog opens and waits for your click, so nothing is made or downloaded without it.
- `get_frame` (a small JPEG of the frame under the playhead) is a second choice, "Share preview frames", off until you turn it on.

The tools are defined in `internal/agent`; `scripts/smoke.mjs` exercises them in a browser with a stand-in for the API, in both of its shapes.

---

## Run Locally

Requires [Go 1.27.5+](https://go.dev/dl/). No Node, npm, or external backend needed.

```sh
git clone https://github.com/FumingPower3925/ssve.org.git && cd ssve.org
go run ./cmd/build -serve 127.0.0.1:8080   # run locally on http://127.0.0.1:8080
go run ./cmd/build -native=false -out dist # or build static files for self-hosting
```

Host `dist/` on any static server (Cloudflare Pages, Caddy, Nginx, S3) with the headers from [`_headers`](internal/site/assets/_headers). See [CONTRIBUTING.md](CONTRIBUTING.md) for architecture, build targets, tests, and contributor guidelines.

## License

Licensed under the [GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE).
