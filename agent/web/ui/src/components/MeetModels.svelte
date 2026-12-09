<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Voice → Meetings: the Claude model and the speech model meetings use (PROTOCOL 49.20, lib/voicekey.ts).
  // An older config's one Claude model stays the meetings' one; the speech model is the commands' one unless another
  // on this PC is picked, which is loaded while a meeting is listened to and freed after.
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import ClaudeModelPick from './ClaudeModelPick.svelte';
  import { getVoiceKey, meetSpeechOptions, modelLabel, putVoiceKey, type VoiceKey } from '../lib/voicekey';
  import { toast } from '../lib/ui.svelte';

  let { models, commands, claude }: {
    models: { id: string; name: string; installed: boolean; memoryBytes: number }[]; commands: string; claude: boolean;
  } = $props();

  let k = $state<VoiceKey | null>(null), busy = $state(false);
  onMount(() => { getVoiceKey().then((x) => (k = x)).catch(() => {}); });
  const speech = $derived(meetSpeechOptions(models, commands));

  async function save(p: Parameters<typeof putVoiceKey>[0], msg: string) {
    busy = true;
    try { k = await putVoiceKey(p); toast(msg); } catch (e) { toast((e as Error).message, { error: true }); throw e; } finally { busy = false; }
  }
</script>

{#if k}
  {#if claude && k.claude}
    <div class="row" id="s-voice-meeting-model"><Icon name="sparkles" /><span class="grow">Claude model in meetings<small>Answers during a meeting and the notes after. Ask Claude’s model is chosen above.</small></span>
      <ClaudeModelPick saved={k.meetModel} def="opus" label="Claude model in meetings" disabled={busy}
        onsave={(m) => save({ meetModel: m }, `Meetings use ${modelLabel(m || 'opus')}`)} /></div>
  {/if}
  {#if speech.length > 1 || k.meetSpeech}
    <div class="row" id="s-voice-meeting-speech"><Icon name="mic" /><span class="grow">Speech model in meetings
      <small>{k.meetSpeech ? 'Reads meetings. Loaded when a meeting starts, beside the one commands use, and freed when it ends: the memory shown is added while a meeting is listened to.' : 'Reads meetings: the speech model chosen above, unless another one on this PC is picked.'}</small></span>
      <select class="input field" aria-label="Speech model in meetings" value={k.meetSpeech} disabled={busy}
        onchange={(e) => { const id = (e.currentTarget as HTMLSelectElement).value; save({ meetSpeech: id }, id ? `Meetings are read by ${models.find((m) => m.id === id)?.name ?? id}` : 'Meetings use the commands’ speech model').catch(() => {}); }}>
        {#each speech as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
        {#if k.meetSpeech && !speech.some((o) => o.id === k!.meetSpeech)}<option value={k.meetSpeech}>{k.meetSpeech}</option>{/if}
      </select></div>
  {/if}
{/if}
