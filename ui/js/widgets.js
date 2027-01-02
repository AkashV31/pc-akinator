'use strict';
// Pieces that several pages use.

const byCat = l => Object.keys(CATS).map(c => [c, total(l.filter(i => i.category === c))]).filter(x => x[1]);
const thin = (n, max) => { const i = h('i'); i.style.width = Math.max(1, 100 * n / (max || 1)) + '%'; return h('.thin', {}, i); };

const ICON = {left: 'M14.500 6l-6 6 6 6', right: 'M9.500 6l6 6-6 6', folder: 'M3 7.500a2 2 0 0 1 2-2h4l2 2.500h8a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z'};
const icon = k => svg('svg', {viewBox: '0 0 24 24', class: 'icon', 'aria-hidden': 'true'}, svg('path', {d: ICON[k]}));
const pct = n => n > 0 && n < .01 ? 'under 1%' : Math.round(n * 100) + '%';
// The numbers as a picture: a ring of parts [tone, name, size] around the total.
function card(size, word, parts, more) {
  parts = parts.filter(p => p[2] > 0); if (parts.length > 4) parts.sort((a, b) => b[2] - a[2]);
  const all = parts.reduce((s, p) => s + p[2], 0) || 1, R = 46, round = 2 * Math.PI * R, gap = parts.length > 1 ? 3 : 0;
  const lens = parts.map(p => Math.max(4, round * p[2] / all)), fit = round / lens.reduce((s, x) => s + x, 0);
  let at = 0;
  const arcs = parts.map((p, i) => { const len = lens[i] * fit, a = svg('circle', {cx: 60, cy: 60, r: R, class: 'arc ' + p[0], 'stroke-dasharray': `${Math.max(1, len - gap)} ${round}`, 'stroke-dashoffset': -at, 'data-tip': `${p[1]}: ${bytes(p[2])}, ${pct(p[2] / all)}`}); at += len; return a; });
  const [n, unit] = bytes(size).split('\u00a0');
  return h('.card', {}, h('.ringrow', {}, h('.ring', {}, svg('svg', {viewBox: '0 0 120 120', 'aria-hidden': 'true'}, arcs), h('h1', {'aria-label': bytes(size) + ' ' + word}, h('span.big', {}, n), h('span', {}, unit + ' ' + word))),
    h('.key', {}, parts.slice(0, parts.length > 4 ? 3 : 4).map(p => h('', {}, h('i.dot.' + p[0]), h('span', {}, h('b.num', {}, bytes(p[2])), h('small', {}, p[1])))), parts.length > 4 && h('small', {}, `and ${parts.length - 3} smaller types`))), more);
}
// How the found storage compares with the whole drive.
function driveStrip(found) {
  const d = (S.disks || [])[0];
  if (!d) return null;
  if (S.windows) found = total(items().filter(i => i.path.toLowerCase().startsWith(d.path.toLowerCase())));
  const used = d.total - d.free, mine = Math.min(found, used), bit = (c, n, name) => { const i = h('i.' + c, {'data-tip': name + ': ' + bytes(n)}); i.style.flexGrow = n / d.total; return i; };
  return h('.strip', {}, h('.stripbar', {}, bit('mine', mine, 'Found by PC Akinator'), bit('other', used - mine, 'Everything else'), bit('free', d.free, 'Free')),
    h('small', {}, `${pct(mine / d.total)} of ${S.windows ? 'drive ' + d.path.slice(0, 2) : 'your drive'}. ${bytes(d.free)} of ${bytes(d.total)} free`));
}

