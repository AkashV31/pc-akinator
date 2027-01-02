'use strict';
// The Libraries page: what each environment holds, and changing it. The window
// first gets a plan from the app, shows it, and can then only say yes to it.

let libEnv = '', libSel = null, libQuery = '', libSort = 'size', envs = new Map(), checked = new Map(), about = new Map(); // by item id; about: by id and name
const isEnv = i => i.category === 'envs' || i.category === 'node';
const site = e => e.kind === 'python' ? 'PyPI' : 'npm';
const failed = p => p && p.problems.length > 0;
function openLibs(id, name) { libEnv = id; libSel = name || null; libQuery = ''; go('libraries'); }

async function readEnv(id) {
  const mine = envs;
  mine.set(id, {busy: true});
  try { mine.set(id, await api('packages?id=' + id)); } catch (e) { mine.set(id, {error: e.message}); }
  if (mine === envs && view === 'libraries') render();
}
async function checkEnv(id) {
  checked.set(id, {busy: true}); render();
  try { checked.set(id, {all: new Map((await api('packages/check', {id})).map(s => [s.name, s]))}); }
  catch (e) { checked.delete(id); alertBox('Could not check the libraries', e.message); }
  if (view === 'libraries') render();
}
async function readInfo(id, name) {
  const k = id + '|' + name;
  about.set(k, {busy: true}); render();
  try { about.set(k, await api('packages/info?id=' + id + '&name=' + encodeURIComponent(name))); } catch (e) { about.set(k, {error: e.message}); }
  if (view === 'libraries') render();
}

// One row: a library, its version, what is known about it, and its size.
function libRow(n, pick, on) {
  return h('button.lib' + (on ? '.on' : ''), {role: 'row', 'data-k': 'b' + n.k, 'aria-current': on ? 'true' : null, onclick: () => pick(n)},
    h('span', {role: 'cell'}, h('b', {}, n.name), n.note && h('small', {}, n.note)), h('span.ver', {role: 'cell'}, n.version), h('span.state', {role: 'cell'}, n.tags), h('span.num', {role: 'cell'}, n.size > 0 ? bytes(n.size) : ''));
}
function libTable(l, pick, sel, third) {
  if (!l.length) return h('.box', {}, talk('Nothing matches', 'Try a shorter word, or choose another project.'));
  return h('.box.libs', {role: 'table', 'aria-label': 'Libraries'}, h('.lib.top', {role: 'row'}, ['Library', 'Version', third, 'Size'].map(t => h('span', {role: 'columnheader'}, t))), l.slice(0, rows).map(n => libRow(n, pick, n.k === sel)),
    more(l.length));
}
const envName = i => i.projectName && i.projectName !== i.name ? i.projectName + ' ' + i.name : i.name;
const status = s => !s ? [] : [failed(s) && h('span.tag.bad', {}, many(s.problems.length, 'security problem')), s.best && h('span.tag.warn', {}, s.best + ' available'), !failed(s) && !s.best && h('span.tag' + (s.unknown ? '' : '.good'), {}, s.unknown ? 'Not listed online' : 'Up to date')];
const ordered = (l, rank) => l.sort((a, b) => (rank ? rank(a) - rank(b) : 0) || (libSort === 'name' ? byName(a.name, b.name) : b.size - a.size));

