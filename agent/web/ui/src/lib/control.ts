// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen (PROTOCOL 55): the dashboard's control page full screen on a display the user picks (Settings →
// General → Control screen; the window is the agent's, server/controlscreen.go). GET|PUT /api/app/control are the
// settings and the displays; POST runs what the page can't do through the usual routes: Home's shortcuts as the
// island runs them (so a screen or an app opens in the Orbit window, not here) and Listen (a hands-free dictation
// typed into the app in front: this window never takes the keyboard). Pure helpers here are covered by
// test/control.test.ts.
import { api, post } from './api';

export interface ControlDisplay { id: string; x: number; y: number; w: number; h: number; primary: boolean }
export interface ControlView {
  supported: boolean; open: boolean; enabled: boolean; monitor: string; label: string; present: boolean;
  displays: ControlDisplay[]; dictating: boolean;
}

export const getControl = () => api<ControlView>('/api/app/control');
export const putControl = (p: { enabled?: boolean; monitor?: string; label?: string }) => api<ControlView>('/api/app/control', { method: 'PUT', body: p });
export const openControl = (d?: ControlDisplay) => post('/api/app/control', d ? { op: 'open', monitor: d.id, label: sizeLabel(d) } : { op: 'open' });
// controlOff: GET /api/app/control/window — the PC has had no input for a while, so the screen goes dark (and, with
// the app lock, locks). Raw: it needs no session, so a locked page still goes dark.
export const controlOff = () => api<{ off: boolean }>('/api/app/control/window', { raw: true });
export const closeControl = () => post('/api/app/control/window', { op: 'close' }, { raw: true });
export const runControlShortcut = (id: string) => post('/api/app/control', { op: 'shortcut', id }, { timeout: 65000 });
export const toggleDictation = () => post<{ ok: boolean; dictating: boolean }>('/api/app/control', { op: 'dictate' });

// sizeLabel: a display's size, "1024 × 600".
export const sizeLabel = (d: Pick<ControlDisplay, 'w' | 'h'>) => `${d.w} × ${d.h}`;

// displayName: a display in the picker: "Display 2 · 1024 × 600", the main one says so. i: its place in the list
// (primary first, then left to right, as the agent sends them).
export function displayName(d: ControlDisplay, i: number): string {
  return `${d.primary ? 'Main display' : `Display ${i + 1}`} · ${sizeLabel(d)}`;
}

// pickDefault: the display to offer first: the one picked before when it's connected, else the smallest one that
// isn't the main display (a control screen is usually a small extra monitor), else none.
export function pickDefault(v: Pick<ControlView, 'monitor' | 'displays'>): string {
  if (v.monitor && v.displays.some((d) => d.id === v.monitor)) return v.monitor;
  const others = v.displays.filter((d) => !d.primary).sort((a, b) => a.w * a.h - b.w * b.h);
  return others[0]?.id || '';
}

// elapsed: m:ss (h:mm:ss from an hour) from since to now, frozen at pausedSince while paused; '' without a start.
export function elapsed(since: string | undefined, now: number, pausedSince?: string): string {
  const t0 = Date.parse(since || '');
  if (!Number.isFinite(t0)) return '';
  const end = pausedSince && Number.isFinite(Date.parse(pausedSince)) ? Date.parse(pausedSince) : now;
  const s = Math.max(0, Math.floor((end - t0) / 1000)), h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), x = s % 60;
  const p2 = (n: number) => String(n).padStart(2, '0');
  return h ? `${h}:${p2(m)}:${p2(x)}` : `${m}:${p2(x)}`;
}

// battLine: a phone's battery for its tile: "82%", "82% · charging", '' when it hasn't said.
export function battLine(b: { level: number; charging?: boolean } | undefined): string {
  if (!b || !Number.isFinite(b.level) || b.level < 0) return '';
  return `${Math.round(Math.min(100, b.level))}%${b.charging ? ' · charging' : ''}`;
}

// deckGrid: how the deck's tiles (the shortcuts, then Home's devices: counts, one per group, each under its own
// heading) share a w × h box, in px; u is the screen's unit (ControlScreen's --u). The grid whose tiles are biggest
// and that fits without scrolling wins, and its rows grow to fill the height (up to DECK.maxH, never taller than a
// tile is wide). When nothing fits: the most columns, rows at their least, and the deck scrolls. h of 0 is "as
// tall as it likes" (the portrait page scrolls as a whole). tight: rows with little room, so the tiles pack closer.
export const DECK = { gap: 0.7, head: 2.3, minW: 7, minH: 6.9, maxH: 10.5, freeH: 8.4, tightH: 8.2 };
export interface DeckGrid { cols: number; row: number; tight: boolean }
export function deckGrid(w: number, h: number, counts: number[], u: number): DeckGrid {
  const groups = counts.filter((n) => n > 0), gap = DECK.gap * u, minH = DECK.minH * u;
  const grid = (cols: number, row: number): DeckGrid => ({ cols, row: Math.round(row), tight: row < DECK.tightH * u });
  if (!groups.length || !(w > 0) || !(u > 0)) return grid(1, minH);
  const most = Math.max(1, Math.min(Math.max(...groups), Math.floor((w + gap) / (DECK.minW * u + gap))));
  if (!(h > 0)) return grid(most, DECK.freeH * u);
  let best = grid(most, minH), score = 0;
  for (let c = 1; c <= most; c++) {
    const rows = groups.reduce((a, n) => a + Math.ceil(n / c), 0), tw = (w - (c - 1) * gap) / c;
    const th = (h - groups.length * DECK.head * u - (rows - groups.length) * gap) / rows;
    if (th < minH) continue;
    const row = Math.min(th, DECK.maxH * u, tw * 1.05), sc = row * Math.min(tw, row * 1.5);
    if (sc >= score) { score = sc; best = grid(c, row); } // a tie: the more columns, the less stretched the tiles
  }
  return best;
}

// clockParts: the clock's digits and its AM / PM (empty on a 24-hour clock) apart, so the page can set them in
// two sizes. parts: Intl.DateTimeFormat#formatToParts of the time.
export function clockParts(parts: { type: string; value: string }[]): { time: string; period: string } {
  const period = parts.find((p) => p.type === 'dayPeriod')?.value || '';
  const time = parts.filter((p) => p.type !== 'dayPeriod').map((p) => p.value).join('').trim();
  return { time, period };
}

// shift: where the whole page sits at minute n, a few px around its place: a screen that shows the same picture
// all day (a small OLED or LCD) keeps no ghost of it. A slow loop of 8 places, each [x, y] in px.
const SHIFT: [number, number][] = [[0, 0], [2, 0], [2, 2], [0, 2], [-2, 2], [-2, 0], [-2, -2], [0, -2]];
export const shift = (minute: number): [number, number] => SHIFT[((Math.floor(minute / 2) % SHIFT.length) + SHIFT.length) % SHIFT.length];

// LONG_PRESS_MS: how long the corner button is held to close the control screen (no accidental taps).
export const LONG_PRESS_MS = 1000;

// WAKE_MS: after a tap wakes the dark screen it stays on this long even if the PC still reads idle (the tap's input
// may not have reached it yet).
export const WAKE_MS = 30_000;

// darkNow: the screen is dark — the agent says off, unless a tap woke it within WAKE_MS.
export const darkNow = (off: boolean, wokeAt: number, now: number) => off && now - wokeAt >= WAKE_MS;
