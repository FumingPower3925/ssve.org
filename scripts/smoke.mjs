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
//   3. a file chosen on the landing page arrives in the editor and shows in
//      the preview;
//   4. a film of pictures is exported, then that film and a sound file are
//      exported together: the result plays, shows the right pictures and
//      has a sound track that is heard;
//   5. the project is saved and, in a new page, opened again: the preview
//      stays, the media is found again without a second copy of any clip,
//      and the film is exported once more;
//   6. calls the editor cannot make sense of are refused, and it lives on.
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
  // watch plays a film file given to the input #smoke-film: the color in
  // its middle at some times, and how loud its sound is in the first
  // seconds and later.
  watch: `(async (times) => {
    const file = document.getElementById('smoke-film').files[0];
    const v = document.createElement('video'); v.muted = true; v.preload = 'auto';
    v.src = URL.createObjectURL(file);
    await new Promise((res, rej) => { v.onloadeddata = res; v.onerror = () => rej(new Error('the film does not play: ' + (v.error && v.error.message))); setTimeout(() => rej(new Error('the film did not load')), 20000); });
    const out = { seconds: v.duration, width: v.videoWidth, height: v.videoHeight, colors: [] };
    const c = document.createElement('canvas'); c.width = 64; c.height = 36; const x = c.getContext('2d');
    for (const t of times) {
      await new Promise((res, rej) => { v.onseeked = res; setTimeout(() => rej(new Error('the film did not seek to ' + t)), 20000); v.currentTime = t; });
      await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
      x.drawImage(v, 0, 0, 64, 36);
      out.colors.push(Array.from(x.getImageData(32, 18, 1, 1).data.slice(0, 3)));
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

// editor opens the editor in a new page and waits until it runs.
async function editor(base) {
  await navigate(base + '/editor/');
  await until(`!!window.SSVEGo && getComputedStyle(document.getElementById('loading')).display === 'none'`, 120000, 'the editor to start');
  check(await ev(`document.getElementById('fatal').hidden && document.querySelectorAll('#mygo canvas').length === 1 && !!document.querySelector('#mygo textarea')`), 'the editor started without its canvas, or with its crash notice');
  if (!(await ev(`document.getElementById('smoke-film')`))) {
    await ev(`document.body.appendChild(Object.assign(document.createElement('input'), { type: 'file', id: 'smoke-film', hidden: true })) && true`);
  }
}

// exportFilm asks for the film as a user does, checks that the editor is
// locked while it is made, and returns the file the page saved.
async function exportFilm(seen, what) {
  await click('button[data-cmd="export"]');
  await until(`document.getElementById('export-dialog').open`, 20000, what + ': the export to start');
  const during = await ev(`(() => {
    const before = SSVEGo.state().value;
    SSVEGo.command('text'); SSVEGo.command('delete'); SSVEGo.command('undo');
    const after = SSVEGo.state().value;
    return { exporting: before.exporting, kept: before.clips === after.clips, said: after.status,
      locked: Array.from(document.querySelectorAll('#bar button[data-cmd]')).every((b) => b.disabled),
      progress: !!document.querySelector('#export-dialog progress'), cancel: document.getElementById('export-cancel').textContent };
  })()`);
  check(during.exporting && during.kept && during.locked && during.progress && during.cancel === 'Cancel' && /export is running/.test(during.said),
    what + ': the editor is not locked while the film is made: ' + JSON.stringify(during));
  const file = await download(seen, 'ssve-export.mp4', 300000);
  await until(`!document.getElementById('export-dialog').open && !SSVEGo.state().value.exporting`, 10000, what + ': the export to end');
  check(await ev(`Array.from(document.querySelectorAll('#bar button[data-cmd]')).every((b) => !b.disabled)`), what + ': the bar stays locked after the export');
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
    const loaded = [...(index.body + ed.body).matchAll(/(?:src|data-wasm)="(\/[^"]+)"/g)].map((m) => m[1]);
    check(new Set(loaded).size === 4 && loaded.every((u) => /\.[0-9a-f]{8}\.(js|wasm)$/.test(u)), 'the pages load files not named by their hash: ' + loaded.join(' '));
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
  await ev(`(async () => { ${inPage.choose}('files', [await ${inPage.png}('card.png', 'rgb(40, 140, 220)')]); })()`);
  await until(`location.pathname === '/editor/' && !!window.SSVEGo && getComputedStyle(document.getElementById('loading')).display === 'none'`, 120000, 'the editor to open with the file chosen on the landing page');

  /* 2. The editor runs, and its loading notice is gone. */
  results.started = await ev(`({ loading: getComputedStyle(document.getElementById('loading')).display, fatal: document.getElementById('fatal').hidden, canvases: document.querySelectorAll('#mygo canvas').length,
    live: document.getElementById('status').getAttribute('aria-live'), api: Object.keys(SSVEGo).sort().join(' ') })`);
  check(results.started.loading === 'none' && results.started.fatal && results.started.canvases === 1 && results.started.live === 'polite', 'the editor did not start cleanly: ' + JSON.stringify(results.started));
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
    };
    const accepted = [];
    for (const [name, call] of Object.entries(calls)) {
      let r; try { r = call(); } catch (e) { r = { threw: String(e) }; }
      if (!r || typeof r.error !== 'string' || !r.error || 'value' in r) accepted.push(name + ' -> ' + JSON.stringify(r));
    }
    const aborted = SSVEGo.muxAbort('export-999'); // ending an export that is not running is not an error
    const s = SSVEGo.state();
    return { calls: Object.keys(calls).length, accepted, aborted: 'error' in aborted ? aborted.error : 'ok', alive: !!s.value && s.value.assets === 1 && s.value.clips === 1 };
  })()`);
  check(results.malformed.accepted.length === 0 && results.malformed.aborted === 'ok' && results.malformed.alive, 'malformed calls: ' + JSON.stringify(results.malformed));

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
  // An export that is cancelled saves nothing and gives the editor back.
  await click('button[data-cmd="export"]');
  await until(`document.getElementById('export-dialog').open`, 20000, 'the export to start');
  await click('#export-cancel');
  await until(`${inPage.status} === 'Export cancelled.' && !document.getElementById('export-dialog').open && !${inPage.state}.exporting`, 20000, 'the export to be cancelled');
  check(downloaded.size === 0 && (await state()).clips === 3, 'a cancelled export saved a file, or changed the project');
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
if (!problems.length && !failures.length) console.log('ok: headers, start, hand-over, bar, malformed calls, three exports that play (two with sound), save, open and relink');
process.exitCode = problems.length || failures.length ? 1 : 0;
