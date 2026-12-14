<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The control screen (PROTOCOL 55): Orbit full screen on a small second display that stays on all day, so it is
  // an ambient screen first and a set of controls second. The agent's window covers the display picked in Settings →
  // General and never takes the keyboard (server/controlscreen.go).
  //
  // Three columns in landscape: what's happening now (the clock, the date, what's switched on, what's playing over
  // its art, the PC's volume), the deck (the shortcuts and Home's devices as tiles that fill the height:
  // CtlDeck.svelte), and the side (Listen and Record, the phones, the latest notifications). Portrait: one column
  // that scrolls. Every size is in --u, one unit that grows with the display (1280 × 720 is 80 × 45 units; it never
  // goes under 13 px, so a small display shows fewer, not smaller, things), and nothing is boxed twice: tiles sit on
  // the page, which takes a soft glow from the art. The top-right button closes the screen when held for a second
  // (LONG_PRESS_MS), and so does Esc when the page has the keyboard. The page moves a few px every other minute
  // (lib/control.ts shift) so a display that shows it all day keeps no ghost of it.
  import { onMount } from 'svelte';
  import HoldButton from '../HoldButton.svelte';
  import Icon from '../Icon.svelte';
  import CtlDeck from './CtlDeck.svelte';
  import CtlMedia from './CtlMedia.svelte';
  import CtlNotifs from './CtlNotifs.svelte';
  import CtlPhones from './CtlPhones.svelte';
  import CtlStatus from './CtlStatus.svelte';
  import CtlVoice from './CtlVoice.svelte';
  import CtlVolume from './CtlVolume.svelte';
  import { LONG_PRESS_MS, clockParts, closeControl, shift } from '../../lib/control';
  import { safeArt } from '../../lib/core';
  import { players } from '../../lib/store.svelte';

  let t = $state(new Date());
  onMount(() => {
    const i = setInterval(() => (t = new Date()), 1000);
    return () => clearInterval(i);
  });
  const hm = new Intl.DateTimeFormat([], { hour: 'numeric', minute: '2-digit' });
  const clock = $derived(clockParts(hm.formatToParts(t)));
  const date = $derived(t.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' }));
  const move = $derived(shift(Math.floor(t.getTime() / 60000)));
  const art = $derived(safeArt(players()[0]?.media?.art));
  const close = () => { closeControl().catch(() => {}); };
  function key(e: KeyboardEvent) { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); close(); } }
</script>

<svelte:window onkeydown={key} />

