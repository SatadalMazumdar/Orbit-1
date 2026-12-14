<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The deck: the shortcuts, then Home's devices, as tiles that fill the column. How many go across and how tall
  // they are comes from the room there is and how many there are (lib/control.ts deckGrid), read again whenever the
  // column changes size; it scrolls only when even the smallest tiles don't fit. In portrait the page scrolls as a
  // whole, so the deck is as tall as its tiles (its overflow is visible there, which is how this tells).
  import { onMount } from 'svelte';
  import CtlHome from './CtlHome.svelte';
  import CtlShortcuts from './CtlShortcuts.svelte';
  import { deckGrid } from '../../lib/control';

  let el = $state<HTMLElement>(), w = $state(0), h = $state(0), u = $state(16);
  let shortcuts = $state(0), home = $state(0);
  onMount(() => {
    const read = () => {
      if (!el) return;
      const cs = getComputedStyle(el);
      u = parseFloat(cs.fontSize) || 16;
      w = el.clientWidth;
      h = cs.overflowY === 'visible' ? 0 : el.clientHeight;
    };
    const ro = new ResizeObserver(read);
    if (el) ro.observe(el);
    read();
    return () => ro.disconnect();
  });
  const g = $derived(deckGrid(w, h, [shortcuts, home], u));
</script>

<section class="deck" class:tight={g.tight} bind:this={el} style:--cols={g.cols} style:--row={`${g.row}px`} aria-label="Shortcuts and home">
  <CtlShortcuts bind:count={shortcuts} />
  <CtlHome bind:count={home} />
</section>

<style>
  .deck { display: flex; flex-direction: column; min-width: 0; min-height: 0; overflow-y: auto; overscroll-behavior: contain; scrollbar-width: none; }
  .deck :global(.tiles) { display: grid; grid-template-columns: repeat(var(--cols), minmax(0, 1fr)); grid-auto-rows: var(--row); gap: 0.7em; }
  /* little room: the tiles pack closer */
  .deck.tight :global(.ctile) { padding: 0.7em 0.8em 0.65em; border-radius: 1.3em; gap: 0.25em; }
  .deck.tight :global(.ctile .ico) { width: 2em; height: 2em; }
  .deck.tight :global(.ctile .ico svg.icon) { width: 1.1em; height: 1.1em; }
  .deck.tight :global(.ctile b) { font-size: 0.98em; line-height: 1.15; }
  .deck.tight :global(.ctile small) { font-size: 0.8em; }
  @media (max-aspect-ratio: 1/1) { .deck { overflow: visible; } }
</style>
