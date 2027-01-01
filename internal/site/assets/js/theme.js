/* SSVE theme: the look of the site, on every page of it.
 *
 * On first visit (or when no explicit preference is saved), the page follows
 * the OS prefers-color-scheme and tracks OS changes until the visitor clicks
 * #btn-theme, which toggles cleanly between dark and light and saves the
 * choice in localStorage for the landing page and the editor alike.
 *
 * This script is loaded in the head of a page and is waited for, so that
 * the page is never painted in a look it then leaves. It comes after
 * lang.js, which translates the button's aria-label and title.
 * A plain script: no build step, no dependencies. */
(() => {
  'use strict';
  const KEY = 'ssve-theme';
  const root = document.documentElement;
  const L = window.SSVELang;
  const t = (key) => (L ? L.t(key) : key);
  const media = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;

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
  const resolved = () => theme || (media && media.matches ? 'dark' : 'light');

  function apply() {
    if (theme) { root.dataset.theme = theme; root.dataset.mygoTheme = theme; } else { delete root.dataset.theme; delete root.dataset.mygoTheme; }
    const button = document.getElementById('btn-theme');
    if (button) {
      const label = resolved() === 'dark' ? t('Switch to light theme') : t('Switch to dark theme');
      button.setAttribute('aria-label', label);
      button.title = label;
    }
  }
  apply();
  if (L) L.on(apply);
  if (media && media.addEventListener) {
    media.addEventListener('change', () => { if (!theme) apply(); });
  }

  function wire() {
    apply();
    const button = document.getElementById('btn-theme');
    if (!button) return;
    button.addEventListener('click', () => {
      theme = resolved() === 'dark' ? 'light' : 'dark';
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
