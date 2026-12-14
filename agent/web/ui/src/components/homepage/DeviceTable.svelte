<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Home's devices as a table (Console): one line a device with exact numbers, accessories indented under their
  // host, offline ones last. Columns leave as the page narrows (the connection first, then the state joins the name).
  import TableRow from './TableRow.svelte';
  import AddDevices from './AddDevices.svelte';
  import { orbiting, type DeviceGroups } from '../../lib/homedevices';

  let { g }: { g: DeviceGroups } = $props();
  const hosts = $derived([...(g.self ? [g.self] : []), ...orbiting(g)]);
</script>

<div class="wrap">
  <div class="tb" role="list" aria-labelledby="dev-h">
    <div class="th" aria-hidden="true"><span>Device</span><span class="sta">State</span><span class="net">Connection</span><span class="bat">Battery</span><span></span></div>
    {#each hosts as h (h.d.id)}
      <TableRow d={h.d} />
      {#each h.kids as k (k.id)}<TableRow d={k} kid />{/each}
    {/each}
  </div>
  {#if g.count === 0}<div class="add"><AddDevices /></div>{/if}
</div>

<style>
  .wrap { container-type: inline-size; min-width: 0; }
  .tb { display: grid; grid-template-columns: minmax(0, 2.4fr) minmax(0, 2fr) minmax(0, 1.5fr) minmax(92px, auto) minmax(0, auto); border-bottom: 1px solid var(--line); }
  .th { display: grid; grid-template-columns: subgrid; grid-column: 1 / -1; padding: 0 0 6px; font-size: 11px; font-weight: 500; letter-spacing: .04em; text-transform: uppercase; color: var(--faint); }
  .th span { padding: 0 10px; }
  .th span:first-child { padding-left: 4px; }
  .th .bat { text-align: right; }
  .add { margin-top: 12px; }
  @container (max-width: 760px) {
    .tb { grid-template-columns: minmax(0, 2.2fr) minmax(0, 2fr) minmax(86px, auto) minmax(0, auto); }
    .th .net, .tb :global(.c.net) { display: none; }
  }
  @container (max-width: 520px) {
    .tb { grid-template-columns: minmax(0, 1fr) auto minmax(0, auto); }
    .th .sta { display: none; }
    .tb :global(.open) { row-gap: 1px; }
    .tb :global(.c.sta) { grid-column: 1; grid-row: 2; padding-left: 44px; font-size: var(--fs-meta); }
    .tb :global(.kid .c.sta) { padding-left: 66px; }
    .tb :global(.c.bat) { grid-column: 2; grid-row: 1 / span 2; }
    .tb :global(.bar) { display: none; }
    .tb :global(.act span) { display: none; }
  }
</style>
