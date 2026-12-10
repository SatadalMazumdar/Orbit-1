<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Phone screen → Control your phones (CTRL-CONTRACT 1, 3): a row per Android phone with how this PC
  // controls it, through the Orbit app or Wireless debugging (PhoneControl.svelte). The choice covers Phone screen
  // and Shared mouse and keyboard both. Live: lib/phonecontrol.svelte.ts.
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import PhoneControl from './PhoneControl.svelte';
  import { DIFF } from '../lib/phonecontrol';
  import { pc, watchPhoneControl } from '../lib/phonecontrol.svelte';
  import { openSheet } from '../lib/ui.svelte';

  onMount(() => watchPhoneControl());
</script>

<h3 class="label" id="s-phone-control">Control your phones</h3>
{#if pc.known && pc.list.length}<p class="hint sub">{DIFF}</p>{/if}
<div class="group">
  {#if !pc.loaded}
    <div class="row"><Icon name="phone" /><span class="grow"><small>Loading…</small></span></div>
  {:else if !pc.known}
    <div class="row"><Icon name="phone" /><span class="grow">Your phones are controlled through Wireless debugging
      <small>{pc.err || 'Update Orbit on this PC to control them through the Orbit app instead.'}</small></span></div>
  {:else if !pc.list.length}
    <div class="row"><Icon name="phone" /><span class="grow">No Android phone yet
      <small>Add an Android phone with Orbit, and you choose here how this PC controls it.</small></span>
      <button type="button" class="btn sm press" onclick={() => openSheet('onboarding', 'phone')}><Icon name="plus" size={14} />Add a phone</button></div>
  {:else}
    {#each pc.list as p (p.id)}
      <div class="row ph"><Icon name="phone" /><span class="grow"><span class="nm">{p.name}</span><PhoneControl {p} /></span></div>
    {/each}
  {/if}
</div>

<style>
  .label { padding: 14px 4px 2px; scroll-margin-top: 8px; }
  .sub { padding: 0 4px 8px; }
  .row :global(.icon) { color: var(--muted); flex: none; }
  .ph { align-items: flex-start; }
  .ph > :global(.icon) { margin-top: 1px; }
  .ph .grow { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
  .nm { font-weight: 500; }
</style>
