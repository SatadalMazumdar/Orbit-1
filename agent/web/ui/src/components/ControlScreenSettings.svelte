<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → General → Control screen (PROTOCOL 55): pick a display (usually a small second monitor), open the
  // control screen there now, and whether it opens when Orbit starts. Shown only where the agent can open it
  // (Windows with WebView2: GET /api/app/control "supported").
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { closeControl, displayName, getControl, openControl, pickDefault, putControl, sizeLabel, type ControlView } from '../lib/control';
  import { toast } from '../lib/ui.svelte';

  let v = $state<ControlView | null>(null), pick = $state(''), busy = $state(false);
  async function load() {
    try { v = await getControl(); if (!pick || !v.displays.some((d) => d.id === pick)) pick = pickDefault(v); } catch { /* an older agent: no rows */ }
  }
  onMount(() => {
    load();
    const i = setInterval(() => { if (document.visibilityState === 'visible') load(); }, 5000); // displays come and go
    return () => clearInterval(i);
  });
  const chosen = $derived(v?.displays.find((d) => d.id === pick));
  async function step(f: () => Promise<unknown>, msg: string) {
    busy = true;
    try { await f(); if (msg) toast(msg); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; load(); }
  }
  const choose = (id: string) => {
    pick = id;
    const d = v?.displays.find((x) => x.id === id);
    if (d && (v?.open || v?.enabled)) step(() => putControl({ monitor: d.id, label: sizeLabel(d) }), 'Control screen display changed');
  };
  const openNow = () => chosen && step(() => openControl(chosen), '');
  const closeNow = () => step(() => closeControl(), 'Control screen closed');
  const setStartup = (on: boolean) => step(async () => {
    if (on && chosen && v?.monitor !== chosen.id) await putControl({ monitor: chosen.id, label: sizeLabel(chosen) });
    await putControl({ enabled: on });
  }, on ? 'The control screen opens when Orbit starts' : 'The control screen no longer opens by itself');
</script>

{#if v?.supported}
  <h3 class="label" id="s-control">Control screen</h3>
  <div class="group">
    <div class="row" id="s-control-display"><Icon name="monitor" /><label class="grow" for="ctl-pick">Display<small>Everything one tap away, full screen on a small second monitor: shortcuts, listen and record, music, your home, phones and notifications. Hold its corner button for a second to close it.</small></label>
      <select id="ctl-pick" class="input" value={pick} disabled={busy || !v.displays.length} onchange={(e) => choose(e.currentTarget.value)}>
        {#if !pick}<option value="">Choose a display</option>{/if}
        {#each v.displays as d, i (d.id)}<option value={d.id}>{displayName(d, i)}</option>{/each}
        {#if v.monitor && !v.present}<option value={v.monitor} disabled>{v.label || 'A display'} · not connected</option>{/if}
      </select>
    </div>
    <div class="row" id="s-control-open"><span class="grow">{v.open ? 'Open' : 'Closed'}<small>{chosen?.primary ? 'This is your main display: the control screen will cover all of it.' : v.open && v.monitor && !v.present ? 'Its display isn’t connected. It comes back when the display does.' : 'It stays above other windows and never takes the keyboard from the app you’re typing in.'}</small></span>
      {#if v.open}<button type="button" class="btn press" disabled={busy} onclick={closeNow}>Close</button>
      {:else}<button type="button" class="btn primary press" disabled={busy || !chosen} onclick={openNow}>Open now</button>{/if}
    </div>
    <div class="row" id="s-control-startup"><span class="grow">Open when Orbit starts</span>
      <button type="button" class="switch" role="switch" aria-checked={v.enabled} aria-label="Open the control screen when Orbit starts" disabled={busy || (!v.enabled && !chosen)}
        onclick={() => setStartup(!v!.enabled)}></button></div>
  </div>
{/if}
