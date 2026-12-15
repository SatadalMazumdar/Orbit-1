<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The agents block (PROTOCOL 55.3): one card per running agent session (lib/controlagents.ts cards): who and in
  // which folder, its state in words with a glyph (colour is never the only sign), what it is doing or asks (one
  // line; Privacy mode hides it), for how long, and its plan's progress only when the agent wrote one. The cards
  // share the block as agentGrid says: one is a hero, two or three equal cards, more a grid whose places don't move,
  // and from seven on the finished and idle ones fold into a row of chips; what has no room is counted ("+3 more").
  // A card that waits for an answer opens the question full screen (CtlTakeover answers it); one that only its
  // terminal can answer says so. A card with an alert that wasn't seen yet carries its level's mark.
  // No agents: one quiet line, and the block gives its room to the others (empty).
  import Icon from '../Icon.svelte';
  import { showMsg } from '../../lib/agentmsg.svelte';
  import { LEVEL_COLORS, cardLevel } from '../../lib/controlalert';
  import { agentGrid, sinceText, summary, type Card } from '../../lib/controlagents';
  import type { Level } from '../../lib/controllayout';

  let { list, now, marks, hidden = false, light = false, tall = false, empty = $bindable(false) }: {
    list: Card[]; now: number; marks: Map<string, Level>; hidden?: boolean; light?: boolean; tall?: boolean; empty?: boolean;
  } = $props();

  let box = $state<HTMLElement>(), w = $state(0), h = $state(0), u = $state(16);
  // the box is there only while there are cards: measured from when it appears
  $effect(() => {
    const b = box;
    if (!b) return;
    const read = () => { u = parseFloat(getComputedStyle(b).fontSize) || 16; w = b.clientWidth; h = b.clientHeight; };
    const ro = new ResizeObserver(read);
    ro.observe(b);
    read();
    return () => ro.disconnect();
  });
  $effect(() => { empty = !list.length; });

  const byId = $derived(new Map(list.map((c) => [c.id, c])));
  const g = $derived(agentGrid(w, h, u, list.map((c) => ({ id: c.id, quiet: c.state === 'done' || c.state === 'idle', hot: c.state === 'turn' || c.state === 'caution' })), tall));
  const head = $derived(summary(list));
  const ICON: Record<Card['state'], string> = { working: '', turn: 'help', caution: 'alert', done: 'check', idle: 'pause' };
  const icon = (c: Card) => (c.calling ? 'call' : ICON[c.state]);
  const tone = (c: Card): Level | '' => cardLevel(c) || '';
  const col = (l: Level | '') => (l ? LEVEL_COLORS[l][light ? 'light' : 'dark'] : undefined);
  // Privacy mode: no text of what an agent says or asks
  const line = (c: Card) => (hidden ? '' : c.line);
  function open(c: Card) { if (c.ask) showMsg(c.ask.id); }
  const moreTone = $derived(g.more.map((id) => byId.get(id)).filter((c): c is Card => !!c));
</script>

