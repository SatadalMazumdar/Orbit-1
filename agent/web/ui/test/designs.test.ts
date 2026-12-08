// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, test } from 'vitest';
import { readFileSync } from 'node:fs';
import { PREVIEW_H, PREVIEW_W, designPatch, designsOf, hex, pickerKey, preview, shapePath } from '../src/lib/designs';
import { islandOf } from '../src/lib/sync';

// a few designs as the agent serves them (platform.IslandDesign's JSON)
const minimal = { id: 'minimal', name: 'Minimal', desc: 'A short floating bar.', layout: 'minimal', barW: 64, barH: 8, textH: 26, round: 1, barColor: 0, barAccent: false, hang: false, margin: 8, rad: 18, theme: '', fill: 'tint', body: 0, edge: 'hairline', edgeW: 0, glow: 0, shadow: 1, band: '', bandW: 0, bandColor: 0, alpha: 0, mono: false, motion: 'classic', wide: 100, wings: 52, ink: 0 };
const notch = { ...minimal, id: 'notch', name: 'Notch', desc: 'A black tab.', barW: 96, hang: true, margin: 0, rad: 10, theme: 'dark', fill: 'solid', body: 0x050505, edge: 'none', motion: 'swell', wide: -40, wings: 48 };
const neon = { ...minimal, id: 'neon', name: 'Neon', theme: 'dark', fill: 'solid', body: 0x050507, edge: 'ring', edgeW: 2, glow: 0.35, barAccent: true, motion: 'bouncy', wide: 60, ink: 0x050507 };
const ember = { ...minimal, id: 'ember', name: 'Ember', band: 'left', bandW: 4, bandColor: 0xf59e0b, theme: 'dark', fill: 'solid', body: 0x1c1412, ink: 0x1c1412 };
const served = { designs: [minimal, notch, neon, ember], default: 'minimal', current: 'neon' };

