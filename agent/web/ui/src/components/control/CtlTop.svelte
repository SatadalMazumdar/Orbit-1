<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The line on top of the control screen (PROTOCOL 55.3): it answers "does anything need me?" in words — all quiet,
  // or how many need you and who has waited longest — with the level's glyph and colour (lib/controlagents.ts
  // attention). The rest of the page stays grey so this stands out. Tapping it while an agent waits opens the
  // question that waited longest. On its right: a small clock (when the layout has no clock block), what is switched
  // on (when it has no status block: CtlStatus), and the close button (held for a second).
  import HoldButton from '../HoldButton.svelte';
  import Icon from '../Icon.svelte';
  import CtlStatus from './CtlStatus.svelte';
  import { showMsg } from '../../lib/agentmsg.svelte';
  import { LEVEL_COLORS, LEVEL_ICONS } from '../../lib/controlalert';
  import type { Attention } from '../../lib/controlagents';
  import { LONG_PRESS_MS } from '../../lib/control';

  let { att, ask = '', time, period, date, clock = true, status = true, light = false, mark = false, onclose }: {
    att: Attention; ask?: string; time: string; period: string; date: string; clock?: boolean; status?: boolean; light?: boolean;
    mark?: boolean; onclose: () => void;
  } = $props();
  const quiet = $derived(att.level === 'quiet');
  const color = $derived(quiet ? undefined : LEVEL_COLORS[att.level as Exclude<Attention['level'], 'quiet'>][light ? 'light' : 'dark']);
  const icon = $derived(quiet ? '' : LEVEL_ICONS[att.level as keyof typeof LEVEL_ICONS]);
</script>

<header class="top" class:quiet class:mark style:--lc={color}>
  <svelte:element this={ask ? 'button' : 'div'} type={ask ? 'button' : undefined} class="att" role={ask ? undefined : 'status'} aria-live="polite"
    onclick={ask ? () => showMsg(ask) : undefined}>
    <span class="gl" aria-hidden="true">{#if icon}<Icon name={icon} />{:else}<i></i>{/if}</span>
    <span class="tx">
      <b>{att.text}</b>
      {#if att.sub}<span class="sub">{att.sub}</span>{/if}
    </span>
    {#if ask}<span class="go" aria-hidden="true"><Icon name="chevron_right" /></span>{/if}
  </svelte:element>
  <div class="side">
    {#if status}<CtlStatus />{/if}
    {#if clock}
      <div class="clk" aria-label={`${time}${period ? ` ${period}` : ''}, ${date}`}>
        <b>{time}</b>{#if period}<i>{period}</i>{/if}
      </div>
    {/if}
    <HoldButton cls="corner slim" label="close the control screen" ms={LONG_PRESS_MS} onconfirm={onclose}><Icon name="close" /></HoldButton>
  </div>
</header>

<style>
  /* a narrow display: the line keeps a width it can be read at, and what is beside it goes under it */
  .top { display: flex; flex-wrap: wrap; align-items: center; gap: 0.7em 1.2em; min-width: 0; flex: none; }
  .att {
    display: flex; align-items: center; gap: 0.8em; min-width: 0; flex: 1 1 18em; padding: 0.55em 1.2em 0.55em 0.6em; border-radius: 2em; text-align: left; color: var(--text);
    background: color-mix(in srgb, var(--lc, var(--text)) 10%, var(--tile)); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--lc, var(--text)) 22%, transparent);
  }
  .quiet .att { background: transparent; box-shadow: none; padding-left: 0; }
  button.att { cursor: pointer; }
  .gl { display: grid; place-items: center; flex: none; width: 2.3em; height: 2.3em; border-radius: 50%; background: var(--lc); color: #0b0b0d; }
  .gl :global(svg.icon) { width: 1.2em; height: 1.2em; stroke-width: 2.4; }
  .quiet .gl { width: 1.2em; height: 2.3em; background: none; }
  .quiet .gl i { width: 0.6em; height: 0.6em; border-radius: 50%; background: color-mix(in srgb, var(--muted) 70%, transparent); }
  .tx { display: flex; flex-wrap: wrap; align-items: baseline; column-gap: 0.7em; min-width: 0; }
  .tx b { font-size: 1.28em; font-weight: 600; letter-spacing: -0.01em; overflow-wrap: anywhere; }
  .quiet .tx b { font-weight: 500; color: var(--muted); }
  .sub { font-size: 1em; color: var(--muted); overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
  .go { margin-left: auto; color: var(--muted); display: grid; }
  .side { display: flex; align-items: center; gap: 1em; flex: 0 1 auto; min-width: 0; max-width: 100%; margin-left: auto; }
  .side :global(.pills) { flex-wrap: nowrap; }
  .clk { display: flex; align-items: baseline; gap: 0.3em; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .clk b { font-size: 1.6em; font-weight: 500; letter-spacing: -0.02em; }
  .clk i { font-style: normal; font-size: 0.85em; color: var(--muted); }
  .side :global(.corner) { margin-left: 0; }
</style>
