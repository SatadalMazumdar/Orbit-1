// SPDX-License-Identifier: GPL-3.0-or-later
// The Map: tile math, fitting every device, directions links, the words of a row, who has a position.
import { describe, expect, test } from 'vitest';
import { ONE_ZOOM, accuracyWords, directionsUrl, fitView, latToY, lonToX, metersPerPx, noLocWhy, sourceWords, splitLocated, stale, tileUrl, validLoc, xToLon, yToLat } from '../src/lib/devicemap';
import type { Device } from '../src/lib/types';

const SELF = 'self';
const NOW = Date.parse('2026-12-13T12:00:00Z');
const at = (h: number) => new Date(NOW - h * 3600e3).toISOString();

describe('tile math', () => {
  test('known tiles', () => {
    expect(lonToX(0, 0)).toBe(0.5);
    expect(latToY(0, 0)).toBeCloseTo(0.5, 12);
    // London (51.5074, -0.1278) is tile 16372/10896 at zoom 15 (the OSM wiki's slippy map formula, asinh form)
    expect(Math.floor(lonToX(-0.1278, 15))).toBe(16372);
    expect(Math.floor(latToY(51.5074, 15))).toBe(10896);
    expect(lonToX(-180, 3)).toBe(0);
    expect(lonToX(180, 3)).toBe(8);
  });
  test('round trip', () => {
    for (const [lat, lon] of [[12.9719, 77.6412], [-33.86, 151.21], [64.1, -21.9], [0, 0]]) {
      for (const z of [0, 5, 15, 19]) {
        expect(yToLat(latToY(lat, z), z)).toBeCloseTo(lat, 9);
        expect(xToLon(lonToX(lon, z), z)).toBeCloseTo(lon, 9);
      }
    }
  });
  test('the poles clamp to the projection edge', () => {
    expect(latToY(90, 2)).toBeCloseTo(0, 6);
    expect(latToY(-90, 2)).toBeCloseTo(4, 6);
    expect(Number.isFinite(latToY(90, 2))).toBe(true);
  });
  test('metres per pixel and the tile URL', () => {
    expect(metersPerPx(0, 0)).toBeCloseTo(156543.03, 1);
    expect(metersPerPx(60, 1)).toBeCloseTo(156543.03 / 4, 0);
    expect(tileUrl(3, 4, 5)).toBe('/api/map/tile/3/4/5');
  });
});

describe('fitView', () => {
  test('none → the world, one → street level', () => {
    expect(fitView([], 800, 600).zoom).toBe(2);
    const v = fitView([{ lat: 12.97, lon: 77.64 }], 800, 600);
    expect(v).toEqual({ zoom: ONE_ZOOM, lat: expect.closeTo(12.97, 9), lon: expect.closeTo(77.64, 9) });
    expect(fitView([{ lat: 1, lon: 2 }, { lat: 1, lon: 2 }], 800, 600).zoom).toBe(ONE_ZOOM);
  });
  test('the largest zoom that fits, centred', () => {
    const pts = [{ lat: 12.9719, lon: 77.6412 }, { lat: 12.9352, lon: 77.6245 }];
    const v = fitView(pts, 800, 600, 48);
    const span = (z: number) => [Math.abs(lonToX(pts[0].lon, z) - lonToX(pts[1].lon, z)) * 256, Math.abs(latToY(pts[0].lat, z) - latToY(pts[1].lat, z)) * 256];
    const [w, h] = span(v.zoom), [w1, h1] = span(v.zoom + 1);
    expect(w <= 704 && h <= 504).toBe(true);
    expect(w1 > 704 || h1 > 504).toBe(true);
    expect(v.lon).toBeCloseTo((77.6412 + 77.6245) / 2, 6);
    expect(v.lat).toBeGreaterThan(12.9352);
    expect(v.lat).toBeLessThan(12.9719);
  });
  test('far apart → zoomed out; very close → at most 17', () => {
    expect(fitView([{ lat: 51.5, lon: -0.12 }, { lat: 12.97, lon: 77.64 }], 800, 600).zoom).toBeLessThanOrEqual(3);
    expect(fitView([{ lat: 12.97, lon: 77.64 }, { lat: 12.97001, lon: 77.64001 }], 800, 600).zoom).toBe(17);
  });
});

