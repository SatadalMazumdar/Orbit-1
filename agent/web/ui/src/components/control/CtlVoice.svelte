<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Listen and Record on the control screen. Listen: a hands-free dictation typed into the app in front (PROTOCOL
  // 49.18; the control screen never takes the keyboard), tap again to stop. Record: starts recording a meeting as the
  // recording shortcut does (POST /api/voice/meeting/toggle {record}: it asks first when Ask before recording is on);
  // while a meeting is on the two give way to its time, Pause / Resume and Stop (which ends it and saves the
  // recording). The state is read every 2 s while the page shows (GET /api/voice here; whether a dictation is on
  // comes with the screen's shared read of GET /api/app/control, lib/control.svelte.ts).
  import { onMount } from 'svelte';
  import Icon from '../Icon.svelte';
  import { elapsed, toggleDictation } from '../../lib/control';
  import { ctl, setDictating, watchControl } from '../../lib/control.svelte';
  import { getDictation } from '../../lib/dictate';
  import { featureOn } from '../../lib/features.svelte';
  import { toggleMeet } from '../../lib/meetkeys';
  import { getVoice, pauseMeeting, type VoiceMeeting } from '../../lib/voice';
  import { now } from '../../lib/store.svelte';
  import { toast } from '../../lib/ui.svelte';

  let meet = $state<VoiceMeeting | null>(null), dictOK = $state(false), busy = $state(''), tick = $state(Date.now());
  async function load() {
    try {
      meet = (await getVoice()).meeting;
    } catch { /* the next round */ }
  }
  onMount(() => {
    load();
    const stop = watchControl();
    getDictation().then((d) => (dictOK = !!d?.supported)).catch(() => {}); // Windows with the dictation keys
    const i = setInterval(() => { tick = now(); if (document.visibilityState === 'visible') load(); }, 2000);
    const j = setInterval(() => (tick = now()), 1000);
    return () => { clearInterval(i); clearInterval(j); stop(); };
  });
  async function act(name: string, f: () => Promise<unknown>) {
    if (busy) return;
    busy = name;
    try { await f(); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = ''; load(); }
  }
  const listen = () => act('listen', async () => { setDictating((await toggleDictation()).dictating); });
  const dictating = $derived(ctl.dictating);
  const record = () => act('record', () => toggleMeet(true));
  const pause = () => act('pause', () => pauseMeeting(!meet?.paused));
  // Stop: a recording (or its consent ask) stops through record; a meeting only listened to ends through listen
  const stop = () => act('record', () => toggleMeet(meet?.recording === 'on' || meet?.recording === 'asking'));

  const showListen = $derived(featureOn('dictation') && dictOK);
  const showRec = $derived(featureOn('meetings') && !!meet?.supported);
  const on = $derived(!!meet?.on);
  const recording = $derived(on && meet?.recording === 'on');
  const time = $derived(on ? elapsed(meet?.since, tick, meet?.paused ? meet?.pausedSince : undefined) : '');
</script>

{#if showListen || showRec}
  <div class="voice" role="group" aria-label="Listen and record">
    {#if showRec && on}
      <div class="rec" class:paused={meet?.paused} role="status">
        <i class="dot" aria-hidden="true"></i>
        <span class="tx"><b>{time}</b><small>{meet?.paused ? 'Paused' : recording ? 'Recording' : meet?.recording === 'asking' ? 'Waiting for your OK' : 'Listening'}</small></span>
      </div>
      <button type="button" class="vb round press" disabled={busy === 'pause'} onclick={pause} aria-label={meet?.paused ? 'Resume' : 'Pause'}>
        <Icon name={meet?.paused ? 'play' : 'pause'} />
      </button>
      <button type="button" class="vb round stop press" disabled={busy === 'record'} onclick={stop}
        aria-label={recording ? 'Stop and save the recording' : 'End the meeting'}><Icon name="stop" /></button>
    {:else}
      {#if showListen}
        <button type="button" class="vb press" class:live={dictating} aria-pressed={dictating} disabled={busy === 'listen'} onclick={listen}
          title={dictating ? 'Types what you said' : 'Type by speaking'}>
          <Icon name={dictating ? 'stop' : 'mic'} /><b>{dictating ? 'Stop' : 'Listen'}</b>
        </button>
      {/if}
      {#if showRec}
        <button type="button" class="vb press" disabled={busy === 'record'} onclick={record} title="Record a meeting"><i class="dot" aria-hidden="true"></i><b>Record</b></button>
      {/if}
    {/if}
  </div>
{/if}

<style>
  .voice { display: flex; align-items: center; gap: 0.6em; flex: 1; min-width: 0; }
  .vb {
    display: flex; align-items: center; justify-content: center; gap: 0.55em; flex: 1 1 0; min-width: 0; height: 3.4em; padding: 0 1em; border-radius: 1.7em;
    background: var(--tile); box-shadow: var(--edge);
  }
  .vb b { font-size: 1em; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .vb:disabled { opacity: 0.5; }
  .vb.live { background: color-mix(in srgb, var(--live) 18%, var(--tile)); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--live) 40%, transparent); color: var(--live); }
  .vb.round { flex: none; width: 3.4em; padding: 0; }
  .vb.stop { background: var(--danger); color: #fff; box-shadow: none; }
  .dot { display: block; flex: none; width: 0.8em; height: 0.8em; border-radius: 50%; background: var(--danger); }
  .rec { display: flex; align-items: center; gap: 0.7em; flex: 1 1 0; min-width: 0; height: 3.4em; padding: 0 1.1em; border-radius: 1.7em;
    background: color-mix(in srgb, var(--danger) 14%, var(--tile)); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--danger) 36%, transparent); }
  .rec .dot { animation: ctl-rec 1.6s ease-in-out infinite; }
  .rec.paused .dot { animation: none; background: var(--faint); }
  .rec .tx { display: grid; min-width: 0; }
  .rec b { font-size: 1.1em; font-weight: 600; line-height: 1.1; font-variant-numeric: tabular-nums; }
  .rec small { font-size: 0.76em; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  @keyframes ctl-rec { 50% { opacity: 0.25; } }
  @media (prefers-reduced-motion: reduce) { .rec .dot { animation: none; } }
</style>
