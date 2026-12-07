// SPDX-License-Identifier: GPL-3.0-or-later
// The island's designs (docs/SYNC.md 2f): the picker's previews, drawn from the same data the islands draw with
// (GET /api/island/designs), what picking one sends, and the picker's arrow keys. Pure functions — tested in
// test/designs.test.ts.

// IslandDesign is one design as the agent serves it (platform.IslandDesign; sizes in logical px / points).
export interface IslandDesign {
  id: string; name: string; desc: string; layout: string;
  barW: number; barH: number; textH: number; round: number; barColor: number; barAccent: boolean;
  hang: boolean; margin: number; rad: number; theme: '' | 'dark' | 'light'; fill: string; body: number;
  edge: string; edgeW: number; glow: number; shadow: number; band: string; bandW: number; bandColor: number;
  alpha: number; mono: boolean; motion: string; wide: number; wings: number; ink: number;
}

export interface DesignList { designs: IslandDesign[]; default: string; current: string }

const isObj = (v: unknown): v is Record<string, any> => !!v && typeof v === 'object' && !Array.isArray(v);
const num = (v: unknown, d = 0) => (typeof v === 'number' && Number.isFinite(v) ? v : d);

// designsOf: the agent's list, with anything malformed left out (an older agent has none: an empty list).
export function designsOf(r: unknown): DesignList {
  const list = isObj(r) && Array.isArray(r.designs) ? r.designs : [];
  const designs = list.filter((d: unknown) => isObj(d) && typeof d.id === 'string' && typeof d.name === 'string')
    .map((d: Record<string, any>): IslandDesign => ({
      id: d.id, name: d.name, desc: String(d.desc ?? ''), layout: String(d.layout ?? 'minimal'),
      barW: num(d.barW, 48), barH: num(d.barH, 6), textH: num(d.textH, 24), round: num(d.round, 1), barColor: num(d.barColor),
      barAccent: d.barAccent === true, hang: d.hang === true, margin: num(d.margin, 8), rad: num(d.rad, 18),
      theme: d.theme === 'dark' || d.theme === 'light' ? d.theme : '', fill: String(d.fill ?? 'tint'), body: num(d.body),
      edge: String(d.edge ?? 'hairline'), edgeW: num(d.edgeW), glow: num(d.glow), shadow: num(d.shadow, 1),
      band: String(d.band ?? ''), bandW: num(d.bandW), bandColor: num(d.bandColor), alpha: num(d.alpha), mono: d.mono === true,
      motion: String(d.motion ?? 'classic'), wide: num(d.wide), wings: num(d.wings, 48), ink: num(d.ink),
    }));
  const ids = designs.map((d) => d.id);
  const pick = (v: unknown) => (typeof v === 'string' && ids.includes(v) ? v : ids[0] ?? '');
  return { designs, default: pick(isObj(r) ? r.default : ''), current: pick(isObj(r) ? r.current : '') };
}

// designPatch is what picking d sends (with the rest of island): the design, the layout it builds on (an older
// agent keeps the look closest to it) and the Mac's opening style, which follows the design.
export const designPatch = (d: IslandDesign) => ({ design: d.id, layout: d.layout, opening: d.motion });

export const hex = (c: number) => '#' + (c & 0xffffff).toString(16).padStart(6, '0');

// PreviewShape is one shape of a preview in its SVG's units: a rounded rectangle, square on top when it hangs from
// the edge (top: 0), with its fill, its outline (stroke '' = none) and glow.
export interface PreviewShape { x: number; y: number; w: number; h: number; r: number; hang: boolean; fill: string; stroke: string; strokeW: number; glow: string; opacity: number }

// Preview is a design's thumbnail: its idle bar and its open card, side by side in a PREVIEW_W × PREVIEW_H box (the
// card drawn at PREVIEW_K of its size), the band and the theme they are drawn in.
export interface Preview { bar: PreviewShape; card: PreviewShape; band: { x: number; y: number; w: number; h: number; fill: string } | null; dark: boolean; text: string; sub: string }

export const PREVIEW_W = 160, PREVIEW_H = 64;
const K = 0.3; // the card's scale in the preview (420 px × 0.3 = 126)
export const PREVIEW_K = K;

