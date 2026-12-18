// SPDX-License-Identifier: GPL-3.0-or-later
// The music screen's drawing rules (lib/music.ts): roles per screen, the mood themes (matching the desktop clock's
// native ones) and the mirrored bars.
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { MOODS, MOOD_THEMES, ROLES, bars, easeBars, moodTheme, moodVars, shows } from '../src/lib/music';

describe('shows', () => {
  it('no roles: everything; else only what was given', () => {
    expect(shows(undefined)).toEqual({ visualizer: true, nowplaying: true });
    expect(shows([])).toEqual({ visualizer: true, nowplaying: true });
    expect(shows(['visualizer'])).toEqual({ visualizer: true, nowplaying: false });
    expect(shows(['nowplaying'])).toEqual({ visualizer: false, nowplaying: true });
  });
  it('the roles are the visualizer and what’s playing, as the agent names them (internal/music/roles.go)', () => {
    const go = readFileSync(new URL('../../../internal/music/roles.go', import.meta.url), 'utf8');
    expect([...go.matchAll(/Role\w+ += "(\w+)"/g)].map((m) => m[1]).sort()).toEqual([...ROLES].sort());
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

describe('easeBars', () => {
  it('rises fast and falls slowly', () => {
    const [up] = easeBars([0], [1]), [down] = easeBars([1], [0]);
    expect(up).toBeGreaterThan(0.5);
    expect(down).toBeGreaterThan(0.5);
    expect(easeBars([], [0.4])[0]).toBeCloseTo(0.24);
  });
});
