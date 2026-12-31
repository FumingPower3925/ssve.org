/* SSVE launcher: preloads the editor engine and hands chosen files to the editor. */
(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const WASM = '/editor/ssve.wasm';
  const ready = $('engine');

  // Warm the HTTP cache and compile in the background while the visitor browses.
  if ('compileStreaming' in WebAssembly) {
    WebAssembly.compileStreaming(fetch(WASM)).then(
      () => { ready.textContent = 'Editor engine ready'; ready.dataset.state = 'ready'; },
      () => { ready.textContent = 'Editor engine will load when you open the editor'; ready.dataset.state = 'idle'; }
    );
  } else {
    fetch(WASM).then(() => { ready.textContent = 'Editor engine downloaded'; ready.dataset.state = 'ready'; }).catch(() => {});
  }

  let stashing = false;
  function stash(files) {
    if (stashing) return;
    stashing = true;
    const list = Array.from(files).filter((f) => /^(video|audio|image)\//.test(f.type));
    if (!list.length || !window.indexedDB) { location.href = '/editor/'; return; }
    const rq = indexedDB.open('ssve', 1);
    rq.onupgradeneeded = () => rq.result.createObjectStore('pending');
    rq.onerror = () => { location.href = '/editor/'; };
    rq.onsuccess = () => {
      const tx = rq.result.transaction('pending', 'readwrite');
      tx.objectStore('pending').put(list, 'files');
      tx.oncomplete = () => { rq.result.close(); location.href = '/editor/'; };
      tx.onerror = () => { location.href = '/editor/'; };
    };
  }

  const zone = $('drop');
  $('files').addEventListener('change', (e) => stash(e.target.files));
  for (const ev of ['dragenter', 'dragover']) zone.addEventListener(ev, (e) => { e.preventDefault(); zone.classList.add('over'); });
  for (const ev of ['dragleave', 'drop']) zone.addEventListener(ev, () => zone.classList.remove('over'));
  zone.addEventListener('drop', (e) => { e.preventDefault(); e.stopPropagation(); stash(e.dataTransfer.files); });
  addEventListener('dragover', (e) => e.preventDefault());
  addEventListener('drop', (e) => { e.preventDefault(); stash(e.dataTransfer.files); });
})();
