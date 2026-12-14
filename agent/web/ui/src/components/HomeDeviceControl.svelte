<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // One smart device's main control (PROTOCOL 54), shared by Settings → Home → Devices and the header's Home popover:
  // Run for a scene, Lock/Unlock for a lock, an on/off switch for anything with an on state. Nothing for read-only
  // devices and sensors (the Home page gives sensors their Armed switch itself).
  import Icon from './Icon.svelte';
  import type { Command, HomeDevice } from '../lib/home';

  let { d, oncontrol }: { d: HomeDevice; oncontrol: (d: HomeDevice, c: Command) => void } = $props();
  const s = $derived(d.state);
</script>

{#if d.kind === 'scene' && !d.readOnly}
  <button type="button" class="btn sm press" disabled={!s?.online && !!s} onclick={() => oncontrol(d, { on: true })}><Icon name="play" size={14} />Run</button>
{:else if d.kind === 'lock' && s && typeof s.locked === 'boolean'}
  <button type="button" class="btn sm press" disabled={!s.online} onclick={() => oncontrol(d, { locked: !s.locked })}><Icon name="lock" size={14} />{s.locked ? 'Unlock' : 'Lock'}</button>
{:else if !d.readOnly && d.kind !== 'sensor' && s && typeof s.on === 'boolean'}
  <button type="button" class="switch" role="switch" aria-checked={!!s.on} aria-label={d.name} disabled={!s.online} onclick={() => oncontrol(d, { on: !s.on })}></button>
{/if}
