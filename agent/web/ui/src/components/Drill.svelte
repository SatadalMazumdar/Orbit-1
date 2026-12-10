<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { offOf } from '../lib/features';
  // The practice drill (lib/drill.ts): one step at a time, in a card at the bottom of the window that stays while the
  // person uses Orbit (the palette, Settings). Do it runs the step's real action; real data (the palette open,
  // privacy mode or pause on, the voice status) or the person's answer says whether it worked. Each step keeps an
  // undo for what it changed: answering, moving on, Skip, Stop and closing the card run it. Opened by ui.openDrill.
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { api } from '../lib/api';
  import { deleteClip, fetchClips } from '../lib/clips';
  import { own } from '../lib/core';
  import {
    SAMPLE, ackAfter, START, blockWords, clipUndo, drillNext, drillSteps, drillSummary, heardAfter, offAgain, phones, planOf, progress, ringTarget,
    sampleClips, sendTarget, startDrill, stepOf, stepWords, summaryLine, voiceCtx, type DrillCtx, type DrillEvent, type DrillState, type Result, type StepId,
  } from '../lib/drill';
  import { pref } from '../lib/prefs';
  import { loadPrivacy, pause, priv, resume, setPrivacy } from '../lib/privacy.svelte';
  import { host } from '../lib/session.svelte';
  import { actState, devices, extra, live, now, run, selfId, sendClip } from '../lib/store.svelte';
  import { islandOf, snoozeText } from '../lib/sync';
  import { markDone, openPalette, openSheet, toast, ui } from '../lib/ui.svelte';
  import { getVoice, type VoiceHeard, type VoiceSettings } from '../lib/voice';

  const VOICE_POLL_MS = 2000; // GET /api/voice while the voice step is on screen: what was heard, and a fix taking effect

  let voice = $state<VoiceSettings | null>(null);
  let d = $state<DrillState | null>(null);
  let busy = $state(false); // a step's call is running
  let why = $state(''); // what a failed call said
  let heard = $state<VoiceHeard | null>(null);
  let ringing = ''; // the phone the ring step rang (its failure shows in the action's state)
  let sentTo = $state(''); // the phone the ring or clipboard step reached, and when (this window's clock):
  let sentAt = $state(0); // a confirmation from it after that answers “Did it work?” by itself
  let confirmed = $state(false); // the phone said so (shown with the done words)
  let undo: (() => Promise<void>) | null = null; // puts back what the step on screen changed
  let root: HTMLElement;

  const ph = $derived(phones(devices(), selfId(), pref('phone', '')));
  const isl = $derived(islandOf(live.config));
  const ctx = $derived<DrillCtx>({
    os: host.os, ringPhone: ph.ring, sendPhone: ph.send,
    privacy: priv.v ? { on: priv.v.on, paused: priv.v.paused } : null,
    island: { on: isl.media, snoozed: !!snoozeText(isl.snoozeUntil, new Date(extra.tick)) },
    voice: voiceCtx(voice),
    off: offOf(live.config), // Settings → Features
  });
  const id = $derived(d ? stepOf(d) : null);
  const plan = $derived(id ? planOf(id, ctx) : null);
  const w = $derived(id ? stepWords(id, { mod: host.mod, here: host.here, mac: host.mac, ring: ph.ring, send: ph.send }) : null);
  const sum = $derived(d?.over ? drillSummary(d) : null);
  const titleOf = (s: StepId) => stepWords(s, { mod: host.mod, here: host.here, mac: host.mac, ring: ph.ring, send: ph.send }).title;
  const RESULT: Record<Result, string> = { done: 'Done', skipped: 'Skipped', failed: 'Didn’t work' };

  const send = (ev: DrillEvent) => { if (d) d = drillNext(d, ev, !!plan?.block); };

  async function undoNow() {
    const u = undo;
    undo = null;
    if (u) try { await u(); } catch (e) { toast((e as Error).message, { error: true }); }
  }

  // ---- each act step's real action: true when it went through; sets undo for what it changed ----
  const ACT: Partial<Record<StepId, () => Promise<boolean>>> = {
    // Find my phone's own ring (store.run); the drill stops it again unless it already stopped
    async ring() {
      const p = ringTarget(devices(), pref('phone', ''));
      if (!p) return false;
      ringing = p.id;
      sentTo = p.id; sentAt = Date.now();
      if (!own(extra.ringing, p.id)) {
        await run(p, 'ring', {}, { toast: true });
        undo = async () => { const q = devices().find((x) => x.id === p.id); if (q && own(extra.ringing, p.id)) await run(q, 'ring_stop', {}, { quiet: true }); };
      }
      markDone('ring');
      return actState(p.id, 'ring') !== 'failed';
    },
    // the sample on this PC's clipboard, then Send clipboard (POST /api/clipboard); after: the old text back, the
    // sample out of the clipboard history
    async clip() {
      const p = sendTarget(devices(), selfId(), pref('phone', ''));
      const cb = globalThis.navigator?.clipboard;
      if (!p) return false;
      if (!cb?.writeText) throw new Error('This window can’t use the clipboard.');
      sentTo = p.id; sentAt = Date.now();
      let before: string | null = null;
      try { before = await cb.readText(); } catch { /* not allowed: after, it's cleared only if it still holds the sample */ }
      try { await cb.writeText(SAMPLE); } catch { throw new Error('Orbit couldn’t copy here. Click in this window and try again.'); }
      undo = async () => {
        let cur: string | null = null;
        try { cur = await cb.readText(); } catch { /* unknown */ }
        const u = clipUndo(before, cur);
        if (u === 'restore') await cb.writeText(before ?? '');
        else if (u === 'clear') await cb.writeText('');
        try { for (const c of sampleClips((await fetchClips(SAMPLE)).items)) await deleteClip(c); } catch { /* history off, or an older Orbit */ }
      };
      return sendClip(p);
    },
    async privacy() {
      const was = !!priv.v?.on;
      if (!was && !(await setPrivacy(true))) return false;
      undo = async () => { if (offAgain(was, priv.v?.on)) await setPrivacy(false); };
      return true;
    },
    // the sample card Settings → Island → Try it shows (POST /api/island/try); it goes by itself after 8 s, and
    // DELETE takes it down as soon as the person answers or moves on (an older agent: it just times out)
    async island() {
      try { await api('/api/island/try', { method: 'POST' }); } catch (e) {
        throw new Error((e as Error).message === 'the island is off' ? 'The island is off or snoozed.' : (e as Error).message);
      }
      undo = async () => { try { await api('/api/island/try', { method: 'DELETE' }); } catch { /* gone already, or an older agent */ } };
      return true;
    },
    async pause() {
      const was = !!priv.v?.paused;
      if (!(await pause(1))) return false;
      undo = async () => { if (offAgain(was, priv.v?.paused)) await resume(); };
      return true;
    },
  };

  async function doIt() {
    if (!d || !id || !plan || plan.block || busy) return;
    if (id === 'palette') { openPalette('lock'); return; } // already watching: this only opens it
    const act = ACT[id];
    if (!act) return;
    send({ t: 'do', at: now() });
    busy = true;
    try { send((await act()) ? { t: 'acted' } : { t: 'fail' }); }
    catch (e) { why = (e as Error).message; send({ t: 'fail' }); }
    finally { busy = false; }
  }

  // the answer to “Did it work?”: what the step changed goes back at once (the ringing stops, the clipboard returns)
  async function answer(yes: boolean) {
    await undoNow();
    send({ t: yes ? 'yes' : 'no' });
  }
  async function leave(t: 'skip' | 'next' | 'stop') {
    await undoNow();
    why = '';
    heard = null;
    ringing = '';
    sentTo = ''; sentAt = 0; confirmed = false;
    send({ t });
  }
  async function retry() {
    await undoNow();
    why = '';
    send({ t: 'retry' });
  }
  const begin = () => { d = startDrill(drillSteps(ctx).map((p) => p.id)); };
  const close = () => { void undoNow(); ui.drill = false; };

  // a watch step starts watching as soon as it shows (and can run); the palette step closes the palette after
  $effect(() => {
    if (!d || !id || d.cur !== 'todo' || START[id] !== 'watch' || plan?.block) return;
    d = drillNext(d, { t: 'do', at: now() });
    if (id === 'palette') undo = async () => { ui.palette = false; ui.paletteInit = ''; };
  });
  // real data says it worked
  $effect(() => {
    if (d?.cur !== 'doing') return;
    if ((id === 'palette' && ui.palette) || (id === 'privacy' && priv.v?.on) || (id === 'pause' && priv.v?.paused)) send({ t: 'seen' });
    if (id === 'voice') {
      const h = heardAfter(voice?.status, d.since);
      if (h) { heard = h; send({ t: 'seen' }); }
    }
  });
  // the phone confirmed it rang, or that the text arrived: no need to ask. The ringing goes on until Next; the
  // clipboard comes back at once. Phones that don't confirm yet leave the question up.
  $effect(() => {
    if (d?.cur !== 'asking' || (id !== 'ring' && id !== 'clip')) return;
    if (!ackAfter(extra.acks, sentTo, id === 'ring' ? 'ring' : 'clipboard', sentAt)) return;
    confirmed = true;
    if (id === 'clip') void answer(true); else send({ t: 'yes' });
  });
  // the ring failed on the way to the phone (the stream reports it after the request went through)
  $effect(() => { if (id === 'ring' && ringing && d?.cur === 'asking' && actState(ringing, 'ring') === 'failed') send({ t: 'fail' }); });
  // the voice step reads the voice status while it's on screen
  $effect(() => {
    if (id !== 'voice') return;
    const t = setInterval(() => { getVoice().then((v) => { voice = v; }, () => {}); }, VOICE_POLL_MS);
    return () => clearInterval(t);
  });

  onMount(() => {
    root.focus({ preventScroll: true });
    // the steps are fixed once privacy mode's state and the voice settings are known (or known to be missing)
    Promise.allSettled([loadPrivacy(), getVoice().then((v) => { voice = v; })]).then(begin);
    return () => { void undoNow(); };
  });
