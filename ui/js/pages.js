'use strict';
// The pages: bubbles, Docker, clean up, search and history.

const legend = l => h('.legend', {}, l.map(([t, n]) => h('span', {}, h('i.dot.' + t), n)));
const seg = (label, opts, cur, set) => h('.switch', {role: 'group', 'aria-label': label}, Object.entries(opts).map(([k, v]) => h('button', {'data-k': 's' + k, 'aria-pressed': String(k === cur), onclick: () => set(k)}, v)));
const stage = (top, main, foot, side) => h('.stage', {}, h('.canvas', {}, h('.topline', {}, top), main, foot), side);
const talk = (title, text, ...more) => h('.talk', {}, h('h2', {}, title), text && h('p', {}, text), more);

const pages = {
  insights: insightsPage,
  libraries: librariesPage,
  map() {
    const t = trail(), cur = t.at(-1), sel = map.sel && cur.kids.find(n => n.k === map.sel), shown = sel || cur, root = t.length === 1;
    const jump = i => { map.path = map.path.slice(0, i); map.sel = null; render(); };
    const pick = n => {
      if (n.app === 'Docker' && running() || n.dock) return go('docker');
      if (opens(n)) { map.path.push(n.k); map.sel = null; } else map.sel = map.sel === n.k ? null : n.k;
      render();
    };
    const crumbs = h('.crumbs', {'aria-label': 'Open bubbles'}, t.map((n, i) => i < t.length - 1 ? h('button', {onclick: () => jump(i)}, n.name) : h('b', {}, n.name)));
    const main = cur.busy ? talk('Looking inside', 'Measuring the folders in ' + cur.name + '.') : cur.error ? talk('This can\'t be opened', cur.error) : cur.kids.length ? bubbles(cur.kids, {key: map.by + map.path.join('>'), pick, selected: n => n.k === map.sel, ticked: n => n.it && chosen.has(n.it.id)}) : talk('Empty', map.by === 'project' ? 'No project downloads were found. Add the folder that holds your projects, then scan again.' : 'There is nothing in here.');
    const it = shown.it, f = shown.from, d = root && !sel && (S.disks || []).length;
    return stage([crumbs, seg('Group bubbles by', {app: 'Apps', project: 'Projects', type: 'Types', time: 'When added'}, map.by, k => { map.by = k; map.path = []; map.sel = null; render(); }), root && alertLine()], main,
      legend(root && map.by === 'app' ? [['ai', 'AI agents and models'], ['dev', 'Development apps and languages']] : f ? [[shown.cat === 'none' ? cur.cat : shown.cat, 'Folder'], ['none', 'File']] : byCat(items()).map(([c]) => [c, CATS[c]])),
      panel(!root && h('button.back', {onclick: () => sel ? (map.sel = null, render()) : jump(t.length - 2)}, icon('left'), 'Back'),
        root && !sel ? card(cur.size, 'found', map.by === 'app' ? [['ai', 'AI agents and models', total(cur.kids.filter(n => n.tone === 'ai'))], ['dev', 'Development apps', cur.size - total(cur.kids.filter(n => n.tone === 'ai'))]] : byCat(map.by === 'project' ? items().filter(i => i.project) : items()).map(([c, n]) => [c, CATS[c], n]), driveStrip(cur.size))
          : h('.title', {}, logo(shown.logo, 36), h('', {}, h('h1', {}, shown.name), h('p.soft', {}, bytes(shown.size) + (shown.kids && shown.kids.length ? ' in ' + many(shown.kids.length, 'bubble') : '')))),
        it && itemPanel(it),
        shown.project && [projectOf(shown.project) && edited(projectOf(shown.project)) && h('p', {}, 'Last edited ' + edited(projectOf(shown.project))), sharedBy(shown.project), pathLink(shown.project, {folder: shown.project})],
        shown.app === 'Docker' && !running() && h('button.wide', {onclick: () => go('docker')}, 'Show containers'),
        !sel && cur.kids.length > 0 && listed(cur.kids, pick, n => n.it && n.it.projectName && !n.name.includes(n.it.projectName) && map.by !== 'project' ? n.it.projectName : ''),
        f && place(f.id, shown.rel, f.path + (shown.rel ? S.sep + shown.rel : ''), it && it.added)));
  },

  docker() {
    const again = h('button', {disabled: dockerBusy, onclick: () => refreshDocker()}, dockerBusy ? 'Checking…' : 'Check again');
    const files = items().some(i => i.app === 'Docker') && h('button', {onclick: () => { map.by = 'app'; map.path = ['app:Docker']; map.sel = null; go('map'); }}, 'Docker\'s files on disk');
    if (!running() && dockerBusy) return h('.stage.one', {}, talk('Reading Docker', 'Adding up the sizes can take a few minutes. You can use the other pages meanwhile.', files && h('.row', {}, files)));
    if (!running()) return h('.stage.one', {}, talk(docker && docker.error ? 'Docker could not be read' : 'Docker is asleep', docker && docker.error || 'Start Docker Desktop and wait until it is ready. Then check again to see your containers as bubbles.', h('.row', {}, again, files)));
    const d = docker, box = c => ({k: c.id, name: c.name, logo: imageLogo(c.image), size: c.total, cat: c.state === 'running' ? 'live' : 'stopped', box: c, tip: c.state === 'running' ? 'Running' : 'Stopped'});
    const img = i => ({k: i.id, name: i.tags[0] || 'Untagged image', logo: imageLogo(i.tags[0]), size: i.size, cat: i.usedBy.length ? 'used' : 'idle', img: i}), vol = v => ({k: 'v' + v.name, name: v.name, size: v.size, cat: v.usedBy.length ? 'used' : 'idle', vol: v});
    let nodes, flat, keys, note;
    if (dockTab === 'containers') {
      flat = d.containers.map(box); keys = [['live', 'Running'], ['stopped', 'Stopped']];
      nodes = by(flat, n => n.box.project || '').map(([p, l]) => ({k: 'p' + p, name: p || 'No project found', size: total(l), nest: [...l].sort((a, b) => b.size - a.size).slice(0, 30), all: l, tone: 'pro', project: p, folder: l[0].box.folder}));
      note = n => n.box.project ? 'Project: ' + n.box.project : 'No project found';
    } else if (dockTab === 'images') { nodes = flat = d.images.map(img); note = n => n.img.projects.length ? 'Project: ' + n.img.projects.join(', ') : ''; }
    else if (dockTab === 'volumes') { nodes = flat = d.volumes.map(vol); note = n => n.vol.projects.length ? 'Project: ' + n.vol.projects.join(', ') : ''; }
    else { nodes = flat = d.cache > 0 ? [{k: 'cache', name: 'Build cache', size: d.cache, cat: 'idle', cache: true}] : []; }
    keys ||= [['used', 'Used by a container'], ['idle', 'Not used']];
    const sel = dockSel && [...nodes, ...flat].find(n => n.k === dockSel), pick = n => { dockSel = dockSel === n.k ? null : n.k; render(); };
    const used = (l, what) => h('p', {}, l.length ? `Used by ${l.join(', ')}. Delete ${l.length > 1 ? 'those containers' : 'that container'} first.` : `No container uses this ${what}.`);
    const del = (jobs, off) => h('button.danger.wide', {disabled: off, onclick: () => dockerDelete(jobs)}, 'Delete…');
    return stage([h('.crumbs', {}, h('button', {onclick: () => { map.by = 'app'; map.path = []; map.sel = null; go('map'); }}, 'All apps'), h('b', {}, 'Docker')), seg('Show', {containers: 'Containers', images: 'Images', volumes: 'Volumes', cache: 'Build cache'}, dockTab, k => { dockTab = k; dockSel = null; render(); })],
      nodes.some(n => n.size > 0) ? bubbles(few2([...nodes].sort((a, b) => b.size - a.size), dockSel), {key: 'docker' + dockTab, pick, selected: n => n.k === dockSel}) : talk('Nothing here', 'Docker has none on this computer.'), legend(keys),
      panel(sel && h('button.back', {onclick: () => { dockSel = null; render(); }}, icon('left'), 'Back'),
        !sel && dockCard(d), h('.title', {}, sel && logo(sel.logo, 36), h('', {}, sel && h('h1', {}, sel.name), h('p.soft', {}, sel ? bytes(sel.size) : {containers: 'Containers, largest first. The outer bubble is the project.', images: 'Images are what containers start from. They can be downloaded or built again.', volumes: 'Volumes hold databases and other saved data.', cache: 'Saved build steps'}[dockTab]))),
        !sel ? [listed([...flat].sort((a, b) => b.size - a.size), pick, note, 500), (S.windows || S.mac) && h('p.soft', {}, 'Docker keeps all this in one disk file, which may not shrink right away after you delete.'), h('.row', {}, again, files)]
          : sel.box ? boxPanel(sel.box) : sel.nest ? [listed(sel.all, pick, null, 500), sel.nest[0].box.how && h('p.soft', {}, sel.nest[0].box.how), projectOf(sel.folder) && h('button.wide', {onclick: () => show2(sel.folder)}, 'Open this project')]
          : sel.img ? [used(sel.img.usedBy, 'image'), sel.img.shared > 0 && h('p.soft', {}, bytes(sel.img.shared) + ' is shared with other images'), del([imageJob(sel.img)], sel.img.usedBy.length > 0)]
          : sel.vol ? [h('.note', {}, 'There is no other copy of what is in a volume.'), used(sel.vol.usedBy, 'volume'), del([volumeJob(sel.vol)], sel.vol.usedBy.length > 0)]
          : [h('p', {}, 'Makes the next build faster. It fills up again as you build.'), del([{kind: 'cache', id: '', name: 'Build cache', size: d.cacheFree, on: true}], !d.cacheFree)]));
  },

  clean() {
    const can = items().filter(i => i.safety !== 'info'), ticked = can.filter(i => chosen.has(i.id)), easy = quickPick();
    const big = [...can].sort((a, b) => b.size - a.size).slice(0, 60), nodes = big.map(i => ({...leaf(i, plain(i.name) ? i.app : i.projectName && i.projectName !== i.name ? i.projectName + ' ' + i.name : i.name), tone: i.safety === 'easy' ? 'easy' : 'care', tip: i.app}));
    const others = ticked.filter(i => !big.includes(i)).map(i => ({...leaf(i), tone: 'go', sel: true})), where = n => [n.sel && '✓ Ticked', n.it.app].filter(Boolean).join(', ');
    return stage([h('.crumbs', {}, h('b', {}, 'Click bubbles to tick them'))],
      nodes.length ? bubbles(nodes, {key: 'clean', ticked: n => chosen.has(n.it.id), pick: n => tick(n.it)}) : talk('Nothing to clear', 'Everything found is needed by an app.'),
      legend([['easy', 'Easy to get back'], ['care', 'Check first, may be impossible to get back'], ['go', 'Ticked']]),
      panel(h('.title', {}, h('h1', {}, ticked.length ? bytes(total(ticked)) + ' ticked' : 'Nothing ticked yet'), h('p.soft', {}, 'Nothing is removed until you confirm.')),
        easy.length > 0 && !easy.every(i => chosen.has(i.id)) && h('button.wide', {onclick: () => { easy.forEach(i => chosen.add(i.id)); render(); }}, 'Tick what is safe: ' + bytes(total(easy))),
        h('p', {}, 'Safe ones are download caches, and packages in projects you have not edited for 60 days.'),
        others.length > 0 && [listed(others, n => tick(n.it), where, 500), h('h2.group', {}, 'Largest')],
        nodes.length > 0 && listed(nodes.map(n => ({...n, sel: chosen.has(n.it.id), tone: chosen.has(n.it.id) ? 'go' : n.tone})), n => tick(n.it), where),
        can.length > big.length && h('p.soft', {}, `These are the ${big.length} largest. Search has all ${can.length}.`)));
  },

  list() {
    const q = query.toLowerCase();
    let l = items().filter(i => (!cat || i.category === cat) && (!easyOnly || i.safety === 'easy') && (!q || [i.name, i.path, i.source, i.app, i.projectName].join(' ').toLowerCase().includes(q)));
    if (sort === 'new') l = [...l].sort((a, b) => new Date(b.added) - new Date(a.added));
    const also = q.length > 1 ? found(q) : [];
    return h('.page', {id: 'page'}, h('.title', {}, h('h1', {}, q ? 'Search' : 'Everything as a list'), h('p.soft', {}, l.length || !also.length ? many(l.length, 'item') + ', ' + bytes(total(l)) : 'No separate items, but it was found here:')),
      h('.tools', {}, h('input', {type: 'search', 'data-k': 'q', 'aria-label': 'Search', placeholder: 'Search projects, packages, models, containers and folders', value: query, oninput: e => { query = e.target.value; rows = ROWS; soon(); }}),
        h('select', {'aria-label': 'Type', onchange: e => { cat = e.target.value; render(); }}, h('option', {value: ''}, 'All types'), Object.entries(CATS).map(([k, v]) => h('option', {value: k, selected: k === cat}, v))),
        h('select', {'aria-label': 'Order', onchange: e => { sort = e.target.value; render(); }}, h('option', {value: 'size'}, 'Largest first'), h('option', {value: 'new', selected: sort === 'new'}, 'Newest first')),
        h('label', {}, h('input', {type: 'checkbox', checked: easyOnly, onchange: e => { easyOnly = e.target.checked; render(); }}), 'Easy to get back')),
      also.map(([t, x]) => [h('h2.group', {}, t), hits(x)]), also.length > 0 && l.length > 0 && h('h2.group', {}, 'Items'),
      (l.length > 0 || !also.length) && h('.box', {}, l.length ? [l.slice(0, rows).map(i => row(i)), more(l.length)] : talk('Nothing matches', 'Try a shorter word or another type.')));
  },
  history() {
    const l = S.removals || [];
    if (!l.length) return h('.stage.one', {}, talk('Nothing removed yet', 'Everything you remove is listed here, with how to get it back.'));
    return h('.page', {id: 'page'}, h('.title', {}, h('h1', {}, bytes(total(l)) + ' removed so far'), h('p.soft', {}, 'Each entry says how to get it back, where that is possible.')),
      h('.box', {}, l.map(r => h('.past', {}, h('', {}, h('b', {}, r.name), h('small', {}, [r.source, r.project].filter(Boolean).join(' · ')), h('small', {}, r.restore)),
        h('small', {}, when(r.time), h('br'), r.mode === 'trash' ? (S.windows ? 'In the Recycle Bin' : 'In the Trash') : 'Deleted'), h('span.num', {}, bytes(r.size)), r.packages.length > 0 ? h('button', {onclick: () => packages(r)}, 'Packages') : h('span')))));
  },
};
