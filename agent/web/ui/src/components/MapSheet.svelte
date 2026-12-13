<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The Map (docs/PROTOCOL.md 12, Map): where every device was last seen (laptops' own fix, phones' reports,
  // accessories where they dropped), with Directions in the browser here or sent to a phone, which offers to open
  // them (a lone link goes as a share, PROTOCOL 10). Tiles come through the agent and only while this is open
  // (docs/TRANSPARENCY.md). Device names are text nodes only.
  import DeviceMap, { type Pin } from './DeviceMap.svelte';
  import Icon from './Icon.svelte';
  import Menu, { type Item } from './Menu.svelte';
  import Sheet from './Sheet.svelte';
  import { sendTargets } from '../lib/clips';
  import { accuracyWords, directionsUrl, sourceWords, splitLocated, stale, type Located } from '../lib/devicemap';
  import { ago, isPhone, isSelf, kindIcon, nameOf } from '../lib/devices';
  import { host } from '../lib/session.svelte';
  import { devices, openUrl, selfId, sendText } from '../lib/store.svelte';

  let now = $state(Date.now());
  $effect(() => { const iv = setInterval(() => (now = Date.now()), 30000); return () => clearInterval(iv); });

  const split = $derived(splitLocated(devices(), selfId()));
  const label = (d: Located['d']) => (isSelf(d, selfId()) ? `${nameOf(d)} (${host.here})` : nameOf(d));
  const pins = $derived<Pin[]>(split.located.map(({ d, loc }) => ({ id: d.id, name: nameOf(d), lat: loc.lat, lon: loc.lon, accuracyM: loc.accuracyM, stale: stale(loc, now), icon: kindIcon(d) })));
  const phones = $derived(sendTargets(devices(), selfId()).filter(isPhone));

  let sel = $state(''), map: DeviceMap | undefined = $state();
  let sendFor = $state<{ r: Located; at: HTMLElement } | null>(null);
  const rows: Record<string, HTMLElement> = {};

  function pick(id: string) {
    sel = id;
    rows[id]?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  }
  function show(id: string) { sel = id; map?.show(id); }
  const sub = (r: Located) => [r.loc.time ? ago(r.loc.time, now) : '', sourceWords(r.loc.source), accuracyWords(r.loc.accuracyM)].filter(Boolean).join(' · ');
  const to = (r: Located) => phones.filter((p) => p.id !== r.d.id); // not to the lost phone itself
  const sendItems = (r: Located): Item[] => to(r).map((p) => ({ label: `Send to ${nameOf(p)}`, icon: kindIcon(p), run: () => { sendText(p, directionsUrl(r.loc)); } }));
  function send(r: Located, at: HTMLElement) {
    const t = to(r);
    if (t.length === 1) sendText(t[0], directionsUrl(r.loc));
    else sendFor = { r, at };
  }
</script>

<Sheet title="Map" wide>
  <div class="mp">
    <div class="area">
      <DeviceMap bind:this={map} {pins} selected={sel} onselect={pick} />
    </div>
    <div class="side">
      {#if split.located.length}
        <ul class="group" aria-label="Where your devices were last seen">
          {#each split.located as r (r.d.id)}
            {@const t = to(r)}
            <li class="row" class:sel={r.d.id === sel} bind:this={rows[r.d.id]}>
              <button type="button" class="who press" onclick={() => show(r.d.id)} title="Show on the map">
                <Icon name={kindIcon(r.d)} /><span class="grow"><b>{label(r.d)}</b><small class:old={stale(r.loc, now)}>{sub(r)}</small></span>
              </button>
              <div class="acts">
                <button type="button" class="btn sm press" onclick={() => openUrl(directionsUrl(r.loc))} title="Directions in Google Maps on {host.here}"><Icon name="navigation" size={15} />Directions</button>
                {#if t.length}
                  <button type="button" class="btn sm ghost press" onclick={(e) => send(r, e.currentTarget as HTMLElement)} title="Send the directions to a phone: it offers to open them"
                    aria-haspopup={t.length > 1 ? 'menu' : undefined}><Icon name="send" size={15} />{t.length === 1 ? `Send to ${nameOf(t[0])}` : 'Send to phone'}</button>
                {/if}
                <button type="button" class="btn sm ghost press" onclick={() => show(r.d.id)}><Icon name="locate" size={15} />Show</button>
              </div>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="hint">No device has shared where it is yet. Phones send their position with Find; laptops use Windows or Mac location; accessories show where they disconnected.</p>
      {/if}
      {#if split.unlocated.length}
        <h3>No location</h3>
        <ul class="group" aria-label="Devices without a location">
          {#each split.unlocated as u (u.d.id)}
            <li class="row"><Icon name={kindIcon(u.d)} /><span class="grow"><b>{label(u.d)}</b><small>{u.why}</small></span></li>
          {/each}
        </ul>
      {/if}
      <p class="hint">Map tiles come from OpenStreetMap through Orbit, only while this page is open, and stay on {host.here} for 7 days.</p>
    </div>
  </div>
</Sheet>
{#if sendFor}<Menu anchor={sendFor.at} items={sendItems(sendFor.r)} onclose={() => (sendFor = null)} />{/if}

<style>
  .mp { display: grid; gap: 12px; padding-top: 8px !important; }
  .area { height: min(58vh, 520px); }
  .side { display: grid; gap: 10px; align-content: start; min-width: 0; }
  @media (min-width: 900px) {
    .mp { grid-template-columns: minmax(0, 1fr) 360px; align-items: start; }
    .area { height: calc(100vh - 110px); position: sticky; top: 0; }
  }
  ul { list-style: none; padding: 0; margin: 0; }
  .row { flex-wrap: wrap; gap: 6px 10px; padding: 8px 10px; }
  .row.sel { background: color-mix(in srgb, var(--live) 10%, var(--surface)); }
  .who { flex: 1 1 100%; min-width: 0; display: flex; align-items: center; gap: 10px; text-align: left; padding: 4px; border: 0; background: none; color: inherit; font: inherit; cursor: pointer; border-radius: 8px; }
  .who:hover { background: var(--raised); }
  .grow { display: grid; min-width: 0; flex: 1; }
  b { font-weight: 500; font-size: 14px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  small { color: var(--muted); font-size: 12px; }
  small.old { color: var(--faint); }
  .acts { display: flex; flex-wrap: wrap; gap: 6px; padding-left: 34px; }
  h3 { font-size: 13px; font-weight: 600; color: var(--muted); margin: 6px 4px 0; }
</style>
