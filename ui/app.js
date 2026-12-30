'use strict';
const token = location.hash.slice(1) || sessionStorage.getItem('t') || '';
sessionStorage.setItem('t', token);
history.replaceState(null, '', '/');

const $ = id => document.getElementById(id);
const CATS = {models:'AI models and data', envs:'Python environments', node:'Node packages', cache:'Download caches', build:'Build output', apps:'AI agents and apps', system:'Docker, Linux and global tools'};
let S = {}, view = 'map', open = new Set(), chosen = new Set(), query = '', cat = '', sort = 'size', easyOnly = false, docker = null, dockerBusy = false, progress = null;
const map = {by: 'app', path: [], sel: null}; // which bubbles are open, outermost first
let dockTab = 'containers', dockSel = null, inside = new Map(); // inside: folder contents read so far

// h builds elements. Text always goes in as text, never as HTML, because
// folder and package names come from the disk.
function h(tag, props, ...kids) {
  const [name, ...cls] = tag.split('.');
  const el = document.createElement(name || 'div');
  if (cls.length) el.className = cls.join(' ');
  for (const [k, v] of Object.entries(props || {})) {
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'width') el.style.flex = v + ' 0 0';
    else if (k in el) el[k] = v;
    else if (v !== false && v != null) el.setAttribute(k, v);
  }
  el.append(...kids.flat(9).filter(k => k != null && k !== false && k !== '' && k !== 0));
  return el;
}
const bytes = n => { let u = 0; while (n >= 1000 && u < 4) { n /= 1024; u++; } return (u && n < 10 ? n.toFixed(1) : Math.round(n)) + '\u00a0' + ['B', 'KB', 'MB', 'GB', 'TB'][u]; };
const total = a => a.reduce((s, x) => s + x.size, 0);
const many = (n, one, more) => n + ' ' + (n === 1 ? one : more || one + 's');
function ago(t) {
  const d = (Date.now() - new Date(t)) / 864e5;
  if (!(d < 20000)) return '';
  if (d < 1) return 'today'; if (d < 2) return 'yesterday'; if (d < 45) return Math.round(d) + ' days ago';
  if (d < 550) return Math.round(d / 30.4) + ' months ago';
  return Math.round(d / 365) + ' years ago';
}
async function api(path, data) {
  const r = await fetch('/api/' + path, {method: data ? 'POST' : 'GET', headers: {'X-Token': token}, body: data && JSON.stringify(data)});
  const out = await r.json().catch(() => ({error: 'The app did not answer. Close this window and open PC Akinator again.'}));
  if (!r.ok) throw new Error(out.error || 'Something went wrong');
  return out;
}

const items = () => S.scan ? S.scan.items : [];
const projectOf = path => S.scan.projects.find(p => p.path === path);
const linuxDocker = () => docker && docker.running && !items().some(i => i.app === 'Docker' && i.category === 'system') ? docker.total : 0;

// ---------- colours ----------
const LOOKS = {berry: ['Berry', '#8338ad', '#0a7f93', '#fbbd1d', '#e893f2'], ocean: ['Ocean', '#1f63d0', '#0b8577', '#c3d64a', '#e5a8ee'], sunset: ['Sunset', '#c2326e', '#f0a52b', '#4346b4', '#55d6ae'], forest: ['Forest', '#2a7a4c', '#e0a526', '#55b4f2', '#f28abf']};
const night = matchMedia('(prefers-color-scheme:dark)');
function paint() {
  const r = document.documentElement, mode = S.mode || 'auto';
  r.dataset.palette = LOOKS[S.palette] ? S.palette : 'berry';
  r.toggleAttribute('data-dark', mode === 'dark' || mode === 'auto' && night.matches);
}
night.addEventListener('change', paint);
paint();
function lookBox() {
  const set = (k, v) => { S[k] = v; paint(); lookBox(); api('look', {[k]: v}).catch(() => {}); };
  show(h('h2', {}, 'Colors'), h('.looks', {role: 'group', 'aria-label': 'Palette'}, Object.entries(LOOKS).map(([k, [name, ...c]]) => h('button.look', {'data-k': 'look' + k, 'aria-pressed': String(document.documentElement.dataset.palette === k), onclick: () => set('palette', k)}, h('span', {}, c.map(x => { const i = h('i'); i.style.background = x; return i; })), name))),
    seg('Brightness', {auto: 'Same as computer', light: 'Light', dark: 'Dark'}, S.mode || 'auto', k => set('mode', k)),
    h('.end', {}, h('button.primary', {onclick: close}, 'Done')));
}

async function load() {
  S = await api('state');
  paint();
  inside = new Map(); compared = new Map();
  docker = S.scan && S.scan.docker;
  chosen = new Set([...chosen].filter(id => items().some(i => i.id === id)));
  render();
  if (S.scanning) watch();
}

