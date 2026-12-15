<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Home's devices as the kinds of thing they are (lib/homedevices.ts): this computer as a band across the page,
  // then the phones, the other computers and anything else online as cards (each with its accessories inside), then
  // what is offline, smaller. The groups sit side by side while they fit, so a wide window fills and a narrow one stacks.
  import { cubicOut } from 'svelte/easing';
  import { flip } from 'svelte/animate';
  import HostCard from './HostCard.svelte';
  import AddDevices from './AddDevices.svelte';
  import type { DeviceGroups, Host } from '../../lib/homedevices';
  import { host } from '../../lib/session.svelte';
  import { reduced } from '../../lib/ui.svelte';

  let { g }: { g: DeviceGroups } = $props();
  const online = $derived(([['Phones', g.phones], ['Computers', g.computers], ['More', g.more]] as [string, Host[]][]).filter(([, l]) => l.length));
  const ms = (n: number) => (reduced() ? 0 : n);
  // new cards fade + scale in
  function pop(_: Element, { delay = 0 } = {}) {
    return { delay, duration: ms(280), easing: cubicOut, css: (t: number) => `opacity: ${t}; scale: ${0.94 + 0.06 * t}` };
  }
</script>

<div class="dg">
  {#if g.self}
    <section aria-labelledby="dg-self">
      <h3 id="dg-self" class="label">This {host.mac ? 'Mac' : 'computer'}</h3>
      <HostCard host={g.self} variant="self" />
    </section>
  {/if}
  {#if online.length}
    <div class="flow">
      {#each online as [name, list], gi (name)}
        <section class="grp" style:--n={list.length} aria-labelledby={`dg-${name}`}>
          <h3 id={`dg-${name}`} class="label">{name}<span class="n">{list.length}</span></h3>
          <div class="cards">
            {#each list as h, i (h.d.id)}
              <div class="cell" animate:flip={{ duration: ms(320) }} in:pop={{ delay: ms(Math.min(gi * 2 + i, 8) * 30) }}><HostCard host={h} /></div>
            {/each}
          </div>
        </section>
      {/each}
    </div>
  {/if}
  {#if g.count === 0}<AddDevices />{/if}
  {#if g.offline.length}
    <section aria-labelledby="dg-off">
      <h3 id="dg-off" class="label">Offline<span class="n">{g.offline.length}</span></h3>
      <div class="cards quiet">
        {#each g.offline as h, i (h.d.id)}
          <div class="cell" animate:flip={{ duration: ms(320) }} in:pop={{ delay: ms(Math.min(i, 8) * 30) }}><HostCard host={h} variant="quiet" /></div>
        {/each}
      </div>
    </section>
  {/if}
</div>

<style>
  .dg { display: grid; gap: 18px; min-width: 0; }
  section { min-width: 0; }
  h3 { display: flex; align-items: center; gap: 7px; margin-bottom: 7px; font-size: var(--fs-meta); }
  .n { font-weight: 500; color: var(--faint); }
  .flow { display: flex; flex-wrap: wrap; gap: 18px 14px; min-width: 0; }
  /* a group asks for room for all its cards; groups share a row while they fit */
  .grp { flex: var(--n) 1 calc(var(--n) * 236px + (var(--n) - 1) * 10px); min-width: min(236px, 100%); max-width: 100%; }
  /* auto-fit: one card alone takes the row (and lies down, HostCard); cards keep their own height */
  .cards { display: grid; gap: 10px; align-items: start; grid-template-columns: repeat(auto-fit, minmax(min(226px, 100%), 1fr)); }
  .cards.quiet { grid-template-columns: repeat(auto-fill, minmax(min(250px, 100%), 1fr)); gap: 8px; }
  .cell { min-width: 0; }
</style>
