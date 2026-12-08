<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<!-- The island's design picker (docs/SYNC.md 2f): twenty previews drawn from the agent's design data, "Show the
     time", and "Try it", which puts a sample card on this PC's island. Lives in Settings → Island → Look. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '../lib/api';
  import { PREVIEW_H, PREVIEW_W, designPatch, designsOf, pickerKey, preview, shapePath, type DesignList, type IslandDesign } from '../lib/designs';
  import { toast } from '../lib/ui.svelte';
  import type { Island } from '../lib/types';

  let { isl, mac, set }: { isl: Island; mac: boolean; set: (patch: Record<string, unknown>, msg?: string) => void } = $props();

  let list = $state<DesignList | null>(null);
  let failed = $state(false);
  let trying = $state(false);
  let dark = $state(true);
  let grid = $state<HTMLElement>();
  let cols = $state(4);

  onMount(() => {
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const sync = () => (dark = document.documentElement.dataset.theme ? document.documentElement.dataset.theme === 'dark' : mq.matches);
    sync();
    mq.addEventListener('change', sync);
    api('/api/island/designs').then((r) => (list = designsOf(r)), () => (failed = true));
    return () => mq.removeEventListener('change', sync);
  });

  $effect(() => { // the grid's columns, for the arrow keys
    if (!grid) return;
    const g = grid;
    const ro = new ResizeObserver(() => {
      const kids = [...g.children] as HTMLElement[];
      cols = Math.max(1, kids.filter((k) => k.offsetTop === kids[0]?.offsetTop).length);
    });
    ro.observe(g);
    return () => ro.disconnect();
  });

  const cur = $derived(list?.designs.find((d) => d.id === isl.design) ?? list?.designs.find((d) => d.id === list?.current));

  function pick(d: IslandDesign) {
    if (d.id !== isl.design) set(designPatch(d), `Island design: ${d.name}`);
  }

  function onkey(e: KeyboardEvent, i: number) {
    const n = list?.designs.length ?? 0;
    const j = pickerKey(e.key, i, n, cols);
    if (j < 0) return;
    e.preventDefault();
    const d = list!.designs[j];
    pick(d);
    (grid?.children[j] as HTMLElement | undefined)?.focus();
  }

  async function tryIt() {
    trying = true;
    try {
      await api('/api/island/try', { method: 'POST' });
      toast('A sample card is on your island');
    } catch (e) {
      toast((e as Error).message === 'the island is off' ? 'Turn on the island to try a design.' : (e as Error).message, { error: true });
    } finally {
      trying = false;
    }
  }
</script>

<div class="row col" id="s-i-design">
  <span class="grow">Design<small>{cur ? cur.desc : 'How the island looks, tucked away and open.'}</small>
    {#if mac}<small>On a notch, the island stays the notch’s black; the design sets its corners, width and colour on other displays.</small>{/if}</span>
  {#if failed}
    <small class="note">Update Orbit on this PC to pick a design.</small>
  {:else if !list}
    <small class="note">Loading designs…</small>
  {:else}
    <div class="grid" role="radiogroup" aria-label="Island design" bind:this={grid}>
      {#each list.designs as d, i (d.id)}
        {@const p = preview(d, dark, mac)}
        {@const on = d.id === (cur?.id ?? '')}
        <button type="button" role="radio" class="tile" aria-checked={on} tabindex={on || (!cur && i === 0) ? 0 : -1}
          aria-label={`${d.name}: ${d.desc}`} title={d.desc} onclick={() => pick(d)} onkeydown={(e) => onkey(e, i)}>
          <svg viewBox="0 0 {PREVIEW_W} {PREVIEW_H}" width={PREVIEW_W} height={PREVIEW_H} aria-hidden="true" class:light={!dark}>
            <rect x="0" y="0" width={PREVIEW_W} height={PREVIEW_H} rx="8" class="desk" />
            <path d={shapePath(p.bar)} fill={p.bar.fill} />
            {#if p.card.glow}<path d={shapePath(p.card)} fill="none" stroke={p.card.glow} stroke-width="4" opacity="0.35" filter="blur(2px)" />{/if}
            <path d={shapePath(p.card)} fill={p.card.fill} fill-opacity={p.card.opacity} stroke={p.card.stroke || 'none'} stroke-width={p.card.strokeW} />
            {#if p.band}<rect x={p.band.x} y={p.band.y} width={p.band.w} height={p.band.h} fill={p.band.fill} />{/if}
            <rect x={p.card.x + 8} y={p.card.y + 8} width="10" height="10" rx="3" fill="#f59e0b" />
            <rect x={p.card.x + 22} y={p.card.y + 9} width={p.card.w * 0.42} height="3" rx="1.5" fill={p.text} />
            <rect x={p.card.x + 22} y={p.card.y + 15} width={p.card.w * 0.28} height="2.5" rx="1.25" fill={p.sub} />
          </svg>
          <span class="name">{d.name}</span>
        </button>
      {/each}
    </div>
  {/if}
</div>
<div class="row"><span class="grow">Show the time<small>{#if mac}The clock shows beside the notch (a small pill on other displays). Off: nothing until the island opens.{:else}The tucked-away bar shows the clock. Off: only the small bar.{/if}</small></span>
  <button type="button" class="switch" role="switch" aria-checked={isl.showTime} aria-label="Show the time" onclick={() => set({ showTime: !isl.showTime }, isl.showTime ? 'Time off the island' : 'Time on the island')}></button></div>
<div class="row"><span class="grow">Show the date<small>{#if !isl.showTime}Turn on “Show the time” first.{:else if mac}The date shows on the other side of the notch (before the time on other displays).{:else}The date shows before the time, as your PC writes it.{/if}</small></span>
  <button type="button" class="switch" role="switch" aria-checked={isl.showDate} aria-label="Show the date" disabled={!isl.showTime} onclick={() => set({ showDate: !isl.showDate }, isl.showDate ? 'Date off the island' : 'Date on the island')}></button></div>
<div class="row"><span class="grow">Try it<small>Shows a sample card on this PC’s island for a few seconds.</small></span>
  <button type="button" class="btn sm press" disabled={trying || !isl.media} onclick={tryIt}>Try it</button></div>

<style>
  .col { flex-wrap: wrap; }
  .switch:disabled { opacity: .5; cursor: default; }
  .note { color: var(--muted); width: 100%; }
  .grid { width: 100%; display: grid; grid-template-columns: repeat(auto-fill, minmax(132px, 1fr)); gap: 8px; margin-top: 8px; }
  .tile { display: flex; flex-direction: column; align-items: stretch; gap: 4px; padding: 6px; border-radius: 12px; border: 1px solid var(--line); background: var(--bg); min-width: 0; }
  .tile:hover { background: var(--raised-hover); }
  .tile[aria-checked='true'] { border-color: var(--accent); box-shadow: 0 0 0 1px var(--accent); }
  .tile:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .tile svg { width: 100%; height: auto; display: block; }
  .desk { fill: #1e293b; }
  .light .desk { fill: #cbd5e1; }
  .name { font-size: 12px; font-weight: 500; color: var(--text); text-align: center; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
