<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Home's "Needs you": what the glance didn't make its headline but still needs you (lib/glance.ts), each with
  // its buttons. Nothing does: no section.
  import Icon from '../Icon.svelte';
  import type { GlanceItem } from '../../lib/glance';
  import { runGlanceAct } from '../../lib/glanceact.svelte';

  let { items, flat = false }: { items: GlanceItem[]; flat?: boolean } = $props();
</script>

{#if items.length}
  <section class="nd" class:flat class:one={items.length === 1} id="hp-needs" aria-labelledby="nd-h">
    <h2 id="nd-h" class="label">Needs you</h2>
    <ul>
      {#each items as n (n.key)}
        <li class="t-{n.tone}">
          <span class="ic" aria-hidden="true"><Icon name={n.icon} size={16} /></span>
          <div class="tx">
            <p class="s"><b>{n.lead}</b>{#if n.rest}{' '}{n.rest}{/if}</p>
            {#if n.detail}<p class="d">{n.detail}</p>{/if}
            {#if n.acts.length}
              <div class="acts">{#each n.acts as a (a.id)}<button type="button" class="btn sm press" onclick={() => runGlanceAct(a)}><Icon name={a.icon} size={14} />{a.label}</button>{/each}</div>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  .nd { min-width: 0; container-type: inline-size; scroll-margin-top: 16px; }
  h2 { margin-bottom: 8px; }
  ul { list-style: none; padding: 0; display: grid; gap: 8px; grid-template-columns: repeat(auto-fill, minmax(min(280px, 100%), 1fr)); }
  li {
    --tone: var(--warn);
    display: flex; gap: 12px; padding: 12px 14px; border-radius: var(--hp-r, 16px); min-width: 0;
    background: linear-gradient(color-mix(in srgb, var(--tone) 7%, transparent), color-mix(in srgb, var(--tone) 7%, transparent)), var(--hp-panel, var(--surface));
    border: 1px solid color-mix(in srgb, var(--tone) 22%, var(--hp-edge, transparent));
  }
  .t-urgent { --tone: var(--tint, var(--live)); }
  .t-bad { --tone: var(--bad); }
  .t-quiet, .t-info, .t-good { --tone: var(--muted); }
  .ic { display: grid; place-items: center; width: 32px; height: 32px; border-radius: 10px; flex: none; color: var(--tone); background: color-mix(in srgb, var(--tone) 14%, transparent); }
  .tx { display: grid; gap: 2px; min-width: 0; flex: 1; }
  .s { font-size: var(--fs-body); color: var(--muted); line-height: 1.35; overflow-wrap: anywhere; }
  .s b { font-weight: 600; color: var(--text); }
  .d { font-size: var(--fs-meta); color: var(--muted); overflow-wrap: anywhere; }
  .acts { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 8px; }
  .acts .btn { background: color-mix(in srgb, var(--text) 8%, transparent); }
  .acts .btn:hover { background: color-mix(in srgb, var(--text) 13%, transparent); }
  /* one thing across a wide column: a band, its buttons at the end */
  .one ul { grid-template-columns: minmax(0, 1fr); }
  @container (min-width: 560px) {
    .one:not(.flat) li { align-items: center; }
    .one:not(.flat) .tx { grid-template-columns: minmax(0, 1fr) auto; column-gap: 16px; align-items: center; }
    .one:not(.flat) .s, .one:not(.flat) .d { grid-column: 1; }
    .one:not(.flat) .acts { grid-column: 2; grid-row: 1 / span 2; margin: 0; flex-wrap: nowrap; }
  }
  .flat ul { gap: 0; grid-template-columns: 1fr; }
  .flat li { border: 0; border-top: 1px solid var(--line); border-radius: 0; background: none; padding: 10px 0; }
  .flat .tx { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 12px; }
  .flat .s { flex: 1 1 16em; }
  .flat .acts { margin: 0; }
  .flat .ic { width: 26px; height: 26px; border-radius: 8px; }
</style>
