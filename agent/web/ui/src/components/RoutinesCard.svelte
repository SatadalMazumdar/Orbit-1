<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Home's Routines card: the smart triggers (PROTOCOL 26) that ran here in the past day, "Away since 18:04" while
  // every phone that reported is away (GET /api/rules/log awaySince), and what runs next (Status.upcoming, 26.6).
  // A run pushes nothing, so the log is read every 30 s while the window shows, when it comes back, when Smart
  // triggers closes and just after a coming-up routine's time. A row opens its rule in Smart triggers.
  // No rules (or Smart triggers off): no card. Rules but nothing ran today: one quiet line.
  import { onMount } from 'svelte';
  import { slide } from 'svelte/transition';
  import Icon from './Icon.svelte';
  import { api } from '../lib/api';
  import { featureOn } from '../lib/features.svelte';
  import { comingUp, type Rule, type RuleRun } from '../lib/rules';
  import { NONE_RAN, SOON_MAX, awayLine, recentRuns, showCard } from '../lib/routines';
  import { devices, extra, now, selfId } from '../lib/store.svelte';
  import { openSheet, reduced, ui } from '../lib/ui.svelte';

  const POLL_MS = 30000;
  let rules = $state<Rule[] | null>(null), runs = $state<RuleRun[]>([]), awaySince = $state('');
  const on = $derived(featureOn('automation'));
  let inflight = false;
  async function load() {
    if (!on || inflight) return;
    inflight = true;
    try {
      const [r, l] = await Promise.all([api('/api/rules'), api('/api/rules/log')]);
      rules = Array.isArray(r?.rules) ? r.rules : [];
      runs = Array.isArray(l?.runs) ? l.runs : [];
      awaySince = typeof l?.awaySince === 'string' ? l.awaySince : '';
    } catch { /* keep the last */ } finally { inflight = false; }
  }
  onMount(() => {
    const vis = () => { if (document.visibilityState === 'visible') load(); };
    const t = setInterval(vis, POLL_MS);
    document.addEventListener('visibilitychange', vis);
    return () => { clearInterval(t); document.removeEventListener('visibilitychange', vis); };
  });
  $effect(() => { if (on) load(); });
  // Smart triggers closed: its rules may have changed
  let wasOpen = false;
  $effect(() => {
    const open = ui.sheet === 'rules';
    if (wasOpen && !open) load();
    wasOpen = open;
  });

  const t = $derived(extra.tick >= 0 ? now() : 0);
  const recent = $derived(recentRuns(runs, rules, t));
  const away = $derived(awayLine(awaySince, t));
  const upcoming = $derived(devices().find((d) => d.id === selfId())?.upcoming);
  const soon = $derived(comingUp(upcoming, t).slice(0, SOON_MAX));
  // a coming-up routine's time passed: read the log a moment later, it has probably just run
  $effect(() => {
    const next = Math.min(...(upcoming || []).map((u) => Date.parse(u.at)).filter((x) => Number.isFinite(x) && x > Date.now()));
    if (!Number.isFinite(next) || next - Date.now() > 3600e3) return;
    const id = setTimeout(load, next - Date.now() + 5000);
    return () => clearTimeout(id);
  });
  const open = (rule: string) => openSheet('rules', rule);
</script>

{#if showCard(on, rules, recent.length)}
  <section class="rt" transition:slide={{ duration: reduced() ? 0 : 180 }} aria-labelledby="rt-h">
    <div class="hd">
      <h2 id="rt-h" class="label">Routines</h2>
      {#if away}<span class="away"><Icon name="map_pin" size={13} />{away}</span>{/if}
    </div>
    {#if recent.length}
      <ul>
        {#each recent as r (r.key)}
          <li>
            <button type="button" class="row press" onclick={() => open(r.rule)} title={r.rule ? `Open ${r.name} in Smart triggers` : 'Open Smart triggers'}>
              <Icon name={r.failed ? 'alert' : r.icon} size={15} />
              <span class="tx">
                <span class="t">{r.name}</span>
                <span class="m">{r.what}{r.what ? ' · ' : ''}{r.when}</span>
                {#if r.failed}<span class="m bad">{r.failed}</span>{/if}
              </span>
            </button>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="none">{NONE_RAN}</p>
    {/if}
    {#if soon.length}
      <h3 class="label sub">Coming up</h3>
      <ul>
        {#each soon as u (u.rule + u.what)}
          <li>
            <button type="button" class="row press" onclick={() => open(u.rule)} title={`Open ${u.name} in Smart triggers`}>
              <Icon name="timer" size={15} />
              <span class="tx">
                <span class="t">{u.what} in {u.left}</span>
                <span class="m">{u.name}{u.note ? ` · ${u.note}` : ''}</span>
              </span>
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
{/if}

<style>
  .rt { margin: 14px 0 12px; padding: 12px 14px; border-radius: 14px; background: var(--surface); border: 1px solid var(--line); }
  .hd { display: flex; align-items: baseline; gap: 10px; flex-wrap: wrap; margin-bottom: 6px; }
  h2 { margin: 0; }
  .away { display: inline-flex; align-items: center; gap: 5px; margin-left: auto; font-size: var(--fs-meta); color: var(--text); }
  .away :global(.icon) { color: var(--live); }
  .sub { margin: 10px 0 4px; font-size: var(--fs-meta); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 2px; }
  .row { display: flex; align-items: center; gap: 10px; width: calc(100% + 16px); padding: 6px 8px; margin: 0 -8px; box-sizing: border-box; border-radius: 10px; color: var(--muted); text-align: left; min-width: 0; }
  .row:hover { background: var(--raised); }
  .row > :global(.icon) { flex: none; }
  .tx { display: grid; gap: 2px; flex: 1; min-width: 0; }
  .t { font-size: 13px; color: var(--text); overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .m { font-size: var(--fs-meta); color: var(--muted); overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .m.bad { color: var(--danger); }
  li:has(.bad) .row > :global(.icon) { color: var(--danger); }
  .none { margin: 0; font-size: 13px; color: var(--muted); }
</style>
