<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The control screen turns off while the PC is idle (PROTOCOL 55): black over everything, lock screen included, so
  // nothing shows on the small display while nobody is at the desk. The agent locks its session then when the app
  // lock is on. A tap wakes it; the PIN, if any, comes next. The desk clock (PROTOCOL 55.5) doesn't go black: it
  // rests on a dim clock and the date, nothing else (no event, no song, no agent: the session may be locked under it).
  import { onMount } from 'svelte';
  import CtlClock from './CtlClock.svelte';
  import { WAKE_MS, clockOptions, clockParts, controlOff, darkNow, getControl, restShift } from '../../lib/control';
  import { ctl } from '../../lib/control.svelte';
  import { deskShows } from '../../lib/controldesk';
  import { clockFace } from '../../lib/controllayout';

  let off = $state(false), woke = $state(0), now = $state(Date.now());
  const dark = $derived(darkNow(off, woke, now));
  async function poll() {
    now = Date.now();
    try {
      const was = off;
      off = (await controlOff()).off;
      if (off && !was) getControl().catch(() => {}); // a locked session: the lock screen comes up under the dark
    } catch { /* the agent restarting: keep what was */ }
  }
  onMount(() => {
    poll();
    const i = setInterval(poll, 5000);
    return () => clearInterval(i);
  });
  let vw = $state(globalThis.innerWidth || 0), vh = $state(globalThis.innerHeight || 0), t = $state(new Date());
  const desk = $derived(dark && deskShows(ctl.layout.desk.on, vw, vh));
  $effect(() => { if (!desk) return; const i = setInterval(() => (t = new Date()), 1000); return () => clearInterval(i); });
  const clock = $derived(clockParts(new Intl.DateTimeFormat([], clockOptions({ ...ctl.layout.clock, seconds: false })).formatToParts(t)));
  const move = $derived(restShift(Math.floor(t.getTime() / 60000)));
  function wake(e: Event) { e.preventDefault(); e.stopPropagation(); woke = now = Date.now(); setTimeout(poll, WAKE_MS + 100); }
</script>

<svelte:window bind:innerWidth={vw} bind:innerHeight={vh} />
{#if dark}
  <button type="button" class="off" tabindex="-1" aria-label="Control screen is off. Tap to wake." onpointerdown={wake} onclick={wake}>
    {#if desk}
      <span class="dim" style:transform={`translate(${move[0] * 8}px, ${move[1] * 8}px)`}>
        <span class="ck"><CtlClock time={clock.time} period={clock.period} face={clockFace(ctl.layout)} max={60} tall center /></span>
        <span class="dt">{t.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' })}</span>
      </span>
    {/if}
  </button>
{/if}

<style>
  .off { position: fixed; inset: 0; border: 0; padding: 0; z-index: 1000; background: #000; cursor: none; touch-action: none; }
  /* the desk clock at rest: the Night theme's dim red on black, as large as fits */
  .dim {
    position: absolute; inset: 6vmin; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 3vmin;
    color: #a8413b; --text: #a8413b; --muted: #7a302b; --surface: #0c0707; --bg: #000; font-size: max(13px, 5.5vmin); opacity: 0.8;
    transition: transform 6s ease-in-out;
  }
  .ck { width: 100%; height: 55%; }
  .dt { color: #7a302b; white-space: nowrap; }
</style>
