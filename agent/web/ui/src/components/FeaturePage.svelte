<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // A feature's own page (Settings → Features → the feature): a way back to Features, the feature's name, its switch
  // with its line, then every setting that belongs to it (children: the rows Settings.svelte renders for it, the same
  // rows its sections render, picked by the index's feat, lib/settings.ts pageParts). While the feature is off the page
  // shows only its switch and one line; its settings are kept. Turning on a feature that needs setting up first opens
  // its setup row here (lib/features.svelte.ts flipFeature).
  // One switch per page: when the feature's switch is a setting with its own row (lib/features.ts FEATURE_UI.master),
  // the top row is that setting: it carries the row's anchor (s-<anchor>: search, "How to" and old links land here),
  // and once the row's component is showing (sw, lib/features.svelte.ts master) its state, behaviour and lines.
  import type { Snippet } from 'svelte';
  import type { MasterSwitch } from '../lib/features.svelte';
  import Icon from './Icon.svelte';

  let { name, line, icon, on, busy = false, setup = false, anchor = '', sw, wide, onback, onflip, tools, children }: {
    name: string; line: string; icon: string; on: boolean; busy?: boolean; setup?: boolean; anchor?: string; sw?: MasterSwitch; wide: boolean;
    onback: () => void; onflip: (on: boolean) => void; tools?: Snippet; children: Snippet;
  } = $props();
  const checked = $derived(on && sw ? sw.on : on);
</script>

<div class="fp" class:wide>
  {#if wide}<button type="button" class="ib sm press" onclick={onback} aria-label="Back to Features" title="Back to Features · Esc"><Icon name="chevron_left" size={18} /></button>{/if}
  <h2 tabindex="-1" data-page-head>{name}</h2>
  {#if on && tools}{@render tools()}{/if}
</div>
<div class="group top">
  <div class="row" id={anchor ? `s-${anchor}` : undefined}><Icon name={icon} /><span class="grow">{#if on}{line}{#if sw?.line}{@render sw.line()}{/if}{:else}Turn it on to see its settings.{#if setup}<small>Turning it on starts its setup.</small>{/if}{/if}</span>
    <button type="button" class="switch" role="switch" aria-checked={checked} aria-label={name} disabled={busy || (on && !!sw?.disabled)}
      onclick={() => (on && sw ? sw.flip() : onflip(!on))}></button></div>
</div>
{#if on}{@render children()}{/if}

<style>
  .fp { display: flex; align-items: center; gap: 4px; padding: 2px 0 8px; }
  .fp.wide { padding-top: 6px; }
  h2 { flex: 1; min-width: 0; font-size: 18px; font-weight: 600; padding: 4px; outline: none; }
  .wide h2 { font-size: 20px; }
  .fp :global(.ib) { margin-left: -4px; color: var(--muted); }
  .top { margin-bottom: 12px; }
  .top :global(.icon) { color: var(--live); flex: none; }
  .top :global(.flash) { animation: flash 1.6s ease-out; }
  @keyframes flash { from { background-color: color-mix(in srgb, var(--live) 18%, var(--surface)); } }
</style>
