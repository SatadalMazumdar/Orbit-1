// SPDX-License-Identifier: GPL-3.0-or-later
// Home (PROTOCOL 54): device groups and lines, step words, clip sizes, lengths and times, URLs, PTZ, colour, ranges.
import { describe, expect, test } from 'vitest';
import {
  bytesText, cleanCommand, clipApi, clipUrl, clipWhen, commandText, deviceLine, driveLine, groupDevices, hexToHsv, hsvToHex, isHevc, kindIcon, kindLabel,
  motionText, numIn, ptzBody, REC_LIMITS, regionLabel, sceneProblem, secsText, snapshotName, sortClips, stepText, streamText, validLocalKey,
  inverterLines, sourceLabel, switchable, haWords, quickGroups,
  type Clip, type HomeDevice,
} from '../src/lib/home';

const lamp: HomeDevice = { id: 'l1', name: 'Lamp', kind: 'light', state: { id: 'l1', online: true, on: true, brightness: 80 } };
const plug: HomeDevice = { id: 'p1', name: 'Kettle', kind: 'plug', state: { id: 'p1', online: true, on: false, power: 0 } };
const door: HomeDevice = { id: 's1', name: 'Front door', kind: 'sensor', armed: true, state: { id: 's1', online: true, sensor: 'open', battery: 60 } };
const odd: HomeDevice = { id: 'x1', name: 'Mystery', kind: 'toaster' };

describe('devices', () => {
  test('grouped by kind in order, unknown kinds as other, by name inside', () => {
    const lamp2 = { ...lamp, id: 'l2', name: 'Bedside' };
    const g = groupDevices([odd, door, lamp, plug, lamp2]);
    expect(g.map((x) => x.kind)).toEqual(['light', 'plug', 'sensor', 'other']);
    expect(g[0].devices.map((d) => d.name)).toEqual(['Bedside', 'Lamp']);
    expect(g[0].label).toBe('Lights');
    expect(kindLabel('toaster')).toBe('Other devices');
    expect(kindIcon('light')).toBe('sun');
    expect(kindIcon('toaster')).toBe('other');
  });
  test('the header popover leaves out hidden devices', () => {
    const g = quickGroups([lamp, { ...plug, hidden: true }, door]);
    expect(g.map((x) => x.kind)).toEqual(['light', 'sensor']);
    expect(quickGroups([{ ...lamp, hidden: true }])).toEqual([]);
  });
  test('the second line', () => {
    expect(deviceLine(lamp)).toBe('On · 80%');
    expect(deviceLine(plug)).toBe('Off · 0 W');
    expect(deviceLine(door)).toBe('Open · battery 60%');
    expect(deviceLine({ ...door, armed: false })).toBe('Open · battery 60% · not armed');
    expect(deviceLine({ ...lamp, state: { id: 'l1', online: false, error: 'no answer' } })).toBe('Offline · no answer');
    expect(deviceLine({ ...lamp, state: { id: 'l1', online: true, on: true, via: 'cloud' } })).toBe('On · cloud');
    expect(deviceLine(odd)).toBe('No state yet');
  });
  test('steps in words and what they send', () => {
    expect(commandText({ on: false, brightness: 30 })).toBe('off');
    expect(commandText({ on: true })).toBe('on');
    expect(commandText({ on: true, brightness: 40 })).toBe('on at 40%');
    expect(commandText({ toggle: true })).toBe('toggle');
    expect(commandText({ brightness: 20, temp: 10 })).toBe('on at 20% warm');
    expect(commandText({})).toBe('no change');
    expect(stepText({ device: 'l1', set: { on: true } }, [lamp])).toBe('Lamp on');
    expect(stepText({ device: 'gone', set: { on: false } }, [lamp])).toBe('A removed device off');
    expect(cleanCommand({ on: false, brightness: 50, values: { a: 1 } })).toEqual({ on: false });
    expect(cleanCommand({ on: true, brightness: 140.4, temp: -3 })).toEqual({ on: true, brightness: 100, temp: 0 });
  });
  test('scene checks and local keys', () => {
    expect(sceneProblem({ name: ' ', steps: [] })).toBe('Give the scene a name');
    expect(sceneProblem({ name: 'Movie', steps: [] })).toBe('Add at least one device');
    expect(sceneProblem({ name: 'Movie', steps: [{ device: '', set: {} }] })).toBe('Pick a device for every step');
    expect(sceneProblem({ name: 'Movie', steps: [{ device: 'l1', set: { on: false } }] })).toBe('');
    expect(validLocalKey('0123456789abcdef')).toBe(true);
    expect(validLocalKey('short')).toBe(false);
    expect(regionLabel('in')).toBe('India');
    expect(regionLabel('mars')).toBe('mars');
  });
});

