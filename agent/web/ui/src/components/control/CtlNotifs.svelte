<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The latest phone notifications, newest first, as many as the column has room for (the rest fade out at the
  // bottom). Read only: the Orbit window answers them. In Privacy mode only who and when show, never the text: this
  // screen is on all day where others can see it.
  import { onMount } from 'svelte';
  import { ago, nameOf } from '../../lib/devices';
  import { priv } from '../../lib/privacy.svelte';
  import { byId, live, mods, now } from '../../lib/store.svelte';

  const MAX = 8;
  let tick = $state(now());
  onMount(() => { const i = setInterval(() => (tick = now()), 30000); return () => clearInterval(i); });
  const items = $derived([...(live.notifs || [])].sort((a, b) => (Date.parse(b.time || '') || 0) - (Date.parse(a.time || '') || 0)).slice(0, MAX));
  const hidden = $derived(!!priv.v?.on);
  const initial = (s: string | undefined) => (s || '').trim().charAt(0).toUpperCase() || '·';
</script>

{#if mods().notifications}
  <div class="notifs">
    <header class="gh"><h2 class="lbl" id="ctl-nt">Notifications</h2></header>
    {#if items.length}
      <ul aria-labelledby="ctl-nt">
        {#each items as i (i.id)}
          <li>
            <span class="av" aria-hidden="true">{initial(i.app || i.title)}</span>
            <div class="tx">
              <div class="hd"><b>{hidden ? i.app || 'Notification' : i.title || i.app}</b><time datetime={i.time}>{ago(i.time, tick)}</time></div>
              {#if i.text && !hidden}<p>{i.text}</p>{/if}
              <small>{[...new Set([hidden ? '' : i.app, i.fromName || nameOf(byId(i.from || ''))])].filter(Boolean).join(' · ')}</small>
            </div>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="none">Nothing new</p>
    {/if}
  </div>
{/if}

<style>
  .notifs { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; min-height: 0; }
  ul {
    list-style: none; display: grid; align-content: start; gap: 0.5em; margin: 0; padding: 0; flex: 1; min-height: 0; overflow: hidden;
    mask-image: linear-gradient(#000 calc(100% - 3em), transparent); -webkit-mask-image: linear-gradient(#000 calc(100% - 3em), transparent);
  }
  li { display: flex; gap: 0.7em; min-width: 0; padding: 0.7em 0.9em 0.75em 0.7em; border-radius: 1.4em; background: var(--tile); box-shadow: var(--edge); }
  .av { display: grid; place-items: center; flex: none; width: 2.2em; height: 2.2em; border-radius: 50%; background: var(--wash); color: var(--muted); font-weight: 600; }
  .tx { display: grid; gap: 0.1em; flex: 1; min-width: 0; }
  .hd { display: flex; gap: 0.6em; align-items: baseline; min-width: 0; }
  .hd b { flex: 1; min-width: 0; font-size: 0.98em; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  time, small { font-size: 0.78em; color: var(--faint); }
  time { flex: none; font-variant-numeric: tabular-nums; }
  small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  p { margin: 0; font-size: 0.9em; line-height: 1.35; color: var(--muted); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  /* landscape: too short for even one (the deck took the column): nothing rather than a heading over nothing */
  @media not (max-aspect-ratio: 1/1) {
    .notifs { container-type: size; }
    @container (max-height: 7.5em) { .notifs .gh, .notifs ul, .notifs .none { display: none; } }
  }
  @media (max-aspect-ratio: 1/1) { .notifs { flex: none; } ul { overflow: visible; mask-image: none; -webkit-mask-image: none; } }
</style>
