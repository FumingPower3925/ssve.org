/* SSVE bridge: connects the MyGo (Go/WebAssembly) editor to the browser.
 * Native file picking and drop, <video>/<audio> preview sync, file download
 * and the WebCodecs export pipeline whose encoded chunks the Go side muxes
 * into an MP4. Plain ES2020, no build step, no dependencies. */
(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const SSVE = (window.SSVE = {});
  const media = new Map(); // key -> {file, url, kind}
  const assetKey = new Map(); // asset id -> key
  const pool = new Map(); // "key|role" -> media element used by the preview
  let queued = []; // imports waiting for the Go side
  let goReady = false;
  let nextKey = 1;
  let last = null; // last preview message
  let dirty = false;
  let rect = null;

  const say = (m) => { const s = $('status'); if (s) s.textContent = m; };
  const kindOf = (f) => (f.type.startsWith('video/') ? 'video' : f.type.startsWith('audio/') ? 'audio' : f.type.startsWith('image/') ? 'image' : '');

  /* ---------- import ---------- */
  function forget(key) {
    const m = media.get(key);
    if (m) URL.revokeObjectURL(m.url);
    media.delete(key);
  }

  // Drop everything tied to the current project's media: blob URLs, the
  // asset-to-file bindings (project asset IDs repeat across projects) and
  // the preview's media elements.
  function resetMedia() {
    for (const el of pool.values()) { if (el.pause) el.pause(); el.removeAttribute('src'); if (el.load) el.load(); }
    pool.clear();
    for (const key of Array.from(media.keys())) forget(key);
    assetKey.clear();
    queued = [];
    last = null;
    const c = cv(); if (c) c.style.display = 'none';
  }

  function probe(file) {
    const kind = kindOf(file);
    const key = 'f' + nextKey++;
    const url = URL.createObjectURL(file);
    return new Promise((resolve, reject) => {
      const done = (o) => { media.set(key, { file, url, kind }); resolve({ key, name: file.name, kind, duration: 0, width: 0, height: 0, ...o }); };
      const fail = () => { URL.revokeObjectURL(url); reject(new Error(file.name)); };
      if (kind === 'image') {
        const im = new Image();
        im.onload = () => done({ width: im.naturalWidth, height: im.naturalHeight });
        im.onerror = fail;
        im.src = url;
      } else if (kind) {
        const el = document.createElement(kind);
        el.preload = 'metadata';
        el.onloadedmetadata = () => done({ duration: Math.round(el.duration * 1000), width: el.videoWidth || 0, height: el.videoHeight || 0 });
        el.onerror = fail;
        el.src = url;
      } else fail();
    });
  }

  async function importFiles(list) {
    const out = [];
    const bad = [];
    for (const f of Array.from(list)) {
      let a = null;
      try {
        a = await probe(f);
        if (a.kind !== 'image' && !(a.duration > 0 && Number.isFinite(a.duration))) throw new Error(f.name);
        out.push(a);
      } catch (e) {
        if (a) forget(a.key); // probed but unusable: do not keep its blob URL
        bad.push(f.name);
      }
    }
    if (bad.length) say('Could not read: ' + bad.join(', '));
    if (!out.length) return;
    if (goReady) SSVEGo.addAssets(JSON.stringify(out)); else queued.push(out);
  }

  SSVE.openFiles = () => $('file-input').click();
  SSVE.bindAsset = (id, key) => assetKey.set(id, key);
  SSVE.loadProjectFile = () => $('project-input').click();
  SSVE.ready = () => {
    goReady = true;
    const l = $('loading'); if (l) l.hidden = true;
    for (const q of queued) SSVEGo.addAssets(JSON.stringify(q));
    queued = [];
  };

  // Files chosen on the landing page wait in IndexedDB.
  function takePending() {
    return new Promise((resolve) => {
      if (!window.indexedDB) return resolve([]);
      const rq = indexedDB.open('ssve', 1);
      rq.onupgradeneeded = () => rq.result.createObjectStore('pending');
      rq.onerror = () => resolve([]);
      rq.onsuccess = () => {
        const db = rq.result;
        const tx = db.transaction('pending', 'readwrite');
        const st = tx.objectStore('pending');
        const g = st.get('files');
        g.onsuccess = () => { st.delete('files'); resolve(g.result || []); };
        g.onerror = () => resolve([]);
        tx.oncomplete = () => db.close();
      };
    });
  }

  /* ---------- download ---------- */
  SSVE.download = (name, mime, bytes) => {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([bytes], { type: mime }));
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 10000);
  };

  /* ---------- preview ---------- */
  const cv = () => $('preview');

  SSVE.setPreviewRect = (x, y, w, h) => { rect = { x, y, w, h }; placePreview(); };
  function placePreview() {
    const c = cv(), host = $('mygo');
    if (!c || !host || !rect) return;
    const b = host.getBoundingClientRect(), r = devicePixelRatio || 1;
    Object.assign(c.style, { left: b.left + rect.x + 'px', top: b.top + rect.y + 'px', width: rect.w + 'px', height: rect.h + 'px', display: 'block' });
    const W = Math.max(1, Math.round(rect.w * r)), H = Math.max(1, Math.round(rect.h * r));
    if (c.width !== W || c.height !== H) { c.width = W; c.height = H; }
    dirty = true;
  }

  function element(key, role) {
    const k = key + '|' + role;
    let el = pool.get(k);
    if (!el) {
      const m = media.get(key);
      if (!m) return null;
      el = m.kind === 'image' ? new Image() : document.createElement(m.kind);
      if (m.kind !== 'image') { el.preload = 'auto'; el.playsInline = true; el.addEventListener('seeked', () => (dirty = true)); }
      el.src = m.url;
      pool.set(k, el);
    }
    return el;
  }

  function drive(el, target, playing, gain) {
    if (!el || el.tagName === 'IMG') return;
    el.muted = !(gain > 0);
    el.volume = Math.max(0, Math.min(1, gain));
    const drift = Math.abs(el.currentTime - target);
    if (playing) {
      if (el.paused || drift > 0.3) { el.currentTime = target; }
      if (el.paused) el.play().catch(() => {});
    } else {
      if (!el.paused) el.pause();
      if (drift > 0.02) el.currentTime = target;
    }
  }

  SSVE.preview = (json) => {
    last = JSON.parse(json);
    const f = last.frame, active = new Set();
    if (f.video) {
      const key = assetKey.get(f.video.assetId);
      const el = element(key, 'v');
      const a = f.audio.find((x) => x.clipId === f.video.clipId);
      if (el) { active.add(key + '|v'); drive(el, f.video.sourceTime / 1000, last.playing, a ? a.gain : 0); }
    }
    for (const a of f.audio) {
      if (f.video && a.clipId === f.video.clipId) continue;
      const key = assetKey.get(a.assetId);
      const el = element(key, a.track);
      if (el) { active.add(key + '|' + a.track); drive(el, a.sourceTime / 1000, last.playing, a.gain); }
    }
    for (const [k, el] of pool) if (!active.has(k) && el.pause && !el.paused) el.pause();
    dirty = true;
  };

  /* Draw one composed frame: black, the video/image contained, then text. */
  function drawFrame(ctx, W, H, f, source) {
    ctx.globalAlpha = 1;
    ctx.fillStyle = '#000';
    ctx.fillRect(0, 0, W, H);
    if (f.video && source) {
      const sw = source.videoWidth || source.naturalWidth, sh = source.videoHeight || source.naturalHeight;
      if (sw && sh) {
        const k = Math.min(W / sw, H / sh);
        ctx.drawImage(source, (W - sw * k) / 2, (H - sh * k) / 2, sw * k, sh * k);
      }
    }
    for (const t of f.texts) {
      ctx.globalAlpha = t.alpha;
      ctx.font = '600 ' + Math.round(t.size * H) + 'px system-ui, sans-serif';
      ctx.textAlign = 'center';
      ctx.textBaseline = 'middle';
      ctx.shadowColor = 'rgba(0,0,0,.7)';
      ctx.shadowBlur = Math.max(2, H * 0.006);
      ctx.fillStyle = t.color;
      ctx.fillText(t.text, t.x * W, t.y * H, W * 0.94);
      ctx.shadowBlur = 0;
    }
    ctx.globalAlpha = 1;
  }

  function tick() {
    if (last && (dirty || last.playing)) {
      const c = cv();
      if (c && rect) {
        const f = last.frame;
        const src = f.video ? pool.get(assetKey.get(f.video.assetId) + '|v') : null;
        drawFrame(c.getContext('2d'), c.width, c.height, f, src);
      }
      dirty = false;
    }
    requestAnimationFrame(tick);
  }

  /* ---------- export (WebCodecs) ---------- */
  SSVE.capabilities = () =>
    typeof VideoEncoder === 'undefined' || typeof VideoFrame === 'undefined'
      ? 'MP4 export needs WebCodecs (recent Chrome, Edge or Safari). You can still edit and save the project.'
      : '';

  // Wait for one of `events` on el, failing on error or after ms: a seek that
  // changes nothing never fires "seeked", and a broken file never loads.
  const waitFor = (el, events, ms, what) => new Promise((resolve, reject) => {
    let timer;
    const done = (fn, v) => { clearTimeout(timer); for (const e of events) el.removeEventListener(e, ok); el.removeEventListener('error', bad); fn(v); };
    const ok = () => done(resolve);
    const bad = () => done(reject, new Error(what + ' failed'));
    timer = setTimeout(() => done(reject, new Error(what + ' timed out')), ms);
    for (const e of events) el.addEventListener(e, ok, { once: true });
    el.addEventListener('error', bad, { once: true });
  });
  const seek = async (el, t) => {
    if (el.tagName === 'IMG') { await el.decode(); return; }
    if (el.readyState < 1) await waitFor(el, ['loadedmetadata'], 15000, 'loading media');
    if (Math.abs(el.currentTime - t) < 0.001 && el.readyState >= 2) return;
    const p = waitFor(el, ['seeked'], 10000, 'seeking');
    el.currentTime = t;
    await p;
  };
  const bytes = (chunk) => { const u = new Uint8Array(chunk.byteLength); chunk.copyTo(u); return u; };
  const bufOf = (d) => (d instanceof ArrayBuffer ? new Uint8Array(d) : new Uint8Array(d.buffer, d.byteOffset, d.byteLength));

  // Constrained Baseline (profile 42, constraint flags e0) has no B-frames, so
  // chunks come out in presentation order and the muxer needs no composition
  // offsets. exportMP4 still verifies that ordering.
  async function pickConfig(W, H, fps) {
    const levels = W * H > 1920 * 1088 ? ['33'] : ['28', '1f'];
    for (const lv of levels) {
      const cfg = { codec: 'avc1.42e0' + lv, width: W, height: H, bitrate: Math.round(W * H * fps * 0.12), framerate: fps, avc: { format: 'avc' }, latencyMode: 'quality' };
      try { if ((await VideoEncoder.isConfigSupported(cfg)).supported) return cfg; } catch (e) { /* try next */ }
    }
    return null;
  }

  async function mixAudio(p, durMs) {
    if (typeof AudioEncoder === 'undefined' || typeof OfflineAudioContext === 'undefined') return null;
    const SR = 48000;
    const ctx = new OfflineAudioContext(2, Math.max(1, Math.ceil((durMs * SR) / 1000)), SR);
    const cache = new Map();
    let any = false;
    const idToKey = (id) => assetKey.get(id);
    for (const tr of p.tracks) {
      if (tr.kind === 'text' || tr.muted || tr.volume <= 0) continue;
      for (const c of tr.clips) {
        const key = idToKey(c.assetId), m = media.get(key);
        if (!m || m.kind === 'image') continue;
        if (!cache.has(key)) cache.set(key, ctx.decodeAudioData(await m.file.arrayBuffer()).catch(() => null));
        const buf = await cache.get(key);
        if (!buf) continue;
        const src = ctx.createBufferSource(), g = ctx.createGain();
        src.buffer = buf; g.gain.value = tr.volume;
        src.connect(g).connect(ctx.destination);
        src.start(c.start / 1000, c.in / 1000, c.duration / 1000);
        any = true;
      }
    }
    return any ? ctx.startRendering() : null;
  }

  async function encodeAudio(buf) {
    const chunks = [];
    let asc = null, failure = null;
    const enc = new AudioEncoder({
      output: (c, meta) => { if (meta && meta.decoderConfig && meta.decoderConfig.description) asc = bufOf(meta.decoderConfig.description).slice(); chunks.push(bytes(c)); },
      error: (e) => { failure = e; },
    });
    try {
      const cfg = { codec: 'mp4a.40.2', sampleRate: 48000, numberOfChannels: 2, bitrate: 128000 };
      if (!(await AudioEncoder.isConfigSupported(cfg)).supported) return null;
      enc.configure(cfg);
      const L = buf.getChannelData(0), R = buf.numberOfChannels > 1 ? buf.getChannelData(1) : L, step = 4096;
      for (let i = 0; i < L.length; i += step) {
        if (failure) throw failure;
        const n = Math.min(step, L.length - i), data = new Float32Array(n * 2);
        data.set(L.subarray(i, i + n), 0); data.set(R.subarray(i, i + n), n);
        const ad = new AudioData({ format: 'f32-planar', sampleRate: 48000, numberOfFrames: n, numberOfChannels: 2, timestamp: (i * 1e6) / 48000, data });
        enc.encode(ad); ad.close();
        while (enc.encodeQueueSize > 8) await new Promise((r) => setTimeout(r, 2));
      }
      await enc.flush();
      if (failure) throw failure;
      return asc && chunks.length ? { chunks, asc } : null;
    } finally {
      if (enc.state !== 'closed') enc.close();
    }
  }

  let exporting = false;
  const MAX_EXPORT_MS = 4 * 3600 * 1000;

  SSVE.exportMP4 = async (projectJSON) => {
    if (exporting) return;
    exporting = true;
    let venc = null;
    const exportEls = new Map();
    try {
      const p = JSON.parse(projectJSON);
      const W = Math.max(2, p.width & ~1), H = Math.max(2, p.height & ~1), fps = p.fps;
      let dur = 0;
      for (const t of p.tracks) for (const c of t.clips) dur = Math.max(dur, c.start + c.duration);
      if (!(dur > 0)) { say('Nothing to export yet.'); return; }
      if (dur > MAX_EXPORT_MS) { say('Export is limited to four hours.'); return; }
      const cfg = await pickConfig(W, H, fps);
      if (!cfg) { say('This browser has no H.264 encoder available for ' + W + 'x' + H + '.'); return; }

      const vchunks = [];
      let avcc = null, failure = null;
      venc = new VideoEncoder({
        output: (c, meta) => {
          if (meta && meta.decoderConfig && meta.decoderConfig.description && !avcc) avcc = bufOf(meta.decoderConfig.description).slice();
          vchunks.push({ data: bytes(c), ts: c.timestamp, key: c.type === 'key' });
        },
        error: (e) => { failure = e; },
      });
      venc.configure(cfg);

      const canvas = typeof OffscreenCanvas !== 'undefined' ? new OffscreenCanvas(W, H) : Object.assign(document.createElement('canvas'), { width: W, height: H });
      const ctx = canvas.getContext('2d');
      const elFor = (key) => {
        if (!exportEls.has(key)) {
          const m = media.get(key);
          const el = m.kind === 'image' ? new Image() : document.createElement('video');
          if (m.kind !== 'image') { el.muted = true; el.preload = 'auto'; }
          el.src = m.url;
          exportEls.set(key, el);
        }
        return exportEls.get(key);
      };
      const total = Math.max(1, Math.round((dur * fps) / 1000));
      for (let i = 0; i < total; i++) {
        if (failure) throw failure;
        const f = JSON.parse(SSVEGo.compose(Math.round((i * 1000) / fps)));
        let src = null;
        if (f.video) {
          const key = assetKey.get(f.video.assetId);
          if (media.has(key)) { src = elFor(key); await seek(src, f.video.sourceTime / 1000); }
        }
        drawFrame(ctx, W, H, f, src);
        const vf = new VideoFrame(canvas, { timestamp: Math.round((i * 1e6) / fps), duration: Math.round(1e6 / fps) });
        venc.encode(vf, { keyFrame: i % (fps * 2) === 0 });
        vf.close();
        while (venc.encodeQueueSize > 6) await new Promise((r) => setTimeout(r, 2));
        if (i % 10 === 0) { say('Exporting video… ' + Math.round((i / total) * 100) + '%'); await new Promise((r) => setTimeout(r, 0)); }
      }
      await venc.flush();
      if (failure) throw failure;
      if (!avcc || !vchunks.length) throw new Error('the encoder produced no data');
      for (let i = 1; i < vchunks.length; i++) {
        if (vchunks[i].ts <= vchunks[i - 1].ts) throw new Error('the encoder reordered frames (B-frames); cannot mux without composition offsets');
      }

      say('Mixing audio…');
      let audio = null, note = '';
      try { const mix = await mixAudio(p, dur); if (mix) audio = await encodeAudio(mix); } catch (e) { audio = null; note = ' (audio skipped: ' + (e && e.message ? e.message : e) + ')'; }

      say('Writing MP4…');
      const err = SSVEGo.muxBegin(W, H, 90000, avcc, 48000, 2, audio ? audio.asc : undefined);
      if (err) throw new Error(err);
      for (let i = 0; i < vchunks.length; i++) {
        const next = i + 1 < vchunks.length ? vchunks[i + 1].ts : vchunks[i].ts + 1e6 / fps;
        const d = Math.max(1, Math.round(((next - vchunks[i].ts) * 90000) / 1e6));
        const e = SSVEGo.muxVideo(vchunks[i].data, d, vchunks[i].key, 0);
        if (e) throw new Error(e);
      }
      if (audio) for (const c of audio.chunks) { const e = SSVEGo.muxAudio(c, 1024); if (e) throw new Error(e); }
      const mp4 = SSVEGo.muxFinish();
      if (!mp4) throw new Error('muxing failed');
      SSVE.download('ssve-export.mp4', 'video/mp4', mp4);
      say('Export complete: ssve-export.mp4 (' + (mp4.length / 1048576).toFixed(1) + ' MB).' + note);
    } catch (e) {
      say('Export failed: ' + (e && e.message ? e.message : e));
    } finally {
      if (venc && venc.state !== 'closed') venc.close();
      for (const el of exportEls.values()) { el.removeAttribute('src'); if (el.load) el.load(); }
      exportEls.clear();
      exporting = false;
    }
  };

  /* ---------- page wiring ---------- */
  function wire() {
    $('file-input').addEventListener('change', (e) => { importFiles(e.target.files); e.target.value = ''; });
    $('project-input').addEventListener('change', async (e) => {
      const f = e.target.files[0]; e.target.value = '';
      if (f && goReady) {
        const err = SSVEGo.loadProject(await f.text());
        if (err) say(err); else resetMedia(); // the new project's asset IDs must not meet the old files
      }
    });
    const bind = (id, fn) => $(id).addEventListener('click', fn);
    bind('btn-open', SSVE.openFiles);
    bind('btn-save', () => { if (goReady) SSVE.download('project.ssve.json', 'application/json', new TextEncoder().encode(SSVEGo.projectJSON())); });
    bind('btn-load', SSVE.loadProjectFile);
    bind('btn-export', () => {
      if (!goReady) return;
      const m = SSVE.capabilities(); if (m) return say(m);
      const json = SSVEGo.projectJSON();
      if (!json || !JSON.parse(json).tracks.some((t) => t.clips.length)) return say('Nothing to export yet.');
      SSVEGo.notify('Exporting…');
      SSVE.exportMP4(json);
    });
    bind('btn-shortcuts', () => $('shortcuts').showModal());
    bind('btn-shortcuts-close', () => $('shortcuts').close());
    const themes = ['', 'light', 'dark'];
    const store = {
      get: () => { try { return localStorage.getItem('ssve-theme') || ''; } catch (e) { return ''; } },
      set: (v) => { try { localStorage.setItem('ssve-theme', v); } catch (e) { /* storage blocked */ } },
    };
    let ti = Math.max(0, themes.indexOf(store.get()));
    const applyTheme = () => {
      const t = themes[ti];
      if (t) document.documentElement.dataset.mygoTheme = t; else delete document.documentElement.dataset.mygoTheme;
      document.documentElement.dataset.theme = t;
      $('btn-theme').textContent = 'Theme: ' + (t || 'auto');
      store.set(t);
    };
    bind('btn-theme', () => { ti = (ti + 1) % themes.length; applyTheme(); });
    applyTheme();

    const over = (e) => { if (e.dataTransfer && Array.from(e.dataTransfer.types).includes('Files')) { e.preventDefault(); e.stopPropagation(); } };
    addEventListener('dragover', over, true);
    addEventListener('drop', (e) => { if (e.dataTransfer && e.dataTransfer.files.length) { over(e); importFiles(e.dataTransfer.files); } }, true);
    addEventListener('resize', placePreview);
    new ResizeObserver(placePreview).observe($('mygo'));
    if (SSVE.capabilities()) say(SSVE.capabilities());
  }

  async function boot() {
    wire();
    requestAnimationFrame(tick);
    takePending().then((files) => files.length && importFiles(files));
    try {
      const go = new Go();
      let inst;
      try { inst = await WebAssembly.instantiateStreaming(fetch('ssve.wasm'), go.importObject); }
      catch (e) { inst = await WebAssembly.instantiate(await (await fetch('ssve.wasm')).arrayBuffer(), go.importObject); }
      const l = $('loading'); if (l) l.textContent = 'Starting…';
      await go.run(inst.instance);
    } catch (e) {
      say('The editor engine failed to start: ' + e);
      const l = $('loading'); if (l) l.textContent = 'The editor engine failed to start.';
    }
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot); else boot();
})();
