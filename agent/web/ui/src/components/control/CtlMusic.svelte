<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The control screen's music mode (PROTOCOL 58.5): while music plays it takes the screen, in the mood's theme
  // (lib/music.ts MOOD_THEMES, cross-faded), with the roles this screen has (server: music.Roles; the desktop clock
  // takes the others).
  //
  // Captions are a lyrics view: the current line large and bold, the two before it smaller and dimmed above, the
  // whole stack gliding up as a line comes (or the current one wraps). The current line's words rise in as they are
  // revealed: a featured line's by each word's delay (laid out from the start, only hidden, so nothing moves), a
  // plain line's as they arrive. A featured line is a little bigger, tinted toward the mood's accent with a soft glow,
  // and breathes with the beat. Before any caption: what plays, calmly (art, title, artist, the mood).
  //
  // The visualizer is a canvas of 32 bars (bass in the middle) drawn on the animation frame from the stream's latest
  // frame, faint along the bottom behind the lyrics (the lyrics sit above it). Reduced motion or Orbit power saver
  // (`reduced`): no word or line motion, no pulse, and the bars are drawn only where they are the screen's one role,
  // a few times a second. A tap gives the controls back until the screen rests again.
  import { onMount } from 'svelte';
  import { fade } from 'svelte/transition';
  import { MOOD_NAMES, SOURCE_NAMES, bars, easeBars, moodTheme, moodVars, noteSeen, recentLines, shows, visibleWords, type Mood } from '../../lib/music';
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
  const view = $derived(recentLines(st.lines));
  const cur = $derived(view.cur);
  const onIds = $derived(cur ? visibleWords(cur, seen, t, reduced) : new Set<number>());
  const pending = $derived(!!cur && onIds.size < cur.words.length);
  const shown = $derived(cur ? [...view.past, cur] : []);
  const onlyBars = $derived(roles.visualizer && !roles.captions && !roles.nowplaying);
  // the calm now-playing state: no caption yet, or now playing is all this screen shows
  const hero = $derived((roles.captions && !cur) || (roles.nowplaying && !roles.captions && !roles.visualizer));
  const drawBars = $derived(roles.visualizer && (!reduced || onlyBars));

  let stack: HTMLElement | undefined = $state(), canvas: HTMLCanvasElement | undefined = $state();

  // the glide: when the stack grows (a new line, or the current one wraps), it starts where it was and eases up
  $effect(() => {
    const el = stack;
    if (!el) return;
    let h = el.offsetHeight;
    const ro = new ResizeObserver(() => {
      const nh = el.offsetHeight, d = nh - h;
      h = nh;
      if (d > 1 && !reduced) el.animate([{ transform: `translateY(${d}px)` }, { transform: 'translateY(0)' }],
        { duration: theme.motion === 'drift' ? 900 : 650, easing: 'cubic-bezier(0.22, 1, 0.36, 1)', composite: 'add' });
    });
    ro.observe(el);
    return () => ro.disconnect();
  });

  // the canvas in device pixels, followed as it resizes
  let w = 0, h = 0;
  $effect(() => {
    const c = canvas;
    if (!c) return;
    const ro = new ResizeObserver(() => {
      const r = c.getBoundingClientRect(), dpr = Math.min(2, devicePixelRatio || 1);
      w = c.width = Math.round(r.width * dpr);
      h = c.height = Math.round(r.height * dpr);
    });
    ro.observe(c);
    return () => ro.disconnect();
  });

  onMount(() => {
    let raf = 0, last = 0, v: number[] = [];
    const draw = () => {
      raf = requestAnimationFrame(draw);
      const now = performance.now();
      if (pending) t = now; // the reveal moves only while words wait
      const f = now - frame.at < 500 ? frame.last : null;
      if (!reduced) stack?.style.setProperty('--pulse', String(f?.p || 0));
      const ctx = drawBars ? canvas?.getContext('2d') : null;
      if (!ctx || !w || !h) return;
      if (reduced && now - last < 250) return; // a still screen: a few updates a second
      last = now;
      v = reduced ? bars(f, 0) : easeBars(v, bars(f, theme.bounce));
      ctx.clearRect(0, 0, w, h);
      const n = v.length, slot = w / n, bw = Math.max(2, slot * 0.56), rad = Math.min(bw / 2, 8);
      const g = ctx.createLinearGradient(0, h, 0, 0);
      g.addColorStop(0, theme.a);
      g.addColorStop(1, theme.b);
      ctx.fillStyle = g;
      for (let i = 0; i < n; i++) {
        const bh = Math.max(rad * 2, v[i] * h * 0.94), x = i * slot + (slot - bw) / 2, y = h - bh;
        ctx.globalAlpha = 0.3 + 0.7 * v[i];
        ctx.beginPath();
        ctx.roundRect(x, y, bw, bh, [rad, rad, 2, 2]);
        ctx.fill();
      }
      ctx.globalAlpha = 1;
    };
    raf = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(raf);
  });
  const age = (i: number) => shown.length - 1 - i; // 0 the current line, 1 the one before, …
