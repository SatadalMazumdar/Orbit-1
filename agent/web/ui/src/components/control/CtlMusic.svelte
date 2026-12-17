<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The control screen's music mode (PROTOCOL 58.5): while music plays it takes the screen, in the mood's theme
  // (lib/music.ts MOOD_THEMES, cross-faded), with the roles this screen has (server: music.Roles; the desktop clock
  // takes the others): captions (the current line featured, big and revealed word by word on the beat, or plain, a
  // subtitle; the line before it dimmed), the visualizer (a canvas of 32 bars, bass in the middle, drawn on the
  // animation frame from the stream's latest frame) and now playing (art, title, artist, the mood). A tap gives the
  // controls back until the screen rests again.
  import { onMount } from 'svelte';
  import { MOOD_NAMES, SOURCE_NAMES, bars, currentLines, featuredSize, moodTheme, moodVars, noteSeen, revealed, shows, type Mood } from '../../lib/music';
  import { frame, music } from '../../lib/music.svelte';
  import { safeArt } from '../../lib/core';

  let { reduced = false, onaway }: { reduced?: boolean; onaway?: () => void } = $props();

  const st = $derived(music.state);
  const roles = $derived(shows(st.control));
  const theme = $derived(moodTheme(st.mood));
  const vars = $derived(moodVars(st.mood));
  const art = $derived(safeArt(st.art || ''));
  const seen = new Map<number, number>();
  let t = $state(performance.now());
  $effect(() => noteSeen(seen, st.lines, performance.now()));
  const lines = $derived(currentLines(st.lines));
  const shown = $derived(lines.cur ? revealed(lines.cur, seen, t) : []);
  const pending = $derived(!!lines.cur && shown.length < lines.cur.words.length);

  let root: HTMLElement | undefined = $state(), canvas: HTMLCanvasElement | undefined = $state();
  onMount(() => {
    let raf = 0, w = 0, h = 0;
    const ro = new ResizeObserver(() => {
      if (!canvas) return;
      const r = canvas.getBoundingClientRect(), dpr = Math.min(2, devicePixelRatio || 1);
      w = canvas.width = Math.round(r.width * dpr);
      h = canvas.height = Math.round(r.height * dpr);
    });
    if (canvas) ro.observe(canvas);
    const draw = () => {
      raf = requestAnimationFrame(draw);
      const now = performance.now();
      if (pending) t = now; // the reveal moves only while words wait
      const f = now - frame.at < 500 ? frame.last : null;
      root?.style.setProperty('--pulse', reduced ? '0' : String(f?.p || 0));
      const ctx = canvas?.getContext('2d');
      if (!ctx || !w || !h) return;
      ctx.clearRect(0, 0, w, h);
      const v = bars(f, theme.bounce), n = v.length, slot = w / n, bw = Math.max(2, slot * 0.62), rad = Math.min(bw / 2, 10);
      const g = ctx.createLinearGradient(0, h, 0, 0);
      g.addColorStop(0, theme.a);
      g.addColorStop(1, theme.b);
      ctx.fillStyle = g;
      for (let i = 0; i < n; i++) {
        const bh = Math.max(rad * 2, v[i] * h * 0.96), x = i * slot + (slot - bw) / 2, y = h - bh;
        ctx.globalAlpha = 0.35 + 0.65 * v[i];
        ctx.beginPath();
        ctx.roundRect(x, y, bw, bh, [rad, rad, 2, 2]);
        ctx.fill();
      }
      ctx.globalAlpha = 1;
    };
    raf = requestAnimationFrame(draw);
    return () => { cancelAnimationFrame(raf); ro.disconnect(); };
  });
  const fresh = (id: number) => { const at = seen.get(id); return at !== undefined && t - at < 900; };
</script>

