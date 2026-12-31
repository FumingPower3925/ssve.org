/* SSVE landing page: hands the files chosen here to the editor and, where
 * it costs the visitor nothing, fetches the editor ahead of the click.
 * A plain script: no build step, no dependencies. */
(() => {
  'use strict';
  const WASM = document.currentScript && document.currentScript.dataset.wasm;
  const $ = (id) => document.getElementById(id);
  const engine = $('engine'), note = $('handoff'), zone = $('drop');
  const HOUR = 3600000;
  const LIMIT = 200 * 1048576; // files above this, together, are not copied between the pages
  // What this script says, it says in the language of the page (lang.js),
  // and says again when the visitor chooses another.
  const L = window.SSVELang;
  const said = new Map(); // element -> what it says, in English
  const tell = (el, msg, state) => {
    if (!el) return;
    said.set(el, msg);
    el.textContent = L ? L.t(msg) : msg;
    if (state) el.dataset.state = state;
  };
  if (L) L.on(() => { for (const [el, msg] of said) el.textContent = L.t(msg); });

  /* ---------- the editor, ahead of time ---------- */

  // The editor is a large download. It is not fetched ahead for a visitor
  // who asked to save data, is on a slow connection, or has a screen the
  // editor is not made for; nor where it could not run.
  const net = navigator.connection;
  const frugal = !WASM || typeof WebAssembly !== 'object' || window.innerWidth < 760 ||
    !!(net && (net.saveData || /(^|-)2g$/.test(net.effectiveType || '')));
  let fetched = false;
  function preload() {
    if (fetched) return;
    fetched = true;
    tell(engine, 'Loading the editor in the background…', 'loading');
    const got = fetch(WASM).then((res) => {
      if (!res.ok) throw new Error('HTTP ' + res.status);
      return res;
    });
    // Compiling it here also leaves the compiled program in the browser's cache.
    const done = WebAssembly.compileStreaming ? WebAssembly.compileStreaming(got) : got.then((res) => res.arrayBuffer());
    done.then(
      () => tell(engine, 'The editor is ready.', 'ready'),
      () => tell(engine, 'The editor loads when you open it.', 'idle'),
    );
  }
  if (frugal) tell(engine, 'The editor loads when you open it.', 'idle');
  else {
    // When the page has nothing else to do, or sooner if the visitor shows
    // where they are going.
    if ('requestIdleCallback' in window) requestIdleCallback(preload, { timeout: 4000 }); else setTimeout(preload, 2000);
    for (const el of [...document.querySelectorAll('a[href="/editor/"]'), zone]) {
      el.addEventListener('pointerenter', (e) => { if (e.pointerType === 'mouse') preload(); });
      el.addEventListener('focusin', preload);
    }
    addEventListener('dragenter', preload);
  }

  /* ---------- files for the editor ---------- */

  // The two pages share nothing but storage: the files wait in IndexedDB,
  // with the time, and the editor takes them from there.
  function pending(use, failed) {
    let rq;
    try { rq = indexedDB.open('ssve', 1); } catch (e) { failed(); return; }
    rq.onupgradeneeded = () => rq.result.createObjectStore('pending');
    rq.onerror = rq.onblocked = failed;
    rq.onsuccess = () => {
      const db = rq.result;
      try {
        const tx = db.transaction('pending', 'readwrite');
        tx.onerror = tx.onabort = () => { db.close(); failed(); };
        use(tx.objectStore('pending'), tx, db);
      } catch (e) {
        db.close();
        failed();
      }
    };
  }

  let stashing = false;
  function stash(files) {
    const list = Array.from(files || []);
    if (stashing || !list.length) return;
    let size = 0;
    for (const f of list) size += f.size;
    if (size > LIMIT) {
      tell(note, 'These files are more than 200 MB together, too much to carry over from this page. Open the editor and add them there.');
      return;
    }
    stashing = true;
    tell(note, 'Opening the editor…');
    pending((store, tx, db) => {
      store.put({ at: Date.now(), files: list }, 'files');
      tx.oncomplete = () => { db.close(); location.href = '/editor/'; };
    }, () => {
      stashing = false;
      tell(note, 'The files could not be carried over from this page. Open the editor and add them there.');
    });
  }

  // Files left by a visit that never reached the editor are dropped after
  // an hour.
  pending((store, tx, db) => {
    const get = store.get('files');
    get.onsuccess = () => { if (get.result && !(Date.now() - get.result.at < HOUR)) store.delete('files'); };
    tx.oncomplete = () => db.close();
  }, () => {});

  $('files').addEventListener('change', (e) => stash(e.target.files));
  // Files are taken wherever on the page they are dropped, so the drop zone
  // lights up for as long as files are dragged over any of it. A drag
  // enters and leaves every element it crosses: it has left the page when
  // it has left as often as it entered.
  const carries = (e) => !!e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files');
  let inside = 0;
  const lit = (on) => { if (!on) inside = 0; zone.classList.toggle('over', on); };
  addEventListener('dragenter', (e) => { if (carries(e)) { inside++; lit(true); } });
  addEventListener('dragleave', (e) => { if (carries(e) && --inside <= 0) lit(false); });
  addEventListener('dragover', (e) => e.preventDefault());
  addEventListener('drop', (e) => { e.preventDefault(); lit(false); stash(e.dataTransfer && e.dataTransfer.files); });
  // A page shown again from the back/forward cache takes files again.
  addEventListener('pageshow', () => { stashing = false; lit(false); });
})();
