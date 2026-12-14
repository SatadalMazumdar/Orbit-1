// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's pure helpers (src/lib/control.ts, PROTOCOL 55) and its fragment (src/lib/boot.ts).
import { expect, test } from 'vitest';
import { DECK, WAKE_MS, battLine, clockParts, darkNow, deckGrid, displayName, elapsed, pickDefault, shift, sizeLabel, type ControlDisplay } from '../src/lib/control';
import { controlOf, launcherOf, popoutOf } from '../src/lib/boot';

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

test('deckGrid: the tiles fill the box, and scroll only when they must', () => {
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
  expect(deckGrid(560, 600, [8, 0], u)).toEqual(deckGrid(560, 600, [8], u));
  // too many for the box: the most columns, the shortest rows, packed close (it scrolls)
  const full = deckGrid(360, 300, [14, 9], u);
  expect(full).toEqual({ cols: 3, row: Math.round(DECK.minH * u), tight: true });
  // a page that scrolls as a whole (portrait): rows of the free height
  expect(deckGrid(480, 0, [8, 2], u)).toEqual({ cols: 3, row: Math.round(DECK.freeH * u), tight: false });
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
