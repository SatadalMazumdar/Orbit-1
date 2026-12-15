<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // This PC's volume: mute and a real slider (a native range input, so keys and screen readers work), as
  // VolumeSlider.svelte does it: it moves at once, sends at most every 200 ms while dragged and the last value on
  // release. Only where the agent can set the volume.
  import Icon from '../Icon.svelte';
  import { acts } from '../../lib/devices';
  import { byId, run, selfId } from '../../lib/store.svelte';

  const d = $derived(byId(selfId()));
  const can = $derived(!!d?.volume && acts(d).includes('volume_set'));
  let drag = $state<number | null>(null), sent = 0, t = 0;
  const level = $derived(drag ?? Math.max(0, Math.min(100, Math.round(d?.volume?.level ?? 0))));
  const muted = $derived(!!d?.volume?.muted);

  function input(e: Event) {
    if (!d) return;
    const self = d;
    drag = Number((e.currentTarget as HTMLInputElement).value);
    clearTimeout(t);
    const go = () => { sent = Date.now(); run(self, 'volume_set', { value: drag }, { quiet: true }); };
    if (Date.now() - sent > 200) go(); else t = window.setTimeout(go, 200);
  }
  function change(e: Event) {
    if (!d) return;
    clearTimeout(t);
    run(d, 'volume_set', { value: Number((e.currentTarget as HTMLInputElement).value) }, { quiet: true });
    setTimeout(() => (drag = null), 50);
  }
</script>

{#if d && can}
  <div class="vol" class:muted>
    <button type="button" class="m press" aria-pressed={muted} onclick={() => run(d, muted ? 'mute_off' : 'mute_on', {}, { quiet: true })}
      aria-label={muted ? 'Unmute this PC' : 'Mute this PC'}><Icon name={muted ? 'mute' : level < 40 ? 'volume_down' : 'volume_up'} /></button>
    <input type="range" min="0" max="100" step="1" value={level} oninput={input} onchange={change} style:--v={`${level}%`}
      aria-label="Volume of this PC" aria-valuetext={`${level}%${muted ? ', muted' : ''}`} />
    <span class="vv">{level}</span>
  </div>
{/if}

<style>
  .vol { display: flex; align-items: center; gap: 0.5em; flex: none; height: 3.3em; padding: 0 1.1em 0 0.4em; border-radius: 1.65em; background: var(--tile); box-shadow: var(--edge); }
  .m { display: grid; place-items: center; flex: none; width: 2.5em; height: 2.5em; border-radius: 50%; }
  .muted .m { background: var(--wash); color: var(--muted); }
  input { flex: 1; min-width: 0; appearance: none; -webkit-appearance: none; height: 2.5em; background: transparent; cursor: pointer; }
  input::-webkit-slider-runnable-track { height: 0.4em; border-radius: 1em; background: linear-gradient(90deg, var(--text) var(--v), var(--wash) var(--v)); }
  input::-webkit-slider-thumb {
    appearance: none; -webkit-appearance: none; width: 1.3em; height: 1.3em; margin-top: -0.45em; border-radius: 50%; background: var(--text); border: 0;
    box-shadow: 0 0.15em 0.5em #0006; transition: transform var(--dur-bouncy) var(--ease-bouncy);
  }
  input:active::-webkit-slider-thumb { transform: scale(1.2); }
  input:focus-visible { outline: none; }
  input:focus-visible::-webkit-slider-thumb { outline: 2px solid var(--live); outline-offset: 2px; }
  .muted input::-webkit-slider-runnable-track { background: linear-gradient(90deg, var(--faint) var(--v), var(--wash) var(--v)); }
  .muted input::-webkit-slider-thumb { background: var(--faint); }
  .vv { width: 2em; text-align: right; font-size: 0.9em; color: var(--muted); font-variant-numeric: tabular-nums; }
</style>
