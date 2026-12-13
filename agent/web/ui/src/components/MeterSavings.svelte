<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Coding mode → Power meter: what the PC used and what Coding mode saved (GET /api/coding/meter/history).
  // The saving is an estimate: each hour Coding mode was on, the PC would otherwise have drawn the baseline watts
  // (what it draws left alone without Coding mode). This PC's dashboard only.
  import { onDestroy, onMount } from 'svelte';
  import { kwhText, meterHistory, money, type MeterHistory } from '../lib/coding';

  let { refresh = 0 }: { refresh?: number } = $props();
  let h = $state<MeterHistory | null>(null), failed = $state(''), span = $state<'days' | 'hours'>('days');
  const load = () => meterHistory().then((v) => { h = v; failed = ''; }).catch((e) => (failed = (e as Error).message));
  let timer: ReturnType<typeof setInterval>;
  onMount(() => { load(); timer = setInterval(load, 120_000); });
  onDestroy(() => clearInterval(timer));
  $effect(() => { if (refresh) load(); });

  const W = 600, H = 140, TOP = 8, BOTTOM = 18;
  const cur = $derived(h?.currency || 'INR');
  // bars: one per day or hour: used (with the part in Coding mode) and the estimated saving stacked above it
  const bars = $derived.by(() => {
    if (!h) return [];
    return span === 'days'
      ? h.days.map((d) => ({ key: d.day, label: d.day.slice(8), used: d.kwh, on: d.onKWh, saved: d.savedKWh,
          tip: `${new Date(d.day + 'T12:00').toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' })}: ${kwhText(d.kwh)} · ${money(d.cost, cur)}` +
            (d.onH ? ` · Coding mode ${d.onH.toFixed(1)} h` : '') + (d.savedKWh ? ` · saved ~${kwhText(d.savedKWh)} (${money(d.savedCost, cur)})` : '') }))
      : h.hours.map((x) => ({ key: x.at, label: x.at.slice(11), used: x.kwh, on: x.onH > 0 ? x.kwh * Math.min(1, x.onH) : 0, saved: x.savedKWh,
          tip: `${x.at.slice(11)}:00: ${kwhText(x.kwh)}` + (x.onH ? ` · Coding mode ${Math.round(x.onH * 60)} min` : '') + (x.savedKWh ? ` · saved ~${kwhText(x.savedKWh)}` : '') }));
  });
  const top = $derived(Math.max(0.001, ...bars.map((b) => b.used + b.saved)));
  const y = (v: number) => (v / top) * (H - TOP - BOTTOM);
  const bw = $derived(bars.length ? W / bars.length : W);
  const labelEvery = $derived(span === 'days' ? 5 : 3);
  const hasData = $derived(bars.some((b) => b.used > 0));
</script>

