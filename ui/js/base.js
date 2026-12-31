'use strict';
// The start of every script: the app's state, building elements, and calling the server.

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
const byName = new Intl.Collator(undefined, {numeric: true}).compare; // far faster than localeCompare for long lists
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
// Finding one item or project happens thousands of times for each picture.
let index = {};
const indexed = () => index.scan === S.scan ? index : index = {scan: S.scan, items: new Map(items().map(i => [i.id, i])), projects: new Map(S.scan.projects.map(p => [p.path, p]))};
const byId = id => S.scan && indexed().items.get(id);
const projectOf = path => indexed().projects.get(path);
// Draws again when typing pauses.
let pause;
const soon = () => { clearTimeout(pause); pause = setTimeout(render, 130); };
const linuxDocker = () => docker && docker.running && !items().some(i => i.app === 'Docker' && i.category === 'system') ? docker.total : 0;