describe('words', () => {
  test('directions to the destination only', () => {
    expect(directionsUrl({ lat: 12.9719, lon: 77.6412 })).toBe('https://www.google.com/maps/dir/?api=1&destination=12.971900,77.641200');
    expect(directionsUrl({ lat: -33.123456789, lon: 151 })).toBe('https://www.google.com/maps/dir/?api=1&destination=-33.123457,151.000000');
  });
  test('sources', () => {
    expect(sourceWords('gps')).toBe('GPS');
    expect(sourceWords('network')).toBe('Wi-Fi/network');
    expect(sourceWords('windows')).toBe('Windows location');
    expect(sourceWords('macos')).toBe('Mac location');
    expect(sourceWords('disconnect')).toBe('where it was dropped');
    expect(sourceWords('nearby')).toBe('from a nearby phone');
    for (const s of ['', 'x', '__proto__', 'toString', undefined, 3]) expect(sourceWords(s)).toBe('');
  });
  test('accuracy', () => {
    expect(accuracyWords(30)).toBe('±30 m');
    expect(accuracyWords(29.6)).toBe('±30 m');
    expect(accuracyWords(1234)).toBe('±1.2 km');
    expect(accuracyWords(25000)).toBe('±25 km');
    for (const v of [0, -1, NaN, Infinity, '30', undefined]) expect(accuracyWords(v)).toBe('');
  });
  test('stale after a day or without a time', () => {
    expect(stale({ lat: 1, lon: 1, time: at(2) }, NOW)).toBe(false);
    expect(stale({ lat: 1, lon: 1, time: at(25) }, NOW)).toBe(true);
    expect(stale({ lat: 1, lon: 1 }, NOW)).toBe(true);
  });
  test('validLoc', () => {
    expect(validLoc({ lat: 12.9, lon: 77.6 })).toBe(true);
    for (const l of [null, undefined, {}, { lat: '1', lon: 2 }, { lat: 91, lon: 0 }, { lat: 0, lon: 181 }, { lat: NaN, lon: 1 }, { lat: 0, lon: 0 }]) expect(validLoc(l)).toBe(false);
  });
});

describe('splitLocated', () => {
  const desk: Device = { id: SELF, name: 'Desk', kind: 'pc', os: 'windows', source: 'self', agent: true, online: true };
  const lap: Device = { id: 'lap', name: 'Laptop', kind: 'laptop', os: 'windows', source: 'agent', agent: true, online: true, location: { lat: 12.97, lon: 77.64, time: at(3), source: 'windows' } };
  const lap2: Device = { id: 'lap2', name: 'Laptop 2', kind: 'laptop', os: 'windows', source: 'agent', agent: true, online: true };
  const nux: Device = { id: 'nux', name: 'Box', kind: 'laptop', os: 'linux', source: 'agent', agent: true, online: true };
  const px: Device = { id: 'px', name: 'Pixel', kind: 'phone', source: 'report', online: true, location: { lat: 12.93, lon: 77.62, time: at(1), source: 'gps' } };
  const px2: Device = { id: 'px2', name: 'Pixel 2', kind: 'phone', source: 'report', online: false, lastSeen: at(5) };
  const px3: Device = { id: 'px3', name: 'New', kind: 'phone', source: 'report', online: false };
  const buds: Device = { id: 'acc:b', name: 'Buds', kind: 'earbuds', source: 'accessory', parentId: 'px', connected: false, location: { lat: 12.95, lon: 77.63, time: at(30), source: 'disconnect' } };
  const mouse: Device = { id: 'acc:m', name: 'Mouse', kind: 'mouse', source: 'accessory', parentId: SELF, connected: true };
  const nas: Device = { id: 'ts:n', name: 'nas', kind: 'server', source: 'tailscale', online: true };
  const hid: Device = { ...px, id: 'hid', hidden: true };
  const bad: Device = { ...lap2, id: 'bad', location: { lat: 'x' as unknown as number, lon: 1 } };

  test('located newest first; unlocated are Orbit devices with a reason', () => {
    const r = splitLocated([desk, lap, lap2, nux, px, px2, px3, buds, mouse, nas, hid, bad], SELF);
    expect(r.located.map((x) => x.d.id)).toEqual(['px', 'lap', 'acc:b']);
    expect(r.unlocated.map((x) => [x.d.id, x.why])).toEqual([
      [SELF, 'Desktop PCs don’t report one'],
      ['lap2', 'Location turned off or not allowed'],
      ['nux', 'Linux PCs don’t report one'],
      ['px2', 'Location turned off or not shared'],
      ['px3', 'Never received'],
      ['bad', 'Location turned off or not allowed'],
    ]);
  });
  test('noLocWhy for a desktop agent', () => {
    expect(noLocWhy({ id: 'd', kind: 'pc', agent: true, source: 'agent' }, SELF)).toBe('Desktop PCs don’t report one');
  });
});
