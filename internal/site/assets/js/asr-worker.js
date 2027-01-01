// The speech recognizer of the editor's "Auto-caption": tinyasr, a small
// recognizer compiled to WebAssembly, run here in a worker so that the page
// never waits for it. Nothing here touches the network: the page hands over
// the recognizer (init), the language pack and the voice detector (model)
// and the sound (transcribe), and gets the words back. The library has no
// JavaScript of its own, only a C interface; this file is its glue.
//
// Messages the page sends        Messages it gets back
//   init {wasm}                    ready {version}
//   model {pack, vad}              loaded {langs}
//   transcribe {lang, pcm, first,  chunk {seconds}, then, after the last,
//     last}                          words {words: [{text, start, end}]}
//   free                           freed
// Any failure is error {message}; the worker is meant to be thrown away
// after a run, and a new one made for the next.
'use strict';

const CHUNK = 80000; // five seconds of sound at 16 kHz
const NOW = () => self.performance.now() / 1000;
const TEXT = new TextDecoder();

let api = null; // the exports of tinyasr.wasm
let models = 0; // the pointer of the loaded models
let file = 0; // the pointer of the recognition in progress
let words = []; // what it has said so far

// The exports read the memory afresh: it can move whenever it grows.
const bytes = () => new Uint8Array(api.memory.buffer);

// The text the library answers with: a zero-ended string in its memory, valid
// until the next call.
function cstr(p) {
  if (!p) return '';
  const m = bytes();
  let e = p;
  while (m[e]) e++;
  return TEXT.decode(m.subarray(p, e));
}

// Copies bytes into memory of the library. The caller gives them back.
function put(data) {
  const p = api.tinyasr_alloc(data.length);
  bytes().set(data, p);
  return p;
}

// Sound with a gzip wrapper is unpacked, any other is taken as it is.
async function plain(buffer) {
  const data = new Uint8Array(buffer);
  if (data.length < 2 || data[0] !== 0x1f || data[1] !== 0x8b) return data;
  const stream = new Blob([data]).stream().pipeThrough(new DecompressionStream('gzip'));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

// The reason of a failure, the text the library wrote into the buffer it was given.
function reason(err, fallback) {
  const text = cstr(err).trim();
  return text || fallback;
}

function dropFile() {
  if (file) api.tinyasr_file_free(file);
  file = 0;
  words = [];
}

function dropModels() {
  dropFile();
  if (models) api.tinyasr_free(models);
  models = 0;
}

async function init(msg) {
  const reply = await fetch(msg.wasm, { credentials: 'omit' });
  if (!reply.ok) throw new Error('the speech recognizer did not download (' + reply.status + ')');
  const { instance } = await WebAssembly.instantiate(await reply.arrayBuffer(), { env: { now: NOW } });
  api = instance.exports;
  self.postMessage({ type: 'ready', version: api.tinyasr_version() });
}

async function model(msg) {
  if (!api) throw new Error('the speech recognizer is not started');
  dropModels();
  const pack = await plain(msg.pack);
  const vad = await plain(msg.vad);
  const a = put(pack);
  const v = put(vad);
  const err = api.tinyasr_alloc(512);
  bytes().fill(0, err, err + 512);
  models = api.tinyasr_load(a, pack.length, v, vad.length, err, 512);
  const why = reason(err, 'this is not a speech model this version can load');
  api.tinyasr_dealloc(a, pack.length);
  api.tinyasr_dealloc(v, vad.length);
  api.tinyasr_dealloc(err, 512);
  if (!models) throw new Error(why);
  const langs = [];
  for (let i = 0, n = api.tinyasr_lang_count(models); i < n; i++) langs.push(cstr(api.tinyasr_lang(models, i)));
  self.postMessage({ type: 'loaded', langs });
}

// Takes what the recognizer has ready.
function drain() {
  for (;;) {
    const p = api.tinyasr_file_next(file);
    if (!p) return;
    for (const w of JSON.parse(cstr(p))) {
      if (w && typeof w.text === 'string') words.push({ text: w.text, start: w.start, end: w.end });
    }
  }
}

function transcribe(msg) {
  if (!models) throw new Error('no speech model is loaded');
  if (msg.first) {
    dropFile();
    const lang = put(new TextEncoder().encode(msg.lang + '\0'));
    const err = api.tinyasr_alloc(512);
    bytes().fill(0, err, err + 512);
    file = api.tinyasr_file_new(models, lang, 1, err, 512); // 1: the fastest search
    const why = reason(err, 'this model cannot recognize ' + msg.lang);
    api.tinyasr_dealloc(lang, msg.lang.length + 1);
    api.tinyasr_dealloc(err, 512);
    if (!file) throw new Error(why);
  }
  if (!file) throw new Error('the recognition did not start');
  const pcm = new Float32Array(msg.pcm);
  for (let at = 0; at < pcm.length; at += CHUNK) {
    const part = pcm.subarray(at, Math.min(at + CHUNK, pcm.length));
    const p = api.tinyasr_alloc(part.length * 4);
    new Float32Array(api.memory.buffer, p, part.length).set(part);
    api.tinyasr_file_push(file, p, part.length);
    api.tinyasr_dealloc(p, part.length * 4);
    drain();
  }
  if (!msg.last) {
    self.postMessage({ type: 'chunk', seconds: pcm.length / 16000 });
    return;
  }
  api.tinyasr_file_finish(file);
  drain();
  const said = words;
  dropFile();
  self.postMessage({ type: 'words', words: said });
}

self.onmessage = async (event) => {
  const msg = event.data || {};
  try {
    if (msg.type === 'init') await init(msg);
    else if (msg.type === 'model') await model(msg);
    else if (msg.type === 'transcribe') transcribe(msg);
    else if (msg.type === 'free') {
      if (api) dropModels();
      self.postMessage({ type: 'freed' });
    } else throw new Error('unknown request');
  } catch (e) {
    dropFile();
    self.postMessage({ type: 'error', message: String((e && e.message) || e) });
  }
};