describe('clips', () => {
  test('sizes and lengths', () => {
    expect(bytesText(512)).toBe('512 B');
    expect(bytesText(3.4 * 1024 * 1024)).toBe('3.4 MB');
    expect(bytesText(250 * 1024 * 1024)).toBe('250 MB');
    expect(bytesText(1.2 * 1024 ** 3)).toBe('1.2 GB');
    expect(bytesText(-1)).toBe('');
    expect(secsText(8.4)).toBe('8 s');
    expect(secsText(65)).toBe('1 min 5 s');
    expect(secsText(120)).toBe('2 min');
    expect(secsText(3780)).toBe('1 h 3 min');
    expect(secsText(7200)).toBe('2 h');
  });
  test('when, newest first, codecs, URLs', () => {
    const now = new Date(2026, 11, 13, 12, 0).getTime();
    expect(clipWhen(new Date(2026, 11, 13, 10, 15).toISOString(), now)).toBe('10:15');
    expect(clipWhen(new Date(2026, 11, 12, 22, 4).toISOString(), now)).toBe('Yesterday 22:04');
    expect(clipWhen(new Date(2026, 11, 10, 9, 30).toISOString(), now)).toMatch(/10 Dec 09:30$/);
    expect(clipWhen('nope', now)).toBe('');
    const c = (id: string, start: string): Clip => ({ id, camera: 'c', name: id, start, seconds: 1, bytes: 1, codec: 'avc1' });
    expect(sortClips([c('a', '2026-12-12T10:00:00Z'), c('b', '2026-12-13T10:00:00Z')]).map((x) => x.id)).toEqual(['b', 'a']);
    expect(isHevc('hvc1.1.2.H150.90')).toBe(true);
    expect(isHevc('avc1.640033')).toBe(false);
    expect(clipUrl('c1a2/20261213-101500')).toBe('/api/home/clips/c1a2/20261213-101500.mp4');
    expect(clipUrl('c1a2/20261213-101500', true)).toBe('/api/home/clips/c1a2/20261213-101500.mp4?download=1');
    expect(clipApi('c 1/x')).toBe('/api/home/clips/c%201/x');
    expect(streamText({ codec: 'avc1.640033', width: 640, height: 360 })).toBe('640×360 · H.264');
    expect(streamText({ codec: 'hvc1.1', width: 2560, height: 1440 })).toBe('2560×1440 · H.265');
    expect(streamText(undefined)).toBe('');
  });
});

describe('cameras', () => {
  test('motion, snapshot names, the PTZ pad', () => {
    expect(motionText({ watching: true, motion: true })).toBe('Motion now');
    expect(motionText({ watching: false, motion: false })).toBe('Not watching for motion');
    expect(motionText({ watching: true, motion: false })).toBe('Watching for motion');
    expect(motionText({ watching: true, motion: false, error: 'no events' })).toBe('Motion: no events');
    expect(snapshotName('Front: door', new Date(2026, 11, 13, 10, 15, 4))).toBe('Front door 2026-12-13 10-15-04.jpg');
    expect(ptzBody('up')).toEqual({ pan: 0, tilt: 0.5 });
    expect(ptzBody('left')).toEqual({ pan: -0.5, tilt: 0 });
    expect(ptzBody(null)).toEqual({ stop: true });
  });
});

