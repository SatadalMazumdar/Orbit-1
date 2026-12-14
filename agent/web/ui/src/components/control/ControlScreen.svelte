<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The control screen (PROTOCOL 55): Orbit full screen on a small second display that stays on all day, so it is
  // an ambient screen first and a set of controls second. The agent's window covers the display picked in Settings →
  // General and never takes the keyboard (server/controlscreen.go).
  //
  // What shows comes from the layout (PROTOCOL 55.2, lib/controllayout.ts; read every 2 s with the rest of the
  // screen's state, lib/control.svelte.ts): its columns left to right, each with its blocks top to bottom (the
  // shortcuts and Home's devices as one deck of tiles, CtlDeck.svelte), its theme, the art's glow, the clock. What's
  // playing, the deck and the notifications share a column's spare height; a column with none of them centres what
  // it has. Portrait: one column that scrolls. Every size is in --u, one unit that grows with the display (1280 × 720
  // is 80 × 45 units; it never goes under 13 px, so a small display shows fewer, not smaller, things), and nothing is
  // boxed twice: tiles sit on the page, which takes a soft glow from the art.
  //
  // Nobody touches it or moves the pointer over it for idle.after seconds: the layout fades and only the clock rests
  // there (CtlIdle.svelte); a touch or the pointer brings it all back at once, and the tap that wakes it presses
  // nothing (a veil takes it). Calls, agents' messages and new notifications take the whole screen over
  // (CtlTakeover.svelte). The top-right button of the last column closes the screen when held for a second
  // (LONG_PRESS_MS), and so does Esc when the page has the keyboard. The page moves a few px every other minute
  // (lib/control.ts shift) so a display that shows it all day keeps no ghost of it.
  import { onMount } from 'svelte';
  import HoldButton from '../HoldButton.svelte';
  import Icon from '../Icon.svelte';
  import CtlDeck from './CtlDeck.svelte';
  import CtlIdle from './CtlIdle.svelte';
  import CtlMedia from './CtlMedia.svelte';
  import CtlNotifs from './CtlNotifs.svelte';
  import CtlPhones from './CtlPhones.svelte';
  import CtlStatus from './CtlStatus.svelte';
  import CtlTakeover from './CtlTakeover.svelte';
  import CtlVoice from './CtlVoice.svelte';
  import CtlVolume from './CtlVolume.svelte';
  import { LONG_PRESS_MS, clockOptions, clockParts, closeBeside, closeControl, isLight, restLine, restShift, shift } from '../../lib/control';
  import { ctl, watchControl } from '../../lib/control.svelte';
  import { columnParts, gridColumns, resting, themeOf, themeVars } from '../../lib/controllayout';
  import { safeArt } from '../../lib/core';
  import { loadPrivacy } from '../../lib/privacy.svelte';
  import { comingUp } from '../../lib/rules';
  import { byId, now, players, selfId } from '../../lib/store.svelte';
  import { reduced } from '../../lib/ui.svelte';

  let t = $state(new Date());
  onMount(() => {
    const stop = watchControl();
    loadPrivacy(); // Privacy mode hides what notifications say (the stream keeps it fresh)
    const i = setInterval(() => (t = new Date()), 1000);
    return () => { clearInterval(i); stop(); };
  });

  const layout = $derived(ctl.layout);
  const vars = $derived(themeVars(layout));
  const light = $derived(vars['--bg'] ? isLight(vars['--bg']) : !!themeOf(layout.theme).light);
  const cols = $derived(layout.columns.map((c) => columnParts(c)));

  const fmt = $derived(new Intl.DateTimeFormat([], clockOptions(layout.clock)));
  const clock = $derived(clockParts(fmt.formatToParts(t)));
  const date = $derived(t.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' }));
  const minute = $derived(Math.floor(t.getTime() / 60000));
  const move = $derived(shift(minute));
  const art = $derived(layout.glow ? safeArt(players()[0]?.media?.art) : '');

  // ---- resting: the clock alone after idle.after seconds untouched; a touch or the pointer wakes it ----
  let lastTouch = $state(Date.now()), taken = $state(false), guard = $state(false), guardT = 0;
  let px = NaN, py = NaN;
  const rest = $derived(resting(layout.idle.after, lastTouch, t.getTime(), taken));
  const next = $derived(comingUp(byId(selfId())?.upcoming, now())[0]);
  const line = $derived(rest ? restLine(players()[0]?.media, next) : null);
  // a takeover counts as a touch: when it leaves, the layout shows for idle.after again
  $effect(() => { void taken; lastTouch = Date.now(); });
  function touch(e: Event) {
    // the tap that wakes the screen only wakes it: the veil stays until that tap is over
    if (rest && e.type === 'pointerdown') { guard = true; clearTimeout(guardT); guardT = window.setTimeout(() => (guard = false), 900); }
    const n = Date.now();
    if (e.type === 'pointermove') {
      // a pointer that only lies on the screen doesn't keep it awake (the browser sends a move when what is under
      // it changes): it has to go somewhere
      const { screenX: x, screenY: y } = e as PointerEvent;
      if (x === px && y === py) return;
      px = x; py = y;
      if (n - lastTouch <= 250) return;
    }
    lastTouch = n;
  }
  function veilUp(e: Event) { e.preventDefault(); e.stopPropagation(); clearTimeout(guardT); guardT = window.setTimeout(() => (guard = false), 60); }
  const fadeMs = () => (reduced() ? 0 : 400);

  const close = () => { closeControl().catch(() => {}); };
  function key(e: KeyboardEvent) { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); close(); } }
