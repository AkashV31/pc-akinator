'use strict';
// The Insights page: what is new, what was forgotten, what is stored twice,
// and how the total changes over time.

const TABS = {news: 'What\'s new', old: 'Forgotten', twice: 'Duplicates', time: 'Over time'};
const DAY = 864e5, BIG = 1e9; // a change worth telling about when the app opens
let tab = 'news', since = 0, idle = 90, pickd = null, compared = new Map();
const snaps = () => S.snapshots || [];
const dates = t => new Date(t).toLocaleDateString([], {dateStyle: 'medium'});
const byId = id => items().find(i => i.id === id);
const label = i => i.projectName && i.projectName !== i.name ? i.projectName + ' ' + i.name : plain(i.name) ? i.app : i.name;

// Compares the last scan with an earlier one. days = 0 is the scan before it.
function changes(days) {
  const l = snaps().slice(0, -1).filter(s => s.roots); // older versions did not note which folders they searched
  const base = days ? l.findLast(s => new Date(S.scan.time) - new Date(s.time) >= days * DAY) || l[0] : l.at(-1);
  if (!base) return null;
  const lower = p => S.windows || S.mac ? p.toLowerCase() : p, under = (p, r) => { p = lower(p); r = lower(r); return p === r || p.startsWith(r.endsWith(S.sep) ? r : r + S.sep); };
  const added = S.scan.roots.filter(r => !base.roots.some(b => under(r, b))); // folders searched only since then
  const out = {base, fresh: [], grown: [], gone: 0, first: 0};
  const now = new Map(items().map(i => [i.id, i]));
  for (const i of items()) {
    const was = base.sizes[i.id];
    if (was == null) added.some(r => under(i.path, r)) ? out.first++ : out.fresh.push({it: i, size: i.size});
    else if (i.size - was > 5 << 20) out.grown.push({it: i, size: i.size - was});
    else if (was > i.size) out.gone += was - i.size;
  }
  for (const [id, n] of Object.entries(base.sizes)) if (!now.has(id)) out.gone += n;
  return out;
}
// The line above the bubbles after a scan that found something large.
function alertLine() {
  if (!S.scan || S.scanning || new Date(S.seen) >= new Date(S.scan.time)) return null;
  const c = changes(0), l = c && [...c.fresh, ...c.grown].sort((a, b) => b.size - a.size);
  if (!l || total(l) < BIG) return null;
  const done = () => { S.seen = S.scan.time; api('look', {seen: S.seen}).catch(() => {}); };
  return h('.alert', {role: 'status'}, h('span', {}, h('b', {}, bytes(total(l)) + ' more'), ` since ${dates(c.base.time)}. Largest: ${label(l[0].it)}, ${bytes(l[0].size)}`),
    h('button', {onclick: () => { done(); tab = 'news'; since = 0; pickd = null; go('insights'); }}, 'Show'), h('button.quiet', {onclick: () => { done(); render(); }}, 'Dismiss'));
}

// Shows one item among the app bubbles.
function reach(id) {
  const find = (n, path) => { for (const k of n.kids || []) { if (k.k === id) return [...path, k]; const r = k.kids && find(k, [...path, k]); if (r) return r; } };
  map.by = 'app'; map.sel = null;
  const way = find(tree(), []) || [], last = way.at(-1);
  if (last && !opens(last)) { map.sel = last.k; way.pop(); }
  map.path = way.map(n => n.k); go('map');
}
const locate = it => h('button.wide', {onclick: () => reach(it.id)}, 'Show in bubbles');

