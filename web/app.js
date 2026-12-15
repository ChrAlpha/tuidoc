// tuidoc console page: the sessions on the left, the selected session in the
// middle as a GUI or as its real TUI in xterm.js, and a composer that queues
// messages through the console. The GUI renders the session's screen document
// (/doc: turns of a user message, assistant prose, tool calls and notices,
// read off the terminal's rows) as a chat. One classic script, no build step.
'use strict';

// ---------- the TUI's palette ----------

// The TUI view is a dark terminal, the background the agents draw for: the
// first 16 colors of a dark theme; 16-255 follow xterm's 6x6x6 cube and gray
// ramp.
const BASE16 = [
  '#1d2128', '#f2777a', '#99d18f', '#e5c07b', '#7aa2ff', '#c49bf0', '#6fcfe0', '#c3c9d4',
  '#5d6573', '#ff9497', '#b4e3a9', '#f2d39b', '#9db9ff', '#d6b6f7', '#98def0', '#f4f6f8',
];
const PALETTE = (() => {
  const p = BASE16.slice();
  const hx = n => n.toString(16).padStart(2, '0');
  const level = [0, 95, 135, 175, 215, 255];
  for (let i = 0; i < 216; i++) p.push('#' + hx(level[Math.floor(i / 36)]) + hx(level[Math.floor(i / 6) % 6]) + hx(level[i % 6]));
  for (let i = 0; i < 24; i++) p.push('#' + hx(8 + 10 * i).repeat(3));
  return p;
})();
const FG = '#e6e8eb';
const BG = '#0b0d10';
const MONO = '"SF Mono", "JetBrains Mono", "Cascadia Mono", Menlo, Consolas, "DejaVu Sans Mono", "Liberation Mono", monospace';

const THEME = {
  background: BG, foreground: FG, cursor: '#7aa2ff', cursorAccent: BG,
  selectionBackground: 'rgba(122, 162, 255, 0.3)',
};
['black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white'].forEach((name, i) => {
  THEME[name] = BASE16[i];
  THEME['bright' + name[0].toUpperCase() + name.slice(1)] = BASE16[i + 8];
});

// ---------- screen colors in the GUI ----------

// The agents draw for a dark terminal and the GUI is light, so a span's
// colors are mapped onto the page: the 16 base colors to a light terminal
// palette, grays to the theme's inks, other colors keep their hue at a
// lightness that reads on white.
const LIGHT16 = [
  '#24292f', '#cf222e', '#116329', '#9a6700', '#0969da', '#8250df', '#1b7c83', '#6e7781',
  '#57606a', '#a40e26', '#1a7f37', '#7d4e00', '#218bff', '#a475f9', '#3192aa', '#8c959f',
];

// Span attribute bits of the termlog wire form.
const A = {bold: 1, faint: 2, italic: 4, underline: 8, blink: 16, inverse: 32, invisible: 64, strike: 128};

function hslOf(hex) {
  const n = parseInt(hex.slice(1), 16);
  const r = (n >> 16) / 255, g = ((n >> 8) & 255) / 255, b = (n & 255) / 255;
  const max = Math.max(r, g, b), min = Math.min(r, g, b), l = (max + min) / 2, d = max - min;
  if (!d) return [0, 0, l];
  const s = d / (1 - Math.abs(2 * l - 1));
  const h = max === r ? ((g - b) / d) % 6 : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return [Math.round(h * 60 + 360) % 360, s, l];
}

function mapColor(c, bg) {
  const n = c[0] === 'p' ? Number(c.slice(1)) : -1;
  if (n >= 0 && n < 16) return bg ? 'color-mix(in oklab, ' + LIGHT16[n] + ' 14%, transparent)' : LIGHT16[n];
  const hex = n >= 0 ? PALETTE[n] : c;
  const [h, s, l] = hslOf(hex);
  const pct = x => Math.round(x * 100) + '%';
  if (bg) {
    if (s < 0.15) return l < 0.5 ? 'var(--muted)' : hex;
    return 'hsl(' + h + ' ' + pct(s * 0.6) + ' ' + pct(Math.max(l, 0.9)) + ')';
  }
  if (s < 0.15) return l > 0.8 ? 'var(--foreground)' : l > 0.45 ? 'var(--muted-foreground)' : hex;
  return 'hsl(' + h + ' ' + pct(Math.min(s, 0.85)) + ' ' + pct(Math.min(l, 0.42)) + ')';
}

const mapped = new Map();
// guiColor maps a wire color ("p<n>" or "#rrggbb") for text, or for a
// background when bg is set.
function guiColor(c, bg) {
  const key = (bg ? 'b' : 'f') + c;
  let v = mapped.get(key);
  if (v === undefined) mapped.set(key, (v = mapColor(c, bg)));
  return v;
}

// spanNode draws one span. Inverse video, which marks a selected option, is
// a soft highlight on the page rather than swapped colors.
function spanNode(s) {
  const a = s.a || 0;
  if (!a && !s.fg && !s.bg) return document.createTextNode(s.t);
  const el = document.createElement('span');
  el.textContent = s.t;
  const cls = [];
  if (a & A.inverse) {
    cls.push('inv');
  } else {
    if (s.fg) el.style.color = guiColor(s.fg, false);
    if (s.bg) el.style.backgroundColor = guiColor(s.bg, true);
  }
  if (a & A.bold) cls.push('b');
  if (a & A.faint) cls.push('f');
  if (a & A.italic) cls.push('i');
  if (a & A.invisible) cls.push('x');
  if (cls.length) el.className = cls.join(' ');
  const deco = [];
  if (a & A.underline) deco.push('underline');
  if (a & A.strike) deco.push('line-through');
  if (deco.length) el.style.textDecorationLine = deco.join(' ');
  return el;
}

// rowNode draws one terminal row from its spans.
function rowNode(spans) {
  const el = document.createElement('div');
  el.className = 'r';
  if (spans) for (const s of spans) el.append(spanNode(s));
  return el;
}

// blankRow reports whether a row shows nothing: no text and no background.
const blankRow = row => !row.s || row.s.every(s => !s.t.trim() && !s.bg && !((s.a || 0) & A.inverse));

// ---------- small helpers ----------

const $ = id => document.getElementById(id);

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'text') el.textContent = v;
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const kid of kids) if (kid != null && kid !== false) el.append(kid);
  return el;
}

const ICONS = {
  plus: '<path d="M5 12h14"/><path d="M12 5v14"/>',
  send: '<path d="m5 12 7-7 7 7"/><path d="M12 19V5"/>',
  down: '<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="2"/>',
  more: '<circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/>',
  restart: '<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/>',
  power: '<path d="M12 2v10"/><path d="M18.4 6.6a9 9 0 1 1-12.77.04"/>',
  menu: '<path d="M4 6h16"/><path d="M4 12h16"/><path d="M4 18h16"/>',
  terminal: '<path d="m4 17 6-6-6-6"/><path d="M12 19h8"/>',
  keyboard: '<rect x="2" y="4" width="20" height="16" rx="2"/><path d="M6 8h.01"/><path d="M10 8h.01"/><path d="M14 8h.01"/><path d="M18 8h.01"/><path d="M8 12h.01"/><path d="M12 12h.01"/><path d="M16 12h.01"/><path d="M7 16h10"/>',
  alert: '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/>',
  error: '<circle cx="12" cy="12" r="10"/><path d="M12 8v4"/><path d="M12 16h.01"/>',
  info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/>',
  x: '<path d="M18 6 6 18"/><path d="m6 6 12 12"/>',
  play: '<path d="M7 4.5v15l12-7.5z"/>',
  folder: '<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>',
  enter: '<path d="M20 4v7a4 4 0 0 1-4 4H4"/><path d="m9 10-5 5 5 5"/>',
  chevron: '<path d="m9 18 6-6-6-6"/>',
  copy: '<rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>',
  check: '<path d="M20 6 9 17l-5-5"/>',
  paste: '<rect width="8" height="4" x="8" y="2" rx="1"/><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/>',
};

