'use strict';
// Loads the data, runs scans, and listens to the keyboard and mouse. Must be the last script.

async function load() {
  S = await api('state');
  paint();
  inside = new Map(); compared = new Map(); envs = new Map(); about = new Map();
  docker = S.scan && S.scan.docker;
  chosen = new Set([...chosen].filter(id => items().some(i => i.id === id)));
  render();
  if (S.scanning) watch(); else if (S.scan && (!docker || docker.stale)) refreshDocker(true); // not read since the scan
}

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
  if (S.scan) refreshDocker(true); // can take minutes, so it doesn't hold up the rest
}
document.addEventListener('keydown', e => {
  if (e.key === 'Escape' && view === 'libraries' && libSel && !$('dialog').open) { libSel = null; render(); }
  if ((e.key === 'Escape' || e.key === 'Backspace') && view === 'map' && !$('dialog').open && !/INPUT|SELECT|TEXTAREA/.test(document.activeElement.tagName) && (map.sel || map.path.length)) { const left = map.sel ? null : map.path.pop(); map.sel = null; render(); if (left) refocus = 'b' + left; }
  const typing = /INPUT|SELECT|TEXTAREA/.test(document.activeElement.tagName);
  if (S.scan && !$('dialog').open && (e.key === '/' && !typing || (e.ctrlKey || e.metaKey) && /^[fk]$/i.test(e.key))) { e.preventDefault(); if (view !== 'list') go('list'); const q = document.querySelector('main input[type=search]'); q.focus(); q.select(); }
});
// Says the full name of what is pointed at, or reached with the keyboard.
function tell(t, x, y) {
  const tip = $('tip');
  tip.hidden = !t;
  if (t) { tip.textContent = t.dataset.tip; tip.style.left = Math.max(8, Math.min(x, innerWidth - tip.offsetWidth - 8)) + 'px'; tip.style.top = Math.min(y, innerHeight - tip.offsetHeight - 8) + 'px'; }
}
let pointed;
// A row in the side panel and its bubble light up together.
function pair(over) {
  const k = over && over.dataset.k.slice(1);
  if (k === pointed) return;
  pointed = k;
  document.querySelectorAll('.hint').forEach(x => x.dataset.k.slice(1) !== k && x.classList.remove('hint'));
  if (k) document.querySelectorAll('.names button,.bub').forEach(x => x.dataset.k.slice(1) === k && x.classList.add('hint'));
}
document.addEventListener('pointermove', e => {
  const near = s => e.target.closest && e.target.closest(s);
  tell(near('[data-tip]'), e.clientX + 12, e.clientY + 16);
  pair(near('.names button,.bub'));
});
document.addEventListener('focusin', e => {
  if (!e.target.matches('.bub:focus-visible,.names button:focus-visible')) return;
  const r = e.target.getBoundingClientRect();
  tell(e.target.closest('[data-tip]'), r.left, r.bottom + 6);
  pair(e.target);
});
document.addEventListener('focusout', () => { $('tip').hidden = true; });
// Looks again when the last scan is about a day old, or older than what the watch noticed.
async function freshen() {
  const news = S.watch && S.watch.news[0]; // the watch saw something newer than what is shown
  if (!S.scanning && (!S.scan || Date.now() - new Date(S.scan.time) > 20 * 36e5 || news && new Date(news.time) > new Date(S.scan.time))) await startScan();
}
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
Promise.allSettled([document.fonts.load('750 14px Round'), readLogos()]).then(load).then(freshen).catch(e => $('main').replaceChildren(talk('PC Akinator could not start', e.message)));