// ---------- pieces ----------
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
      h('button.open', {'data-k': 'o' + it.id, 'aria-expanded': String(on), onclick: () => toggle(it.id)}, h('b', {}, name), sub.length > 0 && h('small', {}, sub.join(' · '))),
      it.safety === 'careful' ? h('span.tag.warn', {}, 'Check first') : it.safety === 'info' ? h('span.tag', {}, 'View only') : h('span'),
      h('span.num', {}, opt.delta ? '+' + bytes(opt.delta) : bytes(it.size)), h('span.chev', {}, icon('right'))),
    on && h('.more', {},
      it.restore && h('p', {}, it.category === 'node' && it.safety === 'easy' ? ['Get it back with ', h('code', {}, it.restore)] : it.restore),
      it.command && h('p', {}, 'Command: ', h('code', {}, it.command)),
      it.parts.length > 0 && h('.bars', {}, it.parts.map(p => h('', {}, h('span', {title: p.name}, p.name), thin(p.size, max), h('span.num', {}, bytes(p.size))))),
      pathLink(it.path, {id: it.id}), h('p.soft', {}, 'Added ' + ago(it.added))));
}
function toggle(k) { open.has(k) ? open.delete(k) : open.add(k); render(); }

// ---------- data ----------
const edited = p => new Date(p.lastActive).getFullYear() > 1980 ? ago(p.lastActive) : '';
const isOld = p => p && edited(p) && Date.now() - new Date(p.lastActive) > 60 * 864e5;
const when = t => new Date(t).toLocaleString([], {dateStyle: 'medium', timeStyle: 'short'});
const running = () => docker && docker.running;
const lead = l => byCat(l).sort((a, b) => b[1] - a[1])[0]?.[0] || 'system';
const by = (l, f) => { const g = new Map(); for (const i of l) { const k = f(i); g.has(k) ? g.get(k).push(i) : g.set(k, [i]); } return [...g]; };

// A bubble is {k, name, size, cat, kids}. An item's bubble has `it`, and a
// folder's bubble has `from` and `rel`; their contents are read when opened.
const node = (k, name, kids, more) => ({k, name, kids: few(kids.sort((a, b) => b.size - a.size), k), size: total(kids), ...more});
// Keeps a view readable: bubbles too small to see go into one that can be opened.
function few(l, k) {
  const sum = total(l), keep = l.filter((n, i) => i < 34 && n.size > sum * .0035), rest = l.slice(keep.length);
  return rest.length < 3 ? l : [...keep, {k: k + '…', name: many(rest.length, 'smaller', 'smaller'), size: total(rest), cat: 'none', kids: few(rest, k + '…')}];
}
const leaf = (it, name) => ({k: it.id, name: name || it.name, size: it.size, cat: it.category, it, from: it, rel: ''});
const plain = n => /^(Everything else|The program itself)$/.test(n);
function appNode(name, l) {
  const kids = by(l, i => i.group || CATS[i.category]).flatMap(([g, x]) => x.length === 1 ? [leaf(x[0], plain(x[0].name) ? g : '')]
    : [node('g:' + name + g, g, x.map(i => leaf(i, i.projectName && i.category !== 'apps' ? i.projectName + ' ' + i.name : plain(i.name) ? i.path.split(/[\\/]/).at(-1) : '')), {cat: lead(x)})]);
  if (name === 'Docker' && linuxDocker()) kids.push({k: 'dock', name: 'Containers and images', size: linuxDocker(), cat: 'system', dock: true});
  return node('app:' + name, name, kids, {cat: l.length ? lead(l) : 'system', tone: l.some(i => i.ai) ? 'ai' : 'dev', app: name});
}
function tree() {
  const all = items();
  let kids;
  if (map.by === 'app') {
    const apps = by(all, i => i.app);
    if (running() && !apps.some(a => a[0] === 'Docker')) apps.push(['Docker', []]);
    kids = apps.map(([a, l]) => appNode(a, l));
  } else if (map.by === 'project') {
    kids = by(all.filter(i => i.project), i => i.project).map(([p, l]) => node('pro:' + p, projectOf(p)?.name || l[0].projectName, l.map(i => leaf(i, i.category === 'apps' ? i.app + ' ' + (i.group || '').toLowerCase() : '')), {cat: lead(l), project: p}));
  } else if (map.by === 'type') {
    kids = byCat(all).map(([c]) => node('cat:' + c, CATS[c], by(all.filter(i => i.category === c), i => i.app).map(([a, x]) => x.length === 1 ? leaf(x[0], a) : node(c + a, a, x.map(i => leaf(i, i.projectName ? i.projectName + ' ' + i.name : '')), {cat: c})), {cat: c}));
  } else {
    const old = (S.snapshots || []).at(-2)?.sizes, days = i => (Date.now() - new Date(i.added)) / 864e5, span = [['Today', 1], ['This week', 7], ['This month', 31], ['Last 3 months', 92], ['Last 6 months', 183], ['This past year', 366], ['Older', Infinity]];
    kids = by(all, i => old && !(i.id in old) ? 'New since last scan' : span.find(s => days(i) < s[1])?.[0] || 'Older').map(([t, l]) => node('t:' + t, t, l.map(i => leaf(i, i.projectName ? i.projectName + ' ' + i.name : plain(i.name) ? i.app : '')), {cat: lead(l)}));
  }
  return node('root', {app: 'All apps', project: 'All projects', type: 'All types', time: 'All downloads'}[map.by], kids);
}
const insideKey = n => n.from.id + '|' + n.rel;
const opens = n => n.kids ? n.kids.length > 0 : n.it ? n.it.dir : !!n.dir; // can this bubble be opened?
function contents(n) {
  if (n.kids || !n.from) return n;
  const got = inside.get(insideKey(n));
  if (!got) { readInside(n); return {...n, kids: [], busy: true}; }
  if (got.error || got.busy) return {...n, kids: [], ...got};
  const c = l => l.map(e => ({k: n.k + '/' + e.name, name: e.name, size: e.size, cat: e.dir ? n.cat : 'none', dir: e.dir, from: n.from, rel: n.rel ? n.rel + S.sep + e.name : e.name}));
  return {...n, kids: few(c(got.list), n.k), size: n.it ? n.size : total(got.list)};
}
async function readInside(n) {
  const k = insideKey(n), mine = inside;
  mine.set(k, {busy: true});
  try { mine.set(k, {list: await api('inside?id=' + n.from.id + '&rel=' + encodeURIComponent(n.rel))}); } catch (e) { mine.set(k, {error: e.message}); }
  if (mine === inside) render();
}
function trail() {
  const out = [tree()];
  for (const k of map.path) {
    const n = (out.at(-1).kids || []).find(x => x.k === k);
    if (!n || !opens(n)) break;
    out.push(contents(n));
    if (out.at(-1).busy) return out; // keep the rest of the path until this is read
  }
  map.path = out.slice(1).map(n => n.k);
  return out;
}