</script>

<section class="drill" bind:this={root} tabindex="-1" aria-labelledby="drill-h">
  <header class="top">
    <span class="brand"><Icon name="list_checks" size={16} />Learn Orbit</span>
    {#if d && !d.over}
      <span class="count">{progress(d)}</span>
      <button type="button" class="btn ghost sm press" disabled={busy} onclick={() => leave('stop')}>Stop</button>
    {:else}
      <button type="button" class="ib sm press" onclick={close} aria-label="Close" title="Close"><Icon name="close" size={15} /></button>
    {/if}
  </header>

  {#if !d}
    <p class="muted" id="drill-h">Getting ready…</p>
  {:else if d.over && sum}
    <h2 id="drill-h">{summaryLine(sum)}</h2>
    <ul class="group">
      {#each d.ids as s (s)}
        {@const r = d.results[s] ?? 'skipped'}
        <li class="row" class:ok={r === 'done'}>
          <span class="mark" aria-hidden="true"><Icon name={r === 'done' ? 'check' : r === 'failed' ? 'close' : 'arrow_right'} size={14} stroke={r === 'done' ? 3 : 2} /></span>
          <span class="grow">{titleOf(s)}</span>
          <small>{RESULT[r]}</small>
        </li>
      {/each}
    </ul>
    <div class="acts">
      <button type="button" class="btn ghost sm press" onclick={begin}><Icon name="refresh" size={14} />Start again</button>
      <button type="button" class="btn primary sm press" onclick={close}>Close</button>
    </div>
  {:else if id && w && plan}
    {@const blocked = d.cur === 'todo' && !!plan.block}
    <div class="dots" aria-hidden="true">
      {#each d.ids as s, k (s)}<i class:on={k < d.i || (k === d.i && (d.cur === 'done' || d.cur === 'failed'))} class:cur={k === d.i}></i>{/each}
    </div>
    <div class="step" aria-live="polite">
      <span class="mark" class:done={d.cur === 'done'} class:bad={d.cur === 'failed'} aria-hidden="true">
        <Icon name={d.cur === 'done' ? 'check' : d.cur === 'failed' ? 'close' : w.icon} size={16} stroke={d.cur === 'done' ? 3 : 2} />
      </span>
      <div class="grow">
        <h2 id="drill-h">{w.title}</h2>
        <p>{w.how}</p>
        {#if blocked && plan.block}<p class="note warn">{blockWords(plan.block).why}</p>
        {:else if d.cur === 'doing'}<p class="note">{w.wait}</p>
        {:else if d.cur === 'asking'}<p class="note">{w.ask}</p>
        {:else if d.cur === 'done'}<p class="note good">{id === 'voice' && heard ? `Orbit heard “${heard.heard}”. ` : ''}{confirmed ? (id === 'ring' ? 'Your phone says it’s ringing. ' : 'Your phone says it got the text. ') : ''}{w.done}</p>
        {:else if d.cur === 'failed'}<p class="note warn">{why ? `${why} ` : ''}{w.no}</p>{/if}
      </div>
    </div>

    <div class="acts">
      {#if blocked && plan.block}
        <button type="button" class="btn ghost sm press" onclick={() => leave('skip')}>Skip</button>
        {#if plan.fix}<button type="button" class="btn primary sm press" onclick={() => openSheet('settings', plan.fix)}>{blockWords(plan.block).go}<Icon name="arrow_right" size={14} /></button>{/if}
      {:else if d.cur === 'todo'}
        <button type="button" class="btn ghost sm press" onclick={() => leave('skip')}>Skip</button>
        <button type="button" class="btn primary sm press" onclick={doIt}>{w.go}<Icon name="arrow_right" size={14} /></button>
      {:else if d.cur === 'doing'}
        <button type="button" class="btn ghost sm press" disabled={busy} onclick={() => leave('skip')}>Skip</button>
        {#if START[id] === 'watch' && w.go}<button type="button" class="btn sm press" onclick={doIt}>{w.go}</button>
        {:else if busy}<button type="button" class="btn primary sm press" disabled>{w.wait}</button>{/if}
      {:else if d.cur === 'asking'}
        <button type="button" class="btn ghost sm press" onclick={() => leave('skip')}>Skip</button>
        <button type="button" class="btn sm press" onclick={() => answer(false)}>No</button>
        <button type="button" class="btn primary sm press" onclick={() => answer(true)}><Icon name="check" size={14} />Yes</button>
      {:else if d.cur === 'failed'}
        <button type="button" class="btn ghost sm press" onclick={retry}><Icon name="refresh" size={14} />Try again</button>
        <button type="button" class="btn primary sm press" onclick={() => leave('next')}>Next<Icon name="arrow_right" size={14} /></button>
      {:else}
        <button type="button" class="btn primary sm press" onclick={() => leave('next')}>{d.i === d.ids.length - 1 ? 'Finish' : 'Next'}<Icon name="arrow_right" size={14} /></button>
      {/if}
    </div>
  {/if}
</section>

<style>
  .drill {
    position: fixed; right: 12px; bottom: 12px; z-index: 80; width: min(380px, calc(100% - 24px)); display: grid; gap: 10px;
    padding: 12px 14px 14px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--r-card); outline: none;
    box-shadow: 0 24px 60px -24px rgb(0 0 0 / .55); animation: rise var(--dur-smooth) var(--ease-smooth) both;
  }
  @keyframes rise { from { opacity: 0; transform: translateY(12px); } }
  .top { display: flex; align-items: center; gap: 4px; }
  .brand { flex: 1; min-width: 0; display: inline-flex; align-items: center; gap: 7px; font-size: var(--fs-meta); font-weight: 500; color: var(--muted); letter-spacing: .02em; }
  .brand :global(.icon) { color: var(--live); flex: none; }
  .count { margin-right: 4px; color: var(--muted); font-size: var(--fs-meta); font-variant-numeric: tabular-nums; }

  .dots { display: flex; gap: 3px; }
  .dots i { flex: 1; height: 3px; border-radius: 2px; background: var(--line); }
  .dots i.cur { background: color-mix(in srgb, var(--live) 45%, var(--line)); }
  .dots i.on { background: var(--live); }

  .step { display: flex; gap: 12px; align-items: flex-start; }
  .mark {
    flex: none; display: grid; place-items: center; width: 32px; height: 32px; border-radius: 50%;
    background: var(--raised); color: var(--muted); transition: background-color var(--dur-smooth), color var(--dur-smooth);
  }
  .mark.done { background: var(--live); color: var(--accent-text); animation: pop var(--dur-bouncy) var(--ease-bouncy); }
  .mark.bad { color: var(--danger); }
  @keyframes pop { from { transform: scale(.4); } }
  .grow { flex: 1; min-width: 0; }
  h2 { font-size: 15px; font-weight: 600; line-height: 1.3; }
  p { margin-top: 3px; color: var(--muted); font-size: 13px; line-height: 1.45; }
  .note { color: var(--text); font-weight: 500; }
  .note.good { color: var(--live); }
  .note.warn { color: var(--danger); }

  .acts { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; }

  .group { list-style: none; padding: 0; border: 1px solid var(--line); }
  .group .row { min-height: 40px; padding: 8px 12px; gap: 10px; }
  .group .mark { width: 24px; height: 24px; }
  .group .ok .mark { background: var(--live); color: var(--accent-text); }
  @media (prefers-reduced-motion: reduce) { .drill, .mark.done { animation: none; } }
</style>