function icon(name, cls) {
  const t = document.createElement('template');
  t.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + ICONS[name] + '</svg>';
  const svg = t.content.firstChild;
  if (cls) svg.setAttribute('class', cls);
  return svg;
}

function b64(bytes) {
  let s = '';
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
  return btoa(s);
}
const unb64 = s => Uint8Array.from(atob(s), c => c.charCodeAt(0));
const encoder = new TextEncoder();

function ago(iso) {
  const t = Date.parse(iso);
  if (!t) return '';
  const s = Math.max(0, (Date.now() - t) / 1000);
  if (s < 45) return 'just now';
  if (s < 3600) return Math.round(s / 60) + 'm ago';
  if (s < 86400) return Math.round(s / 3600) + 'h ago';
  if (s < 7 * 86400) return Math.round(s / 86400) + 'd ago';
  return new Date(t).toLocaleDateString(undefined, {month: 'short', day: 'numeric'});
}
const base = path => path.replace(/\/+$/, '').split('/').pop() || path;

// langOf tags mostly-CJK text, which takes a looser line height.
const CJK = /[\u3000-\u9fff\uac00-\ud7af\uff00-\uffef]/g;
function langOf(text) {
  const n = (text.match(CJK) || []).length;
  return n && n * 3 >= text.replace(/\s/g, '').length ? 'zh' : null;
}

// ---------- requests, toasts, confirmation ----------

async function api(method, path, body) {
  const init = {method};
  if (body !== undefined) {
    init.headers = {'Content-Type': 'application/json'};
    init.body = JSON.stringify(body);
  }
  const r = await fetch(path, init);
  if (!r.ok) throw new Error((await r.text()).trim() || r.status + ' ' + r.statusText);
  return (r.headers.get('Content-Type') || '').includes('application/json') ? r.json() : null;
}

// A toast repeated within 4 s is shown once: a failing poll or a burst of keys
// reports its error once.
const toasted = new Map();
function toast(title, detail, kind = 'error') {
  const key = title + '\n' + (detail || '');
  if (Date.now() - (toasted.get(key) || 0) < 4000) return;
  toasted.set(key, Date.now());
  const el = h('div', {class: 'toast ' + kind, role: kind === 'error' ? 'alert' : 'status'},
    icon(kind === 'error' ? 'error' : 'info'),
    h('div', {class: 'toast-text'}, h('div', {class: 'toast-title', text: title}), detail && h('div', {class: 'toast-detail', text: detail})));
  $('toasts').append(el);
  setTimeout(() => {
    el.classList.add('out');
    setTimeout(() => el.remove(), 220);
  }, kind === 'error' ? 6000 : 3500);
}

function confirmDialog(title, text, ok) {
  const d = $('dialog');
  $('dialog-title').textContent = title;
  $('dialog-text').textContent = text;
  $('dialog-ok').textContent = ok;
  d.returnValue = '';
  d.showModal();
  $('dialog-ok').focus();
  return new Promise(resolve => d.addEventListener('close', () => resolve(d.returnValue === 'ok'), {once: true}));
}

// stream is an EventSource that reconnects with backoff after any error,
// including the server ending the stream; handlers maps event names to
// functions of the parsed data.
function stream(url, handlers) {
  let es = null, timer = 0, delay = 500, closed = false;
  const open = () => {
    timer = 0;
    es = new EventSource(url);
    for (const [name, fn] of Object.entries(handlers)) {
      es.addEventListener(name, m => {
        delay = 500;
        fn(JSON.parse(m.data));
      });
    }
    es.onerror = () => {
      es.close();
      if (closed) return;
      timer = setTimeout(open, delay);
      delay = Math.min(delay * 2, 8000);
    };
  };
  open();
  return {
    close() {
      closed = true;
      clearTimeout(timer);
      es.close();
    },
    // now reconnects at once if the stream waits for its next attempt.
    now() {
      if (!timer) return;
      clearTimeout(timer);
      delay = 500;
      open();
    },
  };
}

// ---------- state ----------

const KEYS = [
  {label: 'Enter', seq: '\r', icon: 'enter'},
  {label: 'Esc', seq: '\x1b'},
  {label: '↑', seq: '\x1b[A', aria: 'Up'},
  {label: '↓', seq: '\x1b[B', aria: 'Down'},
];
const PHASES = {
  queued: ['Queued', 'Waiting until the agent is at rest'],
  typed: ['Typed', 'Typed into the TUI; waiting for the agent to start'],
  started: ['Started', 'The agent started working on it'],
  not_started: ['Not started', 'Typed, but the agent did not start a turn'],
  dropped: ['Paused', 'Released untyped by Stop or an exit; it stays queued and goes before your next message'],
};
const BLOCKED = {permission: 'Approval', question: 'Question', auth: 'Sign-in'};
// What the page calls each preset; a preset not listed here goes by its name.
const PRESET_LABEL = {
  aider: 'Aider', claude: 'Claude Code', codex: 'Codex', crush: 'Crush', gemini: 'Gemini CLI', goose: 'Goose',
  omp: 'oh-my-pi', 'opencode-v1': 'OpenCode 1.x', 'opencode-v2': 'OpenCode 2.x', pi: 'Pi', qwen: 'Qwen Code',
};
// The presets offered first, when installed.
const PRESET_ORDER = ['claude', 'codex'];
const logoText = name => ({claude: 'CC', codex: 'CX'})[name] || name.slice(0, 2).toUpperCase();

const app = {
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

const info = id => app.sessions.find(s => s.session === id);
const agentLabel = name => PRESET_LABEL[name] || name;
const routeInfo = () => (app.route.kind === 'session' ? info(app.route.id) : undefined);

function isStarting(id) {
  const at = app.starting.get(id);
  return at !== undefined && Date.now() - at < 15000;
}

function statusOf(s) {
  if (!s) return {kind: 'off', label: ''};
  if (!s.running) return {kind: 'off', label: 'Not running'};
  if (s.state === 'blocked') return {kind: 'blocked', label: 'Needs you'};
  if (!s.ready || s.state === 'unknown') return {kind: 'starting', label: 'Starting'};
  const labels = {idle: 'Idle', working: 'Working', done: 'Done', error: 'Error'};
  return {kind: s.state, label: labels[s.state] || s.state};
}

// ---------- the sessions list ----------

let listSeq = 0, listShown = 0;
async function refresh() {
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
    renderAll();
  } catch (err) {
    if (!app.offline) toast('The console is unreachable', err.message);
    app.offline = true;
  }
}

let refreshTimer = 0;
function refreshSoon() {
  if (!refreshTimer) refreshTimer = setTimeout(() => {
    refreshTimer = 0;
    refresh();
  }, 150);
}

