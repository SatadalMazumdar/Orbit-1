<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The control screen's shortcuts: Home's shortcuts in Home's order (lib/shortcuts.svelte.ts), big tiles, run by the
  // agent as the island runs them (POST /api/app/control {op:"shortcut"}): a PC's screen or an app opens in the Orbit
  // window, not on this small display. The ones that need a hold on Home need it here too.
  import HoldButton from '../HoldButton.svelte';
  import Icon from '../Icon.svelte';
  import { runControlShortcut } from '../../lib/control';
  import { shortcutList, type Shortcut } from '../../lib/shortcuts.svelte';
  import { toast } from '../../lib/ui.svelte';

  const list = $derived(shortcutList());
  let st = $state<Record<string, 'busy' | 'ok' | 'err'>>({});
  async function go(s: Shortcut) {
    if (s.disabled || st[s.id] === 'busy') return;
    st[s.id] = 'busy';
    try { await runControlShortcut(s.id); st[s.id] = 'ok'; } catch (e) { st[s.id] = 'err'; toast((e as Error).message, { error: true }); }
    setTimeout(() => { if (st[s.id] !== 'busy') delete st[s.id]; }, 1600);
  }
  const icon = (s: Shortcut) => (st[s.id] === 'ok' ? 'check' : st[s.id] === 'err' ? 'close' : s.icon);
</script>

{#snippet body(s: Shortcut)}
  <span class="ic" aria-hidden="true"><Icon name={icon(s)} size={22} /></span>
  <span class="tx"><b>{s.short}</b>{#if s.sub}<small>{s.sub}</small>{/if}</span>
{/snippet}

{#if list.length}
  <section class="sec wide" aria-labelledby="ctl-sc">
    <h2 id="ctl-sc">Shortcuts</h2>
    <div class="tiles">
      {#each list as s (s.id)}
        {#if s.hold && !s.disabled}
          <HoldButton cls="ctile{s.offline ? ' dim' : ''}" label={`run ${s.label}`} onconfirm={() => go(s)}>{@render body(s)}</HoldButton>
        {:else}
          <button type="button" class="ctile press" class:dim={s.offline} class:bad={st[s.id] === 'err'} disabled={!!s.disabled}
            aria-busy={st[s.id] === 'busy'} aria-label={s.label} title={s.disabled || undefined} onclick={() => go(s)}>{@render body(s)}</button>
        {/if}
      {/each}
    </div>
  </section>
{/if}