// One line per item. The rest is shown when it is opened.
function row(it, opt = {}) {
  const on = open.has(it.id), app = it.category === 'apps';
  const users = (it.usedBy || []).map(p => projectOf(p)?.name).filter(Boolean);
  const name = opt.inProject && app ? it.app + ': ' + (it.group || '').toLowerCase() : it.name;
  const sub = [];
  if (!opt.inApp && !(opt.inProject && app)) sub.push(app ? it.app : it.source);
  if (!opt.inProject && it.projectName && it.projectName !== it.name) sub.push(it.projectName);
  if (users.length) sub.push('used by ' + users.join(', '));
  else if (it.category === 'models' && !it.project) sub.push('no project mentions it');
  if (opt.inApp && app && it.name === it.group && !on) sub.push(it.restore);
  const max = it.parts.length ? it.parts[0].size : 0;
  return h('.item' + (on ? '.on' : ''), {}, h('.line', {},
      it.safety === 'info' ? h('span') : h('input', {type: 'checkbox', 'data-k': 'c' + it.id, checked: chosen.has(it.id), 'aria-label': 'Select ' + name, onchange: e => { e.target.checked ? chosen.add(it.id) : chosen.delete(it.id); bar(); }}),
      h('button.open', {'data-k': 'o' + it.id, 'aria-expanded': String(on), onclick: () => toggle(it.id)}, logo(appLogo(it.app), 28) || h('span.nologo'), h('span', {}, h('b', {}, name), sub.length > 0 && h('small', {}, sub.join(' · ')))),
      it.safety === 'careful' ? h('span.tag.warn', {}, 'Check first') : it.safety === 'info' ? h('span.tag', {}, 'View only') : h('span'),
      h('span.num', {}, opt.delta ? '+' + bytes(opt.delta) : bytes(it.size)), h('span.chev', {}, icon('right'))),
    on && h('.more', {},
      it.restore && h('p', {}, it.category === 'node' && it.safety === 'easy' ? ['Get it back with ', h('code', {}, it.restore)] : it.restore),
      it.command && h('p', {}, 'Command: ', h('code', {}, it.command)),
      it.parts.length > 0 && h('.bars', {}, it.parts.map(p => h('', {}, h('span', {title: p.name}, p.name), thin(p.size, max), h('span.num', {}, bytes(p.size))))),
      pathLink(it.path, {id: it.id}), h('p.soft', {}, 'Added ' + ago(it.added))));
}
// Long lists start short, because drawing hundreds of rows takes a while.
const ROWS = 120;
let rows = ROWS;
const more = n => n > rows && h('button.more-rows', {'data-k': 'more', onclick: () => { rows += 400; render(); }}, `Show more (${n - rows})`);
function toggle(k) { open.has(k) ? open.delete(k) : open.add(k); render(); }

