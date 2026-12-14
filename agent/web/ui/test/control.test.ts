// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's pure helpers (src/lib/control.ts, PROTOCOL 55) and its fragment (src/lib/boot.ts).
import { expect, test } from 'vitest';
import { WAKE_MS, battLine, darkNow, displayName, elapsed, pickDefault, sizeLabel, type ControlDisplay } from '../src/lib/control';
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
