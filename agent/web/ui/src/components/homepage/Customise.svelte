<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Customise Home: pick a look (drawn small), the colour, then reorder the sections, switch one off and choose how
  // each is drawn. It stands where the device panel does (over Home in a narrow window), so the page beside it is
  // the preview: every change is saved and shown at once (lib/homelook.svelte.ts). Drag a section by its grip, or use
  // Move up / Move down. Right now always leads.
  import { flip } from 'svelte/animate';
  import { onMount } from 'svelte';
  import Icon from '../Icon.svelte';
  import LookPreview from './LookPreview.svelte';
  import { api } from '../../lib/api';
  import { BLOCKS, LOOKS, blockDef, customised, styleLabel, type BlockId } from '../../lib/homelook';
  import { home, moveBlock, moveBlockTo, pickLook, resetLook, setBlockOn, setBlockStyle } from '../../lib/homelook.svelte';
  import { host } from '../../lib/session.svelte';
  import { applyConfig, live } from '../../lib/store.svelte';
  import { PALETTES, applyTheme, sysAccent, themeOf } from '../../lib/theme.svelte';
  import { closeCustomise, reduced, toast } from '../../lib/ui.svelte';

  const layout = $derived(home.layout);
  const changed = $derived(customised(layout));
  const th = $derived(themeOf(live.config));
  let said = $state(''); // for screen readers: what a move did
  let el: HTMLElement;
  onMount(() => {
    const from = document.activeElement as HTMLElement | null;
    el.querySelector<HTMLElement>('[role="radio"][aria-checked="true"]')?.focus({ preventScroll: true });
    return () => { if (from?.isConnected) from.focus({ preventScroll: true }); };
  });

  // the colour is the theme's (Settings → Appearance, PROTOCOL 34): the same value, changed from here too
  async function setPalette(id: string) {
    const before = th, next = { ...th, palette: id };
    applyTheme(next);
    applyConfig({ theme: next });
    try { await api('/api/config', { method: 'PUT', body: { theme: next } }); }
    catch (e) { applyTheme(before); applyConfig({ theme: before }); toast((e as Error).message, { error: true }); }
  }

  function step(id: BlockId, by: number) {
    moveBlock(id, by);
    const at = home.layout.blocks.findIndex((s) => s.id === id);
    said = `${blockDef(id).label}: place ${at + 1} of ${home.layout.blocks.length}`;
    // the button under the finger moved with its row: keep the focus on it
    requestAnimationFrame(() => el.querySelector<HTMLElement>(`[data-row="${id}"] [data-by="${by}"]:not(:disabled)`)?.focus() ?? el.querySelector<HTMLElement>(`[data-row="${id}"] [data-by]:not(:disabled)`)?.focus());
  }

  // ---- dragging a row by its grip: the list reorders under the pointer ----
  let drag = $state<BlockId | ''>('');
  function grab(e: PointerEvent, id: BlockId) {
    if (e.button !== 0) return;
    e.preventDefault();
    drag = id;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  }
  function dragMove(e: PointerEvent) {
    if (!drag) return;
    const rows = [...el.querySelectorAll<HTMLElement>('[data-row]')];
    const from = rows.findIndex((r) => r.dataset.row === drag);
    if (from < 1) return;
    // the row whose middle the pointer has passed
    let to = from;
    for (let i = 1; i < rows.length; i++) {
      const b = rows[i].getBoundingClientRect(), mid = b.top + b.height / 2;
      if (i < from && e.clientY < mid) { to = i; break; }
      if (i > from && e.clientY > mid) to = i;
    }
    if (to !== from) moveBlockTo(from, to);
  }
  const drop = () => { drag = ''; };
</script>

