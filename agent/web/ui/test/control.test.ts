// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's pure helpers (src/lib/control.ts, PROTOCOL 55) and its fragment (src/lib/boot.ts).
import { expect, test } from 'vitest';
import { DECK, NOTIF_QUEUE, deckNeed, pageOf, WAKE_MS, arrivals, battLine, clockOptions, clockParts, closeBeside, darkNow, deckGrid, displayName, elapsed, flexible, isLight, optCols, pickDefault, pickTakeover, queueNotifs, restLine, restShift, shift, sizeLabel, type ControlDisplay } from '../src/lib/control';
import { V1_COLUMNS, columnParts } from '../src/lib/controllayout';
import { controlOf, deskHash, deskOf, launcherOf, popoutOf } from '../src/lib/boot';

const main: ControlDisplay = { id: '\\\\.\\DISPLAY1', x: 0, y: 0, w: 2560, h: 1440, primary: true };
const small: ControlDisplay = { id: '\\\\.\\DISPLAY2', x: 2560, y: 0, w: 1024, h: 600, primary: false };
const tiny: ControlDisplay = { id: '\\\\.\\DISPLAY3', x: -800, y: 0, w: 800, h: 480, primary: false };

test('controlOf: the control screen window, and nothing else', () => {
  expect(controlOf('#launch=abc&control=1')).toBe(true);
  expect(controlOf('#control=1')).toBe(true);
  expect(controlOf('#control=0')).toBe(false);
  expect(controlOf('#launch=abc&launcher=1')).toBe(false);
  expect(controlOf('')).toBe(false);
  expect(launcherOf('#launch=abc&control=1')).toBe(false);
  expect(popoutOf('#launch=abc&control=1')).toBeNull();
});

test('deskOf: the desktop clock window names its display, and keeps it after the boot', () => {
  const h = '#launch=abc&control=1&desk=%5C%5C.%5CDISPLAY2';
  expect(controlOf(h)).toBe(true);
  expect(deskOf(h)).toBe('\\\\.\\DISPLAY2');
  expect(deskOf('#launch=abc&control=1')).toBe('');
  expect(deskHash('\\\\.\\DISPLAY2')).toBe('#control=1&desk=%5C%5C.%5CDISPLAY2');
  expect(controlOf(deskHash('x')) && deskOf(deskHash('x'))).toBe('x');
});

test('display names and the default pick', () => {
  expect(sizeLabel(small)).toBe('1024 × 600');
  expect(displayName(main, 0)).toBe('Main display · 2560 × 1440');
  expect(displayName(small, 1)).toBe('Display 2 · 1024 × 600');
  expect(pickDefault({ monitor: small.id, displays: [main, small, tiny] })).toBe(small.id); // picked before
  expect(pickDefault({ monitor: 'gone', displays: [main, small, tiny] })).toBe(tiny.id); // the smallest extra one
  expect(pickDefault({ monitor: '', displays: [main] })).toBe(''); // only the main display: nothing offered
});

test('elapsed: the recording time, frozen while paused', () => {
  const t0 = Date.parse('2026-12-14T10:00:00Z');
  expect(elapsed('2026-12-14T10:00:00Z', t0 + 65_000)).toBe('1:05');
  expect(elapsed('2026-12-14T10:00:00Z', t0 + 3_725_000)).toBe('1:02:05');
  expect(elapsed('2026-12-14T10:00:00Z', t0 + 600_000, '2026-12-14T10:02:00Z')).toBe('2:00');
  expect(elapsed('2026-12-14T10:00:00Z', t0 - 5000)).toBe('0:00');
  expect(elapsed(undefined, t0)).toBe('');
  expect(elapsed('nonsense', t0)).toBe('');
});

test('battLine', () => {
  expect(battLine({ level: 82 })).toBe('82%');
  expect(battLine({ level: 82.4, charging: true })).toBe('82% · charging');
  expect(battLine(undefined)).toBe('');
  expect(battLine({ level: -1 })).toBe('');
});

test('darkNow: dark while the agent says off, except just after a tap', () => {
    expect(darkNow(false, 0, 1e6)).toBe(false);
    expect(darkNow(true, 0, 1e6)).toBe(true);
    expect(darkNow(true, 1e6, 1e6 + WAKE_MS - 1)).toBe(false);
    expect(darkNow(true, 1e6, 1e6 + WAKE_MS)).toBe(true);
});

