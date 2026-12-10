<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Voice commands → Recording: the recorded meetings (what is being read, Write notes, Read again) are on
  // the Meetings page now (components/Meetings.svelte, PROTOCOL 49.9). One line here takes you there; nothing while
  // the Meetings feature is off.
  import Icon from './Icon.svelte';
  import { featureOn } from '../lib/features.svelte';
  import { meetingsHere } from '../lib/meetings';
  import { host } from '../lib/session.svelte';
  import { openSheet } from '../lib/ui.svelte';
</script>

{#if meetingsHere(host.os, featureOn('meetings'))}
  <div class="row"><Icon name="users" /><span class="grow">Your meetings<small>Their notes, transcripts and sound, Write notes and Read again are on the Meetings page.</small></span>
    <button type="button" class="btn sm press" onclick={() => openSheet('meetings')}>Open Meetings</button></div>
{/if}
