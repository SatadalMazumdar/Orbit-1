<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Features (PROTOCOL 48.5): one switch for each thing Orbit can do on this computer, from the list the
  // phones share (lib/shared/features.json). Off hides the feature everywhere here (its Settings rows, Home cards,
  // Quick search commands, Home shortcuts, practice steps) and the agent stops it and refuses its requests; its settings
  // are kept for when it comes back. A feature that needs setting up first (a download, a microphone, Claude Code, a
  // device to send to) opens its setup row instead of only flipping the switch.
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { FEATURE_UI, featuresHere } from '../lib/features';
  import { featureOn, feats, loadFeatures, setFeature } from '../lib/features.svelte';
  import { host } from '../lib/session.svelte';

  let { open }: { open: (anchor: string) => void } = $props();

  const ICON: Record<string, string> = {
    calls: 'call', notifications: 'bell', remote: 'pointer', screen: 'monitor', 'phone-screen': 'phone', clipboard: 'clipboard',
    'clip-history': 'list', screenshots: 'image', 'pc-shots': 'camera', files: 'folder', find: 'radar', island: 'app_window',
    alerts: 'battery', focus: 'timer', sync: 'swap', automation: 'list_checks', leave: 'map_pin', calendar: 'calendar', notes: 'note',
    voice: 'mic', dictation: 'type', meetings: 'users', claude: 'message', agents: 'sparkles', 'quick-search': 'search',
    extensions: 'puzzle', downloads: 'download',
  };
  const list = $derived(featuresHere(host.os));
  onMount(loadFeatures);

  function flip(id: string, name: string, on: boolean) {
    const setup = FEATURE_UI[id]?.setup;
    if (on && setup) { feats.reveal = id; open(setup); return; } // its own row turns it on, once it's set up
    setFeature(id, on, name);
  }
</script>

<p class="hint intro">Turn off what you don’t use. It’s hidden everywhere on {host.here} and stops running. Its settings are kept for when you turn it back on.</p>
<div class="group">
  {#each list as f (f.id)}
    {@const on = featureOn(f.id)}
    <div class="row" id="s-feature-{f.id}"><Icon name={ICON[f.id] || 'other'} /><span class="grow">{f.name}<small>{f.line}</small>{#if !on && FEATURE_UI[f.id]?.setup}<small>Turning it on starts its setup.</small>{/if}</span>
      <button type="button" class="switch" role="switch" aria-checked={on} aria-label={f.name} disabled={feats.busy === f.id} onclick={() => flip(f.id, f.name, !on)}></button></div>
  {/each}
</div>

<style>
  .intro { margin: 0 0 12px; }
</style>
