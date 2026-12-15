// The dock above the composer: the jump button, the needs-you card, the
// TUI's unsent draft and the pending input chips.

import {$, h, icon} from './dom.js';
import {agentLabel, BLOCKED, PHASES} from './labels.js';
import {rowNode, trimRows} from './screen.js';
import {app, inputsOf, routeInfo} from './state.js';

export function updateJump() {
  const v = app.view;
  $('jump').hidden = !(v && v.mode === 'gui' && v.model && !v.stick);
}

const chipEls = new Map();
export function renderPending() {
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

const liveOf = v => (v && v.mode === 'gui' && v.model ? v.model.live : null);

// The needs-you card shows while the agent is blocked or the screen holds a
// dialog: the agent's message, the dialog's rows (in the GUI), and keys.
let needsJSON = '';
export function renderNeeds() {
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
export function renderDraft() {
  const live = liveOf(app.view);
  const draft = live && live.draft ? live.draft.trim() : '';
  $('tui-draft').hidden = !draft;
  $('tui-draft-text').textContent = draft;
  $('tui-draft-text').title = draft;
}

