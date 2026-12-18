<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Control screen: the music screen and the desktop clock (PROTOCOL 58, Windows, both off by default).
  // The music screen: while music plays, captions (Windows Live Captions, a browser's live caption, or Orbit's own
  // speech model, marked approximate), a visualizer and a theme for the mood (guessed, or the user's). The desktop
  // clock: the desk clock drawn natively on the desktop behind the windows, for a PC without a spare screen.
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { BROWSER_CAPTION_URL, CAPTIONS, CAPTION_NAMES, MOODS, MOOD_HELP, MOOD_NAMES, MOOD_THEMES, PLACES, PLACE_NAMES, SIZES, SIZE_NAMES, SOURCE_NAMES, getDesk, getMusic, putDesk, putMusic, startLiveCaptions, type DeskView, type MusicView } from '../lib/music';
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
  // the music screen's live status: what captions now, else how to turn a source on
  let more = $state(false);
  const CAPTION_HELP: Record<string, string> = {
    auto: 'Chrome or Edge first, then Windows.', browser: 'Only Live Caption in Chrome or Edge.',
    windows: 'Only Windows Live Captions.', off: 'Only the bars and the mood colours.',
  };
  const src = $derived(mv?.state.source || '');
  const guess = $derived(mv?.state.guess ? MOOD_NAMES[mv.state.guess as keyof typeof MOOD_NAMES] || mv.state.guess : '');
  const wantsBrowser = $derived(!!mv && !src && (mv.captions === 'auto' || mv.captions === 'browser'));
  const wantsWindows = $derived(!!mv && !src && (mv.captions === 'auto' || mv.captions === 'windows') && mv.liveCaptions.installed && !mv.liveCaptions.running);
  const nowTitle = $derived.by(() => {
    const st = mv?.state, where = st?.playing ? 'Now playing' : 'Waiting for music';
    if (mv?.captions === 'off') return `${where} · Captions off`;
    return src ? `${where} · Captions from ${SOURCE_NAMES[src] || src}` : `${where} · No captions yet`;
  });
  const nowSub = $derived(mv?.state.playing && mv.state.title ? [mv.state.title, mv.state.artist].filter(Boolean).join(' · ') : 'Play something to see it here.');
  const hint = $derived.by(() => {
    if (!mv || src || mv.captions === 'off') return '';
    if (mv.captions !== 'windows') return mv.captions === 'auto' && wantsWindows ? 'Turn on Live Caption in Chrome or Edge, or open Windows Live Captions.' : 'Turn on Live Caption in Chrome or Edge.';
    if (!mv.liveCaptions.installed) return 'Windows Live Captions needs Windows 11 22H2 or later.';
    return mv.liveCaptions.running ? 'Windows Live Captions is open: play something with words.' : 'Open Windows Live Captions to caption it.';
  });
  const copyAddress = () => navigator.clipboard.writeText(BROWSER_CAPTION_URL).then(() => toast('Copied. Paste it in Chrome or Edge’s address bar.'), () => toast('Couldn’t copy. Type it in the address bar.', { error: true }));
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
      ? 'Words, bars and mood colours while music plays.' : 'Needs Windows.'}</small></span>
      <button type="button" class="switch" role="switch" aria-checked={mv.enabled} aria-label="Music screen" disabled={busy || !mv.supported}
        onclick={() => setMusic({ enabled: !mv!.enabled }, mv!.enabled ? 'Music screen off' : 'Music screen on')}></button></div>
    {#if mv.enabled}
      <div class="row now" id="s-music-lc" class:live={!!src}>
        <span class="dot" aria-hidden="true"></span>
        <span class="grow">{nowTitle}<small>{hint || nowSub}</small>
          {#if wantsBrowser || wantsWindows}
            <span class="acts">
              {#if wantsBrowser}<button type="button" class="addr press" title="Copy the address, then paste it in Chrome or Edge" onclick={copyAddress}><span class="mono">{BROWSER_CAPTION_URL}</span><Icon name="copy" size={14} /></button>{/if}
              {#if wantsWindows}<button type="button" class="btn sm press" disabled={busy} onclick={() => step(startLiveCaptions, 'Windows Live Captions opened, minimised')}>Open Windows Live Captions</button>{/if}
            </span>
          {/if}
        </span>
      </div>
      <div class="row col" id="s-music-captions"><span class="grow">Captions<button type="button" class="info" aria-label="About captions" title="About captions" aria-expanded={more} onclick={() => (more = !more)}><Icon name="info" size={15} /></button><small>{CAPTION_HELP[mv.captions] || ''}</small>
          {#if more}<small class="more">Big, animated lines are the hook, chants and drops; the rest show as subtitles. Captions are shown, never saved or sent.</small>{/if}</span>
        <div class="seg" role="radiogroup" aria-label="Captions from">
          {#each CAPTIONS as c (c)}
            <button type="button" role="radio" aria-checked={mv.captions === c} disabled={busy} title={c === 'auto' ? 'Auto (Chrome first)' : undefined} onclick={() => setMusic({ captions: c })}>{CAPTION_NAMES[c]}</button>
          {/each}
        </div></div>
      {#if mv.captions !== 'off'}
        {#if mv.captions !== 'browser'}
          <div class="row" id="s-music-lc-auto"><span class="grow">Open Windows Live Captions when music starts<small>{mv.liveCaptions.installed ? 'Minimised, out of the way.' : 'Needs Windows 11 22H2 or later.'}</small></span>
            <button type="button" class="switch" role="switch" aria-checked={mv.startLiveCaptions} aria-label="Open Windows Live Captions when music starts" disabled={busy || !mv.liveCaptions.installed}
              onclick={() => setMusic({ startLiveCaptions: !mv!.startLiveCaptions })}></button></div>
        {/if}
        <div class="row" id="s-music-speech"><span class="grow">Orbit’s speech model as backup<small>{mv.speechInstalled
          ? 'When nothing else captions. Approximate, and marked so.' : 'Set up voice commands first (Settings → Voice).'}</small></span>
          <button type="button" class="switch" role="switch" aria-checked={mv.speech === 'auto'} aria-label="Orbit’s speech model as backup" disabled={busy}
            onclick={() => setMusic({ speech: mv!.speech === 'auto' ? 'off' : 'auto' })}></button></div>
      {/if}
      <div class="row col" id="s-music-mood"><span class="grow">Mood<small>{mv.mood === 'auto'
        ? `Guessed from the music${guess ? `: ${guess} now` : ''}` : MOOD_HELP[mv.mood]}.</small></span>
        <div class="moods" role="radiogroup" aria-label="Mood">
          <button type="button" class="md press" role="radio" aria-checked={mv.mood === 'auto'} disabled={busy} onclick={() => setMusic({ mood: 'auto' })}>
            <span class="sw auto" aria-hidden="true"><i></i></span><span class="mn">Auto</span></button>
          {#each MOODS as m (m)}
            <button type="button" class="md press" role="radio" aria-checked={mv.mood === m} disabled={busy} title={MOOD_HELP[m]} onclick={() => setMusic({ mood: m })}>
              <span class="sw" aria-hidden="true" style:--mb={MOOD_THEMES[m].bg} style:--ma={MOOD_THEMES[m].a} style:--mc={MOOD_THEMES[m].b}><i></i></span><span class="mn">{MOOD_NAMES[m]}</span></button>
          {/each}
        </div></div>
      <div class="row" id="s-music-control"><span class="grow">Music takes over the control screen<small>While music plays and nobody taps it.</small></span>
        <button type="button" class="switch" role="switch" aria-checked={mv.control === 'on'} aria-label="Music takes over the control screen" disabled={busy}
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
  .row.col { display: grid; gap: 10px; } /* a column flex row that wraps (.st .row) grows its lines very tall */
  .now { align-items: flex-start; }
  .now .dot { margin: 6px 0 0 1px; width: 8px; height: 8px; border-radius: 50%; flex: none; background: var(--faint); box-shadow: 0 0 0 4px color-mix(in srgb, var(--faint) 18%, transparent); }
  .now.live .dot { background: var(--live); box-shadow: 0 0 0 4px color-mix(in srgb, var(--live) 22%, transparent); }
  .now { background: color-mix(in srgb, var(--raised) 45%, transparent); }
  .now.live { background: color-mix(in srgb, var(--live) 7%, transparent); }
  .acts { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 8px; }
  .addr {
    display: inline-flex; align-items: center; gap: 8px; min-height: 32px; padding: 0 10px; border-radius: 9px;
    background: var(--bg); border: 1px solid var(--line); color: var(--muted); max-width: 100%;
  }
  .addr .mono { color: var(--text); font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .addr:hover { color: var(--text); background: var(--raised); }
  .btn.sm { min-height: 32px; padding: 0 12px; font-size: 13px; border-radius: 9px; }
  .more { margin-top: 4px; }
  .seg { justify-self: start; }
  .info { display: inline-grid; place-items: center; width: 22px; height: 22px; margin: -3px 0 -3px 4px; vertical-align: middle; border-radius: 50%; color: var(--muted); }
  .info:hover, .info[aria-expanded='true'] { color: var(--text); background: var(--raised); }
  /* mood: a swatch per mood, as the control screen's theme picker */
  .moods { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 8px; }
  .md { display: grid; gap: 5px; padding: 4px; border-radius: 12px; text-align: left; min-width: 0; }
  .md[aria-checked='true'] { box-shadow: 0 0 0 2px var(--live); }
  .md .sw {
    position: relative; display: block; height: 38px; border-radius: 9px; overflow: hidden;
    background: radial-gradient(120% 140% at 0% 100%, color-mix(in srgb, var(--ma) 55%, transparent), transparent 60%), var(--mb);
    box-shadow: inset 0 0 0 1px color-mix(in srgb, #fff 10%, transparent);
  }
  .md .sw i { position: absolute; right: 7px; top: 7px; width: 9px; height: 9px; border-radius: 50%; background: var(--mc); }
  .md .sw.auto { background: linear-gradient(110deg, #12262a, #161a30 35%, #2a1420 65%, #150c22); }
  .md .sw.auto i { background: conic-gradient(#7fd6c2, #8c9bff, #ff2e88, #ff8a5b, #7fd6c2); }
  .mn { font-size: 12px; color: var(--muted); padding: 0 2px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .md[aria-checked='true'] .mn { color: var(--text); }
</style>