// Every library in every environment, one row for each name.
let known = {};
function everyLib(l) {
  if (known.scan === S.scan) return known.rows;
  const all = l.flatMap(it => (it.packages || []).map(p => ({it, ...p, kind: it.category})));
  known = {scan: S.scan, rows: by(all, p => p.kind + '|' + (p.kind === 'envs' ? p.name.toLowerCase().replace(/[-_.]+/g, '-') : p.name)).map(([k, x]) => {
    const vs = [...new Set(x.map(p => p.version).filter(Boolean))], where = [...new Set(x.map(p => p.it.projectName || p.it.name))];
    return {k, name: x[0].name, x, where, size: total(x), version: vs.length > 1 ? many(vs.length, 'version') : vs[0] || '', tags: where.slice(0, 2).join(', ') + (where.length > 2 ? ` and ${where.length - 2} more` : ''), note: x[0].kind === 'envs' ? 'Python' : 'Node.js'};
  })};
  return known.rows;
}
function librariesPage() {
  const l = items().filter(isEnv);
  if (!l.length) return h('.stage.one', {}, talk('No libraries yet', 'Python environments and node_modules folders in your projects show up here after a scan.'));
  if (!l.some(i => i.id === libEnv)) libEnv = '';
  const q = libQuery.toLowerCase(), hit = (...x) => !q || x.some(t => t && t.toLowerCase().includes(q));
  const tools = h('.tools', {}, h('select', {'aria-label': 'Project', 'data-k': 'libenv', onchange: e => openLibs(e.target.value)}, h('option', {value: ''}, 'All projects'), l.map(i => h('option', {value: i.id, selected: i.id === libEnv}, `${envName(i)} (${i.category === 'envs' ? 'Python' : 'Node.js'})`))),
    h('input', {type: 'search', 'data-k': 'libq', 'aria-label': 'Filter libraries', placeholder: 'Filter by name', value: libQuery, oninput: e => { libQuery = e.target.value; rows = ROWS; soon(); }}),
    h('select', {'aria-label': 'Order', 'data-k': 'libsort', onchange: e => { libSort = e.target.value; render(); }}, h('option', {value: 'size'}, 'Largest first'), h('option', {value: 'name', selected: libSort === 'name'}, 'By name')));
  const pick = n => { libSel = libSel === n.k ? null : n.k; render(); }, back = libSel && h('button.back', {onclick: () => { libSel = null; render(); }}, icon('left'), 'Back');
  const page = (table, ...side) => h('.stage.wideside', {}, h('.page', {id: 'page'}, h('.title', {}, h('h1', {}, 'Libraries')), tools, table), panel(side));
  if (!libEnv) {
    const libs = everyLib(l), sel = libs.find(r => r.k === libSel);
    return page(libTable(ordered(libs.filter(r => hit(r.name, ...r.where))), pick, libSel, 'Used in'), back, sel ? [head(sel.name, `${many(sel.x.length, 'copy', 'copies')}, ${bytes(sel.size)}`), h('p', {}, 'Choose a project to update it, or to pick another version.'), listed(sel.x.map(p => ({k: p.it.id, name: envName(p.it), logo: appLogo(p.it.app), size: p.size, tone: p.kind, v: p.version, lib: p.name})), n => openLibs(n.k, n.lib), n => n.v)]
      : [head(many(libs.length, 'library', 'libraries'), 'in ' + many(l.length, 'environment')), auditCard(), h('h2.group', {}, 'Projects'), h('p.soft', {}, 'Choose one to check for updates, install something, or go back to an older version.'), listed(l.map(i => ({k: i.id, name: envName(i), logo: appLogo(i.app), size: i.size, tone: i.category, n: (i.packages || []).length})), n => openLibs(n.k), n => many(n.n, 'library', 'libraries'))]);
  }
  const got = envs.get(libEnv);
  if (!got) readEnv(libEnv);
  if (!got || got.busy) return page(h('.box', {}, talk('Reading the libraries', '')), h('p', {}, 'One moment.'));
  if (got.error) return page(h('.box', {}, talk('This can\'t be opened', got.error)), h('p', {}, 'Scan again to refresh the list.'));
  const e = got.env, state = checked.get(libEnv), all = state && state.all;
  const libs = e.packages.map(p => { const s = all && all.get(p.name); return {k: p.name, name: p.name, size: p.size, version: p.version, p, s, tags: status(s), note: !p.direct && p.neededBy.length ? 'Needed by ' + p.neededBy.slice(0, 2).join(', ') + (p.neededBy.length > 2 ? ` and ${p.neededBy.length - 2} more` : '') : p.summary}; });
  const sel = libs.find(n => n.k === libSel);
  return page(libs.length ? libTable(ordered(libs.filter(r => hit(r.name, r.p.summary)), all ? r => failed(r.s) ? 0 : r.s && r.s.best ? 1 : 2 : r => r.p.direct ? 0 : 1), pick, libSel, all ? 'Status' : '') : h('.box', {}, talk('Empty', 'This environment has no libraries yet.')),
    back, sel ? onePack(e, sel) : wholeEnv(e, got, libs, state));
}