const itemEls = new Map();
function renderList() {
  const nav = $('sessions');
  if (app.loaded && !app.sessions.length) {
    nav.replaceChildren(h('div', {class: 'sessions-empty', text: 'No sessions yet. Start one with New session.'}));
    itemEls.clear();
    return;
  }
  nav.querySelector('.sessions-empty')?.remove();
  const cur = app.route.kind === 'session' ? app.route.id : '';
  const keep = new Set();
  app.sessions.forEach((s, i) => {
    let el = itemEls.get(s.session);
    if (!el) {
      el = h('a', {class: 'item', href: '#/s/' + s.session},
        h('span', {class: 'dot'}), h('span', {class: 'item-title'}), h('span', {class: 'badge'}), h('span', {class: 'item-meta'}));
      itemEls.set(s.session, el);
    }
    keep.add(s.session);
    const st = statusOf(s), pending = s.pending.length;
    el.className = 'item' + (s.session === cur ? ' cur' : '') + (s.title ? '' : ' untitled');
    el.setAttribute('aria-current', s.session === cur ? 'page' : 'false');
    el.children[0].className = 'dot ' + st.kind;
    el.children[0].title = st.label;
    el.children[1].textContent = s.title || 'New session';
    el.children[1].title = s.title || '';
    el.children[2].textContent = pending;
    el.children[2].hidden = !pending;
    el.children[2].title = pending + ' pending ' + (pending === 1 ? 'message' : 'messages');
    el.children[3].textContent = [agentLabel(s.preset), ago(s.updated)].join(' · ');
    if (nav.children[i] !== el) nav.insertBefore(el, nav.children[i] || null);
  });
  for (const [id, el] of itemEls) {
    if (!keep.has(id)) {
      el.remove();
      itemEls.delete(id);
    }
  }
}

// ---------- routing and the open session ----------

function onRoute() {
  const m = /^#\/s\/([A-Za-z0-9._-]{1,128})$/.exec(location.hash);
  if (!m && location.hash !== '#/new') history.replaceState(null, '', '#/new');
  app.route = m ? {kind: 'session', id: m[1]} : {kind: 'new'};
  const id = m ? m[1] : null;
  const switched = (app.view && app.view.id) !== id;
  if (switched) {
    closeView();
    if (id) app.view = openView(id);
    closeMenu();
    $('input').value = '';
    autosize();
    draftID = crypto.randomUUID();
  }
  $('app').classList.remove('nav-open');
  renderAll();
  if (switched && app.view) openShown(app.view);
}

function openView(id) {
  const v = {
    id,
    mode: localStorage.getItem('tvg.view.' + id) === 'tui' ? 'tui' : 'gui',
    host: '', seq: 0,
    events: null, doc: null, term: null,
    // The screen document, replaced by every doc event and patched by updates.
    model: null,
    // Render state of the GUI.
    drawn: new Map(),  // turn id -> {turn, json, el}
    headJSON: '',
    open: new Map(),   // disclosure key -> open, so a redraw keeps what the reader opened
    dirty: true,       // the model changed since the last render
    drawnKind: '',     // the status the live line was drawn with
    stick: true,
  };
  v.events = stream('/api/sessions/' + id + '/events?after=0', {message: e => onEvent(v, e)});
  return v;
}

// openShown opens the stream of the shown view, after it is rendered: the
// document for the GUI, the terminal for the TUI.
function openShown(v) {
  if (v.mode === 'gui') openDoc(v);
  else openTerm(v);
}

function closeView() {
  const v = app.view;
  if (!v) return;
  v.events.close();
  if (v.doc) v.doc.close();
  if (v.term) closeTerm(v);
  app.view = null;
}

// setMode switches the open session between GUI and TUI. Only the shown
// view streams: the document while the GUI shows, the terminal while the TUI
// does, so a tab holds at most two event streams of the console.
function setMode(v, mode) {
  if (v.mode === mode) return;
  v.mode = mode;
  localStorage.setItem('tvg.view.' + v.id, mode);
  if (v.term) closeTerm(v);
  if (v.doc) v.doc.close();
  v.doc = null;
  renderAll();
  openShown(v);
  if (mode === 'gui') $('input').focus();
}

// The events of the open session: input phases, notices, and a nudge to
// refresh the list, which carries the status. A reconnect replays from the
// start; a new host is a restarted console.
function onEvent(v, e) {
  if (e.host !== v.host) {
    v.host = e.host;
    v.seq = 0;
  }
  if (e.seq <= v.seq) return;
  v.seq = e.seq;
  const fresh = Date.now() - Date.parse(e.at) < 15000;
  if (e.kind === 'input') setPhase(v.id, e.command_id, e.phase, fresh);
  if (e.kind === 'notice' && fresh) {
    const who = agentLabel((info(v.id) || {}).preset);
    if (e.notice === 'ready_timeout') toast(who + ' has reported no status in 60 s', 'It may not speak OSC 7501, or it waits on a screen: open the TUI.', 'info');
    if (e.notice === 'input_stalled') toast('Typing into the terminal stalled', e.message || '');
  }
  refreshSoon();
}

// ---------- the screen document ----------

// Go encodes an empty slice as null; the document's lists are made lists
// here, once.
function turnOf(t) {
  t.items = t.items || [];
  return t;
}

// openDoc streams the session's document: a doc event carries all of it (on
// connect and after every reconnect), an update event the turns that are new
// or changed, the turn order, the header when it changed, and the live parts
// of the screen.
function openDoc(v) {
  v.model = null;
  v.stick = true;
  v.doc = stream('/api/sessions/' + v.id + '/doc', {
    doc: d => {
      d.turns = (d.turns || []).map(turnOf);
      v.model = d;
      invalidate(true);
    },
    update: u => {
      if (!v.model) return;
      const byID = new Map(v.model.turns.map(t => [t.id, t]));
      for (const t of u.turns || []) byID.set(t.id, turnOf(t));
      v.model.turns = (u.order || []).map(id => byID.get(id)).filter(Boolean);
      if (u.header) v.model.header = u.header;
      v.model.live = u.live;
      invalidate(true);
    },
  });
  invalidate(true);
}

// ---------- the GUI: the conversation ----------

let raf = 0;
// invalidate schedules a render of the GUI; dirty marks the model changed.
function invalidate(dirty) {
  if (dirty && app.view) app.view.dirty = true;
  if (!raf) raf = requestAnimationFrame(renderGui);
}

function renderGui() {
  raf = 0;
  const v = app.view;
  if (!v || v.mode !== 'gui') return;
  const m = v.model;
  $('gui-loading').hidden = !!m;
  if (!m) {
    v.drawn = new Map();
    v.headJSON = '';
    $('doc-head').replaceChildren();
    $('turns').replaceChildren();
    $('doc-empty').hidden = true;
    $('live-line').hidden = true;
    renderNeeds();
    renderDraft();
    updateJump();
    return;
  }
  // A list poll redraws only the live line, and only when the status changed.
  const kind = statusOf(info(v.id)).kind;
  if (!v.dirty && kind === v.drawnKind) return;
  v.dirty = false;
  v.drawnKind = kind;
  renderHead(v, m);
  renderTurns(v, m);
  $('doc-empty').hidden = m.turns.length > 0;
  renderLiveLine(m, kind);
  renderNeeds();
  renderDraft();
  if (v.stick) $('gui').scrollTop = $('gui').scrollHeight;
  updateJump();
}

