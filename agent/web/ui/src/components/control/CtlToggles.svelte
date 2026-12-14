<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // This PC's switches: Coding mode (while the feature is on here; on until turned off, as the shortcut does),
  // Do Not Disturb (for an hour, or end it) and Lock PC (a hold: it locks at once).
  import HoldButton from '../HoldButton.svelte';
  import Icon from '../Icon.svelte';
  import { codingText } from '../../lib/coding';
  import { acts } from '../../lib/devices';
  import { dndPaused, toggleDND } from '../../lib/dnd.svelte';
  import { codingHere, toggleCoding } from '../../lib/shortcuts.svelte';
  import { byId, run, selfId } from '../../lib/store.svelte';

  const self = $derived(byId(selfId()));
  const coding = $derived(codingHere(self));
  const codingOn = $derived(!!self?.codingMode?.on);
  const dnd = $derived(dndPaused());
  const canLock = $derived(acts(self).includes('lock'));
</script>

<section class="sec" aria-labelledby="ctl-tg">
  <h2 id="ctl-tg">This PC</h2>
  <div class="tiles">
    {#if coding}
      <button type="button" class="ctile press" class:on={codingOn} aria-pressed={codingOn} onclick={() => toggleCoding()}>
        <span class="ic" aria-hidden="true"><Icon name="leaf" size={22} /></span>
        <span class="tx"><b>Coding mode</b><small>{codingText(self?.codingMode, true) || 'Off'}</small></span>
      </button>
    {/if}
    <button type="button" class="ctile press" class:on={dnd} aria-pressed={dnd} onclick={() => toggleDND()}>
      <span class="ic" aria-hidden="true"><Icon name="moon" size={22} /></span>
      <span class="tx"><b>Do Not Disturb</b><small>{dnd ? 'On · tap to end' : 'For an hour'}</small></span>
    </button>
    {#if self && canLock}
      <HoldButton cls="ctile" label="lock this PC" onconfirm={() => run(self, 'lock', {}, { toast: true })}>
        <span class="ic" aria-hidden="true"><Icon name="lock" size={22} /></span>
        <span class="tx"><b>Lock PC</b><small>Hold</small></span>
      </HoldButton>
    {/if}
  </div>
</section>
