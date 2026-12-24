// How each drive has been filling, and what follows if it goes on. One line a drive, never two scales in one picture.
import { h, put, svg, api, bytes, day, many, now } from './lib.js';

const DAY = 864e5;
const span = d => d < 60 ? many(Math.max(1, Math.round(d)), 'day') : d < 700 ? 'about ' + many(Math.round(d / 30.4), 'month') : 'about ' + many(Math.round(d / 365), 'year');

function picture(t) {
  const W = 720, H = 170, L = 6, R = 6, T = 16, B = 24, ps = t.points.map(p => ({ x: +new Date(p.at), y: p.b - p.a, total: p.b })), end = ps[ps.length - 1];
  const from = ps[0].x, last = end.x, ahead = t.daily == null ? 0 : Math.min(Math.max((last - from) * .4, 14 * DAY), t.full ? Math.max(+new Date(t.full) - last, DAY) : Infinity);
  const top = Math.max(...ps.map(p => p.total)), X = x => L + (x - from) / (last + ahead - from || 1) * (W - L - R), Y = y => T + (1 - y / top) * (H - T - B);
  const line = ps.map((p, i) => (i ? 'L' : 'M') + X(p.x).toFixed(1) + ' ' + Y(p.y).toFixed(1)).join(''), then = Math.min(top, Math.max(0, end.y + (t.daily || 0) * ahead / DAY));
  const s = svg('svg', { viewBox: `0 0 ${W} ${H}`, class: 'chart', role: 'img', 'aria-label': `${t.name}: ${bytes(ps[0].y)} used on ${day(from)}, ${bytes(end.y)} on ${day(last)}, of ${bytes(top)}` });
  const text = (x, y, words, a = 'start') => { const e = svg('text', { x, y, 'text-anchor': a }); e.textContent = words; return e; };
  s.append(svg('path', { class: 'under', d: `${line}L${X(last)} ${Y(0)}L${X(from)} ${Y(0)}Z` }), svg('line', { class: 'full', x1: L, x2: W - R, y1: Y(top), y2: Y(top) }), svg('path', { class: 'was', d: line }));
  if (ahead) s.append(svg('line', { class: 'ahead', x1: X(last), y1: Y(end.y), x2: X(last + ahead), y2: Y(then) }));
  s.append(svg('circle', { class: 'dot', cx: X(last), cy: Y(end.y), r: 4.5 }), text(L, H - 6, day(from)), text(L, 11, bytes(top) + ' in all'));
  if (X(last) > 230) s.append(text(Math.min(X(last), W - 60), H - 6, 'now', 'middle'));
  if (ahead && t.full && +new Date(t.full) <= last + ahead + DAY && X(last + ahead) - X(last) > 120) s.append(text(W - R, H - 6, day(t.full), 'end'));
  const hair = svg('line', { class: 'hair', y1: T, y2: H - B }), tip = h('div', { class: 'tip', hidden: true }), box = h('div', { class: 'plot' }, s, tip);
  s.append(hair); hair.style.display = 'none';
  const near = at => { const r = s.getBoundingClientRect(), x = from + ((at - r.left) / r.width * W - L) / (W - L - R) * (last + ahead - from), p = ps.reduce((a, b) => Math.abs(b.x - x) < Math.abs(a.x - x) ? b : a); show(ps.indexOf(p)); };
  let k = ps.length - 1;
  const show = i => { k = Math.max(0, Math.min(ps.length - 1, i)); const p = ps[k], x = X(p.x); hair.setAttribute('x1', x); hair.setAttribute('x2', x); hair.style.display = ''; tip.hidden = false; put(tip, h('b', {}, bytes(p.y) + ' used'), h('br'), day(p.x)); tip.style.left = Math.min(82, x / W * 100) + '%'; };
  const hide = () => { hair.style.display = 'none'; tip.hidden = true; };
  s.setAttribute('tabindex', '0'); s.addEventListener('pointermove', e => near(e.clientX)); s.addEventListener('pointerdown', e => near(e.clientX)); s.addEventListener('pointerleave', hide); s.addEventListener('blur', hide); s.addEventListener('focus', () => show(ps.length - 1));
  s.addEventListener('keydown', e => { const d = { ArrowLeft: -1, ArrowRight: 1 }[e.key]; if (d) { e.preventDefault(); show(k + d); } });
  return box;
}

function drive(t) {
  const last = t.points[t.points.length - 1], left = t.full ? (new Date(t.full) - now()) / DAY : 0;
  const says = !last ? 'Nothing has been measured yet.' : t.daily == null ? `${bytes(last.a)} free. ${t.days < 2 ? 'The first reading was taken today.' : `Only ${many(t.days, 'day')} of readings so far.`} After a week there is enough to look ahead.`
    : t.full ? `${bytes(last.a)} free, and about ${bytes(t.daily * 7)} more is used every week. At that pace it is full in ${span(left)}, around ${day(t.full)}.` : t.daily > 0 ? `${bytes(last.a)} free. It fills so slowly that it lasts for years.` : `${bytes(last.a)} free, and it is not filling up.`;
  return h('div', { class: 'drive' }, h('h3', {}, t.name), h('p', {}, says), t.points.length > 1 ? picture(t) : null,
    t.daily != null ? h('p', { class: 'small soft' }, `Based on ${many(t.days, 'day')} of readings. The dashed part is only what follows if nothing changes.`) : null,
    t.points.length > 1 ? h('details', { class: 'small' }, h('summary', {}, 'The same as numbers'), h('table', {}, h('thead', {}, h('tr', {}, ['Day', 'Used', 'Free'].map(x => h('th', { scope: 'col' }, x)))), h('tbody', {}, t.points.slice(-60).reverse().map(p => h('tr', {}, h('td', {}, day(p.at)), h('td', {}, bytes(p.b - p.a)), h('td', {}, bytes(p.a))))))) : null);
}

export async function trends(at) {
  const { space, upload } = await api('trends');
  put(at, space.length ? h('section', { class: 'sect' }, h('h2', {}, 'How your room is going'), h('div', { class: 'drives' }, space.map(drive))) : null,
    upload.length ? h('section', { class: 'sect' }, h('h2', {}, 'What seeding gives back'), h('ul', { class: 'plain' }, upload.map(u => h('li', {}, h('b', {}, u.name), ` holds ${bytes(u.kept)} and sent out ${bytes(u.up)} in ${many(u.days, 'day')}. That is ${u.each.toFixed(u.each < 1 ? 2 : 1)} GiB a month for every GiB it holds.`)))) : null);
}
