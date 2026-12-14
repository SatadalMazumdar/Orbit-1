// SPDX-License-Identifier: GPL-3.0-or-later
// Settings categories, deep links and search (lib/settings.ts).
import { describe, expect, test } from 'vitest';
import { readFileSync } from 'node:fs';
import { CATS, DEFAULT_CAT, GROUPS, catOf, groupLabel, hereOf, labelled, lanPCCode, placeOf, reflowText, searchSettings, sectionGone, settingsItems, trustedWith, withoutNetwork } from '../src/lib/settings';

const win = settingsItems({ mac: false, Here: 'This PC', login: 'Start with Windows', hello: 'Windows Hello' });
const mac = settingsItems({ mac: true, Here: 'This Mac', login: 'Open at Login', hello: 'Touch ID' });
const found = (q: string, items = win) => searchSettings(q, items).map((h) => [h.cat.id, h.items.map((i) => i.label)]);

describe('categories', () => {
  test('every category sits in a known group, every item in a known category', () => {
    const groups = new Set(GROUPS.map((g) => g.id)), cats = new Set(CATS.map((c) => c.id));
    expect(CATS.every((c) => groups.has(c.group))).toBe(true);
    expect(win.every((i) => cats.has(i.cat))).toBe(true);
    expect(cats.size).toBe(CATS.length);
  });
});

// The sidebar: Features, Devices, This PC (This Mac), More for a section that still has rows of its own, About.
describe('the sidebar', () => {
  const H = { mac: false, Here: 'This PC', login: 'Start with Windows', hello: 'Windows Hello', os: 'windows' };
  const M = { mac: true, Here: 'This Mac', login: 'Open at Login', hello: 'Touch ID', os: 'darwin' };
  const L = { mac: false, Here: 'This PC', login: 'Start at login', hello: '', os: 'linux' };
  // what each group lists on a computer, in order (a section whose rows all moved to feature pages isn't listed)
  const sidebar = (h: typeof H) => {
    const items = settingsItems(h), here = hereOf(h);
    return GROUPS.map((g) => [groupLabel(g.id, h), CATS.filter((c) => c.group === g.id && !sectionGone(c.id, items, here)).map((c) => c.label)])
      .filter(([, cs]) => cs.length);
  };
  test('Windows: four groups and About, no More', () => {
    expect(sidebar(H)).toEqual([
      ['', ['Features']],
      ['Devices', ['Add a phone or PC', 'Paired devices', 'Connections']],
      ['This PC', ['General', 'Control screen', 'Appearance', 'Privacy mode & pause', 'Lock Orbit', 'Permissions']],
      ['', ['About']],
    ]);
  });
  test('a Mac says This Mac', () => {
    expect(sidebar(M)[2]).toEqual(['This Mac', ['General', 'Appearance', 'Privacy mode & pause', 'Lock Orbit', 'Permissions']]);
    expect(sidebar(M).map(([g]) => g)).not.toContain('More');
  });
  test('Linux: the island’s section still has rows there, so More holds it', () => {
    const more = sidebar(L).find(([g]) => g === 'More');
    expect(more?.[1]).toContain('Island');
  });
  test('Settings opens on Features', () => {
    expect(DEFAULT_CAT).toBe('features');
  });
  test('old deep links still open the right page', () => {
    const items = settingsItems(H), here = hereOf(H);
    expect(placeOf('modules', items, here)).toEqual({ page: 'features', anchor: '' });
    expect(placeOf('island', items, here)).toEqual({ page: 'feature:island', anchor: '' });
    expect(placeOf('i-hide', items, here)).toEqual({ page: 'feature:island', anchor: 'i-hide' });
    expect(placeOf('features', items, here)).toEqual({ page: 'features', anchor: '' });
    expect(placeOf('feature-notes', items, here)).toEqual({ page: 'features', anchor: 'feature-notes' });
    expect(placeOf('perms', items, here)).toEqual({ page: 'perms', anchor: '' });
    expect(placeOf('c-lan', items, here)).toEqual({ page: 'conn', anchor: 'c-lan' });
  });
});

