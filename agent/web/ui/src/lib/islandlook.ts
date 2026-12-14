// SPDX-License-Identifier: GPL-3.0-or-later
// The island's look (docs/SYNC.md 2f): its choices as the agent serves them with their previews' data (GET
// /api/island/look: the same sizes, layouts and colours the islands draw with, so nothing here hard-codes them), the
// look an island config has, what picking a choice sends, and the previews' shapes. Pure functions — tested in
// test/islandlook.test.ts.

import type { Island } from './types';

export interface PRect { x: number; y: number; w: number; h: number }
// PlayerGeom is a player layout's places (platform.playerGeom, logical px from the media part's top).
export interface PlayerGeom {
  h: number; art: PRect; artRad: number; artFlush: boolean; title: PRect; sub: PRect; prog: PRect; progRing: boolean;
  timeL: PRect; timeR: PRect; prev: PRect; play: PRect; next: PRect; gear: PRect; ring: PRect;
}
export interface RestPreview { w: number; h: number; textH: number; hang: boolean; margin: number; color: number; shows: boolean; text: boolean }
export interface PlayerPreview { widths: Record<string, { w: number; g: PlayerGeom }> }
export interface BodyColors { body0: number; body1: number; text: number; sub: number; accent: number }
export interface BodyPreview { dark: BodyColors; light: BodyColors; alpha: number }
export interface OutlinePreview { edge: string; w: number; glow: number; shade: number }
export interface CornerPreview { rad: number; round: number }
export interface ShortcutPreview { w: number; h: number; rad: number; rowH: number; name: boolean }
export interface LookOption<P = unknown> { id: string; name: string; desc: string; preview: P }
export interface LookChoices {
  rest: LookOption<RestPreview>[]; player: LookOption<PlayerPreview>[]; shortcutsAt: LookOption<null>[];
  shortcutStyle: LookOption<ShortcutPreview>[]; background: LookOption<BodyPreview>[]; outline: LookOption<OutlinePreview>[];
  corners: LookOption<CornerPreview>[]; openings: string[]; widths: string[]; sampleArt: number;
}

// Look is the island's look as the settings show it: the effective rest shape ('hidden' while island.bar is off),
// where the shortcuts are and the accent ("#rrggbb", '' = Same as Orbit).
export interface Look {
  rest: string; player: string; shortcutsAt: 'in' | 'beside' | 'off'; tiles: boolean;
  background: string; outline: string; corners: string; accent: string;
}

const isObj = (v: unknown): v is Record<string, any> => !!v && typeof v === 'object' && !Array.isArray(v);
const num = (v: unknown, d = 0) => (typeof v === 'number' && Number.isFinite(v) ? v : d);
const rect = (v: unknown): PRect => (isObj(v) ? { x: num(v.x), y: num(v.y), w: num(v.w), h: num(v.h) } : { x: 0, y: 0, w: 0, h: 0 });
export const none = (r: PRect) => r.w <= 0 || r.h <= 0;

function geomOf(g: unknown): PlayerGeom {
  const o = isObj(g) ? g : {};
  return {
    h: num(o.h, 56), art: rect(o.art), artRad: num(o.artRad), artFlush: o.artFlush === true, title: rect(o.title), sub: rect(o.sub),
    prog: rect(o.prog), progRing: o.progRing === true, timeL: rect(o.timeL), timeR: rect(o.timeR), prev: rect(o.prev), play: rect(o.play),
    next: rect(o.next), gear: rect(o.gear), ring: rect(o.ring),
  };
}
const colors = (v: unknown): BodyColors => {
  const o = isObj(v) ? v : {};
  return { body0: num(o.body0, 0x18181b), body1: num(o.body1, 0x18181b), text: num(o.text, 0xfafafa), sub: num(o.sub, 0xa1a1aa), accent: num(o.accent, 0x818cf8) };
};

// lookCache: the choices last served (they only change with the agent), so Settings → Island shows its rows at once
// when it opens again; IslandLook still asks the agent each time.
export const lookCache: { choices: LookChoices | null } = { choices: null };

