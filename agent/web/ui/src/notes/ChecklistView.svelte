<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // A checklist (docs/NOTES.md 8) as a full page: who made it, progress and when it goes, then the steps to tick.
  // The whole row ticks a step; the tick saves at once through the note's own save (with the hash that was read,
  // so a change made elsewhere is never overwritten). "Edit as note" opens the plain note.
  import '../lib/md.css';
  import { untrack } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import Menu, { type MenuItem } from './Menu.svelte';
  import { ApiError } from '../lib/api';
  import { renderMarkdown } from '../lib/markdown';
  import { addStep, allDone, goesWhen, keepLonger, madeBy, parseChecklist, progressText, tickStep, KEEP_MORE, type Step } from '../lib/checklist';
  import { parentOf, vault, vaultLive, type Note } from '../lib/notes.svelte';
  import { toast } from '../lib/ui.svelte';

  type AskFn = (o: { title: string; text?: string; value?: string; ok?: string; danger?: boolean; field?: boolean }) => Promise<string | null>;
  let { path, onopen, onraw, ongone, ask }:
    { path: string; onopen: (p: string, edit?: boolean) => void; onraw: () => void; ongone: (newPath?: string) => void; ask: AskFn } = $props();

  let note = $state<Note | null>(null), err = $state(''), busy = $state(false), menu = $state(false), now = $state(Date.now());
  let adding = $state(''), addEl = $state<HTMLInputElement>();
  const cl = $derived(note ? parseChecklist(note.content, note.props) : null);
  const pct = $derived(cl && cl.info.steps ? Math.round((cl.info.done / cl.info.steps) * 100) : 0);
  const linkMap = $derived(new Map((note?.links || []).map((l) => [l.target, l.path || null])));
  const md = (s: string) => renderMarkdown(s, { resolve: (t) => linkMap.get(t) ?? null, dir: parentOf(path) });
  const meta = $derived(cl ? [madeBy(cl.info.by), progressText(cl.info), goesWhen(cl.info, now)].filter(Boolean) : []);

  async function load(first = false) {
    try { note = await vault.note(path); err = ''; now = Date.now(); }
    catch (e) {
      if ((e as ApiError).status === 404 && !first) { ongone(); return; }
      if (first || !note) err = (e as ApiError).status === 404 ? 'This checklist isn’t there anymore. It may have been removed.' : (e as Error).message;
    }
  }
  $effect(() => { void path; untrack(() => { note = null; err = ''; load(true); }); });
  let seen = vaultLive.tick;
  $effect(() => { const t = vaultLive.tick; if (t !== seen) { seen = t; untrack(() => { if (!busy) load(); }); } });
  $effect(() => { const t = window.setInterval(() => (now = Date.now()), 60000); return () => clearInterval(t); });

  // save: the note's new text, shown at once and put back if the save fails
  async function save(next: string): Promise<boolean> {
    if (!note || next === note.content) return false;
    const was = note;
    note = { ...note, content: next };
    busy = true;
    try { note = await vault.save(was.path, next, was.hash); return true; }
    catch (e) {
      note = was;
      toast((e as ApiError).status === 409 ? 'The checklist changed somewhere else — try again' : (e as Error).message, { error: true });
      load();
      return false;
    } finally { busy = false; }
  }
  const tick = (s: Step) => { if (note && !busy) save(tickStep(note.content, s.line)); };
  async function add(e: Event) {
    e.preventDefault();
    if (!note || !adding.trim() || busy) return;
    if (await save(addStep(note.content, adding))) { adding = ''; addEl?.focus(); }
  }
  async function setKeep(keep: number) {
    if (!note || busy) return;
    busy = true;
    try { note = await vault.props(note.path, { keep }, note.hash); toast(keep ? `Kept ${KEEP_MORE} more days` : 'Kept until you delete it'); }
    catch (e) { toast((e as ApiError).status === 409 ? 'The checklist changed somewhere else — try again' : (e as Error).message, { error: true }); load(); }
    finally { busy = false; }
  }
  async function remove(confirm = true) {
    if (!note) return;
    if (confirm) {
      const v = await ask({ title: `Remove “${note.title}”?`, text: 'It moves to the vault’s trash, so you can still bring it back.', ok: 'Remove', danger: true, field: false });
      if (v === null) return;
    }
    const p = note.path;
    try { await vault.del(p); toast('Checklist removed'); ongone(); } catch (e) { toast((e as Error).message, { error: true }); }
  }
  // links in the intro and the text open notes; tags do nothing here
  function click(e: MouseEvent) {
    const a = (e.target as HTMLElement).closest<HTMLAnchorElement>('a');
    if (!a) return;
    if (a.classList.contains('tag') || a.classList.contains('wl')) { e.preventDefault(); if (a.dataset.path) onopen(a.dataset.path); }
  }
  const items = $derived<MenuItem[]>([
    ...(cl && cl.info.keep > 0 ? [{ id: 'more', label: `Keep ${KEEP_MORE} more days`, icon: 'clock' }, { id: 'forever', label: 'Keep until I delete it', icon: 'pin' }] : []),
    { id: 'raw', label: 'Edit as note', icon: 'pen', sep: !!cl && cl.info.keep > 0 },
    { id: 'remove', label: 'Remove', icon: 'trash', danger: true, sep: true },
  ]);
  function act(id: string) {
    if (id === 'more' && cl) setKeep(keepLonger(cl.info.keep));
    else if (id === 'forever') setKeep(0);
    else if (id === 'raw') onraw();
    else if (id === 'remove') remove();
  }
