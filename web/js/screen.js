// Terminal colors and rows: the TUI view's palette, and the spans of the
// screen document drawn on the light page.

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
export const MONO = '"SF Mono", "JetBrains Mono", "Cascadia Mono", Menlo, Consolas, "DejaVu Sans Mono", "Liberation Mono", monospace';

export const THEME = {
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
export function rowNode(spans) {
  const el = document.createElement('div');
  el.className = 'r';
  if (spans) for (const s of spans) el.append(spanNode(s));
  return el;
}

// blankRow reports whether a row shows nothing: no text and no background.
const blankRow = row => !row.s || row.s.every(s => !s.t.trim() && !s.bg && !((s.a || 0) & A.inverse));

// trimRows drops the blank rows around a dialog.
export function trimRows(rows) {
  let a = 0, b = rows.length;
  while (a < b && blankRow(rows[a])) a++;
  while (b > a && blankRow(rows[b - 1])) b--;
  return rows.slice(a, b);
}