</script>

<div class="music m-{theme.motion}" class:reduced role="presentation" onpointerup={() => onaway?.()}
  style:--m-bg={vars['--m-bg']} style:--m-panel={vars['--m-panel']} style:--m-text={vars['--m-text']} style:--m-muted={vars['--m-muted']}
  style:--m-a={vars['--m-a']} style:--m-b={vars['--m-b']} style:--m-weight={vars['--m-weight']} style:--bounce={theme.bounce}
  class:only-bars={onlyBars} class:hero>
  {#if art}<img class="wash" src={art} alt="" draggable="false" />{/if}
  <div class="tint" aria-hidden="true"></div>
  {#if roles.visualizer}<canvas class="viz" class:off={!drawBars} bind:this={canvas} aria-hidden="true"></canvas>{/if}

  {#if hero}
    <section class="np-hero">
      {#if art}<img class="art" src={art} alt="" draggable="false" />{:else}<div class="art blank" aria-hidden="true">♪</div>{/if}
      <div class="np-t">
        <b>{st.title || 'Music'}</b>
        {#if st.artist}<span>{st.artist}</span>{/if}
        {#if st.mood}<i class="mood">{MOOD_NAMES[st.mood as Mood] || st.mood}{st.tempo ? ` · ${Math.round(st.tempo)} BPM` : ''}</i>{/if}
      </div>
      {#if roles.captions}<p class="wait">{st.source ? 'The words appear here as they’re sung' : 'Listening…'}</p>{/if}
    </section>
  {:else}
    {#if roles.nowplaying}
      <header class="np">
        {#if art}<img class="art" src={art} alt="" draggable="false" />{/if}
        <div class="np-t">
          <b>{st.title || 'Music'}</b>
          <span>{st.artist || ''}{#if st.mood}<i class="mood">{MOOD_NAMES[st.mood as Mood] || st.mood}</i>{/if}</span>
        </div>
      </header>
    {/if}
    {#if roles.captions && cur}
      <section class="lyrics" aria-live="polite">
        <div class="stack" bind:this={stack}>
          {#each shown as l, i (l.id)}
            <p class="line age{Math.min(age(i), 2)}" class:feat={l.featured} out:fade={{ duration: reduced ? 0 : 350 }}>
              {#each l.words as w, j (w.id)}<span class="w" class:on={l !== cur || onIds.has(w.id)} style:--k={l.featured ? j / Math.max(1, l.words.length - 1) : null}>{w.t}</span>{' '}{/each}
            </p>
          {/each}
        </div>
        {#if st.approx}<small class="tag">≈ {SOURCE_NAMES.orbit}</small>{/if}
      </section>
    {/if}
  {/if}
</div>

<style>
  .music {
    position: absolute; inset: 0; z-index: 30; display: grid; grid-template-rows: auto 1fr; padding: 3em 5em 0;
    background: var(--m-bg); color: var(--m-text); overflow: hidden; isolation: isolate;
    transition: background-color 1.5s ease, color 1.5s ease;
  }
  .wash { position: absolute; inset: -20%; width: 140%; height: 140%; object-fit: cover; filter: blur(90px) saturate(1.3); opacity: 0.2; pointer-events: none; z-index: -2; }
  /* the mood's light, low behind the text: a soft accent glow and a darkening toward the edges */
  .tint {
    position: absolute; inset: 0; z-index: -1; pointer-events: none;
    background:
      radial-gradient(70% 55% at 30% 62%, color-mix(in srgb, var(--m-a) 13%, transparent), transparent 70%),
      radial-gradient(120% 90% at 50% 40%, transparent 55%, color-mix(in srgb, #000 45%, transparent));
  }

  /* now playing, small, top left */
  .np { display: flex; align-items: center; gap: 1em; min-width: 0; opacity: 0.9; }
  .np .art { width: 3.6em; height: 3.6em; border-radius: 0.6em; object-fit: cover; box-shadow: 0 0.6em 1.6em color-mix(in srgb, #000 50%, transparent); }
  .np .np-t { display: grid; gap: 0.15em; min-width: 0; }
  .np b { font-size: 1.35em; font-weight: 650; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .np span { font-size: 1.05em; color: var(--m-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; display: flex; gap: 0.8em; align-items: baseline; }
  .mood { font-style: normal; font-size: 0.8em; color: var(--m-a); letter-spacing: 0.08em; text-transform: uppercase; opacity: 0.85; transition: color 1.5s ease; }

  /* the lyrics: a stack anchored above the bars, the current line at the bottom, older lines fading out at the top */
  .lyrics {
    position: relative; min-height: 0;
    -webkit-mask-image: linear-gradient(to bottom, transparent 0, #000 22%); mask-image: linear-gradient(to bottom, transparent 0, #000 22%);
  }
  .stack { position: absolute; left: 0; right: 0; bottom: 34vh; display: flex; flex-direction: column; gap: 0.22em; max-width: 15.5em; font-size: min(7vh, 4.6vw); }
  .line {
    margin: 0; font-size: 1em; line-height: 1.12; letter-spacing: -0.022em; font-weight: 750; text-wrap: balance;
    transform-origin: 0 50%; overflow-wrap: anywhere;
    transition: font-size 0.6s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.6s ease, color 0.6s ease, filter 0.6s ease;
  }
  .line.age1 { font-size: 0.6em; font-weight: 650; opacity: 0.4; }
  .line.age2 { font-size: 0.52em; font-weight: 600; opacity: 0.2; }
  /* featured: a size up, the mood's accent running through it, a soft glow, a breath on the beat */
  .line.age0.feat {
    font-size: 1.2em; font-weight: max(760, var(--m-weight)); letter-spacing: -0.03em;
    filter: drop-shadow(0 0 0.32em color-mix(in srgb, var(--m-a) 38%, transparent));
    transform: scale(calc(1 + var(--pulse, 0) * var(--bounce) * 0.025));
  }
  /* the accent runs across the words (--k: 0 the first word, 1 the last) */
  .line.feat .w { color: color-mix(in srgb, var(--m-a) calc(var(--k, 0) * 62%), var(--m-text)); transition: color 1.5s ease; }
  .line.feat:not(.age0) .w { color: color-mix(in srgb, var(--m-a) 18%, var(--m-text)); }

  .w { display: inline-block; opacity: 0; }
  .w.on { opacity: 1; animation: rise 0.45s cubic-bezier(0.22, 1, 0.36, 1) both; }
  .m-drift .w.on { animation-duration: 0.8s; }
  .m-bounce .feat .w.on, .m-pulse .feat .w.on { animation-timing-function: cubic-bezier(0.3, 1.4, 0.5, 1); }
  @keyframes rise { from { opacity: 0; transform: translateY(0.32em); filter: blur(0.06em); } to { opacity: 1; transform: none; filter: none; } }

  .tag { position: absolute; left: 0; bottom: 27vh; color: var(--m-muted); font-size: 0.9em; }

  /* the bars: faint, along the bottom, behind the words */
  .viz {
    position: absolute; left: 4em; right: 4em; bottom: 0; width: calc(100% - 8em); height: 22vh; z-index: -1; opacity: 0.32; pointer-events: none;
    -webkit-mask-image: linear-gradient(to top, #000 30%, transparent); mask-image: linear-gradient(to top, #000 30%, transparent);
  }
  .viz.off { display: none; }
  .only-bars .viz { top: 15vh; bottom: 15vh; height: auto; opacity: 0.9; -webkit-mask-image: none; mask-image: none; }

  /* the calm now-playing state */
  .hero { grid-template-rows: 1fr; padding-bottom: 6vh; }
  .np-hero { display: flex; flex-direction: column; align-items: center; justify-content: center; text-align: center; gap: 1.6em; min-width: 0; }
  .np-hero .art {
    width: min(16em, 34vh); height: min(16em, 34vh); border-radius: 1.1em; object-fit: cover;
    box-shadow: 0 1.6em 4em color-mix(in srgb, #000 55%, transparent), 0 0 0 1px color-mix(in srgb, var(--m-text) 8%, transparent);
    animation: breathe 6s ease-in-out infinite;
  }
  .np-hero .blank { display: grid; place-items: center; font-size: 5em; color: var(--m-a); background: linear-gradient(135deg, var(--m-panel), color-mix(in srgb, var(--m-a) 25%, var(--m-panel))); width: 3.2em; height: 3.2em; border-radius: 0.22em; }
  .np-hero .np-t { display: grid; gap: 0.35em; min-width: 0; max-width: 100%; }
  .np-hero b { font-size: 2.6em; font-weight: 700; letter-spacing: -0.02em; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .np-hero span { font-size: 1.5em; color: var(--m-a); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; transition: color 1.5s ease; }
  .np-hero .mood { color: var(--m-muted); font-size: 0.95em; margin-top: 0.4em; }
  .wait { margin: 0; color: var(--m-muted); font-size: 1.05em; opacity: 0.7; }
  @keyframes breathe { 50% { transform: scale(1.015); } }

  /* less motion: everything still */
  .reduced .w.on, .reduced .np-hero .art { animation: none; }
  .reduced .line { transition: none; }
  .reduced .line.age0.feat { transform: none; }
  @media (prefers-reduced-motion: reduce) {
    .w.on, .np-hero .art { animation: none; }
    .line { transition: none; }
    .line.age0.feat { transform: none; }
  }
</style>
