/* SSVE theme: the look of the site, on every page of it.
 *
 * A page is light or dark as the system asks, unless the visitor chose one
 * with the button #btn-theme. The choice is kept in this browser and holds
 * for the landing page and the editor alike; the editor's own canvas takes
 * it from the same attribute of the page.
 *
 * This script is loaded in the head of a page and is waited for, so that
 * the page is never painted in a look it then leaves. It comes after
 * lang.js, which says the name of the look in the language of the page.
 * A plain script: no build step, no dependencies. */
(() => {
  'use strict';
  const KEY = 'ssve-theme';
  const NAMES = { '': 'Auto', light: 'Light', dark: 'Dark' };
  const ORDER = ['', 'light', 'dark'];
  const root = document.documentElement;
  const L = window.SSVELang;

  const read = () => {
    try {
      const v = localStorage.getItem(KEY);
      return v === 'light' || v === 'dark' ? v : '';
    } catch (e) {
      return ''; // storage is closed to this page: the system decides
    }
  };
  const write = (v) => {
    try { if (v) localStorage.setItem(KEY, v); else localStorage.removeItem(KEY); } catch (e) { /* the choice lasts for this page only */ }
  };

  let theme = read();
  function apply() {
    if (theme) { root.dataset.theme = theme; root.dataset.mygoTheme = theme; } else { delete root.dataset.theme; delete root.dataset.mygoTheme; }
    const name = document.getElementById('theme-name');
    if (name) name.textContent = L ? L.t(NAMES[theme]) : NAMES[theme];
  }
  apply();
  if (L) L.on(apply);

  function wire() {
    apply();
    const button = document.getElementById('btn-theme');
    if (!button) return;
    button.addEventListener('click', () => {
      theme = ORDER[(ORDER.indexOf(theme) + 1) % ORDER.length];
      write(theme);
      apply();
    });
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', wire); else wire();

  // Another tab of the site changed the look: this one follows.
  addEventListener('storage', (e) => {
    if (e.key !== null && e.key !== KEY) return;
    theme = read();
    apply();
  });
})();
