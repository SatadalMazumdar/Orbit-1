<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Voice → Dictation (PROTOCOL 49.18, lib/dictate.ts): the switch, the two shortcut pickers with a
  // one-click suggestion under each, the speech model, the language, Claude's cleanup and Your words. Not shown where this Orbit has no Dictation (Windows and the Mac).
  import { onDestroy, onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { master, onPage } from '../lib/features.svelte'; // on its feature's page, the page's top switch is this row's
  import { DICT_LABEL, DICT_ROLES, dictHint, dictSpeechLine, dictSpeechOptions, dictLangLine, dictLangs, dictLine, dictOf, dictSuggestion, getDictation, putDictation, type DictLang, type Dictation, type DictPatch, type DictRole } from '../lib/dictate';
  import ClaudeModelPick from './ClaudeModelPick.svelte'; // Claude's cleanup (PROTOCOL 49.20)
  import DictWords from './DictWords.svelte';
  import { CLEAN_SENDS, cleanHint, modelLabel } from '../lib/voicekey';
  import { host } from '../lib/session.svelte';
  import { toast } from '../lib/ui.svelte';

  let d = $state<Dictation | null>(null), busy = $state(false);
  const flip = () => d && save({ on: !d.on }, d.on ? 'Dictation off' : 'Dictation on');
  master('dictation', () => d && { on: d.on, disabled: busy, flip, line: dictStatus });
  let timer: ReturnType<typeof setInterval> | undefined;
  const load = () => getDictation().then((x) => (d = dictOf(x))).catch(() => {});
  onMount(() => {
    load();
    timer = setInterval(() => { if (!document.hidden && d?.installing) load(); }, 1500);
  });
  onDestroy(() => clearInterval(timer));

  const line = $derived(d ? dictLine(d) : { text: '', tone: '' as const });
  const ch = $derived(cleanHint(!!d?.clean, !!d?.found));

  async function save(p: DictPatch, msg?: string) {
    busy = true;
    try {
      d = dictOf(await putDictation(p));
      const err = p.hold !== undefined ? d?.holdError : p.toggle !== undefined ? d?.toggleError : '';
      if (err) toast(err, { error: true });
      else if (msg) toast(msg);
    } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }

  const pick = (r: DictRole, id: string) => {
    const name = d?.keys.find((k) => k.id === id)?.name;
    return save({ [r]: id }, id ? `${DICT_LABEL[r]}: ${name || id}` : `${DICT_LABEL[r]} off`);
  };
</script>

{#snippet dictStatus()}<small class:ok={line.tone === 'ok'} class:err={line.tone === 'err'}>{line.text}</small>{/snippet}

{#if d}
  <h3 class="label" id={onPage('dictation') ? undefined : 's-voice-dictate'} data-anchor={onPage('dictation') ? 'voice-dictate' : undefined}>Dictation</h3>
  <div class="group">
    {#if !onPage('dictation')}
      <div class="row"><Icon name="keyboard" /><span class="grow">Dictation{@render dictStatus()}</span>
        <button type="button" class="switch" role="switch" aria-checked={d.on} aria-label="Dictation" disabled={busy} onclick={flip}></button></div>
    {/if}
    {#if d.installing}
      <div class="row"><span class="grow"><span class="bar"><span style:width="{Math.round(d.progress * 100)}%"></span></span></span></div>
    {/if}
    <div class="row"><span class="grow"><small>Uses the microphone chosen above, with or without voice commands. Everything you say is typed, nothing is run as a command. {d.clean ? 'The sound never leaves' : 'Nothing leaves'} {host.here}: the sound isn’t kept and the text isn’t saved anywhere, only Your words below.</small></span></div>
    {#each DICT_ROLES as r (r)}
      {@const id = r === 'hold' ? d.hold : d.toggle}
      {@const err = r === 'hold' ? d.holdError : d.toggleError}
      {@const sug = dictSuggestion(d, r)}
      <div class="row" id="s-voice-dictate-{r}"><Icon name="keyboard" /><span class="grow">{DICT_LABEL[r]}<small class:err={!!err}>{dictHint(d, r)}</small>
        {#if sug}<button type="button" class="btn sm ghost press sug" disabled={busy} onclick={() => sug && pick(r, sug.id)}>Use {sug.name}</button>{/if}</span>
        <select class="input" aria-label={DICT_LABEL[r]} value={id} disabled={busy} onchange={(e) => pick(r, (e.currentTarget as HTMLSelectElement).value)}>
          <option value="">Off</option>
          {#each d.keys as k (k.id)}<option value={k.id}>{k.name}</option>{/each}
        </select></div>
    {/each}
    <div class="row" id="s-voice-dictate-speech"><Icon name="mic" /><span class="grow">Speech model for dictation<small>{dictSpeechLine(d)}</small></span>
      <select class="input field" aria-label="Speech model for dictation" value={d.speech} disabled={busy}
        onchange={(e) => { const id = (e.currentTarget as HTMLSelectElement).value; save({ speech: id }, id ? `Dictations are read by ${d!.speechModels.find((m) => m.id === id)?.name ?? id}` : 'Dictation uses the commands’ speech model'); }}>
        {#each dictSpeechOptions(d) as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
      </select></div>
    <div class="row" id="s-voice-dictate-language"><Icon name="globe" /><span class="grow">Language<small>{dictLangLine(d)}</small></span>
      <select class="input" aria-label="Dictation language" value={d.language} disabled={busy}
        onchange={(e) => { const l = (e.currentTarget as HTMLSelectElement).value as DictLang; save({ language: l }, `Dictation: ${dictLangs(d!).find((x) => x.id === l)?.label ?? l}`); }}>
        {#each dictLangs(d) as l (l.id)}<option value={l.id}>{l.label}</option>{/each}
      </select></div>
    <div class="row" id="s-voice-dictate-clean"><Icon name="sparkles" /><span class="grow">Clean up with Claude<small class:err={ch.tone === 'err'}>{ch.text}</small>
      {#if d.clean}<small>{CLEAN_SENDS}</small>{/if}</span>
      <button type="button" class="switch" role="switch" aria-checked={d.clean} aria-label="Clean up with Claude" disabled={busy || (!d.clean && !d.found)}
        onclick={() => d && save({ clean: !d.clean }, d.clean ? 'Claude’s cleanup off' : 'Claude cleans up what you dictate')}></button></div>
    {#if d.clean}
      <div class="row" id="s-voice-dictate-clean-model"><Icon name="sparkles" /><span class="grow">Cleanup model<small>The fastest keeps typing quick.</small></span>
        <ClaudeModelPick saved={d.cleanModel} def={d.fastModel} label="Model for the cleanup" disabled={busy}
          onsave={(m) => save({ cleanModel: m }, `The cleanup uses ${modelLabel(m || d!.fastModel)}`)} /></div>
    {/if}
    <div class="row" id="s-voice-dictate-copy"><Icon name="copy" /><span class="grow">Copy it too<small>What you say is typed and also put on {host.here}’s clipboard, to paste again. It isn’t synced to your other devices or kept in the clipboard history.</small></span>
      <button type="button" class="switch" role="switch" aria-checked={d.copy} aria-label="Copy it too" disabled={busy}
        onclick={() => d && save({ copy: !d.copy }, d.copy ? 'Dictation only types' : 'Dictation types and copies')}></button></div>
    {#if d.pointerSupported}
      <div class="row" id="s-voice-dictate-pointer"><Icon name="mic" /><span class="grow">Show at the pointer<small>While you speak and while it’s written, small dots follow the mouse pointer. The island stays as it is.</small></span>
        <button type="button" class="switch" role="switch" aria-checked={d.pointer} aria-label="Show at the pointer" disabled={busy}
          onclick={() => d && save({ pointer: !d.pointer }, d.pointer ? 'Dictation shows on the island' : 'Dictation shows at the pointer')}></button></div>
    {/if}
    <DictWords />
  </div>
{/if}

<style>
  small.err { color: var(--bad, var(--err)); }
  .sug { align-self: flex-start; margin-top: 4px; }
</style>