const insight = {
  news() {
    const c = changes(since), choose = seg('Compare with', {0: 'Last scan', 7: 'A week ago', 30: 'A month ago', 9999: 'First scan'}, String(since), k => { since = +k; pickd = null; render(); });
    if (!c) return [talk('Nothing to compare yet', 'This is the first scan. After the next one, everything that was downloaded or grew in between shows up here.')];
    const mk = tone => x => ({k: x.it.id, name: label(x.it), size: x.size, tone, it: x.it, tip: tone === 'live' ? 'New' : 'Grew'});
    const l = [...c.fresh.map(mk('live')), ...c.grown.map(mk('care'))].sort((a, b) => b.size - a.size), sel = l.find(n => n.k === pickd);
    return [l.length ? bubbles(few2(l), {key: 'news' + since, pick: choice, selected: n => n.k === pickd}) : talk('Nothing new', `Nothing was downloaded and nothing grew since ${dates(c.base.time)}.`),
      legend([['live', 'New'], ['care', 'Grew']]),
      sel ? [head(sel.name, sel.tip === 'Grew' ? `Grew by ${bytes(sel.size)}, now ${bytes(sel.it.size)}` : 'New, ' + bytes(sel.size)), itemPanel(sel.it), locate(sel.it), place(sel.it.id, '', sel.it.path, sel.it.added)]
        : [l.length > 0 ? card(total(l), 'more', [['live', 'New', total(c.fresh)], ['care', 'Grew', total(c.grown)]]) : null, h('p.soft', {}, `Since ${when(c.base.time)}.` + (c.gone > 0 ? ` In the same time ${bytes(c.gone)} was removed or shrank.` : '')),
          c.first > 0 && h('p.soft', {}, `${many(c.first, 'item')} in a newly added search folder ${c.first === 1 ? 'is' : 'are'} not counted as new.`), l.length > 0 && listed(l, choice, n => n.it.app)], choose];
  },

  old() {
    const choose = seg('Not edited for', {30: '1 month', 90: '3 months', 180: '6 months', 365: '1 year'}, String(idle), k => { idle = +k; pickd = null; render(); });
    const quiet = p => edited(p) && Date.now() - new Date(p.lastActive) > idle * DAY, own = by(items().filter(i => i.project), i => i.project);
    const l = own.map(([path, x]) => ({p: projectOf(path), x})).filter(o => o.p && quiet(o.p)).map(o => {
      const easy = o.x.filter(i => i.safety === 'easy');
      return {k: o.p.path, name: o.p.name, size: total(o.x), tone: easy.length && easy.every(i => chosen.has(i.id)) ? 'go' : 'pro', p: o.p, all: o.x, easy, tip: 'Last edited ' + edited(o.p)};
    }).sort((a, b) => b.size - a.size);
    // Shared models that only forgotten projects mention.
    const active = new Set(S.scan.projects.filter(p => !quiet(p)).map(p => p.path));
    const models = items().filter(i => i.category === 'models' && !i.project && i.usedBy.length && !i.usedBy.some(u => active.has(u))).map(i => ({...leaf(i), users: i.usedBy.map(u => projectOf(u)?.name).filter(Boolean)}));
    const nodes = [...l, ...models].sort((a, b) => b.size - a.size), sel = nodes.find(n => n.k === pickd), easy = l.flatMap(n => n.easy).filter(i => !chosen.has(i.id));
    const all = x => h('button.wide.primary', {onclick: () => { x.forEach(i => chosen.add(i.id)); render(); }}, 'Tick what can be rebuilt: ' + bytes(total(x)));
    return [nodes.length ? bubbles(few2(nodes), {key: 'old' + idle, pick: choice, selected: n => n.k === pickd, ticked: n => n.it ? chosen.has(n.it.id) : n.tone === 'go'}) : talk('Nothing forgotten', 'Every project that holds downloads was edited more recently than that.'),
      legend([['pro', 'Project'], ...(models.length ? [['models', 'Shared model only they use']] : []), ['go', 'Ticked']]),
      sel ? sel.it ? [head(sel.name, bytes(sel.size)), h('p', {}, 'Only mentioned by ' + sel.users.join(', ') + '.'), itemPanel(sel.it), locate(sel.it)]
          : [head(sel.name, `${bytes(sel.size)}, last edited ${edited(sel.p)}`), sel.easy.some(i => !chosen.has(i.id)) && all(sel.easy.filter(i => !chosen.has(i.id))), listed(sel.all.map(i => ({...leaf(i, i.category === 'apps' ? i.app + ' ' + (i.group || '').toLowerCase() : ''), tone: chosen.has(i.id) ? 'go' : null})), n => reach(n.k), n => n.it.safety === 'easy' ? 'Can be rebuilt' : n.it.safety === 'careful' ? 'Check first' : 'View only'),
            h('button.wide', {onclick: () => show2(sel.p.path)}, 'Open this project'), pathLink(sel.p.path, {folder: sel.p.path})]
        : nodes.length ? [head(bytes(total(l)), `in ${many(l.length, 'project')} you have not edited for ${idle < 365 ? many(idle / 30, 'month') : 'a year'}`), easy.length > 0 && all(easy), h('p.soft', {}, 'Your code stays. Only packages, environments and build output are ticked, and nothing is removed until you confirm.'), listed(nodes, choice, n => n.it ? 'Only mentioned by ' + n.users.join(', ') : n.tip)] : [], choose];
  },

  twice() {
    const l = (S.scan.dups || []).map(d => ({d, copies: d.copies.map(c => ({...c, it: byId(c.item)})).filter(c => c.it)})).filter(o => o.copies.length > 1).map(({d, copies}) => {
      const sizes = copies.map(c => c.size);
      return {k: d.id, name: d.name, copies, kind: d.kind, size: sizes.reduce((a, b) => a + b) - Math.max(...sizes), tone: {model: 'models', python: 'envs', npm: 'node'}[d.kind], tip: many(copies.length, 'copy', 'copies')};
    }).sort((a, b) => b.size - a.size), sel = l.find(n => n.k === pickd);
    return [l.length ? bubbles(few2(l), {key: 'twice', pick: choice, selected: n => n.k === pickd}) : talk('No duplicates', 'No large model or package is stored more than once.'),
      legend([['models', 'Model or data file'], ['envs', 'Python package'], ['node', 'Node package']]),
      sel ? [head(sel.name, `${many(sel.copies.length, 'copy', 'copies')}, ${bytes(sel.size)} extra`), sel.kind === 'model' ? models(sel) : [
          h('p', {}, sel.kind === 'python' ? 'Each environment has its own copy of this package, so one can\'t be removed alone. If you no longer need a project below, remove its whole environment.' : 'Each project has its own copy of this package. If you no longer need a project below, remove its whole node_modules folder.'),
          h('p.soft', {}, sel.kind === 'python' ? 'The uv installer can share one copy between projects on the same drive.' : 'The pnpm installer can share one copy between projects on the same drive.'),
          listed(sel.copies.map(c => ({k: c.item, name: c.it.projectName || c.it.name, size: c.size, tone: sel.tone, it: c.it})), n => reach(n.k), n => { const p = n.it.project && projectOf(n.it.project); return n.it.name + (p && edited(p) ? ', edited ' + edited(p) : ''); })]]
        : l.length ? [head(bytes(total(l)), 'taken by extra copies'), h('p.soft', {}, 'The same version stored in more than one place. Copies that already share their space are left out.'), listed(l, choice, n => n.tip)] : []];
  },

  time() {
    const l = snaps(), pts = l.map((s, i) => ({t: +new Date(s.time), v: Object.values(s.sizes).reduce((a, b) => a + b, 0), moved: i > 0 && s.roots && l[i - 1].roots && s.roots.join('\n') !== l[i - 1].roots.join('\n')}));
    if (pts.length < 2) return [talk('One scan so far', 'The line starts with your next scan.')];
    const first = l[0], apps = by(items(), i => i.app).map(([a, x]) => ({k: a, name: a, size: x.reduce((n, i) => n + i.size - (first.sizes[i.id] || 0), 0), tone: x.some(i => i.ai) ? 'ai' : 'dev'})).filter(a => a.size > 1 << 20).sort((a, b) => b.size - a.size);
    const d = pts.at(-1).v - pts[0].v;
    return [chart(pts), h('.legend', {}, `Everything PC Akinator found at each scan${linuxDocker() ? ', without Docker' : ''}. Point at the line for a date.`),
      [head(bytes(pts.at(-1).v), d ? `${bytes(Math.abs(d))} ${d > 0 ? 'more' : 'less'} than on ${dates(pts[0].t)}` : `The same as on ${dates(pts[0].t)}`),
        apps.length > 0 && [h('p.soft', {}, 'What grew most since then'), listed(apps.slice(0, 12), n => { map.by = 'app'; map.path = ['app:' + n.k]; map.sel = null; go('map'); })],
        h('p.soft', {}, 'Your scans'), h('.scans', {}, [...pts].reverse().slice(0, 40).map(p => h('', {}, h('span', {}, when(p.t), p.moved && h('small', {}, 'Search folders changed')), h('span.num', {}, bytes(p.v)))))]];
  },
};
const head = (a, b) => h('.title', {}, h('h1', {}, a), h('p.soft', {}, b));
const choice = n => { pickd = pickd === n.k ? null : n.k; render(); };
// Bubbles too small to see are only in the list beside them.
function few2(l) { const sum = total(l); return l.filter((n, i) => i < 40 && (n.size > sum * .002 || n.k === pickd)); }

