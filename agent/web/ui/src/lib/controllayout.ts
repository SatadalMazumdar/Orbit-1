// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's layout (PROTOCOL 55.2): one JSON object that says how the screen looks and what is on it — its
// theme (a built-in one by name, single colours over it), the columns and the blocks in each, when it rests on the
// clock alone, and what may take the whole screen (calls, agents' questions, new notifications). Settings → General →
// Control screen imports and exports it as a file; the agent keeps it (config.ControlScreen.Layout, the same rules
// as here: internal/config/controllayout.go) and the open screen picks a change up within two seconds. Everything
// here is pure and covered by test/controllayout.test.ts.

export const BLOCKS = ['clock', 'status', 'media', 'volume', 'shortcuts', 'home', 'voice', 'phones', 'notifications'] as const;
export type Block = (typeof BLOCKS)[number];
// What each block is, for the file's reader (the exported file carries them under "_blocks").
export const BLOCK_HELP: Record<Block, string> = {
  clock: 'The time and the date',
  status: 'What is switched on now (Do Not Disturb, Coding mode, the next routine)',
  media: 'What is playing, its art and Previous / Play / Next',
  volume: "This PC's volume",
  shortcuts: "Home's shortcuts, Do Not Disturb, Coding mode and Lock PC",
  home: "Your home's lights, plugs and switches",
  voice: 'Listen (dictation) and Record',
  phones: "The phones' batteries, Ring and Find",
  notifications: 'The latest notifications',
};

export const COLOR_KEYS = ['bg', 'surface', 'text', 'muted', 'accent', 'accentText'] as const;
export type ColorKey = (typeof COLOR_KEYS)[number];
export type Colors = Partial<Record<ColorKey, string>>;

export interface Column { width: number; blocks: Block[] }
export interface Layout {
  name: string;
  theme: string; // a THEMES id; "orbit" follows the Orbit window's own colours
  colors: Colors; // single colours over the theme, "#rrggbb"
  glow: boolean; // the page takes the colour of the art that plays
  columns: Column[]; // 1 to MAX_COLUMNS, left to right; width: its share of the display
  idle: { after: number }; // seconds without a touch or the pointer until only the clock shows; 0 never
  takeover: { calls: boolean; agents: boolean; notifications: boolean; seconds: number }; // what takes the whole screen; seconds: how long a notification stays
  clock: { seconds: boolean; hour12: boolean | null }; // hour12 null: as this PC's region has it
}

export const MAX_COLUMNS = 4, MAX_NAME = 64, MAX_IDLE = 86400, MIN_STAY = 3, MAX_STAY = 60;

export interface Theme { id: string; label: string; light?: boolean; colors: Colors }
// "orbit" has no colours of its own: the screen follows the Orbit window's theme and accent.
export const THEMES: Theme[] = [
  { id: 'orbit', label: 'Orbit', colors: {} },
  { id: 'midnight', label: 'Midnight', colors: { bg: '#000000', surface: '#0b0b0d', text: '#f4f4f5', muted: '#9a9aa3', accent: '#f4f4f5', accentText: '#09090b' } },
  { id: 'ember', label: 'Ember', colors: { bg: '#120b08', surface: '#1d130f', text: '#fbf1ea', muted: '#b9a498', accent: '#ff8a4c', accentText: '#1f0d04' } },
  { id: 'aurora', label: 'Aurora', colors: { bg: '#061014', surface: '#0d1b21', text: '#e8fbff', muted: '#8cadb8', accent: '#5eead4', accentText: '#042f2e' } },
  { id: 'violet', label: 'Violet', colors: { bg: '#0c0a14', surface: '#161220', text: '#f5f3ff', muted: '#a8a1c4', accent: '#a78bfa', accentText: '#1b0f38' } },
  { id: 'forest', label: 'Forest', colors: { bg: '#080f0a', surface: '#101a13', text: '#effaf1', muted: '#94ad9a', accent: '#86efac', accentText: '#052e16' } },
  { id: 'paper', label: 'Paper', light: true, colors: { bg: '#f3efe6', surface: '#fffdf8', text: '#1c1917', muted: '#6b635c', accent: '#1c1917', accentText: '#fffdf8' } },
];
export const themeOf = (id: string) => THEMES.find((t) => t.id === id) || THEMES[0];

export const defaultLayout = (): Layout => ({
  name: '', theme: 'orbit', colors: {}, glow: true,
  columns: [
    { width: 20, blocks: ['clock', 'status', 'media', 'volume'] },
    { width: 36, blocks: ['shortcuts', 'home'] },
    { width: 21, blocks: ['voice', 'phones', 'notifications'] },
  ],
  idle: { after: 60 },
  takeover: { calls: true, agents: true, notifications: true, seconds: 8 },
  clock: { seconds: false, hour12: null },
});

