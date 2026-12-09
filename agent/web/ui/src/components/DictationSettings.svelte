<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Voice → Dictation (PROTOCOL 49.18, lib/dictate.ts): the switch, the two shortcut pickers with a
  // one-click suggestion under each, and what it uses. Not shown where this Orbit has no Dictation (only Windows now).
  import { onDestroy, onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { DICT_LABEL, DICT_ROLES, dictHint, dictLine, dictOf, dictSuggestion, getDictation, putDictation, type Dictation, type DictRole } from '../lib/dictate';
  import { host } from '../lib/session.svelte';
  import { toast } from '../lib/ui.svelte';

  let d = $state<Dictation | null>(null), busy = $state(false);
  let timer: ReturnType<typeof setInterval> | undefined;
  const load = () => getDictation().then((x) => (d = dictOf(x))).catch(() => {});
  onMount(() => {
    load();
    timer = setInterval(() => { if (!document.hidden && d?.installing) load(); }, 1500);
  });
  onDestroy(() => clearInterval(timer));

  const line = $derived(d ? dictLine(d) : { text: '', tone: '' as const });

  async function save(p: Partial<{ on: boolean; hold: string; toggle: string }>, msg?: string) {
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

{#if d}
  <h3 class="label" id="s-voice-dictate">Dictation</h3>
  <div class="group">
    <div class="row"><Icon name="keyboard" /><span class="grow">Dictation<small class:ok={line.tone === 'ok'} class:err={line.tone === 'err'}>{line.text}</small></span>
      <button type="button" class="switch" role="switch" aria-checked={d.on} aria-label="Dictation" disabled={busy}
        onclick={() => d && save({ on: !d.on }, d.on ? 'Dictation off' : 'Dictation on')}></button></div>
    {#if d.installing}
      <div class="row"><span class="grow"><span class="bar"><span style:width="{Math.round(d.progress * 100)}%"></span></span></span></div>
    {/if}
    <div class="row"><span class="grow"><small>Uses the microphone, speech model and languages chosen above, with or without voice commands. Everything you say is typed, nothing is run as a command. Nothing leaves {host.here}: the sound isn’t kept and the text isn’t saved anywhere.</small></span></div>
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
  </div>
{/if}

<style>
  small.err { color: var(--bad, var(--err)); }
  .sug { align-self: flex-start; margin-top: 4px; }
</style>
