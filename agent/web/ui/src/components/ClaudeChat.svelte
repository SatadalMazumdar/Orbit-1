<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Ask Claude as a chat (PROTOCOL 49.14, lib/claudechat.ts): the running conversation with Claude Code, oldest first,
  // whether it was asked by voice, in Quick search or here; the box asks the next question. The header has the
  // conversation's id, the command that continues it in a terminal, and New conversation; earlier conversations can be
  // continued here or copied. Reads the agent every 400 ms while an answer is written and every 3 s otherwise, only
  // while the sheet is open and the window is visible. Answers render with the notes' Markdown renderer, which
  // escapes everything (lib/markdown.ts).
  import '../lib/md.css';
  import { onDestroy, onMount, tick } from 'svelte';
  import Icon from './Icon.svelte';
  import Sheet from './Sheet.svelte';
  import type { ApiError } from '../lib/api';
  import { askBody, askChat, CHAT_MAX, continueChat, counter, getChat, mcpLine, newChat, pasteWhere, pastWhen, placeLabel, pollMs, shortId, stopChat,
    terminalChat, turnLine, type ChatView, type PastChat } from '../lib/claudechat';
  import { renderMarkdown } from '../lib/markdown';
  import { host } from '../lib/session.svelte';
  import { openSheet, toast } from '../lib/ui.svelte';
  import { chatKey, chatKeysLine, lastTyped } from '../lib/claudekeys'; // the keys in this sheet (PROTOCOL 49.16)
  import { ui } from '../lib/ui.svelte';
  import { agents } from '../lib/agentmsg.svelte';

  let view = $state<ChatView | null>(null), fail = $state(''), text = $state(''), sending = $state(false), err = $state(''), termErr = $state('');
  let now = $state(Date.now()), acting = $state(false);
  let wrap = $state<HTMLElement>(), box = $state<HTMLTextAreaElement>();
  let timer = 0, alive = true, sentAt = 0, ctl: AbortController | null = null;
  let lastSent = ''; // the last question sent from here (Up brings it back when the conversation has none typed)

  // the sheet's scrolling body; the conversation follows the newest answer unless the reader scrolled up
  const scroller = () => wrap?.parentElement ?? null;
  const atEnd = () => { const s = scroller(); return !s || s.scrollHeight - s.scrollTop - s.clientHeight < 48; };
  const toEnd = () => tick().then(() => { const s = scroller(); if (s) s.scrollTop = s.scrollHeight; });

  async function load() {
    clearTimeout(timer);
    ctl?.abort();
    const c = (ctl = new AbortController());
    try {
      const v = await getChat(c.signal), follow = atEnd();
      view = v; fail = ''; now = Date.now();
      if (follow) toEnd();
    } catch (e) {
      const x = e as ApiError;
      if (x.cancelled || !alive) return;
      fail = x.network ? 'Can’t reach Orbit. Trying again…' : x.message;
    }
    schedule();
  }
  function schedule() {
    clearTimeout(timer);
    if (!alive || document.hidden) return;
    timer = window.setTimeout(load, pollMs(!!view?.busy, Date.now() - sentAt < 3000));
  }
  const visible = () => { if (document.hidden) clearTimeout(timer); else load(); };
  onMount(() => { load(); document.addEventListener('visibilitychange', visible); });
  onDestroy(() => { alive = false; clearTimeout(timer); ctl?.abort(); document.removeEventListener('visibilitychange', visible); });

  async function send() {
    const b = askBody(text);
    if (!b || sending || view?.busy) return;
    sending = true; err = '';
    try { await askChat(b.q); lastSent = b.q; text = ''; sentAt = Date.now(); toEnd(); load(); }
    catch (e) { err = (e as Error).message; }
    finally { sending = false; box?.focus(); }
  }
  function key(e: KeyboardEvent) { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); send(); } }

  // act: one of the header's or a past conversation's requests; its refusal is a toast, then the view is read again
  async function act(run: () => Promise<unknown>, done: string) {
    if (acting) return;
    acting = true;
    try { await run(); if (done) toast(done); } catch (e) { toast((e as Error).message, { error: true }); }
    finally { acting = false; load(); }
  }
  const stop = () => act(stopChat, '').then(() => box?.focus());
  function fresh() {
    if (view?.turns.length && !confirm('Start a new conversation? This one moves to Earlier conversations.')) return;
    termErr = '';
    act(newChat, 'New conversation. Your next question starts it.').then(() => box?.focus());
  }
  function resume(p: PastChat) {
    if (view?.turns.length && !confirm('Continue this conversation here? The one open now moves to Earlier conversations.')) return;
    termErr = '';
    act(() => continueChat(p.session), 'Your next question continues this conversation.').then(() => { toEnd(); box?.focus(); });
  }
  async function terminal() {
    if (!view?.session || acting) return;
    acting = true; termErr = '';
    try { await terminalChat(view.session); toast('Opened in a terminal'); } catch (e) { termErr = (e as Error).message; } finally { acting = false; }
  }
  const copy = (v: string, done: string) => Promise.resolve().then(() => navigator.clipboard.writeText(v))
    .then(() => toast(done), () => toast('Couldn’t copy. Select it and copy it by hand.', { error: true }));

  // keys anywhere in the sheet (lib/claudekeys.ts chatKey), before the window's own (Esc closes the sheet there); not
  // while the palette, the notifications or the agent inbox are over it
  function docKey(e: KeyboardEvent) {
    if (e.defaultPrevented || ui.palette || ui.notifs || agents.inbox || !view?.on) return;
    const k = chatKey(e, { mac: host.mac, busy: view.busy, inBox: e.target === box, empty: text === '' });
    if (!k) return;
    e.preventDefault();
    if (k === 'stop') stop();
    else if (k === 'new') {
      if (view.meeting) toast('A meeting’s conversation lasts until the meeting ends', { error: true });
      else if (!acting && (view.session || view.turns.length)) fresh();
    } else if (k === 'copy') {
      if (view.resume) copy(view.resume, 'Command copied');
      else toast('There’s no conversation to continue yet.', { error: true });
    } else if (k === 'recall') {
      const q = lastTyped(view.turns, lastSent);
      if (q) { text = q; tick().then(() => box?.setSelectionRange(q.length, q.length)); }
    }
  }

  // links in an answer: notes open in Notes; tags and task boxes do nothing here (as in the agent inbox)
  function click(e: MouseEvent) {
    const t = e.target as HTMLElement;
    if (t.closest('input[data-task]')) { e.preventDefault(); return; }
    const a = t.closest<HTMLAnchorElement>('a.wl, a.tag');
    if (!a) return;
    e.preventDefault();
    const target = a.classList.contains('wl') ? a.dataset.path || a.dataset.target || '' : '';
    if (target) openSheet('notes', /\.[a-z0-9]{1,8}$/i.test(target) ? target : `${target}.md`);
  }

  const count = $derived(counter(text.length));
  // the box has the focus once it's there (it appears with the first answer from the agent)
  let focused = false;
  $effect(() => { if (box && !focused) { focused = true; box.focus({ preventScroll: true }); } });
