<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The edge light (PROTOCOL 55.4): a glow along the display's four edges in the alert level's colour, with the
  // level's own rhythm (lib/controlalert.ts EDGE_FRAMES), so the level can be told from the corner of an eye without
  // reading. A pulse plays those frames once through the Web Animations API (opacity only: the compositor runs it, no
  // script runs meanwhile); "steady" is a dim light that stays; "throb" is urgent's, looped until it is seen or over.
  // Reduced motion (the system's or Orbit's own setting): every pulse is one soft fade and urgent a steady light.
  // dim: film mode and Do Not Disturb make it dimmer. Nothing here takes a touch.
  import { CALM_MS, LEVEL_COLORS, STEADY, edgeFrames, type Edge } from '../../lib/controlalert';
  import type { EdgeSize } from '../../lib/controllayout';
  import { reduced } from '../../lib/ui.svelte';

  let { edge, dim = 1, size = 'medium', light = false }: { edge: Edge | null; dim?: number; size?: EdgeSize; light?: boolean } = $props();
  let el = $state<HTMLElement>();
  let level = $state<Edge['level']>('done'); // kept while it fades out (set by the effect below)
  let anim: Animation | null = null;

  const run = $derived(edge ? `${edge.key}|${edge.n}|${edge.mode}` : '');
  $effect(() => {
    void run;
    const e = edge, node = el;
    if (!node) return;
    if (e) level = e.level;
    anim?.cancel();
    anim = null;
    const calm = reduced();
    if (!e) return;
    if (e.mode === 'steady' || (e.mode === 'throb' && calm)) return; // CSS holds a still light
    const f = edgeFrames(e.level, calm);
    anim = node.animate(f.frames, { duration: f.ms, iterations: f.loop ? Infinity : 1, fill: 'none' });
  });
  const color = $derived(LEVEL_COLORS[level][light ? 'light' : 'dark']);
</script>

<div class="edge {size}" bind:this={el} data-fit="skip" data-mode={edge?.mode ?? 'off'} aria-hidden="true" style:--lc={color} style:--dim={dim} style:--steady={STEADY} style:--calm={`${CALM_MS}ms`}>
  <i class="glow"></i>
</div>

<style>
  /* the light is drawn once; only the element's opacity moves */
  .edge { position: fixed; inset: 0; z-index: 20; pointer-events: none; opacity: 0; transition: opacity var(--calm) ease; }
  .glow {
    position: absolute; inset: 0; --w: 1.4em;
    box-shadow: inset 0 0 0 calc(var(--w) * 0.12) color-mix(in srgb, var(--lc) 85%, transparent),
      inset 0 0 calc(var(--w) * 1.1) calc(var(--w) * 0.25) color-mix(in srgb, var(--lc) 70%, transparent),
      inset 0 0 calc(var(--w) * 3.2) calc(var(--w) * 0.5) color-mix(in srgb, var(--lc) 32%, transparent);
    opacity: var(--dim);
  }
  .thin .glow { --w: 0.8em; }
  .wide .glow { --w: 2.2em; }
  .edge[data-mode='steady'] { opacity: var(--steady); }
  /* urgent with reduced motion: a still, brighter light */
  .edge[data-mode='throb'] { opacity: 0.7; }
</style>
