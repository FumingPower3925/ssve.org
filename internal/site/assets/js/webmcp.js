/* SSVE AI agent access: the editor's tools, offered to an AI agent that
 * works in this browser (WebMCP).
 *
 * Nothing is offered until the user turns on "AI agent access" in the footer,
 * and it is off in every new tab. Turning it off takes every tool back at
 * once. The pictures of the film (get_frame) are a second choice of their
 * own, off until asked for. The control is not shown at all in a browser
 * that cannot offer tools. An export or an auto-caption is only ever asked of
 * the user, in its dialog: a click there is theirs.
 *
 * What a tool does is decided in the editor (internal/agent, run by
 * internal/editor: AgentCall): this script lists the tools it is told of
 * (SSVE.agent, of bridge.js), hands over each call and gives back the answer
 * as text. A call never throws: what is refused is an answer with a code.
 *
 * A plain script: no build step, no dependencies. */
(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const KEY = 'ssve-agent-access'; // set in sessionStorage: this tab only
  const SHOW_MS = 1500; // a call is shown for at least this long
  const hooks = () => window.SSVE && window.SSVE.agent;

  // surface finds where this browser takes tools, in the order the shape of
  // the API has changed: the flat document.modelContext, then
  // window.toolManager with its properties nested, then navigator.modelContext.
  function surface() {
    const flat = (ctx) => ({
      register: (def, signal) => ctx.registerTool({
        name: def.name, title: def.title, description: def.description, inputSchema: def.inputSchema,
        annotations: def.annotations, execute: def.execute,
      }, { signal }),
    });
    const dm = document.modelContext;
    if (dm && typeof dm.registerTool === 'function') return flat(dm);
    const tm = window.toolManager;
    if (tm && typeof tm.registerTool === 'function') {
      return {
        register: (def, signal) => tm.registerTool({
          name: def.name,
          naturalLanguageProperties: {
            title: def.title, description: def.description, inputSchema: def.inputSchema, outputSchema: { type: 'object' },
            annotations: {
              effectHint: def.annotations.readOnlyHint ? 'none' : 'modifies',
              outputTrustHint: def.annotations.untrustedContentHint ? 'untrusted' : 'trusted',
            },
          },
          execute: def.execute,
          signal,
        }, { signal }),
      };
    }
    const nm = navigator.modelContext;
    if (nm && typeof nm.registerTool === 'function') return flat(nm);
    return null;
  }

  const api = surface();
  const box = $('agent'), on = $('agent-on'), frames = $('agent-frames'), badge = $('agent-badge');
  if (!api || !box || !on || !frames || !badge || !hooks()) return; // no dead controls: the box stays hidden
  box.hidden = false;

  // What an agent is told when a call cannot be made.
  const failure = (code, message) => ({ ok: false, error: { code, message } });
  // answer is what a tool gives back: the result as JSON text. A refusal is
  // an answer like any other, marked as an error for the agent.
  const answer = (out) => ({ content: [{ type: 'text', text: JSON.stringify(out) }], isError: out.ok === false });

  // The badge pulses while a call runs, and a moment after, to be seen.
  let running = 0, hideTimer = 0;
  function working(delta) {
    running += delta;
    if (running > 0) {
      clearTimeout(hideTimer);
      badge.hidden = false;
    } else {
      hideTimer = setTimeout(() => { if (running === 0) badge.hidden = true; }, SHOW_MS);
    }
  }

  // The tools the page answers itself: the editor has no picture of the film
  // and does not see the tasks the user starts.
  async function frame(args) {
    if (!frames.checked || !on.checked) return failure('frames_disabled', 'The user has not allowed the agent to see preview frames.');
    const side = hooks().side;
    let max = side.def;
    if (args !== undefined && args !== null) {
      const keys = typeof args === 'object' && !Array.isArray(args) ? Object.keys(args) : null;
      if (!keys || keys.some((k) => k !== 'maxSide')) return failure('invalid_value', 'The only argument is maxSide.');
      if ('maxSide' in args) {
        max = args.maxSide;
        if (!Number.isInteger(max) || max < side.min || max > side.max) return failure('invalid_value', 'maxSide must be a whole number from ' + side.min + ' to ' + side.max + '.');
      }
    }
    const r = await hooks().frame(max);
    if (r.error === 'empty') return failure('invalid_value', 'The film is empty: there is no frame to see.');
    if (r.error === 'busy') return failure('export_running', 'An export or a snapshot is under way.');
    if (r.error) return failure('internal_error', 'The browser could not make the picture.');
    return { ok: true, untrustedContentHint: true, ...r };
  }
  const status = () => ({ ok: true, ...hooks().tasks() });

  // A request that opens a dialog finds the user busy with another.
  const asks = new Set(['request_export', 'request_auto_caption']);

  async function run(spec, args) {
    if (!on.checked) return failure('agent_disabled', 'The user has turned AI agent access off.');
    if (spec.page) return spec.name === 'get_frame' ? frame(args) : status();
    if (asks.has(spec.name) && hooks().dialog()) return failure('user_is_editing', 'The user has a dialog open: try again when it is closed.');
    const text = hooks().call(spec.name, JSON.stringify(args === undefined ? {} : args));
    return JSON.parse(text);
  }

  // execute is what the browser calls for a tool. It never throws.
  async function execute(spec, args) {
    working(1);
    try {
      return answer(await run(spec, args));
    } catch (e) {
      return answer(failure('unavailable', 'The editor is not running.'));
    } finally {
      working(-1);
    }
  }

  // The tools are on offer from the moment they are registered until the
  // controller is aborted: the browser takes back every tool whose signal
  // aborts. Each turning on is a generation, so that a late start is dropped.
  let control = null, generation = 0;

  function offer(spec, signal) {
    const def = {
      name: spec.name,
      title: spec.title,
      description: spec.description,
      inputSchema: spec.inputSchema,
      annotations: spec.annotations || {},
      execute: (args) => execute(spec, args),
    };
    try {
      const p = api.register(def, signal);
      if (p && typeof p.catch === 'function') p.catch((e) => console.debug('ssve: a tool was not taken', spec.name, e));
    } catch (e) {
      console.debug('ssve: a tool was not taken', spec.name, e);
    }
  }

  async function start() {
    const mine = ++generation;
    await hooks().ready;
    if (mine !== generation || !on.checked) return;
    let list;
    try { list = JSON.parse(hooks().catalog()); } catch (e) { on.checked = false; remember(); return; }
    control = new AbortController();
    for (const spec of list) offer(spec, control.signal);
  }

  // stop takes every tool back, and the sight of the film with them.
  function stop() {
    generation++;
    if (control) control.abort();
    control = null;
    frames.checked = false;
    frames.disabled = true;
    running = 0;
    badge.hidden = true;
  }

  function remember() {
    try {
      if (on.checked) sessionStorage.setItem(KEY, '1'); else sessionStorage.removeItem(KEY);
    } catch (e) { /* storage is closed to this page: it is off again in the next tab, as it is meant to be */ }
  }

  on.addEventListener('change', () => {
    remember();
    if (on.checked) { frames.disabled = false; start(); } else stop();
  });

  // The editor is gone, or the page is: nothing is left to offer.
  const gone = () => { on.checked = false; on.disabled = true; stop(); };
  window.addEventListener('pagehide', stop);
  // A page kept for Back comes back with its choice and with no tools: offered again, if the user had them on.
  window.addEventListener('pageshow', (e) => { if (e.persisted && on.checked && !control) { frames.disabled = false; start(); } });
  hooks().onFatal(gone);

  // A tab that reloads keeps what the user chose in it.
  try {
    if (sessionStorage.getItem(KEY) === '1') { on.checked = true; frames.disabled = false; start(); }
  } catch (e) { /* no storage: off */ }
})();
