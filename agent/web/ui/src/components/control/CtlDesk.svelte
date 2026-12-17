<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The desk clock (PROTOCOL 55.5, lib/controldesk.ts): the control screen as a clock for a small display. The clock
  // in the layout's face fills the screen edge to edge (CtlClock: as large as its box); around it, only what fits
  // (deskPlan, measured from the display): the date, the next calendar event (feature "calendar", GET /api/calendar
  // once a minute), what plays (a tap plays or pauses), a dot per busy agent with one line, and the phones'
  // batteries. A tap anywhere else wakes the screen (onwake): ControlScreen shows the controls where they fit, else
  // this row of the few that matter (mini): Previous / Play / Next, this PC's volume, and the close button. night:
  // the layout's night hours (ControlScreen sets the Night theme's colours), everything dimmer. move: the slow drift
  // (lib/control.ts restShift, in lines) so a panel that shows it all day keeps no ghost.
  import { onMount } from 'svelte';
  import Icon from '../Icon.svelte';
  import HoldButton from '../HoldButton.svelte';
  import CtlClock from './CtlClock.svelte';
  import { api } from '../../lib/api';
  import { LONG_PRESS_MS } from '../../lib/control';
  import { LEVEL_COLORS } from '../../lib/controlalert';
  import type { CardState } from '../../lib/controlagents';
  import { BRIEF_W, battInfo, deskPlan, nextLine, type DeskPart } from '../../lib/controldesk';
  import type { ClockFace, Level } from '../../lib/controllayout';
  import { acts, isPhone, nameOf } from '../../lib/devices';
  import { featureOn } from '../../lib/features.svelte';
  import { byId, devices, media, players, run, selfId } from '../../lib/store.svelte';

  let { time, period, date, face, at, now, agents = null, light = false, night = false, mini = false, hidden = false, move = [0, 0], onwake, onclose, onmini }: {
    time: string; period: string; date: string; face: ClockFace; at: (d: Date) => string; now: number;
    agents?: { dots: { id: string; state: CardState; mark: Level | null }[]; text: string } | null;
    light?: boolean; night?: boolean; mini?: boolean; hidden?: boolean; move?: [number, number];
    onwake: (e: PointerEvent) => void; onclose: () => void; onmini: () => void;
  } = $props();

  let w = $state(0), h = $state(0);

  // the next calendar event, once a minute while the feature is on
  let ev = $state<{ title?: string; start?: string; end?: string } | null>(null);
  const cal = $derived(featureOn('calendar'));
  async function loadCal() {
    if (!cal) { ev = null; return; }
    try { ev = (await api<{ next?: typeof ev }>('/api/calendar')).next || null; } catch { /* keep what shows */ }
  }
  onMount(() => { loadCal(); const i = setInterval(loadCal, 60_000); return () => clearInterval(i); });
  $effect(() => { void cal; loadCal(); });
  const next = $derived(nextLine(hidden && ev ? { ...ev, title: '' } : ev, now, at));

  const d = $derived(players()[0]);
  const m = $derived(d?.media || {});
  const playing = $derived(m.state === 'playing');
  const song = $derived(m.title || m.app ? [m.title || m.app, m.artist].filter(Boolean).join(' · ') : '');
  const phones = $derived(devices().filter((x) => isPhone(x) && !x.parentId).map((x) => ({ name: nameOf(x), level: x.battery?.level, charging: x.battery?.charging })));
  // lying, the batteries share a row with the others: one phone (a low one first); standing, two
  const info = $derived(battInfo(phones, w >= h * 1.15 ? 1 : 2));
  const self = $derived(byId(selfId()));
  const vol = $derived(self?.volume && acts(self).includes('volume_set') ? Math.round(self.volume.level ?? 0) : -1);

  const plan = $derived(deskPlan(w, h, { date: !!date, next: !!next, media: !!song, agents: !!agents?.dots.length, info: !!info }, mini));
  const on = (p: DeskPart) => plan.show.includes(p);

  const LV: Partial<Record<CardState, Level>> = { turn: 'turn', caution: 'caution', done: 'done' };
  const tone = (x: { state: CardState; mark: Level | null }) => {
    const l = x.mark || (x.state === 'turn' || x.state === 'caution' ? LV[x.state] : null);
    return l ? LEVEL_COLORS[l][light ? 'light' : 'dark'] : undefined;
  };
  // a tap on the background wakes the screen; on a chip or a key it does what that one does
  function down(e: PointerEvent) {
    if ((e.target as Element).closest('button')) { onmini(); return; }
    onwake(e);
  }
  const step = (n: number) => { if (self && vol >= 0) run(self, 'volume_set', { value: Math.max(0, Math.min(100, vol + n)) }, { quiet: true }); };
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="desk" class:night class:wide={plan.wide} bind:clientWidth={w} bind:clientHeight={h} onpointerdown={down}
  style:--L={`${plan.line}px`} style:--pad={`${plan.pad}px`} style:--ix={move[0]} style:--iy={move[1]} role="timer"
  aria-label={`${time}${period ? ` ${period}` : ''}, ${date}`}>
  <div class="face">
    <div class="time" style:height={`${plan.clock}px`}><CtlClock {time} {period} {face} max={60} tall center /></div>
    {#if on('date')}<p class="date" data-cut="ok">{date}</p>{/if}
    {#if on('next')}<p class="next"><Icon name="calendar" /><span data-cut="ok">{next}</span></p>{/if}
  </div>
  {#if mini}
    <div class="foot mini" role="toolbar" aria-label="Controls">
      {#if song && d}
        <button type="button" class="k" disabled={!m.canPrev} onclick={() => media(d, 'previous')} aria-label="Previous"><Icon name="previous" /></button>
        <button type="button" class="k pp" onclick={() => media(d, 'play_pause')} aria-label={playing ? 'Pause' : 'Play'}><Icon name={playing ? 'pause' : 'play'} /></button>
        <button type="button" class="k" disabled={!m.canNext} onclick={() => media(d, 'next')} aria-label="Next"><Icon name="next" /></button>
      {/if}
      {#if vol >= 0}
        <button type="button" class="k" onclick={() => step(-10)} aria-label="Volume down"><Icon name="volume_down" /></button>
        <span class="vol" aria-label={`Volume ${vol}%`}>{vol}</span>
        <button type="button" class="k" onclick={() => step(10)} aria-label="Volume up"><Icon name="volume_up" /></button>
      {/if}
      <HoldButton cls="k close" label="close the control screen" ms={LONG_PRESS_MS} onconfirm={onclose}><Icon name="close" /></HoldButton>
    </div>
  {:else if on('media') || on('agents') || on('info')}
    <div class="foot">
      {#if on('media') && d}
        <button type="button" class="chip song" onclick={() => media(d, 'play_pause')} aria-label={`${playing ? 'Pause' : 'Play'} ${song}`}>
          <Icon name={playing ? 'pause' : 'play'} /><span data-cut="ok">{song}</span>
        </button>
      {/if}
      {#if on('agents') && agents}
        <p class="chip ag" role="status"><span class="dots" aria-hidden="true">{#each agents.dots as x (x.id)}<i class={x.state} style:--lc={tone(x)} class:lit={!!tone(x)}></i>{/each}</span>{#if !(plan.wide && w < BRIEF_W)}<span data-cut="ok">{agents.text}</span>{/if}</p>
      {/if}
      {#if on('info')}<p class="chip info"><Icon name="battery" /><span data-cut="ok">{info}</span></p>{/if}
    </div>
  {/if}
</div>

<style>
  .desk {
    position: absolute; inset: 0; z-index: 4; display: flex; flex-direction: column; padding: var(--pad); gap: calc(var(--L) * 0.6);
    font-size: var(--L); line-height: 1.2; overflow: hidden; color: var(--text);
  }
  .face {
    flex: 1; min-height: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: calc(var(--L) * 0.6);
    text-align: center; transform: translate(calc(var(--ix) * 0.3 * var(--L)), calc(var(--iy) * 0.3 * var(--L))); transition: transform 6s ease-in-out;
  }
  .time { width: 100%; flex: none; }
  .time :global(.digital .digits) { font-weight: 300; }
  .date { height: 1.5em; font-size: 1em; line-height: 1.5; font-weight: 450; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 100%; }
  .wide .date { font-size: 1.15em; height: 1.3em; line-height: 1.3; }
  .next { display: flex; align-items: center; justify-content: center; gap: 0.4em; height: 1.3em; max-width: 100%; font-size: 0.92em; color: var(--muted); }
  .next span, .chip span { min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .next :global(svg.icon) { flex: none; width: 1em; height: 1em; color: var(--faint); }

  /* the chips: one row lying, a row each standing */
  .foot { flex: none; display: flex; flex-direction: column; align-items: center; gap: calc(var(--L) * 0.6); min-width: 0; }
  .wide .foot { flex-direction: row; justify-content: center; gap: var(--L); }
  .chip {
    display: flex; align-items: center; gap: 0.5em; height: 2.2em; min-width: 0; max-width: 100%; padding: 0 0.9em; border-radius: 1.1em;
    font-size: max(13px, 0.85em); color: var(--muted); background: var(--wash); border: 0; overflow: hidden;
  }
  .wide .chip { flex: 0 1 auto; font-size: max(13px, 0.7em); }
  /* lying, the agents' line gives up its width first, then the batteries; the song keeps the most */
  .wide .song { flex-shrink: 0.4; }
  .wide .ag { flex-shrink: 3; }
  .chip :global(svg.icon) { flex: none; width: 1.15em; height: 1.15em; color: var(--faint); }
  .song { cursor: pointer; font-family: inherit; }
  .song :global(svg.icon) { color: var(--text); }
  .dots { display: flex; gap: 0.3em; flex: none; }
  .dots i { width: 0.55em; height: 0.55em; border-radius: 50%; background: color-mix(in srgb, var(--muted) 55%, transparent); }
  .dots i.idle, .dots i.done { background: color-mix(in srgb, var(--muted) 25%, transparent); }
  .dots i.lit { background: var(--lc); }

  /* the row of controls a tap brings on a display too small for them all */
  .mini { flex-direction: row; justify-content: center; gap: calc(var(--L) * 0.5); height: 2.9em; flex-wrap: nowrap; }
  .mini .k, .mini :global(.k) {
    display: grid; place-items: center; flex: 0 1 2.9em; width: 2.9em; min-width: 2.2em; height: 2.9em; border-radius: 50%; border: 0; padding: 0;
    background: var(--wash); color: var(--text); cursor: pointer;
  }
  .mini .k:disabled { opacity: 0.4; }
  .mini .pp { background: var(--accent); color: var(--accent-text); }
  .mini :global(.k svg.icon) { width: 1.2em; height: 1.2em; }
  .mini :global(.close) { color: var(--faint); }
  .vol { min-width: 2em; text-align: center; font-variant-numeric: tabular-nums; color: var(--muted); font-size: 0.9em; }

  /* night: everything dimmer (the colours are the Night theme's) */
  .night .face, .night .foot { opacity: 0.62; }
  @media (prefers-reduced-motion: reduce) { .face { transition: none; } }
</style>
