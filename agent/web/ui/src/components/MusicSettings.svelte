<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Control screen: the music screen and the desktop clock (PROTOCOL 58, Windows, both off by default).
  // The music screen: while music plays, captions (Windows Live Captions, a browser's live caption, or Orbit's own
  // speech model, marked approximate), a visualizer and a theme for the mood (guessed, or the user's). The desktop
  // clock: the desk clock drawn natively on the desktop behind the windows, for a PC without a spare screen.
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { MOODS, MOOD_HELP, MOOD_NAMES, PLACES, PLACE_NAMES, SIZES, SIZE_NAMES, SOURCE_NAMES, getDesk, getMusic, putDesk, putMusic, startLiveCaptions, type DeskView, type MusicView } from '../lib/music';
  import { toast } from '../lib/ui.svelte';

  let mv = $state<MusicView | null>(null), dv = $state<DeskView | null>(null), busy = $state(false);
  async function load() {
    try { [mv, dv] = await Promise.all([getMusic(), getDesk()]); } catch { /* an older agent: no rows */ }
  }
  onMount(() => {
    load();
    const i = setInterval(() => { if (document.visibilityState === 'visible') load(); }, 5000);
    return () => clearInterval(i);
  });
  async function step(f: () => Promise<unknown>, msg = '') {
    busy = true;
    try { await f(); if (msg) toast(msg); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; load(); }
  }
  const setMusic = (p: Parameters<typeof putMusic>[0], msg = '') => step(() => putMusic(p), msg);
  const setDesk = (p: Parameters<typeof putDesk>[0], msg = '') => step(() => putDesk(p), msg);
  const deskState = $derived.by(() => {
    const s = dv?.status;
    if (!s?.shown) return 'Off';
    if (s.error) return s.error;
    const where = s.windows === 1 ? 'On the desktop' : `On ${s.windows} displays`;
    const why: Record<string, string> = { covered: 'resting: windows cover it', fullscreen: 'resting: something is full screen', saver: 'resting: battery saver' };
    return `${where}, behind your windows${s.paused ? ` · ${why[s.paused] || s.paused}` : s.animated ? ' · music' : ''}`;
  });
  const displayLabel = (d: DeskView['displays'][number], i: number) => `${d.primary ? 'Main display' : `Display ${i + 1}`} · ${d.w} × ${d.h}`;
</script>

