// The TUI view: the page's one xterm.js terminal.
import {$, b64, encoder, h, unb64} from './dom.js';
import {api, stream} from './net.js';
import {MONO, THEME} from './screen.js';
import {app} from './state.js';
import {toast} from './ui.js';

// index.html loads xterm.js as a classic script, which defines Terminal; it
// is undefined if that script did not load.
const Terminal = /** @type {any} */ (globalThis).Terminal;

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

export function openTerm(v) {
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

export function closeTerm(v) {
  v.term.close();
  v.term = null;
  tui.session = '';
}

// Keys go out one request at a time, in order.
let keyq = Promise.resolve();
export function sendKeys(id, bytes) {
  const path = '/api/sessions/' + id + '/keys', body = {data: b64(bytes)};
  keyq = keyq.then(() => api('POST', path, body)).catch(err => toast('Could not type into the terminal', err.message));
}