test('deckGrid: the tiles fill the box; what doesn’t fit pages, never scrolls', () => {
  const u = 16;
  // 1280 × 720's deck: 8 shortcuts and 2 devices: three across (3 + 1 rows) are bigger than four across, and
  // their rows use the whole height
  const g = deckGrid(560, 600, [8, 2], u);
  expect(g.cols).toBe(3);
  expect(g.tight).toBe(g.row < DECK.tightH * u);
  expect(deckGrid(560, 700, [8, 2], u).tight).toBe(false);
  const used = 4 * g.row + 2 * DECK.head * u + 2 * DECK.gap * u;
  expect(used).toBeLessThanOrEqual(601);
  expect(used).toBeGreaterThan(590);
  // never more columns than the largest group has tiles, never taller than a tile is wide
  expect(deckGrid(900, 600, [3, 2], u).cols).toBe(3);
  expect(deckGrid(900, 600, [3], u).row).toBeLessThanOrEqual(DECK.maxH * u);
  // a group with nothing in it takes no room
  expect({ ...deckGrid(560, 600, [8, 0], u), caps: [] }).toEqual({ ...deckGrid(560, 600, [8], u), caps: [] });
  // too many for the box: the most columns, packed close; each group shows what its rows hold, and those rows share
  // the height that is left
  const full = deckGrid(360, 300, [14, 9], u);
  expect(full).toMatchObject({ cols: 3, row: Math.floor(((360 - 2 * DECK.gap * u) / 3) * 1.05), tight: true }); // … up to a tile's width
  expect(full.row).toBeGreaterThanOrEqual(Math.floor(DECK.minH * u));
  expect(full.caps).toEqual([6, 0]); // two rows of the first group; no room for the second's heading and a row
  const two = deckGrid(360, 500, [14, 9], u);
  expect(two.caps).toEqual([6, 3]);
  const height = (g: typeof two, n: number[]) => n.reduce((a, k, i) => { const r = Math.ceil(Math.min(k, g.caps[i]) / g.cols); return r ? a + DECK.head * u + r * g.row + (r - 1) * DECK.gap * u : a; }, 0);
  expect(height(two, [14, 9]) + DECK.gap * u).toBeLessThanOrEqual(501);
  // all of them fit: no caps
  expect(deckGrid(560, 600, [8, 2], u).caps).toEqual([Infinity, Infinity]);
  // a page that is as tall as it likes: rows of the free height
  expect(deckNeed(480, [8, 2], u, true)).toBeGreaterThan(deckNeed(480, [8, 2], u)); // roomy: wider tiles, easier rows
  expect(deckGrid(480, 0, [8, 2], u)).toEqual({ cols: 3, row: Math.round(DECK.freeH * u), tight: false, caps: [Infinity, Infinity] });
  // nothing to show, no size yet
  expect(deckGrid(560, 600, [], u).cols).toBe(1);
  expect(deckGrid(0, 0, [4], u).cols).toBe(1);
});

