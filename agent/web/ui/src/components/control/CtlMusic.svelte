<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The control screen's music mode (PROTOCOL 58.5): while music plays it takes the screen, in the mood's theme
  // (lib/music.ts MOOD_THEMES, cross-faded), with the roles this screen has (server: music.Roles; the desktop clock
  // takes the others).
  //
  // Both roles: what plays across the top (the cover large, breathing with the beat, the title, the artist, the mood
  // and tempo), and under it a large equalizer: 32 bars (bass in the middle) in the mood's colours, each with a cap
  // that falls slowly after a peak, reflected faintly on the floor. Behind it all the cover's colours, blurred, and
  // two soft lights in the mood's colours that move as the mood does (drift, sway, bounce, pulse) and swell on the
  // beat. Now playing alone: the cover and title in the middle. The visualizer alone: the bars fill the screen.
  //
  // The bars are a canvas drawn on the animation frame from the stream's latest frame. Reduced motion or Orbit power
  // saver (`reduced`): no lights moving, no breathing, and the bars only a few times a second. A tap gives the
  // controls back until the screen rests again.
  import { onMount } from 'svelte';
  import HoldButton from '../HoldButton.svelte';
  import Icon from '../Icon.svelte';
  import { LONG_PRESS_MS } from '../../lib/control';
  import { MOOD_NAMES, bars, easeBars, moodTheme, moodVars, shows, type Mood } from '../../lib/music';
  import { frame, music } from '../../lib/music.svelte';
  import { safeArt } from '../../lib/core';

  let { reduced = false, onaway, onclose }: { reduced?: boolean; onaway?: () => void; onclose?: () => void } = $props();

  const st = $derived(music.state);
  const roles = $derived(shows(st.control));
  const theme = $derived(moodTheme(st.mood));
  const vars = $derived(moodVars(st.mood));
  const art = $derived(safeArt(st.art || ''));
  const onlyBars = $derived(roles.visualizer && !roles.nowplaying);
  const hero = $derived(roles.nowplaying && !roles.visualizer);
  const moodLine = $derived([st.mood ? MOOD_NAMES[st.mood as Mood] || st.mood : '', st.tempo ? `${Math.round(st.tempo)} BPM` : ''].filter(Boolean).join(' · '));

  let root: HTMLElement | undefined = $state(), canvas: HTMLCanvasElement | undefined = $state();

  // the canvas in device pixels, followed as it resizes
  let w = 0, h = 0, dpr = 1;
  $effect(() => {
    const c = canvas;
    if (!c) return;
    const ro = new ResizeObserver(() => {
      const r = c.getBoundingClientRect();
      dpr = Math.min(2, devicePixelRatio || 1);
      w = c.width = Math.round(r.width * dpr);
      h = c.height = Math.round(r.height * dpr);
    });
    ro.observe(c);
    return () => ro.disconnect();
  });

  onMount(() => {
    let raf = 0, last = 0, v: number[] = [], caps: number[] = [], pulse = 0;
    const draw = () => {
      raf = requestAnimationFrame(draw);
      const now = performance.now();
      const f = now - frame.at < 500 ? frame.last : null;
      if (!reduced) {
        pulse = Math.max((f?.p || 0) * theme.bounce, pulse * 0.9); // a beat swells at once and settles
        root?.style.setProperty('--pulse', pulse.toFixed(3));
      }
      const ctx = roles.visualizer ? canvas?.getContext('2d') : null;
      if (!ctx || !w || !h) return;
      if (reduced && now - last < 250) return; // a still screen: a few updates a second
      last = now;
      v = reduced ? bars(f, 0) : easeBars(v, bars(f, theme.bounce));
      caps = v.map((x, i) => (reduced ? x : Math.max(x, (caps[i] ?? 0) - 0.008))); // a cap falls slowly after a peak
      ctx.clearRect(0, 0, w, h);
      const n = v.length, slot = w / n, bw = Math.max(3, slot * 0.62), rad = Math.min(bw / 2, 10 * dpr);
      const floor = Math.round(h * (onlyBars ? 0.8 : 0.76)), room = floor - 6 * dpr; // the bars stand on the floor; below it, the reflection
      const g = ctx.createLinearGradient(0, floor, 0, floor - room);
      g.addColorStop(0, theme.a);
      g.addColorStop(1, theme.b);
      const rg = ctx.createLinearGradient(0, floor, 0, h);
      rg.addColorStop(0, theme.a);
      rg.addColorStop(1, 'transparent');
      ctx.shadowColor = theme.a;
      for (let i = 0; i < n; i++) {
        const bh = Math.max(rad * 2, v[i] * room * 0.96), x = i * slot + (slot - bw) / 2;
        ctx.globalAlpha = 0.55 + 0.45 * v[i];
        ctx.shadowBlur = reduced ? 0 : 18 * dpr * v[i];
        ctx.fillStyle = g;
        ctx.beginPath();
        ctx.roundRect(x, floor - bh, bw, bh, [rad, rad, 3 * dpr, 3 * dpr]);
        ctx.fill();
        ctx.shadowBlur = 0;
        // the cap: a thin line above the bar, where it last peaked
        const cy = floor - Math.max(rad * 2, caps[i] * room * 0.96) - 7 * dpr;
        ctx.globalAlpha = 0.35 + 0.6 * caps[i];
        ctx.fillStyle = theme.b;
        ctx.beginPath();
        ctx.roundRect(x, cy, bw, Math.max(2, 3 * dpr), 2 * dpr);
        ctx.fill();
        // the reflection: the bar again below the floor, short and fading
        ctx.globalAlpha = 0.18 * v[i] + 0.04;
        ctx.fillStyle = rg;
        ctx.fillRect(x, floor + 4 * dpr, bw, Math.min(bh * 0.4, h - floor - 4 * dpr));
      }
      ctx.globalAlpha = 1;
    };
    raf = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(raf);
  });
