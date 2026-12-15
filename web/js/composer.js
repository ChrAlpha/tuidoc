// The composer: the message box, the new session's CLI and cwd, and sending.

import {$, h} from './dom.js';
import {agentLabel} from './labels.js';
import {api} from './net.js';
import {app, info, isStarting, refreshSoon, render, routeInfo, trackInput} from './state.js';
import {toast} from './ui.js';

let draftID = crypto.randomUUID();
export const newDraft = () => {
  draftID = crypto.randomUUID();
};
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

export function renderComposer() {
  const r = app.route, s = routeInfo(), isNew = r.kind === 'new';
  $('preset-picker').hidden = !isNew;
  $('cwd-picker').hidden = !isNew;
  if (isNew) {
    fill($('preset'), [...app.presets.values()].map(p => h('option', {value: p.name, text: agentLabel(p.name), disabled: !p.installed})), app.draft.preset);
  }
  const name = isNew ? app.draft.preset : s && s.preset;
  const who = name ? agentLabel(name) : 'the agent';
  const compact = !!app.view && app.view.mode === 'tui';
  if ($('composer').classList.toggle('compact', compact) !== composerCompact) {
    composerCompact = compact;
    autosize();
  }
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

export function autosize() {
  const t = $('input');
  t.style.height = 'auto';
  if (!$('composer').classList.contains('compact')) t.style.height = t.scrollHeight + 'px';
}

export function choosePreset(name) {
  app.draft.preset = name;
  render();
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

export async function resume(s) {
  app.starting.set(s.session, Date.now());
  render();
  try {
    await api('POST', '/api/sessions', {session: s.session, preset: s.preset, cwd: s.cwd});
    refreshSoon();
  } catch (err) {
    app.starting.delete(s.session);
    render();
    toast('Could not start ' + agentLabel(s.preset), err.message);
  }
}

export function wireComposer() {
  const input = $('input');
  input.addEventListener('input', () => {
    newDraft();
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