// choicesOf is the agent's choices, anything malformed left out; null when it serves none (an older agent).
export function choicesOf(r: unknown): LookChoices | null {
  const c = isObj(r) && isObj(r.choices) ? r.choices : null;
  if (!c) return null;
  const opts = <P>(list: unknown, prev: (p: any) => P): LookOption<P>[] =>
    (Array.isArray(list) ? list : []).filter((o: unknown) => isObj(o) && typeof o.id === 'string' && typeof o.name === 'string')
      .map((o: Record<string, any>) => ({ id: o.id, name: o.name, desc: String(o.desc ?? ''), preview: prev(isObj(o.preview) ? o.preview : {}) }));
  const out: LookChoices = {
    rest: opts(c.rest, (p) => ({ w: num(p.w, 48), h: num(p.h, 4), textH: num(p.textH, 24), hang: p.hang === true, margin: num(p.margin, 8),
      color: num(p.color), shows: p.shows !== false, text: p.text === true })),
    player: opts(c.player, (p) => {
      const widths: PlayerPreview['widths'] = {};
      for (const [k, v] of Object.entries(isObj(p.widths) ? p.widths : {})) if (isObj(v)) widths[k] = { w: num(v.w, 420), g: geomOf(v.g) };
      return { widths };
    }),
    shortcutsAt: opts(c.shortcutsAt, () => null),
    shortcutStyle: opts(c.shortcutStyle, (p) => ({ w: num(p.w, 34), h: num(p.h, 34), rad: num(p.rad, 17), rowH: num(p.rowH, 44), name: p.name === true })),
    background: opts(c.background, (p) => ({ dark: colors(p.dark), light: colors(p.light), alpha: num(p.alpha, 1) })),
    outline: opts(c.outline, (p) => ({ edge: String(p.edge ?? ''), w: num(p.w, 1), glow: num(p.glow), shade: num(p.shade, 1) })),
    corners: opts(c.corners, (p) => ({ rad: num(p.rad, 20), round: num(p.round, 1) })),
    openings: Array.isArray(c.openings) ? c.openings.filter((o: unknown) => typeof o === 'string') : [],
    widths: Array.isArray(c.widths) ? c.widths.filter((o: unknown) => typeof o === 'string') : [],
    sampleArt: num(c.sampleArt, 0x7c3aed),
  };
  return out.rest.length && out.player.length && out.background.length && out.outline.length && out.corners.length ? out : null;
}

// lookOf is island config isl's look.
export function lookOf(isl: Island): Look {
  return {
    rest: isl.bar ? isl.rest : 'hidden', player: isl.player, tiles: isl.shortcutStyle === 'tiles',
    shortcutsAt: !isl.shortcuts ? 'off' : isl.floatShortcuts ? 'beside' : 'in',
    background: isl.background, outline: isl.outline, corners: isl.corners, accent: isl.accent,
  };
}

export type LookKey = keyof Look;

// lookPatch is what picking value v for choice k sends (with the rest of island). The rest shape goes with the bar
// (Hidden is island.bar off; island.rest wins when both are sent); where the shortcuts are is island.shortcuts and
// island.floatShortcuts.
export function lookPatch(k: LookKey, v: string | boolean): Record<string, unknown> {
  switch (k) {
    case 'rest': return { rest: v, bar: v !== 'hidden' };
    case 'shortcutsAt': return v === 'off' ? { shortcuts: false } : { shortcuts: true, floatShortcuts: v === 'beside' };
    case 'tiles': return { shortcutStyle: v ? 'tiles' : 'icons' };
    default: return { [k]: v };
  }
}

// withChoice is look l with choice k set to v.
export const withChoice = (l: Look, k: LookKey, v: string | boolean): Look => ({ ...l, [k]: v });

export const hex = (c: number) => '#' + (c & 0xffffff).toString(16).padStart(6, '0');
const mixHex = (a: number, b: number, t: number) => {
  const ch = (s: number) => Math.round(((a >> s) & 255) * (1 - t) + ((b >> s) & 255) * t);
  return (ch(16) << 16) | (ch(8) << 8) | ch(0);
};

// Shape is one thing a preview draws, in logical px: a rounded rectangle (hang: its top corners square), a circle
// or a ring (stroke only).
export type Shape =
  | { t: 'rect'; x: number; y: number; w: number; h: number; r: number; fill: string; fill2?: string; opacity?: number; stroke?: string; sw?: number; hang?: boolean; glow?: string; clip?: boolean }
  | { t: 'circle'; cx: number; cy: number; r: number; fill: string; stroke?: string; sw?: number; clip?: boolean };

// Scene is a preview: its shapes in a w × h box; clip is the island's own shape, which the art is cut by.
export interface Scene { w: number; h: number; shapes: Shape[]; clip: Extract<Shape, { t: 'rect' }> | null }

const find = <P>(list: LookOption<P>[], id: string) => list.find((o) => o.id === id) ?? list[0];

