<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → General → Control screen (PROTOCOL 55): pick a display (usually a small second monitor), open the
  // control screen there now, and whether it opens when Orbit starts. Its layout (55.2, lib/controllayout.ts): the
  // theme and when it rests on the clock here, everything else as a file to export, edit and import. Shown only where
  // the agent can open it (Windows with WebView2: GET /api/app/control "supported").
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { closeControl, displayName, getControl, openControl, pickDefault, putControl, sizeLabel, type ControlView } from '../lib/control';
  import { IDLE_CHOICES, THEMES, exportLayout, normLayout, parseLayout, type Layout } from '../lib/controllayout';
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

  // ---- the layout (PROTOCOL 55.2): always PUT whole ----
  const layout = $derived(normLayout(v?.layout));
  const saveLayout = (l: Layout | null, msg: string) => step(() => putControl({ layout: l }), msg);
  // a theme brings its own colours, so single colours from a file go
  const setTheme = (id: string) => saveLayout({ ...layout, theme: id, colors: {} }, 'Control screen theme changed');
  const setIdle = (after: number) => saveLayout({ ...layout, idle: { after } }, after ? 'The control screen shows only the clock when not used' : 'The control screen always shows everything');
  const idleOther = $derived(IDLE_CHOICES.some(([n]) => n === layout.idle.after) ? 0 : layout.idle.after);

  const MAX_FILE = 64 << 10;
  let fileIn = $state<HTMLInputElement>(), fileErr = $state('');
  async function importFile(f: File | undefined) {
    if (!f) return;
    fileErr = '';
    if (f.size > MAX_FILE) { fileErr = 'This file is too large for a layout (64 KB at most)'; return; }
    let text: string;
    try { text = await f.text(); } catch { fileErr = 'Couldn’t read this file'; return; }
    const r = parseLayout(text);
    if (!r.layout) { fileErr = r.error; return; }
    saveLayout(r.layout, 'Control screen layout imported');
  }
  // exportFile: the layout as a download, as the cameras' snapshots are saved (HomeCameraView.svelte)
  function exportFile() {
    const u = URL.createObjectURL(new Blob([exportLayout(layout)], { type: 'application/json' })), a = document.createElement('a');
    a.href = u; a.download = 'orbit-control-layout.json';
    document.body.append(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(u), 30000);
    toast(`Layout saved · ${a.download}`);
  }
  const resetLayout = () => { fileErr = ''; saveLayout(null, 'The control screen has its first layout again'); };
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
    <div class="row" id="s-control-theme"><Icon name="sun" /><label class="grow" for="ctl-theme">Theme<small>Picking a theme clears single colours set in the layout file.</small></label>
      <select id="ctl-theme" class="input" value={layout.theme} disabled={busy} onchange={(e) => setTheme(e.currentTarget.value)}>
        {#each THEMES as t (t.id)}<option value={t.id}>{t.label}</option>{/each}
      </select>
    </div>
    <div class="row" id="s-control-idle"><Icon name="clock" /><label class="grow" for="ctl-idle">Clock only when not used<small>Moving the pointer over it or a tap brings everything back.</small></label>
      <select id="ctl-idle" class="input" value={String(layout.idle.after)} disabled={busy} onchange={(e) => setIdle(Number(e.currentTarget.value))}>
        {#each IDLE_CHOICES as [n, label] (n)}<option value={String(n)}>{label}</option>{/each}
        {#if idleOther}<option value={String(idleOther)}>After {idleOther} seconds</option>{/if}
      </select>
    </div>
    <div class="row" id="s-control-layout"><Icon name="file" /><span class="grow">Layout file<small>Columns, blocks, colours and more live in one JSON file: export it, edit it, import it. The open screen updates by itself.</small>
        {#if fileErr}<small class="err" role="alert">{fileErr}</small>{/if}</span>
      <div class="btns">
        <button type="button" class="btn sm press" disabled={busy} onclick={() => fileIn?.click()}><Icon name="upload" size={14} />Import…</button>
        <button type="button" class="btn sm press" disabled={busy} onclick={exportFile}><Icon name="download" size={14} />Export</button>
        <button type="button" class="btn sm press" disabled={busy || !v.layout} onclick={resetLayout}><Icon name="undo" size={14} />Reset</button>
      </div>
      <input type="file" accept=".json,application/json" hidden bind:this={fileIn} onchange={(e) => { importFile(e.currentTarget.files?.[0]); e.currentTarget.value = ''; }} />
    </div>
  </div>
{/if}

<style>
  .btns { display: flex; gap: 6px; flex-wrap: wrap; }
</style>