// ---------- side panel ----------
const panel = (...kids) => h('aside.panel', {id: 'panel', 'aria-label': 'Details'}, kids);
function listed(l, pick, note) {
  const max = Math.max(...l.map(n => n.size));
  const share = n => { const i = h('i.dot.' + (n.tone || n.cat)); i.style.width = Math.max(1.5, 100 * n.size / max) + '%'; return h('span.share', {}, i); };
  return h('ul.names', {}, l.slice(0, 60).map(n => h('li', {}, h('button', {'data-k': 'l' + n.k, 'aria-current': n.sel ? 'true' : null, onclick: () => pick(n)}, h('i.dot.' + (n.tone || n.cat)), h('span', {}, h('b', {}, n.name), note && note(n) && h('small', {}, note(n))), h('span.num', {}, bytes(n.size)), l.length > 1 && share(n)))));
}
const show2 = path => { map.by = 'project'; map.path = ['pro:' + path]; map.sel = null; go('map'); };
function itemPanel(it) {
  const users = it.usedBy.map(projectOf).filter(Boolean), p = it.project && projectOf(it.project), here = map.by === 'project' && view === 'map' ? [] : p ? [p] : users;
  return [it.safety !== 'info' ? h('button.wide' + (chosen.has(it.id) ? '.on' : '.primary'), {'data-k': 'tick', onclick: () => tick(it)}, chosen.has(it.id) ? '✓ Ticked for removal' : 'Tick for removal') : h('p.soft', {}, 'View only. Deleting this by hand could break an app.'),
    it.safety === 'careful' && h('.note', {}, 'Check first. You may not be able to get this back.'),
    it.restore && h('p', {}, it.category === 'node' && it.safety === 'easy' ? 'Get it back with ' + it.restore : it.restore), it.command && h('p', {}, 'Command: ', h('code', {}, it.command)),
    here.length > 0 && h('.chips', {}, h('span.soft', {}, p ? 'Project' : 'Used by'), here.map(x => h('button.chip', {onclick: () => show2(x.path)}, x.name))),
    it.category === 'models' && !p && !users.length && h('p.soft', {}, 'No project here mentions it.')];
}
// A path that opens in File Explorer, or in the file manager on Linux.
const pathLink = (path, what) => h('button.path', {'data-k': 'path' + path, 'data-tip': S.windows ? 'Open in File Explorer' : S.mac ? 'Open in Finder' : 'Open in your file manager', onclick: () => api('reveal', what).catch(e => alertBox('Could not open the folder', e.message))}, icon('folder'), h('span', {}, path));
const place = (id, rel, path, added) => [pathLink(path, {id, rel}), added && h('p.soft', {}, 'Added ' + ago(added))];
function tick(it) { chosen.has(it.id) ? chosen.delete(it.id) : chosen.add(it.id); render(); }

// ---------- pages ----------
const legend = l => h('.legend', {}, l.map(([t, n]) => h('span', {}, h('i.dot.' + t), n)));
const seg = (label, opts, cur, set) => h('.switch', {role: 'group', 'aria-label': label}, Object.entries(opts).map(([k, v]) => h('button', {'data-k': 's' + k, 'aria-pressed': String(k === cur), onclick: () => set(k)}, v)));
const stage = (top, main, foot, side) => h('.stage', {}, h('.canvas', {}, h('.topline', {}, top), main, foot), side);
const talk = (title, text, ...more) => h('.talk', {}, h('h2', {}, title), text && h('p', {}, text), more);