function wholeEnv(e, got, nodes, state) {
  const all = state && state.all, ups = nodes.filter(n => n.s && n.s.best && (e.kind === 'python' || n.p.direct)), bad = nodes.filter(n => failed(n.s)), easy = ups.filter(n => n.s.small && n.k !== 'pip');
  const input = h('input', {type: 'search', 'data-k': 'newpack', id: 'newpack', 'aria-label': 'Library to install', placeholder: 'Exact name on ' + site(e), autocomplete: 'off', spellcheck: false});
  const last = got.changes.find(c => !c.undone);
  return [head(e.name, many(nodes.length, 'library', 'libraries') + ', ' + (e.kind === 'python' ? 'Python ' + e.runtime : 'Node.js')),
    e.blocked && h('.note', {}, e.blocked),
    h('button.wide' + (all ? '' : '.primary'), {'data-k': 'check', disabled: state && state.busy, onclick: () => checkEnv(e.id)}, state && state.busy ? 'Checking…' : all ? 'Check again' : 'Check for updates and problems'),
    all ? h('p', {role: 'status'}, ups.length ? many(ups.length, 'update') + ' available. ' : 'Everything is up to date. ', bad.length ? h('b', {}, many(bad.length, 'library', 'libraries') + (bad.length === 1 ? ' has' : ' have') + ' known security problems.') : 'No known security problems.')
      : h('p.soft', {}, `This sends the names and versions of the libraries to ${site(e)} and to the security list OSV.`),
    !e.blocked && easy.length > 0 && [h('button.wide', {onclick: () => change(e, got, easy.map(n => ({name: n.k, version: n.s.best})))}, easy.length === 1 ? 'Install the small update' : `Install the ${easy.length} small updates`), h('p.soft', {}, 'Small updates should not need changes to your code.')],
    !e.blocked && [h('h2.group', {}, 'Install a library'), h('form.tools', {onsubmit: ev => { ev.preventDefault(); const n = input.value.trim(); if (n) pickNew(e, got, n); }}, input, h('button', {type: 'submit'}, 'Find'))],
    got.changes.length > 0 && [h('h2.group', {}, 'Changes you made'), got.changes.slice(0, 20).map(c => h('.copy', {}, h('b', {}, c.changes.slice(0, 3).map(x => `${x.name} ${x.from && x.to ? x.from + ' → ' + x.to : x.to ? x.to + ' added' : 'removed'}`).join(', ') + (c.changes.length > 3 ? ` and ${c.changes.length - 3} more` : '')),
      h('small', {}, when(c.time) + (c.undone ? ', taken back' : '')), c === last && !e.blocked && h('button', {onclick: () => change(e, got, [], c.id)}, 'Go back…')))],
    pathLink(e.dir, {id: e.id})];
}

