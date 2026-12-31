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
//   3. the look chosen on the landing page is the editor's too, and a file
//      chosen there arrives in the editor and shows in the preview;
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
//      opened.
//
// Any error on a page fails the check: an exception, console.error, a failed
// or refused request, a crash of the Go program.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';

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
  '.svg': 'image/svg+xml', '.png': 'image/png', '.ico': 'image/x-icon',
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

const server = http.createServer((req, res) => {
  let urlPath;
  try { urlPath = decodeURIComponent(new URL(req.url, 'http://localhost').pathname); } catch { urlPath = '/\0'; }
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
    case 'Browser.downloadWillBegin':
      downloaded.set(p.guid, { name: p.suggestedFilename, state: 'inProgress' });
      break;
    case 'Browser.downloadProgress':
      if (downloaded.has(p.guid)) downloaded.get(p.guid).state = p.state;
      break;
  }
}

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
  // watch plays a film file given to the input #smoke-film: the color in
  // its middle at some times, at other spots of the picture if asked (each
  // as fractions of its width and height) and how much of the picture is
  // of about the color like; and how loud its sound is in the first
  // seconds and later.
  watch: `(async (times, spots, like) => {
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
  Escape: [27, 'Escape'], Home: [36, 'Home'], End: [35, 'End'], ArrowLeft: [37, 'ArrowLeft'], ArrowRight: [39, 'ArrowRight'], Delete: [46, 'Delete'],
  ' ': [32, 'Space'], '?': [191, 'Slash'],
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

// barAgrees says whether the buttons of the bar that can have nothing to
// do are off exactly when the editor says their commands would do nothing.
const barAgrees = `(() => {
  const s = ${inPage.state}, off = (cmd) => document.querySelector('#bar button[data-cmd="' + cmd + '"]').getAttribute('aria-disabled') === 'true';
  return off('undo') === !s.canUndo && off('redo') === !s.canRedo && off('split') === !s.canSplit && off('delete') === !s.canDelete;
})()`;
const READY = 'Ready. Press ? for the keyboard shortcuts.';

// editor opens the editor in a new page and waits until it runs.
async function editor(base) {
  await navigate(base + '/editor/');
  await until(`!!window.SSVEGo && getComputedStyle(document.getElementById('loading')).display === 'none'`, 120000, 'the editor to start');
  check(await ev(`document.getElementById('fatal').hidden && document.querySelectorAll('#mygo canvas').length === 1 && !!document.querySelector('#mygo textarea')`), 'the editor started without its canvas, or with its crash notice');
  // A new editor says that it is ready, and has nothing to undo, redo, split or delete.
  await until(`${inPage.status} === ${JSON.stringify(READY)}`, 10000, 'the editor to say that it is ready');
  check(await ev(`${barAgrees} && ['undo', 'redo', 'split', 'delete'].every((cmd) => document.querySelector('#bar button[data-cmd="' + cmd + '"]').getAttribute('aria-disabled') === 'true')`), 'a new editor offers to undo, redo, split or delete');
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
async function exportFilm(seen, what, { format, quality } = {}) {
  await askExport(what);
  if (format) await click(`input[name="export-format"][value="${format}"]`);
  if (quality) await click(`input[name="export-quality"][value="${quality}"]`);
  const chosen = await ev(choices);
  check(!chosen.exporting && chosen.ready && chosen.format === chosen.size && (!format || chosen.format === format) && chosen.quality === (quality || 'standard') &&
    chosen.summary.startsWith(chosen.size.replace('x', ' × ') + ' · 30 fps · ') && /about [0-9.]+ (kB|MB|GB)$/.test(chosen.summary),
  what + ': the dialog offers ' + JSON.stringify(chosen));
  await click('#export-start');
  await until(`SSVEGo.state().value.exporting && !document.getElementById('export-run').hidden`, 20000, what + ': the export to start');
  const during = await ev(`(() => {
    const before = SSVEGo.state().value;
    SSVEGo.command('text'); SSVEGo.command('delete'); SSVEGo.command('undo'); SSVEGo.setFormat(1920, 1080);
    const after = SSVEGo.state().value;
    return { exporting: before.exporting, kept: before.clips === after.clips && before.width === after.width && before.height === after.height, said: after.status,
      locked: Array.from(document.querySelectorAll('#bar button[data-cmd]')).every((b) => b.disabled), options: document.getElementById('export-options').hidden,
      progress: !!document.querySelector('#export-run progress'), cancel: document.getElementById('export-cancel').textContent };
  })()`);
  check(during.exporting && during.kept && during.locked && during.options && during.progress && during.cancel === 'Cancel' && /export is running/.test(during.said),
    what + ': the editor is not locked while the film is made: ' + JSON.stringify(during));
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
    // The look, the landing page's script, the program, what runs it and the bridge.
    check(new Set(loaded).size === 5 && loaded.every((u) => /\.[0-9a-f]{8}\.(js|wasm)$/.test(u)), 'the pages load files not named by their hash: ' + loaded.join(' '));
    for (const u of new Set(loaded)) {
      const r = await fetch(base + u, { method: 'HEAD' });
      check(r.status === 200 && r.headers.get('cache-control') === 'public, max-age=31536000, immutable', u + ': Cache-Control: ' + r.headers.get('cache-control'));
      if (u.endsWith('.wasm')) check(r.headers.get('content-type') === 'application/wasm', u + ': Content-Type: ' + r.headers.get('content-type'));
    }
    results.headers = { notFound: nope.status, pages: index.cache, files: [...new Set(loaded)] };
  }

  /* The browser. */
  profile = fs.mkdtempSync(path.join(os.tmpdir(), 'ssve-smoke-'));
  downloads = path.join(profile, 'saved');
  fs.mkdirSync(downloads);
  const args = ['--no-sandbox', '--disable-gpu-sandbox', '--use-angle=swiftshader', '--use-gl=angle', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist',
    '--no-first-run', '--no-default-browser-check', '--mute-audio', '--autoplay-policy=no-user-gesture-required', '--window-size=1280,800',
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

  /* 3. From the landing page to the editor, with a file. */
  await navigate(base + '/');
  await until(`document.getElementById('engine').dataset.state === 'ready'`, 120000, 'the landing page to fetch the editor ahead');
  results.landing = await ev(`({ title: document.title, engine: document.getElementById('engine').textContent, canonical: document.querySelector('link[rel=canonical]').href })`);
  check(results.landing.title === 'SSVE – Super Simple Video Editor' && results.landing.canonical === 'https://ssve.org/', 'the landing page: ' + JSON.stringify(results.landing));
  // The look: as the system has it, then light, then dark. The choice is kept.
  const look = `({ name: document.getElementById('theme-name').textContent, page: document.documentElement.dataset.theme || '', editor: document.documentElement.dataset.mygoTheme || '', kept: localStorage.getItem('ssve-theme') })`;
  const looks = [await ev(look)];
  for (let i = 0; i < 2; i++) { await click('#btn-theme'); looks.push(await ev(look)); }
  results.look = { landing: looks.map((l) => l.name + ':' + l.page + ':' + l.kept).join(' ') };
  check(results.look.landing === 'Auto::null Light:light:light Dark:dark:dark' && looks[2].editor === 'dark', 'the look on the landing page: ' + JSON.stringify(looks));
  await ev(`(async () => { ${inPage.choose}('files', [await ${inPage.png}('card.png', 'rgb(40, 140, 220)')]); })()`);
  await until(`location.pathname === '/editor/' && !!window.SSVEGo && getComputedStyle(document.getElementById('loading')).display === 'none'`, 120000, 'the editor to open with the file chosen on the landing page');

  /* 2. The editor runs, and its loading notice is gone. */
  results.started = await ev(`({ loading: getComputedStyle(document.getElementById('loading')).display, fatal: document.getElementById('fatal').hidden, canvases: document.querySelectorAll('#mygo canvas').length,
    live: document.getElementById('status').getAttribute('aria-live'), api: Object.keys(SSVEGo).sort().join(' ') })`);
  check(results.started.loading === 'none' && results.started.fatal && results.started.canvases === 1 && results.started.live === 'polite', 'the editor did not start cleanly: ' + JSON.stringify(results.started));
  // The look chosen on the landing page is the editor's, page and canvas; back to the system's, nothing is kept.
  results.look.editor = await ev(look);
  check(results.look.editor.name === 'Dark' && results.look.editor.page === 'dark' && results.look.editor.editor === 'dark', 'the look in the editor: ' + JSON.stringify(results.look.editor));
  await click('#btn-theme');
  check(await ev(`(() => { const l = ${look}; return l.name === 'Auto' && !l.page && !l.editor && l.kept === null; })()`), 'the look, given back to the system: ' + JSON.stringify(await ev(look)));
  await until(`${inPage.state}.assets === 1`, 30000, 'the file from the landing page to arrive in the editor');
  await until(`(() => { const p = ${inPage.pixel}; return !!p && p[2] > 150 && p[0] < 110; })()`, 30000, 'the file from the landing page to show in the preview');
  results.handoff = { state: await state(), pixel: await ev(inPage.pixel) };
  check(results.handoff.state.clips === 1 && results.handoff.state.missing.length === 0 && /^Added 1 file/.test(results.handoff.state.status), 'the handed-over file: ' + JSON.stringify(results.handoff.state));

  // The buttons of the bar reach the editor, and what it does comes back.
  await click('#btn-play');
  await until(`document.getElementById('btn-play').textContent === 'Pause' && ${inPage.state}.playing`, 10000, 'Play to play');
  await click('#btn-play');
  await until(`document.getElementById('btn-play').textContent === 'Play' && !${inPage.state}.playing`, 10000, 'Pause to pause');
  await click('button[data-cmd="text"]');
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
  check(results.malformed.size === '1280x720' && /123 × 45 is not a size of film on offer/.test(results.malformed.said), 'a size of film that is not on offer: ' + JSON.stringify(results.malformed));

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
    await click('button[data-cmd="text"]'); // the status of the next one is told apart from this one's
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
  const tone = path.join(profile, 'tone.wav');
  {
    // Three seconds of a 440 Hz tone: 16-bit, one channel, 48 kHz.
    const rate = 48000, n = 3 * rate, wav = Buffer.alloc(44 + 2 * n);
    wav.write('RIFF', 0); wav.writeUInt32LE(36 + 2 * n, 4); wav.write('WAVEfmt ', 8); wav.writeUInt32LE(16, 16); wav.writeUInt16LE(1, 20); wav.writeUInt16LE(1, 22);
    wav.writeUInt32LE(rate, 24); wav.writeUInt32LE(2 * rate, 28); wav.writeUInt16LE(2, 32); wav.writeUInt16LE(16, 34); wav.write('data', 36); wav.writeUInt32LE(2 * n, 40);
    for (let i = 0; i < n; i++) wav.writeInt16LE(Math.round(12000 * Math.sin((2 * Math.PI * 440 * i) / rate)), 44 + 2 * i);
    fs.writeFileSync(tone, wav);
  }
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
  check(project.version === 1 && project.assets.length === 2 && project.assets.every((a) => /^s1:[0-9a-f]{64}$/.test(a.hash) && a.size > 0) && !JSON.stringify(project).includes('blob:'), 'the saved project: ' + JSON.stringify(results.saved));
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
  await click('button[data-cmd="text"]'); // the project now differs from the saved one: opening another asks first
  await until(`${inPage.state}.clips === 3 && ${inPage.state}.dirty`, 10000, 'Add text to add a clip');
  await setFiles('#project-input', [legacy]);
  await until(`/older version of SSVE/.test(${inPage.status})`, 10000, 'the old project to be refused');
  check((await state()).clips === 3 && dialogs.length === 1 && /^confirm: Open "old\.ssve"\?/.test(dialogs[0]), 'opening over unsaved changes: ' + JSON.stringify(dialogs) + ' ' + JSON.stringify(await state()));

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
    check(/^The film is now Vertical 9:16, 1080 × 1920\.$/.test(await ev(inPage.status)), 'four tracks: after the vertical format the status says: ' + await ev(inPage.status));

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
    check(kept === fromBar && results.styled.saved.size === '1080x1080' && results.styled.saved.clips === 'video:1 audio:1 music:1 text:1' && results.styled.saved.music === 0.5 &&
      JSON.stringify(results.styled.saved.overlay) === JSON.stringify(overlay), 'four tracks: the saved project: ' + JSON.stringify(results.styled.saved));
  }

  check(await ev(`document.getElementById('fatal').hidden`), 'the editor says it stopped');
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
if (!problems.length && !failures.length) console.log('ok: headers, start, look, hand-over, bar, keys, malformed calls, four exports that play (three with sound, one square with text on four tracks), cancel, save, open and relink');
process.exitCode = problems.length || failures.length ? 1 : 0;