// renderHead draws the session's banner: the product, its version, model and
// cwd, and the notes under the TUI's logo.
function renderHead(v, m) {
  const json = JSON.stringify([m.agent, m.header || null]);
  if (json === v.headJSON) return;
  v.headJSON = json;
  const hd = m.header;
  if (!hd) {
    $('doc-head').replaceChildren();
    return;
  }
  const meta = [hd.model, hd.cwd].filter(Boolean).join(' · ');
  $('doc-head').replaceChildren(h('div', {class: 'doc-head'},
    h('span', {class: 'agent-logo ' + m.agent, text: logoText(m.agent)}),
    h('div', {class: 'doc-head-text'},
      h('div', {class: 'doc-head-title'}, h('b', {text: hd.product}), hd.version && h('span', {text: ' ' + hd.version})),
      meta && h('div', {class: 'doc-head-meta', text: meta, title: meta}),
      ...(hd.notes || []).map(n => h('div', {class: 'doc-head-note', text: n, title: n})))));
}

// renderTurns brings the turns in order, drawing only those that are new or
// changed: an update replaces a turn object, and a turn whose JSON is what
// was drawn keeps its element.
function renderTurns(v, m) {
  const box = $('turns');
  const drawn = new Map();
  let prev = null;
  for (const t of m.turns) {
    let d = v.drawn.get(t.id);
    if (!d || d.turn !== t) {
      const json = JSON.stringify(t);
      if (d && d.json === json) {
        d.turn = t;
      } else {
        const el = turnNode(v, t);
        if (d) d.el.replaceWith(el);
        d = {turn: t, json, el};
      }
    }
    drawn.set(t.id, d);
    const at = prev ? prev.nextSibling : box.firstChild;
    if (at !== d.el) box.insertBefore(d.el, at);
    prev = d.el;
  }
  for (const [id, d] of v.drawn) if (!drawn.has(id)) d.el.remove();
  v.drawn = drawn;
}

// The live line closes the column while the agent works: the TUI's status
// line, else a plain "Working".
function renderLiveLine(m, kind) {
  const text = (m.live && m.live.status) || (kind === 'working' ? 'Working' : '');
  const el = $('live-line');
  el.hidden = !text;
  if (text && el.textContent !== text) el.replaceChildren(h('span', {class: 'shimmer', text}));
}

// disclosure wires a row that opens a body after the demo's collapse section
// (grid rows 0fr to 1fr). The open state lives in v.open under key, so it
// outlives a redraw of the turn; the body is built when first opened.
function disclosure(v, key, row, make, dflt) {
  const open = v.open.has(key) ? v.open.get(key) : dflt;
  const inner = h('div', {class: 'collapse-in'});
  const body = h('div', {class: 'collapse' + (open ? ' open' : '')}, inner);
  if (open) inner.append(make());
  row.setAttribute('aria-expanded', String(open));
  row.addEventListener('click', () => {
    const now = row.getAttribute('aria-expanded') !== 'true';
    v.open.set(key, now);
    row.setAttribute('aria-expanded', String(now));
    if (!now) {
      body.classList.remove('open');
    } else if (inner.firstChild) {
      body.classList.add('open');
    } else {
      // Mounted closed for a frame, so the height grows instead of snapping.
      inner.append(make());
      requestAnimationFrame(() => requestAnimationFrame(() => {
        if (row.getAttribute('aria-expanded') === 'true') body.classList.add('open');
      }));
    }
  });
  return body;
}

// segments splits a turn's items into what the column shows: prose, notices
// and raw rows stand alone; a run of tools between two of them folds into one
// group row. A run still open at the end of a live turn stays flat, a row per
// tool, until the next item closes it; a run of one is a bare row.
function segments(t) {
  const out = [];
  let run = [];
  const flush = closed => {
    if (run.length > 1 && closed) out.push({kind: 'group', items: run});
    else for (const it of run) out.push({kind: 'tool', item: it});
    run = [];
  };
  for (const it of t.items) {
    if (it.kind === 'tool') {
      run.push(it);
      continue;
    }
    flush(true);
    out.push({kind: it.kind, item: it});
  }
  flush(!t.live);
  return out;
}

function turnNode(v, t) {
  const el = h('section', {class: 'turn'});
  if (t.user) el.append(userNode(v, t));
  if (t.items.length) {
    const col = h('div', {class: 'assistant'});
    for (const seg of segments(t)) col.append(segmentNode(v, seg));
    el.append(col);
  }
  if (t.footer) {
    el.append(h('div', {class: 'turn-foot', title: t.footer.text, text: t.footer.duration ? 'Worked for ' + t.footer.duration : t.footer.text}));
  }
  return el;
}

function segmentNode(v, seg) {
  const it = seg.item;
  switch (seg.kind) {
    case 'group': return groupNode(v, seg.items);
    case 'tool': return toolNode(v, it);
    case 'text': return proseNode(it.blocks || []);
    case 'notice': return h('div', {class: 'notice ' + it.level}, icon(it.level === 'info' ? 'info' : it.level === 'warn' ? 'alert' : 'error'), h('span', {text: it.text}));
    default: return h('div', {class: 'raw rows'}, ...(it.rows || []).map(r => rowNode(r.s)));
  }
}

// ---------- the user's message ----------

// A message longer than this many lines is clamped, with a toggle.
const CLAMP_LINES = 12;

function userNode(v, t) {
  const u = t.user;
  const bubble = h('div', {class: 'bubble', lang: langOf(u.text)});
  const at = u.collapsed ? u.text.indexOf(u.collapsed) : -1;
  if (at >= 0) {
    bubble.append(u.text.slice(0, at), pasteChip(u.collapsed), u.text.slice(at + u.collapsed.length));
  } else {
    bubble.append(u.text);
    if (u.collapsed) bubble.append(u.text ? '\n' : '', pasteChip(u.collapsed));
  }
  const node = h('div', {class: 'msg user'}, bubble);
  if (u.text.split('\n').length > CLAMP_LINES) {
    const key = 'u' + t.id;
    const btn = h('button', {class: 'more-btn', type: 'button'});
    const set = open => {
      bubble.classList.toggle('clamped', !open);
      btn.textContent = open ? 'Show less' : 'Show more';
    };
    set(!!v.open.get(key));
    btn.onclick = () => {
      v.open.set(key, !v.open.get(key));
      set(v.open.get(key));
    };
    node.append(btn);
  }
  return node;
}

// pasteChip stands for a paste the TUI folded into a placeholder.
function pasteChip(text) {
  return h('span', {class: 'paste-chip', title: 'The TUI folded this paste'}, icon('paste'), text.replace(/^\[|\]$/g, ''));
}

// ---------- assistant prose: Markdown blocks ----------

function blocksText(blocks) {
  let s = '';
  const walk = bs => {
    for (const b of bs) {
      if (b.c) for (const x of b.c) s += x.v;
      if (b.items) for (const item of b.items) walk(item);
      if (b.blocks) walk(b.blocks);
    }
  };
  walk(blocks);
  return s;
}

function proseNode(blocks) {
  const el = h('div', {class: 'prose', lang: langOf(blocksText(blocks))});
  for (const b of blocks) el.append(blockNode(b));
  return el;
}

// Go encodes an empty list of a block as null, hence the || [].
function blockNode(b) {
  switch (b.t) {
    case 'p': return h('p', null, ...inlines(b.c));
    case 'h': return h('h' + b.level, {class: 'h h' + b.level}, ...inlines(b.c));
    case 'ul': return h('ul', null, ...(b.items || []).map(itemNode));
    case 'ol': return h('ol', {start: b.start === 1 ? null : b.start}, ...(b.items || []).map(itemNode));
    case 'code': return codeNode(b.lines || []);
    case 'quote': return h('blockquote', {class: 'quote'}, ...(b.blocks || []).map(blockNode));
    case 'table': return tableNode(b);
    default: return h('hr');
  }
}