const troubles = l => h('ul.trouble', {}, l.map(p => h('li', {}, h('b', {}, p.id), p.level && ` (${p.level})`, ' ' + p.title, p.fixed && h('small', {}, 'Fixed in ' + p.fixed))));
function onePack(e, n) {
  const p = n.p, s = n.s, got = envs.get(e.id), inf = about.get(e.id + '|' + p.name), can = !e.blocked && (e.kind === 'python' || p.direct);
  return [head(p.name, `${p.version}, ${bytes(p.size)}`), p.summary && h('p', {}, p.summary),
    failed(s) && h('.note', {}, h('b', {}, many(s.problems.length, 'known security problem') + ' in this version'), troubles(s.problems)),
    s && s.unknown && h('p', {}, `${site(e)} doesn't have this package.`),
    s && s.best && (can ? h('button.wide.primary', {onclick: () => change(e, got, [{name: p.name, version: s.best}])}, 'Update to ' + s.best) : h('p', {}, s.best + ' is available.')),
    e.blocked ? [h('.note', {}, e.blocked), h('p', {}, 'Command: ', h('code', {}, e.command + p.name + e.joiner + (s && s.best || p.version)))]
      : !can ? h('p.soft', {}, 'It is here because other libraries need it, and is updated together with them.')
      : !inf ? h('button.wide', {onclick: () => readInfo(e.id, p.name)}, 'Choose another version…') : inf.busy ? h('p', {role: 'status'}, 'Reading the versions…') : inf.error ? h('.note', {}, inf.error) : versionPicker(e, got, p.name, inf, p.version),
    p.asked && h('p.soft', {}, `Your project asks for ${e.kind === 'python' ? p.asked : p.name + ' ' + p.asked}.`),
    p.neededBy.length > 0 && [h('p.soft', {}, 'Needed by'), h('.chips', {}, p.neededBy.slice(0, 12).map(x => h('button.chip', {onclick: () => { libSel = e.packages.find(o => o.name === x)?.name || libSel; render(); }}, x)))],
    p.script && h('p.soft', {}, 'This library has a setup program that npm can run while installing. PC Akinator doesn\'t run it.'),
    p.folder && pathLink(e.dir + S.sep + p.folder, {id: e.id, rel: p.folder})];
}
function versionPicker(e, got, name, inf, now) {
  const l = inf.info.releases, start = l.find(r => r.version === inf.best && r.version !== now) || l.find(r => r.version !== now && !r.noFit);
  const pickV = h('select', {'aria-label': 'Version', 'data-k': 'version'}, l.slice(0, 300).map(r => h('option', {value: r.version, disabled: !!r.noFit || r.version === now, selected: r === start}, [r.version, r.version === now ? 'installed' : dates(r.time), r.early && 'early version', r.pulled && 'advised against', r.noFit && 'can\'t be installed here'].filter(Boolean).join(', '))));
  return h('.pickv', {}, pickV, h('button', {disabled: !start, onclick: () => change(e, got, [{name, version: pickV.value}])}, now ? 'Change…' : 'Install…'));
}

// Installing something new: show what it is before choosing a version.
async function pickNew(e, got, name) {
  const have = e.packages.find(p => p.name.toLowerCase() === name.toLowerCase());
  if (have) { libSel = have.name; render(); return; }
  show(h('h2', {}, 'Looking up ' + name), h('p', {role: 'status'}, 'Asking ' + site(e) + '…'));
  let inf;
  try { inf = await api('packages/info?id=' + e.id + '&name=' + encodeURIComponent(name)); } catch (x) { alertBox('Not found', x.message); return; }
  const i = inf.info;
  show(h('h2', {}, 'Install ' + i.name + '?'), h('p', {}, i.summary || 'It has no description.'), h('p.soft', {}, `${many(i.releases.length, 'version')} since ${dates(i.first)}.` + (i.home ? ' Its page: ' + i.home : '')),
    h('p', {}, 'Choose a version. The app then checks it and everything it brings along.'), versionPicker(e, got, i.name, inf, ''), h('.end', {}, h('button', {onclick: close}, 'Cancel')));
}