describe('island designs (SYNC 2f)', () => {
  test('the list: malformed designs dropped, current and default known ids', () => {
    const l = designsOf({ ...served, designs: [...served.designs, { id: 3 }, null, 'x'] });
    expect(l.designs.map((d) => d.id)).toEqual(['minimal', 'notch', 'neon', 'ember']);
    expect(l.current).toBe('neon');
    expect(designsOf({ ...served, current: 'gone' }).current).toBe('minimal');
    expect(designsOf(undefined)).toEqual({ designs: [], default: '', current: '' });
  });

  test('island.design and island.showTime: from the agent, else the layout and off', () => {
    expect(islandOf({ island: { design: 'ember', showTime: true } as any })).toMatchObject({ design: 'ember', showTime: true });
    expect(islandOf({ island: { layout: 'compact' } })).toMatchObject({ design: 'compact', showTime: false, showDate: false });
    expect(islandOf({ island: { showTime: true, showDate: true } as any })).toMatchObject({ showTime: true, showDate: true });
    expect(islandOf({ island: { design: '<b>' } as any }).design).toBe('minimal');
  });

  test('picking one sends the design, its layout and the Mac opening that goes with it', () => {
    const [m, n] = designsOf(served).designs;
    expect(designPatch(n)).toEqual({ design: 'notch', layout: 'minimal', opening: 'swell' });
    expect(designPatch(m)).toEqual({ design: 'minimal', layout: 'minimal', opening: 'classic' });
  });

  test('every preview stays inside its box, the bar small and left of the card, on both platforms and themes', () => {
    for (const d of designsOf(served).designs) {
      for (const mac of [false, true]) {
        for (const dark of [false, true]) {
          const p = preview(d, dark, mac);
          for (const s of [p.bar, p.card]) {
            expect(s.x).toBeGreaterThanOrEqual(0);
            expect(s.y).toBeGreaterThanOrEqual(0);
            expect(s.x + s.w).toBeLessThanOrEqual(PREVIEW_W);
            expect(s.y + s.h).toBeLessThanOrEqual(PREVIEW_H);
            expect(s.r).toBeLessThanOrEqual(s.h / 2 + 0.001);
          }
          expect(p.bar.x + p.bar.w).toBeLessThan(p.card.x);
          expect(p.bar.h).toBeLessThanOrEqual(12);
          if (p.band) expect(p.band.x + p.band.w).toBeLessThanOrEqual(p.card.x + p.card.w + 0.001);
        }
      }
    }
  });

  test('previews follow the design: hanging, colours, ring, glow, band; the Mac draws the notch’s look', () => {
    const [m, n, ne, em] = designsOf(served).designs;
    expect(preview(n, false, false)).toMatchObject({ dark: true, bar: { hang: true, y: 0 }, card: { hang: true, y: 0, fill: '#050505' } });
    expect(preview(m, false, false)).toMatchObject({ dark: false, bar: { hang: false }, card: { hang: false, fill: '#fafafa' } });
    expect(preview(m, true, false).card.fill).toBe('#1c1c20');
    expect(preview(ne, true, false, 0x22c55e)).toMatchObject({ bar: { fill: '#22c55e' }, card: { stroke: '#22c55e', strokeW: 2, glow: '#22c55e' } });
    expect(preview(em, true, false).band).toMatchObject({ fill: '#f59e0b' });
    // the Mac: hangs from the top in the design's ink, no ring or band, never wider than island.width
    const mac = preview(ne, true, true);
    expect(mac).toMatchObject({ dark: true, card: { hang: true, fill: '#050507', stroke: '', glow: '' }, band: null });
    expect(preview(n, true, true).card.w).toBeLessThan(preview(n, true, false).card.w + 0.001);
    expect(hex(0xabc)).toBe('#000abc');
  });

  test('shapes: a hanging one is square on top, others round all over', () => {
    const s = { x: 10, y: 0, w: 40, h: 20, r: 6, hang: true, fill: '', stroke: '', strokeW: 0, glow: '', opacity: 1 };
    expect(shapePath(s)).toMatch(/^M10,0 H50 V14 A6,6/);
    expect(shapePath({ ...s, hang: false })).toMatch(/^M16,0 H44 A6,6 0 0 1 50,6/);
    expect(shapePath({ ...s, r: 99 })).toContain('A10,10'); // never more than half its height
  });

  test('arrow keys move through the grid and wrap; Home and End; other keys are not the picker’s', () => {
    // 20 designs in rows of 4
    expect(pickerKey('ArrowRight', 0, 20, 4)).toBe(1);
    expect(pickerKey('ArrowRight', 19, 20, 4)).toBe(0);
    expect(pickerKey('ArrowLeft', 0, 20, 4)).toBe(19);
    expect(pickerKey('ArrowDown', 1, 20, 4)).toBe(5);
    expect(pickerKey('ArrowDown', 17, 20, 4)).toBe(1);
    expect(pickerKey('ArrowUp', 5, 20, 4)).toBe(1);
    expect(pickerKey('ArrowUp', 1, 20, 4)).toBe(17);
    expect(pickerKey('ArrowUp', 2, 7, 3)).toBe(5); // a short last row: the last design in that column
    expect(pickerKey('ArrowUp', 1, 7, 3)).toBe(4);
    expect(pickerKey('Home', 9, 20, 4)).toBe(0);
    expect(pickerKey('End', 0, 20, 1)).toBe(19);
    expect(pickerKey('Enter', 3, 20, 4)).toBe(-1);
    expect(pickerKey('ArrowRight', 0, 0, 4)).toBe(-1);
  });

  test('the picker: a radio group of every design, roving focus, the two switches and Try it', () => {
    const src = readFileSync(new URL('../src/components/IslandDesigns.svelte', import.meta.url), 'utf8');
    expect(src).toContain('role="radiogroup" aria-label="Island design"');
    expect(src).toMatch(/role="radio"[^>]*aria-checked=\{on\}[^>]*tabindex=/);
    expect(src).toContain("api('/api/island/designs')");
    expect(src).toContain("api('/api/island/try', { method: 'POST' })");
    expect(src).toContain('aria-label="Show the time"');
    expect(src).toContain('aria-label="Show the date" disabled={!isl.showTime}');
    expect(src).toMatch(/minmax\(132px, 1fr\)/); // fits a phone: two or more columns at 360 px
    const settings = readFileSync(new URL('../src/components/Settings.svelte', import.meta.url), 'utf8');
    expect(settings).toContain("'Show the island'");
    expect(settings).toContain('<IslandDesigns {isl} mac={host.mac} set={setIsland} />');
  });
});
