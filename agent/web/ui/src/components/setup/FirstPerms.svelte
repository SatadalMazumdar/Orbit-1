<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The first page of first-run setup: every OS privacy permission Orbit uses on this computer at once (GET
  // /api/os/perms; macOS Accessibility, Screen Recording, Notifications, Automation, Bluetooth, Local Network;
  // Windows microphone and notifications), what each is for, its state, and a button that shows the OS prompt or
  // opens the right settings page (POST /api/os/perms/{id}/open). Nothing here blocks: the slide's Start always goes
  // on. Without permissions to ask (Linux, demo) only the privacy line shows. Checks again every 3 s while one is
  // off, and when the window comes back from System Settings. missingOnly (setup page 1, 5.1): only the permissions
  // still missing that the picked features need (need, lib/featuregroups.ts rowNeeded), no heading when none, no
  // privacy line (the page has its own); `missing` counts them.
  import { onMount } from 'svelte';
  import CheckRow from './CheckRow.svelte';
  import VoiceSetup from '../VoiceSetup.svelte';
  import { api, enc, post } from '../../lib/api';
  import { normOSPerms, type OSPerm } from '../../lib/perms';
  import { host } from '../../lib/session.svelte';
  import { openUrl } from '../../lib/store.svelte';

  const DETAILS = 'https://github.com/pyANSH/Orbit/blob/main/docs/TRANSPARENCY.md';
  let { missingOnly = false, missing = $bindable(0), need = () => true }: { missingOnly?: boolean; missing?: number; need?: (id: string) => boolean } = $props();
  let perms = $state<OSPerm[] | null>(null);
  const shown = $derived(missingOnly ? (perms || []).filter((p) => !p.granted && need(p.id)) : perms || []);
  $effect(() => { missing = (perms || []).filter((p) => !p.granted && !p.optional && (!missingOnly || need(p.id))).length; });
  let busy = $state<Record<string, boolean>>({}), err = $state<Record<string, string>>({});
  const load = () => api('/api/os/perms').then((r) => (perms = normOSPerms(r.perms))).catch(() => (perms ??= []));
  async function ask(p: OSPerm) {
    busy[p.id] = true;
    delete err[p.id];
    try { await post(`/api/os/perms/${enc(p.id)}/open`, {}); } catch (e) { err[p.id] = (e as Error).message; }
    busy[p.id] = false;
    setTimeout(load, 1500);
  }
  const waiting = $derived(!!perms?.some((p) => !p.granted && !p.unknown));
  $effect(() => {
    if (!waiting) return;
    const t = setInterval(() => { if (document.visibilityState === 'visible') load(); }, 3000);
    return () => clearInterval(t);
  });
  onMount(() => {
    load();
    const back = () => { if (document.visibilityState === 'visible') load(); };
    addEventListener('focus', back);
    document.addEventListener('visibilitychange', back);
    return () => { removeEventListener('focus', back); document.removeEventListener('visibilitychange', back); };
  });
  // the optional exceptions to the privacy line (docs/TRANSPARENCY.md); Ask Claude runs on Windows and macOS
  const except = 'Only if you turn them on: Ask Claude sends your question to your own Claude account, and iPhone push goes through a relay that can’t read it.';
</script>

{#if shown.length}
  <section class="perms">
    <h2>{missingOnly ? `${host.osName} needs to allow` : `What ${host.osName} will ask for`}</h2>
    <div class="card list" aria-live="polite">
      {#each shown as p (p.id)}
        <CheckRow state={p.granted ? 'ok' : p.unknown ? 'unknown' : 'bad'} title={p.label} detail={p.why} optional={p.optional}
          fix={p.unknown ? 'Check' : 'Allow'} busy={busy[p.id]} error={err[p.id]} onfix={() => ask(p)} />
      {/each}
    </div>
    {#if !missingOnly}<small class="hint">You can allow these later too, in Settings → Permissions.</small>{/if}
  </section>
{/if}
{#if !missingOnly}
  {#if host.mac}
    <section class="perms"><VoiceSetup heading="Voice commands" /></section>
  {/if}
  <p class="privacy">Your data stays on your own devices. At home they talk directly over your Wi-Fi (encrypted, paired devices only). Nothing is sent to us or shared with anyone else.
    {except} <button type="button" class="link" onclick={() => openUrl(DETAILS)}>Details</button></p>
{/if}

<style>
  .perms { width: 100%; display: grid; gap: 8px; text-align: left; }
  h2 { font-size: var(--fs-label); font-weight: 600; }
  .card { width: 100%; border-radius: var(--r-card); background: var(--surface); }
  .list { overflow: hidden; }
  .hint { color: var(--muted); }
  .privacy { font-size: 12.5px; line-height: 1.5; color: var(--muted); max-width: 52ch; }
  .link { all: unset; cursor: pointer; color: var(--live); text-decoration: underline; }
  .link:focus-visible { outline: 2px solid var(--live); outline-offset: 2px; border-radius: 2px; }
</style>