</script>

{#if err}
  <div class="nempty" role="alert"><Icon name="list_checks" size={34} stroke={1.5} /><strong>Can’t open this checklist</strong><p>{err}</p>
    <div class="acts"><button type="button" class="btn sm press" onclick={() => { err = ''; load(true); }}>Try again</button></div></div>
{:else if !note || !cl}
  <div class="sk" aria-busy="true" aria-label="Loading"><span class="nsk t"></span><span class="nsk w6"></span><span class="nsk row"></span><span class="nsk row"></span><span class="nsk row"></span></div>
{:else}
  <article class="cl nview">
    <header class="top">
      <div class="tt">
        <h1>{note.title}</h1>
        <p class="meta">{meta.join(' · ')}</p>
      </div>
      <div class="mw">
        <button type="button" class="ib sm press" class:on={menu} onclick={() => (menu = !menu)} aria-label="More" aria-haspopup="menu" aria-expanded={menu} title="More"><Icon name="ellipsis" size={17} /></button>
        {#if menu}<Menu label="Checklist" {items} onpick={act} onclose={() => (menu = false)} />{/if}
      </div>
    </header>
    <div class="bar" role="progressbar" aria-label="Progress" aria-valuemin={0} aria-valuemax={cl.info.steps} aria-valuenow={cl.info.done} aria-valuetext={progressText(cl.info)}><i style:width="{pct}%"></i></div>

    {#if allDone(cl.info)}
      <div class="done" role="status">
        <Icon name="check_circle" size={18} />
        <span class="grow"><strong>All done.</strong> {cl.info.keep ? 'Remove it now, or keep it for later.' : 'You can remove it now.'}</span>
        <button type="button" class="btn sm press" onclick={() => remove(false)}>Remove now</button>
        {#if cl.info.keep}<button type="button" class="btn sm primary press" onclick={() => setKeep(0)}>Keep</button>{/if}
      </div>
    {/if}

    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="body" onclick={click}>
      {#if cl.intro}<div class="md intro">{@html md(cl.intro)}</div>{/if}
      {#if !cl.steps.length}<p class="hint none">No steps yet. Add the first one below.</p>{/if}
      <ul class="steps">
        {#each cl.parts as p, i (p.kind === 'step' ? `s${p.line}` : `t${i}`)}
          {#if p.kind === 'step'}
            <li>
              <button type="button" class="step press" class:on={p.done} role="checkbox" aria-checked={p.done} disabled={busy} onclick={() => tick(p)}>
                <span class="box" aria-hidden="true">{#if p.done}<Icon name="check" size={14} stroke={3} />{/if}</span>
                <span class="tx"><span class="st">{p.text || 'Untitled step'}</span>{#if p.note}<span class="nt">{p.note}</span>{/if}</span>
              </button>
            </li>
          {:else}
            <li class="md txt">{@html md(p.text)}</li>
          {/if}
        {/each}
      </ul>
    </div>

    <form class="add" onsubmit={add}>
      <Icon name="plus" size={16} />
      <input class="input" bind:this={addEl} bind:value={adding} placeholder="Add a step" aria-label="Add a step" maxlength={300} disabled={busy} />
      {#if adding.trim()}<button type="submit" class="btn sm primary press" disabled={busy}>Add</button>{/if}
    </form>
    <p class="hint foot"><button type="button" class="lk" onclick={onraw}>Edit as note</button><span aria-hidden="true">·</span><button type="button" class="lk" onclick={() => remove()}>Remove</button></p>
  </article>
{/if}

<style>
  .cl { display: flex; flex-direction: column; gap: 14px; padding-top: 8px; }
  .top { display: flex; align-items: flex-start; gap: 8px; }
  .tt { flex: 1; min-width: 0; display: grid; gap: 4px; }
  h1 { font-size: 24px; font-weight: 650; line-height: 1.25; letter-spacing: -0.01em; overflow-wrap: anywhere; }
  .meta { color: var(--muted); font-size: 13px; }
  .mw { position: relative; }
  .bar { height: 6px; border-radius: 999px; background: var(--raised); overflow: hidden; }
  .bar i { display: block; height: 100%; border-radius: inherit; background: var(--live); transition: width 220ms ease-out; }
  .done { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; padding: 10px 12px; border-radius: 12px; background: color-mix(in srgb, var(--live) 10%, var(--surface)); font-size: 13.5px; }
  .done > :global(svg) { color: var(--live); }
  .done .grow { flex: 1 1 220px; }
  .done strong { font-weight: 600; }
  .intro { color: var(--text); }
  .body { display: grid; gap: 10px; }
  .steps { list-style: none; padding: 0; display: grid; gap: 4px; }
  .step { display: flex; align-items: flex-start; gap: 12px; width: 100%; min-height: 48px; padding: 12px 14px; border-radius: 12px; text-align: left; color: var(--text); background: var(--surface); border: 1px solid var(--line); transition: background 120ms ease-out; }
  .step:hover:not(:disabled) { background: var(--raised); }
  .step:disabled { cursor: default; }
  .box { flex: none; width: 22px; height: 22px; margin-top: 0; display: grid; place-items: center; border-radius: 7px; border: 2px solid color-mix(in srgb, var(--muted) 70%, transparent); color: var(--accent-text, #fff); transition: background 120ms ease-out, border-color 120ms ease-out; }
  .step.on .box { background: var(--live); border-color: var(--live); color: var(--bg); }
  .tx { display: grid; gap: 3px; min-width: 0; padding-top: 1px; }
  .st { font-size: 15px; line-height: 1.4; overflow-wrap: anywhere; }
  .nt { font-size: 12.5px; line-height: 1.45; color: var(--muted); white-space: pre-line; overflow-wrap: anywhere; }
  .step.on .st { text-decoration: line-through; color: var(--faint); }
  .step.on .nt { color: var(--faint); }
  .txt { padding: 4px 2px; }
  .none { padding: 4px 2px; }
  .add { display: flex; align-items: center; gap: 8px; min-height: 48px; padding: 0 8px 0 14px; border-radius: 12px; border: 1px dashed color-mix(in srgb, var(--muted) 45%, var(--line)); color: var(--muted); }
  .add .input { flex: 1; border: 0; background: none; padding-left: 0; box-shadow: none; }
  .foot { display: flex; gap: 8px; justify-content: center; margin-top: 10px; }
  .lk { color: var(--muted); font-size: 12.5px; padding: 2px 4px; border-radius: 6px; }
  .lk:hover { color: var(--text); background: var(--raised); }
  .sk { display: grid; gap: 12px; padding-top: 6px; }
</style>