// restScene is look l at rest: its shape at the top of a box as wide as the open island's preview (Hidden: nothing).
export function restScene(c: LookChoices, l: Look, dark: boolean, time = false): Scene {
  const W = 160, H = 40;
  const r = find(c.rest, l.rest).preview;
  const shapes: Shape[] = [];
  if (r.shows) {
    const body = find(c.background, l.background).preview[dark ? 'dark' : 'light'];
    const corners = find(c.corners, l.corners).preview;
    const w = time ? 104 : r.w, h = time ? r.textH : r.h;
    const fill = r.color ? hex(r.color) : time ? hex(body.body0) : dark ? '#52525b' : '#a1a1aa';
    const y = r.hang ? 0 : r.margin;
    shapes.push({ t: 'rect', x: (W - w) / 2, y, w, h, r: (h / 2) * Math.min(Math.max(corners.round, 0), 1), fill, hang: r.hang });
    if (time) { // the time's text, as a bar
      const ink = r.color ? (((r.color >> 16) & 255) > 128 ? '#262626' : '#fafafa') : hex(body.text);
      shapes.push({ t: 'rect', x: W / 2 - 30, y: y + h / 2 - 3, w: 60, h: 6, r: 3, fill: ink });
    }
  }
  return { w: W, h: H, shapes, clip: null };
}

