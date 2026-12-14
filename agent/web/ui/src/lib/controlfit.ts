// SPDX-License-Identifier: GPL-3.0-or-later
// What gives way on the control screen when a column (or the portrait page) holds more than its display has room
// for: whole blocks, the ones that matter least first, so nothing is ever cut in the middle and nothing scrolls by
// accident. The agents stay longest; the notifications and the phones go first. giveWay is the Svelte action that
// does it (ControlScreen.svelte); pickGone is its pure rule, covered by test/controlfit.test.ts.
import type { Block } from './controllayout';

// GIVE: a block's place in the queue to give way, higher goes sooner ("deck" is the shortcuts and Home's devices).
export const GIVE: Record<Block | 'deck', number> = {
  notifications: 9, phones: 8, home: 7, shortcuts: 7, deck: 7, volume: 6, status: 5, voice: 4, media: 3, clock: 2, agents: 1,
};

// pickGone: which blocks go, given each one's give rank and height and how much the column holds: the highest rank
// first (among equal ranks the lowest on the screen), until the rest fit. heights include the gaps between them.
export function pickGone(items: { id: string; give: number; h: number }[], room: number, gap: number): string[] {
  const total = (list: typeof items) => list.reduce((a, x) => a + x.h, 0) + Math.max(0, list.length - 1) * gap;
  let left = [...items];
  const gone: string[] = [];
  const queue = items.map((x, i) => ({ ...x, i })).sort((a, b) => b.give - a.give || b.i - a.i);
  for (const q of queue) {
    if (total(left) <= room + 1 || left.length <= 1) break;
    left = left.filter((x) => x.id !== q.id);
    gone.push(q.id);
  }
  return gone;
}

// giveWay: on a column whose children carry data-give, hides (data-gone) the ones pickGone names whenever the column
// or what is in it changes size. The check runs once a frame at most, after layout, and only then: no loop runs
// meanwhile. key: anything that changes what the column holds (the action runs again).
export function giveWay(node: HTMLElement, key?: unknown) {
  let raf = 0;
  const kids = () => [...node.children].filter((e): e is HTMLElement => e instanceof HTMLElement && e.hasAttribute('data-give'));
  const run = () => {
    raf = 0;
    const list = kids();
    for (const k of list) k.removeAttribute('data-gone');
    const cs = getComputedStyle(node), gap = parseFloat(cs.rowGap) || 0;
    const room = node.clientHeight - (parseFloat(cs.paddingTop) || 0) - (parseFloat(cs.paddingBottom) || 0);
    // a block that grows into the spare height counts at its least height; any other at its height
    const items = list.map((k, i) => ({ id: String(i), give: Number(k.dataset.give) || 0, h: k.hasAttribute('data-flex') ? minOf(k) : k.getBoundingClientRect().height }));
    const gone = new Set(pickGone(items, room, gap));
    list.forEach((k, i) => { if (gone.has(String(i))) k.setAttribute('data-gone', ''); });
  };
  const later = () => { if (!raf) raf = requestAnimationFrame(run); };
  const ro = new ResizeObserver(later);
  ro.observe(node);
  const mo = new MutationObserver(() => { for (const k of kids()) ro.observe(k); later(); });
  mo.observe(node, { childList: true });
  for (const k of kids()) ro.observe(k);
  later();
  return {
    update(_k?: unknown) { void _k; void key; later(); },
    destroy() { ro.disconnect(); mo.disconnect(); cancelAnimationFrame(raf); },
  };
}

// minOf: a block's least height, for one that shrinks to share the spare height: its slot's CSS min-height, or the
// block's own inside it, whichever is more.
function minOf(e: HTMLElement): number {
  const px = (x: Element | null) => (x ? parseFloat(getComputedStyle(x).minHeight) || 0 : 0);
  return Math.max(px(e), px(e.firstElementChild));
}
