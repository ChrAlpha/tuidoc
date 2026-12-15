// tuidoc console page: the sessions on the left, the selected session in the
// middle as a GUI or as its real TUI in xterm.js, and a composer that queues
// messages through the console. The GUI renders the session's screen document
// (/doc: turns of a user message, assistant prose, tool calls and notices,
// read off the terminal's rows) as a chat. Native ES modules, no build step.

import {renderComposer, wireComposer} from './composer.js';
import {renderDraft, renderNeeds, renderPending} from './dock.js';
import {$, encoder, h, icon} from './dom.js';
import {invalidate, wireGui} from './gui.js';
import {KEYS, PRESET_ORDER} from './labels.js';
import {api} from './net.js';
import {renderHeader, renderList, renderStage, renderStatus, wireShell} from './shell.js';
import {app, onRender, refresh, routeInfo} from './state.js';
import {sendKeys} from './term.js';
import {toast} from './ui.js';
import {onRoute, setMode} from './view.js';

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

function keyButtons() {
  return [
    ...KEYS.map(k => h('button', {class: 'kbd', type: 'button', 'aria-label': k.aria || k.label, onclick: () => app.view && sendKeys(app.view.id, encoder.encode(k.seq))},
      k.icon && icon(k.icon), k.label)),
    h('span', {class: 'spacer'}),
    h('button', {class: 'btn btn-outline btn-small', type: 'button', onclick: () => app.view && setMode(app.view, 'tui')}, icon('terminal'), 'Open TUI'),
  ];
}

function wire() {
  for (const i of document.querySelectorAll(/** @type {'i'} */ ('i[data-icon]'))) i.replaceWith(icon(i.dataset.icon));
  for (const k of document.querySelectorAll('[data-keys]')) k.replaceChildren(...keyButtons());

  addEventListener('hashchange', onRoute);
  for (const b of $('view-seg').children) b.onclick = () => app.view && setMode(app.view, b.dataset.view);
  addEventListener('keydown', e => {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'j' && app.view && routeInfo()) {
      e.preventDefault();
      e.stopPropagation();
      setMode(app.view, app.view.mode === 'gui' ? 'tui' : 'gui');
    }
  }, true);
  wireShell();
  wireGui();
  wireComposer();
}

async function boot() {
  onRender(renderAll);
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
  const presets = app.config.presets.slice().sort((a, b) => (Number(b.installed) - Number(a.installed)) || (rank(a) - rank(b)) || a.name.localeCompare(b.name));
  for (const p of presets) app.presets.set(p.name, p);
  app.draft = {preset: presets[0].name, cwd: app.config.cwd};
  $('cwd').value = app.config.cwd;
  onRoute();
  await refresh();
  setInterval(refresh, 1500);
}

boot();