const pages = {
  insights: insightsPage,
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
          : h('.title', {}, h('h1', {}, shown.name), h('p.soft', {}, bytes(shown.size) + (shown.kids && shown.kids.length ? ' in ' + many(shown.kids.length, 'bubble') : ''))),
        it && itemPanel(it),
        shown.project && [projectOf(shown.project) && edited(projectOf(shown.project)) && h('p', {}, 'Last edited ' + edited(projectOf(shown.project))), sharedBy(shown.project), pathLink(shown.project, {folder: shown.project})],
        shown.app === 'Docker' && !running() && h('button.wide', {onclick: () => go('docker')}, 'Show containers'),
        !sel && cur.kids.length > 0 && listed(cur.kids, pick, n => n.it && n.it.projectName && !n.name.includes(n.it.projectName) && map.by !== 'project' ? n.it.projectName : ''),
        f && place(f.id, shown.rel, f.path + (shown.rel ? S.sep + shown.rel : ''), it && it.added)));
  },

  docker() {
    const again = h('button', {disabled: dockerBusy, onclick: refreshDocker}, dockerBusy ? 'Checking…' : 'Check again');
    const files = items().some(i => i.app === 'Docker') && h('button', {onclick: () => { map.by = 'app'; map.path = ['app:Docker']; map.sel = null; go('map'); }}, 'Docker\'s files on disk');
    if (!running()) return h('.stage.one', {}, talk(docker && docker.error ? 'Docker could not be read' : 'Docker is asleep', docker && docker.error || 'Start Docker Desktop and wait until it is ready. Then check again to see your containers as bubbles.', h('.row', {}, again, files)));
    const d = docker, box = c => ({k: c.id, name: c.name, size: c.total, cat: c.state === 'running' ? 'live' : 'stopped', box: c, tip: c.state === 'running' ? 'Running' : 'Stopped'});
    const img = i => ({k: i.id, name: i.tags[0] || 'Untagged image', size: i.size, cat: i.usedBy.length ? 'used' : 'idle', img: i}), vol = v => ({k: 'v' + v.name, name: v.name, size: v.size, cat: v.usedBy.length ? 'used' : 'idle', vol: v});
    let nodes, flat, keys, note;
    if (dockTab === 'containers') {
      flat = d.containers.map(box); keys = [['live', 'Running'], ['stopped', 'Stopped']];
      nodes = by(flat, n => n.box.project || '').map(([p, l]) => ({k: 'p' + p, name: p || 'No project found', size: total(l), nest: l, tone: 'pro', project: p, folder: l[0].box.folder}));
      note = n => n.box.project ? 'Project: ' + n.box.project : 'No project found';
    } else if (dockTab === 'images') { nodes = flat = d.images.map(img); note = n => n.img.projects.length ? 'Project: ' + n.img.projects.join(', ') : ''; }
    else if (dockTab === 'volumes') { nodes = flat = d.volumes.map(vol); note = n => n.vol.projects.length ? 'Project: ' + n.vol.projects.join(', ') : ''; }
    else { nodes = flat = d.cache > 0 ? [{k: 'cache', name: 'Build cache', size: d.cache, cat: 'idle', cache: true}] : []; }
    keys ||= [['used', 'Used by a container'], ['idle', 'Not used']];
    const sel = dockSel && [...nodes, ...flat].find(n => n.k === dockSel), pick = n => { dockSel = dockSel === n.k ? null : n.k; render(); };
    const used = (l, what) => h('p', {}, l.length ? `Used by ${l.join(', ')}. Delete ${l.length > 1 ? 'those containers' : 'that container'} first.` : `No container uses this ${what}.`);
    const del = (jobs, off) => h('button.danger.wide', {disabled: off, onclick: () => dockerDelete(jobs)}, 'Delete…');
    return stage([h('.crumbs', {}, h('button', {onclick: () => { map.by = 'app'; map.path = []; map.sel = null; go('map'); }}, 'All apps'), h('b', {}, 'Docker')), seg('Show', {containers: 'Containers', images: 'Images', volumes: 'Volumes', cache: 'Build cache'}, dockTab, k => { dockTab = k; dockSel = null; render(); })],
      nodes.some(n => n.size > 0) ? bubbles(nodes, {key: 'docker' + dockTab, pick, selected: n => n.k === dockSel}) : talk('Nothing here', 'Docker has none on this computer.'), legend(keys),
      panel(sel && h('button.back', {onclick: () => { dockSel = null; render(); }}, icon('left'), 'Back'),
        !sel && dockCard(d), h('.title', {}, sel && h('h1', {}, sel.name), h('p.soft', {}, sel ? bytes(sel.size) : {containers: 'Containers, largest first. The outer bubble is the project.', images: 'Images are what containers start from. They can be downloaded or built again.', volumes: 'Volumes hold databases and other saved data.', cache: 'Saved build steps'}[dockTab])),
        !sel ? [listed(flat, pick, note), (S.windows || S.mac) && h('p.soft', {}, 'Docker keeps all this in one disk file, which may not shrink right away after you delete.'), h('.row', {}, again, files)]
          : sel.box ? boxPanel(sel.box) : sel.nest ? [listed(sel.nest, pick), sel.nest[0].box.how && h('p.soft', {}, sel.nest[0].box.how), projectOf(sel.folder) && h('button.wide', {onclick: () => show2(sel.folder)}, 'Open this project')]
          : sel.img ? [used(sel.img.usedBy, 'image'), sel.img.shared > 0 && h('p.soft', {}, bytes(sel.img.shared) + ' is shared with other images'), del([imageJob(sel.img)], sel.img.usedBy.length > 0)]
          : sel.vol ? [h('.note', {}, 'There is no other copy of what is in a volume.'), used(sel.vol.usedBy, 'volume'), del([volumeJob(sel.vol)], sel.vol.usedBy.length > 0)]
          : [h('p', {}, 'Makes the next build faster. It fills up again as you build.'), del([{kind: 'cache', id: '', name: 'Build cache', size: d.cacheFree, on: true}], !d.cacheFree)]));
  },

  clean() {
    const can = items().filter(i => i.safety !== 'info'), ticked = can.filter(i => chosen.has(i.id)), easy = quickPick();
    const big = [...can].sort((a, b) => b.size - a.size).slice(0, 60), nodes = big.map(i => ({...leaf(i, plain(i.name) ? i.app : i.projectName && i.projectName !== i.name ? i.projectName + ' ' + i.name : i.name), tone: i.safety === 'easy' ? 'easy' : 'care', tip: i.app}));
    return stage([h('.crumbs', {}, h('b', {}, 'Click bubbles to tick them'))],
      nodes.length ? bubbles(nodes, {key: 'clean', ticked: n => chosen.has(n.it.id), pick: n => tick(n.it)}) : talk('Nothing to clear', 'Everything found is needed by an app.'),
      legend([['easy', 'Easy to get back'], ['care', 'Check first, may be impossible to get back'], ['go', 'Ticked']]),
      panel(h('.title', {}, h('h1', {}, ticked.length ? bytes(total(ticked)) + ' ticked' : 'Nothing ticked yet'), h('p.soft', {}, 'Nothing is removed until you confirm.')),
        easy.length > 0 && !easy.every(i => chosen.has(i.id)) && h('button.wide', {onclick: () => { easy.forEach(i => chosen.add(i.id)); render(); }}, 'Tick what is safe: ' + bytes(total(easy))),
        ticked.length ? listed(ticked.map(i => ({...leaf(i), tone: 'go'})), n => tick(n.it), n => [n.it.projectName !== n.name && n.it.projectName, n.it.app].filter(Boolean).join(', ')) : h('p', {}, 'Safe ones are download caches, and packages in projects you have not edited for 60 days.'),
        can.length > big.length && h('p.soft', {}, `The ${big.length} largest are shown. The list has all ${can.length}.`)));
  },

  list() {
    const q = query.toLowerCase();
    let l = items().filter(i => (!cat || i.category === cat) && (!easyOnly || i.safety === 'easy') && (!q || [i.name, i.path, i.source, i.app, i.projectName].join(' ').toLowerCase().includes(q)));
    if (sort === 'new') l = [...l].sort((a, b) => new Date(b.added) - new Date(a.added));
    const more = q.length > 1 ? found(q) : [];
    return h('.page', {id: 'page'}, h('.title', {}, h('h1', {}, q ? 'Search' : 'Everything as a list'), h('p.soft', {}, l.length || !more.length ? many(l.length, 'item') + ', ' + bytes(total(l)) : 'No separate items, but it was found here:')),
      h('.tools', {}, h('input', {type: 'search', 'data-k': 'q', 'aria-label': 'Search', placeholder: 'Search projects, packages, models, containers and folders', value: query, oninput: e => { query = e.target.value; render(); }}),
        h('select', {'aria-label': 'Type', onchange: e => { cat = e.target.value; render(); }}, h('option', {value: ''}, 'All types'), Object.entries(CATS).map(([k, v]) => h('option', {value: k, selected: k === cat}, v))),
        h('select', {'aria-label': 'Order', onchange: e => { sort = e.target.value; render(); }}, h('option', {value: 'size'}, 'Largest first'), h('option', {value: 'new', selected: sort === 'new'}, 'Newest first')),
        h('label', {}, h('input', {type: 'checkbox', checked: easyOnly, onchange: e => { easyOnly = e.target.checked; render(); }}), 'Easy to get back')),
      more.map(([t, x]) => [h('h2.group', {}, t), hits(x)]), more.length > 0 && l.length > 0 && h('h2.group', {}, 'Items'),
      (l.length > 0 || !more.length) && h('.box', {}, l.length ? l.slice(0, 400).map(i => row(i)) : talk('Nothing matches', 'Try a shorter word or another type.')));
  },
  history() {
    const l = S.removals || [];
    if (!l.length) return h('.stage.one', {}, talk('Nothing removed yet', 'Everything you remove is listed here, with how to get it back.'));
    return h('.page', {id: 'page'}, h('.title', {}, h('h1', {}, bytes(total(l)) + ' removed so far'), h('p.soft', {}, 'Each entry says how to get it back, where that is possible.')),
      h('.box', {}, l.map(r => h('.past', {}, h('', {}, h('b', {}, r.name), h('small', {}, [r.source, r.project].filter(Boolean).join(' · ')), h('small', {}, r.restore)),
        h('small', {}, when(r.time), h('br'), r.mode === 'trash' ? (S.windows ? 'In the Recycle Bin' : 'In the Trash') : 'Deleted'), h('span.num', {}, bytes(r.size)), r.packages.length > 0 ? h('button', {onclick: () => packages(r)}, 'Packages') : h('span')))));
  },
};
function sharedBy(path) {
  const l = items().filter(i => !i.project && i.usedBy.includes(path)), c = docker ? docker.containers.filter(x => x.folder === path) : [];
  return [l.length > 0 && [h('p.soft', {}, 'Shared models its code mentions'), listed(l.map(i => leaf(i)), n => reach(n.k))],
    c.length > 0 && [h('p.soft', {}, 'Its Docker containers'), listed(c.map(x => ({k: x.id, name: x.name, size: x.total, cat: x.state === 'running' ? 'live' : 'stopped'})), n => { dockTab = 'containers'; dockSel = n.k; go('docker'); })]];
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

// ---------- frame ----------
function go(v) { view = v; $('tip').hidden = true; render(); const p = $('page'); if (p) p.scrollTop = 0; }
const NAV = {map: 'Bubbles', insights: 'Insights', docker: 'Docker', clean: 'Clean up', list: 'Search', history: 'History'};
const svgIcon = k => svg('svg', {viewBox: '0 0 24 24', 'aria-hidden': 'true'}, k === 'map' ? [svg('circle', {cx: 9, cy: 10, r: 6}), svg('circle', {cx: 18, cy: 16, r: 3.5}), svg('circle', {cx: 18.5, cy: 6, r: 2})]
  : svg('path', {d: {docker: 'M2 12h20c0 5-4 8-10 8S2 17 2 12zM5 8h4v4H5zM9 8h4v4H9zM13 8h4v4h-4zM9 4h4v4H9z', clean: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5', list: 'M10.500 4a6.500 6.500 0 1 0 0 13a6.500 6.500 0 0 0 0-13zM15.500 15.500L20 20', insights: 'M4 20V4M4 20h16M8 15l4-5 3 3 5-7', history: 'M4 12a8 8 0 1 0 3-6.200M4 4v4h4M12 8v4l3 2'}[k]}));
function drive(d) {
  const mine = i => !S.windows || i.path.toLowerCase().startsWith(d.path.toLowerCase()), gain = total(items().filter(i => chosen.has(i.id) && mine(i))), used = 1 - d.free / d.total;
  return h('.drive', {'data-tip': `${bytes(d.free)} free of ${bytes(d.total)}` + (gain ? `\n${bytes(d.free + gain)} free after clearing` : '')}, liquid(used, used - gain / d.total), h('span', {}, h('b', {}, bytes(d.free + gain)), h('br'), (gain ? 'free after' : 'free') + (S.windows ? ' on ' + d.path.slice(0, 2) : '')));
}
function side() {
  $('side').replaceChildren(h('img', {src: 'icon.svg', alt: 'PC Akinator'}),
    h('nav', {'aria-label': 'Pages'}, Object.entries(NAV).map(([k, v]) => h('button', {'data-k': 'n' + k, disabled: !S.scan, 'aria-current': k === view ? 'page' : 'false', onclick: () => { go(k); if (k === 'list') document.querySelector('main input[type=search]').focus(); }}, h('span.round', {}, svgIcon(k)), v))),
    ...(S.disks || []).slice(0, 3).map(drive),
    h('button.scan', {'data-k': 'scan', 'data-tip': S.scan ? 'Last scan ' + when(S.scan.time) : '', onclick: () => S.scanning ? api('stop', {}) : startScan()}, S.scanning ? 'Stop' : 'Scan'),
    h('button.where', {'data-k': 'folders', disabled: S.scanning, onclick: () => folderBox('')}, 'Folders'), h('button.where', {'data-k': 'colors', onclick: lookBox}, 'Colors'), h('span.scanline', {id: 'scanline', role: 'status'}, S.scanning && S.scan ? scanText() : ''));
}
const scanText = () => S.scanning ? (progress ? `${progress.phase}, ${many(progress.found, 'item')}` : 'Starting') : S.scan ? 'Scanned ' + when(S.scan.time) : '';
function render() {
  // Redrawing replaces everything, so keep the scroll position and keyboard focus.
  const f = document.activeElement, k = f && f.dataset && f.dataset.k, sel = f && f.type === 'search' ? f.selectionStart : null;
  const title = () => document.querySelector('main h1')?.textContent, was = title(), keep = ['page', 'panel'].map(id => [id, $(id) ? $(id).scrollTop : 0]);
  side();
  $('main').replaceChildren(S.scan ? pages[view]() : h('.stage.one', {}, S.scanning
    ? talk('Looking through your folders', h('', {id: 'first'}, 'The first scan can take a few minutes.' + (S.mac ? ' macOS may ask if PC Akinator can open some folders. If you say no, they are left out.' : '')))
    : talk('Find out what your projects downloaded', `The scan looks in ${(S.roots || []).join(', ')} and in the places AI tools and development apps use. It only reads. Nothing is removed until you choose it.`, h('button.primary', {onclick: startScan}, 'Scan now'))));
  for (const [id, y] of keep) if ($(id) && (id === 'page' || was === title())) $(id).scrollTop = y;
  if (k) { const el = [...document.querySelectorAll('[data-k]')].find(e => e.dataset.k === k); if (el) { el.focus({preventScroll: true}); if (sel != null) el.setSelectionRange(sel, sel); } }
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

// ---------- dialogs ----------
function show(...kids) { const d = $('dialog'); d.replaceChildren(...kids.flat(9).filter(Boolean)); if (!d.open) d.showModal(); }
const close = () => $('dialog').close();
function alertBox(title, text) { show(h('h2', {}, title), h('p', {}, text), h('.end', {}, h('button.primary', {onclick: close}, 'Close'))); }
function packages(r) {
  show(h('h2', {}, 'Packages that were in ' + r.name), h('p', {}, 'Save these lines as requirements.txt, then run pip install -r requirements.txt.'), h('textarea', {rows: 12, readOnly: true, value: r.packages.join('\n'), cols: 60}), h('.end', {}, h('button.primary', {onclick: close}, 'Close')));
}
function confirmRemove(list) {
  let mode = 'trash';
  const care = list.filter(i => i.safety === 'careful'), bin = S.windows ? 'Recycle Bin' : 'Trash', ollama = list.some(i => i.via === 'ollama');
  const opt = (v, a, b) => h('label.opt', {}, h('input', {type: 'radio', name: 'mode', checked: v === mode, onchange: () => { mode = v; }}), h('span', {}, h('strong', {}, a), h('br'), h('span.soft', {}, b)));
  show(h('h2', {}, `Remove ${many(list.length, 'item')}, ${bytes(total(list))}?`),
    care.length > 0 && h('.note', {}, `${many(care.length, 'item')} marked "Check first" may be impossible to get back: ${care.slice(0, 4).map(i => i.name).join(', ')}${care.length > 4 ? ' and more' : ''}.`),
    h('.scroll', {}, list.map(i => h('.ln', {}, h('span', {}, h('strong', {}, i.name), i.projectName && ' in ' + i.projectName, h('.path', {}, i.path)), h('b.num', {}, bytes(i.size))))),
    opt('trash', 'Move to the ' + bin, 'You can restore it from there. The space is freed when you empty the ' + bin + '.'),
    opt('delete', 'Delete permanently', 'Frees the space now. This cannot be undone.'),
    ollama && h('p.soft', {}, 'Ollama models are always deleted permanently, by Ollama itself.'),
    h('.end', {}, h('button', {onclick: close}, 'Keep everything'), h('button.danger', {onclick: () => runJobs(list.map(i => ({name: i.name, size: i.size, run: () => api('remove', {id: i.id, mode}), done: () => chosen.delete(i.id)})), 'Removed')}, 'Remove')));
}
async function runJobs(jobs, word) {
  const failed = [];
  let ok = 0, size = 0;
  for (const [n, j] of jobs.entries()) {
    show(h('h2', {}, `Removing ${n + 1} of ${jobs.length}`), h('p', {}, j.name));
    try { await j.run(); ok++; size += j.size || 0; if (j.done) j.done(); } catch (e) { failed.push([j.name, e.message]); if (j.stop) break; }
  }
  try { await load(); } catch (e) { failed.push(['Refreshing the list', e.message]); }
  show(h('h2', {}, failed.length ? `${word} ${ok} of ${jobs.length}` : `${word} ${many(ok, 'item')}, ${bytes(size)}`),
    failed.length > 0 && h('.scroll', {}, failed.map(([a, b]) => h('.ln', {}, h('span', {}, h('strong', {}, a), h('.err', {}, b))))),
    h('.end', {}, h('button.primary', {onclick: close}, 'Done')));
}
const imageJob = im => ({kind: 'image', id: im.id, tags: im.tags, name: im.tags[0] || 'Untagged image', size: Math.max(0, im.size - im.shared), project: im.projects.join(', '), on: true});
const volumeJob = v => ({kind: 'volume', id: v.name, name: v.name, size: v.size, project: v.projects.join(', '), on: true});
function deleteContainer(c) {
  const jobs = [{kind: 'container', id: c.id, name: c.name, size: c.own, project: c.project, on: true, fixed: true, label: 'The container', stopFirst: c.state === 'running' || c.state === 'paused' || c.state === 'restarting'}];
  const im = docker.images.find(i => i.id === c.imageId);
  if (im && im.usedBy.length === 1) jobs.push({...imageJob(im), on: true, label: 'Its image'});
  for (const n of c.volumes) { const v = docker.volumes.find(x => x.name === n); if (v && v.usedBy.length === 1) jobs.push({...volumeJob(v), on: false, label: 'Its volume, which can hold a database'}); }
  dockerDelete(jobs);
}
function dockerDelete(jobs) {
  const c = jobs[0];
  const what = {container: 'container', image: 'image', volume: 'volume', cache: 'build cache'}[c.kind];
  show(h('h2', {}, `Delete ${c.kind === 'cache' ? 'the unused build cache' : 'the ' + what + ' ' + c.name}?`),
    c.stopFirst && h('.note', {}, 'It is running now. It will be stopped first.'),
    c.kind === 'volume' && h('.note', {}, 'A volume can hold a database or uploaded files. There is no other copy.'),
    jobs.length > 1 && jobs.map(j => h('label.opt', {}, h('input', {type: 'checkbox', checked: j.on, disabled: !!j.fixed, onchange: e => { j.on = e.target.checked; }}), h('span', {}, h('strong', {}, j.label), ' ' + bytes(j.size), h('br'), h('span.soft', {}, j.name)))),
    h('p.soft', {}, 'Docker deletes permanently. This cannot be undone.'),
    h('.end', {}, h('button', {onclick: close}, 'Keep it'), h('button.danger', {onclick: async () => {
      await runJobs(jobs.filter(j => j.on).map(j => ({name: j.name, size: j.size, stop: j.kind === 'container', run: async () => {
        if (j.stopFirst) await api('docker/remove', {kind: 'stop', id: j.id});
        await api('docker/remove', {kind: j.kind, id: j.id, tags: j.tags || [], name: j.name, size: j.size, project: j.project || ''});
      }})), 'Deleted');
      refreshDocker();
    }}, 'Delete')));
}
async function refreshDocker() {
  if (dockerBusy) return;
  dockerBusy = true; render();
  try { docker = await api('docker'); if (S.scan) S.scan.docker = docker; } catch (e) { alertBox('Docker could not be read', e.message); }
  dockerBusy = false; render();
}
async function folderBox(path) {
  let at;
  try { at = await api('folders?path=' + encodeURIComponent(path || '')); } catch (e) { return alertBox('Folder not available', e.message); }
  const set = async change => { try { S.roots = await api('roots', change); folderBox(at.path); } catch (e) { alertBox('Could not change the folders', e.message); } };
  show(h('h2', {}, 'Folders to search'), h('p.soft', {}, 'Projects are looked for here and in every folder below. Shared download folders and apps are always included.'),
    h('.scroll', {}, S.roots.map(r => h('.ln', {}, h('span', {}, r), h('button.link', {disabled: S.roots.length < 2, onclick: () => set({remove: r})}, 'Remove')))),
    h('h3', {}, 'Add a folder'), h('.ln', {}, h('span.path', {}, at.path), h('button', {disabled: S.roots.includes(at.path), onclick: () => set({add: at.path})}, 'Add this folder')),
    h('.scroll', {}, (at.drives || []).filter(d => d !== at.path).map(d => h('.ln', {}, h('button.link', {onclick: () => folderBox(d)}, 'Drive ' + d))),
      at.parent !== at.path && h('.ln', {}, h('button.link', {onclick: () => folderBox(at.parent)}, 'Up one level')),
      at.names.map(n => h('.ln', {}, h('button.link', {onclick: () => folderBox(at.path + (at.path.endsWith(S.sep) ? '' : S.sep) + n)}, n)))),
    h('.end', {}, h('button', {onclick: close}, 'Close'), h('button.primary', {onclick: () => { close(); startScan(); }}, 'Scan now')));
}

// ---------- scanning ----------
let watching = false;
async function startScan() {
  if (S.scanning) return;
  await api('scan', {}); S.scanning = true; render(); watch();
}
async function watch() {
  if (watching) return;
  watching = true;
  for (;;) {
    let s;
    try { s = await api('progress'); } catch { break; }
    if (!s.running) break;
    progress = s.progress;
    if ($('scanline')) $('scanline').textContent = S.scan ? scanText() : '';
    if ($('first')) $('first').replaceChildren(progress.phase, h('br'), h('span.path', {}, progress.current), h('br'), `${many(progress.found, 'item')}, ${bytes(progress.bytes)} so far`);
    await new Promise(r => setTimeout(r, 300));
  }
  watching = false; progress = null;
  await load();
}
document.addEventListener('keydown', e => {
  if ((e.key === 'Escape' || e.key === 'Backspace') && view === 'map' && !$('dialog').open && !/INPUT|SELECT|TEXTAREA/.test(document.activeElement.tagName) && (map.sel || map.path.length)) { map.sel ? map.sel = null : map.path.pop(); render(); }
  const typing = /INPUT|SELECT|TEXTAREA/.test(document.activeElement.tagName);
  if (S.scan && !$('dialog').open && (e.key === '/' && !typing || (e.ctrlKey || e.metaKey) && /^[fk]$/i.test(e.key))) { e.preventDefault(); if (view !== 'list') go('list'); const q = document.querySelector('main input[type=search]'); q.focus(); q.select(); }
});
document.addEventListener('pointermove', e => {
  const t = e.target.closest && e.target.closest('[data-tip]'), tip = $('tip');
  tip.hidden = !t;
  if (t) { tip.textContent = t.dataset.tip; tip.style.left = Math.min(e.clientX + 12, innerWidth - tip.offsetWidth - 8) + 'px'; tip.style.top = e.clientY + 16 + 'px'; }
  // A row in the side panel and its bubble light up together.
  const over = e.target.closest && e.target.closest('.names button,.bub'), k = over && over.dataset.k.slice(1);
  document.querySelectorAll('.hint').forEach(x => x.dataset.k.slice(1) !== k && x.classList.remove('hint'));
  if (k) document.querySelectorAll('.names button,.bub').forEach(x => x.dataset.k.slice(1) === k && x.classList.add('hint'));
});
// Looks again when the last scan is about a day old, so new downloads are noticed.
async function freshen() { if (!S.scanning && (!S.scan || Date.now() - new Date(S.scan.time) > 20 * 36e5)) await startScan(); }
// Another window may have changed something while this one was in the background.
addEventListener('focus', async () => {
  if (S.rev == null || S.scanning || $('dialog').open) return;
  try { const p = await api('progress'); if ((p.running || p.rev !== S.rev) && !$('dialog').open) await load(); await freshen(); } catch {}
});
// Keeps a connection open, so the app quits when the window closes.
(async function alive() {
  for (;;) {
    try { const r = (await fetch('/api/events', {headers: {'X-Token': token}})).body.getReader(); while (!(await r.read()).done); } catch {}
    await new Promise(r => setTimeout(r, 2000));
  }
})();
// Bubble names are measured to fit, so the font has to be there first.
document.fonts.load('750 14px Round').catch(() => {}).then(load).then(freshen).catch(e => $('main').replaceChildren(talk('PC Akinator could not start', e.message)));