{#if mv}
  <h3 class="label" id="s-music">Music screen</h3>
  <div class="group">
    <div class="row" id="s-music-on"><Icon name="music" /><span class="grow">Music screen<small>{mv.supported
      ? 'While music plays: the words as they’re sung, bars that move with it, and colours for its mood, on this screen and the desktop clock. Captions are shown, never saved or sent.'
      : 'Needs Windows: it listens to what this PC plays and reads Windows Live Captions.'}</small></span>
      <button type="button" class="switch" role="switch" aria-checked={mv.enabled} aria-label="Music screen" disabled={busy || !mv.supported}
        onclick={() => setMusic({ enabled: !mv!.enabled }, mv!.enabled ? 'Music screen off' : 'Music screen on')}></button></div>
    {#if mv.enabled}
      <div class="row" id="s-music-captions"><Icon name="message" /><label class="grow" for="mus-caps">Captions<small>{mv.state.source
        ? `Now from ${SOURCE_NAMES[mv.state.source] || mv.state.source}.`
        : 'Windows Live Captions first, then a browser’s live caption, then Orbit’s own speech model.'} Big, animated lines are the hook, chants and drops; the rest show as subtitles.</small></label>
        <select id="mus-caps" class="input" value={mv.captions} disabled={busy} onchange={(e) => setMusic({ captions: e.currentTarget.value })}>
          <option value="auto">On</option><option value="off">Off</option>
        </select></div>
      {#if mv.captions === 'auto'}
        <div class="row" id="s-music-lc"><span class="grow">Windows Live Captions<small>{!mv.liveCaptions.installed ? 'Needs Windows 11 22H2 or later.'
          : mv.liveCaptions.running ? 'Open. Orbit reads its words; you can minimise it.' : 'Closed. Win + Ctrl + L opens it too.'}</small></span>
          {#if mv.liveCaptions.installed && !mv.liveCaptions.running}<button type="button" class="btn press" disabled={busy} onclick={() => step(startLiveCaptions, 'Live Captions opened, minimised')}>Open</button>{/if}</div>
        <div class="row" id="s-music-lc-auto"><span class="grow">Open Live Captions when music starts<small>Minimised, out of the way.</small></span>
          <button type="button" class="switch" role="switch" aria-checked={mv.startLiveCaptions} aria-label="Open Live Captions when music starts" disabled={busy || !mv.liveCaptions.installed}
            onclick={() => setMusic({ startLiveCaptions: !mv!.startLiveCaptions })}></button></div>
        <div class="row" id="s-music-speech"><span class="grow">Orbit’s speech model as a last resort<small>{mv.speechInstalled
          ? 'When nothing else captions, Orbit listens itself. Approximate on music, and marked so.'
          : 'Set up voice commands first (Settings → Voice): it uses the same light model.'}</small></span>
          <button type="button" class="switch" role="switch" aria-checked={mv.speech === 'auto'} aria-label="Orbit’s speech model as a last resort" disabled={busy}
            onclick={() => setMusic({ speech: mv!.speech === 'auto' ? 'off' : 'auto' })}></button></div>
      {/if}
      <div class="row wrap" id="s-music-mood"><Icon name="sparkles" /><span class="grow">Mood<small>{mv.mood === 'auto'
        ? `Guessed from the tempo, the beat, how loud and bright it is, and the title${mv.state.guess ? `: ${MOOD_NAMES[mv.state.guess as keyof typeof MOOD_NAMES] || mv.state.guess} now` : ''}.`
        : MOOD_HELP[mv.mood]}</small></span>
        <div class="moods" role="radiogroup" aria-label="Mood">
          <button type="button" class="chip" role="radio" aria-checked={mv.mood === 'auto'} disabled={busy} onclick={() => setMusic({ mood: 'auto' })}>Auto</button>
          {#each MOODS as m (m)}
            <button type="button" class="chip mood-{m}" role="radio" aria-checked={mv.mood === m} disabled={busy} title={MOOD_HELP[m]} onclick={() => setMusic({ mood: m })}>{MOOD_NAMES[m]}</button>
          {/each}
        </div></div>
      <div class="row" id="s-music-control"><span class="grow">Take over the control screen<small>While music plays and nobody taps it. With more screens, each takes a part: the captions, the bars, what’s playing.</small></span>
        <button type="button" class="switch" role="switch" aria-checked={mv.control === 'on'} aria-label="Take over the control screen" disabled={busy}
          onclick={() => setMusic({ control: mv!.control === 'on' ? 'off' : 'on' })}></button></div>
    {/if}
  </div>
{/if}

{#if dv}
  <h3 class="label" id="s-deskclock">Desktop clock</h3>
  <div class="group">
    <div class="row" id="s-deskclock-on"><Icon name="clock" /><span class="grow">Show on the desktop<small>{dv.supported
      ? `For one screen: the clock on your desktop, behind every window, above the wallpaper. Drawn by Orbit itself: once a minute, nothing in between. ${deskState}.`
      : 'Needs Windows.'}</small></span>
      <button type="button" class="switch" role="switch" aria-checked={dv.enabled} aria-label="Show the clock on the desktop" disabled={busy || !dv.supported}
        onclick={() => setDesk({ enabled: !dv!.enabled }, dv!.enabled ? 'Desktop clock off' : 'Desktop clock on')}></button></div>
    {#if dv.enabled}
      <div class="row" id="s-deskclock-place"><label class="grow" for="dk-place">Where<small>A corner, or the whole desktop instead of the wallpaper.</small></label>
        <select id="dk-place" class="input" value={dv.place} disabled={busy} onchange={(e) => setDesk({ place: e.currentTarget.value })}>
          {#each PLACES as p (p)}<option value={p}>{PLACE_NAMES[p]}</option>{/each}
        </select></div>
      {#if dv.place !== 'full'}
        <div class="row" id="s-deskclock-size"><label class="grow" for="dk-size">Size</label>
          <select id="dk-size" class="input" value={dv.size} disabled={busy} onchange={(e) => setDesk({ size: e.currentTarget.value })}>
            {#each SIZES as z (z)}<option value={z}>{SIZE_NAMES[z]}</option>{/each}
          </select></div>
      {/if}
      <div class="row" id="s-deskclock-display"><label class="grow" for="dk-mon">Display</label>
        <select id="dk-mon" class="input" value={dv.monitor} disabled={busy} onchange={(e) => setDesk({ monitor: e.currentTarget.value })}>
          <option value="">Main display</option>
          {#if dv.displays.length > 1}<option value="all">Every display</option>{/if}
          {#each dv.displays as d, i (d.id)}{#if !d.primary}<option value={d.id}>{displayLabel(d, i)}</option>{/if}{/each}
        </select></div>
      <div class="row" id="s-deskclock-seconds"><span class="grow">Seconds<small>It then draws every second instead of every minute.</small></span>
        <button type="button" class="switch" role="switch" aria-checked={dv.seconds} aria-label="Seconds" disabled={busy} onclick={() => setDesk({ seconds: !dv!.seconds })}></button></div>
      <div class="row" id="s-deskclock-music"><span class="grow">Music on the desktop<small>{mv?.enabled ? 'While music plays: what’s playing, the captions and the bars. It rests while windows cover it, a game or film is full screen, or battery saver is on.' : 'Turn on the music screen above first.'}</small></span>
        <button type="button" class="switch" role="switch" aria-checked={dv.music} aria-label="Music on the desktop" disabled={busy} onclick={() => setDesk({ music: !dv!.music })}></button></div>
    {/if}
  </div>
{/if}

<style>
  .row.wrap { flex-wrap: wrap; }
  .moods { display: flex; flex-wrap: wrap; gap: 6px; justify-content: flex-end; }
  .chip { padding: 5px 11px; border-radius: 999px; font-size: 13px; background: var(--raised); color: var(--text); box-shadow: inset 0 0 0 1px var(--line); }
  .chip[aria-checked='true'] { box-shadow: 0 0 0 2px var(--live); }
  .mood-calm { background: #12262a; color: #7fd6c2; }
  .mood-sad { background: #161a30; color: #8c9bff; }
  .mood-upbeat { background: #2a1420; color: #ff8a5b; }
  .mood-energetic { background: #150c22; color: #ff2e88; }
</style>
