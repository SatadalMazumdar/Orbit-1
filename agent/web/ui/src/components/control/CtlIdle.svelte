<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The resting clock: what the control screen shows when nobody has touched it for the layout's idle.after seconds
  // (ControlScreen.svelte). One face in the middle of the screen: the time very large and light, AM / PM small, the
  // date under it, and at most one quiet line (what plays, else the next routine). The art's glow stays behind it.
  // It is the only thing on the screen all day, so it drifts further than the layout does (lib/control.ts restShift,
  // move in units). ms: how long it fades in and out.
  import { fade } from 'svelte/transition';
  import Icon from '../Icon.svelte';

  let { time, period, date, line, move, ms }: {
    time: string; period: string; date: string; line: { icon: string; text: string } | null; move: [number, number]; ms: number;
  } = $props();
  const long = $derived(time.length > 5); // with seconds ("12:45:30"), or a two-digit hour on a 24-hour clock
</script>

<div class="idle" role="timer" aria-label={`${time}${period ? ` ${period}` : ''}, ${date}`} transition:fade={{ duration: ms }}>
  <div class="face" style:--ix={move[0]} style:--iy={move[1]}>
    <div class="time" class:long aria-hidden="true"><b>{time}</b>{#if period}<i>{period}</i>{/if}</div>
    <p class="date" aria-hidden="true">{date}</p>
    {#if line}<p class="ctx"><Icon name={line.icon} /><span>{line.text}</span></p>{/if}
  </div>
</div>

<style>
  .idle { position: absolute; inset: 0; z-index: 4; display: grid; place-items: center; padding: 2em; container-type: size; pointer-events: none; }
  .face {
    display: flex; flex-direction: column; align-items: center; min-width: 0; max-width: 100%; text-align: center;
    transform: translate(calc(var(--ix) * 1em), calc(var(--iy) * 1em)); transition: transform 6s ease-in-out;
  }
  .time { position: relative; white-space: nowrap; }
  .time b {
    font-size: min(15em, 31cqw, 62cqh); font-weight: 250; line-height: 0.86; letter-spacing: -0.06em; font-variant-numeric: tabular-nums;
    margin-right: -0.02em; /* the last digit's tracking */
  }
  .time.long b { font-size: min(13em, 20cqw, 54cqh); }
  .time b { display: block; }
  /* AM / PM: small, at the top right of the digits, outside them so the digits stay in the middle */
  .time i { position: absolute; left: 100%; top: 0.5em; font-size: min(1.9em, 4cqw); font-style: normal; font-weight: 450; letter-spacing: 0.02em; color: var(--muted); margin-left: 0.4em; }
  .date { margin-top: 1.1em; font-size: min(1.75em, 4.6cqw); font-weight: 450; letter-spacing: -0.005em; color: var(--muted); }
  .ctx {
    display: flex; align-items: center; gap: 0.55em; max-width: 100%; margin-top: 1.3em; padding: 0.55em 1.1em 0.55em 0.9em; border-radius: 2em;
    font-size: min(1.15em, 3.4cqw); color: var(--muted); background: var(--wash);
  }
  .ctx :global(svg.icon) { flex: none; width: 1.1em; height: 1.1em; color: var(--faint); }
  .ctx span { min-width: 0; overflow-wrap: anywhere; }
  @media (prefers-reduced-motion: reduce) { .face { transition: none; } }
</style>
