'use strict';
// The security check of every library that is installed anywhere.

let auditing = false;
async function runAudit() {
  auditing = true; render();
  try { S.audit = await api('packages/audit', {}); } catch (e) { alertBox('Could not check the libraries', e.message); }
  auditing = false; render();
}
const LEVELS = ['critical', 'high', 'moderate', 'low'];
const rank = l => { const n = LEVELS.indexOf(l); return n < 0 ? 2.5 : n; };
const isBad = f => f.problems.some(p => p.malware);
// What was found, one entry for each version of a library: harmful first, then the most serious.
function flagged() {
  if (!S.audit) return [];
  return by(S.audit.findings.filter(f => byId(f.item)), f => f.kind + '|' + f.name + '|' + f.version).map(([k, x]) => ({k, name: x[0].name, version: x[0].version, kind: x[0].kind, problems: x[0].problems, x, bad: isBad(x[0]), worst: Math.min(...x[0].problems.map(p => rank(p.level)))}))
    .sort((a, b) => b.bad - a.bad || a.worst - b.worst || b.problems.length - a.problems.length || a.name.localeCompare(b.name));
}
function auditCard() {
  const a = S.audit, l = flagged(), bad = l.filter(f => f.bad), rest = l.filter(f => !f.bad);
  const line = f => h('li', {}, h('button', {'data-k': 'f' + f.k, onclick: () => findingBox(f)}, h('i.dot.' + (f.bad ? 'go' : 'care')), h('span', {}, h('b', {}, f.name), h('small', {}, `${f.version}, ${many(f.x.length, 'copy', 'copies')}`)), h('small', {}, f.bad ? 'Harmful' : f.worst in LEVELS ? sentence(LEVELS[f.worst]) : many(f.problems.length, 'problem'))));
  return [h('h2.group', {}, 'Security check'),
    h('button.wide' + (a ? '' : '.primary'), {'data-k': 'audit', disabled: auditing, onclick: runAudit}, auditing ? 'Checking…' : a ? 'Check everything again' : 'Check everything'),
    auditing ? h('p', {role: 'status'}, 'Looking up every installed version. This can take a minute.')
      : !a ? h('p.soft', {}, 'Looks for versions that are known to be harmful or to have security problems. It sends the names and versions of your libraries to the security list OSV, and to npm or PyPI.')
      : [h('p', {role: 'status'}, `${when(a.time)}: ${many(a.packages, 'version')} looked up. `, l.length ? '' : h('b', {}, 'No known problems.')),
        a.unread.length > 0 && h('.note', {}, `${many(a.unread.length, 'folder')} could not be read, so ${a.unread.length === 1 ? 'it was' : 'they were'} not checked. Scan again first.`),
        bad.length > 0 && h('.note.stop', {}, many(bad.length, 'harmful library', 'harmful libraries') + ' found. Open ' + (bad.length === 1 ? 'it' : 'each one') + ' to see what to do.'),
        rest.length > 0 && h('p', {}, h('b', {}, many(rest.length, 'version') + (rest.length === 1 ? ' has' : ' have') + ' known security problems.')),
        l.length > 0 && h('ul.names.found', {}, l.slice(0, 200).map(line)), l.length > 200 && h('p.soft', {}, `and ${l.length - 200} more`),
        h('p.soft', {}, 'New problems are published every day, and a library that is not on a list can still be harmful.')]];
}
function findingBox(f) {
  const place = x => { const it = byId(x.item); return h('.ln', {}, h('span', {}, h('strong', {}, envName(it)), x.inner && h('small.soft', {}, ' a copy that another library brought along'), h('.path', {}, it.path + (x.folder ? S.sep + x.folder : ''))),
    isEnv(it) && !x.inner ? h('button', {onclick: () => { close(); openLibs(x.item, f.name); }}, 'Open') : h('button', {onclick: () => api('reveal', {id: x.item, rel: x.folder}).catch(e => alertBox('Could not open the folder', e.message))}, 'Show folder')); };
  const bad = f.problems.filter(p => p.malware), rest = f.problems.filter(p => !p.malware);
  show(h('h2', {}, `${f.name} ${f.version}`),
    bad.length > 0 && [h('.note.stop', {}, h('p', {}, 'This version is on the public list of harmful packages.'), troubles(bad)),
      h('p', {}, 'It may already have run, so removing it is not enough:'),
      h('ol.steps', {}, ['Disconnect this computer from the internet while you clean up.', 'Delete the environment or node_modules folder it is in, and remove the library from the project\'s list.', 'Run a full scan with your virus scanner.', 'From another device, change passwords and replace access keys that were on this computer, such as those in .env files.'].map(t => h('li', {}, t)))],
    rest.length > 0 && [h('p', {}, h('b', {}, many(rest.length, 'known security problem') + ' in this version')), h('.scroll.tall', {}, troubles(rest)), h('p.soft', {}, 'Whether they matter depends on how your project uses the library.')],
    h('h3', {}, 'Where it is'), h('.scroll', {}, f.x.slice(0, 100).map(place)),
    f.x.some(x => x.inner) && h('p.soft', {}, 'Copies that another library brought along go away when that library is updated.'),
    h('.end', {}, h('button.primary', {onclick: close}, 'Close')));
}
