<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // A file of the vault (anything but a note), opened in the page: a picture large, sound and video in the
  // browser's own player (with 1×, 1.5×, 2×), a PDF in the browser's own viewer, text as text; anything else shows
  // its name and size. Its size and age, download, rename, delete. Everything in the vault is on every paired PC,
  // so this is also how files move between them.
  import Icon from '../components/Icon.svelte';
  import { isImagePath } from '../lib/markdown';
  import { fileKind, SPEEDS, speedLabel, TEXT_MAX, textOf } from '../lib/fileview';
  import { baseName, extOf, fileIcon, fileUrl, fmtSize, fmtWhen, parentOf, vault, type Entry } from '../lib/notes.svelte';
  import { toast } from '../lib/ui.svelte';

  type AskFn = (o: { title: string; text?: string; value?: string; ok?: string; danger?: boolean; field?: boolean }) => Promise<string | null>;
  let { entry, onopen, ongone, ask }: { entry: Entry; onopen: (p: string) => void; ongone: (newPath?: string) => void; ask: AskFn } = $props();
  const crumbs = $derived(parentOf(entry.path) ? parentOf(entry.path).split('/') : []);
  const img = $derived(isImagePath(entry.path));
  const kind = $derived(fileKind(entry.path));
  let broken = $state(false), rate = $state(1), media = $state<HTMLMediaElement>();
  $effect(() => { void entry.path; broken = false; rate = 1; });
  $effect(() => { if (media) media.playbackRate = rate; });

  // a text file: fetched and shown as text (never as a page); a large one isn't loaded at all
  let text = $state<{ at: string; state: 'loading' | 'ok' | 'big' | 'err'; body?: string }>({ at: '', state: 'loading' });
  async function loadText(p: string, size: number) {
    if (size > TEXT_MAX) { text = { at: p, state: 'big' }; return; }
    text = { at: p, state: 'loading' };
    try {
      const r = await fetch(fileUrl(p), { credentials: 'same-origin', cache: 'no-store' });
      if (!r.ok) throw new Error(String(r.status));
      const body = textOf(new Uint8Array(await r.arrayBuffer()));
      if (text.at === p) text = { at: p, state: 'ok', body };
    } catch { if (text.at === p) text = { at: p, state: 'err' }; }
  }
  $effect(() => { if (kind === 'text') loadText(entry.path, entry.size ?? 0); });

  async function rename() {
    const v = await ask({ title: 'Rename file', text: 'A path moves it to another folder.', value: entry.path, ok: 'Rename' });
    if (!v || v === entry.path) return;
    try { await vault.move(entry.path, v); ongone(v); } catch (e) { toast((e as Error).message, { error: true }); }
  }
  async function remove() {
    const v = await ask({ title: `Delete ${baseName(entry.path)}?`, text: 'It moves to the vault’s .trash folder on this PC, and is deleted on your other PCs.', ok: 'Delete', danger: true, field: false });
    if (v === null) return;
    try { await vault.del(entry.path); toast('Moved to the trash'); ongone(); } catch (e) { toast((e as Error).message, { error: true }); }
  }
</script>