function models(sel) {
  const got = compared.get(sel.k), ids = new Set(sel.copies.map(c => c.item)), on = [...ids].filter(i => chosen.has(i)).length;
  if (!got) {
    compared.set(sel.k, {busy: true});
    api('compare', {id: sel.k}).then(r => compared.set(sel.k, r), e => compared.set(sel.k, {error: e.message})).then(() => { if (view === 'insights' && pickd === sel.k) render(); });
  }
  const ok = got && got.same;
  return [!got || got.busy ? h('p', {role: 'status'}, 'Comparing the copies byte by byte. This can take a minute for large files.') : ok ? h('p', {role: 'status'}, h('b', {}, 'The copies are identical.'), ' Keep the one your code uses.') : h('.note', {role: 'status'}, got.error ? got.error : 'These files are not fully identical, so treat them as different files.'),
    sel.copies.map(c => {
      const ticked = chosen.has(c.item), last = !ticked && on >= ids.size - 1, more = c.it.size > c.size * 1.05;
      return h('.copy', {}, h('b', {}, c.it.projectName && c.it.projectName !== c.it.name ? c.it.projectName + ': ' + c.it.name : c.it.name), h('small', {}, [c.it.source, bytes(c.size)].join(', ')), pathLink(c.path, {id: c.item, rel: c.path === c.it.path || !c.path.startsWith(c.it.path + S.sep) ? '' : c.path.slice(c.it.path.length + 1)}),
        more && h('small', {}, `Ticking this removes all of ${c.it.name}, ${bytes(c.it.size)}`),
        c.it.safety !== 'info' && h('button' + (ticked ? '.on' : ''), {'data-k': 'copy' + c.path, disabled: !ticked && (!ok || last), 'data-tip': last && ok ? 'At least one copy has to stay' : null, onclick: () => tick(c.it)}, ticked ? '✓ Ticked for removal' : last && ok && on ? 'This one stays' : 'Tick this copy'));
    })];
}

