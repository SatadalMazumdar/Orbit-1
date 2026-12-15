<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Home with nothing paired yet: the two things to add, where the devices will be.
  import Icon from '../Icon.svelte';
  import { host } from '../../lib/session.svelte';
  import { openSheet } from '../../lib/ui.svelte';
</script>

<div class="add">
  <button type="button" class="slot press" onclick={() => openSheet('settings', 'pair')}>
    <span class="ic"><Icon name="phone" size={20} /></span>
    <span class="tx"><b>Add a phone</b><small>Ring it, see its battery, send it files and answer its calls from {host.here}.</small></span>
    <Icon name="qr" size={16} />
  </button>
  <button type="button" class="slot press" onclick={() => openSheet('settings', 'pair')}>
    <span class="ic"><Icon name="laptop" size={20} /></span>
    <span class="tx"><b>Add a computer</b><small>Wake it, lock it and open its screen from here.</small></span>
    <Icon name="plus" size={16} />
  </button>
</div>

<style>
  .add { display: grid; gap: 10px; grid-template-columns: repeat(auto-fit, minmax(min(260px, 100%), 1fr)); }
  .slot { display: flex; align-items: center; gap: 12px; padding: 14px 16px; border-radius: var(--hp-r, var(--r-tile)); border: 1px dashed var(--line); color: var(--muted); text-align: left; min-width: 0; }
  .slot:hover { background: var(--surface); color: var(--text); border-color: color-mix(in srgb, var(--text) 18%, var(--line)); }
  .ic { display: grid; place-items: center; width: 44px; height: 44px; border-radius: 50%; box-shadow: inset 0 0 0 1px var(--line); flex: none; }
  .tx { display: grid; gap: 2px; flex: 1; min-width: 0; }
  .tx b { font-size: var(--fs-label); font-weight: 600; color: var(--text); }
  .tx small { font-size: var(--fs-meta); line-height: 1.4; }
</style>