<div class="fv nview">
  <div class="bar">
    <nav class="crumb" aria-label="Folder">{#each crumbs as c, i (i)}<button type="button" onclick={() => onopen(crumbs.slice(0, i + 1).join('/'))}>{c}</button><span aria-hidden="true">/</span>{:else}<span class="root">Vault</span>{/each}</nav>
    <button type="button" class="ib sm press" onclick={rename} aria-label="Rename or move" title="Rename or move"><Icon name="edit" size={16} /></button>
    <button type="button" class="ib sm press" onclick={remove} aria-label="Delete" title="Delete"><Icon name="trash" size={16} /></button>
  </div>
  <h1>{baseName(entry.path)}</h1>
  <p class="meta">{extOf(entry.path).toUpperCase() || 'File'} · {fmtSize(entry.size)}{entry.mtime ? ` · ${fmtWhen(entry.mtime)}` : ''}</p>
  {#if img && !broken}
    <a class="pv" href={fileUrl(entry.path)} target="_blank" rel="noopener"><img src={fileUrl(entry.path)} alt={baseName(entry.path)} onerror={() => (broken = true)} /></a>
  {:else if (kind === 'sound' || kind === 'video') && !broken}
    {#key entry.path}
      <div class="player {kind}">
        {#if kind === 'video'}
          <!-- svelte-ignore a11y_media_has_caption (a file of the vault: there are no captions to give) -->
          <video bind:this={media} src={fileUrl(entry.path)} controls preload="metadata" playsinline aria-label={baseName(entry.path)} onerror={() => (broken = true)}></video>
        {:else}
          <div class="snd"><Icon name="music" size={22} stroke={1.6} /><audio bind:this={media} src={fileUrl(entry.path)} controls preload="metadata" aria-label={baseName(entry.path)} onerror={() => (broken = true)}></audio></div>
        {/if}
        <div class="seg speed" role="radiogroup" aria-label="Playback speed">
          {#each SPEEDS as s (s)}<button type="button" role="radio" aria-checked={rate === s} onclick={() => (rate = s)}>{speedLabel(s)}</button>{/each}
        </div>
      </div>
    {/key}
  {:else if kind === 'pdf'}
    <iframe class="pdf" src={fileUrl(entry.path)} title={baseName(entry.path)}></iframe>
  {:else if kind === 'text' && text.at === entry.path && text.state === 'ok'}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (it scrolls: the keyboard must reach it) -->
    <pre class="txt" tabindex="0" aria-label={baseName(entry.path)}>{text.body}</pre>
  {:else if kind === 'text' && text.at === entry.path && text.state === 'loading'}
    <div class="ph" aria-busy="true"><span class="spin"></span><span>Loading…</span></div>
  {:else}
    <div class="ph"><Icon name={fileIcon(entry)} size={40} stroke={1.5} /><span>{extOf(entry.path).toUpperCase() || 'File'} · {fmtSize(entry.size)}</span>
      {#if broken && kind !== 'picture'}<span class="why">This browser can’t play this file. Download it to play it in another app.</span>
      {:else if kind === 'text' && text.state === 'big'}<span class="why">Too big to show here.</span>
      {:else if kind === 'text' && text.state === 'err'}<span class="why">Couldn’t read this file.</span><button type="button" class="btn sm press" onclick={() => loadText(entry.path, entry.size ?? 0)}>Try again</button>{/if}
    </div>
  {/if}
  <div class="acts">
    <a class="btn primary press" href={fileUrl(entry.path, true)} download={baseName(entry.path)}><Icon name="download" size={16} />Download</a>
    {#if kind === 'picture' || kind === 'pdf'}<a class="btn press" href={fileUrl(entry.path)} target="_blank" rel="noopener"><Icon name="external" size={16} />Open</a>{/if}
  </div>
  <p class="hint">On all your paired PCs, in the vault folder under <span class="mono">{entry.path}</span>. Link it from a note with <span class="mono">![[{baseName(entry.path)}]]</span>.</p>
</div>

<style>
  .fv { display: grid; gap: 12px; }
  .bar { display: flex; align-items: center; gap: 4px; }
  .crumb { flex: 1; min-width: 0; display: flex; align-items: center; gap: 2px; color: var(--muted); font-size: var(--fs-meta); white-space: nowrap; overflow: hidden; }
  .crumb button { padding: 3px 5px; border-radius: 6px; color: inherit; }
  .crumb button:hover { background: var(--raised); color: var(--text); }
  .crumb span { color: var(--faint); }
  .crumb .root { padding: 3px 5px; }
  h1 { font-size: 22px; font-weight: 660; letter-spacing: -.015em; overflow-wrap: anywhere; }
  .meta { color: var(--muted); font-size: 13px; margin-top: -8px; }
  .pv { display: block; border-radius: 14px; overflow: hidden; background: var(--surface); border: 1px solid var(--line); justify-self: start; max-width: 100%; }
  .pv img { max-width: 100%; max-height: 62vh; object-fit: contain; min-width: 120px; min-height: 80px; image-rendering: auto; }
  .ph { display: grid; place-content: center; justify-items: center; gap: 10px; height: 180px; border-radius: 14px; background: var(--surface); border: 1px solid var(--line); color: var(--faint); font-size: 12.5px; }
  .ph .why { color: var(--muted); font-size: 13px; text-align: center; max-width: 36ch; }
  .ph .spin { width: 18px; height: 18px; }
  .player { display: grid; gap: 10px; justify-items: start; }
  .player .snd { display: flex; align-items: center; gap: 12px; width: min(100%, 640px); padding: 10px 12px 10px 16px; border-radius: 14px; background: var(--surface); border: 1px solid var(--line); color: var(--muted); }
  .player audio { flex: 1; min-width: 0; height: 40px; }
  .player video { display: block; width: 100%; max-height: 68vh; border-radius: 14px; background: #000; border: 1px solid var(--line); }
  .speed > button { font-variant-numeric: tabular-nums; }
  .pdf { display: block; width: 100%; height: 76vh; border: 1px solid var(--line); border-radius: 14px; background: var(--surface); }
  .txt {
    margin: 0; padding: 14px 16px; border-radius: 14px; border: 1px solid var(--line); background: var(--surface); color: var(--text);
    font: 12.5px/1.6 ui-monospace, 'Cascadia Mono', 'Cascadia Code', Consolas, monospace; white-space: pre-wrap; overflow-wrap: anywhere;
    tab-size: 4; user-select: text; max-height: 72vh; overflow: auto;
  }
  .txt:focus-visible { outline: 2px solid var(--live); outline-offset: 2px; }
  .acts { display: flex; gap: 8px; flex-wrap: wrap; }
  a.btn { text-decoration: none; color: inherit; }
  a.btn.primary { color: var(--accent-text); }
</style>