test('clockParts: the digits and AM / PM apart', () => {
  const parts = (l: string, o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(l, o).formatToParts(new Date(2026, 11, 14, 20, 48));
  expect(clockParts(parts('en-US', { hour: 'numeric', minute: '2-digit' }))).toEqual({ time: '8:48', period: 'PM' });
  expect(clockParts(parts('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false }))).toEqual({ time: '20:48', period: '' });
});

test('shift: a slow loop of small moves that comes back to its place', () => {
  expect(shift(0)).toEqual([0, 0]);
  expect(shift(1)).toEqual([0, 0]);
  expect(shift(2)).toEqual([2, 0]);
  expect(shift(16)).toEqual([0, 0]);
  for (let m = 0; m < 40; m++) { const [x, y] = shift(m); expect(Math.abs(x) <= 2 && Math.abs(y) <= 2).toBe(true); }
});

test('flexible and closeBeside: the parts that share the height; where the close button goes', () => {
  const [a, b, c] = V1_COLUMNS.map(columnParts); // the first layout's columns: every kind of part
  expect(a.map(flexible)).toEqual([false, false, true, false]); // clock, status, media, volume
  expect(b.map(flexible)).toEqual([true]); // the deck
  expect(c.map(flexible)).toEqual([false, false, true]); // voice, phones, notifications
  expect(closeBeside(c)).toBe(true);
  expect(closeBeside(a)).toBe(false);
  expect(closeBeside(b)).toBe(false);
  expect(closeBeside([])).toBe(false);
});

test('clockOptions: seconds and the 12-hour clock as the layout says', () => {
  expect(clockOptions({ seconds: false, hour12: null })).toEqual({ hour: 'numeric', minute: '2-digit' });
  expect(clockOptions({ seconds: true, hour12: false })).toEqual({ hour: 'numeric', minute: '2-digit', second: '2-digit', hour12: false });
  const f = (o: Intl.DateTimeFormatOptions) => clockParts(new Intl.DateTimeFormat('en-US', o).formatToParts(new Date(2026, 0, 1, 21, 5, 9)));
  expect(f(clockOptions({ seconds: true, hour12: true }))).toEqual({ time: '9:05:09', period: 'PM' });
  expect(f(clockOptions({ seconds: false, hour12: false }))).toEqual({ time: '21:05', period: '' });
});

test('restShift: the shift loop, wider, in units', () => {
  for (let m = 0; m < 20; m++) expect(restShift(m)).toEqual(shift(m).map((v) => v * 0.75));
  expect(Math.max(...Array.from({ length: 16 }, (_, m) => Math.abs(restShift(m)[0])))).toBe(1.5);
});

test('isLight: paper is light, the dark themes are not', () => {
  expect(isLight('#f3efe6')).toBe(true);
  expect(isLight('#ffffff')).toBe(true);
  expect(isLight('#09090b')).toBe(false);
  expect(isLight('#120b08')).toBe(false);
  expect(isLight('#808080')).toBe(false);
  expect(isLight(undefined)).toBe(false);
  expect(isLight('red')).toBe(false);
});

test('restLine: what plays, else the next routine, else nothing', () => {
  const next = { name: 'Bedtime', what: 'Sleep', left: '12:04' };
  expect(restLine({ state: 'playing', title: 'Hey Jude', artist: 'The Beatles' }, next)).toEqual({ icon: 'music', text: 'Hey Jude · The Beatles' });
  expect(restLine({ state: 'playing', app: 'Spotify' }, undefined)).toEqual({ icon: 'music', text: 'Spotify' });
  expect(restLine({ state: 'paused', title: 'Hey Jude' }, next)).toEqual({ icon: 'timer', text: 'Bedtime in 12:04' });
  expect(restLine(undefined, { name: '', what: 'Lock PC', left: '0:30' })).toEqual({ icon: 'timer', text: 'Lock PC in 0:30' });
  expect(restLine({ state: 'paused' }, undefined)).toBeNull();
});

test('pickTakeover: a ringing call, then an agent, then a notification, each only when allowed', () => {
  const all = { calls: true, agents: true, notifications: true, seconds: 8 };
  expect(pickTakeover({ call: true, agent: true, notif: true }, all)).toBe('call');
  expect(pickTakeover({ call: false, agent: true, notif: true }, all)).toBe('agent');
  expect(pickTakeover({ call: false, agent: false, notif: true }, all)).toBe('notif');
  expect(pickTakeover({ call: false, agent: false, notif: false }, all)).toBe('');
  expect(pickTakeover({ call: true, agent: true, notif: true }, { ...all, calls: false })).toBe('agent');
  expect(pickTakeover({ call: true, agent: true, notif: true }, { ...all, calls: false, agents: false })).toBe('notif');
  expect(pickTakeover({ call: true, agent: true, notif: true }, { ...all, calls: false, agents: false, notifications: false })).toBe('');
});

test('arrivals: only what came after the screen opened, oldest first', () => {
  const t0 = Date.parse('2026-12-14T10:00:00Z'), at = (s: number) => new Date(t0 + s * 1000).toISOString();
  const items = [{ id: 'c', time: at(30) }, { id: 'b', time: at(10) }, { id: 'old', time: at(-600) }, { id: 'seen', time: at(20) }, { id: 'x' }];
  expect(arrivals(items, new Set(['seen']), t0 - 60000).map((i) => i.id)).toEqual(['x', 'b', 'c']);
  expect(arrivals([], new Set(), t0)).toEqual([]);
});

test('queueNotifs: newest win, each once, at most NOTIF_QUEUE', () => {
  const n = (id: string) => ({ id });
  expect(queueNotifs([n('a')], [n('b')]).map((x) => x.id)).toEqual(['a', 'b']);
  expect(queueNotifs([n('a'), n('b')], [n('a')]).map((x) => x.id)).toEqual(['b', 'a']);
  const many = queueNotifs([n('1'), n('2'), n('3'), n('4')], [n('5'), n('6'), n('7')]);
  expect(many.map((x) => x.id)).toEqual(['3', '4', '5', '6', '7']);
  expect(many.length).toBe(NOTIF_QUEUE);
});

test('optCols: two across, three in a row, four as two by two', () => {
  expect([1, 2, 3, 4, 5, 6].map(optCols)).toEqual([1, 2, 3, 2, 3, 3]);
});

test('deckNeed: the least height that shows every tile, and deckGrid fits in it', () => {
  const u = 16, w = 600;
  expect(deckNeed(w, [0, 0], u)).toBe(0);
  expect(deckNeed(0, [3], u)).toBe(0);
  const need = deckNeed(w, [7, 10], u);
  // 600 px fits 4 across: 2 + 3 rows under two headings
  expect(need).toBe(Math.ceil(2 * DECK.head * u + 5 * DECK.minH * u + 3 * DECK.gap * u));
  const g = deckGrid(w, need, [7, 10], u);
  expect(g.row).toBeGreaterThanOrEqual(Math.round(DECK.minH * u));
  expect(deckGrid(w, need - 20, [7, 10], u).cols).toBe(4); // less than that: the most columns, and it scrolls
});

test('pageOf: all when they fit, else cap - 1 tiles and a page turner', () => {
  expect(pageOf(5, Infinity, 0)).toEqual({ from: 0, to: 5, page: 0, pages: 1 });
  expect(pageOf(5, 5, 0)).toEqual({ from: 0, to: 5, page: 0, pages: 1 });
  expect(pageOf(10, 4, 0)).toEqual({ from: 0, to: 3, page: 0, pages: 4 });
  expect(pageOf(10, 4, 3)).toEqual({ from: 9, to: 10, page: 3, pages: 4 });
  expect(pageOf(10, 4, 4)).toEqual({ from: 0, to: 3, page: 0, pages: 4 }); // round again
  expect(pageOf(10, 1, 0)).toEqual({ from: 0, to: 0, page: 0, pages: 1 }); // no room for a tile and a turner
});
