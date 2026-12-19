// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's fit check over the whole matrix (test/control/overflow.matrix.mjs runs it over every size, theme and state): every display size (landscape,
// portrait, the desk clock's small panels, the 2560 × 720 strip, a display turned while the screen is open), every theme, 0 to 9 agents, every
// clock face with seconds on a 12- and a 24-hour clock, and the resting clock. Each case sets the mock's state
// (npm run dev's mock: PUT /api/app/control, POST /api/mock/agents) and runs overflow.check.js in the page, which
// lists every element that leaves the display or what clips it, every cut text not marked as cut on purpose, and
// anything that scrolls. Exit code 1 when any case lists something.
//
//   npx vite --port 5391 --strictPort --host 127.0.0.1 &   # the mock
//   node test/control/overflow.matrix.mjs [quick]           # quick: fewer cases
//
// Needs Playwright's headless Chromium (CHROME= to point at another).
import { spawn } from 'node:child_process';
import { readFileSync } from 'node:fs';

const BASE = process.env.BASE || 'http://127.0.0.1:5391';
const CHECK = readFileSync(new URL('./overflow.check.js', import.meta.url), 'utf8');
const quick = process.argv.includes('quick');
const bin = process.env.CHROME || `${process.env.HOME}/.cache/ms-playwright/chromium_headless_shell-1200/chrome-headless-shell-linux64/chrome-headless-shell`;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const api = async (method, path, body) => {
  const r = await fetch(BASE + path, { method, headers: { 'Content-Type': 'application/json' }, body: body === undefined ? undefined : JSON.stringify(body) });
  if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${await r.text()}`);
  return r.json();
};

const LAND = ['800x480', '1024x600', '1280x800', '1536x864', '1920x1080', '2560x720'];
const PORT = ['480x800', '600x1024', '800x1280', '1080x1920', '720x2560'];
// the desk clock (PROTOCOL 55.5): the small panels that get it by themselves (lying, standing, square), and two larger
// displays with desk.on
const DESK = ['320x240', '480x320', '240x320', '320x480', '480x480', '720x720', '1024x600', '600x1024'];
const THEMES = ['orbit', 'graphite', 'midnight', 'aurora', 'ember', 'violet', 'forest', 'glass', 'terminal', 'dots', 'flip', 'night', 'paper'];
const FACES = ['digital', 'thin', 'mono', 'dots', 'flip'];
const AGENTS = [0, 1, 3, 6, 9];
// the owner's layout (a clock column) and today's default (none: the small clock on top)
const OWNER = { columns: [{ width: 20, blocks: ['agents', 'clock', 'status', 'media', 'volume'] }, { width: 36, blocks: ['shortcuts', 'home'] }, { width: 21, blocks: ['voice', 'phones', 'notifications'] }] };

const cases = [];
for (const size of [...LAND, ...PORT]) {
  for (const [i, theme] of THEMES.entries()) if (!quick || i % 4 === 0) cases.push({ size, layout: { theme, clock: { seconds: true, hour12: true } }, n: AGENTS[i % AGENTS.length] });
  for (const n of AGENTS) cases.push({ size, layout: { theme: 'aurora' }, n });
  for (const [i, style] of FACES.entries()) for (const hour12 of [true, false]) if (!quick || i % 2 === 0)
    cases.push({ size, layout: { ...OWNER, theme: 'aurora', clock: { seconds: true, hour12, style } }, n: 3 });
  for (const style of quick ? ['digital'] : FACES) cases.push({ size, layout: { theme: 'graphite', idle: { after: 1 }, clock: { seconds: true, hour12: true, style } }, n: 3, rest: true });
}

for (const size of DESK) {
  const desk = size === '1024x600' || size === '600x1024' ? { desk: { on: true } } : {};
  for (const [i, theme] of THEMES.entries()) if (!quick || i % 4 === 0) cases.push({ size, layout: { ...desk, theme, clock: { seconds: true, hour12: true } }, n: AGENTS[i % AGENTS.length] });
  for (const [i, style] of FACES.entries()) for (const hour12 of [true, false]) if (!quick || i % 2 === 0)
    cases.push({ size, layout: { ...desk, theme: 'aurora', clock: { seconds: true, hour12, style } }, n: 3 });
}

const port = 9800 + Math.floor(Math.random() * 150);
const ch = spawn(bin, ['--no-sandbox', '--disable-gpu', '--hide-scrollbars', `--remote-debugging-port=${port}`, '--window-size=1536,864', 'about:blank'], { stdio: 'ignore' });
let failed = 0;
try {
  let targets;
  for (let i = 0; i < 50; i++) { try { targets = await (await fetch(`http://127.0.0.1:${port}/json`)).json(); break; } catch { await sleep(150); } }
  const ws = new WebSocket(targets.find((t) => t.type === 'page').webSocketDebuggerUrl);
  await new Promise((r) => (ws.onopen = r));
  let id = 0; const pend = new Map();
  ws.onmessage = (e) => { const m = JSON.parse(e.data); if (m.id && pend.has(m.id)) { pend.get(m.id)(m.result); pend.delete(m.id); } };
  const send = (method, params = {}) => new Promise((r) => { pend.set(++id, r); ws.send(JSON.stringify({ id, method, params })); });
  const size = async (s) => { const [width, height] = s.split('x').map(Number); await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false }); };
  const evaluate = async (expression) => (await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true }))?.result?.value;
  await send('Runtime.enable');
  await size('1536x864');
  await send('Page.navigate', { url: `${BASE}/#control=1` });
  await sleep(3500);
  const results = [];
  for (const c of cases) {
    await api('PUT', '/api/app/control', { layout: { version: 2, ...c.layout } });
    await api('POST', '/api/mock/agents', { n: c.n });
    await size(c.size);
    if (c.rest) { await sleep(3400); } else { await evaluate("window.dispatchEvent(new PointerEvent('pointermove', { screenX: Math.random() * 500, screenY: 3 }))"); await sleep(2600); }
    const out = await evaluate(CHECK);
    const name = `${c.size} ${c.layout.theme} n=${c.n}${c.layout.clock ? ` clock=${c.layout.clock.style || 'theme'}/${c.layout.clock.hour12 ? 12 : 24}${c.layout.clock.seconds ? 's' : ''}` : ''}${c.layout.columns ? ' owner' : ''}${c.rest ? ' rest' : ''}`;
    if (!Array.isArray(out)) { failed++; results.push(`FAIL ${name}: the check didn't run (${JSON.stringify(out)})`); continue; }
    if (out.length) { failed++; results.push(`FAIL ${name}: ${out.length}\n${out.slice(0, 6).map((x) => `    ${JSON.stringify(x)}`).join('\n')}`); }
  }
  // a display turned while the screen is open: landscape to portrait and back
  for (const [a, b] of [['1024x600', '600x1024'], ['1080x1920', '1920x1080']]) {
    await api('PUT', '/api/app/control', { layout: { version: 2, theme: 'aurora' } });
    await api('POST', '/api/mock/agents', { n: 3 });
    await size(a); await sleep(2600); await size(b); await sleep(900);
    const out = await evaluate(CHECK);
    if (!Array.isArray(out) || out.length) { failed++; results.push(`FAIL turned ${a} → ${b}: ${JSON.stringify(out).slice(0, 600)}`); }
  }
  await api('PUT', '/api/app/control', { layout: null });
  await api('POST', '/api/mock/agents', { n: 3, states: ['turn', 'progress', 'done'] });
  console.log(results.join('\n'));
  console.log(`${cases.length + 2} cases, ${failed} failed`);
} finally { ch.kill('SIGKILL'); }
process.exit(failed ? 1 : 0);
