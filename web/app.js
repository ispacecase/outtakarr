import { $, h, put, add, api, ago, clock, say, oops, saved } from './lib.js';
import { town } from './town.js';
import { trail } from './trail.js';
import { shelf } from './shelf.js';
import { library } from './library.js';
import { op, bin, trouble, history } from './places.js';
import { leaving as soon } from './soon.js';
import { slim } from './slim.js';
import { settings } from './settings.js';
import { door, welcome } from './door.js';

const icon = d => { const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); s.setAttribute('viewBox', '0 0 24 24'); s.setAttribute('aria-hidden', 'true'); s.innerHTML = `<path d="${d}" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/>`; return s; };
const rooms = [
  ['town', 'Town', town, 1, 'M3 20h18M5 20v-8l4-3 4 3v8M13 20V8l3-4 3 4v12M8 14h2M16 10v.1M16 14v.1'],
  ['shelf', 'Shelf', shelf, 1, 'M3 20h18M5 20V6h3v14M8 20V4h4v16M14 20l3.5-14 3 .8L17.5 20'],
  ['library', 'Library', library, 1, 'M4 6h16M4 12h16M4 18h10'],
  ['slim', 'Slim down', slim, 2, 'M4 9h16M4 15h16M12 1v5m-2.5-2.5L12 6l2.5-2.5M12 23v-5m-2.5 2.5L12 18l2.5 2.5', 1],
  ['trouble', 'Loose ends', trouble, 2, 'M4 7c6 0 4 10 10 10M20 7c-6 0-4 10-10 10M4 17h2M18 17h2'],
  ['bin', 'Recycle bin', bin, 2, 'M5 7h14M9 7V4h6v3M7 7l1 13h8l1-13'],
  ['history', 'History', history, 2, 'M12 7v5l3 2M4 12a8 8 0 1 0 3-6M4 4v4h4'],
];
let me, last, leaving = [], ver = 0, badge = 0;

const ctx = {
  fields: {}, level: 0, was: false, binDays: 14, how: {}, last: () => last,
  tray(x) { put($('#tray'), x ? h('div', { class: 'tray', role: 'region', 'aria-label': 'Your picks' }, x) : null); },
  home(x) { last = x; ver = x.ver; clock(x.now); ctx.count(x.trouble); }, count(n) { badge = n; nav(); },
  again: () => go(), leave: f => leaving.push(f),
};

function nav() {
  const at = location.hash.split('/')[1] || 'town', mine = rooms.filter(r => r[3] <= ctx.level);
  const link = (r, small) => h('li', {}, h('a', { href: '#/' + r[0], 'aria-current': at === r[0] ? 'page' : null }, small ? icon(r[4]) : null, r[1], r[0] === 'trouble' && badge ? h('span', { class: 'count' }, badge) : null));
  put($('#top'), h('a', { class: 'brand', href: '#/town' }, h('img', { src: 'logo.svg', alt: '' }), 'Outtakarr'), me?.name ? h('nav', { 'aria-label': 'Main' }, h('ul', {}, mine.map(r => link(r)))) : null,
    h('div', { class: 'end' }, me?.demo ? h('span', { class: 'demo' }, 'Demo', h('span', { class: 'wideonly' }, ': nothing here is real')) : null, me?.name ? h('a', { class: 'gear', href: '#/settings', 'aria-label': 'Settings', title: 'Settings', 'aria-current': at === 'settings' ? 'page' : null }, icon('M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.2 2.2M16.2 16.2l2.2 2.2M5.6 18.4l2.2-2.2M16.2 7.8l2.2-2.2')) : null));
  put($('#tabs'), me?.name ? h('ul', {}, mine.filter(r => !r[5]).map(r => link(r, true))) : null);
}

async function go() {
  const [, room = 'town', arg] = location.hash.split('/').map(decodeURIComponent);
  leaving.forEach(f => f()); leaving = []; ctx.tray(null); nav();
  const main = h('div'); put($('#main'), main);
  const r = rooms.find(x => x[0] === room);
  const more = { op: ['Cleanup', op], settings: ['Settings', settings], welcome: ['Setup', welcome], soon: ['Leaving soon', soon], trail: ['A trail', trail] }[room];
  document.title = (r ? r[1] : more ? more[0] : 'Town') + ' | Outtakarr';
  try { if (more && (room !== 'welcome' || ctx.level >= 3)) await more[1](main, ctx, arg); else await (r || rooms[0])[2](main, ctx, arg); }
  catch (e) { put(main, h('div', { class: 'empty' }, h('h2', {}, 'This page could not be shown'), h('p', {}, e.message), h('p', { class: 'bar' }, h('button', { class: 'btn', onclick: go }, 'Try again')))); if (!e.code) console.error(e); }
}

addEventListener('hashchange', () => { document.querySelectorAll('dialog').forEach(d => d.close()); scrollTo(0, 0); go(); });
// On the copy that is away from the files, what home last said is shown while home is out of reach, and it says so.
let apart = null;
addEventListener('asof', e => { if (e.detail === apart) return; apart = e.detail; put($('#asof'), apart ? h('p', { class: 'asof' }, h('b', {}, 'Home is out of reach.'), ` This is how it was ${ago(apart)}. What you decide now happens there once it is back.`) : null); });
addEventListener('signedout', () => location.reload());

async function begin() {
  me = await api('me');
  if (!me.name) { nav(); document.title = 'Outtakarr'; const main = h('div'); put($('#main'), main); return door(main, me, begin); }
  if (me.now) clock(me.now);
  Object.assign(ctx, { level: { viewer: 1, operator: 2, admin: 3 }[me.role] || 0, name: me.name, role: me.role, demo: me.demo, version: me.version, was: me.was, setup: me.setup, away: me.away, binDays: me.binDays, how: me.how });
  ctx.fields = await api('fields');
  if (me.setup && ctx.level >= 3 && !location.hash.startsWith('#/settings')) location.replace('#/welcome');
  await go();
}
begin().catch(e => put($('#main'), h('div', { class: 'empty' }, h('h2', {}, 'Outtakarr is not answering'), h('p', {}, e.message))));
