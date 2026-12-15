// A turn of the screen document as the conversation shows it: the user's
// message, the assistant's prose, tool calls, notices and raw rows.

import {h, icon, langOf} from './dom.js';
import {rowNode} from './screen.js';
import {toast} from './ui.js';

/** @typedef {import('./types.js').Block} Block */
/** @typedef {import('./types.js').Inline} Inline */
/** @typedef {import('./types.js').Item} Item */
/** @typedef {import('./types.js').Span} Span */
/** @typedef {import('./types.js').Turn} Turn */
/** @typedef {import('./state.js').View} View */

// disclosure wires a row that opens a body after the demo's collapse section
// (grid rows 0fr to 1fr). The open state lives in v.open under key, so it
// outlives a redraw of the turn; the body is built when first opened.
/** @param {View} v @param {string} key @param {HTMLElement} row @param {() => Node} make @param {boolean} dflt */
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
/** @param {Turn} t */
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

/** @param {View} v @param {Turn} t */
export function turnNode(v, t) {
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

/** @param {View} v @param {{kind: string, item?: Item, items?: Item[]}} seg */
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

/** @param {View} v @param {Turn} t */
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

/** @param {Block[]} blocks */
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

/** @param {Block[]} blocks */
function proseNode(blocks) {
  const el = h('div', {class: 'prose', lang: langOf(blocksText(blocks))});
  for (const b of blocks) el.append(blockNode(b));
  return el;
}

// Go encodes an empty list of a block as null, hence the || [].
/** @param {Block} b @returns {HTMLElement} */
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
/** @param {Block[] | null} blocks */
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

/** @param {Inline[] | null | undefined} c */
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
/** @param {(Span[] | null)[]} lines */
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
/** @param {View} v @param {Item} it @returns {HTMLElement} */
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
/** @param {Item} it */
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

/** @param {Item} it */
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

/** @param {Item[]} items */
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

/** @param {View} v @param {Item[]} items */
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

