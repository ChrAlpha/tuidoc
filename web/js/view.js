// Routing and the open session: its event stream, and the stream of the
// view it shows.

import {autosize, newDraft} from './composer.js';
import {$} from './dom.js';
import {openDoc} from './gui.js';
import {agentLabel} from './labels.js';
import {stream} from './net.js';
import {app, info, refreshSoon, render, setPhase} from './state.js';
import {closeMenu} from './shell.js';
import {closeTerm, openTerm} from './term.js';
import {toast} from './ui.js';

/** @typedef {import('./types.js').SessionEvent} SessionEvent */
/** @typedef {import('./state.js').View} View */

export function onRoute() {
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
    newDraft();
  }
  $('app').classList.remove('nav-open');
  render();
  if (switched && app.view) openShown(app.view);
}

/** @param {string} id */
function openView(id) {
  /** @type {View} */
  const v = {
    id,
    mode: localStorage.getItem('tuidoc.view.' + id) === 'tui' ? 'tui' : 'gui',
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
/** @param {View} v */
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
/** @param {View} v @param {'gui' | 'tui'} mode */
export function setMode(v, mode) {
  if (v.mode === mode) return;
  v.mode = mode;
  localStorage.setItem('tuidoc.view.' + v.id, mode);
  if (v.term) closeTerm(v);
  if (v.doc) v.doc.close();
  v.doc = null;
  render();
  openShown(v);
  if (mode === 'gui') $('input').focus();
}

// The events of the open session: input phases, notices, and a nudge to
// refresh the list, which carries the status. A reconnect replays from the
// start; a new host is a restarted console.
/** @param {View} v @param {SessionEvent} e */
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

