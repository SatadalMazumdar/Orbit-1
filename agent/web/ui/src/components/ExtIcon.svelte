<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // An extension's icon (docs/EXTENSIONS.md 2): a PNG/SVG data URI as an <img>, else a dashboard icon (puzzle when
  // unknown), in a rounded tile.
  import Icon from './Icon.svelte';
  import { extIcon } from '../lib/extensions';

  let { icon, size = 34 }: { icon: string | undefined; size?: number } = $props();
  const ic = $derived(extIcon(icon));
</script>

<span class="xi" style:width={`${size}px`} style:height={`${size}px`} style:border-radius={`${Math.round(size * 0.32)}px`} aria-hidden="true">
  {#if ic.src}<img src={ic.src} alt="" draggable="false" />{:else}<Icon name={ic.name} size={Math.round(size * 0.53)} />{/if}
</span>

<style>
  .xi { display: grid; place-items: center; flex: none; overflow: hidden; background: var(--raised); color: var(--text); }
  .xi img { width: 100%; height: 100%; object-fit: cover; }
</style>
