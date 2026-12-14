<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The latest phone notifications (a few, newest first, compact). Read only: the Orbit window answers them.
  import { onMount } from 'svelte';
  import { ago, nameOf } from '../../lib/devices';
  import { byId, live, mods, now } from '../../lib/store.svelte';

  const MAX = 4;
  let tick = $state(now());
  onMount(() => { const i = setInterval(() => (tick = now()), 30000); return () => clearInterval(i); });
  const items = $derived([...(live.notifs || [])].sort((a, b) => (Date.parse(b.time || '') || 0) - (Date.parse(a.time || '') || 0)).slice(0, MAX));
</script>

{#if mods().notifications && items.length}
  <section class="sec" aria-labelledby="ctl-nt">
    <h2 id="ctl-nt">Notifications</h2>
    <ul>
      {#each items as i (i.id)}
        <li>
          <div class="hd"><b>{i.title || i.app}</b><time datetime={i.time}>{ago(i.time, tick)}</time></div>
          {#if i.text}<p>{i.text}</p>{/if}
          <small>{[i.app, i.fromName || nameOf(byId(i.from || ''))].filter(Boolean).join(' · ')}</small>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  ul { list-style: none; display: grid; gap: 6px; margin: 0; padding: 0; }
  li { display: grid; gap: 2px; padding: 8px 10px; border-radius: var(--r-chip); background: var(--raised); min-width: 0; }
  .hd { display: flex; gap: 8px; align-items: baseline; min-width: 0; }
  .hd b { flex: 1; font-size: 14px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  time, small { font-size: 12px; color: var(--muted); flex: none; }
  small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  p { margin: 0; font-size: 13px; color: var(--text); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
</style>