// A line of the total at each scan, with a marker that follows the pointer.
function chart(pts) {
  const box = h('.chart'), top = Math.max(...pts.map(p => p.v)) * 1.08;
  let last = '';
  const draw = () => {
    const W = box.clientWidth, H = box.clientHeight;
    if (!W || !H || last === W + 'x' + H) return;
    last = W + 'x' + H;
    const L = 66, R = 78, T = 16, B = 34, t0 = pts[0].t, t1 = pts.at(-1).t, x = t => L + (W - L - R) * (t - t0) / (t1 - t0 || 1), y = v => T + (H - T - B) * (1 - v / top);
    // Whole steps of GB or MB, so the labels are round.
    const unit = top > 2 ** 40 ? 2 ** 40 : top > 2 ** 30 ? 2 ** 30 : 2 ** 20, raw = top / unit / 4, ten = 10 ** Math.floor(Math.log10(raw)), step = unit * ten * ([1, 2, 5, 10].find(m => m * ten >= raw) || 10);
    const grid = [], round = v => (v / unit).toLocaleString([], {maximumFractionDigits: 2}) + ' ' + ({[2 ** 40]: 'TB', [2 ** 30]: 'GB', [2 ** 20]: 'MB'})[unit];
    for (let v = 0; v <= top; v += step) grid.push(svg('line', {x1: L, x2: W - R, y1: y(v), y2: y(v), class: v ? 'grid' : 'base'}), svg('text', {x: L - 10, y: y(v) + 4, 'text-anchor': 'end'}, v ? round(v) : '0'));
    const sameDay = t1 - t0 < DAY, fmt = t => sameDay ? new Date(t).toLocaleTimeString([], {timeStyle: 'short'}) : dates(t), path = pts.map((p, i) => (i ? 'L' : 'M') + x(p.t).toFixed(1) + ' ' + y(p.v).toFixed(1)).join('');
    const end = pts.at(-1), dot = p => svg('circle', {cx: x(p.t), cy: y(p.v), r: 4.5, class: 'pt'}), cross = svg('line', {y1: T, y2: H - B, class: 'cross', visibility: 'hidden'}), mark = svg('circle', {r: 6, class: 'pt', visibility: 'hidden'});
    const pic = svg('svg', {width: W, height: H, role: 'img', 'aria-label': `Total found, from ${bytes(pts[0].v)} on ${dates(t0)} to ${bytes(end.v)} on ${dates(t1)}. The list beside it has every scan.`}, grid,
      svg('path', {d: `${path}L${x(t1)} ${y(0)}L${x(t0)} ${y(0)}Z`, class: 'area'}), svg('path', {d: path, class: 'ln'}), pts.length < 25 ? pts.map(dot) : dot(end), svg('text', {x: x(t1) + 10, y: y(end.v) + 4, class: 'now'}, bytes(end.v)),
      svg('text', {x: L, y: H - 10}, fmt(t0)), svg('text', {x: W - R, y: H - 10, 'text-anchor': 'end'}, fmt(t1)), cross, mark);
    pic.addEventListener('pointermove', e => {
      const at = e.clientX - pic.getBoundingClientRect().left, p = pts.reduce((a, b) => Math.abs(x(b.t) - at) < Math.abs(x(a.t) - at) ? b : a);
      cross.setAttribute('x1', x(p.t)); cross.setAttribute('x2', x(p.t)); mark.setAttribute('cx', x(p.t)); mark.setAttribute('cy', y(p.v));
      for (const m of [cross, mark]) m.setAttribute('visibility', 'visible');
      pic.dataset.tip = when(p.t) + '\n' + bytes(p.v) + (p.moved ? '\nSearch folders changed' : '');
    });
    pic.addEventListener('pointerleave', () => { for (const m of [cross, mark]) m.setAttribute('visibility', 'hidden'); });
    box.replaceChildren(pic);
  };
  new ResizeObserver(draw).observe(box);
  return box;
}