<div class="music m-{theme.motion}" class:reduced bind:this={root} role="presentation" onpointerup={() => onaway?.()}
  style:--m-bg={vars['--m-bg']} style:--m-panel={vars['--m-panel']} style:--m-text={vars['--m-text']} style:--m-muted={vars['--m-muted']}
  style:--m-a={vars['--m-a']} style:--m-b={vars['--m-b']} style:--m-weight={vars['--m-weight']} style:--bounce={theme.bounce}
  class:only-caps={roles.captions && !roles.visualizer && !roles.nowplaying} class:only-bars={roles.visualizer && !roles.captions && !roles.nowplaying}
  class:only-np={roles.nowplaying && !roles.captions && !roles.visualizer}>
  {#if art}<img class="wash" src={art} alt="" draggable="false" />{/if}
  {#if roles.nowplaying}
    <header class="np">
      {#if art}<img class="art" src={art} alt="" draggable="false" />{/if}
      <div class="np-t">
        <b>{st.title || 'Music'}</b>
        {#if st.artist}<span>{st.artist}</span>{/if}
        {#if st.mood}<i class="mood">{MOOD_NAMES[st.mood as Mood] || st.mood}{st.tempo ? ` · ${Math.round(st.tempo)} BPM` : ''}</i>{/if}
      </div>
    </header>
  {/if}
  {#if roles.captions}
    <section class="caps" aria-live="polite">
      {#if lines.prev}<p class="prev">{lines.prev.words.map((w) => w.t).join(' ')}</p>{/if}
      {#if lines.cur}
        {#if lines.cur.featured}
          <p class="feat" style:font-size={`${featuredSize(lines.cur.words.length)}em`}>
            {#each shown as w (w.id)}<span class="w" class:pop={fresh(w.id) && !reduced}>{w.t}</span>{' '}{/each}
          </p>
        {:else}
          <p class="plain">{lines.cur.words.map((w) => w.t).join(' ')}</p>
        {/if}
      {:else}
        <p class="none">♪</p>
      {/if}
      {#if st.approx}<small class="tag">≈ {SOURCE_NAMES.orbit}</small>{/if}
    </section>
  {/if}
  {#if roles.visualizer}<canvas class="viz" bind:this={canvas} aria-hidden="true"></canvas>{/if}
</div>

<style>
  .music {
    position: absolute; inset: 0; z-index: 30; display: grid; grid-template-rows: auto 1fr auto; gap: 2em; padding: 3em 4em;
    background: var(--m-bg); color: var(--m-text); overflow: hidden;
    transition: background-color 1.5s ease, color 1.5s ease;
  }
  .wash { position: absolute; inset: -20%; width: 140%; height: 140%; object-fit: cover; filter: blur(80px) saturate(1.4); opacity: 0.22; pointer-events: none; }
  .np { position: relative; display: flex; align-items: center; gap: 1.4em; min-width: 0; }
  .art { width: 6em; height: 6em; border-radius: 1em; object-fit: cover; box-shadow: 0 1em 3em color-mix(in srgb, #000 60%, transparent); }
  .np-t { display: grid; gap: 0.2em; min-width: 0; }
  .np-t b { font-size: 2.2em; font-weight: 650; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .np-t span { font-size: 1.4em; color: var(--m-a); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; transition: color 1.5s ease; }
  .mood { font-style: normal; font-size: 1em; color: var(--m-muted); letter-spacing: 0.04em; text-transform: uppercase; }
  .caps { position: relative; display: flex; flex-direction: column; justify-content: center; align-items: center; text-align: center; gap: 0.6em; min-height: 0; }
  .prev { margin: 0; font-size: 1.8em; color: color-mix(in srgb, var(--m-muted) 80%, transparent); }
  .plain { margin: 0; font-size: 2.6em; line-height: 1.25; max-width: 30em; }
  .feat {
    margin: 0; line-height: 1.08; font-weight: var(--m-weight); letter-spacing: -0.02em; max-width: 14em;
    transform: translateY(calc(var(--pulse, 0) * var(--bounce) * -0.08em)) scale(calc(1 + var(--pulse, 0) * var(--bounce) * 0.02));
  }
  .feat .w { display: inline-block; }
  .feat .w:last-child { color: color-mix(in srgb, var(--m-text) 55%, var(--m-a)); }
  .pop { animation: pop 0.45s cubic-bezier(0.2, 0.9, 0.3, 1.3) both; }
  .m-drift .pop { animation: drift 0.9s ease-out both; }
  @keyframes pop { from { opacity: 0; transform: translateY(0.35em) scale(0.8); color: var(--m-b); } to { opacity: 1; transform: none; } }
  @keyframes drift { from { opacity: 0; transform: translateY(0.2em); filter: blur(6px); } to { opacity: 1; transform: none; filter: none; } }
  .none { margin: 0; font-size: 4em; color: var(--m-muted); opacity: 0.5; }
  .tag { position: absolute; right: 0; bottom: 0; color: var(--m-muted); font-size: 0.9em; }
  .viz { position: relative; width: 100%; height: 24vh; }
  .only-bars { grid-template-rows: 1fr; }
  .only-bars .viz { height: 70vh; align-self: center; }
  .only-caps { grid-template-rows: 1fr; }
  .only-np { grid-template-rows: 1fr; place-items: center; }
  .only-np .art { width: 18em; height: 18em; }
  .only-np .np { flex-direction: column; text-align: center; }
  .reduced .feat { transform: none; }
  @media (prefers-reduced-motion: reduce) { .pop, .m-drift .pop { animation: none; } .feat { transform: none; } }
</style>
