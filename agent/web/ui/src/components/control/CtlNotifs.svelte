<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The latest phone notifications, newest first, as many whole ones as the column has room for (the others are
  // counted in the heading: "+3 more"; none is ever cut). Read only: the Orbit window answers them. In Privacy mode only who and when show, never the text: this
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
  // as many whole items as fit: the others are left out (data-gone) and counted
  let ul = $state<HTMLElement>(), more = $state(0);
  function fit() {
    if (!ul) return;
    const lis = [...ul.children] as HTMLElement[];
    for (const li of lis) li.removeAttribute('data-gone');
    if (getComputedStyle(ul).overflow === 'visible') { more = 0; return; }
    const room = ul.clientHeight + 1;
    let n = 0;
    for (const li of lis) { if (li.offsetTop - ul.offsetTop + li.offsetHeight > room) li.setAttribute('data-gone', ''); else n++; }
    more = lis.length - n;
  }
  $effect(() => {
    const el = ul;
    if (!el) return;
    void items.length; void hidden;
    const ro = new ResizeObserver(() => fit());
    ro.observe(el);
    fit();
    return () => ro.disconnect();
  });
</script>

{#if mods().notifications}
  <div class="notifs">
    <header class="gh"><h2 class="lbl" id="ctl-nt">Notifications</h2>{#if more}<span class="more">+{more} more</span>{/if}</header>
    {#if items.length}
      <ul aria-labelledby="ctl-nt" bind:this={ul}>
        {#each items as i (i.id)}
          <li>
            <span class="av" aria-hidden="true">{initial(i.app || i.title)}</span>
            <div class="tx">
              <div class="hd"><b data-cut="ok">{hidden ? i.app || 'Notification' : i.title || i.app}</b><time datetime={i.time}>{ago(i.time, tick)}</time></div>
              {#if i.text && !hidden}<p data-cut="ok">{i.text}</p>{/if}
              <small data-cut="ok">{[...new Set([hidden ? '' : i.app, i.fromName || nameOf(byId(i.from || ''))])].filter(Boolean).join(' · ')}</small>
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
    list-style: none; display: flex; flex-direction: column; gap: 0.5em; margin: 0; padding: 0; flex: 1; min-height: 0; overflow: hidden;
  }
  li:global([data-gone]) { display: none; }
  .more { margin-left: auto; font-size: 0.82em; color: var(--muted); font-variant-numeric: tabular-nums; }
  li { flex: none; display: flex; gap: 0.7em; min-width: 0; padding: 0.7em 0.9em 0.75em 0.7em; border-radius: var(--r-card, 1.4em); background: var(--tile); box-shadow: var(--edge); }
  .av { display: grid; place-items: center; flex: none; width: 2.2em; height: 2.2em; border-radius: 50%; background: var(--wash); color: var(--muted); font-weight: 600; }
  .tx { display: grid; gap: 0.1em; flex: 1; min-width: 0; }
  .hd { display: flex; gap: 0.6em; align-items: baseline; min-width: 0; }
  .hd b { flex: 1; min-width: 0; font-size: 0.98em; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  time, small { font-size: 0.78em; color: var(--faint); }
  time { flex: none; font-variant-numeric: tabular-nums; }
  small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  p { margin: 0; font-size: 0.9em; line-height: 1.35; color: var(--muted); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  /* too short for even one (the deck took the column): nothing rather than a heading over nothing */
  .notifs { container-type: size; }
  @container (max-height: 7.5em) { .notifs .gh.gh, .notifs ul, .notifs .none { display: none; } } /* .gh.gh: over .ctl .gh */
</style>
