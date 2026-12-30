'use strict';
// Search results other than items: projects, packages and Docker.

// Finds projects, packages and Docker things as well as items.
function found(q) {
  const hit = (...s) => s.some(x => x && x.toLowerCase().includes(q)), pk = new Map(), out = [];
  for (const i of items()) for (const p of i.packages || []) if (hit(p.name)) {
    if (!pk.has(p.name)) pk.set(p.name, []);
    pk.get(p.name).push({it: i, ...p});
  }
  const pro = S.scan.projects.filter(p => hit(p.name) && items().some(i => i.project === p.path)).map(p => ({name: p.name, note: [edited(p) && 'Edited ' + edited(p), p.path].filter(Boolean).join(', '), size: total(items().filter(i => i.project === p.path)), open: () => show2(p.path)}));
  const packs = [...pk].sort((a, b) => (b[0].toLowerCase() === q) - (a[0].toLowerCase() === q) || total(b[1]) - total(a[1])).slice(0, 30).map(([name, l]) => ({name, size: total(l), note: `In ${many(l.length, 'place')}: ` + l.slice(0, 6).map(x => (x.it.projectName || x.it.name) + (x.version ? ' (' + x.version + ')' : '')).join(', ') + (l.length > 6 ? ` and ${l.length - 6} more` : ''), open: () => l.length === 1 ? openLibs(l[0].it.id, l[0].name) : packBox(name, l)}));
  const d = running() ? docker : null, to = (t, k) => () => { dockTab = t; dockSel = k; go('docker'); };
  const dock = !d ? [] : [...d.containers.filter(c => hit(c.name, c.image, c.project)).map(c => ({name: c.name, size: c.total, note: 'Container' + (c.project ? ' of ' + c.project : ''), open: to('containers', c.id)})),
    ...d.images.filter(i => hit(...i.tags)).map(i => ({name: i.tags[0], size: i.size, note: 'Image', open: to('images', i.id)})), ...d.volumes.filter(v => hit(v.name)).map(v => ({name: v.name, size: v.size, note: 'Volume', open: to('volumes', 'v' + v.name)}))];
  for (const [title, l] of [['Projects', pro], ['Packages', packs], ['Docker', dock]]) if (l.length) out.push([title, l]);
  return out;
}
const hits = l => h('.box', {}, l.map(x => h('button.hit', {onclick: x.open}, h('span', {}, h('b', {}, x.name), h('small', {}, x.note)), h('span.num', {}, x.size > 0 ? bytes(x.size) : ''), icon('right'))));
function packBox(name, l) {
  show(h('h2', {}, name), h('p.soft', {}, many(l.length, 'place') + ', ' + bytes(total(l))), h('.scroll', {}, [...l].sort((a, b) => b.size - a.size).map(x => h('.ln', {}, h('span', {}, h('button.link', {onclick: () => { close(); openLibs(x.it.id, x.name); }}, x.it.projectName || x.it.name), h('small.soft', {}, ' ' + [x.version, x.it.name].filter(Boolean).join(', '))), h('b.num', {}, bytes(x.size))))), h('.end', {}, h('button.primary', {onclick: close}, 'Close')));
}
