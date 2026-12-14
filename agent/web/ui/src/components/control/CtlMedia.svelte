<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // What's playing (the mini player's pick: a playing device first), its art and big Previous / Play-Pause / Next.
  import Icon from '../Icon.svelte';
  import { safeArt } from '../../lib/core';
  import { nameOf } from '../../lib/devices';
  import { media, players } from '../../lib/store.svelte';

  const d = $derived(players()[0]);
  const m = $derived(d?.media || {});
  const playing = $derived(m.state === 'playing');
  const art = $derived(safeArt(m.art));
</script>

{#if d && (m.title || m.app)}
  <section class="sec media" aria-labelledby="ctl-media">
    <h2 id="ctl-media">Now playing</h2>
    <div class="now">
      <span class="art">{#if art}<img src={art} alt="" draggable="false" />{:else}<Icon name="music" size={26} />{/if}</span>
      <span class="tx"><b>{m.title || m.app}</b><small>{[m.artist, nameOf(d)].filter(Boolean).join(' · ')}</small></span>
    </div>
    <div class="keys">
      <button type="button" class="ctile press k" disabled={!m.canPrev} onclick={() => media(d, 'previous')} aria-label="Previous"><Icon name="previous" size={24} /></button>
      <button type="button" class="ctile press k pp" onclick={() => media(d, 'play_pause')} aria-label={playing ? 'Pause' : 'Play'}><Icon name={playing ? 'pause' : 'play'} size={26} /></button>
      <button type="button" class="ctile press k" disabled={!m.canNext} onclick={() => media(d, 'next')} aria-label="Next"><Icon name="next" size={24} /></button>
    </div>
  </section>
{/if}

<style>
  .now { display: flex; align-items: center; gap: 12px; min-width: 0; padding: 0 2px; }
  .art { width: 64px; height: 64px; border-radius: 14px; background: var(--raised); display: grid; place-items: center; overflow: hidden; flex: none; color: var(--muted); }
  .art img { width: 100%; height: 100%; object-fit: cover; }
  .tx { display: grid; min-width: 0; }
  .tx b, .tx small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .tx b { font-size: 16px; font-weight: 600; }
  .tx small { font-size: 13px; color: var(--muted); }
  .keys { display: grid; grid-template-columns: 1fr 1.4fr 1fr; gap: 8px; }
  .k { justify-content: center; }
  .pp { background: var(--accent); color: var(--accent-text); }
</style>