// itemNode draws a list item; a leading paragraph sits in the item itself,
// as in a tight Markdown list.
function itemNode(blocks) {
  blocks = blocks || [];
  const li = h('li');
  let rest = blocks;
  if (blocks.length && blocks[0].t === 'p') {
    li.append(...inlines(blocks[0].c));
    rest = blocks.slice(1);
  }
  for (const b of rest) li.append(blockNode(b));
  return li;
}

// A link opens only for a web or mail address: the screen is the agent's
// output, so its text never becomes a script URL.
const safeHref = u => /^(https?:|mailto:)/i.test(u || '');

function inlines(c) {
  return (c || []).map(x => {
    switch (x.t) {
      case 'strong': return h('strong', {text: x.v});
      case 'em': return h('em', {text: x.v});
      case 'code': return h('code', {class: 'ic', text: x.v});
      case 'link': return safeHref(x.href) ? h('a', {href: x.href, target: '_blank', rel: 'noopener noreferrer', title: x.href, text: x.v}) : h('span', {title: x.href, text: x.v});
      default: return document.createTextNode(x.v);
    }
  });
}

// codeNode draws a code block in the TUI's token colors, with a copy button.
function codeNode(lines) {
  const text = lines.map(l => (l || []).map(s => s.t).join('').replace(/\s+$/, '')).join('\n');
  return h('div', {class: 'code'}, h('div', {class: 'code-body'}, ...lines.map(rowNode)), copyButton(text));
}

function copyButton(text) {
  const b = h('button', {class: 'copy', type: 'button', 'aria-label': 'Copy', title: 'Copy'}, icon('copy'));
  b.onclick = async () => {
    try {
      await navigator.clipboard.writeText(text);
      b.replaceChildren(icon('check'));
      setTimeout(() => b.replaceChildren(icon('copy')), 1200);
    } catch (err) {
      toast('Could not copy', err.message);
    }
  };
  return b;
}

function tableNode(b) {
  const cell = (tag, c, i) => h(tag, {'data-align': (b.align && b.align[i]) || null}, ...inlines(c));
  return h('div', {class: 'table-wrap'}, h('table', null,
    h('thead', null, h('tr', null, ...(b.head || []).map((c, i) => cell('th', c, i)))),
    h('tbody', null, ...(b.rows || []).map(r => h('tr', null, ...r.map((c, i) => cell('td', c, i)))))));
}

// ---------- tool calls ----------

function diffCounts(diff) {
  let add = 0, remove = 0;
  for (const d of diff || []) {
    if (d.op === '+') add++;
    else if (d.op === '-') remove++;
  }
  return {add, remove};
}

// toolNode draws a tool call as a row: the screen's verb, the target, the
// change counts and, when there is a detail, a chevron that opens it. A diff
// is open from the start, as the demo opens a patch.
function toolNode(v, it) {
  const {add, remove} = diffCounts(it.diff);
  const has = x => !!(x && x.length);
  const expandable = has(it.output) || has(it.diff) || has(it.steps);
  const running = it.status === 'running' ? ' shimmer' : '';
  const row = h(expandable ? 'button' : 'div', {class: 'trow', type: expandable ? 'button' : null, title: it.more && it.more.hint ? 'In the TUI: ' + it.more.hint : null},
    h('span', {class: 'tverb' + running, text: it.verb}),
    it.target && h('span', {class: 'ttarget' + running, title: it.target, text: it.target}),
    add > 0 && h('span', {class: 'tadd', text: '+' + add}),
    remove > 0 && h('span', {class: 'tdel', text: '-' + remove}),
    expandable && icon('chevron', 'chev'));
  const node = h('div', {class: 'tool'}, row);
  if (expandable) node.append(disclosure(v, it.id, row, () => toolDetail(it), has(it.diff)));
  return node;
}

// toolDetail is what a tool row opens: its diff, and a capsule with the
// Explore steps or the command and its output.
function toolDetail(it) {
  const parts = [];
  if (it.diff && it.diff.length) parts.push(diffNode(it.diff));
  if ((it.steps && it.steps.length) || (it.output && it.output.length)) {
    const box = h('div', {class: 'capsule'});
    if (it.steps && it.steps.length) {
      box.append(h('div', {class: 'steps'}, ...it.steps.map(st => h('div', {class: 'step'},
        h('span', {class: 'sverb', text: st.verb}),
        h('span', {class: 'starget', title: st.target, text: st.target}),
        st.status === 'error' && h('span', {class: 'serr', text: 'failed'})))));
    }
    if (it.output && it.output.length) box.append(execNode(it));
    parts.push(box);
  }
  return parts.length === 1 ? parts[0] : h('div', null, ...parts);
}

function execNode(it) {
  const el = h('div', {class: 'exec'});
  if (it.tool === 'Bash' && it.target) el.append(h('div', {class: 'cmd', text: '$ ' + it.target}));
  el.append(h('div', {class: 'out'}, ...it.output.map(rowNode)));
  const n = it.more && it.more.lines;
  if (n) el.append(h('div', {class: 'more', text: '+' + n + (n === 1 ? ' line' : ' lines') + ' not on the screen' + (it.more.hint ? ' · ' + it.more.hint + ' in the TUI' : '')}));
  return el;
}

// diffNode draws a diff panel. A diff of additions only (a new file) has
// nothing to compare against, so its rows are plain code.
function diffNode(lines) {
  const addsOnly = lines.every(d => d.op === '+');
  const kind = d => (addsOnly || d.op === ' ' ? 'ctx' : d.op === '+' ? 'add' : 'del');
  const mark = d => (addsOnly || d.op === ' ' ? '' : d.op === '+' ? '+' : '−');
  return h('div', {class: 'diff'}, h('div', {class: 'diff-scroll'}, h('div', {class: 'diff-in'},
    ...lines.map(d => h('div', {class: 'drow', 'data-kind': kind(d)},
      h('span', {class: 'dln', text: d.n == null ? '' : String(d.n)}),
      h('span', {class: 'dmk', text: mark(d)}),
      h('span', {class: 'dcode', text: d.text}))))));
}

// A folded run of tools is named after the demo's process header: the phase
// of its dominant kind, then counts ("Explored 3 file operations, 1 command").
const BUCKET = {Read: 'browse', List: 'browse', Search: 'browse', Explore: 'browse', Fetch: 'browse', Edit: 'edit', Write: 'edit', Bash: 'run', Task: 'agent'};
const PHASE = {browse: 'Explored', edit: 'Edited', run: 'Ran', agent: 'Delegated', other: 'Worked'};
const FRAGMENT = {Read: 'file', List: 'file', Edit: 'file', Write: 'file', Search: 'search', Fetch: 'search', Bash: 'command', Task: 'agent'};
const FRAGMENTS = [['file', 'file operation', 'file operations'], ['search', 'search', 'searches'], ['command', 'command', 'commands'], ['agent', 'agent', 'agents'], ['step', 'step', 'steps']];

function groupLabel(items) {
  const buckets = new Map(), frags = new Map();
  const count = (m, k) => m.set(k, (m.get(k) || 0) + 1);
  for (const it of items) {
    count(buckets, BUCKET[it.tool] || 'other');
    if (it.tool === 'Explore' && it.steps && it.steps.length) for (const st of it.steps) count(frags, FRAGMENT[st.verb] || 'search');
    else count(frags, FRAGMENT[it.tool] || 'step');
  }
  let best = 'other', most = 0;
  for (const b of ['browse', 'edit', 'run', 'agent']) {
    if ((buckets.get(b) || 0) > most) {
      best = b;
      most = buckets.get(b);
    }
  }
  if ((buckets.get('other') || 0) > most) best = 'other';
  const details = FRAGMENTS.filter(([k]) => frags.has(k)).map(([k, one, many]) => frags.get(k) + ' ' + (frags.get(k) === 1 ? one : many));
  return {verb: PHASE[best], details: details.join(', ')};
}

