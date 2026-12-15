<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The phones: each one's battery as a ring around its icon (red when low, green while charging), its name, the
  // battery in words, and Ring (Stop while it rings) and Find (the phone maker's Find page, opened on the main
  // screen by the agent). Ring and Find follow the "find" feature, as on Home. A narrow column keeps Ring only.
  import Icon from '../Icon.svelte';
  import { own } from '../../lib/core';
  import { FIND_HUB_URL, acts, isPhone, nameOf } from '../../lib/devices';
  import { featureOn } from '../../lib/features.svelte';
  import { battLine } from '../../lib/control';
  import { devices, extra, openUrl, run } from '../../lib/store.svelte';
  import type { Device } from '../../lib/types';

  const phones = $derived(devices().filter((d) => isPhone(d) && !d.parentId));
  const find = $derived(featureOn('find'));
  const level = (d: Device) => (d.battery && Number.isFinite(d.battery.level) && d.battery.level >= 0 ? Math.min(100, d.battery.level) : -1);
</script>

{#if phones.length}
  <div class="phones">
    <header class="gh"><h2 class="lbl" id="ctl-ph">Phones</h2></header>
    <ul aria-labelledby="ctl-ph">
      {#each phones as d (d.id)}
        {@const ringing = !!own(extra.ringing, d.id)}
        {@const lv = level(d)}
        <li class:off={!d.online}>
          <span class="batt" class:low={lv >= 0 && lv <= 20 && !d.battery?.charging} class:chg={!!d.battery?.charging} aria-hidden="true">
            <svg viewBox="0 0 36 36"><circle class="tr" cx="18" cy="18" r="16" pathLength="100" />{#if lv >= 0}<circle class="lv" cx="18" cy="18" r="16" pathLength="100" stroke-dasharray="{lv} 100" />{/if}</svg>
            <Icon name={d.kind === 'tablet' ? 'tablet' : 'phone'} />
          </span>
          <span class="tx"><b>{nameOf(d)}</b><small data-cut="ok">{d.online ? battLine(d.battery) || 'Online' : [battLine(d.battery), 'offline'].filter(Boolean).join(' · ')}</small></span>
          {#if find && acts(d).includes('ring')}
            <button type="button" class="rb press" class:live={ringing} onclick={() => run(d, ringing ? 'ring_stop' : 'ring', {}, { toast: true })}
              aria-label={ringing ? `Stop ringing ${nameOf(d)}` : `Ring ${nameOf(d)}`} title={ringing ? 'Stop' : 'Ring'}><Icon name={ringing ? 'stop' : 'bell'} /></button>
          {/if}
          {#if find && d.kind === 'phone'}
            <button type="button" class="rb find press" onclick={() => openUrl(FIND_HUB_URL)} aria-label={`Find ${nameOf(d)} on a map`} title="Find"><Icon name="radar" /></button>
          {/if}
        </li>
      {/each}
    </ul>
  </div>
{/if}

<style>
  .phones { container-type: inline-size; flex: none; min-width: 0; }
  /* a narrow column: the name comes before Find (Ring stays) */
  @container (max-width: 19em) { .phones .find { display: none; } }
  /* narrower still: the battery's ring goes (the percentage stays under the name), so the name wraps between words */
  @container (max-width: 12.5em) { .phones .batt { display: none; } .phones li { padding-left: 0.9em; } }
  ul { list-style: none; display: grid; gap: 0.5em; margin: 0; padding: 0; }
  /* a wide room (a display taller than wide, a wide column): two phones across */
  @container (min-width: 40em) { ul { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  li { display: flex; align-items: center; gap: 0.6em; min-width: 0; padding: 0.6em 0.7em; border-radius: 1.4em; background: var(--tile); box-shadow: var(--edge); }
  li.off .batt, li.off .tx { opacity: 0.5; }
  .batt { position: relative; display: grid; place-items: center; flex: none; width: 2.9em; height: 2.9em; }
  .batt svg { position: absolute; inset: 0; width: 100%; height: 100%; transform: rotate(-90deg); fill: none; stroke-width: 2.6; stroke-linecap: round; }
  .tr { stroke: var(--wash); }
  .lv { stroke: var(--text); transition: stroke-dasharray var(--dur-smooth) ease-out; }
  .low .lv { stroke: var(--danger); }
  .chg .lv { stroke: var(--live); }
  .batt :global(svg.icon) { width: 1.15em; height: 1.15em; color: var(--muted); }
  .tx { display: grid; flex: 1; min-width: 0; margin-left: 0.15em; }
  .tx b { overflow-wrap: break-word; line-height: 1.2; } /* a name wraps between words, never cut */
  .tx small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .tx b { font-size: 1.02em; font-weight: 600; }
  .tx small { font-size: 0.84em; color: var(--muted); }
  .rb { display: grid; place-items: center; flex: none; width: 2.9em; height: 2.9em; border-radius: 50%; background: var(--wash); }
  .rb.live { background: color-mix(in srgb, var(--live) 22%, transparent); color: var(--live); }
</style>
