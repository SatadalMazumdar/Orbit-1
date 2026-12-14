<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Control screen: a small drawing of the screen as the layout has it (PROTOCOL 55.2) — its theme's
  // colours, the line on top, the columns and their blocks in order, a few agent cards — on a wide display and on a
  // tall one (portrait order). Drawn, not rendered: nothing in it is live.
  import { BLOCK_NAMES, columnParts, gridColumns, portraitOrder, themeOf, themeVars, type Block, type Layout } from '../lib/controllayout';
  import { LEVEL_COLORS } from '../lib/controlalert';
  import { isLight } from '../lib/control';

  let { layout }: { layout: Layout } = $props();
  const vars = $derived(themeVars(layout));
  const theme = $derived(themeOf(layout.theme));
  const light = $derived(vars['--bg'] ? isLight(vars['--bg']) : !!theme.light);
  const grow = (b: Block) => (b === 'agents' ? 2.2 : b === 'media' || b === 'notifications' || b === 'shortcuts' || b === 'home' ? 1 : 0);
  const size = (b: Block) => (b === 'clock' ? 3.4 : b === 'voice' || b === 'volume' || b === 'status' ? 2.6 : b === 'phones' ? 3.6 : 3);
  const blocks = (c: Layout['columns'][number]) => columnParts(c).map((p) => (p.kind === 'deck' ? (p.groups.length > 1 ? 'shortcuts' : p.groups[0]) : p.block) as Block);
  const deckName = (c: Layout['columns'][number], b: Block) => (b === 'shortcuts' && c.blocks.includes('home') && c.blocks.includes('shortcuts') ? 'Shortcuts and Home' : BLOCK_NAMES[b]);
  const order = $derived(portraitOrder(layout).filter((b, i, l) => !(b === 'home' && l.includes('shortcuts'))));
  const lv = (l: 'turn' | 'done' | 'working') => (l === 'working' ? undefined : LEVEL_COLORS[l][light ? 'light' : 'dark']);
</script>

{#snippet block(b: Block, name: string)}
  <div class="b b-{b}" style:flex-grow={grow(b)} style:--h={size(b)}>
    {#if b === 'agents'}
      <span class="nm">{name}</span>
      <span class="cards">{#each ['turn', 'working', 'done'] as const as l (l)}<i style:--lc={lv(l)} class:lit={l !== 'working'}></i>{/each}</span>
    {:else if b === 'clock'}<span class="ck">12:45</span>
    {:else}<span class="nm">{name}</span>
      {#if b === 'shortcuts' || b === 'home'}<span class="tiles">{#each Array(8) as _, i (i)}<i></i>{/each}</span>
      {:else if b === 'notifications'}<span class="lines">{#each Array(5) as _, i (i)}<i></i>{/each}</span>
      {:else if b === 'media'}<span class="art"><i></i><i></i></span>{/if}
    {/if}
  </div>
{/snippet}

<div class="pv" class:light style:--bg={vars['--bg']} style:--surface={vars['--surface']} style:--text={vars['--text']} style:--muted={vars['--muted']} style:--accent={vars['--accent']}>
  <figure class="scr wide" aria-label="The control screen on a wide display">
    <div class="top"><i class="dot" style:--lc={lv('turn')}></i><span class="att">Claude Code in orbit needs you</span><span class="tm">12:45</span></div>
    <div class="cols" style:--cols={gridColumns(layout)}>
      {#each layout.columns as c, i (i)}
        <div class="col">{#each blocks(c) as b (b)}{@render block(b, deckName(c, b))}{/each}</div>
      {/each}
    </div>
  </figure>
  <figure class="scr tall" aria-label="The control screen on a tall display">
    <div class="top"><i class="dot" style:--lc={lv('turn')}></i><span class="tm">12:45</span></div>
    <div class="col">{#each order as b (b)}{@render block(b, b === 'shortcuts' && order.includes('home') ? 'Shortcuts and Home' : BLOCK_NAMES[b])}{/each}</div>
  </figure>
</div>

<style>
  .pv {
    --bg: #09090b; --surface: #131316; --text: #fafafa; --muted: #a1a1aa; --accent: #fafafa;
    display: flex; gap: 18px; align-items: flex-end; justify-content: center; padding: 16px 14px; overflow: hidden;
  }
  .scr {
    margin: 0; display: flex; flex-direction: column; gap: 5px; padding: 7px; border-radius: 10px; background: var(--bg); color: var(--text);
    box-shadow: 0 0 0 1px color-mix(in srgb, var(--text) 12%, transparent), 0 8px 24px -12px #000; font-size: 7px; line-height: 1.2; overflow: hidden;
  }
  .wide { flex: 1; min-width: 0; max-width: 480px; aspect-ratio: 16 / 9; }
  .tall { flex: none; width: 96px; aspect-ratio: 9 / 16; }
  .top { display: flex; align-items: center; gap: 4px; height: 12px; flex: none; padding: 0 5px; border-radius: 6px; background: color-mix(in srgb, var(--lc, var(--text)) 14%, transparent); }
  .dot { width: 6px; height: 6px; border-radius: 50%; background: var(--lc, var(--muted)); flex: none; }
  .att { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; font-weight: 600; }
  .tm { margin-left: auto; color: var(--muted); font-variant-numeric: tabular-nums; }
  .cols { flex: 1; min-height: 0; display: grid; grid-template-columns: var(--cols); gap: 5px; }
  .col { display: flex; flex-direction: column; gap: 4px; min-width: 0; min-height: 0; flex: 1; }
  .b {
    flex: 0 0 calc(var(--h) * 6px); min-height: 0; display: flex; flex-direction: column; gap: 3px; padding: 3px 4px; border-radius: 4px; overflow: hidden;
    background: color-mix(in srgb, var(--surface) 80%, var(--text) 5%); box-shadow: inset 0 0 0 0.5px color-mix(in srgb, var(--text) 10%, transparent);
  }
  .nm { color: var(--muted); white-space: nowrap; overflow: hidden; }
  .b-agents { background: transparent; box-shadow: none; padding: 0; }
  .cards { flex: 1; display: flex; flex-direction: column; gap: 3px; }
  .cards i { flex: 1; border-radius: 3px; background: color-mix(in srgb, var(--surface) 80%, var(--text) 6%); box-shadow: inset 0 0 0 0.5px color-mix(in srgb, var(--text) 10%, transparent); }
  .cards i.lit { box-shadow: inset 0 0 0 1px var(--lc); background: color-mix(in srgb, var(--lc) 10%, var(--surface)); }
  .tiles { flex: 1; min-height: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(14px, 1fr)); grid-auto-rows: 14px; gap: 3px; overflow: hidden; }
  .tiles i, .lines i, .art i { border-radius: 2px; background: color-mix(in srgb, var(--text) 9%, transparent); }
  .tiles i:first-child { background: color-mix(in srgb, var(--accent) 55%, transparent); }
  .lines { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 3px; overflow: hidden; }
  .lines i { flex: none; height: 9px; }
  .art { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 3px; }
  .art i:first-child { flex: 1; max-height: 40px; aspect-ratio: 1; align-self: flex-start; }
  .art i:last-child { height: 3px; flex: none; }
  .ck { font-size: 15px; font-weight: 500; letter-spacing: -0.03em; }
  .b-clock { background: transparent; box-shadow: none; justify-content: center; }
  .tall .ck { font-size: 12px; }
  .tall { font-size: 6px; }
  .tall .b { flex-basis: calc(var(--h) * 4.6px); padding: 2px 4px; }
  .tall .b-agents { min-height: 34%; }
  .tall .tiles { grid-auto-rows: 10px; }
</style>
