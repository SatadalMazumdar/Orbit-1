<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The deck's shortcuts: Home's shortcuts in Home's order (lib/shortcuts.svelte.ts), run by the agent as the island
  // runs them (POST /api/app/control {op:"shortcut"}): a PC's screen or an app opens in the Orbit window, not on this
  // small display. The ones that need a hold on Home need it here too. After them, this PC's own switches when the
  // user hasn't pinned them already: Do Not Disturb, Coding mode (while the feature is on here) and Lock PC (a hold:
  // it locks at once). A tile that is a switch shows when it's on. count: how many tiles (CtlDeck lays them out).
  import HoldButton from '../HoldButton.svelte';
  import Icon from '../Icon.svelte';
  import { codingText } from '../../lib/coding';
  import { pageOf, runControlShortcut } from '../../lib/control';
  import { own } from '../../lib/core';
  import { acts } from '../../lib/devices';
  import { dndPaused, toggleDND } from '../../lib/dnd.svelte';
  import { parseShortcut } from '../../lib/prefs';
  import { priv } from '../../lib/privacy.svelte';
  import { codingHere, shortcutList, toggleCoding, type Shortcut } from '../../lib/shortcuts.svelte';
  import { byId, extra, run, selfId } from '../../lib/store.svelte';
  import { toast } from '../../lib/ui.svelte';

  let { count = $bindable(0), cap = Infinity }: { count?: number; cap?: number } = $props();

  const list = $derived(shortcutList());
  const self = $derived(byId(selfId()));
  const has = (id: string) => list.some((s) => s.id === id);
  const dnd = $derived(dndPaused());
  const showDnd = $derived(!has('focus'));
  const showCoding = $derived(codingHere(self) && !has('coding'));
  const showLock = $derived(!!self && acts(self).includes('lock'));
  $effect(() => { count = list.length + (showDnd ? 1 : 0) + (showCoding ? 1 : 0) + (showLock ? 1 : 0); });
  // the tiles in order; when the deck holds fewer than there are, a page of them and a tile that turns the page
  type Tile = { k: 's'; s: Shortcut } | { k: 'dnd' } | { k: 'coding' } | { k: 'lock' };
  const tiles = $derived<Tile[]>([...list.map((s) => ({ k: 's' as const, s })), ...(showDnd ? [{ k: 'dnd' as const }] : []), ...(showCoding ? [{ k: 'coding' as const }] : []), ...(showLock ? [{ k: 'lock' as const }] : [])]);
  let page = $state(0);
  const pg = $derived(pageOf(tiles.length, cap, page));

  // on: a shortcut that is a switch, and is on now
  function on(s: Shortcut): boolean {
    if (s.id === 'focus') return dnd;
    if (s.id === 'privacy') return !!priv.v?.on;
    if (s.id === 'gaming') return !!self?.gaming;
    if (s.id === 'coding') return !!self?.codingMode?.on;
    const r = parseShortcut(s.id);
    if (!r || r.t !== 'act') return false;
    if (r.act === 'keep_awake') return !!byId(r.dev)?.keepAwake;
    return r.act === 'ring' && !!own(extra.ringing, r.dev);
  }

  let st = $state<Record<string, 'busy' | 'ok' | 'err'>>({});
  async function go(s: Shortcut) {
    if (s.disabled || st[s.id] === 'busy') return;
    st[s.id] = 'busy';
    try { await runControlShortcut(s.id); st[s.id] = 'ok'; } catch (e) { st[s.id] = 'err'; toast((e as Error).message, { error: true }); }
    setTimeout(() => { if (st[s.id] !== 'busy') delete st[s.id]; }, 1600);
  }
  const icon = (s: Shortcut) => (st[s.id] === 'ok' ? 'check' : st[s.id] === 'err' ? 'close' : s.icon);
</script>

{#snippet face(ic: string, name: string, state: string)}
  <span class="ico" aria-hidden="true"><Icon name={ic} /></span>
  <span class="tx"><b>{name}</b>{#if state}<small data-cut="ok">{state}</small>{/if}</span>
{/snippet}

{#if count && cap > 0}
  <div class="grp">
    <header class="gh"><h2 class="lbl" id="ctl-sc">Shortcuts</h2></header>
    <div class="tiles" role="group" aria-labelledby="ctl-sc">
      {#each tiles.slice(pg.from, pg.to) as t (t.k === 's' ? t.s.id : t.k)}
        {#if t.k === 's'}
          {@const s = t.s}
          {#if s.hold && !s.disabled}
            <HoldButton cls="ctile{s.offline ? ' dim' : ''}" label={`run ${s.label}`} onconfirm={() => go(s)}>{@render face(icon(s), s.short, s.sub)}</HoldButton>
          {:else}
            <button type="button" class="ctile press" class:on={on(s)} class:dim={s.offline} class:bad={st[s.id] === 'err'} disabled={!!s.disabled}
              aria-busy={st[s.id] === 'busy'} aria-label={s.label} title={s.disabled || undefined} onclick={() => go(s)}>{@render face(icon(s), s.short, s.sub)}</button>
          {/if}
        {:else if t.k === 'dnd'}
          <button type="button" class="ctile press" class:on={dnd} aria-pressed={dnd} onclick={() => toggleDND()}>{@render face('moon', 'Do Not Disturb', dnd ? 'On' : 'For an hour')}</button>
        {:else if t.k === 'coding'}
          <button type="button" class="ctile press" class:on={!!self?.codingMode?.on} aria-pressed={!!self?.codingMode?.on} onclick={() => toggleCoding()}>
            {@render face('leaf', 'Coding mode', codingText(self?.codingMode, true) || 'Off')}
          </button>
        {:else if t.k === 'lock' && self}
          <HoldButton cls="ctile" label="lock this PC" onconfirm={() => run(self, 'lock', {}, { toast: true })}>{@render face('lock', 'Lock PC', 'Hold')}</HoldButton>
        {/if}
      {/each}
      {#if pg.pages > 1}
        <button type="button" class="ctile press pager" aria-label={`More shortcuts, page ${pg.page + 1} of ${pg.pages}`} onclick={() => page++}>{@render face('chevron_right', 'More', `${pg.page + 1} of ${pg.pages}`)}</button>
      {/if}
    </div>
  </div>
{/if}
