// SPDX-License-Identifier: GPL-3.0-or-later
// The desk clock's rules (lib/controldesk.ts): when it is the screen, its night hours, and how it shares the small
// displays people put it on (320 × 240 to 1024 × 600, standing, square) without cutting anything.
import { describe, expect, it } from 'vitest';
import { DESK_GIVE, battInfo, deskPlan, deskShows, fullFits, lineOf, nextLine, nightNow, type DeskPart } from '../src/lib/controldesk';

const ALL: Record<DeskPart, boolean> = { date: true, next: true, media: true, agents: true, info: true };
// the displays: the cheap USB / HDMI panels (3.5" to 7"), an old phone or tablet standing, square and round-ish ones
const SIZES: [number, number][] = [
  [320, 240], [240, 320], [480, 320], [320, 480], [480, 480], [720, 720], [800, 480], [480, 800], [1024, 600], [600, 1024], [1280, 400], [1920, 1080],
];

describe('fullFits / deskShows', () => {
  it('the controls from 800 × 480 lying or 480 × 800 standing, the desk clock below', () => {
    expect(fullFits(800, 480)).toBe(true);
    expect(fullFits(480, 800)).toBe(true);
    expect(fullFits(1024, 600)).toBe(true);
    expect(fullFits(799, 480)).toBe(false);
    expect(fullFits(800, 479)).toBe(false);
    expect(fullFits(480, 320)).toBe(false);
    expect(fullFits(320, 240)).toBe(false);
    expect(fullFits(720, 720)).toBe(false); // square: short either way
    expect(fullFits(480, 480)).toBe(false);
    expect(fullFits(0, 0)).toBe(true); // not measured yet
  });
  it('the layout turns it on anywhere; a small display has it either way', () => {
    expect(deskShows(true, 1920, 1080)).toBe(true);
    expect(deskShows(false, 1920, 1080)).toBe(false);
    expect(deskShows(false, 480, 320)).toBe(true);
  });
});

describe('nightNow', () => {
  it('across midnight, within a day, and never', () => {
    const n = { from: 22, to: 7 };
    expect([21, 22, 23, 0, 6, 7].map((h) => nightNow(n, h))).toEqual([false, true, true, true, true, false]);
    expect([12, 13, 14].map((h) => nightNow({ from: 13, to: 14 }, h))).toEqual([false, true, false]);
    expect(nightNow({ from: 0, to: 0 }, 0)).toBe(false);
  });
});