<section class="cz" aria-labelledby="cz-h" bind:this={el}>
  <header>
    <h2 id="cz-h">Customise Home</h2>
    <button type="button" class="btn sm press" onclick={closeCustomise}>Done</button>
  </header>

  <h3 class="label" id="cz-look">Look</h3>
  <div class="looks" role="radiogroup" aria-labelledby="cz-look">
    {#each LOOKS as l (l.id)}
      <button type="button" role="radio" class="look press" aria-checked={layout.look.id === l.id} onclick={() => pickLook(l.id)}>
        <LookPreview look={l.id} />
        <span class="nm">{l.label}{#if layout.look.id === l.id}<Icon name="check" size={14} stroke={2.4} />{/if}</span>
        <span class="ab">{l.about}</span>
      </button>
    {/each}
  </div>

  <h3 class="label" id="cz-col">Colour</h3>
  <div class="sw-row" role="radiogroup" aria-labelledby="cz-col">
    {#each PALETTES as p (p.id)}
      {@const c = p.id === 'system' ? sysAccent.color : p.color}
      {#if p.id !== 'system' || c}
        <button type="button" role="radio" class="swatch press" class:mono={p.id === 'mono'} aria-checked={th.palette === p.id}
          aria-label={p.id === 'system' ? `${host.osName} accent` : p.label} title={p.id === 'system' ? `${host.osName} accent` : p.label}
          style:--c={c || null} onclick={() => setPalette(p.id)}>
          {#if p.id === 'system'}<Icon name={host.mac ? 'laptop' : 'monitor'} size={12} />{/if}
        </button>
      {/if}
    {/each}
  </div>
  <p class="hint">The colour is the whole window’s, the islands’ too.</p>

  <div class="sh">
    <h3 class="label" id="cz-sec">Sections</h3>
    <button type="button" class="reset press" onclick={resetLook} disabled={!changed}>Reset to {layout.look.label}</button>
  </div>
  <ul class="rows" class:dragging={!!drag} aria-labelledby="cz-sec">
    {#each layout.blocks as s, i (s.id)}
      {@const def = blockDef(s.id)}
      {@const fixed = s.id === 'header'}
      <li class="row" class:off={!s.on} class:lift={drag === s.id} data-row={s.id} animate:flip={{ duration: reduced() ? 0 : 220 }}>
        <div class="r1">
          {#if fixed}
            <span class="grip none" aria-hidden="true"><Icon name="lock" size={14} /></span>
          {:else}
            <span class="grip" role="presentation" onpointerdown={(e) => grab(e, s.id)} onpointermove={dragMove} onpointerup={drop} onpointercancel={drop} title="Drag to reorder"><Icon name="grip" size={16} /></span>
          {/if}
          <span class="tx"><b>{def.label}</b><small>{fixed ? 'Always first' : def.about}</small></span>
          {#if !fixed}
            <span class="mv">
              <button type="button" class="ib sm press" data-by="-1" disabled={i <= 1} onclick={() => step(s.id, -1)} aria-label={`Move ${def.label} up`} title="Move up"><Icon name="chevron_up" size={16} /></button>
              <button type="button" class="ib sm press" data-by="1" disabled={i >= layout.blocks.length - 1} onclick={() => step(s.id, 1)} aria-label={`Move ${def.label} down`} title="Move down"><Icon name="chevron_down" size={16} /></button>
            </span>
            <button type="button" class="switch" role="switch" aria-checked={s.on} aria-label={`Show ${def.label}`} onclick={() => setBlockOn(s.id, !s.on)}></button>
          {/if}
        </div>
        {#if def.styles.length > 1 && s.on}
          <div class="styles" role="radiogroup" aria-label={`${def.label} style`}>
            {#each def.styles as st (st)}
              <button type="button" role="radio" class="sty press" aria-checked={s.style === st} onclick={() => setBlockStyle(s.id, st)}>{styleLabel(st)}</button>
            {/each}
          </div>
        {/if}
      </li>
    {/each}
  </ul>
  <p class="hint">Needs you and Routines show only when they have something to say. Kept on this computer.</p>
  <p class="sr" aria-live="polite">{said}</p>
</section>

<style>
  .cz { display: grid; gap: 10px; padding: 14px 0 24px; min-width: 0; }
  header { display: flex; align-items: center; gap: 10px; min-height: 40px; }
  h2 { flex: 1; font-size: 17px; font-weight: 600; }
  h3 { margin-top: 10px; font-size: var(--fs-meta); }
  .looks { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
  .look {
    display: grid; gap: 3px; padding: 7px 7px 9px; border-radius: 16px; text-align: left; background: var(--surface); border: 1.5px solid transparent;
    transition: border-color var(--dur-snappy) ease-out, background-color var(--dur-snappy) ease-out;
  }
  .look:hover { background: var(--raised); }
  .look[aria-checked='true'] { border-color: var(--tint, var(--text)); }
  .nm { display: flex; align-items: center; gap: 6px; margin: 5px 4px 0; font-size: 14px; font-weight: 600; }
  .nm :global(.icon) { color: var(--tint, var(--live)); }
  .ab { margin: 0 4px; font-size: var(--fs-meta); color: var(--muted); line-height: 1.3; }
  .sw-row { display: flex; flex-wrap: wrap; gap: 8px; padding: 2px; }
  .swatch {
    width: 26px; height: 26px; border-radius: 50%; display: grid; place-items: center; color: #fff; background: var(--c, var(--raised));
    border: 1px solid color-mix(in srgb, var(--text) 14%, transparent); transition: transform var(--dur-snappy) ease-out, box-shadow var(--dur-snappy) ease-out;
  }
  .swatch.mono { background: linear-gradient(135deg, #fafafa 0 50%, #09090b 50% 100%); }
  .swatch:hover { transform: scale(1.08); }
  .swatch[aria-checked='true'] { box-shadow: 0 0 0 2px var(--bg), 0 0 0 4px var(--c, var(--text)); }
  .hint { font-size: var(--fs-meta); color: var(--faint); line-height: 1.4; }
  .sh { display: flex; align-items: flex-end; justify-content: space-between; gap: 10px; }
  .reset { font-size: 13px; color: var(--muted); padding: 4px 8px; border-radius: 8px; margin-right: -8px; }
  .reset:hover:not(:disabled) { color: var(--text); background: var(--surface); }
  .reset:disabled { opacity: 0; pointer-events: none; }
  .rows { list-style: none; padding: 0; display: grid; gap: 6px; }
  .row { display: grid; gap: 8px; padding: 9px 10px 9px 6px; border-radius: 14px; background: var(--surface); transition: opacity var(--dur-snappy) ease-out, box-shadow var(--dur-snappy) ease-out; }
  .row.off .tx { opacity: .55; }
  .row.lift { box-shadow: 0 8px 24px rgb(0 0 0 / .28), 0 0 0 1.5px var(--tint, var(--text)); position: relative; z-index: 1; }
  .r1 { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .grip { display: grid; place-items: center; width: 26px; height: 34px; border-radius: 8px; color: var(--faint); cursor: grab; touch-action: none; flex: none; }
  .grip:hover { color: var(--text); background: var(--raised); }
  .dragging .grip { cursor: grabbing; }
  .grip.none { cursor: default; }
  .grip.none:hover { color: var(--faint); background: none; }
  .tx { flex: 1; min-width: 0; display: grid; gap: 1px; }
  .tx b { font-weight: 600; font-size: 14px; }
  .tx small { font-size: var(--fs-meta); color: var(--muted); line-height: 1.3; }
  .mv { display: flex; flex: none; }
  .mv .ib:disabled { opacity: .3; }
  .styles { display: flex; flex-wrap: wrap; gap: 4px; padding-left: 32px; }
  .sty { min-height: 28px; padding: 0 11px; border-radius: 9px; font-size: 13px; font-weight: 500; color: var(--muted); background: var(--bg); border: 1px solid var(--line); }
  .sty:hover { color: var(--text); }
  .sty[aria-checked='true'] { color: var(--accent-text, var(--bg)); background: var(--tint, var(--text)); border-color: transparent; }
</style>
