// Keep everything, in less room. What counts as heavy is measured against the rest of this shelf: the bar shows what
// a title takes for each hour it plays, and where the bar turns brass is where the others like it stop.
import { h, put, add, api, bytes, many, cover, sheet, ago, up, oops, steady } from './lib.js';
import { press, pressing } from './press.js';
import { openTitle } from './title.js';
import { review, confirmPlan } from './review.js';

let tongue; try { tongue = new Intl.DisplayNames(undefined, { type: 'language' }); } catch { /* codes will do */ }
export const lang = c => { try { return tongue?.of(c) || c; } catch { return c; } };
const res = r => r >= 2160 ? '4K' : r ? r + 'p' : '';
const spoken = a => a?.length ? a.map(lang).join(', ') : '';

export async function smaller(row, title, ctx) {
  const s = sheet(title, 'What could take its place', cover(row, title));
  put(s.body, h('p', { class: 'soft', role: 'status' }, 'Asking what is out there. This can take a minute.'));
  const self = () => h('section', { class: 'sect' }, h('h2', {}, 'Or keep your own file, and make it smaller'), h('p', { class: 'soft' }, 'Nothing is downloaded. It takes time, and some quality is lost for good. You see how much before you say yes.'), h('div', { class: 'bar' }, h('button', { class: 'btn', onclick: () => { s.close(); press([row], title, ctx, cover(row, title)); } }, 'See what comes of it')));
  let o; try { o = await api('slim/offers?row=' + encodeURIComponent(row)); } catch (e) { return put(s.body, h('p', { class: 'verdict mid' }, up(e.message)), self()); }
  const have = o.have[0], most = o.size;
  const card = (r, mine) => h('li', { class: 'offer' + (mine ? ' mine' : '') },
    h('div', { class: 'scale', 'aria-hidden': 'true' }, h('i', { style: { width: Math.max(1.5, r.size / most * 100) + '%' } })),
    h('div', {}, h('b', { class: 'big' }, bytes(r.size)), h('span', { class: 'soft' }, mine ? ' is what you have now' : ` saves ${bytes(most - r.size)}`)),
    h('div', { class: 'small' }, [res(r.resolution), r.edition, spoken(r.langs || r.audio), r.usenet ? 'from Usenet' : r.seeders == null || mine ? '' : r.seeders ? `${many(r.seeders, 'person', 'people')} sharing it` : 'nobody is sharing it now'].filter(Boolean).join(', ')),
    r.title ? h('div', { class: 'path small soft' }, r.title) : null, r.doubt ? h('div', { class: 'warn small' }, up(r.doubt)) : null,
    mine ? null : h('button', { class: 'btn', onclick: () => { s.close(); confirmPlan('preview/swap', { Row: row, Get: r.id }, title, 'Fetch this one', ctx); } }, 'Choose this one'));
  put(s.body, h('p', {}, o.releases.length ? `${o.in} found ${many(o.releases.length, 'smaller version')}. Yours stays put until the new one is here, plays, and you say so.` : `${o.in} found nothing smaller${o.bigger ? `, only ${many(o.bigger, 'version')} the same size or bigger` : ''}.`),
    h('ul', { class: 'offers' }, card({ size: o.size, resolution: have.resolution, edition: have.edition, audio: have.audio }, true), o.releases.map(r => card(r))), self());
}

const back = (s, ctx) => confirmPlan('preview/swap', { Back: s.id }, s.name, s.state === 'fetching' || s.state === 'stuck' ? 'Call it off' : 'Put the old one back', ctx);
const drop = (s, ctx) => confirmPlan('preview/bin', { kind: 'empty', op: s.id }, s.name, 'Let the old one go', ctx, true);
const stand = { fetching: 'On its way', placing: 'Moving in', checking: 'Trying it out', ready: 'It plays', worse: 'Not as good', stuck: 'Did not work out' };

function swap(s, ctx) {
  const old = s.old.reduce((n, f) => n + f.size, 0), save = bytes(old - s.release.size), going = ['fetching', 'placing', 'checking'].includes(s.state);
  return h('div', { class: 'finding' }, cover(s.row, s.name), h('div', {}, h('h3', { class: 'film' }, s.name), h('p', {}, h('b', { class: s.state === 'ready' ? 'good' : going ? '' : 'bad' }, stand[s.state] + '. '), up(s.note || '')), h('p', { class: 'small soft' }, `${bytes(old)} becomes ${bytes(s.release.size)}. Started ${ago(s.at)}.`)),
    h('div', { class: 'acts' }, s.state === 'ready' ? h('button', { class: 'btn main', onclick: () => drop(s, ctx) }, `Let the old one go`) : null, s.state !== 'placing' ? h('button', { class: 'btn' + (s.state === 'worse' ? ' main' : ''), onclick: () => back(s, ctx) }, s.state === 'fetching' ? 'Call it off' : s.state === 'stuck' ? 'Close this' : 'Put the old one back') : null, s.state === 'worse' ? h('button', { class: 'link', onclick: () => drop(s, ctx) }, 'Keep the new one anyway') : null));
}