<main class="ctl" aria-label="Control screen">
  {#if art}<img class="glow" src={art} alt="" draggable="false" />{/if}
  <div class="frame" style:--sx={`${move[0]}px`} style:--sy={`${move[1]}px`}>
    <section class="amb" aria-label="Now">
      <div class="hero">
        <div class="clock" aria-live="off"><b>{clock.time}</b>{#if clock.period}<i>{clock.period}</i>{/if}</div>
        <p class="date">{date}</p>
        <CtlStatus />
      </div>
      <CtlMedia />
      <CtlVolume />
    </section>
    <CtlDeck />
    <section class="side" aria-label="Voice, phones and notifications">
      <div class="bar">
        <CtlVoice />
        <HoldButton cls="corner" label="close the control screen" ms={LONG_PRESS_MS} onconfirm={close}><Icon name="close" /></HoldButton>
      </div>
      <CtlPhones />
      <CtlNotifs />
    </section>
  </div>
</main>

<style>
  .ctl {
    --u: max(13px, min(1.25vw, 2.2222vh));
    --tile: color-mix(in srgb, var(--surface) 88%, transparent);
    --edge: inset 0 0 0 1px color-mix(in srgb, var(--text) 7%, transparent);
    --wash: color-mix(in srgb, var(--text) 8%, transparent);
    position: relative; height: 100vh; overflow: hidden; font-size: var(--u); line-height: 1.3; color: var(--text);
    background: radial-gradient(120% 100% at 0% 0%, color-mix(in srgb, var(--accent) 6%, var(--bg)), var(--bg) 62%);
    user-select: none; -webkit-user-select: none; touch-action: manipulation;
  }
  /* the art, far out of focus, behind everything: the page takes the colour of what's playing */
  .glow {
    position: absolute; left: -15%; top: -15%; width: 130%; height: 130%; object-fit: cover; pointer-events: none;
    filter: blur(calc(var(--u) * 6)) saturate(1.5); opacity: 0.22;
  }
  .frame {
    position: relative; height: 100%; display: grid; grid-template-columns: minmax(0, 20fr) minmax(0, 36fr) minmax(0, 21fr);
    gap: 1.9em; padding: 1.5em 1.7em 1.6em; transform: translate(var(--sx, 0), var(--sy, 0)); transition: transform 3s ease-in-out;
  }

  /* ---- now: the clock, the date, what's on, what's playing, the volume ---- */
  .amb { container-type: inline-size; display: flex; flex-direction: column; gap: 1.2em; min-width: 0; min-height: 0; }
  .hero { display: flex; flex-direction: column; gap: 0.5em; min-width: 0; }
  /* nothing playing: the clock has the column to itself */
  .amb:not(:has(:global(.media))) .hero { flex: 1; justify-content: center; }
  .clock { display: flex; align-items: baseline; white-space: nowrap; }
  .clock b { font-size: min(5.2em, 27cqw); font-weight: 500; line-height: 0.92; letter-spacing: -0.045em; font-variant-numeric: tabular-nums; }
  .clock i { font-size: min(1.45em, 7.5cqw); font-style: normal; font-weight: 500; color: var(--muted); margin-left: 0.4em; }
  .date { font-size: 1.2em; color: var(--muted); }

  /* ---- the side: Listen and Record beside the close button, the phones, the notifications ---- */
  .side { display: flex; flex-direction: column; gap: 0.5em; min-width: 0; min-height: 0; }
  .bar { display: flex; align-items: center; gap: 0.7em; min-width: 0; }
  .ctl :global(.corner) {
    display: grid; place-items: center; flex: none; width: 3.4em; height: 3.4em; margin-left: auto; border-radius: 50%;
    background: var(--tile); box-shadow: var(--edge); color: var(--faint);
  }

  /* ---- shared by the parts (components in this folder) ---- */
  .ctl :global(svg.icon) { width: 1.3em; height: 1.3em; }
  .ctl :global(.gh) { display: flex; align-items: center; height: 2.3em; flex: none; }
  .ctl :global(.lbl) { font-size: 0.76em; font-weight: 600; letter-spacing: 0.1em; text-transform: uppercase; color: var(--faint); }
  .ctl :global(.none) { font-size: 0.95em; color: var(--faint); }
  /* a tile: its icon on top, its name and its state under it */
  .ctl :global(.ctile) {
    position: relative; display: flex; flex-direction: column; justify-content: space-between; gap: 0.35em; min-width: 0; width: 100%; height: 100%;
    padding: 0.95em 1em 0.9em; border-radius: 1.5em; text-align: left; background: var(--tile); box-shadow: var(--edge); color: var(--text); overflow: hidden;
  }
  .ctl :global(.ctile .ico) {
    display: grid; place-items: center; flex: none; width: 2.5em; height: 2.5em; border-radius: 50%; background: var(--wash);
    transition: background-color var(--dur-snappy) ease-out, color var(--dur-snappy) ease-out;
  }
  .ctl :global(.ctile .tx) { display: grid; gap: 0.12em; min-width: 0; }
  .ctl :global(.ctile b) {
    font-size: 1.02em; font-weight: 600; line-height: 1.2; overflow: hidden; overflow-wrap: anywhere;
    display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical;
  }
  .ctl :global(.ctile small) { font-size: 0.84em; line-height: 1.25; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ctl :global(.ctile:disabled), .ctl :global(.ctile.dim) { opacity: 0.45; }
  .ctl :global(.ctile.on) { background: color-mix(in srgb, var(--accent) 15%, var(--tile)); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent) 34%, transparent); }
  .ctl :global(.ctile.on .ico) { background: var(--accent); color: var(--accent-text); }
  .ctl :global(.ctile.on small) { color: color-mix(in srgb, var(--text) 82%, transparent); }
  .ctl :global(.ctile.bad) { background: color-mix(in srgb, var(--danger) 20%, var(--tile)); }
  .ctl :global(.ctile.bad .ico) { background: var(--danger); color: #fff; }

  /* ---- a bar (three times as wide as tall, or more): the deck takes what the sides don't need ---- */
  @media (min-aspect-ratio: 3/1) { .frame { grid-template-columns: minmax(0, 15fr) minmax(0, 46fr) minmax(0, 17fr); } }

  /* ---- portrait: one column, the page scrolls ---- */
  @media (max-aspect-ratio: 1/1) {
    .frame { grid-template-columns: minmax(0, 1fr); grid-auto-rows: max-content; align-content: start; gap: 1.6em; overflow-y: auto; overscroll-behavior: contain; scrollbar-width: none; }
    .amb:not(:has(:global(.media))) .hero { flex: none; }
    .side { order: -1; display: contents; }
    .bar { order: -1; }
  }
</style>
