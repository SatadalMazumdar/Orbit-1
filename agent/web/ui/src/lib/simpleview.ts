// SPDX-License-Identifier: GPL-3.0-or-later
// Settings' two views. Simple shows what someone needs in their first week; Advanced shows everything. Which rows
// are Simple is one flag in the settings index (lib/settings.ts, SettingsItem.simple), by the row's anchor: the page
// hides the rest by their element ids (applyView), and search says "Advanced" for the same rows (inAdvanced). Hiding
// never changes a value. The choice is remembered on this device (lib/prefs.ts), not in Orbit's config.
import { ANCHOR_CAT, CATS, type SettingsItem } from './settings';

export type SettingsView = 'simple' | 'advanced';
export const VIEW_PREF = 'settingsView';
export const viewOf = (v: unknown): SettingsView => (v === 'advanced' ? 'advanced' : 'simple');

export const simpleAnchors = (items: SettingsItem[]) => new Set(items.filter((i) => i.simple && i.anchor).map((i) => i.anchor!));
// simpleCat: the category has at least one Simple row, so Simple lists it.
export const simpleCat = (cat: string, items: SettingsItem[]) => items.some((i) => i.cat === cat && i.simple);
// inAdvanced: a search result only Advanced shows (an item without an anchor is its whole category).
export const inAdvanced = (i: SettingsItem, items: SettingsItem[]) => (i.anchor ? !i.simple : !simpleCat(i.cat, items));

// landsInAdvanced: a deep link (ui.sheetArg: a category or a row's anchor) that Simple can't show, so Settings opens
// as Advanced for that visit. Aliases (ANCHOR_CAT) count as their category; Settings also switches when the row it
// scrolls to turns out hidden.
export function landsInAdvanced(to: string, items: SettingsItem[]): boolean {
  if (!to) return false;
  if (CATS.some((c) => c.id === to)) return !simpleCat(to, items);
  const it = items.find((i) => i.anchor === to);
  if (it) return !it.simple;
  return ANCHOR_CAT[to] ? !simpleCat(ANCHOR_CAT[to], items) : false;
}

// ---- the page: which elements Simple hides (Settings.svelte runs this on the open category's content) ----
// The units are the direct children of the content and of each .group; an h3.label is a heading and a .group a
// container. A unit belongs to an anchor: its own id ("s-<anchor>"), else the nearest earlier sibling's with one,
// else its group's (a group after an h3 with an id belongs to that heading). A heading without an id starts afresh.
// Units of no anchor (a section's intro line, a loading or failure note) always show. A unit shows in Simple when its anchor
// is Simple, or when anything of its anchor needs attention (an error, an alert, a warning, data-attention), so a
// problem shows wherever its setting lives. A group with nothing showing hides, and so does a heading whose next
// element does. HIDE marks what Simple hides; FIRST the first thing showing in the content and in each group (it
// draws no divider line above itself).

export const HIDE = 'data-adv', FIRST = 'data-first';

// The little of an Element this needs, so tests can run it without a browser.
export interface ViewEl {
  readonly id: string; readonly tagName: string; readonly children: ArrayLike<ViewEl>;
  readonly classList: { contains(c: string): boolean };
  getAttribute(n: string): string | null; hasAttribute(n: string): boolean; toggleAttribute(n: string, on: boolean): boolean;
}

const anchorOf = (e: ViewEl) => (e.id.startsWith('s-') ? e.id.slice(2) : '');
const isHeading = (e: ViewEl) => e.tagName === 'H3' && e.classList.contains('label');
const ATTN_ROLES = ['alert', 'alertdialog'];
export function attention(e: ViewEl): boolean {
  if (e.classList.contains('err') || e.classList.contains('warn') || e.hasAttribute('data-attention') || ATTN_ROLES.includes(e.getAttribute('role') || '')) return true;
  return Array.from(e.children).some(attention);
}

type Kid = { t: 'unit'; el: ViewEl; owner: string } | { t: 'group'; el: ViewEl; kids: Kid[] } | { t: 'head'; el: ViewEl };

// applyView marks content for a view: simple = the Simple anchors, or null for Advanced (nothing hidden). off = the
// anchors of features turned off in Settings → Features (lib/settings.ts offAnchors): they hide in both views, even
// with something needing attention, and don't count as "more in Advanced". Returns the anchors Simple hid (the
// "N more in Advanced" count) and how many units of an anchor show.
export function applyView(root: ViewEl, simple: Set<string> | null, off: Set<string> = new Set()): { hidden: Set<string>; shown: number } {
  const units: Extract<Kid, { t: 'unit' }>[] = [];
  const read = (parent: ViewEl, parentOwner: string): Kid[] => {
    const kids: Kid[] = [];
    let owner = parentOwner;
    for (const el of Array.from(parent.children)) {
      const a = anchorOf(el);
      if (isHeading(el)) { owner = a || parentOwner; kids.push({ t: 'head', el }); continue; }
      if (a) owner = a;
      if (el.classList.contains('group')) kids.push({ t: 'group', el, kids: read(el, owner) });
      else { const u = { t: 'unit' as const, el, owner }; units.push(u); kids.push(u); }
    }
    return kids;
  };
  const top = read(root, '');
  const attn = new Set(units.filter((u) => u.owner && attention(u.el)).map((u) => u.owner));
  const on = (owner: string) => !off.has(owner) && (!simple || simple.has(owner) || attn.has(owner));
  const shown = units.filter((u) => u.owner && on(u.owner)).length;
  const hidden = new Set<string>();
  // mark hides or shows each kid and returns whether anything among them shows
  const mark = (kids: Kid[]): boolean => {
    const vis = kids.map((k) => (k.t === 'group' ? mark(k.kids) : k.t === 'unit' ? (!k.owner || on(k.owner)) : false));
    for (let i = kids.length - 1; i >= 0; i--) if (kids[i].t === 'head') vis[i] = kids[i + 1]?.t !== 'head' && !!vis[i + 1]; // a heading shows with what follows it
    let first = true;
    kids.forEach((k, i) => {
      k.el.toggleAttribute(HIDE, !vis[i]);
      k.el.toggleAttribute(FIRST, (!!simple || off.size > 0) && vis[i] && first);
      if (vis[i]) first = false;
      else { const a = k.t === 'unit' ? k.owner : anchorOf(k.el); if (a && !off.has(a)) hidden.add(a); }
    });
    return !first;
  };
  mark(top);
  return { hidden, shown };
}
