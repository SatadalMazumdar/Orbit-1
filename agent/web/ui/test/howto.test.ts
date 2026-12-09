// How-tos (lib/howto.ts, lib/shared/howto.json): one line and an example for every setting in the
// Settings index, keyed by its anchor (or its section id when it has none). The phones read the
// same file, so a setting without a how-to, or a how-to without a setting, fails here.
import { readFileSync } from 'node:fs';
import { describe, expect, test } from 'vitest';
import { HOWTO_PC, howTo, type HowToEntry, type HowToHost } from '../src/lib/howto';
import { WIN_ONLY, settingsItems } from '../src/lib/settings';
import { FEATURES } from '../src/lib/features';
import data from '../src/lib/shared/howto.json';
import features from '../src/lib/shared/features.json';

const winHost: HowToHost = { mac: false, win: true, here: 'this PC', mod: 'Ctrl', osName: 'Windows' };
const macHost: HowToHost = { mac: true, win: false, here: 'this Mac', mod: '⌘', osName: 'macOS' };
const linuxHost: HowToHost = { mac: false, win: false, here: 'this PC', mod: 'Ctrl', osName: 'Linux' };
const keyOf = (i: { anchor?: string; cat: string }) => i.anchor || i.cat;
const winKeys = settingsItems({ mac: false, Here: 'This PC', login: 'Start with Windows', hello: 'Windows Hello' }).map(keyOf);
const macKeys = settingsItems({ mac: true, Here: 'This Mac', login: 'Open at Login', hello: 'Touch ID' }).map(keyOf);
// Settings → Features' rows ("feature-<id>") explain themselves: their line in the shared feature list is the how-to,
// held to the same rules below. The page itself has a how-to.
const isFeatureRow = (k: string) => k.startsWith('feature-');
const allKeys = new Set([...winKeys, ...macKeys].filter((k) => !isFeatureRow(k)));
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