const panel = (...kids) => h('aside.panel', {id: 'panel', 'aria-label': 'Details'}, kids);
function listed(l, pick, note, most = 100) {
  const max = Math.max(...l.map(n => n.size));
  const share = n => { const i = h('i.dot.' + (n.tone || n.cat)); i.style.width = Math.max(1.5, 100 * n.size / max) + '%'; return h('span.share', {}, i); };
  return h('ul.names' + (l.some(n => n.logo) ? '.logos' : ''), {}, l.slice(0, most).map(n => h('li', {}, h('button', {'data-k': 'l' + n.k, 'aria-current': n.sel ? 'true' : null, onclick: () => pick(n)}, logo(n.logo) || h('i.dot.' + (n.tone || n.cat)), h('span', {}, h('b', {}, n.name), note && note(n) && h('small', {}, note(n))), h('span.num', {}, bytes(n.size)), l.length > 1 && share(n)))));
}
const show2 = path => { map.by = 'project'; map.path = ['pro:' + path]; map.sel = null; go('map'); };
function itemPanel(it) {
  const users = it.usedBy.map(projectOf).filter(Boolean), p = it.project && projectOf(it.project), here = map.by === 'project' && view === 'map' ? [] : p ? [p] : users;
  return [it.safety !== 'info' ? h('button.wide' + (chosen.has(it.id) ? '.on' : '.primary'), {'data-k': 'tick', onclick: () => tick(it)}, chosen.has(it.id) ? '✓ Ticked for removal' : 'Tick for removal') : h('p.soft', {}, 'View only. Deleting this by hand could break an app.'),
    it.safety === 'careful' && h('.note', {}, 'Check first. You may not be able to get this back.'),
    it.restore && h('p', {}, it.category === 'node' && it.safety === 'easy' ? 'Get it back with ' + it.restore : it.restore), it.command && h('p', {}, 'Command: ', h('code', {}, it.command)),
    it.shared > 2 ** 20 && h('p.soft', {}, `Shares ${bytes(it.shared)} more with something older, such as a download cache. Removing this frees ${it.size > 2 ** 20 ? 'only ' + bytes(it.size) : 'almost nothing'}.`),
    isEnv(it) && h('button.wide', {onclick: () => openLibs(it.id)}, 'Libraries and updates'),
    here.length > 0 && h('.chips', {}, h('span.soft', {}, p ? 'Project' : 'Used by'), here.map(x => h('button.chip', {onclick: () => show2(x.path)}, x.name))),
    it.category === 'models' && !p && !users.length && h('p.soft', {}, 'No project here mentions it.')];
}
// A path with a button that opens it in File Explorer, Finder or the file manager.
const opener = () => S.windows ? 'Open in Explorer' : S.mac ? 'Open in Finder' : 'Open in file manager';
const pathLink = (path, what) => h('.place', {}, h('.path', {}, path), h('button', {'data-k': 'path' + path, onclick: () => api('reveal', what).catch(e => alertBox('Could not open the folder', e.message))}, icon('folder'), opener()));
const place = (id, rel, path, added) => [pathLink(path, {id, rel}), added && h('p.soft', {}, 'Added ' + ago(added))];
function tick(it) { chosen.has(it.id) ? chosen.delete(it.id) : chosen.add(it.id); render(); }

function sharedBy(path) {
  const l = items().filter(i => !i.project && i.usedBy.includes(path)), c = docker ? docker.containers.filter(x => x.folder === path) : [];
  return [l.length > 0 && [h('p.soft', {}, 'Shared models its code mentions'), listed(l.map(i => leaf(i)), n => reach(n.k))],
    c.length > 0 && [h('p.soft', {}, 'Its Docker containers'), listed(c.map(x => ({k: x.id, name: x.name, logo: imageLogo(x.image), size: x.total, cat: x.state === 'running' ? 'live' : 'stopped'})), n => { dockTab = 'containers'; dockSel = n.k; go('docker'); })]];
}
function dockCard(d) {
  const own = d.containers.reduce((s, c) => s + c.own, 0), vol = total(d.volumes.filter(v => v.size > 0));
  return card(d.total, 'in use', [['models', 'Images', d.total - own - vol - d.cache], ['node', 'Volumes', vol], ['envs', 'Container files', own], ['cache', 'Build cache', d.cache]]);
}
function boxPanel(c) {
  const im = docker.images.find(i => i.id === c.imageId), n = (k, name, size) => size > 0 && h('div', {}, h('span', {}, name), thin(size, c.total), h('span.num', {}, bytes(size)));
  return [h('p', {}, h('span.tag', {}, c.state === 'running' ? 'Running' : 'Stopped'), ' ', c.image), h('.bars', {}, n('i', 'Image', c.imgSize), n('v', 'Volumes', c.volSize), n('o', 'Own files', c.own)),
    c.project ? h('.chips', {}, h('span.soft', {}, 'Project'), projectOf(c.folder) ? h('button.chip', {onclick: () => show2(c.folder)}, c.project) : h('b', {}, c.project)) : h('p', {}, 'Not linked to a project on this computer.'),
    c.how && h('p.soft', {}, c.how), c.folder && pathLink(c.folder, {folder: c.folder}),
    im && im.usedBy.length > 1 && h('p.soft', {}, `${many(im.usedBy.length, 'container')} share this image, so deleting one does not free it.`), h('button.danger.wide', {onclick: () => deleteContainer(c)}, 'Delete…')];
}
