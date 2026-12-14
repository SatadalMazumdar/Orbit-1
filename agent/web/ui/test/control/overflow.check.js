// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's fit check, run inside the page (test/control/overflow.matrix.mjs runs it over every size, theme and state): it looks at everything the screen
// shows right now and lists what doesn't fit. Nothing listed: every element is whole, inside the display and inside
// whatever clips it, no text is cut that mustn't be, and nothing scrolls that wasn't meant to.
//
//   - "outside": an element's box leaves the display.
//   - "cut": an element's box leaves a parent that clips (overflow hidden / auto / scroll / clip).
//   - "text": a line of text that is cut (an ellipsis, a clamp) and isn't marked data-cut="ok". Names are never
//     marked, so a cut name always fails; a detail line that is one line by design is marked.
//   - "scroll": something can scroll that isn't marked data-scroll="ok".
// What is marked data-fit="skip" is left out with everything in it (decoration that bleeds on purpose: the art's
// glow, the edge light).
(() => {
  const root = document.querySelector('.ctl');
  if (!root) return [{ kind: 'missing', el: '.ctl', note: 'no control screen on the page' }];
  const vw = innerWidth, vh = innerHeight, T = 1.5, out = [];
  const name = (e) => {
    const c = typeof e.className === 'string' ? e.className : e.className?.baseVal || '';
    const cls = c.split(/\s+/).filter((x) => x && !x.startsWith('s-') && !x.startsWith('svelte-')).slice(0, 3).join('.');
    return `${e.tagName.toLowerCase()}${cls ? `.${cls}` : ''}`;
  };
  const path = (e) => { const p = []; for (let x = e; x && x !== root.parentElement && p.length < 4; x = x.parentElement) p.unshift(name(x)); return p.join(' > '); };
  const txt = (e) => (e.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40);
  const seen = (e) => {
    for (let x = e; x && x !== document.documentElement; x = x.parentElement) {
      const s = getComputedStyle(x);
      if (s.display === 'none' || s.visibility === 'hidden' || Number(s.opacity) === 0) return false;
      if (x.closest('[data-fit="skip"]') || x.inert) return false;
    }
    return true;
  };
  const clips = (s) => /(hidden|auto|scroll|clip)/.test(`${s.overflowX} ${s.overflowY}`);
  for (const e of root.querySelectorAll('*')) {
    if (e.closest('svg') && e.tagName !== 'svg') continue;
    const r = e.getBoundingClientRect();
    if (!r.width || !r.height || !seen(e)) continue;
    const s = getComputedStyle(e);
    if (s.position === 'fixed' && s.pointerEvents === 'none' && !txt(e)) continue;
    const own = [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim());
    const unit = own || /^(button|img|svg|li|input|select|time)$/i.test(e.tagName) || e.hasAttribute('data-unit');
    if (unit) {
      if (r.left < -T || r.top < -T || r.right > vw + T || r.bottom > vh + T) out.push({ kind: 'outside', el: path(e), text: txt(e), box: [r.left, r.top, r.right, r.bottom].map(Math.round) });
      for (let p = e.parentElement; p && p !== root.parentElement; p = p.parentElement) {
        const ps = getComputedStyle(p);
        if (!clips(ps)) continue;
        const q = p.getBoundingClientRect();
        if (r.left < q.left - T || r.top < q.top - T || r.right > q.right + T || r.bottom > q.bottom + T) {
          out.push({ kind: 'cut', el: path(e), text: txt(e), by: name(p), over: [Math.round(Math.max(q.left - r.left, r.right - q.right, 0)), Math.round(Math.max(q.top - r.top, r.bottom - q.bottom, 0))] });
          break;
        }
      }
    }
    if (own && e.getAttribute('data-cut') !== 'ok' && !e.closest('[data-cut="ok"]')) {
      const clamp = s.webkitLineClamp && s.webkitLineClamp !== 'none';
      // a clamped text cut hides at least a whole line; a pixel or two is the font's descent past its line box
      const lh = parseFloat(s.lineHeight) || parseFloat(s.fontSize) * 1.2;
      if ((s.overflowX !== 'visible' && e.scrollWidth > e.clientWidth + 1) || (clamp && e.scrollHeight > e.clientHeight + lh / 2))
        out.push({ kind: 'text', el: path(e), text: txt(e), over: [e.scrollWidth - e.clientWidth, e.scrollHeight - e.clientHeight] });
    }
    if (/(auto|scroll)/.test(`${s.overflowX} ${s.overflowY}`) && e.getAttribute('data-scroll') !== 'ok' && !e.closest('[data-scroll="ok"]')
      && (e.scrollHeight > e.clientHeight + 1 || e.scrollWidth > e.clientWidth + 1))
      out.push({ kind: 'scroll', el: path(e), over: [e.scrollWidth - e.clientWidth, e.scrollHeight - e.clientHeight] });
  }
  if (document.documentElement.scrollHeight > vh + 1 || document.documentElement.scrollWidth > vw + 1) out.push({ kind: 'scroll', el: 'html', over: [document.documentElement.scrollWidth - vw, document.documentElement.scrollHeight - vh] });
  return out;
})()
