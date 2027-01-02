'use strict';
// Bubble drawing. A bubble's area is the space it takes on disk.

const NS = 'http://www.w3.org/2000/svg';
function svg(tag, attrs, ...kids) {
  const el = document.createElementNS(NS, tag);
  for (const [k, v] of Object.entries(attrs || {})) if (v !== false && v != null) el.setAttribute(k, v);
  el.append(...kids.flat(9).filter(k => k != null && k !== false));
  return el;
}
const calm = matchMedia('(prefers-reduced-motion:reduce)');

// Places circles, biggest first, each touching two others as near the middle
// as it fits. wide > 1 spreads the cluster sideways to suit a wide window.
function pack(rs, wide, gap) {
  const out = [];
  for (const r of rs) {
    if (!out.length) { out.push({x: 0, y: 0, r}); continue; }
    let best = null, score = Infinity;
    const test = (x, y) => {
      const s = (x / wide) ** 2 + y * y;
      if (s >= score) return;
      for (const c of out) if ((c.x - x) ** 2 + (c.y - y) ** 2 < (c.r + r + gap) ** 2 - .01) return;
      best = {x, y, r}; score = s;
    };
    for (let i = 0; i < out.length; i++) {
      const a = out[i], ra = a.r + r + gap;
      for (const [x, y] of [[ra, 0], [-ra, 0], [0, ra], [0, -ra]]) test(a.x + x, a.y + y);
      for (let j = 0; j < i; j++) {
        const b = out[j], rb = b.r + r + gap, dx = b.x - a.x, dy = b.y - a.y, d = Math.hypot(dx, dy);
        if (d > ra + rb || !d) continue;
        const m = (ra * ra - rb * rb + d * d) / (2 * d), hh = Math.sqrt(Math.max(0, ra * ra - m * m)), px = a.x + m * dx / d, py = a.y + m * dy / d;
        test(px - hh * dy / d, py + hh * dx / d);
        test(px + hh * dy / d, py - hh * dx / d);
      }
    }
    out.push(best);
  }
  return out;
}
const bounds = cs => ({x0: Math.min(...cs.map(c => c.x - c.r)), x1: Math.max(...cs.map(c => c.x + c.r)), y0: Math.min(...cs.map(c => c.y - c.r)), y1: Math.max(...cs.map(c => c.y + c.r))});

// Lays out nodes in a W by H box. Nodes with `nest` are drawn as a clear
// bubble that holds the bubbles in nest.
let laid = new Map(); // the last few, because ticking a bubble moves nothing
function layout(nodes, W, H) {
  const key = [W, H, ...nodes.map(n => n.name + n.size + (n.nest ? '[' + n.nest.map(k => k.size) + ']' : ''))].join('|');
  let got = laid.get(key);
  if (!got) {
    if (laid.size > 12) laid.clear();
    laid.set(key, got = arrange(nodes, W, H));
  }
  return got.map(c => ({...c, n: nodes[c.at], inner: c.inner.map(k => ({...k, n: nodes[c.at].nest[k.at]}))}));
}
function arrange(nodes, W, H) {
  let scale = 0, res = [];
  for (let pass = 0; pass < 6; pass++) { // gaps and smallest size are in pixels, so settle the scale first
    const px = scale ? 1 / scale : 0, gap = 7 * px, least = 18 * px;
    const made = nodes.map((n, at) => {
      if (!n.nest) return {at, r: Math.max(least, Math.sqrt(n.size))};
      const rs = n.nest.map(k => Math.max(least, Math.sqrt(k.size))), inner = pack(rs, 1, 9 * px), b = bounds(inner), cx = (b.x0 + b.x1) / 2, cy = (b.y0 + b.y1) / 2;
      const far = Math.max(...inner.map(c => Math.hypot(c.x - cx, c.y - cy) + c.r)) + 9 * px, half = (wide(short(n.name, 24), 12.5) / 2 + 12) * px;
      // The label sits where the bubble is wide enough for it, and the contents start below it.
      let r = Math.max(far + 13 * px, half * 1.1);
      const label = () => Math.max(9 * px, r - Math.sqrt(Math.max(0, r * r - half * half)));
      while (px && 2 * (r - far) + 9 * px < label() + 24 * px) r *= 1.01;
      return {at, r, cap: label(), inner: inner.map((c, i) => ({at: i, x: c.x - cx, y: c.y - cy + r - far, r: c.r}))};
    }).sort((a, b) => b.r - a.r);
    const at = pack(made.map(m => m.r), Math.max(1, Math.min(2.2, W / H)), gap), b = bounds(at);
    scale = Math.min(W / (b.x1 - b.x0), H / (b.y1 - b.y0), Math.min(W, H) * .43 / made[0].r);
    const ox = W / 2 - scale * (b.x0 + b.x1) / 2, oy = H / 2 - scale * (b.y0 + b.y1) / 2;
    res = made.map((m, i) => ({at: m.at, x: ox + at[i].x * scale, y: oy + at[i].y * scale, r: m.r * scale, cap: (m.cap || 0) * scale, inner: (m.inner || []).map(c => ({at: c.at, x: ox + (at[i].x + c.x) * scale, y: oy + (at[i].y + c.y) * scale, r: c.r * scale}))}));
  }
  return res;
}

