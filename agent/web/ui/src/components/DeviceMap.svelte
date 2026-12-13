<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts" module>
  export interface Pin { id: string; name: string; lat: number; lon: number; accuracyM?: number; stale: boolean; icon: string }
</script>

<script lang="ts">
  // A small slippy map (docs/PROTOCOL.md 12, Map): OpenStreetMap's 256 px Web-Mercator tiles from this PC's agent
  // (/api/map/tile/z/x/y, cached there; the CSP keeps img-src 'self'), absolutely positioned <img>s for the tiles in
  // view plus one around, a marker per device. Drag to pan (mouse, pen, touch), wheel / pinch / +− to zoom by whole
  // levels around the pointer. Names are text nodes only. Attribution bottom-right, as OSM requires.
  import Icon from './Icon.svelte';
  import { MAX_ZOOM, MIN_ZOOM, TILE, fitView, latToY, lonToX, metersPerPx, tileUrl } from '../lib/devicemap';
  import { openUrl } from '../lib/store.svelte';

  let { pins, selected = '', onselect }: { pins: Pin[]; selected?: string; onselect?: (id: string) => void } = $props();

  let w = $state(0), h = $state(0);
  let z = $state(MIN_ZOOM), cx = $state(TILE * 2), cy = $state(TILE * 2); // the centre in world pixels at zoom z
  let el: HTMLDivElement;
  let moved = false; // the user panned or zoomed: devices arriving later don't refit the view
  let fitKey = '';

  const worldPx = $derived(TILE * 2 ** z);
  const clampY = (y: number) => Math.min(worldPx, Math.max(0, y));

  // setView: centre on a position at zoom zz.
  function setView(lat: number, lon: number, zz: number) {
    z = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, zz));
    cx = lonToX(lon, z) * TILE;
    cy = latToY(lat, z) * TILE;
  }
  export function fit() {
    const v = fitView(pins, w, h);
    setView(v.lat, v.lon, v.zoom);
  }
  // show: centre on a device (zooming in to street level when further out).
  export function show(id: string) {
    const p = pins.find((x) => x.id === id);
    if (p) { moved = true; setView(p.lat, p.lon, Math.max(z, 15)); }
  }

  // Fit every device once the size is known, and again when the set of devices changes while untouched.
  $effect(() => {
    const key = pins.map((p) => p.id).join('|');
    if (!w || !h || moved || key === fitKey) return;
    fitKey = key;
    fit();
  });

  function zoomAt(nz: number, sx = w / 2, sy = h / 2) {
    nz = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, nz));
    if (nz === z) return;
    const f = 2 ** (nz - z), wx = cx - w / 2 + sx, wy = cy - h / 2 + sy;
    z = nz;
    cx = wx * f - sx + w / 2;
    cy = clampY(wy * f - sy + h / 2);
    moved = true;
  }

  // tiles: what the view shows plus one tile around; x wraps around the world, y stops at the edges.
  const tiles = $derived.by(() => {
    if (!w || !h) return [];
    const n = 2 ** z, out: { key: string; src: string; left: number; top: number }[] = [];
    const x0 = Math.floor((cx - w / 2) / TILE) - 1, x1 = Math.floor((cx + w / 2) / TILE) + 1;
    const y0 = Math.max(0, Math.floor((cy - h / 2) / TILE) - 1), y1 = Math.min(n - 1, Math.floor((cy + h / 2) / TILE) + 1);
    if (x1 - x0 > 40 || y1 - y0 > 40) return []; // a giant window: not hundreds of requests
    for (let ty = y0; ty <= y1; ty++) for (let tx = x0; tx <= x1; tx++) {
      const wx = ((tx % n) + n) % n;
      out.push({ key: `${z}/${tx}/${ty}`, src: tileUrl(z, wx, ty), left: Math.round(tx * TILE - cx + w / 2), top: Math.round(ty * TILE - cy + h / 2) });
    }
    return out;
  });

  // markers: each pin on screen, repeated a world away when that copy is the nearer one (panning across ±180°).
  const marks = $derived(pins.map((p) => {
    let x = lonToX(p.lon, z) * TILE - cx;
    if (x > worldPx / 2) x -= worldPx; else if (x < -worldPx / 2) x += worldPx;
    const r = p.accuracyM ? p.accuracyM / metersPerPx(p.lat, z) : 0;
    return { p, x: Math.round(x + w / 2), y: Math.round(latToY(p.lat, z) * TILE - cy + h / 2), r: r >= 6 && r < Math.max(w, h) * 2 ? r : 0 };
  }));

  // ---- pointers: one drags, two pinch (a whole zoom level per doubling or halving of their distance) ----
  const ptrs = new Map<number, { x: number; y: number }>();
  let pinch = 0, dragged = 0;
  const dist = () => { const [a, b] = [...ptrs.values()]; return Math.hypot(a.x - b.x, a.y - b.y); };
  function down(e: PointerEvent) {
    if ((e.target as HTMLElement).closest('button')) return;
    el.setPointerCapture(e.pointerId);
    ptrs.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (ptrs.size === 2) pinch = dist();
    dragged = 0;
  }
  function move(e: PointerEvent) {
    const q = ptrs.get(e.pointerId);
    if (!q) return;
    const dx = e.clientX - q.x, dy = e.clientY - q.y;
    q.x = e.clientX; q.y = e.clientY;
    if (ptrs.size === 1) {
      cx -= dx; cy = clampY(cy - dy);
      dragged += Math.abs(dx) + Math.abs(dy);
      if (dragged > 3) moved = true;
    } else if (ptrs.size === 2 && pinch) {
      const d = dist(), r = el.getBoundingClientRect(), [a, b] = [...ptrs.values()];
      const step = d / pinch >= 1.8 ? 1 : d / pinch <= 0.55 ? -1 : 0;
      if (step) { zoomAt(z + step, (a.x + b.x) / 2 - r.left, (a.y + b.y) / 2 - r.top); pinch = d; }
    }
  }
  function up(e: PointerEvent) {
    ptrs.delete(e.pointerId);
    pinch = ptrs.size === 2 ? dist() : 0;
  }

  // wheel: one level per notch, at most one every 180 ms (a touchpad sends dozens of small deltas). Not passive, so
  // the sheet doesn't scroll under the map.
  $effect(() => {
    let last = 0, acc = 0;
    const wheel = (e: WheelEvent) => {
      e.preventDefault();
      acc += e.deltaY;
      const now = performance.now();
      if (Math.abs(acc) < 40 || now - last < 180) return;
      const r = el.getBoundingClientRect();
      zoomAt(z + (acc < 0 ? 1 : -1), e.clientX - r.left, e.clientY - r.top);
      acc = 0; last = now;
    };
    el.addEventListener('wheel', wheel, { passive: false });
    return () => el.removeEventListener('wheel', wheel);
  });

  function key(e: KeyboardEvent) {
    const k = e.key, s = 80;
    if (k === '+' || k === '=') zoomAt(z + 1);
    else if (k === '-' || k === '_') zoomAt(z - 1);
    else if (k === 'ArrowLeft') cx -= s;
    else if (k === 'ArrowRight') cx += s;
    else if (k === 'ArrowUp') cy = clampY(cy - s);
    else if (k === 'ArrowDown') cy = clampY(cy + s);
    else return;
    moved = true;
    e.preventDefault();
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div class="map" bind:this={el} bind:clientWidth={w} bind:clientHeight={h} tabindex="0" role="application"
  aria-label="Map of where your devices were last seen. Drag or use the arrow keys to move, + and − to zoom."
  onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up} onkeydown={key}>
  <div class="tiles" aria-hidden="true">
    {#each tiles as t (t.key)}
      <img src={t.src} alt="" width="256" height="256" draggable="false" decoding="async" style:transform={`translate(${t.left}px, ${t.top}px)`}
        onerror={(e) => ((e.currentTarget as HTMLImageElement).style.visibility = 'hidden')} />
    {/each}
  </div>
  {#each marks as m (m.p.id)}
    {#if m.r}<span class="acc" class:sel={m.p.id === selected} aria-hidden="true" style:transform={`translate(${m.x - m.r}px, ${m.y - m.r}px)`} style:width={`${m.r * 2}px`} style:height={`${m.r * 2}px`}></span>{/if}
  {/each}
  {#each marks as m (m.p.id)}
    <button type="button" class="pin press" class:old={m.p.stale} class:sel={m.p.id === selected} style:transform={`translate(${m.x}px, ${m.y}px)`}
      onclick={() => onselect?.(m.p.id)} aria-label={m.p.name} aria-pressed={m.p.id === selected}>
      <span class="dot"><Icon name={m.p.icon} size={14} /></span><span class="lbl">{m.p.name}</span>
    </button>
  {/each}
  <div class="zoom">
    <button type="button" class="ib sm press" onclick={() => zoomAt(z + 1)} disabled={z >= MAX_ZOOM} aria-label="Zoom in" title="Zoom in"><Icon name="plus" size={16} /></button>
    <button type="button" class="ib sm press" onclick={() => zoomAt(z - 1)} disabled={z <= MIN_ZOOM} aria-label="Zoom out" title="Zoom out"><Icon name="minus" size={16} /></button>
    {#if pins.length}<button type="button" class="ib sm press" onclick={() => { moved = false; fit(); }} aria-label="Show every device" title="Show every device"><Icon name="expand" size={16} /></button>{/if}
  </div>
  <button type="button" class="attr" onclick={() => openUrl('https://www.openstreetmap.org/copyright')} title="Map data licence">© OpenStreetMap contributors</button>
</div>

<style>
  .map {
    position: relative; overflow: hidden; touch-action: none; user-select: none; cursor: grab; outline: none;
    background: var(--raised); border-radius: var(--r-card); border: 1px solid var(--line); height: 100%; min-height: 260px;
  }
  .map:active { cursor: grabbing; }
  .map:focus-visible { box-shadow: 0 0 0 2px var(--live); }
  .tiles { position: absolute; inset: 0; filter: var(--map-tiles, none); }
  .tiles img { position: absolute; left: 0; top: 0; width: 256px; height: 256px; pointer-events: none; max-width: none; }
  .acc {
    position: absolute; left: 0; top: 0; border-radius: 50%; pointer-events: none;
    background: color-mix(in srgb, var(--live) 14%, transparent); border: 1px solid color-mix(in srgb, var(--live) 55%, transparent);
  }
  .acc.sel { background: color-mix(in srgb, var(--live) 24%, transparent); }
  .pin {
    position: absolute; left: 0; top: 0; display: flex; align-items: center; gap: 4px; padding: 0; border: 0; background: none; color: var(--text);
    cursor: pointer; margin: -13px 0 0 -13px; /* the dot's centre on the spot */ font: inherit;
  }
  .dot {
    width: 26px; height: 26px; border-radius: 50%; display: grid; place-items: center; flex: none;
    background: var(--live); color: var(--bg); border: 2px solid var(--surface); box-shadow: 0 1px 4px #0006;
  }
  .lbl {
    font-size: 12px; font-weight: 600; padding: 2px 7px; border-radius: 8px; background: var(--glass); backdrop-filter: blur(6px);
    white-space: nowrap; max-width: 160px; overflow: hidden; text-overflow: ellipsis; box-shadow: 0 1px 3px #0003;
  }
  .pin.old { opacity: .55; }
  .pin.old .dot { background: var(--offline); }
  .pin.sel { z-index: 2; opacity: 1; }
  .pin.sel .dot { outline: 3px solid color-mix(in srgb, var(--live) 45%, transparent); }
  .pin:focus-visible .dot { outline: 2px solid var(--text); }
  .zoom { position: absolute; top: 8px; right: 8px; display: grid; gap: 4px; padding: 4px; border-radius: 12px; background: var(--glass); backdrop-filter: blur(6px); }
  .attr {
    position: absolute; right: 0; bottom: 0; font: inherit; font-size: 11px; padding: 2px 6px; border: 0; border-top-left-radius: 6px;
    background: var(--glass); color: var(--muted); cursor: pointer;
  }
  .attr:hover { color: var(--text); text-decoration: underline; }
</style>
