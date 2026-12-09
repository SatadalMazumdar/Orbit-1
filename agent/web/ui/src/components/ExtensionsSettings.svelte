<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Extensions (docs/EXTENSIONS.md 8): connect requests waiting for an answer, every extension (icon,
  // name, version, state, on/off) with its page (description, author, permissions as switches, its commands, Open,
  // New token, Remove), Add manually (a pasted orbit-extension.json) and how to build one.
  import { slide } from 'svelte/transition';
  import HoldButton from './HoldButton.svelte';
  import Icon from './Icon.svelte';
  import ExtIcon from './ExtIcon.svelte';
  import ExtRequest from './ExtRequest.svelte';
  import { ago } from '../lib/devices';
  import { knownPerms, parseManifest, permInfo, stateLine, type Ext } from '../lib/extensions';
  import { addManually, newToken, openLink, patchExt, removeExt, xs } from '../lib/extensions.svelte';
  import { reduced, toast } from '../lib/ui.svelte';

  const ms = (n: number) => (reduced() ? 0 : n);
  let open = $state(''), busy = $state(''), text = $state(''), adding = $state(false), showAdd = $state(false);
  // a token shown once: after Add manually or New token. Gone when the section closes.
  let token = $state<{ id: string; name: string; value: string } | null>(null);

  async function toggle(e: Ext) {
    busy = e.id;
    await patchExt(e.id, { enabled: !e.enabled }, e.enabled ? `${e.name} off` : `${e.name} on`);
    busy = '';
  }
  async function setPerm(e: Ext, p: string, on: boolean) {
    busy = e.id;
    const perms = on ? [...new Set([...e.permissions, p])] : e.permissions.filter((x) => x !== p);
    await patchExt(e.id, { permissions: perms });
    busy = '';
  }
  async function add(ev: SubmitEvent) {
    ev.preventDefault();
    const r = parseManifest(text.trim());
    if ('error' in r) { toast(r.error, { error: true }); return; }
    adding = true;
    const out = await addManually(r.manifest);
    adding = false;
    if (!out) return;
    text = '';
    showAdd = false;
    if (out.ext) open = out.ext.id;
    if (out.token && out.ext) token = { id: out.ext.id, name: out.ext.name, value: out.token };
  }
  async function rotate(e: Ext) {
    busy = e.id;
    const t = await newToken(e.id);
    busy = '';
    if (t) token = { id: e.id, name: e.name, value: t };
  }
  async function remove(e: Ext) {
    if (await removeExt(e.id)) { if (open === e.id) open = ''; if (token?.id === e.id) token = null; }
  }
  const copy = (v: string) => navigator.clipboard.writeText(v).then(() => toast('Token copied'), () => toast('Couldn’t copy — select it and copy by hand', { error: true }));
  const selectAll = (e: Event) => (e.currentTarget as HTMLInputElement).select();
</script>

{#snippet tokenBox(t: { id: string; name: string; value: string })}
  <div class="tok" transition:slide={{ duration: ms(200) }}>
    <small class="warn"><Icon name="key" size={14} />The token for {t.name}. Paste it into the app now: Orbit won’t show it again (New token makes another and the old one stops working).</small>
    <div class="tr">
      <input class="input mono" readonly value={t.value} aria-label={`Token for ${t.name}`} onfocus={selectAll} spellcheck="false" />
      <button type="button" class="btn sm press" onclick={() => copy(t.value)}><Icon name="copy" size={14} />Copy</button>
      <button type="button" class="btn sm ghost press" onclick={() => (token = null)}>Done</button>
    </div>
  </div>
{/snippet}

<h3 class="label first" id="s-extensions">Extensions</h3>

{#if xs.pending.length}
  <div class="group pend" role="group" aria-label="Waiting for your answer">
    {#each xs.pending as r (r.request)}<ExtRequest req={r} />{/each}
  </div>
{/if}

<div class="group">
  {#if !xs.loaded}<div class="row"><span class="spin"></span></div>
  {:else if !xs.list.length}
    <div class="row"><Icon name="puzzle" /><span class="grow">No extensions yet<small>Extensions are other apps on this computer — a script, a build tool, a timer — that put cards on the island, send notifications and add commands, with your permission. Orbit runs none of them.</small></span></div>
  {/if}
  {#each xs.list as e (e.id)}
    {@const st = stateLine(e)}
    {@const perms = knownPerms(e.asked)}
    <div class="xe">
      <div class="row">
        <button type="button" class="hd press" aria-expanded={open === e.id} onclick={() => (open = open === e.id ? '' : e.id)}>
          <ExtIcon icon={e.icon} size={32} />
          <span class="grow"><b>{e.name}{#if e.version}<i> {e.version}</i>{/if}</b><small>{e.description || 'Connects from its own app'}</small></span>
          <span class="pill {st.tone}">{st.text}</span>
          <Icon name={open === e.id ? 'chevron_up' : 'chevron_down'} size={16} />
        </button>
        <button type="button" class="switch" role="switch" aria-checked={e.enabled} aria-label={`${e.name} on`} disabled={busy === e.id} onclick={() => toggle(e)}></button>
      </div>
      {#if token && token.id === e.id && open !== e.id}{@render tokenBox(token)}{/if}
      {#if open === e.id}
        <div class="det" transition:slide={{ duration: ms(220) }}>
          {#if e.description}<p>{e.description}</p>{/if}
          <small class="meta">{[e.author && `by ${e.author}`, e.id, e.addedAt && `added ${ago(e.addedAt)}`, e.state === 'connected' && e.connectedAt && `connected ${ago(e.connectedAt)}`, e.cards && `${e.cards} on the island`].filter(Boolean).join(' · ')}</small>
          {#if e.homepage || e.open}
            <div class="bt">
              {#if e.open}<button type="button" class="btn sm press" onclick={() => openLink(e.open!)}><Icon name="external" size={14} />Open {e.name}</button>{/if}
              {#if e.homepage}<button type="button" class="btn sm ghost press" onclick={() => openLink(e.homepage!)}><Icon name="globe" size={14} />Homepage</button>{/if}
            </div>
          {/if}

          {#if perms.length}
            <h4>Permissions</h4>
            <ul class="perms">
              {#each perms as p (p)}
                {@const info = permInfo(p)}
                {@const on = e.permissions.includes(p)}
                <li>
                  <Icon name={info.icon} size={16} />
                  <span class="grow"><b>{info.label}</b><small>{info.text}</small></span>
                  <button type="button" class="switch" role="switch" aria-checked={on} aria-label={info.label} disabled={busy === e.id} onclick={() => setPerm(e, p, !on)}></button>
                </li>
              {/each}
            </ul>
          {/if}

          {#if e.commands.length}
            <h4>Commands</h4>
            <ul class="cmds">
              {#each e.commands as c (c.id)}<li><Icon name={c.icon || 'search'} size={14} /><span>{c.title}</span>{#if c.hint}<small>{c.hint}</small>{/if}</li>{/each}
            </ul>
          {/if}

          {#if token && token.id === e.id}{@render tokenBox(token)}{/if}
          <div class="bt">
            <button type="button" class="btn sm press" disabled={busy === e.id} onclick={() => rotate(e)}><Icon name="key" size={14} />New token</button>
            <span class="sp"></span>
            <HoldButton cls="btn sm danger" label={`Remove ${e.name}`} onconfirm={() => remove(e)}><Icon name="trash" size={14} />Remove</HoldButton>
          </div>
        </div>
      {/if}
    </div>
  {/each}
</div>

<div class="group">
  {#if showAdd}
    <form class="row add" onsubmit={add} transition:slide={{ duration: ms(200) }}>
      <Icon name="plus" />
      <span class="grow"><b>Add manually</b><small>For an app that can’t ask by itself: paste its orbit-extension.json. It gets every permission it asks for, and a token to paste into it.</small></span>
      <textarea class="input mono" bind:value={text} rows="5" placeholder={'{ "id": "dev.example.build", "name": "My build", "permissions": ["island"] }'} aria-label="orbit-extension.json" spellcheck="false" maxlength="65536"></textarea>
      <span class="af">
        <button type="button" class="btn sm ghost press" onclick={() => (showAdd = false)}>Cancel</button>
        <button class="btn sm primary press" disabled={adding || !text.trim()}>{#if adding}<span class="spin"></span>{/if}Add</button>
      </span>
    </form>
  {:else}
    <button type="button" class="row addb press" onclick={() => (showAdd = true)}><Icon name="plus" /><span class="grow"><b>Add manually</b><small>Paste an app’s orbit-extension.json</small></span></button>
  {/if}
  {#if token && !xs.list.some((e) => e.id === token!.id)}{@render tokenBox(token)}{/if}
  <div class="row build"><Icon name="terminal" /><span class="grow"><b>Build your own</b>
    <small>Any program on this computer can ask: it POSTs its manifest to <code>/api/x/v1/connect</code>, you allow it here, and it gets a token. With it, it shows island cards with a progress bar and buttons, sends notifications, adds commands, and hears what you click. Start with the five-minute guide in <code>docs/EXTENSIONS.md</code>.</small></span></div>
</div>

<style>
  .label { padding: 14px 4px 2px; scroll-margin-top: 8px; }
  .pend { border: 1px solid color-mix(in srgb, var(--live) 30%, var(--line)); }
  .pend > :global(* + *) { border-top: 1px solid var(--line); }
  .xe + .xe { border-top: 1px solid var(--line); }
  .xe .row { padding-left: 6px; }
  .hd { flex: 1; min-width: 0; display: flex; align-items: center; gap: 12px; padding: 4px 8px; margin: -4px 0; border-radius: 12px; text-align: left; color: var(--muted); }
  .hd:hover { background: var(--raised); }
  .hd .grow { flex: 1; min-width: 0; display: grid; }
  .hd b { font-weight: 500; color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .hd b i { font-style: normal; font-weight: 400; color: var(--faint); font-size: var(--fs-meta); }
  .hd small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .pill { flex: none; font-size: 11px; font-weight: 600; padding: 2px 8px; border-radius: 999px; background: var(--raised); color: var(--muted); }
  .pill.live { background: color-mix(in srgb, var(--live) 18%, transparent); color: var(--live); }
  .det { display: grid; gap: 10px; padding: 0 14px 14px 58px; }
  .det p { font-size: 13px; }
  .meta { color: var(--muted); font-size: var(--fs-meta); overflow-wrap: anywhere; }
  h4 { font-size: var(--fs-meta); font-weight: 500; color: var(--muted); margin-top: 4px; }
  .perms, .cmds { list-style: none; padding: 0; display: grid; border-radius: 12px; background: var(--raised); }
  .perms li { display: flex; align-items: center; gap: 10px; padding: 9px 12px; color: var(--muted); }
  .perms li + li, .cmds li + li { border-top: 1px solid var(--line); }
  .perms .grow { flex: 1; min-width: 0; display: grid; }
  .perms b { font-weight: 500; font-size: 13px; color: var(--text); }
  .perms small { font-size: var(--fs-meta); line-height: 1.35; }
  .cmds li { display: flex; align-items: baseline; gap: 8px; padding: 7px 12px; font-size: 13px; color: var(--muted); }
  .cmds li span { color: var(--text); }
  .cmds small { font-size: var(--fs-meta); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .bt { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
  .sp { flex: 1; }
  .tok { display: grid; gap: 6px; padding: 10px 14px 12px; }
  .det .tok { padding: 0; }
  .tok .warn { display: flex; gap: 6px; align-items: flex-start; color: var(--warn); font-size: var(--fs-meta); line-height: 1.4; }
  .tr { display: flex; gap: 6px; }
  .tr .input { flex: 1; min-width: 0; }
  .add { flex-wrap: wrap; }
  .add .grow { flex: 1 1 220px; display: grid; }
  .add textarea { flex: 1 1 100%; min-height: 96px; resize: vertical; font: 12px/1.4 ui-monospace, 'Cascadia Mono', Consolas, monospace; }
  .addb { width: 100%; text-align: left; }
  .addb .grow, .build .grow { display: grid; }
  .add b, .addb b, .build b { font-weight: 500; }
  .af { display: flex; gap: 6px; flex: 1 1 100%; justify-content: flex-end; }
  .build { align-items: flex-start; }
  code { font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace; font-size: 11.5px; padding: 0 3px; border-radius: 4px; background: var(--raised); color: var(--text); }
  @media (max-width: 480px) { .det { padding-left: 14px; } }
</style>
