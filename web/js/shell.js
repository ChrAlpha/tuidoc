// The page's frame: the sessions list, the header and its menu, the status
// bar and which view the stage shows.

import {confirmDialog, toast} from './ui.js';
import {$, ago, base, h, icon} from './dom.js';
import {choosePreset, resume} from './composer.js';
import {updateJump} from './dock.js';
import {agentLabel, logoText} from './labels.js';
import {api} from './net.js';
import {app, isStarting, refreshSoon, routeInfo, statusOf} from './state.js';

const itemEls = new Map();
export function renderList() {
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

export function renderHeader() {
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
export function renderStatus() {
  const s = routeInfo();
  const st = statusOf(s);
  $('status').hidden = !s;
  $('status-dot').className = 'dot ' + st.kind;
  $('status-text').replaceChildren(h('b', {text: st.label}), s && s.running && s.msg ? ' · ' + s.msg : '');
  $('status').title = s && s.msg ? st.label + ': ' + s.msg : st.label;
  $('stop').hidden = !(app.route.kind === 'session' && s);
  $('stop').disabled = !(s && s.running && (s.state === 'working' || s.state === 'blocked'));
}

export function renderStage() {
  const r = app.route, v = app.view, s = routeInfo();
  const missing = r.kind === 'session' && app.loaded && !s && !isStarting(r.id);
  $('welcome').hidden = r.kind !== 'new';
  $('missing').hidden = !missing;
  $('gui').hidden = !(v && !missing && v.mode === 'gui');
  $('tui').hidden = !(v && !missing && v.mode === 'tui');
  $('tui-agent').textContent = s ? agentLabel(s.preset) : 'agent';
  $('dock').hidden = missing;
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

export function closeMenu() {
  $('menu-pop').hidden = true;
  $('menu-btn').setAttribute('aria-expanded', 'false');
}

export function wireShell() {
  $('menu-toggle').onclick = () => $('app').classList.toggle('nav-open');
  $('sidebar').addEventListener('click', e => {
    if (e.target.closest('a')) $('app').classList.remove('nav-open');
  });
  $('scrim').onclick = () => $('app').classList.remove('nav-open');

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

  addEventListener('keydown', e => {
    if (e.key === 'Escape' && !$('menu-pop').hidden) closeMenu();
  }, true);
}