function insightsPage() {
  const [main, foot, side, choose] = insight[tab](), single = !side;
  const top = [seg('Insight', TABS, tab, k => { tab = k; pickd = null; render(); }), choose];
  if (single) return h('.stage.one.tabbed', {}, h('.topline', {}, top), main);
  return stage(top, main, foot, panel(pickd && tab !== 'time' && h('button.back', {onclick: () => { pickd = null; render(); }}, icon('left'), 'Back'), side));
}

// ---------- search ----------
// Finds projects, packages and Docker things as well as items.
function found(q) {
  const hit = (...s) => s.some(x => x && x.toLowerCase().includes(q)), pk = new Map(), out = [];
  for (const i of items()) for (const p of i.packages || []) if (hit(p.name)) {
    if (!pk.has(p.name)) pk.set(p.name, []);
    pk.get(p.name).push({it: i, ...p});
  }
  const pro = S.scan.projects.filter(p => hit(p.name) && items().some(i => i.project === p.path)).map(p => ({name: p.name, note: [edited(p) && 'Edited ' + edited(p), p.path].filter(Boolean).join(', '), size: total(items().filter(i => i.project === p.path)), open: () => show2(p.path)}));
  const packs = [...pk].sort((a, b) => (b[0].toLowerCase() === q) - (a[0].toLowerCase() === q) || total(b[1]) - total(a[1])).slice(0, 30).map(([name, l]) => ({name, size: total(l), note: `In ${many(l.length, 'place')}: ` + l.slice(0, 6).map(x => (x.it.projectName || x.it.name) + (x.version ? ' (' + x.version + ')' : '')).join(', ') + (l.length > 6 ? ` and ${l.length - 6} more` : ''), open: () => l.length === 1 ? reach(l[0].it.id) : packBox(name, l)}));
  const d = running() ? docker : null, to = (t, k) => () => { dockTab = t; dockSel = k; go('docker'); };
  const dock = !d ? [] : [...d.containers.filter(c => hit(c.name, c.image, c.project)).map(c => ({name: c.name, size: c.total, note: 'Container' + (c.project ? ' of ' + c.project : ''), open: to('containers', c.id)})),
    ...d.images.filter(i => hit(...i.tags)).map(i => ({name: i.tags[0], size: i.size, note: 'Image', open: to('images', i.id)})), ...d.volumes.filter(v => hit(v.name)).map(v => ({name: v.name, size: v.size, note: 'Volume', open: to('volumes', 'v' + v.name)}))];
  for (const [title, l] of [['Projects', pro], ['Packages', packs], ['Docker', dock]]) if (l.length) out.push([title, l]);
  return out;
}
const hits = l => h('.box', {}, l.map(x => h('button.hit', {onclick: x.open}, h('span', {}, h('b', {}, x.name), h('small', {}, x.note)), h('span.num', {}, x.size > 0 ? bytes(x.size) : ''), icon('right'))));
function packBox(name, l) {
  show(h('h2', {}, name), h('p.soft', {}, many(l.length, 'place') + ', ' + bytes(total(l))), h('.scroll', {}, [...l].sort((a, b) => b.size - a.size).map(x => h('.ln', {}, h('span', {}, h('button.link', {onclick: () => { close(); reach(x.it.id); }}, x.it.projectName || x.it.name), h('small.soft', {}, ' ' + [x.version, x.it.name].filter(Boolean).join(', '))), h('b.num', {}, bytes(x.size))))), h('.end', {}, h('button.primary', {onclick: close}, 'Close')));
}
