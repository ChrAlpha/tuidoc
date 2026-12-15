// The page's state: the console's config and sessions, the route, the open
// view and the pending inputs. Modules change it and call render, which
// main.js registers, to draw the page from it.

import {api} from './net.js';
import {toast} from './ui.js';

/** @typedef {import('./types.js').Config} Config */
/** @typedef {import('./types.js').Doc} Doc */
/** @typedef {import('./types.js').Preset} Preset */
/** @typedef {import('./types.js').SessionInfo} SessionInfo */
/** @typedef {import('./types.js').Turn} Turn */
/** @typedef {import('./net.js').Stream} Stream */

/**
 * The open session as the page shows it (view.js openView).
 * @typedef {object} View
 * @property {string} id
 * @property {'gui' | 'tui'} mode
 * @property {string} host the console incarnation of the events seen
 * @property {number} seq the last event seen
 * @property {Stream} events
 * @property {Stream | null} doc the document stream, while the GUI shows
 * @property {Stream | null} term the terminal stream, while the TUI shows
 * @property {Doc | null} model the screen document, replaced by every doc event and patched by updates
 * @property {Map<string, {turn: Turn, json: string, el: HTMLElement}>} drawn turn id -> what the GUI drew
 * @property {string} headJSON
 * @property {Map<string, boolean>} open disclosure key -> open, so a redraw keeps what the reader opened
 * @property {boolean} dirty the model changed since the last render
 * @property {string} drawnKind the status the live line was drawn with
 * @property {boolean} stick the reader is at the bottom and stays there
 */

/** @typedef {{text: string, phase: string, at: number, missing: number}} PendingInput */

/**
 * @type {{
 *   config: Config | null, presets: Map<string, Preset>, sessions: SessionInfo[], loaded: boolean, offline: boolean,
 *   route: {kind: 'new'} | {kind: 'session', id: string}, view: View | null, draft: {preset: string, cwd: string} | null,
 *   inputs: Map<string, Map<string, PendingInput>>, starting: Map<string, number>,
 * }}
 */
export const app = {
  config: null,
  presets: new Map(),   // name -> the config's preset
  sessions: [],         // GET /api/sessions, newest first
  loaded: false,        // the list arrived at least once
  offline: false,       // the last list request failed
  route: {kind: 'new'},
  view: null,           // the open session (openView)
  draft: null,          // the new session's preset and cwd
  inputs: new Map(),    // session -> Map(command_id -> {text, phase, at, missing})
  starting: new Map(),  // session -> when a start or restart was asked: no "not running" banner meanwhile
};

export const info = id => app.sessions.find(s => s.session === id);
export const routeInfo = () => (app.route.kind === 'session' ? info(app.route.id) : undefined);

// render draws the whole page from the state.
let renderer = () => {};
export const onRender = fn => {
  renderer = fn;
};
export const render = () => renderer();

export function isStarting(id) {
  const at = app.starting.get(id);
  return at !== undefined && Date.now() - at < 15000;
}

/** @param {SessionInfo | undefined} s */
export function statusOf(s) {
  if (!s) return {kind: 'off', label: ''};
  if (!s.running) return {kind: 'off', label: 'Not running'};
  if (s.state === 'blocked') return {kind: 'blocked', label: 'Needs you'};
  if (!s.ready || s.state === 'unknown') return {kind: 'starting', label: 'Starting'};
  const labels = {idle: 'Idle', working: 'Working', done: 'Done', error: 'Error'};
  return {kind: s.state, label: labels[s.state] || s.state};
}

// ---------- the sessions list ----------

let listSeq = 0, listShown = 0;
export async function refresh() {
  const n = ++listSeq;
  try {
    const list = await api('GET', '/api/sessions');
    if (n < listShown) return;
    listShown = n;
    app.sessions = list;
    app.loaded = true;
    if (app.offline) toast('Connected again', '', 'info');
    app.offline = false;
    for (const s of list) if (s.running) app.starting.delete(s.session);
    syncPending();
    const v = app.view, s = v && info(v.id);
    if (v && v.term && s && s.running) v.term.now();
    render();
  } catch (err) {
    if (!app.offline) toast('The console is unreachable', err.message);
    app.offline = true;
  }
}

let refreshTimer = 0;
export function refreshSoon() {
  if (!refreshTimer) refreshTimer = setTimeout(() => {
    refreshTimer = 0;
    refresh();
  }, 150);
}

// ---------- pending inputs ----------

export function inputsOf(id) {
  let m = app.inputs.get(id);
  if (!m) app.inputs.set(id, (m = new Map()));
  return m;
}

export function trackInput(id, cmd, text) {
  const m = inputsOf(id);
  if (!m.has(cmd)) m.set(cmd, {text, phase: 'queued', at: Date.now(), missing: 0});
  render();
}

// setPhase records an input event. One replayed from before the page saw
// the message makes no chip.
export function setPhase(id, cmd, phase, fresh) {
  const m = inputsOf(id);
  let it = m.get(cmd);
  if (!it) {
    if (!fresh) return;
    it = {text: '', phase, at: 0, missing: 0};
    m.set(cmd, it);
  }
  it.phase = phase;
  it.at = Date.now();
  render();
}

// syncPending merges the console's queue into the chips and retires chips
// whose time is up: started after 3 s, not started after 12 s, and a queued
// or paused chip the queue no longer holds after two lists. The console keeps
// a message the Host released untyped (dropped), so that chip stays while the
// queue holds it.
export function syncPending() {
  const now = Date.now();
  for (const s of app.sessions) {
    const m = inputsOf(s.session);
    const queued = new Set(s.pending.map(p => p.command_id));
    for (const p of s.pending) {
      const it = m.get(p.command_id);
      if (!it) m.set(p.command_id, {text: p.text, phase: 'queued', at: now, missing: 0});
      else it.missing = 0;
    }
    for (const [cmd, it] of m) {
      if ((it.phase === 'queued' || it.phase === 'dropped') && !queued.has(cmd) && now - it.at > 1000 && ++it.missing >= 2) m.delete(cmd);
      if (it.phase === 'started' && now - it.at > 3000) m.delete(cmd);
      if (it.phase === 'not_started' && now - it.at > 12000) m.delete(cmd);
    }
  }
}