describe('deep links', () => {
  test('the links other screens use still open the right category', () => {
    // QuickSteps, Home, the palette, the island menu ("settings:island"), the launcher ("settings:pair")
    for (const [to, cat] of [['pair', 'pair'], ['paired', 'paired'], ['perms', 'perms'], ['modules', 'modules'], ['lock', 'lock'],
      ['labs', 'labs'], ['island', 'island'], ['dev', 'integrations'],
      ['pc', 'general'], ['quick', 'general'], ['look', 'look'], ['sync', 'sync'], ['dnd', 'modules'], ['clips', 'clips'],
      ['shots', 'clips'], ['pcshots', 'clips'], ['conn', 'conn'], ['about', 'about'], ['notes', 'notes'], ['dnd-apps', 'modules'],
      ['popups', 'modules'], ['popups-inorbit', 'modules'], ['popups-quiet', 'modules'], ['i-media', 'island'], ['i-meet', 'island'],
      ['labs-iospush', 'labs'], ['m-calls', 'modules']]) expect(catOf(to, win), to).toBe(cat);
  });
  test('rows that moved still open where they live now', () => {
    for (const [to, cat] of [['i-share', 'privacy'], ['n-dir', 'notes'], ['n-sync', 'notes'], ['n-ai', 'ai'], ['n-link', 'ai'], ['n-remote', 'ai'],
      ['n-questions', 'ai'], ['n-gaming', 'ai'], ['n-muted', 'ai'], ['n-quiet', 'ai'], ['screen-view', 'screen']]) expect(catOf(to, win), to).toBe(cat);
  });
  test('the new rows', () => {
    for (const [to, cat] of [['privacy', 'privacy'], ['privacy-mode', 'privacy'], ['privacy-auto', 'privacy'], ['pause', 'privacy'],
      ['screen', 'screen'], ['screen-admin', 'screen'], ['ai', 'ai']]) expect(catOf(to, win), to).toBe(cat);
  });
  test('every row anchor is unique to one category', () => {
    const by = new Map<string, string>();
    for (const i of win) if (i.anchor) { expect(by.get(i.anchor) ?? i.cat, i.anchor).toBe(i.cat); by.set(i.anchor, i.cat); }
  });
  test('nothing for an unknown or empty link', () => {
    expect(catOf('', win)).toBe('');
    expect(catOf('nope', win)).toBe('');
  });
});

describe('search', () => {
  test('finds a setting by its keywords and names its category', () => {
    expect(found('dark')).toEqual([['look', ['Theme']]]);
    expect(found('pin')).toEqual([['lock', ['Lock Orbit']]]);
    expect(found('localhost')).toEqual([]);
    expect(found('downloads')).toEqual([['features', ['Downloads watcher']], ['integrations', ['Tell my phones when a download finishes']]]); // Settings → Features
    expect(found('zoom')).toEqual([['privacy', ['Turn on while I share my screen']]]);
    expect(found('admin')).toEqual([['screen', ['Admin mode']]]);
  });
  test('Privacy mode, Pause Orbit and the island in screen shares', () => {
    const anchors = (q: string) => searchSettings(q, win).flatMap((h) => h.items.map((i) => i.anchor));
    expect(anchors('privacy mode')).toEqual(expect.arrayContaining(['privacy-mode']));
    expect(anchors('pause orbit')).toEqual(['pause']);
    expect(anchors('island screen share')).toEqual(['i-share']);
  });
  test('every word has to match the start of a word', () => {
    expect(found('scr rec')).toEqual([['perms', ['Permissions']], ['integrations', ['Meeting screenshots']]]);
    expect(found('ark')).toEqual([]);
  });
  test('a category name lists what is in it', () => {
    expect(found('appearance')).toEqual([['look', ['Theme', 'Colour']]]);
  });
  test('words follow the host', () => {
    expect(found('touch')).toEqual([]);
    expect(found('touch', mac)).toEqual([['lock', ['Lock Orbit']]]);
    expect(found('open at login', mac)).toEqual([['general', ['Open at Login']]]);
  });
  test('case, apostrophes and blanks', () => {
    expect(found('  ')).toEqual([]);
    expect(found('WHATS NEW')).toEqual([['about', ['Tour and what’s new']]]);
  });
});

describe('notifications from other devices (PROTOCOL 33)', () => {
  const anchors = (q: string) => searchSettings(q, win).flatMap((h) => h.items.map((i) => i.anchor));
  test('In Orbit only and its allowlist are found by the words people use', () => {
    expect(anchors('in orbit only')).toEqual(['popups-inorbit']);
    expect(anchors('notifications other devices')).toEqual(['popups-inorbit']);
    expect(anchors('allow pop')).toEqual(['popups-apps']);
    expect(anchors('approved')).toEqual(['popups-apps']);
    expect(found('keep inside')).toEqual([['modules', ['Notifications from other devices']]]);
  });
});