</script>

{#snippet tools()}
  {#if view?.on}
    <button type="button" class="btn sm press" disabled={acting || view.meeting || (!view.session && !view.turns.length)} onclick={fresh}
      title={view.meeting ? 'A meeting’s conversation lasts until the meeting ends' : undefined}><Icon name="plus" size={15} />New conversation</button>
  {/if}
{/snippet}

<svelte:document onkeydown={docKey} />

<Sheet title="Ask Claude" {tools}>
  <div class="chat" bind:this={wrap}>
    {#if fail}<p class="banner err" role="status"><Icon name="wifi_off" size={16} /><span>{fail}</span></p>{/if}

    {#if !view}
      {#if !fail}<p class="hint wait">Loading…</p>{/if}
    {:else if !view.on}
      <div class="off">
        <Icon name="message" size={28} />
        <p><b>Ask Claude is off.</b> Turn it on to ask Claude Code here, by voice and in Quick search.</p>
        <button type="button" class="btn primary press" onclick={() => openSheet('settings', 'voice-claude')}>Open Ask Claude settings</button>
      </div>
    {:else}
      {#if view.past.length}
        <details class="past">
          <summary>Earlier conversations · {view.past.length}</summary>
          <div class="group">
            {#each view.past as p (p.session)}
              <div class="row"><Icon name={p.meeting ? 'call' : 'message'} /><span class="grow"><span class="title">{p.title || 'Untitled'}</span>
                <small>{pastWhen(p.at, now)}{' · '}{placeLabel(p.where, host.here)}{p.dir ? ` · ${p.dir}` : ''}</small></span>
                <button type="button" class="btn sm press" disabled={acting || view.meeting} onclick={() => resume(p)}
                  title={view.meeting ? 'Not while a meeting is on' : undefined}>Continue here</button>
                <button type="button" class="ib sm press" disabled={!p.resume} onclick={() => copy(p.resume, 'Command copied')}
                  aria-label={`Copy command for “${p.title || 'Untitled'}”`} title="Copy command"><Icon name="copy" size={15} /></button></div>
            {/each}
          </div>
        </details>
      {/if}

      {#if view.session}
        <section class="conv" aria-label="This conversation">
          <div class="idline">
            <span class="k">Conversation id</span>
            <button type="button" class="id" title={view.session} onclick={() => copy(view!.session, 'Conversation id copied')}>{shortId(view.session)}</button>
            <span class="k">{placeLabel(view.where, host.here)}</span>
          </div>
          <div class="acts">
            <button type="button" class="btn sm press" disabled={!view.resume} onclick={() => copy(view!.resume, 'Command copied')}><Icon name="copy" size={15} />Copy command</button>
            <button type="button" class="btn sm press" disabled={acting} onclick={terminal}><Icon name="terminal" size={15} />Open in terminal</button>
          </div>
          {#if view.resume}<code class="cmd" title={view.resume}>{view.resume}</code>{/if}
          <small class="hint">{pasteWhere(view.where, host.here)}.</small>
          {#if termErr}<small class="err" role="alert">{termErr}</small>{/if}
        </section>
      {/if}

      {#if view.meeting}<p class="banner" role="status"><Icon name="call" size={16} /><span>A meeting is on: questions go to its conversation and answers stay silent.</span></p>{/if}

      {#if view.turns.length}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
        <ol class="log" aria-label="Conversation" onclick={click}>
          {#each view.turns as t (t.id)}
            {@const line = turnLine(t)}
            <li class="turn">
              <div class="q"><p>{t.q}</p>{#if t.voice}<span class="spoken" title="Spoken"><Icon name="mic" size={13} /><span class="sr">Spoken</span></span>{/if}</div>
              {#if t.a}<div class="a md">{@html renderMarkdown(t.a)}</div>{/if}
              {#if line.text}<small class="state" class:err={line.tone === 'err'} class:live={t.state === 'asking'} role={t.state === 'asking' ? 'status' : undefined}>{line.text}</small>{/if}
            </li>
          {/each}
        </ol>
      {:else}
        <p class="empty">Type a question for Claude Code. What you ask with “Orbit, ask Claude …” or in Quick search lands in this same conversation.</p>
      {/if}

      <div class="compose">
        {#if err}<p class="err" role="alert">{err}</p>{/if}
        <form class="say" onsubmit={(e) => { e.preventDefault(); send(); }}>
          <textarea class="input" rows="1" bind:this={box} bind:value={text} onkeydown={key} maxlength={CHAT_MAX}
            placeholder={view.meeting ? 'Ask about the meeting…' : 'Ask Claude…'} aria-label="Your question"></textarea>
          {#if view.busy}
            <button type="button" class="btn press" disabled={acting} onclick={stop}><Icon name="stop" size={15} />Stop</button>
          {:else}
            <button type="submit" class="btn primary press" disabled={!askBody(text) || sending}>{#if sending}<span class="spin"></span>{:else}<Icon name="send" size={15} />{/if}Send</button>
          {/if}
        </form>
        <p class="hint keys"><span><kbd>Enter</kbd> sends · <kbd>Shift</kbd> <kbd>Enter</kbd> new line · <kbd>Esc</kbd> stops
          · <span class="more" title={chatKeysLine(host.mac)}>Keyboard</span><span class="sr">{chatKeysLine(host.mac)}</span></span>{#if count}<span class="count" aria-live="polite">{count}</span>{:else if mcpLine(view.mcp.length)}<span title={view.mcp.join(', ')}>{mcpLine(view.mcp.length)}</span>{/if}</p>
      </div>
    {/if}
  </div>
</Sheet>

<style>
  .chat { min-height: 100%; box-sizing: border-box; display: flex; flex-direction: column; gap: 12px; }
  .banner { display: flex; align-items: center; gap: 8px; padding: 10px 12px; border-radius: 12px; background: var(--surface); font-size: 13.5px; color: var(--muted); }
  .banner :global(svg) { flex: none; }
  .banner.err { color: var(--bad); }
  .wait { padding: 24px 0; text-align: center; }
  .off { display: grid; justify-items: center; gap: 12px; margin: auto; padding: 32px 8px; text-align: center; color: var(--muted); max-width: 420px; }
  .off b { color: var(--text); font-weight: 600; }
  .past summary { cursor: pointer; padding: 6px 4px; font-size: var(--fs-meta); color: var(--muted); }
  .past .group { margin-top: 4px; }
  .past .title { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .conv { display: grid; gap: 6px; padding: 10px 12px; border-radius: 12px; border: 1px solid var(--line); }
  .idline { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; }
  .k { font-size: var(--fs-meta); color: var(--muted); }
  .id { all: unset; cursor: pointer; font-family: ui-monospace, monospace; font-size: 13px; color: var(--text); border-bottom: 1px dotted var(--muted); }
  .id:focus-visible { outline: 2px solid var(--live); outline-offset: 2px; border-radius: 2px; }
  .acts { display: flex; gap: 6px; flex-wrap: wrap; }
  .cmd { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12px; color: var(--muted); user-select: all; }
  .log { list-style: none; margin: 0; padding: 0; display: grid; gap: 18px; }
  .turn { display: grid; gap: 8px; }
  .q { justify-self: end; max-width: 85%; display: flex; gap: 6px; align-items: flex-start; padding: 8px 12px; border-radius: 14px 14px 4px 14px;
    background: color-mix(in srgb, var(--live) 12%, var(--surface)); }
  .q p { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; font-size: 15px; line-height: 1.45; }
  .spoken { color: var(--muted); flex: none; margin-top: 3px; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  .a.md { font-size: 15px; line-height: 1.6; }
  .state { color: var(--muted); font-size: var(--fs-meta); }
  .state.err { color: var(--bad); }
  .state.live::after { content: ''; display: inline-block; width: 6px; height: 6px; margin-left: 6px; border-radius: 50%; background: var(--live); animation: blink 1.1s ease-in-out infinite; vertical-align: middle; }
  @keyframes blink { 50% { opacity: .25; } }
  @media (prefers-reduced-motion: reduce) { .state.live::after { animation: none; } }
  .empty { margin: auto 0; padding: 24px 4px; text-align: center; color: var(--muted); font-size: 14px; }
  .compose { position: sticky; bottom: 0; margin-top: auto; padding: 8px 0 4px; background: var(--bg); display: grid; gap: 6px; }
  .say { display: flex; gap: 8px; align-items: flex-end; }
  .say textarea { flex: 1; min-height: 44px; max-height: 30vh; field-sizing: content; padding: 11px 14px; border-radius: 14px; background: var(--surface); font-size: 15px; resize: none; }
  .say .btn { min-height: 44px; border-radius: 14px; }
  .keys { display: flex; justify-content: space-between; gap: 8px; }
  .count { font-variant-numeric: tabular-nums; }
  .more { text-decoration: underline dotted; cursor: help; }
</style>
