<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The phones: each one's battery, Ring (Stop while it rings) and Find (the phone maker's Find page, opened on the
  // main screen by the agent). Ring and Find follow the "find" feature, as on Home.
  import Icon from '../Icon.svelte';
  import { own } from '../../lib/core';
  import { FIND_HUB_URL, acts, isPhone, nameOf } from '../../lib/devices';
  import { featureOn } from '../../lib/features.svelte';
  import { battLine } from '../../lib/control';
  import { devices, extra, openUrl, run } from '../../lib/store.svelte';

  const phones = $derived(devices().filter((d) => isPhone(d) && !d.parentId));
  const find = $derived(featureOn('find'));
  const battIcon = (l?: number, c?: boolean) => (c ? 'battery_charging' : l === undefined ? 'battery' : l <= 20 ? 'battery_low' : l <= 60 ? 'battery_medium' : 'battery_full');
</script>

{#if phones.length}
  <section class="sec" aria-labelledby="ctl-ph">
    <h2 id="ctl-ph">Phones</h2>
    {#each phones as d (d.id)}
      {@const ringing = !!own(extra.ringing, d.id)}
      <div class="ph" class:off={!d.online}>
        <span class="ic" aria-hidden="true"><Icon name={battIcon(d.battery?.level, d.battery?.charging)} size={22} /></span>
        <span class="tx"><b>{nameOf(d)}</b><small>{battLine(d.battery) || (d.online ? 'Online' : 'Offline')}</small></span>
        {#if find && acts(d).includes('ring')}
          <button type="button" class="ctile press b" class:live={ringing} onclick={() => run(d, ringing ? 'ring_stop' : 'ring', {}, { toast: true })}>
            <Icon name={ringing ? 'stop' : 'bell'} size={20} /><b>{ringing ? 'Stop' : 'Ring'}</b>
          </button>
        {/if}
        {#if find && d.kind === 'phone'}
          <button type="button" class="ctile press b" onclick={() => openUrl(FIND_HUB_URL)} aria-label={`Find ${nameOf(d)} on a map`}>
            <Icon name="radar" size={20} /><b>Find</b>
          </button>
        {/if}
      </div>
    {/each}
  </section>
{/if}

<style>
  .ph { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .ph.off { opacity: 0.6; }
  .ic { display: grid; place-items: center; width: 28px; flex: none; color: var(--muted); }
  .tx { display: grid; min-width: 0; flex: 1; }
  .tx b, .tx small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .tx b { font-size: 15px; font-weight: 600; }
  .tx small { font-size: 12px; color: var(--muted); }
  .b { width: auto; flex: none; min-width: 64px; justify-content: center; gap: 6px; }
</style>
