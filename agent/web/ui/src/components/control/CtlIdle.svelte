<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The resting clock: what the control screen shows when nobody has touched it for the layout's idle.after seconds
  // (ControlScreen.svelte). One face in the middle of the screen: the time very large in the layout's clock face
  // (CtlClock: always as large as fits, seconds or not), the date under it, and at most one quiet line (what plays,
  // else the next routine). While agents run, a row of dots — one per session, in its level's colour when it needs
  // you — and one line say how they are, so even at rest the screen is a monitor. It is the only thing on the screen
  // all day, so it drifts further than the layout does (lib/control.ts restShift, move in units). ms: how long it
  // fades in and out.
  import { fade } from 'svelte/transition';
  import Icon from '../Icon.svelte';
  import CtlClock from './CtlClock.svelte';
  import { LEVEL_COLORS } from '../../lib/controlalert';
  import type { CardState } from '../../lib/controlagents';
  import type { ClockFace, Level } from '../../lib/controllayout';

  let { time, period, date, line, move, ms, face = 'thin', agents = null, light = false }: {
    time: string; period: string; date: string; line: { icon: string; text: string } | null; move: [number, number]; ms: number; face?: ClockFace;
    agents?: { dots: { id: string; state: CardState; mark: Level | null }[]; text: string } | null; light?: boolean;
  } = $props();
  const LV: Partial<Record<CardState, Level>> = { turn: 'turn', caution: 'caution', done: 'done' };
  const tone = (d: { state: CardState; mark: Level | null }) => {
    const l = d.mark || (d.state === 'turn' || d.state === 'caution' ? LV[d.state] : null);
    return l ? LEVEL_COLORS[l][light ? 'light' : 'dark'] : undefined;
  };
</script>

<div class="idle" role="timer" aria-label={`${time}${period ? ` ${period}` : ''}, ${date}`} transition:fade={{ duration: ms }}>
  <div class="face" style:--ix={move[0]} style:--iy={move[1]}>
    <div class="time"><CtlClock {time} {period} {face} max={15} tall center /></div>
    <p class="date" aria-hidden="true">{date}</p>
    {#if agents}
      <div class="ag" role="status">
        <span class="dots" aria-hidden="true">{#each agents.dots as d (d.id)}<i class={d.state} style:--lc={tone(d)} class:lit={!!tone(d)}></i>{/each}</span>
        <span class="txt">{agents.text}</span>
      </div>
    {:else if line}<p class="ctx"><Icon name={line.icon} /><span>{line.text}</span></p>{/if}
  </div>
</div>

<style>
  .idle { position: absolute; inset: 0; z-index: 4; display: grid; place-items: center; padding: 2em; container-type: size; pointer-events: none; }
  .face {
    display: flex; flex-direction: column; align-items: center; width: 100%; min-width: 0; max-width: 100%; text-align: center;
    transform: translate(calc(var(--ix) * 1em), calc(var(--iy) * 1em)); transition: transform 6s ease-in-out;
  }
  /* the clock's box: as wide as the screen allows, at most about half its height */
  .time { width: min(100cqw, 100%); height: min(15em, 52cqh); }
  .time :global(.digital .digits) { font-weight: 250; } /* at rest the digital face is drawn light, as before */
  .date { margin-top: 0.9em; font-size: min(1.75em, 4.6cqw); font-weight: 450; letter-spacing: -0.005em; color: var(--muted); }
  .ctx, .ag {
    display: flex; align-items: center; gap: 0.6em; max-width: 100%; margin-top: 1.3em; padding: 0.55em 1.1em 0.55em 0.9em; border-radius: 2em;
    font-size: min(1.15em, 3.4cqw); color: var(--muted); background: var(--wash);
  }
  .ctx :global(svg.icon) { flex: none; width: 1.1em; height: 1.1em; color: var(--faint); }
  .ctx span, .txt { min-width: 0; overflow-wrap: anywhere; }
  .dots { display: flex; gap: 0.35em; flex: none; }
  .dots i { width: 0.55em; height: 0.55em; border-radius: 50%; background: color-mix(in srgb, var(--muted) 55%, transparent); }
  .dots i.idle, .dots i.done { background: color-mix(in srgb, var(--muted) 25%, transparent); }
  .dots i.lit { background: var(--lc); }
  @media (prefers-reduced-motion: reduce) { .face { transition: none; } }
</style>
