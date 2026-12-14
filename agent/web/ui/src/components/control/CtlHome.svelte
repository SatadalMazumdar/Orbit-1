<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Home's lights, plugs and switches (feature "home", PROTOCOL 54): one on/off tile each, in Home's kind order,
  // hidden devices left out. GET /api/home again when the agent says something changed (home.svelte.ts).
  import Icon from '../Icon.svelte';
  import { featureOn } from '../../lib/features.svelte';
  import { controlDevice, deviceLine, getHome, groupDevices, kindIcon, switchable, type HomeDevice } from '../../lib/home';
  import { homeLive } from '../../lib/home.svelte';
  import { toast } from '../../lib/ui.svelte';

  const on = $derived(featureOn('home'));
  let devs = $state<HomeDevice[]>([]), busy = $state('');
  async function load() {
    try {
      const v = await getHome();
      devs = groupDevices((v.devices || []).filter((d) => !d.hidden && switchable(d))).flatMap((g) => g.devices);
    } catch { /* keep what shows */ }
  }
  let evT = 0;
  $effect(() => { if (on) load(); });
  $effect(() => { if (on && homeLive.tick) { clearTimeout(evT); evT = window.setTimeout(load, 150); } });
  async function flip(d: HomeDevice) {
    if (busy) return;
    busy = d.id;
    try {
      const s = await controlDevice(d.id, { on: !d.state?.on });
      const x = devs.find((y) => y.id === d.id);
      if (x) x.state = s;
    } catch (e) { toast((e as Error).message, { error: true }); load(); } finally { busy = ''; }
  }
</script>

{#if on && devs.length}
  <section class="sec" aria-labelledby="ctl-home">
    <h2 id="ctl-home">Home</h2>
    <div class="tiles">
      {#each devs as d (d.id)}
        {@const lit = !!d.state?.on}
        <button type="button" class="ctile press" class:on={lit} class:dim={d.state && !d.state.online} aria-pressed={lit} aria-busy={busy === d.id}
          disabled={busy === d.id} onclick={() => flip(d)}>
          <span class="ic" aria-hidden="true"><Icon name={kindIcon(d.kind)} size={22} /></span>
          <span class="tx"><b>{d.name}</b><small>{deviceLine(d) || (lit ? 'On' : 'Off')}</small></span>
        </button>
      {/each}
    </div>
  </section>
{/if}
