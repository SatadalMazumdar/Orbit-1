// SPDX-License-Identifier: GPL-3.0-or-later
// The music screen's drawing rules (lib/music.ts): roles per screen, the mood themes (matching the desktop clock's
// native ones), word-by-word reveal of featured lines (plain lines show whole), and the mirrored bars.
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { MOODS, MOOD_THEMES, bars, currentLines, featuredSize, moodTheme, moodVars, noteSeen, revealed, shows, type Line } from '../src/lib/music';

const line = (id: number, words: string[], featured: boolean, delays: number[] = []): Line =>
  ({ id, featured, done: false, words: words.map((t, i) => ({ id: id * 100 + i, t, d: delays[i] })) });

describe('shows', () => {
  it('no roles: everything; else only what was given', () => {
    expect(shows(undefined)).toEqual({ captions: true, visualizer: true, nowplaying: true });
    expect(shows([])).toEqual({ captions: true, visualizer: true, nowplaying: true });
    expect(shows(['visualizer'])).toEqual({ captions: false, visualizer: true, nowplaying: false });
    expect(shows(['captions', 'nowplaying'])).toEqual({ captions: true, visualizer: false, nowplaying: true });
  });
});

describe('mood themes', () => {
  it('one per mood, unknown falls back to the neutral one', () => {
    for (const m of MOODS) expect(MOOD_THEMES[m]).toBeTruthy();
    expect(moodTheme('happy')).toBe(MOOD_THEMES['']);
    expect(moodTheme(undefined)).toBe(MOOD_THEMES['']);
    expect(moodVars('energetic')['--m-a']).toBe('#ff2e88');
  });
  it('the same colours as the desktop clock draws (platform/deskclock.go)', () => {
    const go = readFileSync(new URL('../../../internal/platform/deskclock.go', import.meta.url), 'utf8');
    for (const [m, t] of Object.entries({ calm: MOOD_THEMES.calm, sad: MOOD_THEMES.sad, upbeat: MOOD_THEMES.upbeat, energetic: MOOD_THEMES.energetic })) {
      const name = { calm: 'music.Calm', sad: 'music.Sad', upbeat: 'music.Upbeat', energetic: 'music.Energetic' }[m]!;
      const row = go.split('\n').find((l) => l.includes(`${name}:`))!;
      expect(row, m).toContain(`bg: 0x${t.bg.slice(1).toUpperCase()}`);
      expect(row, m).toContain(`accent: 0x${t.a.slice(1).toUpperCase()}`);
      expect(row, m).toContain(`accent2: 0x${t.b.slice(1).toUpperCase()}`);
    }
  });
  it('calm and sad drift, the beat moods bounce harder', () => {
    expect(MOOD_THEMES.calm.bounce).toBeLessThan(MOOD_THEMES.upbeat.bounce);
    expect(MOOD_THEMES.energetic.bounce).toBe(1);
    expect(MOOD_THEMES.sad.motion).toBe('drift');
  });
});

describe('captions', () => {
  it('the current line is the last with words, the one before it dimmed', () => {
    const a = line(1, ['under', 'the', 'lights'], false), b = line(2, ['we', 'will', 'run'], true), empty = line(3, [], false);
    expect(currentLines([a, b, empty])).toEqual({ cur: b, prev: a });
    expect(currentLines([])).toEqual({ cur: null, prev: null });
  });
  it('a featured line reveals word by word by each word’s delay', () => {
    const l = line(1, ['we', 'will', 'run', 'away'], true, [0, 200, 400, 600]);
    const seen = new Map<number, number>();
    noteSeen(seen, [l], 1000);
    expect(revealed(l, seen, 1000).map((w) => w.t)).toEqual(['we']);
    expect(revealed(l, seen, 1250).map((w) => w.t)).toEqual(['we', 'will']);
    expect(revealed(l, seen, 1700).map((w) => w.t)).toEqual(['we', 'will', 'run', 'away']);
  });
  it('a plain line shows whole at once', () => {
    const l = line(1, ['and', 'the', 'night', 'goes', 'on'], false, [0, 170, 340, 510, 680]);
    const seen = new Map<number, number>();
    noteSeen(seen, [l], 0);
    expect(revealed(l, seen, 0)).toHaveLength(5);
  });
  it('a word keeps the time it was first seen; ids gone are forgotten past the limit', () => {
    const seen = new Map<number, number>();
    const l = line(1, ['a', 'b'], true);
    noteSeen(seen, [l], 10);
    noteSeen(seen, [l], 99);
    expect(seen.get(100)).toBe(10);
    noteSeen(seen, [line(2, ['c'], true)], 200, 1);
    expect([...seen.keys()]).toEqual([200]);
  });
  it('shorter featured lines are bigger', () => {
    expect(featuredSize(2)).toBeGreaterThan(featuredSize(5));
    expect(featuredSize(5)).toBeGreaterThan(featuredSize(8));
    expect(featuredSize(14)).toBeGreaterThan(0);
  });
});

describe('bars', () => {
  it('mirrors 16 bands into 32 with the bass in the middle', () => {
    const b = Array.from({ length: 16 }, (_, i) => (i === 0 ? 255 : 0));
    const v = bars({ b, l: 0.5, p: 0 }, 1);
    expect(v).toHaveLength(32);
    expect(v[15]).toBeCloseTo(0.9);
    expect(v[16]).toBeCloseTo(0.9);
    expect(v[0]).toBe(0);
    expect(v[31]).toBe(0);
  });
  it('lifts on the beat by the mood’s bounce, never past 1', () => {
    const b = Array(16).fill(200);
    expect(bars({ b, l: 1, p: 1 }, 1)[0]).toBeGreaterThan(bars({ b, l: 1, p: 0 }, 1)[0]);
    expect(Math.max(...bars({ b: Array(16).fill(255), l: 1, p: 1 }, 1))).toBe(1);
    expect(bars({ b, l: 1, p: 1 }, 0)[0]).toBeCloseTo(bars({ b, l: 1, p: 0 }, 0)[0]);
  });
  it('no frame: flat', () => {
    expect(bars(null, 1)).toEqual(Array(32).fill(0));
  });
});
