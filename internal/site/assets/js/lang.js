/* SSVE language: what the pages say, in the language of the visitor.
 *
 * A page is written in English and says, in its markup, what of it is to be
 * said: an element marked data-t has a text that is, and one marked data-ta
 * names the attributes of its own that are. The English text is the key of
 * its translations, which the site writes into this script as it is built
 * (internal/i18n has them: catalog Page).
 *
 * The language is the one chosen with the picker #lang, which is kept in
 * this browser and holds for the landing page and the editor alike; before
 * any choice it is the first language the browser asks for that the site
 * speaks, and English when it speaks none of them.
 *
 * This script is loaded in the head of a page and is waited for, so that
 * the other scripts of the page find window.SSVELang, and so that a page is
 * never read in one language and then in another: until it has been said, a
 * page that is not to be English is not shown.
 * A plain script: no build step, no dependencies. */
(() => {
  'use strict';
  const KEY = 'ssve-lang';
  const NAMES = /*NAMES*/{ en: 'English' }; // the languages, each by its own name
  const TABLES = /*TABLES*/{}; // language -> English text -> translation
  const root = document.documentElement;
  const own = (o, k) => Object.prototype.hasOwnProperty.call(o, k);

  // The first part of a tag decides: es-MX is Spanish. Chinese is
  // Traditional (zh-Hant) where the tag says that script, or none and the
  // region of Taiwan, Hong Kong or Macao, and Simplified (zh-Hans) otherwise.
  // This is what i18n.Parse does.
  const parse = (tag) => {
    const parts = String(tag || '').trim().toLowerCase().split(/[-_]/);
    let v = parts[0];
    if (v === 'zh') {
      const rest = parts.slice(1);
      v = rest.includes('hant') ? 'zh-Hant' : rest.includes('hans') ? 'zh-Hans' : rest.some((p) => p === 'tw' || p === 'hk' || p === 'mo') ? 'zh-Hant' : 'zh-Hans';
    }
    return own(NAMES, v) ? v : '';
  };
  const chosen = () => {
    try { return parse(localStorage.getItem(KEY)); } catch (e) { return ''; } // storage is closed to this page
  };
  const asked = () => {
    const tags = Array.isArray(navigator.languages) && navigator.languages.length ? navigator.languages : [navigator.language];
    for (const tag of tags) {
      const v = parse(tag);
      if (v) return v;
    }
    return 'en';
  };

  let lang = chosen() || asked();
  const heard = []; // who is told of a change

  // t is a text in the language, with {0}, {1}… filled in.
  const t = (key, ...args) => {
    const table = TABLES[lang];
    const text = table && own(table, key) ? table[key] : key;
    return args.length ? text.replace(/\{(\d)\}/g, (m, i) => (i < args.length ? String(args[i]) : m)) : text;
  };

  // The English of what was said is remembered, to say it again in another
  // language.
  const texts = new WeakMap(), attrs = new WeakMap();
  function say() {
    root.lang = lang;
    for (const el of document.querySelectorAll('[data-t]')) {
      if (!texts.has(el)) texts.set(el, el.textContent);
      el.textContent = t(texts.get(el));
    }
    for (const el of document.querySelectorAll('[data-ta]')) {
      let keys = attrs.get(el);
      if (!keys) {
        keys = {};
        for (const name of el.dataset.ta.split(' ')) if (name && el.hasAttribute(name)) keys[name] = el.getAttribute(name);
        attrs.set(el, keys);
      }
      for (const name of Object.keys(keys)) el.setAttribute(name, t(keys[name]));
    }
    const pick = document.getElementById('lang');
    if (pick && pick.value !== lang) pick.value = lang;
  }

  function change(to) {
    if (to === lang) return;
    lang = to;
    say();
    for (const fn of heard.slice()) {
      try { fn(lang); } catch (e) { console.error(e); }
    }
  }

  window.SSVELang = {
    get lang() { return lang; },
    t,
    // set chooses a language, for this page and the next ones.
    set(to) {
      if (!own(NAMES, to)) return;
      try { localStorage.setItem(KEY, to); } catch (e) { /* the choice lasts for this page only */ }
      change(to);
    },
    // on asks to be told of every change, after the page has been said.
    on(fn) { heard.push(fn); },
  };

  root.lang = lang;
  if (lang !== 'en') root.dataset.wait = '';
  function wire() {
    try {
      say();
      const pick = document.getElementById('lang');
      if (pick) pick.addEventListener('change', () => window.SSVELang.set(pick.value));
    } finally {
      delete root.dataset.wait;
    }
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', wire); else wire();

  // Another tab of the site changed the language: this one follows.
  addEventListener('storage', (e) => {
    if (e.key !== null && e.key !== KEY) return;
    change(chosen() || asked());
  });
})();