describe('trusted home networks', () => {
  test('"Trust this network" adds it once and drops pre-4.9 adapter names', () => {
    const home = 'Home · gw 3c:84:6a:12:34:56 · 192.168.1.0/24';
    expect(trustedWith(['en0', 'Office', 'wlan0'], home, ['en0', 'wlan0'])).toEqual(['Office', home]);
    expect(trustedWith([home], home, undefined)).toEqual([home]);
    expect(trustedWith(undefined, 'Home', [])).toEqual(['Home']);
  });
});

describe('licence text', () => {
  test('hard-wrapped lines become paragraphs; headings, list items and paragraphs stay apart', () => {
    const notices = '# Third-party notices\n\nOrbit is licensed under GPL-3.0-or-later. The ones that need a\nnotice of their own are at the end.\n\n## Go\n\nLicense: BSD-3-Clause\n\n```\nCopyright 2009 The Go Authors.\n\n   * Redistributions of source code must retain the above copyright\nnotice, this list of conditions.\n   * Neither the name\n```\n';
    expect(reflowText(notices)).toBe('# Third-party notices\n\nOrbit is licensed under GPL-3.0-or-later. The ones that need a notice of their own are at the end.\n\n## Go\n\nLicense: BSD-3-Clause\n\nCopyright 2009 The Go Authors.\n\n   * Redistributions of source code must retain the above copyright notice, this list of conditions.\n   * Neither the name');
    const gpl = '                    GNU GENERAL PUBLIC LICENSE\n                       Version 3, 29 June 2007\n\n  0. Definitions.\n\n    a) The work must carry prominent notices stating that you modified\n    it, and giving a relevant date.\n    b) The work must';
    expect(reflowText(gpl)).toBe('GNU GENERAL PUBLIC LICENSE Version 3, 29 June 2007\n\n  0. Definitions.\n\n    a) The work must carry prominent notices stating that you modified it, and giving a relevant date.\n    b) The work must');
  });
  test('the real notices keep every word', () => {
    const words = (t: string) => t.replace(/```/g, '').split(/\s+/).filter(Boolean);
    for (const f of ['../../../internal/notices/THIRD_PARTY_NOTICES.md', '../../../internal/notices/LICENSE']) {
      const t = readFileSync(new URL(f, import.meta.url), 'utf8');
      expect(words(reflowText(t))).toEqual(words(t));
    }
  });
});

describe('several home networks', () => {
  const home = 'gw 3c:84:6a:12:34:56 · 192.168.1.0/24', flat = 'gw 02:00:5e:00:00:01 · 10.0.0.0/24';
  test('remove takes the network and its label, and leaves no empty label map', () => {
    expect(withoutNetwork([home, flat], { [home]: 'Home', [flat]: 'Flat' }, flat)).toEqual({ networks: [home], labels: { [home]: 'Home' } });
    expect(withoutNetwork([home], { [home]: 'Home' }, home)).toEqual({ networks: [], labels: undefined });
    expect(withoutNetwork(undefined, undefined, home)).toEqual({ networks: [], labels: undefined });
  });
  test('rename sets, trims, caps and clears a label', () => {
    expect(labelled(undefined, home, '  Home  ')).toEqual({ [home]: 'Home' });
    expect(labelled({ [home]: 'Home' }, home, '')).toBeUndefined();
    expect(labelled({ [home]: 'Home' }, flat, 'x'.repeat(60))).toEqual({ [home]: 'Home', [flat]: 'x'.repeat(40) });
  });
});

describe('PC pairing code for the home network', () => {
  test('16 Crockford characters, typed loosely', () => {
    expect(lanPCCode('abcd-efgh-jkmn-pqrs')).toBe('ABCDEFGHJKMNPQRS');
    expect(lanPCCode('ABCD EFGH OOII LLLL')).toBe('ABCDEFGH00111111');
    expect(lanPCCode('ABCD-EFGH')).toBe('');
    expect(lanPCCode('ABCD-EFGH-JKMN-PQRU')).toBe('');
  });
});
