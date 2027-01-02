'use strict';
// Turns the scan into bubbles that open into each other.

const edited = p => new Date(p.lastActive).getFullYear() > 1980 ? ago(p.lastActive) : '';
const isOld = p => p && edited(p) && Date.now() - new Date(p.lastActive) > 60 * 864e5;
const when = t => new Date(t).toLocaleString([], {dateStyle: 'medium', timeStyle: 'short'});
const running = () => docker && docker.running;
const lead = l => byCat(l).sort((a, b) => b[1] - a[1])[0]?.[0] || 'system';
const by = (l, f) => { const g = new Map(); for (const i of l) { const k = f(i); g.has(k) ? g.get(k).push(i) : g.set(k, [i]); } return [...g]; };

// A bubble is {k, name, size, cat, kids}. An item's bubble has `it`, and a
// folder's bubble has `from` and `rel`; their contents are read when opened.
const node = (k, name, kids, more) => ({k, name, kids: few(kids.sort((a, b) => b.size - a.size), k), size: total(kids), ...more});
// Keeps a view readable: what is too small to see goes into bubbles that can be
// opened. One bubble "12 smaller" is enough while it stays a side matter.
function few(l, k) {
  const all = total(l), most = l.length > 100 ? 60 : 100, least = l.length ? Math.min(all * .0035, l[0].size / 20) : 0, seen = l.filter((n, i) => i < most && n.size >= least), rest = l.slice(seen.length);
  if (rest.length < 3) return l;
  if (total(rest) <= l[0].size) return [...seen, {k: k + '…', name: many(rest.length, 'smaller', 'smaller'), size: total(rest), cat: 'none', kids: shelves(rest, k + '…')}];
  const big = l.filter(n => n.size >= all * .03);
  return [...big, ...shelves(l.slice(big.length), k + '…')].sort((a, b) => b.size - a.size);
}
// Groups many small ones by project, or else by how their names start, or else
// from A to Z, so that each is a few clicks away.
function shelves(l, k) {
  if (l.length <= 24) return l;
  const ways = [n => n.it && n.it.projectName || '', n => start(n.name).toLowerCase()];
  for (const way of ways) {
    const got = by(l, way), named = got.filter(g => g[0] && g[1].length > 1), loose = got.filter(g => !named.includes(g)).flatMap(g => g[1]);
    if (got.length < 2 || named.length < 1 || named.length > 45 || loose.length > l.length / 4) continue;
    return [...named.map(([name, x]) => shelf(k + name, `${way === ways[1] ? common(x, name.length) : name} (${x.length})`, x)), ...(loose.length > 3 ? [shelf(k + '?', `Others (${loose.length})`, loose)] : loose)].sort((a, b) => b.size - a.size);
  }
  const sorted = [...l].sort((a, b) => byName(a.name, b.name)), each = Math.max(25, Math.ceil(l.length / 30)), out = [];
  for (let i = 0; i < sorted.length; i += each) {
    const part = sorted.slice(i, i + each);
    out.push(part.length === 1 ? part[0] : shelf(k + i, part[0].name + ' to ' + part.at(-1).name, part));
  }
  return out.sort((a, b) => b.size - a.size);
}
// The owner in "owner/model", or else the first word.
const start = s => (/^[^/]{2,}(?=\/)/.exec(s) || /^[^\d\s/_.:-]{2,}/.exec(s) || [''])[0];
// The whole words that all names start with, at least the first `least` letters.
function common(l, least) {
  const [a, ...more] = l.map(n => n.name), word = c => /[\p{L}\p{N}]/u.test(c || '');
  let n = a.length;
  for (const b of more) { let i = 0; while (i < n && a[i].toLowerCase() === (b[i] || '').toLowerCase()) i++; n = i; }
  while (n > least && (word(a[n - 1]) && [a, ...more].some(b => word(b[n])) || !word(a[n - 1]))) n--;
  return a.slice(0, n);
}
// Takes its colour from what fills most of it.
function shelf(k, name, l) {
  const most = by(l, n => (n.tone || '') + ' ' + n.cat).map(g => [g[1][0], total(g[1])]).sort((a, b) => b[1] - a[1])[0][0];
  return node(k, name, l, {cat: most.cat, tone: most.tone, tip: many(l.length, 'item')});
}
const leaf = (it, name) => ({k: it.id, name: name || it.name, logo: appLogo(it.app), size: it.size, cat: it.category, it, from: it, rel: ''});
const bare = n => ({...n, logo: ''}); // inside an app its logo says nothing new
const plain = n => /^(Everything else|The program itself)$/.test(n);
function appNode(name, l) {
  const own = i => bare(leaf(i, i.projectName && i.category !== 'apps' ? i.projectName + ' ' + i.name : plain(i.name) ? i.path.split(/[\\/]/).at(-1) : '')), groups = by(l, i => i.group || CATS[i.category]);
  const kids = groups.length === 1 && l.length > 1 ? l.map(own) // a bubble in a bubble of the same size says nothing
    : groups.flatMap(([g, x]) => x.length === 1 ? [bare(leaf(x[0], plain(x[0].name) ? g : ''))] : [node('g:' + name + g, g, x.map(own), {cat: lead(x)})]);
  if (name === 'Docker' && linuxDocker()) kids.push({k: 'dock', name: 'Containers and images', size: linuxDocker(), cat: 'system', dock: true});
  return node('app:' + name, name, kids, {cat: l.length ? lead(l) : 'system', tone: l.some(i => i.ai) ? 'ai' : 'dev', app: name, logo: appLogo(name)});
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
    kids = byCat(all).map(([c]) => node('cat:' + c, CATS[c], by(all.filter(i => i.category === c), i => i.app).map(([a, x]) => x.length === 1 ? leaf(x[0], a) : node(c + a, a, x.map(i => bare(leaf(i, i.projectName ? i.projectName + ' ' + i.name : ''))), {cat: c, logo: appLogo(a)})), {cat: c}));
  } else {
    const news = new Set((changes(0)?.fresh || []).map(x => x.it.id)), days = i => (Date.now() - new Date(i.added)) / 864e5, span = [['Today', 1], ['This week', 7], ['This month', 31], ['Last 3 months', 92], ['Last 6 months', 183], ['This past year', 366], ['Older', Infinity]];
    kids = by(all, i => news.has(i.id) ? 'New since last scan' : span.find(s => days(i) < s[1])?.[0] || 'Older').map(([t, l]) => node('t:' + t, t, l.map(i => leaf(i, i.projectName ? i.projectName + ' ' + i.name : plain(i.name) ? i.app : '')), {cat: lead(l)}));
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
