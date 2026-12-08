// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, test } from 'vitest';
import { choicesOf, lookOf, lookPatch, none, openScene, restScene, shapePath, withChoice, type Look } from '../src/lib/islandlook';
import { islandOf } from '../src/lib/sync';
// GET /api/island/look as the agent serves it (platform.IslandLookChoices, written out by the agent)
import served from './islandlook.fixture.json';

const base: Look = { rest: 'notch', player: 'card', shortcutsAt: 'in', tiles: false, background: 'art', outline: 'thin', corners: 'round', accent: '' };

describe("the island's look (SYNC 2f)", () => {
  test('the choices parse, and an older agent has none', () => {
    const c = choicesOf(served)!;
    expect(c.rest.map((o) => o.id)).toEqual(['notch', 'pill', 'line', 'hidden']);
    expect(c.player.map((o) => o.name)).toEqual(['Compact', 'Card', 'Wide', 'Cover']);
    expect(c.shortcutsAt.map((o) => o.name)).toEqual(['In the island', 'Beside it', 'Off']);
    expect(c.background.map((o) => o.name)).toEqual(['Follows the music', 'Dark', 'Light', 'Same as system', 'See-through']);
    expect(c.outline.map((o) => o.name)).toEqual(['None', 'Thin line', 'Accent ring', 'Glow']);
    expect(c.corners.map((o) => o.name)).toEqual(['Round', 'Soft', 'Square']);
    expect(c.widths).toEqual(['normal', 'wide', 'wider']);
    expect(c.player[1].preview.widths.normal.g.h).toBeGreaterThan(c.player[0].preview.widths.normal.g.h);
    expect(choicesOf({})).toBeNull();
    expect(choicesOf({ designs: [] })).toBeNull();
    expect(choicesOf(null)).toBeNull();
  });

  test("a config's look, and what picking a choice sends", () => {
    expect(lookOf(islandOf({}))).toEqual({ ...base, shortcutsAt: 'beside' }); // floating shortcuts are on by default (SYNC 2e)
    expect(lookOf(islandOf({ island: { bar: false, rest: 'pill' } as any })).rest).toBe('hidden');
    expect(lookOf(islandOf({ island: { floatShortcuts: true, shortcuts: true } })).shortcutsAt).toBe('beside');
    expect(lookOf(islandOf({ island: { shortcuts: false } })).shortcutsAt).toBe('off');
    expect(lookPatch('rest', 'hidden')).toEqual({ rest: 'hidden', bar: false });
    expect(lookPatch('rest', 'line')).toEqual({ rest: 'line', bar: true });
    expect(lookPatch('shortcutsAt', 'beside')).toEqual({ shortcuts: true, floatShortcuts: true });
    expect(lookPatch('shortcutsAt', 'in')).toEqual({ shortcuts: true, floatShortcuts: false });
    expect(lookPatch('shortcutsAt', 'off')).toEqual({ shortcuts: false });
    expect(lookPatch('tiles', true)).toEqual({ shortcutStyle: 'tiles' });
    expect(lookPatch('player', 'wide')).toEqual({ player: 'wide' });
    expect(lookPatch('accent', '#22c55e')).toEqual({ accent: '#22c55e' });
  });

  test('the previews come from the agent: each player differs, every piece inside the island', () => {
    const c = choicesOf(served)!;
    const sigs = new Set<string>();
    for (const p of c.player) for (const w of c.widths) for (const at of ['in', 'beside', 'off'] as const) {
      const s = openScene(c, { ...withChoice(base, 'player', p.id), shortcutsAt: at }, true, w);
      const isl = s.clip!;
      expect(isl.w).toBe(p.preview.widths[w].w);
      for (const sh of s.shapes) {
        const [x0, y0, x1, y1] = sh.t === 'rect' ? [sh.x, sh.y, sh.x + sh.w, sh.y + sh.h] : [sh.cx - sh.r, sh.cy - sh.r, sh.cx + sh.r, sh.cy + sh.r];
        expect(x0).toBeGreaterThanOrEqual(0);
        expect(y0).toBeGreaterThanOrEqual(0);
        expect(x1).toBeLessThanOrEqual(s.w);
        expect(y1).toBeLessThanOrEqual(s.h);
      }
      if (w === 'normal' && at === 'off') sigs.add(JSON.stringify(s.shapes.map((sh) => (sh.t === 'rect' ? [sh.x, sh.y, sh.w, sh.h] : [sh.cx, sh.cy, sh.r]))));
    }
    expect(sigs.size).toBe(4);
    const g = c.player.find((o) => o.id === 'wide')!.preview.widths.normal.g;
    expect(none(g.sub)).toBe(true); // Wide: one line
  });

  test('colours, outlines and corners show in the preview', () => {
    const c = choicesOf(served)!;
    const isl = (l: Look, dark = true) => openScene(c, l, dark, 'normal').clip!;
    expect(isl(base).stroke).toBeTruthy();
    expect(isl(withChoice(base, 'outline', 'none')).stroke).toBeFalsy();
    expect(isl(withChoice(base, 'outline', 'glow')).glow).toBeTruthy();
    expect(isl(withChoice(base, 'outline', 'accent')).sw).toBe(2);
    expect(isl(withChoice(base, 'corners', 'square')).r).toBeLessThan(isl(base).r);
    expect(isl(withChoice(base, 'background', 'glass')).opacity).toBeLessThan(1);
    expect(isl(withChoice(base, 'background', 'light'), true).fill).not.toBe(isl(withChoice(base, 'background', 'dark'), true).fill);
    const acc = openScene(c, { ...base, outline: 'accent', accent: '#22c55e' }, true, 'normal').clip!;
    expect(acc.stroke).toBe('#22c55e');
    expect(isl(base).hang).toBe(true); // the notch's island hangs from the edge
    expect(isl(withChoice(base, 'rest', 'pill')).hang).toBe(false);
  });

  test('rest shapes: hidden draws nothing, the notch hangs, the time widens it', () => {
    const c = choicesOf(served)!;
    expect(restScene(c, withChoice(base, 'rest', 'hidden'), true).shapes).toEqual([]);
    const n = restScene(c, base, true).shapes[0];
    expect(n.t === 'rect' && n.y === 0 && n.hang && n.w === 96).toBe(true);
    const p = restScene(c, withChoice(base, 'rest', 'pill'), true, true).shapes;
    expect(p.length).toBe(2);
    expect(p[0].t === 'rect' && p[0].y > 0).toBe(true);
  });

  test('shapePath: square top corners when it hangs', () => {
    expect(shapePath({ x: 0, y: 0, w: 20, h: 10, r: 4, hang: true }).startsWith('M0,0 H20')).toBe(true);
    expect(shapePath({ x: 0, y: 0, w: 20, h: 10, r: 4 }).startsWith('M4,0')).toBe(true);
  });
});