describe('the Features rows', () => {
  test('each row is a feature, with no how-to of its own, and the page has one', () => {
    const rows = [...winKeys, ...macKeys].filter(isFeatureRow);
    expect(rows.length).toBeGreaterThan(20);
    for (const k of rows) {
      expect(FEATURES.some((f) => `feature-${f.id}` === k), k).toBe(true);
      expect(Object.hasOwn(HOWTO_PC, k), k).toBe(false);
    }
    expect(howTo('features', winHost)).not.toBeNull();
  });
  test('their lines keep the how-to rules', () => {
    for (const f of FEATURES) {
      for (const s of [f.line, f.win?.line, f.mac?.line, f.linux?.line].filter((x): x is string => !!x)) {
        expect(s.length, f.id).toBeLessThanOrEqual(90);
        expect(s, f.id).toMatch(/^[A-Z“]/);
        expect(s, f.id).toMatch(/[.!?”]$/);
        expect(s, f.id).not.toMatch(/dynamic island|pomodoro|\bthe app\b|["']/i);
      }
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
      if (isFeatureRow(k)) continue; // its line is its how-to (below)
      expect(howTo(k, macHost), k).toBeNull();
      expect(howTo(k, winHost), k).not.toBeNull();
    }
  });
});

// The phones' half: keyed by each phone's own settings index (Android ui/SettingsIndex.kt `item("id", …)`, iPhone
// Core/SettingsIndex.swift `Item(id: "…", …)`). Every phone setting has one, every one belongs to a phone setting
// (Android ∪ iPhone), and `only` keeps it to the phone that has it. The phones test this too (HowToIndexTest,
// LearnTests); here it runs with the dashboard's CI.
describe('how-to data for the phones', () => {
  const repo = new URL('../../../../', import.meta.url);
  const ids = (path: string, re: RegExp) => new Set([...readFileSync(new URL(path, repo), 'utf8').matchAll(re)].map((m) => m[1]));
  const android = ids('android/app/src/main/java/dev/orbit/app/ui/SettingsIndex.kt', /item\("([a-z0-9-]+)"/g);
  const ios = ids('ios/Orbit/Core/SettingsIndex.swift', /id: "([a-z0-9-]+)"/g);
  type PhoneEntry = { how: string; eg: string; only?: 'android' | 'ios'; ios?: { how?: string; eg?: string } };
  const phone = (data as unknown as { phone: Record<string, PhoneEntry> }).phone;
  const forPhone = (e: PhoneEntry, p: 'android' | 'ios') => {
    const here = p === 'ios' ? 'this iPhone' : 'this phone', os = p === 'ios' ? 'iOS' : 'Android';
    const fill = (s: string) => s.replaceAll('{here}', here).replaceAll('{mod}', 'Ctrl').replaceAll('{os}', os);
    return { how: fill((p === 'ios' && e.ios?.how) || e.how), eg: fill((p === 'ios' && e.ios?.eg) || e.eg) };
  };

  test('both indexes were read', () => {
    expect(android.size).toBeGreaterThan(40);
    expect(ios.size).toBeGreaterThan(5);
  });

  test('every phone setting has a how-to for that phone', () => {
    expect([...android].filter((k) => !Object.hasOwn(phone, k) || phone[k].only === 'ios')).toEqual([]);
    expect([...ios].filter((k) => !Object.hasOwn(phone, k) || phone[k].only === 'android')).toEqual([]);
  });

  test('every phone how-to belongs to a phone setting', () => {
    expect(Object.keys(phone).filter((k) => !android.has(k) && !ios.has(k))).toEqual([]);
    for (const [k, e] of Object.entries(phone)) {
      if (e.only === 'android') expect(ios.has(k), k).toBe(false);
      if (e.only === 'ios') expect(android.has(k), k).toBe(false);
    }
  });

  test('short plain words on each phone', () => {
    for (const [k, e] of Object.entries(phone)) {
      expect(Object.keys(e).every((f) => ['how', 'eg', 'only', 'ios'].includes(f)), k).toBe(true);
      if (e.only) expect(['android', 'ios'], k).toContain(e.only);
      for (const s of [e.how, e.eg, e.ios?.how, e.ios?.eg].filter((x): x is string => !!x)) {
        expect(s, k).not.toMatch(/dynamic island|pomodoro|\bthe app\b/i);
        expect(s, k).not.toMatch(/["']/);
        for (const p of s.match(/\{(\w+)\}/g) || []) expect(['{here}', '{mod}', '{os}'], k).toContain(p);
      }
      for (const p of ['android', 'ios'] as const) {
        if (e.only && e.only !== p) continue;
        const t = forPhone(e, p);
        expect(t.how.length, `${k} how (${p})`).toBeLessThanOrEqual(90);
        expect(t.eg.length, `${k} example (${p})`).toBeLessThanOrEqual(100);
        expect(t.how, k).toMatch(/^[A-Z“]/);
        expect(t.how, k).toMatch(/[.!?”]$/);
      }
    }
  });
});

// Features (lib/shared/features.json): the phones' Features pages read it. Each phone's table (Android
// ui/FeatureTable.kt `Row(Features.X, …)`, iPhone Core/Features.swift `Row(id: "…", …)`) has a row for exactly the
// features that list that phone in `on`; every name and line fits and keeps the words rules, with the phone's own
// words where it has them. The phones test this too (FeatureTableTest, OrbitOffTests).
describe('features for the phones', () => {
  const repo = new URL('../../../../', import.meta.url);
  const read = (path: string) => readFileSync(new URL(path, repo), 'utf8');
  type Words = { name?: string; line?: string };
  type Feature = { id: string; name: string; line: string; on: string[]; android?: Words; ios?: Words };
  const list = (features as unknown as { features: Feature[] }).features;
  const phones = ['android', 'ios'] as const;
  const broken = (s: string) =>
    [/['"]/.test(s) && 'straight quote', /Dynamic Island|Pomodoro|the app/i.test(s) && 'banned word', !/^[A-Z]/.test(s) && 'not sentence case']
      .filter(Boolean);

  test('ids are unique and every feature names its devices', () => {
    expect(new Set(list.map((f) => f.id)).size).toBe(list.length);
    for (const f of list) expect(f.on.length, f.id).toBeGreaterThan(0);
  });

  test('every name and line fits and keeps the words rules on each phone', () => {
    for (const p of phones) {
      for (const f of list.filter((f) => f.on.includes(p))) {
        const name = f[p]?.name ?? f.name, line = f[p]?.line ?? f.line;
        expect(name.length, `${p} ${f.id} name`).toBeLessThanOrEqual(28);
        expect(line.length, `${p} ${f.id} line`).toBeLessThanOrEqual(90);
        expect([...broken(name), ...broken(line)], `${p} ${f.id}`).toEqual([]);
      }
    }
  });

  test('Android has a row for exactly its features', () => {
    const consts = Object.fromEntries(
      [...read('android/shared/src/main/java/dev/orbit/shared/Features.kt').matchAll(/const val ([A-Z_]+) = "([a-z-]+)"/g)].map((m) => [m[1], m[2]]),
    );
    const rows = [...read('android/app/src/main/java/dev/orbit/app/ui/FeatureTable.kt').matchAll(/Row\(Features\.([A-Z_]+),/g)].map((m) => consts[m[1]]);
    expect(rows.every(Boolean)).toBe(true);
    expect(new Set(rows)).toEqual(new Set(list.filter((f) => f.on.includes('android')).map((f) => f.id)));
  });

  test('the iPhone has a row for exactly its features', () => {
    const rows = [...read('ios/Orbit/Core/Features.swift').matchAll(/Row\(id: "([a-z-]+)"/g)].map((m) => m[1]);
    expect(new Set(rows)).toEqual(new Set(list.filter((f) => f.on.includes('ios')).map((f) => f.id)));
  });
});