{#if failed}<small class="warn">Couldn't load the history: {failed}</small>
{:else if h}
  <div class="sav">
    <div class="tiles">
      <div><small>Saved this month</small><b class="ok">{h.baselineSource ? `~${money(h.month.savedCost, cur)}` : '—'}</b>
        <small>{h.baselineSource ? `${kwhText(h.month.savedKWh)}` : 'Measuring…'}</small></div>
      <div><small>On track for</small><b>{h.baselineSource ? `~${money(h.projectedSavedCost, cur)}` : '—'}</b><small>saved this month</small></div>
      <div><small>Used this month</small><b>{kwhText(h.month.kwh)}</b><small>{money(h.month.cost, cur)}</small></div>
      <div><small>Left alone</small><b>{h.baselineWatts ? `${Math.round(h.baselineWatts)} W` : '—'}</b>
        <small>{h.onWatts ? `${Math.round(h.onWatts)} W in Coding mode` : 'Coding mode not on yet'}</small></div>
    </div>
    <div class="head">
      <small class="muted">{span === 'days' ? 'Last 30 days' : 'Last 24 hours'}</small>
      <span class="seg" role="group" aria-label="Range">
        <button type="button" class:on={span === 'days'} aria-pressed={span === 'days'} onclick={() => (span = 'days')}>30 days</button>
        <button type="button" class:on={span === 'hours'} aria-pressed={span === 'hours'} onclick={() => (span = 'hours')}>24 hours</button>
      </span>
    </div>
    {#if hasData}
      <svg viewBox="0 0 {W} {H}" role="img" aria-label="Energy used and saved">
        <line x1="0" x2={W} y1={H - BOTTOM} y2={H - BOTTOM} class="axis" />
        {#each bars as b, i (b.key)}
          {@const x = i * bw + bw * 0.15}
          {@const w = bw * 0.7}
          {@const base = H - BOTTOM}
          <g>
            <title>{b.tip}</title>
            <rect x={i * bw} y="0" width={bw} height={H - BOTTOM} class="hit" />
            <rect {x} y={base - y(b.used)} width={w} height={y(b.used - b.on)} class="used" />
            <rect {x} y={base - y(b.on)} width={w} height={y(b.on)} class="onb" />
            {#if b.saved > 0}<rect x={x + 0.5} y={base - y(b.used + b.saved) + 0.5} width={w - 1} height={Math.max(0, y(b.saved) - 1)} class="saved" />{/if}
          </g>
          {#if i % labelEvery === 0}<text x={i * bw + bw / 2} y={H - 4} class="lbl">{b.label}</text>{/if}
        {/each}
      </svg>
      <div class="legend"><span><i class="used"></i>Used</span><span><i class="onb"></i>In Coding mode</span><span><i class="saved"></i>Saved (estimate)</span></div>
    {:else}<small class="none">No readings yet. The chart fills in as the plug is read.</small>{/if}
    <small class="muted note">{#if h.baselineSource === 'set'}Saving = the hours Coding mode was on × the {Math.round(h.baselineWatts)} W you set, minus what the plug measured.
      {:else if h.baselineSource === 'measured'}Saving = the hours Coding mode was on × {Math.round(h.baselineWatts)} W (what this PC drew left alone without Coding mode, {Math.round(h.idleHours)} h measured), minus what the plug measured.
      {:else}The saving appears after about 30 minutes of the PC left alone with Coding mode off, or set “Without Coding mode” below.{/if}</small>
  </div>
{/if}

<style>
  .sav { display: grid; gap: var(--s-sm); width: 100%; margin-top: var(--s-sm); }
  .tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(120px, 1fr)); gap: var(--s-sm); }
  .tiles > div { display: grid; gap: 2px; padding: var(--s-sm) var(--s-md); border: 1px solid var(--line); border-radius: var(--r-button); background: var(--raised); }
  .tiles small { color: var(--muted); font-size: 11px; }
  .tiles b { font-size: 18px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .tiles b.ok { color: var(--live); }
  .head { display: flex; align-items: center; justify-content: space-between; }
  .seg { display: inline-flex; border: 1px solid var(--line); border-radius: var(--r-chip); padding: 2px; }
  .seg button { font: inherit; font-size: 11px; color: var(--muted); padding: 2px 10px; border-radius: var(--r-chip); background: none; border: 0; cursor: pointer; }
  .seg button.on { background: var(--raised-hover); color: var(--text); }
  svg { width: 100%; height: auto; display: block; }
  .axis { stroke: var(--line); stroke-width: 1; vector-effect: non-scaling-stroke; }
  .hit { fill: transparent; }
  g:hover .hit { fill: color-mix(in srgb, var(--text) 5%, transparent); }
  .used { fill: var(--offline); }
  .onb { fill: color-mix(in srgb, var(--live) 70%, var(--offline)); }
  .saved { fill: color-mix(in srgb, var(--live) 18%, transparent); stroke: var(--live); stroke-dasharray: 3 2; stroke-width: 1; vector-effect: non-scaling-stroke; }
  .lbl { fill: var(--faint); font-size: 10px; text-anchor: middle; }
  .legend { display: flex; gap: var(--s-md); flex-wrap: wrap; font-size: 11px; color: var(--muted); }
  .legend i { display: inline-block; width: 10px; height: 10px; border-radius: 2px; margin-right: 4px; vertical-align: -1px; }
  .legend i.used { background: var(--offline); }
  .legend i.onb { background: color-mix(in srgb, var(--live) 70%, var(--offline)); }
  .legend i.saved { background: color-mix(in srgb, var(--live) 18%, transparent); border: 1px dashed var(--live); }
  .note { font-size: 11px; }
  .none { color: var(--muted); }
  .warn { color: var(--warn); }
</style>