describe('deskPlan', () => {
  for (const [w, h] of SIZES) {
    it(`${w} × ${h}: nothing leaves the display and the clock keeps its room`, () => {
      for (const mini of [false, true]) {
        const p = deskPlan(w, h, ALL, mini);
        const H = h - 2 * p.pad;
        const rows = (p.show.includes('date') ? 1.5 : 0) + (p.show.includes('next') ? 1.3 : 0);
        const chips = p.show.filter((x) => x === 'media' || x === 'agents' || x === 'info').length;
        const foot = mini ? 2.9 : chips ? (p.wide ? 2.2 : 2.2 * chips) : 0;
        const n = (p.show.includes('date') ? 1 : 0) + (p.show.includes('next') ? 1 : 0) + (mini ? 1 : p.wide ? (chips ? 1 : 0) : chips);
        // the clock and every row add up to no more than the display
        expect(p.clock + (rows + foot + n * 0.6) * p.line).toBeLessThanOrEqual(H + 0.5);
        // the clock is the main thing: about half the height lying, a third standing (or what its width wants)
        expect(p.clock).toBeGreaterThanOrEqual(Math.min(H * (p.wide ? 0.5 : 0.36), (w - 2 * p.pad) / 2.4) - 1);
        // text never under 13 px
        expect(p.line).toBeGreaterThanOrEqual(13);
        // what dropped, dropped in the give-way order
        const gone = DESK_GIVE.filter((x) => !p.show.includes(x));
        expect(DESK_GIVE.slice(0, gone.length).every((x) => gone.includes(x)) || p.wide).toBe(true);
      }
    });
  }
  it('a shared footer row keeps the chips that fit across', () => {
    expect(deskPlan(480, 320, ALL).show).toEqual([...DESK_GIVE]); // 480 px holds the three, each at its least
    const p = deskPlan(320, 240, ALL);
    expect(p.wide).toBe(true);
    expect(p.show).toContain('date');
    expect(p.show).toContain('agents');
    expect(p.show).not.toContain('info'); // the batteries go first on a 320 px row
  });
  it('the common panels show the date at least, and 800 × 480 everything', () => {
    for (const [w, h] of SIZES) expect(deskPlan(w, h, ALL).show).toContain('date');
    expect(deskPlan(800, 480, ALL).show).toEqual([...DESK_GIVE]);
    expect(deskPlan(480, 800, ALL).show).toEqual([...DESK_GIVE]);
    expect(deskPlan(720, 720, ALL).show).toEqual([...DESK_GIVE]);
  });
  it('standing, each chip has a row; lying, they share one', () => {
    expect(deskPlan(480, 800, ALL).wide).toBe(false);
    expect(deskPlan(480, 480, ALL).wide).toBe(false);
    expect(deskPlan(480, 320, ALL).wide).toBe(true);
  });
  it('only what there is shows', () => {
    expect(deskPlan(800, 480, { date: true }).show).toEqual(['date']);
    expect(deskPlan(800, 480, {}).show).toEqual([]);
  });
  it('the line grows with the display, within 13 to 34 px', () => {
    expect(lineOf(320, 240)).toBe(13);
    expect(lineOf(800, 480)).toBe(26);
    expect(lineOf(3840, 2160)).toBe(34);
  });
});

describe('nextLine', () => {
  const at = (d: Date) => `${d.getUTCHours()}:${String(d.getUTCMinutes()).padStart(2, '0')}`;
  const now = Date.parse('2026-12-18T09:00:00Z');
  it('in minutes within the hour, at a time later, now while it runs', () => {
    expect(nextLine({ title: 'Standup', start: '2026-12-18T09:12:00Z', end: '2026-12-18T09:30:00Z' }, now, at)).toBe('Standup in 12 min');
    expect(nextLine({ title: 'Review', start: '2026-12-18T16:30:00Z', end: '2026-12-18T17:00:00Z' }, now, at)).toBe('Review at 16:30');
    expect(nextLine({ title: 'Standup', start: '2026-12-18T08:50:00Z', end: '2026-12-18T09:10:00Z' }, now, at)).toBe('Standup now');
    expect(nextLine({ title: '', start: '2026-12-18T09:30:00Z' }, now, at)).toBe('Busy in 30 min');
  });
  it('nothing for none, an ended one, or one more than 12 hours away', () => {
    expect(nextLine(null, now, at)).toBe('');
    expect(nextLine({ title: 'Old', start: '2026-12-18T07:00:00Z', end: '2026-12-18T08:00:00Z' }, now, at)).toBe('');
    expect(nextLine({ title: 'Tomorrow', start: '2026-12-19T09:30:00Z' }, now, at)).toBe('');
  });
});

describe('battInfo', () => {
  it('a low one first, at most two, charging marked', () => {
    expect(battInfo([{ name: 'Pixel 8', level: 82 }, { name: 'Tab', level: 12 }, { name: 'Old', level: 50 }])).toBe('Tab 12% · Pixel 8 82%');
    expect(battInfo([{ name: 'Pixel 8', level: 40, charging: true }])).toBe('Pixel 8 40% ⚡');
    expect(battInfo([{ name: 'Pixel 8', level: 82 }, { name: 'Tab', level: 12 }], 1)).toBe('Tab 12%');
    expect(battInfo([{ name: 'Pixel 8' }, { name: 'X', level: -1 }])).toBe('');
  });
});
