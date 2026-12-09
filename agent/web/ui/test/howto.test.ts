// How-tos (lib/howto.ts, lib/shared/howto.json): one line and an example for every setting in the
// Settings index, keyed by its anchor (or its section id when it has none). The phones read the
// same file, so a setting without a how-to, or a how-to without a setting, fails here.
import { describe, expect, test } from 'vitest';
import { HOWTO_PC, howTo, type HowToEntry, type HowToHost } from '../src/lib/howto';
import { WIN_ONLY, settingsItems } from '../src/lib/settings';
import data from '../src/lib/shared/howto.json';

const winHost: HowToHost = { mac: false, win: true, here: 'this PC', mod: 'Ctrl', osName: 'Windows' };
const macHost: HowToHost = { mac: true, win: false, here: 'this Mac', mod: '⌘', osName: 'macOS' };
const linuxHost: HowToHost = { mac: false, win: false, here: 'this PC', mod: 'Ctrl', osName: 'Linux' };
const keyOf = (i: { anchor?: string; cat: string }) => i.anchor || i.cat;
const winKeys = settingsItems({ mac: false, Here: 'This PC', login: 'Start with Windows', hello: 'Windows Hello' }).map(keyOf);
const macKeys = settingsItems({ mac: true, Here: 'This Mac', login: 'Open at Login', hello: 'Touch ID' }).map(keyOf);
const allKeys = new Set([...winKeys, ...macKeys]);
const texts = (e: HowToEntry) => [e.how, e.eg, e.mac?.how, e.mac?.eg].filter((s): s is string => !!s);

describe('how-to data', () => {
  test('the file has a pc part and a phone part', () => {
    expect(Object.keys(data).sort()).toEqual(['pc', 'phone']);
  });

  test('every setting in the index has a how-to', () => {
    expect([...allKeys].filter((k) => !Object.hasOwn(HOWTO_PC, k))).toEqual([]);
  });

  test('every how-to belongs to a setting in the index', () => {
    expect(Object.keys(HOWTO_PC).filter((k) => !allKeys.has(k))).toEqual([]);
  });

  test('one short line and one short example, on every host', () => {
    for (const h of [winHost, macHost, linuxHost]) {
      for (const k of Object.keys(HOWTO_PC)) {
        const t = howTo(k, h);
        if (!t) continue;
        expect(t.how.length, `${k} how`).toBeLessThanOrEqual(90);
        expect(t.eg.length, `${k} example`).toBeLessThanOrEqual(100);
        expect(t.how, k).toMatch(/^[A-Z“]/);
        expect(t.how, k).toMatch(/[.!?”]$/);
        expect(t.how + t.eg, k).not.toMatch(/\{\w+\}/);
      }
    }
  });

  test('plain words only', () => {
    for (const [k, e] of Object.entries(HOWTO_PC)) {
      for (const s of texts(e)) {
        expect(s, k).not.toMatch(/dynamic island|pomodoro|\bthe app\b/i);
        expect(s, k).not.toMatch(/["']/); // curly quotes and apostrophes
        for (const p of s.match(/\{(\w+)\}/g) || []) expect(['{here}', '{mod}', '{os}'], k).toContain(p);
      }
    }
  });

  test('only and mac are the known shapes', () => {
    for (const [k, e] of Object.entries(HOWTO_PC)) {
      expect(Object.keys(e).every((f) => ['how', 'eg', 'only', 'mac'].includes(f)), k).toBe(true);
      if (e.only) expect(['win', 'mac'], k).toContain(e.only);
      if (e.mac) expect(Object.keys(e.mac).every((f) => ['how', 'eg'].includes(f)), k).toBe(true);
    }
  });
});

describe('howTo()', () => {
  const all: Record<string, HowToEntry> = {
    a: { how: 'Names {here}.', eg: 'Press {mod}+K on {os}.' },
    w: { how: 'Windows only.', eg: 'Try it.', only: 'win' },
    m: { how: 'Mac only.', eg: 'Try it.', only: 'mac' },
    o: { how: 'Base.', eg: 'Base example.', mac: { eg: 'Mac example.' } },
  };

  test('fills the placeholders for the host', () => {
    expect(howTo('a', winHost, all)).toEqual({ how: 'Names this PC.', eg: 'Press Ctrl+K on Windows.' });
    expect(howTo('a', macHost, all)).toEqual({ how: 'Names this Mac.', eg: 'Press ⌘+K on macOS.' });
  });

  test('hides a how-to the host can’t use', () => {
    expect(howTo('w', winHost, all)).not.toBeNull();
    expect(howTo('w', macHost, all)).toBeNull();
    expect(howTo('w', linuxHost, all)).toBeNull();
    expect(howTo('m', macHost, all)).not.toBeNull();
    expect(howTo('m', winHost, all)).toBeNull();
  });

  test('a Mac uses its own text where it has one', () => {
    expect(howTo('o', macHost, all)).toEqual({ how: 'Base.', eg: 'Mac example.' });
    expect(howTo('o', winHost, all)).toEqual({ how: 'Base.', eg: 'Base example.' });
  });

  test('unknown keys and inherited names give nothing', () => {
    expect(howTo('nope', winHost, all)).toBeNull();
    expect(howTo('toString', winHost, all)).toBeNull();
  });

  test('Windows-only rows stay off a Mac in the real data', () => {
    for (const k of WIN_ONLY) {
      expect(howTo(k, macHost), k).toBeNull();
      expect(howTo(k, winHost), k).not.toBeNull();
    }
  });
});