export async function slim(main, ctx) {
  let live = true, seen = ''; const chosen = new Map();
  const tray = () => ctx.tray(chosen.size ? [h('div', {}, h('b', {}, many(chosen.size, 'chosen', 'chosen')), h('div', { class: 'soft small' }, `${bytes([...chosen.values()].reduce((n, b) => n + b.size, 0))} now`)), h('div', { class: 'end' }, h('button', { class: 'btn', onclick: () => { chosen.clear(); seen = ''; draw(); } }, 'Clear'), h('button', { class: 'btn main', onclick: () => press([...chosen.keys()], chosen.size === 1 ? [...chosen.values()][0].title : many(chosen.size, 'title'), ctx) }, 'Make them smaller here'))] : null); ctx.leave(() => live = false);
  const draw = async () => {
    const [d, w] = await Promise.all([api('slim'), api('press')]), sig = JSON.stringify([d.swaps.map(s => [s.id, s.state, s.note]), w]); if (!live) return;
    if (d.swaps.some(s => ['fetching', 'placing', 'checking'].includes(s.state)) || w.items.some(x => ['queued', 'working', 'made', 'placing', 'settling'].includes(x.state))) setTimeout(() => live && draw().catch(oops), 4000);
    if (sig === seen) return; seen = sig;
    const going = new Set(w.items.flatMap(x => x.rows)); d.bulky = d.bulky.filter(b => !going.has(b.row));
    const over = d.bulky.reduce((n, b) => n + b.saves, 0), top = Math.max(...d.bulky.map(b => b.hourly), 1);
    steady(main, () => put(main, h('h1', {}, over > 1e8 ? `${bytes(over)} without losing a title.` : 'Nothing here is heavier than it should be.'),
      h('p', { class: 'lead' }, over > 1e8 ? 'These take far more room for each hour than the rest of your shelf. The first part of each line is what is usual for you.' : 'Every title takes about as much room for each hour as the others like it. If you want less anyway, open a title and choose “Look for a smaller version”.'),
      pressing(w, ctx),
      d.swaps.length ? h('section', { class: 'sect' }, h('h2', {}, 'Changing places'), d.swaps.map(s => swap(s, ctx))) : null,
      d.bulky.length ? h('section', { class: 'sect' }, h('h2', {}, 'The heavy ones'), h('ul', { class: 'heavies' }, d.bulky.map(b => h('li', {}, h('label', { class: 'grab' }, h('input', { type: 'checkbox', 'aria-label': `Choose ${b.title}${b.part ? ' ' + b.part : ''}`, checked: chosen.has(b.row), onchange: e => { e.target.checked ? chosen.set(b.row, b) : chosen.delete(b.row); tray(); } }), cover(b.row, b.title)),
        h('div', { class: 'who' }, h('button', { class: 'name film', onclick: () => openTitle(b.row, ctx) }, b.title), h('span', { class: 'small soft' }, [b.part || b.year, res(b.res), bytes(b.size)].filter(Boolean).join(', '))),
        h('div', { class: 'weight' }, h('div', { class: 'strip', role: 'img', 'aria-label': `${bytes(b.hourly)} an hour, against ${bytes(b.usual)} for your others` }, h('i', { style: { width: b.usual / top * 100 + '%' } }), h('i', { class: 'over', style: { width: (b.hourly - b.usual) / top * 100 + '%' } })), h('span', { class: 'small' }, `${bytes(b.hourly)} an hour`, h('span', { class: 'soft' }, `, usually ${bytes(b.usual)}`))),
        h('button', { class: 'btn', onclick: () => smaller(b.row, b.title, ctx) }, 'Find a smaller one')))),
        d.bulky.some(b => b.seeding) ? h('p', { class: 'small soft' }, 'Some of these are still being seeded from the same file. The room comes back once that download goes too.') : null) : null,
      d.twice.length ? h('section', { class: 'sect' }, h('h2', {}, 'More than one version'), h('p', { class: 'soft', style: { 'max-width': '62ch' } }, 'Different cuts, sizes or languages of the same thing. They may all be there for a reason, so nothing is suggested. Pick one if you can do without it.'),
        d.twice.map(t => h('div', { class: 'finding' }, cover(t.row, t.title), h('div', {}, h('h3', { class: 'film' }, t.title, t.part ? ` ${t.part}` : ''), h('ul', { class: 'plain versions' }, t.files.map(f => h('li', {}, h('b', {}, bytes(f.size)), h('div', {}, [res(f.res), f.edition, f.quality, spoken(f.audio)].filter(Boolean).join(', '), h('div', { class: 'path small soft' }, f.shown)), h('button', { class: 'link', onclick: () => review({ rows: [f.row], jobs: 'keep', copies: ['download', 'library', 'other'], manager: 'leave', refresh: true }, ctx) }, 'Do without it')))))))) : null)); tray();
  };
  await draw();
}