</script>

<svelte:window onkeydown={key} onpointermovecapture={touch} onpointerdowncapture={touch} onwheelcapture={touch} onkeydowncapture={touch} />

{#snippet closer(slim: boolean)}
  <HoldButton cls={slim ? 'corner slim' : 'corner'} label="close the control screen" ms={LONG_PRESS_MS} onconfirm={close}><Icon name="close" /></HoldButton>
{/snippet}

<main class="ctl" class:light class:rest aria-label="Control screen"
  style:--bg={vars['--bg']} style:--surface={vars['--surface']} style:--raised={vars['--raised']} style:--raised-hover={vars['--raised-hover']}
  style:--line={vars['--line']} style:--text={vars['--text']} style:--muted={vars['--muted']} style:--faint={vars['--faint']}
  style:--accent={vars['--accent']} style:--accent-text={vars['--accent-text']}>
  {#if art}<img class="glow" src={art} alt="" draggable="false" />{/if}
  <div class="frame" class:away={rest} inert={rest} style:--cols={gridColumns(layout)} style:--sx={`${move[0]}px`} style:--sy={`${move[1]}px`}>
    {#each cols as parts, i (i)}
      {@const last = i === cols.length - 1}
      <section class="col">
        {#if last && !closeBeside(parts)}<div class="bar slim">{@render closer(true)}</div>{/if}
        {#each parts as p, j (p.kind === 'deck' ? 'deck' : p.block)}
          {#if p.kind === 'deck'}<CtlDeck groups={p.groups} />
          {:else if p.block === 'clock'}
            <div class="hero">
              <div class="clock" aria-live="off"><b>{clock.time}</b>{#if clock.period}<i>{clock.period}</i>{/if}</div>
              <p class="date">{date}</p>
            </div>
          {:else if p.block === 'status'}<CtlStatus />
          {:else if p.block === 'media'}<CtlMedia />
          {:else if p.block === 'volume'}<CtlVolume />
          {:else if p.block === 'voice'}<div class="bar"><CtlVoice />{#if last && j === 0}{@render closer(false)}{/if}</div>
          {:else if p.block === 'phones'}<CtlPhones />
          {:else if p.block === 'notifications'}<CtlNotifs />
          {/if}
        {/each}
      </section>
    {/each}
  </div>
  {#if rest}
    <CtlIdle time={clock.time} period={clock.period} {date} {line} move={restShift(minute)} ms={fadeMs()} />
  {/if}
  {#if rest || guard}
    <button type="button" class="veil" tabindex="-1" aria-label="Show the controls" onpointerup={veilUp} onclick={veilUp}></button>
  {/if}
  <CtlTakeover {layout} now={t.getTime()} bind:taken />
</main>

<style>
  .ctl {
    --u: max(13px, min(1.25vw, 2.2222vh));
    --tile: color-mix(in srgb, var(--surface) 88%, transparent);
    --edge: inset 0 0 0 1px color-mix(in srgb, var(--text) 7%, transparent);
    --wash: color-mix(in srgb, var(--text) 8%, transparent);
    --shade: color-mix(in srgb, #000 70%, transparent); /* a shadow under what floats (the art, a takeover's card) */
    position: relative; height: 100vh; overflow: hidden; font-size: var(--u); line-height: 1.3; color: var(--text);
    background: radial-gradient(120% 100% at 0% 0%, color-mix(in srgb, var(--accent) 6%, var(--bg)), var(--bg) 62%);
    user-select: none; -webkit-user-select: none; touch-action: manipulation;
  }
  /* a light theme ("paper"): the status colours of Orbit's light theme, softer shadows, tiles that read on paper */
  .ctl.light {
    color-scheme: light;
    --live: #047857; --ok: #15803d; --warn: #a16207; --danger: #dc2626;
    --tile: color-mix(in srgb, var(--surface) 92%, transparent);
    --edge: inset 0 0 0 1px color-mix(in srgb, var(--text) 9%, transparent), 0 0.1em 0.3em color-mix(in srgb, var(--text) 5%, transparent);
    --wash: color-mix(in srgb, var(--text) 7%, transparent);
    --shade: color-mix(in srgb, #3b2a1a 24%, transparent);
  }
  /* the art, far out of focus, behind everything: the page takes the colour of what's playing */
  .glow {
    position: absolute; left: -15%; top: -15%; width: 130%; height: 130%; object-fit: cover; pointer-events: none;
    filter: blur(calc(var(--u) * 6)) saturate(1.5); opacity: 0.22;
  }
  .light .glow { opacity: 0.2; mix-blend-mode: multiply; filter: blur(calc(var(--u) * 6)) saturate(1.2); }
  .frame {
    position: relative; height: 100%; display: grid; grid-template-columns: var(--cols);
    gap: 1.9em; padding: 1.5em 1.7em 1.6em; transform: translate(var(--sx, 0), var(--sy, 0));
    transition: transform 3s ease-in-out, opacity 400ms ease, visibility 0s;
  }
  /* resting: the layout fades out under the clock (and comes back at once on a touch) */
  .frame.away { opacity: 0; visibility: hidden; transition: transform 3s ease-in-out, opacity 400ms ease, visibility 0s linear 400ms; }
  @media (prefers-reduced-motion: reduce) { .frame, .frame.away { transition: none; } }

  /* a column: its blocks top to bottom; what's playing, the deck and the notifications share its spare height, and
     a column with none of them has its blocks in the middle */
  .col { container-type: inline-size; display: flex; flex-direction: column; gap: 1.2em; min-width: 0; min-height: 0; overflow-y: auto; overscroll-behavior: contain; scrollbar-width: none; }
  /* (a column given more than the display holds scrolls, rather than cut its last block off) */
  .col:not(:has(> :global(.media), > :global(.deck), > :global(.notifs))) { justify-content: center; }
  /* what's playing at the top of its column sits in the middle of the room it has (under something, at its foot) */
  .col > :global(.media:first-child) { justify-content: center; }
  .hero { display: flex; flex-direction: column; gap: 0.5em; min-width: 0; flex: none; }
  .hero + :global(.pills) { margin-top: -0.4em; }
  .clock { display: flex; align-items: baseline; white-space: nowrap; }
  .clock b { font-size: min(5.2em, 27cqw); font-weight: 500; line-height: 0.92; letter-spacing: -0.045em; font-variant-numeric: tabular-nums; }
  .clock i { font-size: min(1.45em, 7.5cqw); font-style: normal; font-weight: 500; color: var(--muted); margin-left: 0.4em; }
  .date { font-size: 1.2em; color: var(--muted); }

  /* Listen and Record (with the close button when they open the last column), or the close button alone */
  .bar { display: flex; align-items: center; gap: 0.7em; min-width: 0; flex: none; }
  .bar.slim { justify-content: flex-end; margin-bottom: -0.4em; }
  .bar + :global(.phones), .bar + :global(.notifs), :global(.phones) + :global(.notifs) { margin-top: -0.7em; }
  .ctl :global(.corner) {
    display: grid; place-items: center; flex: none; width: 3.4em; height: 3.4em; margin-left: auto; border-radius: 50%;
    background: var(--tile); box-shadow: var(--edge); color: var(--faint);
  }
  .ctl :global(.corner.slim) { width: 2.8em; height: 2.8em; }

  /* the wake veil: over the resting clock, it takes the tap that wakes the screen */
  .veil { position: absolute; inset: 0; z-index: 5; border: 0; padding: 0; background: transparent; cursor: default; touch-action: none; }

  /* ---- shared by the parts (components in this folder) ---- */
  :global(.ctl svg.icon) { width: 1.3em; height: 1.3em; } /* (unscoped: what a part sets for its own icons wins) */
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

  /* ---- portrait: one column, the page scrolls ---- */
  @media (max-aspect-ratio: 1/1) {
    .frame { grid-template-columns: minmax(0, 1fr); grid-auto-rows: max-content; align-content: start; gap: 1.6em; overflow-y: auto; overscroll-behavior: contain; scrollbar-width: none; }
    .col { display: contents; }
    .bar { order: -1; }
    .bar.slim { margin-bottom: 0; }
    .hero + :global(.pills), .bar + :global(.phones), .bar + :global(.notifs), :global(.phones) + :global(.notifs) { margin-top: 0; }
  }
</style>