const HEX = /^#[0-9a-f]{6}$/i;
const isObj = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v);
const hasCtl = (s: string) => /[\u0000-\u001f\u007f]/.test(s);

// checkLayout: v as a layout, strictly: what a file may say. Fields left out take the default; a field that is there
// and wrong is an error that names it ("columns[1].blocks[2]: …"), so a typo isn't silently dropped. Keys this
// version doesn't know are ignored (a newer file, "_blocks" and other notes).
export function checkLayout(v: unknown): { layout: Layout; error: '' } | { layout: null; error: string } {
  const bad = (error: string) => ({ layout: null, error });
  if (!isObj(v)) return bad('The file must hold one JSON object');
  const d = defaultLayout(), out = defaultLayout();
  if (v.name !== undefined) {
    if (typeof v.name !== 'string' || v.name.length > MAX_NAME || hasCtl(v.name)) return bad(`name: text of at most ${MAX_NAME} characters`);
    out.name = v.name.trim();
  }
  if (v.theme !== undefined) {
    if (typeof v.theme !== 'string' || !THEMES.some((t) => t.id === v.theme)) return bad(`theme: one of ${THEMES.map((t) => t.id).join(', ')}`);
    out.theme = v.theme;
  }
  if (v.colors !== undefined) {
    if (!isObj(v.colors)) return bad('colors: an object');
    for (const [k, c] of Object.entries(v.colors)) {
      if (!(COLOR_KEYS as readonly string[]).includes(k)) return bad(`colors.${k}: not a colour of the screen (${COLOR_KEYS.join(', ')})`);
      if (typeof c !== 'string' || !HEX.test(c)) return bad(`colors.${k}: a colour like "#1a2b3c"`);
      out.colors[k as ColorKey] = c.toLowerCase();
    }
  }
  if (v.glow !== undefined) { if (typeof v.glow !== 'boolean') return bad('glow: true or false'); out.glow = v.glow; }
  if (v.columns !== undefined) {
    if (!Array.isArray(v.columns) || !v.columns.length || v.columns.length > MAX_COLUMNS) return bad(`columns: 1 to ${MAX_COLUMNS} columns`);
    const seen = new Set<string>();
    out.columns = [];
    for (const [i, c] of v.columns.entries()) {
      if (!isObj(c)) return bad(`columns[${i}]: an object with "width" and "blocks"`);
      const width = c.width === undefined ? 20 : c.width;
      if (typeof width !== 'number' || !Number.isFinite(width) || width < 1 || width > 100) return bad(`columns[${i}].width: a number from 1 to 100`);
      if (!Array.isArray(c.blocks) || !c.blocks.length) return bad(`columns[${i}].blocks: at least one block`);
      const blocks: Block[] = [];
      for (const [j, b] of c.blocks.entries()) {
        if (typeof b !== 'string' || !(BLOCKS as readonly string[]).includes(b)) return bad(`columns[${i}].blocks[${j}]: one of ${BLOCKS.join(', ')}`);
        if (seen.has(b)) return bad(`columns[${i}].blocks[${j}]: "${b}" is on the screen twice`);
        seen.add(b);
        blocks.push(b as Block);
      }
      out.columns.push({ width: Math.round(width * 100) / 100, blocks });
    }
  }
  if (v.idle !== undefined) {
    if (!isObj(v.idle)) return bad('idle: an object');
    const a = v.idle.after === undefined ? d.idle.after : v.idle.after;
    if (typeof a !== 'number' || !Number.isInteger(a) || a < 0 || a > MAX_IDLE) return bad(`idle.after: whole seconds from 0 (never) to ${MAX_IDLE}`);
    out.idle = { after: a };
  }
  if (v.takeover !== undefined) {
    if (!isObj(v.takeover)) return bad('takeover: an object');
    for (const k of ['calls', 'agents', 'notifications'] as const) {
      const x = v.takeover[k];
      if (x === undefined) continue;
      if (typeof x !== 'boolean') return bad(`takeover.${k}: true or false`);
      out.takeover[k] = x;
    }
    const s = v.takeover.seconds;
    if (s !== undefined) {
      if (typeof s !== 'number' || !Number.isInteger(s) || s < MIN_STAY || s > MAX_STAY) return bad(`takeover.seconds: whole seconds from ${MIN_STAY} to ${MAX_STAY}`);
      out.takeover.seconds = s;
    }
  }
  if (v.clock !== undefined) {
    if (!isObj(v.clock)) return bad('clock: an object');
    if (v.clock.seconds !== undefined) { if (typeof v.clock.seconds !== 'boolean') return bad('clock.seconds: true or false'); out.clock.seconds = v.clock.seconds; }
    const h = v.clock.hour12;
    if (h !== undefined) { if (h !== null && typeof h !== 'boolean') return bad('clock.hour12: true, false or null'); out.clock.hour12 = h; }
  }
  return { layout: out, error: '' };
}

