// The GUI view: the session's screen document drawn as a conversation.

import {$, h} from './dom.js';
import {renderDraft, renderNeeds, updateJump} from './dock.js';
import {logoText} from './labels.js';
import {stream} from './net.js';
import {app, info, statusOf} from './state.js';
import {turnNode} from './turns.js';

/** @typedef {import('./types.js').Doc} Doc */
/** @typedef {import('./types.js').DocUpdate} DocUpdate */
/** @typedef {import('./types.js').Turn} Turn */
/** @typedef {import('./state.js').View} View */

// Go encodes an empty slice as null; the document's lists are made lists
// here, once.
/** @param {Turn} t */
function turnOf(t) {
  t.items = t.items || [];
  return t;
}

// openDoc streams the session's document: a doc event carries all of it (on
// connect and after every reconnect), an update event the turns that are new
// or changed, the turn order, the header when it changed, and the live parts
// of the screen.
/** @param {View} v */
export function openDoc(v) {
  // The conversation drawn so far is another session's or stale: it goes
  // now, before this stream's first document can arrive, which on loopback
  // can be sooner than the next frame.
  v.model = null;
  v.drawn = new Map();
  v.headJSON = '';
  $('doc-head').replaceChildren();
  $('turns').replaceChildren();
  v.stick = true;
  v.doc = stream('/api/sessions/' + v.id + '/doc', {
    doc: /** @param {Doc} d */ d => {
      d.turns = (d.turns || []).map(turnOf);
      v.model = d;
      invalidate(true);
    },
    update: /** @param {DocUpdate} u */ u => {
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

let raf = 0;
// invalidate schedules a render of the GUI; dirty marks the model changed.
export function invalidate(dirty) {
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
/** @param {View} v @param {Doc} m */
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
/** @param {View} v @param {Doc} m */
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
/** @param {Doc} m @param {string} kind */
function renderLiveLine(m, kind) {
  const text = (m.live && m.live.status) || (kind === 'working' ? 'Working' : '');
  const el = $('live-line');
  el.hidden = !text;
  if (text && el.textContent !== text) el.replaceChildren(h('span', {class: 'shimmer', text}));
}

const atBottom = () => {
  const g = $('gui');
  return g.scrollHeight - g.scrollTop - g.clientHeight < 32;
};

export function wireGui() {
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
}
