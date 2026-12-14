<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Listen and Record on the control screen. Listen: a hands-free dictation typed into the app in front (PROTOCOL
  // 49.18; the control screen never takes the keyboard), tap again to stop. Record: starts recording a meeting as the
  // recording shortcut does (POST /api/voice/meeting/toggle {record}: it asks first when Ask before recording is on);
  // while a meeting is on: its time, Pause / Resume and Stop (which ends it and saves the recording). The state is
  // read every 2 s (GET /api/voice, GET /api/app/control) while the page shows.
  import { onMount } from 'svelte';
  import Icon from '../Icon.svelte';
  import { elapsed, getControl, toggleDictation } from '../../lib/control';
  import { getDictation } from '../../lib/dictate';
  import { featureOn } from '../../lib/features.svelte';
  import { toggleMeet } from '../../lib/meetkeys';
  import { getVoice, pauseMeeting, type VoiceMeeting } from '../../lib/voice';
  import { now } from '../../lib/store.svelte';
  import { toast } from '../../lib/ui.svelte';

  let meet = $state<VoiceMeeting | null>(null), dictating = $state(false), dictOK = $state(false), busy = $state(''), tick = $state(Date.now());
  async function load() {
    try {
      const [v, c] = await Promise.all([getVoice(), getControl()]);
      meet = v.meeting; dictating = c.dictating;
    } catch { /* the next round */ }
  }
  onMount(() => {
    load();
    getDictation().then((d) => (dictOK = !!d?.supported)).catch(() => {}); // Windows with the dictation keys
    const i = setInterval(() => { tick = now(); if (document.visibilityState === 'visible') load(); }, 2000);
    const j = setInterval(() => (tick = now()), 1000);
    return () => { clearInterval(i); clearInterval(j); };
  });
  async function act(name: string, f: () => Promise<unknown>) {
    if (busy) return;
    busy = name;
    try { await f(); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = ''; load(); }
  }
  const listen = () => act('listen', async () => { dictating = (await toggleDictation()).dictating; });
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
  <section class="sec" aria-labelledby="ctl-voice">
    <h2 id="ctl-voice">Listen and record</h2>
    <div class="tiles">
      {#if showListen}
        <button type="button" class="ctile press" class:live={dictating} aria-pressed={dictating} disabled={busy === 'listen'} onclick={listen}>
          <span class="ic" aria-hidden="true"><Icon name={dictating ? 'stop' : 'mic'} size={22} /></span>
          <span class="tx"><b>{dictating ? 'Stop' : 'Listen'}</b><small>{dictating ? 'Types what you said' : 'Type by speaking'}</small></span>
        </button>
      {/if}
      {#if showRec}
        {#if on}
          <button type="button" class="ctile press" class:on={meet?.paused} disabled={busy === 'pause'} onclick={pause}>
            <span class="ic" aria-hidden="true"><Icon name={meet?.paused ? 'play' : 'pause'} size={22} /></span>
            <span class="tx"><b>{meet?.paused ? 'Resume' : 'Pause'}</b><small>{time}{meet?.paused ? ' · paused' : ''}</small></span>
          </button>
          <button type="button" class="ctile press bad" disabled={busy === 'record'} onclick={stop}>
            <span class="ic" aria-hidden="true"><Icon name="stop" size={22} /></span>
            <span class="tx"><b>Stop</b><small>{recording ? 'Saves the recording' : meet?.recording === 'asking' ? 'Waiting for your OK' : 'Ends the meeting'}</small></span>
          </button>
        {:else}
          <button type="button" class="ctile press" disabled={busy === 'record'} onclick={record}>
            <span class="ic" aria-hidden="true"><Icon name="mic" size={22} /></span>
            <span class="tx"><b>Record</b><small>A meeting</small></span>
          </button>
        {/if}
      {/if}
    </div>
  </section>
{/if}
