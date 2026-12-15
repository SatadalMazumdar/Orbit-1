<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Home's devices around this computer (Rings): it sits in the middle, the phones and computers on one orbit, each
  // one's accessories as small moons beside it (lib/homedevices.ts orbit). More devices than the orbit holds are
  // listed under it. Too narrow for the names (orbitFits): Groups is drawn instead, as the phone falls back to cards.
  import { cubicOut } from 'svelte/easing';
  import Bubble from './Bubble.svelte';
  import DeviceGroups from './DeviceGroups.svelte';
  import AddDevices from './AddDevices.svelte';
  import { devicesLine } from '../../lib/glance';
  import { orbit, orbitFits, orbiting, type DeviceGroups as Groups } from '../../lib/homedevices';
  import { devices, selfId } from '../../lib/store.svelte';
  import { reduced } from '../../lib/ui.svelte';

  let { g }: { g: Groups } = $props();
  let w = $state(0);
  const hosts = $derived(orbiting(g));
  const o = $derived(orbit(hosts.map((h) => h.kids.length), g.self?.kids.length || 0, w));
  const rest = $derived(hosts.slice(o.shown));
  const ms = (n: number) => (reduced() ? 0 : n);
  const at = (x: number, y: number) => `translate(${x}px, ${y}px)`;
  function pop(_: Element, { delay = 0 } = {}) {
    return { delay, duration: ms(320), easing: cubicOut, css: (t: number) => `opacity: ${t}; scale: ${0.8 + 0.2 * t}` };
  }
</script>

<div class="rg" bind:clientWidth={w}>
  {#if w > 0 && !orbitFits(w)}
    <DeviceGroups {g} />
  {:else if w > 0}
    <div class="stage" style:width={`${o.size}px`} style:height={`${o.size}px`}>
      <svg class="lines" viewBox={`${-o.size / 2} ${-o.size / 2} ${o.size} ${o.size}`} aria-hidden="true">
        <circle class="glow" r={o.radius * 0.62} />
        <circle r={o.radius} />
        <circle class="in" r={o.centre / 2 + o.moon / 2 + 6} />
      </svg>
      {#if g.self}
        <div class="at mid"><Bubble d={g.self.d} size={o.centre} hero /></div>
        {#each g.self.kids as k, j (k.id)}
          {#if o.selfMoons[j]}<div class="at" style:transform={at(o.selfMoons[j].x, o.selfMoons[j].y)} in:pop={{ delay: ms(120 + j * 30) }}><Bubble d={k} size={o.moon} label="none" /></div>{/if}
        {/each}
      {/if}
      {#each hosts.slice(0, o.shown) as h, i (h.d.id)}
        {@const p = o.hosts[i]}
        {#if p}
          <div class="at" style:transform={at(p.x, p.y)} in:pop={{ delay: ms(Math.min(i, 9) * 40) }}><Bubble d={h.d} size={o.bubble} label={p.labelAbove ? 'over' : 'under'} /></div>
          {#each h.kids as k, j (k.id)}
            {#if p.moons[j]}<div class="at" style:transform={at(p.moons[j].x, p.moons[j].y)} in:pop={{ delay: ms(Math.min(i, 9) * 40 + 120 + j * 30) }}><Bubble d={k} size={o.moon} label="none" /></div>{/if}
          {/each}
        {/if}
      {/each}
    </div>
    <p class="sum">{devicesLine(devices(), selfId())}</p>
    {#if rest.length}
      <ul class="rest" aria-label="More devices">
        {#each rest as h (h.d.id)}
          <li><Bubble d={h.d} size={34} label="beside" /></li>
          {#each h.kids as k (k.id)}<li><Bubble d={k} size={26} label="beside" /></li>{/each}
        {/each}
      </ul>
    {/if}
    {#if g.count === 0}<div class="add"><AddDevices /></div>{/if}
  {/if}
</div>

<style>
  .rg { min-width: 0; }
  .stage { position: relative; margin: 0 auto; }
  .lines { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; }
  .lines circle { fill: none; stroke: var(--line); stroke-width: 1; stroke-dasharray: 2 5; }
  .lines .in { stroke-dasharray: none; stroke: color-mix(in srgb, var(--line) 70%, transparent); }
  .lines .glow { stroke: none; fill: color-mix(in srgb, var(--tint, var(--live)) 5%, transparent); }
  /* every bubble is placed from the stage's centre */
  .at { position: absolute; left: 50%; top: 50%; display: grid; translate: -50% -50%; transition: transform var(--dur-smooth) var(--ease-smooth); }
  .mid { z-index: 1; }
  .sum { margin-top: 10px; text-align: center; font-size: var(--fs-meta); color: var(--muted); }
  .rest { list-style: none; padding: 0; margin-top: 12px; display: flex; flex-wrap: wrap; justify-content: center; gap: 8px; }
  .rest li { display: inline-grid; }
  .add { margin-top: 14px; }
</style>