{#snippet glyph(c: Card, big = false)}
  {@const t = tone(c)}
  <span class="gl {c.state}" class:big class:urgent={c.urgent} style:--lc={col(t)} aria-hidden="true">
    {#if c.state === 'working'}<i class="spin"></i>{:else}<Icon name={icon(c)} />{/if}
  </span>
{/snippet}

{#snippet card(c: Card)}
  {@const mark = marks.get(c.id)}
  {@const since = sinceText(c, now)}
  {@const ln = line(c)}
  {@const plan = c.progress ? `${c.progress.done} of ${c.progress.total}` : ''}
  {@const roomy = g.size === 'lg' || g.size === 'hero'}
  <button type="button" class="card {g.size} {c.state}" class:mark={!!mark} class:ask={!!c.ask} style:--mk={col(mark || '')}
    onclick={() => open(c)} tabindex={c.ask ? 0 : -1} aria-label={`${c.agent}${c.project ? ` in ${c.project}` : ''}: ${c.label}${plan ? `, ${plan} steps` : ''}${since ? `, ${since}` : ''}`}>
    <div class="top">
      {@render glyph(c, g.size === 'hero')}
      <div class="who" data-unit>
        <b>{c.agent}</b>{#if c.project}<span class="proj">{c.project}</span>{/if}
      </div>
      {#if g.size === 'sm'}<span class="tag" style:color={col(tone(c))}>{c.label}</span>{:else if g.size !== 'xs'}<span class="when">{since}</span>{/if}
    </div>
    {#if g.size === 'xs'}
      <p class="state"><span style:color={col(tone(c))}>{c.label}</span>{#if since}<span class="when">{since}</span>{/if}</p>
    {:else}
      {#if g.size !== 'sm'}<p class="state" style:color={col(tone(c))}>{c.label}{#if plan && !roomy}<span class="muted">· {plan}</span>{/if}{#if c.muted}<span class="muted">· muted</span>{/if}</p>{/if}
      {#if ln}<p class="line" data-cut="ok">{ln}</p>{/if}
      {#if roomy}
        <div class="foot">
          {#if c.progress}
            <div class="prog" role="progressbar" aria-valuemin="0" aria-valuemax={c.progress.total} aria-valuenow={c.progress.done}>
              <span class="bar"><i style:--p={c.progress.done / c.progress.total}></i></span><small>{c.progress.done} of {c.progress.total} steps</small>
            </div>
          {:else if c.state === 'working'}
            <span class="busy" aria-hidden="true"><i></i></span>
          {:else if c.ask}
            <span class="hint" style:color={col(tone(c))}>Tap to answer <Icon name="chevron_right" /></span>
          {:else if c.terminal}
            <span class="hint"><Icon name="terminal" /> Answer in its terminal</span>
          {/if}
        </div>
      {/if}
    {/if}
    {#if c.progress && !roomy}<span class="plan" aria-hidden="true"><i style:--p={c.progress.done / c.progress.total}></i></span>{/if}
  </button>
{/snippet}

<section class="agents" class:empty={!list.length} class:tall aria-label="Agents">
  <header class="gh"><h2 class="lbl">Agents</h2>{#if head}<span class="sum">{head}</span>{/if}</header>
  {#if !list.length}
    <p class="none">No agents running</p>
  {:else}
    <div class="box" bind:this={box}>
      {#if g.main.length || g.rest.length}
        <div class="grid" style:--cols={g.cols} style:--row={`${g.row}px`}>
          {#each g.main as id (id)}{@const c = byId.get(id)}{#if c}{@render card(c)}{/if}{/each}
          {#if g.more.length}
            <div class="card more {g.size}">
              <b>+{g.more.length} more</b>
              <span class="dots" aria-hidden="true">{#each moreTone.slice(0, 12) as c (c.id)}<i style:--lc={col(tone(c))} class:on={!!tone(c)}></i>{/each}</span>
            </div>
          {/if}
        </div>
        {#if g.rest.length}
          <ul class="rest" aria-label="Finished and idle">
            {#each g.rest.slice(0, g.restShown) as id (id)}
              {@const c = byId.get(id)}
              {#if c}<li class:mark={marks.has(c.id)} style:--mk={col(marks.get(c.id) || '')}>{@render glyph(c)}<span>{c.agent} · {c.project || c.label}</span></li>{/if}
            {/each}
            {#if g.rest.length > g.restShown}<li class="n"><span>+{g.rest.length - g.restShown}</span></li>{/if}
          </ul>
        {/if}
      {/if}
    </div>
  {/if}
</section>

<style>
  .agents { display: flex; flex-direction: column; flex: 2 1 0; min-width: 0; min-height: 0; }
  .agents.empty { flex: none; }
  .agents.empty .gh { display: none; }
  .gh { gap: 0.8em; }
  .agents { container-type: inline-size; }
  @container (max-width: 26em) { .sum { display: none; } } /* narrow: the line on top says it */
  .sum { margin-left: auto; font-size: 0.82em; color: var(--muted); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .none { display: flex; align-items: center; gap: 0.6em; height: 2.3em; }
  .none::before { content: ''; width: 0.5em; height: 0.5em; border-radius: 50%; background: var(--faint); }
  .box { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 0.7em; }
  .grid { display: grid; grid-template-columns: repeat(var(--cols), minmax(0, 1fr)); grid-auto-rows: var(--row); gap: 0.7em; align-content: start; }

  /* a card: quiet by default; colour only for what needs you */
  .card {
    position: relative; display: flex; flex-direction: column; gap: 0.3em; min-width: 0; height: 100%; overflow: hidden; padding: 0.9em 1.05em;
    border-radius: var(--r-card, 1.4em); text-align: left; color: var(--text); background: var(--tile); box-shadow: var(--edge); cursor: default;
  }
  .card.ask { cursor: pointer; }
  .card.mark { box-shadow: inset 0 0 0 0.14em var(--mk), var(--edge); background: color-mix(in srgb, var(--mk) 9%, var(--tile)); }
  .card.turn.mark, .card.caution.mark { animation: none; }
  .top { display: flex; align-items: center; gap: 0.65em; min-width: 0; }
  .who { display: flex; flex-wrap: wrap; align-items: baseline; column-gap: 0.45em; min-width: 0; flex: 1; line-height: 1.2; }
  .who b { font-size: 1.05em; font-weight: 600; overflow-wrap: anywhere; }
  .proj { font-size: 0.92em; color: var(--muted); overflow-wrap: anywhere; }
  .when { flex: none; font-size: 0.8em; color: var(--faint); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .state { margin: 0.15em 0 0; font-size: 1.12em; font-weight: 650; letter-spacing: -0.005em; color: var(--muted); }
  .card.working .state { color: var(--text); }
  .muted { margin-left: 0.35em; font-weight: 400; color: var(--faint); font-variant-numeric: tabular-nums; }
  .line {
    flex: none; margin: 0; font-size: 0.98em; line-height: 1.35; color: color-mix(in srgb, var(--text) 78%, transparent); min-width: 0; overflow: hidden; overflow-wrap: anywhere;
    display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical;
  }
  /* one line: as much of it as fits (a step like "Write · migrations/0042_users.sql" never breaks after its dot) */
  .card.sm .line, .card.md .line { display: block; white-space: nowrap; text-overflow: ellipsis; overflow-wrap: normal; }
  .foot { flex: none; margin-top: auto; min-height: 1.4em; display: flex; align-items: flex-end; }
  .foot > * { flex: 1; }
  .hint { display: flex; align-items: center; gap: 0.35em; font-size: 0.84em; font-weight: 600; color: var(--muted); }
  .hint :global(svg.icon) { width: 1.05em; height: 1.05em; }

  /* the state glyph: a ring that turns while it works, else its icon in the level's colour */
  .gl {
    display: grid; place-items: center; flex: none; width: 2.1em; height: 2.1em; border-radius: 50%;
    background: color-mix(in srgb, var(--lc, var(--text)) 14%, transparent); color: var(--lc, var(--muted));
  }
  .gl :global(svg.icon) { width: 1.05em; height: 1.05em; }
  .gl.big { width: 2.8em; height: 2.8em; }
  .gl.big :global(svg.icon) { width: 1.35em; height: 1.35em; }
  .gl.working { background: var(--wash); }
  .gl.idle { background: var(--wash); color: var(--faint); }
  .spin {
    width: 52%; height: 52%; border-radius: 50%; border: 0.16em solid color-mix(in srgb, var(--text) 16%, transparent); border-top-color: var(--accent);
    animation: spin 1.6s linear infinite;
  }
  @keyframes spin { to { transform: rotate(1turn); } }

  /* the agent's own plan: a thin bar and "3 of 7"; without one, a calm sweep (no made-up percentage) */
  .prog { display: flex; align-items: center; gap: 0.6em; }
  .bar { position: relative; flex: 1; height: 0.3em; border-radius: 1em; background: var(--wash); overflow: hidden; }
  .bar i { position: absolute; inset: 0; transform-origin: left; transform: scaleX(var(--p)); background: var(--accent); border-radius: inherit; }
  .prog small { font-size: 0.78em; color: var(--muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .busy { position: relative; display: block; height: 0.3em; border-radius: 1em; background: var(--wash); overflow: hidden; }
  .busy i { position: absolute; inset: 0; width: 30%; border-radius: inherit; background: color-mix(in srgb, var(--accent) 55%, transparent); animation: sweep 2.4s ease-in-out infinite; }
  @keyframes sweep { from { transform: translateX(-100%); } to { transform: translateX(340%); } }

  /* sizes */
  .card.hero { padding: 1.5em 1.7em; gap: 0.55em; }
  .card.hero .who b { font-size: 1.55em; }
  .card.hero .proj { font-size: 1.25em; }
  .card.hero .when { font-size: 0.95em; }
  .card.hero .state { font-size: 1.6em; margin-top: 0.3em; }
  .card.hero .line { font-size: 1.25em; -webkit-line-clamp: 3; line-clamp: 3; }
  .card.hero .hint { font-size: 1em; }
  .card.hero .bar, .card.hero .busy { height: 0.4em; }
  .card.lg .who b { font-size: 1.15em; }
  .card.lg .state { font-size: 1.3em; }
  .card.sm { padding: 0.65em 0.9em; gap: 0.25em; justify-content: center; }
  .tag { flex: none; font-size: 0.86em; font-weight: 650; white-space: nowrap; }
  .card.sm .gl { width: 1.8em; height: 1.8em; }
  .card.md .gl { width: 1.9em; height: 1.9em; }
  .card.md { gap: 0.2em; }
  /* a smaller card: the plan is a line along its lower edge (and "3 of 7" after the state where there is a row for it) */
  .plan { position: absolute; left: 0; right: 0; bottom: 0; height: 0.24em; background: var(--wash); }
  .plan i { position: absolute; inset: 0; transform-origin: left; transform: scaleX(var(--p)); background: var(--accent); border-radius: 0 1em 1em 0; }
  .card.md .state { font-size: 1.02em; margin: 0; line-height: 1.25; }
  .card.md .who { line-height: 1.12; }
  .card.xs { flex-direction: row; align-items: center; padding: 0 0.9em; gap: 0.6em; }
  .card.xs .top { flex: 1; }
  .card.xs .gl { width: 1.7em; height: 1.7em; }
  .card.xs .who { flex-wrap: nowrap; }
  .card.xs .who b, .card.xs .proj { white-space: nowrap; overflow-wrap: normal; }
  .card.xs .state { display: flex; gap: 0.6em; align-items: baseline; flex: none; margin: 0; font-size: 0.9em; }

  .card.more { align-items: center; justify-content: center; gap: 0.5em; color: var(--muted); }
  .card.more.xs { flex-direction: row; }
  .card.more b { font-size: 1em; font-weight: 600; }
  .dots { display: flex; flex-wrap: wrap; justify-content: center; gap: 0.3em; }
  .dots i { width: 0.5em; height: 0.5em; border-radius: 50%; background: var(--faint); }
  .dots i.on { background: var(--lc); }

  /* the finished and idle ones, folded */
  .rest { list-style: none; display: flex; gap: 0.5em; margin: 0; padding: 0; flex: none; min-width: 0; overflow: hidden; }
  .rest li { display: flex; align-items: center; gap: 0.45em; flex: none; height: 2.6em; padding: 0 0.85em 0 0.3em; border-radius: 1.3em; background: var(--tile); box-shadow: var(--edge); }
  .rest li.mark { box-shadow: inset 0 0 0 0.12em var(--mk); }
  .rest li .gl { width: 2em; height: 2em; }
  .rest li span { font-size: 0.84em; color: var(--muted); white-space: nowrap; }
  .rest li.n { padding: 0 0.9em; }

  @media (prefers-reduced-motion: reduce) { .spin, .busy i { animation: none; } .busy i { width: 100%; opacity: 0.35; } }
  :global(.ctl.calm) .spin, :global(.ctl.calm) .busy i { animation: none; }
</style>
