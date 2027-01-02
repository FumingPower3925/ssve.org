// The built site in a real browser, end to end. No dependencies:
//
//   node scripts/smoke.mjs <dist> <chrome>
//
// <dist> is a site built by "go run ./cmd/build"; <chrome> is a Chromium,
// Chrome or chrome-headless-shell binary. It needs Node 22 or later (Node 20
// with --experimental-websocket).
//
// The site is served on this machine as its host serves it, with the headers
// of its _headers file, so the real Content-Security-Policy is in force.
// Then, in the browser:
//
//   1. a page that does not exist answers 404; the pages and the files they
//      load carry the headers they should;
//   2. the editor starts, and its loading notice goes away;
//   3. the streamlined landing page loads its recorded editor GIFs, theme and
//      language controls work, and its hero CTA opens the editor with the
//      chosen look preserved;
//   4. the keys of the editor do what the list of shortcuts says; a film of
//      pictures is exported, then that film and a sound file are exported
//      together: the result plays, shows the right pictures and has a
//      sound track that is heard;
//   5. the project is saved and, in a new page, opened again: the preview
//      stays, the media is found again without a second copy of any clip,
//      and the film is exported once more;
//   6. calls the editor cannot make sense of are refused, and it lives on;
//   7. a project with a clip on each of the four tracks, one of them a text
//      on a backdrop, is opened and exported as a square film in the high
//      quality: the text and its backdrop are in the picture, the music is
//      heard as loud as its track says, and the project is saved as it was
//      opened;
//   8. a project file of the first format opens, with its titles on top,
//      and is saved in the format of today;
//   9. a film is cut by hand, with the pointer and the keys, as its user
//      does: the media list shows a picture and a waveform of each file,
//      filters and searches them, and tells music from a voice; the blade
//      cuts where it is clicked, and at the playhead when edges snap; the
//      menus of a right click split, duplicate, mute and delete clips, set
//      the sound of a video apart and add, mute and delete tracks; fades
//      are drawn out by their handles; a picture on a second video track
//      shows over the first; while the playhead is dragged along a playing
//      film nothing sounds, the picture follows, and the sound is back when
//      it is let go; and the film that is exported has the fades, the
//      picture over the other and the sound of each track that is not muted;
//  10. another language chosen in the editor is spoken at once, by the page
//      and by the editor, with the project untouched; it is the language of
//      the landing page too, and with no choice made the pages speak the
//      language of the browser, Catalan, Chinese (Simplified and
//      Traditional), Japanese and Korean among them;
//  11. canvas aspect ratio presets (4:5 portrait, 9:16 vertical) and clip
//      transform controls (Fit/Fill, Rotate 90°, Flip H, Flip V, Reset)
//      render identically in live preview and WebCodecs MP4 export;
//  12. a text is made a lower third, and another a title, in the inspector:
//      its preset, its multi-line words, its place and its backdrop are
//      changed and undone; the words are drawn, on their backdrop, where the
//      look says (at the bottom left of a wide film, inside the margins of a
//      vertical one) and as much as the fades let through, in the preview and
//      in the film that is exported alike; a text is added from the right
//      click on the text track; a text has no transform in the inspector;
//  13. clip speed control (2x) and Freeze frame at the playhead: 2x halves
//      duration, advances video frames and resamples audio twice as fast in
//      both live preview and WebCodecs MP4 export, and splits cleanly with
//      the Blade; Freeze frame inserts a 2.0s frozen segment holding the
//      exact frozen pixel color across its full duration in preview and
//      exported MP4, and reverses atomically with Undo;
//  14. transitions between adjacent clips of a video track: a cross-dissolve
//      between a red and a blue picture blends them half and half at the cut,
//      and a dip to black is black at the cut, with a half-red picture before
//      it and a half-blue one after; a video that ends on blue dissolves into
//      a red picture the same way; the inspector's TRANSITION section and the
//      menu of the clip set and take them off, and undo and redo bring them
//      back; the preview and the film that is exported show the same blends;
//  15. local autosave and session recovery (IndexedDB): editing a project
//      triggers debounced autosave and updates the footer indicator; reloading
//      surfaces the recovery banner; Restore session restores clips, text,
//      aspect ratio, transforms, speed, transitions and cached media (and
//      exports cleanly), and prompts relink when media is uncached; Clear
//      local autosave and Discard wipe IndexedDB cleanly; corrupted JSON in
//      IndexedDB is handled without crashing and cleared automatically;
//  16. audio: a track soloed, from the mark in its header or the S of the
//      mixer, leaves only its sound in the preview and in the film that is
//      exported; a clip's gain (its slider, and Normalize, which measures the
//      peak of its decoded sound) raises the sound of the film measurably,
//      and undo and redo bring it back; a voice-over recorded from a
//      (synthetic) microphone becomes a voiceover-N.wav asset with a waveform
//      and a clip on A1 at the playhead, is heard in the film that is
//      exported, and lets go of the microphone; a microphone that is refused
//      is told in words, and the editor lives on;
//  17. subtitles and captions: importing valid .srt and .vtt files creates
//      timed caption clips at exact timestamps in one atomic undo step;
//      editing a caption updates the preview and exported MP4 when Burn in
//      captions is ON, and hides captions from the exported MP4 when OFF;
//      exporting .srt and .vtt produces valid subtitle files matching the
//      edited cues; importing malformed .srt and .vtt files surfaces clear
//      localized errors without corrupting the timeline;
//  18. export formats: the quality presets (Compact, Web, High) show their
//      bitrate for the size of film chosen and hand it to the encoder; a
//      snapshot saves the frame under the playhead as a PNG of the film's size
//      that matches the preview (and says so when the film is empty); the
//      sound alone is saved as a 16-bit WAV file of the mix (and refused, in
//      words, where every track with sound is muted); an animated GIF of the
//      film is 480 wide, 10 frames a second, loops and shows the film's
//      pictures in time, and a film over 30 seconds is refused as one;
//  19. per-clip color adjustments (Saturation 0% grayscale) and Picture-in-
//      Picture overlays (Bottom-Right V2 green over V1 blue): render identically
//      in live preview and exported MP4, and Undo/Reset cleanly restore full
//      frame and neutral color;
//  20. the dedicated Captions track, + Text stacking (T1 and T2), the fast cue
//      editor, captions burned in or left out alone, and a project of the
//      second format that keeps its caption on the Text track;
//  21. Auto-caption, opt-in and on the device: the real recognizer (tinyasr)
//      starts in its own worker under the real policy and Trusted Types, and
//      refuses a file that is no model in its own words; with a stand-in for
//      what it hears, every language of the site (Catalan, with the pack of
//      Softcatalà, among them) is offered and none is said to be unavailable, a
//      film with nothing
//      or with no sound is refused, a model is downloaded only on a click
//      (cancelled, refused when it is not the published file, kept when it is
//      in a database of its own), the sound is mixed at 16 kHz in mono, the
//      words become captions on the Captions track in one undo step, and
//      Delete leaves no model behind; the dialog fits 1280x720 and 1440x900,
//      dark and light;
//  22. AI agent access (WebMCP), in a browser with a stand-in for the API (as
//      the browser offers it, and in the shape of the draft that replaces it):
//      with no API the control is not there; with it, it is off in a new tab,
//      and no tool is on offer until it is turned on; then the whole catalog
//      is, as the editor lists it, and tools read and change the project in
//      steps the user's Undo takes back one by one (and the agent's own,
//      only its own); a stale revision, a change made by the user and a
//      picture of the film that was not allowed are refused as answers; an
//      export and an auto-caption are only asked of the user, in their
//      dialogs, with not one request to Hugging Face; turning it off, leaving
//      the page or the editor dying takes every tool back;
//  23. the layout of the editor: the overview strip above the timeline pans
//      it with a press or a drag of its bracket and zooms it with a drag of
//      an edge; the rail on the left (Media, Titles, Captions, Audio) and the
//      tabs on the right (Clip, Captions, Mix) change what they hold; the
//      guides are drawn over the preview on request; the shapes of the
//      header set the size of the film.
//  24. Auto-detect, the language of the speech found on the device: the dialog
//      starts with it, says truly what it downloads (the language detector and
//      the voice detector, 5.5 MB, or the first alone where the second is
//      kept), keeps them only when they are the published files, and refuses
//      (with nothing else downloaded) a film with no sound, sound with no
//      speech, a detector that is unsure and a language with no pack; a
//      language it is sure of has its pack downloaded in the same run (Catalan,
//      Chinese in the script the page resolves), the captions are made in one
//      undo step, Cancel and Escape stop either phase and keep nothing half
//      done, an agent that names a language has it offered, and Delete leaves
//      no model behind; the dialog fits the window in both looks.
//
// Any error on a page fails the check: an exception, console.error, a failed
// or refused request, a crash of the Go program.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';

/* ---------- arguments ---------- */

const usage = 'usage: node scripts/smoke.mjs <dist> <chrome>';
if (process.argv.length !== 4) { console.error(usage); process.exit(2); }
const dist = path.resolve(process.argv[2]);
const chrome = path.resolve(process.argv[3]);
for (const need of ['index.html', '_headers', '404.html', path.join('editor', 'index.html')]) {
  if (!fs.existsSync(path.join(dist, need))) { console.error(`${dist} is not a built site: no ${need}\n${usage}`); process.exit(2); }
}
if (!fs.existsSync(chrome) || !fs.statSync(chrome).isFile()) { console.error(`${chrome} is not a browser binary\n${usage}`); process.exit(2); }
if (typeof WebSocket === 'undefined') { console.error('this Node has no WebSocket: use Node 22 or later, or run Node 20 with --experimental-websocket'); process.exit(2); }

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const problems = []; // what went wrong on a page
const failures = []; // what a check found
const results = {};
const check = (ok, what) => { if (!ok) failures.push(what); return ok; };

/* ---------- the site, served as its host serves it ---------- */

const types = {
  '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.wasm': 'application/wasm',
  '.json': 'application/json', '.webmanifest': 'application/manifest+json', '.txt': 'text/plain; charset=utf-8', '.xml': 'application/xml',
  '.svg': 'image/svg+xml', '.png': 'image/png', '.gif': 'image/gif', '.ico': 'image/x-icon',
};

// The rules of _headers, as Cloudflare Pages reads them: "*" is anything,
// ":name" one part of a path; every rule that matches adds its headers, and
// a header named twice is sent with both values.
const rules = [];
for (const line of fs.readFileSync(path.join(dist, '_headers'), 'utf8').split('\n')) {
  const text = line.trim();
  if (!text || text.startsWith('#')) continue;
  if (!/^\s/.test(line)) {
    const absolute = text.startsWith('https://');
    const re = text.replace(/[.+?^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '.*').replace(/:[A-Za-z]\w*/g, '[^/]+');
    rules.push({ absolute, re: new RegExp('^' + re + '$'), set: [], unset: [] });
  } else if (text.startsWith('!')) rules.at(-1).unset.push(text.slice(1).trim().toLowerCase());
  else rules.at(-1).set.push([text.slice(0, text.indexOf(':')).trim().toLowerCase(), text.slice(text.indexOf(':') + 1).trim()]);
}
function headersFor(host, urlPath, own) {
  const out = { ...own }, named = new Set();
  for (const r of rules) {
    if (!r.re.test(r.absolute ? 'https://' + host + urlPath : urlPath)) continue;
    for (const name of r.unset) delete out[name];
    for (const [name, value] of r.set) {
      out[name] = named.has(name) && out[name] ? out[name] + ', ' + value : value;
      named.add(name);
    }
  }
  return out;
}

// What a check puts in place of a file of the site, for one part of the
// check only: {type, body}. It is served with the headers of the file it
// stands for, so the policy that holds for it is the real one, and never
// kept by the browser.
const overrides = new Map();
const asrLog = []; // what the stand-in for the speech worker reports of the sound it was given
let lidScript = {}; // what the stand-in for the language detector answers

const server = http.createServer((req, res) => {
  let urlPath;
  try { urlPath = decodeURIComponent(new URL(req.url, 'http://localhost').pathname); } catch { urlPath = '/\0'; }
  if (urlPath === '/__asr-log') {
    asrLog.push(Object.fromEntries(new URL(req.url, 'http://localhost').searchParams));
    res.writeHead(204, { 'cache-control': 'no-store' });
    res.end();
    return;
  }
  if (urlPath === '/__lid-script') {
    res.writeHead(200, { 'content-type': 'application/json', 'cache-control': 'no-store' });
    res.end(JSON.stringify(lidScript));
    return;
  }
  if (overrides.has(urlPath)) {
    const { type, body } = overrides.get(urlPath), data = Buffer.from(body);
    const own = { 'content-type': type, 'content-length': String(data.length) };
    res.writeHead(200, { ...headersFor(req.headers.host || '', urlPath, own), 'cache-control': 'no-store' });
    res.end(req.method === 'HEAD' ? undefined : data);
    return;
  }
  let file = path.join(dist, urlPath.endsWith('/') ? urlPath + 'index.html' : urlPath);
  let status = 200;
  // Only files inside the site, and never its list of headers.
  const inside = file === dist || file.startsWith(dist + path.sep);
  if (!inside || urlPath.includes('\0') || path.basename(file) === '_headers' || !fs.existsSync(file) || !fs.statSync(file).isFile()) {
    file = path.join(dist, '404.html');
    status = 404;
  }
  const body = fs.readFileSync(file);
  const own = { 'content-type': types[path.extname(file)] || 'application/octet-stream', 'content-length': String(body.length) };
  res.writeHead(status, headersFor(req.headers.host || '', urlPath, own));
  res.end(req.method === 'HEAD' ? undefined : body);
});

/* ---------- the browser, driven over its debugging protocol ---------- */

let proc = null, ws = null, profile = '', downloads = '';
let nextId = 0;
const pending = new Map(); // id -> [resolve, reject]
const downloaded = new Map(); // guid -> {name, state}
const consoleLines = [];
const dialogs = [];
let session = '';

function send(method, params = {}, sessionId = session) {
  return new Promise((resolve, reject) => {
    const id = ++nextId;
    pending.set(id, [resolve, reject]);
    ws.send(JSON.stringify(sessionId ? { id, method, params, sessionId } : { id, method, params }));
  });
}
const browser = (method, params) => send(method, params, '');

function onMessage(msg) {
  const d = JSON.parse(msg.data);
  if (d.id) {
    const p = pending.get(d.id);
    pending.delete(d.id);
    if (p) { if (d.error) p[1](new Error(`${d.error.message} (${d.error.code})`)); else p[0](d.result); }
    return;
  }
  const p = d.params || {};
  switch (d.method) {
    case 'Runtime.exceptionThrown':
      problems.push('exception: ' + (p.exceptionDetails.exception?.description || p.exceptionDetails.text));
      break;
    case 'Runtime.consoleAPICalled': {
      const text = p.args.map((a) => a.value ?? a.description ?? '').join(' ');
      consoleLines.push(p.type + ': ' + text);
      if (p.type === 'error' || p.type === 'assert') problems.push('console.' + p.type + ': ' + text);
      // The Go program writes to the console; so does its crash.
      if (/^(panic: |fatal error: |goroutine \d+ \[|exit code: )/m.test(text)) problems.push('the Go program crashed: ' + text.split('\n')[0]);
      break;
    }
    case 'Log.entryAdded':
      if (p.entry.level === 'error') problems.push('browser: ' + p.entry.text + (p.entry.url ? ' (' + p.entry.url + ')' : ''));
      break;
    case 'Network.loadingFailed':
      if (!p.canceled) problems.push('request failed: ' + p.errorText + (p.blockedReason ? ' (' + p.blockedReason + ')' : ''));
      break;
    case 'Network.responseReceived':
      if (p.response.status >= 400 && !p.response.url.endsWith('/nope')) problems.push('HTTP ' + p.response.status + ' for ' + p.response.url);
      break;
    case 'Page.javascriptDialogOpening':
      // Leaving a changed project asks "leave?": yes. Other questions are kept, to be checked.
      if (p.type !== 'beforeunload') dialogs.push(p.type + ': ' + p.message);
      send('Page.handleJavaScriptDialog', { accept: true }).catch(() => {});
      break;
    case 'Fetch.requestPaused':
      paused(p);
      break;
    case 'Browser.downloadWillBegin':
      downloaded.set(p.guid, { name: p.suggestedFilename, state: 'inProgress' });
      break;
    case 'Browser.downloadProgress':
      if (downloaded.has(p.guid)) downloaded.get(p.guid).state = p.state;
      break;
  }
}

// What is done with a request the browser holds back (the Fetch domain,
// enabled where a check must not reach the network): nothing gets out.
let paused = (p) => { send('Fetch.failRequest', { requestId: p.requestId, errorReason: 'Failed' }).catch(() => {}); };

// ev runs an expression in the page and returns its value.
async function ev(expression, userGesture = false) {
  const r = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true, userGesture });
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
  return r.result.value;
}

// until waits for an expression to be true in the page. While a page loads
// there is no page to ask: that is not yet a no.
async function until(expression, ms, what) {
  const end = Date.now() + ms;
  let last = null;
  while (Date.now() < end) {
    try { if (await ev(expression)) return; } catch (e) { last = e; }
    await sleep(100);
  }
  // What the page shows at that moment says most about why.
  const seen = await ev(`JSON.stringify({ status: document.getElementById('status')?.textContent, preview: ${inPage.pixel}, state: window.SSVEGo ? SSVEGo.state().value : null })`).catch(() => '');
  throw new Error('waited ' + ms / 1000 + ' s for ' + what + (last ? ' (' + last.message.split('\n')[0] + ')' : '') + (seen ? '; the page: ' + seen : ''));
}

async function navigate(url) {
  await send('Page.navigate', { url });
  await until(`document.readyState === 'complete' && location.href === ${JSON.stringify(url)}`, 30000, url);
}

// setFiles gives files on this machine to a file input, as a user choosing them.
async function setFiles(selector, files) {
  const { root } = await send('DOM.getDocument', { depth: 0 });
  const { nodeId } = await send('DOM.querySelector', { nodeId: root.nodeId, selector });
  if (!nodeId) throw new Error('no ' + selector);
  await send('DOM.setFileInputFiles', { files, nodeId });
}

// download waits for the next file the page saves, and returns where it is.
async function download(after, name, ms) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    for (const [guid, d] of downloaded) {
      if (after.has(guid)) continue;
      if (d.state === 'canceled') throw new Error('the download of ' + d.name + ' was cancelled');
      if (d.state === 'completed') {
        if (d.name !== name) throw new Error('the page saved ' + d.name + ', not ' + name);
        after.add(guid);
        return path.join(downloads, guid);
      }
    }
    await sleep(100);
  }
  throw new Error('waited ' + ms / 1000 + ' s for the page to save ' + name + '; the status says: ' + (await ev(`document.getElementById('status').textContent`).catch(() => '?')));
}

/* ---------- reading an MP4 ---------- */

// boxes lists the boxes in a part of a file.
function boxes(buf, start = 0, end = buf.length) {
  const out = [];
  for (let at = start; at + 8 <= end;) {
    let size = buf.readUInt32BE(at), head = 8;
    if (size === 1) { size = Number(buf.readBigUInt64BE(at + 8)); head = 16; }
    if (size < head || at + size > end) throw new Error('broken box at ' + at);
    out.push({ type: buf.toString('latin1', at + 4, at + 8), start: at + head, end: at + size });
    at += size;
  }
  return out;
}
const child = (buf, box, ...types) => types.reduce((b, t) => b && boxes(buf, b.start, b.end).find((x) => x.type === t), box);

// describe says what an MP4 file holds: its tracks, their codecs and lengths.
function describe(file) {
  const buf = fs.readFileSync(file);
  const top = boxes(buf);
  const moov = top.find((b) => b.type === 'moov');
  if (top[0]?.type !== 'ftyp' || !moov) throw new Error('not an MP4 file: ' + top.map((b) => b.type).join(' '));
  const tracks = {};
  for (const trak of boxes(buf, moov.start, moov.end).filter((b) => b.type === 'trak')) {
    const mdia = child(buf, trak, 'mdia');
    const handler = buf.toString('latin1', child(buf, mdia, 'hdlr').start + 8, child(buf, mdia, 'hdlr').start + 12);
    const mdhd = child(buf, mdia, 'mdhd'), v1 = buf[mdhd.start] === 1;
    const timescale = buf.readUInt32BE(mdhd.start + (v1 ? 20 : 12));
    const duration = v1 ? Number(buf.readBigUInt64BE(mdhd.start + 24)) : buf.readUInt32BE(mdhd.start + 16);
    const stbl = child(buf, mdia, 'minf', 'stbl'), stsd = child(buf, stbl, 'stsd');
    const entry = boxes(buf, stsd.start + 8, stsd.end)[0];
    const inner = boxes(buf, entry.start + (handler === 'vide' ? 78 : 28), entry.end).map((b) => b.type);
    tracks[handler] = { codec: entry.type, inner, seconds: duration / timescale, samples: buf.readUInt32BE(child(buf, stbl, 'stsz').start + 8), edited: !!child(buf, trak, 'edts', 'elst') };
  }
  return { bytes: buf.length, order: top.map((b) => b.type), tracks };
}

/* ---------- writing a sound file ---------- */

// wave writes a sound file that holds one steady tone: so many seconds of
// a pitch, 16 bits to the sample, on one channel or two.
function wave(file, { seconds, hertz, channels = 1, rate = 48000, level = 12000 }) {
  const n = Math.round(seconds * rate), size = 2 * channels * n, wav = Buffer.alloc(44 + size);
  wav.write('RIFF', 0); wav.writeUInt32LE(36 + size, 4); wav.write('WAVEfmt ', 8); wav.writeUInt32LE(16, 16); wav.writeUInt16LE(1, 20); wav.writeUInt16LE(channels, 22);
  wav.writeUInt32LE(rate, 24); wav.writeUInt32LE(2 * channels * rate, 28); wav.writeUInt16LE(2 * channels, 32); wav.writeUInt16LE(16, 34); wav.write('data', 36); wav.writeUInt32LE(size, 40);
  for (let i = 0; i < n; i++) {
    const v = Math.round(level * Math.sin((2 * Math.PI * hertz * i) / rate));
    for (let c = 0; c < channels; c++) wav.writeInt16LE(v, 44 + 2 * (i * channels + c));
  }
  fs.writeFileSync(file, wav);
  return file;
}

/* ---------- what runs in the page ---------- */

// The page's side of the checks. These are sent as text, so they use
// nothing of this file.
const inPage = {
  // state is the editor's own account of itself.
  state: `(() => { const r = SSVEGo.state(); if (r.error) throw new Error(r.error); return r.value; })()`,
  status: `document.getElementById('status').textContent`,
  // png makes a picture of one color, as a file.
  png: `(async (name, color) => {
    const c = document.createElement('canvas'); c.width = 640; c.height = 360;
    const x = c.getContext('2d'); x.fillStyle = color; x.fillRect(0, 0, 640, 360);
    return new File([await new Promise((r) => c.toBlob(r, 'image/png'))], name, { type: 'image/png' });
  })`,
  // choose gives files to a file input of the page, as a user choosing them.
  choose: `((id, files) => {
    const dt = new DataTransfer(); for (const f of files) dt.items.add(f);
    const input = document.getElementById(id); input.files = dt.files; input.dispatchEvent(new Event('change', { bubbles: true }));
  })`,
  // pixel is the color in the middle of the preview.
  pixel: `(() => {
    const c = document.getElementById('preview');
    if (!c || getComputedStyle(c).display === 'none' || !c.width) return null;
    return Array.from(c.getContext('2d').getImageData(c.width >> 1, c.height >> 1, 1, 1).data.slice(0, 3));
  })()`,
  // seen is what the preview shows of the film: the colors at some spots of
  // it (each as fractions of its width and height), and how much of the
  // preview is of about the color like.
  seen: `((spots, like) => {
    const c = document.getElementById('preview');
    if (!c || getComputedStyle(c).display === 'none' || !c.width) return null;
    const s = SSVEGo.state().value, k = Math.min(c.width / s.width, c.height / s.height), x0 = (c.width - s.width * k) / 2, y0 = (c.height - s.height * k) / 2;
    const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
    const at = (fx, fy) => { const i = 4 * (Math.floor(y0 + fy * s.height * k) * c.width + Math.floor(x0 + fx * s.width * k)); return [d[i], d[i + 1], d[i + 2]]; };
    let n = 0;
    for (let i = 0; i < d.length; i += 4) if (Math.abs(d[i] - like[0]) <= 60 && Math.abs(d[i + 1] - like[1]) <= 60 && Math.abs(d[i + 2] - like[2]) <= 60) n++;
    return { shape: c.width / c.height, spots: spots.map(([fx, fy]) => at(fx, fy)), like: n / (d.length / 4) };
  })`,
  // boxes is where the words and their backdrop are in the preview of
  // a film: the smallest rectangle (as fractions of the film's width and
  // height) that holds the pixels lighter than light, and the one that holds
  // those darker than dark, or null if there are none of either.
  boxes: `((light, dark) => {
    const c = document.getElementById('preview');
    if (!c || getComputedStyle(c).display === 'none' || !c.width) return null;
    const s = SSVEGo.state().value, k = Math.min(c.width / s.width, c.height / s.height), x0 = (c.width - s.width * k) / 2, y0 = (c.height - s.height * k) / 2;
    const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
    const bright = { x0: 2, y0: 2, x1: -1, y1: -1, n: 0 }, shade = { x0: 2, y0: 2, x1: -1, y1: -1, n: 0 };
    const grow = (b, x, y) => { b.x0 = Math.min(b.x0, x); b.y0 = Math.min(b.y0, y); b.x1 = Math.max(b.x1, x); b.y1 = Math.max(b.y1, y); b.n++; };
    for (let y = Math.ceil(y0) + 1; y < y0 + s.height * k - 1; y++) for (let x = Math.ceil(x0) + 1; x < x0 + s.width * k - 1; x++) {
      const i = 4 * (y * c.width + x), l = (d[i] + d[i + 1] + d[i + 2]) / 3, fx = (x - x0) / (s.width * k), fy = (y - y0) / (s.height * k);
      if (l >= light) grow(bright, fx, fy); else if (l <= dark) grow(shade, fx, fy);
    }
    return { bright: bright.n ? bright : null, shade: shade.n ? shade : null };
  })`,
  // filmBoxes is boxes for a film file given to the input #smoke-film: at
  // each of some times, and with the colors at some spots of the picture.
  filmBoxes: `(async (times, spots, light, dark) => {
    const file = document.getElementById('smoke-film').files[0];
    const v = document.createElement('video'); v.muted = true; v.preload = 'auto';
    v.src = URL.createObjectURL(file);
    await new Promise((res, rej) => { v.onloadeddata = res; v.onerror = () => rej(new Error('the film does not play: ' + (v.error && v.error.message))); setTimeout(() => rej(new Error('the film did not load')), 20000); });
    const W = 400, H = Math.round((W * v.videoHeight) / v.videoWidth), out = [];
    const c = document.createElement('canvas'); c.width = W; c.height = H; const x = c.getContext('2d', { willReadFrequently: true });
    for (const t of times) {
      await new Promise((res, rej) => { v.onseeked = res; setTimeout(() => rej(new Error('the film did not seek to ' + t)), 20000); v.currentTime = t; });
      await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
      x.drawImage(v, 0, 0, W, H);
      const d = x.getImageData(0, 0, W, H).data;
      const bright = { x0: 2, y0: 2, x1: -1, y1: -1, n: 0 }, shade = { x0: 2, y0: 2, x1: -1, y1: -1, n: 0 };
      const grow = (b, fx, fy) => { b.x0 = Math.min(b.x0, fx); b.y0 = Math.min(b.y0, fy); b.x1 = Math.max(b.x1, fx); b.y1 = Math.max(b.y1, fy); b.n++; };
      for (let yy = 1; yy < H - 1; yy++) for (let xx = 1; xx < W - 1; xx++) {
        const i = 4 * (yy * W + xx), l = (d[i] + d[i + 1] + d[i + 2]) / 3;
        if (l >= light) grow(bright, xx / W, yy / H); else if (l <= dark) grow(shade, xx / W, yy / H);
      }
      const at = (fx, fy) => { const i = 4 * (Math.min(H - 1, Math.floor(fy * H)) * W + Math.min(W - 1, Math.floor(fx * W))); return [d[i], d[i + 1], d[i + 2]]; };
      out.push({ bright: bright.n ? bright : null, shade: shade.n ? shade : null, spots: spots.map(([fx, fy]) => at(fx, fy)) });
    }
    return out;
  })`,
  // watch plays a film file given to the input #smoke-film: the color in
  // its middle at some times, at other spots of the picture if asked (each
  // as fractions of its width and height) and how much of the picture is
  // of about the color like; how loud its sound is in the first seconds
  // and later; and, for each of the tones asked about (a pitch in hertz,
  // and the seconds a stretch of the film starts and ends at), how loud a
  // tone of that pitch is in that stretch, 1 being as loud as a sound gets.
  watch: `(async (times, spots, like, tones) => {
    const file = document.getElementById('smoke-film').files[0];
    const v = document.createElement('video'); v.muted = true; v.preload = 'auto';
    v.src = URL.createObjectURL(file);
    await new Promise((res, rej) => { v.onloadeddata = res; v.onerror = () => rej(new Error('the film does not play: ' + (v.error && v.error.message))); setTimeout(() => rej(new Error('the film did not load')), 20000); });
    const out = { seconds: v.duration, width: v.videoWidth, height: v.videoHeight, colors: [], spots: [], like: [] };
    const c = document.createElement('canvas'); c.width = 128; c.height = 72; const x = c.getContext('2d', { willReadFrequently: true });
    const at = (fx, fy) => Array.from(x.getImageData(Math.min(127, Math.floor(fx * 128)), Math.min(71, Math.floor(fy * 72)), 1, 1).data.slice(0, 3));
    for (const t of times) {
      await new Promise((res, rej) => { v.onseeked = res; setTimeout(() => rej(new Error('the film did not seek to ' + t)), 20000); v.currentTime = t; });
      await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
      x.drawImage(v, 0, 0, 128, 72);
      out.colors.push(at(0.5, 0.5));
      out.spots.push((spots || []).map(([fx, fy]) => at(fx, fy)));
      if (like) {
        const d = x.getImageData(0, 0, 128, 72).data;
        let n = 0;
        for (let i = 0; i < d.length; i += 4) if (Math.abs(d[i] - like[0]) <= 60 && Math.abs(d[i + 1] - like[1]) <= 60 && Math.abs(d[i + 2] - like[2]) <= 60) n++;
        out.like.push(n / (128 * 72));
      }
    }
    try {
      const ctx = new OfflineAudioContext(2, 1, 48000);
      const sound = await ctx.decodeAudioData(await file.arrayBuffer());
      const data = sound.getChannelData(0), rate = sound.sampleRate;
      const rms = (a, b) => { let s = 0, n = 0; for (let i = Math.floor(a * rate); i < Math.min(data.length, Math.floor(b * rate)); i++) { s += data[i] * data[i]; n++; } return n ? Math.sqrt(s / n) : 0; };
      out.sound = { seconds: sound.duration, early: rms(0.5, 2.5), late: rms(5, 8) };
      // A pitch is picked out of a stretch by Goertzel's sum, which the other pitches leave alone.
      const tone = (hz, a, b) => {
        const from = Math.floor(a * rate), to = Math.min(data.length, Math.floor(b * rate)), k = 2 * Math.cos((2 * Math.PI * hz) / rate);
        let s1 = 0, s2 = 0;
        for (let i = from; i < to; i++) { const s0 = data[i] + k * s1 - s2; s2 = s1; s1 = s0; }
        return to > from ? (2 * Math.sqrt(Math.max(0, s1 * s1 + s2 * s2 - k * s1 * s2))) / (to - from) : 0;
      };
      if (tones) out.sound.tones = tones.map(([hz, a, b]) => tone(hz, a, b));
    } catch (e) { out.sound = { error: String(e && e.message || e) }; }
    URL.revokeObjectURL(v.src);
    return out;
  })`,
};
const state = () => ev(inPage.state);
const click = (selector) => ev(`document.querySelector(${JSON.stringify(selector)}).click()`, true);
const near = (c, want) => Array.isArray(c) && c.every((v, i) => Math.abs(v - want[i]) <= 60);

// press presses a key as a keyboard does, in what has the focus. A key
// that writes a character says which; the others are named. With mods it is
// held with Ctrl (2), Shift (8) or both.
const keys = {
  Escape: [27, 'Escape'], Home: [36, 'Home'], End: [35, 'End'], ArrowLeft: [37, 'ArrowLeft'], ArrowRight: [39, 'ArrowRight'], ArrowUp: [38, 'ArrowUp'], ArrowDown: [40, 'ArrowDown'],
  Delete: [46, 'Delete'], Backspace: [8, 'Backspace'], Enter: [13, 'Enter'], ' ': [32, 'Space'], '?': [191, 'Slash'],
};
async function press(name, mods = 0) {
  const [vk, code] = keys[name] || [name.toUpperCase().charCodeAt(0), 'Key' + name.toUpperCase()];
  const key = mods & 8 && !keys[name] ? name.toUpperCase() : name;
  const text = key.length === 1 && !(mods & 2) ? key : undefined;
  await send('Input.dispatchKeyEvent', { type: text ? 'keyDown' : 'rawKeyDown', key, code, modifiers: mods, windowsVirtualKeyCode: vk, text });
  await send('Input.dispatchKeyEvent', { type: 'keyUp', key, code, modifiers: mods, windowsVirtualKeyCode: vk });
}
const CTRL = 2, SHIFT = 8;
// toEditor gives the keyboard to the editor, as a click in it does.
const toEditor = () => ev(`document.querySelector('#mygo textarea').focus()`);
const inEditor = `document.activeElement === document.querySelector('#mygo textarea')`;
// key presses a key and waits for what it should do: want is asked of the
// editor's account of itself, s.
async function key(name, mods, want, what) {
  await press(name, mods);
  await until(`(() => { const s = ${inPage.state}; return ${want}; })()`, 10000, what);
}

/* ---------- the pointer, and where the editor drew what it is pointed at ---------- */

// mouse does what a mouse does at a place of the page: it moves there
// (with its button held, while something is dragged), or its button goes
// down or up there.
function mouse(type, x, y, { button = 'left', held = false } = {}) {
  const down = button === 'right' ? 2 : 1;
  return send('Input.dispatchMouseEvent', { type, x, y, button, buttons: type === 'mousePressed' || (type === 'mouseMoved' && held) ? down : 0, clickCount: 1, pointerType: 'mouse' });
}
async function clickAt({ x, y }) {
  await mouse('mouseMoved', x, y);
  await mouse('mousePressed', x, y);
  await mouse('mouseReleased', x, y);
}
// dragTo presses at one place and lets go at another, by way of the places between.
async function dragTo(from, to, steps = 12) {
  await mouse('mouseMoved', from.x, from.y);
  await mouse('mousePressed', from.x, from.y);
  for (let i = 1; i <= steps; i++) {
    await mouse('mouseMoved', from.x + ((to.x - from.x) * i) / steps, from.y + ((to.y - from.y) * i) / steps, { held: true });
    await sleep(16);
  }
  await mouse('mouseReleased', to.x, to.y);
}

// The measures of the timeline, as internal/editor/geometry.go has them:
// the column of the lanes' headers, the ruler above the lanes, a lane and
// the gap under it, the mark at the end of a header that mutes its track,
// and where the handle of a fade of no length is: so far inside the end of
// its clip, so far below the top of its lane.
const HEADER = 140, RULER = 28, LANE = 44, LANE_GAP = 4, MUTE = 26, SOLO = 22, FADE_INSET = 15, FADE_TOP = 10;
const SECOND = 1000000; // the editor counts time in microseconds

// drawn is the editor's account of itself, with where the timeline is on
// the page: the editor says where it drew it in its window, which starts
// where its canvas does.
// The editor tells its places with each frame it draws, so after a change
// that moves them (a track more, a media list filtered) the frame that
// shows it is waited for: the timeline is then as tall as its lanes.
async function drawn() {
  const tall = (s) => RULER + s.tracks.length * (LANE + LANE_GAP) + 4;
  await until(`(() => { const s = ${inPage.state}, tl = s.places.timeline; return !!tl && tl.h === ${RULER} + s.tracks.length * ${LANE + LANE_GAP} + 4; })()`, 10000, 'the editor to draw its timeline as tall as its lanes');
  const [s, at] = await Promise.all([state(), ev(`(() => { const r = document.getElementById('mygo').getBoundingClientRect(); return { x: r.x, y: r.y }; })()`)]);
  const tl = s.places.timeline;
  if (!tl || tl.h !== tall(s)) throw new Error('the editor does not say where its timeline is: ' + JSON.stringify(s.places));
  return { s, at, left: at.x + tl.x, top: at.y + tl.y };
}
// named is the middle of a part of the editor that has a name: a button of
// the rail above the timeline, or a part of the media list. A part that was
// just made, as the cards of a list that changed, is waited for.
// reveal brings up the tab of the bin or of the side panel that holds a
// named part of the editor, when another tab is showing: a tab tells the
// places of its parts only while it shows.
const BIN_PARTS = /^(search$|filter-|card:|add:|bin-)/, SIDE_PARTS = /^(format-|transform-|color-|speed-|gain-|transition-|text-|captions-|cue-|solo:|add-)/;
async function reveal(name) {
  const here = () => ev(`${JSON.stringify(name)} in ${inPage.state}.places`);
  const tabs = BIN_PARTS.test(name) ? ['rail-media', 'rail-titles', 'rail-captions', 'rail-audio'] : SIDE_PARTS.test(name) ? ['tab-clip', 'tab-mix', 'tab-captions'] : [];
  for (const tab of tabs) {
    if (await here()) return;
    await until(`${JSON.stringify(tab)} in ${inPage.state}.places`, 10000, 'the editor to draw its tab ' + tab);
    const { s, at } = await drawn(), r = s.places[tab];
    await clickAt({ x: at.x + r.x + r.w / 2, y: at.y + r.y + r.h / 2 });
    await sleep(250);
  }
}
async function named(name) {
  await reveal(name);
  await until(`${JSON.stringify(name)} in ${inPage.state}.places`, 10000, 'the editor to draw what it names ' + name);
  const { s, at } = await drawn(), r = s.places[name];
  if (!r) throw new Error('the editor drew nothing named ' + name + ': ' + Object.keys(s.places).sort().join(' '));
  return { x: at.x + r.x + r.w / 2, y: at.y + r.y + r.h / 2 };
}
const laneOf = (s, track) => {
  const i = s.tracks.findIndex((t) => t.id === track);
  if (i < 0) throw new Error('no track ' + track + ' among ' + s.tracks.map((t) => t.id).join(' '));
  return i;
};
const clipsOn = (s, track) => s.tracks[laneOf(s, track)].clips;
const laid = (s) => s.tracks.map((t) => t.label + (t.muted ? ' (muted)' : '') + ': ' + t.clips.map((c) => c.start + '+' + c.duration + (c.muted ? ' muted' : '') + (c.fadeIn ? ' in ' + c.fadeIn : '') + (c.fadeOut ? ' out ' + c.fadeOut : '')).join(', ')).join(' | ');
// spot is the place of a time on the lane of a track, so far below the top
// of the lane (its middle, if not said); onRuler that of a time on the
// ruler; onHeader the name of a track in the header of its lane, and
// onMute the mark beside it that mutes the track.
async function spot(track, us, dy = LANE / 2) {
  const { s, left, top } = await drawn();
  return { x: left + HEADER + ((us - s.scroll) / SECOND) * s.zoom, y: top + RULER + laneOf(s, track) * (LANE + LANE_GAP) + dy };
}
async function onRuler(us) {
  const { s, left, top } = await drawn();
  return { x: Math.round(left + HEADER + ((us - s.scroll) / SECOND) * s.zoom), y: top + RULER / 2 };
}
// onSolo is the mark in the header of a track that solos it, before the mark
// that mutes it.
async function onSolo(track) {
  const { s, left, top } = await drawn();
  return { x: left + HEADER - MUTE - SOLO / 2, y: top + RULER + laneOf(s, track) * (LANE + LANE_GAP) + LANE / 2 };
}
// rectOf is where a part of the editor that has a name is, as a rectangle of the page.
async function rectOf(name) {
  await named(name);
  const { s, at } = await drawn(), r = s.places[name];
  return { x: at.x + r.x, y: at.y + r.y, w: r.w, h: r.h };
}
async function onHeader(track, mark = false) {
  const { s, left, top } = await drawn();
  return { x: left + (mark ? HEADER - MUTE / 2 : 36), y: top + RULER + laneOf(s, track) * (LANE + LANE_GAP) + LANE / 2 };
}
// timeAt is the time the editor reads at a place of the timeline (as
// Geometry.T does: the zoom is a float32, and the time a whole number of
// microseconds), and span the length of time so many pixels cover.
async function timeAt(x) {
  const { s, left } = await drawn();
  return s.scroll + Math.round(((x - left - HEADER) * SECOND) / Math.fround(s.zoom));
}
const span = (s, px) => Math.round((px * SECOND) / Math.fround(s.zoom));
// seekTo puts the playhead at about a time with a click on the ruler, and
// returns the time it is then at.
async function seekTo(us, what) {
  const p = await onRuler(us), t = await timeAt(p.x);
  await clickAt(p);
  await until(`${inPage.state}.playhead === ${t}`, 10000, what + ': a click on the ruler to move the playhead to ' + t);
  return t;
}
// openMenu opens the menu of what is at a place of the timeline, with a
// right click. menu opens it and chooses a line of it with the keyboard:
// so many lines down from its top or, with up, so many up from its bottom.
// The lines that cannot be chosen, and the rules between the lines, are
// stepped over. The editor draws the menu itself, so it is given a moment
// to open, and each key a moment to be taken.
async function openMenu(p) {
  await mouse('mouseMoved', p.x, p.y);
  await mouse('mousePressed', p.x, p.y, { button: 'right' });
  await mouse('mouseReleased', p.x, p.y, { button: 'right' });
  await sleep(350);
}
async function menu(p, down, up = 0) {
  await openMenu(p);
  for (let i = 0; i < down; i++) { await press('ArrowDown'); await sleep(70); }
  for (let i = 0; i < up; i++) { await press('ArrowUp'); await sleep(70); }
  await press('Enter');
}
// did waits for what the last thing done should have done: want is asked of
// the editor's account of itself, s.
const did = (want, what, ms = 10000) => until(`(() => { const s = ${inPage.state}; return ${want}; })()`, ms, what);
// ease is the curve of a fade (internal/timeline: Ease).
const ease = (x) => { x = Math.max(0, Math.min(1, x)); return x * x * (3 - 2 * x); };
// about says whether a color is within reach of another.
const about = (c, want, reach = 45) => Array.isArray(c) && c.every((v, i) => Math.abs(v - want[i]) <= reach);

// barAgrees says whether the buttons of the bar that can have nothing to
// do, Undo and Redo, are off exactly when the editor says their commands
// would do nothing.
const barAgrees = `(() => {
  const s = ${inPage.state}, off = (cmd) => document.querySelector('#bar button[data-cmd="' + cmd + '"]').getAttribute('aria-disabled') === 'true';
  return off('undo') === !s.canUndo && off('redo') === !s.canRedo;
})()`;
const READY = 'Ready. Press ? for the keyboard shortcuts.';

// editor opens the editor in a new page and waits until it runs and says,
// in the language it starts in, that it is ready.
async function editor(base, ready = READY) {
  await navigate(base + '/editor/');
  await until(`!!window.SSVEGo && getComputedStyle(document.getElementById('loading')).display === 'none'`, 120000, 'the editor to start');
  check(await ev(`document.getElementById('fatal').hidden && document.querySelectorAll('#mygo canvas').length === 1 && !!document.querySelector('#mygo textarea')`), 'the editor started without its canvas, or with its crash notice');
  // A new editor says that it is ready, and has nothing to undo, redo, split
  // or delete. To split and to delete are tools of the timeline, in the
  // editor's own rail: the bar has no button for either.
  await until(`${inPage.status} === ${JSON.stringify(ready)}`, 10000, 'the editor to say that it is ready');
  check(await ev(`${barAgrees} && ['undo', 'redo'].every((cmd) => document.querySelector('#bar button[data-cmd="' + cmd + '"]').getAttribute('aria-disabled') === 'true') &&
    (() => { const s = ${inPage.state}; return !s.canSplit && !s.canDelete && s.tool === 'select' && s.snap; })()`), 'a new editor offers to undo, redo, split or delete, or starts without the selection tool and snapping');
  check(await ev(`!document.querySelector('#bar [data-cmd="split"], #bar [data-cmd="delete"]')`), 'the bar has a button to split or to delete: these are tools of the timeline');
  if (!(await ev(`document.getElementById('smoke-film')`))) {
    await ev(`document.body.appendChild(Object.assign(document.createElement('input'), { type: 'file', id: 'smoke-film', hidden: true })) && true`);
  }
}

// asked is true once the export has asked what film to make and found what
// would encode it.
const asked = `(document.getElementById('export-dialog').open && !document.getElementById('export-options').hidden && document.getElementById('export-run').hidden && /H\\.264/.test(document.getElementById('export-plan').textContent))`;
// choices is what the export's dialog shows chosen, beside what the editor
// says of the film.
const choices = `(() => {
  const s = ${inPage.state}, f = document.querySelector('input[name="export-format"]:checked'), q = document.querySelector('input[name="export-quality"]:checked');
  return { exporting: s.exporting, size: s.width + 'x' + s.height, format: f ? f.value : '', quality: q ? q.value : '',
    summary: document.getElementById('export-summary').textContent, plan: document.getElementById('export-plan').textContent, ready: !document.getElementById('export-start').disabled };
})()`;

// askExport asks for the film as a user does, and waits for the dialog.
async function askExport(what) {
  await click('button[data-cmd="export"]');
  await until(asked, 20000, what + ': the export to ask what film to make');
}
const exportClosed = `!document.getElementById('export-dialog').open && !SSVEGo.state().value.exporting`;

// exportFilm asks for the film: in the dialog it chooses the format and
// the quality given, if any, and starts. It checks that the editor is
// locked while the film is made, and returns the file the page saved.
async function exportFilm(seen, what, { format, quality, burnCaptions } = {}) {
  await askExport(what);
  if (format) await click(`input[name="export-format"][value="${format}"]`);
  if (quality) await click(`input[name="export-quality"][value="${quality}"]`);
  if (typeof burnCaptions === 'boolean') {
    const cur = await ev(`document.getElementById('export-burn-captions').checked`);
    if (cur !== burnCaptions) await click('#export-burn-captions');
  }
  const chosen = await ev(choices);
  check(!chosen.exporting && chosen.ready && chosen.format === chosen.size && (!format || chosen.format === format) && chosen.quality === (quality || 'web') &&
    chosen.summary.startsWith(chosen.size.replace('x', ' × ') + ' · 30 fps · ') && /about [0-9.]+ (kB|MB|GB)$/.test(chosen.summary),
  what + ': the dialog offers ' + JSON.stringify(chosen));
  await click('#export-start');
  await until(`SSVEGo.state().value.exporting && !document.getElementById('export-run').hidden`, 20000, what + ': the export to start');
  const during = await ev(`(() => {
    const before = SSVEGo.state().value;
    SSVEGo.command('text'); SSVEGo.command('delete'); SSVEGo.command('undo'); SSVEGo.setFormat(1920, 1080);
    const after = SSVEGo.state().value;
    // A browser tells of the closing of a dialog a frame after it. Such a
    // late word of an earlier closing, come while the dialog is open again
    // for this film, is not to cancel it.
    document.getElementById('export-dialog').dispatchEvent(new Event('close'));
    return { exporting: before.exporting, kept: before.clips === after.clips && before.width === after.width && before.height === after.height, said: after.status,
      locked: Array.from(document.querySelectorAll('#bar button[data-cmd]')).every((b) => b.disabled), options: document.getElementById('export-options').hidden,
      progress: !!document.querySelector('#export-run progress'), cancel: document.getElementById('export-cancel').textContent, step: document.getElementById('export-step').textContent };
  })()`);
  check(during.exporting && during.kept && during.locked && during.options && during.progress && during.cancel === 'Cancel' && /export is running/.test(during.said),
    what + ': the editor is not locked while the film is made: ' + JSON.stringify(during));
  check(during.step !== 'Cancelling…', what + ': the late word of an earlier closing of the dialog cancels the export');
  // While the frames are made the dialog says how far it is, for how long, and with what.
  await until(`Number(document.getElementById('export-progress').value) > 0 || !document.getElementById('export-dialog').open`, 120000, what + ': the export to get somewhere');
  const told = await ev(`({ open: document.getElementById('export-dialog').open, percent: document.getElementById('export-percent').textContent, elapsed: document.getElementById('export-elapsed').textContent, codec: document.getElementById('export-codec').textContent })`);
  check(!told.open || (/^\d+%$/.test(told.percent) && /^\d+:\d\d$/.test(told.elapsed) && /^H\.264( \+ (AAC|Opus))? · \d+ × \d+ · 30 fps$/.test(told.codec)), what + ': the dialog says of the export: ' + JSON.stringify(told));
  const file = await download(seen, 'ssve-export.mp4', 300000);
  await until(exportClosed, 10000, what + ': the export to end');
  check(await ev(`Array.from(document.querySelectorAll('#bar button[data-cmd]')).every((b) => !b.disabled) && ${inEditor}`), what + ': after the export the bar stays locked, or the keyboard is not in the editor');
  return file;
}

async function run() {
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  const base = `http://127.0.0.1:${server.address().port}`;

  /* 1. Headers and the 404 page, asked for as any client does. */
  {
    const get = async (p) => { const r = await fetch(base + p); return { status: r.status, cache: r.headers.get('cache-control'), type: r.headers.get('content-type'), csp: r.headers.get('content-security-policy') || '', body: await r.text() }; };
    const index = await get('/'), ed = await get('/editor/'), nope = await get('/nope');
    check(nope.status === 404 && nope.body === fs.readFileSync(path.join(dist, '404.html'), 'utf8'), 'GET /nope: status ' + nope.status + ', and not the 404 page');
    check((await get('/_headers')).status === 404 && (await get('/../package.json')).status === 404 && (await get('/%2e%2e/%2e%2e/etc/passwd')).status === 404, 'a file outside the site is served');
    for (const [name, r] of [['/', index], ['/editor/', ed], ['/nope', nope]]) {
      check(/default-src 'self'/.test(r.csp) && /script-src 'self' 'wasm-unsafe-eval'/.test(r.csp) && /require-trusted-types-for 'script'/.test(r.csp) && /frame-ancestors 'none'/.test(r.csp), name + ': Content-Security-Policy: ' + r.csp);
    }
    check(index.status === 200 && index.cache === 'no-cache' && ed.status === 200 && ed.cache === 'no-cache', 'the pages are not served with Cache-Control: no-cache');
    const loaded = [...(index.body + ed.body + nope.body).matchAll(/(?:src|data-wasm)="(\/[^"]+)"/g)].map((m) => m[1]);
    // The look, the language, the landing page's script, the program, what runs it, the bridge, the agent's script, and the three demo GIFs.
    check(new Set(loaded).size === 10 && loaded.every((u) => /\.[0-9a-f]{8}\.(js|wasm|gif)$/.test(u)), 'the pages load files not named by their hash: ' + loaded.join(' '));
    for (const u of new Set(loaded)) {
      const r = await fetch(base + u, { method: 'HEAD' });
      check(r.status === 200 && r.headers.get('cache-control') === 'public, max-age=31536000, immutable', u + ': Cache-Control: ' + r.headers.get('cache-control'));
      if (u.endsWith('.wasm')) check(r.headers.get('content-type') === 'application/wasm', u + ': Content-Type: ' + r.headers.get('content-type'));
      if (u.endsWith('.gif')) check(r.headers.get('content-type') === 'image/gif', u + ': Content-Type: ' + r.headers.get('content-type'));
    }
    // The speech recognizer: a worker, its WebAssembly and the list of its packs,
    // named by the editor's page, with the headers of files that never change.
    const speech = [...ed.body.matchAll(/data-asr-(?:worker|wasm|models)="(\/[^"]+)"/g)].map((m) => m[1]);
    check(speech.length === 3 && speech.every((u) => /^\/editor\/[a-z-]+\.[0-9a-f]{8}\.(js|wasm|json)$/.test(u)), 'the editor does not name the files of the speech recognizer by their hash: ' + speech.join(' '));
    for (const u of speech) {
      const r = await fetch(base + u, { method: 'HEAD' });
      const want = u.endsWith('.wasm') ? 'application/wasm' : u.endsWith('.json') ? 'application/json' : 'text/javascript; charset=utf-8';
      check(r.status === 200 && r.headers.get('cache-control') === 'public, max-age=31536000, immutable' && r.headers.get('content-type') === want, u + ': ' + r.headers.get('cache-control') + ', ' + r.headers.get('content-type'));
      check(/connect-src 'self' https:\/\/huggingface\.co https:\/\/\*\.hf\.co;/.test(r.headers.get('content-security-policy') || ''), u + ': its policy does not let the models in');
    }
    results.headers = { notFound: nope.status, pages: index.cache, files: [...new Set(loaded)], speech };
  }

  /* The browser. */
  profile = fs.mkdtempSync(path.join(os.tmpdir(), 'ssve-smoke-'));
  downloads = path.join(profile, 'saved');
  fs.mkdirSync(downloads);
  const args = ['--no-sandbox', '--disable-gpu-sandbox', '--use-angle=swiftshader', '--use-gl=angle', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist',
    '--no-first-run', '--no-default-browser-check', '--mute-audio', '--autoplay-policy=no-user-gesture-required', '--window-size=1280,800', '--lang=en-US',
    '--remote-debugging-port=0', '--user-data-dir=' + profile, 'about:blank'];
  if (!/headless[-_]shell/.test(path.basename(chrome))) args.unshift('--headless=new');
  // In a group of its own, so that all of it can be ended at the end.
  proc = spawn(chrome, args, { stdio: 'ignore', detached: true });
  proc.once('error', (e) => problems.push('the browser did not start: ' + e.message));
  // The browser writes the port it listens on, and its address, to a file.
  const portFile = path.join(profile, 'DevToolsActivePort');
  let address = '';
  for (let i = 0; i < 300 && !address; i++) {
    if (proc.exitCode !== null) throw new Error('the browser ended at once, with code ' + proc.exitCode);
    try {
      const [port, wsPath] = fs.readFileSync(portFile, 'utf8').trim().split('\n');
      if (port && wsPath) address = `ws://127.0.0.1:${port}${wsPath}`;
    } catch { /* not written yet */ }
    if (!address) await sleep(100);
  }
  if (!address) throw new Error('the browser did not say where it listens');
  ws = new WebSocket(address);
  await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = () => reject(new Error('no connection to the browser')); });
  ws.onmessage = onMessage;
  ws.onclose = () => { for (const [, p] of pending) p[1](new Error('the browser went away')); pending.clear(); };

  await browser('Browser.setDownloadBehavior', { behavior: 'allowAndName', downloadPath: downloads, eventsEnabled: true });
  const { targetId } = await browser('Target.createTarget', { url: 'about:blank' });
  session = (await browser('Target.attachToTarget', { targetId, flatten: true })).sessionId;
  for (const domain of ['Runtime', 'Log', 'Network', 'Page', 'DOM']) await send(domain + '.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
  const seen = new Set();

  /* 3. Streamlined landing page, demo GIFs, look persistence, and hero CTA into the editor. */
  await navigate(base + '/');
  await until(`document.getElementById('engine').dataset.state === 'ready'`, 120000, 'the landing page to fetch the editor ahead');
  // Scroll through the page so lazy-loaded showcase GIFs load and verify every image renders cleanly.
  await ev(`(async () => {
    for (const img of document.querySelectorAll('img')) {
      img.scrollIntoView();
      await new Promise((r) => setTimeout(r, 120));
    }
    window.scrollTo(0, 0);
  })()`);
  await until(`Array.from(document.querySelectorAll('img[src$=".gif"]')).every((img) => img.complete && img.naturalWidth > 0 && img.naturalHeight > 0)`, 20000, 'all landing demo GIFs to load');
  results.landing = await ev(`({
    title: document.title,
    engine: document.getElementById('engine').textContent,
    canonical: document.querySelector('link[rel=canonical]').href,
    primaries: document.querySelectorAll('a.btn.primary[href="/editor/"]').length,
    noDrop: !document.getElementById('drop') && !document.getElementById('shortcuts'),
    gifs: Array.from(document.querySelectorAll('img[src$=".gif"]')).map((img) => ({ src: new URL(img.src).pathname, w: img.naturalWidth, h: img.naturalHeight })),
  })`);
  check(results.landing.title === 'SSVE – Super Simple Video Editor' && results.landing.canonical === 'https://ssve.org/' &&
    results.landing.primaries === 1 && results.landing.noDrop && results.landing.gifs.length === 3 &&
    results.landing.gifs.every((g) => g.w >= 960 && g.h >= 600), 'the landing page: ' + JSON.stringify(results.landing));
  // The look: icon-only monochrome Sun/Moon toggle (zero visible text, localized aria-label,
  // Sun visible in dark mode, Moon visible in light mode). Starts following OS prefers-color-scheme,
  // then toggles cleanly dark <-> light and persists into the editor and across reloads.
  const look = `(() => {
    const btn = document.getElementById('btn-theme');
    const vis = (sel) => { const el = btn.querySelector(sel); return !!el && getComputedStyle(el).display !== 'none'; };
    return {
      text: btn.innerText.trim(),
      label: btn.getAttribute('aria-label') || '',
      title: btn.title || '',
      sun: vis('.ico-sun'),
      moon: vis('.ico-moon'),
      page: document.documentElement.dataset.theme || '',
      editor: document.documentElement.dataset.mygoTheme || '',
      kept: localStorage.getItem('ssve-theme'),
    };
  })()`;
  // Check zero horizontal overflow on landing at 390px and 1440px.
  for (const w of [390, 1440]) {
    await send('Emulation.setDeviceMetricsOverride', { width: w, height: w === 390 ? 844 : 900, deviceScaleFactor: 1, mobile: w === 390 });
    check(await ev(`document.documentElement.scrollWidth <= document.documentElement.clientWidth`), `landing horizontal overflow at ${w}px`);
  }
  await send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
  const initialLook = await ev(look);
  await click('#btn-theme');
  const toggled1 = await ev(look);
  await click('#btn-theme');
  const toggled2 = await ev(look);
  // Ensure we leave landing in explicit dark mode to test persistence into /editor/.
  if (toggled2.page !== 'dark') await click('#btn-theme');
  const beforeNav = await ev(look);
  results.look = { initial: initialLook, toggled1, toggled2, beforeNav };
  const validLook = (l, dark) => l.text === '' && l.label === (dark ? 'Switch to light theme' : 'Switch to dark theme') && l.title === l.label && l.sun === dark && l.moon === !dark;
  const initDark = initialLook.sun;
  check(validLook(initialLook, initDark) && initialLook.kept === null && initialLook.page === '', 'initial OS-following look on landing: ' + JSON.stringify(initialLook));
  check(validLook(toggled1, !initDark) && toggled1.kept === (initDark ? 'light' : 'dark') && toggled1.page === toggled1.kept && toggled1.editor === toggled1.kept, 'first toggle on landing: ' + JSON.stringify(toggled1));
  check(validLook(toggled2, initDark) && toggled2.kept === (initDark ? 'dark' : 'light') && toggled2.page === toggled2.kept && toggled2.editor === toggled2.kept, 'second toggle on landing: ' + JSON.stringify(toggled2));
  check(validLook(beforeNav, true) && beforeNav.kept === 'dark' && beforeNav.page === 'dark' && beforeNav.editor === 'dark', 'dark mode before navigating to editor: ' + JSON.stringify(beforeNav));
  await click('a.btn.primary[href="/editor/"]');
  await until(`location.pathname === '/editor/' && !!window.SSVEGo && getComputedStyle(document.getElementById('loading')).display === 'none'`, 120000, 'the hero CTA to open the editor');

  /* 2. The editor runs, and its loading notice is gone. */
  results.started = await ev(`({ loading: getComputedStyle(document.getElementById('loading')).display, fatal: document.getElementById('fatal').hidden, canvases: document.querySelectorAll('#mygo canvas').length,
    live: document.getElementById('status').getAttribute('aria-live'), api: Object.keys(SSVEGo).sort().join(' ') })`);
  check(results.started.loading === 'none' && results.started.fatal && results.started.canvases === 1 && results.started.live === 'polite', 'the editor did not start cleanly: ' + JSON.stringify(results.started));
  // The look chosen on the landing page persists into the editor (page, canvas, and icon);
  // toggling in the editor flips cleanly to light and persists across reload.
  results.look.editorDark = await ev(look);
  check(validLook(results.look.editorDark, true) && results.look.editorDark.page === 'dark' && results.look.editorDark.editor === 'dark' && results.look.editorDark.kept === 'dark', 'dark look persisted in editor: ' + JSON.stringify(results.look.editorDark));
  await click('#btn-theme');
  results.look.editorLight = await ev(look);
  check(validLook(results.look.editorLight, false) && results.look.editorLight.page === 'light' && results.look.editorLight.editor === 'light' && results.look.editorLight.kept === 'light', 'toggled light look in editor: ' + JSON.stringify(results.look.editorLight));
  await ev(`localStorage.removeItem('ssve-theme')`);
  await ev(`(async () => { ${inPage.choose}('file-input', [await ${inPage.png}('card.png', 'rgb(40, 140, 220)')]); })()`);
  await until(`${inPage.state}.assets === 1`, 30000, 'the picture to arrive in the editor');
  await until(`(() => { const p = ${inPage.pixel}; return !!p && p[2] > 150 && p[0] < 110; })()`, 30000, 'the picture to show in the preview');
  results.handoff = { state: await state(), pixel: await ev(inPage.pixel) };
  check(results.handoff.state.clips === 1 && results.handoff.state.missing.length === 0 && /^Added 1 file/.test(results.handoff.state.status), 'the added file: ' + JSON.stringify(results.handoff.state));

  // The buttons of the bar reach the editor, and what it does comes back.
  await click('#btn-play');
  await until(`document.getElementById('btn-play').textContent === 'Pause' && ${inPage.state}.playing`, 10000, 'Play to play');
  await click('#btn-play');
  await until(`document.getElementById('btn-play').textContent === 'Play' && !${inPage.state}.playing`, 10000, 'Pause to pause');
  await ev("SSVEGo.command('text')", true);
  await until(`${inPage.state}.clips === 2`, 10000, 'Add text to add a clip');
  await click('button[data-cmd="undo"]');
  await until(`${inPage.state}.clips === 1 && ${inPage.state}.canRedo`, 10000, 'Undo to take the text away');
  // The bar shows which of its commands have something to do: Redo has, now.
  check(await ev(barAgrees) && await ev(`!document.querySelector('#bar button[data-cmd="redo"]').hasAttribute('aria-disabled')`), 'the bar does not say what can be undone and redone');
  // Leaving now would lose work: the page says so to the browser.
  check(await ev(`(() => { const e = new Event('beforeunload', { cancelable: true }); window.dispatchEvent(e); return e.defaultPrevented && ${inPage.state}.dirty; })()`), 'leaving a changed project is not warned about');

  /* 6. Calls that make no sense are refused, one by one, and the editor lives on. */
  results.malformed = await ev(`(() => {
    const big = new Uint8Array(9 << 20), calls = {
      'command()': () => SSVEGo.command(), 'command(42)': () => SSVEGo.command(42), 'command(nope)': () => SSVEGo.command('nope'), 'command(long)': () => SSVEGo.command('x'.repeat(1 << 20)),
      'notify()': () => SSVEGo.notify(), 'notify({})': () => SSVEGo.notify({}),
      'addAssets(5)': () => SSVEGo.addAssets(5), 'addAssets({)': () => SSVEGo.addAssets('{'), 'addAssets(extra)': () => SSVEGo.addAssets('[{"key":"k","name":"n","kind":"video","duration":1,"width":1,"height":1,"size":1,"hash":"","extra":1}]'),
      'addAssets([1])': () => SSVEGo.addAssets('[1]'),
      'loadProject()': () => SSVEGo.loadProject(), 'loadProject(text)': () => SSVEGo.loadProject('{}'), 'loadProject(big)': () => SSVEGo.loadProject(big), 'loadProject(junk)': () => SSVEGo.loadProject(new Uint8Array([1, 2, 3])),
      'refuseProject()': () => SSVEGo.refuseProject(), 'refuseProject(x,-1)': () => SSVEGo.refuseProject(new Uint8Array(4), -1), 'refuseProject(x,NaN)': () => SSVEGo.refuseProject(new Uint8Array(4), NaN),
      'exportCompose()': () => SSVEGo.exportCompose(), 'exportCompose(x)': () => SSVEGo.exportCompose('x', 0), 'exportCompose(export-1)': () => SSVEGo.exportCompose('export-1', 0),
      'muxBegin(1,2,3,x)': () => SSVEGo.muxBegin(1, 2, 3, 'x'), 'muxBegin(export-1)': () => SSVEGo.muxBegin('export-1', new Uint8Array(8), null, null),
      'muxVideo()': () => SSVEGo.muxVideo(), 'muxVideo(x,[])': () => SSVEGo.muxVideo('export-1', [1, 1]), 'muxAudio({},1)': () => SSVEGo.muxAudio({}, 1), 'muxFinish()': () => SSVEGo.muxFinish(), 'muxFinish(x)': () => SSVEGo.muxFinish('x'),
      'setFormat()': () => SSVEGo.setFormat(), 'setFormat(x,y)': () => SSVEGo.setFormat('1280', '720'), 'setFormat(1.5,2)': () => SSVEGo.setFormat(1.5, 2), 'setFormat(0,720)': () => SSVEGo.setFormat(0, 720), 'setFormat(1280,1e9)': () => SSVEGo.setFormat(1280, 1e9),
      'agent()': () => SSVEGo.agent(), 'agent(1,2)': () => SSVEGo.agent(1, 2), 'agent(x)': () => SSVEGo.agent('get_project'), 'agent(x,big)': () => SSVEGo.agent('get_project', 'x'.repeat((1 << 20) + 1)), 'agent(long,{})': () => SSVEGo.agent('x'.repeat(65), '{}'),
    };
    const accepted = [];
    for (const [name, call] of Object.entries(calls)) {
      let r; try { r = call(); } catch (e) { r = { threw: String(e) }; }
      if (!r || typeof r.error !== 'string' || !r.error || 'value' in r) accepted.push(name + ' -> ' + JSON.stringify(r));
    }
    const aborted = SSVEGo.muxAbort('export-999'); // ending an export that is not running is not an error
    SSVEGo.setFormat(123, 45); // a size that is not on offer is refused in words, and the film keeps its own
    const s = SSVEGo.state();
    return { calls: Object.keys(calls).length, accepted, aborted: 'error' in aborted ? aborted.error : 'ok', alive: !!s.value && s.value.assets === 1 && s.value.clips === 1,
      size: s.value.width + 'x' + s.value.height, said: s.value.status };
  })()`);
  check(results.malformed.accepted.length === 0 && results.malformed.aborted === 'ok' && results.malformed.alive, 'malformed calls: ' + JSON.stringify(results.malformed));
  check(results.malformed.size === '1280x720' && /123 × 45 is not a video size on offer/.test(results.malformed.said), 'a video size that is not on offer: ' + JSON.stringify(results.malformed));

  // Files dropped on the page, or pasted, are taken by the page and reach the editor once.
  await ev(`(async () => {
    const give = async (name) => { const dt = new DataTransfer(); dt.items.add(await ${inPage.png}(name, '#808080')); return dt; };
    document.querySelector('#mygo canvas').dispatchEvent(new DragEvent('drop', { dataTransfer: await give('dropped.png'), bubbles: true, cancelable: true }));
    document.querySelector('#mygo textarea').dispatchEvent(new ClipboardEvent('paste', { clipboardData: await give('pasted.png'), bubbles: true, cancelable: true }));
  })()`);
  await until(`${inPage.state}.assets === 3`, 20000, 'a dropped and a pasted file to be added');
  await sleep(500);
  check((await state()).assets === 3 && (await state()).clips === 3, 'a dropped or pasted file was added twice: ' + JSON.stringify(await state()));

  /* 4a. A film of three pictures: five seconds of red, of green, of blue. */
  await editor(base);
  await ev(`(async () => { ${inPage.choose}('file-input', [await ${inPage.png}('red.png', '#e00000'), await ${inPage.png}('green.png', '#00c000'), await ${inPage.png}('blue.png', '#0000e0')]); })()`);
  await until(`${inPage.state}.clips === 3`, 30000, 'three pictures to be added');
  check((await state()).duration === 15000000, 'three pictures do not make a film of 15 s: ' + JSON.stringify(await state()));

  // The keys of the editor, pressed as on a keyboard, with the keyboard in it.
  await toEditor();
  await key('End', 0, 's.playhead === 15000000', 'End to go to the end of the film');
  await key('Home', 0, 's.playhead === 0', 'Home to go to its start');
  await key('ArrowRight', 0, 's.playhead === 33333', 'Right to step a frame');
  await key('ArrowRight', SHIFT, 's.playhead === 1033333', 'Shift+Right to step a second');
  await key('ArrowLeft', SHIFT, 's.playhead === 33333', 'Shift+Left to step a second back');
  await key('ArrowLeft', 0, 's.playhead === 0', 'Left to step a frame back');
  await key('ArrowRight', SHIFT, 's.playhead === 1000000', 'Shift+Right to step a second');
  await key('s', 0, `s.clips === 4 && s.canUndo && s.selected !== ''`, 'S to split the clip under the playhead');
  check(await ev(barAgrees), 'after a split the bar does not say what can be done');
  await key('Escape', 0, `s.selected === '' && !s.canDelete`, 'Escape to deselect');
  await key('z', CTRL, 's.clips === 3 && s.canRedo', 'Ctrl+Z to undo the split');
  await key('z', CTRL | SHIFT, 's.clips === 4 && !s.canRedo', 'Ctrl+Shift+Z to redo it');
  await key('z', CTRL, 's.clips === 3', 'Ctrl+Z to undo it again');
  await key('y', CTRL, 's.clips === 4', 'Ctrl+Y to redo it');
  await key('z', CTRL, 's.clips === 3 && s.canRedo', 'Ctrl+Z to undo it once more');
  await key(' ', 0, 's.playing', 'Space to play');
  await key(' ', 0, '!s.playing', 'Space to pause');
  check(await ev(barAgrees), 'after the keys the bar does not say what can be done');
  // ? shows the shortcuts, Escape closes them, and the keyboard is where it was: in the editor, or on the bar.
  const shown = `document.getElementById('shortcuts').open`;
  await press('?', SHIFT);
  await until(shown, 10000, '? in the editor to show the shortcuts');
  results.keys = await ev(`({ groups: document.querySelectorAll('#shortcuts h3').length, lines: document.querySelectorAll('#shortcuts tr').length })`);
  check(results.keys.groups >= 3 && results.keys.lines >= 15, 'the list of shortcuts: ' + JSON.stringify(results.keys));
  await press('Escape');
  await until(`!${shown} && ${inEditor}`, 10000, 'Escape to close the shortcuts and give the keyboard back to the editor');
  await ev(`document.getElementById('btn-shortcuts').focus()`);
  await press('?', SHIFT);
  await until(shown, 10000, '? on the bar to show the shortcuts');
  await press('Escape');
  await until(`!${shown} && document.activeElement === document.getElementById('btn-shortcuts')`, 10000, 'Escape to close the shortcuts and leave the keyboard on the bar');
  await toEditor();

  // The export asks first what film to make. Closed there, by its button or with Escape, it makes none.
  const savedBefore = downloaded.size;
  await askExport('closed');
  await click('#export-close');
  await until(exportClosed, 10000, 'Close to close the export');
  await askExport('escaped');
  await press('Escape');
  await until(`${exportClosed} && ${inEditor}`, 10000, 'Escape to close the export');
  // Started and then cancelled, by its button or with Escape, it saves nothing and gives the editor back.
  for (const how of ['#export-cancel', 'Escape']) {
    await askExport('cancelled');
    await click('#export-start');
    await until(`SSVEGo.state().value.exporting && !document.getElementById('export-run').hidden`, 20000, 'the export to start');
    if (how === 'Escape') await press('Escape'); else await click(how);
    await until(`${exportClosed} && !document.querySelector('#bar button[data-cmd]:disabled')`, 20000, 'the export to be cancelled with ' + how);
    check(await ev(inPage.status) === 'Export cancelled.', 'an export cancelled with ' + how + ' says: ' + await ev(inPage.status));
    await ev("SSVEGo.command('text')", true); // the status of the next one is told apart from this one's
    await until(`${inPage.state}.clips === 4`, 10000, 'Add text to add a clip');
    await click('button[data-cmd="undo"]');
    await until(`${inPage.state}.clips === 3`, 10000, 'Undo to take the text away');
  }
  check(downloaded.size === savedBefore && (await state()).clips === 3, 'a closed or cancelled export saved a file, or changed the project');
  const pictures = await exportFilm(seen, 'pictures');
  results.pictures = { status: await ev(inPage.status), film: describe(pictures) };
  {
    const f = results.pictures.film, v = f.tracks.vide;
    check(/^Exported ssve-export\.mp4 \(/.test(results.pictures.status), 'pictures: the status says: ' + results.pictures.status);
    check(f.order[0] === 'ftyp' && f.order.includes('moov') && f.order.includes('mdat') && !!v && !f.tracks.soun, 'pictures: the film is ' + JSON.stringify(f));
    check(!!v && v.codec === 'avc1' && v.inner.includes('avcC') && v.inner.includes('colr') && Math.abs(v.seconds - 15) < 0.05 && v.samples === 450, 'pictures: the video track is ' + JSON.stringify(v));
  }

  /* 4b. That film and a sound file, exported together. */
  // Three seconds of a 440 Hz tone: 16-bit, one channel, 48 kHz.
  const tone = wave(path.join(profile, 'tone.wav'), { seconds: 3, hertz: 440 });
  const film = path.join(profile, 'film.mp4');
  fs.copyFileSync(pictures, film);
  await editor(base);
  await setFiles('#file-input', [film, tone]);
  await until(`${inPage.state}.clips === 2`, 60000, 'the film and the sound to be added');
  await until(`(() => { const p = ${inPage.pixel}; return !!p && p[0] > 150 && p[1] < 90 && p[2] < 90; })()`, 30000, 'the first frame of the film, red, to show in the preview');
  // Played in the preview, picture and sound: the playhead moves, and nothing fails.
  await click('#btn-play');
  await until(`${inPage.state}.playhead > 300000`, 15000, 'the film to play in the preview');
  await click('#btn-play');
  await until(`!${inPage.state}.playing`, 10000, 'the film to pause');
  const watchFilm = async (file, what) => {
    await setFiles('#smoke-film', [file]);
    const w = await ev(`${inPage.watch}([2.5, 7.5, 12.5])`);
    check(Math.abs(w.seconds - 15) < 0.2 && w.width === 1280 && w.height === 720, what + ': the film plays as ' + JSON.stringify(w));
    check(near(w.colors[0], [224, 0, 0]) && near(w.colors[1], [0, 192, 0]) && near(w.colors[2], [0, 0, 224]), what + ': the film shows ' + JSON.stringify(w.colors) + ', not red, green, blue');
    check(w.colors.every((c) => c[0] + c[1] + c[2] > 120), what + ': the film is black: ' + JSON.stringify(w.colors));
    return w;
  };
  const withSound = await exportFilm(seen, 'film with sound');
  results.withSound = { status: await ev(inPage.status), film: describe(withSound), played: await watchFilm(withSound, 'film with sound') };
  const heard = (r, what) => {
    const a = r.film.tracks.soun, v = r.film.tracks.vide;
    check(/^Exported ssve-export\.mp4 \(/.test(r.status), what + ': the status says: ' + r.status);
    check(!!v && v.codec === 'avc1' && v.samples === 450, what + ': the video track is ' + JSON.stringify(v));
    check(!!a && ((a.codec === 'Opus' && a.inner.includes('dOps')) || (a.codec === 'mp4a' && a.inner.includes('esds'))) && a.samples > 100 && Math.abs(a.seconds - 15) < 0.2, what + ': the sound track is ' + JSON.stringify(a));
    check(!!r.played.sound && !r.played.sound.error && r.played.sound.early > 0.05 && r.played.sound.late < 0.01, what + ': the sound, heard, is ' + JSON.stringify(r.played.sound));
  };
  heard(results.withSound, 'film with sound');

  /* 5. Save, leave, open again, and give the media back. */
  await click('button[data-cmd="save"]');
  const saved = await download(seen, 'project.ssve.json', 20000);
  const project = JSON.parse(fs.readFileSync(saved, 'utf8'));
  results.saved = { version: project.version, assets: project.assets.map((a) => [a.name, a.kind, a.hash.slice(0, 11)]), clips: project.tracks.map((t) => t.kind + ':' + t.clips.length).join(' ') };
  check(project.version === 2 && project.assets.length === 2 && project.assets.every((a) => /^s1:[0-9a-f]{64}$/.test(a.hash) && a.size > 0) && !JSON.stringify(project).includes('blob:'), 'the saved project: ' + JSON.stringify(results.saved));
  check(await ev(`(() => { const e = new Event('beforeunload', { cancelable: true }); window.dispatchEvent(e); return !e.defaultPrevented && !${inPage.state}.dirty; })()`), 'leaving a saved project is warned about');
  const projectFile = path.join(profile, 'project.ssve.json');
  fs.copyFileSync(saved, projectFile);

  await editor(base);
  check((await state()).assets === 0, 'a new page starts with media');
  await setFiles('#project-input', [projectFile]);
  await until(`${inPage.state}.assets === 2`, 20000, 'the project to open');
  results.opened = await ev(`({ state: ${inPage.state}, preview: getComputedStyle(document.getElementById('preview')).display, pixel: ${inPage.pixel} })`);
  check(results.opened.preview === 'block' && results.opened.state.clips === 2 && results.opened.state.missing.length === 2 && /add them again/.test(results.opened.state.status), 'the opened project: ' + JSON.stringify(results.opened));
  // With its media missing the film cannot be made, and the editor says which files it lacks.
  await click('button[data-cmd="export"]');
  await sleep(500);
  const refused = await state();
  check(!refused.exporting && /Cannot export: 2 media file\(s\) are missing \(film\.mp4, tone\.wav\)/.test(refused.status) && !(await ev(`document.getElementById('export-dialog').open`)), 'a film with missing media: ' + JSON.stringify(refused));

  await setFiles('#file-input', [film, tone]);
  await until(`${inPage.state}.missing.length === 0`, 60000, 'the media to be found again');
  results.relinked = await state();
  check(results.relinked.assets === 2 && results.relinked.clips === 2 && /^Relinked 2 file\(s\), added 0 file\(s\)\.$/.test(results.relinked.status), 'the media given back: ' + JSON.stringify(results.relinked));
  await until(`(() => { const p = ${inPage.pixel}; return !!p && p[0] > 150 && p[1] < 90 && p[2] < 90; })()`, 30000, 'the relinked film to show in the preview');
  check(await ev(`getComputedStyle(document.getElementById('preview')).display === 'block'`), 'the preview went away');
  const again = await exportFilm(seen, 'relinked film');
  results.again = { status: await ev(inPage.status), film: describe(again), played: await watchFilm(again, 'relinked film') };
  heard(results.again, 'relinked film');

  // A project of another kind is refused in words, and nothing is lost.
  const legacy = path.join(profile, 'old.ssve');
  fs.writeFileSync(legacy, JSON.stringify({ name: 'old', tracks: [], textOverlays: [], exportSettings: {}, assets: [] }));
  await ev("SSVEGo.command('text')", true); // the project now differs from the saved one: opening another asks first
  await until(`${inPage.state}.clips === 3 && ${inPage.state}.dirty`, 10000, 'Add text to add a clip');
  await setFiles('#project-input', [legacy]);
  await until(`/older version of SSVE/.test(${inPage.status})`, 10000, 'the old project to be refused');
  check((await state()).clips === 3 && dialogs.length === 1 && /^confirm: Open “old\.ssve”\?/.test(dialogs[0]), 'opening over unsaved changes: ' + JSON.stringify(dialogs) + ' ' + JSON.stringify(await state()));

  /* 7. A clip on each of the four tracks, one of them a text on a backdrop, as a square film. */
  {
    // The saved project, changed by hand as its format allows: six seconds
    // of the film, the tone as voice at its start and again as music, at
    // half the volume, three seconds in; and from the first second to the
    // fourth a large amber word on a backdrop, in the middle of the picture.
    const styled = structuredClone(project), track = (kind) => styled.tracks.find((t) => t.kind === kind);
    const amber = [251, 191, 36], overlay = { text: 'SSVE', fadeIn: 0, fadeOut: 0, x: 0.5, y: 0.5, size: 0.2, color: '#fbbf24', backdrop: true };
    track('video').clips[0].duration = 6000000;
    track('music').clips.push({ id: 'smoke-music', assetId: track('audio').clips[0].assetId, start: 3000000, in: 0, duration: 3000000 });
    track('music').volume = 0.5;
    track('text').clips.push({ id: 'smoke-title', start: 1000000, in: 0, duration: 3000000, overlay });
    const styledFile = path.join(profile, 'styled.ssve.json');
    fs.writeFileSync(styledFile, JSON.stringify(styled));

    await editor(base);
    await setFiles('#project-input', [styledFile]);
    await until(`${inPage.state}.clips === 4`, 20000, 'the project of four tracks to open');
    await setFiles('#file-input', [film, tone]);
    await until(`${inPage.state}.missing.length === 0`, 60000, 'the media of the project of four tracks to be found again');
    check((await state()).duration === 6000000 && (await state()).width === 1280, 'the project of four tracks: ' + JSON.stringify(await state()));
    // In the preview, two seconds in: the word, on its backdrop, over the red picture.
    const spots = [[0.5, 0.05], [0.5, 0.26], [0.5, 0.36]];
    const seenNow = `${inPage.seen}(${JSON.stringify(spots)}, ${JSON.stringify(amber)})`;
    await toEditor();
    await key('ArrowRight', SHIFT, 's.playhead === 1000000', 'Shift+Right to step a second');
    await key('ArrowRight', SHIFT, 's.playhead === 2000000', 'Shift+Right to step a second');
    await until(`(() => { const p = ${seenNow}; return !!p && p.like > 0.004 && p.spots[1][0] > 150 && p.spots[2][0] < 110; })()`, 30000, 'the text on its backdrop to show in the preview');
    results.styled = { preview: await ev(seenNow) };
    check(Math.abs(results.styled.preview.shape - 16 / 9) < 0.02 && near(results.styled.preview.spots[0], [224, 0, 0]) && results.styled.preview.spots[2].reduce((a, b) => a + b) < 150,
      'four tracks: the preview shows ' + JSON.stringify(results.styled.preview));

    // The export offers the formats: one chosen is the film's at once, in
    // the preview behind the dialog too. A larger picture, and a higher
    // quality, make a larger file, and the dialog says so.
    await askExport('four tracks');
    const wide = await ev(choices);
    await click('input[name="export-format"][value="1080x1920"]');
    await until(`(() => { const p = ${seenNow}; return !!p && Math.abs(p.shape - 9 / 16) < 0.02; })()`, 20000, 'the preview to be as tall as a vertical film');
    const vertical = await ev(choices);
    await click('input[name="export-quality"][value="high"]');
    const high = await ev(choices);
    const megabytes = (c) => Number(/about ([0-9.]+) MB$/.exec(c.summary)?.[1]);
    results.styled.sizes = { wide: megabytes(wide), vertical: megabytes(vertical), high: megabytes(high) };
    check(vertical.size === '1080x1920' && vertical.format === '1080x1920' && vertical.summary.startsWith('1080 × 1920 · 30 fps · 0:06 · about ') && high.quality === 'high' &&
      results.styled.sizes.wide < results.styled.sizes.vertical && results.styled.sizes.vertical < results.styled.sizes.high, 'four tracks: the vertical format: ' + JSON.stringify([wide, vertical, high]));
    await click('#export-close');
    await until(exportClosed, 10000, 'Close to close the export');
    check(/^The video is now Vertical 9:16, 1080 × 1920\.$/.test(await ev(inPage.status)), 'four tracks: after the vertical format the status says: ' + await ev(inPage.status));

    const square = await exportFilm(seen, 'four tracks', { format: '1080x1080', quality: 'high' });
    results.styled.status = await ev(inPage.status);
    results.styled.film = describe(square);
    await setFiles('#smoke-film', [square]);
    const w = results.styled.played = await ev(`${inPage.watch}([2.5, 5.5], ${JSON.stringify(spots)}, ${JSON.stringify(amber)})`);
    {
      const f = results.styled.film, v = f.tracks.vide, a = f.tracks.soun, dark = (c) => c[0] + c[1] + c[2] < 150;
      check(/^Exported ssve-export\.mp4 \(/.test(results.styled.status), 'four tracks: the status says: ' + results.styled.status);
      check(!!v && v.codec === 'avc1' && v.samples === 180 && Math.abs(v.seconds - 6) < 0.05, 'four tracks: the video track is ' + JSON.stringify(v));
      check(!!a && a.samples > 100 && Math.abs(a.seconds - 6) < 0.2, 'four tracks: the sound track is ' + JSON.stringify(a));
      check(Math.abs(w.seconds - 6) < 0.2 && w.width === 1080 && w.height === 1080, 'four tracks: the film plays as ' + JSON.stringify(w));
      // The picture, as wide as the square and in its middle; above and below it, black.
      check(dark(w.spots[0][0]) && dark(w.spots[1][0]) && near(w.spots[0][1], [224, 0, 0]) && near(w.spots[1][1], [0, 192, 0]), 'four tracks: the picture is not in the middle of the square: ' + JSON.stringify(w.spots));
      // The word on its backdrop while its clip lasts, and neither after it.
      check(w.like[0] > 0.004 && dark(w.spots[0][2]) && !near(w.colors[0], [224, 0, 0]), 'four tracks: the text on its backdrop is not in the film: ' + JSON.stringify(w));
      check(w.like[1] === 0 && near(w.spots[1][2], [0, 192, 0]) && near(w.colors[1], [0, 192, 0]), 'four tracks: the text outlasts its clip: ' + JSON.stringify(w));
      // The voice, then the music at half its volume.
      check(!!w.sound && !w.sound.error && w.sound.early > 0.05 && w.sound.late > 0.3 * w.sound.early && w.sound.late < 0.7 * w.sound.early, 'four tracks: the sound, heard, is ' + JSON.stringify(w.sound));
    }

    // Saved with the keyboard, in the editor and on the bar: the same file, and all of the film in it.
    await toEditor();
    await press('s', CTRL);
    const kept = fs.readFileSync(await download(seen, 'project.ssve.json', 20000), 'utf8');
    await ev(`document.getElementById('btn-shortcuts').focus()`);
    await press('s', CTRL);
    const fromBar = fs.readFileSync(await download(seen, 'project.ssve.json', 20000), 'utf8');
    const back = JSON.parse(kept), text = back.tracks.find((t) => t.kind === 'text').clips[0];
    results.styled.saved = { size: back.width + 'x' + back.height, clips: back.tracks.map((t) => t.kind + ':' + t.clips.length).join(' '), music: back.tracks.find((t) => t.kind === 'music').volume, overlay: text && text.overlay };
    check(kept === fromBar && results.styled.saved.size === '1080x1080' && results.styled.saved.clips === 'text:1 video:1 audio:1 music:1' && results.styled.saved.music === 0.5 &&
      JSON.stringify(results.styled.saved.overlay) === JSON.stringify(overlay), 'four tracks: the saved project: ' + JSON.stringify(results.styled.saved));
  }

  /* 8. A project of the first format: its titles go on top, and it is saved in the format of today. */
  {
    // The saved project as the first format wrote it: the text track below
    // the others, and nothing of what the formats after it added.
    const lane = (kind) => project.tracks.find((t) => t.kind === kind);
    const title = { text: 'Opening', fadeIn: 400000, fadeOut: 400000, x: 0.5, y: 0.8, size: 0.12, color: '#ffffff' };
    const first = {
      version: 1, name: project.name, width: project.width, height: project.height, fpsNum: project.fpsNum, fpsDen: project.fpsDen, nextId: project.nextId,
      assets: project.assets.map((a) => ({ id: a.id, name: a.name, kind: a.kind, duration: a.duration, ...(a.width ? { width: a.width, height: a.height } : {}), size: a.size, hash: a.hash })),
      tracks: ['video', 'audio', 'music', 'text'].map((kind) => ({ id: lane(kind).id, name: lane(kind).name, kind, volume: 1, muted: false,
        clips: lane(kind).clips.map((c) => ({ id: c.id, assetId: c.assetId, start: c.start, in: c.in, duration: c.duration })) })),
    };
    first.tracks[3].clips.push({ id: 'first-title', start: 1000000, in: 0, duration: 3000000, overlay: title });
    const firstFile = path.join(profile, 'first.ssve.json');
    fs.writeFileSync(firstFile, JSON.stringify(first, null, 2));

    await editor(base);
    await setFiles('#project-input', [firstFile]);
    await did('s.clips === 3', 'the project of the first format to open', 20000);
    await setFiles('#file-input', [film, tone]);
    await did('s.missing.length === 0', 'the media of the project of the first format to be found again', 60000);
    const opened = await state();
    results.first = { tracks: opened.tracks.map((t) => t.kind + ':' + t.clips.length).join(' '), labels: opened.tracks.map((t) => t.label).join(' '), duration: opened.duration, dirty: opened.dirty };
    check(results.first.tracks === 'text:1 video:1 audio:1 music:0' && results.first.labels === 'Text V1 A1 Music' && opened.duration === 15000000 && !opened.dirty,
      'the project of the first format, opened: ' + JSON.stringify(results.first));
    // Two seconds in, its title is over the red picture; five seconds in, after its clip, the green picture has none.
    const white = `${inPage.seen}([[0.5, 0.2]], [255, 255, 255])`;
    await toEditor();
    await key('ArrowRight', SHIFT, 's.playhead === 1000000', 'Shift+Right to step a second');
    await key('ArrowRight', SHIFT, 's.playhead === 2000000', 'Shift+Right to step a second');
    await until(`(() => { const p = ${white}; return !!p && p.like > 0.001 && p.spots[0][0] > 150 && p.spots[0][1] < 90; })()`, 30000, 'the title of the project of the first format to show over its picture');
    results.first.title = (await ev(white)).like;
    await key('ArrowRight', SHIFT, 's.playhead === 3000000', 'Shift+Right to step a second');
    await key('ArrowRight', SHIFT, 's.playhead === 4000000', 'Shift+Right to step a second');
    await key('ArrowRight', SHIFT, 's.playhead === 5000000', 'Shift+Right to step a second');
    await until(`(() => { const p = ${white}; return !!p && p.like === 0 && p.spots[0][1] > 150; })()`, 30000, 'the title of the project of the first format to be gone after its clip, over the green picture');
    // Saved, it is a project of the format of today, with every clip it had.
    await press('s', CTRL);
    const today = JSON.parse(fs.readFileSync(await download(seen, 'project.ssve.json', 20000), 'utf8'));
    const kept = today.tracks.find((t) => t.kind === 'text').clips[0];
    results.first.saved = { version: today.version, tracks: today.tracks.map((t) => t.kind + ':' + t.clips.map((c) => c.id).join(',')).join(' '), overlay: kept && kept.overlay };
    check(today.version === 2 && results.first.saved.tracks === 'text:first-title video:' + lane('video').clips[0].id + ' audio:' + lane('audio').clips[0].id + ' music:' &&
      !!kept && Object.entries(title).every(([name, value]) => kept.overlay[name] === value), 'the project of the first format, saved: ' + JSON.stringify(results.first.saved));
  }

  /* 9. A film cut by hand: the media list, the tools, the menus, the tracks, the fades, the playhead dragged, and what is exported. */
  {
    const what = 'cutting';
    const CUT = 'Blade: click a clip to cut it there. Press V for the selection tool.', HAND = 'Selection tool: drag a clip to move it, an end to trim it, a corner to fade it.';
    const V1 = 'video-1', A1 = 'audio-1', MUSIC = 'music-1';
    const RED = [224, 0, 0], YELLOW = [224, 224, 0];
    const cursor = `getComputedStyle(document.querySelector('#mygo canvas')).cursor`;
    // on is a track, and clip a clip, in what did asks of the editor.
    const on = (id) => `s.tracks.find((t) => t.id === ${JSON.stringify(id)})`;
    const clip = (id) => `s.tracks.flatMap((t) => t.clips).find((c) => c.id === ${JSON.stringify(id)})`;
    const undo = (want, why) => key('z', CTRL, want, 'Ctrl+Z to ' + why);
    const find = (s, id) => { for (const t of s.tracks) for (const c of t.clips) if (c.id === id) return { track: t.id, clip: c }; throw new Error('no clip ' + id + ' in ' + laid(s)); };
    // middle is the middle of a clip, and select a click there, which selects it.
    const middle = async (id) => { const { track, clip: c } = find(await state(), id); return spot(track, c.start + c.duration / 2); };
    const select = async (id) => { await clickAt(await middle(id)); await did(`s.selected === ${JSON.stringify(id)} && s.canDelete`, what + ': a click on a clip to select it'); };
    const corner = async () => { const { left, top } = await drawn(); return { x: left + 30, y: top + RULER / 2 }; }; // above the headers, where a click does nothing
    const labels = (s) => s.tracks.map((t) => t.label).join(' ');

    // The film with its sound, a voice and music. They are told apart by
    // their pitch: the sound of the film is the tone of 440 Hz in its first
    // three seconds, the voice one of 660 Hz and the music one of 990 Hz.
    const clipFile = path.join(profile, 'clip.mp4');
    fs.copyFileSync(withSound, clipFile);
    const voiceFile = wave(path.join(profile, 'voice-over.wav'), { seconds: 6, hertz: 660, level: 6500 });
    const musicFile = wave(path.join(profile, 'soundtrack.wav'), { seconds: 8, hertz: 990, channels: 2, level: 6500 });

    await editor(base);
    // Where the name of a sound file says nothing, music is what is in stereo and lasts.
    await setFiles('#file-input', [wave(path.join(profile, 'room.wav'), { seconds: 31, hertz: 220, channels: 2, rate: 8000 }), wave(path.join(profile, 'take.wav'), { seconds: 32, hertz: 220, rate: 8000 })]);
    await did('s.clips === 2', what + ': two sound files to be added', 60000);
    let s = await state();
    results.cut = { byEar: laid(s) };
    check(clipsOn(s, MUSIC).length === 1 && clipsOn(s, MUSIC)[0].duration === 31 * SECOND && clipsOn(s, A1).length === 1 && clipsOn(s, A1)[0].duration === 32 * SECOND,
      what + ': a long sound in stereo is not taken for music, or one on a single channel is: ' + results.cut.byEar);
    await toEditor();
    await undo('s.clips === 0 && s.assets === 0', 'take the two sound files out again');

    await setFiles('#file-input', [clipFile, voiceFile, musicFile]);
    await did('s.clips === 3', what + ': the film, the voice and the music to be added', 60000);
    await ev(`(async () => { ${inPage.choose}('file-input', [await ${inPage.png}('photo.png', '#e0e000')]); })()`);
    await did('s.clips === 4', what + ': the photo to be added', 30000);
    // Each file is looked into: a small picture of the film and of the photo, a waveform of what has sound.
    await did('s.pictures === 2 && s.waveforms === 3', what + ': a picture of the film and of the photo, and a waveform of each of the three files with sound', 60000);
    s = await state();
    const film0 = clipsOn(s, V1)[0], photo = clipsOn(s, V1)[1], voice = clipsOn(s, A1)[0], music = clipsOn(s, MUSIC)[0];
    results.cut.added = laid(s);
    // The film and the photo are on the video track, the voice on the audio track and the soundtrack on the music track.
    check(s.tracks.map((t) => t.id + ':' + t.clips.length).join(' ') === 'text-1:0 video-1:2 audio-1:1 music-1:1' && labels(s) === 'Text V1 A1 Music' && !!film0 && !!photo && !!voice && !!music &&
      Math.abs(film0.duration - 15 * SECOND) < 0.2 * SECOND && photo.start === film0.duration && photo.duration === 5 * SECOND && voice.duration === 6 * SECOND && music.duration === 8 * SECOND && s.listed === 4,
    what + ': the files landed as ' + results.cut.added);

    // The media list shows one kind of file at a time, and the files whose
    // names hold what is typed. What is typed there is not a key of the
    // editor: C does not take the blade, Backspace deletes no clip.
    for (const [name, n] of [['filter-video', 1], ['filter-image', 1], ['filter-audio', 2]]) {
      await clickAt(await named(name));
      await did(`s.listed === ${n}`, what + ': ' + name + ' to list ' + n + ' file(s)');
    }
    await clickAt(await named('search'));
    await sleep(200);
    for (const letter of 'voice') await press(letter);
    await did('s.listed === 1', what + ': the search to list the one sound file with voice in its name');
    for (let i = 0; i < 5; i++) await press('Backspace');
    await did('s.listed === 2', what + ': the search, emptied, to list the two sound files again');
    s = await state();
    check(s.tool === 'select' && s.clips === 4, what + ': what is typed in the search is taken for keys of the editor: ' + JSON.stringify({ tool: s.tool, clips: s.clips }));
    await clickAt(await named('filter-all'));
    await did(`s.listed === 4 && ${JSON.stringify([film0, photo, voice, music].map((c) => 'card:' + c.assetId))}.every((n) => n in s.places)`, what + ': All to list every file');
    // The card of a sound file adds it to an audio track or to a music track, whatever it was taken for.
    s = await state();
    const offered = Object.keys(s.places).filter((n) => n.startsWith('add:')).sort().join(' ');
    check(['audio', 'music'].every((k) => ('add:' + voice.assetId + ':' + k) in s.places && ('add:' + music.assetId + ':' + k) in s.places) && ('add:' + film0.assetId + ':video') in s.places && ('add:' + photo.assetId + ':video') in s.places,
      what + ': the cards of the media list offer to add ' + offered);
    await clickAt(await named('add:' + voice.assetId + ':music'));
    await did(`${on(MUSIC)}.clips.length === 2`, what + ': the card of the voice to add it to the music track');
    s = await state();
    check(clipsOn(s, MUSIC)[1].assetId === voice.assetId && clipsOn(s, MUSIC)[1].start === music.duration && s.status === 'No room at the playhead: added at the end of Music.', what + ': the voice, added to the music track: ' + laid(s) + ' ' + s.status);
    await undo(`${on(MUSIC)}.clips.length === 1`, 'take the voice off the music track');

    // Tracks. The rail adds an audio track; the menu of its header mutes
    // it, lets it sound again and deletes it, and adds a music track.
    await clickAt(await named('add-audio'));
    await did(`s.tracks.length === 5 && s.status === 'Added track A2.'`, what + ': + Audio to add an audio track');
    s = await state();
    const spare = s.tracks[3].id;
    check(labels(s) === 'Text V1 A1 A2 Music' && s.tracks[3].kind === 'audio', what + ': the tracks, with one more for sound: ' + labels(s));
    await menu(await onHeader(spare), 4);
    await did(`${on(spare)}.muted && s.status === 'A2 is muted.'`, what + ': Mute track, in the menu of a track, to mute it');
    await menu(await onHeader(spare), 4);
    await did(`!${on(spare)}.muted && s.status === 'A2 sounds again.'`, what + ': Unmute track, in the menu of a track, to let it sound again');
    await menu(await onHeader(spare), 3);
    await did(`s.tracks.length === 6 && s.status === 'Added track Music 2.'`, what + ': Add music track, in the menu of a track, to add one');
    s = await state();
    check(labels(s) === 'Text V1 A1 A2 Music Music 2', what + ': the tracks, with a second one for music: ' + labels(s));
    await menu(await onHeader(s.tracks[5].id), 0, 1);
    await did(`s.tracks.length === 5 && s.status === 'Removed track Music 2. Undo brings it back.'`, what + ': Delete track, in the menu of a track, to delete it');
    await menu(await onHeader(spare), 6);
    await did(`s.tracks.length === 4 && s.status === 'Removed track A2. Undo brings it back.'`, what + ': Delete track, in the menu of a track, to delete it');

    // The menu of a clip. Closed with Escape, or with a click beside it,
    // it does nothing: the keys that would choose its first line go nowhere.
    await key('ArrowRight', SHIFT, 's.playhead === 1000000', 'Shift+Right to step a second');
    await key('ArrowRight', SHIFT, 's.playhead === 2000000', 'Shift+Right to step a second');
    let p = await spot(V1, 6 * SECOND);
    p.x = Math.round(p.x);
    const here = await timeAt(p.x);
    await openMenu(p);
    await press('Escape');
    await sleep(150);
    await press('ArrowDown');
    await press('Enter');
    await sleep(300);
    await openMenu(p);
    await clickAt(await corner());
    await sleep(150);
    await press('ArrowDown');
    await press('Enter');
    await sleep(300);
    s = await state();
    check(clipsOn(s, V1).length === 2 && s.selected === film0.id && s.playhead === 2 * SECOND, what + ': a menu that was closed did something all the same: ' + laid(s));
    // Its first line cuts the clip where it was clicked, its second at the playhead.
    await menu(p, 1);
    await did(`${on(V1)}.clips.length === 3`, what + ': Split here, in the menu of a clip, to cut it');
    s = await state();
    check(clipsOn(s, V1)[0].duration === here && clipsOn(s, V1)[1].start === here && clipsOn(s, V1)[1].in === here && s.playhead === 2 * SECOND, what + ': Split here cut at ' + clipsOn(s, V1)[1].start + ', not where it was clicked, at ' + here);
    await undo(`${on(V1)}.clips.length === 2`, 'take the cut back');
    await menu(p, 2);
    await did(`${on(V1)}.clips.length === 3`, what + ': Split at playhead, in the menu of a clip, to cut it');
    s = await state();
    check(clipsOn(s, V1)[0].duration === 2 * SECOND && clipsOn(s, V1)[1].start === 2 * SECOND, what + ': Split at playhead cut at ' + clipsOn(s, V1)[1].start + ', not at the playhead');
    await undo(`${on(V1)}.clips.length === 2`, 'take the cut back');

    // The blade. C takes it and the pointer shows it; a click cuts the clip
    // under it at the very time clicked, and leaves the playhead where it is.
    await key('f', 0, 's.zoom < 60 && s.scroll === 0', 'F to show the whole film');
    await key('c', 0, `s.tool === 'blade' && s.status === ${JSON.stringify(CUT)}`, 'C to take the blade');
    p = await spot(V1, 9.3 * SECOND);
    p.x = Math.round(p.x);
    const cut = await timeAt(p.x);
    await mouse('mouseMoved', p.x, p.y);
    await until(`${cursor} === 'crosshair'`, 10000, what + ': the pointer over a clip to show the blade');
    await clickAt(p);
    await did(`${on(V1)}.clips.length === 3`, what + ': a click of the blade to cut the film');
    s = await state();
    results.cut.blade = { clicked: cut, cut: clipsOn(s, V1)[1].start };
    check(clipsOn(s, V1)[0].duration === cut && clipsOn(s, V1)[1].start === cut && clipsOn(s, V1)[1].in === cut && clipsOn(s, V1)[1].duration === film0.duration - cut && s.playhead === 2 * SECOND && s.tool === 'blade',
      what + ': the blade cut at ' + clipsOn(s, V1)[1].start + ', not where it was clicked, at ' + cut + ': ' + laid(s));
    // With snapping on, a cut within a few pixels of the playhead is made
    // at the playhead; with it off, where the blade is.
    await key('ArrowRight', SHIFT, 's.playhead === 3000000', 'Shift+Right to step a second');
    p = await spot(V1, 3 * SECOND);
    p.x = Math.round(p.x) + 5;
    const beside = await timeAt(p.x);
    await clickAt(p);
    await did(`${on(V1)}.clips.length === 4`, what + ': a click of the blade beside the playhead to cut the film');
    s = await state();
    check(clipsOn(s, V1)[0].duration === 3 * SECOND && beside !== 3 * SECOND, what + ': with snapping on, a cut beside the playhead was made at ' + clipsOn(s, V1)[0].duration);
    await undo(`${on(V1)}.clips.length === 3`, 'take the cut back');
    await clickAt(await named('snap'));
    await did(`!s.snap && s.status === 'Snapping is off.'`, what + ': Snap, in the rail, to turn snapping off');
    await clickAt(p);
    await did(`${on(V1)}.clips.length === 4`, what + ': a click of the blade beside the playhead to cut the film');
    s = await state();
    check(clipsOn(s, V1)[0].duration === beside, what + ': with snapping off, a cut beside the playhead, at ' + beside + ', was made at ' + clipsOn(s, V1)[0].duration);
    await undo(`${on(V1)}.clips.length === 3`, 'take the cut back');
    await key('n', 0, `s.snap && s.status === 'Snapping is on.'`, 'N to turn snapping on');
    await clickAt(p);
    await did(`${on(V1)}.clips.length === 4 && ${on(V1)}.clips[0].duration === 3000000`, what + ': a click of the blade beside the playhead to cut the film at the playhead');
    // V takes the selection tool again; so does Escape, after the blade was taken in the rail.
    await key('v', 0, `s.tool === 'select' && s.status === ${JSON.stringify(HAND)}`, 'V to take the selection tool');
    await clickAt(await named('blade'));
    await did(`s.tool === 'blade'`, what + ': Blade, in the rail, to take the blade');
    await key('Escape', 0, `s.tool === 'select'`, 'Escape to put the blade down');
    await mouse('mouseMoved', p.x + 40, p.y);
    await until(`${cursor} === 'grab'`, 10000, what + ': the pointer over a clip to show that it can be moved');

    // The film is now in three parts, before the photo. The last part is
    // deleted with the button of the rail, with Backspace and with Delete;
    // the middle one in its menu, and the photo with a key.
    s = await state();
    const [a, mid, rest] = clipsOn(s, V1);
    await select(rest.id);
    await clickAt(await named('delete'));
    await did(`${on(V1)}.clips.length === 3 && s.selected === ''`, what + ': Delete, in the rail, to delete the selected clip');
    await undo(`${on(V1)}.clips.length === 4`, 'bring the clip back');
    await select(rest.id);
    await key('Backspace', 0, `${on(V1)}.clips.length === 3`, 'Backspace to delete the selected clip');
    await undo(`${on(V1)}.clips.length === 4`, 'bring the clip back');
    await select(rest.id);
    await key('Delete', 0, `${on(V1)}.clips.length === 3`, 'Delete to delete the selected clip');
    await menu(await middle(mid.id), 0, 1);
    await did(`${on(V1)}.clips.length === 2`, what + ': Delete, in the menu of a clip, to delete it');
    await select(photo.id);
    await key('Delete', 0, `${on(V1)}.clips.length === 1 && s.duration === 8000000`, 'Delete to delete the selected clip');
    await key('f', 0, 's.zoom > 100 && s.scroll === 0', 'F to show the whole of the film, which is shorter now');

    // The first three seconds of the film are copied, and the sound of the
    // copy is set apart: it becomes a clip on an audio track with room for
    // it, a new one here, and the copy itself is muted. That is one step.
    await menu(await middle(a.id), 4);
    await did(`${on(V1)}.clips.length === 2 && s.status === 'Clip duplicated.'`, what + ': Duplicate clip, in the menu of a clip, to copy it');
    s = await state();
    const b = clipsOn(s, V1)[1];
    check(b.start === 3 * SECOND && b.duration === 3 * SECOND && b.in === 0 && b.assetId === film0.assetId && s.selected === b.id, what + ': the copy of the clip: ' + laid(s));
    await menu(await middle(b.id), 2);
    await did(`s.tracks.length === 5 && s.status === 'Audio detached to A2. The video clip is muted.'`, what + ': Detach audio, in the menu of a clip, to set its sound apart');
    s = await state();
    const A2 = s.tracks[3].id, apart = clipsOn(s, A2)[0];
    results.cut.detached = laid(s);
    check(s.tracks[3].kind === 'audio' && labels(s) === 'Text V1 A1 A2 Music' && !!apart && apart.assetId === film0.assetId && apart.start === b.start && apart.in === b.in && apart.duration === b.duration &&
      clipsOn(s, V1)[1].muted === true && !clipsOn(s, V1)[0].muted && s.selected === apart.id, what + ': the sound of the clip, set apart: ' + results.cut.detached);
    await undo(`s.tracks.length === 4 && !${clip(b.id)}.muted`, 'put the sound back in its clip');
    await key('z', CTRL | SHIFT, `s.tracks.length === 5 && ${clip(b.id)}.muted === true && ${on(A2)}.clips.length === 1`, 'Ctrl+Shift+Z to set the sound apart again');
    // The menu of the muted clip lets it sound again, and mutes it once more.
    await menu(await middle(b.id), 2);
    await did(`!${clip(b.id)}.muted && s.status === 'The clip sounds again.'`, what + ': Unmute clip, in the menu of a clip, to let it sound');
    await menu(await middle(b.id), 3);
    await did(`${clip(b.id)}.muted === true && s.status === 'The clip is muted.'`, what + ': Mute clip, in the menu of a clip, to mute it');

    // A second video track, above the first: the photo is dragged from the
    // media list onto it, and lands at the playhead it is dropped beside.
    await clickAt(await named('add-video'));
    await did(`s.tracks.length === 6 && s.status === 'Added track V2. Its clips draw over the tracks below it.'`, what + ': + Video to add a video track');
    s = await state();
    const V2 = s.tracks[1].id;
    check(labels(s) === 'Text V2 V1 A1 A2 Music' && s.tracks[1].kind === 'video', what + ': the tracks, with a second one for pictures: ' + labels(s));
    await key('Home', 0, 's.playhead === 0', 'Home to go to the start of the film');
    await key('ArrowRight', SHIFT, 's.playhead === 1000000', 'Shift+Right to step a second');
    await key('ArrowRight', SHIFT, 's.playhead === 2000000', 'Shift+Right to step a second');
    await clickAt(await named('filter-image'));
    await did(`s.listed === 1 && ('card:${photo.assetId}' in s.places) && !('card:${film0.assetId}' in s.places)`, what + ': Image to list the photo alone');
    {
      const { s: now, at } = await drawn(), card = now.places['card:' + photo.assetId], to = await spot(V2, 2 * SECOND);
      await dragTo({ x: at.x + card.x + 60, y: at.y + card.y + 26 }, { x: to.x + 5, y: to.y }, 20);
    }
    await did(`${on(V2)}.clips.length === 1`, what + ': the card of the photo, dropped on the second video track, to put the photo there');
    s = await state();
    const over = clipsOn(s, V2)[0];
    check(over.assetId === photo.assetId && over.start === 2 * SECOND && over.duration === 5 * SECOND && s.status === 'Added to V2 at 0:02.0.' && s.selected === over.id, what + ': the photo, dropped on the second video track: ' + laid(s) + ' ' + s.status);
    await clickAt(await named('filter-all'));
    await did(`s.listed === 4 && ('card:${film0.assetId}' in s.places)`, what + ': All to list every file');

    // The sound that was set apart is dragged a second on: its end snaps to the end of the photo.
    {
      const from = await middle(apart.id);
      await dragTo(from, { x: from.x + s.zoom + 3, y: from.y });
    }
    await did(`${clip(apart.id)}.start === 4000000`, what + ': the sound set apart, dragged a second on, to snap to the end of the photo');

    // Fades are drawn out by the handles at the top corners of a clip, as
    // long as the handle is dragged far: the first clip comes up from
    // black, the photo comes and goes over the film, the voice comes up.
    const fade = async (id, end, px) => {
      const now = await state(), { track, clip: c } = find(now, id), edge = await spot(track, end === 'in' ? c.start : c.start + c.duration, FADE_TOP);
      const from = { x: Math.round(edge.x) + (end === 'in' ? FADE_INSET : -FADE_INSET), y: Math.round(edge.y) }, want = span(now, px);
      await mouse('mouseMoved', from.x, from.y + 14);
      await mouse('mouseMoved', from.x, from.y);
      await until(`${cursor} === 'ew-resize'`, 10000, what + ': the pointer over the handle of a fade to show that it is dragged sideways');
      await dragTo(from, { x: from.x + (end === 'in' ? px : -px), y: from.y });
      await did(`${clip(id)}.${end === 'in' ? 'fadeIn' : 'fadeOut'} === ${want}`, what + ': the handle of a fade, dragged ' + px + ' pixels, to make a fade of ' + want);
      return want;
    };
    const second = Math.round((await state()).zoom);
    const fades = { a: await fade(a.id, 'in', second), in: await fade(over.id, 'in', second), out: await fade(over.id, 'out', second), voice: await fade(voice.id, 'in', 2 * second) };
    results.cut.fades = fades;
    // The menu of a clip that fades takes its fades off, and Undo puts them back.
    await menu(await middle(voice.id), 0, 2);
    await did(`!${clip(voice.id)}.fadeIn && s.status === 'Fades removed.'`, what + ': Reset fades, in the menu of a clip, to take its fades off');
    await undo(`${clip(voice.id)}.fadeIn === ${fades.voice}`, 'put the fade back');
    s = await state();
    results.cut.film = laid(s);
    check(s.duration === 8 * SECOND && s.clips === 6 && labels(s) === 'Text V2 V1 A1 A2 Music', what + ': the film, cut: ' + results.cut.film);

    // What the film shows at a time: a clip alone fades from black and to
    // black, and one over another fades over it.
    const shown = (t) => {
      const base = t < 6 * SECOND ? RED.map((v) => v * (t < 3 * SECOND ? ease(t / fades.a) : 1)) : [0, 0, 0];
      if (t < 2 * SECOND || t >= 7 * SECOND) return base.map(Math.round);
      const k = Math.min(ease((t - 2 * SECOND) / fades.in), ease((7 * SECOND - t) / fades.out));
      return base.map((v, i) => Math.round(v * (1 - k) + YELLOW[i] * k));
    };
    const moments = [0.5, 1.5, 2.5, 4.5, 6.5, 7.5];
    results.cut.preview = [];
    for (const m of moments) {
      const t = await seekTo(m * SECOND, what), want = shown(t);
      await until(`(() => { const p = ${inPage.pixel}; return !!p && ${JSON.stringify(want)}.every((v, i) => Math.abs(p[i] - v) <= 45); })()`, 30000, what + ': the preview to show about ' + want.join(' ') + ' at ' + t);
      results.cut.preview.push({ at: t, want, shows: await ev(inPage.pixel) });
    }

    // What sounds while the film plays, four seconds in: the voice, the
    // sound that was set apart and the music, each from its own track, and
    // not the copy it was taken from. With the music track muted, by the
    // mark in its header, one less.
    const sounding = async () => {
      await seekTo(4.2 * SECOND, what);
      await key(' ', 0, 's.playing', 'Space to play');
      let most = 0;
      for (let i = 0; i < 12; i++) { most = Math.max(most, await ev(`SSVE.probe().sounding`)); await sleep(100); }
      await key(' ', 0, '!s.playing', 'Space to pause');
      return most;
    };
    results.cut.sounding = [await sounding()];
    await clickAt(await onHeader(MUSIC, true));
    await did(`${on(MUSIC)}.muted && s.status === 'Music is muted.'`, what + ': the mark in the header of the music track to mute it');
    results.cut.sounding.push(await sounding());
    check(results.cut.sounding[0] === 3 && results.cut.sounding[1] === 2, what + ': while the film plays, ' + results.cut.sounding.join(' and then ') + ' sounds are heard, not 3 and then 2');

    // While the playhead is dragged along a playing film nothing sounds,
    // and the picture follows the playhead; let go, the film plays on, with
    // its sound, from where the playhead was left.
    await key('Home', 0, 's.playhead === 0', 'Home to go to the start of the film');
    await press(' ');
    await until(`SSVE.probe().sounding > 0 && ${inPage.state}.playing`, 15000, what + ': the film to play with its sound');
    const held = [];
    const note = async (p) => { const want = await timeAt(p.x), now = await state(), probe = await ev(`SSVE.probe()`); held.push({ want, playhead: now.playhead, film: now.playing, ...probe }); };
    const stops = [await onRuler(1 * SECOND), await onRuler(2.5 * SECOND), await onRuler(4.5 * SECOND)];
    await mouse('mouseMoved', stops[0].x, stops[0].y);
    await mouse('mousePressed', stops[0].x, stops[0].y);
    await note(stops[0]);
    for (let i = 1; i < stops.length; i++) {
      for (let k = 1; k <= 6; k++) { await mouse('mouseMoved', Math.round(stops[i - 1].x + ((stops[i].x - stops[i - 1].x) * k) / 6), stops[i].y, { held: true }); await sleep(30); }
      await note(stops[i]);
    }
    const left = await timeAt(stops[2].x);
    await until(`(() => { const p = ${inPage.pixel}; return !!p && ${JSON.stringify(shown(left))}.every((v, i) => Math.abs(p[i] - v) <= 45); })()`, 30000, what + ': the picture to follow the playhead while it is dragged');
    await sleep(400); // the film waits under a playhead that is held still
    await note(stops[2]);
    await mouse('mouseReleased', stops[2].x, stops[2].y);
    const letGo = await state();
    await until(`(() => { const p = SSVE.probe(), s = ${inPage.state}; return !p.scrubbing && p.playing && p.sounding > 0 && s.playing && s.playhead > ${left}; })()`, 15000, what + ': the film to play on, with its sound, when the playhead is let go');
    await key(' ', 0, '!s.playing', 'Space to pause');
    results.cut.scrub = { held, letGo: letGo.playhead, paused: (await state()).playhead };
    check(held.length === 4 && held.every((h) => h.scrubbing && !h.playing && h.sounding === 0 && h.film && h.playhead === h.want), what + ': while the playhead was dragged along the playing film: ' + JSON.stringify(held));
    check(letGo.playing && letGo.playhead >= left && letGo.playhead < left + 1.5 * SECOND && results.cut.scrub.paused > left && results.cut.scrub.paused < 8 * SECOND && (await ev(`SSVE.probe().sounding`)) === 0,
      what + ': let go at ' + left + ', the film played on from ' + letGo.playhead + ' and was paused at ' + results.cut.scrub.paused);
    // Dragged along a film that stands still, the playhead is as silent, and the film stays still.
    await mouse('mouseMoved', stops[1].x, stops[1].y);
    await mouse('mousePressed', stops[1].x, stops[1].y);
    const still = { ...(await ev(`SSVE.probe()`)), film: (await state()).playing };
    await mouse('mouseReleased', stops[1].x, stops[1].y);
    await until(`!SSVE.probe().scrubbing`, 10000, what + ': the playhead to be let go');
    check(still.scrubbing && still.sounding === 0 && !still.film && !(await state()).playing && (await ev(`SSVE.probe().sounding`)) === 0, what + ': while the playhead was dragged along the film standing still: ' + JSON.stringify(still));

    // The film, exported: the pictures with their fades, one over the
    // other, and the sound of every track that is not muted, each clip
    // with its fade and none where it was muted.
    const made = await exportFilm(seen, what);
    results.cut.status = await ev(inPage.status);
    results.cut.exported = describe(made);
    await setFiles('#smoke-film', [made]);
    // What is listened for: the tone of the film in its first clip, at full
    // and while that clip fades in; under the copy, which is muted, before
    // its sound that was set apart begins, while that sounds, and after the
    // copy has ended; the voice at full, at the start and in the middle of
    // its fade, and after its clip; and the music, whose track is muted.
    const tones = [[440, 1.3, 2.8], [440, 0.05, 0.3], [440, 3.15, 3.85], [440, 4.3, 5.7], [440, 6.15, 6.85], [660, 3, 5.5], [660, 0.05, 0.4], [660, 0.9, 1.1], [660, 6.3, 7.7], [990, 0.5, 7.5]];
    const w = results.cut.played = await ev(`${inPage.watch}(${JSON.stringify(moments)}, null, null, ${JSON.stringify(tones)})`);
    {
      const f = results.cut.exported, v = f.tracks.vide, sound = f.tracks.soun;
      check(/^Exported ssve-export\.mp4 \(/.test(results.cut.status), what + ': the status says: ' + results.cut.status);
      check(!!v && v.codec === 'avc1' && v.samples === 240 && Math.abs(v.seconds - 8) < 0.05, what + ': the video track is ' + JSON.stringify(v));
      check(!!sound && sound.samples > 100 && Math.abs(sound.seconds - 8) < 0.2, what + ': the sound track is ' + JSON.stringify(sound));
      check(Math.abs(w.seconds - 8) < 0.2 && w.width === 1280 && w.height === 720, what + ': the film plays as ' + JSON.stringify(w));
      const want = moments.map((m) => shown(m * SECOND));
      check(w.colors.every((c, i) => about(c, want[i])), what + ': the film shows ' + JSON.stringify(w.colors) + ' at ' + moments.join(', ') + ' s, not about ' + JSON.stringify(want));
      const [film, rising, under, apartNow, after, said, saidEarly, saidHalf, saidAfter, played] = (w.sound && w.sound.tones) || [];
      check(film > 0.15 && rising < 0.35 * film, what + ': the sound of the first clip, which fades in with its picture, is ' + film + ', and ' + rising + ' at its start');
      check(under < 0.05 * film && apartNow > 0.7 * film && apartNow < 1.4 * film && after > 0.7 * film && after < 1.4 * film,
        what + ': the sound set apart from the muted copy is ' + under + ' before it begins, ' + apartNow + ' under the copy and ' + after + ' after it, beside ' + film + ' in the first clip');
      check(said > 0.08 && saidEarly < 0.25 * said && saidHalf > 0.3 * said && saidHalf < 0.7 * said && saidAfter < 0.05 * said,
        what + ': the voice is ' + said + ', ' + saidEarly + ' at the start of its fade, ' + saidHalf + ' half way through it and ' + saidAfter + ' after its clip');
      check(played < 0.1 * said, what + ': the music, whose track is muted, is heard: ' + played + ' beside a voice of ' + said);
    }

    // Saved, the project keeps all of it: the tracks in their order, the
    // fades, what is muted, and which sound file is music.
    await toEditor();
    await press('s', CTRL);
    const cutProject = JSON.parse(fs.readFileSync(await download(seen, 'project.ssve.json', 20000), 'utf8'));
    {
      const lane = (id) => cutProject.tracks.find((t) => t.id === id), one = (id) => cutProject.tracks.flatMap((t) => t.clips).find((c) => c.id === id), named = (name) => cutProject.assets.find((x) => x.name === name);
      results.cut.saved = { version: cutProject.version, tracks: cutProject.tracks.map((t) => t.kind + ':' + t.clips.length + (t.muted ? ' muted' : '')).join(', '), music: cutProject.assets.filter((x) => x.music).map((x) => x.name).join(' ') };
      check(cutProject.version === 2 && results.cut.saved.tracks === 'text:0, video:1, video:2, audio:1, audio:1, music:1 muted' && results.cut.saved.music === 'soundtrack.wav' && !named('voice-over.wav').music,
        what + ': the saved project: ' + JSON.stringify(results.cut.saved));
      check(one(a.id).fadeIn === fades.a && !one(a.id).muted && one(b.id).muted === true && one(over.id).fadeIn === fades.in && one(over.id).fadeOut === fades.out && one(voice.id).fadeIn === fades.voice &&
        one(apart.id).start === 4 * SECOND && lane(A2).clips.length === 1 && lane(V2).clips[0].id === over.id, what + ': the clips of the saved project: ' + JSON.stringify(cutProject.tracks));
    }
  }

  /* 10. Another language: chosen in the editor it is spoken at once and the project stays; the pages keep it, or speak the language of the browser. */
  {
    const speaks = `({ html: document.documentElement.lang, kept: localStorage.getItem('ssve-lang'), picked: document.getElementById('lang') ? document.getElementById('lang').value : '',
      play: document.getElementById('btn-play') ? document.getElementById('btn-play').textContent : '', heading: document.querySelector('h1') ? document.querySelector('h1').textContent : '' })`;
    const choose = (code) => ev(`(() => { const pick = document.getElementById('lang'); pick.value = ${JSON.stringify(code)}; pick.dispatchEvent(new Event('change', { bubbles: true })); })()`);
    const project = (s) => JSON.stringify([s.tracks.map((t) => [t.id, t.kind, t.muted, t.volume, t.clips]), s.clips, s.assets, s.playhead, s.duration, s.dirty, s.canUndo, s.canRedo, s.selected, s.zoom, s.width, s.height]);
    const before = await state(), english = await ev(speaks);
    check(english.html === 'en' && english.kept === null && english.picked === 'en' && english.play === 'Play' && before.language === 'en', 'the language before any is chosen: ' + JSON.stringify(english));
    // Spanish, chosen in the editor: the page and the editor speak it at once, and the film is as it was.
    await choose('es');
    await did(`s.language === 'es' && s.status === 'Idioma: Español.'`, 'the editor to speak Spanish');
    const spanish = await ev(speaks), after = await state();
    results.language = { chosen: spanish, tracks: after.tracks.map((t) => t.label).join(' '), status: await ev(inPage.status) };
    check(spanish.html === 'es' && spanish.kept === 'es' && spanish.picked === 'es' && spanish.play === 'Reproducir' && results.language.status === 'Idioma: Español.' && results.language.tracks === 'Texto V2 V1 A1 A2 Música' &&
      (await ev(`document.querySelector('#bar button[data-cmd="export"]').textContent.trim()`)) === 'Exportar…', 'Spanish, chosen in the editor: ' + JSON.stringify(results.language));
    check(project(after) === project(before), 'choosing a language changed the project: ' + project(before) + ' became ' + project(after));
    // The editor goes on in that language: what it says, and what Undo takes back.
    await toEditor();
    await key('n', 0, `!s.snap && s.status === 'El imán está desactivado.'`, 'N to turn snapping off, said in Spanish');
    await key('n', 0, `s.snap && s.status === 'El imán está activado.'`, 'N to turn snapping on, said in Spanish');
    // The landing page speaks the language that was chosen; French, chosen there, is the language the editor starts in.
    await navigate(base + '/');
    await until(`document.documentElement.lang === 'es'`, 10000, 'the landing page to speak Spanish');
    const landing = await ev(speaks);
    await choose('fr');
    await until(`document.documentElement.lang === 'fr'`, 10000, 'the landing page to speak French');
    const french = await ev(speaks);
    results.language.landing = { spanish: landing, french };
    check(landing.picked === 'es' && landing.heading === 'Edición sencilla de vídeo, en tu navegador.' && french.kept === 'fr' && french.picked === 'fr' && french.heading !== landing.heading && french.heading === 'Montage vidéo simple, dans votre navigateur.',
      'the landing page, in the language chosen: ' + JSON.stringify(results.language.landing));
    await editor(base, 'Prêt. Appuyez sur ? pour les raccourcis clavier.');
    results.language.editor = { ...(await ev(speaks)), language: (await state()).language, tracks: (await state()).tracks.map((t) => t.label).join(' ') };
    check(results.language.editor.html === 'fr' && results.language.editor.picked === 'fr' && results.language.editor.language === 'fr' && results.language.editor.play === 'Lecture' && results.language.editor.tracks === 'Texte V1 A1 Musique',
      'the editor, opened after French was chosen: ' + JSON.stringify(results.language.editor));
    // With no language chosen the pages speak the first language of the
    // browser that they know, and English when they know none of them.
    const { userAgent } = await browser('Browser.getVersion');
    const browserSpeaks = (list) => send('Emulation.setUserAgentOverride', { userAgent, acceptLanguage: list });
    await ev(`localStorage.removeItem('ssve-lang')`);
    await browserSpeaks('nl-NL,nl');
    await navigate(base + '/404.html');
    const other = await ev(speaks);
    await browserSpeaks('nl-NL,pt-BR,pt,en');
    await navigate(base + '/');
    const portuguese = await ev(speaks);
    await editor(base, 'Pronto. Pressione ? para ver os atalhos de teclado.');
    const portugueseEditor = { ...(await ev(speaks)), language: (await state()).language };
    results.language.browser = { other, portuguese, editor: portugueseEditor };
    check(other.html === 'en' && other.heading === 'Page not found' && other.kept === null && portuguese.html === 'pt' && portuguese.picked === 'pt' && portuguese.kept === null &&
      portugueseEditor.html === 'pt' && portugueseEditor.language === 'pt' && portugueseEditor.play === 'Reproduzir' && portugueseEditor.kept === null, 'the language of the browser: ' + JSON.stringify(results.language.browser));

    /* Catalan, Chinese (Simplified and Traditional), Japanese and Korean: the browser asks for them by their tags, and the
       picker offers each by its own name. What the landing page and the editor say in them is drawn with the fonts of the
       browser's system, which this check does not judge. */
    const heading = { ca: 'Edició de vídeo senzilla, al teu navegador.', 'zh-Hans': '简单的视频编辑，就在你的浏览器里。', 'zh-Hant': '簡單的影片編輯，就在你的瀏覽器裡。', ja: 'ブラウザの中で、かんたん動画編集。', ko: '브라우저에서 바로, 간단한 동영상 편집.' };
    const play = { ca: 'Reprodueix', 'zh-Hans': '播放', 'zh-Hant': '播放', ja: '再生', ko: '재생' };
    const ready = { ca: 'A punt. Prem ? per veure les dreceres de teclat.', 'zh-Hans': '已就绪。按 ? 查看键盘快捷键。', 'zh-Hant': '已就緒。按 ? 查看鍵盤快速鍵。', ja: '準備ができました。? キーでキーボードショートカットを表示します。', ko: '준비됐습니다. ?를 누르면 키보드 단축키를 볼 수 있습니다.' };
    const asks = [['ca-ES,es', 'ca'], ['ca-AD', 'ca'], ['ca', 'ca'], ['zh-TW,zh', 'zh-Hant'], ['zh-HK', 'zh-Hant'], ['zh-MO', 'zh-Hant'], ['zh-Hant', 'zh-Hant'], ['zh-Hant-CN', 'zh-Hant'],
      ['zh', 'zh-Hans'], ['zh-CN,zh', 'zh-Hans'], ['zh-SG', 'zh-Hans'], ['zh-Hans', 'zh-Hans'], ['zh-Hans-TW', 'zh-Hans'], ['ja', 'ja'], ['ja-JP,en', 'ja'], ['ko', 'ko'], ['ko-KR,en-US', 'ko']];
    const asked = {};
    for (const [list, want] of asks) {
      await browserSpeaks(list);
      await navigate(base + '/');
      const got = await ev(speaks);
      asked[list] = got.html + ':' + got.picked;
      check(got.html === want && got.picked === want && got.kept === null && got.heading === heading[want], 'a browser that asks for ' + list + ' is spoken to in ' + want + ': ' + JSON.stringify(got));
    }
    results.language.asks = asked;
    // The picker names every language in its own words, and what it chooses is kept, in the page and in the editor.
    await browserSpeaks('en-US');
    await navigate(base + '/');
    const names = await ev(`Array.from(document.querySelectorAll('#lang option')).map((o) => o.value + '=' + o.textContent + ':' + o.lang).join(' ')`);
    check(names === 'en=English:en ca=Català:ca es=Español:es fr=Français:fr de=Deutsch:de pt=Português:pt it=Italiano:it zh-Hans=简体中文:zh-Hans zh-Hant=繁體中文:zh-Hant ja=日本語:ja ko=한국어:ko', 'the languages on offer: ' + names);
    const wide = await ev(`document.documentElement.scrollWidth <= document.documentElement.clientWidth`);
    check(wide, 'the landing page scrolls sideways in English');
    for (const lang of Object.keys(heading)) {
      await choose(lang);
      await until(`document.documentElement.lang === ${JSON.stringify(lang)}`, 10000, 'the landing page to speak ' + lang);
      const landed = await ev(speaks);
      check(landed.kept === lang && landed.picked === lang && landed.heading === heading[lang] && await ev(`document.documentElement.scrollWidth <= document.documentElement.clientWidth`), 'the landing page, in ' + lang + ': ' + JSON.stringify(landed));
      await editor(base, ready[lang]);
      const there = { ...(await ev(speaks)), language: (await state()).language, label: await ev(`document.querySelector('#bar button[data-cmd="export"]').textContent.trim()`) };
      check(there.html === lang && there.language === lang && there.play === play[lang] && there.kept === lang && there.label !== 'Export…', 'the editor, opened after ' + lang + ' was chosen: ' + JSON.stringify(there));
      // Chosen in the editor, the language is spoken at once, and the picker of the page names it.
      await choose('en');
      await did(`s.language === 'en'`, 'the editor to speak English again');
      await choose(lang);
      await did(`s.language === ${JSON.stringify(lang)}`, 'the editor to speak ' + lang + ' when the page chose it');
      await navigate(base + '/');
    }
    await ev(`localStorage.removeItem('ssve-lang')`);
    await editor(base);
  }

  /* 11. Aspect ratio presets (4:5, 9:16) and clip transforms (Fit/Fill, Rotate 90°, Flip H/V, Reset). */
  {
    const what = 'transform';
    const RED = [224, 0, 0], GREEN = [0, 192, 0], BLUE = [0, 0, 224], YELLOW = [224, 224, 0];
    const quads = [[0.2, 0.2], [0.8, 0.2], [0.2, 0.8], [0.8, 0.8]];
    // Four-quadrant 640x360 (16:9) picture: TL red, TR green, BL blue, BR yellow.
    await ev(`(async () => {
      const c = document.createElement('canvas'); c.width = 640; c.height = 360;
      const x = c.getContext('2d');
      x.fillStyle = '#e00000'; x.fillRect(0, 0, 320, 180);
      x.fillStyle = '#00c000'; x.fillRect(320, 0, 320, 180);
      x.fillStyle = '#0000e0'; x.fillRect(0, 180, 320, 180);
      x.fillStyle = '#e0e000'; x.fillRect(320, 180, 320, 180);
      const file = new File([await new Promise((r) => c.toBlob(r, 'image/png'))], 'quads.png', { type: 'image/png' });
      ${inPage.choose}('file-input', [file]);
    })()`);
    await did('s.clips === 1', what + ': quads picture to be added', 30000);
    const clipId = clipsOn(await state(), 'video-1')[0].id;
    // Deselect to show film aspect ratio presets in the Inspector.
    await toEditor();
    await key('Escape', 0, `s.selected === ''`, what + ': Escape to inspect the film');
    await clickAt(await named('format-4:5'));
    await did('s.width === 1080 && s.height === 1350', what + ': 4:5 preset in Inspector');
    await until(`(() => { const p = ${inPage.seen}([[0.5, 0.5]], [0, 0, 0]); return !!p && Math.abs(p.shape - 4 / 5) < 0.02; })()`, 20000, what + ': preview to frame 4:5 portrait');
    await clickAt(await named('format-9:16'));
    await did('s.width === 1080 && s.height === 1920', what + ': 9:16 preset in Inspector');
    const seenQuads = `${inPage.seen}(${JSON.stringify([...quads, [0.5, 0.08]])}, [0, 0, 0])`;
    await until(`(() => { const p = ${seenQuads}; return !!p && Math.abs(p.shape - 9 / 16) < 0.02 && p.spots[4][0] + p.spots[4][1] + p.spots[4][2] < 40; })()`, 20000, what + ': preview to letterbox 16:9 clip inside 9:16 Fit');

    // Select the clip to open Transform controls in the Inspector.
    await clickAt(await spot('video-1', 2 * SECOND));
    await did(`s.selected === ${JSON.stringify(clipId)}`, what + ': click clip to open Inspector');
    // Toggle Fill: letterbox bar at top disappears, top-left is red and top-right is green.
    await clickAt(await named('transform-fill'));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[0].transform?.scale === 'fill'`, what + ': Fill button');
    await until(`(() => { const p = ${seenQuads}; return !!p && p.spots[0][0] > 150 && p.spots[1][1] > 140 && p.spots[2][2] > 150 && p.spots[3][0] > 150 && p.spots[3][1] > 150; })()`, 20000, what + ': Fill to cover 9:16 frame without black bars');
    // Rotate 90° CW + Flip H + Flip V -> TL green, TR yellow, BL red, BR blue.
    await clickAt(await named('transform-rot-cw'));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[0].transform?.rotation === 90`, what + ': Rotate CW');
    await clickAt(await named('transform-flip-h'));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[0].transform?.flipH === true`, what + ': Flip H');
    await clickAt(await named('transform-flip-v'));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[0].transform?.flipV === true`, what + ': Flip V');
    await until(`(() => { const p = ${seenQuads}; return !!p && p.spots[0][1] > 140 && p.spots[1][0] > 150 && p.spots[1][1] > 150 && p.spots[2][0] > 150 && p.spots[3][2] > 150; })()`, 20000, what + ': preview to show rotated and flipped quadrants');
    const previewTr = await ev(seenQuads);

    // Export MP4 and verify exported pixels match live preview exactly.
    const trFile = await exportFilm(seen, 'transformed 9:16');
    await setFiles('#smoke-film', [trFile]);
    const w = await ev(`${inPage.watch}([1.0], ${JSON.stringify(quads)})`);
    results.transform = { preview: previewTr.spots.slice(0, 4), exported: { width: w.width, height: w.height, spots: w.spots[0] } };
    check(w.width === 1080 && w.height === 1920, what + ': exported size ' + w.width + 'x' + w.height);
    check(near(w.spots[0][0], GREEN) && near(w.spots[0][1], YELLOW) && near(w.spots[0][2], RED) && near(w.spots[0][3], BLUE),
      what + ': exported quadrants ' + JSON.stringify(w.spots[0]) + ' do not match preview ' + JSON.stringify(previewTr.spots.slice(0, 4)));

    // Reset clears the transform, and Ctrl+Z brings it back.
    await clickAt(await named('transform-reset'));
    await did(`!s.tracks.find((t) => t.id === 'video-1').clips[0].transform`, what + ': Reset transform');
    await toEditor();
    await key('z', CTRL, `s.tracks.find((t) => t.id === 'video-1').clips[0].transform?.rotation === 90`, what + ': Ctrl+Z to restore transform');
  }


  /* 12. A lower third and a title: their look, their words, their fades, in the preview and in the film. */
  {
    const what = 'text';
    const lum = (c) => (c[0] + c[1] + c[2]) / 3;
    const within = (v, lo, hi) => typeof v === 'number' && v >= lo && v <= hi;
    // In a window of 1440 by 900, in which all of the inspector of a text is in view.
    await send('Emulation.setDeviceMetricsOverride', { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
    // A picture of mid, plain blue (lighter than any backdrop, darker than any word) as the film.
    await editor(base);
    await ev(`(async () => {
      const c = document.createElement('canvas'); c.width = 1280; c.height = 720;
      const x = c.getContext('2d'); x.fillStyle = '#3c82d2'; x.fillRect(0, 0, 1280, 720);
      ${inPage.choose}('file-input', [new File([await new Promise((r) => c.toBlob(r, 'image/png'))], 'sea.png', { type: 'image/png' })]);
    })()`);
    await did('s.clips === 1', what + ': the picture to be added', 30000);

    // A text is added from the right click on the text track, at the place of the click.
    await openMenu(await spot('text-1', 3 * SECOND));
    await press('ArrowDown'); await sleep(70);
    await press('Enter');
    await did(`s.clips === 2 && s.tracks[0].clips.length === 1`, what + ': "Add text here" to add a text on the text track');
    const made = clipsOn(await state(), 'text-1')[0];
    check(Math.abs(made.start - 3 * SECOND) < SECOND / 4 && made.overlay.text === 'Your title' && made.overlay.valign === 'bottom' && !made.overlay.style, what + ': the text the track menu adds: ' + JSON.stringify(made));
    await click('button[data-cmd="undo"]');
    await did('s.clips === 1', what + ': Undo to take the text away');
    await click('button[data-cmd="redo"]');
    await did('s.clips === 2', what + ': Redo to bring the text back');
    await click('button[data-cmd="undo"]');
    await did('s.clips === 1', what + ': Undo to take the text away again');

    // The same text, from the bar, at the start of the film: it is selected, and the inspector is its own.
    await toEditor();
    await key('Home', 0, 's.playhead === 0', what + ': Home to go to the start');
    await ev("SSVEGo.command('text')", true);
    await did('s.clips === 2', what + ': Add text to add a text');
    const id = clipsOn(await state(), 'text-1')[0].id;
    await did(`s.selected === ${JSON.stringify(id)} && 'text-preset-1' in s.places && !('transform-fit' in s.places)`, what + ': the inspector of a text, which has no transform');

    // A preset is one click: the lower third stands bottom left, on a bar.
    await clickAt(await named('text-preset-1'));
    await did(`(() => { const o = s.tracks[0].clips[0].overlay; return o.style === 'lower' && o.align === 'left' && o.valign === 'bottom' && o.plate === 'bar' && o.backdrop === true && o.x === 0.07 && o.y === 0.93 && o.color === '#ffffff'; })()`, what + ': Lower third to set the look of a lower third');
    // Every field stays open to change, and each change is a step of history.
    await clickAt(await named('text-backdrop-1'));
    await did(`(() => { const o = s.tracks[0].clips[0].overlay; return o.backdrop === true && !o.plate && o.style === 'lower'; })()`, what + ': a dark backdrop after the preset');
    await clickAt(await named('text-backdrop-2'));
    await did(`(() => { const o = s.tracks[0].clips[0].overlay; return o.backdrop === true && o.plate === 'light' && o.color === '#16130c'; })()`, what + ': a light backdrop, and the ink that reads on it');
    await clickAt(await named('text-backdrop-3'));
    await did(`(() => { const o = s.tracks[0].clips[0].overlay; return o.plate === 'bar' && o.color === '#ffffff'; })()`, what + ': the bar, with white words again');
    await clickAt(await named('text-color-2'));
    await did(`s.tracks[0].clips[0].overlay.color === '#fbbf24'`, what + ': the amber swatch');
    await click('button[data-cmd="undo"]');
    await did(`s.tracks[0].clips[0].overlay.color === '#ffffff'`, what + ': Undo to take the colour back');
    await clickAt(await named('text-column-2'));
    await did(`(() => { const o = s.tracks[0].clips[0].overlay; return o.align === 'right' && o.x === 0.93 && o.style === 'lower'; })()`, what + ': right alignment after the preset');
    await clickAt(await named('text-column-0'));
    await did(`s.tracks[0].clips[0].overlay.align === 'left' && s.tracks[0].clips[0].overlay.x === 0.07`, what + ': left alignment again');

    // The words, of two lines: typed in the field, Enter for the line break.
    await clickAt(await named('text-words'));
    await press('a', CTRL);
    await send('Input.insertText', { text: 'Jane Doe' });
    await press('Enter');
    await send('Input.insertText', { text: 'Film Director' });
    await did(`s.tracks[0].clips[0].overlay.text === 'Jane Doe\\nFilm Director'`, what + ': two lines of words typed in the field');
    await click('button[data-cmd="undo"]');
    await did(`s.tracks[0].clips[0].overlay.text === 'Your title'`, what + ': Undo to take all the typing back in one step');
    await click('button[data-cmd="redo"]');
    await did(`s.tracks[0].clips[0].overlay.text === 'Jane Doe\\nFilm Director'`, what + ': Redo to bring the typing back');
    const lower = clipsOn(await state(), 'text-1')[0].overlay;
    results.text = { lower };

    // The preview: a quarter of a second in, the backdrop is half in; a second in, it is all in.
    // A click on the clip leaves the field of the words, and keeps the clip selected.
    await clickAt(await spot('text-1', SECOND));
    await did(`s.selected === ${JSON.stringify(id)}`, what + ': a click on the text clip to select it');
    await toEditor();
    for (let i = 0; i < 7; i++) await press('ArrowRight');
    await did('s.playhead > 230000 && s.playhead < 240000', what + ': seven frames on');
    const MID = `${inPage.boxes}(225, 45)`;
    await key('ArrowRight', SHIFT, 's.playhead > 1200000', what + ': a second on');
    await until(`(() => { const r = ${MID}; return !!r && !!r.bright && !!r.shade; })()`, 20000, what + ': the lower third to show in the preview');
    const bar = await ev(MID);
    check(!!bar && !!bar.bright && !!bar.shade, what + ': the preview shows no words or no backdrop: ' + JSON.stringify(bar));
    // Bottom left, inside the safe margin: the backdrop stands 7% in from the left and the bottom, the words inside it.
    const b = bar.shade, w = bar.bright;
    check(within(b.x0, 0.06, 0.08) && within(b.y1, 0.915, 0.94) && b.x1 < 0.55 && b.y0 > 0.77 && w.x0 > b.x0 && w.x1 < b.x1 && w.y0 > b.y0 && w.y1 < b.y1,
      what + ': the preview\'s lower third is not bottom left: backdrop ' + JSON.stringify(b) + ', words ' + JSON.stringify(w));
    // The colors at the left of the backdrop (its bar, and the card beside it) at full and at half.
    const card = [b.x0 + 0.012, (b.y0 + b.y1) / 2], accent = [b.x0 - 0.003, (b.y0 + b.y1) / 2];
    const spotsNow = `${inPage.seen}(${JSON.stringify([card, accent])}, [0, 0, 0])`;
    const full = await ev(spotsNow);
    check(lum(full.spots[0]) < 50 && near(full.spots[1], [212, 144, 42]), what + ': the card and the bar of the lower third at full: ' + JSON.stringify(full.spots));
    await toEditor();
    await key('Home', 0, 's.playhead === 0', what + ': Home to go to the start');
    for (let i = 0; i < 7; i++) await press('ArrowRight');
    await did('s.playhead > 230000 && s.playhead < 240000', what + ': seven frames on, again');
    await until(`(() => { const p = ${spotsNow}; return !!p && p.spots[0][2] < 180 && p.spots[0][2] > 60; })()`, 20000, what + ': the fading lower third to show in the preview');
    const half = await ev(spotsNow);
    // Its fade is half way: what shows of the card is between the film and the card.
    check(lum(half.spots[0]) > lum(full.spots[0]) + 25 && lum(half.spots[0]) < lum([60, 130, 210]) - 25, what + ': mid-fade in the preview: the card is ' + JSON.stringify(half.spots[0]) + ' and at full ' + JSON.stringify(full.spots[0]));
    results.text.preview = { backdrop: b, words: w, card: full.spots[0], mid: half.spots[0], bar: full.spots[1] };

    // The film exported has the same look, at the same place, with the same fade.
    const lowerFilm = await exportFilm(seen, 'lower third');
    await setFiles('#smoke-film', [lowerFilm]);
    const film = await ev(`${inPage.filmBoxes}([0.2333, 1.2333, 4.5], ${JSON.stringify([card])}, 225, 45)`);
    results.text.film = film.map((f) => ({ words: f.bright && { x0: +f.bright.x0.toFixed(3), y0: +f.bright.y0.toFixed(3), x1: +f.bright.x1.toFixed(3), y1: +f.bright.y1.toFixed(3) }, spot: f.spots[0] }));
    {
      const [mid, whole, after] = film, fb = whole.shade, fw = whole.bright;
      check(!!fb && !!fw && within(fb.x0, 0.055, 0.085) && within(fb.y1, 0.91, 0.945) && fb.x1 < 0.56 && fb.y0 > 0.79 && fw.x0 > fb.x0 && fw.x1 < fb.x1 && fw.y0 > fb.y0 && fw.y1 < fb.y1,
        what + ': the exported lower third is not bottom left, inside its backdrop: backdrop ' + JSON.stringify(fb) + ', words ' + JSON.stringify(fw));
      check(lum(whole.spots[0]) < 60 && lum(mid.spots[0]) > lum(whole.spots[0]) + 20 && lum(mid.spots[0]) < lum([60, 130, 210]) - 20,
        what + ': the exported fade: the card is ' + JSON.stringify(mid.spots[0]) + ' at a quarter second and ' + JSON.stringify(whole.spots[0]) + ' at full');
      check(!after.bright && !after.shade && near(after.spots[0], [60, 130, 210]), what + ': the lower third is still there after its clip: ' + JSON.stringify(after));
    }

    /* The title, in a vertical film: long words, wrapped inside the margins, centered. */
    await toEditor();
    await key('Escape', 0, `s.selected === ''`, what + ': Escape to inspect the film');
    await clickAt(await named('format-9:16'));
    await did('s.width === 1080 && s.height === 1920', what + ': the vertical format');
    await toEditor();
    await key('Home', 0, 's.playhead === 0', what + ': Home to go to the start');
    for (let i = 0; i < 3; i++) await key('ArrowRight', SHIFT, `s.playhead === ${(i + 1) * SECOND}`, what + ': a second on');
    await ev("SSVEGo.command('text')", true);
    await did('s.clips === 3', what + ': Add text to add a title');
    const titleId = clipsOn(await state(), 'text-1').find((c) => c.start === 3 * SECOND).id;
    await did(`s.selected === ${JSON.stringify(titleId)} && 'text-preset-0' in s.places`, what + ': the title to be selected');
    await clickAt(await named('text-preset-0'));
    await did(`(() => { const o = s.tracks[0].clips.find((c) => c.id === ${JSON.stringify(titleId)}).overlay; return o.style === 'title' && !o.backdrop && !o.align && !o.valign && o.x === 0.5 && o.y === 0.5 && o.size > 0.04 && o.size < 0.09; })()`, what + ': Title to set the look of a title, smaller in a tall film');
    await clickAt(await named('text-words'));
    await press('a', CTRL);
    await send('Input.insertText', { text: 'A long title that has to wrap inside the margins' });
    await press('Enter');
    await send('Input.insertText', { text: 'Català col·legi 日本語 한국어 中文' });
    await did(`s.tracks[0].clips.find((c) => c.id === ${JSON.stringify(titleId)}).overlay.text === 'A long title that has to wrap inside the margins\\nCatalà col·legi 日本語 한국어 中文'`, what + ': the words of the title');
    await clickAt(await spot('text-1', 4 * SECOND));
    await toEditor();
    await key('ArrowRight', SHIFT, 's.playhead === 4000000', what + ': a second on');
    await until(`(() => { const r = ${inPage.boxes}(225, 45); return !!r && !!r.bright; })()`, 20000, what + ': the title to show in the preview');
    const title = await ev(`${inPage.boxes}(225, 45)`);
    const tw = title && title.bright;
    // Several lines, centered, inside the margins, in the middle of the film.
    check(!!tw && within(tw.x0, 0.065, 0.3) && within(tw.x1, 0.7, 0.935) && Math.abs((tw.x0 + tw.x1) / 2 - 0.5) < 0.04 && tw.y1 - tw.y0 > 0.08 && within((tw.y0 + tw.y1) / 2, 0.4, 0.6),
      what + ': the title in the preview: ' + JSON.stringify(tw));
    results.text.title = { preview: tw };
    const titleFilm = await exportFilm(seen, 'title');
    await setFiles('#smoke-film', [titleFilm]);
    const tf = await ev(`${inPage.filmBoxes}([4.0], [], 225, 45)`);
    const fw2 = tf[0].bright;
    check(!!fw2 && within(fw2.x0, 0.06, 0.3) && within(fw2.x1, 0.7, 0.94) && Math.abs((fw2.x0 + fw2.x1) / 2 - 0.5) < 0.04 && fw2.y1 - fw2.y0 > 0.08 && within((fw2.y0 + fw2.y1) / 2, 0.4, 0.6) &&
      Math.abs(fw2.x0 - tw.x0) < 0.03 && Math.abs(fw2.x1 - tw.x1) < 0.03 && Math.abs(fw2.y0 - tw.y0) < 0.03 && Math.abs(fw2.y1 - tw.y1) < 0.03,
    what + ': the exported title is not the title of the preview: ' + JSON.stringify(fw2) + ' and ' + JSON.stringify(tw));
    results.text.title.film = fw2;

    // The other clips show their transform again; the text's inspector returns with its clip.
    await clickAt(await spot('video-1', SECOND));
    await did(`s.selected !== ${JSON.stringify(titleId)} && 'transform-fit' in s.places && !('text-preset-0' in s.places)`, what + ': a clip of media to have its transform and no text inspector');
    await clickAt(await spot('text-1', 5 * SECOND));
    await did(`s.selected === ${JSON.stringify(titleId)} && 'text-preset-0' in s.places && !('transform-fit' in s.places)`, what + ': the title to have its inspector again');
  }

  /* 13. Clip speed control (2x), Blade split on sped clip, and Freeze frame at playhead. */
  {
    const what = 'speed';
    const RED = [224, 0, 0], GREEN = [0, 192, 0], BLUE = [0, 0, 224];
    const clipFile = path.join(profile, 'speed-clip.mp4');
    fs.copyFileSync(withSound, clipFile);
    await editor(base);
    await setFiles('#file-input', [clipFile]);
    await did('s.clips === 1 && s.duration >= 14900000 && s.duration <= 15200000', what + ': 15s multi-color video to be added', 60000);
    const origClip = clipsOn(await state(), 'video-1')[0];
    const origId = origClip.id, origDur = origClip.duration, halfDur = Math.round(origDur / 2);

    // Select the clip and switch speed to 2x: duration halves.
    await clickAt(await spot('video-1', 2 * SECOND));
    await did(`s.selected === ${JSON.stringify(origId)} && 'speed-2' in s.places && 'speed-freeze' in s.places`, what + ': SPEED inspector controls to appear');
    await clickAt(await named('speed-2'));
    await did(`s.duration === ${halfDur} && s.tracks.find((t) => t.id === 'video-1').clips[0].speed === 2 && s.tracks.find((t) => t.id === 'video-1').clips[0].duration === ${halfDur}`, what + ': 2x speed to halve timeline duration');

    // Live preview at 2x advances source frames twice as fast: 1.25s -> RED, 3.75s -> GREEN, 6.25s -> BLUE.
    const preview2x = [];
    for (const [secAt, wantCol, name] of [[1.25, RED, 'red'], [3.75, GREEN, 'green'], [6.25, BLUE, 'blue']]) {
      await seekTo(Math.round(secAt * SECOND), what + ': seek 2x preview to ' + secAt + 's');
      await until(`(() => { const p = ${inPage.pixel}; return !!p && ${JSON.stringify(wantCol)}.every((v, i) => Math.abs(p[i] - v) <= 60); })()`, 20000, what + ': 2x preview to show ' + name + ' at ' + secAt + 's');
      preview2x.push(await ev(inPage.pixel));
    }

    // Export MP4 at 2x speed and verify duration, frame timing, and 2x-resampled audio (440 Hz -> 880 Hz).
    const fastMp4 = await exportFilm(seen, '2x speed');
    const fastDesc = describe(fastMp4);
    await setFiles('#smoke-film', [fastMp4]);
    const fastWatch = await ev(`${inPage.watch}([1.25, 3.75, 6.25], null, null, [[880, 0.2, 1.3], [440, 0.2, 1.3], [880, 2.0, 3.5]])`);
    check(!!fastDesc.tracks.vide && Math.abs(fastDesc.tracks.vide.seconds - halfDur / SECOND) < 0.08, what + ': 2x exported video track: ' + JSON.stringify(fastDesc.tracks.vide));
    check(Math.abs(fastWatch.seconds - halfDur / SECOND) < 0.2 && near(fastWatch.colors[0], RED) && near(fastWatch.colors[1], GREEN) && near(fastWatch.colors[2], BLUE),
      what + ': 2x exported frames: ' + JSON.stringify(fastWatch.colors) + ' duration ' + fastWatch.seconds);
    {
      const [dblTone, origTone, afterTone] = (fastWatch.sound && fastWatch.sound.tones) || [];
      check(dblTone > 0.12 && origTone < 0.05 && afterTone < 0.05,
        what + ': 2x exported audio tones (880Hz early, 440Hz early, 880Hz late): ' + JSON.stringify(fastWatch.sound));
    }

    // Split the 2x clip with Blade at ~2.5s and verify both halves keep speed=2 and exact source In.
    await toEditor();
    await key('c', 0, `s.tool === 'blade'`, what + ': C to select Blade tool');
    await seekTo(Math.round(2.5 * SECOND), what + ': seek to 2.5s for Blade cut');
    const cutAt = (await state()).playhead;
    await clickAt(await spot('video-1', cutAt));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips.length === 2`, what + ': Blade to split 2x clip');
    {
      const [left, right] = clipsOn(await state(), 'video-1');
      check(left.speed === 2 && right.speed === 2 && left.duration === cutAt && right.start === cutAt && right.in === left.duration * 2,
        what + ': split 2x clips: ' + JSON.stringify([left, right]));
    }
    await toEditor();
    await key('v', 0, `s.tool === 'select'`, what + ': V to return to Select tool');
    await key('z', CTRL, `s.tracks.find((t) => t.id === 'video-1').clips.length === 1 && s.duration === ${halfDur}`, what + ': Ctrl+Z to undo Blade split');

    // Freeze frame at playhead (~3.75s, inside GREEN) inserts a 2.0s frozen segment holding GREEN.
    await clickAt(await spot('video-1', 2 * SECOND));
    await did(`s.selected === ${JSON.stringify(origId)}`, what + ': re-select 2x clip before freeze');
    const freezePos = await seekTo(Math.round(3.75 * SECOND), what + ': seek to 3.75s (GREEN) for Freeze frame');
    await clickAt(await named('speed-freeze'));
    const frzTotal = halfDur + 2 * SECOND;
    await did(`s.tracks.find((t) => t.id === 'video-1').clips.length === 3 && s.duration === ${frzTotal}`, what + ': Freeze frame to split and insert 2.0s freeze clip');
    const frzClips = clipsOn(await state(), 'video-1');
    const frz = frzClips[1];
    check(frz.freeze === true && frz.start === freezePos && frz.duration === 2 * SECOND && frz.in === freezePos * 2 &&
      frzClips[2].start === freezePos + 2 * SECOND && frzClips[2].speed === 2 && (await state()).selected === frz.id,
      what + ': freeze frame layout: ' + JSON.stringify(frzClips));
    await did(`!('speed-2' in s.places) && 'transform-fit' in s.places`, what + ': Freeze clip Inspector hides SPEED and keeps TRANSFORM');

    // Live preview holds exact GREEN across the full 2.0s freeze segment and BLUE in the rippled right half.
    const previewFreeze = [];
    for (const [secAt, wantCol, name] of [
      [(freezePos + 250000) / SECOND, GREEN, 'green start of freeze'],
      [(freezePos + 1750000) / SECOND, GREEN, 'green end of freeze'],
      [8.5, BLUE, 'blue after freeze'],
    ]) {
      await seekTo(Math.round(secAt * SECOND), what + ': seek freeze preview to ' + secAt + 's');
      await until(`(() => { const p = ${inPage.pixel}; return !!p && ${JSON.stringify(wantCol)}.every((v, i) => Math.abs(p[i] - v) <= 60); })()`, 20000, what + ': freeze preview to show ' + name);
      previewFreeze.push(await ev(inPage.pixel));
    }

    // Export MP4 with freeze frame and verify duration + exact frozen GREEN pixels across full 2.0s.
    const frzMp4 = await exportFilm(seen, 'freeze frame');
    const frzDesc = describe(frzMp4);
    await setFiles('#smoke-film', [frzMp4]);
    const tEarly = (freezePos + 250000) / SECOND, tLate = (freezePos + 1750000) / SECOND;
    const frzWatch = await ev(`${inPage.watch}([1.25, ${tEarly}, ${tLate}, 8.5])`);
    check(!!frzDesc.tracks.vide && Math.abs(frzDesc.tracks.vide.seconds - frzTotal / SECOND) < 0.08, what + ': freeze exported video track: ' + JSON.stringify(frzDesc.tracks.vide));
    check(Math.abs(frzWatch.seconds - frzTotal / SECOND) < 0.2 && near(frzWatch.colors[0], RED) && near(frzWatch.colors[1], GREEN) && near(frzWatch.colors[2], GREEN) && near(frzWatch.colors[3], BLUE),
      what + ': freeze exported frames: ' + JSON.stringify(frzWatch.colors) + ' duration ' + frzWatch.seconds);

    // Undo reverses the freeze frame atomically back to the single 2x clip.
    await toEditor();
    await key('z', CTRL, `s.tracks.find((t) => t.id === 'video-1').clips.length === 1 && s.duration === ${halfDur} && s.tracks.find((t) => t.id === 'video-1').clips[0].speed === 2`, what + ': Ctrl+Z to undo Freeze frame');
    results.speed = {
      preview2x,
      fastExported: { seconds: fastWatch.seconds, samples: fastDesc.tracks.vide?.samples, colors: fastWatch.colors, tones: fastWatch.sound?.tones },
      previewFreeze,
      freezeExported: { seconds: frzWatch.seconds, samples: frzDesc.tracks.vide?.samples, colors: frzWatch.colors },
    };
  }

  /* 14. Transitions between adjacent clips: cross-dissolve and dip to black, in the preview and in the film. */
  {
    const what = 'transition';
    const RED = [224, 0, 0], BLUE = [0, 0, 224], BLEND = [112, 0, 112], BLACK = [0, 0, 0];
    const track = (s) => s.tracks.find((t) => t.id === 'video-1');
    const second = async () => track(await state()).clips[1];
    // A red and a blue picture, side by side for five seconds each.
    await editor(base);
    await ev(`(async () => {
      const file = (name, color) => { const c = document.createElement('canvas'); c.width = 640; c.height = 360; const x = c.getContext('2d'); x.fillStyle = color; x.fillRect(0, 0, 640, 360);
        return new Promise((r) => c.toBlob((b) => r(new File([b], name, { type: 'image/png' })), 'image/png')); };
      ${inPage.choose}('file-input', [await file('red.png', '#e00000'), await file('blue.png', '#0000e0')]);
    })()`);
    await did(`s.clips === 2 && s.duration === ${10 * SECOND}`, what + ': the red and blue pictures to be added', 30000);
    const blueId = (await second()).id;
    const shows = async (us, want, name, reach = 30) => {
      await seekTo(us, what + ': seek to ' + name);
      await until(`(() => { const p = ${inPage.pixel}; return !!p && ${JSON.stringify(want)}.every((v, i) => Math.abs(p[i] - v) <= ${reach}); })()`, 20000, what + ': the preview to show ' + name);
      return ev(inPage.pixel);
    };

    // A clip that touches the one before it has a TRANSITION section; the first has none.
    await clickAt(await spot('video-1', SECOND));
    await did(`!!s.selected && !('transition-dissolve' in s.places) && 'transform-fit' in s.places`, what + ': the first clip to have no TRANSITION section');
    await clickAt(await spot('video-1', 7 * SECOND));
    await did(`s.selected === ${JSON.stringify(blueId)} && 'transition-none' in s.places && 'transition-dissolve' in s.places && 'transition-dip' in s.places && 'transition-1' in s.places`, what + ': the second clip to have a TRANSITION section');

    // A cross-dissolve of a second: half red and half blue at the cut; plain pictures away from it.
    await clickAt(await named('transition-dissolve'));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[1].transition?.kind === 'dissolve' && s.tracks.find((t) => t.id === 'video-1').clips[1].transition.duration === 500000`, what + ': a cross-dissolve of half a second');
    await clickAt(await named('transition-1'));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[1].transition?.duration === ${SECOND} && s.duration === ${10 * SECOND}`, what + ': a cross-dissolve of a second, and a film as long as before');
    const dissolve = [];
    dissolve.push(await shows(4 * SECOND, RED, 'red before the dissolve'));
    dissolve.push(await shows(5 * SECOND, BLEND, 'the blend of red and blue at the cut'));
    dissolve.push(await shows(6 * SECOND, BLUE, 'blue after the dissolve'));
    const quarter = await shows(4750000, [168, 0, 56], 'three quarters red, a quarter blue before the cut', 40);
    const dissolveMp4 = await exportFilm(seen, 'cross-dissolve');
    const dissolveDesc = describe(dissolveMp4);
    await setFiles('#smoke-film', [dissolveMp4]);
    const dw = await ev(`${inPage.watch}([4.0, 5.0, 6.0])`);
    check(!!dissolveDesc.tracks.vide && Math.abs(dissolveDesc.tracks.vide.seconds - 10) < 0.1, what + ': the exported dissolve is 10 s: ' + JSON.stringify(dissolveDesc.tracks.vide));
    check(near(dw.colors[0], RED) && about(dw.colors[1], BLEND, 30) && near(dw.colors[2], BLUE), what + ': exported dissolve frames: ' + JSON.stringify(dw.colors));
    check(dw.colors[1][0] > 60 && dw.colors[1][2] > 60 && dw.colors[1][1] < 20, what + ': the exported blend is not a mix of both: ' + JSON.stringify(dw.colors[1]));

    // A dip to black: black at the cut, and a half-dimmed picture either side of it.
    await toEditor();
    await clickAt(await spot('video-1', 7 * SECOND));
    await did(`s.selected === ${JSON.stringify(blueId)} && 'transition-dip' in s.places`, what + ': the second clip to be selected again');
    await clickAt(await named('transition-dip'));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[1].transition?.kind === 'dip' && s.tracks.find((t) => t.id === 'video-1').clips[1].transition.duration === ${SECOND}`, what + ': a dip to black of a second');
    const dip = [];
    dip.push(await shows(4 * SECOND, RED, 'red before the dip'));
    dip.push(await shows(5 * SECOND, BLACK, 'black at the cut', 16));
    dip.push(await shows(6 * SECOND, BLUE, 'blue after the dip'));
    const dimRed = await shows(4750000, [112, 0, 0], 'half-dimmed red before the cut', 40);
    const dimBlue = await shows(5250000, [0, 0, 112], 'half-dimmed blue after the cut', 40);
    const dipMp4 = await exportFilm(seen, 'dip to black');
    await setFiles('#smoke-film', [dipMp4]);
    const pw = await ev(`${inPage.watch}([4.0, 5.0, 6.0, 4.75, 5.25])`);
    check(near(pw.colors[0], RED) && about(pw.colors[1], BLACK, 16) && near(pw.colors[2], BLUE), what + ': exported dip frames: ' + JSON.stringify(pw.colors));
    check(about(pw.colors[3], [112, 0, 0], 40) && about(pw.colors[4], [0, 0, 112], 40), what + ': exported half-dimmed frames: ' + JSON.stringify(pw.colors.slice(3)));

    // None takes it off, the menu of the clip puts a dissolve back and takes it off again, and undo and redo follow.
    await toEditor();
    await clickAt(await named('transition-none'));
    await did(`!s.tracks.find((t) => t.id === 'video-1').clips[1].transition`, what + ': None to take the transition off');
    await key('z', CTRL, `s.tracks.find((t) => t.id === 'video-1').clips[1].transition?.kind === 'dip'`, what + ': Ctrl+Z to bring the dip back');
    await key('y', CTRL, `!s.tracks.find((t) => t.id === 'video-1').clips[1].transition`, what + ': Ctrl+Y to take it off again');
    await menu(await spot('video-1', 7 * SECOND), 0, 2);
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[1].transition?.kind === 'dissolve' && s.tracks.find((t) => t.id === 'video-1').clips[1].transition.duration === 500000`, what + ': the menu to add a cross-dissolve');
    await menu(await spot('video-1', 7 * SECOND), 0, 2);
    await did(`!s.tracks.find((t) => t.id === 'video-1').clips[1].transition`, what + ': the menu to take the transition off');

    // A video that ends on blue dissolves into a red picture: the last frame is held through the window.
    const clipFile = path.join(profile, 'transition-clip.mp4');
    fs.copyFileSync(withSound, clipFile);
    await editor(base);
    await setFiles('#file-input', [clipFile]);
    await did('s.clips === 1 && s.duration >= 14900000 && s.duration <= 15200000', what + ': the 15 s video to be added', 60000);
    const videoEnd = clipsOn(await state(), 'video-1')[0].duration;
    await ev(`(async () => {
      const c = document.createElement('canvas'); c.width = 640; c.height = 360; const x = c.getContext('2d'); x.fillStyle = '#e00000'; x.fillRect(0, 0, 640, 360);
      ${inPage.choose}('file-input', [new File([await new Promise((r) => c.toBlob(r, 'image/png'))], 'red.png', { type: 'image/png' })]);
    })()`);
    await did(`s.clips === 2 && s.duration === ${videoEnd + 5 * SECOND}`, what + ': the red picture to follow the video', 30000);
    await clickAt(await spot('video-1', videoEnd + 2 * SECOND));
    await did(`'transition-dissolve' in s.places`, what + ': the picture after the video to offer a transition');
    await clickAt(await named('transition-dissolve'));
    await clickAt(await named('transition-1'));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[1].transition?.duration === ${SECOND}`, what + ': a cross-dissolve of a second after the video');
    const atEnd = await shows(videoEnd, BLEND, 'the last blue frame of the video blended with the red picture', 40);
    const videoMp4 = await exportFilm(seen, 'video into picture');
    await setFiles('#smoke-film', [videoMp4]);
    const vw = await ev(`${inPage.watch}([${(videoEnd - 1.5 * SECOND) / SECOND}, ${videoEnd / SECOND}, ${(videoEnd + 1.5 * SECOND) / SECOND}])`);
    check(near(vw.colors[0], BLUE) && about(vw.colors[1], BLEND, 40) && near(vw.colors[2], RED), what + ': exported video into picture: ' + JSON.stringify(vw.colors));
    results.transition = { dissolve, quarter, dip, dimRed, dimBlue, atEnd, exported: { dissolve: dw.colors, dip: pw.colors, videoIntoPicture: vw.colors } };
  }

  /* 15. Local autosave and session recovery (IndexedDB). */
  {
    const what = 'autosave';
    // Start clean with no prior autosave from earlier sections.
    await ev(`SSVE.autosave.clear()`);
    await editor(base);
    await until(`SSVE.autosave.status().state === 'ready' && document.getElementById('recovery').hidden && document.getElementById('autosave-clear').hidden && document.getElementById('autosave-text').textContent === 'Autosave ready'`, 10000, what + ': clean autosave ready state');

    // Build a project with video, image, 4:5 format, transform, 2x speed, cross-dissolve, and text.
    await clickAt(await named('format-4:5'));
    await did(`s.width === 1080 && s.height === 1350`, what + ': 4:5 aspect ratio');
    const vidFile = path.join(profile, 'autosave-vid.mp4');
    fs.copyFileSync(pictures, vidFile);
    await setFiles('#file-input', [vidFile]);
    await did(`s.clips === 1 && s.assets === 1`, what + ': video added', 60000);
    await clickAt(await spot('video-1', 2 * SECOND));
    await did(`'transform-fill' in s.places && 'speed-2' in s.places`, what + ': video selected');
    await clickAt(await named('transform-fill'));
    await clickAt(await named('transform-rot-cw'));
    await clickAt(await named('transform-flip-h'));
    await clickAt(await named('speed-2'));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[0].speed === 2 && s.duration >= 7400000 && s.duration <= 7600000`, what + ': 2x speed applied');
    const vidEnd = clipsOn(await state(), 'video-1')[0].duration;
    await ev(`(async () => { ${inPage.choose}('file-input', [await ${inPage.png}('green.png', '#00c000')]); })()`);
    await did(`s.clips === 2 && s.assets === 2`, what + ': image added', 30000);
    await clickAt(await spot('video-1', vidEnd + 2 * SECOND));
    await did(`'transition-dissolve' in s.places`, what + ': image selected for transition');
    await clickAt(await named('transition-dissolve'));
    await clickAt(await named('transition-1'));
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[1].transition?.kind === 'dissolve' && s.tracks.find((t) => t.id === 'video-1').clips[1].transition.duration === ${SECOND}`, what + ': 1s cross-dissolve applied');
    await ev("SSVEGo.command('text')", true);
    await did(`s.clips === 3`, what + ': text overlay added');

    // Wait for debounced autosave (~1.5s) to persist project JSON + cached media.
    await until(`SSVE.autosave.status().state === 'saved' && document.getElementById('autosave-text').textContent === 'Saved locally' && !document.getElementById('autosave-clear').hidden && SSVE.autosave.status().cachedMedia === 2`, 15000, what + ': debounced autosave to complete');
    const savedStatus = await ev(`SSVE.autosave.status()`);

    // Reload /editor/ and verify the recovery banner appears and restores everything intact.
    await editor(base);
    await until(`!document.getElementById('recovery').hidden && /3 clip\\(s\\)/.test(document.getElementById('recovery-text').textContent)`, 10000, what + ': recovery banner to appear after reload');
    const banner = await ev(`({ text: document.getElementById('recovery-text').textContent, restore: document.getElementById('recovery-restore').textContent, discard: document.getElementById('recovery-discard').textContent })`);
    check(banner.restore === 'Restore session' && banner.discard === 'Discard', what + ': recovery banner actions: ' + JSON.stringify(banner));

    await click('#recovery-restore');
    await until(`document.getElementById('recovery').hidden && ${inPage.state}.clips === 3 && ${inPage.state}.missing.length === 0 && ${inPage.status} === 'Session restored.'`, 30000, what + ': Restore session to restore project and cached media');
    const restored = await state();
    const rv = clipsOn(restored, 'video-1');
    const rt = clipsOn(restored, 'text-1');
    check(restored.width === 1080 && restored.height === 1350 && restored.assets === 2 && restored.clips === 3 && restored.dirty, what + ': restored dimensions/counts: ' + JSON.stringify({ w: restored.width, h: restored.height, assets: restored.assets, clips: restored.clips, dirty: restored.dirty }));
    check(rv.length === 2 && rv[0].speed === 2 && rv[0].transform?.scale === 'fill' && rv[0].transform?.rotation === 90 && rv[0].transform?.flipH === true, what + ': restored clip 0 transform/speed: ' + JSON.stringify(rv[0]));
    check(rv[1].transition?.kind === 'dissolve' && rv[1].transition?.duration === SECOND && rt.length === 1, what + ': restored transition/text: ' + JSON.stringify({ t: rv[1].transition, text: rt.length }));
    // Export the restored session cleanly to verify cached media renders & encodes end-to-end.
    const restoredMp4 = await exportFilm(seen, 'restored autosave');
    const restoredDesc = describe(restoredMp4);
    check(!!restoredDesc.tracks.vide && Math.abs(restoredDesc.tracks.vide.seconds - (vidEnd + 5 * SECOND) / SECOND) < 0.2, what + ': exported restored session: ' + JSON.stringify(restoredDesc.tracks.vide));

    // Uncached media fallback: drop only cached media blobs, reload, restore -> clean relink prompt.
    await ev(`new Promise((res, rej) => { const rq = indexedDB.open('ssve-autosave', 1); rq.onerror = rej; rq.onsuccess = () => { const db = rq.result, tx = db.transaction('media', 'readwrite'); tx.objectStore('media').clear(); tx.oncomplete = () => { db.close(); res(true); }; tx.onerror = rej; }; })`);
    await editor(base);
    await until(`!document.getElementById('recovery').hidden`, 10000, what + ': recovery banner for uncached media test');
    await click('#recovery-restore');
    await until(`document.getElementById('recovery').hidden && ${inPage.state}.clips === 3 && ${inPage.state}.missing.length === 2 && ${inPage.status} === 'Session restored. 2 media file(s) need to be relinked (Open media).'`, 15000, what + ': uncached restore to prompt relink');

    // Clear local autosave wipes IndexedDB and reloads clean with no recovery banner.
    await click('#autosave-clear');
    await until(`document.getElementById('autosave-clear').hidden && document.getElementById('autosave-text').textContent === 'Autosave ready' && ${inPage.status} === 'Local autosave cleared.'`, 10000, what + ': Clear local autosave');
    await editor(base);
    await sleep(400);
    check(await ev(`document.getElementById('recovery').hidden && document.getElementById('autosave-clear').hidden && SSVE.autosave.status().savedAt === 0`), what + ': recovery banner appeared after Clear local autosave');

    // Discard wipes IndexedDB and reloads clean with no recovery banner.
    await ev("SSVEGo.command('text')", true);
    await did(`s.clips === 1`, what + ': add text before discard test');
    await until(`SSVE.autosave.status().state === 'saved'`, 15000, what + ': autosave before discard test');
    await editor(base);
    await until(`!document.getElementById('recovery').hidden`, 10000, what + ': recovery banner before discard');
    await click('#recovery-discard');
    await until(`document.getElementById('recovery').hidden && document.getElementById('autosave-clear').hidden && ${inPage.status} === 'Local autosave discarded.'`, 10000, what + ': Discard action');
    await editor(base);
    await sleep(400);
    check(await ev(`document.getElementById('recovery').hidden && document.getElementById('autosave-clear').hidden && SSVE.autosave.status().savedAt === 0`), what + ': recovery banner appeared after Discard');

    // Error path: corrupted JSON in IndexedDB is cleared gracefully without crashing.
    await ev(`new Promise((res, rej) => { const rq = indexedDB.open('ssve-autosave', 1); rq.onerror = rej; rq.onsuccess = () => { const db = rq.result, tx = db.transaction('session', 'readwrite'); tx.objectStore('session').put({ version: 1, savedAt: Date.now(), projectJson: '{corrupted json!!!', clips: 2, assets: 1 }, 'current'); tx.oncomplete = () => { db.close(); res(true); }; tx.onerror = rej; }; })`);
    await navigate(base + '/editor/');
    await until(`!!window.SSVEGo && getComputedStyle(document.getElementById('loading')).display === 'none'`, 120000, what + ': editor to start with corrupted autosave');
    await until(`${inPage.status} === 'The local autosave was damaged and has been cleared.'`, 10000, what + ': corrupted autosave status message');
    const afterCorrupt = await ev(`({ fatal: document.getElementById('fatal').hidden, recovery: document.getElementById('recovery').hidden, clearHidden: document.getElementById('autosave-clear').hidden, auto: SSVE.autosave.status() })`);
    check(afterCorrupt.fatal && afterCorrupt.recovery && afterCorrupt.clearHidden && afterCorrupt.auto.state === 'ready' && afterCorrupt.auto.savedAt === 0, what + ': state after corrupted autosave: ' + JSON.stringify(afterCorrupt));
    // Verify corrupt entry was removed from IndexedDB and the editor stays completely functional.
    const dbEntry = await ev(`new Promise((res, rej) => { const rq = indexedDB.open('ssve-autosave', 1); rq.onerror = rej; rq.onsuccess = () => { const db = rq.result, tx = db.transaction('session', 'readonly'), g = tx.objectStore('session').get('current'); g.onsuccess = () => { const v = g.result; db.close(); res(v === undefined ? null : v); }; tx.onerror = rej; }; })`);
    check(dbEntry === null, what + ': corrupted entry was not cleared from IndexedDB: ' + JSON.stringify(dbEntry));
    await ev("SSVEGo.command('text')", true);
    await did(`s.clips === 1`, what + ': editor still works after corrupted autosave');
    await ev(`SSVE.autosave.clear()`);
    results.autosave = { savedAt: savedStatus.savedAt, cachedMedia: savedStatus.cachedMedia, banner, restoredClips: restored.clips, exportedSeconds: restoredDesc.tracks.vide?.seconds, afterCorrupt };
  }

  check(await ev(`document.getElementById('fatal').hidden`), 'the editor says it stopped');

  /* 16. Track solo, clip gain and normalize, and a voice-over recorded from the microphone. */
  {
    const what = 'audio';
    const A1 = 'audio-1', MUSIC = 'music-1';
    const solos = (s) => s.tracks.filter((t) => t.solo).map((t) => t.id).join(' ');
    const gainOf = (s, track) => clipsOn(s, track)[0].gain || 0;
    // Each sound is a tone of a pitch of its own, and the mix is told apart by them:
    // the voice is 660 Hz at -12 dB, the music 990 Hz at about -6 dB.
    const voiceFile = wave(path.join(profile, 'voice-over.wav'), { seconds: 3, hertz: 660, level: 8192 });
    const musicFile = wave(path.join(profile, 'soundtrack.wav'), { seconds: 3, hertz: 990, channels: 2, level: 16000 });
    await editor(base);
    await ev(`(async () => { ${inPage.choose}('file-input', [await ${inPage.png}('blue.png', '#0000e0')]); })()`);
    await did('s.clips === 1', what + ': the picture to be added', 30000);
    await setFiles('#file-input', [voiceFile, musicFile]);
    await did(`s.clips === 3 && s.tracks.find((t) => t.id === ${JSON.stringify(MUSIC)}).clips.length === 1 && s.tracks.find((t) => t.id === ${JSON.stringify(A1)}).clips.length === 1`, what + ': the voice and the music to be added', 60000);
    const voiceId = clipsOn(await state(), A1)[0].id, musicId = clipsOn(await state(), MUSIC)[0].id;

    // What sounds while the film plays: the number of sounds, and how loud each is.
    const sounding = async () => {
      await seekTo(0.6 * SECOND, what);
      await key(' ', 0, 's.playing', 'Space to play');
      let most = 0, loud = [];
      for (let i = 0; i < 12; i++) {
        const p = await ev(`SSVE.probe()`);
        if (p.sounding >= most) { most = p.sounding; loud = p.levels; }
        await sleep(100);
      }
      await key(' ', 0, '!s.playing', 'Space to pause');
      return { most, loud };
    };
    const hear = async (label, want) => {
      const film = await exportFilm(seen, label);
      await setFiles('#smoke-film', [film]);
      const w = await ev(`${inPage.watch}([1], null, null, [[660, 0.5, 2.5], [990, 0.5, 2.5]])`);
      check(!!w.sound && !w.sound.error && Math.abs(w.seconds - 5) < 0.2, what + ': the film of ' + label + ' plays as ' + JSON.stringify(w));
      const [voice, music] = (w.sound && w.sound.tones) || [];
      results.audio[label] = { voice, music };
      return { voice, music, film: describe(film) };
    };
    results.audio = {};

    // The whole mix: everything sounds, the voice (-12 dB) and the music.
    results.audio.before = await sounding();
    check(results.audio.before.most === 2, what + ': before any solo ' + results.audio.before.most + ' sounds are heard, not 2');
    const mixed = await hear('the whole mix');
    check(mixed.voice > 0.12 && mixed.music > 0.25, what + ': the whole mix has the voice at ' + mixed.voice + ' and the music at ' + mixed.music);

    // The mark in the header of the audio track solos it: only the voice is heard, live and in the film.
    await toEditor();
    await clickAt(await onSolo(A1));
    await did(`${inPage.state}.status === 'A1 is soloed.' && s.tracks.find((t) => t.id === ${JSON.stringify(A1)}).solo`, what + ': the mark in the header to solo A1');
    check(solos(await state()) === A1, what + ': the soloed tracks are ' + solos(await state()));
    results.audio.solo = await sounding();
    check(results.audio.solo.most === 1, what + ': with A1 soloed ' + results.audio.solo.most + ' sounds are heard, not 1');
    const alone = await hear('the voice soloed');
    check(alone.voice > 0.7 * mixed.voice && alone.music < 0.08 * mixed.music, what + ': the voice soloed is ' + alone.voice + ' beside ' + mixed.voice + ' and the music ' + alone.music + ' beside ' + mixed.music);
    check(!!alone.film.tracks.soun && !!alone.film.tracks.vide, what + ': the film of the solo is ' + JSON.stringify(alone.film.tracks));

    // More than one track may be soloed, from the S of the mixer; a soloed track that is muted is silent, and
    // so are the tracks that are not soloed; and undo and redo follow each of them.
    await clickAt(await named('solo:' + MUSIC));
    await did(`s.tracks.find((t) => t.id === ${JSON.stringify(MUSIC)}).solo && s.tracks.filter((t) => t.solo).length === 2`, what + ': the S of the mixer to solo the music too');
    results.audio.both = await sounding();
    check(results.audio.both.most === 2, what + ': with two soloed ' + results.audio.both.most + ' sounds are heard, not 2');
    await clickAt(await onHeader(A1, true));
    await did(`s.tracks.find((t) => t.id === ${JSON.stringify(A1)}).muted`, what + ': the mark in the header to mute the soloed A1');
    results.audio.muted = await sounding();
    check(results.audio.muted.most === 1, what + ': with A1 soloed and muted ' + results.audio.muted.most + ' sounds are heard, not 1 (the music)');
    await toEditor();
    await key('z', CTRL, `!s.tracks.find((t) => t.id === ${JSON.stringify(A1)}).muted`, what + ': Ctrl+Z to unmute A1');
    await key('z', CTRL, `s.tracks.filter((t) => t.solo).map((t) => t.id).join(' ') === ${JSON.stringify(A1)}`, what + ': Ctrl+Z to unsolo the music');
    await key('y', CTRL, `s.tracks.filter((t) => t.solo).length === 2`, what + ': Ctrl+Y to solo the music again');
    await key('z', CTRL, `s.tracks.filter((t) => t.solo).length === 1`, what + ': Ctrl+Z once more');

    // The menu of a track has it too.
    await menu(await onHeader(MUSIC), 5);
    await did(`s.tracks.find((t) => t.id === ${JSON.stringify(MUSIC)}).solo`, what + ': the menu of the music track to solo it');
    await clickAt(await named('solo:' + MUSIC));
    await did(`!s.tracks.find((t) => t.id === ${JSON.stringify(MUSIC)}).solo`, what + ': the S of the mixer to unsolo the music');

    // Gain of the voice: 200% from the end of its slider, and the film is louder by as much.
    await clickAt(await spot(A1, 1.5 * SECOND));
    await did(`s.selected === ${JSON.stringify(voiceId)} && 'gain-slider' in s.places && 'gain-normalize' in s.places`, what + ': the GAIN of the voice in the inspector');
    {
      const r = await rectOf('gain-slider');
      await clickAt({ x: r.x + r.w - 2, y: r.y + r.h / 2 });
    }
    await did(`s.tracks.find((t) => t.id === ${JSON.stringify(A1)}).clips[0].gain >= 1.9`, what + ': the end of the gain slider to give 200%');
    check(gainOf(await state(), A1) <= 2, what + ': the gain is ' + gainOf(await state(), A1));
    results.audio.gained = await sounding();
    check(results.audio.gained.loud.length > 0 && Math.max(...results.audio.gained.loud) <= 2.0001, what + ': the preview plays the voice at ' + JSON.stringify(results.audio.gained.loud));
    const doubled = await hear('the voice at 200%');
    check(alone.voice > 0.1 && doubled.voice > 1.7 * alone.voice && doubled.voice < 2.3 * alone.voice && doubled.music < 0.08 * mixed.music,
      what + ': the voice at 200% is ' + doubled.voice + ' beside ' + alone.voice + ' at 100%, and the music is ' + doubled.music);
    await toEditor();
    await key('z', CTRL, `!s.tracks.find((t) => t.id === ${JSON.stringify(A1)}).clips[0].gain`, what + ': Ctrl+Z to take the gain back');
    await key('y', CTRL, `s.tracks.find((t) => t.id === ${JSON.stringify(A1)}).clips[0].gain >= 1.9`, what + ': Ctrl+Y to give it again');

    // Normalize the music (-6 dB: its peak is 0.49 of the most there is): its gain is 0.891 / 0.488, and the film has it at -1 dBFS.
    await clickAt(await spot(MUSIC, 1.5 * SECOND));
    await did(`s.selected === ${JSON.stringify(musicId)} && 'gain-normalize' in s.places`, what + ': the GAIN of the music in the inspector');
    await clickAt(await named('gain-normalize'));
    await did(`(() => { const g = s.tracks.find((t) => t.id === ${JSON.stringify(MUSIC)}).clips[0].gain; return g > 1.78 && g < 1.87; })()`, what + ': Normalize to set the gain of the music to about 182%', 30000);
    check(/^Normalized: the gain of the clip is 18\d%\.$/.test(await ev(inPage.status)), what + ': the status says: ' + (await ev(inPage.status)));
    const musicGain = gainOf(await state(), MUSIC);
    // Only the music is heard: the voice's track is unsoloed and the music's soloed.
    await clickAt(await named('solo:' + A1));
    await did(`s.tracks.filter((t) => t.solo).length === 0`, what + ': the S of the mixer to unsolo A1');
    await clickAt(await named('solo:' + MUSIC));
    await did(`s.tracks.find((t) => t.id === ${JSON.stringify(MUSIC)}).solo`, what + ': the S of the mixer to solo the music');
    const normal = await hear('the music normalized');
    check(normal.music > 0.78 && normal.music < 0.95 && normal.voice < 0.02, what + ': the music normalized is ' + normal.music + ' (its gain is ' + musicGain + '), not about 0.89 at -1 dBFS; the voice is ' + normal.voice);
    await toEditor();
    await key('z', CTRL, `s.tracks.filter((t) => t.solo).length === 0`, what + ': Ctrl+Z to unsolo the music');
    await key('z', CTRL, `s.tracks.filter((t) => t.solo).map((t) => t.id).join(' ') === ${JSON.stringify(A1)}`, what + ': Ctrl+Z to solo A1 again');
    await key('z', CTRL, `!s.tracks.find((t) => t.id === ${JSON.stringify(MUSIC)}).clips[0].gain`, what + ': Ctrl+Z to take the normalize back');
    await clickAt(await named('solo:' + A1));
    await did(`s.tracks.filter((t) => t.solo).length === 0`, what + ': the S of the mixer to unsolo A1 for good');

    // What is saved keeps both, and only what is used.
    await press('s', CTRL);
    {
      const saved = JSON.parse(fs.readFileSync(await download(seen, 'project.ssve.json', 20000), 'utf8'));
      const voiced = saved.tracks.find((t) => t.id === A1), musical = saved.tracks.find((t) => t.id === MUSIC);
      check(voiced.clips[0].gain >= 1.9 && !('gain' in musical.clips[0]) && !saved.tracks.some((t) => t.solo) && saved.tracks.every((t) => !('solo' in t)) && saved.version === 2,
        what + ': the saved project has ' + JSON.stringify({ voice: voiced.clips[0], music: musical.clips[0], version: saved.version }));
    }

    /* The microphone: a voice-over recorded from a synthetic one. */
    await editor(base);
    await ev(`(async () => { ${inPage.choose}('file-input', [await ${inPage.png}('blue.png', '#0000e0')]); })()`);
    await did('s.clips === 1', what + ': a picture to be added to the project of the voice-over', 30000);
    // The microphone of the test: a tone of 523 Hz, from the browser's own audio nodes, whose tracks are counted.
    await ev(`(() => {
      window.__mic = { asked: 0, live: 0, released: 0, mode: 'tone' };
      navigator.mediaDevices.getUserMedia = async (constraints) => {
        window.__mic.asked++;
        if (window.__mic.mode === 'denied') throw new DOMException('Permission denied', 'NotAllowedError');
        if (window.__mic.mode === 'missing') throw new DOMException('Requested device not found', 'NotFoundError');
        const ctx = new AudioContext(), osc = ctx.createOscillator(), gain = ctx.createGain(), sink = ctx.createMediaStreamDestination();
        osc.frequency.value = 523; gain.gain.value = 0.3;
        osc.connect(gain).connect(sink); osc.start();
        for (const track of sink.stream.getAudioTracks()) {
          window.__mic.live++;
          const stop = track.stop.bind(track);
          track.stop = () => { window.__mic.live--; window.__mic.released++; stop(); ctx.close().catch(() => {}); };
        }
        return sink.stream;
      };
      return true;
    })()`);
    const start = await seekTo(1 * SECOND, what);
    await clickAt(await named('record-voice'));
    await did(`s.recording`, what + ': the button to start recording', 30000);
    await did(`s.voiceSeconds >= 1.5 && /^Recording 0:0[1-9]… Press Stop to finish\\.$/.test(${inPage.status})`, what + ': the recording to run and tell for how long', 30000);
    check(await ev(`window.__mic.asked === 1 && window.__mic.live === 1`), what + ': the microphone was asked for ' + (await ev(`JSON.stringify(window.__mic)`)));
    await clickAt(await named('record-voice'));
    await did(`!s.recording && s.assets === 2 && s.clips === 2`, what + ': Stop to put the recording in the project', 30000);
    results.audio.voiceover = await ev(`(() => { const p = JSON.parse(SSVEGo.projectJSON().value), s = SSVEGo.state().value; return { assets: p.assets, audio: p.tracks.find((t) => t.id === 'audio-1').clips, waveforms: s.waveforms, mic: window.__mic, status: document.getElementById('status').textContent }; })()`);
    {
      const r = results.audio.voiceover, asset = r.assets.find((a) => a.kind === 'audio'), clip = r.audio[0];
      check(!!asset && /^voiceover-\d+\.wav$/.test(asset.name) && !asset.music && asset.size > 90000, what + ': the recording is the asset ' + JSON.stringify(asset));
      check(r.audio.length === 1 && clip.assetId === asset.id && clip.start === start && clip.duration === asset.duration && clip.duration >= 1.5 * SECOND && clip.duration < 6 * SECOND,
        what + ': the recording is placed on A1 at the playhead (' + start + '): ' + JSON.stringify(r.audio));
      check(r.mic.live === 0 && r.mic.released === 1, what + ': the microphone is not let go of: ' + JSON.stringify(r.mic));
      check(/^Voice-over added to A1 at 0:01\.\d\.$/.test(r.status), what + ': the status says: ' + r.status);
    }
    await did(`s.waveforms === 1 && s.selected === ${JSON.stringify(clipsOn(await state(), A1)[0].id)}`, what + ': the waveform of the recording to be decoded', 30000);
    // The film has the voice-over where the clip is, and nothing of it before.
    {
      const clip = clipsOn(await state(), A1)[0], at = clip.start / SECOND, to = (clip.start + clip.duration) / SECOND;
      const film = await exportFilm(seen, 'voice-over');
      await setFiles('#smoke-film', [film]);
      const w = await ev(`${inPage.watch}([0.5], null, null, ${JSON.stringify([[523, at + 0.4, to - 0.3], [523, 0.05, at - 0.2]])})`);
      const [said, before] = (w.sound && w.sound.tones) || [];
      results.audio.voiceover.tones = { said, before };
      check(!!w.sound && !w.sound.error && said > 0.05 && before < 0.2 * said, what + ': the film has the voice-over at ' + said + ' where it is, and ' + before + ' before it: ' + JSON.stringify(w.sound));
      check(!!describe(film).tracks.soun, what + ': the film with the voice-over has no sound track');
    }
    // Undo takes the asset and its clip away as one step.
    await toEditor();
    await key('z', CTRL, `s.assets === 1 && s.clips === 1`, what + ': Ctrl+Z to take the voice-over away');

    // The second recording goes on a new track where A1 is taken at the playhead.
    await key('y', CTRL, `s.assets === 2 && s.clips === 2`, what + ': Ctrl+Y to bring it back');
    await seekTo(1.5 * SECOND, what);
    await clickAt(await named('record-voice'));
    await did(`s.recording && s.voiceSeconds >= 1`, what + ': a second recording to run', 30000);
    await clickAt(await named('record-voice'));
    await did(`!s.recording && s.assets === 3 && s.clips === 3`, what + ': Stop to put the second recording in the project', 30000);
    {
      const s = await state(), audio = s.tracks.filter((t) => t.kind === 'audio');
      check(audio.length === 2 && audio[0].clips.length === 1 && audio[1].clips.length === 1 && audio[1].label === 'A2', what + ': the second recording is on a new track: ' + laid(s));
      check(audio[1].clips[0].start >= 1.4 * SECOND && audio[1].clips[0].start <= 1.6 * SECOND, what + ': the second recording is not at the playhead: ' + laid(s));
    }

    // A microphone that is refused or missing is told in words; nothing throws, the editor lives on.
    const before = await state();
    for (const [mode, say] of [['denied', 'The microphone is blocked. Allow it for this page in the browser to record a voice-over.'], ['missing', 'No microphone was found.']]) {
      await ev(`window.__mic.mode = ${JSON.stringify(mode)}`);
      await clickAt(await named('record-voice'));
      await until(`${inPage.status} === ${JSON.stringify(say)} && !${inPage.state}.recording`, 15000, what + ': the status to say why the ' + mode + ' microphone is not recorded');
      const after = await state();
      check(after.clips === before.clips && after.assets === before.assets && !after.exporting, what + ': a ' + mode + ' microphone changed the project');
    }
    check(await ev(`window.__mic.live === 0 && document.getElementById('fatal').hidden && !!SSVEGo.state().value`), what + ': a refused microphone broke the editor or held the microphone');
    // A browser with no microphone API at all says so as well.
    await ev(`(() => { window.__mic.saved = navigator.mediaDevices.getUserMedia; navigator.mediaDevices.getUserMedia = undefined; })()`);
    await clickAt(await named('record-voice'));
    await until(`${inPage.status} === 'This browser cannot record from a microphone.' && !${inPage.state}.recording`, 15000, what + ': the status to say that the browser cannot record');
    await ev(`navigator.mediaDevices.getUserMedia = window.__mic.saved`);
    // Stop before the microphone is given: the recording is dropped and the microphone let go of.
    await ev(`window.__mic.mode = 'tone'; window.__mic.asked = 0`);
    await clickAt(await named('record-voice'));
    await clickAt(await named('record-voice'));
    await until(`!${inPage.state}.recording && !/^Recording|Saving/.test(${inPage.status}) || /Nothing was recorded/.test(${inPage.status})`, 15000, what + ': a recording stopped at once to end');
    check(await ev(`window.__mic.live === 0`), what + ': the microphone is held after a recording stopped at once');
    // The editor still edits.
    await press('z', CTRL);
    check(await ev(`document.getElementById('fatal').hidden && !!SSVEGo.state().value`), what + ': the editor broke after the recordings');
    results.audio.ok = true;
  }

  /* 17. Subtitles & captions: .srt/.vtt import, edit, burn-in ON/OFF, export, and malformed error handling. */
  {
    const what = 'subtitles';
    const within = (v, lo, hi) => typeof v === 'number' && v >= lo && v <= hi;
    await editor(base);
    await ev(`(async () => {
      const c = document.createElement('canvas'); c.width = 1280; c.height = 720;
      const x = c.getContext('2d'); x.fillStyle = '#3c82d2'; x.fillRect(0, 0, 1280, 720);
      ${inPage.choose}('file-input', [new File([await new Promise((r) => c.toBlob(r, 'image/png'))], 'bg.png', { type: 'image/png' })]);
    })()`);
    await did('s.clips === 1', what + ': background picture to be added', 30000);

    // Inspect film: Captions controls appear, and exporting with no captions reports cleanly.
    await toEditor();
    await key('Escape', 0, `s.selected === ''`, what + ': nothing selected');
    await reveal('captions-import'); // the Captions tab of the Inspector holds them
    await did(`'captions-import' in s.places && 'captions-export-srt' in s.places && 'captions-export-vtt' in s.places`, what + ': captions controls in Inspector');
    const dlBefore = downloaded.size;
    await clickAt(await named('captions-export-srt'));
    await until(`${inPage.status} === 'There are no captions to export.'`, 10000, what + ': empty caption export message');
    check(downloaded.size === dlBefore, what + ': empty export saved a file');

    // Import valid .srt with 2 cues (exact timestamps, multi-line CJK/Catalan, BOM/CRLF) -> auto-creates dedicated Captions track at index 0.
    const srtFile = path.join(profile, 'sample.srt');
    fs.writeFileSync(srtFile, '\ufeff1\r\n00:00:00,500 --> 00:00:02,000\r\n<i>First caption</i>\r\n\r\n2\r\n00:00:02,500 --> 00:00:04,500\r\nCatalà col·legi\r\n日本語\r\n');
    await setFiles('#subtitle-input', [srtFile]);
    await did(`s.clips === 3 && s.captions === 2 && s.tracks[0].kind === 'caption' && ${inPage.status} === 'Imported 2 caption(s).'`, what + ': valid .srt import');
    let capTrackId = (await state()).tracks[0].id;
    {
      const s = await state(), tc = clipsOn(s, capTrackId);
      check(clipsOn(s, 'text-1').length === 0, what + ': text-1 should remain empty after .srt import');
      check(tc.length === 2 && tc[0].start === 500000 && tc[0].duration === 1500000 && tc[0].overlay.text === 'First caption' && tc[0].overlay.style === 'caption' && tc[0].overlay.subtitle === true && tc[0].overlay.backdrop === true,
        what + ': cue 0 imported as ' + JSON.stringify(tc[0]));
      check(tc[1].start === 2500000 && tc[1].duration === 2000000 && tc[1].overlay.text === 'Català col·legi\n日本語' && tc[1].overlay.subtitle === true,
        what + ': cue 1 imported as ' + JSON.stringify(tc[1]));
    }
    // Single atomic Undo reverses the entire .srt import (including the auto-created Captions track); Redo restores it.
    await toEditor();
    await key('z', CTRL, `s.clips === 1 && s.captions === 0 && !s.tracks.some((t) => t.kind === 'caption')`, what + ': Ctrl+Z to undo .srt import in one step');
    await key('y', CTRL, `s.clips === 3 && s.captions === 2 && s.tracks[0].kind === 'caption'`, what + ': Ctrl+Y to redo .srt import');
    capTrackId = (await state()).tracks[0].id;

    // Import valid .vtt (WEBVTT header, NOTE comment, short MM:SS.mmm timestamps).
    const vttFile = path.join(profile, 'extra.vtt');
    fs.writeFileSync(vttFile, 'WEBVTT - Extra\n\nNOTE ignored comment\n\ncue-3\n00:04.600 --> 00:05.000 align:center\nFinal VTT cue\n');
    await setFiles('#subtitle-input', [vttFile]);
    await did(`s.clips === 4 && s.captions === 3 && ${inPage.status} === 'Imported 1 caption(s).'`, what + ': valid .vtt import');
    {
      const tc = clipsOn(await state(), capTrackId);
      check(tc.length === 3 && tc[2].start === 4600000 && tc[2].duration === 400000 && tc[2].overlay.text === 'Final VTT cue' && tc[2].overlay.subtitle === true,
        what + ': vtt cue imported as ' + JSON.stringify(tc[2]));
    }

    // Edit the first caption in the Inspector and verify preview shows it at 1.2s and not in the 2.25s gap.
    const cue0Id = clipsOn(await state(), capTrackId)[0].id;
    await clickAt(await spot(capTrackId, 1200000));
    await did(`s.selected === ${JSON.stringify(cue0Id)} && 'text-words' in s.places`, what + ': select first caption clip');
    await clickAt(await named('text-words'));
    await press('a', CTRL);
    await send('Input.insertText', { text: 'Edited subtitle' });
    await press('Enter');
    await send('Input.insertText', { text: 'Line two' });
    await did(`s.tracks[0].clips[0].overlay.text === 'Edited subtitle\\nLine two'`, what + ': edited caption text');
    await clickAt(await spot(capTrackId, 1200000));
    await seekTo(1200000, what + ': seek into edited caption');
    await until(`(() => { const r = ${inPage.boxes}(225, 45); return !!r && !!r.bright && !!r.shade; })()`, 20000, what + ': edited caption to show in preview');
    const previewOn = await ev(`${inPage.boxes}(225, 45)`);
    check(!!previewOn.shade && !!previewOn.bright && within(previewOn.shade.y1, 0.90, 0.95) && Math.abs((previewOn.shade.x0 + previewOn.shade.x1) / 2 - 0.5) < 0.05,
      what + ': preview caption not bottom-center: ' + JSON.stringify(previewOn));
    await seekTo(2250000, what + ': seek into gap between cues');
    await until(`(() => { const r = ${inPage.boxes}(225, 45); return !!r && !r.bright && !r.shade; })()`, 20000, what + ': no caption in gap');

    // Burn in captions defaults to ON: exported MP4 renders captions at 1.2s and 3.5s, and nothing at 2.25s.
    check(await ev(`document.getElementById('export-burn-captions').checked === true`), what + ': Burn in captions does not default to checked');
    const burnedMp4 = await exportFilm(seen, 'captions burned in', { burnCaptions: true });
    await setFiles('#smoke-film', [burnedMp4]);
    const burnedFrames = await ev(`${inPage.filmBoxes}([1.2, 2.25, 3.5], [], 225, 45)`);
    check(!!burnedFrames[0].bright && !!burnedFrames[0].shade && within(burnedFrames[0].shade.y1, 0.89, 0.95), what + ': burned MP4 missing edited cue 0: ' + JSON.stringify(burnedFrames[0]));
    check(!burnedFrames[1].bright && !burnedFrames[1].shade, what + ': burned MP4 has caption in gap: ' + JSON.stringify(burnedFrames[1]));
    check(!!burnedFrames[2].bright && !!burnedFrames[2].shade && within(burnedFrames[2].shade.y1, 0.89, 0.95), what + ': burned MP4 missing cue 1: ' + JSON.stringify(burnedFrames[2]));

    // Burn in captions OFF: exported MP4 has clean video with NO burned-in captions at any timestamp!
    const cleanMp4 = await exportFilm(seen, 'captions hidden', { burnCaptions: false });
    await setFiles('#smoke-film', [cleanMp4]);
    const cleanFrames = await ev(`${inPage.filmBoxes}([1.2, 2.25, 3.5], [], 225, 45)`);
    check(cleanFrames.every((f) => !f.bright && !f.shade), what + ': clean MP4 still has burned-in captions: ' + JSON.stringify(cleanFrames));

    // Export .srt (from Export dialog) and .vtt (from Inspector), verifying exact edited content.
    await askExport('export sidecar srt');
    await click('#export-srt');
    const exportedSRTFile = await download(seen, 'captions.srt', 20000);
    await click('#export-close');
    await until(exportClosed, 10000, what + ': close export dialog after .srt export');
    const exportedSRT = fs.readFileSync(exportedSRTFile, 'utf8');
    check(exportedSRT.includes('1\n00:00:00,500 --> 00:00:02,000\nEdited subtitle\nLine two\n') &&
      exportedSRT.includes('2\n00:00:02,500 --> 00:00:04,500\nCatalà col·legi\n日本語\n') &&
      exportedSRT.includes('3\n00:00:04,600 --> 00:00:05,000\nFinal VTT cue\n'),
      what + ': exported .srt content mismatch:\n' + exportedSRT);

    await toEditor();
    await key('Escape', 0, `s.selected === ''`, what + ': deselect to inspect captions export button');
    await reveal('captions-export-vtt');
    await did(`'captions-export-vtt' in s.places`, what + ': the VTT export button in the Captions tab');
    await clickAt(await named('captions-export-vtt'));
    const exportedVTTFile = await download(seen, 'captions.vtt', 20000);
    const exportedVTT = fs.readFileSync(exportedVTTFile, 'utf8');
    check(exportedVTT.startsWith('WEBVTT\n') &&
      exportedVTT.includes('00:00:00.500 --> 00:00:02.000\nEdited subtitle\nLine two\n') &&
      exportedVTT.includes('00:00:02.500 --> 00:00:04.500\nCatalà col·legi\n日本語\n') &&
      exportedVTT.includes('00:00:04.600 --> 00:00:05.000\nFinal VTT cue\n'),
      what + ': exported .vtt content mismatch:\n' + exportedVTT);

    // Failure path: malformed .srt and malformed .vtt (in Spanish) surface localized errors without corrupting timeline.
    const badSRT = path.join(profile, 'bad.srt');
    fs.writeFileSync(badSRT, '1\n00:00:05,000 --> 00:00:01,000\nInverted\n');
    await setFiles('#subtitle-input', [badSRT]);
    await until(`${inPage.status} === 'This subtitle file has a caption whose end is not after its start.'`, 10000, what + ': malformed .srt error status');
    check((await state()).clips === 4 && (await state()).captions === 3, what + ': malformed .srt modified the timeline');

    await ev(`(() => { const s = document.getElementById('lang'); s.value = 'es'; s.dispatchEvent(new Event('change', { bubbles: true })); })()`);
    await did(`s.language === 'es'`, what + ': switch to Spanish for localized error test');
    const badVTT = path.join(profile, 'bad.vtt');
    fs.writeFileSync(badVTT, '00:01.000 --> 00:02.000\nMissing header\n');
    await setFiles('#subtitle-input', [badVTT]);
    await until(`${inPage.status} === 'Archivo WebVTT no válido: falta la cabecera WEBVTT.'`, 10000, what + ': localized malformed .vtt error status');
    check((await state()).clips === 4 && (await state()).captions === 3 && (await ev(`document.getElementById('fatal').hidden`)), what + ': malformed .vtt corrupted the timeline or crashed');
    await ev(`(() => { const s = document.getElementById('lang'); s.value = 'en'; s.dispatchEvent(new Event('change', { bubbles: true })); localStorage.removeItem('ssve-lang'); })()`);
    await did(`s.language === 'en'`, what + ': switch back to English');

    results.subtitles = { previewOn, burned: burnedFrames.map((f) => ({ bright: !!f.bright, shade: !!f.shade })), clean: cleanFrames.map((f) => ({ bright: !!f.bright, shade: !!f.shade })), srtLen: exportedSRT.length, vttLen: exportedVTT.length };
  }
  /* 18. Export presets, a PNG snapshot of a frame, the sound alone as a WAV file, and a short animated GIF. */
  {
    const what = 'formats';
    await editor(base);
    // What the page asks of its video encoders: the bitrate of each.
    await ev(`(() => { window.__enc = []; const c = VideoEncoder.prototype.configure; VideoEncoder.prototype.configure = function (cfg) { window.__enc.push(cfg.bitrate); return c.call(this, cfg); }; return true; })()`);
    const message = { empty: 'Nothing to snapshot yet: add a clip first.', silent: 'There is no sound to export: the timeline has none, or every track with sound is muted.',
      long: 'GIF export is limited to 30 seconds — trim your timeline or export MP4.' };
    const marks = `Array.from(document.querySelectorAll('small[data-bitrate]')).map((n) => n.dataset.bitrate + ' ' + n.textContent).join(', ')`;

    // A film with nothing in it has no frame: the snapshot says so and saves nothing.
    const none = downloaded.size;
    await ev(`SSVEGo.command('snapshot')`);
    await until(`${inPage.status} === ${JSON.stringify(message.empty)}`, 10000, what + ': the snapshot of an empty film to say so');
    await sleep(500);
    check(downloaded.size === none, what + ': an empty film saved a picture');

    // A blue picture of five seconds, a tone of three seconds under it (on the music track), and a text.
    await ev(`(async () => { ${inPage.choose}('file-input', [await ${inPage.png}('blue.png', '#0000e0')]); })()`);
    await did('s.clips === 1', what + ': the picture to be added', 30000);
    // Named as a soundtrack, it is taken for music and goes to the music track.
    const tone = wave(path.join(profile, 'soundtrack.wav'), { seconds: 3, hertz: 990, channels: 2, level: 16000 });
    await setFiles('#file-input', [tone]);
    await did(`s.clips === 2 && s.tracks.find((t) => t.id === 'music-1').clips.length === 1`, what + ': the tone to be added', 60000);
    await ev("SSVEGo.command('text')", true);
    await did('s.clips === 3', what + ': the text to be added');

    /* The quality presets: the dialog names each one's bitrate for the size of film, and the encoder is given it. */
    await askExport(what);
    check(await ev(`document.querySelector('input[name="export-quality"]:checked').value`) === 'web', what + ': the dialog does not start on Web');
    check(await ev(`Array.from(document.querySelectorAll('input[name="export-kind"]')).map((r) => r.value + (r.checked ? '*' : '')).join(' ')`) === 'mp4* wav gif', what + ': the kinds of file on offer');
    await click('input[name="export-format"][value="1920x1080"]');
    await until(`${marks} === 'compact 3.7 Mbps, web 7.5 Mbps, high 13.7 Mbps'`, 10000, what + ': the bitrates of a 1080p film: ' + await ev(marks));
    await click('input[name="export-format"][value="1280x720"]');
    await until(`${marks} === 'compact 1.7 Mbps, web 3.3 Mbps, high 6.1 Mbps'`, 10000, what + ': the bitrates of a 720p film: ' + await ev(marks));
    await click('#export-close');
    await until(exportClosed, 10000, what + ': Close to close the export');
    const compact = await exportFilm(seen, what + ' compact', { format: '1280x720', quality: 'compact' });
    const high = await exportFilm(seen, what + ' high', { format: '1280x720', quality: 'high' });
    const asked = await ev(`window.__enc`);
    check(asked.length === 2 && asked[0] === 1658880 && asked[1] === 6082560, what + ': the encoders were given bitrates ' + JSON.stringify(asked));
    for (const [name, file] of [['compact', compact], ['high', high]]) {
      const d = describe(file);
      check(!!d.tracks.vide && d.tracks.vide.codec === 'avc1' && d.tracks.vide.samples === 150 && Math.abs(d.tracks.vide.seconds - 5) < 0.05 && !!d.tracks.soun, what + ': the ' + name + ' film is ' + JSON.stringify(d.tracks));
    }
    await setFiles('#smoke-film', [compact]);
    const played = await ev(`${inPage.watch}([0.2, 4.5])`);
    check(Math.abs(played.seconds - 5) < 0.2 && played.width === 1280 && played.height === 720 && near(played.colors[1], [0, 0, 224]), what + ': the compact film plays as ' + JSON.stringify(played));

    /* The snapshot: the frame under the playhead as a PNG of the film's size, as the preview shows it. */
    const png = (file) => {
      const b = fs.readFileSync(file), chunks = [];
      for (let at = 8; at + 12 <= b.length; at += 12 + b.readUInt32BE(at)) chunks.push(b.toString('latin1', at + 4, at + 8));
      return { magic: b.subarray(0, 8).toString('hex'), width: b.readUInt32BE(16), height: b.readUInt32BE(20), chunks };
    };
    const grid = [0.08, 0.3, 0.5, 0.7, 0.92].flatMap((y) => [0.08, 0.3, 0.5, 0.7, 0.92].map((x) => [x, y]));
    const film = await state();
    await seekTo(2 * SECOND, what);
    const at = (await state()).playhead, tenths = Math.floor(at / 100000);
    const pngName = 'ssve-frame-00m' + String(Math.floor(tenths / 10)).padStart(2, '0') + '.' + (tenths % 10) + 's.png';
    await until(`(() => { const p = ${inPage.seen}(${JSON.stringify(grid)}, [0, 0, 224]); return !!p && p.like > 0.5; })()`, 20000, what + ': the preview to show the picture');
    const preview = await ev(`${inPage.seen}(${JSON.stringify(grid)}, [0, 0, 224])`);
    const words = (await ev(`${inPage.boxes}(225, 45)`)).bright; // the title, white at the bottom of the picture
    await ev(`SSVEGo.command('snapshot')`);
    const shot = await download(seen, pngName, 30000);
    const p = png(shot);
    check(p.magic === '89504e470d0a1a0a' && p.width === film.width && p.height === film.height && p.chunks[0] === 'IHDR' && p.chunks.at(-1) === 'IEND' && !p.chunks.some((c) => /^[tiz]TXt$/.test(c)),
      what + ': the snapshot is ' + JSON.stringify(p));
    await setFiles('#smoke-film', [shot]);
    const pixels = await ev(`(async () => {
      const b = await createImageBitmap(document.getElementById('smoke-film').files[0]);
      const c = document.createElement('canvas'); c.width = b.width; c.height = b.height;
      const x = c.getContext('2d'); x.drawImage(b, 0, 0);
      const d = x.getImageData(0, 0, b.width, b.height).data, box = { x0: 2, y0: 2, x1: -1, y1: -1 };
      for (let y = 1; y < b.height - 1; y++) for (let xx = 1; xx < b.width - 1; xx++) {
        const i = 4 * (y * b.width + xx);
        if ((d[i] + d[i + 1] + d[i + 2]) / 3 >= 225) { box.x0 = Math.min(box.x0, xx / b.width); box.y0 = Math.min(box.y0, y / b.height); box.x1 = Math.max(box.x1, xx / b.width); box.y1 = Math.max(box.y1, y / b.height); }
      }
      return { box, spots: ${JSON.stringify(grid)}.map(([fx, fy]) => Array.from(x.getImageData(Math.min(b.width - 1, Math.floor(fx * b.width)), Math.min(b.height - 1, Math.floor(fy * b.height)), 1, 1).data)) };
    })()`);
    const off = grid.filter((_, i) => !near(pixels.spots[i].slice(0, 3), preview.spots[i]) || pixels.spots[i][3] !== 255);
    check(near(pixels.spots[0].slice(0, 3), [0, 0, 224]) && off.length === 0, what + ': the snapshot differs from the preview at ' + JSON.stringify(off) + ': ' + JSON.stringify({ pixels: pixels.spots.slice(0, 6), preview: preview.spots.slice(0, 6) }));
    // The title is in the snapshot where the preview has it.
    check(!!words && pixels.box.x1 > pixels.box.x0 && ['x0', 'y0', 'x1', 'y1'].every((k) => Math.abs(pixels.box[k] - words[k]) < 0.02), what + ': the title is at ' + JSON.stringify(pixels.box) + ' in the snapshot, and at ' + JSON.stringify(words) + ' in the preview');
    await sleep(300);
    check(!(await ev(inPage.status)).startsWith('Export failed'), what + ': the snapshot failed: ' + await ev(inPage.status));

    /* The sound alone: a 16-bit WAV file of the mix, and nothing where there is nothing to hear. */
    const exportAs = async (label, kind, name, wait = 60000) => {
      await click('button[data-cmd="export"]');
      await until(`document.getElementById('export-dialog').open && !document.getElementById('export-options').hidden`, 20000, label + ': the export dialog to open');
      await click(`input[name="export-kind"][value="${kind}"]`);
      await until(`document.getElementById('export-start').textContent === ${JSON.stringify({ wav: 'Export audio', gif: 'Export GIF', mp4: 'Export MP4' }[kind])}`, 10000, label + ': the button to name the kind');
      await click('#export-start');
      return name ? download(seen, name, wait) : null;
    };
    const wavFile = await exportAs(what + ' wav', 'wav', 'ssve-audio.wav');
    await until(exportClosed, 20000, what + ': the WAV export to end');
    {
      const b = fs.readFileSync(wavFile), s = await state(), frames = Math.ceil((s.duration * 48000) / SECOND);
      check(b.toString('latin1', 0, 4) === 'RIFF' && b.toString('latin1', 8, 12) === 'WAVE' && b.toString('latin1', 12, 16) === 'fmt ' && b.toString('latin1', 36, 40) === 'data', what + ': the WAV file has the wrong head');
      check(b.readUInt16LE(20) === 1 && b.readUInt16LE(22) === 2 && b.readUInt32LE(24) === 48000 && b.readUInt16LE(34) === 16, what + ': the WAV file is not 16-bit PCM stereo at 48 kHz');
      check(b.readUInt32LE(40) === frames * 4 && b.length === 44 + frames * 4 && b.readUInt32LE(4) === b.length - 8, what + ': the WAV file is ' + b.length + ' bytes for ' + frames + ' frames');
      const sample = (i) => b.readInt16LE(44 + 4 * i);
      const rms = (from, to) => { let sum = 0; for (let i = Math.floor(from * 48000); i < Math.floor(to * 48000); i++) sum += sample(i) * sample(i); return Math.sqrt(sum / ((to - from) * 48000)) / 32768; };
      const goertzel = (hz, from, to) => {
        const k = 2 * Math.cos((2 * Math.PI * hz) / 48000), a = Math.floor(from * 48000), z = Math.floor(to * 48000);
        let s1 = 0, s2 = 0;
        for (let i = a; i < z; i++) { const s0 = sample(i) / 32768 + k * s1 - s2; s2 = s1; s1 = s0; }
        return (2 * Math.sqrt(Math.max(0, s1 * s1 + s2 * s2 - k * s1 * s2))) / (z - a);
      };
      const heard = { early: rms(0.3, 2.7), late: rms(3.5, 4.8), tone: goertzel(990, 0.3, 2.7), other: goertzel(440, 0.3, 2.7) };
      results[what] = { preview: preview.like, title: pixels.box, bitrates: asked, wav: heard, wavBytes: b.length };
      check(heard.early > 0.05 && heard.late < 0.001 && heard.tone > 0.1 && heard.other < 0.2 * heard.tone, what + ': the WAV file holds ' + JSON.stringify(heard));
    }
    // Mute the only track with sound: there is nothing to export, and the page says so without saving a file.
    await toEditor();
    await clickAt(await onHeader('music-1', true));
    await did(`s.tracks.find((t) => t.id === 'music-1').muted`, what + ': the music track to be muted');
    const before = downloaded.size;
    await exportAs(what + ' silent', 'wav', null);
    await until(`${inPage.status} === ${JSON.stringify(message.silent)}`, 20000, what + ': the status to say that there is no sound to export');
    await until(exportClosed, 20000, what + ': the silent export to end');
    await sleep(500);
    check(downloaded.size === before, what + ': a silent film saved a sound file');
    await clickAt(await onHeader('music-1', true));
    await did(`!s.tracks.find((t) => t.id === 'music-1').muted`, what + ': the music track to be unmuted');

    /* The animated GIF: 10 frames a second at 480 wide, drawn as the film is, and looping. */
    await ev(`(async () => { ${inPage.choose}('file-input', [await ${inPage.png}('green.png', '#00c000')]); })()`);
    await did('s.clips === 4 && s.duration === 10000000', what + ': the green picture to be added after the blue one', 30000);
    const gifFile = await exportAs(what + ' gif', 'gif', 'ssve-export.gif', 120000);
    await until(exportClosed, 20000, what + ': the GIF export to end');
    {
      const b = fs.readFileSync(gifFile), g = { head: b.toString('latin1', 0, 6), width: b.readUInt16LE(6), height: b.readUInt16LE(8), frames: 0, delays: [], loop: -1, end: false };
      let at = 13 + (b[10] & 0x80 ? 3 * (1 << ((b[10] & 7) + 1)) : 0);
      const skip = () => { while (b[at]) at += b[at] + 1; at++; };
      while (at < b.length) {
        const kind = b[at++];
        if (kind === 0x3b) { g.end = at === b.length; break; }
        if (kind === 0x21) {
          const label = b[at++];
          if (label === 0xf9) g.delays.push(b.readUInt16LE(at + 2));
          if (label === 0xff && b.toString('latin1', at + 1, at + 12) === 'NETSCAPE2.0') g.loop = b.readUInt16LE(at + 14);
          skip();
        } else if (kind === 0x2c) {
          g.frames++;
          const flags = b[at + 8];
          at += 9 + (flags & 0x80 ? 3 * (1 << ((flags & 7) + 1)) : 0) + 1;
          skip();
        } else throw new Error('a GIF with a block of kind ' + kind);
      }
      check(g.head === 'GIF89a' && g.width === 480 && g.height === 270 && g.frames === 100 && g.delays.length === 100 && g.delays.every((d) => d === 10) && g.loop === 0 && g.end,
        what + ': the GIF is ' + JSON.stringify({ ...g, delays: g.delays.length }));
      await setFiles('#smoke-film', [gifFile]);
      const frames = await ev(`(async () => {
        const d = new ImageDecoder({ data: await document.getElementById('smoke-film').files[0].arrayBuffer(), type: 'image/gif' });
        await d.tracks.ready;
        const out = { count: d.tracks.selectedTrack.frameCount, colors: [] };
        const c = document.createElement('canvas'); c.width = 480; c.height = 270; const x = c.getContext('2d', { willReadFrequently: true });
        for (const i of [0, 24, 49, 50, 75, 99]) {
          const { image } = await d.decode({ frameIndex: i });
          x.drawImage(image, 0, 0); image.close();
          out.colors.push([[0.05, 0.05], [0.95, 0.95], [0.5, 0.05]].map(([fx, fy]) => Array.from(x.getImageData(Math.floor(fx * 480), Math.floor(fy * 270), 1, 1).data.slice(0, 3))));
        }
        return out;
      })()`);
      const blue = [0, 0, 224], green = [0, 192, 0];
      check(frames.count === 100 && frames.colors.slice(0, 3).every((c) => c.every((v) => near(v, blue))) && frames.colors.slice(3).every((c) => c.every((v) => near(v, green))), what + ': the frames of the GIF are ' + JSON.stringify(frames));
      results[what].gif = { ...g, delays: g.delays.length, bytes: b.length, colors: frames.colors[0][0] };
    }

    /* A film of more than thirty seconds is refused as a GIF, in words, before anything is made. */
    await ev(`(async () => {
      const files = [];
      for (const [i, color] of ['#c00000', '#00c0c0', '#c0c000', '#8000c0', '#c08000'].entries()) files.push(await ${inPage.png}('long-' + i + '.png', color));
      ${inPage.choose}('file-input', files);
    })()`);
    await did('s.clips === 9 && s.duration === 35000000', what + ': five more pictures to make the film 35 seconds long', 60000);
    await click('button[data-cmd="export"]');
    await until(`document.getElementById('export-dialog').open && !document.getElementById('export-options').hidden`, 20000, what + ': the export dialog to open');
    await click('input[name="export-kind"][value="gif"]');
    await until(`document.getElementById('export-plan').textContent === ${JSON.stringify(message.long)} && document.getElementById('export-start').disabled`, 10000, what + ': the dialog to refuse the GIF of a long film: ' + await ev(`document.getElementById('export-plan').textContent`));
    check(await ev(`document.getElementById('export-grades').hidden === true && document.getElementById('export-sizes').hidden === false`), what + ': a GIF offers a quality');
    const refused = downloaded.size;
    await ev(`SSVEGo.setFormat(1920, 1080)`); // the dialog is open: the film does not change its length
    await click('#export-start'); // a disabled button does nothing
    await sleep(300);
    check(downloaded.size === refused && await ev(`document.getElementById('export-dialog').open`), what + ': a disabled Export GIF did something');
    // In Spanish, the same words; and the sound alone is not held to the limit.
    await ev(`(() => { const s = document.getElementById('lang'); s.value = 'es'; s.dispatchEvent(new Event('change', { bubbles: true })); })()`);
    await did(`s.language === 'es'`, what + ': to switch to Spanish');
    await click('input[name="export-kind"][value="mp4"]');
    await click('input[name="export-kind"][value="gif"]');
    await until(`document.getElementById('export-plan').textContent === 'La exportación a GIF está limitada a 30 segundos: recorta tu línea de tiempo o exporta a MP4.'`, 10000, what + ': the limit of a GIF in Spanish: ' + await ev(`document.getElementById('export-plan').textContent`));
    await ev(`(() => { const s = document.getElementById('lang'); s.value = 'en'; s.dispatchEvent(new Event('change', { bubbles: true })); localStorage.removeItem('ssve-lang'); })()`);
    await did(`s.language === 'en'`, what + ': to switch back to English');
    await click('input[name="export-kind"][value="wav"]');
    await until(`!document.getElementById('export-start').disabled && document.getElementById('export-grades').hidden && document.getElementById('export-captions').hidden`, 10000, what + ': the sound alone to be offered for a long film');
    await click('input[name="export-kind"][value="mp4"]');
    await click('#export-close');
    await until(exportClosed, 10000, what + ': Close to close the export');
    results[what].long = { message: message.long };
  }

  /* 19. Per-clip Color adjustments (grayscale) and Picture-in-Picture overlays (BR V2 over V1), preview and exported MP4. */
  {
    const what = 'color-pip';
    const RED = [224, 0, 0], GREEN = [0, 192, 0], BLUE = [0, 0, 224];
    const isGray = (c, tol = 8) => Array.isArray(c) && Math.abs(c[0] - c[1]) <= tol && Math.abs(c[1] - c[2]) <= tol && Math.abs(c[0] - c[2]) <= tol && c[0] > 15 && c[0] < 120;
    // In a window of 1440 by 1000, in which all of the clip inspector (TRANSFORM, PiP, FADES, COLOR) is in view.
    await send('Emulation.setDeviceMetricsOverride', { width: 1440, height: 1000, deviceScaleFactor: 1, mobile: false });

    // 19a. Saturation 0% (grayscale) turns a pure red clip gray in live preview AND exported MP4.
    await editor(base);
    await ev(`(async () => { ${inPage.choose}('file-input', [await ${inPage.png}('red.png', '#e00000')]); })()`);
    await did('s.clips === 1', what + ': red picture to be added', 30000);
    await until(`(() => { const p = ${inPage.pixel}; return !!p && p[0] > 170 && p[1] < 60 && p[2] < 60; })()`, 20000, what + ': preview to show red before desaturating');

    const redId = clipsOn(await state(), 'video-1')[0].id;
    await clickAt(await spot('video-1', 2 * SECOND));
    await did(`s.selected === ${JSON.stringify(redId)}`, what + ': the red clip selected');
    await reveal('color-saturation'); // a tab chosen by hand stays while the same clip is selected
    await did(`'color-saturation' in s.places && 'color-reset' in s.places`, what + ': COLOR controls in inspector');
    {
      const r = await rectOf('color-saturation');
      await clickAt({ x: r.x + 2, y: r.y + r.h / 2 });
    }
    await did(`s.tracks.find((t) => t.id === 'video-1').clips[0].color?.saturation === -100`, what + ': Saturation slider set to 0% (-100)');
    await until(`(() => { const p = ${inPage.pixel}; return !!p && p[0] === p[1] && p[1] === p[2] && p[0] > 15 && p[0] < 120; })()`, 20000, what + ': preview to render crisp grayscale (R == G == B)');
    const grayPreview = await ev(inPage.pixel);
    check(isGray(grayPreview, 0), what + ': grayscale preview pixel is ' + JSON.stringify(grayPreview));

    const grayMp4 = await exportFilm(seen, 'grayscale color');
    await setFiles('#smoke-film', [grayMp4]);
    const grayWatch = await ev(`${inPage.watch}([1.0])`);
    check(isGray(grayWatch.colors[0], 8) && !near(grayWatch.colors[0], RED), what + ': grayscale exported MP4 pixel is ' + JSON.stringify(grayWatch.colors[0]));

    // Reset color restores neutral red; Ctrl+Z brings grayscale back.
    await clickAt(await named('color-reset'));
    await did(`!s.tracks.find((t) => t.id === 'video-1').clips[0].color`, what + ': Reset color');
    await until(`(() => { const p = ${inPage.pixel}; return !!p && p[0] > 170 && p[1] < 60 && p[2] < 60; })()`, 20000, what + ': preview back to pure red after Reset color');
    await toEditor();
    await key('z', CTRL, `s.tracks.find((t) => t.id === 'video-1').clips[0].color?.saturation === -100`, what + ': Ctrl+Z to restore grayscale');
    await until(`(() => { const p = ${inPage.pixel}; return !!p && p[0] === p[1] && p[1] === p[2] && p[0] > 15 && p[0] < 120; })()`, 20000, what + ': preview back to grayscale after Undo');
    await clickAt(await named('color-reset'));
    await did(`!s.tracks.find((t) => t.id === 'video-1').clips[0].color`, what + ': Reset color after Undo');

    // 19b. Picture-in-Picture Bottom-Right: V2 green over V1 blue -> blue top-left AND green bottom-right in preview AND exported MP4.
    await editor(base);
    await ev(`(async () => { ${inPage.choose}('file-input', [await ${inPage.png}('blue.png', '#0000e0'), await ${inPage.png}('green.png', '#00c000')]); })()`);
    await did('s.clips === 2 && s.duration === 10000000', what + ': blue and green pictures added on V1', 30000);
    await clickAt(await named('add-video'));
    await did('s.tracks.length === 5', what + ': add V2 video track');
    const v2Id = (await state()).tracks.find((t) => t.kind === 'video' && t.id !== 'video-1').id;
    // Drag green clip from V1 [5s..10s] onto V2 [0s..5s] directly over blue V1.
    await dragTo(await spot('video-1', 7.5 * SECOND), await spot(v2Id, 2.5 * SECOND));
    await did(`s.tracks.find((t) => t.id === ${JSON.stringify(v2Id)}).clips.length === 1 && s.duration === 5000000`, what + ': drag green clip onto V2 over blue V1');
    const greenId = clipsOn(await state(), v2Id)[0].id;

    // Before PiP, V2 green covers the whole frame.
    const pipSpots = [[0.2, 0.2], [0.8, 0.8]];
    const seenPiP = `${inPage.seen}(${JSON.stringify(pipSpots)}, ${JSON.stringify(GREEN)})`;
    await until(`(() => { const p = ${seenPiP}; return !!p && p.spots[0][1] > 140 && p.spots[1][1] > 140; })()`, 20000, what + ': V2 green full frame before PiP');

    // Select V2 green clip and click Bottom-Right PiP preset.
    await clickAt(await spot(v2Id, 2 * SECOND));
    await did(`s.selected === ${JSON.stringify(greenId)}`, what + ': the green clip selected');
    await reveal('transform-pip-br');
    await did(`'transform-pip-br' in s.places && 'transform-pip-full' in s.places && 'transform-pip-size' in s.places`, what + ': PiP controls in inspector');
    await clickAt(await named('transform-pip-br'));
    await did(`(() => { const t = s.tracks.find((x) => x.id === ${JSON.stringify(v2Id)}).clips[0].transform; return !!t && t.size === 0.3 && t.posX === 1 && t.posY === 1; })()`, what + ': Bottom-Right PiP preset');
    await until(`(() => { const p = ${seenPiP}; return !!p && p.spots[0][2] > 160 && p.spots[0][1] < 60 && p.spots[1][1] > 140 && p.spots[1][2] < 60; })()`, 20000, what + ': preview shows blue top-left and green bottom-right PiP');
    const pipPreview = await ev(seenPiP);
    check(near(pipPreview.spots[0], BLUE) && near(pipPreview.spots[1], GREEN), what + ': PiP preview spots: ' + JSON.stringify(pipPreview.spots));

    // Export MP4 and verify blue top-left AND green bottom-right match preview identically.
    const pipMp4 = await exportFilm(seen, 'pip bottom-right');
    await setFiles('#smoke-film', [pipMp4]);
    const pipWatch = await ev(`${inPage.watch}([1.0], ${JSON.stringify(pipSpots)})`);
    check(near(pipWatch.spots[0][0], BLUE) && near(pipWatch.spots[0][1], GREEN), what + ': PiP exported spots: ' + JSON.stringify(pipWatch.spots[0]));

    // Undo restores full-frame green; Redo restores BR PiP; Reset transform restores full-frame green.
    await toEditor();
    await key('z', CTRL, `!s.tracks.find((x) => x.id === ${JSON.stringify(v2Id)}).clips[0].transform`, what + ': Ctrl+Z to undo PiP');
    await until(`(() => { const p = ${seenPiP}; return !!p && p.spots[0][1] > 140 && p.spots[1][1] > 140; })()`, 20000, what + ': preview restored to full-frame green after Undo');
    await key('y', CTRL, `s.tracks.find((x) => x.id === ${JSON.stringify(v2Id)}).clips[0].transform?.size === 0.3`, what + ': Ctrl+Y to redo PiP');
    await clickAt(await named('transform-reset'));
    await did(`!s.tracks.find((x) => x.id === ${JSON.stringify(v2Id)}).clips[0].transform`, what + ': Reset transform clears PiP');
    await until(`(() => { const p = ${seenPiP}; return !!p && p.spots[0][1] > 140 && p.spots[1][1] > 140; })()`, 20000, what + ': preview restored to full-frame green after Reset');

    results[what] = { grayPreview, grayExported: grayWatch.colors[0], pipPreview: pipPreview.spots, pipExported: pipWatch.spots[0] };
  }

  /* 20. Dedicated Captions track, + Text stacking (T1/T2), fast cue editor, Burn-in isolation, and legacy Format 2 compat. */
  {
    const what = 'captions-track-multitext';
    await send('Emulation.setDeviceMetricsOverride', { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
    await editor(base);
    // Solid mid-blue background so white text (>= 220) and dark caption plate (<= 45) are unmistakably distinct.
    await ev(`(async () => {
      const c = document.createElement('canvas'); c.width = 1280; c.height = 720;
      const x = c.getContext('2d'); x.fillStyle = '#3c82d2'; x.fillRect(0, 0, 1280, 720);
      ${inPage.choose}('file-input', [new File([await new Promise((r) => c.toBlob(r, 'image/png'))], 'sky.png', { type: 'image/png' })]);
    })()`);
    await did('s.clips === 1', what + ': blue background added', 30000);

    // 20a. + Text stacking: click + Text -> creates T2 above T1; Undo removes T2; Redo restores T2.
    await clickAt(await named('add-text'));
    await did(`s.tracks.length === 5 && s.tracks[0].label === 'T2' && s.tracks[1].label === 'T1' && s.tracks[0].kind === 'text'`, what + ': + Text adds T2 over T1');
    const t2Id = (await state()).tracks[0].id;
    await toEditor();
    await key('z', CTRL, `s.tracks.length === 4 && s.tracks[0].label === 'Text'`, what + ': Undo + Text');
    await key('y', CTRL, `s.tracks.length === 5 && s.tracks[0].label === 'T2' && s.tracks[1].label === 'T1'`, what + ': Redo + Text');

    // Place a Title on T1 (center-middle, no backdrop) and verify strict SRT export does NOT leak titles!
    await seekTo(1 * SECOND, what + ': seek to 1s');
    await openMenu(await spot('text-1', 1 * SECOND));
    await press('ArrowDown'); await sleep(70);
    await press('Enter');
    await did(`s.tracks.find((t) => t.id === 'text-1').clips.length === 1`, what + ': Add text here on T1');
    await clickAt(await named('text-preset-0')); // Title preset (centered middle, no dark backdrop)
    await did(`s.tracks.find((t) => t.id === 'text-1').clips[0].overlay.style === 'title'`, what + ': apply Title preset on T1');
    // Strict SRT check: Title on T1 must NOT count as a caption or export to .srt.
    check((await state()).captions === 0, what + ': Title on T1 leaked into caption count');
    const dlBefore = downloaded.size;
    await ev(`SSVEGo.command('export-srt')`);
    await until(`${inPage.status} === 'There are no captions to export.'`, 10000, what + ': Title on T1 must not export as SRT');
    check(downloaded.size === dlBefore, what + ': empty SRT downloaded a file');

    // 20b. Fast caption authoring via Shift+C shortcut + cue-list inline edit + timing nudge + Split/+Next + Undo!
    await toEditor();
    await seekTo(1 * SECOND, what + ': seek to 1s for Shift+C');
    await press('c', SHIFT);
    await did(`s.tracks[0].kind === 'caption' && s.tracks[0].label === 'Captions' && s.captions === 1 && 'cue-start-dec' in s.places && 'cue-end-inc' in s.places && 'cue-next' in s.places`, what + ': Shift+C creates Captions track and cue at playhead');
    const capId = (await state()).tracks[0].id;
    const cue1Id = clipsOn(await state(), capId)[0].id;

    // Inline text edit in Caption Inspector.
    await clickAt(await named('text-words'));
    await press('a', CTRL);
    await send('Input.insertText', { text: 'Subtitle line on Captions' });
    await did(`s.tracks[0].clips[0].overlay.text === 'Subtitle line on Captions'`, what + ': inline edit caption text');
    // Blur text field so edit coalesces cleanly.
    await clickAt(await spot(capId, 1500000));

    // Nudge start -0.1s and end +0.1s, verify timestamps, and verify Ctrl+Z undoes them cleanly!
    const beforeNudge = clipsOn(await state(), capId)[0];
    await clickAt(await named('cue-start-dec'));
    await did(`s.tracks[0].clips[0].start === ${beforeNudge.start - 100000} && s.tracks[0].clips[0].duration === ${beforeNudge.duration + 100000}`, what + ': nudge cue start -0.1s');
    await clickAt(await named('cue-end-inc'));
    await did(`s.tracks[0].clips[0].duration === ${beforeNudge.duration + 200000}`, what + ': nudge cue end +0.1s');
    await toEditor();
    await key('z', CTRL, `s.tracks[0].clips[0].duration === ${beforeNudge.duration + 100000}`, what + ': Ctrl+Z undoes end nudge');
    await key('z', CTRL, `s.tracks[0].clips[0].start === ${beforeNudge.start} && s.tracks[0].clips[0].duration === ${beforeNudge.duration}`, what + ': Ctrl+Z undoes start nudge');

    // + Next cue appends cue 2 right after cue 1; clicking cue 1 row seeks & selects cue 1.
    await clickAt(await named('cue-next'));
    await did(`s.captions === 2 && s.tracks[0].clips.length === 2`, what + ': + Next adds cue 2');
    await clickAt(await named('cue-row-' + cue1Id));
    await did(`s.selected === ${JSON.stringify(cue1Id)} && s.playhead === ${beforeNudge.start}`, what + ': click cue 1 row seeks and selects cue 1');

    // 20c. Simultaneous Title on T1 (middle) + Subtitle on Captions (bottom with dark plate) rendered TOGETHER in preview AND exported MP4!
    await seekTo(1500000, what + ': seek to 1.5s where Title and Subtitle overlap');
    // Sample preview: Title has bright white pixels in middle band (y 0.35..0.65), Subtitle has dark backdrop plate at bottom (y 0.80..0.96).
    const bandBoxes = `((yMin, yMax) => {
      const c = document.getElementById('preview');
      if (!c || getComputedStyle(c).display === 'none' || !c.width) return null;
      const s = SSVEGo.state().value, k = Math.min(c.width / s.width, c.height / s.height), x0 = (c.width - s.width * k) / 2, y0 = (c.height - s.height * k) / 2;
      const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
      let bright = 0, shade = 0;
      for (let y = Math.ceil(y0 + yMin * s.height * k); y < Math.floor(y0 + yMax * s.height * k); y++) {
        for (let x = Math.ceil(x0) + 1; x < x0 + s.width * k - 1; x++) {
          const i = 4 * (y * c.width + x), l = (d[i] + d[i + 1] + d[i + 2]) / 3;
          if (l >= 220) bright++; else if (l <= 45) shade++;
        }
      }
      return { bright, shade };
    })`;
    await until(`(() => { const m = ${bandBoxes}(0.35, 0.65), b = ${bandBoxes}(0.78, 0.96); return !!m && !!b && m.bright > 30 && b.shade > 200 && b.bright > 20; })()`, 20000, what + ': preview shows BOTH Title (middle) and Subtitle (bottom) simultaneously');
    const prevMid = await ev(`${bandBoxes}(0.35, 0.65)`);
    const prevBot = await ev(`${bandBoxes}(0.78, 0.96)`);

    // Export MP4 with Burn in captions ON -> BOTH Title (middle) and Subtitle (bottom) are rendered!
    const bothMp4 = await exportFilm(seen, 'title + caption burned in', { burnCaptions: true });
    await setFiles('#smoke-film', [bothMp4]);
    const filmBand = `(async (t) => {
      const file = document.getElementById('smoke-film').files[0];
      const v = document.createElement('video'); v.muted = true; v.preload = 'auto'; v.src = URL.createObjectURL(file);
      await new Promise((res, rej) => { v.onloadeddata = res; v.onerror = () => rej(new Error('video load failed')); setTimeout(() => rej(new Error('timeout')), 20000); });
      await new Promise((res, rej) => { v.onseeked = res; setTimeout(() => rej(new Error('seek timeout')), 20000); v.currentTime = t; });
      await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
      const W = 400, H = 225, c = document.createElement('canvas'); c.width = W; c.height = H;
      const x = c.getContext('2d', { willReadFrequently: true }); x.drawImage(v, 0, 0, W, H);
      const d = x.getImageData(0, 0, W, H).data;
      const count = (y0, y1) => { let bright = 0, shade = 0; for (let yy = Math.floor(y0 * H); yy < Math.floor(y1 * H); yy++) for (let xx = 1; xx < W - 1; xx++) { const i = 4 * (yy * W + xx), l = (d[i] + d[i + 1] + d[i + 2]) / 3; if (l >= 220) bright++; else if (l <= 45) shade++; } return { bright, shade }; };
      URL.revokeObjectURL(v.src);
      return { mid: count(0.35, 0.65), bot: count(0.78, 0.96) };
    })`;
    const burnedBoth = await ev(`${filmBand}(1.5)`);
    check(burnedBoth.mid.bright > 20 && burnedBoth.bot.shade > 150 && burnedBoth.bot.bright > 15, what + ': burned MP4 missing Title or Subtitle: ' + JSON.stringify(burnedBoth));

    // Export MP4 with Burn in captions OFF -> hides ONLY Captions (bottom gone!), keeps Title on T1 visible (middle still bright)!
    const titleOnlyMp4 = await exportFilm(seen, 'burn-in OFF keeps Title', { burnCaptions: false });
    await setFiles('#smoke-film', [titleOnlyMp4]);
    const titleOnly = await ev(`${filmBand}(1.5)`);
    check(titleOnly.mid.bright > 20 && titleOnly.bot.shade === 0 && titleOnly.bot.bright === 0, what + ': burn-in OFF should hide ONLY captions while keeping Title: ' + JSON.stringify(titleOnly));

    // 20d. Eye visibility toggle on Captions track hides captions in preview while keeping Title visible!
    await clickAt(await onHeader(capId, true));
    await did(`s.tracks[0].muted === true && s.status === 'Captions is hidden.'`, what + ': eye toggle hides Captions track');
    await until(`(() => { const m = ${bandBoxes}(0.35, 0.65), b = ${bandBoxes}(0.78, 0.96); return !!m && !!b && m.bright > 30 && b.shade === 0 && b.bright === 0; })()`, 20000, what + ': hidden Captions track omitted from preview while Title stays');
    await clickAt(await onHeader(capId, true));
    await did(`s.tracks[0].muted === false && s.status === 'Captions is visible.'`, what + ': eye toggle shows Captions track again');

    // 20e. Legacy Format 2 project with Caption-preset clip on Text track loads cleanly without error or data loss!
    const legacyProj = {
      version: 2,
      name: 'LegacyCaptionsV2',
      width: 1280,
      height: 720,
      fpsNum: 30,
      fpsDen: 1,
      nextId: 5,
      assets: [],
      tracks: [
        {
          id: 'text-1', name: 'Text', kind: 'text', volume: 1, muted: false,
          clips: [
            { id: 't1', start: 0, in: 0, duration: 2000000, overlay: { text: 'Legacy caption on Text', fadeIn: 0, fadeOut: 0, x: 0.5, y: 0.93, size: 0.05, color: '#ffffff', backdrop: true, valign: 'bottom', style: 'caption', subtitle: true } },
          ],
        },
        { id: 'video-1', name: 'Video', kind: 'video', volume: 1, muted: false, clips: [] },
        { id: 'audio-1', name: 'Audio', kind: 'audio', volume: 1, muted: false, clips: [] },
        { id: 'music-1', name: 'Music', kind: 'music', volume: 1, muted: false, clips: [] },
      ],
    };
    const legacyFile = path.join(profile, 'legacy-v2-captions.ssve.json');
    fs.writeFileSync(legacyFile, JSON.stringify(legacyProj, null, 2));
    await setFiles('#project-input', [legacyFile]);
    await did(`s.clips === 1 && s.tracks[0].kind === 'text' && s.tracks[0].clips[0].overlay.text === 'Legacy caption on Text' && s.tracks[0].clips[0].overlay.style === 'caption'`, what + ': legacy Format 2 caption-on-Text loads cleanly');
    check(await ev(`document.getElementById('fatal').hidden`), what + ': legacy project caused fatal error');

    results[what] = { t2Id, prevMid, prevBot, burnedBoth, titleOnly, legacyLoaded: true };
  }

  /* 21. Auto-caption: opt-in speech recognition on the device. The real recognizer
     (tinyasr.wasm) starts in the real worker under the real policy, with Trusted
     Types; the captions themselves are made from a stand-in worker that hears the
     mix of the film and says what a person would. Nothing reaches Hugging Face:
     the browser is told to answer what the page asks it for. */
  {
    const what = 'auto-caption';
    const asr = (id) => `document.getElementById('asr-${id}')`;
    const open = `(${asr('dialog')}.open && !${asr('options')}.hidden)`;
    const message = `${asr('message')}.textContent`;
    const hf = { mode: 'off', held: [], asked: [], pack: null, vad: null };
    paused = (p) => {
      hf.asked.push({ url: p.request.url, headers: p.request.headers });
      if (hf.mode === 'hold') { hf.held.push(p.requestId); return; }
      if (hf.mode === 'off') { send('Fetch.failRequest', { requestId: p.requestId, errorReason: 'Failed' }).catch(() => {}); return; }
      const vad = /silero_vad/.test(p.request.url);
      const body = hf.mode === 'bad' ? Buffer.alloc((vad ? hf.vad : hf.pack).length, 7) : vad ? hf.vad : hf.pack;
      send('Fetch.fulfillRequest', {
        requestId: p.requestId, responseCode: 200, body: body.toString('base64'),
        responseHeaders: [{ name: 'Content-Type', value: 'application/octet-stream' }, { name: 'Access-Control-Allow-Origin', value: '*' }],
      }).catch(() => {});
    };
    await send('Fetch.enable', { patterns: [{ urlPattern: 'https://huggingface.co/*' }, { urlPattern: 'https://*.hf.co/*' }] });
    // The workers the page starts report what they answer, to be read here.
    const spy = await send('Page.addScriptToEvaluateOnNewDocument', {
      source: `(() => { const W = window.Worker; window.__asr = []; window.Worker = class extends W { constructor(u, o) { super(u, o); this.addEventListener('message', (e) => window.__asr.push({ type: e.data && e.data.type, version: e.data && e.data.version, message: e.data && e.data.message })); } }; })()`,
    });
    // The records kept in the database of the models, by name (null: there is none).
    const kept = `(() => new Promise((resolve) => {
      const r = indexedDB.open('ssve-models', 1);
      r.onupgradeneeded = () => r.result.createObjectStore('packs', { keyPath: 'id' });
      r.onerror = () => resolve(null);
      r.onsuccess = () => { const q = r.result.transaction('packs').objectStore('packs').getAllKeys(); q.onsuccess = () => { r.result.close(); resolve(q.result.sort()); }; };
    }))()`;
    // What the dialog says and what was asked of the network, with a wait that fails.
    const untilSaid = (cond, ms, label) => until(cond, ms, label).catch(async (e) => {
      throw new Error(e.message.split('; the page:')[0] + '; the dialog says: ' + (await ev(message).catch(() => '?')) + '; asked: ' + JSON.stringify(hf.asked.map((a) => a.url)));
    });
    const pick = (lang) => ev(`(() => { const s = ${asr('lang')}; s.value = ${JSON.stringify(lang)}; s.dispatchEvent(new Event('change')); })()`);
    const badge = (lang, want) => until(`${asr('lang')}.value === ${JSON.stringify(lang)} && ${asr('badge')}.textContent === ${JSON.stringify(want)}`, 15000, what + ': the badge of ' + lang + ' to say ' + want);
    // The dialog opens from the button of the film's inspector, or, where that has
    // grown long with the list of captions and the button is below its fold, from the
    // command the button runs.
    const asking = async (button = true) => {
      if (button) {
        // Nothing selected: the inspector is the film's, which offers Auto-caption.
        await clickAt(await spot('music-1', 4 * SECOND));
        await did(`!s.selected`, what + ': nothing selected', 15000);
        await reveal('captions-auto');
        await did(`'captions-auto' in s.places`, what + ': the inspector offers Auto-caption', 15000);
        await sleep(500); // the inspector of the film is drawn, where the one of a caption was
        await clickAt(await named('captions-auto'));
      } else {
        await ev(`SSVEGo.command('auto-caption')`);
      }
      await until(open, 15000, what + ': the Auto-caption dialog to open');
    };
    const closeDialog = async () => { await ev(`${asr('close')}.click()`, true); await until(`!${asr('dialog')}.open`, 5000, what + ': the dialog to close'); };
    const picture = async () => {
      await ev(`(async () => ${inPage.choose}('file-input', [await ${inPage.png}('sky.png', '#3c82d2')]))()`);
      await did('s.clips === 1', what + ': a picture added');
    };

    // 21a. The real recognizer. A file that is no model goes to the real worker:
    // the recognizer starts (version 10) and refuses it in its own words, the page
    // says so in the user's, and keeps nothing.
    await editor(base);
    await picture();
    await asking();
    results[what] = { opened: await ev(`({ title: ${asr('title')}.textContent, langs: [...${asr('lang')}.options].map((o) => o.value), copy: document.querySelector('#asr-options .muted').textContent })`) };
    check(results[what].opened.copy === 'Speech recognition runs locally on your device. Only the chosen language pack (~28–37 MiB) is downloaded once from Hugging Face.', what + ': the dialog does not say where the recognition runs: ' + results[what].opened.copy);
    check(!hf.asked.length, what + ': the page asked the network for a model before it was asked to: ' + JSON.stringify(hf.asked));
    // All eleven languages of the site are offered, each by its own name, none of them said
    // to be unavailable: Catalan has the pack of Softcatalà (27.8 MiB, and 1.8 MiB of the
    // detector of speech that every language needs, 29.7 MB together).
    check(JSON.stringify(results[what].opened.langs) === JSON.stringify(['auto', 'en', 'ca', 'es', 'fr', 'de', 'pt', 'it', 'zh-Hans', 'zh-Hant', 'ja', 'ko']), what + ': the languages of the speech are ' + JSON.stringify(results[what].opened.langs));
    check(await ev(`!document.getElementById('asr-unavailable') && [...${asr('lang')}.options].every((o) => !/not available|yet/i.test(o.textContent))`), what + ': a language of the speech is said to be unavailable');
    await pick('ca');
    await badge('ca', 'Not downloaded');
    const catalan = await ev(`({ option: [...${asr('lang')}.options].find((o) => o.value === 'ca').textContent, size: ${asr('size')}.textContent, start: ${asr('start')}.disabled, download: ${asr('download')}.disabled, del: ${asr('delete')}.disabled })`);
    check(catalan.option === 'Català' && catalan.size === '29.7 MB' && catalan.start && !catalan.download && catalan.del, what + ': Catalan is not offered as a download of the pack of Softcatalà: ' + JSON.stringify(catalan));
    await pick('en');
    await badge('en', 'Not downloaded');
    const nothing = await ev(`({ start: ${asr('start')}.disabled, download: ${asr('download')}.disabled, del: ${asr('delete')}.disabled, size: ${asr('size')}.textContent, })`);
    check(nothing.start && !nothing.download && nothing.del && /MB$/.test(nothing.size), what + ': English is not offered as a download: ' + JSON.stringify(nothing));
    const junk = path.join(profile, 'junk');
    fs.mkdirSync(junk);
    fs.writeFileSync(path.join(junk, 'not-a-model.tzf'), Buffer.from('this is not a speech model, whatever its name says'));
    fs.writeFileSync(path.join(junk, 'silero_vad.onnx.gz'), Buffer.from('nor is this the detector of speech'));
    await setFiles('#asr-file', [path.join(junk, 'not-a-model.tzf'), path.join(junk, 'silero_vad.onnx.gz')]);
    await until(`${asr('message')}.dataset.kind === 'error' && ${open}`, 60000, what + ': the page to refuse a file that is no model');
    results[what].refused = await ev(`({ said: ${message}, workers: window.__asr })`);
    check(results[what].refused.said === 'This file is not a speech model this version can load.', what + ': a file that is no model is met with: ' + results[what].refused.said);
    check(results[what].refused.workers.some((m) => m.type === 'ready' && m.version === 10), what + ': the real recognizer did not start under the policy, or is not version 10: ' + JSON.stringify(results[what].refused.workers));
    check(results[what].refused.workers.some((m) => m.type === 'error' && /model|TZF/i.test(m.message || '')), what + ': the real recognizer did not refuse the file itself: ' + JSON.stringify(results[what].refused.workers));
    check((await ev(kept)) === null || (await ev(kept)).length === 0, what + ': a file that is no model was kept');
    await closeDialog();

    // From here the worker is a stand-in that hears what the page hands it (a
    // speech model is a file that starts with TZF1) and the list of packs names
    // packs of our own, so that a download can be checked to the byte.
    const html = fs.readFileSync(path.join(dist, 'editor', 'index.html'), 'utf8');
    const realWorker = /data-asr-worker="([^"]+)"/.exec(html)[1], listPath = /data-asr-models="([^"]+)"/.exec(html)[1];
    const list = JSON.parse(fs.readFileSync(path.join(dist, listPath), 'utf8'));
    hf.pack = Buffer.concat([Buffer.from('TZF1'), crypto.randomBytes(300000)]);
    hf.vad = crypto.randomBytes(20000);
    const sum = (b) => crypto.createHash('sha256').update(b).digest('hex');
    const english = list.packs.find((q) => q.id === 'en-ru-uk'), catalanPack = list.packs.find((q) => q.id === 'ca');
    Object.assign(english, { bytes: hf.pack.length, sha256: sum(hf.pack) });
    Object.assign(catalanPack, { bytes: hf.pack.length, sha256: sum(hf.pack) });
    Object.assign(list.vad, { bytes: hf.vad.length, sha256: sum(hf.vad) });
    const mock = `'use strict';
      let samples = 0, peak = 0, rate = 0;
      const say = (m) => self.postMessage(m);
      self.onmessage = (e) => {
        const m = e.data;
        try {
          if (m.type === 'init') say({ type: 'ready', version: 10 });
          else if (m.type === 'model') {
            if (new TextDecoder().decode(new Uint8Array(m.pack, 0, 4)) !== 'TZF1') throw new Error('not a tinyasr model file');
            say({ type: 'loaded', langs: ['en', 'es'] });
          } else if (m.type === 'transcribe') {
            const pcm = new Float32Array(m.pcm);
            samples += pcm.length;
            for (const v of pcm) peak = Math.max(peak, Math.abs(v));
            if (!m.last) { say({ type: 'chunk', seconds: pcm.length / 16000 }); return; }
            fetch('/__asr-log?samples=' + samples + '&peak=' + peak.toFixed(3) + '&lang=' + m.lang).then(() => say({ type: 'words', words: [
              { text: 'Hello', start: 0.5, end: 0.54 }, { text: 'there,', start: 0.9, end: 0.94 }, { text: 'friend.', start: 1.3, end: 1.34 },
              { text: 'This', start: 2.6, end: 2.64 }, { text: 'is', start: 2.9, end: 2.94 }, { text: 'a', start: 3.1, end: 3.14 }, { text: 'test.', start: 3.4, end: 3.44 },
            ] }));
          } else say({ type: 'freed' });
        } catch (err) { say({ type: 'error', message: String(err.message) }); }
      };`;
    const page = { type: 'text/html; charset=utf-8', body: html.replace(realWorker, '/editor/asr-worker.mock.js').replace(listPath, '/editor/asr-models.mock.json') };
    overrides.set('/editor/', page);
    overrides.set('/editor/index.html', page);
    overrides.set('/editor/asr-worker.mock.js', { type: 'text/javascript; charset=utf-8', body: mock });
    overrides.set('/editor/asr-models.mock.json', { type: 'application/json', body: JSON.stringify(list) });

    // 21b. A film with nothing in it has nothing to caption: no dialog, and a reason.
    await editor(base);
    await ev(`SSVEGo.command('auto-caption')`);
    await until(`${inPage.status} === 'Add a clip with speech first: there is nothing to caption yet.'`, 10000, what + ': an empty film to say that it has nothing to caption');
    check(await ev(`!${asr('dialog')}.open`), what + ': the dialog opened for an empty film');

    // 21c. Downloading: a click starts it, Cancel stops it and keeps nothing, a file that
    // is not the one published is refused and kept nowhere, and the right one is kept.
    await picture();
    await asking();
    check(!hf.asked.length, what + ': the page asked the network for a model before it was asked to: ' + JSON.stringify(hf.asked));
    await badge('en', 'Not downloaded');
    hf.mode = 'hold';
    await ev(`${asr('download')}.click()`, true);
    await until(`!${asr('run')}.hidden && ${asr('step')}.textContent === 'Downloading the speech model…'`, 10000, what + ': the download to begin');
    for (let i = 0; i < 100 && !hf.held.length; i++) await sleep(100);
    check(hf.held.length > 0, what + ': the download did not ask for the pack');
    await ev(`${asr('cancel')}.click()`, true);
    await until(`${open} && ${message} === 'Auto-captioning cancelled.'`, 10000, what + ': Cancel to stop the download');
    check(!(await ev(kept))?.length, what + ': a cancelled download was kept');
    hf.mode = 'bad';
    await ev(`${asr('download')}.click()`, true);
    await untilSaid(`${open} && ${message} === 'The download does not match the published file, so it was not kept.'`, 15000, what + ': a wrong file to be refused');
    check(!(await ev(kept))?.length, what + ': a download that does not match was kept');
    hf.mode = 'ok';
    hf.asked.length = 0;
    await ev(`${asr('download')}.click()`, true);
    await badge('en', 'Ready on this device');
    const got = hf.asked.map((a) => a.url.replace(/^https:\/\/huggingface\.co\/TelegramMessenger\/TinyASR\/resolve\/[0-9a-f]{40}\/models\//, '')).sort();
    check(JSON.stringify(got) === JSON.stringify(['en-ru-uk.tzf.gz', 'silero_vad.onnx.gz']), what + ': the page asked for ' + JSON.stringify(got));
    check(hf.asked.every((a) => !Object.keys(a.headers).some((k) => /^(cookie|authorization|referer)$/i.test(k))), what + ': a download carried cookies or a referrer');
    check(JSON.stringify(await ev(kept)) === JSON.stringify(['en-ru-uk', 'silero-vad']), what + ': the database of the models holds ' + JSON.stringify(await ev(kept)));
    check(await ev(`(async () => !(await indexedDB.databases()).some((d) => d.name === 'ssve-autosave' && false) && (await indexedDB.databases()).some((d) => d.name === 'ssve-models')) ()`), what + ': the models are not in a database of their own');
    const ready = await ev(`({ start: ${asr('start')}.disabled, download: ${asr('download')}.disabled, del: ${asr('delete')}.disabled })`);
    check(!ready.start && ready.download && !ready.del, what + ': a downloaded model is not ready to run: ' + JSON.stringify(ready));

    // 21d. A film with no sound has nothing to hear, and the words say so.
    await ev(`${asr('start')}.click()`, true);
    await until(`${open} && ${asr('message')}.dataset.kind === 'error' && ${message} === 'There is no sound to caption: the timeline has none, or every track with sound is muted.'`, 20000, what + ': a film without sound to be refused');
    check((await state()).captions === 0, what + ': captions were made from a silent film');
    await closeDialog();

    // 21e. A film with sound: the sound is mixed at 16 kHz, mono, the words come back and the captions are made, all in one undo step.
    await setFiles('#file-input', [wave(path.join(profile, 'speech.wav'), { seconds: 5, hertz: 440, rate: 48000, channels: 2 })]);
    await did('s.clips === 2', what + ': a sound added');
    const film = await state();
    const before = await ev(`${inPage.state}.canUndo`);
    await asking();
    await ev(`${asr('start')}.click()`, true);
    await did('s.captions === 2', what + ': the captions of the speech', 60000);
    await until(`!${asr('dialog')}.open`, 10000, what + ': the dialog to close once the speech is captioned');
    const made = await state();
    const track = made.tracks.find((t) => t.kind === 'caption');
    const cues = track.clips.map((c) => ({ start: c.start, text: c.overlay.text }));
    check(JSON.stringify(cues.map((c) => c.text)) === JSON.stringify(['Hello there, friend.', 'This is a test.']) && cues[0].start === 500000 && cues[1].start === 2600000, what + ': the captions are ' + JSON.stringify(cues));
    check(made.status === 'Captioned the speech: 2 caption(s) added.' && made.tracks[0].kind === 'caption', what + ': the editor says: ' + made.status);
    const log = asrLog.at(-1) || {};
    const wantSamples = Math.ceil((film.duration * 16000) / SECOND);
    check(Number(log.samples) === wantSamples && Number(log.peak) > 0.3 && Number(log.peak) < 0.42 && log.lang === 'en', what + ': the recognizer was given ' + JSON.stringify(log) + ', not ' + wantSamples + ' samples of a tone of 0.37');
    // One undo takes all the captions away, and one redo brings them back; an edit of
    // a caption is a step of its own.
    const capId = track.id, firstId = track.clips[0].id;
    await toEditor();
    await clickAt(await named('cue-row-' + firstId));
    await clickAt(await named('text-words'));
    await press('a', CTRL);
    await send('Input.insertText', { text: 'Edited by hand' });
    await did(`s.tracks.find((t) => t.kind === 'caption').clips[0].overlay.text === 'Edited by hand'`, what + ': a caption edited in the list');
    await clickAt(await spot(capId, 1500000));
    await key('z', CTRL, `s.tracks.find((t) => t.kind === 'caption').clips[0].overlay.text === 'Hello there, friend.' && s.captions === 2`, what + ': Undo takes the edit back, not the captions');
    await key('z', CTRL, `s.captions === 0 && s.canUndo === ${before}`, what + ': one Undo takes all the captions of the speech away');
    await key('y', CTRL, `s.captions === 2 && s.tracks[0].kind === 'caption'`, what + ': Redo brings them back');
    results[what].cues = cues;
    results[what].heard = log;

    // 21f. Delete removes what was downloaded, and nothing else; a model given as a
    // file is loaded by the recognizer, kept, and served for the languages it has.
    await asking(false);
    await ev(`${asr('delete')}.click()`, true);
    await until(`${message} === 'Downloaded speech models deleted.' && ${asr('badge')}.textContent === 'Not downloaded'`, 10000, what + ': the models to be deleted');
    check((await ev(kept)).length === 0 && (await ev(`${asr('delete')}.disabled`)), what + ': Delete left models behind: ' + JSON.stringify(await ev(kept)));
    fs.writeFileSync(path.join(junk, 'mine.tzf'), Buffer.concat([Buffer.from('TZF1'), crypto.randomBytes(5000)]));
    await setFiles('#asr-file', [path.join(junk, 'mine.tzf')]);
    await until(`${asr('message')}.dataset.kind === 'error' && ${message} === 'The voice detector is missing: choose its file (silero_vad.onnx.gz) together with the model.'`, 10000, what + ': a model without the detector of speech to be refused');
    await setFiles('#asr-file', [path.join(junk, 'mine.tzf'), path.join(junk, 'silero_vad.onnx.gz')]);
    await until(`${message} === 'Speech model loaded from the file.'`, 10000, what + ': a model given as a file to be loaded');
    await badge('en', 'Ready on this device');
    await pick('es');
    await badge('es', 'Ready on this device');
    check(JSON.stringify(await ev(kept)) === JSON.stringify(['file:mine.tzf', 'silero-vad']), what + ': the models kept: ' + JSON.stringify(await ev(kept)));
    await pick('fr');
    await badge('fr', 'Not downloaded');

    // 21f2. Catalan is a language like the others: its pack (the one of Softcatalà, from its
    // own repository and revision) is downloaded on a click and kept, the recognizer is asked
    // for "ca", and Delete takes it away.
    await pick('ca');
    await badge('ca', 'Not downloaded');
    check(await ev(`!${asr('download')}.disabled && ${asr('start')}.disabled`), what + ': Catalan is not ready to be downloaded');
    hf.asked.length = 0;
    await ev(`${asr('download')}.click()`, true);
    await badge('ca', 'Ready on this device');
    check(JSON.stringify(hf.asked.map((a) => a.url)) === JSON.stringify(['https://huggingface.co/softcatala/tinyasr-ca/resolve/703297aa591b9ff05cb60c72e0e20129f648a5c7/models/ca.tzf.gz']), what + ': the page asked for ' + JSON.stringify(hf.asked.map((a) => a.url)));
    check(JSON.stringify(await ev(kept)) === JSON.stringify(['ca', 'file:mine.tzf', 'silero-vad']), what + ': the models kept with Catalan: ' + JSON.stringify(await ev(kept)));
    const heard = asrLog.length;
    await ev(`${asr('start')}.click()`, true);
    await until(`!${asr('dialog')}.open`, 60000, what + ': the dialog to close once Catalan is captioned');
    check(asrLog.length === heard + 1 && asrLog.at(-1).lang === 'ca', what + ': the recognizer was not asked for Catalan: ' + JSON.stringify(asrLog.slice(heard)));
    await asking(false);
    await pick('ca');
    await ev(`${asr('delete')}.click()`, true);
    await until(`${message} === 'Downloaded speech models deleted.' && ${asr('badge')}.textContent === 'Not downloaded'`, 10000, what + ': the models, Catalan among them, to be deleted');
    check((await ev(kept)).length === 0, what + ': Delete left Catalan behind: ' + JSON.stringify(await ev(kept)));

    // 21g. How it looks: the dialog fits the window, dark and light, at the sizes of a
    // laptop, with its longest text (Catalan's name and a refusal).
    const fits = {};
    await closeDialog();
    const shots = process.env.SMOKE_SHOTS;
    for (const [w, h] of [[1280, 720], [1440, 900]]) {
      for (const look of ['dark', 'light']) {
        await send('Emulation.setDeviceMetricsOverride', { width: w, height: h, deviceScaleFactor: 1, mobile: false });
        await ev(`localStorage.setItem('ssve-theme', ${JSON.stringify(look)}); document.documentElement.dataset.theme = ${JSON.stringify(look)}; document.documentElement.dataset.mygoTheme = ${JSON.stringify(look)}; true`);
        await sleep(300);
        await asking(false);
        await pick('ca');
        await badge('ca', 'Not downloaded');
        await ev(`${asr('message')}.textContent = 'Download failed: the address did not answer.'; ${asr('message')}.dataset.kind = 'error'; true`);
        const box = await ev(`(() => { const r = ${asr('dialog')}.getBoundingClientRect(); return { top: r.top, bottom: r.bottom, left: r.left, right: r.right, w: innerWidth, h: innerHeight, scroll: ${asr('dialog')}.scrollHeight > ${asr('dialog')}.clientHeight }; })()`);
        fits[w + 'x' + h + ' ' + look] = box;
        check(box.top >= 0 && box.left >= 0 && box.bottom <= box.h && box.right <= box.w && !box.scroll, what + ': the dialog does not fit ' + w + 'x' + h + ' in the ' + look + ' look: ' + JSON.stringify(box));
        if (shots) fs.writeFileSync(path.join(shots, `asr-${w}x${h}-${look}.png`), Buffer.from((await send('Page.captureScreenshot', { format: 'png' })).data, 'base64'));
        await closeDialog();
      }
    }
    results[what].fits = fits;

    hf.mode = 'off';
    overrides.clear();
    paused = (p) => { send('Fetch.failRequest', { requestId: p.requestId, errorReason: 'Failed' }).catch(() => {}); };
    await send('Fetch.disable');
    await send('Page.removeScriptToEvaluateOnNewDocument', { identifier: spy.identifier });
    await send('Emulation.setDeviceMetricsOverride', { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  }

  /* 22. AI agent access (WebMCP). The browser is given a stand-in for the API, as Chrome
     offers it (document.modelContext) and then in the shape of the draft that replaces it
     (window.toolManager). What is checked is what the page does with it: nothing on offer
     until the user says so, in this tab; the tools as the editor lists them; every change
     one step of the user's own history; the questions that wait for a click left to it. */
  {
    const what = 'webmcp';
    const agent = (id) => `document.getElementById('agent-${id}')`;
    const shape = (open, register) => `(() => {
      const tools = new Map(), signals = [];
      window.__mcp = { tools, signals };
      ${open}
      window.__call = async (name, args) => {
        const d = tools.get(name);
        if (!d) return { missing: name };
        const r = await d.execute(args, { signal: new AbortController().signal });
        return { isError: !!r.isError, body: JSON.parse(r.content[0].text), types: r.content.map((c) => c.type) };
      };
      const take = (name, def, signal) => {
        if (tools.has(name)) throw new Error('a second tool called ' + name);
        tools.set(name, def);
        signals.push(signal);
        signal.addEventListener('abort', () => tools.delete(name), { once: true });
        return Promise.resolve();
      };
      ${register}
    })()`;
    const flat = shape('', `Object.defineProperty(document, 'modelContext', { configurable: true, value: { registerTool: (def, o) => take(def.name, def, o.signal) } });`);
    const nested = shape('', `Object.defineProperty(window, 'toolManager', { configurable: true, value: { registerTool: (def, o) => take(def.name, Object.assign({ name: def.name, execute: def.execute }, def.naturalLanguageProperties, { nested: true }), o.signal) } });`);
    const call = (name, args) => ev(`__call(${JSON.stringify(name)}, ${JSON.stringify(args)})`);
    const said = `document.getElementById('status').textContent`;
    const hf = { asked: [] };
    const picture = async () => {
      await ev(`(async () => ${inPage.choose}('file-input', [await ${inPage.png}('sky.png', '#3c82d2')]))()`);
      await did('s.clips === 1', what + ': a picture added');
    };
    const rev = async () => (await call('get_project', {})).body.revision;
    const clipsOf = async () => (await call('get_project', {})).body.tracks.flatMap((t) => t.clips.map((c) => ({ ...c, track: t.id })));
    results[what] = {};

    // 22a. A browser that offers no tools: the control is not there, and nothing else differs.
    await navigate(base + '/editor/');
    await ev(`sessionStorage.clear(); true`);
    await editor(base);
    results[what].none = await ev(`({ hidden: document.getElementById('agent').hidden, shown: getComputedStyle(document.getElementById('agent')).display, on: ${agent('on')}.checked })`);
    check(results[what].none.hidden && results[what].none.shown === 'none' && !results[what].none.on, what + ': a browser with no WebMCP is shown the control: ' + JSON.stringify(results[what].none));
    check(await ev(`document.getElementById('agent').getBoundingClientRect().width === 0`), what + ': the hidden control takes room');

    // 22b. A browser with the flat API of Chrome.
    const mock = await send('Page.addScriptToEvaluateOnNewDocument', { source: flat });
    paused = (p) => {
      hf.asked.push(p.request.url);
      send('Fetch.failRequest', { requestId: p.requestId, errorReason: 'Failed' }).catch(() => {});
    };
    await send('Fetch.enable', { patterns: [{ urlPattern: 'https://huggingface.co/*' }, { urlPattern: 'https://*.hf.co/*' }] });
    await editor(base);
    results[what].start = await ev(`({ shown: getComputedStyle(document.getElementById('agent')).display, on: ${agent('on')}.checked, frames: ${agent('frames')}.checked, framesOff: ${agent('frames')}.disabled, badge: ${agent('badge')}.hidden, tools: __mcp.tools.size, kept: sessionStorage.getItem('ssve-agent-access') })`);
    check(results[what].start.shown !== 'none' && !results[what].start.on && !results[what].start.frames && results[what].start.framesOff && results[what].start.badge && results[what].start.tools === 0 && results[what].start.kept === null,
      what + ': a new tab is not off, with no tool on offer: ' + JSON.stringify(results[what].start));
    await picture();
    const catalog = JSON.parse(await ev(`SSVEGo.agentCatalog().value`));
    check(catalog.length === 29 && new Set(catalog.map((c) => c.name)).size === catalog.length, what + ': the catalog lists ' + catalog.length + ' tools');
    await sleep(500);
    check((await ev(`__mcp.tools.size`)) === 0, what + ': tools are on offer though the user has not turned them on');

    await click('#agent-on');
    await until(`__mcp.tools.size === ${catalog.length}`, 15000, what + ': the whole catalog to be on offer');
    results[what].offered = await ev(`({ names: [...__mcp.tools.keys()].sort(), bad: [...__mcp.tools.values()].filter((d) => !d.title || !d.description || d.inputSchema.type !== 'object' || d.inputSchema.additionalProperties !== false || typeof d.execute !== 'function').map((d) => d.name), frames: ${agent('frames')}.disabled, kept: sessionStorage.getItem('ssve-agent-access'), local: localStorage.getItem('ssve-agent-access') })`);
    check(JSON.stringify(results[what].offered.names) === JSON.stringify(catalog.map((c) => c.name).sort()) && results[what].offered.bad.length === 0, what + ': what is offered is not the catalog: ' + JSON.stringify(results[what].offered));
    check(!results[what].offered.frames && results[what].offered.kept === '1' && results[what].offered.local === null, what + ': the choice is not kept in this tab alone: ' + JSON.stringify(results[what].offered));
    const annotations = await ev(`Object.fromEntries([...__mcp.tools].map(([n, d]) => [n, d.annotations]))`);
    check(annotations.get_project.readOnlyHint && annotations.get_project.untrustedContentHint && annotations.get_frame.untrustedContentHint && !annotations.add_text.readOnlyHint && annotations.get_export_options.readOnlyHint, what + ': the hints are wrong: ' + JSON.stringify(annotations));

    // Reads.
    const first = await call('get_project', {});
    check(first.body.ok && !first.isError && first.types.length === 1 && first.types[0] === 'text' && first.body.assets.length === 1 && first.body.totalClips === 1, what + ': get_project: ' + JSON.stringify(first).slice(0, 400));
    const asset = first.body.assets[0].id, clip = (await clipsOf())[0].id;
    const r0 = first.body.revision;
    check((await call('get_export_options', {})).body.ok && (await call('get_captions', {})).body.ok, what + ': the reads of the export options and the captions');
    check(await ev(`SSVEGo.state().value.revision === ${r0}`), what + ': the revision the tool tells is not the editor\'s');

    // Edits: each is one step, told in the status line, and selects what it made.
    const steps = [];
    const edit = async (name, args, said_) => {
      const before = await rev();
      const r = await call(name, args);
      if (!check(r.body.ok === true && !r.isError && r.body.revision === before + 1 && r.body.canUndo, what + ': ' + name + ' ' + JSON.stringify(args) + ': ' + JSON.stringify(r).slice(0, 300))) return r;
      check(await ev(`${said}.startsWith('Agent: ')`) && new RegExp(said_).test(await ev(said)), what + ': ' + name + ' said ' + (await ev(said)));
      steps.push(name);
      return r;
    };
    await edit('add_text', { text: 'Made by an agent', startSeconds: 0, durationSeconds: 2 }, 'added a text');
    check(await ev(`(() => { const s = SSVEGo.state().value; return !!s.selected; })()`), what + ': what the agent added is not selected');
    await edit('set_clip', { clipId: clip, fadeInSeconds: 0.5 }, 'changed a clip');
    await edit('split_clip', { clipId: clip, atSeconds: 2 }, 'split a clip');
    await edit('import_subtitles', { content: '1\n00:00:00,000 --> 00:00:01,500\nHello agent\n', name: 'hello.srt' }, 'imported 1 caption');
    await edit('add_clip', { assetId: asset }, 'added a clip');
    const cues = (await call('get_captions', {})).body;
    check(cues.ok && JSON.stringify(cues).includes('Hello agent'), what + ': the captions do not have the imported one: ' + JSON.stringify(cues).slice(0, 300));
    check(await ev(`SSVEGo.state().value.canUndo`) && (await ev(`${said}`)).length > 0, what + ': nothing to undo after the edits');

    // A stale revision is an answer and changes nothing.
    const now = await rev();
    const stale = await call('add_text', { text: 'late', ifRevision: now - 1 });
    check(stale.isError && stale.body.ok === false && stale.body.error.code === 'stale_revision' && (await rev()) === now, what + ': a stale revision: ' + JSON.stringify(stale));
    // What is not a call is an answer too, never a thrown error.
    for (const [name, args, code] of [['add_text', { text: 5 }, 'invalid_value'], ['add_text', { text: 'x', nope: 1 }, 'invalid_value'], ['delete_clip', { clipId: 'zz' }, 'not_found'], ['seek', {}, 'invalid_value']]) {
      const r = await call(name, args);
      check(r.isError && r.body.error && r.body.error.code === code, what + ': ' + name + ' ' + JSON.stringify(args) + ' is not refused with ' + code + ': ' + JSON.stringify(r));
    }
    check((await rev()) === now, what + ': refused calls changed the project');

    // Undo and redo are the agent's own: as many steps as it took, then its own changes are gone.
    const back = await call('undo', { steps: 2 });
    check(back.body.ok && back.body.steps === 2 && back.body.revision === now - 2, what + ': undo of two steps: ' + JSON.stringify(back));
    const again = await call('redo', {});
    check(again.body.ok && again.body.steps === 1 && again.body.revision === now - 1, what + ': redo: ' + JSON.stringify(again));
    await call('redo', {});
    // The user's own change is not the agent's to take back (nor is the agent's, once the user has changed on top of it, its to redo).
    await ev(`SSVEGo.setFormat(1080, 1920)`);
    const user = await rev();
    const refusedUndo = await call('undo', {});
    check(refusedUndo.isError && refusedUndo.body.error.code === 'not_agent_edit' && (await rev()) === user, what + ': the agent undid the user\'s change: ' + JSON.stringify(refusedUndo));
    check((await ev(`SSVEGo.state().value.width`)) === 1080, what + ': the format of the user was changed');
    // The agent's steps are the user's too: Undo of the bar takes back the user's, then the agent's last.
    await ev(`SSVEGo.command('undo')`);
    await ev(`SSVEGo.command('undo')`);
    check((await rev()) === user - 2, what + ': the user\'s Undo does not take the agent\'s steps one at a time');
    await ev(`SSVEGo.command('redo')`);
    await ev(`SSVEGo.command('redo')`);

    // Seeing and steering.
    check((await call('seek', { seconds: 1 })).body.ok && (await call('select_clip', { clipId: (await clipsOf())[0].id })).body.ok && (await call('get_task_status', {})).body.export.running === false, what + ': seek, select_clip or get_task_status');

    // The picture of the film is a second choice, off until made.
    const shut = await call('get_frame', {});
    check(shut.isError && shut.body.error.code === 'frames_disabled', what + ': a frame was given with the pictures off: ' + JSON.stringify(shut).slice(0, 200));
    await click('#agent-frames');
    const shot = await call('get_frame', { maxSide: 300 });
    check(shot.body.ok && shot.body.untrustedContentHint === true && shot.body.mimeType === 'image/jpeg' && /^\/9j\//.test(shot.body.data) && Math.max(shot.body.width, shot.body.height) <= 300 && shot.body.width >= 2, what + ': get_frame: ' + JSON.stringify(shot).slice(0, 200));
    const bigShot = await call('get_frame', {});
    check(bigShot.body.ok && Math.max(bigShot.body.width, bigShot.body.height) === 512, what + ': the default size of a frame: ' + bigShot.body.width + 'x' + bigShot.body.height);
    for (const args of [{ maxSide: 100 }, { maxSide: 900 }, { maxSide: 512.5 }, { size: 512 }, 7]) {
      const r = await call('get_frame', args);
      check(r.isError && r.body.error.code === 'invalid_value', what + ': get_frame ' + JSON.stringify(args) + ' was taken: ' + JSON.stringify(r).slice(0, 200));
    }
    results[what].frame = { width: shot.body.width, height: shot.body.height, bytes: shot.body.data.length };
    // The picture is of the film: after the agent's own edit, it is of what the editor shows.
    await click('#agent-frames');
    check((await call('get_frame', {})).body.error?.code === 'frames_disabled', what + ': frames still given after they were turned off');

    // Export and auto-caption wait for the user: a dialog opens, nothing starts, nothing is asked of the network.
    const before = await rev();
    const ex = await call('request_export', {});
    check(ex.body.ok && ex.body.status === 'awaiting_user', what + ': request_export: ' + JSON.stringify(ex));
    await until(asked, 20000, what + ': the export dialog to open');
    await sleep(500);
    check(await ev(`!SSVEGo.state().value.exporting && document.getElementById('export-run').hidden && !document.getElementById('export-start').disabled`) && (await rev()) === before, what + ': the export began, or the project changed');
    const busy = await call('request_auto_caption', {});
    check(busy.isError && busy.body.error.code === 'user_is_editing', what + ': a request with a dialog open: ' + JSON.stringify(busy));
    await click('#export-close');
    await until(`!document.getElementById('export-dialog').open`, 5000, what + ': the export dialog to close');
    const cap = await call('request_auto_caption', { language: 'en' });
    check(cap.body.ok && cap.body.status === 'awaiting_user', what + ': request_auto_caption: ' + JSON.stringify(cap));
    await until(`document.getElementById('asr-dialog').open && !document.getElementById('asr-options').hidden`, 15000, what + ': the auto-caption dialog to open');
    await sleep(1000);
    check(hf.asked.length === 0, what + ': the page asked Hugging Face before the user clicked: ' + JSON.stringify(hf.asked));
    check((await call('get_task_status', {})).body.dialog === 'asr-dialog', what + ': get_task_status does not see the dialog');
    await click('#asr-close');
    await until(`!document.getElementById('asr-dialog').open`, 5000, what + ': the auto-caption dialog to close');
    check((await rev()) === before && hf.asked.length === 0, what + ': the project changed or the network was asked');

    // A drag of the user's is not the agent's to stop: the tool says the user is busy (this one is the editor's own,
    // reached by what the editor does when a clip is pressed).
    results[what].steps = steps;

    // Turned off: every tool is taken back at once, and with them the sight of the film.
    await click('#agent-frames');
    await click('#agent-on');
    await until(`__mcp.tools.size === 0`, 5000, what + ': the tools to be taken back');
    results[what].off = await ev(`({ aborted: __mcp.signals.every((s) => s.aborted), n: __mcp.signals.length, frames: ${agent('frames')}.checked, framesOff: ${agent('frames')}.disabled, kept: sessionStorage.getItem('ssve-agent-access'), badge: ${agent('badge')}.hidden })`);
    check(results[what].off.aborted && results[what].off.n === catalog.length && !results[what].off.frames && results[what].off.framesOff && results[what].off.kept === null, what + ': turning it off: ' + JSON.stringify(results[what].off));

    // A tab that is turned on keeps it when it is loaded again; a page that is left takes the tools back.
    await click('#agent-on');
    await until(`__mcp.tools.size === ${catalog.length}`, 15000, what + ': the tools to be offered again');
    await editor(base);
    await until(`__mcp.tools.size === ${catalog.length} && ${agent('on')}.checked && !${agent('frames')}.checked`, 15000, what + ': the tab to keep the choice when it is loaded again, and the frames not');
    await ev(`window.dispatchEvent(new Event('pagehide')); true`);
    check(await ev(`__mcp.tools.size === 0 && __mcp.signals.every((s) => s.aborted)`), what + ': leaving the page did not take the tools back');
    await ev(`sessionStorage.clear(); true`);
    await send('Page.removeScriptToEvaluateOnNewDocument', { identifier: mock.identifier });

    // 22c. The shape of the draft that replaces it: the properties are nested and the hints are words.
    const shaped = await send('Page.addScriptToEvaluateOnNewDocument', { source: nested });
    await editor(base);
    check(await ev(`getComputedStyle(document.getElementById('agent')).display !== 'none' && !${agent('on')}.checked && __mcp.tools.size === 0`), what + ': the draft\'s API is not taken, or its tools are on offer before they are asked for');
    await picture();
    await click('#agent-on');
    await until(`__mcp.tools.size === ${catalog.length}`, 15000, what + ': the catalog to be on offer in the draft\'s shape');
    results[what].nested = await ev(`({ reads: [...__mcp.tools.values()].filter((d) => d.annotations.effectHint === 'none').map((d) => d.name).sort(), edits: [...__mcp.tools.values()].filter((d) => d.annotations.effectHint === 'modifies').length, untrusted: [...__mcp.tools.values()].filter((d) => d.annotations.outputTrustHint === 'untrusted').map((d) => d.name).sort(), titled: [...__mcp.tools.values()].every((d) => d.title && d.description && d.inputSchema && d.outputSchema && d.nested) })`);
    check(results[what].nested.titled && results[what].nested.reads.includes('get_project') && results[what].nested.edits > 10 && JSON.stringify(results[what].nested.untrusted) === JSON.stringify(['get_captions', 'get_frame', 'get_project']), what + ': the tools in the draft\'s shape: ' + JSON.stringify(results[what].nested));
    check((await call('get_project', {})).body.ok && (await call('add_text', { text: 'nested' })).body.ok, what + ': a tool of the draft\'s shape does not answer');
    await click('#agent-on');
    await until(`__mcp.tools.size === 0`, 5000, what + ': the tools to be taken back in the draft\'s shape');
    await ev(`sessionStorage.clear(); true`);
    await send('Page.removeScriptToEvaluateOnNewDocument', { identifier: shaped.identifier });

    check(hf.asked.length === 0, what + ': the network was asked: ' + JSON.stringify(hf.asked));
    paused = (p) => { send('Fetch.failRequest', { requestId: p.requestId, errorReason: 'Failed' }).catch(() => {}); };
    await send('Fetch.disable');
  }

  /* 23. The layout of the editor: the strip that shows the whole film above the
     timeline pans and zooms the timeline's view; the rail on the left and the tabs on the
     right change what they hold; the guides are drawn over the preview on request; the
     shapes of the header set the size of the film. */
  {
    const what = 'layout';
    results[what] = {};
    await editor(base);
    // a new film is 1280x720: the 16:9 button is the one that is lit, before any click
    const lit = `[...document.querySelectorAll('#ratios button[aria-pressed="true"]')].map((b) => b.dataset.size).join()`;
    await until(`${lit} === '1920x1080'`, 10000, what + ': 16:9 to be lit for the 1280x720 of a new film');
    // three pictures of five seconds make a film of fifteen
    await ev(`(async () => ${inPage.choose}('file-input', [await ${inPage.png}('a.png', '#3c82d2'), await ${inPage.png}('b.png', '#d2823c'), await ${inPage.png}('c.png', '#3cd282')]))()`);
    await did('s.clips === 3', what + ': three pictures added', 30000);
    await ev(`SSVEGo.command('fit')`);
    await ev(`SSVEGo.command('zoomin')`);
    await ev(`SSVEGo.command('zoomin')`);
    await did('s.zoom > 0', what + ': the timeline zoomed');

    // the strip: its box is named, and is as wide as the timeline, above it
    const strip = await rectOf('overview'), line = await rectOf('timeline');
    check(strip.w === line.w && strip.h >= 26 && strip.h <= 34 && strip.y + strip.h <= line.y + 1, what + ': the strip is at ' + JSON.stringify(strip) + ' and the timeline at ' + JSON.stringify(line));
    const lanes = strip.w - HEADER;
    const whole = async () => { const s = await state(); return Math.max(s.duration, SECOND); };
    const bracket = async () => {
      const s = await state(), all = await whole(), view = (lanes / s.zoom) * SECOND;
      return { x0: HEADER + (s.scroll / all) * lanes, x1: HEADER + ((s.scroll + view) / all) * lanes, scroll: s.scroll, zoom: s.zoom, view };
    };
    const at = (x) => ({ x: strip.x + x, y: strip.y + strip.h / 2 });
    let b = await bracket();
    check(b.x1 - b.x0 > 10 && b.x1 - b.x0 < lanes - 10, what + ': the view does not show part of the film: ' + JSON.stringify(b));

    // a press beside the bracket centres the view there, and does not zoom
    const target = HEADER + lanes * 0.85, wanted = ((target - HEADER) / lanes) * (await whole());
    await clickAt(at(target));
    await did(`s.scroll > ${b.scroll + 1000}`, what + ': a press on the strip to pan the timeline');
    let now = await bracket();
    check(Math.abs(now.scroll + now.view / 2 - wanted) < SECOND * 0.3 || now.x1 >= HEADER + lanes - 2, what + ': a press at ' + target + ' centred the view on ' + (now.scroll + now.view / 2) + ', not on ' + wanted);
    check(Math.abs(now.zoom - b.zoom) < 1e-3, what + ': a press on the strip zoomed the timeline: ' + b.zoom + ' to ' + now.zoom);

    // a press at the left end brings the start of the film back
    await clickAt(at(HEADER + 2));
    await did('s.scroll === 0', what + ': a press at the left end of the strip to show the start');

    // a drag of the bracket pans it
    b = await bracket();
    await dragTo(at((b.x0 + b.x1) / 2), at((b.x0 + b.x1) / 2 + 60));
    await did(`s.scroll > ${b.scroll + 1000}`, what + ': a drag of the bracket to pan the timeline');
    now = await bracket();
    check(Math.abs(now.zoom - b.zoom) < 1e-3, what + ': a drag of the bracket zoomed the timeline');

    // a drag of its right edge zooms
    b = now;
    await dragTo(at(b.x1), at(b.x1 + 40));
    await did(`s.zoom < ${b.zoom - 1e-3}`, what + ': a drag of the right edge to zoom the timeline out');
    now = await bracket();
    check(now.view > b.view, what + ': the view after the drag of an edge is ' + now.view + ', before ' + b.view);
    results[what].strip = { strip, before: b, after: now };

    // the rail on the left: each button brings up its own tab of the bin
    for (const [rail, parts, gone] of [['rail-titles', 'bin-title-0', 'search'], ['rail-captions', 'bin-captions-auto', 'bin-title-0'], ['rail-audio', 'bin-record', 'bin-captions-auto'], ['rail-media', 'search', 'bin-record']]) {
      await clickAt(await named(rail));
      await did(`${JSON.stringify(parts)} in s.places && !(${JSON.stringify(gone)} in s.places)`, what + ': ' + rail + ' to bring up its tab');
    }
    // a title is put on the timeline from its tab, at the playhead, and is one step to undo
    await clickAt(await named('rail-titles'));
    const texts = (await state()).clips;
    await clickAt(await named('bin-title-0'));
    await did(`s.clips === ${texts + 1}`, what + ': a title to be added from the Titles tab');
    await ev(`SSVEGo.command('undo')`);
    await did(`s.clips === ${texts}`, what + ': one undo to take the title away');
    await clickAt(await named('rail-media'));

    // the tabs on the right
    for (const [tab, want] of [['tab-captions', `'captions-add' in s.places && !('add-video' in s.places)`], ['tab-mix', `'add-video' in s.places && !('captions-add' in s.places)`], ['tab-clip', `!('add-video' in s.places) && !('captions-add' in s.places)`]]) {
      await clickAt(await named(tab));
      await did(want, what + ': ' + tab + ' to bring up its tab');
    }

    // the guides: off, drawn over the preview on request, and gone again
    const guides = () => ev(`(() => { const g = document.getElementById('guides'); const r = g.getBoundingClientRect(), p = document.getElementById('preview').getBoundingClientRect(); return { shown: getComputedStyle(g).display !== 'none', near: Math.abs(r.x - p.x) < 2 && Math.abs(r.y - p.y) < 2 && Math.abs(r.width - p.width) < 2, inline: !!g.querySelector('[style]') }; })()`);
    check(!(await guides()).shown, what + ': the guides are on in a new editor');
    await clickAt(await named('guides'));
    await until(`getComputedStyle(document.getElementById('guides')).display !== 'none'`, 10000, what + ': the guides to show');
    const on = await guides();
    check(on.shown && on.near && !on.inline, what + ': the guides are not over the preview: ' + JSON.stringify(on));
    await clickAt(await named('guides'));
    await until(`getComputedStyle(document.getElementById('guides')).display === 'none'`, 10000, what + ': the guides to hide');

    // the shapes of the header set the size of the film, and say which is in force
    for (const [shape, w, h] of [['9:16', 1080, 1920], ['1:1', 1080, 1080], ['16:9', 1920, 1080]]) {
      await click(`#ratios button[data-size="${w}x${h}"]`);
      await did(`s.width === ${w} && s.height === ${h}`, what + ': the shape ' + shape + ' to set the size of the film');
      check(await ev(`document.querySelector('#ratios button[data-size="${w}x${h}"]').getAttribute('aria-pressed') === 'true' && document.querySelectorAll('#ratios button[aria-pressed="true"]').length === 1`), what + ': ' + shape + ' is not the one shape marked');
    }
    // and 720p, which is 16:9 as well, lights it again
    await ev(`SSVEGo.setFormat(1280, 720)`);
    await did('s.width === 1280 && s.height === 720', what + ': 720p to be set');
    await until(`${lit} === '1920x1080'`, 10000, what + ': 16:9 to stay lit at 1280x720');
    await ev(`SSVEGo.setFormat(1080, 1080)`);
    await until(`${lit} === '1080x1080'`, 10000, what + ': 1:1 to be the one that is lit');
    check(await ev(`document.getElementById('fatal').hidden`), what + ': the editor broke');
    results[what].ok = true;
  }

  /* 24. Auto-detect: the language of the speech found on the device (tinylid). The
     detector of language and the voice detector are downloaded on a click, and kept
     once they are the published files; with the detector's answer scripted (the
     stand-in for the worker hears the sound and says what the test tells it to), a
     film that is silent, a speech the detector is unsure of and one in a language
     the site has no pack for are refused before anything else is downloaded; a
     language it is sure of has its pack downloaded in the same run (Catalan, and
     Chinese in the script the page resolves), the captions are made, and Cancel and
     Escape stop either phase and keep nothing half done. */
  {
    const what = 'auto-detect';
    const asr = (id) => `document.getElementById('asr-${id}')`;
    const open = `(${asr('dialog')}.open && !${asr('options')}.hidden)`;
    const message = `${asr('message')}.textContent`;
    const hf = { mode: 'off', held: [], asked: [], corrupt: () => false, lid: null, vad: null, pack: null };
    paused = (p) => {
      const url = p.request.url;
      hf.asked.push({ url, headers: p.request.headers });
      if (hf.mode === 'hold') { hf.held.push(p.requestId); return; }
      if (hf.mode === 'off') { send('Fetch.failRequest', { requestId: p.requestId, errorReason: 'Failed' }).catch(() => {}); return; }
      const kind = /silero_vad/.test(url) ? 'vad' : /tinylid/.test(url) ? 'lid' : 'pack';
      const body = hf.corrupt(kind) ? Buffer.alloc(hf[kind].length, 7) : hf[kind];
      send('Fetch.fulfillRequest', {
        requestId: p.requestId, responseCode: 200, body: body.toString('base64'),
        responseHeaders: [{ name: 'Content-Type', value: 'application/octet-stream' }, { name: 'Access-Control-Allow-Origin', value: '*' }],
      }).catch(() => {});
    };
    await send('Fetch.enable', { patterns: [{ urlPattern: 'https://huggingface.co/*' }, { urlPattern: 'https://*.hf.co/*' }] });
    // The workers the page starts, and whether each was ended, to be read here.
    const spy = await send('Page.addScriptToEvaluateOnNewDocument', {
      source: `(() => { const W = window.Worker; window.__asr = []; window.__workers = []; window.Worker = class extends W { constructor(u, o) { super(u, o); this.ended = false; window.__workers.push(this); this.addEventListener('message', (e) => window.__asr.push({ type: e.data && e.data.type, version: e.data && e.data.version, message: e.data && e.data.message })); } terminate() { this.ended = true; super.terminate(); } }; })()`,
    });
    const kept = `(() => new Promise((resolve) => {
      const r = indexedDB.open('ssve-models', 1);
      r.onupgradeneeded = () => r.result.createObjectStore('packs', { keyPath: 'id' });
      r.onerror = () => resolve(null);
      r.onsuccess = () => { const q = r.result.transaction('packs').objectStore('packs').getAllKeys(); q.onsuccess = () => { r.result.close(); resolve(q.result.sort()); }; };
    }))()`;
    const keptIs = async (want, label) => check(JSON.stringify((await ev(kept)) || []) === JSON.stringify(want), what + ': ' + label + ': the database of the models holds ' + JSON.stringify(await ev(kept)));
    const untilSaid = (cond, ms, label) => until(cond, ms, label).catch(async (e) => {
      throw new Error(e.message.split('; the page:')[0] + '; the dialog says: ' + (await ev(message).catch(() => '?')) + ', at the step ' + (await ev(`${asr('step')}.textContent`).catch(() => '?')) + '; asked: ' + JSON.stringify(hf.asked.map((a) => a.url)));
    });
    const pick = (lang) => ev(`(() => { const s = ${asr('lang')}; s.value = ${JSON.stringify(lang)}; s.dispatchEvent(new Event('change')); })()`);
    const badge = (want) => until(`${asr('badge')}.textContent === ${JSON.stringify(want)}`, 15000, what + ': the badge to say ' + want);
    const ask = async () => {
      await ev(`SSVEGo.command('auto-caption')`);
      await until(open, 15000, what + ': the Auto-caption dialog to open');
    };
    // The run is started once the dialog has read what the device holds.
    const run = async () => {
      await until(`!${asr('start')}.disabled`, 15000, what + ': the run to be ready to start');
      await ev(`${asr('start')}.click()`, true);
    };
    const closeDialog = async () => { await ev(`${asr('close')}.click()`, true); await until(`!${asr('dialog')}.open`, 5000, what + ': the dialog to close'); };
    const picture = async () => {
      await ev(`(async () => ${inPage.choose}('file-input', [await ${inPage.png}('sky.png', '#3c82d2')]))()`);
      await did('s.clips === 1', what + ': a picture added');
    };
    const packsAsked = () => hf.asked.filter((a) => /\.tzf/.test(a.url)).map((a) => a.url);
    const downloaded = (url) => url.replace(/^https:\/\/huggingface\.co\/(TelegramMessenger\/TinyASR|softcatala\/tinyasr-ca)\/resolve\/[0-9a-f]{40}\/models\//, '$1 ');
    const lang = () => ev(`${asr('lang')}.value`);

    // 24a. Opened for the first time, the dialog has the language detected. What it
    // downloads is said in sizes that are true: the language detector (3.7 MB) and the
    // voice detector (1.8 MB) together, and only the first where the second is kept.
    // A file that is no detector is refused by the real recognizer in its own words.
    await editor(base);
    await ev(`localStorage.removeItem('ssve-asr-lang'); localStorage.removeItem('ssve-asr-zh'); SSVELang.set('en'); true`);
    await picture();
    await ask();
    results[what] = { opened: await ev(`({ value: ${asr('lang')}.value, first: ${asr('lang')}.options[0].value + ' ' + ${asr('lang')}.options[0].textContent, copy: ${asr('copy-auto')}.hidden ? '' : ${asr('copy-auto')}.textContent, plain: ${asr('copy')}.hidden })`) };
    check(results[what].opened.value === 'auto' && results[what].opened.first === 'auto Auto-detect' && results[what].opened.plain, what + ': the dialog does not start with Auto-detect: ' + JSON.stringify(results[what].opened));
    check(results[what].opened.copy === 'Auto-detect downloads a small language detector (~3.7 MiB), then uses the matching language pack (~28–37 MiB).', what + ': the dialog does not say what Auto-detect downloads: ' + results[what].opened.copy);
    await badge('Not downloaded');
    const both = await ev(`({ size: ${asr('size')}.textContent, start: ${asr('start')}.disabled, download: ${asr('download')}.disabled, del: ${asr('delete')}.disabled })`);
    check(both.size === '5.5 MB' && both.start && !both.download && both.del, what + ': Auto-detect is not offered as a download of the two detectors (5.5 MB): ' + JSON.stringify(both));
    check(!hf.asked.length, what + ': the page asked the network for a model before it was asked to: ' + JSON.stringify(hf.asked));
    const junk = path.join(profile, 'junk24');
    fs.mkdirSync(junk);
    fs.writeFileSync(path.join(junk, 'silero_vad.onnx.gz'), Buffer.from('the detector of speech, whatever it is'));
    await setFiles('#asr-file', [path.join(junk, 'silero_vad.onnx.gz')]);
    await until(`${message} === 'Speech model loaded from the file.'`, 15000, what + ': the voice detector given as a file to be kept');
    await until(`${asr('size')}.textContent === '3.7 MB'`, 15000, what + ': the size to be the language detector alone where the voice detector is kept');
    await ev(`${asr('delete')}.click()`, true);
    await until(`${message} === 'Downloaded speech models deleted.' && ${asr('size')}.textContent === '5.5 MB'`, 15000, what + ': the models to be deleted');
    fs.writeFileSync(path.join(junk, 'tinylid.bin'), Buffer.from('this is not a language detector, whatever its name says'));
    await setFiles('#asr-file', [path.join(junk, 'tinylid.bin')]);
    await until(`${asr('message')}.dataset.kind === 'error' && ${open}`, 60000, what + ': the page to refuse a file that is no language detector');
    results[what].refused = await ev(`({ said: ${message}, workers: window.__asr })`);
    check(results[what].refused.said === 'This file is not a speech model this version can load.', what + ': a file that is no detector is met with: ' + results[what].refused.said);
    check(results[what].refused.workers.some((m) => m.type === 'error' && /language detector/.test(m.message || '')), what + ': the real recognizer did not refuse the file itself: ' + JSON.stringify(results[what].refused.workers));
    await keptIs([], 'a file that is no detector was kept');
    await closeDialog();

    // From here the worker is a stand-in that counts the speech it is handed and answers
    // what lidScript says, and the list names files of our own: the detectors at their
    // true sizes, the packs small.
    const html = fs.readFileSync(path.join(dist, 'editor', 'index.html'), 'utf8');
    const realWorker = /data-asr-worker="([^"]+)"/.exec(html)[1], listPath = /data-asr-models="([^"]+)"/.exec(html)[1];
    const list = JSON.parse(fs.readFileSync(path.join(dist, listPath), 'utf8'));
    const sum = (b) => crypto.createHash('sha256').update(b).digest('hex');
    hf.lid = Buffer.concat([Buffer.from('TLID'), crypto.randomBytes(list.lid.bytes - 4)]);
    hf.vad = crypto.randomBytes(list.vad.bytes);
    hf.pack = Buffer.concat([Buffer.from('TZF1'), crypto.randomBytes(300000)]);
    Object.assign(list.lid, { sha256: sum(hf.lid) });
    Object.assign(list.vad, { sha256: sum(hf.vad) });
    for (const pack of list.packs) Object.assign(pack, { bytes: hf.pack.length, sha256: sum(hf.pack) });
    const mock = `'use strict';
      let speech = 0, samples = 0, peak = 0;
      const say = (m) => self.postMessage(m);
      const head = (b) => new TextDecoder().decode(new Uint8Array(b, 0, 4));
      self.onmessage = async (e) => {
        const m = e.data;
        try {
          if (m.type === 'init') say({ type: 'ready', version: 10 });
          else if (m.type === 'lid-load') {
            if (head(m.lid) !== 'TLID') throw new Error('this is not a language detector this version can load');
            speech = 0;
            say({ type: 'lid-loaded', langs: 79 });
          } else if (m.type === 'lid-push') {
            speech += new Float32Array(m.pcm).length / 16000;
            say({ type: 'lid-pushed', seconds: Math.min(30, speech) });
          } else if (m.type === 'lid-finish') {
            const script = await (await fetch('/__lid-script')).json();
            if (script.hang) return;
            say({ type: 'lid', speechSeconds: script.speechSeconds === undefined ? Math.min(30, speech) : script.speechSeconds, top: script.top || [] });
          } else if (m.type === 'model') {
            if (head(m.pack) !== 'TZF1') throw new Error('not a tinyasr model file');
            say({ type: 'loaded', langs: ['en', 'es'] });
          } else if (m.type === 'transcribe') {
            const pcm = new Float32Array(m.pcm);
            samples += pcm.length;
            for (const v of pcm) peak = Math.max(peak, Math.abs(v));
            if (!m.last) { say({ type: 'chunk', seconds: pcm.length / 16000 }); return; }
            fetch('/__asr-log?samples=' + samples + '&peak=' + peak.toFixed(3) + '&lang=' + m.lang).then(() => say({ type: 'words', words: [
              { text: 'Hello', start: 0.5, end: 0.54 }, { text: 'there,', start: 0.9, end: 0.94 }, { text: 'friend.', start: 1.3, end: 1.34 },
              { text: 'This', start: 2.6, end: 2.64 }, { text: 'is', start: 2.9, end: 2.94 }, { text: 'a', start: 3.1, end: 3.14 }, { text: 'test.', start: 3.4, end: 3.44 },
            ] }));
          } else say({ type: 'freed' });
        } catch (err) { say({ type: 'error', message: String(err.message) }); }
      };`;
    const page = { type: 'text/html; charset=utf-8', body: html.replace(realWorker, '/editor/asr-worker.mock.js').replace(listPath, '/editor/asr-models.mock.json') };
    overrides.set('/editor/', page);
    overrides.set('/editor/index.html', page);
    overrides.set('/editor/asr-worker.mock.js', { type: 'text/javascript; charset=utf-8', body: mock });
    overrides.set('/editor/asr-models.mock.json', { type: 'application/json', body: JSON.stringify(list) });

    // 24b. Downloading the detectors: a file that is not the published one is refused
    // and kept nowhere, the right ones are kept, and only by the click.
    await editor(base);
    await picture();
    hf.mode = 'ok';
    hf.asked.length = 0;
    await ask();
    check((await lang()) === 'auto' && !hf.asked.length, what + ': the dialog did not open with Auto-detect, or asked the network');
    await badge('Not downloaded');
    hf.corrupt = (kind) => kind === 'lid';
    await ev(`${asr('download')}.click()`, true);
    await untilSaid(`${open} && ${message} === 'The download does not match the published file, so it was not kept.'`, 30000, what + ': a wrong language detector to be refused');
    await keptIs([], 'a detector that does not match was kept');
    hf.corrupt = () => false;
    hf.asked.length = 0;
    await ev(`${asr('download')}.click()`, true);
    await badge('Ready on this device');
    check(JSON.stringify(hf.asked.map((a) => downloaded(a.url)).sort()) === JSON.stringify(['TelegramMessenger/TinyASR silero_vad.onnx.gz', 'TelegramMessenger/TinyASR tinylid.bin.gz']), what + ': the page asked for ' + JSON.stringify(hf.asked.map((a) => a.url)));
    check(hf.asked.every((a) => !Object.keys(a.headers).some((k) => /^(cookie|authorization|referer)$/i.test(k))), what + ': a download carried cookies or a referrer');
    await keptIs(['silero-vad', 'tinylid'], 'the detectors');
    const ready = await ev(`({ start: ${asr('start')}.disabled, download: ${asr('download')}.disabled, del: ${asr('delete')}.disabled, size: ${asr('size')}.textContent })`);
    check(!ready.start && ready.download && !ready.del && ready.size === '3.7 MB', what + ': the detectors are not ready to run: ' + JSON.stringify(ready));
    await closeDialog();

    // 24c. Nothing to detect, so nothing is downloaded: a film that is silent, and sound
    // in which the voice detector finds no speech.
    await setFiles('#file-input', [wave(path.join(profile, 'silence.wav'), { seconds: 5, hertz: 440, rate: 48000, channels: 1, level: 0 })]);
    await did('s.clips === 2', what + ': a silent sound added');
    const fails = [];
    const refuse = async (script, want, label) => {
      lidScript = script;
      hf.asked.length = 0;
      await ask();
      await run();
      await untilSaid(`${open} && ${asr('message')}.dataset.kind === 'error' && ${message} === ${JSON.stringify(want)}`, 30000, what + ': ' + label);
      check(!packsAsked().length && (await state()).captions === 0, what + ': ' + label + ': a pack was asked for (' + JSON.stringify(packsAsked()) + ') or captions were made');
      await keptIs(['silero-vad', 'tinylid'], label);
      fails.push(want);
      await closeDialog();
    };
    const noSpeech = 'No speech was found to detect a language.';
    await refuse({ speechSeconds: 0, top: [] }, noSpeech, 'a silent film to be refused');
    await setFiles('#file-input', [wave(path.join(profile, 'speech24.wav'), { seconds: 5, hertz: 440, rate: 48000, channels: 1 })]);
    await did('s.clips === 3', what + ': a sound added');
    await refuse({ speechSeconds: 0.2, top: [] }, noSpeech, 'sound with no speech in it to be refused');

    // 24d. A language the detector is unsure of, or one this site has no pack for.
    const guess = (lang, p) => ({ lang, p });
    await refuse({ speechSeconds: 12, top: [guess('fi', 0.93), guess('et', 0.03)] }, 'Detected Finnish (93%), which does not have an Auto-caption pack yet. Choose a language manually.', 'a language without a pack (Finnish) to be refused');
    await refuse({ speechSeconds: 12, top: [guess('en', 0.5), guess('es', 0.2)] }, 'Could not reliably detect the language (best guess: English, 50%). Choose a language manually.', 'an unsure detector to be refused');
    await refuse({ speechSeconds: 1.2, top: [guess('en', 0.8), guess('es', 0.1)] }, 'Could not reliably detect the language (best guess: English, 80%). Choose a language manually.', 'a short speech the detector is not sure enough of to be refused');
    await refuse({ speechSeconds: 12, top: [guess('other', 0.9), guess('en', 0.05)] }, 'Could not detect the language of the speech. Choose a language manually.', 'speech of no language to be refused');
    await refuse({ speechSeconds: 12, top: [guess('en', 0.2), guess('es', 0.19)] }, 'Could not detect the language of the speech. Choose a language manually.', 'a guess that is too weak to be shown to be refused');
    results[what].refusals = fails;

    // 24e. Cancel stops the detection, and the worker with it.
    lidScript = { hang: true };
    hf.asked.length = 0;
    await ask();
    await run();
    await untilSaid(`!${asr('run')}.hidden && ${asr('step')}.textContent === 'Detecting the language…'`, 20000, what + ': the detection to begin');
    await ev(`${asr('cancel')}.click()`, true);
    await until(`${open} && ${message} === 'Auto-captioning cancelled.'`, 10000, what + ': Cancel to stop the detection');
    check(await ev(`window.__workers.every((w) => w.ended)`), what + ': a worker was left running after Cancel');
    check(!packsAsked().length, what + ': a pack was asked for while the language was being detected');
    await keptIs(['silero-vad', 'tinylid'], 'a cancelled detection');
    await closeDialog();

    // 24f. Catalan, the whole way: the language is detected, the pack is downloaded in the
    // same run (Escape stops that, a pack that does not match is refused, and neither is
    // kept), the recognizer is asked for "ca", and the captions are made in one undo step.
    lidScript = { speechSeconds: 12, top: [guess('ca', 0.94), guess('es', 0.03)] };
    await ask();
    hf.mode = 'hold';
    hf.held.length = 0;
    hf.asked.length = 0;
    await run();
    await untilSaid(`!${asr('run')}.hidden && ${asr('step')}.textContent === 'Detected Catalan (94%) — Downloading the speech model…'`, 30000, what + ': the pack of the language detected to be downloaded');
    for (let i = 0; i < 100 && !hf.held.length; i++) await sleep(100);
    check(hf.held.length === 1 && packsAsked().length === 1, what + ': the run did not ask for one pack: ' + JSON.stringify(hf.asked.map((a) => a.url)));
    await press('Escape');
    await until(`${open} && ${message} === 'Auto-captioning cancelled.'`, 10000, what + ': Escape to stop the download');
    check(await ev(`window.__workers.every((w) => w.ended)`), what + ': a worker was left running after Escape');
    await keptIs(['silero-vad', 'tinylid'], 'a cancelled download of a pack');
    hf.mode = 'ok';
    hf.corrupt = (kind) => kind === 'pack';
    await run();
    await untilSaid(`${open} && ${asr('message')}.dataset.kind === 'error' && ${message} === 'The download does not match the published file, so it was not kept.'`, 30000, what + ': a pack that does not match to be refused');
    await keptIs(['silero-vad', 'tinylid'], 'a pack that does not match');
    hf.corrupt = () => false;
    hf.asked.length = 0;
    const heard = asrLog.length;
    await run();
    await did('s.captions === 2', what + ': the captions of the speech', 60000);
    await until(`!${asr('dialog')}.open`, 10000, what + ': the dialog to close once the speech is captioned');
    check(JSON.stringify(packsAsked().map(downloaded)) === JSON.stringify(['softcatala/tinyasr-ca ca.tzf.gz']), what + ': the page asked for ' + JSON.stringify(packsAsked()));
    await keptIs(['ca', 'silero-vad', 'tinylid'], 'the pack of the language detected');
    check(asrLog.length === heard + 1 && asrLog.at(-1).lang === 'ca', what + ': the recognizer was not asked for Catalan: ' + JSON.stringify(asrLog.slice(heard)));
    const made = await state();
    check(made.status === 'Captioned the speech: 2 caption(s) added.' && made.tracks.find((t) => t.kind === 'caption').clips.length === 2, what + ': the editor says: ' + made.status);
    check(await ev(`window.__workers.every((w) => w.ended)`), what + ': a worker was left running after the run');
    await toEditor();
    await key('z', CTRL, `s.captions === 0`, what + ': one Undo takes all the captions of the speech away');

    // 24g. A pack the device holds is not downloaded again, and the run goes straight on.
    await ask();
    hf.asked.length = 0;
    await run();
    await did('s.captions === 2', what + ': the captions of the speech, with the pack kept', 60000);
    await until(`!${asr('dialog')}.open`, 10000, what + ': the dialog to close');
    check(!hf.asked.length, what + ': the page asked the network for what the device holds: ' + JSON.stringify(hf.asked.map((a) => a.url)));
    await toEditor();
    await key('z', CTRL, `s.captions === 0`, what + ': Undo, again');

    // 24h. Chinese is one language to the detector, and two scripts to the site: the page's
    // own, else the one last chosen, else the browser's, else Simplified. The pack is the
    // same, and downloaded once.
    const chinese = async (want, label, then) => {
      lidScript = { speechSeconds: 3, top: [guess('zh', 0.8), guess('yue', 0.1)] };
      const before = asrLog.length;
      await ask();
      await run();
      await did('s.captions > 0', what + ': the captions of the Chinese speech (' + label + ')', 60000);
      await until(`!${asr('dialog')}.open`, 10000, what + ': the dialog to close (' + label + ')');
      check(asrLog.length === before + 1 && asrLog.at(-1).lang === want, what + ': ' + label + ': the recognizer was asked for ' + JSON.stringify(asrLog.slice(before)) + ', not ' + want);
      await toEditor();
      await key('z', CTRL, `s.captions === 0`, what + ': Undo (' + label + ')');
      if (then) await then();
    };
    hf.asked.length = 0;
    await chinese('zh-Hans', 'the browser asks for no script');
    check(JSON.stringify(packsAsked().map(downloaded)) === JSON.stringify(['TelegramMessenger/TinyASR zh.tzf.gz']), what + ': the Chinese pack was asked for as ' + JSON.stringify(packsAsked()));
    await ask();
    await pick('zh-Hant');
    await pick('auto');
    await closeDialog();
    hf.asked.length = 0;
    await chinese('zh-Hant', 'the script last chosen', () => ev(`localStorage.removeItem('ssve-asr-zh'); SSVELang.set('zh-Hant'); true`));
    await chinese('zh-Hant', 'the page in Traditional Chinese', () => ev(`SSVELang.set('en'); true`));
    await chinese('zh-Hans', 'the page in English, with no script chosen');
    check(!packsAsked().length, what + ': the Chinese pack was downloaded again: ' + JSON.stringify(packsAsked()));

    // 24i. An agent that names a language has it offered, over the one the user chose
    // last; one that names none leaves what the user chose.
    await ask();
    await pick('ca');
    await closeDialog();
    const asked = async (args, want, label) => {
      const said = JSON.parse(await ev(`SSVEGo.agent('request_auto_caption', ${JSON.stringify(JSON.stringify(args))}).value`));
      check(said.ok && said.status === 'awaiting_user', what + ': ' + label + ': ' + JSON.stringify(said));
      await until(`${open} && ${asr('lang')}.value === ${JSON.stringify(want)}`, 15000, what + ': ' + label + ': the dialog to offer ' + want + ', it offers ' + (await lang()));
      await closeDialog();
    };
    await asked({ language: 'auto' }, 'auto', 'an agent asks for Auto-detect');
    await asked({ language: 'es' }, 'es', 'an agent asks for Spanish');
    await asked({}, 'ca', 'an agent names no language');
    check(await ev(`localStorage.getItem('ssve-asr-lang')`) === 'ca', what + ': an agent changed the language the user chose');
    await ask();
    check((await lang()) === 'ca', what + ': the menu did not offer the language the user chose last');
    await closeDialog();

    // 24j. Delete leaves no model behind, the detector of language among them.
    await ask();
    await pick('auto');
    await ev(`${asr('delete')}.click()`, true);
    await until(`${message} === 'Downloaded speech models deleted.' && ${asr('badge')}.textContent === 'Not downloaded'`, 10000, what + ': the models to be deleted');
    await keptIs([], 'Delete left models behind');
    await closeDialog();

    // 24k. How it looks, dark and light, at the sizes of a laptop, and in German, whose
    // words are the longest: the dialog fits the window, with Auto-detect chosen.
    const fits = {};
    const shots = process.env.SMOKE_SHOTS;
    for (const [w, h, look, tongue] of [[1280, 720, 'dark', 'en'], [1280, 720, 'light', 'en'], [1440, 900, 'dark', 'en'], [1440, 900, 'light', 'en'], [1280, 720, 'dark', 'de']]) {
      await send('Emulation.setDeviceMetricsOverride', { width: w, height: h, deviceScaleFactor: 1, mobile: false });
      await ev(`localStorage.setItem('ssve-theme', ${JSON.stringify(look)}); document.documentElement.dataset.theme = ${JSON.stringify(look)}; document.documentElement.dataset.mygoTheme = ${JSON.stringify(look)}; SSVELang.set(${JSON.stringify(tongue)}); true`);
      await sleep(300);
      await ask();
      await pick('auto');
      if (tongue === 'en') await badge('Not downloaded');
      else await sleep(500);
      if (shots && tongue === 'en') fs.writeFileSync(path.join(shots, `asr-auto-${w}x${h}-${look}.png`), Buffer.from((await send('Page.captureScreenshot', { format: 'png' })).data, 'base64'));
      await ev(`${asr('message')}.textContent = ${JSON.stringify(tongue === 'de' ? 'Die Sprache konnte nicht sicher erkannt werden (beste Vermutung: Englisch, 50 %). Wähle die Sprache manuell.' : 'Could not reliably detect the language (best guess: English, 50%). Choose a language manually.')}; ${asr('message')}.dataset.kind = 'error'; true`);
      const box = await ev(`(() => { const r = ${asr('dialog')}.getBoundingClientRect(); return { top: r.top, bottom: r.bottom, left: r.left, right: r.right, w: innerWidth, h: innerHeight, scroll: ${asr('dialog')}.scrollHeight > ${asr('dialog')}.clientHeight, auto: ${asr('lang')}.value }; })()`);
      fits[w + 'x' + h + ' ' + look + ' ' + tongue] = box;
      check(box.auto === 'auto' && box.top >= 0 && box.left >= 0 && box.bottom <= box.h && box.right <= box.w && !box.scroll, what + ': the dialog does not fit ' + w + 'x' + h + ' in the ' + look + ' look in ' + tongue + ': ' + JSON.stringify(box));
      await closeDialog();
    }
    await ev(`SSVELang.set('en'); true`);
    results[what].fits = fits;

    hf.mode = 'off';
    lidScript = {};
    overrides.clear();
    paused = (p) => { send('Fetch.failRequest', { requestId: p.requestId, errorReason: 'Failed' }).catch(() => {}); };
    await send('Fetch.disable');
    await send('Page.removeScriptToEvaluateOnNewDocument', { identifier: spy.identifier });
    await send('Emulation.setDeviceMetricsOverride', { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  }
}

// group says whether a process of the browser is still there, and ends
// them all when asked to.
function group(signal) {
  if (!proc || !proc.pid) return false;
  try { process.kill(-proc.pid, signal); return true; } catch { return false; }
}

// tidy leaves nothing behind, whatever happened: no browser, no server and
// no files. The browser is asked to close, then told to. Its helpers may
// write to the profile for a moment after it has gone, so they are ended
// first and the folder is removed until it stays removed.
async function tidy() {
  const ended = () => !proc || proc.exitCode !== null || proc.signalCode !== null;
  const wait = async (ms, done) => { for (let t = 0; t < ms && !done(); t += 50) await sleep(50); return done(); };
  if (!ended() && ws && ws.readyState === 1) browser('Browser.close').catch(() => {});
  if (!(await wait(3000, ended))) { proc.kill('SIGTERM'); await wait(3000, ended); }
  group('SIGKILL');
  await wait(5000, () => !group(0));
  try { if (ws) ws.close(); } catch { /* closed */ }
  server.closeAllConnections?.();
  if (server.listening) await new Promise((r) => server.close(r));
  for (let i = 0; profile && i < 50 && fs.existsSync(profile); i++) {
    try { fs.rmSync(profile, { recursive: true, force: true }); } catch { await sleep(100); }
  }
  if (profile && fs.existsSync(profile)) failures.push('the profile of the browser is still there: ' + profile);
}

// Stopped from outside, the check still ends its browser and removes its files.
for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP']) {
  process.once(signal, () => {
    group('SIGKILL');
    try { if (profile) fs.rmSync(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 }); } catch { /* as far as it went */ }
    process.exit(1);
  });
}

try {
  await run();
} catch (e) {
  failures.push('the check did not finish: ' + (e && e.stack ? e.stack : e));
} finally {
  await tidy();
}

console.log(JSON.stringify(results, null, 2));
if (process.env.SMOKE_LOGS) console.log(consoleLines.join('\n'));
if (problems.length) console.log('ERRORS ON THE PAGES:\n  ' + [...new Set(problems)].join('\n  '));
if (failures.length) console.log('FAILED:\n  ' + failures.join('\n  '));
if (!problems.length && !failures.length) console.log('ok: headers, start, look, hand-over, bar, keys, malformed calls, exports that play (with sound, square with text, cut by hand, lower third, title, 2x speed, freeze frame, cross-dissolve, dip to black, video into picture, restored autosave, captions burned in or hidden, grayscale color and PiP bottom-right), track solo, clip gain and normalize, a voice-over recorded from the microphone (and one that is refused), subtitles (.srt/.vtt import, edit, burn-in toggle, export, and malformed error handling), cancel, save, open and relink, a project of the first format, the media list, the blade, snapping, the menus, tracks, fades, a silent playhead, speed control, freeze frames, transitions (cross-dissolve and dip to black), local autosave and session recovery, color adjustments and PiP overlays, texts with looks, fades and backdrops, the Captions track, Auto-caption (the recognizer in its worker under Trusted Types, the models kept only on a click, the captions made in one undo step), AI agent access offered only when the user turns it on in the tab, in both shapes of the API, Auto-detect (the language found on the device, and its pack downloaded in the same run), the layout (the overview strip that pans and zooms the timeline, the rail and the tabs, the guides and the shapes of the header), and eleven languages');
process.exitCode = problems.length || failures.length ? 1 : 0;