function groupNode(v, items) {
  const {verb, details} = groupLabel(items);
  let add = 0, remove = 0;
  for (const it of items) {
    const c = diffCounts(it.diff);
    add += c.add;
    remove += c.remove;
  }
  const row = h('button', {class: 'trow', type: 'button'},
    h('span', {class: 'gverb', text: verb}),
    h('span', {class: 'gdetails', text: details}),
    add > 0 && h('span', {class: 'tadd', text: '+' + add}),
    remove > 0 && h('span', {class: 'tdel', text: '-' + remove}),
    icon('chevron', 'chev'));
  const body = disclosure(v, 'g' + items[0].id, row, () => h('div', {class: 'capsule compact'}, ...items.map(it => toolNode(v, it))), false);
  return h('div', {class: 'tool'}, row, body);
}

const atBottom = () => {
  const g = $('gui');
  return g.scrollHeight - g.scrollTop - g.clientHeight < 32;
};

function updateJump() {
  const v = app.view;
  $('jump').hidden = !(v && v.mode === 'gui' && v.model && !v.stick);
}

// ---------- the TUI ----------

// The page's one xterm.js terminal, and the session whose terminal stream it
// shows: its keys go there, and nowhere once the stream is closed.
const tui = {term: null, session: ''};

// The daemon answers the program's terminal queries; xterm.js must not answer
// them again, or its replies reach the program as typed keys.
function swallowQueries(t) {
  for (const id of [{final: 'c'}, {prefix: '>', final: 'c'}, {final: 'n'}, {prefix: '?', final: 'n'},
    {intermediates: '$', final: 'p'}, {prefix: '?', intermediates: '$', final: 'p'},
    {prefix: '>', final: 'q'}, {prefix: '?', final: 'u'}]) {
    t.parser.registerCsiHandler(id, () => true);
  }
  for (const n of [4, 10, 11, 12]) t.parser.registerOscHandler(n, data => data.split(';').includes('?'));
}

// ensureTerm makes the page's one xterm.js terminal, 120x40 like every
// session. It returns null if xterm.js did not load.
function ensureTerm() {
  if (tui.term) return tui.term;
  if (typeof Terminal !== 'function') return null;
  const t = new Terminal({
    cols: 120, rows: 40, fontFamily: MONO, fontSize: 13, theme: THEME,
    cursorBlink: true, scrollback: 2000, drawBoldTextInBrightColors: true,
  });
  t.open($('term'));
  swallowQueries(t);
  t.onData(d => tui.session && sendKeys(tui.session, encoder.encode(d)));
  t.onBinary(d => tui.session && sendKeys(tui.session, Uint8Array.from(d, c => c.charCodeAt(0))));
  new ResizeObserver(fitTerm).observe($('term-box'));
  tui.term = t;
  return t;
}

// fitTerm scales the 120x40 screen to fit its box through the font size, in
// half-pixel steps. A CSS transform would scale it too, but xterm.js maps
// the mouse with unscaled cell sizes, so a selection drifts by the scale.
function fitTerm() {
  const t = tui.term, box = $('term-box'), el = $('term').querySelector('.xterm-screen');
  if (!el || !box.clientWidth) return;
  const style = getComputedStyle(box);
  const w = box.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
  const ht = box.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom);
  const fs = t.options.fontSize;
  let size = Math.max(7, Math.min(20, Math.floor(fs * Math.min(w / el.offsetWidth, ht / el.offsetHeight) * 2) / 2));
  if (size === fs) return;
  t.options.fontSize = size;
  while ((el.offsetWidth > w || el.offsetHeight > ht) && size > 7) t.options.fontSize = size -= 0.5;
}

function openTerm(v) {
  const t = ensureTerm();
  if (!t) {
    $('term-box').replaceChildren(h('div', {class: 'term-error', text: 'xterm.js did not load, so the TUI cannot be shown here. The GUI still works.'}));
    return;
  }
  t.reset();
  tui.session = v.id;
  v.term = stream('/api/sessions/' + v.id + '/terminal', {
    view: m => {
      t.reset();
      if (m.cols !== t.cols || m.rows !== t.rows) t.resize(m.cols, m.rows);
      t.write(unb64(m.paint));
      fitTerm();
    },
    output: m => t.write(unb64(m.data)),
  });
  requestAnimationFrame(() => {
    fitTerm();
    if (app.view === v && v.mode === 'tui') t.focus();
  });
}

function closeTerm(v) {
  v.term.close();
  v.term = null;
  tui.session = '';
}

// Keys go out one request at a time, in order.
let keyq = Promise.resolve();
function sendKeys(id, bytes) {
  const path = '/api/sessions/' + id + '/keys', body = {data: b64(bytes)};
  keyq = keyq.then(() => api('POST', path, body)).catch(err => toast('Could not type into the terminal', err.message));
}

function keyButtons() {
  return [
    ...KEYS.map(k => h('button', {class: 'kbd', type: 'button', 'aria-label': k.aria || k.label, onclick: () => app.view && sendKeys(app.view.id, encoder.encode(k.seq))},
      k.icon && icon(k.icon), k.label)),
    h('span', {class: 'spacer'}),
    h('button', {class: 'btn btn-outline btn-small', type: 'button', onclick: () => app.view && setMode(app.view, 'tui')}, icon('terminal'), 'Open TUI'),
  ];
}

// ---------- pending inputs ----------

function inputsOf(id) {
  let m = app.inputs.get(id);
  if (!m) app.inputs.set(id, (m = new Map()));
  return m;
}

function trackInput(id, cmd, text) {
  const m = inputsOf(id);
  if (!m.has(cmd)) m.set(cmd, {text, phase: 'queued', at: Date.now(), missing: 0});
  renderPending();
}

// setPhase records an input event. One replayed from before the page saw
// the message makes no chip.
function setPhase(id, cmd, phase, fresh) {
  const m = inputsOf(id);
  let it = m.get(cmd);
  if (!it) {
    if (!fresh) return;
    it = {text: '', phase, at: 0, missing: 0};
    m.set(cmd, it);
  }
  it.phase = phase;
  it.at = Date.now();
  renderPending();
}

