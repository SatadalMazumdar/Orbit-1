// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's sounds (src/lib/controlsound.ts, PROTOCOL 55.4) as data: every level's sound is short, never
// clips, and differs from the others of its set by rhythm or by where its notes go; the sets differ in timbre.
import { describe, expect, test } from 'vitest';
import { SOUNDS, SOUND_MAX, TIMBRES, envAt, peakBound, rhythm, shape, soundLength, volumeGain } from '../src/lib/controlsound';
import { LEVELS, SOUND_SETS } from '../src/lib/controllayout';

describe('the sounds', () => {
  test('every set has every level', () => {
    for (const s of SOUND_SETS) expect(Object.keys(SOUNDS[s]).sort()).toEqual([...LEVELS].sort());
  });
  test('each is under SOUND_MAX seconds', () => {
    for (const s of SOUND_SETS) for (const l of LEVELS) expect(soundLength(SOUNDS[s][l]), `${s} ${l}`).toBeLessThan(SOUND_MAX);
  });
  test('none can clip, even urgent’s loudest repeat at full volume', () => {
    for (const s of SOUND_SETS) for (const l of LEVELS) {
      const peak = peakBound(SOUNDS[s][l], TIMBRES[s]) * volumeGain(100, 9);
      expect(peak, `${s} ${l}`).toBeLessThan(1);
    }
  });
  test('the four levels of a set differ by rhythm or by shape', () => {
    for (const s of SOUND_SETS) {
      const sig = LEVELS.map((l) => JSON.stringify([rhythm(SOUNDS[s][l]), shape(SOUNDS[s][l])]));
      expect(new Set(sig).size, s).toBe(LEVELS.length);
    }
  });
  test('the same level keeps its character across sets: done and turn rise, caution falls, urgent repeats a note', () => {
    for (const s of SOUND_SETS) {
      expect(shape(SOUNDS[s].done).every((x) => x > 0), `${s} done`).toBe(true);
      expect(shape(SOUNDS[s].turn).every((x) => x > 0), `${s} turn`).toBe(true);
      expect(shape(SOUNDS[s].caution).every((x) => x < 0), `${s} caution`).toBe(true);
      expect(shape(SOUNDS[s].urgent)[0], `${s} urgent`).toBe(0);
      expect(SOUNDS[s].urgent.length, `${s} urgent`).toBe(3);
    }
  });
  test('the sets are different timbres', () => {
    expect(new Set(SOUND_SETS.map((s) => JSON.stringify(TIMBRES[s]))).size).toBe(SOUND_SETS.length);
    for (const s of SOUND_SETS) expect(TIMBRES[s].parts.reduce((a, [, g]) => a + g, 0), s).toBeCloseTo(1, 5);
  });
  test('every note is in hearing range and starts gently enough not to click', () => {
    for (const s of SOUND_SETS) for (const l of LEVELS) for (const n of SOUNDS[s][l]) {
      expect(n.f).toBeGreaterThan(200);
      expect(n.f).toBeLessThan(4000);
      expect(n.g).toBeGreaterThan(0);
      expect(n.d).toBeGreaterThan(TIMBRES[s].attack);
    }
  });
});

describe('loudness', () => {
  test('envAt: up in the attack, down to nothing at the end', () => {
    const n = { t: 0, f: 440, d: 0.5, g: 0.5 };
    expect(envAt(n, 0.01, -0.1)).toBe(0);
    expect(envAt(n, 0.01, 0.005)).toBeCloseTo(0.25);
    expect(envAt(n, 0.01, 0.01)).toBeCloseTo(0.5);
    expect(envAt(n, 0.01, 0.3)).toBeLessThan(0.05);
    expect(envAt(n, 0.01, 0.5)).toBe(0);
  });
  test('volumeGain: 0 is silent, quiet settings stay usable, repeats a little louder up to 1.5 ×', () => {
    expect(volumeGain(0)).toBe(0);
    expect(volumeGain(100)).toBeCloseTo(0.66);
    expect(volumeGain(40)).toBeGreaterThan(0.1);
    expect(volumeGain(100, 1)).toBeCloseTo(0.66 * 1.25);
    expect(volumeGain(100, 9)).toBeCloseTo(0.66 * 1.5);
    expect(volumeGain(150)).toBeCloseTo(0.66);
  });
});