</script>

<div class="music m-{theme.motion}" class:reduced role="presentation" onpointerup={() => onaway?.()} bind:this={root}
  style:--m-bg={vars['--m-bg']} style:--m-panel={vars['--m-panel']} style:--m-text={vars['--m-text']} style:--m-muted={vars['--m-muted']}
  style:--m-a={vars['--m-a']} style:--m-b={vars['--m-b']} style:--m-weight={vars['--m-weight']} style:--bounce={theme.bounce}
  class:only-bars={onlyBars} class:hero>
  <!-- held for a second, as on the control screen: the music covers its own close button -->
  {#if onclose}<span class="x" onpointerup={(e) => e.stopPropagation()} role="presentation"><HoldButton cls="corner slim" label="close the control screen" ms={LONG_PRESS_MS} onconfirm={onclose}><Icon name="close" /></HoldButton></span>{/if}
  {#if art}<img class="wash" src={art} alt="" draggable="false" />{/if}
  <div class="light l1" aria-hidden="true"></div>
  <div class="light l2" aria-hidden="true"></div>
  <div class="tint" aria-hidden="true"></div>

  {#if roles.nowplaying}
    <section class="np">
      {#if art}<img class="art" src={art} alt="" draggable="false" />{:else}<div class="art blank" aria-hidden="true">♪</div>{/if}
      <div class="np-t">
        {#if st.app}<small class="app">Now playing · {st.app}</small>{/if}
        <b>{st.title || 'Music'}</b>
        {#if st.artist}<span>{st.artist}</span>{/if}
        {#if moodLine}<i class="mood">{moodLine}</i>{/if}
      </div>
    </section>
  {/if}
  {#if roles.visualizer}<canvas class="viz" bind:this={canvas} aria-hidden="true"></canvas>{/if}
</div>

<style>
  .x { position: absolute; top: 1.6vh; right: 1.6vh; z-index: 5; opacity: 0.55; transition: opacity 0.2s ease; }
  .x:hover, .x:focus-within { opacity: 1; }
  .music {
    position: absolute; inset: 0; z-index: 30; display: grid; grid-template-rows: auto 1fr; gap: 2vh; padding: 6vh 6vw 0;
    background: var(--m-bg); color: var(--m-text); overflow: hidden; isolation: isolate;
    transition: background-color 1.5s ease, color 1.5s ease;
  }
  .wash { position: absolute; inset: -20%; width: 140%; height: 140%; object-fit: cover; filter: blur(90px) saturate(1.4); opacity: 0.28; pointer-events: none; z-index: -3; }

  /* the mood's two lights: soft glows in its colours, moving as the mood does and swelling on the beat */
  .light {
    position: absolute; width: 70vmax; height: 70vmax; border-radius: 50%; pointer-events: none; z-index: -2;
    filter: blur(60px); opacity: calc(0.22 + var(--pulse, 0) * 0.18); transition: background 1.5s ease;
    scale: calc(1 + var(--pulse, 0) * 0.08);
  }
  .l1 { left: -22vmax; top: -30vmax; background: radial-gradient(closest-side, color-mix(in srgb, var(--m-a) 70%, transparent), transparent); }
  .l2 { right: -26vmax; bottom: -34vmax; background: radial-gradient(closest-side, color-mix(in srgb, var(--m-b) 60%, transparent), transparent); }
  .m-drift .l1 { animation: drift1 26s ease-in-out infinite alternate; }
  .m-drift .l2 { animation: drift2 32s ease-in-out infinite alternate; }
  .m-sway .l1 { animation: drift1 14s ease-in-out infinite alternate; }
  .m-sway .l2 { animation: drift2 17s ease-in-out infinite alternate; }
  .m-bounce .l1 { animation: drift1 9s ease-in-out infinite alternate; }
  .m-bounce .l2 { animation: drift2 11s ease-in-out infinite alternate; }
  .m-pulse .l1 { animation: drift1 6s ease-in-out infinite alternate; }
  .m-pulse .l2 { animation: drift2 7s ease-in-out infinite alternate; }
  @keyframes drift1 { to { translate: 18vw 14vh; } }
  @keyframes drift2 { to { translate: -16vw -12vh; } }
  /* the edges darken, so the middle glows */
  .tint { position: absolute; inset: 0; z-index: -1; pointer-events: none; background: radial-gradient(120% 95% at 50% 40%, transparent 50%, color-mix(in srgb, #000 50%, transparent)); }

  /* now playing across the top: the cover large, the words beside it */
  .np { display: flex; align-items: center; gap: 3.5vw; min-width: 0; }
  .art {
    flex: none; width: min(36vh, 26vw); height: min(36vh, 26vw); border-radius: min(3vh, 2.2vw); object-fit: cover;
    box-shadow: 0 2.4em 5em color-mix(in srgb, #000 55%, transparent), 0 0 calc(2em + var(--pulse, 0) * 4em) color-mix(in srgb, var(--m-a) 30%, transparent),
      0 0 0 1px color-mix(in srgb, var(--m-text) 8%, transparent);
    scale: calc(1 + var(--pulse, 0) * 0.025);
  }
  .art.blank { display: grid; place-items: center; font-size: min(16vh, 11vw); color: var(--m-a); background: linear-gradient(135deg, var(--m-panel), color-mix(in srgb, var(--m-a) 28%, var(--m-panel))); }
  .np-t { display: grid; gap: 0.5vh; min-width: 0; }
  .app { font-size: min(2.1vh, 1.5vw); letter-spacing: 0.14em; text-transform: uppercase; color: var(--m-muted); }
  .np-t b {
    font-size: min(9vh, 6vw); line-height: 1.05; font-weight: max(700, var(--m-weight)); letter-spacing: -0.03em;
    display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere;
  }
  .np-t span { font-size: min(4.2vh, 3vw); color: var(--m-a); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; transition: color 1.5s ease; }
  .mood {
    justify-self: start; margin-top: 1.2vh; padding: 0.35em 0.9em; border-radius: 999px; font-style: normal; font-size: min(1.9vh, 1.4vw);
    letter-spacing: 0.12em; text-transform: uppercase; color: var(--m-text); background: color-mix(in srgb, var(--m-a) 18%, transparent);
    box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--m-a) 35%, transparent); transition: background 1.5s ease, box-shadow 1.5s ease;
  }

  /* the equalizer: the rest of the screen, standing on a floor with its reflection below */
  .viz { width: calc(100% + 4vw); height: 100%; min-height: 0; margin: 0 -2vw; pointer-events: none; }
  .only-bars { grid-template-rows: 1fr; padding-top: 10vh; }

  /* now playing alone: the cover and words in the middle */
  .hero { grid-template-rows: 1fr; padding-bottom: 6vh; }
  .hero .np { flex-direction: column; justify-content: center; text-align: center; gap: 4vh; }
  .hero .art { width: min(44vh, 40vw); height: min(44vh, 40vw); }
  .hero .np-t { justify-items: center; max-width: 100%; }
  .hero .mood { justify-self: center; }

  /* less motion: everything still */
  .reduced .light { animation: none; }
  @media (prefers-reduced-motion: reduce) {
    .light { animation: none; }
  }
</style>
