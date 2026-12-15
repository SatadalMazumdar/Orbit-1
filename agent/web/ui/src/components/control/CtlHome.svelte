<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The deck's Home tiles (feature "home", PROTOCOL 54): the lights, plugs and switches, one on/off tile each, in
  // Home's kind order, hidden devices left out. GET /api/home again when the agent says something changed
  // (home.svelte.ts). count: how many tiles (CtlDeck lays them out).
  import Icon from '../Icon.svelte';
  import { featureOn } from '../../lib/features.svelte';
  import { controlDevice, deviceLine, getHome, groupDevices, kindIcon, switchable, type HomeDevice } from '../../lib/home';
  import { homeLive } from '../../lib/home.svelte';
  import { toast } from '../../lib/ui.svelte';
  import { pageOf } from '../../lib/control';

  let { count = $bindable(0), cap = Infinity }: { count?: number; cap?: number } = $props();
  let page = $state(0);

  const on = $derived(featureOn('home'));
  let devs = $state<HomeDevice[]>([]), busy = $state('');
  $effect(() => { count = on ? devs.length : 0; });
  // when the deck holds fewer than there are: a page of them and a tile that turns the page
  const pg = $derived(pageOf(devs.length, cap, page));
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

{#if on && devs.length && cap > 0}
  <div class="grp">
    <header class="gh"><h2 class="lbl" id="ctl-home">Home</h2></header>
    <div class="tiles" role="group" aria-labelledby="ctl-home">
      {#each devs.slice(pg.from, pg.to) as d (d.id)}
        {@const lit = !!d.state?.on}
        <button type="button" class="ctile press" class:on={lit} class:dim={d.state && !d.state.online} aria-pressed={lit} aria-busy={busy === d.id}
          disabled={busy === d.id} aria-label={d.name} onclick={() => flip(d)}>
          <span class="ico" aria-hidden="true"><Icon name={kindIcon(d.kind)} /></span>
          <span class="tx"><b>{d.name}</b><small data-cut="ok">{deviceLine(d) || (lit ? 'On' : 'Off')}</small></span>
        </button>
      {/each}
      {#if pg.pages > 1}
        <button type="button" class="ctile press pager" aria-label={`More devices, page ${pg.page + 1} of ${pg.pages}`} onclick={() => page++}>
          <span class="ico" aria-hidden="true"><Icon name="chevron_right" /></span><span class="tx"><b>More</b><small>{pg.page + 1} of {pg.pages}</small></span>
        </button>
      {/if}
    </div>
  </div>
{/if}
