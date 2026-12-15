// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's page in Settings (lib/settings.ts, ControlScreenSettings.svelte): listed in "This PC" on
// Windows, found by the words people use for it, old deep links land on it, every row it indexes is drawn, and a Mac
// (no control screen) doesn't list it.
import { describe, expect, test } from 'vitest';
import { readFileSync } from 'node:fs';
import { CATS, WIN_ONLY, hereOf, placeOf, searchPages, sectionGone, settingsItems, type SettingsHost } from '../src/lib/settings';

const WIN: SettingsHost = { mac: false, Here: 'This PC', login: 'Start with Windows', hello: 'Windows Hello', os: 'windows' };
const MAC: SettingsHost = { mac: true, Here: 'This Mac', login: 'Open at Login', hello: 'Touch ID', os: 'darwin' };
const win = settingsItems(WIN), mac = settingsItems(MAC), here = hereOf(WIN), macHere = hereOf(MAC);
const rows = win.filter((i) => i.cat === 'control').map((i) => i.anchor!);
const page = readFileSync(new URL('../src/components/ControlScreenSettings.svelte', import.meta.url), 'utf8');

describe('the control screen page', () => {
  test('is a page of its own in This PC, after General', () => {
    const pc = CATS.filter((c) => c.group === 'pc').map((c) => c.id);
    expect(pc.slice(0, 2)).toEqual(['general', 'control']);
    expect(sectionGone('control', win, here)).toBe(false);
    expect(win.some((i) => i.cat === 'general' && i.anchor?.startsWith('control'))).toBe(false);
  });
  test('draws every row it indexes, each with its id', () => {
    expect(rows.length).toBeGreaterThanOrEqual(18);
    for (const a of rows) expect(page, a).toContain(`id="s-${a}"`);
    for (const a of rows) expect(WIN_ONLY.has(a), a).toBe(true);
  });
  test.each(['control screen', 'second monitor', 'agent monitor', 'edge light', 'small screen', 'kiosk', 'alert sound', 'portrait', 'dot matrix', 'film mode'])(
    'search “%s” leads to it', (q) => {
      const hits = searchPages(q, win, here);
      expect(hits.length, q).toBeGreaterThan(0);
      expect(hits[0].page, q).toBe('control');
    });
  test('old deep links land on it', () => {
    expect(placeOf('control', win, here)).toEqual({ page: 'control', anchor: '' });
    for (const a of ['control-display', 'control-open', 'control-startup', 'control-theme', 'control-idle', 'control-layout', 'control-alerts', 'control-edge'])
      expect(placeOf(a, win, here), a).toEqual({ page: 'control', anchor: a });
  });
  test('a Mac has no control screen: the page isn’t listed and search finds no row of it', () => {
    expect(mac.some((i) => i.cat === 'control')).toBe(false);
    expect(sectionGone('control', mac, macHere)).toBe(true);
    expect(searchPages('edge light', mac, macHere).flatMap((h) => h.items).some((i) => i.anchor?.startsWith('control'))).toBe(false);
  });
});
