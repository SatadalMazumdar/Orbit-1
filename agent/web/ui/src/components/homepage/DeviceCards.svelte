<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Home's devices as a card each (Cards, as before 5.2): hosts span two rows, their accessories one, packed beside
  // them. Tiles have fixed heights, so the grid is computed, not measured (lib/layout.ts): positions are transforms
  // that glide when the order changes. A width change (resize) moves tiles without animating.
  import { cubicOut } from 'svelte/easing';
  import DeviceTile from '../DeviceTile.svelte';
  import AddDevices from './AddDevices.svelte';
  import { homeList, isAcc } from '../../lib/devices';
  import { masonry } from '../../lib/layout';
  import { devices, selfId } from '../../lib/store.svelte';
  import { reduced } from '../../lib/ui.svelte';

  const lists = $derived(homeList(devices(), selfId()));
  const ms = (n: number) => (reduced() ? 0 : n);
  const H_HOST = 188, H_ACC = 66; // room for a name on two lines
  let gw = $state(0), still = $state(true), lastW = 0;
  const lay = $derived(masonry(lists.clusters.map((c) => c.map((d) => ({ id: d.id, h: isAcc(d) ? H_ACC : H_HOST }))), gw, 150, 10));
  const byKey = $derived(new Map(lists.main.map((d) => [d.id, d])));
  $effect(() => {
    if (gw === lastW) return;
    lastW = gw;
    still = true;
    const r = requestAnimationFrame(() => requestAnimationFrame(() => (still = false)));
    return () => cancelAnimationFrame(r);
  });
  // new tiles fade + scale in (the `scale` property, so it composes with the position transform)
  function pop(_: Element, { delay = 0 } = {}) {
    return { delay, duration: ms(280), easing: cubicOut, css: (t: number) => `opacity: ${t}; scale: ${0.9 + 0.1 * t}` };
  }
</script>

<div class="grid" class:still bind:clientWidth={gw} style:height={`${lay.height}px`} role="group" aria-labelledby="dev-h">
  {#if gw > 0}
    {#each lay.items as it, i (it.id)}
      {@const d = byKey.get(it.id)}
      {#if d}
        <div class="cell" style:width={`${it.w}px`} style:height={`${it.h}px`} style:transform={`translate(${it.x}px, ${it.y}px)`} in:pop={{ delay: ms(Math.min(i, 8) * 30) }}>
          <DeviceTile {d} index={i} />
        </div>
      {/if}
    {/each}
  {/if}
</div>
{#if lists.main.length <= 1}<div class="add"><AddDevices /></div>{/if}

<style>
  .grid { position: relative; }
  .cell {
    position: absolute; top: 0; left: 0; min-width: 0;
    transition: transform var(--dur-smooth) var(--ease-smooth), width var(--dur-smooth) var(--ease-smooth);
  }
  .still .cell { transition: none; }
  .add { margin-top: 12px; }
</style>
