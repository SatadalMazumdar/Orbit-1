<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // A light's controls in Settings → Home → Devices (PROTOCOL 54.11). Many bulbs have white LEDs and colour LEDs, and
  // two modes: a light with both gets a White / Colour switch. White shows brightness and warmth (when it has one);
  // Colour shows the colour and brightness. A white-only light never shows a colour, a colour-only one never warmth.
  // What shows comes from lib/home.ts lightView; what each control sends from modeCommand and the rest.
  import {
    brightnessCommand, colourCommand, lightView, modeCommand, swatchHex, warmthCommand, type Command, type HomeDevice, type LightMode,
  } from '../lib/home';

  let { d, oncontrol }: { d: HomeDevice; oncontrol: (d: HomeDevice, c: Command) => void } = $props();
  const s = $derived(d.state);
  const v = $derived(lightView(d));
  const MODES: [LightMode, string][] = [['white', 'White'], ['colour', 'Colour']];
</script>

{#if v && s}
  <div class="full ctl">
    {#if v.modes}
      <div class="mrow">
        <small>Mode</small>
        <div class="seg" role="group" aria-label={`${d.name} light mode`}>
          {#each MODES as [m, label] (m)}
            <button type="button" aria-pressed={v.mode === m} onclick={() => { if (v.mode !== m) oncontrol(d, modeCommand(m)); }}>
              <span class="dot {m}" aria-hidden="true"></span>{label}</button>
          {/each}
        </div>
      </div>
    {/if}
    {#if v.colour}
      <label><small>Colour</small><input type="color" value={swatchHex(s.color)} aria-label={`${d.name} colour`}
        onchange={(e) => { const c = colourCommand(e.currentTarget.value, d); if (c) oncontrol(d, c); }} /></label>
    {/if}
    {#if v.brightness}
      <label><small>Brightness</small><input type="range" min="1" max="100" value={s.brightness ?? 100} aria-label={`${d.name} brightness`}
        onchange={(e) => oncontrol(d, brightnessCommand(Number(e.currentTarget.value)))} /><small class="u">{typeof s.brightness === 'number' ? `${Math.round(s.brightness)}%` : ''}</small></label>
    {/if}
    {#if v.warmth}
      <label><small>Warm</small><input class="warmth" type="range" min="0" max="100" value={s.temp ?? 50} aria-label={`${d.name} warmth, warm to cool`}
        onchange={(e) => oncontrol(d, warmthCommand(Number(e.currentTarget.value)))} /><small>Cool</small></label>
    {/if}
  </div>
{/if}

<style>
  .full { flex: 1 1 100%; padding-left: 32px; }
  .ctl { display: grid; gap: 4px; }
  .mrow, .ctl label { display: flex; align-items: center; gap: 8px; font-size: 13px; color: var(--muted); }
  .mrow { margin-bottom: 2px; }
  .ctl small { min-width: 60px; }
  .ctl small.u, .ctl label small:last-child:not(:first-child) { min-width: 36px; }
  .ctl input[type='range'] { flex: 1; max-width: 280px; }
  .ctl input[type='color'] { width: 40px; height: 28px; padding: 0; border: none; background: none; cursor: pointer; }
  .dot { width: 10px; height: 10px; border-radius: 50%; border: 1px solid color-mix(in srgb, var(--text) 25%, transparent); flex: none; }
  .dot.white { background: linear-gradient(90deg, #ffc27a, #fff6ea, #cfe0ff); }
  .dot.colour { background: conic-gradient(#ff4d4d, #ffd84d, #5dff6e, #4dd8ff, #6b5bff, #ff4dd2, #ff4d4d); }
  /* warmth: drawn from warm (amber) to cool (blue-white) */
  .warmth { appearance: none; height: 22px; background: none; cursor: pointer; }
  .warmth::-webkit-slider-runnable-track { height: 6px; border-radius: 3px; background: linear-gradient(90deg, #ffa53d, #ffd9a6 35%, #fff7ef 55%, #dfe9ff 78%, #a9c6ff); }
  .warmth::-moz-range-track { height: 6px; border-radius: 3px; background: linear-gradient(90deg, #ffa53d, #ffd9a6 35%, #fff7ef 55%, #dfe9ff 78%, #a9c6ff); }
  .warmth::-webkit-slider-thumb { appearance: none; width: 16px; height: 16px; margin-top: -5px; border-radius: 50%; background: #fff; border: 1px solid #0005; box-shadow: 0 1px 3px #0006; }
  .warmth::-moz-range-thumb { width: 16px; height: 16px; border-radius: 50%; background: #fff; border: 1px solid #0005; box-shadow: 0 1px 3px #0006; }
  .warmth:focus-visible { outline: 2px solid var(--live); outline-offset: 2px; border-radius: 4px; }
</style>