// syncPending merges the console's queue into the chips and retires chips
// whose time is up: started after 3 s, not started after 12 s, and a queued
// or paused chip the queue no longer holds after two lists. The console keeps
// a message the Host released untyped (dropped), so that chip stays while the
// queue holds it.
function syncPending() {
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

const chipEls = new Map();
function renderPending() {
  const box = $('pending');
  const id = app.route.kind === 'session' ? app.route.id : '';
  const items = id ? [...inputsOf(id)] : [];
  const keep = new Set();
  items.forEach(([cmd, it], i) => {
    const key = id + '\n' + cmd;
    let el = chipEls.get(key);
    if (!el) {
      el = h('div', {class: 'pchip'}, h('span', {class: 'phase'}), h('span', {class: 'pchip-text'}),
        h('button', {type: 'button', 'aria-label': 'Dismiss', onclick: () => {
          inputsOf(id).delete(cmd);
          renderPending();
        }}, icon('x')));
      chipEls.set(key, el);
    }
    keep.add(key);
    const [label, hint] = PHASES[it.phase] || [it.phase, ''];
    el.className = 'pchip ' + it.phase;
    el.title = hint;
    el.children[0].textContent = label;
    el.children[1].textContent = it.text.replace(/\s+/g, ' ').trim() || 'Message';
    el.children[2].hidden = it.phase !== 'not_started';
    if (box.children[i] !== el) box.insertBefore(el, box.children[i] || null);
  });
  for (const [key, el] of chipEls) {
    if (!keep.has(key)) {
      el.remove();
      chipEls.delete(key);
    }
  }
}

// ---------- header, status bar, needs-you card, TUI draft ----------

function renderHeader() {
  const r = app.route, s = routeInfo(), v = app.view;
  const title = r.kind === 'new' ? 'New session' : (s && s.title) || 'New session';
  $('title').textContent = title;
  document.title = title + ' · tuidoc';
  const chips = [];
  if (s) {
    chips.push(h('span', {class: 'chip', text: agentLabel(s.preset)}));
    chips.push(h('span', {class: 'chip', title: s.cwd}, icon('folder'), base(s.cwd)));
  }
  $('chips').replaceChildren(...chips);

  const inSession = r.kind === 'session' && !!s;
  $('view-seg').hidden = !inSession;
  for (const b of $('view-seg').children) b.setAttribute('aria-pressed', String(!!v && b.dataset.view === v.mode));
  $('menu').hidden = !inSession;
  $('restart').disabled = !(s && s.running);
  $('terminate').disabled = !(s && s.running);

  const down = s && !s.running && !isStarting(s.session);
  $('banner').hidden = !down;
  if (down) {
    $('banner-text').replaceChildren(h('b', {text: agentLabel(s.preset) + ' is not running.'}), ' Start it again, or send a message, to go on here: the CLI starts afresh and the history above stays.');
  }
}

// renderStatus draws the status bar's state and Stop.
function renderStatus() {
  const s = routeInfo();
  const st = statusOf(s);
  $('status').hidden = !s;
  $('status-dot').className = 'dot ' + st.kind;
  $('status-text').replaceChildren(h('b', {text: st.label}), s && s.running && s.msg ? ' · ' + s.msg : '');
  $('status').title = s && s.msg ? st.label + ': ' + s.msg : st.label;
  $('stop').hidden = !(app.route.kind === 'session' && s);
  $('stop').disabled = !(s && s.running && (s.state === 'working' || s.state === 'blocked'));
}

const liveOf = v => (v && v.mode === 'gui' && v.model ? v.model.live : null);

function trimRows(rows) {
  let a = 0, b = rows.length;
  while (a < b && blankRow(rows[a])) a++;
  while (b > a && blankRow(rows[b - 1])) b--;
  return rows.slice(a, b);
}

// The needs-you card shows while the agent is blocked or the screen holds a
// dialog: the agent's message, the dialog's rows (in the GUI), and keys.
let needsJSON = '';
function renderNeeds() {
  const s = routeInfo(), v = app.view, live = liveOf(v);
  const rows = live && live.dialog ? trimRows(live.dialog) : [];
  const blocked = !!s && s.running && s.state === 'blocked';
  $('needs').hidden = !(blocked || rows.length);
  if ($('needs').hidden) return;
  const who = agentLabel(s ? s.preset : v.model.agent);
  $('needs-title').textContent = blocked ? who + ' needs you' : live.alt ? who + ' shows a full-screen view' : who + ' shows a dialog';
  $('needs-kind').hidden = !(blocked && BLOCKED[s.blocked]);
  $('needs-kind').textContent = blocked ? BLOCKED[s.blocked] || '' : '';
  $('needs-msg').textContent = blocked && s.msg ? s.msg : 'Answer with the keys here, or open the TUI.';
  const json = JSON.stringify(rows);
  if (json !== needsJSON) {
    needsJSON = json;
    $('needs-rows').replaceChildren(...rows.map(r => rowNode(r.s)));
  }
  $('needs-rows').hidden = !rows.length;
}

// renderDraft shows text typed into the TUI's composer and not sent: a
// message from here waits until that composer is empty.
function renderDraft() {
  const live = liveOf(app.view);
  const draft = live && live.draft ? live.draft.trim() : '';
  $('tui-draft').hidden = !draft;
  $('tui-draft-text').textContent = draft;
  $('tui-draft-text').title = draft;
}

function renderStage() {
  const r = app.route, v = app.view, s = routeInfo();
  const missing = r.kind === 'session' && app.loaded && !s && !isStarting(r.id);
  $('welcome').hidden = r.kind !== 'new';
  $('missing').hidden = !missing;
  $('gui').hidden = !(v && !missing && v.mode === 'gui');
  $('tui').hidden = !(v && !missing && v.mode === 'tui');
  $('tui-agent').textContent = s ? agentLabel(s.preset) : 'agent';
  document.querySelector('.dock').hidden = missing;
  if ($('composer').classList.toggle('compact', !!v && v.mode === 'tui') !== composerCompact) {
    composerCompact = !composerCompact;
    autosize();
  }
  if (r.kind === 'new') renderAgentCards();
  updateJump();
}

function renderAgentCards() {
  const box = $('agent-cards');
  if (box.childElementCount !== app.presets.size) {
    box.replaceChildren(...[...app.presets.values()].map(p => h('button', {
      class: 'agent-card', type: 'button', 'data-preset': p.name, disabled: !p.installed, title: p.notes,
      onclick: () => {
        choosePreset(p.name);
        $('input').focus();
      },
    }, h('span', {class: 'agent-logo ' + p.name, text: logoText(p.name)}), h('b', {text: agentLabel(p.name)}),
    h('span', {text: p.installed ? p.bin : p.bin + ' is not on PATH'}))));
  }
  for (const card of box.children) card.setAttribute('aria-pressed', String(card.dataset.preset === app.draft.preset));
}

function renderAll() {
  renderList();
  renderHeader();
  renderStatus();
  renderStage();
  renderNeeds();
  renderDraft();
  renderComposer();
  renderPending();
  invalidate();
}

// ---------- the composer ----------

let draftID = crypto.randomUUID();
let sending = false;
let composerCompact = false;

// fill replaces a select's options unless it is in use or already shows
// them, so the list poll never closes an open select.
function fill(sel, opts, value) {
  const key = opts.map(o => o.value).join('\n') + '\n=' + value;
  if (document.activeElement === sel || sel.dataset.key === key) return;
  sel.replaceChildren(...opts);
  sel.value = value;
  sel.dataset.key = key;
}

function renderComposer() {
  const r = app.route, s = routeInfo(), isNew = r.kind === 'new';
  $('preset-picker').hidden = !isNew;
  $('cwd-picker').hidden = !isNew;
  if (isNew) {
    fill($('preset'), [...app.presets.values()].map(p => h('option', {value: p.name, text: agentLabel(p.name), disabled: !p.installed})), app.draft.preset);
  }
  const name = isNew ? app.draft.preset : s && s.preset;
  const who = name ? agentLabel(name) : 'the agent';
  const compact = !!app.view && app.view.mode === 'tui';
  $('input').placeholder = isNew ? 'Ask ' + who + ' to start on something'
    : compact ? 'Queue a message for ' + who + ' (typed when its TUI is at rest)' : 'Message ' + who;
  // Messages wait for the program's own status reports (OSC 7501): until the
  // first one, nothing is typed, while the TUI view takes keys at once.
  const waiting = !isNew && !!s && s.running && !s.ready && s.state !== 'blocked';
  $('ready-hint').hidden = !waiting;
  if (waiting) {
    $('ready-hint-text').textContent = who + ' has not reported its status through OSC 7501 yet, so messages from here wait. ' +
      'Some CLIs never report it: use the TUI view to type into them directly.';
  }
  updateSend();
}

function updateSend() {
  const ok = !!$('input').value.trim() && !sending && (app.route.kind !== 'new' || !!$('cwd').value.trim());
  $('send').disabled = !ok;
}

function autosize() {
  const t = $('input');
  t.style.height = 'auto';
  if (!$('composer').classList.contains('compact')) t.style.height = t.scrollHeight + 'px';
}

function choosePreset(name) {
  app.draft.preset = name;
  renderStage();
  renderComposer();
}

async function send() {
  const text = $('input').value;
  if (!text.trim() || sending) return;
  sending = true;
  updateSend();
  const cmd = draftID;
  try {
    let id;
    if (app.route.kind === 'new') {
      const d = app.draft;
      const r = await api('POST', '/api/sessions', {preset: d.preset, cwd: $('cwd').value.trim()});
      id = r.session;
      app.starting.set(id, Date.now());
      location.hash = '#/s/' + id;
    } else {
      id = app.route.id;
      const s = info(id);
      if (s && !s.running && !isStarting(id)) {
        await api('POST', '/api/sessions', {session: id, preset: s.preset, cwd: s.cwd});
        app.starting.set(id, Date.now());
      }
    }
    await api('POST', '/api/sessions/' + id + '/input', {command_id: cmd, text});
    trackInput(id, cmd, text);
    if ($('input').value === text) {
      $('input').value = '';
      draftID = crypto.randomUUID();
      autosize();
    }
    refreshSoon();
  } catch (err) {
    if (!$('input').value) {
      $('input').value = text;
      autosize();
    }
    toast('Could not send the message', err.message);
  } finally {
    sending = false;
    updateSend();
  }
}

async function resume(s) {
  app.starting.set(s.session, Date.now());
  renderHeader();
  try {
    await api('POST', '/api/sessions', {session: s.session, preset: s.preset, cwd: s.cwd});
    refreshSoon();
  } catch (err) {
    app.starting.delete(s.session);
    renderHeader();
    toast('Could not start ' + agentLabel(s.preset), err.message);
  }
}

// ---------- menu ----------

function closeMenu() {
  $('menu-pop').hidden = true;
  $('menu-btn').setAttribute('aria-expanded', 'false');
}

// ---------- wiring ----------

function wire() {
  for (const i of document.querySelectorAll('i[data-icon]')) i.replaceWith(icon(i.dataset.icon));
  for (const k of document.querySelectorAll('[data-keys]')) k.replaceChildren(...keyButtons());

  addEventListener('hashchange', onRoute);
  $('menu-toggle').onclick = () => $('app').classList.toggle('nav-open');
  $('sidebar').addEventListener('click', e => {
    if (e.target.closest('a')) $('app').classList.remove('nav-open');
  });
  $('scrim').onclick = () => $('app').classList.remove('nav-open');

  for (const b of $('view-seg').children) b.onclick = () => app.view && setMode(app.view, b.dataset.view);
  addEventListener('keydown', e => {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'j' && app.view && routeInfo()) {
      e.preventDefault();
      e.stopPropagation();
      setMode(app.view, app.view.mode === 'gui' ? 'tui' : 'gui');
    }
    if (e.key === 'Escape' && !$('menu-pop').hidden) closeMenu();
  }, true);
  $('stop').onclick = async () => {
    const s = routeInfo();
    if (!s) return;
    try {
      const r = await api('POST', '/api/sessions/' + s.session + '/stop');
      if (r && !r.sent) toast('Nothing to stop', agentLabel(s.preset) + ' is not working.', 'info');
    } catch (err) {
      toast('Could not stop ' + agentLabel(s.preset), err.message);
    }
  };
  $('menu-btn').onclick = e => {
    e.stopPropagation();
    const open = $('menu-pop').hidden;
    $('menu-pop').hidden = !open;
    $('menu-btn').setAttribute('aria-expanded', String(open));
  };
  addEventListener('click', e => {
    if (!$('menu').contains(e.target)) closeMenu();
  });
  $('restart').onclick = async () => {
    closeMenu();
    const s = routeInfo();
    if (!s) return;
    app.starting.set(s.session, Date.now());
    try {
      await api('POST', '/api/sessions/' + s.session + '/terminate');
      await api('POST', '/api/sessions', {session: s.session, preset: s.preset, cwd: s.cwd});
      toast('Restarting ' + agentLabel(s.preset), 'The CLI starts afresh; the history here stays.', 'info');
      refreshSoon();
    } catch (err) {
      app.starting.delete(s.session);
      toast('Could not restart ' + agentLabel(s.preset), err.message);
    }
  };
  $('terminate').onclick = async () => {
    closeMenu();
    const s = routeInfo();
    if (!s) return;
    const who = agentLabel(s.preset);
    if (!(await confirmDialog('Terminate ' + who + '?', 'The process ends now, even mid-turn. Start again runs the CLI afresh; the history here stays.', 'Terminate'))) return;
    try {
      await api('POST', '/api/sessions/' + s.session + '/terminate');
      refreshSoon();
    } catch (err) {
      toast('Could not terminate ' + who, err.message);
    }
  };
  $('resume').onclick = () => {
    const s = routeInfo();
    if (s) resume(s);
  };

  $('gui').addEventListener('scroll', () => {
    if (!app.view) return;
    app.view.stick = atBottom();
    updateJump();
  }, {passive: true});
  // A reader at the bottom stays there when the column shrinks (the
  // needs-you card or a chip appears) or the conversation grows (a detail
  // opens).
  const keep = new ResizeObserver(() => {
    const g = $('gui');
    if (app.view && app.view.stick) g.scrollTop = g.scrollHeight;
  });
  keep.observe($('gui'));
  keep.observe($('doc'));
  $('jump').onclick = () => {
    const g = $('gui');
    g.scrollTop = g.scrollHeight;
    if (app.view) app.view.stick = true;
    updateJump();
  };

  const input = $('input');
  input.addEventListener('input', () => {
    draftID = crypto.randomUUID();
    autosize();
    updateSend();
  });
  input.addEventListener('keydown', e => {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && e.keyCode !== 229) {
      e.preventDefault();
      send();
    }
  });
  $('composer').addEventListener('submit', e => {
    e.preventDefault();
    send();
  });
  $('cwd').addEventListener('input', () => {
    app.draft.cwd = $('cwd').value;
    updateSend();
  });
  $('preset').onchange = () => choosePreset($('preset').value);
}

async function boot() {
  wire();
  while (!app.config) {
    try {
      app.config = await api('GET', '/api/config');
    } catch (err) {
      toast('The console is unreachable', err.message);
      await new Promise(resolve => setTimeout(resolve, 2000));
    }
  }
  const rank = p => (PRESET_ORDER.includes(p.name) ? PRESET_ORDER.indexOf(p.name) : PRESET_ORDER.length);
  const presets = app.config.presets.slice().sort((a, b) => (b.installed - a.installed) || (rank(a) - rank(b)) || a.name.localeCompare(b.name));
  for (const p of presets) app.presets.set(p.name, p);
  app.draft = {preset: presets[0].name, cwd: app.config.cwd};
  $('cwd').value = app.config.cwd;
  onRoute();
  await refresh();
  setInterval(refresh, 1500);
}

boot();
