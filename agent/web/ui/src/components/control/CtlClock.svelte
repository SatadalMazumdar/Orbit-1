<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The control screen's clock in one of its faces (lib/controllayout.ts CLOCK_STYLES): digital, thin, mono, a
  // dot-matrix display drawn as dots, or flip cards. It is always as large as its box lets it be and never larger
  // than `max` (em of the screen's unit): its width at a known size is measured once whenever what it shows changes
  // length (the digits are tabular, so the seconds ticking never move it) and whenever its box changes size, and the
  // size follows from that, so "10:45:09 PM" fits where "9:45" did (the seconds clock used to run out of its
  // column). It never wraps and is never cut. tall: the box's height limits it too (the resting clock).
  import { onMount } from 'svelte';
  import { dotGlyph } from '../../lib/controlclock';
  import type { ClockFace } from '../../lib/controllayout';

  let { time, period = '', face = 'digital', max = 5.2, tall = false, center = false }: {
    time: string; period?: string; face?: ClockFace; max?: number; tall?: boolean; center?: boolean;
  } = $props();

  const REF = 100; // px: the size it is measured at
  let box = $state<HTMLElement>(), inner = $state<HTMLElement>();
  let size = $state(0); // px; 0 until measured (hidden meanwhile, so it never shows cut)
  let natural = { w: 0, h: 0, key: '' };

  function measure() {
    if (!box || !inner) return;
    const key = `${time.length}|${period}|${face}`;
    if (natural.key !== key) {
      const was = inner.style.fontSize;
      inner.style.fontSize = `${REF}px`;
      natural = { w: inner.scrollWidth, h: inner.offsetHeight, key };
      inner.style.fontSize = was;
    }
    const unit = parseFloat(getComputedStyle(box).fontSize) || 16;
    const cs = getComputedStyle(box);
    const bw = box.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight);
    const bh = box.clientHeight - parseFloat(cs.paddingTop) - parseFloat(cs.paddingBottom);
    let s = max * unit;
    if (natural.w > 0 && bw > 0) s = Math.min(s, (REF * bw) / natural.w);
    if (tall && natural.h > 0 && bh > 0) s = Math.min(s, (REF * bh) / natural.h);
    size = Math.max(4, Math.floor(s * 0.995)); // a hair under: rounding never pushes the last digit out
  }
  onMount(() => {
    const ro = new ResizeObserver(() => measure());
    if (box) ro.observe(box);
    measure();
    // the web font arriving changes the widths
    document.fonts?.ready.then(() => { natural.key = ''; measure(); }).catch(() => {});
    return () => ro.disconnect();
  });
  // a new length (9:59 → 10:00, seconds on or off, another face): measure again
  $effect(() => { void time.length; void period; void face; measure(); });

  const chars = $derived([...time]);
</script>

<div class="ck" class:tall class:center bind:this={box} aria-hidden="true">
  <span class="fit {face}" class:ready={size > 0} bind:this={inner} style:font-size={size ? `${size}px` : undefined}>
    {#if face === 'dots'}
      <span class="digits">
        {#each chars as c, i (i)}
          {@const g = dotGlyph(c)}
          <svg class="dm" class:colon={g.w === 1} viewBox={`0 0 ${g.w * 10} 70`} aria-hidden="true">
            {#each g.dots as [x, y] (`${x}.${y}`)}<circle cx={x * 10 + 5} cy={y * 10 + 5} r="3.9" />{/each}
          </svg>
        {/each}
      </span>
    {:else if face === 'flip'}
      <span class="digits">
        {#each chars as c, i (i)}
          {#if /\d/.test(c)}<span class="card">{c}</span>{:else}<span class="sep">{c}</span>{/if}
        {/each}
      </span>
    {:else}
      <span class="digits">{time}</span>
    {/if}
    {#if period}<i>{period}</i>{/if}
  </span>
</div>

<style>
  .ck { display: flex; align-items: flex-end; min-width: 0; width: 100%; container-type: inline-size; }
  .ck.center { justify-content: center; }
  .ck.tall { height: 100%; align-items: center; }
  .fit {
    display: inline-flex; align-items: baseline; white-space: nowrap; line-height: 0.92; visibility: hidden;
    font-variant-numeric: tabular-nums; font-feature-settings: 'tnum';
  }
  .fit.ready { visibility: visible; }
  .digits { display: inline-flex; align-items: baseline; }
  i { font-size: 0.28em; font-style: normal; font-weight: 500; letter-spacing: 0.02em; color: var(--muted); margin-left: 0.35em; }

  .digital .digits { font-weight: 500; letter-spacing: -0.045em; padding-right: 0.045em; }
  .thin .digits { font-weight: 250; letter-spacing: -0.05em; padding-right: 0.05em; }
  .mono .digits { font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace; font-weight: 400; letter-spacing: -0.02em; }
  .mono i { font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace; }

  /* dot matrix: 5 × 7 dots a digit, the colon one dot wide; lit dots in the text colour, the grid faintly behind */
  .dots .digits { gap: 0.09em; align-items: center; }
  .dm { height: 0.9em; width: auto; fill: var(--text); }
  .dm.colon { margin: 0 -0.02em; }
  .dots i { align-self: flex-end; }

  /* flip: each digit on its own card split across the middle */
  .flip .digits { gap: 0.06em; align-items: center; font-weight: 600; letter-spacing: 0; }
  .card {
    position: relative; display: inline-grid; place-items: center; min-width: 0.78em; padding: 0.06em 0.04em 0.04em; border-radius: 0.1em;
    background: linear-gradient(color-mix(in srgb, var(--text) 9%, var(--surface)) 50%, color-mix(in srgb, var(--text) 5%, var(--surface)) 50%);
    box-shadow: inset 0 0 0 0.01em color-mix(in srgb, var(--text) 10%, transparent);
  }
  .card::after { content: ''; position: absolute; left: 0; right: 0; top: 50%; height: 0.018em; min-height: 1px; background: var(--bg); }
  .sep { padding: 0 0.02em; color: var(--muted); }
  .flip i { align-self: flex-end; }
</style>
