<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Home's "At a glance": four numbers, each leading to what it counts (lib/glance.ts stats). Online, a dot a
  // device, opens nothing but the devices themselves (scrolls there); the lowest battery opens its device; what needs
  // you scrolls to it; what is next opens its routine, or the player while something plays. Tiles or one row.
  import Icon from '../Icon.svelte';
  import type { Stats } from '../../lib/glance';
  import { openDevice, openSheet, reduced } from '../../lib/ui.svelte';

  let { s, style = 'tiles', inPanel = false }: { s: Stats; style?: string; inPanel?: boolean } = $props();

  const to = (id: string) => document.getElementById(id)?.scrollIntoView({ behavior: reduced() ? 'auto' : 'smooth', block: 'start' });
  const next = () => (s.next.kind === 'next' ? openSheet('rules', s.next.arg) : s.next.kind === 'playing' ? openSheet('player', s.next.arg) : undefined);
  const dots = $derived(s.online.dots.slice(0, 14)), moreDots = $derived(s.online.dots.length - dots.length);
</script>

<div class="stw"><ul class="st4 s-{style}" class:in={inPanel} aria-label="At a glance">
  <li>
    <button type="button" class="t press" onclick={() => to('dev-h')} aria-label={`${s.online.on} of ${s.online.all} devices online. Show devices`}>
      <span class="v">{s.online.on}<small class="of">of {s.online.all}</small></span>
      <span class="l">online</span>
      <span class="g dots" aria-hidden="true">{#each dots as on, i (i)}<i class:on></i>{/each}{#if moreDots > 0}<em>+{moreDots}</em>{/if}</span>
    </button>
  </li>
  <li>
    {#if s.low}
      <button type="button" class="t press tone-{s.low.tone}" onclick={() => openDevice(s.low!.id)} aria-label={`Lowest battery: ${s.low.name} at ${s.low.level}%. Open ${s.low.name}`}>
        <span class="v">{s.low.level}<small>%</small></span>
        <span class="l">{s.low.name}</span>
        <span class="g bar" aria-hidden="true"><i style:width={`${Math.max(4, s.low.level)}%`}></i></span>
      </button>
    {:else}
      <div class="t idle"><span class="v dash">–</span><span class="l">No battery to watch</span></div>
    {/if}
  </li>
  <li>
    {#if s.needs}
      <button type="button" class="t press tone-warn" onclick={() => to('gl-h')} aria-label={s.needs === 1 ? '1 thing needs you' : `${s.needs} things need you`}>
        <span class="v">{s.needs}</span>
        <span class="l">{s.needs === 1 ? 'needs you' : 'need you'}</span>
        <span class="g ic" aria-hidden="true"><Icon name="alert" size={15} /></span>
      </button>
    {:else}
      <div class="t idle"><span class="v ok"><Icon name="check" size={20} stroke={2.4} /></span><span class="l">Nothing needs you</span></div>
    {/if}
  </li>
  <li>
    {#if s.next.kind === 'none'}
      <div class="t idle"><span class="v dash">–</span><span class="l">{s.next.label}</span></div>
    {:else}
      <button type="button" class="t press" class:txt={s.next.kind === 'playing'} onclick={next}
        aria-label={s.next.kind === 'next' ? `Next: ${s.next.label} in ${s.next.value}. Open the routine` : `${s.next.value}. ${s.next.label}. Open the player`}>
        <span class="v">{s.next.value}</span>
        <span class="l">{s.next.label}</span>
        <span class="g ic" aria-hidden="true"><Icon name={s.next.kind === 'next' ? 'timer' : 'music'} size={15} /></span>
      </button>
    {/if}
  </li>
</ul></div>

<style>
  .stw { container-type: inline-size; min-width: 0; }
  .st4 { list-style: none; padding: 0; display: grid; gap: 8px; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  li { min-width: 0; display: grid; }
  .t {
    position: relative; display: grid; grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: 'v g' 'l l'; align-content: start; gap: 2px 8px;
    min-height: 74px; padding: 12px 14px; border-radius: var(--hp-r, 16px); text-align: left; min-width: 0;
    background: var(--hp-tile, var(--surface)); border: 1px solid var(--hp-edge, transparent);
  }
  .in .t { background: color-mix(in srgb, var(--text) 5%, transparent); border-color: color-mix(in srgb, var(--text) 6%, transparent); backdrop-filter: blur(6px); }
  button.t:hover { background: color-mix(in srgb, var(--text) 9%, var(--hp-tile, var(--surface))); }
  .in button.t:hover { background: color-mix(in srgb, var(--text) 10%, transparent); }
  .v { grid-area: v; font-size: 24px; font-weight: 600; letter-spacing: -.02em; line-height: 1.15; min-width: 0; overflow-wrap: anywhere; }
  .t:not(.txt) > .v { white-space: nowrap; }
  .v small { font-size: 14px; font-weight: 500; color: var(--muted); letter-spacing: 0; }
  .v small.of { margin-left: .3em; }
  .txt .v { font-size: var(--fs-label); line-height: 1.25; letter-spacing: -.005em; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; padding-top: 3px; }
  .v.dash { color: var(--faint); font-weight: 400; }
  .v.ok { color: var(--live); display: grid; align-content: center; height: 28px; }
  .l { grid-area: l; font-size: var(--fs-meta); color: var(--muted); line-height: 1.3; overflow-wrap: anywhere; }
  .g { grid-area: g; align-self: center; }
  .ic { color: var(--faint); }
  .tone-warn .v, .tone-warn .ic { color: var(--warn); }
  .tone-bad .v { color: var(--bad); }
  .dots { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 4px; max-width: 62px; }
  .dots i { width: 7px; height: 7px; border-radius: 50%; background: color-mix(in srgb, var(--text) 16%, transparent); }
  .dots i.on { background: var(--live); }
  .dots em { font-style: normal; font-size: 10px; line-height: 7px; color: var(--faint); }
  .bar { width: 44px; height: 6px; border-radius: 3px; background: color-mix(in srgb, var(--text) 12%, transparent); overflow: hidden; }
  .bar i { display: block; height: 100%; border-radius: 3px; background: var(--live); }
  .tone-warn .bar i { background: var(--warn); }
  .tone-bad .bar i { background: var(--bad); }
  /* four across once there is room (under the sentence, or as a section of its own) */
  @container (min-width: 520px) { .s-tiles { grid-template-columns: repeat(4, minmax(0, 1fr)); } }

  /* Row: the same four on one line, no tiles */
  .s-row { display: flex; flex-wrap: wrap; gap: 4px 6px; }
  .s-row li { display: block; }
  .s-row .t { display: inline-flex; align-items: baseline; gap: 6px; min-height: 0; padding: 5px 10px; border-radius: 9px; background: none; border: 0; }
  .s-row button.t:hover { background: color-mix(in srgb, var(--text) 7%, transparent); }
  .s-row .v { font-size: var(--fs-body); letter-spacing: 0; }
  .s-row .v small { font-size: var(--fs-body); }
  .s-row .txt .v { display: inline; padding: 0; font-size: var(--fs-body); }
  .s-row .v.ok { display: inline-grid; height: auto; align-self: center; }
  .s-row .v.ok :global(.icon) { width: 15px; height: 15px; }
  .s-row .l { font-size: 13px; }
  .s-row .g { display: none; }
</style>
