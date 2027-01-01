/* SSVE landing page: where it costs the visitor nothing, fetches and
 * compiles the editor ahead of the click so opening it is instant.
 * A plain script: no build step, no dependencies. */
(() => {
  'use strict';
  const WASM = document.currentScript && document.currentScript.dataset.wasm;
  const engine = document.getElementById('engine');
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
    for (const el of document.querySelectorAll('a[href="/editor/"]')) {
      el.addEventListener('pointerenter', (e) => { if (e.pointerType === 'mouse') preload(); });
      el.addEventListener('focusin', preload);
    }
  }
})();