describe('settings', () => {
  test('ranges and colour', () => {
    expect(numIn('5', REC_LIMITS.postSec)).toBe(5);
    expect(numIn('4', REC_LIMITS.postSec)).toBeNull();
    expect(numIn('1.5', REC_LIMITS.preSec)).toBeNull();
    expect(numIn('', REC_LIMITS.preSec)).toBeNull();
    expect(hsvToHex({ h: 0, s: 100, v: 100 })).toBe('#ff0000');
    expect(hsvToHex({ h: 120, s: 100, v: 100 })).toBe('#00ff00');
    expect(hexToHsv('#0000ff')).toEqual({ h: 240, s: 100, v: 100 });
    expect(hexToHsv('nope')).toBeNull();
    expect(hexToHsv(hsvToHex({ h: 30, s: 50, v: 80 }))).toEqual({ h: 30, s: 50, v: 80 });
  });
  test('Drive in a line', () => {
    expect(driveLine({ hasSecret: false, signedIn: false, waiting: false, pending: 0 })).toBe('Not set up');
    expect(driveLine({ clientId: 'x', hasSecret: true, signedIn: false, waiting: false, pending: 0 })).toBe('Not signed in');
    expect(driveLine({ hasSecret: true, signedIn: false, waiting: true, pending: 0 })).toBe('Finish signing in in your browser');
    expect(driveLine({ on: true, account: 'me@example.com', hasSecret: true, signedIn: true, waiting: false, uploading: true, pending: 3 })).toBe('Signed in as me@example.com · uploading · 3 waiting');
    expect(driveLine({ hasSecret: true, signedIn: true, waiting: false, pending: 0 })).toBe('Signed in · uploads off');
  });
});

describe('Hue, Home Assistant and inverters', () => {
  test('inverter readouts and line', () => {
    const inv: HomeDevice = { id: 'i1', name: 'Microtek', kind: 'inverter', state: { id: 'i1', online: true, inverter: {
      mode: 'battery', onBattery: true, battery: 64, loadW: 212.44, loadPct: 18, inputV: 0, outputV: 229.6, charging: false } } };
    expect(deviceLine(inv)).toBe('On battery · battery 64% · 212.4 W');
    expect(inverterLines(inv.state!.inverter)).toEqual([
      ['Power', 'On battery (power cut)'], ['Battery', '64%'], ['Charging', 'No'], ['Load', '212.4 W · 18%'], ['Input', '0 V'], ['Output', '229.6 V'],
    ]);
    expect(inverterLines({ mode: 'mains', charging: true, charge: 'float' })).toEqual([['Power', 'Mains'], ['Charging', 'Yes · float']]);
    expect(inverterLines(undefined)).toEqual([]);
    expect(groupDevices([lamp, inv]).map((g) => g.kind)).toEqual(['inverter', 'light']); // the power first
  });
  test('Home Assistant and Hue kinds read in words, with where they come from', () => {
    const ac: HomeDevice = { id: 'ha-climate.x', name: 'AC', kind: 'ac', source: 'ha', state: { id: 'a', online: true, on: true, mode: 'heat_cool', target: 22.5, current: 25 } };
    expect(deviceLine(ac)).toBe('Heat cool · set 22.5° · now 25° · Home Assistant');
    const blinds: HomeDevice = { id: 'c', name: 'Blinds', kind: 'cover', source: 'ha', state: { id: 'c', online: true, position: 0 } };
    expect(deviceLine(blinds)).toBe('Closed · Home Assistant');
    expect(deviceLine({ ...blinds, state: { id: 'c', online: true, position: 40 } })).toBe('40% open · Home Assistant');
    const lock: HomeDevice = { id: 'k', name: 'Door', kind: 'lock', source: 'ha', state: { id: 'k', online: true, locked: false } };
    expect(deviceLine(lock)).toBe('Unlocked · Home Assistant');
    const reading: HomeDevice = { id: 'r', name: 'Outside', kind: 'reading', source: 'ha', readOnly: true, state: { id: 'r', online: true, text: '12.5 °C' } };
    expect(deviceLine(reading)).toBe('12.5 °C · Home Assistant');
    const scene: HomeDevice = { id: 's', name: 'Relax', kind: 'scene', source: 'hue', state: { id: 's', online: true } };
    expect(deviceLine(scene)).toBe('Tap Run to use it · Hue');
    expect(deviceLine({ ...lamp, source: 'hue' })).toBe('On · 80% · Hue');
    expect(sourceLabel(lamp)).toBe('');
    expect(kindLabel('cover')).toBe('Blinds and covers');
    expect(haWords('fan_only')).toBe('Fan only');
    expect([lamp, plug, door, reading, lock, scene, { ...lamp, readOnly: true }].filter(switchable).map((d) => d.id)).toEqual(['l1', 'p1', 's']);
    expect(commandText({ position: 30 })).toBe('to 30% open');
    expect(commandText({ locked: true })).toBe('lock');
    expect(commandText({ target: 21 })).toBe('at 21°');
  });
});