// openScene is look l open at island.width width with something playing (and the shortcuts, four of them, where l
// puts them): the island's body, outline and the player layout's pieces, from the agent's geometry.
export function openScene(c: LookChoices, l: Look, dark: boolean, width: string, accent = ''): Scene {
  const pl = find(c.player, l.player).preview;
  const at = pl.widths[width] ?? Object.values(pl.widths)[0] ?? { w: 420, g: geomOf({}) };
  const g = at.g;
  const bg = find(c.background, l.background).preview;
  const col = bg[dark ? 'dark' : 'light'];
  const out = find(c.outline, l.outline).preview;
  const cor = find(c.corners, l.corners).preview;
  const rest = find(c.rest, l.rest).preview;
  const sc = find(c.shortcutStyle, l.tiles ? 'tiles' : 'icons').preview;
  const acc = /^#[0-9a-f]{6}$/i.test(accent || l.accent) ? (accent || l.accent) : hex(col.accent);
  const text = hex(col.text), sub = hex(col.sub);
  const rowH = l.shortcutsAt === 'in' ? sc.rowH : 0;
  const side = l.shortcutsAt === 'beside' ? 4 * sc.w + 3 * 6 + 12 : 0;
  const gap = side ? 8 : 0;
  const W = at.w, H = g.h + rowH;
  const ox = side + gap + 8, oy = rest.hang ? 0 : 8;
  const shapes: Shape[] = [];
  const island: Extract<Shape, { t: 'rect' }> = { t: 'rect', x: ox, y: oy, w: W, h: H, r: Math.min(cor.rad, H / 2), fill: hex(col.body0),
    fill2: hex(col.body1), opacity: bg.alpha, hang: rest.hang };
  if (out.edge === 'accent') Object.assign(island, { stroke: acc, sw: out.w });
  else if (out.edge === 'thin') Object.assign(island, { stroke: hex(mixHex(col.body0, col.text, dark ? 0.18 : 0.14)), sw: 1 });
  if (out.glow > 0) island.glow = acc;
  shapes.push(island);
  const R = (r: PRect, dy = 0) => ({ x: ox + r.x, y: oy + dy + r.y, w: r.w, h: r.h });
  // the art: the sample cover's colour, rounded, or flush with the island's left (Cover)
  const a = R(g.art);
  shapes.push({ t: 'rect', ...a, r: g.artFlush ? 0 : g.artRad, fill: hex(mixHex(c.sampleArt, 0x000000, 0.1)), fill2: hex(mixHex(c.sampleArt, 0xf59e0b, 0.45)), clip: g.artFlush });
  // the text, as bars: the title and the artist (Wide: on one line)
  const t = R(g.title);
  if (none(g.sub)) {
    shapes.push({ t: 'rect', x: t.x, y: t.y + t.h / 2 - 3.5, w: t.w * 0.45, h: 7, r: 3.5, fill: text },
      { t: 'rect', x: t.x + t.w * 0.5, y: t.y + t.h / 2 - 2.5, w: t.w * 0.3, h: 5, r: 2.5, fill: sub });
  } else {
    const s = R(g.sub);
    shapes.push({ t: 'rect', x: t.x, y: t.y + t.h / 2 - 3.5, w: t.w * 0.7, h: 7, r: 3.5, fill: text },
      { t: 'rect', x: s.x, y: s.y + s.h / 2 - 2.5, w: s.w * 0.5, h: 5, r: 2.5, fill: sub });
  }
  // the progress: a line (the times under it on Card), or a ring round ⏯ (Compact)
  if (!none(g.prog)) {
    const p = R(g.prog);
    const th = Math.max(p.h, 2);
    shapes.push({ t: 'rect', x: p.x, y: p.y, w: p.w, h: th, r: th / 2, fill: hex(mixHex(col.text, col.body0, 0.84)) },
      { t: 'rect', x: p.x, y: p.y, w: p.w * 0.6, h: th, r: th / 2, fill: acc });
  }
  for (const tm of [g.timeL, g.timeR]) if (!none(tm)) {
    const r = R(tm);
    shapes.push({ t: 'rect', x: tm === g.timeR ? r.x + r.w - 24 : r.x, y: r.y + r.h / 2 - 2, w: 24, h: 4, r: 2, fill: sub });
  }
  // ⏮ ⏯ ⏭, ⚙ and the battery ring
  const circ = (r: PRect, k: number, fill: string, stroke?: string, sw?: number) => {
    const q = R(r);
    shapes.push({ t: 'circle', cx: q.x + q.w / 2, cy: q.y + q.h / 2, r: (q.w / 2) * k, fill, stroke, sw });
  };
  if (!none(g.play)) {
    circ(g.play, 1, text);
    if (g.progRing) circ(g.play, 1.18, 'none', acc, 2);
  }
  for (const b of [g.prev, g.next]) if (!none(b)) circ(b, 0.32, text);
  if (!none(g.gear)) circ(g.gear, 0.32, 'none', sub, 1.5);
  if (!none(g.ring)) circ(g.ring, 0.42, 'none', acc, 3);
  // the shortcuts: a row inside, or their own pill beside the island
  const tile = (x: number, y: number) => {
    shapes.push({ t: 'rect', x, y, w: sc.w, h: sc.h, r: sc.rad, fill: hex(mixHex(mixHex(col.body0, col.body1, 0.5), col.text, 0.09)) },
      { t: 'circle', cx: x + sc.w / 2, cy: y + (sc.name ? sc.h * 0.38 : sc.h / 2), r: 4, fill: text });
    if (sc.name) shapes.push({ t: 'rect', x: x + sc.w * 0.2, y: y + sc.h - 12, w: sc.w * 0.6, h: 4, r: 2, fill: sub });
  };
  if (l.shortcutsAt === 'in') for (let i = 0; i < 4; i++) tile(ox + 12 + i * (sc.w + 6), oy + g.h + (rowH - sc.h) / 2 - 2);
  if (side) {
    const ph = sc.h + 12;
    shapes.push({ t: 'rect', x: 8, y: oy + Math.max((Math.min(H, 64) - ph) / 2, 0), w: side, h: ph, r: sc.name ? sc.rad + 6 : ph / 2, fill: hex(col.body0),
      fill2: hex(col.body1), opacity: bg.alpha, stroke: island.stroke, sw: island.sw });
    for (let i = 0; i < 4; i++) tile(14 + i * (sc.w + 6), oy + Math.max((Math.min(H, 64) - ph) / 2, 0) + 6);
  }
  return { w: ox + W + 8, h: oy + H + 8, shapes, clip: island };
}

// shapePath is a rounded rectangle as an SVG path: its corners round, except the top ones when it hangs.
export function shapePath(s: { x: number; y: number; w: number; h: number; r: number; hang?: boolean }): string {
  const r = Math.max(0, Math.min(s.r, s.w / 2, s.h / 2));
  const { x, y, w, h } = s;
  const top = s.hang ? `M${x},${y} H${x + w}` : `M${x + r},${y} H${x + w - r} A${r},${r} 0 0 1 ${x + w},${y + r}`;
  const left = s.hang ? `L${x},${y} Z` : `L${x},${y + r} A${r},${r} 0 0 1 ${x + r},${y} Z`;
  return `${top} V${y + h - r} A${r},${r} 0 0 1 ${x + w - r},${y + h} H${x + r} A${r},${r} 0 0 1 ${x},${y + h - r} ${left}`;
}

// ACCENT_RE is a custom accent the agent takes.
export const ACCENT_RE = /^#[0-9a-f]{6}$/i;
