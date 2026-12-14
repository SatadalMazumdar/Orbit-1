<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The control screen (PROTOCOL 55): everything one tap away, full screen on a small second display, so Orbit's
  // window and the island needn't be touched. The agent's window covers the display picked in Settings → General
  // and never takes the keyboard (server/controlscreen.go). A clock in the top-left corner; the top-right corner
  // closes it when held for a second (LONG_PRESS_MS), and so does Esc when the page has the keyboard. The sections
  // flow in a grid that fits 800 × 480 to 1280 × 720 without scrolling where it can; it scrolls when it can't.
  import { onMount } from 'svelte';
  import HoldButton from '../HoldButton.svelte';
  import Icon from '../Icon.svelte';
  import CtlShortcuts from './CtlShortcuts.svelte';
  import CtlVoice from './CtlVoice.svelte';
  import CtlMedia from './CtlMedia.svelte';
  import CtlToggles from './CtlToggles.svelte';
  import CtlHome from './CtlHome.svelte';
  import CtlPhones from './CtlPhones.svelte';
  import CtlNotifs from './CtlNotifs.svelte';
  import { LONG_PRESS_MS, closeControl } from '../../lib/control';

  let t = $state(new Date());
  onMount(() => {
    const i = setInterval(() => (t = new Date()), 1000);
    return () => clearInterval(i);
  });
  const time = $derived(t.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }));
  const date = $derived(t.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' }));
  const close = () => { closeControl().catch(() => {}); };
  function key(e: KeyboardEvent) { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); close(); } }
</script>

<svelte:window onkeydown={key} />

<main class="ctl" aria-label="Control screen">
  <header class="top">
    <div class="clock" aria-live="off"><b>{time}</b><small>{date}</small></div>
    <HoldButton cls="corner" label="close the control screen" ms={LONG_PRESS_MS} onconfirm={close}><Icon name="close" size={20} /></HoldButton>
  </header>
  <div class="grid">
    <CtlShortcuts />
    <CtlVoice />
    <CtlMedia />
    <CtlToggles />
    <CtlHome />
    <CtlPhones />
    <CtlNotifs />
  </div>
</main>

<style>
  .ctl {
    height: 100vh; display: grid; grid-template-rows: auto 1fr; gap: 10px; padding: 12px 14px 14px; overflow: hidden;
    background: var(--bg); color: var(--text); user-select: none; -webkit-user-select: none; touch-action: manipulation;
  }
  .top { display: flex; align-items: center; justify-content: space-between; min-height: 48px; }
  .clock { display: flex; align-items: baseline; gap: 12px; }
  .clock b { font-size: clamp(28px, 5vh, 44px); font-weight: 600; font-variant-numeric: tabular-nums; letter-spacing: -0.02em; }
  .clock small { font-size: 14px; color: var(--muted); }
  .ctl :global(.corner) {
    display: grid; place-items: center; width: 56px; height: 56px; border-radius: 50%; background: var(--surface); color: var(--muted);
  }
  /* sections: as many columns as fit, each at least 250 px; the shortcuts span two where there's room */
  .grid {
    display: grid; grid-template-columns: repeat(auto-fit, minmax(250px, 1fr)); grid-auto-flow: row dense; gap: 10px;
    align-content: start; min-height: 0; overflow-y: auto; overscroll-behavior: contain; scrollbar-width: none;
  }
  @media (min-width: 900px) { .grid :global(.sec.wide) { grid-column: span 2; } }

  /* shared by the sections (components in this folder) */
  .ctl :global(.sec) { display: grid; gap: 8px; align-content: start; padding: 10px; border-radius: var(--r-card); background: var(--surface); min-width: 0; }
  .ctl :global(.sec h2) { font-size: 12px; font-weight: 600; color: var(--muted); text-transform: uppercase; letter-spacing: 0.06em; padding: 0 4px; }
  .ctl :global(.tiles) { display: grid; grid-template-columns: repeat(auto-fill, minmax(116px, 1fr)); gap: 8px; }
  .ctl :global(.ctile) {
    display: flex; align-items: center; gap: 10px; min-height: 64px; padding: 10px 12px; border-radius: var(--r-tile); text-align: left;
    background: var(--raised); color: var(--text); min-width: 0; width: 100%;
  }
  .ctl :global(.ctile:disabled), .ctl :global(.ctile.dim) { opacity: 0.45; }
  .ctl :global(.ctile.on) { background: color-mix(in srgb, var(--accent) 22%, var(--raised)); }
  .ctl :global(.ctile.live) { background: color-mix(in srgb, var(--live) 20%, var(--raised)); color: var(--live); }
  .ctl :global(.ctile.bad) { background: color-mix(in srgb, var(--danger) 22%, var(--raised)); }
  .ctl :global(.ctile .tx) { display: grid; min-width: 0; }
  .ctl :global(.ctile b), .ctl :global(.ctile small) { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ctl :global(.ctile b) { font-size: 15px; font-weight: 600; }
  .ctl :global(.ctile small) { font-size: 12px; color: var(--muted); }
  .ctl :global(.ctile .ic) { display: grid; place-items: center; flex: none; width: 28px; }
  .ctl :global(.empty) { font-size: 13px; color: var(--muted); padding: 4px; }
</style>