// preview is design d's thumbnail on a system in dark (or light) mode, on the Mac (no tinted bar; Ink and the notch's
// black) or Windows; accent is the accent colour.
export function preview(d: IslandDesign, dark: boolean, mac: boolean, accent = 0x6366f1): Preview {
  const isDark = d.theme === 'dark' ? true : d.theme === 'light' ? false : dark;
  const solid = d.fill === 'solid';
  const body = mac ? hex(d.ink) : solid ? hex(d.body) : isDark ? '#1c1c20' : '#fafafa';
  const text = mac || isDark ? '#f5f5f5' : '#171717';
  const acc = d.mono ? '#8a8a8a' : hex(accent);
  // the idle bar, at full size (it is small), centred in the left third, hanging from the top or below a gap
  const bw = Math.min(d.barW, 48), bh = d.barH;
  const barFill = mac ? hex(d.ink) : d.barAccent ? acc : d.barColor ? hex(d.barColor) : isDark ? '#6b6b70' : '#a3a3a8';
  const bar: PreviewShape = { x: 28 - bw / 2, y: d.hang || mac ? 0 : 6, w: bw, h: bh, r: (bh / 2) * Math.min(Math.max(d.round, 0), 1), hang: d.hang || mac,
    fill: barFill, stroke: '', strokeW: 0, glow: '', opacity: 1 };
  // the open card: island.width (420) plus the design's Wide (the Mac only narrows), at K, and its corners
  const w = (420 + (mac ? Math.min(d.wide, 0) : d.wide)) * K, h = 84 * K + 8;
  const hang = d.hang || mac;
  const card: PreviewShape = { x: PREVIEW_W - 4 - Math.min(w, 100), y: hang ? 0 : Math.max(d.margin * K, 3), w: Math.min(w, 100), h, r: Math.min(d.rad * K + 2, h / 2) * (d.round < 1 ? Math.max(d.round, 0.3) : 1),
    hang, fill: body, stroke: '', strokeW: 0, glow: '', opacity: d.alpha > 0 && d.alpha < 1 ? d.alpha : 1 };
  if (!mac) {
    if (d.edge === 'ring') Object.assign(card, { stroke: acc, strokeW: Math.max(d.edgeW, 1) });
    else if (d.edge === 'line' || d.edge === 'double') Object.assign(card, { stroke: isDark ? '#9a9aa0' : '#55555a', strokeW: 1 });
    else if (d.edge === 'hairline') Object.assign(card, { stroke: isDark ? '#3a3a40' : '#d4d4d8', strokeW: 0.75 });
    if (d.glow > 0) card.glow = acc;
  }
  let band: Preview['band'] = null;
  if (!mac && d.band) {
    const bc = d.band === 'panel' ? (isDark ? '#000000' : '#e4e4e7') : hex(d.bandColor || accent);
    const t = Math.max(d.bandW * (d.band === 'panel' ? K : 0.75), 1.5);
    band = d.band === 'top' ? { x: card.x, y: card.y, w: card.w, h: t, fill: bc }
      : d.band === 'bottom' ? { x: card.x + card.r / 2, y: card.y + card.h - t, w: card.w - card.r, h: t, fill: bc }
      : { x: card.x, y: card.y + (d.band === 'left' ? card.r / 2 : 0), w: t, h: d.band === 'left' ? card.h - card.r : card.h, fill: bc };
  }
  return { bar, card, band, dark: isDark || mac, text, sub: text === '#f5f5f5' ? '#a1a1aa' : '#52525b' };
}

// shapePath is s as an SVG path: its corners round, except the top ones when it hangs from the edge.
export function shapePath(s: PreviewShape): string {
  const r = Math.max(0, Math.min(s.r, s.w / 2, s.h / 2));
  const { x, y, w, h } = s;
  const top = s.hang ? `M${x},${y} H${x + w}` : `M${x + r},${y} H${x + w - r} A${r},${r} 0 0 1 ${x + w},${y + r}`;
  const left = s.hang ? `L${x},${y} Z` : `L${x},${y + r} A${r},${r} 0 0 1 ${x + r},${y} Z`;
  return `${top} V${y + h - r} A${r},${r} 0 0 1 ${x + w - r},${y + h} H${x + r} A${r},${r} 0 0 1 ${x},${y + h - r} ${left}`;
}

// pickerKey is the design a key moves the picker's selection to (from index i of n in rows of cols): the arrows
// move and wrap, Home and End go to the ends; -1 = not a key it uses.
export function pickerKey(key: string, i: number, n: number, cols: number): number {
  if (n <= 0) return -1;
  switch (key) {
    case 'ArrowRight': return (i + 1) % n;
    case 'ArrowLeft': return (i - 1 + n) % n;
    case 'ArrowDown': return i + cols < n ? i + cols : i % cols;
    case 'ArrowUp': return i - cols >= 0 ? i - cols : Math.min(n - 1, i % cols + cols * Math.floor((n - 1 - (i % cols)) / cols));
    case 'Home': return 0;
    case 'End': return n - 1;
  }
  return -1;
}
