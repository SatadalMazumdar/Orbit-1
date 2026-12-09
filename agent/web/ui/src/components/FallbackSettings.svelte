<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Voice: "Let Claude take what Orbit doesn't know" (PROTOCOL 49.20, lib/voicekey.ts) and its model. Off by
  // default; off, Orbit asks "Did you mean…?" as before. Hidden where Claude Code can't be asked (Linux).
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import ClaudeModelPick from './ClaudeModelPick.svelte';
  import { FALLBACK_SENDS, fallbackHint, getVoiceKey, modelLabel, putVoiceKey, type VoiceKey } from '../lib/voicekey';
  import { toast } from '../lib/ui.svelte';

  let k = $state<VoiceKey | null>(null), busy = $state(false);
  onMount(() => { getVoiceKey().then((x) => (k = x)).catch(() => {}); });
  const hint = $derived(k ? fallbackHint(k) : { text: '', tone: '' as const });

  async function save(p: Parameters<typeof putVoiceKey>[0], msg: string) {
    busy = true;
    try { k = await putVoiceKey(p); toast(msg); } catch (e) { toast((e as Error).message, { error: true }); throw e; } finally { busy = false; }
  }
</script>

{#if k?.claude}
  <h3 class="label" id="s-voice-fallback">When Orbit isn’t sure</h3>
  <div class="group">
    <div class="row" id="s-voice-fallback-on"><Icon name="sparkles" /><span class="grow">Let Claude take what Orbit doesn’t know<small class:err={hint.tone === 'err'}>{hint.text}</small>
      {#if k.fallback}<small>{FALLBACK_SENDS}</small>{/if}</span>
      <button type="button" class="switch" role="switch" aria-checked={k.fallback} aria-label="Let Claude take what Orbit doesn’t know"
        disabled={busy || (!k.fallback && !k.found)}
        onclick={() => k && save({ fallback: !k.fallback }, k.fallback ? 'Orbit asks “Did you mean…?” again' : 'Claude takes what Orbit doesn’t know').catch(() => {})}></button></div>
    {#if k.fallback}
      <div class="row" id="s-voice-fallback-model"><Icon name="sparkles" /><span class="grow">Model<small>The fastest keeps commands quick.</small></span>
        <ClaudeModelPick saved={k.fallbackModel} def={k.fastModel} label="Model for what Orbit doesn’t know" disabled={busy}
          onsave={(m) => save({ fallbackModel: m }, `Claude picks with ${modelLabel(m || k!.fastModel)}`)} /></div>
    {/if}
  </div>
{/if}
