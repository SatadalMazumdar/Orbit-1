// SPDX-License-Identifier: GPL-3.0-or-later
// Which rows of a Settings page show. Settings.svelte runs markRows on the open page's content: the rows of a feature
// that is off hide (Settings → Features, lib/settings.ts offAnchors), a section hides the rows that moved to a
// feature's page, and a feature's page shows only its own rows (lib/settings.ts featureAnchors). Rows are told apart
// by their element ids, the settings index's anchors. Hiding never changes a value.
//
// The units are the direct children of the content and of each .group; an h3.label is a heading and a .group a
// container. A unit belongs to an anchor: its own id ("s-<anchor>", or data-anchor on what took over a row that moved
// to the top of a feature's page: lib/features.svelte.ts master), else the nearest earlier sibling's with one,
// else its group's (a group after an h3 with an id belongs to that heading). A heading without an id starts afresh.
// Units of no anchor (a section's intro line, a loading or failure note) show. A group with nothing showing hides,
// and so does a heading whose next element does. HIDE marks what hides; FIRST the first thing showing in the content
// and in each group (it draws no divider line above itself).

export const HIDE = 'data-hide', FIRST = 'data-first';

// The little of an Element this needs, so tests can run it without a browser.
export interface RowEl {
  readonly id: string; readonly tagName: string; readonly children: ArrayLike<RowEl>; readonly textContent?: string | null;
  readonly classList: { contains(c: string): boolean };
  getAttribute(n: string): string | null; toggleAttribute(n: string, on: boolean): boolean;
}

const anchorOf = (e: RowEl) => (e.id.startsWith('s-') ? e.id.slice(2) : e.getAttribute('data-anchor') || '');
const isHeading = (e: RowEl) => e.tagName === 'H3' && e.classList.contains('label');

type Kid = { t: 'unit'; el: RowEl; owner: string } | { t: 'group'; el: RowEl; kids: Kid[] } | { t: 'head'; el: RowEl };

// markRows marks a page's content. off = the anchors that hide: those of features turned off, and on a section those
// that moved to a feature's page. keep = on a feature's page, its anchors: everything else the page's parts render
// hides the same way. There a unit of no anchor (an intro line, a note) goes with the first anchor after it (else the
// last before it): it's about what follows, so it also hides with it (a part of a feature that is off). title = the page's name: a heading that only repeats it ("Meetings" on
// Meetings) hides; what it heads still belongs to it.
export function markRows(root: RowEl, off: Set<string> = new Set(), keep: Set<string> | null = null, title = ''): void {
  const titled = (e: RowEl) => !!title && (e.textContent || '').trim().toLowerCase() === title.trim().toLowerCase();
  const units: Extract<Kid, { t: 'unit' }>[] = [];
  const read = (parent: RowEl, parentOwner: string): Kid[] => {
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
  // home: whose page a unit belongs on (keep): its anchor, or for one of no anchor the next anchor, else the last one
  const home = new Map<object, string>();
  let next = '', last = '';
  for (let i = units.length - 1; i >= 0; i--) { if (units[i].owner) next = units[i].owner; home.set(units[i], units[i].owner || next); }
  for (const u of units) { if (u.owner) last = u.owner; else if (!home.get(u)) home.set(u, last); }
  const away = (a: string) => !!keep && !!a && !keep.has(a);
  const on = (owner: string) => !off.has(owner) && !away(owner);
  const marking = off.size > 0 || !!keep;
  // mark hides or shows each kid and returns whether anything among them shows
  const mark = (kids: Kid[]): boolean => {
    const vis = kids.map((k) => (k.t === 'group' ? mark(k.kids) : k.t === 'unit' ? (k.owner ? on(k.owner) : !keep || on(home.get(k)!)) : false));
    // a heading shows with what follows it, unless it's the heading of a row hidden here (another feature's section)
    for (let i = kids.length - 1; i >= 0; i--) if (kids[i].t === 'head') vis[i] = kids[i + 1]?.t !== 'head' && !!vis[i + 1] && !off.has(anchorOf(kids[i].el)) && !titled(kids[i].el);
    let first = true;
    kids.forEach((k, i) => {
      k.el.toggleAttribute(HIDE, !vis[i]);
      k.el.toggleAttribute(FIRST, marking && vis[i] && first);
      if (vis[i]) first = false;
    });
    return !first;
  };
  mark(top);
}
