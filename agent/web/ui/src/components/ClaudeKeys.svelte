<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The Ask Claude shortcuts in Settings → Voice → Ask Claude (PROTOCOL 49.16, lib/claudekeys.ts): global shortcuts,
  // each off until a preset is picked, as the meeting shortcuts. shell is GET /api/app/shell, shared with the
  // meeting shortcuts' rows (VoiceSettings.svelte); an OS without them shows nothing.
  import Icon from './Icon.svelte';
  import { CLAUDE_KEY_ACTIONS, CLAUDE_KEY_LABEL, claudeKeyHint, claudeKeysOf, setClaudeKey, type ClaudeKeyAction } from '../lib/claudekeys';
  import { toast } from '../lib/ui.svelte';

  let { shell = $bindable() }: { shell: any } = $props();
  const keys = $derived(claudeKeysOf(shell));

  async function pick(a: ClaudeKeyAction, key: string) {
    try {
      shell = await setClaudeKey(a, key);
      const k = claudeKeysOf(shell)[a];
      if (k?.error) toast(k.error, { error: true });
      else toast(key ? `${CLAUDE_KEY_LABEL[a]}: ${k?.name || key}` : `${CLAUDE_KEY_LABEL[a]} off`);
    } catch (e) { toast((e as Error).message, { error: true }); }
  }
</script>

{#each CLAUDE_KEY_ACTIONS as a (a)}
  {@const k = keys[a]}
  {#if k}
    <div class="row" id="s-voice-claude-key-{a}"><Icon name="keyboard" /><span class="grow">{CLAUDE_KEY_LABEL[a]}<small class:err={!!k.error}>{claudeKeyHint(a, k)}</small></span>
      <select class="input" aria-label={CLAUDE_KEY_LABEL[a]} value={k.key} onchange={(e) => pick(a, (e.currentTarget as HTMLSelectElement).value)}>
        <option value="">Off</option>
        {#each k.keys as o (o.id)}<option value={o.id}>{o.name}</option>{/each}
      </select></div>
  {/if}
{/each}

<style>
  small.err { color: var(--bad, var(--err)); }
</style>
