/* SSVE bridge: the page's side of the editor.
 *
 * The editor is Go compiled to WebAssembly (internal/editor, offered to this
 * script as window.SSVEGo by internal/platform/web). This script gives it
 * what only a page has: the media files and the elements that play them, the
 * preview canvas, file pickers and downloads, the bar of buttons above it with
 * its dialogs, and the WebCodecs encoders of the export. It also reads from
 * each file what the editor draws of it: the waveform of its sound and a
 * small picture. It offers all of that as window.SSVE.
 *
 * One rule holds the two together: a function the editor calls (SSVE.*)
 * never calls the editor back (SSVEGo.*) before it has returned. The editor
 * runs on one goroutine, and that goroutine is busy until then.
 *
 * Times are microseconds, as in the editor, unless a name says otherwise.
 * A plain script: no build step, no dependencies. */
(() => {
  'use strict';
  const WASM = (document.currentScript && document.currentScript.dataset.wasm) || '/editor/ssve.wasm';
  const TAG = (document.currentScript && document.currentScript.dataset) || {}; // the addresses of the speech recognizer, which the page names
  const $ = (id) => document.getElementById(id);
  const SSVE = (window.SSVE = {});
  const US = 1e6; // microseconds in a second
  const MIB = 1 << 20;

  // What the page says, it says in the language of the site (lang.js). A
  // page without that script speaks English.
  const fill = (text, args) => String(text).replace(/\{(\d)\}/g, (m, i) => (i < args.length ? args[i] : m));
  const L = window.SSVELang || { lang: 'en', t: (key, ...args) => fill(key, args), on() {} };
  const t = (key, ...args) => L.t(key, ...args);
  // decimal writes a number with digits after its mark, which is a comma
  // in every language of the site but English, Chinese, Japanese and Korean.
  const mark = () => (/^(en|zh|ja|ko)(-|$)/.test(L.lang) ? '.' : ',');
  const decimal = (n, digits) => n.toFixed(digits).replace('.', mark());
  // The editor starts in the language of the page: it reads this once, as
  // it starts (internal/platform/web: Attach).
  SSVE.lang = L.lang;

  const media = new Map(); // key -> {file, url, kind, seconds, sound}: every file the page holds
  const bound = new Map(); // asset id -> key of its file
  const pool = new Map(); // "key|track" -> {el, node, gain, at, level}: what the preview plays, and how loud
  let queued = []; // imports that came before the editor was ready
  let goReady = false; // the editor takes calls
  let dead = false; // the editor stopped
  let editorStarted = () => {}; // resolves agentReady, when the editor takes calls
  const agentReady = new Promise((resolve) => { editorStarted = resolve; });
  const agentFatal = []; // what webmcp.js has done when the editor is gone
  let nextKey = 1;
  let uses = 0; // counts the uses of the pool, to tell the oldest
  let picture = null; // what the editor last asked to show
  let rect = null; // where the preview goes, within #mygo
  let stale = false; // the preview must be drawn again
  let raf = 0;
  let depth = 0; // calls from the editor that have not returned
  let exporting = null; // what stops the export under way
  let toEditor = false; // the keyboard goes to the editor when the list of shortcuts closes
  let returnFocus = null; // the bar control to return focus to when shortcuts close
  let openedFrom = null; // active element when shortcuts opened, to avoid stealing focus moved after close
  let sound = null; // the AudioContext of the preview; false where there is none
  let pendingDone = Promise.resolve(0); // resolves with count of files handed over from landing page

  /* ---------- talking to the editor ---------- */

  // go calls the editor, returns what it answers and throws what it refuses.
  function go(name, ...args) {
    if (depth > 0) throw new Error('SSVEGo.' + name + ' was called from inside a call of the editor');
    const api = window.SSVEGo;
    if (!goReady || dead || !api || typeof api[name] !== 'function') throw new Error(t('The editor is not running.'));
    const r = api[name](...args);
    if (!r || typeof r !== 'object') throw new Error(t('The editor did not answer.'));
    if (typeof r.error === 'string') throw new Error(r.error);
    return r.value;
  }

  // entry wraps a function the editor calls, to hold it to the rule above.
  const entry = (fn) => (...args) => {
    depth++;
    try { return fn(...args); } finally { depth--; }
  };
  const later = (fn) => setTimeout(fn, 0);
  const reason = (e) => (e && e.message ? e.message : String(e));

  // The status line shows one row of a message; all of it is its tooltip.
  const showStatus = (msg) => {
    const s = $('status');
    if (!s) return;
    s.textContent = msg;
    s.title = msg;
  };

  // command asks the editor to run one of its commands (internal/editor:
  // Command). What comes of it, the editor says in the status line.
  function command(name) {
    try { go('command', name); } catch (e) { showStatus(reason(e)); }
  }

  // say shows a message to the user. The editor owns the status line, so
  // the message goes through it, and comes back by SSVE.status.
  function say(msg) {
    if (depth > 0) { later(() => say(msg)); return; }
    try { go('notify', String(msg).slice(0, 2000)); } catch (e) { showStatus(msg); }
  }

  SSVE.status = entry((msg) => showStatus(String(msg)));

  // toolbar is told by the editor which of the commands on the bar would
  // do something now. A button whose command would not says so and stays in
  // reach of the keyboard (aria-disabled): pressed, it has the editor say
  // why not.
  SSVE.toolbar = entry((canUndo, canRedo) => {
    const can = { undo: canUndo, redo: canRedo };
    for (const b of document.querySelectorAll('#bar button[data-cmd]')) {
      if (!(b.dataset.cmd in can)) continue;
      if (can[b.dataset.cmd]) b.removeAttribute('aria-disabled'); else b.setAttribute('aria-disabled', 'true');
    }
  });

  // help shows the keys of the editor when it is asked for them (? or F1),
  // and answers that the page has such a list.
  SSVE.help = entry(() => { later(() => openShortcuts(true)); return true; });

  // When the editor has started the status line says that it is ready,
  // unless the page has already said something that matters more.
  SSVE.ready = entry(() => {
    goReady = true;
    editorStarted();
    const l = $('loading');
    if (l) l.hidden = true;
    later(() => {
      try { const st = go('state'); refreshBar(st.width + 'x' + st.height, timeText(st.duration)); } catch (e) { /* the editor is not there */ }
      if (!$('status').textContent) say(t('Ready. Press ? for the keyboard shortcuts.'));
      const waiting = queued; queued = []; waiting.forEach(offer);
      pendingDone.then(checkRecovery);
    });
  });

  // Another language was chosen, on this page or on another one of the
  // site: the editor is told, and what the page itself wrote is written
  // again. The project is not touched.
  L.on((lang) => {
    SSVE.lang = lang;
    try { if (goReady && !dead) go('setLanguage', lang, true); } catch (e) { /* the editor is busy: it keeps its language until the next change */ }
    playLabel();
    renderAutosaveUI();
    renderRecovery();
    const l = $('loading');
    if (l && !l.hasAttribute('data-t')) l.textContent = t('Starting the editor…');
    if ($('export-dialog').open && !exporting) summarize();
  });
  // The button that plays is named by this script, by what it does: the
  // page, said in its language before this script ran, left it as it was
  // written.
  playLabel();

  /* ---------- media files ---------- */

  // What a file is when the browser does not say, as for some files a
  // file manager hands over without a type.
  const EXT = {
    mp4: 'video', m4v: 'video', mov: 'video', webm: 'video', mkv: 'video', ogv: 'video',
    mp3: 'audio', wav: 'audio', m4a: 'audio', aac: 'audio', ogg: 'audio', oga: 'audio', opus: 'audio', flac: 'audio', weba: 'audio',
    png: 'image', jpg: 'image', jpeg: 'image', gif: 'image', webp: 'image', avif: 'image', bmp: 'image', svg: 'image',
  };
  function kindOf(file) {
    const type = /^(video|audio|image)\//.exec(file.type || '');
    if (type) return type[1];
    const ext = /\.([a-z0-9]+)$/i.exec(file.name || '');
    return (ext && EXT[ext[1].toLowerCase()]) || '';
  }

  // fingerprint tells a file from others without reading all of it: the
  // SHA-256 of the file when it is small, else of its first and last
  // mebibyte. A saved project finds its media again by it.
  async function fingerprint(file) {
    try {
      if (!window.crypto || !crypto.subtle) return '';
      const part = file.size <= 2 * MIB ? file : new Blob([file.slice(0, MIB), file.slice(file.size - MIB)]);
      const sum = new Uint8Array(await crypto.subtle.digest('SHA-256', await part.arrayBuffer()));
      return 's1:' + Array.from(sum, (b) => b.toString(16).padStart(2, '0')).join('');
    } catch (e) {
      return '';
    }
  }

  // probe reads from a file what the editor needs to know of it: its kind,
  // length and size. It lets go of the file's decoder when it is done.
  function probe(file) {
    let kind = kindOf(file);
    if (!kind) return Promise.reject(new Error(t('not video, audio or an image')));
    const url = URL.createObjectURL(file);
    const el = kind === 'image' ? new Image() : document.createElement(kind);
    return new Promise((resolve, reject) => {
      const done = (err, info) => {
        clearTimeout(timer);
        el.onload = el.onerror = el.onloadedmetadata = null;
        el.removeAttribute('src');
        if (el.load) el.load();
        if (err) { URL.revokeObjectURL(url); reject(err); } else resolve({ url, kind, duration: 0, width: 0, height: 0, ...info });
      };
      const timer = setTimeout(() => done(new Error(t('it took too long to read'))), 15000);
      el.onerror = () => done(new Error(t('this browser cannot read it')));
      if (kind === 'image') {
        el.onload = () => {
          const w = el.naturalWidth, h = el.naturalHeight;
          if (w > 0 && h > 0) done(null, { width: w, height: h }); else done(new Error(t('it has no size')));
        };
      } else {
        el.preload = 'metadata';
        el.onloadedmetadata = () => {
          const d = el.duration, w = el.videoWidth || 0, h = el.videoHeight || 0;
          if (!(d > 0) || !Number.isFinite(d)) return done(new Error(t('its length is unknown')));
          if (kind === 'video' && !(w > 0 && h > 0)) kind = 'audio'; // a video file that holds only sound
          done(null, { kind, duration: Math.round(d * US), width: w, height: h });
        };
      }
      el.src = url;
    });
  }

  /* ---------- what is read from a file: its sound, a picture of it ---------- */

  const PEAKS = 50; // loudnesses of a waveform to the second (internal/editor: Extra)
  const LISTEN_RATE = 8000; // the rate a file's sound is decoded at to be looked at, in hertz
  const LISTEN_BYTES = 256 * MIB; // a file larger than this is not decoded for its waveform
  const LISTEN_SECONDS = 1800; // nor is one longer than this
  const QUIET = 0.001; // a file never louder than this, of 1, is silent
  const THUMB = 160; // the longer side of a small picture, in pixels (internal/editor: MaxThumb)

  // listen decodes the sound of a file and answers its waveform and how
  // many channels it has: {peaks, channels}, with no peaks for a file that
  // holds no sound, or null for a file too large or too long to look into.
  // The sound is decoded at a low rate, which is all a waveform needs and
  // takes a sixth of the memory. The waveform is drawn to the measure of
  // the file: its loudest moment is as tall as a waveform gets, so that a
  // quiet recording shows its shape as a loud one does.
  async function listen(file, seconds) {
    if (file.size > LISTEN_BYTES || seconds > LISTEN_SECONDS) return null;
    const Offline = window.OfflineAudioContext || window.webkitOfflineAudioContext;
    if (!Offline) return null;
    let buffer;
    try {
      buffer = await new Offline(1, 1, LISTEN_RATE).decodeAudioData(await file.arrayBuffer());
    } catch (e) {
      return { peaks: new Uint8Array(0), channels: 0 }; // no sound in it, as in many videos
    }
    const step = buffer.sampleRate / PEAKS, n = Math.min(1 << 20, Math.ceil(buffer.length / step)), tops = new Float32Array(n);
    let loudest = 0;
    for (let c = 0; c < buffer.numberOfChannels; c++) {
      const data = buffer.getChannelData(c);
      for (let i = 0; i < n; i++) {
        let top = tops[i];
        for (let j = Math.floor(i * step), end = Math.min(data.length, Math.floor((i + 1) * step)); j < end; j++) {
          const v = data[j] < 0 ? -data[j] : data[j];
          if (v > top) top = v;
        }
        tops[i] = top;
        if (top > loudest) loudest = top;
      }
    }
    const peaks = new Uint8Array(n), scale = loudest > QUIET ? 255 / loudest : 0; // a silence stays flat
    for (let i = 0; i < n; i++) peaks[i] = Math.min(255, Math.round(tops[i] * scale));
    return { peaks, channels: buffer.numberOfChannels };
  }

  // small draws a picture, or the frame a video shows, into a small one and
  // answers its pixels: {w, h, rgba}, or null when there is nothing to draw.
  function small(source, sw, sh) {
    if (!(sw > 0 && sh > 0)) return null;
    const k = Math.min(1, THUMB / Math.max(sw, sh)), w = Math.max(1, Math.round(sw * k)), h = Math.max(1, Math.round(sh * k));
    const c = Object.assign(document.createElement('canvas'), { width: w, height: h });
    const ctx = c.getContext('2d', { willReadFrequently: true });
    ctx.drawImage(source, 0, 0, w, h);
    const d = ctx.getImageData(0, 0, w, h).data;
    return { w, h, rgba: new Uint8Array(d.buffer, d.byteOffset, d.byteLength) };
  }

  // poster makes the small picture of a file: an image as it is, a video
  // by a frame a little way into it, where a film has more to show than at
  // its very start.
  async function poster(m, seconds, signal) {
    if (m.kind === 'image') {
      const img = new Image();
      img.src = m.url;
      await img.decode();
      return small(img, img.naturalWidth, img.naturalHeight);
    }
    if (m.kind !== 'video') return null;
    const el = opened(m.url);
    try {
      await seek(el, Math.min(1, seconds / 4), signal);
      return small(el, el.videoWidth, el.videoHeight);
    } finally {
      el.removeAttribute('src');
      el.load();
    }
  }

  // The files are looked into one at a time, after the editor has taken
  // them: a film is on the timeline at once, and its waveform and picture
  // follow. study is given every asset that got a file.
  const studied = new Map(); // asset id -> key of the file that was looked into for it
  let studying = Promise.resolve();
  let epoch = 0; // counts the projects opened: what was found for an earlier one is dropped

  function study(id, key) {
    if (studied.get(id) === key) return;
    studied.set(id, key);
    const mine = epoch, current = () => mine === epoch && bound.get(id) === key && !dead;
    const tell = (name, ...args) => { try { if (current()) go(name, id, ...args); } catch (e) { /* the asset is gone, or the editor is */ } };
    studying = studying.then(async () => {
      const m = media.get(key);
      if (!m || !current()) return;
      const abort = new AbortController();
      try {
        const pic = await poster(m, m.seconds, abort.signal);
        if (pic) tell('setThumb', pic.w, pic.h, pic.rgba);
      } catch (e) { /* no picture of it: the list shows its kind */ }
      if (m.kind === 'image' || !current()) return;
      try {
        if (m.sound === undefined) m.sound = await listen(m.file, m.seconds);
        if (m.sound) tell('setWaveform', m.sound.peaks, PEAKS);
      } catch (e) { /* no waveform of it */ }
    });
  }

  // importFiles offers files to the editor, wherever they come from: a
  // picker, a drop, a paste or the landing page. A sound file is listened
  // to first: how many channels it has helps the editor to tell music from
  // a voice.
  async function importFiles(list) {
    const found = [], bad = [];
    for (const file of Array.from(list || [])) {
      if (isSubtitle(file)) {
        await openSubtitles(file);
        continue;
      }
      try {
        const [info, hash] = await Promise.all([probe(file), fingerprint(file)]);
        const key = 'f' + nextKey++, m = { file, url: info.url, kind: info.kind, seconds: info.duration / US, sound: undefined };
        if (info.kind === 'audio') m.sound = await listen(file, m.seconds).catch(() => null);
        media.set(key, m);
        const item = { key, name: file.name || t('untitled'), kind: info.kind, duration: info.duration, width: info.width, height: info.height, size: file.size, hash };
        if (m.sound && m.sound.channels > 0) item.channels = m.sound.channels;
        found.push(item);
      } catch (e) {
        bad.push((file.name || t('a file')) + ' (' + reason(e) + ')');
      }
    }
    if (found.length || bad.length) offer({ found, bad });
  }

  // offer gives a batch of files to the editor, which answers for each what
  // asset it now is: a new one, or one of an opened project that was
  // missing its file. A file the editor does not take is let go.
  function offer(batch) {
    if (!goReady) { queued.push(batch); return; }
    let note = batch.bad.length ? t('Could not read {0}.', batch.bad.join(', ')) : '';
    try {
      if (batch.found.length) {
        for (const taken of go('addAssets', JSON.stringify(batch.found))) if (!taken.id) forget(taken.key);
        if (note) note = go('state').status + ' ' + note;
      }
      if (note) say(note);
    } catch (e) {
      const used = new Set(bound.values());
      for (const f of batch.found) if (!used.has(f.key)) forget(f.key);
      showStatus(t('The files could not be added: {0}', reason(e)));
    }
  }

  function forget(key) {
    const m = media.get(key);
    if (!m) return;
    for (const [k, p] of Array.from(pool)) if (k.startsWith(key + '|')) release(k, p);
    URL.revokeObjectURL(m.url);
    media.delete(key);
  }

  SSVE.bind = entry((id, key) => {
    const old = bound.get(id);
    bound.set(id, key);
    if (old && old !== key && !Array.from(bound.values()).includes(old)) forget(old);
    redraw();
    later(() => study(id, key));
  });

  // reset lets go of everything of the project that was open: another one
  // uses the same asset ids for other files. The preview goes with it, until
  // the editor shows a frame of the new project.
  SSVE.reset = entry(() => {
    for (const [k, p] of Array.from(pool)) release(k, p);
    for (const key of Array.from(media.keys())) forget(key);
    bound.clear();
    studied.clear();
    autosaveCached.clear();
    autosaveMediaSynced = false;
    epoch++;
    picture = null;
    place();
  });

  SSVE.pickMedia = entry(() => $('file-input').click());
  SSVE.pickSubtitles = entry(() => $('subtitle-input').click());
  SSVE.pickProject = entry(() => $('project-input').click());

  // takePending takes the files chosen on the landing page, which left them
  // in IndexedDB less than an hour ago.
  function takePending() {
    return new Promise((resolve) => {
      let rq;
      try { rq = indexedDB.open('ssve', 1); } catch (e) { resolve([]); return; }
      rq.onupgradeneeded = () => rq.result.createObjectStore('pending');
      rq.onerror = rq.onblocked = () => resolve([]);
      rq.onsuccess = () => {
        const db = rq.result;
        let found = [];
        try {
          const tx = db.transaction('pending', 'readwrite'), store = tx.objectStore('pending'), get = store.get('files');
          get.onsuccess = () => {
            const v = get.result;
            store.delete('files');
            if (v && Array.isArray(v.files) && Date.now() - v.at < 3600000) found = v.files;
          };
          tx.oncomplete = () => { db.close(); resolve(found); };
          tx.onerror = tx.onabort = () => { db.close(); resolve([]); };
        } catch (e) {
          db.close();
          resolve([]);
        }
      };
    });
  }

  /* ---------- the loudest peak of a clip ---------- */

  // post calls the editor from a place that may be inside one of its calls:
  // then the call waits its turn. A call the editor refuses is dropped.
  function post(name, ...args) {
    const call = () => { try { go(name, ...args); } catch (e) { /* the editor is gone, or the clip is */ } };
    if (depth > 0) later(call); else call();
  }

  // measurePeak finds the loudest sample, of 1, in the stretch of the sound
  // of a file that a clip plays, as the film is mixed: decoded at the rate of
  // the film, over all its channels. The editor has it (setPeak) and sets
  // the gain of the clip to bring it to -1 dBFS. 0 says that there is no
  // sound to measure.
  async function peakOf(m, from, span) {
    const Offline = window.OfflineAudioContext || window.webkitOfflineAudioContext;
    if (!Offline || !m || m.file.size > LISTEN_BYTES) return 0;
    try {
      const buffer = await new Offline(CHANNELS, 1, RATE).decodeAudioData(await m.file.arrayBuffer());
      const i0 = Math.max(0, Math.floor((from * buffer.sampleRate) / US));
      const i1 = Math.min(buffer.length, Math.ceil(((from + span) * buffer.sampleRate) / US));
      let peak = 0;
      for (let c = 0; c < buffer.numberOfChannels; c++) {
        const data = buffer.getChannelData(c);
        for (let i = i0; i < i1; i++) {
          const v = data[i] < 0 ? -data[i] : data[i];
          if (v > peak) peak = v;
        }
      }
      return peak;
    } catch (e) {
      return 0; // no sound in it
    }
  }

  SSVE.measurePeak = entry((clipId, assetId, from, span) => {
    const m = media.get(bound.get(assetId));
    if (m && m.file && m.file.size > LISTEN_BYTES) {
      return t('This file is too large to analyze in the browser.');
    }
    peakOf(m, from, span).then((peak) => post('setPeak', String(clipId), peak));
    return '';
  });

  /* ---------- recording a voice-over ---------- */

  const VOICE_SECONDS = 600; // a recording ends by itself after so long
  const VOICE_TICK = 250; // milliseconds between the times the editor is told
  let voice = null; // the recording under way: {stream, ctx, rate, chunks, frames, timer, stopping}
  let voiceSaving = false; // the last recording is being made into a file
  let voiceNumber = 0; // counts the recordings, to name the next

  // voiceFailed has the editor say, in its language, why nothing was recorded.
  function voiceFailed(e) {
    const name = e && e.name;
    let why = 'error';
    if (name === 'NotAllowedError' || name === 'SecurityError' || name === 'PermissionDeniedError') why = 'denied';
    else if (name === 'NotFoundError' || name === 'DevicesNotFoundError' || name === 'OverconstrainedError') why = 'missing';
    else if (e === 'unsupported' || e === 'empty' || e === 'busy') why = e;
    post('voiceFailed', why, why === 'error' ? reason(e) : '');
  }

  // releaseVoice lets go of the microphone at once: the browser takes its
  // indicator off when the last track of the stream has stopped.
  function releaseVoice(v) {
    clearInterval(v.timer);
    try { if (v.proc) { v.proc.onaudioprocess = null; v.proc.disconnect(); } } catch (e) { /* already apart */ }
    try { if (v.source) v.source.disconnect(); } catch (e) { /* already apart */ }
    try { if (v.stream) for (const track of v.stream.getTracks()) track.stop(); } catch (e) { /* already stopped */ }
    try { if (v.ctx && v.ctx.state !== 'closed') v.ctx.close().catch(() => {}); } catch (e) { /* already closed */ }
  }

  // wavOf writes what was recorded as a sound file of plain 16-bit samples
  // on one channel, which every browser decodes, in the preview and for the
  // film alike.
  function wavOf(chunks, frames, rate) {
    const buf = new ArrayBuffer(44 + 2 * frames), view = new DataView(buf);
    const text = (at, s) => { for (let i = 0; i < s.length; i++) view.setUint8(at + i, s.charCodeAt(i)); };
    text(0, 'RIFF'); view.setUint32(4, 36 + 2 * frames, true); text(8, 'WAVE'); text(12, 'fmt ');
    view.setUint32(16, 16, true); view.setUint16(20, 1, true); view.setUint16(22, 1, true);
    view.setUint32(24, rate, true); view.setUint32(28, 2 * rate, true); view.setUint16(32, 2, true); view.setUint16(34, 16, true);
    text(36, 'data'); view.setUint32(40, 2 * frames, true);
    let at = 44;
    for (const chunk of chunks) for (let i = 0; i < chunk.length; i++, at += 2) view.setInt16(at, chunk[i], true);
    return buf;
  }

  // startVoice asks for the microphone and records it, a block of samples
  // at a time, until the editor says to stop.
  async function startVoice(v) {
    try {
      v.stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      if (v.stopping) throw 'empty'; // stopped while the browser was still asking
      const Ctx = window.AudioContext || window.webkitAudioContext;
      v.ctx = new Ctx();
      if (v.ctx.state === 'suspended') await v.ctx.resume().catch(() => {});
      if (v.stopping) throw 'empty';
      v.rate = v.ctx.sampleRate;
      v.source = v.ctx.createMediaStreamSource(v.stream);
      v.proc = v.ctx.createScriptProcessor(4096, 1, 1);
      v.proc.onaudioprocess = (e) => {
        if (v.stopping) return;
        const input = e.inputBuffer.getChannelData(0), block = new Int16Array(input.length);
        for (let i = 0; i < input.length; i++) block[i] = Math.round(Math.max(-1, Math.min(1, input[i])) * 32767);
        v.chunks.push(block);
        v.frames += block.length;
        if (v.frames >= VOICE_SECONDS * v.rate) stopVoice(v);
      };
      // A processor runs only while it is connected to the output; it is
      // connected through a gain of nothing, so that the voice is not heard.
      const quiet = v.ctx.createGain();
      quiet.gain.value = 0;
      v.source.connect(v.proc);
      v.proc.connect(quiet);
      quiet.connect(v.ctx.destination);
      v.timer = setInterval(() => post('voiceState', true, Math.round((v.frames / v.rate) * US)), VOICE_TICK);
    } catch (e) {
      releaseVoice(v);
      if (voice === v) voice = null;
      voiceFailed(e);
    }
  }

  // stopVoice ends the recording: the microphone is let go of, and what
  // was heard becomes a sound file of the project.
  async function stopVoice(v) {
    if (v.stopping) return;
    v.stopping = true;
    if (!v.proc) return; // startVoice is still getting ready, and will see this
    releaseVoice(v);
    if (voice === v) voice = null;
    voiceSaving = true;
    try {
      if (v.frames < v.rate * 0.2) throw 'empty';
      const name = 'voiceover-' + ++voiceNumber + '.wav';
      const file = new File([wavOf(v.chunks, v.frames, v.rate)], name, { type: 'audio/wav' });
      const [info, hash] = await Promise.all([probe(file), fingerprint(file)]);
      const key = 'f' + nextKey++;
      media.set(key, { file, url: info.url, kind: 'audio', seconds: info.duration / US, sound: undefined });
      const item = { key, name, kind: 'audio', duration: info.duration, width: 0, height: 0, size: file.size, hash, channels: 1 };
      let taken = null;
      try { taken = go('importVoice', JSON.stringify(item)); } catch (e) { forget(key); throw e; }
      if (!taken || !taken.id) forget(key);
    } catch (e) {
      voiceFailed(e);
    } finally {
      voiceSaving = false;
    }
  }

  // recordVoice is asked by the editor to start recording, or to stop. The
  // microphone is asked for by the browser, which may refuse, and none of
  // that can break the editor: it is told how it went, and says so.
  SSVE.recordVoice = entry((on) => {
    if (!on) {
      if (voice) stopVoice(voice);
      return '';
    }
    if (voice || voiceSaving) {
      later(() => voiceFailed('busy'));
      return '';
    }
    const md = navigator.mediaDevices;
    if (!md || typeof md.getUserMedia !== 'function' || !(window.AudioContext || window.webkitAudioContext)) {
      later(() => voiceFailed('unsupported'));
      return '';
    }
    voice = { stream: null, ctx: null, rate: 48000, chunks: [], frames: 0, timer: 0, stopping: false };
    const v = voice;
    later(() => startVoice(v));
    return '';
  });
  addEventListener('pagehide', () => { if (voice) { voice.stopping = true; releaseVoice(voice); voice = null; } });

  /* ---------- saving and opening ---------- */

  function save(name, blob) {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 60000);
  }
  SSVE.saveFile = entry((name, mime, bytes) => save(name, new Blob([bytes], { type: mime })));

  const PROJECT_MAX = 8 * MIB; // as internal/project: MaxSize
  const isProject = (file) => /\.(json|ssve)$/i.test(file.name || '');
  const SUBTITLE_MAX = 4 * MIB; // as internal/subtitles: MaxSize
  const isSubtitle = (file) => /\.(srt|vtt)$/i.test(file.name || '');

  // openSubtitles reads an .srt or .vtt file and passes its bytes to the editor.
  async function openSubtitles(file) {
    try {
      if (file.size > SUBTITLE_MAX) {
        say(t('This subtitle file is too large.'));
        return;
      }
      go('importSubtitles', file.name || '', new Uint8Array(await file.arrayBuffer()));
    } catch (e) {
      if (dead || !goReady) showStatus(reason(e)); // otherwise the editor has said why
    }
  }

  // openProject opens a project file. Of a file too large to be one, the
  // editor gets only the start, from which it says what the file is.
  async function openProject(file) {
    try {
      if (go('state').dirty && !window.confirm(t('Open “{0}”? The changes to this project that were not saved will be lost.', file.name))) return;
      if (file.size > PROJECT_MAX) go('refuseProject', new Uint8Array(await file.slice(0, 65536).arrayBuffer()), file.size);
      else {
        go('loadProject', new Uint8Array(await file.arrayBuffer()));
        hideRecovery();
      }
    } catch (e) {
      if (dead || !goReady) showStatus(reason(e)); // otherwise the editor has said why
    }
  }

  /* ---------- local autosave & session recovery (IndexedDB) ---------- */

  const AUTOSAVE_DB = 'ssve-autosave';
  const AUTOSAVE_VER = 1;
  const AUTOSAVE_DELAY = 1500;
  const AUTOSAVE_FILE_MAX = 32 * MIB;
  const AUTOSAVE_MEDIA_MAX = 64 * MIB;

  let autosaveAvailable = typeof indexedDB !== 'undefined';
  let autosaveState = autosaveAvailable ? 'ready' : 'off'; // 'ready' | 'saving' | 'saved' | 'off'
  let autosaveSavedAt = 0;
  let autosaveTimer = 0;
  let autosaveDirty = false;
  let autosaveBusy = false;
  let autosaveSeq = 0;
  let autosaveQueue = Promise.resolve();
  let autosaveMediaSynced = false;
  const autosaveCached = new Map(); // assetId -> media key cached in IDB
  let recoveryOffer = null; // { savedAt, clips, assets }

  function formatSavedTime(ms) {
    const d = new Date(ms);
    if (!Number.isFinite(d.getTime())) return '';
    try {
      const now = new Date();
      const sameDay = d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate();
      const opts = sameDay
        ? { hour: '2-digit', minute: '2-digit' }
        : { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' };
      return new Intl.DateTimeFormat(L.lang, opts).format(d);
    } catch (e) {
      return d.toLocaleTimeString();
    }
  }

  function renderAutosaveUI() {
    const box = $('autosave'), text = $('autosave-text'), clearBtn = $('autosave-clear');
    if (!box || !text) return;
    box.dataset.state = autosaveState;
    if (autosaveState === 'off') {
      text.textContent = t('Autosave unavailable');
      text.title = '';
    } else if (autosaveState === 'saving') {
      text.textContent = t('Saving locally…');
      text.title = '';
    } else if (autosaveState === 'saved') {
      text.textContent = t('Saved locally');
      text.title = autosaveSavedAt ? t('Saved locally at {0}', formatSavedTime(autosaveSavedAt)) : '';
    } else {
      text.textContent = t('Autosave ready');
      text.title = '';
    }
    if (clearBtn) clearBtn.hidden = !(autosaveSavedAt > 0 && autosaveAvailable);
  }

  function setAutosaveUI(state, savedAt) {
    autosaveState = state;
    if (savedAt !== undefined) autosaveSavedAt = savedAt;
    renderAutosaveUI();
  }

  function renderRecovery() {
    const bar = $('recovery'), text = $('recovery-text');
    if (!bar || !text) return;
    if (!recoveryOffer) {
      bar.hidden = true;
      text.textContent = '';
      return;
    }
    const when = formatSavedTime(recoveryOffer.savedAt);
    text.textContent = recoveryOffer.clips > 0
      ? t('Local autosave from {0} ({1} clip(s)).', when, recoveryOffer.clips)
      : t('Local autosave from {0} ({1} media file(s)).', when, recoveryOffer.assets);
    bar.hidden = false;
  }

  function hideRecovery() {
    if (!recoveryOffer) return;
    recoveryOffer = null;
    renderRecovery();
  }

  function openAutosaveDB() {
    return new Promise((resolve) => {
      if (typeof indexedDB === 'undefined') { autosaveAvailable = false; resolve(null); return; }
      let rq;
      try { rq = indexedDB.open(AUTOSAVE_DB, AUTOSAVE_VER); } catch (e) { autosaveAvailable = false; resolve(null); return; }
      rq.onupgradeneeded = () => {
        const db = rq.result;
        if (!db.objectStoreNames.contains('session')) db.createObjectStore('session');
        if (!db.objectStoreNames.contains('media')) db.createObjectStore('media');
      };
      rq.onerror = rq.onblocked = () => { autosaveAvailable = false; resolve(null); };
      rq.onsuccess = () => resolve(rq.result);
    });
  }

  function readAutosave(withMedia) {
    return openAutosaveDB().then((db) => {
      if (!db) return { available: false, session: null, media: [] };
      return new Promise((resolve) => {
        try {
          const stores = withMedia ? ['session', 'media'] : ['session'];
          const tx = db.transaction(stores, 'readonly');
          let session = null, blobs = [];
          const getS = tx.objectStore('session').get('current');
          getS.onsuccess = () => { session = getS.result ?? null; };
          if (withMedia) {
            const getM = tx.objectStore('media').getAll();
            getM.onsuccess = () => { blobs = Array.isArray(getM.result) ? getM.result : []; };
          }
          tx.oncomplete = () => { db.close(); resolve({ available: true, session, media: blobs }); };
          tx.onerror = tx.onabort = () => { db.close(); resolve({ available: true, session: null, media: [] }); };
        } catch (e) {
          db.close();
          resolve({ available: false, session: null, media: [] });
        }
      });
    });
  }

  function clearAutosaveDB() {
    clearTimeout(autosaveTimer);
    autosaveTimer = 0;
    autosaveDirty = false;
    autosaveSeq++;
    autosaveCached.clear();
    autosaveMediaSynced = false;
    const job = () => openAutosaveDB().then((db) => {
      if (!db) return false;
      return new Promise((resolve) => {
        try {
          const tx = db.transaction(['session', 'media'], 'readwrite');
          tx.objectStore('session').delete('current');
          tx.objectStore('media').clear();
          tx.oncomplete = () => { db.close(); resolve(true); };
          tx.onerror = tx.onabort = () => { db.close(); resolve(false); };
        } catch (e) {
          db.close();
          resolve(false);
        }
      });
    });
    autosaveQueue = autosaveQueue.then(job, job);
    return autosaveQueue;
  }

  async function writeAutosave(record, wantMedia, seq) {
    const db = await openAutosaveDB();
    if (!db) {
      if (seq === autosaveSeq) setAutosaveUI('off', 0);
      return false;
    }
    try {
      // Save the project JSON first in its own transaction so media quota limits never block it.
      const savedSession = await new Promise((resolve) => {
        try {
          const tx = db.transaction('session', 'readwrite');
          tx.objectStore('session').put(record, 'current');
          tx.oncomplete = () => resolve(true);
          tx.onerror = tx.onabort = () => resolve(false);
        } catch (e) {
          resolve(false);
        }
      });
      if (!savedSession) {
        if (seq === autosaveSeq) setAutosaveUI(autosaveSavedAt ? 'saved' : 'ready');
        return false;
      }

      // Opportunistically cache eligible media blobs; ignore QuotaExceededError silently.
      let needSync = !autosaveMediaSynced;
      if (!needSync) {
        for (const [id, entry] of wantMedia) {
          if (autosaveCached.get(id) !== entry.key) { needSync = true; break; }
        }
      }
      if (!needSync) {
        for (const id of autosaveCached.keys()) {
          if (!wantMedia.has(id)) { needSync = true; break; }
        }
      }
      if (needSync) {
        await new Promise((resolve) => {
          try {
            const tx = db.transaction('media', 'readwrite');
            const store = tx.objectStore('media');
            const keysReq = store.getAllKeys();
            keysReq.onsuccess = () => {
              const existing = Array.isArray(keysReq.result) ? keysReq.result : [];
              for (const oldId of existing) {
                if (!wantMedia.has(oldId)) store.delete(oldId);
              }
              for (const [id, item] of wantMedia) {
                if (autosaveCached.get(id) === item.key && existing.includes(id)) continue;
                const f = item.file;
                store.put({ assetId: id, name: f.name || '', type: f.type || '', size: f.size || 0, lastModified: f.lastModified || 0, blob: f }, id);
              }
            };
            tx.oncomplete = () => {
              autosaveCached.clear();
              for (const [id, item] of wantMedia) autosaveCached.set(id, item.key);
              autosaveMediaSynced = true;
              resolve(true);
            };
            tx.onerror = tx.onabort = () => resolve(false);
          } catch (e) {
            resolve(false);
          }
        });
      }

      if (seq === autosaveSeq) setAutosaveUI('saved', record.savedAt);
      return true;
    } finally {
      db.close();
    }
  }

  function flushAutosave() {
    clearTimeout(autosaveTimer);
    autosaveTimer = 0;
    if (autosaveBusy || !autosaveAvailable || !goReady || dead) return autosaveQueue;
    let s, jsonText;
    try {
      s = go('state');
      if (!s.dirty || (s.assets === 0 && s.clips === 0)) {
        autosaveDirty = false;
        return autosaveQueue;
      }
      jsonText = go('projectJSON');
    } catch (e) {
      return autosaveQueue;
    }
    autosaveDirty = false;
    const seq = ++autosaveSeq;
    const savedAt = Date.now();
    let assetIds = [];
    try {
      const parsed = JSON.parse(jsonText);
      if (Array.isArray(parsed.assets)) assetIds = parsed.assets.map((a) => a && a.id).filter(Boolean);
    } catch (e) { /* projectJSON comes from Go */ }

    const wantMedia = new Map();
    let totalBytes = 0;
    for (const id of assetIds) {
      const key = bound.get(id);
      const m = key && media.get(key);
      if (!m || !m.file) continue;
      const sz = m.file.size || 0;
      if (sz > AUTOSAVE_FILE_MAX || totalBytes + sz > AUTOSAVE_MEDIA_MAX) continue;
      totalBytes += sz;
      wantMedia.set(id, { key, file: m.file });
    }
    const record = {
      version: AUTOSAVE_VER,
      savedAt,
      projectJson: jsonText,
      clips: s.clips,
      assets: s.assets,
      duration: s.duration,
      mediaIds: Array.from(wantMedia.keys()),
    };
    setAutosaveUI('saving');
    const job = () => writeAutosave(record, wantMedia, seq);
    autosaveQueue = autosaveQueue.then(job, job);
    return autosaveQueue;
  }

  // The bar says how the film is shaped (the four shapes that are one
  // click away light when the film has one of them) and how long it is.
  // It is asked after a change of the project and whenever a picture is
  // sent, which is when a project is opened or restored too.
  let barShape = '', barLength = '';
  function refreshBar(shape, length) {
    if (shape !== undefined && shape !== barShape) {
      barShape = shape;
      // a button lights for the film that has its shape, whatever its size:
      // 1280x720 is 16:9 as 1920x1080 is
      const [w, h] = shape.split('x').map(Number);
      for (const b of document.querySelectorAll('#ratios button')) {
        const [bw, bh] = (b.dataset.size || '').split('x').map(Number);
        b.setAttribute('aria-pressed', String(w > 0 && h > 0 && bw > 0 && bh > 0 && w * bh === h * bw));
      }
    }
    if (length !== undefined && length !== barLength) {
      barLength = length;
      const i = $('info');
      if (i) i.textContent = length;
    }
  }
  const timeText = (us) => { const t = Math.max(0, Math.floor(us / 100000)); return Math.floor(t / 600) + ':' + String(Math.floor(t / 10) % 60).padStart(2, '0') + '.' + (t % 10); };

  SSVE.projectChanged = entry(() => {
    later(() => {
      if (!goReady || dead) return;
      try { const st = go('state'); refreshBar(st.width + 'x' + st.height, timeText(st.duration)); } catch (e) { /* the editor is not there */ }
    });
    if (autosaveBusy) return;
    later(() => {
      if (autosaveBusy || !goReady || dead) return;
      let s;
      try { s = go('state'); } catch (e) { return; }
      if (recoveryOffer && (s.assets > 0 || s.clips > 0)) hideRecovery();
      if (!autosaveAvailable) return;
      if (!s.dirty || (s.assets === 0 && s.clips === 0)) {
        clearTimeout(autosaveTimer);
        autosaveTimer = 0;
        autosaveDirty = false;
        return;
      }
      autosaveDirty = true;
      clearTimeout(autosaveTimer);
      autosaveTimer = setTimeout(() => {
        autosaveTimer = 0;
        flushAutosave();
      }, AUTOSAVE_DELAY);
    });
  });

  async function checkRecovery(pendingCount) {
    if (!goReady || dead) return;
    if (!autosaveAvailable) { setAutosaveUI('off', 0); return; }
    const got = await readAutosave(false);
    if (!got.available) { setAutosaveUI('off', 0); return; }
    if (got.session === null) { setAutosaveUI('ready', 0); return; }

    // Validate the stored record and project JSON via Go without mutating state.
    const rec = got.session;
    let summary = null;
    if (rec && typeof rec === 'object' && typeof rec.projectJson === 'string' && rec.projectJson.length > 0) {
      try {
        summary = go('inspectProject', new TextEncoder().encode(rec.projectJson));
      } catch (e) {
        summary = null;
      }
    }
    if (!summary) {
      await clearAutosaveDB();
      setAutosaveUI('ready', 0);
      say(t('The local autosave was damaged and has been cleared.'));
      return;
    }
    if (summary.assets === 0 && summary.clips === 0) {
      await clearAutosaveDB();
      setAutosaveUI('ready', 0);
      return;
    }

    const savedAt = typeof rec.savedAt === 'number' && rec.savedAt > 0 ? rec.savedAt : Date.now();
    setAutosaveUI('saved', savedAt);
    if (pendingCount > 0) return;
    let cur;
    try { cur = go('state'); } catch (e) { return; }
    if (cur.assets > 0 || cur.clips > 0) return;

    recoveryOffer = { savedAt, clips: summary.clips, assets: summary.assets };
    renderRecovery();
  }

  async function relinkRestoredFiles(items) {
    const found = [];
    for (const { file } of items) {
      try {
        const [info, hash] = await Promise.all([probe(file), fingerprint(file)]);
        const key = 'f' + nextKey++;
        const m = { file, url: info.url, kind: info.kind, seconds: info.duration / US, sound: undefined };
        if (info.kind === 'audio') m.sound = await listen(file, m.seconds).catch(() => null);
        media.set(key, m);
        const entryItem = { key, name: file.name || t('untitled'), kind: info.kind, duration: info.duration, width: info.width, height: info.height, size: file.size, hash };
        if (m.sound && m.sound.channels > 0) entryItem.channels = m.sound.channels;
        found.push(entryItem);
      } catch (e) {
        /* uncached or unreadable blob stays missing for manual relink */
      }
    }
    if (!found.length) return;
    try {
      for (const taken of go('addAssets', JSON.stringify(found))) {
        if (!taken.id) forget(taken.key);
        else autosaveCached.set(taken.id, taken.key);
      }
    } catch (e) {
      const used = new Set(bound.values());
      for (const f of found) if (!used.has(f.key)) forget(f.key);
    }
  }

  async function restoreAutosave() {
    if (!recoveryOffer || autosaveBusy || !goReady || dead) return false;
    autosaveBusy = true;
    const btn = $('recovery-restore');
    if (btn) btn.disabled = true;
    try {
      const got = await readAutosave(true);
      const rec = got.session;
      if (!rec || typeof rec !== 'object' || typeof rec.projectJson !== 'string' || !rec.projectJson.length) {
        await clearAutosaveDB();
        hideRecovery();
        setAutosaveUI('ready', 0);
        say(t('The local autosave was damaged and has been cleared.'));
        return false;
      }
      try {
        go('restoreProject', new TextEncoder().encode(rec.projectJson));
      } catch (e) {
        await clearAutosaveDB();
        hideRecovery();
        setAutosaveUI('ready', 0);
        say(t('The local autosave was damaged and has been cleared.'));
        return false;
      }
      hideRecovery();

      let wantedIds = new Set();
      try {
        const parsed = JSON.parse(rec.projectJson);
        if (Array.isArray(parsed.assets)) wantedIds = new Set(parsed.assets.map((a) => a && a.id).filter(Boolean));
      } catch (e) { /* validated by Go */ }

      const items = [];
      for (const item of got.media || []) {
        if (!item || !item.blob || !wantedIds.has(item.assetId)) continue;
        const name = item.name || t('untitled');
        const file = item.blob instanceof File && item.blob.name === name
          ? item.blob
          : new File([item.blob], name, { type: item.type || item.blob.type || '', lastModified: item.lastModified || 0 });
        items.push({ assetId: item.assetId, file });
      }
      if (items.length) await relinkRestoredFiles(items);

      const st = go('state');
      const savedAt = typeof rec.savedAt === 'number' && rec.savedAt > 0 ? rec.savedAt : Date.now();
      autosaveDirty = false;
      setAutosaveUI('saved', savedAt);
      if (st.missing && st.missing.length > 0) {
        say(t('Session restored. {0} media file(s) need to be relinked (Open media).', st.missing.length));
      } else {
        say(t('Session restored.'));
      }
      return true;
    } finally {
      autosaveBusy = false;
      if (btn) btn.disabled = false;
      focusEditor();
    }
  }

  async function clearAutosave(announceMsg) {
    if (autosaveBusy) return false;
    autosaveBusy = true;
    try {
      await clearAutosaveDB();
      hideRecovery();
      setAutosaveUI(autosaveAvailable ? 'ready' : 'off', 0);
      if (announceMsg) say(announceMsg);
      return true;
    } finally {
      autosaveBusy = false;
    }
  }

  // Test and diagnostic hook matching SSVE.probe.
  SSVE.autosave = {
    status: () => ({
      available: autosaveAvailable,
      state: autosaveState,
      savedAt: autosaveSavedAt,
      dirty: autosaveDirty,
      pending: !!autosaveTimer,
      recovery: !!recoveryOffer,
      cachedMedia: autosaveCached.size,
    }),
    flush: () => flushAutosave(),
    clear: () => clearAutosave(''),
  };

  // take sorts out what was dropped or pasted: one project file, subtitles, or media.
  function take(files) {
    const list = Array.from(files || []);
    if (list.length === 1 && isProject(list[0])) { openProject(list[0]); return; }
    const subs = list.filter((f) => isSubtitle(f));
    const rest = list.filter((f) => !isProject(f) && !isSubtitle(f));
    for (const f of subs) openSubtitles(f);
    if (rest.length) importFiles(rest);
  }

  /* ---------- preview ---------- */

  const POOL = 8; // elements the preview keeps: each may hold a decoder

  function redraw() {
    stale = true;
    if (!raf) raf = requestAnimationFrame(frame);
  }

  // frame draws the preview when it is asked to, and at every repaint
  // while the film plays. It asks for another repaint only then.
  function frame() {
    raf = 0;
    const playing = !!(picture && picture.playing);
    try {
      if (stale || playing) { stale = false; paint(); }
    } finally {
      if ((playing || stale) && !raf) raf = requestAnimationFrame(frame);
    }
  }

  SSVE.placePreview = entry((x, y, w, h) => { rect = { x, y, w, h }; place(); });

  // The preview shows once there is a film to show. Until then the editor
  // has the place, and says in it how to start.
  const blank = () => !picture || !!picture.empty;

  // The guides of the monitor (the title and action safe areas and the
  // centre of the frame) are drawn by the page over the picture, where the
  // editor's switch for them puts them.
  let guidesOn = false;
  SSVE.guides = entry((on) => { guidesOn = !!on; place(); });

  function place() {
    const c = $('preview'), host = $('mygo');
    if (!c || !host || !rect) return;
    const b = host.getBoundingClientRect(), r = window.devicePixelRatio || 1;
    const shown = rect.w > 0 && rect.h > 0 && !blank();
    Object.assign(c.style, { left: b.left + rect.x + 'px', top: b.top + rect.y + 'px', width: rect.w + 'px', height: rect.h + 'px', display: shown ? 'block' : 'none' });
    const g = $('guides');
    if (g) Object.assign(g.style, { left: b.left + rect.x + 'px', top: b.top + rect.y + 'px', width: rect.w + 'px', height: rect.h + 'px', display: shown && guidesOn ? 'block' : 'none' });
    const W = Math.max(1, Math.round(rect.w * r)), H = Math.max(1, Math.round(rect.h * r));
    if (c.width !== W || c.height !== H) { c.width = W; c.height = H; }
    redraw();
  }

  function release(k, p) {
    pool.delete(k);
    if (p.node) {
      try { p.node.disconnect(); p.gain.disconnect(); } catch (e) { /* already apart */ }
    }
    if (p.el.pause) p.el.pause();
    p.el.removeAttribute('src');
    if (p.el.load) p.el.load();
  }

  // soon draws the preview now and again a moment later. A video says that
  // it has a picture (loadeddata, seeked) slightly before the picture can
  // be drawn, and a browser need not say when that is.
  function soon() {
    redraw();
    requestAnimationFrame(() => requestAnimationFrame(redraw));
    setTimeout(redraw, 250);
  }

  // element is what plays a file on a track in the preview. On a track of
  // sound a video is only heard: there its element is one for sound, which
  // decodes no picture.
  function element(key, track, heard) {
    const k = key + '|' + track;
    let p = pool.get(k);
    if (!p) {
      const m = media.get(key);
      if (!m) return null;
      const kind = heard && m.kind === 'video' ? 'audio' : m.kind;
      const el = kind === 'image' ? new Image() : document.createElement(kind);
      p = { el, node: null, gain: null, at: 0, level: 0 };
      if (kind === 'image') el.onload = redraw;
      else {
        el.preload = 'auto';
        el.playsInline = true;
      }
      if (kind === 'video') {
        el.addEventListener('loadeddata', soon);
        el.addEventListener('seeked', soon);
        // Where the browser tells of every picture a video shows, the
        // preview is drawn exactly then, for as long as the element is kept.
        if (el.requestVideoFrameCallback) {
          const shown = () => { redraw(); if (pool.get(k) === p) el.requestVideoFrameCallback(shown); };
          el.requestVideoFrameCallback(shown);
        }
      }
      el.src = m.url;
      pool.set(k, p);
    }
    p.at = ++uses;
    return p;
  }

  // slot is the lane of a layer among the players of a track. The incoming
  // picture of a cross-dissolve (layer.aux) has a lane of its own, so that
  // it is played beside the outgoing one even where both are one file.
  const slot = (layer) => layer.trackId + (layer.aux ? '|aux' : '');

  // trim lets go of the elements used longest ago, beyond those in use.
  function trim(active) {
    if (pool.size <= POOL) return;
    const idle = Array.from(pool).filter(([k]) => !active.has(k)).sort((a, b) => a[1].at - b[1].at);
    while (pool.size > POOL && idle.length) release(...idle.shift());
  }

  // loud sets how loud an element plays. A track's volume goes up to 2 and
  // an element's only to 1, so the sound goes through a GainNode, from the
  // moment the browser lets this page make sound (it wants the user to have
  // asked for it first). Until then, and where there is no such thing, the
  // element's own volume does what it can.
  function loud(p, gain, playing) {
    if (!p.node && playing && gain > 0 && sound !== false) {
      try {
        sound = sound || new (window.AudioContext || window.webkitAudioContext)();
        if (sound.state === 'running') {
          p.node = sound.createMediaElementSource(p.el);
          p.gain = sound.createGain();
          p.node.connect(p.gain).connect(sound.destination);
        } else sound.resume().catch(() => {});
      } catch (e) {
        if (!sound) sound = false; // this browser has none
        p.node = p.gain = null;
      }
    }
    if (p.node) {
      p.el.muted = false;
      p.el.volume = 1;
      // A fade comes as a new loudness thirty times a second: each is
      // glided to, so that no step of it is heard. Silence is at once.
      const g = p.gain.gain, to = Math.max(0, gain);
      if (playing && to > 0 && g.setTargetAtTime) {
        g.setTargetAtTime(to, sound.currentTime, 0.012);
      } else {
        if (g.cancelScheduledValues) g.cancelScheduledValues(sound.currentTime);
        g.value = to;
      }
      p.level = to;
      if (playing && sound.state !== 'running') sound.resume().catch(() => {});
    } else {
      p.el.muted = !(gain > 0);
      p.el.volume = Math.max(0, Math.min(1, gain));
      p.level = p.el.muted ? 0 : p.el.volume;
    }
  }

  // drive brings an element to where the film is, playing or still. While
  // the playhead is dragged the film stands still under it: every element
  // is paused and silent, and only follows with its picture. A frozen clip
  // seeks once to its frozen frame and stays paused and silent. A sound that
  // is sought again and again while it plays is heard as a screech.
  function drive(p, seconds, playing, gain, speed, freeze) {
    const el = p.el;
    if (el.tagName === 'IMG') return;
    if (freeze) {
      if (el.playbackRate !== 1) el.playbackRate = 1;
      loud(p, 0, false);
      if (!el.paused) el.pause();
      if (Math.abs(el.currentTime - seconds) > 0.02) el.currentTime = seconds;
      return;
    }
    const rate = Math.max(0.25, Math.min(4, speed || 1));
    if (Math.abs(el.playbackRate - rate) > 0.001) el.playbackRate = rate;
    loud(p, playing ? gain : 0, playing);
    const drift = Math.abs(el.currentTime - seconds);
    if (playing) {
      if (el.paused || drift > Math.max(0.3, 0.3 * rate)) el.currentTime = seconds;
      if (el.paused) el.play().catch(() => {});
    } else {
      if (!el.paused) el.pause();
      // A sound that stands still is heard by nobody: only a picture is
      // sought while the playhead is dragged, a sound when it has come to rest.
      if (drift > 0.02 && !(picture && picture.scrubbing && el.tagName === 'AUDIO')) el.currentTime = seconds;
    }
  }

  // playLabel names the button that plays the film by what it does now.
  function playLabel() {
    const b = $('btn-play');
    if (b) b.textContent = picture && picture.playing ? t('Pause') : t('Play');
  }

  // probe says what the preview does at this moment: whether the playhead
  // is being dragged, whether the film plays, how many elements it keeps
  // and how many of them sound. A test reads it; the editor never does.
  SSVE.probe = () => {
    let sounding = 0;
    const levels = [];
    for (const p of pool.values()) if (p.el.pause && !p.el.paused && p.level > 0) { sounding++; levels.push(Math.round(p.level * 1000) / 1000); }
    return { scrubbing: !!(picture && picture.scrubbing), playing: !!(picture && picture.playing), elements: pool.size, sounding, levels: levels.sort((a, b) => b - a) };
  };

  // present shows what the editor composed for the playhead: a picture of
  // {width, height, frame, playing, scrubbing, empty}, the frame as
  // internal/timeline: Frame. While the playhead is dragged (scrubbing) the
  // film is sent as not playing, and nothing sounds.
  SSVE.present = entry((json) => {
    const was = blank();
    picture = JSON.parse(json);
    refreshBar(picture.width + 'x' + picture.height);
    if (was !== blank()) place();
    const f = picture.frame, active = new Set();
    const play = (layer, gain, heard) => {
      const key = bound.get(layer.assetId);
      const p = key ? element(key, slot(layer), heard) : null;
      if (!p) return;
      active.add(key + '|' + slot(layer));
      drive(p, layer.sourceTime / US, picture.playing, gain, layer.speed || 1, !!layer.freeze);
    };
    // A video clip that is heard is one element, for its picture and sound.
    for (const v of f.videos) {
      const a = f.audio.find((x) => x.clipId === v.clipId);
      play(v, a ? a.gain : 0, false);
    }
    for (const a of f.audio) if (!f.videos.some((v) => v.clipId === a.clipId)) play(a, a.gain, true);
    for (const [k, p] of pool) {
      if (active.has(k) || !p.el.pause) continue;
      if (!p.el.paused) p.el.pause();
      p.level = 0;
    }
    trim(active);
    playLabel();
    redraw();
  });

  // placeMatrix computes the 2D affine matrix [a, b, c, d, e, f] matching
  // internal/timeline: Place when a layer has no precomputed matrix for the
  // placeLayer computes the 2D affine matrix [a, b, c, d, e, f] and optional
  // PiP rectangle [x, y, w, h] matching internal/timeline: Place when a layer
  // has no precomputed matrix for the decoded element's dimensions (for
  // example, an asset saved without size).
  function placeLayer(sw, sh, W, H, tr) {
    const rot = (tr && tr.rotation) || 0;
    const swapped = rot === 90 || rot === 270;
    const ew = swapped ? sh : sw, eh = swapped ? sw : sh;
    const pip = !!(tr && tr.size >= 0.15 && tr.size < 1);
    let boxX = 0, boxY = 0, boxW = W, boxH = H, k;
    if (pip) {
      const sz = tr.size;
      if (tr.scale === 'fill') {
        boxW = W * sz; boxH = H * sz;
        k = Math.max(boxW / ew, boxH / eh);
      } else {
        k = Math.min(W / ew, H / eh) * sz;
        boxW = ew * k; boxH = eh * k;
      }
      const mx = Math.min(W * 0.05, Math.max(0, (W - boxW) / 2));
      const my = Math.min(H * 0.05, Math.max(0, (H - boxH) / 2));
      const px = Math.max(-1, Math.min(1, tr.posX || 0));
      const py = Math.max(-1, Math.min(1, tr.posY || 0));
      boxX = mx + ((px + 1) / 2) * (W - 2 * mx - boxW);
      boxY = my + ((py + 1) / 2) * (H - 2 * my - boxH);
    } else {
      k = tr && tr.scale === 'fill' ? Math.max(W / ew, H / eh) : Math.min(W / ew, H / eh);
    }
    const cos = rot === 0 ? 1 : rot === 180 ? -1 : 0;
    const sin = rot === 90 ? 1 : rot === 270 ? -1 : 0;
    const sx = tr && tr.flipH ? -1 : 1, sy = tr && tr.flipV ? -1 : 1;
    const cx = boxX + boxW / 2, cy = boxY + boxH / 2;
    const a = sx * k * cos, c = -sx * k * sin, b = sy * k * sin, d = sy * k * cos;
    return {
      matrix: [a, b, c, d, cx - (a * sw + c * sh) / 2, cy - (b * sw + d * sh) / 2],
      rect: pip ? [boxX, boxY, boxW, boxH] : null,
    };
  }

  // colorFilter turns a layer's per-clip color offsets (-100..+100) into a
  // Canvas2D CSS filter string, or 'none' when neutral.
  function colorFilter(col) {
    if (!col) return 'none';
    const parts = [];
    if (col.brightness) parts.push('brightness(' + (100 + col.brightness) + '%)');
    if (col.contrast) parts.push('contrast(' + (100 + col.contrast) + '%)');
    if (col.saturation) parts.push('saturate(' + (100 + col.saturation) + '%)');
    return parts.length ? parts.join(' ') : 'none';
  }

  // drawFrame draws what the editor composed for one moment of a film of
  // W by H: black, the pictures from the bottom track up, each as much as
  // its fade lets through (a clip alone fades from and to black, one over
  // another fades over it), then the texts. source gives the element of a
  // picture, or null when the page does not have its file; with hint, that
  // is said in the picture.
  function drawFrame(ctx, W, H, f, source, hint) {
    ctx.filter = 'none';
    ctx.globalAlpha = 1;
    ctx.fillStyle = '#000';
    ctx.fillRect(0, 0, W, H);
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    for (const v of f.videos) {
      if (!(v.alpha > 0)) continue;
      const s = source(v);
      const sw = s ? s.videoWidth || s.naturalWidth || 0 : 0, sh = s ? s.videoHeight || s.naturalHeight || 0 : 0;
      ctx.globalAlpha = Math.min(1, v.alpha);
      if (sw && sh) {
        const matched = v.matrix && v.srcWidth === sw && v.srcHeight === sh;
        const placed = matched ? { matrix: v.matrix, rect: v.rect || null } : placeLayer(sw, sh, W, H, v.transform);
        const m = placed.matrix, r = placed.rect;
        if (r) {
          ctx.save();
          ctx.filter = 'none';
          ctx.shadowColor = 'rgba(0, 0, 0, 0.45)';
          ctx.shadowBlur = Math.max(4, Math.round(Math.min(W, H) * 0.018));
          ctx.shadowOffsetY = Math.max(1, Math.round(Math.min(W, H) * 0.004));
          ctx.fillStyle = '#000';
          ctx.fillRect(r[0], r[1], r[2], r[3]);
          ctx.restore();
        }
        ctx.save();
        try {
          if (r) {
            ctx.beginPath();
            ctx.rect(r[0], r[1], r[2], r[3]);
            ctx.clip();
          }
          ctx.filter = colorFilter(v.color);
          ctx.transform(m[0], m[1], m[2], m[3], m[4], m[5]);
          ctx.drawImage(s, 0, 0, sw, sh);
        } finally {
          ctx.filter = 'none';
          ctx.restore();
        }
        if (r) {
          ctx.save();
          ctx.filter = 'none';
          ctx.strokeStyle = 'rgba(0, 0, 0, 0.55)';
          ctx.lineWidth = Math.max(1, Math.round(Math.min(W, H) * 0.002));
          ctx.strokeRect(r[0], r[1], r[2], r[3]);
          ctx.restore();
        }
      } else if (hint && !s) {
        ctx.filter = 'none';
        ctx.fillStyle = MISSING;
        ctx.fillRect(0, 0, W, H);
        ctx.fillStyle = MISSING_TEXT;
        ctx.font = '600 ' + Math.round(H * 0.06) + 'px system-ui, sans-serif';
        ctx.fillText(t('Media missing: add the file again'), W / 2, H / 2, W * 0.9);
      }
    }
    ctx.filter = 'none';
    ctx.globalAlpha = 1;
    for (const t of f.texts) {
      if (t.alpha > 0) drawText(ctx, W, H, t);
    }
    ctx.filter = 'none';
    ctx.globalAlpha = 1;
    ctx.textAlign = 'center';
  }

  // The plates behind a text with a backdrop, and the bar of an accent card:
  // internal/palette: Plate, PlateLight and TextBar, each as much of it as
  // its alpha.
  const PLATE = 'rgba(8, 9, 12, 0.85)';
  const PLATE_LIGHT = 'rgba(247, 245, 239, 0.88)';
  const BAR = '#d4902a';
  // The type of a text is the system's: no font is bundled, so that every
  // script the system draws (Latin, Catalan l·l, Chinese, Japanese, Korean)
  // is drawn by the fonts the system has for it, glyph by glyph.
  const FACE = 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif';
  // How a text is laid out: the same everywhere a film is drawn, so that the
  // preview and the export agree to the pixel. The safe margin is
  // internal/timeline: TextInset; a line is 1.25 of its type high, and a
  // block has 0.225 of the type of its first line above and below it.
  const INSET = 0.07, LEADING = 1.25, PAD_Y = 0.225, PAD_X = 0.6;
  // Words may not start a line with these: the marks that close a phrase.
  const NO_START = /^[\s,.;:!?%)\]}\u00bb\u201d\u2019\u2026\u3001\u3002\uff0c\uff0e\uff1a\uff1b\uff01\uff1f\uff09\u3011\u300d\u300f\u3009\u300b\u3015\u30fc\u3005\u30fb]/;
  const words = typeof Intl !== 'undefined' && Intl.Segmenter ? new Intl.Segmenter(undefined, { granularity: 'word' }) : null;
  const laid = new Map();

  // pieces cuts a line of text where it may be broken: after a word, and in
  // scripts that do not space their words (Chinese, Japanese) where the
  // system's dictionary says a word ends.
  function pieces(line) {
    if (words) return Array.from(words.segment(line), (x) => x.segment);
    return line.match(/\s+|[^\s\u2e80-\ufaff]+|[\u2e80-\ufaff]/g) || [];
  }

  // wrap breaks one paragraph into lines no wider than room at the font the
  // context has. Spaces at a break are dropped; a word longer than a line is
  // broken where it must be.
  function wrap(ctx, para, room) {
    const fits = (s) => ctx.measureText(s).width <= room;
    const out = [];
    let line = '';
    for (const piece of pieces(para)) {
      if (fits((line + piece).trimEnd())) {
        line += piece;
        continue;
      }
      if (!piece.trim()) continue;
      if (line && NO_START.test(piece)) {
        line += piece;
        continue;
      }
      if (line.trim()) out.push(line.trimEnd());
      line = '';
      if (fits(piece)) {
        line = piece;
        continue;
      }
      for (const ch of Array.from(piece)) {
        if (line && !fits(line + ch)) {
          out.push(line);
          line = '';
        }
        line += ch;
      }
    }
    out.push(line.trimEnd());
    return out;
  }

  // lum is how light a colour is, 0 to 1, for choosing the shadow that sets
  // a text off: #rgb, #rrggbb or #rrggbbaa.
  function lum(c) {
    let h = String(c).replace('#', '');
    if (h.length < 6) h = h.replace(/./g, '$&$&');
    const v = [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16) / 255);
    return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2];
  }

  // langOf is the language a text is drawn as, for the script the text is
  // written in: the same Han letters are drawn differently in each of
  // Chinese, Japanese and Korean.
  function langOf(text) {
    if (/[\u3040-\u30ff]/.test(text)) return 'ja';
    if (/[\uac00-\ud7af\u1100-\u11ff]/.test(text)) return 'ko';
    if (!/[\u3400-\u9fff]/.test(text)) return '';
    const page = (typeof document !== 'undefined' && document.documentElement.lang) || '';
    return /^(ja|ko|zh)/.test(page) ? page : 'zh-Hans';
  }

  // drawText draws one text of the film at its opacity: its lines, broken
  // to stay inside the safe margins, as a block placed by its alignment, on
  // its backdrop if it has one. The backdrop fades with the words.
  function drawText(ctx, W, H, t) {
    const px = Math.max(1, Math.round(t.size * H));
    const sub = t.style === 'title' || t.style === 'lower' ? 0.6 : 1;
    const heavy = sub < 1;
    const align = t.align || 'center', valign = t.valign || 'middle';
    const plate = t.backdrop ? t.plate || 'dark' : '';
    const padX = plate ? px * PAD_X : 0;
    const barW = plate === 'bar' ? Math.max(3, px * 0.16) : 0;
    const room = Math.max(px, W * (1 - 2 * INSET) - 2 * padX - barW);
    if ('lang' in ctx) ctx.lang = langOf(t.text);

    // The lines, each with its type and its width.
    const lines = [];
    String(t.text).split('\n').forEach((para, n) => {
      const size = n === 0 ? px : Math.max(1, Math.round(px * sub));
      const font = (n === 0 ? (heavy ? 700 : 600) : heavy ? 500 : 600) + ' ' + size + 'px ' + FACE;
      ctx.font = font;
      const key = font + '|' + Math.round(room) + '|' + para;
      let got = laid.get(key);
      if (!got) {
        got = wrap(ctx, para, room).map((s) => ({ s, w: ctx.measureText(s).width }));
        if (laid.size > 256) laid.clear();
        laid.set(key, got);
      }
      for (const l of got) lines.push({ s: l.s, w: l.w, size, font });
    });
    const wide = Math.max(...lines.map((l) => l.w));
    const bw = Math.min(W, wide + 2 * padX + barW);
    const bh = Math.min(H, lines.reduce((h, l) => h + l.size * LEADING, 0) + 2 * px * PAD_Y);

    // The block, by the edge or the middle that X and Y name, and kept in the frame.
    let x0 = align === 'left' ? t.x * W : align === 'right' ? t.x * W - bw : t.x * W - bw / 2;
    let y0 = valign === 'top' ? t.y * H : valign === 'bottom' ? t.y * H - bh : t.y * H - bh / 2;
    x0 = Math.max(0, Math.min(x0, W - bw));
    y0 = Math.max(0, Math.min(y0, H - bh));

    ctx.globalAlpha = t.alpha;
    ctx.textBaseline = 'middle';
    if (plate) {
      ctx.fillStyle = plate === 'light' ? PLATE_LIGHT : PLATE;
      rounded(ctx, x0, y0, bw, bh, px * (plate === 'bar' ? 0.16 : 0.32));
      ctx.fill();
      if (barW) {
        ctx.save();
        ctx.clip();
        ctx.fillStyle = BAR;
        ctx.fillRect(x0, y0, barW, bh);
        ctx.restore();
      }
    } else {
      ctx.shadowColor = lum(t.color) < 0.4 ? 'rgba(255,255,255,.7)' : 'rgba(0,0,0,.7)';
      ctx.shadowBlur = Math.max(2, H * 0.006);
    }
    ctx.fillStyle = t.color;
    ctx.textAlign = align;
    const left = x0 + barW + padX, right = x0 + bw - padX;
    const x = align === 'left' ? left : align === 'right' ? right : (left + right) / 2;
    let y = y0 + px * PAD_Y;
    for (const l of lines) {
      ctx.font = l.font;
      ctx.fillText(l.s, x, y + (l.size * LEADING) / 2);
      y += l.size * LEADING;
    }
    ctx.shadowBlur = 0;
    ctx.globalAlpha = 1;
  }

  // Where a file is missing the preview says so, in the colours of the
  // dark look (internal/palette: Dark.Surface, Dark.Text).
  const MISSING = '#16171a', MISSING_TEXT = '#ecebe6';

  // rounded makes the path of a rectangle with corners of radius r.
  function rounded(ctx, x, y, w, h, r) {
    r = Math.max(0, Math.min(r, w / 2, h / 2));
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.arcTo(x + w, y, x + w, y + h, r);
    ctx.arcTo(x + w, y + h, x, y + h, r);
    ctx.arcTo(x, y + h, x, y, r);
    ctx.arcTo(x, y, x + w, y, r);
    ctx.closePath();
  }

  // paint draws the picture in the preview, the film fitted inside it.
  function paint() {
    const c = $('preview');
    if (!c || !rect || !picture) return;
    const ctx = c.getContext('2d'), W = picture.width, H = picture.height;
    const k = Math.min(c.width / W, c.height / H);
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.fillStyle = '#000';
    ctx.fillRect(0, 0, c.width, c.height);
    ctx.save();
    ctx.setTransform(k, 0, 0, k, (c.width - W * k) / 2, (c.height - H * k) / 2);
    ctx.beginPath();
    ctx.rect(0, 0, W, H);
    ctx.clip();
    drawFrame(ctx, W, H, picture.frame, (v) => {
      const key = bound.get(v.assetId), p = key && pool.get(key + '|' + slot(v));
      return p ? p.el : null;
    }, true);
    ctx.restore();
  }

  /* ---------- export ---------- */

  const RATE = 48000, CHANNELS = 2; // the sound of the film
  const SLICE = 30 * RATE; // frames of sound mixed at a time
  const BLOCK = 4800; // frames of sound given to the encoder at a time
  const SOUND_BUDGET = 1024 * MIB; // sound sources held decoded while they are mixed
  const BIG_FILM = 2048 * MIB; // a film above this is asked about before it is made

  // How finely a film is encoded: bits for each pixel of each frame, and
  // bits a second for its sound. The dialog's choice of quality names one:
  // compact for a message, web for the balance, high for the crispest
  // picture. internal/export: Preset holds the same numbers, and a test
  // holds the two to each other.
  const QUALITY = { compact: { bpp: 0.06, sound: 96000 }, web: { bpp: 0.12, sound: 128000 }, high: { bpp: 0.22, sound: 192000 } };
  // An animated GIF is short and small, so that the page never stalls making
  // it: frames a second, the widest it is drawn, and the longest film it is
  // made of (internal/export: GIFFPS, GIFMaxWidth and GIFMaxDuration).
  const GIF = { fps: 10, maxWidth: 480, maxSeconds: 30 };
  // A refusal is an outcome that says itself: no "Export failed" before it.
  class Refusal extends Error {}

  const cancelled = () => new DOMException('The export was cancelled.', 'AbortError');
  const megabytes = (n) => decimal(n / 1048576, 1) + ' MB';
  // span writes a length of time, in milliseconds, as minutes and seconds.
  const span = (ms) => { const s = Math.max(0, Math.round(ms / 1000)); return Math.floor(s / 60) + ':' + String(s % 60).padStart(2, '0'); };
  const rate = (fps) => String(Math.round(fps * 100) / 100).replace('.', mark()) + ' fps';
  const soundName = (cfg) => (cfg.codec === 'opus' ? 'Opus' : 'AAC');
  const videoBits = (W, H, fps, q) => Math.max(300000, Math.round(W * H * fps * q.bpp));
  const copyOf = (d) => (d instanceof ArrayBuffer ? new Uint8Array(d) : new Uint8Array(d.buffer, d.byteOffset, d.byteLength)).slice();

  // breathe lets the page handle what waits: a click on Cancel, a repaint.
  // A message is not slowed down in a tab in the background, as a timer is.
  const channel = new MessageChannel();
  const breathe = () => new Promise((resolve) => { channel.port1.onmessage = resolve; channel.port2.postMessage(0); });

  // H.264 levels, from Table A-1 of the standard: level_idc, the largest
  // frame in macroblocks, macroblocks a second, and kilobits a second.
  const LEVELS = [
    [0x1f, 3600, 108000, 14000], [0x20, 5120, 216000, 20000], [0x28, 8192, 245760, 20000], [0x29, 8192, 245760, 50000],
    [0x2a, 8704, 522240, 50000], [0x32, 22080, 589824, 135000], [0x33, 36864, 983040, 240000], [0x34, 36864, 2073600, 240000],
    [0x3c, 139264, 4177920, 240000], [0x3d, 139264, 8355840, 480000], [0x3e, 139264, 16711680, 800000],
  ];

  // pickVideo finds an H.264 encoder for the film in the quality q, at the
  // lowest level that holds it. Constrained Baseline, then Baseline: neither
  // has B-frames, so the frames come out in the order they went in.
  async function pickVideo(W, H, fps, q) {
    if (typeof VideoEncoder === 'undefined') return null;
    const mbw = Math.ceil(W / 16), mbh = Math.ceil(H / 16), mbs = mbw * mbh;
    const bitrate = videoBits(W, H, fps, q);
    for (const [idc, size, speed, kbits] of LEVELS) {
      if (mbs > size || mbs * fps > speed || bitrate > kbits * 1000 || mbw * mbw > 8 * size || mbh * mbh > 8 * size) continue;
      const level = idc.toString(16).padStart(2, '0');
      for (const profile of ['42e0', '4200']) {
        for (const latencyMode of ['quality', 'realtime']) {
          const cfg = { codec: 'avc1.' + profile + level, width: W, height: H, bitrate, framerate: fps, latencyMode, avc: { format: 'avc' } };
          try { if ((await VideoEncoder.isConfigSupported(cfg)).supported) return cfg; } catch (e) { /* not this one */ }
        }
      }
    }
    return null;
  }

  // pickAudio finds an encoder for the sound in the quality q: AAC, which
  // every player reads, or else Opus.
  async function pickAudio(q) {
    if (typeof AudioEncoder === 'undefined' || typeof AudioData === 'undefined' || typeof OfflineAudioContext === 'undefined') return null;
    for (const codec of ['mp4a.40.2', 'opus']) {
      const cfg = { codec, sampleRate: RATE, numberOfChannels: CHANNELS, bitrate: q.sound };
      try { if ((await AudioEncoder.isConfigSupported(cfg)).supported) return cfg; } catch (e) { /* not this one */ }
    }
    return null;
  }

  // Store keeps encoded chunks out of the script's memory: it gathers them
  // into Blobs of a few mebibytes, which a browser may keep on disk. Of each
  // chunk it remembers where it is, its size, and one more number: whether
  // a video frame is a key frame, how long a frame of sound lasts.
  class Store {
    constructor() {
      this.blobs = [];
      this.parts = [];
      this.held = 0;
      this.where = []; // for each chunk: blob, offset, size
      this.pairs = []; // for each chunk: size, the other number
    }

    add(chunk, extra) {
      const bytes = new Uint8Array(chunk.byteLength);
      chunk.copyTo(bytes);
      this.where.push(this.blobs.length, this.held, bytes.length);
      this.pairs.push(bytes.length, extra);
      this.parts.push(bytes);
      this.held += bytes.length;
      if (this.held >= 8 * MIB) this.seal();
    }

    seal() {
      if (!this.parts.length) return;
      this.blobs.push(new Blob(this.parts));
      this.parts = [];
      this.held = 0;
    }

    get count() { return this.pairs.length / 2; }

    // slices are the chunks from first on, count of them, as few pieces of
    // the Blobs as hold them.
    slices(first, count) {
      this.seal();
      const out = [];
      let blob = -1, from = 0, to = 0;
      for (let i = first; i < first + count; i++) {
        const b = this.where[3 * i], offset = this.where[3 * i + 1], size = this.where[3 * i + 2];
        if (b === blob && offset === to) { to += size; continue; }
        if (blob >= 0) out.push(this.blobs[blob].slice(from, to));
        blob = b; from = offset; to = offset + size;
      }
      if (blob >= 0) out.push(this.blobs[blob].slice(from, to));
      return out;
    }
  }

  const fail = (state, e) => {
    if (!state.failure) state.failure = e;
    if (state.wake) state.wake();
  };

  // drained resolves when an encoder's queue is short again, or the encoder
  // failed or was closed, or the export was cancelled. The encoder says when
  // it takes work off its queue; one that does not is asked now and then.
  function drained(enc, limit, state, signal) {
    return new Promise((resolve) => {
      const poll = enc.addEventListener ? 0 : setInterval(() => check(), 20);
      const done = () => {
        clearInterval(poll);
        if (enc.removeEventListener) enc.removeEventListener('dequeue', check);
        signal.removeEventListener('abort', done);
        state.wake = null;
        resolve();
      };
      const check = () => { if (state.failure || enc.state !== 'configured' || enc.encodeQueueSize <= limit) done(); };
      state.wake = done;
      if (enc.addEventListener) enc.addEventListener('dequeue', check);
      signal.addEventListener('abort', done);
      check();
    });
  }

  // waitFor resolves at the first of some events of an element. It fails
  // when the element does, after ms, and when the export is cancelled.
  function waitFor(el, events, ms, what, signal) {
    return new Promise((resolve, reject) => {
      const done = (err) => {
        clearTimeout(timer);
        for (const e of events) el.removeEventListener(e, ok);
        el.removeEventListener('error', bad);
        signal.removeEventListener('abort', stop);
        if (err) reject(err); else resolve();
      };
      const ok = () => done(null);
      const bad = () => done(new Error(t('{0} failed', what)));
      const stop = () => done(cancelled());
      const timer = setTimeout(() => done(new Error(t('{0} took too long', what))), ms);
      for (const e of events) el.addEventListener(e, ok);
      el.addEventListener('error', bad);
      signal.addEventListener('abort', stop);
    });
  }

  // A video says that it has loaded its first picture a moment before that
  // picture can be drawn. opened makes the video element of a file for the
  // export and keeps the promise of that moment: the browser telling that
  // the picture is shown (requestVideoFrameCallback) or, where it does not
  // tell, two repaints after the element loaded; a short while at the most.
  const pictured = new WeakMap(); // video element -> its first picture can be drawn

  function opened(url) {
    const el = document.createElement('video');
    el.muted = true;
    el.preload = 'auto';
    el.playsInline = true;
    pictured.set(el, new Promise((resolve) => {
      const told = !!el.requestVideoFrameCallback;
      if (told) el.requestVideoFrameCallback(() => resolve());
      el.addEventListener('loadeddata', () => {
        if (!told) requestAnimationFrame(() => requestAnimationFrame(() => resolve()));
        setTimeout(resolve, 250);
      }, { once: true });
    }));
    el.src = url;
    return el;
  }

  // seek brings an element to a time, in seconds, and resolves when the
  // picture of that time can be drawn. For a video that is after its seek
  // has ended and the frame has been put on screen: the browser says so
  // (requestVideoFrameCallback) with the time of the frame, which must be
  // the one asked for. Where it does not say, two repaints are waited; and
  // where it says nothing in time, as in a hidden tab, a short while.
  async function seek(el, seconds, signal) {
    if (el.tagName === 'IMG') {
      if (!el.complete || el.naturalWidth === 0) await el.decode();
      return;
    }
    if (el.readyState < 2) await waitFor(el, ['loadeddata'], 15000, t('loading the video'), signal);
    if (pictured.has(el)) {
      await pictured.get(el);
      pictured.delete(el);
      if (signal.aborted) throw cancelled();
    }
    const target = Math.max(0, Math.min(seconds, Math.max(0, el.duration - 0.001)));
    if (Math.abs(el.currentTime - target) < 0.001 && el.readyState >= 2) return;
    await new Promise((resolve, reject) => {
      const told = !!el.requestVideoFrameCallback;
      let seeked = false, shown = false, callback = 0, grace = 0;
      const done = (err) => {
        clearTimeout(timer);
        clearTimeout(grace);
        el.removeEventListener('seeked', onSeeked);
        el.removeEventListener('error', onError);
        signal.removeEventListener('abort', onAbort);
        if (callback && el.cancelVideoFrameCallback) el.cancelVideoFrameCallback(callback);
        if (err) reject(err); else resolve();
      };
      const settle = () => { if (seeked && shown) done(null); };
      const show = () => { shown = true; settle(); };
      const onFrame = (now, meta) => {
        callback = 0;
        // The frame under the time asked for starts at or before it, and not long before.
        if (meta.mediaTime <= target + 0.001 && target - meta.mediaTime < 0.25) show();
        else callback = el.requestVideoFrameCallback(onFrame);
      };
      const onSeeked = () => {
        seeked = true;
        if (!told) requestAnimationFrame(() => requestAnimationFrame(show));
        grace = setTimeout(show, 250);
        settle();
      };
      const onError = () => done(new Error(t('{0} failed', t('seeking the video'))));
      const onAbort = () => done(cancelled());
      const timer = setTimeout(() => done(new Error(t('{0} took too long', t('seeking the video')))), 10000);
      el.addEventListener('seeked', onSeeked);
      el.addEventListener('error', onError);
      signal.addEventListener('abort', onAbort);
      if (told) callback = el.requestVideoFrameCallback(onFrame);
      el.currentTime = target;
    });
  }

  // ease is the curve of a fade (internal/timeline: Ease): the film is mixed
  // along the same curve the preview plays and the timeline draws.
  const ease = (x) => { x = Math.max(0, Math.min(1, x)); return x * x * (3 - 2 * x); };

  // decodeSources decodes every source of the film's sound once, at the
  // rate of the film. A file with no sound in it, as many videos, is not an
  // error: its source is null.
  async function decodeSources(plan, signal) {
    const decoder = new OfflineAudioContext(CHANNELS, 1, RATE);
    const sources = new Map();
    for (const clip of plan.audio) {
      if (signal.aborted) throw cancelled();
      if (sources.has(clip.assetId)) continue;
      const m = media.get(bound.get(clip.assetId));
      let buffer = null;
      try { if (m) buffer = await decoder.decodeAudioData(await m.file.arrayBuffer()); } catch (e) { /* no sound in it */ }
      sources.set(clip.assetId, buffer);
    }
    return sources;
  }

  // mixSlice mixes n frames of the film's sound from frame `from`, as the
  // editor planned it: each clip at its place, speed, gain and fades (track
  // volume, mute and solo are in the plan already). It answers the left and
  // right channel, kept inside -1 to 1.
  function mixSlice(plan, sources, from, n) {
    const left = new Float32Array(n), right = new Float32Array(n);
    for (const clip of plan.audio) {
      const buffer = sources.get(clip.assetId);
      if (!buffer) continue;
      const spd = clip.speed > 0 ? clip.speed : 1;
      const cStart = Math.round((clip.start * RATE) / US);
      const cEnd = Math.round(((clip.start + clip.duration) * RATE) / US);
      const i0 = Math.max(from, cStart), i1 = Math.min(from + n, cEnd);
      if (i0 >= i1) continue;
      const srcL = buffer.getChannelData(0);
      const srcR = buffer.numberOfChannels > 1 ? buffer.getChannelData(1) : srcL;
      const srcLen = srcL.length;
      const inPos = (clip.in * RATE) / US;
      const dSec = clip.duration / US, fiSec = clip.fadeIn / US, foSec = clip.fadeOut / US;
      for (let sample = i0; sample < i1; sample++) {
        const dt = sample - cStart;
        const pos = inPos + dt * spd;
        const idx = Math.floor(pos);
        if (idx < 0 || idx >= srcLen) continue;
        const frac = pos - idx;
        const next = idx + 1 < srcLen ? idx + 1 : idx;
        const sL = srcL[idx] + (srcL[next] - srcL[idx]) * frac;
        const sR = srcR[idx] + (srcR[next] - srcR[idx]) * frac;
        const u = dt / RATE;
        let a = 1;
        if (fiSec > 0 && u < fiSec) a = u / fiSec;
        if (foSec > 0 && dSec - u < foSec) a = Math.min(a, (dSec - u) / foSec);
        const g = clip.gain * (a < 1 ? ease(a) : 1);
        const o = sample - from;
        left[o] += sL * g;
        right[o] += sR * g;
      }
    }
    for (let i = 0; i < n; i++) {
      if (left[i] > 1) left[i] = 1; else if (left[i] < -1) left[i] = -1;
      if (right[i] > 1) right[i] = 1; else if (right[i] < -1) right[i] = -1;
    }
    return [left, right];
  }

  // encodeSound mixes the sound of the film as the editor planned it, a
  // slice at a time, and encodes it. It answers the chunks and what a
  // player needs to decode them, or null for a film whose sources hold no
  // sound.
  async function encodeSound(plan, cfg, signal) {
    const state = { failure: null, wake: null };
    const check = () => {
      if (signal.aborted) throw cancelled();
      if (state.failure) throw state.failure;
    };
    const sources = await decodeSources(plan, signal);
    if (!Array.from(sources.values()).some(Boolean)) return null;

    const store = new Store();
    let description = null;
    const usual = cfg.codec === 'opus' ? 20000 : Math.round((1024 * US) / RATE); // how long a frame lasts when the encoder does not say
    const enc = new AudioEncoder({
      output: (chunk, meta) => {
        try {
          const dc = meta && meta.decoderConfig;
          if (dc && dc.description && !description) description = copyOf(dc.description);
          store.add(chunk, chunk.duration > 0 ? Math.round(chunk.duration) : usual);
        } catch (e) {
          fail(state, e);
        }
      },
      error: (e) => fail(state, e),
    });
    try {
      enc.configure(cfg);
      const total = Math.ceil((plan.durationUs * RATE) / US);
      for (let from = 0; from < total; from += SLICE) {
        check();
        const n = Math.min(SLICE, total - from);
        const [left, right] = mixSlice(plan, sources, from, n);
        for (let i = 0; i < n; i += BLOCK) {
          check();
          const m = Math.min(BLOCK, n - i), data = new Float32Array(m * CHANNELS);
          data.set(left.subarray(i, i + m), 0);
          data.set(right.subarray(i, i + m), m);
          const block = new AudioData({ format: 'f32-planar', sampleRate: RATE, numberOfFrames: m, numberOfChannels: CHANNELS, timestamp: Math.round(((from + i) * US) / RATE), data });
          try { enc.encode(block); } finally { block.close(); }
          if (enc.encodeQueueSize > 16) await drained(enc, 4, state, signal);
        }
      }
      check();
      await enc.flush();
      check();
      if (!store.count) return null;
      if (cfg.codec !== 'opus' && !description) throw new Error(t('the encoder did not describe its sound'));
      return { store, description };
    } finally {
      if (enc.state !== 'closed') enc.close();
    }
  }

  // soundBytes is about how much memory the sound sources of a film take
  // while they are mixed: each file, and its sound decoded.
  function soundBytes(plan) {
    const lengths = new Map(JSON.parse(plan.projectJson).assets.map((a) => [a.id, a.duration]));
    let n = 0;
    for (const id of new Set(plan.audio.map((c) => c.assetId))) {
      const m = media.get(bound.get(id));
      if (m) n += m.file.size + ((lengths.get(id) || 0) / US) * RATE * CHANNELS * 4;
    }
    return n;
  }

  function cannotExport() {
    if (typeof VideoEncoder === 'undefined' || typeof VideoFrame === 'undefined') {
      return t('MP4 export needs WebCodecs, which this browser does not have. Use a recent Chrome, Edge, Safari or Firefox; you can still edit and save the project here.');
    }
    return '';
  }

  // startExport is called by the editor when the user asks for the film.
  // It answers why nothing can be made now, or nothing, and asks what to
  // make: a film, its sound alone, or an animated GIF. A browser without
  // WebCodecs still makes the last two.
  SSVE.startExport = entry(() => {
    const why = exporting ? t('An export is already running.') : '';
    if (!why) later(askExport);
    return why;
  });

  function lock(on) {
    for (const b of document.querySelectorAll('#bar button[data-cmd]')) b.disabled = on;
  }

  // The export is one dialog in two steps: the choices, then the making of
  // the film. step shows one of them.
  function step(name) {
    $('export-options').hidden = name !== 'options';
    $('export-run').hidden = name !== 'run';
  }

  // quality is the one chosen in the dialog.
  function quality() {
    const r = document.querySelector('input[name="export-quality"]:checked');
    return QUALITY[r ? r.value : ''] || QUALITY.web;
  }

  // exportKind is what the dialog makes: "mp4", "wav" or "gif".
  function exportKind() {
    const r = document.querySelector('input[name="export-kind"]:checked');
    return r ? r.value : 'mp4';
  }

  // gifSize is the size of the GIF of a film: no wider than GIF.maxWidth, in
  // the shape of the film, each side even (internal/export: GIFSize).
  function gifSize(W, H) {
    if (W > GIF.maxWidth) { H = Math.round((H * GIF.maxWidth) / W); W = GIF.maxWidth; }
    return [Math.max(2, W & ~1), Math.max(2, H & ~1)];
  }

  const gifTooLong = () => t('GIF export is limited to {0} seconds — trim your timeline or export MP4.', GIF.maxSeconds);

  // askExport opens the dialog at its first step. The size of the film is
  // the project's: choosing another one there changes the project at once,
  // so the preview behind the dialog shows the film as it will be made.
  function askExport() {
    const dialog = $('export-dialog');
    if (exporting || dialog.open) return;
    // Without WebCodecs there is no MP4: the dialog starts on the sound.
    if (cannotExport() && exportKind() === 'mp4') document.querySelector('input[name="export-kind"][value="wav"]').checked = true;
    step('options');
    summarize();
    dialog.showModal();
  }

  let summaries = 0; // counts them, to drop the late answer to an earlier one

  // summarize writes under the choices what they make: its size, rate and
  // length, about how large the file will be, and what encodes it. It shows
  // only the choices the kind of file has, and under each quality the
  // bitrate it gives a video of the size chosen.
  async function summarize() {
    const mine = ++summaries;
    let s;
    try { s = go('state'); } catch (e) { return; }
    for (const r of document.querySelectorAll('input[name="export-format"]')) r.checked = r.value === s.width + 'x' + s.height;
    const kind = exportKind();
    $('export-sizes').hidden = kind === 'wav';
    $('export-grades').hidden = kind !== 'mp4';
    $('export-captions').hidden = kind === 'wav';
    $('export-start').textContent = kind === 'wav' ? t('Export audio') : kind === 'gif' ? t('Export GIF') : t('Export MP4');
    for (const small of document.querySelectorAll('small[data-bitrate]')) {
      small.textContent = decimal(videoBits(s.width, s.height, s.fps, QUALITY[small.dataset.bitrate]) / 1e6, 1) + ' Mbps';
    }
    const length = span(s.duration / 1000);
    if (kind === 'wav') {
      $('export-summary').textContent = '48 kHz · 16-bit · ' + length + ' · ' + t('about {0}', megabytes((s.duration / US) * RATE * CHANNELS * 2));
      $('export-plan').textContent = t('WAV sound, 16-bit stereo, mixed on this device.');
      $('export-start').disabled = false;
      return;
    }
    if (kind === 'gif') {
      const [gw, gh] = gifSize(s.width, s.height), long = s.duration > GIF.maxSeconds * US;
      $('export-summary').textContent = gw + ' × ' + gh + ' · ' + GIF.fps + ' fps · ' + length + ' · ' + t('about {0}', megabytes(Math.ceil((s.duration / US) * GIF.fps) * gw * gh * 0.2));
      $('export-plan').textContent = long ? gifTooLong() : t('Looping animated GIF, made on this device.');
      $('export-start').disabled = long;
      return;
    }
    const q = quality(), bytes = ((s.duration / US) * (videoBits(s.width, s.height, s.fps, q) + q.sound)) / 8;
    $('export-summary').textContent = s.width + ' × ' + s.height + ' · ' + rate(s.fps) + ' · ' + length + ' · ' + t('about {0}', megabytes(bytes));
    const why = cannotExport();
    if (why) {
      $('export-plan').textContent = why;
      $('export-start').disabled = true;
      return;
    }
    const [cfg, acfg] = await Promise.all([pickVideo(s.width, s.height, s.fps, q), pickAudio(q)]);
    if (mine !== summaries) return;
    $('export-plan').textContent = !cfg
      ? t('This browser has no H.264 encoder for a video of {0} by {1}.', s.width, s.height)
      : acfg ? t('H.264 video with {0} sound, made on this device.', soundName(acfg)) : t('H.264 video, without sound: this browser cannot encode it. Made on this device.');
    $('export-start').disabled = !cfg;
  }

  // feeder gives the frames of a film the pictures they are drawn from, one
  // element for each clip of a track, as the preview does: show answers, for
  // the layers of a composed frame i, the element of each brought to the time
  // the layer shows. close lets go of them all.
  function feeder(signal) {
    const elements = new Map(); // "key|track" -> {el, at}
    const source = (layer, i) => {
      const key = bound.get(layer.assetId), m = key && media.get(key);
      if (!m || m.kind === 'audio') return null;
      const k = key + '|' + slot(layer);
      let e = elements.get(k);
      if (!e) {
        const el = m.kind === 'image' ? Object.assign(new Image(), { src: m.url }) : opened(m.url);
        elements.set(k, (e = { el, at: i }));
        // A long film goes through many files: those not used for a while let go of their decoder.
        for (const [old, o] of Array.from(elements)) {
          if (elements.size > POOL && o.at < i) { elements.delete(old); o.el.removeAttribute('src'); if (o.el.load) o.el.load(); }
        }
      }
      e.at = i;
      return e.el;
    };
    return {
      async show(f, i) {
        const shown = new Map();
        for (const layer of f.videos) {
          const el = source(layer, i);
          if (!el) continue;
          await seek(el, layer.sourceTime / US, signal);
          shown.set(layer, el);
        }
        return shown;
      },
      close() {
        for (const e of elements.values()) { e.el.removeAttribute('src'); if (e.el.load) e.el.load(); }
        elements.clear();
      },
    };
  }

  // runExport makes what the dialog asks for: the film as an MP4, the sound
  // of it as a WAV file, or a short animated GIF. The editor freezes the
  // project for it, and stays locked until muxAbort, which always comes.
  async function runExport() {
    if (exporting) return;
    const kind = exportKind();
    const abort = new AbortController(), signal = abort.signal;
    const dialog = $('export-dialog'), bar = $('export-progress');
    const began = performance.now();
    let framesBegan = 0, part; // when the frames began to be made, and how much of them is done
    // The time the export has taken, and about how long the frames still
    // take at the pace they had so far.
    const times = () => {
      const now = performance.now();
      $('export-elapsed').textContent = span(now - began);
      $('export-eta').textContent = part > 0.02 && part < 1 ? t('about {0}', span(((now - framesBegan) * (1 - part)) / part)) : '–';
    };
    const progress = (text, done) => {
      part = done;
      $('export-step').textContent = text;
      $('export-percent').textContent = done === undefined ? '' : Math.round(100 * done) + '%';
      if (done === undefined) bar.removeAttribute('value'); else bar.value = done;
      times();
    };
    exporting = () => { progress(t('Cancelling…')); abort.abort(); };
    const clock = setInterval(times, 500);
    // What a kind of export is given, and what it leaves to be let go of.
    const job = { kind, signal, abort: () => abort.abort(), progress, plan: null, id: '', q: quality(), closers: [], framesBegan: () => { framesBegan = performance.now(); } };
    let outcome = '';
    try {
      step('run');
      $('export-codec').textContent = '–';
      progress(t('Getting ready…'));
      if (!dialog.open) dialog.showModal();
      $('export-run').focus(); // off the button that started it: Enter again must not cancel
      if (kind === 'gif' && go('state').duration > GIF.maxSeconds * US) throw new Refusal(gifTooLong());
      const burnIn = !$('export-burn-captions') || $('export-burn-captions').checked;
      job.plan = go('exportBegin', burnIn);
      job.id = job.plan.sessionId;
      lock(true);
      outcome = await (kind === 'wav' ? exportWav(job) : kind === 'gif' ? exportGif(job) : exportMp4(job));
    } catch (e) {
      outcome = signal.aborted ? t('Export cancelled.') : e instanceof Refusal ? e.message : t('Export failed: {0}.', reason(e).replace(/[.\s]+$/, ''));
    } finally {
      clearInterval(clock);
      for (const close of job.closers) { try { close(); } catch (e) { /* already gone */ } }
      if (dialog.open) dialog.close();
      lock(false);
      if (job.id) { try { go('muxAbort', job.id); } catch (e) { /* the editor is gone */ } }
      exporting = null;
      say(outcome);
      focusEditor();
    }
  }

  // exportMp4 makes the film: every frame drawn and encoded as H.264, the
  // sound mixed and encoded, and the two written as an MP4 file whose head
  // the editor lays out (internal/mp4mux). It answers what to tell the user.
  async function exportMp4(job) {
    const { plan, id, q, signal, progress } = job;
    const video = { failure: null, wake: null };
    const W = plan.width, H = plan.height, fps = plan.fpsNum / plan.fpsDen;
    const cfg = await pickVideo(W, H, fps, q);
    if (!cfg) throw new Error(t('this browser has no H.264 encoder for a video of {0} by {1}', W, H));
    const encodes = (sound) => { $('export-codec').textContent = 'H.264' + (sound ? ' + ' + soundName(sound) : '') + ' · ' + W + ' × ' + H + ' · ' + rate(fps); };

    // What the film will lack, or cost, is asked before the work starts.
    const doubts = [];
    let acfg = null, silent = '';
    if (plan.audio.length) {
      acfg = await pickAudio(q);
      if (!acfg) silent = t('this browser cannot encode sound (AAC or Opus)');
      else if (soundBytes(plan) > SOUND_BUDGET) { acfg = null; silent = t('its sound is too long to mix in memory'); }
      if (silent) doubts.push(t('The video will have no sound: {0}.', silent));
    }
    const size = ((plan.durationUs / US) * (cfg.bitrate + (acfg ? acfg.bitrate : 0))) / 8;
    if (size > BIG_FILM) doubts.push(t('The video will be about {0}, kept in memory until it is saved.', megabytes(size)));
    if (doubts.length && !window.confirm(doubts.join('\n') + '\n\n' + t('Export anyway?'))) { job.abort(); throw cancelled(); }
    encodes(acfg);

    let audio = null;
    if (acfg) {
      progress(t('Mixing the sound…'));
      try {
        audio = await encodeSound(plan, acfg, signal);
      } catch (e) {
        if (signal.aborted) throw e;
        silent = t('the sound could not be encoded ({0})', reason(e));
      }
      if (!audio) encodes(null);
    }

    const frames = new Store();
    let avcc = null, color = null, last = -1;
    const venc = new VideoEncoder({
      output: (chunk, meta) => {
        try {
          const dc = meta && meta.decoderConfig;
          if (dc && dc.description && !avcc) avcc = copyOf(dc.description);
          if (dc && dc.colorSpace && !color) {
            const c = dc.colorSpace;
            color = { primaries: c.primaries, transfer: c.transfer, matrix: c.matrix, fullRange: c.fullRange };
          }
          if (chunk.timestamp <= last) throw new Error(t('the encoder put the frames out of order (B-frames), which this export does not write'));
          last = chunk.timestamp;
          frames.add(chunk, chunk.type === 'key' ? 1 : 0);
        } catch (e) {
          fail(video, e);
        }
      },
      error: (e) => fail(video, e),
    });
    job.closers.push(() => { if (venc.state !== 'closed') venc.close(); });
    venc.configure(cfg);

    const canvas = typeof OffscreenCanvas !== 'undefined' ? new OffscreenCanvas(W, H) : Object.assign(document.createElement('canvas'), { width: W, height: H });
    const ctx = canvas.getContext('2d');
    const feed = feeder(signal);
    job.closers.push(feed.close);
    const check = () => {
      if (signal.aborted) throw cancelled();
      if (video.failure) throw video.failure;
    };
    // Frame i starts at stamp(i): rounded from the start of the film, not
    // added up frame by frame, so the lengths of the frames sum to it.
    const stamp = (i) => Math.round((i * US * plan.fpsDen) / plan.fpsNum);
    const keyEvery = Math.max(1, Math.round(2 * fps));
    let breath = performance.now();
    job.framesBegan();
    progress(t('Encoding the video…'), 0);
    for (let i = 0; i < plan.frames; i++) {
      check();
      // What shows in the middle of the frame: a time safely inside it, in the film and in every source.
      const f = go('exportCompose', id, Math.round(((i + 0.5) * US * plan.fpsDen) / plan.fpsNum));
      const shown = await feed.show(f, i);
      check();
      drawFrame(ctx, W, H, f, (layer) => shown.get(layer) || null, false);
      const shot = new VideoFrame(canvas, { timestamp: stamp(i), duration: stamp(i + 1) - stamp(i) });
      try { venc.encode(shot, { keyFrame: i % keyEvery === 0 }); } finally { shot.close(); }
      if (venc.encodeQueueSize > 4) await drained(venc, 2, video, signal);
      if (performance.now() - breath > 40) {
        progress(t('Encoding the video…'), (i + 1) / plan.frames);
        await breathe();
        breath = performance.now();
      }
    }
    check();
    progress(t('Writing the file…'));
    await venc.flush();
    check();
    if (!avcc || frames.count !== plan.frames) throw new Error(t('the encoder gave {0} of {1} frames', frames.count, plan.frames));

    go('muxBegin', id, avcc, color, audio ? { codec: acfg.codec, sampleRate: RATE, channels: CHANNELS, description: audio.description || undefined } : null);
    const tell = (name, store) => {
      for (let i = 0; i < store.pairs.length; i += 1 << 17) go(name, id, Int32Array.from(store.pairs.slice(i, i + (1 << 17))));
    };
    tell('muxVideo', frames);
    if (audio) tell('muxAudio', audio.store);
    // The editor lays the file out and never sees its bytes: the head it
    // answers, then the chunks in the order it gives.
    const out = go('muxFinish', id);
    const parts = [out.header];
    for (let i = 0; i < out.order.length; i += 3) {
      parts.push(...(out.order[i] === 0 ? frames : audio.store).slices(out.order[i + 1], out.order[i + 2]));
    }
    const film = new Blob(parts, { type: 'video/mp4' });
    save('ssve-export.mp4', film);
    const lacks = plan.audio.length && !audio ? silent || t('its media holds no sound') : '';
    return lacks
      ? t('Exported without audio: {0} ({1}). {2}.', 'ssve-export.mp4', megabytes(film.size), lacks.charAt(0).toUpperCase() + lacks.slice(1))
      : t('Exported {0} ({1}).', 'ssve-export.mp4', megabytes(film.size));
  }

  // WAV RIFF/data chunk sizes are 32-bit unsigned integers; cap PCM payload
  // safely below 2 GiB so headers never wrap silently.
  const WAV_MAX_BYTES = 0x7fffff00;

  // wavHeader is the 44 bytes that begin a WAV file of 16-bit PCM sound of
  // frames frames, the channels and rate of the film.
  function wavHeader(frames) {
    const bytes = frames * CHANNELS * 2;
    if (!Number.isFinite(bytes) || bytes < 0 || bytes > WAV_MAX_BYTES) {
      throw new Error(t('its sound is too long to mix in memory'));
    }
    const h = new DataView(new ArrayBuffer(44));
    const text = (at, s) => { for (let i = 0; i < s.length; i++) h.setUint8(at + i, s.charCodeAt(i)); };
    text(0, 'RIFF'); h.setUint32(4, 36 + bytes, true); text(8, 'WAVE');
    text(12, 'fmt '); h.setUint32(16, 16, true); h.setUint16(20, 1, true); h.setUint16(22, CHANNELS, true);
    h.setUint32(24, RATE, true); h.setUint32(28, RATE * CHANNELS * 2, true); h.setUint16(32, CHANNELS * 2, true); h.setUint16(34, 16, true);
    text(36, 'data'); h.setUint32(40, bytes, true);
    return new Uint8Array(h.buffer);
  }

  // exportWav mixes the sound of the film, as the mixer and the timeline
  // have it (mute, solo, volume, gain, speed and fades), and writes it as 16-bit
  // PCM: a file every player reads. A film with nothing to hear makes none.
  async function exportWav(job) {
    const { plan, signal, progress } = job;
    const nothing = () => new Refusal(t('There is no sound to export: the timeline has none, or every track with sound is muted.'));
    if (!plan.audio.length) throw nothing();
    if (typeof OfflineAudioContext === 'undefined') throw new Error(t('this browser cannot decode sound'));
    if (soundBytes(plan) > SOUND_BUDGET) throw new Error(t('its sound is too long to mix in memory'));
    $('export-codec').textContent = 'WAV · 16-bit PCM · 48 kHz';
    progress(t('Mixing the sound…'), 0);
    job.framesBegan();
    const sources = await decodeSources(plan, signal);
    if (!Array.from(sources.values()).some(Boolean)) throw nothing();
    const total = Math.ceil((plan.durationUs * RATE) / US);
    const parts = [wavHeader(total)];
    let peak = 0;
    for (let from = 0; from < total; from += SLICE) {
      if (signal.aborted) throw cancelled();
      const n = Math.min(SLICE, total - from);
      const [left, right] = mixSlice(plan, sources, from, n);
      const pcm = new Int16Array(n * CHANNELS);
      for (let i = 0; i < n; i++) {
        const l = Math.round(left[i] * 32767), r = Math.round(right[i] * 32767);
        pcm[2 * i] = l;
        pcm[2 * i + 1] = r;
        const m = Math.max(Math.abs(l), Math.abs(r));
        if (m > peak) peak = m;
      }
      parts.push(pcm);
      progress(t('Mixing the sound…'), (from + n) / total);
      await breathe();
    }
    if (peak === 0) throw nothing();
    const file = new Blob(parts, { type: 'audio/wav' });
    save('ssve-audio.wav', file);
    return t('Exported {0} ({1}).', 'ssve-audio.wav', megabytes(file.size));
  }

  /* ---------- animated GIF ---------- */

  // Bytes is a file being written: it grows as it is given bytes.
  class Bytes {
    constructor() { this.a = new Uint8Array(1 << 16); this.n = 0; }
    room(k) {
      if (this.n + k <= this.a.length) return;
      const b = new Uint8Array(Math.max(this.a.length * 2, this.n + k));
      b.set(this.a.subarray(0, this.n));
      this.a = b;
    }
    byte(v) { this.room(1); this.a[this.n++] = v; }
    word(v) { this.byte(v & 255); this.byte(v >> 8); }
    text(s) { for (let i = 0; i < s.length; i++) this.byte(s.charCodeAt(i)); }
    put(src, k) { this.room(k); this.a.set(src.subarray(0, k), this.n); this.n += k; }
    done() { return this.a.slice(0, this.n); }
  }

  // quantize reduces the n pixels of rgba to at most 256 colours by median
  // cut on a histogram of five bits to a channel. Each colour of the palette
  // is the mean of the pixels it stands for, so that a flat colour keeps
  // its value. It fills `indexes` and answers the palette as 256 × r, g, b.
  const HIST = { count: new Uint32Array(32768), r: new Uint32Array(32768), g: new Uint32Array(32768), b: new Uint32Array(32768), lut: new Uint8Array(32768) };
  function quantize(rgba, n, indexes) {
    const { count, r, g, b, lut } = HIST;
    count.fill(0); r.fill(0); g.fill(0); b.fill(0);
    for (let i = 0, p = 0; i < n; i++, p += 4) {
      const k = ((rgba[p] >> 3) << 10) | ((rgba[p + 1] >> 3) << 5) | (rgba[p + 2] >> 3);
      count[k]++; r[k] += rgba[p]; g[k] += rgba[p + 1]; b[k] += rgba[p + 2];
    }
    const present = [];
    for (let k = 0; k < 32768; k++) if (count[k]) present.push(k);
    const keys = Int32Array.from(present);
    const channel = [(k) => k >> 10, (k) => (k >> 5) & 31, (k) => k & 31];
    // A box is keys[lo, hi): how many pixels it holds, and along which channel it is longest.
    const measure = (box) => {
      const lo = [31, 31, 31], hi = [0, 0, 0];
      box.pop = 0;
      for (let i = box.lo; i < box.hi; i++) {
        const k = keys[i];
        box.pop += count[k];
        for (let c = 0; c < 3; c++) { const v = channel[c](k); if (v < lo[c]) lo[c] = v; if (v > hi[c]) hi[c] = v; }
      }
      box.ch = 0;
      box.len = hi[0] - lo[0];
      for (let c = 1; c < 3; c++) if (hi[c] - lo[c] > box.len) { box.ch = c; box.len = hi[c] - lo[c]; }
      return box;
    };
    const boxes = [measure({ lo: 0, hi: keys.length })];
    while (boxes.length < 256) {
      let best = -1, score = 0;
      for (let i = 0; i < boxes.length; i++) {
        const x = boxes[i];
        if (x.hi - x.lo > 1 && x.len > 0 && x.pop * x.len > score) { best = i; score = x.pop * x.len; }
      }
      if (best < 0) break;
      const x = boxes[best], pick = channel[x.ch];
      keys.subarray(x.lo, x.hi).sort((p, q) => pick(p) - pick(q));
      let mid = x.lo, seen = 0;
      while (mid < x.hi - 1 && seen + count[keys[mid]] < x.pop / 2) seen += count[keys[mid++]];
      mid = Math.min(x.hi - 1, mid + 1);
      boxes.splice(best, 1, measure({ lo: x.lo, hi: mid }), measure({ lo: mid, hi: x.hi }));
    }
    const palette = new Uint8Array(768);
    boxes.forEach((x, index) => {
      let sr = 0, sg = 0, sb = 0;
      for (let i = x.lo; i < x.hi; i++) { const k = keys[i]; sr += r[k]; sg += g[k]; sb += b[k]; lut[k] = index; }
      palette[3 * index] = Math.round(sr / x.pop);
      palette[3 * index + 1] = Math.round(sg / x.pop);
      palette[3 * index + 2] = Math.round(sb / x.pop);
    });
    for (let i = 0, p = 0; i < n; i++, p += 4) indexes[i] = lut[((rgba[p] >> 3) << 10) | ((rgba[p + 1] >> 3) << 5) | (rgba[p + 2] >> 3)];
    return palette;
  }

  // lzw writes the pixels as the variable-length LZW a GIF holds, in blocks
  // of up to 255 bytes, for a palette of 256 colours (code size 8).
  const LZW = { keys: new Int32Array(1 << 14), codes: new Int32Array(1 << 14) };
  function lzw(indexes, n, out) {
    const { keys, codes } = LZW, CLEAR = 256, END = 257;
    const block = new Uint8Array(255);
    let held = 0, bits = 9, next = 258, acc = 0, have = 0;
    const emit = (code) => {
      acc |= code << have;
      have += bits;
      while (have >= 8) {
        block[held++] = acc & 255;
        acc >>>= 8;
        have -= 8;
        if (held === 255) { out.byte(255); out.put(block, 255); held = 0; }
      }
    };
    out.byte(8);
    keys.fill(-1);
    emit(CLEAR);
    let prefix = indexes[0];
    for (let i = 1; i < n; i++) {
      const c = indexes[i], key = (prefix << 8) | c;
      let h = Math.imul(key, -1640531535) >>> 18;
      while (keys[h] !== -1 && keys[h] !== key) h = (h + 1) & 16383;
      if (keys[h] === key) { prefix = codes[h]; continue; }
      emit(prefix);
      if (next > (1 << bits) - 1 && bits < 12) bits++;
      if (next < 4096) {
        keys[h] = key;
        codes[h] = next++;
      } else {
        emit(CLEAR);
        keys.fill(-1);
        bits = 9;
        next = 258;
      }
      prefix = c;
    }
    emit(prefix);
    if (next > (1 << bits) - 1 && bits < 12) bits++;
    emit(END);
    if (have > 0) block[held++] = acc & 255;
    if (held) { out.byte(held); out.put(block, held); }
    out.byte(0);
  }

  // gifHead is what begins an animated GIF of w by h: the screen, and the
  // Netscape extension that has it loop for ever.
  function gifHead(w, h) {
    const o = new Bytes();
    o.text('GIF89a');
    o.word(w); o.word(h);
    o.byte(0x70); o.byte(0); o.byte(0); // no global colours: each frame has its own
    o.byte(0x21); o.byte(0xff); o.byte(11); o.text('NETSCAPE2.0'); o.byte(3); o.byte(1); o.word(0); o.byte(0);
    return o.done();
  }

  // gifFrame is one frame of w by h from its pixels: its delay in
  // hundredths of a second, its own palette, and its pixels in LZW.
  function gifFrame(rgba, w, h, delay) {
    const indexes = new Uint8Array(w * h), palette = quantize(rgba, w * h, indexes), o = new Bytes();
    o.byte(0x21); o.byte(0xf9); o.byte(4); o.byte(0x04); o.word(delay); o.byte(0); o.byte(0); // kept, and the next drawn over it
    o.byte(0x2c); o.word(0); o.word(0); o.word(w); o.word(h); o.byte(0x87);
    o.put(palette, 768);
    lzw(indexes, w * h, o);
    return o.done();
  }

  // exportGif draws the frames of the film at GIF.fps with the same
  // renderer as the preview and the MP4 (drawFrame: transforms, texts,
  // captions, speeds, freeze frames and transitions), scaled to GIF.maxWidth
  // at most, and writes them as a looping GIF.
  async function exportGif(job) {
    const { plan, id, signal, progress } = job;
    if (plan.durationUs > GIF.maxSeconds * US) throw new Refusal(gifTooLong());
    const W = plan.width, H = plan.height, [gw, gh] = gifSize(W, H);
    const count = Math.max(1, Math.ceil((plan.durationUs / US) * GIF.fps));
    $('export-codec').textContent = 'GIF · ' + gw + ' × ' + gh + ' · ' + GIF.fps + ' fps';
    const canvas = Object.assign(document.createElement('canvas'), { width: gw, height: gh });
    const ctx = canvas.getContext('2d', { willReadFrequently: true });
    const feed = feeder(signal);
    job.closers.push(feed.close);
    const parts = [gifHead(gw, gh)];
    let breath = performance.now();
    job.framesBegan();
    progress(t('Drawing the frames…'), 0);
    for (let i = 0; i < count; i++) {
      if (signal.aborted) throw cancelled();
      const f = go('exportCompose', id, Math.round(((i + 0.5) * US) / GIF.fps));
      const shown = await feed.show(f, i);
      if (signal.aborted) throw cancelled();
      ctx.setTransform(gw / W, 0, 0, gh / H, 0, 0);
      drawFrame(ctx, W, H, f, (layer) => shown.get(layer) || null, false);
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      parts.push(gifFrame(ctx.getImageData(0, 0, gw, gh).data, gw, gh, Math.round(100 / GIF.fps)));
      if (performance.now() - breath > 40) {
        progress(t('Drawing the frames…'), (i + 1) / count);
        await breathe();
        breath = performance.now();
      }
    }
    parts.push(new Uint8Array([0x3b]));
    const file = new Blob(parts, { type: 'image/gif' });
    save('ssve-export.gif', file);
    return t('Exported {0} ({1}).', 'ssve-export.gif', megabytes(file.size));
  }

  /* ---------- snapshot ---------- */

  // stamped writes a time of the film, in microseconds, for a file name:
  // minutes, seconds and tenths, as 00m12.4s.
  const stamped = (us) => {
    const tenths = Math.floor(Math.max(0, us) / 100000);
    return String(Math.floor(tenths / 600)).padStart(2, '0') + 'm' + String(Math.floor((tenths % 600) / 10)).padStart(2, '0') + '.' + (tenths % 10) + 's';
  };

  let snapping = false;

  // snapshot is called by the editor when the user asks to keep the frame
  // under the playhead. It answers why it cannot, or nothing, and saves the
  // frame as a PNG: the picture the preview shows, drawn again at the full
  // size of the film, with the pictures of its files brought to that time.
  SSVE.snapshot = entry(() => {
    if (exporting) return t('An export is already running.');
    if (blank()) return t('Nothing to snapshot yet: add a clip first.');
    if (!snapping) later(() => takeSnapshot(picture));
    return '';
  });

  async function takeSnapshot(shot) {
    snapping = true;
    const feed = feeder(new AbortController().signal);
    let outcome = '';
    try {
      const W = shot.width, H = shot.height;
      const canvas = Object.assign(document.createElement('canvas'), { width: W, height: H });
      const ctx = canvas.getContext('2d');
      const shown = await feed.show(shot.frame, 0);
      drawFrame(ctx, W, H, shot.frame, (layer) => shown.get(layer) || null, false);
      const blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/png'));
      if (!blob) throw new Error(t('the browser could not make the picture'));
      const name = 'ssve-frame-' + stamped(shot.frame.t) + '.png';
      save(name, blob);
      outcome = t('Exported {0} ({1}).', name, megabytes(blob.size));
    } catch (e) {
      outcome = t('Export failed: {0}.', reason(e).replace(/[.\s]+$/, ''));
    } finally {
      feed.close();
      snapping = false;
      say(outcome);
    }
  }

  /* ---------- auto-caption ---------- */

  // Auto-caption hears the speech of the film and captions it, on this
  // device: the sound is mixed here (as the export mixes it, but at 16 kHz
  // and in mono), a worker (asr-worker.js) runs the recognizer (tinyasr, in
  // WebAssembly) on it, and the words it hears go to the editor, which makes
  // the captions. The language packs are not part of the site. Only when
  // the user asks, one is downloaded from the address in the list of packs
  // (asr/models.json), checked against the sum the list gives, and kept in a
  // database of its own (ssve-models) for the next time. Nothing of the
  // film leaves the device.
  //
  // "Auto-detect" asks the language of the speech first: a small language
  // detector (tinylid) hears the first 30 seconds of speech of the film, as a
  // voice detector picks it out of the sound, and the language it is sure of
  // is the one whose pack captions the film. The sound is decoded once for
  // both. A language it is unsure of, or one this site has no pack for, is
  // refused before anything is downloaded.
  const ASR_DB = 'ssve-models', ASR_STORE = 'packs';
  const ASR_RATE = 16000; // the rate the recognizer hears at, in hertz
  const ASR_SLICE = 5 * ASR_RATE; // samples of sound mixed and handed over at a time
  const ASR_MINUTES = 60; // a film longer than this is not captioned
  const ASR_LANG = 'ssve-asr-lang'; // where the page keeps the language last chosen
  const ASR_VAD = 'silero-vad'; // the name of the voice detector among the kept files
  const ASR_LID = 'tinylid'; // and of the language detector
  const ASR_ZH = 'ssve-asr-zh'; // where it keeps the script of Chinese last chosen
  const ASR_AUTO = 'auto'; // the choice that has the language detected
  const ASR_HEARD = 30; // seconds of speech the language detector is given, at most
  const asr = { manifest: null, db: null, mem: new Map(), abort: null, worker: null, policy: null, status: null };

  // asrUnsupported says what a browser lacks for Auto-caption, or nothing.
  function asrUnsupported() {
    const ok = typeof WebAssembly === 'object' && typeof Worker === 'function' && typeof DecompressionStream === 'function' &&
      typeof indexedDB !== 'undefined' && !!(window.crypto && crypto.subtle) && typeof OfflineAudioContext === 'function';
    return ok ? '' : t('Auto-caption needs a newer browser: it uses WebAssembly, workers and local storage.');
  }

  // The kept files: {id, langs, bytes, sha256, source, at, blob}, by id.
  function asrDB() {
    if (!asr.db) {
      asr.db = new Promise((resolve, reject) => {
        const req = indexedDB.open(ASR_DB, 1);
        req.onupgradeneeded = () => req.result.createObjectStore(ASR_STORE, { keyPath: 'id' });
        req.onsuccess = () => { req.result.onversionchange = () => req.result.close(); resolve(req.result); };
        req.onerror = () => { asr.db = null; reject(req.error); };
      });
    }
    return asr.db;
  }

  async function asrStore(mode, use) {
    const db = await asrDB();
    return new Promise((resolve, reject) => {
      const tx = db.transaction(ASR_STORE, mode);
      const req = use(tx.objectStore(ASR_STORE));
      tx.oncomplete = () => resolve(req ? req.result : undefined);
      tx.onerror = tx.onabort = () => reject(tx.error);
    });
  }

  // Where the browser keeps nothing (a private window), the files are held
  // until the page is closed.
  async function asrKeep(rec) {
    try { await asrStore('readwrite', (s) => s.put(rec)); asr.mem.delete(rec.id); } catch (e) { asr.mem.set(rec.id, rec); }
  }

  async function asrRecords() {
    let list = [];
    try { list = (await asrStore('readonly', (s) => s.getAll())) || []; } catch (e) { /* none kept */ }
    return list.concat(Array.from(asr.mem.values()));
  }

  async function asrForget() {
    asr.mem.clear();
    try { await asrStore('readwrite', (s) => s.clear()); } catch (e) { /* nothing was kept */ }
  }

  async function asrManifest() {
    if (!asr.manifest) {
      const res = await fetch(TAG.asrModels, { credentials: 'omit' });
      if (!res.ok) throw new Error(res.status + ' ' + res.statusText);
      asr.manifest = await res.json();
    }
    return asr.manifest;
  }

  // asrStatus is what the device holds for a language: the pack of the list
  // that has it, the file kept for it (downloaded, or given by the user),
  // the name the recognizer knows the language by, and the voice detector.
  async function asrStatus(lang) {
    let man = null, failure = '';
    try { man = await asrManifest(); } catch (e) { failure = reason(e); }
    const recs = await asrRecords();
    const pack = (man && man.packs.find((p) => p.langs.includes(lang))) || null;
    let have = (pack && recs.find((r) => r.id === pack.id)) || null;
    let code = lang;
    if (!have) {
      for (const r of recs) {
        const c = r.source === 'file' && r.id !== ASR_VAD && r.id !== ASR_LID ? (r.langs || []).find((x) => x.toLowerCase() === lang.toLowerCase()) : '';
        if (c) { have = r; code = c; break; }
      }
    }
    return { man, failure, pack, have, code, vad: recs.find((r) => r.id === ASR_VAD) || null, lid: recs.find((r) => r.id === ASR_LID) || null, any: recs.length > 0 };
  }

  const asrRecord = async (id) => (await asrRecords()).find((r) => r.id === id) || null;

  // The policy that lets the page start the one worker it ships: a page that
  // requires trusted types may not start a script from a plain string.
  function asrWorkerURL() {
    const url = TAG.asrWorker;
    if (!url) throw new Error('the speech worker is not part of this page');
    if (!window.trustedTypes || !trustedTypes.createPolicy) return url;
    if (!asr.policy) {
      asr.policy = trustedTypes.createPolicy('ssve-asr', {
        createScriptURL: (u) => { if (u !== url) throw new TypeError('not the speech worker'); return u; },
      });
    }
    return asr.policy.createScriptURL(url);
  }

  function asrKill() {
    if (asr.worker) asr.worker.terminate();
    asr.worker = null;
  }

  // asrCall sends a worker one request and waits for its one answer.
  function asrCall(w, msg, signal, transfer) {
    return new Promise((resolve, reject) => {
      const end = (fn, v) => { w.onmessage = w.onerror = null; signal.removeEventListener('abort', stop); fn(v); };
      const stop = () => { w.terminate(); end(reject, cancelled()); };
      if (signal.aborted) { stop(); return; }
      signal.addEventListener('abort', stop);
      w.onmessage = (ev) => {
        const m = ev.data || {};
        if (m.type === 'error') end(reject, new Error(String(m.message || 'the speech recognizer failed')));
        else end(resolve, m);
      };
      w.onerror = (ev) => end(reject, new Error((ev && ev.message) || 'the speech recognizer could not start'));
      w.postMessage(msg, transfer || []);
    });
  }

  // asrSpawn starts a worker and the recognizer in it.
  async function asrSpawn(signal) {
    asrKill();
    const w = new Worker(asrWorkerURL());
    asr.worker = w;
    const ready = await asrCall(w, { type: 'init', wasm: TAG.asrWasm }, signal);
    const man = await asrManifest();
    if (ready.type !== 'ready' || ready.version !== man.version) throw new Error('the speech recognizer is not the version of the models');
    return w;
  }

  // asrFetch downloads a file of the list: from the first of its addresses
  // that answers, in one piece or the parts it is in, with no cookies and no
  // referrer. It answers what it got, all of it, as a Blob.
  async function asrFetch(file, signal, onBytes) {
    let failure = null;
    for (const src of file.urls) {
      const chunks = [];
      let got = 0;
      try {
        for (const name of src.parts || [src.file]) {
          const res = await fetch(src.base + name, { credentials: 'omit', referrerPolicy: 'no-referrer', signal });
          if (!res.ok || !res.body) throw new Error(res.status + ' ' + res.statusText);
          const reader = res.body.getReader();
          for (;;) {
            const { done, value } = await reader.read();
            if (done) break;
            chunks.push(value);
            got += value.length;
            onBytes(got);
          }
        }
        if (got !== file.bytes) throw new Error(t('The download does not match the published file, so it was not kept.'));
        return new Blob(chunks, { type: 'application/octet-stream' });
      } catch (e) {
        if (signal.aborted) throw e;
        failure = e;
      }
    }
    throw failure || new Error('no address');
  }

  async function asrSum(blob) {
    const sum = new Uint8Array(await crypto.subtle.digest('SHA-256', await blob.arrayBuffer()));
    return Array.from(sum, (b) => b.toString(16).padStart(2, '0')).join('');
  }

  // asrSources decodes the sound of the film at the rate of the recognizer,
  // in mono. A file without sound is not an error: its source is null.
  async function asrSources(plan, signal) {
    let bytes = 0;
    for (const id of new Set(plan.audio.map((c) => c.assetId))) {
      const m = media.get(bound.get(id));
      if (m) bytes += m.file.size + m.seconds * ASR_RATE * 8;
    }
    if (bytes > SOUND_BUDGET) throw new Error(t('its sound is too long to mix in memory'));
    const decoder = new OfflineAudioContext(1, 1, ASR_RATE);
    const sources = new Map();
    for (const clip of plan.audio) {
      if (signal.aborted) throw cancelled();
      if (sources.has(clip.assetId)) continue;
      const m = media.get(bound.get(clip.assetId));
      let mono = null;
      try {
        if (m) {
          const buffer = await decoder.decodeAudioData(await m.file.arrayBuffer());
          const n = buffer.numberOfChannels;
          mono = buffer.getChannelData(0);
          if (n > 1) {
            mono = new Float32Array(buffer.length);
            for (let c = 0; c < n; c++) {
              const d = buffer.getChannelData(c);
              for (let i = 0; i < d.length; i++) mono[i] += d[i] / n;
            }
          }
        }
      } catch (e) { /* no sound in it */ }
      sources.set(clip.assetId, mono);
    }
    return sources;
  }

  // asrMix mixes n samples of the film's sound from sample `from`, in mono,
  // as mixSlice mixes the export's: each clip at its place, speed, gain and fades.
  function asrMix(plan, sources, from, n) {
    const out = new Float32Array(n);
    for (const clip of plan.audio) {
      const src = sources.get(clip.assetId);
      if (!src) continue;
      const spd = clip.speed > 0 ? clip.speed : 1;
      const cStart = Math.round((clip.start * ASR_RATE) / US);
      const cEnd = Math.round(((clip.start + clip.duration) * ASR_RATE) / US);
      const i0 = Math.max(from, cStart), i1 = Math.min(from + n, cEnd);
      const inPos = (clip.in * ASR_RATE) / US;
      const dSec = clip.duration / US, fiSec = clip.fadeIn / US, foSec = clip.fadeOut / US;
      for (let sample = i0; sample < i1; sample++) {
        const dt = sample - cStart;
        const pos = inPos + dt * spd;
        const idx = Math.floor(pos);
        if (idx < 0 || idx >= src.length) continue;
        const next = idx + 1 < src.length ? idx + 1 : idx;
        const s = src[idx] + (src[next] - src[idx]) * (pos - idx);
        const u = dt / ASR_RATE;
        let a = 1;
        if (fiSec > 0 && u < fiSec) a = u / fiSec;
        if (foSec > 0 && dSec - u < foSec) a = Math.min(a, (dSec - u) / foSec);
        out[sample - from] += s * clip.gain * (a < 1 ? ease(a) : 1);
      }
    }
    for (let i = 0; i < n; i++) out[i] = Math.max(-1, Math.min(1, out[i]));
    return out;
  }

  // The dialog has two steps, as the export's: the choices, then the work.
  function asrStep(name) {
    $('asr-options').hidden = name !== 'options';
    $('asr-run').hidden = name !== 'run';
  }

  function asrProgress(text, done) {
    $('asr-step').textContent = text;
    $('asr-percent').textContent = done === undefined ? '' : Math.round(100 * done) + '%';
    const bar = $('asr-progress');
    if (done === undefined) bar.removeAttribute('value'); else bar.value = done;
  }

  function asrMessage(text, isError) {
    const m = $('asr-message');
    m.textContent = text || '';
    if (isError) m.dataset.kind = 'error'; else delete m.dataset.kind;
  }

  // asrRefresh shows what the device holds for the language chosen: for
  // Auto-detect, the language detector, which is all it needs before the run.
  async function asrRefresh() {
    const dialog = $('asr-dialog'), sel = $('asr-lang');
    const lang = sel.value, auto = lang === ASR_AUTO;
    $('asr-copy').hidden = auto;
    $('asr-copy-auto').hidden = !auto;
    const st = await asrStatus(lang);
    if (!dialog.open || lang !== sel.value) return;
    asr.status = st;
    const main = auto ? st.lid : st.have;
    const available = auto ? !!(main || (st.man && st.man.lid)) : !!(st.pack || st.have);
    const ready = !!(main && st.vad);
    const badge = $('asr-badge');
    badge.dataset.state = ready ? 'ready' : available ? 'none' : 'off';
    badge.textContent = ready ? t('Ready on this device') : available ? t('Not downloaded') : t('Not available yet');
    if (!available && st.failure) asrMessage(t('Download failed: {0}.', st.failure), true);
    const own = auto ? (!st.lid && st.man && st.man.lid ? st.man.lid.bytes : 0) : (st.pack && !st.have ? st.pack.bytes : 0);
    const need = own + (!st.vad && st.man ? st.man.vad.bytes : 0);
    $('asr-size').textContent = ready ? megabytes(main.bytes) : available && need ? megabytes(need) : '';
    $('asr-download').disabled = ready || !st.man || !available;
    $('asr-start').disabled = !ready;
    $('asr-delete').disabled = !st.any;
  }

  // asrTask runs one job of the dialog (a download, a load, the recognition)
  // in its second step, where Cancel and Escape stop it. The job answers what
  // to say when it is done, and the dialog goes back to the choices.
  async function asrTask(text, job, failed) {
    if (asr.abort) return false;
    const abort = new AbortController();
    asr.abort = abort;
    const dialog = $('asr-dialog');
    asrStep('run');
    asrProgress(text);
    $('asr-run').focus();
    let done = false;
    try {
      const said = await job(abort.signal);
      asrMessage(said, false);
      done = true;
    } catch (e) {
      asrMessage(abort.signal.aborted ? t('Auto-captioning cancelled.') : e instanceof Refusal ? e.message : failed(reason(e).replace(/[.\s]+$/, '')), true);
    } finally {
      asr.abort = null;
      asrKill();
      if (dialog.open) { asrStep('options'); asrRefresh(); }
    }
    return done;
  }

  const asrDownloadFailed = (why) => t('Download failed: {0}.', why);
  const asrRecognitionFailed = (why) => t('Recognition failed: {0}.', why);

  // asrGet downloads files of the list and keeps each one only once it is
  // the published file: the bytes are counted as they come, and the sum
  // checked before anything is written. It answers the records it kept.
  async function asrGet(need, signal, label) {
    const total = need.reduce((n, x) => n + x.file.bytes, 0);
    const kept = [];
    let before = 0;
    asrProgress(label, 0);
    for (const item of need) {
      const blob = await asrFetch(item.file, signal, (got) => asrProgress(label, (before + got) / total));
      asrProgress(t('Checking the download…'));
      if ((await asrSum(blob)) !== item.file.sha256) throw new Refusal(t('The download does not match the published file, so it was not kept.'));
      if (signal.aborted) throw cancelled();
      const rec = { id: item.id, langs: item.langs, bytes: item.file.bytes, sha256: item.file.sha256, source: 'download', at: Date.now(), blob };
      await asrKeep(rec);
      kept.push(rec);
      before += item.file.bytes;
    }
    return kept;
  }

  // asrDownload fetches what the language chosen needs: its pack, or for
  // Auto-detect the language detector, and the voice detector with either.
  function asrDownload() {
    const st = asr.status;
    if (!st || !st.man) return;
    const need = [];
    if ($('asr-lang').value === ASR_AUTO) {
      if (!st.lid) need.push({ id: ASR_LID, file: st.man.lid, langs: [] });
    } else if (st.pack && !st.have) need.push({ id: st.pack.id, file: st.pack, langs: st.pack.langs });
    if (!st.vad) need.push({ id: ASR_VAD, file: st.man.vad, langs: [] });
    asrTask(t('Downloading the speech model…'), async (signal) => {
      await asrGet(need, signal, t('Downloading the speech model…'));
      return '';
    }, asrDownloadFailed);
  }

  // asrLoadFiles takes a speech model the user has as a file (a pack, as
  // .tzf.gz or .tzf, the voice detector, silero_vad.onnx.gz, or the language
  // detector, tinylid.bin.gz), checks that the recognizer can load it, and
  // keeps it.
  function asrLoadFiles(files) {
    const list = Array.from(files);
    const vadFile = list.find((f) => /silero|\.onnx/i.test(f.name));
    const lidFile = list.find((f) => f !== vadFile && /tinylid|\.bin(\.gz)?$/i.test(f.name));
    const packFile = list.find((f) => f !== vadFile && f !== lidFile);
    asrTask(t('Loading the speech model…'), async (signal) => {
      const refused = () => new Refusal(t('This file is not a speech model this version can load.'));
      if (list.some((f) => f.size > 256 * MIB) || !(packFile || vadFile || lidFile)) throw refused();
      if (lidFile) {
        const w = await asrSpawn(signal);
        const a = await lidFile.arrayBuffer();
        try { await asrCall(w, { type: 'lid-load', lid: a }, signal, [a]); } catch (e) { throw signal.aborted ? e : refused(); }
        await asrKeep({ id: ASR_LID, langs: [], bytes: lidFile.size, sha256: '', source: 'file', at: Date.now(), blob: lidFile });
      }
      if (packFile) {
        const vad = vadFile || ((await asrRecord(ASR_VAD)) || {}).blob;
        if (!vad) throw new Refusal(t('The voice detector is missing: choose its file (silero_vad.onnx.gz) together with the model.'));
        const w = await asrSpawn(signal);
        const [a, b] = [await packFile.arrayBuffer(), await vad.arrayBuffer()];
        let loaded;
        try { loaded = await asrCall(w, { type: 'model', pack: a, vad: b }, signal, [a, b]); } catch (e) { throw signal.aborted ? e : refused(); }
        await asrKeep({ id: 'file:' + packFile.name.slice(0, 80), langs: loaded.langs || [], bytes: packFile.size, sha256: '', source: 'file', at: Date.now(), blob: packFile });
      }
      if (vadFile) await asrKeep({ id: ASR_VAD, langs: [], bytes: vadFile.size, sha256: '', source: 'file', at: Date.now(), blob: vadFile });
      return lidFile && !packFile ? t('Language detector loaded from the file.') : t('Speech model loaded from the file.');
    }, asrRecognitionFailed);
  }

  // asrLangName is the name of a language in the language of the page, or its
  // code where the browser does not know it.
  function asrLangName(code) {
    try { return new Intl.DisplayNames([L.lang], { type: 'language' }).of(code) || code; } catch (e) { return code; }
  }

  // asrChinese is the script of the Chinese the detector heard, which the
  // sound cannot tell: the one the page is in, else the one last chosen for
  // captions, else the one of the browser's languages, else Simplified.
  function asrChinese() {
    const script = (v) => (v === 'zh-Hans' || v === 'zh-Hant' ? v : '');
    let saved = '';
    try { saved = localStorage.getItem(ASR_ZH) || ''; } catch (e) { /* storage is closed to this page */ }
    const tags = Array.isArray(navigator.languages) && navigator.languages.length ? navigator.languages : [navigator.language];
    const chinese = tags.map((tag) => String(tag || '').toLowerCase().split(/[-_]/)).find((part) => part[0] === 'zh');
    const asked = chinese ? (['hant', 'tw', 'hk', 'mo'].some((p) => chinese.includes(p)) ? 'zh-Hant' : 'zh-Hans') : '';
    return script(L.lang) || script(saved) || asked || 'zh-Hans';
  }

  // asrDetect hears the film with the language detector, in the worker it is
  // given: the sound is mixed a slice at a time, and the voice detector keeps
  // only the speech, until there are ASR_HEARD seconds of it or the film ends.
  // It answers the language to caption in, the way the pack for it is on the
  // device or in the list, and how sure the detector was; or refuses, before
  // anything is downloaded.
  async function asrDetect(w, plan, sources, st, signal) {
    const [model, vad] = [await st.lid.blob.arrayBuffer(), await st.vad.blob.arrayBuffer()];
    await asrCall(w, { type: 'lid-load', lid: model, vad }, signal, [model, vad]);
    asrProgress(t('Detecting the language…'), 0);
    const total = Math.ceil((plan.durationUs * ASR_RATE) / US);
    let peak = 0, speech = 0;
    for (let from = 0; from < total && speech < ASR_HEARD; from += ASR_SLICE) {
      if (signal.aborted) throw cancelled();
      const n = Math.min(ASR_SLICE, total - from);
      const pcm = asrMix(plan, sources, from, n);
      let loud = 0;
      for (let i = 0; i < n; i++) loud = Math.max(loud, Math.abs(pcm[i]));
      peak = Math.max(peak, loud);
      if (loud >= QUIET) speech = (await asrCall(w, { type: 'lid-push', pcm: pcm.buffer }, signal, [pcm.buffer])).seconds;
      asrProgress(t('Detecting the language…'), Math.max(speech / ASR_HEARD, (from + n) / total));
    }
    const heard = await asrCall(w, { type: 'lid-finish' }, signal);
    const best = (heard.top && heard.top[0]) || { lang: 'other', p: 0 };
    const percent = Math.round(100 * best.p);
    if (peak < QUIET || !(heard.speechSeconds >= 0.5)) throw new Refusal(t('No speech was found to detect a language.'));
    // The detector is surer the more it heard, and is believed less when it heard little.
    const sure = heard.speechSeconds >= 5 ? 0.6 : heard.speechSeconds >= 2 ? 0.75 : 0.85;
    if (best.lang === 'other' || best.p < sure) {
      throw new Refusal(best.lang !== 'other' && best.p >= 0.35
        ? t('Could not reliably detect the language (best guess: {0}, {1}%). Choose a language manually.', asrLangName(best.lang), percent)
        : t('Could not detect the language of the speech. Choose a language manually.'));
    }
    const tag = best.lang === 'zh' ? asrChinese() : best.lang;
    const found = await asrStatus(tag);
    const name = asrLangName(tag);
    if (!found.pack && !found.have) throw new Refusal(t('Detected {0} ({1}%), which does not have an Auto-caption pack yet. Choose a language manually.', name, percent));
    asrProgress(t('Detected {0} ({1}%)', name, percent));
    return { tag, found, name, percent };
  }

  // asrRun hears the film: the sound is mixed a slice at a time and handed to
  // the recognizer, and the words come back for the editor to caption. With
  // Auto-detect the language is found first, and the pack for it downloaded
  // if the device does not hold it yet, all in the one run.
  function asrRun() {
    const st = asr.status, auto = $('asr-lang').value === ASR_AUTO;
    if (!st || !st.vad || !(auto ? st.lid : st.have)) return;
    asrTask(t('Preparing the sound…'), async (signal) => {
      const noSound = () => new Refusal(t('There is no sound to caption: the timeline has none, or every track with sound is muted.'));
      const plan = go('soundPlan');
      if (!plan.audio.length || plan.durationUs <= 0) throw noSound();
      if (plan.durationUs > ASR_MINUTES * 60 * US) throw new Refusal(t('Auto-caption takes up to {0} minutes of sound: trim the film and try again.', ASR_MINUTES));
      const sources = await asrSources(plan, signal);
      if (!Array.from(sources.values()).some(Boolean)) throw noSound();
      let lang = $('asr-lang').value, code = st.code, have = st.have, w = null, said = [];
      if (auto) {
        asrProgress(t('Loading the language detector…'));
        w = await asrSpawn(signal);
        const found = await asrDetect(w, plan, sources, st, signal);
        ({ tag: lang, found: { code, have } } = found);
        said = [found.name, found.percent];
        if (!have) {
          const pack = found.found.pack;
          const label = t('Detected {0} ({1}%) — Downloading the speech model…', ...said);
          try { [have] = await asrGet([{ id: pack.id, file: pack, langs: pack.langs }], signal, label); } catch (e) {
            throw signal.aborted || e instanceof Refusal ? e : new Refusal(t('Download failed: {0}.', reason(e).replace(/[.\s]+$/, '')));
          }
        }
      }
      asrProgress(auto ? t('Detected {0} ({1}%) — Loading the speech model…', ...said) : t('Loading the speech model…'));
      if (!w) w = await asrSpawn(signal);
      const [pack, vad] = [await have.blob.arrayBuffer(), await st.vad.blob.arrayBuffer()];
      await asrCall(w, { type: 'model', pack, vad }, signal, [pack, vad]);
      const total = Math.ceil((plan.durationUs * ASR_RATE) / US);
      let peak = 0, reply = null;
      for (let from = 0; from < total; from += ASR_SLICE) {
        if (signal.aborted) throw cancelled();
        const n = Math.min(ASR_SLICE, total - from), last = from + n >= total;
        const pcm = asrMix(plan, sources, from, n);
        for (let i = 0; i < n; i++) peak = Math.max(peak, Math.abs(pcm[i]));
        if (last && peak < QUIET) throw noSound();
        reply = await asrCall(w, { type: 'transcribe', lang: code, pcm: pcm.buffer, first: from === 0, last }, signal, [pcm.buffer]);
        asrProgress(auto ? t('Detected {0} ({1}%) — Recognizing speech…', ...said) : t('Recognizing speech…'), (from + n) / total);
      }
      try { go('importWords', JSON.stringify(reply.words), lang); } catch (e) { throw new Refusal(reason(e)); }
      $('asr-dialog').close();
      return '';
    }, asrRecognitionFailed);
  }

  async function asrDelete() {
    if (asr.abort) return;
    asrKill();
    await asrForget();
    asrMessage(t('Downloaded speech models deleted.'), false);
    asrRefresh();
  }

  // SSVE.transcribe is called by the editor when the user asks to auto-caption
  // the film, with the language the editor speaks. It answers why it cannot be
  // done now, or nothing, and opens the dialog.
  // The language is the one the editor speaks, to offer when the user has not
  // chosen one; an agent that names a language (explicit) is given that one.
  SSVE.transcribe = entry((lang, explicit) => {
    const why = exporting ? t('An export is already running.') : asr.abort ? t('Auto-captioning is already running.') : asrUnsupported();
    if (!why) later(() => openAsr(String(lang), explicit === true));
    return why;
  });

  function openAsr(lang, explicit) {
    const dialog = $('asr-dialog'), sel = $('asr-lang');
    if (dialog.open || document.querySelector('dialog[open]')) return;
    let saved = '';
    try { saved = localStorage.getItem(ASR_LANG) || ''; } catch (e) { /* storage is closed to this page */ }
    const has = (v) => Array.from(sel.options).some((o) => o.value === v);
    sel.value = [explicit ? lang : '', saved, ASR_AUTO].find((v) => v && has(v));
    asrMessage('');
    asrStep('options');
    asr.status = null;
    // What the device holds is not known until it is read: nothing can be started.
    $('asr-start').disabled = true;
    $('asr-download').disabled = true;
    dialog.showModal();
    asrRefresh();
  }

  function wireAsr() {
    const dialog = $('asr-dialog'), sel = $('asr-lang'), file = $('asr-file');
    sel.addEventListener('change', () => {
      try {
        localStorage.setItem(ASR_LANG, sel.value);
        if (sel.value.startsWith('zh-')) localStorage.setItem(ASR_ZH, sel.value);
      } catch (e) { /* the choice lasts for this page only */ }
      asrMessage('');
      asrRefresh();
    });
    $('asr-download').addEventListener('click', asrDownload);
    $('asr-start').addEventListener('click', asrRun);
    $('asr-delete').addEventListener('click', asrDelete);
    $('asr-load').addEventListener('click', () => file.click());
    file.addEventListener('change', () => {
      const files = Array.from(file.files || []);
      file.value = '';
      if (files.length) asrLoadFiles(files);
    });
    $('asr-close').addEventListener('click', () => dialog.close());
    const stop = () => { asrProgress(t('Cancelling…'), undefined); if (asr.abort) asr.abort.abort(); };
    $('asr-cancel').addEventListener('click', stop);
    dialog.addEventListener('cancel', (e) => { if (asr.abort) { e.preventDefault(); stop(); } });
    // The work never runs on without the dialog that can cancel it.
    dialog.addEventListener('close', () => {
      if (dialog.open) return;
      if (asr.abort) asr.abort.abort();
      asrKill();
      focusEditor();
    });
  }

  /* ---------- the page ---------- */

  // focusEditor gives the keyboard back to the editor, which listens on a
  // text area of its own inside #mygo.
  function focusEditor() {
    const t = document.querySelector('#mygo textarea');
    if (t) t.focus({ preventScroll: true });
  }

  // openShortcuts shows the list of keys. Asked for with a pointer or from
  // inside the editor, the keyboard goes to the editor when the list closes
  // (back); asked for with the keyboard on the bar, it stays where it was.
  function openShortcuts(back) {
    if (document.querySelector('dialog[open]')) return;
    toEditor = back;
    openedFrom = document.activeElement;
    returnFocus = back ? null : openedFrom;
    $('shortcuts').showModal();
  }

  /* ---------- AI agent access (webmcp.js) ---------- */

  // A browser that lets a page offer tools to an AI agent (WebMCP) is served
  // by webmcp.js, and only when the user turned that on, in this tab. This
  // is the whole of what that script can reach of this one: the tools the
  // editor offers, the answer to one call, a picture of the frame under the
  // playhead, the state of the tasks that wait for a click, and a word when
  // the editor is gone. None of it opens a file, saves, exports or records:
  // an export and an auto-caption are only asked of the user, in their
  // dialogs, and a click there is theirs.
  const AGENT_SIDE = { min: 256, max: 768, def: 512 }; // the longest side of a picture an agent may be shown
  const AGENT_QUALITY = 0.7;
  const dialogOpen = () => {
    const d = document.querySelector('dialog[open]');
    return d ? d.id || 'dialog' : '';
  };

  // agentFrame draws the frame under the playhead on a canvas of its own,
  // as the snapshot does (the preview is not read), no larger than side on
  // its longest, and answers it as a JPEG in base64.
  async function agentFrame(side) {
    if (exporting || snapping) return { error: 'busy' };
    const shot = picture;
    if (!shot || blank()) return { error: 'empty' };
    const long = Math.max(shot.width, shot.height);
    const k = Math.min(1, Math.max(AGENT_SIDE.min, Math.min(AGENT_SIDE.max, Math.round(Number(side) || AGENT_SIDE.def))) / long);
    const W = Math.max(2, Math.round(shot.width * k)), H = Math.max(2, Math.round(shot.height * k));
    snapping = true;
    const feed = feeder(new AbortController().signal);
    try {
      const canvas = Object.assign(document.createElement('canvas'), { width: W, height: H });
      const ctx = canvas.getContext('2d');
      const shown = await feed.show(shot.frame, 0);
      drawFrame(ctx, W, H, shot.frame, (layer) => shown.get(layer) || null, false);
      const blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/jpeg', AGENT_QUALITY));
      if (!blob) return { error: 'encode' };
      const url = await new Promise((resolve, reject) => {
        const r = new FileReader();
        r.onload = () => resolve(String(r.result));
        r.onerror = () => reject(r.error);
        r.readAsDataURL(blob);
      });
      return { mimeType: 'image/jpeg', data: url.slice(url.indexOf(',') + 1), width: W, height: H, atSeconds: shot.frame.t / US };
    } finally {
      feed.close();
      snapping = false;
    }
  }

  // agentTasks says what the tasks that the user starts are doing.
  function agentTasks() {
    const running = (step, percent) => ({ running: true, step: $(step).textContent, percent: $(percent).textContent });
    return {
      export: exporting ? running('export-step', 'export-percent') : { running: false },
      autoCaption: asr.abort ? running('asr-step', 'asr-percent') : { running: false },
      dialog: dialogOpen(),
      message: $('status') ? $('status').textContent : '',
    };
  }

  SSVE.agent = Object.freeze({
    ready: agentReady,
    catalog: () => go('agentCatalog'),
    call: (tool, args) => go('agent', String(tool), String(args)),
    frame: agentFrame,
    tasks: agentTasks,
    dialog: dialogOpen,
    onFatal: (fn) => { agentFatal.push(fn); },
    side: Object.freeze({ ...AGENT_SIDE }),
  });

  // fatal says that the editor is gone, where it cannot be missed.
  function fatal(msg) {
    dead = true;
    for (const fn of agentFatal) { try { fn(); } catch (e) { /* what the agent's script does must not hide this */ } }
    const l = $('loading');
    if (l) l.hidden = true;
    const box = $('fatal');
    if (box) {
      $('fatal-text').textContent = msg;
      box.hidden = false;
      $('fatal-reload').focus();
    }
    showStatus(msg);
  }

  function wire() {
    $('file-input').addEventListener('change', (e) => { const files = Array.from(e.target.files); e.target.value = ''; importFiles(files); });
    $('subtitle-input').addEventListener('change', (e) => { const file = e.target.files[0]; e.target.value = ''; if (file) openSubtitles(file); });
    $('project-input').addEventListener('change', (e) => { const file = e.target.files[0]; e.target.value = ''; if (file) openProject(file); });

    // The buttons of the bar ask the editor, by name. After a click with a
    // pointer the keyboard goes back to the editor, so that Space plays
    // the film and does not press the button again; a button reached with
    // the keyboard keeps it.
    for (const b of document.querySelectorAll('button[data-cmd]')) {
      b.addEventListener('click', (e) => {
        command(b.dataset.cmd);
        if (e.detail > 0) focusEditor();
      });
    }
    // The four shapes of film in the middle of the bar are one click each.
    for (const b of document.querySelectorAll('#ratios button[data-size]')) {
      b.addEventListener('click', (e) => {
        const [w, h] = b.dataset.size.split('x').map(Number);
        try { go('setFormat', w, h); } catch (err) { showStatus(reason(err)); }
        if (e.detail > 0) focusEditor();
      });
    }
    // theme.js changes the look, and lang.js the language; the keyboard
    // goes back as above.
    $('btn-theme').addEventListener('click', (e) => { if (e.detail > 0) focusEditor(); });
    const picker = $('lang');
    if (picker) picker.addEventListener('change', () => focusEditor());
    // A press on the bar that hits no button leaves the keyboard where it
    // is, and a click on the status line gives it back, unless it selected
    // some of the words there.
    $('bar').addEventListener('mousedown', (e) => { if (!e.target.closest('button, a, select')) e.preventDefault(); });
    $('foot').addEventListener('click', (e) => { if (!e.target.closest('a, button') && String(getSelection()) === '') focusEditor(); });

    const restoreBtn = $('recovery-restore'), discardBtn = $('recovery-discard'), clearBtn = $('autosave-clear');
    if (restoreBtn) restoreBtn.addEventListener('click', () => { restoreAutosave(); });
    if (discardBtn) discardBtn.addEventListener('click', (e) => {
      clearAutosave(t('Local autosave discarded.')).then(() => { if (e.detail > 0) focusEditor(); });
    });
    if (clearBtn) clearBtn.addEventListener('click', (e) => {
      clearAutosave(t('Local autosave cleared.')).then(() => { if (e.detail > 0) focusEditor(); });
    });

    const shortcuts = $('shortcuts');
    $('btn-shortcuts').addEventListener('click', (e) => openShortcuts(e.detail > 0));
    $('btn-shortcuts-close').addEventListener('click', () => shortcuts.close());
    shortcuts.addEventListener('close', () => {
      if (shortcuts.open) return;
      const back = toEditor, target = returnFocus, from = openedFrom;
      toEditor = false;
      returnFocus = null;
      openedFrom = null;
      const cur = document.activeElement;
      if (back) {
        if (!cur || cur === document.body || cur === from || shortcuts.contains(cur)) focusEditor();
      } else if (target && target.isConnected && target.focus) {
        if (!cur || cur === document.body || shortcuts.contains(cur)) target.focus({ preventScroll: true });
      }
    });
    $('fatal-reload').addEventListener('click', () => location.reload());
    wireAsr();

    // The export dialog: a choice of format changes the size of the film in
    // the project, and each choice is summed up at once. Escape closes the
    // choices; while the film is made, it cancels that.
    const dialog = $('export-dialog');
    for (const r of document.querySelectorAll('input[name="export-format"]')) {
      r.addEventListener('change', () => {
        const [w, h] = r.value.split('x').map(Number);
        try { go('setFormat', w, h); } catch (e) { showStatus(reason(e)); }
        summarize();
      });
    }
    for (const r of document.querySelectorAll('input[name="export-quality"], input[name="export-kind"]')) r.addEventListener('change', summarize);
    $('export-close').addEventListener('click', () => dialog.close());
    $('export-start').addEventListener('click', runExport);
    $('export-srt').addEventListener('click', () => command('export-srt'));
    $('export-vtt').addEventListener('click', () => command('export-vtt'));
    $('export-cancel').addEventListener('click', () => { if (exporting) exporting(); });
    dialog.addEventListener('cancel', (e) => { if (exporting) { e.preventDefault(); exporting(); } });
    // A browser may close a dialog without asking (a second Escape in a
    // row): an export never runs on without the dialog that can cancel it.
    // The browser tells of a closing a moment after it, with its next
    // frame: by then the dialog may be open again for another film, which
    // is not this closing's to cancel.
    dialog.addEventListener('close', () => {
      if (dialog.open) return;
      if (exporting) exporting();
      focusEditor();
    });

    // The keys the page takes itself. The editor has its own for when the
    // keyboard is inside it; these work from the bar as well.
    addEventListener('keydown', (e) => {
      const inside = e.target instanceof Element && !!e.target.closest('#mygo');
      const modal = !!document.querySelector('dialog[open]');
      if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 's') {
        e.preventDefault(); // the browser would save the page, which is not the project
        if (!inside && !modal && !e.repeat) command('save');
        return;
      }
      if (modal || e.ctrlKey || e.metaKey || e.altKey) return;
      if (e.key === 'F6') {
        // Between the bar and the editor, for who has no pointer to click with.
        e.preventDefault();
        e.stopPropagation();
        const first = document.querySelector('#bar button:not(.sr)');
        if (inside && first) first.focus(); else focusEditor();
      } else if (e.key === '?' && !inside) {
        e.preventDefault();
        openShortcuts(document.activeElement === document.body);
      }
    }, true);

    // Files dropped or pasted anywhere on the page are taken here, before
    // the editor's own canvas sees them: it would read them whole into its
    // memory, and a video does not fit there.
    const files = (dt) => !!dt && Array.from(dt.types || []).includes('Files');
    addEventListener('dragover', (e) => {
      if (!files(e.dataTransfer)) return;
      e.preventDefault();
      e.stopPropagation();
      e.dataTransfer.dropEffect = 'copy';
    }, true);
    addEventListener('drop', (e) => {
      if (!files(e.dataTransfer)) return;
      e.preventDefault();
      e.stopPropagation();
      take(e.dataTransfer.files);
    }, true);
    addEventListener('paste', (e) => {
      const list = e.clipboardData && e.clipboardData.files;
      if (!list || !list.length) return;
      e.preventDefault();
      e.stopPropagation();
      take(list);
    }, true);

    // Leaving the page loses what was not saved, and an export under way.
    addEventListener('beforeunload', (e) => {
      let lose = !!exporting;
      try { lose = lose || go('state').dirty; } catch (err) { /* the editor is not running: nothing it holds can be saved */ }
      if (!lose) return;
      e.preventDefault();
      e.returnValue = '';
    });
    addEventListener('pagehide', () => { if (autosaveDirty) flushAutosave(); });
    document.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'hidden' && autosaveDirty) flushAutosave();
    });
    renderAutosaveUI();

    addEventListener('resize', place);
    if (typeof ResizeObserver !== 'undefined') new ResizeObserver(place).observe($('mygo'));
    const why = cannotExport();
    if (why) showStatus(why);
  }

  // boot starts the editor: one download of the program, compiled as it
  // arrives where the server names its type, and run until the page goes.
  async function boot() {
    wire();
    pendingDone = takePending().then((files) => {
      if (files.length) importFiles(files);
      return files.length;
    });
    try {
      if (typeof WebAssembly !== 'object' || typeof Go !== 'function') throw new Error(t('this browser does not run WebAssembly'));
      const program = new Go();
      const res = await fetch(WASM);
      if (!res.ok) throw new Error(t('the download answered {0}', res.status));
      const streamed = typeof WebAssembly.instantiateStreaming === 'function' && (res.headers.get('Content-Type') || '').startsWith('application/wasm');
      const { instance } = streamed
        ? await WebAssembly.instantiateStreaming(res, program.importObject)
        : await WebAssembly.instantiate(await res.arrayBuffer(), program.importObject);
      const l = $('loading');
      if (l) {
        l.removeAttribute('data-t'); // from here on this script says what the notice says
        l.textContent = t('Starting the editor…');
      }
      await program.run(instance);
      // The program runs for as long as the page: it has ended only if it crashed.
      fatal(t('The editor stopped unexpectedly. Reload the page to start it again; what was not saved is lost.'));
    } catch (e) {
      fatal(t('The editor could not start: {0}. Reload the page to try again.', reason(e)));
    }
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot); else boot();
})();
