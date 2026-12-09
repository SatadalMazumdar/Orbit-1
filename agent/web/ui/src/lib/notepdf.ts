// SPDX-License-Identifier: GPL-3.0-or-later
// Download as PDF for a note (docs/NOTES.md 1): the note as the reading view shows it (lib/print.css). Orbit's window
// on Windows saves it to Downloads itself (POST /api/app/pdf, WebView2 PrintToPdf, no print window); anywhere else the
// browser's print window opens, where the person picks "Save as PDF". Orbit's Mac window (WKWebView) can't print a
// page, so there is no PDF there.
import './print.css';
import { api } from './api';
import { esc, splitFrontMatter } from './markdown';
import { propText } from './notes.svelte';

export type PdfWay = 'window' | 'print';

// pdfWay: how this page makes a PDF, from the browser's brands (WebView2 names itself there) and its user agent
// (WKWebView in an app says AppleWebKit without Safari/). null = it can't.
export function pdfWay(brands: string[], ua: string): PdfWay | null {
  if (brands.some((b) => /WebView2/i.test(b))) return 'window';
  if (/Macintosh/.test(ua) && /AppleWebKit\//.test(ua) && !/Safari\//.test(ua)) return null;
  return 'print';
}

// hereWay: pdfWay for this page.
export function hereWay(): PdfWay | null {
  const nav = globalThis.navigator as (Navigator & { userAgentData?: { brands?: { brand: string }[] } }) | undefined;
  return pdfWay((nav?.userAgentData?.brands || []).map((b) => b.brand), nav?.userAgent || '');
}

// pdfMenuItem: the note's "More" menu item, when this page can make a PDF.
export function pdfMenuItem(way: PdfWay | null): { id: string; label: string; icon: string }[] {
  return way ? [{ id: 'pdf', label: 'Download as PDF', icon: 'download' }] : [];
}

interface Img { complete: boolean; addEventListener(t: 'load' | 'error', f: () => void, o: { once: boolean }): void }

// waitImages: resolves when every picture has loaded or failed (a failed one shows its caption), or after ms.
export function waitImages(imgs: Iterable<Img>, ms = 20000): Promise<void> {
  const left = [...imgs].filter((i) => !i.complete);
  if (!left.length) return Promise.resolve();
  return new Promise((done) => {
    let n = left.length;
    const t = setTimeout(done, ms);
    const one = () => { if (--n === 0) { clearTimeout(t); done(); } };
    for (const i of left) { i.addEventListener('load', one, { once: true }); i.addEventListener('error', one, { once: true }); }
  });
}

// markBroken: a picture that can't be loaded shows its caption instead (its file name when it has none).
export function markBroken(img: HTMLImageElement) {
  const pic = img.closest('.pic');
  if (!pic || pic.classList.contains('broken')) return;
  pic.classList.add('broken');
  if (!pic.querySelector('.cap')) {
    const cap = img.ownerDocument.createElement('span');
    cap.className = 'cap';
    cap.textContent = img.alt;
    pic.append(cap);
  }
}

// plain: text as it reads, for comparing (Markdown marks and spacing aside).
const plain = (s: string) => s.replace(/\*\*|__|==|~~|\[\[|\]\]|[*`]/g, '').replace(/\s+/g, ' ').trim();

// underTitle: the paragraph right under the note's first-line title (or the first paragraph when it has none).
export function underTitle(src: string): string {
  const lines = splitFrontMatter(src).body.replace(/\r\n?/g, '\n').split('\n');
  let i = 0;
  const blank = () => { while (i < lines.length && !lines[i].trim()) i++; };
  blank();
  if (/^\s{0,3}#\s/.test(lines[i] || '')) { i++; blank(); }
  const para: string[] = [];
  while (i < lines.length && lines[i].trim() && !/^\s{0,3}([#>|!-]|```|~~~|\d+[.)]\s|[*+]\s)/.test(lines[i])) para.push(lines[i++]);
  return plain(para.join(' '));
}

// paperProps: the note's properties as they go on paper, each thing once: one whose text is the paragraph right under
// the title (a meeting's summary) is left out, and of two with the same value (a meeting's date and meeting) only the
// first is kept. Dates as the reading view shows them, with the year; tags last.
export function paperProps(props: [string, unknown][], tags: string[], src: string): [string, string][] {
  const under = underTitle(src), seen = new Set<string>(), out: [string, string][] = [];
  for (const [k, v] of props) {
    const text = typeof v === 'boolean' ? (v ? 'yes' : 'no') : Array.isArray(v) ? v.map((x) => propText(x, true)).filter(Boolean).join(', ') : propText(v, true);
    const p = plain(text);
    if (!p || seen.has(p) || (under && (p === under || (p.length >= 40 && under.includes(p))))) continue;
    seen.add(p);
    out.push([k, text]);
  }
  if (tags.length) out.push(['tags', tags.map((t) => `#${t}`).join(' ')]);
  return out;
}

// paperHtml: what goes on paper: the note's text (markdown.ts with print) with its properties as a few quiet lines
// right under the title, or at the top when it has none.
export function paperHtml(props: [string, unknown][], tags: string[], src: string, body: string): string {
  const list = paperProps(props, tags, src);
  const meta = list.length ? `<dl class="meta">${list.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join('')}</dl>` : '';
  const h1 = /^<h1>[\s\S]*?<\/h1>/.exec(body);
  return `<div class="md">${h1 ? h1[0] + meta + body.slice(h1[0].length) : meta + body}</div>`;
}

// savePdf puts the note's HTML on its own in the page (#note-print), waits for its pictures, saves or prints it and
// takes it away again. saved: the file's name in Downloads (Orbit's window); undefined: the print window was shown.
export async function savePdf(o: { title: string; html: string; way: PdfWay }): Promise<{ saved?: string }> {
  const root = document.createElement('div');
  root.id = 'note-print';
  root.innerHTML = o.html; // paperHtml: markdown.ts output (escaped) and the properties (escaped)
  root.addEventListener('error', (e) => { if (e.target instanceof HTMLImageElement) markBroken(e.target); }, true);
  document.getElementById('note-print')?.remove();
  document.body.append(root);
  document.documentElement.classList.add('printing');
  const title = document.title;
  try {
    await waitImages(root.querySelectorAll('img'));
    if (o.way === 'window') {
      const r = await api<{ native: boolean; name?: string }>('/api/app/pdf', { method: 'POST', body: { title: o.title }, timeout: 120000 });
      if (r.native) return { saved: r.name };
    }
    document.title = o.title; // the browser names the PDF after the page
    await printed();
    return {};
  } finally {
    root.remove();
    document.documentElement.classList.remove('printing');
    document.title = title;
  }
}

// printed: window.print(), done when the print window has closed (some browsers return from print() at once).
function printed(): Promise<void> {
  return new Promise((done) => {
    const t = setTimeout(done, 10 * 60_000);
    addEventListener('afterprint', () => { clearTimeout(t); done(); }, { once: true });
    print();
  });
}