function change(e, got, wants, undo) {
  if (got.trusted) return plan(e, got, wants, undo);
  show(h('h2', {}, 'Do you trust this project?'), h('p', {}, h('b', {}, e.project)),
    h('p', {}, e.kind === 'python' ? 'To change libraries, the app starts the Python inside this project\'s environment. If someone else made the project, that Python could be harmful.' : 'To change libraries, the app runs npm in this project. If someone else made the project, its settings could be harmful.'),
    h('p', {}, 'Continue only if you made it yourself, or already run it on this computer. You are asked once for each project.'),
    h('.end', {}, h('button', {onclick: close}, 'Cancel'), h('button.primary', {onclick: () => { got.trusted = true; plan(e, got, wants, undo, true); }}, 'I trust it')));
}
async function plan(e, got, wants, undo, trust) {
  const box = h('h2', {}, 'Checking the libraries');
  show(box, h('p', {role: 'status'}, 'Looking up every library, its checksum, its age and the lists of harmful packages. Nothing is changed yet.'), h('.end', {}, h('button', {onclick: close}, 'Cancel')));
  let p, error;
  try { p = await api('packages/plan', {id: e.id, wants, undo: undo || '', trust: !!trust}); } catch (x) { error = x.message; }
  if (!$('dialog').open || !box.isConnected) return; // cancelled
  if (error) { show(h('h2', {}, 'This can\'t be done'), h('p.said', {}, sentence(error)), h('.end', {}, h('button.primary', {onclick: close}, 'Close'))); return; }
  if (!p.changes.length) { alertBox('Nothing to change', 'The environment already has this.'); return; }
  const odd = p.changes.some(c => c.notes.length || c.problems.length) || p.conflicts.length, word = undo ? 'Go back' : p.changes.some(c => c.asked && c.from) ? 'Update' : 'Install';
  const line = c => h('.ln.plan', {}, h('span', {}, h('strong', {}, c.name), ' ', c.from && c.to ? `${c.from} → ${c.to}` : c.to ? c.to + ', new' : c.from + ', goes away',
    c.to && h('small.soft', {}, [new Date(c.published).getFullYear() > 1980 && 'Published ' + dates(c.published), c.publisher && 'built from ' + c.publisher, c.downloads >= 0 && c.downloads.toLocaleString() + ' downloads last week'].filter(Boolean).join(', ')),
    c.notes.map(x => h('small.careful', {}, x)), c.problems.length > 0 && h('small.careful', {}, many(c.problems.length, 'known security problem') + ': ' + c.problems.slice(0, 3).map(x => x.id + (x.fixed ? ', fixed in ' + x.fixed : '')).join('; ') + (c.problems.length > 3 ? ' and more' : ''))));
  show(h('h2', {}, p.stops.length ? 'Stopped' : `${word}: ${many(p.changes.length, 'library', 'libraries')} would change`),
    p.stops.length > 0 && h('.note.stop', {}, p.stops.map(x => h('p', {}, x))),
    p.conflicts.length > 0 && h('.note', {}, h('b', {}, 'Other libraries may stop working'), p.conflicts.slice(0, 8).map(x => h('p', {}, x))), p.warnings.map(x => h('.note', {}, x)),
    h('.scroll', {}, p.changes.map(line)),
    !p.stops.length && h('p.soft', {}, 'The checksums match and none is on the lists of harmful packages. No check can prove that a package is safe.' + (undo ? '' : ' You can go back afterwards.')),
    h('.end', {}, h('button', {onclick: close}, p.stops.length ? 'Close' : 'Cancel'), !p.stops.length && h(odd ? 'button.danger' : 'button.primary', {onclick: () => apply(e, p, word)}, odd ? word + ' anyway' : word)));
}
async function apply(e, p, word) {
  show(h('h2', {}, 'Installing'), h('p', {role: 'status'}, 'This can take a few minutes for large packages. Keep the app open.'));
  let error;
  try { await api('packages/apply', {plan: p.id}); } catch (x) { error = x.message; }
  const again = checked.has(e.id);
  checked.delete(e.id); libSel = null;
  try { await load(); } catch (x) { error ||= x.message; }
  show(h('h2', {}, error ? 'This did not work' : word === 'Go back' ? 'Back to the earlier versions' : 'Done'), h('p.said', {}, error ? sentence(error) : p.changes.slice(0, 6).map(c => `${c.name} ${c.to || 'removed'}`).join(', ') + (p.changes.length > 6 ? ` and ${p.changes.length - 6} more` : '') + '. Restart programs that use this project.'), h('.end', {}, h('button.primary', {onclick: close}, 'Close')));
  if (again && !error) checkEnv(e.id);
}