let refocus = null; // the bubble that had the focus when the page was drawn again
let shownKey = null, comeFrom = null; // comeFrom: where the opened bubble was, 0 to 1
// opt: key (redraw animates only when it changes), pick(node), selected(node), ticked(node)
function bubbles(nodes, opt) {
  const box = h('.bubbles'), live = nodes.filter(n => n.size > 0);
  let last = '';
  const draw = () => {
    const W = box.clientWidth, H = box.clientHeight, now = W + 'x' + H;
    if (!box.isConnected || !W || !H || now === last || !live.length) return;
    last = now; $('tip').hidden = true;
    const fresh = shownKey !== opt.key && !calm.matches, from = comeFrom || {x: .5, y: .5}, els = [];
    shownKey = opt.key; comeFrom = null;
    const one = (c, i) => {
      const n = c.n, r = c.r, on = opt.ticked && opt.ticked(n), pic = !on && !n.nest && !!n.logo && withLogo(n, r), room = !n.nest && !pic && fit(n.name, r, on ? 17 : 0), text = pic ? pic.text : room || on && !n.nest && fit(n.name, r); // a small bubble has room for its name or the tick
      const el = h('button.bub.' + (n.tone || n.cat || 'none') + (n.nest ? '.holder' : '') + (on ? '.ticked' : '') + (opt.selected && opt.selected(n) ? '.sel' : ''),
        {'data-k': 'b' + n.k, 'data-tip': n.name + ': ' + bytes(n.size) + (n.tip ? '\n' + n.tip : ''), 'aria-label': n.name + ', ' + bytes(n.size) + (on ? ', ticked' : ''), 'aria-pressed': opt.ticked ? String(!!on) : null,
          onclick: () => { comeFrom = {x: c.x / W, y: c.y / H}; opt.pick(n); }},
        n.nest ? h('span.cap', {}, h('b', {}, short(n.name, 24)), r > 150 && ' ', r > 150 && h('span.num', {}, bytes(n.size)))
          : h('span.in', {}, pic && logo(n.logo, pic.size, true), on && (room || !text) && h('span.mark', {}, '✓'), text && text.lines.map(l => h('b', {}, l)), text && text.num && h('span.num', {}, bytes(n.size))));
      Object.assign(el.style, {left: c.x - r + 'px', top: c.y - r + 'px', width: 2 * r + 'px', height: 2 * r + 'px'});
if (!on && !/easy|care|live|stopped|none|idle/.test(el.className)) { if (n.tone === 'ai' || n.tone === 'dev') el.style.setProperty('--dh', ((i * 11) % 27) - 13); el.style.setProperty('--dl', (-.045 * Math.min(1, r / Math.min(W, H) / .4)).toFixed(3)); } // larger is a little deeper
      if (text) { el.style.fontSize = text.size + 'px'; el.style.setProperty('--n', small(text.size) + 'px'); }
      if (n.nest) el.firstChild.style.marginTop = c.cap + 'px';
      els.push(el);
      if (fresh) el.animate([{transform: `translate(${(from.x * W - c.x) * .35}px,${(from.y * H - c.y) * .35}px) scale(.5)`, opacity: 0}, {transform: 'none', opacity: 1}], {duration: 300, delay: Math.min(i, 12) * 10, easing: 'cubic-bezier(.2,.8,.2,1)', fill: 'backwards'});
    };
    let i = 0;
    for (const c of layout(live, W, H)) { one(c, i++); for (const k of c.inner) one(k, i++); }
    const held = box.contains(document.activeElement) ? document.activeElement.dataset.k : refocus; // drawing again must not lose the keyboard's place
    box.replaceChildren(...els);
    if (held) (els.find(e => e.dataset.k === held) || els[0]).focus({preventScroll: true});
    refocus = null;
    if (opt.after) opt.after();
  };
  new ResizeObserver(draw).observe(box);
  return box;
}
const short = (s, max) => s.length <= max ? s : s.slice(0, Math.max(2, max - 1)).trimEnd() + '…';

