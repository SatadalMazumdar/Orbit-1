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
  let { groups = ['shortcuts', 'home'] }: { groups?: ('shortcuts' | 'home')[] } = $props();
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
      h = flow ? 0 : el.clientHeight;
    };
    const ro = new ResizeObserver(read);
    if (el) ro.observe(el);
    read();
    return () => ro.disconnect();
  });
  const counts = $derived(groups.map((x) => (x === 'home' ? home : shortcuts)));
  const g = $derived(deckGrid(w, h, counts, u));
  const cap = (x: 'shortcuts' | 'home') => g.caps[groups.indexOf(x)] ?? Infinity;
  // in a column it shares, the deck first takes what shows every tile (or all the column has); the rest is shared
  const need = $derived(flow ? 0 : deckNeed(w, counts, u));
  // … but never more than its first group's heading and one row: with less, it pages
  const minNeed = $derived(Math.ceil((DECK.head + DECK.minH) * u));
</script>

<section class="deck" class:tight={g.tight} bind:this={el} style:--cols={g.cols} style:--row={`${g.row}px`} style:min-height={need ? `${Math.min(need, minNeed)}px` : undefined} aria-label="Shortcuts and home">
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
