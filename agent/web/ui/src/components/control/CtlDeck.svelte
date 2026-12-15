<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The deck: the shortcuts and Home's devices (groups: which of them, in the layout's order) as tiles that fill
  // what the column leaves it. How many go across and how tall
  // they are comes from the room there is and how many there are (lib/control.ts deckGrid), read again whenever the
  // column changes size. When even the smallest tiles don't all fit, each group shows a page of them and a tile that
  // turns the page (deckGrid's caps): it never scrolls and nothing is cut. Where the deck may be as tall as it likes
  // (its overflow is visible there, which is how this tells), its tiles all show.
  import { onMount } from 'svelte';
  import CtlHome from './CtlHome.svelte';
  import CtlShortcuts from './CtlShortcuts.svelte';
  import { DECK, deckGrid, deckNeed } from '../../lib/control';

  let el = $state<HTMLElement>(), w = $state(0), h = $state(0), u = $state(16), flow = $state(false);
  // roomy: the deck has the page's width (a display taller than wide): it asks for wider tiles in more rows, and
  // gives the height back (down to one row, paging) only when the page runs short
  let { groups = ['shortcuts', 'home'], roomy = false }: { groups?: ('shortcuts' | 'home')[]; roomy?: boolean } = $props();
  let shortcuts = $state(0), home = $state(0);
  onMount(() => {
    const read = () => {
      // hidden (its slot gave way): keep what it measured, so its least height, which decides whether it comes back,
      // doesn't drop to nothing and bring it straight back (giveWay would flip it every frame)
      if (!el || !el.getClientRects().length) return;
      const cs = getComputedStyle(el);
      u = parseFloat(cs.fontSize) || 16;
      w = el.clientWidth;
      flow = cs.overflowY === 'visible';
      // roomy: the height the page has for it, without what it gave back last time (max-height, below)
      const max = el.style.maxHeight;
      if (max) el.style.maxHeight = '';
      h = flow ? 0 : el.clientHeight;
      if (max) el.style.maxHeight = max;
    };
    reread = read;
    const ro = new ResizeObserver(read);
    if (el) ro.observe(el);
    // roomy: what it gave back went to the blocks beside it, so their size says when the page has more or less for it
    if (roomy) for (const k of el?.parentElement?.parentElement?.children || []) ro.observe(k);
    read();
    return () => ro.disconnect();
  });
  let reread = () => {};
  const counts = $derived(groups.map((x) => (x === 'home' ? home : shortcuts)));
  const g = $derived(deckGrid(w, h, counts, u));
  const cap = (x: 'shortcuts' | 'home') => g.caps[groups.indexOf(x)] ?? Infinity;
  // in a column it shares, the deck first takes what shows every tile (or all the column has); the rest is shared
  const need = $derived(flow ? 0 : deckNeed(w, counts, u));
  // … but never more than its first group's heading and one row: with less, it pages
  const minNeed = $derived(Math.ceil((DECK.head + DECK.minH) * u));
  const like = $derived(roomy && !flow ? deckNeed(w, counts, u, true) : 0);
  $effect(() => { void like; reread(); });
  // roomy: the height its tiles take; what the page gave it beyond that (not enough for one more row) goes back to
  // the blocks beside it, so no gap is left under the tiles
  const used = $derived(counts.reduce((a, n, i) => {
    const rows = Math.ceil(Math.min(n, g.caps[i] ?? Infinity) / g.cols);
    return rows > 0 ? a + DECK.head * u + rows * g.row + (rows - 1) * DECK.gap * u : a;
  }, 0));
  const back = $derived(like && h > 0 && used > 0 && used < h - 1 ? Math.ceil(used) : 0);
</script>

<section class="deck" class:tight={g.tight} bind:this={el} style:--cols={g.cols} style:--row={`${g.row}px`} style:min-height={need ? `${Math.min(need, minNeed)}px` : undefined} style:flex={like ? `0 1 ${like}px` : undefined} style:max-height={back ? `${back}px` : undefined} aria-label="Shortcuts and home">
  {#each groups as x (x)}
    {#if x === 'shortcuts'}<CtlShortcuts bind:count={shortcuts} cap={cap(x)} />{:else}<CtlHome bind:count={home} cap={cap(x)} />{/if}
  {/each}
</section>

<style>
  .deck { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; min-height: 0; overflow: hidden; }
  .deck :global(.tiles) { display: grid; grid-template-columns: repeat(var(--cols), minmax(0, 1fr)); grid-auto-rows: var(--row); gap: 0.7em; }
  /* little room: the tiles pack closer */
  .deck.tight :global(.ctile) { padding: 0.7em 0.8em 0.65em; border-radius: 1.3em; gap: 0.25em; }
  .deck.tight :global(.ctile .ico) { width: 2em; height: 2em; }
  .deck.tight :global(.ctile .ico svg.icon) { width: 1.1em; height: 1.1em; }
  .deck.tight :global(.ctile b) { font-size: 0.98em; line-height: 1.15; }
  .deck.tight :global(.ctile small) { font-size: 0.8em; }
</style>
