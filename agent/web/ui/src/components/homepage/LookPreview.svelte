<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // A look, drawn small (Customise Home): the page's own shapes, in the theme's colours, so the four are told
  // apart at a glance. Decoration only: the button around it carries the name.
  let { look }: { look: string } = $props();
</script>

<svg class="lp" viewBox="0 0 132 84" aria-hidden="true" focusable="false">
  {#if look === 'focus'}
    <!-- a greeting, one large sentence, chips, the devices as one line -->
    <rect class="t3" x="10" y="12" width="26" height="3" rx="1.5" />
    <rect class="t1" x="10" y="21" width="84" height="7" rx="3.5" />
    <rect class="t2" x="10" y="32" width="56" height="7" rx="3.5" />
    <rect class="a" x="10" y="46" width="24" height="8" rx="4" />
    {#each [0, 1, 2, 3] as i (i)}<rect class="p" x={10 + i * 29} y="60" width="25" height="7" rx="3.5" />{/each}
    {#each [0, 1, 2, 3, 4] as i (i)}<circle class={i === 3 ? 'ring off' : 'ring'} cx={15 + i * 13} cy="75" r="3.4" />{/each}
  {:else if look === 'console'}
      <!-- one line of status, numbers in a row, a table -->
      <circle class="a" cx="9" cy="10" r="2" /><rect class="t1" x="14" y="8.5" width="46" height="3" rx="1.5" /><rect class="t3" x="64" y="8.5" width="24" height="3" rx="1.5" />
      <line class="l" x1="6" y1="16" x2="126" y2="16" />
      {#each [0, 1, 2, 3] as i (i)}
        <rect class="t1" x={8 + i * 30} y="21" width="10" height="5" rx="1.5" /><rect class="t3" x={8 + i * 30} y="29" width="20" height="2.4" rx="1.2" />
        {#if i}<line class="l" x1={4 + i * 30} y1="20" x2={4 + i * 30} y2="33" />{/if}
      {/each}
      <line class="l" x1="6" y1="38" x2="126" y2="38" />
      {#each [0, 1, 2, 3, 4] as i (i)}
        <circle class={i === 4 ? 'ring off' : 'ring'} cx="10" cy={45 + i * 8} r="2.3" />
        <rect class={i === 2 ? 't3' : 't2'} x={i === 2 ? 22 : 16} y={43.6 + i * 8} width={i === 2 ? 24 : 32} height="2.8" rx="1.4" />
        <rect class="t3" x="62" y={43.6 + i * 8} width="16" height="2.8" rx="1.4" />
        <rect class="t3" x="90" y={43.6 + i * 8} width="10" height="2.8" rx="1.4" />
        <rect class="p" x="112" y={42 + i * 8} width="12" height="6" rx="3" />
        <line class="l" x1="6" y1={50 + i * 8} x2="126" y2={50 + i * 8} />
      {/each}
  {:else if look === 'rings'}
      <!-- the sentence and the actions on one side, the devices around this computer on the other -->
      <rect class="p" x="6" y="8" width="46" height="34" rx="6" />
      <circle class="a" cx="12.5" cy="15" r="1.6" /><rect class="t3" x="16" y="13.6" width="16" height="2.8" rx="1.4" />
      <rect class="t1" x="11" y="21" width="34" height="4" rx="2" /><rect class="t2" x="11" y="28" width="22" height="4" rx="2" />
      {#each [0, 1, 2, 3] as i (i)}<rect class="p" x={6 + (i % 2) * 24} y={47 + Math.floor(i / 2) * 10} width="22" height="7" rx="3.5" />{/each}
      <rect class="p" x="6" y="68" width="46" height="9" rx="4" />
      <circle class="orb" cx="92" cy="43" r="29" />
      <circle class="orb in" cx="92" cy="43" r="12.5" />
      <circle class="hub" cx="92" cy="43" r="8" />
      <circle class="ring" cx="92" cy="14" r="5" /><circle class="ring" cx="119.6" cy="34" r="5" /><circle class="ring" cx="109" cy="66.5" r="5" />
      <circle class="ring off" cx="75" cy="66.5" r="5" /><circle class="ring" cx="64.4" cy="34" r="5" />
      <circle class="moon" cx="100" cy="10" r="2.2" /><circle class="moon" cx="58.5" cy="27" r="2.2" />
  {:else}
      <!-- Overview: the panel with its numbers, then shortcuts and grouped devices beside a rail -->
      <rect class="p" x="6" y="6" width="120" height="30" rx="7" />
      <circle class="a" cx="13" cy="13.5" r="1.7" /><rect class="t3" x="17" y="12" width="16" height="2.8" rx="1.4" />
      <rect class="t1" x="12" y="18.5" width="44" height="4.4" rx="2.2" /><rect class="t2" x="12" y="25.5" width="28" height="4.4" rx="2.2" />
      {#each [0, 1, 2, 3] as i (i)}<rect class="q" x={78 + (i % 2) * 23} y={10 + Math.floor(i / 2) * 12} width="21" height="10" rx="3" />{/each}
      {#each [0, 1, 2] as i (i)}<rect class="p" x={6 + i * 28} y="40" width="26" height="10" rx="4" />{/each}
      <rect class="p" x="6" y="54" width="82" height="9" rx="4" /><circle class="ring" cx="12.5" cy="58.5" r="2.6" />
      {#each [0, 1, 2] as i (i)}<rect class="p" x={6 + i * 28} y="66" width="26" height="14" rx="4" /><circle class={i === 2 ? 'ring off' : 'ring'} cx={12.5 + i * 28} cy="72" r="2.6" />{/each}
      <rect class="p warn" x="92" y="40" width="34" height="18" rx="4" /><rect class="p" x="92" y="62" width="34" height="18" rx="4" />
      <rect class="t2" x="96" y="44.5" width="20" height="2.6" rx="1.3" /><rect class="t3" x="96" y="50" width="14" height="2.6" rx="1.3" />
      <rect class="t3" x="96" y="66.5" width="20" height="2.6" rx="1.3" /><rect class="t3" x="96" y="72" width="14" height="2.6" rx="1.3" />
  {/if}
</svg>

<style>
  .lp { display: block; width: 100%; height: auto; border-radius: 10px; background: var(--bg); }
  .p { fill: var(--raised); }
  .q { fill: color-mix(in srgb, var(--text) 9%, transparent); }
  .warn { fill: color-mix(in srgb, var(--warn) 22%, var(--raised)); }
  .a { fill: var(--tint, var(--live)); }
  .t1 { fill: var(--text); opacity: .86; }
  .t2 { fill: var(--muted); opacity: .7; }
  .t3 { fill: var(--muted); opacity: .38; }
  .l { stroke: var(--line); stroke-width: 1; }
  .ring { fill: none; stroke: var(--live); stroke-width: 1.6; }
  .ring.off { stroke: var(--faint); stroke-dasharray: 2 2; }
  .orb { fill: none; stroke: var(--line); stroke-width: 1; }
  .orb.in { stroke: color-mix(in srgb, var(--tint, var(--live)) 40%, var(--line)); }
  .hub { fill: var(--raised); stroke: var(--tint, var(--live)); stroke-width: 1.8; }
  .moon { fill: var(--raised); stroke: var(--muted); stroke-width: 1; }
</style>