// parseLayout: a layout file's text.
export function parseLayout(text: string): ReturnType<typeof checkLayout> {
  let v: unknown;
  try { v = JSON.parse(text); } catch { return { layout: null, error: 'This isn’t JSON: check the commas, quotes and brackets' }; }
  return checkLayout(v);
}

// normLayout: what the agent sent, as a layout; anything it can't be is the default (an older agent sends none).
export const normLayout = (v: unknown): Layout => checkLayout(v).layout || defaultLayout();

// exportLayout: the layout as a file to edit: every field written out, with notes on what may go where.
export function exportLayout(l: Layout): string {
  return `${JSON.stringify({
    _about: 'An Orbit control screen layout. Edit it and import it in Settings, General, Control screen. Keys that start with _ are notes.',
    _themes: THEMES.map((t) => t.id),
    _colors: `Single colours over the theme, like "#1a2b3c": ${COLOR_KEYS.join(', ')}`,
    _blocks: BLOCK_HELP,
    _columns: `1 to ${MAX_COLUMNS} columns, left to right. width is a column's share of the display. Each block goes on the screen once at most.`,
    _idle: 'after: seconds without a touch or the pointer until only the clock shows. 0: never.',
    _takeover: `What takes the whole screen. seconds: how long a new notification stays (${MIN_STAY} to ${MAX_STAY}).`,
    ...l,
  }, null, 2)}\n`;
}

// ---- colours ---------------------------------------------------------------------------------------------------

const rgb = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
// mix: a of the way from x to y (0 is x, 1 is y), "#rrggbb".
export function mix(x: string, y: string, a: number): string {
  const p = rgb(x), q = rgb(y);
  return `#${p.map((c, i) => Math.round(c + (q[i] - c) * a).toString(16).padStart(2, '0')).join('')}`;
}

// themeVars: the CSS custom properties the layout's theme sets on the screen (ControlScreen sets them one by one).
// Nothing for "orbit" without colours of its own: the screen then has the Orbit window's theme. A theme gives all
// six colours; "orbit" with a few of the user's fills the rest from Orbit's dark theme, so they always belong
// together. The shades between them (a raised tile, a hairline, faint text) are mixed from the six.
const ORBIT_DARK: Required<Colors> = { bg: '#09090b', surface: '#131316', text: '#fafafa', muted: '#a1a1aa', accent: '#fafafa', accentText: '#09090b' };
export function themeVars(l: Pick<Layout, 'theme' | 'colors'>): Record<string, string> {
  const t = themeOf(l.theme);
  if (!Object.keys(t.colors).length && !Object.keys(l.colors).length) return {};
  const c = { ...ORBIT_DARK, ...t.colors, ...l.colors };
  return {
    '--bg': c.bg, '--surface': c.surface, '--raised': mix(c.surface, c.text, 0.05), '--raised-hover': mix(c.surface, c.text, 0.09),
    '--line': mix(c.surface, c.text, 0.1), '--text': c.text, '--muted': c.muted, '--faint': mix(c.muted, c.bg, 0.22),
    '--accent': c.accent, '--accent-text': c.accentText,
  };
}

// ---- what shows --------------------------------------------------------------------------------------------------

// A column as the screen draws it: its blocks in order, with the shortcuts and the home's devices (wherever they
// are in it) as one deck where the first of them stands, so their tiles share one grid.
export type Part = { kind: 'block'; block: Exclude<Block, 'shortcuts' | 'home'> } | { kind: 'deck'; groups: ('shortcuts' | 'home')[] };
export function columnParts(c: Column): Part[] {
  const groups = c.blocks.filter((b): b is 'shortcuts' | 'home' => b === 'shortcuts' || b === 'home');
  const out: Part[] = [];
  let placed = false;
  for (const b of c.blocks) {
    if (b === 'shortcuts' || b === 'home') { if (!placed) { out.push({ kind: 'deck', groups }); placed = true; } }
    else out.push({ kind: 'block', block: b });
  }
  return out;
}

// gridColumns: the columns' widths as a CSS grid-template-columns value.
export const gridColumns = (l: Pick<Layout, 'columns'>) => l.columns.map((c) => `minmax(0, ${c.width}fr)`).join(' ');

// resting: only the clock shows — the layout says so (idle.after), nobody touched the screen or moved the pointer
// over it for that long, and nothing has taken the screen over.
export const resting = (after: number, lastTouch: number, now: number, taken: boolean) => after > 0 && !taken && now - lastTouch >= after * 1000;

// The choices Settings offers for idle.after (the file may hold any number of seconds).
export const IDLE_CHOICES: [number, string][] = [[0, 'Never'], [30, 'After 30 seconds'], [60, 'After a minute'], [300, 'After 5 minutes'], [900, 'After 15 minutes']];
