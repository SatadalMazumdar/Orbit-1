// SPDX-License-Identifier: GPL-3.0-or-later
// Which rows a Settings page shows (lib/pagerows.ts) and where each setting lives (lib/settings.ts): every row on the
// page has an index entry and every entry a row; a feature that is off hides its rows; each setting is on one page;
// deep links land.
import { describe, expect, test } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { ANCHOR_CAT, ANCHOR_FEAT, CATS, PARTS, WIN_ONLY, catOff, featureAnchors, featurePage, heirs, hereOf, homeOf, itemOff, movedAnchors, offAnchors, pageFeature, pageParts, placeOf,
  searchPages, searchSettings, sectionGone, sectionPage, settingsItems, type SettingsHost, type SettingsItem } from '../src/lib/settings';
import { FEATURES, FEATURE_ICON, FEATURE_UI, featuresHere } from '../src/lib/features';
import { FIX } from '../src/lib/drill';
import { FIRST, HIDE, markRows, type RowEl } from '../src/lib/pagerows';
import { CLAUDE_KEY_ACTIONS } from '../src/lib/claudekeys';
import { DICT_ROLES } from '../src/lib/dictate';

const WIN: SettingsHost = { mac: false, Here: 'This PC', login: 'Start with Windows', hello: 'Windows Hello' };
const MAC: SettingsHost = { mac: true, Here: 'This Mac', login: 'Open at Login', hello: 'Touch ID' };
const LINUX: SettingsHost = { mac: false, Here: 'This PC', login: 'Start at login', hello: '', os: 'linux' };
const win = settingsItems(WIN), mac = settingsItems(MAC), linux = settingsItems(LINUX);
const here = hereOf(WIN);
const src = new URL('../src/', import.meta.url).pathname;