const small = size => Math.max(10.5, Math.min(17, size * .82));
const pen = document.createElement('canvas').getContext('2d');
const widths = new Map();
function wide(s, size) {
  if (!widths.has(s)) { pen.font = '750 100px ' + getComputedStyle(document.body).fontFamily; widths.set(s, pen.measureText(s).width); }
  return widths.get(s) * size / 100 + 1;
}
// A logo above the name, where the whole name still fits. A small bubble of an
// app shows its logo alone, and of anything else its name alone.
function withLogo(n, r) {
  if (!drawn.has('mono-' + n.logo)) return null;
  const own = appLogo(n.name) === n.logo;
  for (const part of [.54, .4]) {
    const size = Math.round(Math.max(15, Math.min(60, r * part))), text = fit(n.name, r, size + 4);
    if (text && !text.cut && (text.num || own)) return {size, text};
  }
  return own ? {size: Math.round(Math.min(34, r))} : null;
}
// Finds the largest text that fits a round bubble, broken between words. A name
// that cannot fit is cut, and the smallest bubbles stay empty. above: the height
// of what is drawn over the text.
const fits = new Map();
function fit(name, r, above = 0) {
  const key = name + '|' + r.toFixed(1) + '|' + above;
  if (fits.size > 3000) fits.clear();
  if (!fits.has(key)) fits.set(key, fitted(name, r, above));
  return fits.get(key);
}
function fitted(name, r, above) {
  const R = r * .93 - 1, words = name.replace(/([^\s/_-][\s/_-]+)(?=\S)/g, '$1\0').replace(/(\w{3})(\.[a-z]{3,})/gi, '$1\0$2').split('\0');
  const lay = (ws, size, count, num) => {
    const lh = size * 1.16, nh = num ? small(size) * 1.3 : 0, top = -(count * lh + nh + above) / 2 + above, out = [];
    if (Math.hypot(above - top, above * .36) > R) return null;
    const chord = (y0, y1) => { const y = Math.max(Math.abs(y0), Math.abs(y1)) - size * .12; return y >= R ? 0 : 2 * Math.sqrt(R * R - y * y); };
    let w = 0;
    for (let i = 0; i < count && w < ws.length; i++) {
      const room = chord(top + i * lh, top + (i + 1) * lh); let line = '';
      while (w < ws.length && wide((line + ws[w]).trimEnd(), size) <= room) line += ws[w++];
      if (!line) return null;
      out.push(line.trimEnd());
    }
    return w === ws.length && out.length === count && (!num || chord(top + count * lh, top + count * lh + nh) > small(size) * 3.9) && {lines: out, size, num};
  };
  for (const num of [true, false]) {
    let best = null, score = 0;
    for (let n = 1; n <= 4; n++) for (let size = Math.max(10.5, Math.min(28, r / 3.2)); size >= (num ? 10.5 : 9.75); size -= .75) {
      const t = lay(words, size, n, num), v = size * (1 - .2 * (n - 1)); // fewer lines read better than slightly larger ones
      if (t) { if (v > score) { best = t; score = v; } break; }
    }
    if (best) return best;
  }
  if (r > 62) for (let max = name.length - 1; max > 6; max--) { // a long file name: cut the middle, keep its start and end
    const cut = name.slice(0, Math.ceil(max * .6)) + '…' + name.slice(-Math.floor(max * .4)), t = lay([cut], 11.5, 1, true);
    if (t) return {...t, cut: true};
  }
  let cut = null; // the start of the name, where that says enough; the rest shows when pointed at
  for (let n = 1; n <= 3; n++) {
    const size = 9.75, out = [], top = -(n * size * 1.16 + above) / 2 + above;
    for (let i = 0, w = 0, done = false; i < n && !done; i++) {
      const y = Math.max(Math.abs(top + i * size * 1.16), Math.abs(top + (i + 1) * size * 1.16)) - size * .12, room = y >= R ? 0 : 2 * Math.sqrt(R * R - y * y);
      let line = '', from = w;
      while (w < words.length && wide((line + words[w]).trimEnd(), size) <= room) line += words[w++];
      if (w < words.length && (i === n - 1 || w === from)) {
        line += words[w]; done = true;
        while (line && wide(line.trimEnd() + '…', size) > room) line = line.slice(0, -1);
        line = line.replace(/[\s/_.-]+$/, '') + '…';
      }
      out.push(line.trimEnd());
    }
    if (out.length === n && out.every(l => l.length > 3) && (!cut || out.join('').length > cut.lines.join('').length + 1)) cut = {lines: out, size, num: false, cut: true};
  }
  return cut;
}

// The drive as a bubble filled with liquid. used, tick: 0 to 1
function liquid(used, after) {
  const y = v => (4 + 92 * (1 - v)).toFixed(1), wave = v => `M-60 ${y(v)}q15 -5 30 0t30 0t30 0t30 0t30 0t30 0t30 0V110H-60Z`;
  return svg('svg', {viewBox: '0 0 100 100', class: 'liquid', 'aria-hidden': 'true'},
    svg('defs', {}, svg('clipPath', {id: 'round'}, svg('circle', {cx: 50, cy: 50, r: 46}))), svg('circle', {cx: 50, cy: 50, r: 46, class: 'glass'}),
    svg('g', {'clip-path': 'url(#round)'}, after < used && svg('path', {d: wave(used), class: 'going'}), svg('path', {d: wave(after), class: 'fill'})), svg('circle', {cx: 50, cy: 50, r: 46, class: 'rim'}));
}
