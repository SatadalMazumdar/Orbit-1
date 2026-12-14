<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Home's top, "Right now": one sentence chosen from the state (lib/glance.ts: what needs you first, else what is
  // worth knowing, else who is online), its buttons, and the other things worth knowing as small lines. Three
  // styles: a panel (title), a large greeting (greeting), one line (compact). At a glance sits beside the sentence
  // when the page puts it there (stats). A call is its own card (CallCard), inside the panel while it is the news.
  import { fly } from 'svelte/transition';
  import type { Snippet } from 'svelte';
  import CallCard from '../CallCard.svelte';
  import Icon from '../Icon.svelte';
  import { greeting, type Glance, type GlanceItem } from '../../lib/glance';
  import { runGlanceAct } from '../../lib/glanceact.svelte';
  import { openCustomise, reduced } from '../../lib/ui.svelte';
  import type { Call } from '../../lib/types';

  let { g, style = 'title', calls = [], hour, stats, needsShown = true }: { g: Glance; style?: string; calls?: (Call & { endedAt?: number })[]; hour: number; stats?: Snippet; needsShown?: boolean } = $props(); // needsShown: Needs you is on the page (else the count is only a line)

  const head = $derived(g.head);
  const call = $derived(head.kind === 'call' ? calls.find((c) => c.phoneId === head.device) : undefined);
  const more = $derived(g.needs.length);
  const sentence = (i: GlanceItem) => [i.lead, i.rest].filter(Boolean).join(' ');
  const ms = (n: number) => (reduced() ? 0 : n);
  const toNeeds = () => document.getElementById('hp-needs')?.scrollIntoView({ behavior: reduced() ? 'auto' : 'smooth', block: 'center' });
</script>

