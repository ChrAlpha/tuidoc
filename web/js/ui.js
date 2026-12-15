// Toasts and the confirmation dialog.

import {$, h, icon} from './dom.js';

// A toast repeated within 4 s is shown once: a failing poll or a burst of keys
// reports its error once.
const toasted = new Map();
export function toast(title, detail, kind = 'error') {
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

export function confirmDialog(title, text, ok) {
  const d = $('dialog');
  $('dialog-title').textContent = title;
  $('dialog-text').textContent = text;
  $('dialog-ok').textContent = ok;
  d.returnValue = '';
  d.showModal();
  $('dialog-ok').focus();
  return new Promise(resolve => d.addEventListener('close', () => resolve(d.returnValue === 'ok'), {once: true}));
}

