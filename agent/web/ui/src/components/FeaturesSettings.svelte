<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Features (PROTOCOL 48.5): one switch for each thing Orbit can do on this computer, from the list the
  // phones share (lib/shared/features.json). Off hides the feature everywhere here (its Settings rows, Home cards,
  // Quick search commands, Home shortcuts, practice steps) and the agent stops it and refuses its requests; its settings
  // are kept for when it comes back. A feature that needs setting up first (a download, a microphone, Claude Code, a
  // device to send to) opens its setup row instead of only flipping the switch.
  // Each row opens the feature's own page (FeaturePage.svelte), which holds all of its settings: the arrow is a button
  // named "<feature> settings" that covers the row, and the switch sits above it as its own control.
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { FEATURE_ICON, FEATURE_UI, featuresHere } from '../lib/features';
  import { featureOn, feats, flipFeature, loadFeatures } from '../lib/features.svelte';
  import { featurePage } from '../lib/settings';
  import { xs } from '../lib/extensions.svelte';
  import { host } from '../lib/session.svelte';

  let { open }: { open: (to: string) => void } = $props();

  const list = $derived(featuresHere(host.os));
  onMount(loadFeatures);
  // a feature asking for you (an extension waits for an answer) shows a dot, as its section did in the sidebar
  const needs = (id: string) => id === 'extensions' && xs.pending.length > 0;
</script>

<p class="hint intro">Turn off what you don’t use. It’s hidden everywhere on {host.here} and stops running. Its settings are kept for when you turn it back on.</p>
<div class="group">
  {#each list as f (f.id)}
    {@const on = featureOn(f.id)}
    <div class="row fr" id="s-feature-{f.id}"><Icon name={FEATURE_ICON[f.id] || 'other'} /><span class="grow">{f.name}<small>{f.line}</small>{#if !on && FEATURE_UI[f.id]?.setup}<small>Turning it on starts its setup.</small>{/if}</span>
      {#if on && needs(f.id)}<span class="dot" role="img" aria-label="Needs your attention"></span>{/if}
      <button type="button" class="switch" role="switch" aria-checked={on} aria-label={f.name} disabled={feats.busy === f.id} onclick={() => flipFeature(f.id, f.name, !on, open)}></button>
      <button type="button" class="go" aria-label={`${f.name} settings`} title={`${f.name} settings`} onclick={() => open(featurePage(f.id))}><Icon name="chevron_right" size={16} /></button></div>
  {/each}
</div>

<style>
  .intro { margin: 0 0 12px; }
  /* the whole row opens the page: the arrow's button reaches over it, the switch sits on top */
  .fr { position: relative; }
  .fr:hover { background: var(--raised); }
  .fr .switch { z-index: 1; }
  .go { display: grid; place-items: center; width: 24px; height: 32px; margin-right: -6px; color: var(--muted); flex: none; border-radius: 8px; }
  .go::after { content: ''; position: absolute; inset: 0; }
  .fr:hover .go { color: var(--text); }
  .go:focus-visible { outline: none; }
  .fr:has(.go:focus-visible) { outline: 2px solid var(--live); outline-offset: -2px; border-radius: var(--r-card); }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--warn); flex: none; }
</style>