<section class="gl" aria-labelledby="gl-h">
 <div class="box s-{style} t-{head.tone}" class:has-stats={!!stats}>
  {#if style !== 'compact'}<span class="art" aria-hidden="true"></span>{/if}
  <div class="say">
    {#key head.key}
      <div class="swap" in:fly={{ y: 6, duration: ms(260) }}>
        {#if style === 'compact'}
          <h2 id="gl-h"><span class="dot" aria-hidden="true"></span><span class="lead">{head.lead}</span>{#if head.rest}{' '}<span class="rest">{head.rest}</span>{/if}{#if head.detail}<span class="dt">{head.detail}</span>{/if}</h2>
        {:else}
          <p class="eye">
            {#if style === 'greeting'}<span class="hi">{greeting(hour)}</span>{/if}
            {#if head.label}<span class="kind"><span class="dot" aria-hidden="true"></span>{head.label}</span>{/if}
          </p>
          {#if call}
            <h2 id="gl-h" class="sr">{sentence(head)}</h2>
            <CallCard {call} bare />
          {:else}
            <h2 id="gl-h"><span class="lead">{head.lead}</span>{#if head.rest}{' '}<span class="rest">{head.rest}</span>{/if}</h2>
            {#if head.detail}<p class="detail">{head.detail}</p>{/if}
          {/if}
        {/if}
        {#if head.acts.length && !call}
          <div class="acts">
            {#each head.acts as a, i (a.id)}
              <button type="button" class="btn press" class:sm={style === 'compact'} class:primary={i === 0 && style !== 'compact'} onclick={() => runGlanceAct(a)}><Icon name={a.icon} size={15} />{a.label}</button>
            {/each}
          </div>
        {/if}
      </div>
    {/key}
    {#if style !== 'compact' && (g.notes.length || more)}
      <ul class="notes" aria-label="Also">
        {#if more}
          <li><button type="button" class="note warn press" onclick={toNeeds} disabled={!needsShown}><Icon name="alert" size={14} /><span>{more === 1 ? '1 more thing needs you' : `${more} more things need you`}</span></button></li>
        {/if}
        {#each g.notes as n (n.key)}
          <li><button type="button" class="note press" class:warn={n.tone === 'warn'} onclick={() => n.acts[0] && runGlanceAct(n.acts[0])} disabled={!n.acts.length} title={n.detail || undefined}>
            <Icon name={n.icon} size={14} /><span><b>{n.lead}</b>{#if n.rest}{' '}{n.rest}{/if}</span>
          </button></li>
        {/each}
      </ul>
    {/if}
  </div>
  {#if stats}<div class="stats">{@render stats()}</div>{/if}
  <button type="button" class="ib sm cust press" onclick={openCustomise} aria-label="Customise Home" title="Customise Home"><Icon name="dashboard" size={16} /></button>
 </div>
</section>

<style>
  .gl { container-type: inline-size; min-width: 0; scroll-margin-top: 16px; }
  .box {
    --tone: var(--muted);
    position: relative; display: grid; gap: 20px 28px; align-items: center; isolation: isolate; overflow: hidden;
    padding: 22px 24px 22px; border-radius: var(--hp-r-top, 24px); background: var(--hp-panel, var(--surface)); border: 1px solid var(--hp-edge, transparent);
  }
  .t-urgent { --tone: var(--tint, var(--live)); }
  .t-good { --tone: var(--live); }
  .t-info { --tone: var(--tint, var(--live)); }
  .t-warn { --tone: var(--warn); }
  .t-bad { --tone: var(--bad); }
  /* the tone washes in from the corner the sentence starts in */
  .box::before {
    content: ''; position: absolute; inset: 0; z-index: -1; pointer-events: none;
    background: radial-gradient(90% 130% at 0% 0%, color-mix(in srgb, var(--tone) 13%, transparent), transparent 62%);
    transition: opacity var(--dur-smooth) ease-out;
  }
  .t-quiet::before { opacity: 0; }
  /* Orbit's rings, quietly, behind the far side */
  .art {
    position: absolute; z-index: -1; right: -150px; top: 50%; width: 520px; height: 520px; translate: 0 -50%; border-radius: 50%; pointer-events: none;
    background:
      radial-gradient(circle, transparent 0 calc(50% - 1px), color-mix(in srgb, var(--tone) 22%, var(--line)) calc(50% - 1px) 50%, transparent 50%) center / 46% 46% no-repeat,
      radial-gradient(circle, transparent 0 calc(50% - 1px), var(--line) calc(50% - 1px) 50%, transparent 50%) center / 72% 72% no-repeat,
      radial-gradient(circle, transparent 0 calc(50% - 1px), color-mix(in srgb, var(--line) 60%, transparent) calc(50% - 1px) 50%, transparent 50%) center / 100% 100% no-repeat;
    opacity: .8; mask-image: linear-gradient(to left, #000 30%, transparent 92%);
  }
  /* beside the numbers the rings go round them */
  .has-stats .art { display: none; }
  @container (min-width: 720px) { .has-stats .art { display: block; right: calc(19% - 245px); width: 560px; height: 560px; mask-image: radial-gradient(circle, #000 35%, transparent 72%); } }
  .say { min-width: 0; display: grid; gap: 14px; }
  .swap { display: grid; gap: 8px; min-width: 0; }
  .eye { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; font-size: var(--fs-meta); font-weight: 600; letter-spacing: .01em; color: var(--muted); min-height: 18px; }
  .kind { display: inline-flex; align-items: center; gap: 7px; color: color-mix(in srgb, var(--tone) 78%, var(--text)); }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--tone); box-shadow: 0 0 0 3px color-mix(in srgb, var(--tone) 20%, transparent); flex: none; }
  .t-urgent .eye .dot { animation: beat 1.6s ease-in-out infinite; }
  @keyframes beat { 50% { box-shadow: 0 0 0 6px color-mix(in srgb, var(--tone) 0%, transparent); } }
  h2 { font-size: clamp(22px, 4.4cqi, 34px); font-weight: 600; line-height: 1.12; letter-spacing: -.022em; text-wrap: balance; overflow-wrap: anywhere; max-width: 22em; }
  .lead { color: var(--text); }
  .rest { color: var(--muted); }
  .detail { color: var(--muted); font-size: var(--fs-body); max-width: 60ch; overflow-wrap: anywhere; }
  .acts { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 6px; }
  .acts .btn:not(.primary) { background: color-mix(in srgb, var(--text) 7%, transparent); }
  .acts .btn:not(.primary):hover { background: color-mix(in srgb, var(--text) 12%, transparent); }
  .notes { list-style: none; padding: 0; display: flex; flex-wrap: wrap; gap: 6px 8px; }
  .note {
    display: inline-flex; align-items: flex-start; gap: 7px; max-width: 100%; padding: 6px 11px 6px 9px; border-radius: 12px; text-align: left;
    font-size: 13px; line-height: 1.3; color: var(--muted); background: color-mix(in srgb, var(--text) 5%, transparent); border: 1px solid color-mix(in srgb, var(--text) 6%, transparent);
  }
  .note :global(.icon) { margin-top: 2px; flex: none; }
  .note span { min-width: 0; overflow-wrap: anywhere; }
  .note b { font-weight: 500; color: var(--text); }
  .note:hover:not(:disabled) { background: color-mix(in srgb, var(--text) 9%, transparent); color: var(--text); }
  .note.warn :global(.icon) { color: var(--warn); }
  .stats { min-width: 0; }
  .cust { position: absolute; top: 10px; right: 10px; color: var(--faint); }
  .has-stats .cust { top: 6px; right: 6px; }
  @container (min-width: 720px) {
    .has-stats { grid-template-columns: minmax(0, 1fr) minmax(300px, 38%); }
    .box:not(.s-compact) { padding: 28px 30px; }
  }

  /* Large: the greeting and a sentence with room around it */
  .s-greeting { padding-block: 30px 28px; }
  .s-greeting h2 { font-size: clamp(26px, 5.6cqi, 52px); line-height: 1.06; letter-spacing: -.03em; max-width: 18em; }
  .s-greeting .hi { font-size: var(--fs-body); font-weight: 500; color: var(--muted); }
  .s-greeting .detail { font-size: var(--fs-label); }
  @container (min-width: 720px) { .s-greeting { padding-block: 44px 40px; } .s-greeting .swap { gap: 12px; } }

  /* One line: the sentence, its detail and its buttons in a row */
  .s-compact { padding: 4px 40px 12px 0; border: 0; border-bottom: 1px solid var(--line); border-radius: 0; background: none; overflow: visible; gap: 8px; }
  .s-compact::before { display: none; }
  .s-compact .say { gap: 0; }
  .s-compact .swap { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 14px; }
  .s-compact h2 { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 6px; font-size: var(--fs-label); letter-spacing: -.005em; line-height: 1.35; max-width: none; flex: 1 1 16em; }
  .s-compact h2 .dot { align-self: center; margin-right: 4px; }
  .s-compact .dt { font-weight: 400; font-size: 13px; color: var(--faint); margin-left: 6px; }
  .s-compact .acts { margin: 0; }
  .s-compact .cust { top: 0; right: 0; }
</style>
