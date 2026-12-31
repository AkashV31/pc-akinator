'use strict';
// Everything that opens in a dialog, including confirming a removal.

function show(...kids) { const d = $('dialog'); d.replaceChildren(...kids.flat(9).filter(Boolean)); if (!d.open) d.showModal(); }
const close = () => $('dialog').close();
function alertBox(title, text) { show(h('h2', {}, title), h('p', {}, sentence(text)), h('.end', {}, h('button.primary', {onclick: close}, 'Close'))); }
const sentence = t => t.charAt(0).toUpperCase() + t.slice(1); // messages from the app start in lower case
function packages(r) {
  show(h('h2', {}, 'Packages that were in ' + r.name), h('p', {}, 'Save these lines as requirements.txt, then run pip install -r requirements.txt.'), h('textarea', {rows: 12, readOnly: true, value: r.packages.join('\n'), cols: 60}), h('.end', {}, h('button.primary', {onclick: close}, 'Close')));
}
function confirmRemove(list) {
  let mode = 'trash';
  const care = list.filter(i => i.safety === 'careful'), bin = S.windows ? 'Recycle Bin' : 'Trash', ollama = list.some(i => i.via === 'ollama');
  // Duplicated files of which this would remove every copy that is left.
  const going = new Set(list.map(i => i.id)), lost = (S.scan.dups || []).filter(d => d.kind === 'model' && d.copies.some(c => going.has(c.item)) && !d.copies.some(c => byId(c.item) && !going.has(c.item)));
  const last = i => lost.some(d => d.copies.some(c => c.item === i.id));
  const opt = (v, a, b) => h('label.opt', {}, h('input', {type: 'radio', name: 'mode', checked: v === mode, onchange: () => { mode = v; }}), h('span', {}, h('strong', {}, a), h('br'), h('span.soft', {}, b)));
  show(h('h2', {}, `Remove ${many(list.length, 'item')}, ${bytes(total(list))}?`),
    care.length > 0 && h('.note', {}, `${many(care.length, 'item')} marked "Check first" may be impossible to get back: ${care.slice(0, 4).map(i => i.name).join(', ')}${care.length > 4 ? ' and more' : ''}.`),
    lost.length > 0 && h('.note', {}, h('b', {}, 'No copy would be left'), ` of ${lost.slice(0, 4).map(d => d.name).join(', ')}${lost.length > 4 ? ' and more' : ''}. To keep one, untick it.`),
    h('.scroll', {}, list.map(i => h('.ln', {}, h('span', {}, h('strong', {}, i.name), i.projectName && ' in ' + i.projectName, h('.path', {}, i.path)), h('b.num', {}, bytes(i.size))))),
    opt('trash', 'Move to the ' + bin, 'You can restore it from there. The space is freed when you empty the ' + bin + '.'),
    opt('delete', 'Delete permanently', 'Frees the space now. This cannot be undone.'),
    ollama && h('p.soft', {}, 'Ollama models are always deleted permanently, by Ollama itself.'),
    h('.end', {}, h('button', {onclick: close}, 'Keep everything'), h('button.danger', {onclick: () => runJobs(list.map(i => ({name: i.name, size: i.size, run: () => api('remove', {id: i.id, mode, last: last(i)}), done: () => chosen.delete(i.id)})), 'Removed')}, 'Remove')));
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
async function refreshDocker(quiet) {
  if (dockerBusy) return;
  dockerBusy = true; quiet && (view !== 'docker' || running()) ? side() : render();
  try { docker = await api('docker'); if (S.scan) S.scan.docker = docker; } catch (e) { if (!quiet) alertBox('Docker could not be read', e.message); }
  dockerBusy = false; render();
}
// The background watch: on or off, from which size, and what it noticed.
function watchBox(said) {
  const w = S.watch, sizes = [[5e2 * 2 ** 20, '500 MB'], ...[1, 2, 5, 10].map(n => [n * 2 ** 30, n + ' GB'])];
  let limit = w.limit, signIn = w.signIn;
  const set = async on => {
    show(h('h2', {}, on ? 'Turning the watch on' : 'Turning the watch off'), h('p', {role: 'status'}, 'One moment.'));
    try { S.watch = await api('watch', {on, limit, signIn}); side(); watchBox(on ? w.on ? 'Saved.' : 'It is on. You can close this window.' : 'It is off.'); }
    catch (e) { alertBox('This could not be changed', e.message); }
  };
  show(h('h2', {}, 'Watch for big downloads'),
    said ? h('p', {role: 'status'}, h('b', {}, said)) : h('p', {}, h('span.tag' + (w.on ? '.good' : ''), {}, w.on ? 'On' : 'Off'), w.on && !w.checked.startsWith('0001') && ' Last checked ' + when(w.checked)),
    h('p', {}, `PC Akinator can stay on after you close its window, as a small icon ${S.mac ? 'in the menu bar' : 'next to the clock'}. It tells you when a project or an app has grown a lot.`),
    h('p.soft', {}, 'It only looks, and removes nothing. It scans when much free space is gone, and every six hours.' + (S.windows || S.mac ? '' : ' Containers of Docker on Linux are not included. If your desktop has no place for icons, you still get the messages.')),
    h('.ln.set', {}, h('label', {htmlFor: 'grow'}, 'Tell me about growth of'), h('select', {id: 'grow', 'data-k': 'grow', onchange: e => { limit = +e.target.value; }}, sizes.map(([n, t]) => h('option', {value: n, selected: n === limit}, t + ' or more')))),
    h('label.opt', {}, h('input', {type: 'checkbox', checked: signIn, onchange: e => { signIn = e.target.checked; }}), h('span', {}, 'Start it when I sign in to this computer')),
    w.news.length > 0 && [h('h3', {}, 'What it noticed'), h('.scroll', {}, w.news.map(n => h('.ln', {}, h('span', {}, h('strong', {}, n.name), h('.path', {}, n.text), h('small.soft', {}, when(n.time))), h('b.num', {}, '+' + bytes(n.size)))))],
    h('.end', {}, h('button', {onclick: close}, 'Close'), w.on && h('button', {onclick: () => set(false)}, 'Turn off'), h('button.primary', {onclick: () => set(true)}, w.on ? 'Save' : 'Turn on')));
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
