// SPDX-License-Identifier: GPL-3.0-or-later
// Settings' Simple and Advanced views (lib/simpleview.ts): the index's simple flag drives both what the page hides
// and what search calls "Advanced"; every row on the page has an index entry; deep links land; warnings show.
import { describe, expect, test } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { ANCHOR_CAT, CATS, WIN_ONLY, catOf, catOff, itemOff, offAnchors, searchSettings, settingsItems, type SettingsItem } from '../src/lib/settings';
import { FEATURES, featuresHere } from '../src/lib/features';
import { FIRST, HIDE, applyView, inAdvanced, landsInAdvanced, simpleAnchors, simpleCat, viewOf, VIEW_PREF, type ViewEl } from '../src/lib/simpleview';
import { CLAUDE_KEY_ACTIONS } from '../src/lib/claudekeys';
import { DICT_ROLES } from '../src/lib/dictate';

const win = settingsItems({ mac: false, Here: 'This PC', login: 'Start with Windows', hello: 'Windows Hello' });
const mac = settingsItems({ mac: true, Here: 'This Mac', login: 'Open at Login', hello: 'Touch ID' });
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
    for (const m of readFileSync(f, 'utf8').matchAll(/(?:id|hoursId|pauseId)=["']s-([a-z][a-z0-9-]*(?:\{[\w.]+\})?)["']|'s-([a-z][a-z0-9-]*)'\)\}/g)) {
      const id = m[1] || m[2];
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
  test('every anchor in the index is rendered, Simple or not', () => {
    expect([...anchors].filter((a) => !ids.has(a!))).toEqual([]);
  });
  test('the flag is on whole rows only: one anchor, one answer', () => {
    for (const a of anchors) expect(new Set(win.filter((i) => i.anchor === a).map((i) => !!i.simple)).size, a).toBe(1);
  });
  test('the same rows are Simple on Windows and on the Mac, less what a Mac doesn’t have', () => {
    expect([...simpleAnchors(mac)]).toEqual([...simpleAnchors(win)].filter((a) => !WIN_ONLY.has(a)));
    expect(mac.filter((i) => i.anchor && WIN_ONLY.has(i.anchor))).toEqual([]);
    expect([...WIN_ONLY].filter((a) => !win.some((i) => i.anchor === a))).toEqual([]);
  });
});

// What is Simple, per section (Simple / all). A change here is a product decision: update docs/FEATURES.md with it.
describe('what is Simple', () => {
  const per = (items: SettingsItem[]) => Object.fromEntries(CATS.map((c) => {
    const a = [...new Set(items.filter((i) => i.cat === c.id && i.anchor).map((i) => i.anchor))];
    return [c.id, `${a.filter((x) => simpleAnchors(items).has(x!)).length}/${a.length}`];
  }));
  test('counts per section', () => {
    expect(per(win)).toEqual({
      features: '27/27', general: '4/5', look: '2/2', privacy: '2/4', lock: '1/1', perms: '2/2', pair: '1/3', paired: '1/2', screen: '1/3',
      modules: '3/8', focus: '1/2', island: '3/18', sync: '0/3', leave: '0/3', clips: '3/5', notes: '1/3', ai: '2/15',
      conn: '0/7', integrations: '8/58', extensions: '0/1', labs: '0/1', about: '3/7',
    });
  });
  test('about 35 rows in all, and each big feature can still be turned on', () => {
    // the Features page is Simple and apart: a row per feature, which is how a feature comes back
    expect(simpleAnchors(win.filter((i) => i.cat !== 'features')).size).toBeLessThanOrEqual(40);
    for (const f of featuresHere('windows')) expect(simpleAnchors(win).has(`feature-${f.id}`), f.id).toBe(true);
    for (const f of featuresHere('darwin')) expect(simpleAnchors(mac).has(`feature-${f.id}`), f.id).toBe(true);
    for (const a of ['m-calls', 'm-notifs', 'screen-view', 'i-media', 'clip-history', 'pcshots', 'shots', 'voice', 'voice-dictate', 'voice-record-on', 'n-ai', 'privacy-mode', 'pause', 'lock', 'pair', 'version', 'guide', 'setup'])
      expect(simpleAnchors(win).has(a), a).toBe(true);
  });
  test('expert rows stay in Advanced', () => {
    for (const a of ['voice-model', 'voice-claude-model', 'voice-claude-where', 'voice-claude-distro', 'c-ts', 'c-lan', 'c-trust', 'screen-admin',
      'i-colour', 'i-batt', 'i-timer', 'n-link', 'n-remote', 'extensions', 'labs-iospush', 'log', 'popups-apps', 'f-apps', 'quick-opens'])
      expect(simpleAnchors(win).has(a), a).toBe(false);
  });
  test('the Advanced sections are not in Simple', () => {
    expect(CATS.filter((c) => !simpleCat(c.id, win)).map((c) => c.id)).toEqual(['sync', 'leave', 'conn', 'extensions', 'labs']);
  });
});

describe('search', () => {
  const marks = (q: string) => searchSettings(q, win).flatMap((h) => h.items.map((i) => `${i.anchor || i.cat}${inAdvanced(i, win) ? ' (Advanced)' : ''}`));
  test('searches everything and says which results are in Advanced', () => {
    expect(marks('tailscale')).toEqual(['agents (Advanced)', 'n-remote (Advanced)', 'c-ts (Advanced)']);
    expect(marks('dark')).toEqual(['theme']);
    expect(marks('dictation')).toEqual(expect.arrayContaining(['voice-dictate', 'voice-dictate-hold', 'voice-dictate-toggle (Advanced)', 'voice-dictate-clean (Advanced)']));
  });
  test('the mark is the flag', () => {
    for (const i of win) expect(inAdvanced(i, win), i.label).toBe(i.anchor ? !i.simple : !simpleCat(i.cat, win));
  });
  test('opening a result in Advanced opens Advanced', () => {
    for (const i of win) if (i.anchor) expect(landsInAdvanced(i.anchor, win), i.anchor).toBe(inAdvanced(i, win));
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
    expect(callers()).toEqual(['extensions', 'features', 'island', 'lock', 'modules', 'n-gaming-auto', 'pair', 'paired', 'pause', 'perms', 'privacy', 'screen-view', 'voice-claude']);
  });
  test('each opens its section, in Advanced when Simple would hide it', () => {
    const lands = Object.fromEntries(callers().map((to) => [to, `${catOf(to, win)}${landsInAdvanced(to, win) ? ' (Advanced)' : ''}`]));
    expect(lands).toEqual({
      extensions: 'extensions (Advanced)', features: 'features', island: 'island', lock: 'lock', modules: 'modules', 'n-gaming-auto': 'ai (Advanced)', pair: 'pair',
      paired: 'paired', pause: 'privacy', perms: 'perms', privacy: 'privacy', 'screen-view': 'screen', 'voice-claude': 'integrations',
    });
  });
  test('the other links and old aliases', () => {
    expect(landsInAdvanced('pc', win)).toBe(false);
    expect(landsInAdvanced('dev', win)).toBe(false); // its section has Simple rows: the row check in Settings switches
    expect(landsInAdvanced('conn', win)).toBe(true);
    expect(landsInAdvanced('c-full', win)).toBe(true);
    expect(landsInAdvanced('popups', win)).toBe(true);
    expect(landsInAdvanced('', win)).toBe(false);
    expect(landsInAdvanced('nope', win)).toBe(false);
  });
});

describe('the choice', () => {
  test('Simple unless Advanced was chosen', () => {
    expect(viewOf(undefined)).toBe('simple');
    expect(viewOf('simple')).toBe('simple');
    expect(viewOf('advanced')).toBe('advanced');
    expect(viewOf('ADVANCED')).toBe('simple');
  });
  test('remembered on this device, in the screen preferences', async () => {
    const store = new Map<string, string>();
    (globalThis as any).localStorage = { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => store.set(k, v), removeItem: (k: string) => store.delete(k) };
    const prefs = await import('../src/lib/prefs');
    expect(viewOf(prefs.pref(VIEW_PREF, 'simple'))).toBe('simple');
    prefs.setPref(VIEW_PREF, 'advanced');
    expect(JSON.parse(store.get(prefs.K.prefs)!)[VIEW_PREF]).toBe('advanced');
    expect(viewOf(prefs.pref(VIEW_PREF, 'simple'))).toBe('advanced');
    delete (globalThis as any).localStorage;
  });
});

// A small stand-in for the DOM: enough for applyView.
class El implements ViewEl {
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

describe('the page follows the flag', () => {
  test('rows hide by their anchor; rows without one go with the row or heading before them', () => {
    const detail = row(), intro = row(), sub = row();
    const p = page([
      group([row('on'), detail, row('off'), sub]),
      h3('head'), group([intro, row('on2')]),
    ]);
    const r = applyView(p, new Set(['on', 'on2']));
    expect([detail.hidden, sub.hidden, intro.hidden]).toEqual([false, true, true]);
    expect([...r.hidden].sort()).toEqual(['head', 'off']);
    expect(r.shown).toBe(3);
  });
  test('a group with nothing showing hides, and its heading with it; a heading without an id starts afresh', () => {
    const g = group([row('a'), row('b')]), head = h3('sec'), plain = h3(), g2 = group([row()]);
    const p = page([group([row('keep')]), head, g, plain, g2]);
    applyView(p, new Set(['keep']));
    expect([g.hidden, head.hidden]).toEqual([true, true]);
    expect([plain.hidden, g2.hidden]).toEqual([false, false]); // a row of no anchor always shows
  });
  test('a group with an id owns its rows', () => {
    const inner = row(), g = group([inner], 'drive');
    applyView(page([group([row('dir')]), h3(), g]), new Set(['dir']));
    expect([inner.hidden, g.hidden]).toEqual([true, true]);
    applyView(page([group([row('dir')]), h3(), g]), new Set(['dir', 'drive']));
    expect([inner.hidden, g.hidden]).toEqual([false, false]);
  });
  test('Advanced hides nothing; switching back and forth leaves no marks', () => {
    const a = row('a'), b = row('b'), p = page([group([a, b])]);
    applyView(p, new Set(['a']));
    expect(b.hidden).toBe(true);
    const r = applyView(p, null);
    expect([a.hidden, b.hidden, r.hidden.size, a.hasAttribute(FIRST)]).toEqual([false, false, 0, false]);
  });
  test('the first row showing in a group is marked, so it draws no line above it', () => {
    const a = row('a'), b = row('b'), c = row('c');
    applyView(page([group([a, b, c])]), new Set(['b', 'c']));
    expect([a.hasAttribute(FIRST), b.hasAttribute(FIRST), c.hasAttribute(FIRST)]).toEqual([false, true, false]);
  });
  test('a section with nothing Simple keeps its intro and counts every hidden row', () => {
    const intro = new El('P', '', 'hint lead');
    const r = applyView(page([intro, group([row('x'), row('y')]), h3('z'), group([row()])]), new Set());
    expect(intro.hidden).toBe(false);
    expect([...r.hidden].sort()).toEqual(['x', 'y', 'z']);
    expect(r.shown).toBe(0);
  });
});

describe('warnings show in Simple', () => {
  test('an error, an alert, a warning or data-attention brings its row into Simple', () => {
    for (const bad of [new El('SMALL', '', 'err'), new El('SMALL', '', '', [], { role: 'alert' }), new El('DIV', '', 'warn'), new El('SMALL', '', '', [], { 'data-attention': '' })]) {
      const r1 = row('quiet'), r2 = row('loud', [new El('SPAN', '', 'grow', [bad])]);
      applyView(page([group([row('simple'), r1, r2])]), new Set(['simple']));
      expect([r1.hidden, r2.hidden]).toEqual([true, false]);
    }
  });
  test('a warning after its row brings the row along', () => {
    const r = row('mcp'), warn = new El('DIV', '', 'warn', [], { role: 'note' });
    applyView(page([group([row('simple'), r, warn])]), new Set(['simple']));
    expect([r.hidden, warn.hidden]).toEqual([false, false]);
  });
  test('the rows that carry a warning mark it in the page', () => {
    const files = Object.fromEntries(renderTree().map((f) => [f.split('/src/')[1], readFileSync(f, 'utf8')]));
    expect(files['components/AgentSettings.svelte']).toMatch(/id="s-n-link" data-attention=\{agentLink\.v\.pending/); // an agent asks to connect
    expect(files['components/VoiceSettings.svelte']).toMatch(/<small data-attention>\{v\.claude\.wsl\.notes\}/); // Claude can't read Orbit Notes
  });
});

// Settings → Features (lib/features.ts): a feature that is off hides its rows in both views, by the index's feat.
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
  test('the rows of a feature that is off hide in Simple and in Advanced, and don’t count as more in Advanced', () => {
    const a = row('voice'), b = row('voice-mic'), c = row('theme'), d = row('extra');
    const p = page([group([a, b, c, d])]);
    const off = new Set(['voice', 'voice-mic']);
    let r = applyView(p, null, off);
    expect([a.hidden, b.hidden, c.hidden, d.hidden]).toEqual([true, true, false, false]);
    expect([...r.hidden]).toEqual([]);
    expect(c.hasAttribute(FIRST)).toBe(true);
    r = applyView(p, new Set(['voice', 'theme']), off);
    expect([a.hidden, b.hidden, c.hidden, d.hidden]).toEqual([true, true, false, true]);
    expect([...r.hidden]).toEqual(['extra']);
  });
  test('off wins over a warning', () => {
    const a = row('voice', [], { role: 'alert' });
    applyView(page([group([a])]), null, new Set(['voice']));
    expect(a.hidden).toBe(true);
  });
  test('nothing off, nothing changes', () => {
    const a = row('voice'), b = row('theme');
    applyView(page([group([a, b])]), null);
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
  test('search finds the Features page, in Simple', () => {
    for (const q of ['features', 'turn off features', 'enable', 'disable']) {
      const hit = searchSettings(q, win)[0];
      expect(hit?.cat.id, q).toBe('features');
      expect(hit.items.some((i) => i.label === 'Turn features on or off' && !inAdvanced(i, win)), q).toBe(true);
    }
    expect(searchSettings('downloads watcher', win)[0].items.map((i) => i.anchor)).toContain('feature-downloads');
  });
  test('the Features page lists this computer’s features, by the shared list', () => {
    expect(win.filter((i) => i.cat === 'features' && i.anchor).map((i) => i.anchor)).toEqual(featuresHere('windows').map((f) => `feature-${f.id}`));
    expect(mac.filter((i) => i.cat === 'features' && i.anchor).map((i) => i.anchor)).toEqual(featuresHere('darwin').map((f) => `feature-${f.id}`));
  });
});