// Settings.svelte and every component it renders, by their imports
function renderTree(): string[] {
  const seen = new Set<string>();
  const walk = (f: string) => {
    if (seen.has(f)) return;
    seen.add(f);
    for (const m of readFileSync(f, 'utf8').matchAll(/from '(\.[^']*\/[A-Z][^'\/]*\.svelte)'/g)) walk(join(dirname(f), m[1]));
  };
  walk(join(src, 'components/Settings.svelte'));
  return [...seen];
}
// the "s-<anchor>" element ids those files render; {r} / {a} in an id are the values its {#each} runs over
const EACH: Record<string, string[]> = {
  's-voice-dictate-{r}': DICT_ROLES, 's-voice-claude-key-{a}': CLAUDE_KEY_ACTIONS, 's-voice-meeting-key-{a}': ['meeting', 'record'],
  's-feature-{f.id}': featuresHere('windows').map((f) => f.id), // Settings → Features, a row per feature here
};
function pageIds(): Map<string, string> {
  const ids = new Map<string, string>();
  for (const f of renderTree()) {
    for (const m of readFileSync(f, 'utf8').matchAll(/(?:id|hoursId|pauseId)=["']s-([a-z][a-z0-9-]*(?:\{[\w.]+\})?)["']|'s-([a-z][a-z0-9-]*)'\)\}|\? undefined : 's-([a-z][a-z0-9-]*)'\}/g)) {
      const id = m[1] || m[2] || m[3];
      const each = EACH[`s-${id}`];
      if (id.includes('{') && !each) throw new Error(`${f}: no values for s-${id}`);
      for (const x of each ? each.map((v) => id.replace(/\{[\w.]+\}/, v)) : [id]) ids.set(x, f.split('/src/')[1]);
    }
  }
  return ids;
}

describe('one index, no second list', () => {
  const ids = pageIds();
  const anchors = new Set(win.map((i) => i.anchor).filter(Boolean));
  test('the page tree is found', () => {
    expect(renderTree().length).toBeGreaterThan(15);
    expect(ids.size).toBeGreaterThan(120);
  });
  test('every row id on the page has an index entry (or names a category, or is an old alias)', () => {
    const bad = [...ids].filter(([id]) => !anchors.has(id) && !CATS.some((c) => c.id === id) && !(id in ANCHOR_CAT)).map(([id, f]) => `${f}: s-${id}`);
    expect(bad).toEqual([]);
  });
  test('every anchor in the index is rendered', () => {
    expect([...anchors].filter((a) => !ids.has(a!))).toEqual([]);
  });
  test('a Mac’s index is Windows’ less what a Mac doesn’t have', () => {
    expect(mac.map((i) => i.anchor)).toEqual(win.filter((i) => !i.anchor || !WIN_ONLY.has(i.anchor)).map((i) => i.anchor));
    expect(mac.filter((i) => i.anchor && WIN_ONLY.has(i.anchor))).toEqual([]);
    expect([...WIN_ONLY].filter((a) => !win.some((i) => i.anchor === a))).toEqual([]);
  });
});

describe('search', () => {
  const marks = (q: string) => searchSettings(q, win).flatMap((h) => h.items.map((i) => i.anchor || i.cat));
  test('searches every setting', () => {
    expect(marks('tailscale')).toEqual(['agents', 'n-remote', 'c-ts']);
    expect(marks('dark')).toEqual(['theme']);
    expect(marks('dictation')).toEqual(expect.arrayContaining(['voice-dictate', 'voice-dictate-hold', 'voice-dictate-toggle', 'voice-dictate-clean']));
  });
  // Shared mouse and keyboard: what to allow first, found by this system's words (SHAREX-CONTRACT 3)
  test('finds what a Mac or Linux must allow for the shared mouse', () => {
    const on = (q: string, items: SettingsItem[]) => searchSettings(q, items).flatMap((h) => h.items.map((i) => i.anchor || i.cat));
    for (const q of ['permission', 'accessibility', 'input monitoring']) expect(on(q, mac), q).toContain('share-needs');
    for (const q of ['permission', 'udev']) expect(on(q, linux), q).toContain('share-needs');
    expect(on('accessibility', win)).not.toContain('share-needs');
  });
});

// Every place that opens Settings at a section or row, read from the sources, so a new caller is checked too.
describe('deep links land', () => {
  const read = (dir: string, ext: RegExp): string[] => readdirSync(dir, { withFileTypes: true })
    .flatMap((e) => (e.isDirectory() ? read(`${dir}/${e.name}`, ext) : ext.test(e.name) ? [`${dir}/${e.name}`] : []));
  const callers = () => {
    const out = new Set<string>();
    for (const f of read(src.replace(/\/$/, ''), /\.(svelte|ts)$/)) {
      for (const m of readFileSync(f, 'utf8').matchAll(/(?:openSheet|open)\('settings', '([a-z-]+)'\)/g)) out.add(m[1]);
    }
    for (const f of read(new URL('../../../internal', import.meta.url).pathname, /\.go$/)) {
      const s = readFileSync(f, 'utf8');
      for (const m of s.matchAll(/"settings:([a-z-]+)"/g)) out.add(m[1]);
      for (const m of s.matchAll(/SheetIntent\("settings", "([a-z-]+)"\)/g)) out.add(m[1]);
    }
    return [...out].sort();
  };
  test('the callers are the ones checked here', () => {
    expect(callers()).toEqual(['conn', 'extensions', 'features', 'island', 'lock', 'modules', 'n-gaming-auto', 'pair', 'paired', 'pause', 'perms', 'privacy', 'screen-view', 'voice-claude', 'voice-meeting']);
  });
  // Where each lands now that a feature's settings are on its page (lib/settings.ts placeOf): an old section that's
  // gone opens the feature page that took its rows, or the Features list when they went to several.
  test('each opens where its setting is now', () => {
    const lands = Object.fromEntries(callers().map((to) => [to, placeOf(to, win, here).page]));
    expect(lands).toEqual({
      conn: 'conn', extensions: 'feature:extensions', features: 'features', island: 'feature:island', lock: 'lock', modules: 'features', 'n-gaming-auto': 'feature:agents', pair: 'pair',
      paired: 'paired', pause: 'privacy', perms: 'perms', privacy: 'privacy', 'screen-view': 'feature:screen', 'voice-claude': 'feature:claude', 'voice-meeting': 'feature:meetings',
    });
  });
  // The links no literal names: the drill's "open the setting that fixes it" and the rows a feature's setup opens
  test('the drill’s fixes and the setups land on their feature’s page, at the row', () => {
    const at = (to: string) => { const p = placeOf(to, win, here); return `${p.page}#${p.anchor}`; };
    expect(Object.fromEntries(Object.values(FIX).filter(Boolean).map((to) => [to, at(to)]))).toEqual({
      pair: 'pair#', 'i-media': 'feature:island#i-media', 'i-snooze': 'feature:island#i-snooze', voice: 'feature:voice#voice', 'voice-mic': 'feature:voice#voice-mic',
    });
    for (const [f, u] of Object.entries(FEATURE_UI)) if (u.setup) expect(at(u.setup), f).toBe(`feature:${f}#${u.setup}`);
  });
  test('the other links and old aliases', () => {
    const at = (to: string) => { const p = placeOf(to, win, here); return `${p.page}#${p.anchor}`; };
    expect(['pc', 'dev', 'conn', 'c-full', 'popups', '', 'nope'].map(at)).toEqual([
      'general#pc', 'feature:downloads#dev-downloads', 'conn#', 'conn#c-full', 'feature:notifications#popups', '#', '#',
    ]);
  });
});

// Simple and Advanced are gone: the choice an earlier build stored on this device is dropped, and gone at the next save.
describe('an earlier build’s view choice', () => {
  test('is not kept', async () => {
    const store = new Map<string, string>([['orbit.prefs', JSON.stringify({ settingsView: 'advanced', other: 1 })]]);
    (globalThis as any).localStorage = { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => store.set(k, v), removeItem: (k: string) => store.delete(k) };
    const prefs = await import('../src/lib/prefs');
    expect(prefs.pref('settingsView', 'none')).toBe('none');
    prefs.setPref('other', 2);
    expect(JSON.parse(store.get(prefs.K.prefs)!)).toEqual({ other: 2 });
    delete (globalThis as any).localStorage;
  });
});

// A small stand-in for the DOM: enough for markRows.
class El implements RowEl {
  attrs = new Map<string, string>();
  children: El[];
  classList: { contains(c: string): boolean };
  constructor(public tagName: string, public id: string, cls: string, kids: El[] = [], attrs: Record<string, string> = {}) {
    const set = new Set(cls.split(' ').filter(Boolean));
    this.classList = { contains: (c) => set.has(c) };
    this.children = kids;
    for (const [k, v] of Object.entries(attrs)) this.attrs.set(k, v);
  }
  getAttribute(n: string) { return this.attrs.get(n) ?? null; }
  hasAttribute(n: string) { return this.attrs.has(n); }
  toggleAttribute(n: string, on: boolean) { if (on) this.attrs.set(n, ''); else this.attrs.delete(n); return on; }
  get hidden() { return this.hasAttribute(HIDE); }
}
const row = (id = '', kids: El[] = [], attrs: Record<string, string> = {}) => new El('DIV', id ? `s-${id}` : '', 'row', kids, attrs);
const h3 = (id = '') => new El('H3', id ? `s-${id}` : '', 'label');
const group = (kids: El[], id = '') => new El('DIV', id ? `s-${id}` : '', 'group', kids);
const page = (kids: El[]) => new El('DIV', '', 'pb', kids);

describe('the page marks its rows', () => {
  test('rows hide by their anchor; rows without one go with the row or heading before them', () => {
    const detail = row(), intro = row(), sub = row();
    const p = page([
      group([row('on'), detail, row('off'), sub]),
      h3('head'), group([intro, row('on2')]),
    ]);
    markRows(p, new Set(['off', 'head']));
    expect([detail.hidden, sub.hidden, intro.hidden]).toEqual([false, true, true]);
  });
  test('a group with nothing showing hides, and its heading with it; a heading without an id starts afresh', () => {
    const g = group([row('a'), row('b')]), head = h3('sec'), plain = h3(), g2 = group([row()]);
    const p = page([group([row('keep')]), head, g, plain, g2]);
    markRows(p, new Set(['a', 'b', 'sec']));
    expect([g.hidden, head.hidden]).toEqual([true, true]);
    expect([plain.hidden, g2.hidden]).toEqual([false, false]); // a row of no anchor shows
  });
  test('a group with an id owns its rows', () => {
    const inner = row(), g = group([inner], 'drive');
    markRows(page([group([row('dir')]), h3(), g]), new Set(['drive']));
    expect([inner.hidden, g.hidden]).toEqual([true, true]);
    markRows(page([group([row('dir')]), h3(), g]), new Set(['dir']));
    expect([inner.hidden, g.hidden]).toEqual([false, false]);
  });
  test('nothing to hide leaves no marks, also after a page that hid some', () => {
    const a = row('a'), b = row('b'), p = page([group([a, b])]);
    markRows(p, new Set(['b']));
    expect(b.hidden).toBe(true);
    markRows(p);
    expect([a.hidden, b.hidden, a.hasAttribute(FIRST)]).toEqual([false, false, false]);
  });
  test('the first row showing in a group is marked, so it draws no line above it', () => {
    const a = row('a'), b = row('b'), c = row('c');
    markRows(page([group([a, b, c])]), new Set(['a']));
    expect([a.hasAttribute(FIRST), b.hasAttribute(FIRST), c.hasAttribute(FIRST)]).toEqual([false, true, false]);
  });
  test('a section’s intro line shows even when every row hides', () => {
    const intro = new El('P', '', 'hint lead');
    markRows(page([intro, group([row('x'), row('y')]), h3('z'), group([row()])]), new Set(['x', 'y', 'z']));
    expect(intro.hidden).toBe(false);
  });
});

// Settings → Features (lib/features.ts): a feature that is off hides its rows, by the index's feat.
describe('features turned off', () => {
  const ids = new Set(FEATURES.map((f) => f.id));
  test('every feat in the index is a feature, and the Features page rows have none', () => {
    expect(win.filter((i) => i.feat && !ids.has(i.feat)).map((i) => i.anchor)).toEqual([]);
    expect(win.filter((i) => i.cat === 'features' && i.feat)).toEqual([]);
  });
  test('one anchor, one feature', () => {
    for (const a of new Set(win.map((i) => i.anchor).filter(Boolean)))
      expect(new Set(win.filter((i) => i.anchor === a).map((i) => i.feat || '')).size, a).toBe(1);
  });
  test('each feature with a setup row names a row of its own', () => {
    for (const f of FEATURES) {
      const rows = win.filter((i) => i.feat === f.id);
      expect(rows.every((i) => !!i.anchor), f.id).toBe(true);
    }
  });
  test('the rows of a feature that is off hide', () => {
    const a = row('voice'), b = row('voice-mic'), c = row('theme'), d = row('extra');
    const p = page([group([a, b, c, d])]);
    markRows(p, new Set(['voice', 'voice-mic']));
    expect([a.hidden, b.hidden, c.hidden, d.hidden]).toEqual([true, true, false, false]);
    expect(c.hasAttribute(FIRST)).toBe(true);
  });
  test('a row of a feature that is off hides, also with an alert in it', () => {
    const a = row('voice', [new El('SMALL', '', 'err', [], { role: 'alert' })]);
    markRows(page([group([a])]), new Set(['voice']));
    expect(a.hidden).toBe(true);
  });
  test('nothing off, nothing changes', () => {
    const a = row('voice'), b = row('theme');
    markRows(page([group([a, b])]));
    expect([a.hidden, b.hidden, a.hasAttribute(FIRST)]).toEqual([false, false, false]);
  });
  test('offAnchors, itemOff and catOff read the index', () => {
    const off = new Set(['voice', 'dictation', 'meetings', 'claude', 'downloads']);
    const anchors = offAnchors(win, off);
    expect(anchors.has('voice')).toBe(true);
    expect(anchors.has('voice-dictate')).toBe(true);
    expect(anchors.has('theme')).toBe(false);
    expect(itemOff(win.find((i) => i.anchor === 'voice')!, off)).toBe(true);
    expect(itemOff(win.find((i) => i.anchor === 'theme')!, off)).toBe(false);
    expect(catOff('integrations', win, off)).toBe(true); // voice, dictation, meetings, Ask Claude, Downloads
    expect(catOff('integrations', win, new Set(['voice']))).toBe(false);
    expect(catOff('general', win, new Set(FEATURES.map((f) => f.id)))).toBe(false); // has rows of no feature
    expect(catOff('features', win, new Set(FEATURES.map((f) => f.id)))).toBe(false); // the page never hides
  });
  test('search still finds a row that is off, to say it’s turned off in Features', () => {
    const off = new Set(['island']);
    const hits = searchSettings('island screen share', win).flatMap((h) => h.items);
    expect(hits.map((i) => i.anchor)).toEqual(['i-share']);
    expect(hits.map((i) => itemOff(i, off))).toEqual([true]);
  });
  test('search finds the Features page', () => {
    for (const q of ['features', 'turn off features', 'enable', 'disable']) {
      const hit = searchSettings(q, win)[0];
      expect(hit?.cat.id, q).toBe('features');
      expect(hit.items.some((i) => i.label === 'Turn features on or off'), q).toBe(true);
    }
    expect(searchSettings('downloads watcher', win)[0].items.map((i) => i.anchor)).toContain('feature-downloads');
  });
  test('the Features page lists this computer’s features, by the shared list', () => {
    expect(win.filter((i) => i.cat === 'features' && i.anchor).map((i) => i.anchor)).toEqual(featuresHere('windows').map((f) => `feature-${f.id}`));
    expect(mac.filter((i) => i.cat === 'features' && i.anchor).map((i) => i.anchor)).toEqual(featuresHere('darwin').map((f) => `feature-${f.id}`));
  });
});

// ---- feature pages (Settings → Features → a feature): every setting whose index item names a feature is on that
// feature's page and nowhere else (lib/settings.ts homeOf, PARTS, pageParts, placeOf; Settings.svelte renders them;
// lib/pagerows.ts markRows keep hides the other rows of the parts a page shares).

// The ids each part renders, read from the sources: a snippet of Settings.svelte (with the snippets it renders and the
// components in it), or a component with the components it imports.
const settingsSrc = readFileSync(join(src, 'components/Settings.svelte'), 'utf8');
function idsIn(text: string, f: string): Set<string> {
  const ids = new Set<string>();
  for (const m of text.matchAll(/(?:id|hoursId|pauseId)=["']s-([a-z][a-z0-9-]*(?:\{[\w.]+\})?)["']|'s-([a-z][a-z0-9-]*)'\)\}|\? undefined : 's-([a-z][a-z0-9-]*)'\}/g)) {
    const id = m[1] || m[2] || m[3];
    const each = EACH[`s-${id}`];
    if (id.includes('{') && !each) throw new Error(`${f}: no values for s-${id}`);
    for (const x of each ? each.map((v) => id.replace(/\{[\w.]+\}/, v)) : [id]) ids.add(x);
  }
  return ids;
}
function componentIds(f: string, seen = new Set<string>()): Set<string> {
  if (seen.has(f)) return new Set();
  seen.add(f);
  const s = readFileSync(f, 'utf8'), ids = idsIn(s, f);
  for (const m of s.matchAll(/from '(\.[^']*\/[A-Z][^'\/]*\.svelte)'/g)) for (const x of componentIds(join(dirname(f), m[1]), seen)) ids.add(x);
  return ids;
}
function snippetBody(name: string): string {
  const start = settingsSrc.indexOf(`{#snippet ${name}(`);
  if (start < 0) throw new Error(`no snippet ${name}`);
  let depth = 0;
  for (const m of settingsSrc.slice(start).matchAll(/\{#snippet |\{\/snippet\}/g)) {
    depth += m[0] === '{/snippet}' ? -1 : 1;
    if (!depth) return settingsSrc.slice(start, start + m.index!);
  }
  throw new Error(`snippet ${name} never ends`);
}
const compFile = (name: string) => join(src, 'components', `${name}.svelte`);
function partIds(key: string, seen = new Set<string>()): Set<string> {
  if (/^[A-Z]/.test(key)) return componentIds(compFile(key));
  if (seen.has(key)) return new Set();
  seen.add(key);
  const body = snippetBody(key), ids = idsIn(body, `Settings.svelte {#snippet ${key}}`);
  for (const m of body.matchAll(/<([A-Z]\w+)[\s/>]/g)) if (m[1] !== 'Icon' && settingsSrc.includes(`import ${m[1]} from`)) for (const x of componentIds(compFile(m[1]))) ids.add(x);
  for (const m of body.matchAll(/\{@render (\w+)\(/g)) if (settingsSrc.includes(`{#snippet ${m[1]}(`) && !body.includes(`{#snippet ${m[1]}(`)) for (const x of partIds(m[1], seen)) ids.add(x);
  return ids;
}
const anchorsOf = (items: SettingsItem[]) => [...new Set(items.filter((i) => i.anchor).map((i) => i.anchor!))];
const featOf = (a: string) => win.find((i) => i.anchor === a)?.feat || '';

describe('feature pages: the parts', () => {
  test('each part holds the features the table says, read from its source', () => {
    for (const p of PARTS) {
      const ids = [...partIds(p.key)].filter((a) => win.some((i) => i.anchor === a));
      expect(ids.length, p.key).toBeGreaterThan(0);
      expect([...new Set(ids.map(featOf))].sort(), p.key).toEqual([...p.feats].sort());
    }
  });
  test('Settings renders every part, and nothing else of a section', () => {
    const dispatch = snippetBody('part');
    for (const p of PARTS) expect(dispatch, p.key).toContain(`k === '${p.key}'`);
    expect([...dispatch.matchAll(/k === '(\w+)'/g)].map((m) => m[1]).sort()).toEqual(PARTS.map((p) => p.key).sort());
    expect(new Set(PARTS.map((p) => p.key)).size).toBe(PARTS.length);
    for (const p of PARTS) expect(CATS.some((c) => c.id === p.cat), p.key).toBe(true);
  });
  test('every row on the page is in exactly one part (the Features rows apart)', () => {
    const all = new Map<string, string[]>();
    for (const p of PARTS) for (const a of partIds(p.key)) all.set(a, [...(all.get(a) || []), p.key]);
    expect([...all].filter(([, ps]) => ps.length > 1)).toEqual([]);
    const pageIdsNow = [...pageIds().keys()].filter((a) => !a.startsWith('feature-'));
    expect(pageIdsNow.filter((a) => !all.has(a))).toEqual([]);
  });
});

// The rule, on every computer: Windows, the Mac (no dictation) and Linux (no island, voice, dictation, meetings,
// Ask Claude or Quick search: their rows stay in their sections, as before).
describe.each([['Windows', WIN, win], ['Mac', MAC, mac], ['Linux', LINUX, linux]] as const)('feature pages on %s', (_, host, items) => {
  const here = hereOf(host);
  const rendered = (page: string) => new Set(pageParts(page, items, here).flatMap((k) => [...partIds(k)]));
  // what a page shows: its parts' rows, less the rows that moved (a section) or of another feature (a feature's page)
  const shows = (page: string) => {
    const f = pageFeature(page), keep = f ? featureAnchors(items, f) : null, moved = movedAnchors(items, here);
    return [...rendered(page)].filter((a) => items.some((i) => i.anchor === a) && (keep ? keep.has(a) : !moved.has(a)));
  };
  const pages = [...CATS.map((c) => c.id).filter((c) => !sectionGone(c, items, here)), ...[...here].map(featurePage)];
  test('a setting with a feature is shown on that feature’s page and nowhere else; every setting is shown once', () => {
    const where = new Map<string, string[]>();
    for (const pg of pages) for (const a of shows(pg)) where.set(a, [...(where.get(a) || []), pg]);
    const wrong: string[] = [];
    for (const a of anchorsOf(items.filter((i) => i.cat !== 'features'))) {
      const it = items.find((i) => i.anchor === a)!;
      const want = homeOf(it, here);
      if (JSON.stringify(where.get(a) || []) !== JSON.stringify([want])) wrong.push(`${a}: on ${(where.get(a) || ['nothing']).join(', ')}, belongs on ${want}`);
    }
    expect(wrong).toEqual([]);
  });
  test('a feature’s page renders only parts with its rows, and shows no setting of another feature', () => {
    for (const f of here) {
      for (const k of pageParts(featurePage(f), items, here)) expect(PARTS.find((p) => p.key === k)!.feats, `${f}: ${k}`).toContain(f);
      expect(shows(featurePage(f)).filter((a) => featOf(a) !== f), f).toEqual([]);
    }
  });
  test('a section renders no part whose rows all moved', () => {
    for (const c of CATS) for (const k of pageParts(c.id, items, here)) expect(PARTS.find((p) => p.key === k)!.feats.some((x) => !x || !here.has(x)), `${c.id}: ${k}`).toBe(true);
  });
  test('every old section id, alias and row anchor still opens, on a page that exists here', () => {
    const exists = (pg: string) => pg === 'features' || pages.includes(pg);
    for (const c of CATS) expect(exists(placeOf(c.id, items, here).page), c.id).toBe(true);
    for (const a of Object.keys(ANCHOR_CAT)) expect(exists(placeOf(a, items, here).page), a).toBe(true); // old one-page anchors: their section
    for (const a of Object.keys(ANCHOR_FEAT)) { // an alias on a feature's page lands on that page, at what's there of it
      const p = placeOf(a, items, here);
      expect(exists(p.page) && rendered(p.page).has(p.anchor), `${a} on ${p.page} at ${p.anchor}`).toBe(true);
    }
    for (const a of anchorsOf(items)) {
      const p = placeOf(a, items, here);
      expect(exists(p.page) && (p.anchor === a || CATS.some((c) => c.id === a)), a).toBe(true); // lock, pair: also a section's id, which opens it
      expect(a.startsWith('feature-') || shows(p.page).includes(a), `${a} on ${p.page}`).toBe(true);
    }
    for (const f of FEATURES) expect(placeOf(featurePage(f.id), items, here).page, f.id).toBe(here.has(f.id) ? featurePage(f.id) : 'features');
  });
});

// One switch per page: a feature whose switch is an existing setting (server/features.go get/set, or the shell's quick
// launcher) names that setting's row (FEATURE_UI.master). On the feature's page the row is drawn once, as the page's
// top switch (FeaturePage gives it the row's anchor), and the row's component leaves it out there (onPage).
const goFeatures = readFileSync(join(src, '../../../internal/server/features.go'), 'utf8');
const NO_ROW = ['clipboard', 'sharemouse']; // their switch has no row of its own on the dashboard: the page's switch is all of it
const MASTER = Object.entries(FEATURE_UI).filter(([, u]) => u.master).map(([f, u]) => [f, u.master!] as const);
// the {#if}s around a point of a Svelte file: their conditions, and whether the point is in their {:else}
function ifsAt(text: string, at: number): { c: string; inElse: boolean }[] {
  const stack: { c: string; inElse: boolean }[] = [];
  for (const m of text.slice(0, at).matchAll(/\{#if ([^}]*)\}|\{:else[^}]*\}|\{\/if\}/g)) {
    if (m[0].startsWith('{#if')) stack.push({ c: m[1], inElse: false });
    else if (m[0] === '{/if}') stack.pop();
    else if (stack.length) stack[stack.length - 1].inElse = true;
  }
  return stack;
}
describe('one switch per page', () => {
  test('every feature whose switch is a setting names that setting’s row, and no other feature does', () => {
    const goMasters = [...goFeatures.matchAll(/\{id: "([a-z-]+)", (?:get:|shell: true)/g)].map((m) => m[1]);
    expect(goMasters.length).toBeGreaterThan(10);
    expect(MASTER.map(([f]) => f).sort()).toEqual(goMasters.filter((f) => !NO_ROW.includes(f)).sort());
    for (const [f, a] of MASTER) expect(win.find((i) => i.anchor === a)?.feat, `${f}: ${a}`).toBe(f);
    // turning on a feature that sets up first lands on its page's switch, which is that setup
    for (const [f, u] of Object.entries(FEATURE_UI)) if (u.setup && u.master) expect(u.setup, f).toBe(u.master);
  });
  test('the page’s top switch carries the row’s anchor and the row’s own switch', () => {
    const page = readFileSync(join(src, 'components/FeaturePage.svelte'), 'utf8');
    expect(page).toContain('id={anchor ? `s-${anchor}` : undefined}');
    expect(page).toContain('onclick={() => (on && sw ? sw.flip() : onflip(!on))}');
    expect(settingsSrc).toContain('anchor={FEATURE_UI[fid]?.master} sw={masters[fid]}');
  });
  test('a feature’s master row is rendered exactly once on its page: as the page switch, never by its own component', () => {
    const bad: string[] = [];
    for (const [f, a] of MASTER) {
      let found = 0;
      for (const file of renderTree()) {
        const text = readFileSync(file, 'utf8'), name = file.split('/src/')[1];
        for (const m of text.matchAll(new RegExp(`(\\? undefined : )?["']s-${a}["']`, 'g'))) {
          found++;
          const guarded = (!!m[1] && text.slice(m.index! - 40, m.index! + m[0].length).includes(`onPage('${f}') ? undefined`))
            || ifsAt(text, m.index!).some((x) => (!x.inElse && x.c.includes(`!onPage('${f}')`)) || (x.inElse && x.c.includes(`onPage('${f}')`) && !x.c.includes(`!onPage('${f}')`)));
          if (!guarded) bad.push(`${name}: s-${a} is drawn on its own page too`);
          if (!text.includes(`master('${f}', `)) bad.push(`${name}: s-${a} doesn’t hand its switch to the page (master('${f}', …))`);
        }
      }
      if (!found) bad.push(`s-${a}: no row anywhere (Linux and the other pages still need it)`);
    }
    expect(bad).toEqual([]);
  });
});

describe('feature pages: what moved (Windows)', () => {
  test('the sections that are gone, and where their ids open', () => {
    const gone = CATS.filter((c) => sectionGone(c.id, win, here)).map((c) => `${c.id} → ${sectionPage(c.id, win, here)}`);
    expect(gone).toEqual([
      'screen → feature:screen', 'modules → features', 'focus → feature:focus', 'island → feature:island', 'sync → feature:sync', 'leave → feature:leave',
      'clips → features', 'notes → feature:notes', 'ai → feature:agents', 'integrations → features', 'extensions → feature:extensions', 'labs → feature:agents',
    ]);
    expect(heirs('modules', win, here)).toEqual(['calls', 'notifications', 'remote']);
    expect(heirs('integrations', win, here)).toEqual(['quick-search', 'voice', 'claude', 'dictation', 'meetings', 'downloads'].filter((f) => win.some((i) => i.cat === 'integrations' && i.feat === f)));
  });
  test('the sections that stay keep only rows of no feature', () => {
    const stay = win.filter((i) => homeOf(i, here) === i.cat);
    const left = Object.fromEntries(CATS.filter((c) => c.id !== 'features' && !sectionGone(c.id, win, here)).map((c) => [c.id, stay.filter((i) => i.cat === c.id && i.anchor).map((i) => i.anchor).join(' ')]));
    expect(left).toEqual({
      general: 'name type login', look: 'theme colour', privacy: 'privacy-mode privacy-auto pause', lock: 'lock', perms: 'perms-os perms-devices',
      pair: 'pair agents agents-lan', paired: 'paired paired hidden', conn: 'c-lan c-ts c-bt c-full c-trust',
      about: 'version guide setup keys log licences privacy-page',
    });
  });
  // How many settings each page shows (Windows). A change here is a product decision: update docs/FEATURES.md with it.
  test('settings per page: the same total as per section, regrouped', () => {
    const per = (pg: string) => { const f = pageFeature(pg); return anchorsOf(win.filter((i) => (f ? i.feat === f : homeOf(i, here) === pg))).length; };
    const pages = [...CATS.map((c) => c.id).filter((c) => !sectionGone(c, win, here)), ...featuresHere('windows').map((f) => featurePage(f.id))];
    const counts = Object.fromEntries(pages.map((pg) => [pg, per(pg)]));
    expect(counts).toEqual({
      features: 28, general: 3, look: 2, privacy: 3, lock: 1, perms: 2, pair: 3, paired: 2, conn: 5, about: 7,
      'feature:calls': 1, 'feature:notifications': 7, 'feature:remote': 1, 'feature:screen': 2, 'feature:phone-screen': 2, 'feature:sharemouse': 6,
      'feature:clipboard': 1, 'feature:clip-history': 1, 'feature:screenshots': 1, 'feature:pc-shots': 1, 'feature:files': 0, 'feature:find': 0,
      'feature:island': 17, 'feature:alerts': 1, 'feature:focus': 2, 'feature:sync': 2, 'feature:automation': 1, 'feature:leave': 3,
      'feature:calendar': 2, 'feature:notes': 3, 'feature:voice': 10, 'feature:dictation': 8, 'feature:meetings': 18, 'feature:claude': 21,
      'feature:agents': 16, 'feature:quick-search': 2, 'feature:extensions': 1, 'feature:downloads': 1,
    });
    const sum = (xs: number[]) => xs.reduce((n, x) => n + x, 0);
    expect(sum(Object.values(counts))).toBe(sum(CATS.map((c) => anchorsOf(win.filter((i) => i.cat === c.id)).length)));
  });
  test('a feature’s page puts the section with most of its rows first', () => {
    expect(pageParts('feature:island', win, here)).toEqual(['island', 'islandShare']);
    expect(pageParts('feature:notifications', win, here)).toEqual(['modules', 'clipboard']);
    expect(pageParts('feature:agents', win, here)).toEqual(['AgentSettings', 'labs']);
    expect(pageParts('feature:files', win, here)).toEqual([]);
    expect(pageParts('feature:alerts', win, here)).toEqual(['leftHome']); // a phone that left home: the left-behind alerts
    expect(pageParts('conn', win, here)).toEqual(['connections']);
    expect(pageParts('general', win, here)).toEqual(['general']);
  });
  test('every feature here has a page with a name and an icon', () => {
    for (const f of featuresHere('windows')) expect(FEATURE_ICON[f.id], f.id).toBeTruthy();
  });
  test('Linux keeps the rows of features it doesn’t have where they were', () => {
    const lh = hereOf(LINUX);
    expect(lh.has('island') || lh.has('voice')).toBe(false);
    expect(sectionGone('island', linux, lh)).toBe(false);
    expect(sectionGone('integrations', linux, lh)).toBe(false);
    expect(placeOf('island', linux, lh).page).toBe('island');
    expect(placeOf('i-share', linux, lh).page).toBe('privacy');
    expect(placeOf('dev-downloads', linux, lh).page).toBe('feature:downloads');
    expect(placeOf('feature:island', linux, lh)).toEqual({ page: 'features', anchor: 'feature-island' });
  });
  test('search finds every setting, on the page it is on now', () => {
    const at = (q: string) => searchPages(q, win, here).map((h) => `${h.page}: ${h.items.map((i) => i.anchor || i.cat).join(' ')}`);
    expect(at('quiet hours')).toEqual(['feature:notifications: popups-quiet', 'feature:agents: n-quiet']);
    expect(at('tailscale')).toEqual(['pair: agents', 'feature:agents: n-remote', 'conn: c-ts']);
    expect(at('island')[2]).toMatch(/^feature:island: i-share i-media /); // the old section's name still finds its rows
    expect(at('meeting reminders')).toEqual(['feature:calendar: i-meet']);
    expect(at('modules')).toEqual(['features: ']); // an old section's own words open where its rows went (several features: the list)
    expect(at('rules triggers')).toEqual(['feature:automation: triggers']);
    const all = new Set(searchPages('', win, here));
    expect(all.size).toBe(0);
    for (const i of win) expect(searchPages(i.label, win, here).some((h) => h.page === homeOf(i, here) && h.items.includes(i)), i.label).toBe(true);
  });
});

describe('feature pages: the page keeps its own rows', () => {
  test('rows of other anchors hide', () => {
    const a = row('mine'), b = row('theirs'), c = row('mine2');
    markRows(page([group([a, b, c])]), new Set(), new Set(['mine', 'mine2']));
    expect([a.hidden, b.hidden, c.hidden]).toEqual([false, true, false]);
  });
  test('a line of no anchor goes with the next anchor (an intro), else the last one', () => {
    const intro = new El('P', '', 'hint lead'), g = group([row('screen-view'), row('screen-admin')]);
    markRows(page([intro, g]), new Set(), new Set(['screen-view']));
    expect(intro.hidden).toBe(false);
    markRows(page([intro, g]), new Set(), new Set(['phone-apps']));
    expect([intro.hidden, g.hidden]).toEqual([true, true]);
    const loading = new El('P', '', 'hint'); // nothing of any anchor yet: a page's own loading line shows
    markRows(page([loading]), new Set(), new Set(['leave-try']));
    expect(loading.hidden).toBe(false);
  });
  test('the heading of another feature’s rows hides with them, even over a row of this one', () => {
    const head = h3('voice'), lang = row('voice-language'), mic = row('voice-mic');
    markRows(page([head, group([mic, lang])]), new Set(['voice', 'voice-mic']), new Set(['voice-language']));
    expect([head.hidden, mic.hidden, lang.hidden]).toEqual([true, true, false]);
  });
  test('a section hides the rows that moved, and a heading left with nothing', () => {
    const head = h3(), share = row('i-share'), mode = row('privacy-mode');
    markRows(page([group([mode]), head, group([share])]), new Set(['i-share']));
    expect([mode.hidden, head.hidden, share.hidden]).toEqual([false, true, true]);
  });
  test('a heading that only repeats the page’s name hides; what it heads still belongs to it', () => {
    const named = (t: string, id = '', attrs: Record<string, string> = {}) => Object.assign(new El('H3', id ? `s-${id}` : '', 'label', [], attrs), { textContent: t });
    const head = named(' Meetings '), r1 = row('voice-meeting'), other = named('Recording'), r2 = row('voice-record');
    markRows(page([head, group([r1]), other, group([r2])]), new Set(), new Set(['voice-meeting', 'voice-record']), 'Meetings');
    expect([head.hidden, r1.hidden, other.hidden, r2.hidden]).toEqual([true, false, false, false]);
    markRows(page([head, group([r1])]), new Set(), null, ''); // no title (a section): it shows
    expect(head.hidden).toBe(false);
  });
  test('data-anchor: what follows a row that moved to the page’s top switch stays that row’s', () => {
    const head = new El('H3', '', 'label', [], { 'data-anchor': 'shots' }), copy = row(), save = row(), pc = row('pcshots');
    markRows(page([group([pc]), head, group([copy, save])]), new Set(), new Set(['shots']));
    expect([pc.hidden, copy.hidden, save.hidden]).toEqual([true, false, false]);
  });
});
