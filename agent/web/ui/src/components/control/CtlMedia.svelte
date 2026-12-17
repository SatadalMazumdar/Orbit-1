<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // What's playing (the mini player's pick: a playing device first): its art as large as the column allows, the
  // title, who and where, how far in it is, and Previous / Play-Pause / Next. The art gives way first when the
  // column is short. Nothing playing: nothing here, and the clock above has the column.
  import { onMount } from 'svelte';
  import Icon from '../Icon.svelte';
  import { fmtMs, mediaPos, safeArt } from '../../lib/core';
  import { saver } from '../../lib/saver.svelte'; // Orbit power saver (PROTOCOL 18)
  import { nameOf } from '../../lib/devices';
  import { media, now, players } from '../../lib/store.svelte';

  const d = $derived(players()[0]);
  const m = $derived(d?.media || {});
  const playing = $derived(m.state === 'playing');
  const art = $derived(saver.on ? '' : safeArt(m.art)); // Orbit power saver: no cover art
  let tick = $state(now());
  onMount(() => { const i = setInterval(() => (tick = now()), 1000); return () => clearInterval(i); });
  const dur = $derived(Number(m.durationMs) > 0 ? Number(m.durationMs) : 0);
  const pos = $derived(dur ? mediaPos(m, tick) : 0);
</script>

{#if d && (m.title || m.app)}
  <section class="media" aria-label="Now playing">
    <div class="in">
    <div class="art" aria-hidden="true">{#if art}<img src={art} alt="" draggable="false" />{:else}<Icon name="music" />{/if}</div>
    <div class="meta"><b data-cut="ok">{m.title || m.app}</b><small data-cut="ok">{[m.artist, nameOf(d)].filter(Boolean).join(' · ')}</small></div>
    {#if dur}
      <div class="prog">
        <div class="line" role="progressbar" aria-label="Position" aria-valuemin={0} aria-valuemax={Math.round(dur / 1000)} aria-valuenow={Math.round(pos / 1000)}
          aria-valuetext={`${fmtMs(pos)} of ${fmtMs(dur)}`}><i style:--p={`${(pos / dur) * 100}%`}></i></div>
        <span>{fmtMs(pos)}</span><span>{fmtMs(dur)}</span>
      </div>
    {/if}
    <div class="keys">
      <button type="button" class="k press" disabled={!m.canPrev} onclick={() => media(d, 'previous')} aria-label="Previous"><Icon name="previous" /></button>
      <button type="button" class="k pp press" onclick={() => media(d, 'play_pause')} aria-label={playing ? 'Pause' : 'Play'}><Icon name={playing ? 'pause' : 'play'} /></button>
      <button type="button" class="k press" disabled={!m.canNext} onclick={() => media(d, 'next')} aria-label="Next"><Icon name="next" /></button>
    </div>
    </div>
  </section>
{/if}

<style>
  .media { container-type: size; flex: 1 1 0; min-height: 12em; min-width: 0; justify-content: flex-end; }
  .in { display: flex; flex-direction: column; justify-content: inherit; gap: 0.9em; height: 100%; min-width: 0; }
  /* square, as large as the column is wide, less when the rest (about 11 units) needs the height */
  .art {
    align-self: flex-start; height: min(100cqw, 100cqh - 12em); aspect-ratio: 1; flex: none; border-radius: 1.5em; overflow: hidden;
    display: grid; place-items: center; background: var(--tile); color: var(--faint);
    box-shadow: 0 1.4em 3em -1.2em var(--shade, color-mix(in srgb, #000 70%, transparent)), var(--edge);
  }
  .art img { width: 100%; height: 100%; object-fit: cover; }
  .art :global(svg.icon) { width: 30%; height: 30%; }
  @container (max-height: 15.5em) { .art { display: none; } }
  .meta { display: grid; gap: 0.1em; min-width: 0; }
  .meta b, .meta small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; } /* a title cut on purpose: data-cut */
  .meta b { font-size: 1.3em; font-weight: 600; letter-spacing: -0.01em; }
  .meta small { font-size: 0.98em; color: var(--muted); }
  .prog { display: grid; grid-template-columns: 1fr 1fr; gap: 0.35em; }
  .line { grid-column: 1 / -1; height: 0.3em; border-radius: 1em; background: var(--wash); overflow: hidden; }
  .line i { display: block; height: 100%; width: var(--p); border-radius: inherit; background: var(--text); transition: width 1s linear; }
  .prog span { font-size: 0.78em; color: var(--faint); font-variant-numeric: tabular-nums; }
  .prog span:last-child { text-align: right; }
  .keys { display: flex; align-items: center; gap: 0.8em; }
  .k { display: grid; place-items: center; flex: none; width: 3.3em; height: 3.3em; border-radius: 50%; background: var(--tile); box-shadow: var(--edge); }
  .k:disabled { opacity: 0.4; }
  .pp { width: 4em; height: 4em; background: var(--accent); color: var(--accent-text); box-shadow: none; }
  .pp :global(svg.icon) { width: 1.5em; height: 1.5em; }
  /* a wide, short room (a column of its own, a wide layout): the art on the left, what plays beside it — when there
     is room beside it for the keys (12.2em) */
  @container (min-aspect-ratio: 4/3) and (min-height: 9em) and (min-width: 30em) {
    .in { display: grid; grid-template-columns: auto minmax(0, 1fr); grid-template-rows: 1fr auto auto auto 1fr; column-gap: 2em; row-gap: 0.7em; }
    .art { display: grid; grid-row: 1 / -1; align-self: center; height: min(100cqh, 55cqw); }
    .meta { grid-row: 2; } .prog { grid-row: 3; } .keys { grid-row: 4; }
  }
  @container (min-aspect-ratio: 4/3) and (min-height: 15em) and (min-width: 30em) {
    .meta b { font-size: 1.6em; }
    .meta small { font-size: 1.1em; }
  }
  /* a display taller than wide: a card across the page */
  :global(.ctl.portrait) .media { padding: 1em; border-radius: calc(var(--r-card, 1.4em) + 0.6em); background: var(--tile); box-shadow: var(--edge); }
  :global(.ctl.portrait) .art { border-radius: var(--r-card, 1.4em); box-shadow: var(--edge); }
  /* short: the keys a little smaller */
  @container (max-height: 13.5em) {
    .in { gap: 0.6em; }
    .k { width: 2.9em; height: 2.9em; }
    .pp { width: 3.4em; height: 3.4em; }
  }
  /* narrow: the keys smaller and closer, so the three fit across */
  @container (max-width: 13em) {
    .keys { gap: 0.5em; }
    .k { width: 2.6em; height: 2.6em; }
    .pp { width: 3em; height: 3em; }
  }
</style>
