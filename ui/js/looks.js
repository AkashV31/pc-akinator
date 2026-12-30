'use strict';
// Palettes, and light or dark.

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
