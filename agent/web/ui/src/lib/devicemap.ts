// SPDX-License-Identifier: GPL-3.0-or-later
// The Map (docs/PROTOCOL.md 12, Map): where each device was last seen. Pure helpers for components/MapSheet.svelte and
// components/DeviceMap.svelte: Web-Mercator tile math (OpenStreetMap's 256 px tiles, fetched through this PC's agent
// at /api/map/tile/z/x/y), the zoom that fits every device, the words under each row, and which devices have a
// position. Covered by test/devicemap.test.ts.
import { own } from './core';
import { isAcc, isPC, isPhone, unpaired } from './devices';
import type { Device, Location } from './types';

export const TILE = 256; // px
export const MIN_ZOOM = 2;
export const MAX_ZOOM = 19; // the agent refuses more (maptiles.go)
export const ONE_ZOOM = 15; // one device: street level
const MAX_LAT = 85.0511287798; // Web Mercator's edge

export const tileUrl = (z: number, x: number, y: number) => `/api/map/tile/${z}/${x}/${y}`;

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

// lonToX / latToY: a position in tile units at zoom z (fractional: ×256 for pixels); xToLon / yToLat undo them.
export const lonToX = (lon: number, z: number) => ((lon + 180) / 360) * 2 ** z;
export function latToY(lat: number, z: number): number {
  const r = (clamp(lat, -MAX_LAT, MAX_LAT) * Math.PI) / 180;
  return ((1 - Math.log(Math.tan(r) + 1 / Math.cos(r)) / Math.PI) / 2) * 2 ** z;
}
export const xToLon = (x: number, z: number) => (x / 2 ** z) * 360 - 180;
export const yToLat = (y: number, z: number) => (Math.atan(Math.sinh(Math.PI * (1 - (2 * y) / 2 ** z))) * 180) / Math.PI;

// metersPerPx: ground size of one pixel at that latitude and zoom (the accuracy circle's radius is accuracyM / this).
export const metersPerPx = (lat: number, z: number) => (156543.03392 * Math.cos((clamp(lat, -MAX_LAT, MAX_LAT) * Math.PI) / 180)) / 2 ** z;

export interface View { zoom: number; lat: number; lon: number }

// fitView: the centre and the largest whole zoom (at most 17, a few streets) at which every point fits in w×h px
// with pad px kept free at each edge; one point (or several on the same spot) → zoom 15; none → the whole world.
export function fitView(pts: { lat: number; lon: number }[], w: number, h: number, pad = 48): View {
  if (!pts.length) return { zoom: MIN_ZOOM, lat: 20, lon: 0 };
  const xs = pts.map((p) => lonToX(p.lon, 0)), ys = pts.map((p) => latToY(p.lat, 0));
  const x0 = Math.min(...xs), x1 = Math.max(...xs), y0 = Math.min(...ys), y1 = Math.max(...ys);
  const cx = (x0 + x1) / 2, cy = (y0 + y1) / 2, centre = { lat: yToLat(cy, 0), lon: xToLon(cx, 0) };
  const dx = (x1 - x0) * TILE, dy = (y1 - y0) * TILE;
  if (dx < 1e-9 && dy < 1e-9) return { zoom: ONE_ZOOM, ...centre };
  const aw = Math.max(1, w - 2 * pad), ah = Math.max(1, h - 2 * pad);
  let z = MIN_ZOOM;
  while (z < 17 && dx * 2 ** (z + 1) <= aw && dy * 2 ** (z + 1) <= ah) z++;
  return { zoom: z, ...centre };
}

// directionsUrl: Google Maps' directions to the spot (from wherever the browser or phone is); the only thing in it
// is the destination (docs/TRANSPARENCY.md).
export const directionsUrl = (l: { lat: number; lon: number }) =>
  `https://www.google.com/maps/dir/?api=1&destination=${l.lat.toFixed(6)},${l.lon.toFixed(6)}`;

// Location.source in words (PROTOCOL 3, 12).
const SOURCE: Record<string, string> = {
  gps: 'GPS', network: 'Wi-Fi/network', windows: 'Windows location', macos: 'Mac location',
  disconnect: 'where it was dropped', nearby: 'from a nearby phone',
};
export const sourceWords = (s: unknown) => own(SOURCE, s) || '';

// accuracyWords: "±30 m", "±1.2 km"; '' when unknown.
export function accuracyWords(m: unknown): string {
  if (typeof m !== 'number' || !Number.isFinite(m) || m <= 0) return '';
  return m < 1000 ? `±${Math.round(m)} m` : `±${(m / 1000).toFixed(m < 10000 ? 1 : 0)} km`;
}

// validLoc: a position that is really one (data from other devices is never trusted to be well-formed).
export function validLoc(l: unknown): l is Location {
  const v = l as Location | null;
  return !!v && typeof v.lat === 'number' && typeof v.lon === 'number' && Number.isFinite(v.lat) && Number.isFinite(v.lon)
    && Math.abs(v.lat) <= 90 && Math.abs(v.lon) <= 180 && !(v.lat === 0 && v.lon === 0);
}

const STALE_MS = 24 * 3600e3;
// stale: the fix is more than a day old (or its time unknown): its marker is dimmed.
export function stale(l: Location, at = Date.now()): boolean {
  const t = Date.parse(String(l.time));
  return !Number.isFinite(t) || at - t > STALE_MS;
}

// noLocWhy: why a device has no position, in a few words, when that can be told.
export function noLocWhy(d: Device, selfId: string): string {
  if (isPC(d, selfId)) {
    if (d.os === 'linux') return 'Linux PCs don’t report one';
    if (d.kind !== 'laptop') return 'Desktop PCs don’t report one';
    return 'Location turned off or not allowed';
  }
  if (!d.online && !d.lastSeen && !d.updatedAt) return 'Never received';
  return 'Location turned off or not shared';
}

export interface Located { d: Device; loc: Location }
export interface Unlocated { d: Device; why: string }

// splitLocated: the devices with a position (newest fix first), and Orbit's own devices without one (PCs and phones
// running Orbit, with the reason). Accessories show only where they were dropped; Tailscale-only and hand-added
// machines never report a position, so they aren't listed.
export function splitLocated(devs: Device[], selfId: string): { located: Located[]; unlocated: Unlocated[] } {
  const located: Located[] = [], unlocated: Unlocated[] = [];
  for (const d of devs) {
    if (!d || d.hidden || unpaired(d)) continue;
    if (validLoc(d.location)) located.push({ d, loc: d.location });
    else if (!isAcc(d) && (isPC(d, selfId) || isPhone(d))) unlocated.push({ d, why: noLocWhy(d, selfId) });
  }
  const t = (l: Location) => Date.parse(String(l.time)) || 0;
  located.sort((a, b) => t(b.loc) - t(a.loc));
  return { located, unlocated };
}
