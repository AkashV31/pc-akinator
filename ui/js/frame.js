'use strict';
// The sidebar, the bar with ticked items, and drawing the open page.

function go(v) { view = v; rows = ROWS; $('tip').hidden = true; render(); const p = $('page'); if (p) p.scrollTop = 0; }
const NAV = {map: 'Bubbles', insights: 'Insights', libraries: 'Libraries', docker: 'Docker', clean: 'Clean up', list: 'Search', history: 'History'};
const svgIcon = k => svg('svg', {viewBox: '0 0 24 24', 'aria-hidden': 'true'}, k === 'map' ? [svg('circle', {cx: 9, cy: 10, r: 6}), svg('circle', {cx: 18, cy: 16, r: 3.5}), svg('circle', {cx: 18.5, cy: 6, r: 2})]
  : svg('path', {d: {docker: 'M2 12h20c0 5-4 8-10 8S2 17 2 12zM5 8h4v4H5zM9 8h4v4H9zM13 8h4v4h-4zM9 4h4v4H9z', libraries: 'M12 3l8 4.500v9L12 21l-8-4.500v-9zM4 7.500l8 4.500 8-4.500M12 12v9', clean: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5', list: 'M10.500 4a6.500 6.500 0 1 0 0 13a6.500 6.500 0 0 0 0-13zM15.500 15.500L20 20', insights: 'M4 20V4M4 20h16M8 15l4-5 3 3 5-7', history: 'M4 12a8 8 0 1 0 3-6.200M4 4v4h4M12 8v4l3 2'}[k]}));
function drive(d) {
  const mine = i => !S.windows || i.path.toLowerCase().startsWith(d.path.toLowerCase()), gain = total(items().filter(i => chosen.has(i.id) && mine(i))), used = 1 - d.free / d.total;
  return h('.drive', {'data-tip': `${bytes(d.free)} free of ${bytes(d.total)}` + (gain ? `\n${bytes(d.free + gain)} free after clearing` : '')}, liquid(used, used - gain / d.total), h('span', {}, h('b', {}, bytes(d.free + gain)), h('br'), (gain ? 'free after' : 'free') + (S.windows ? ' on ' + d.path.slice(0, 2) : '')));
}
function side() {
  $('side').replaceChildren(h('img', {src: 'icon.svg', alt: 'PC Akinator'}),
    h('nav', {'aria-label': 'Pages'}, Object.entries(NAV).map(([k, v]) => h('button', {'data-k': 'n' + k, disabled: !S.scan, 'aria-current': k === view ? 'page' : 'false', onclick: () => { go(k); if (k === 'list') document.querySelector('main input[type=search]').focus(); }}, h('span.round', {}, svgIcon(k)), v))),
    ...(S.disks || []).slice(0, 3).map(drive),
    h('button.scan', {'data-k': 'scan', 'data-tip': S.scan ? 'Last scan ' + when(S.scan.time) : '', onclick: () => S.scanning ? api('stop', {}) : startScan()}, S.scanning ? 'Stop' : 'Scan'),
    h('button.where', {'data-k': 'folders', disabled: S.scanning, onclick: () => folderBox('')}, 'Folders'), h('button.where', {'data-k': 'colors', onclick: lookBox}, 'Colors'), S.watch && h('button.where', {'data-k': 'watch', onclick: () => watchBox()}, S.watch.on ? 'Watch: on' : 'Watch'), h('span.scanline' + (S.scanning ? '.busy' : ''), {id: 'scanline', role: 'status'}, S.scan && (S.scanning ? scanText() : dockerBusy ? 'Reading Docker' : '') || ''));
  fitSide();
}
// Makes the side as tight as the window's height needs, and no tighter.
const sideFits = new Map();
function fitSide() {
  const el = $('side'), key = [innerHeight, innerWidth > 760, (S.disks || []).length, S.windows, !!S.scanning, $('scanline')?.textContent.length > 0].join();
  const set = n => { el.className = [1, 2, 3, 4].filter(i => i <= n).map(i => 'fit' + i).join(' '); };
  if (!sideFits.has(key)) { let n = 0; for (set(0); n < 4 && el.scrollHeight > el.clientHeight; ) set(++n); sideFits.set(key, n); }
  set(sideFits.get(key));
}
addEventListener('resize', fitSide);
const scanText = () => S.scanning ? (progress ? `${progress.phase}, ${many(progress.found, 'item')}` : 'Starting') : S.scan ? 'Scanned ' + when(S.scan.time) : '';
function render() {
  // Redrawing replaces everything, so keep the scroll position and keyboard focus.
  const f = document.activeElement, k = f && f.dataset && f.dataset.k, sel = f && f.type === 'search' ? f.selectionStart : null;
  const title = () => document.querySelector('main h1')?.textContent, was = title(), keep = ['page', 'panel'].map(id => [id, $(id) ? $(id).scrollTop : 0]);
  const drawn = render.view; render.view = view;
  side();
  $('main').replaceChildren(S.scan ? pages[view]() : h('.stage.one', {}, S.scanning
    ? talk('Looking through your folders', h('', {id: 'first'}, 'The first scan can take a few minutes.' + (S.mac ? ' macOS may ask if PC Akinator can open some folders. If you say no, they are left out.' : '')))
    : talk('Find out what your projects downloaded', `The scan looks in ${(S.roots || []).join(', ')} and in the places AI tools and development apps use. It only reads. Nothing is removed until you choose it.`, h('button.primary', {onclick: startScan}, 'Scan now'))));
  for (const [id, y] of keep) if ($(id) && (id === 'page' || was === title() || was && view === 'clean' && drawn === 'clean')) $(id).scrollTop = y;
  refocus = null;
  if (k) { const el = [...document.querySelectorAll('[data-k]')].find(e => e.dataset.k === k); if (el) { el.focus({preventScroll: true}); if (sel != null) el.setSelectionRange(sel, sel); } else if (f.matches('.bub')) refocus = k; }
  bar();
}
function quickPick() {
  return items().filter(i => i.safety === 'easy' && (i.category === 'cache' || ['envs', 'node', 'build'].includes(i.category) && isOld(projectOf(i.project))));
}
function bar() {
  const l = items().filter(i => chosen.has(i.id)), b = $('bar');
  b.hidden = !l.length;
  if (l.length) b.replaceChildren(h('span', {}, h('b', {}, bytes(total(l))), ' selected in ' + many(l.length, 'item')), h('button.quiet', {onclick: () => { chosen.clear(); render(); }}, 'Clear'), h('button.primary', {disabled: S.scanning, onclick: () => confirmRemove(l)}, 'Remove…'));
}
