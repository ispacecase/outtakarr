// What is really inside each building. Everything here is a fact or a letter somebody wrote; the story is told next to it.
import { h, put, api, cover, clothOf, day, when, many, bytes, oops, say, pick, saved, busy, ago } from './lib.js';
import { openTitle } from './title.js';
import { storyteller } from './teller.js';
import { choose } from './choose.js';

const zone = () => 'zone=' + encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC');
const noon = d => new Date(d + 'T12:00'), long = d => noon(d).toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
const time = t => new Date(t).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' });
const list = xs => xs.length < 2 ? xs.join('') : xs.slice(0, -1).join(', ') + ' and ' + xs.at(-1);
export const workCover = x => { const c = cover(x.row, x.name, true, x); if (x.color) c.style.setProperty('--c', x.color); if (!x.row && x.work) { const i = h('img', { alt: '', loading: 'lazy', src: 'api/street/art?work=' + encodeURIComponent(x.work), onload: () => i.classList.add('in'), onerror: () => i.remove() }); c.append(i); } return c; };

// something that can be picked up and hung in the flat
const keep = (s, x) => h('button', { class: 'link small', type: 'button', onclick: busy(null, async () => {
  const id = 'k' + Date.now().toString(36), n = Object.keys(s.town.flat.stuff).length, it = { kind: x.kind || 'cover', name: x.name, text: x.text || '', row: x.row || '', of: x.of || '', work: x.work || '', pic: x.pic || '', x: 12 + n * 17 % 74, y: 14 + n * 23 % 52, turn: (n * 7 % 9) - 4, big: 1, since: s.street.today };
  await api('town/flat?' + zone(), { ID: id, Put: it }); s.town.flat.stuff[id] = it; say('It is in your flat, over the cinema.');
}) }, 'Take this with me');

function poster(s, x, note, more) {
  return h('li', { class: 'poster' }, h(x.row ? 'button' : 'span', { class: 'case', type: x.row ? 'button' : null, 'aria-label': x.row ? 'Look closer at ' + x.name : null, onclick: x.row ? () => openTitle(x.row, s.ctx) : null }, workCover(x)), h('div', {}, h('p', { class: 'film' }, x.name), note ? h('p', { class: 'soft small' }, note) : null, more));
}
const posters = (s, xs, f) => h('ul', { class: 'posters' }, xs.map(x => poster(s, x, f ? f(x) : x.why || x.note)));

// What is on tonight, big enough to want it.
const bill = (s, xs) => h('ul', { class: 'bill3' }, xs.map(x => h('li', {}, h('button', { class: 'case', type: 'button', 'aria-label': 'Look closer at ' + x.name, onclick: () => openTitle(x.row, s.ctx) }, workCover(x)), h('div', {}, h('p', { class: 'film' }, x.name), x.why ? h('p', {}, x.why) : null))));

export function within(card, id, s, more) {
  const f = inside[id] || inside.square; put(card, h('div', { class: 'room', 'data-in': id }, f(s, more, card)));
}

const inside = {
  cinema(s) {
    const out = h('div'), time = h('input', { type: 'range', min: 20, max: 300, step: 10, value: 110, 'aria-label': 'How long have you got?', oninput: () => tell(), onchange: () => fit() }), much = h('b');
    const tell = () => { const m = +time.value; much.textContent = (m >= 60 ? many(Math.floor(m / 60), 'hour') : '') + (m % 60 ? ' ' + many(m % 60, 'minute') : ''); }; tell();
    const fit = async () => { const bs = await api('town/fit?' + zone(), { Minutes: +time.value }).catch(oops); if (!bs) return; put(out, bs.length ? bs.slice(0, 3).map(b => h('div', { class: 'bill' }, h('p', { class: 'say' }, b.say), posters(s, b.films, x => x.note))) : h('p', { class: 'soft' }, 'Nothing here is that short. You could look at the sea.')); };
    const f = s.town.festival;
    return [h('h2', {}, 'Tonight'), s.street.tonight.length ? [bill(s, s.street.tonight.slice(0, 3)), s.street.tonight.length > 3 ? posters(s, s.street.tonight.slice(3, 9)) : null] : h('p', { class: 'soft' }, 'The board is empty. It fills up once there are films here.'),
      h('h3', {}, 'How long have you got?'), h('div', { class: 'howlong' }, time, much), out,
      f ? [h('h3', {}, (f.nth > 1 ? `The ${f.nth}${['th', 'st', 'nd', 'rd'][f.nth % 100 > 10 && f.nth % 100 < 14 ? 0 : f.nth % 10] || 'th'} ` : '') + f.name), h('p', { class: 'soft' }, `${f.open ? 'On now, until' : 'From Friday to'} ${noon(f.to).toLocaleDateString(undefined, { weekday: 'long' })}. ${f.say}`), posters(s, f.films, x => x.year), f.slip?.length ? h('p', { class: 'slip' }, 'Also, too late for the printer: ' + list(f.slip.map(x => x.name)) + '.') : null, f.went?.length ? h('p', { class: 'soft' }, `You saw ${list(f.went)}.`) : null, keep(s, { kind: 'programme', name: f.name, text: f.films.map(x => x.name).join('\n') })] : null,
      s.town.programmes.length ? h('details', {}, h('summary', {}, 'Programmes of festivals that are over'), h('ul', { class: 'plainlist' }, s.town.programmes.map(p => h('li', {}, h('b', {}, p.name), ` ${day(noon(p.from))}. ${p.went?.length ? 'You saw ' + list(p.went) + '.' : ''}`)))) : null];
  },
  station(s) {
    const board = (name, ts, none) => h('div', { class: 'board' }, h('h3', {}, name), ts.length ? h('ul', {}, ts.map(t => h('li', {}, h('span', { class: 'at' }, t.at ? new Date(t.at).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric' }) : ''), t.row ? h('button', { type: 'button', class: 'film', onclick: () => openTitle(t.row, s.ctx) }, t.name) : h('span', { class: 'film' }, t.name), h('span', { class: 'state' }, t.state), t.why ? h('small', {}, t.why) : null))) : h('p', {}, none));
    return [h('h2', {}, 'The station'), board('Arrivals', s.town.arrivals, 'Nothing on the line. You can hear the rails cooling.'), board('Departures', s.town.departures, 'Nobody is leaving.'), s.town.departures.length ? h('p', {}, h('a', { href: '#/soon' }, 'There is still time to stop them')) : null];
  },
  books: s => shelfOf(s, 'book', 'The bookshop', 'There are no books here yet. The bookseller is reading the back of a packet of tea.'),
  records: s => shelfOf(s, 'music', 'The record shop', 'There is no music here yet. The racks are very good racks.'),
  hotel(s) {
    const q = h('input', { type: 'search', placeholder: 'Whose room?', 'aria-label': 'Whose room?', oninput: () => look() }), out = h('div'); let t;
    const look = () => { clearTimeout(t); t = setTimeout(async () => { if (q.value.trim().length < 2) return put(out); const xs = await api('trail/find?q=' + encodeURIComponent(q.value)).catch(() => []); put(out, h('ul', { class: 'posters' }, xs.slice(0, 8).map(x => poster(s, x, x.year, s.game.at ? h('button', { class: 'link small', type: 'button', onclick: async () => { if (s.game.at !== 'corridor') await s.go('go to corridor'); s.go('knock at ' + x.name); } }, 'Knock') : null)))); }, 250); };
    const st = s.street.strings || [];
    return [h('h2', {}, 'The hotel'), h('p', { class: 'soft' }, 'There is a room for everything you have, and there are doors between rooms that have something to do with each other.'), q, out, st.length ? [h('h3', {}, 'What keeps coming back'), st.map(x => string(s, x))] : null];
  },
  square(s) {
    const c = s.town.counts.map(x => many(x.n, { movie: 'film', show: 'show', music: 'artist', book: 'book' }[x.kind]));
    return [h('h2', {}, 'The square'), h('p', {}, c.length ? `${list(c)} live in this town.` : 'Nobody has moved in yet.', s.town.thirteen ? ` ${s.town.thirteen} The clock struck thirteen.` : ''), s.town.marquee ? h('p', { class: 'soft' }, `The ${s.town.marquee} has come off the cinema again. Fewer things here begin with it than with any other letter.`) : null,
      h('ul', { class: 'doors' }, [['What is in your town', 'All of it, or only some of your libraries. Nobody else notices.', () => choose(s)], ['Who tells the story', s.ai?.on ? `The town, and ${s.ai.model} when the town has no words.` : 'The town tells its own. An AI can tell the parts nobody has written.', () => storyteller(s.ctx, s.again)], ['Who can see your evenings', 'Nobody, unless you say so.', () => { location.hash = '#/settings/evenings'; }]].map(([a, b, f]) => h('li', {}, h('button', { type: 'button', onclick: f }, h('b', {}, a), h('span', {}, b)))))];
  },
  kiosk(s) { return paper(s, s.town.paper); },
  museum(s) {
    return [h('h2', {}, 'Municipal Museum of Extremely Specific Things'), s.town.museum.length ? s.town.museum.map(r => h('details', { class: 'gallery' + (r.big ? ' big' : ''), open: s.town.museum[0] === r }, h('summary', {}, r.name), h('p', { class: 'label' }, r.label), h('ul', { class: 'posters' }, r.items.slice(0, 12).map(x => poster(s, x, x.note, keep(s, x)))))) : h('p', { class: 'soft' }, 'Closed until there is something specific.')];
  },
  post(s) {
    const text = h('textarea', { rows: 4, maxlength: 3500, 'aria-label': 'Your letter', placeholder: 'Dear whoever finds this' }), to = h('select', { 'aria-label': 'To' }, h('option', { value: '' }, 'Whoever is next'), h('option', { value: s.ctx.name.toLowerCase() }, 'Me, later'), Object.entries(s.house || {}).map(([k, v]) => h('option', { value: k }, v)));
    const date = h('input', { type: 'date', 'aria-label': 'Until' }), q = h('input', { type: 'search', 'aria-label': 'Which title', placeholder: 'Which title?', oninput: () => find() }), found = h('div', { class: 'found' }); let how = 'in', got = null, t;
    const find = () => { got = null; clearTimeout(t); t = setTimeout(async () => { const xs = q.value.trim().length > 1 ? await api('trail/find?q=' + encodeURIComponent(q.value)).catch(() => []) : []; put(found, xs.slice(0, 5).map(x => h('button', { class: 'chip', type: 'button', onclick: () => { got = x; q.value = x.name; put(found); } }, x.name))); }, 250); };
    const where = h('div'), draw = () => put(where, how === 'in' ? [q, found] : date);
    draw();
    const send = h('button', { class: 'btn main', onclick: busy(null, async () => { if (how === 'in' && !got) return say('Pick the title it should lie in.'); await api('town/letter?' + zone(), { to: to.value, text: text.value, open: how === 'day' ? date.value : '', row: how === 'in' ? got.row || '' : '', work: how === 'in' ? got.work || '' : '' }); say('It is in the post.'); s.again(); }) }, 'Post it');
    return [h('h2', {}, 'The post office'), s.town.post.length ? s.town.post.map(l => h('article', { class: 'letter' + (l.shut ? ' shut' : '') }, h('p', { class: 'soft small' }, l.mine ? `From you${l.to && l.to !== s.ctx.name.toLowerCase() ? ' to ' + (s.house[l.to] || l.to) : ''}` : 'From ' + (s.house[l.from] || 'somebody who has moved away'), l.name ? [', left in ', h('span', { class: 'film' }, l.name)] : null, `. ${day(l.at)}.`), l.shut ? h('p', {}, `Sealed until ${long(l.open)}.`) : h('p', { class: 'hand' }, l.text), h('button', { class: 'link small', onclick: busy(null, async () => { await api('town/letter?' + zone(), { ID: l.id, Away: true }); s.again(); }) }, l.mine && !l.got ? 'Take it back' : 'Put it away'))) : h('p', { class: 'soft' }, 'Nothing for you today.'),
      h('details', {}, h('summary', {}, 'Write a letter'), h('div', { class: 'write' }, h('p', { class: 'soft small' }, 'It can lie in a film, a book or a record until somebody puts that on, or stay sealed until a day you choose.'), text, h('label', {}, 'To ', to), pick('When it is found', how, [['in', 'In a title'], ['day', 'On a day']], v => { how = v; draw(); }), where, h('p', { class: 'bar' }, send)))];
  },
  shut: s => [h('h2', {}, 'This shop is shut'), h('p', { class: 'soft' }, 'There is a card in the door. It says BACK SOON, and the ink has gone brown.')],
  laundrette: laundry,
  promenade(s) {
    const t = s.town.tide, f = s.town.folk;
    return [h('h2', {}, 'The promenade'), t.known ? [h('p', {}, `The sea is as high as your drive is full: ${t.level} of a hundred. ${bytes(t.total - t.used)} of ${bytes(t.total)} is still dry.`), t.pools.length > 1 ? h('ul', { class: 'plainlist' }, t.pools.map(p => h('li', {}, h('b', {}, p.name), ` ${bytes(p.free)} of ${bytes(p.total)} free`))) : null] : h('p', { class: 'soft' }, 'Nobody has been able to measure the sea yet.'),
      h('p', { class: 'bar' }, h('a', { class: 'btn', href: '#/shelf' }, 'See what could go out with the tide')),
      f.length ? [h('h3', {}, 'Still where you left them'), h('ul', { class: 'plainlist' }, f.slice(0, 12).map(x => h('li', {}, x.row ? h('button', { class: 'film asname', type: 'button', onclick: () => openTitle(x.row, s.ctx) }, x.name) : h('span', { class: 'film' }, x.name), ` minute ${x.minute}${x.of ? ' of ' + x.of : ''}`)))] : null];
  },
  pier: s => [h('h2', {}, `${s.town.pier.planks} planks`), h('p', {}, 'By an old law the pier has one for each letter of the longest title in town, spaces included. At present that is ', h('span', { class: 'film' }, s.town.pier.title), '.')],
  end(s) {
    const q = h('input', { type: 'text', 'aria-label': 'Your question', placeholder: 'What should I…', maxlength: 200 }), out = h('div');
    return [h('h2', {}, 'He knows, but he is only half a man'), h('form', { class: 'bar', onsubmit: async e => { e.preventDefault(); try { const f = await api('town/ask?' + zone(), { Q: q.value }); put(out, h('div', { class: 'ticket' }, h('p', { class: 'film' }, f.name), f.note ? h('p', {}, f.note) : null, h('p', { class: 'soft small' }, `Your lucky number is ${f.lucky}.`), keep(s, f))); } catch (x) { oops(x); } } }, q, h('button', { class: 'btn' }, 'Put a penny in')), out];
  },
  boathouse(s) {
    const x = s.harbour, row = l => h('li', {}, h('span', { class: 'at' }, day(l.at)), l.key ? h('button', { type: 'button', class: 'film asname', onclick: () => openTitle('t:' + l.key, s.ctx) }, l.name) : h('span', { class: 'film' }, l.name), l.part ? ' (part of it)' : '', l.home ? `, home again ${day(l.home)}` : '', l.by ? h('small', {}, l.by) : null);
    return [h('h2', {}, 'The boathouse'), h('h3', {}, 'What went out'), x.left.length ? h('ul', { class: 'ledger' }, x.left.slice(0, 30).map(row)) : h('p', { class: 'soft' }, 'The page is ruled, and there is nothing on it.'), x.back.length ? [h('h3', {}, 'What came home'), h('ul', { class: 'ledger' }, x.back.slice(0, 30).map(row))] : null, x.kept.length ? [h('h3', {}, 'Here a long time'), posters(s, x.kept.slice(0, 12).map(k => ({ ...k, row: k.key ? 't:' + k.key : '' })), k => k.year)] : null];
  },
  beach: s => [h('h2', {}, 'The beach'), h('p', { class: 'soft' }, s.town.tide.level < 70 ? 'The water is out. Bring a bucket.' : 'It is down there somewhere, being looked after by the sea.')],
  lighthouse(s) {
    return [h('h2', {}, 'The lighthouse'), h('p', {}, s.game.lit ? 'It is lit. There are islands out there now that were not there before, made of what you have, and there will always be one more.' : 'It has been dark for as long as anybody has been asked.'), s.game.at ? h('p', { class: 'soft' }, `You have ${s.game.reels} of seven reels.`) : null];
  },
  hill: s => [h('h2', {}, s.town.trees === 1 ? 'One tree' : many(s.town.trees, 'tree')), h('p', {}, 'One for each hundred titles. You can see the whole town from here, and it cannot see you.')],
  cat(s) {
    const c = s.town.cat; return [h('h2', {}, 'The cat'), h('p', {}, c.name ? ['It is asleep on ', h('span', { class: 'film' }, c.name), ' this week.'] : 'It is awake, and would rather you did not mention it.'), h('p', { class: 'bar' }, ['cinema', 'books', 'records', 'post', 'bench', 'harbour', 'flat'].filter(p => p !== c.place).map(p => h('button', { class: 'chip', type: 'button', onclick: async () => { await api('town/cat?' + zone(), { Place: p }).catch(oops); s.again(); } }, { cinema: 'Carry it to the cinema', books: 'To the bookshop', records: 'To the record shop', post: 'To the post office', bench: 'To the promenade', harbour: 'To the boathouse', flat: 'Take it home' }[p])))];
  },
  flat, street, back: street,
};

function shelfOf(s, kind, name, none) {
  const n = s.town.counts.find(c => c.kind === kind)?.n, t = s.street.tonight.filter(x => x.kind === kind);
  const stand = h('div', { class: 'stand' }); if (n) api('town/shop?id=' + kind + '&' + zone()).then(vs => put(stand, kind === 'book' ? cases(s, vs) : crate(s, vs))).catch(oops);
  const chair = h('div', { 'aria-live': 'polite' });
  return [h('h2', {}, name), n ? h('p', { class: 'soft' }, kind === 'book' ? [`${many(n, 'book')}, and `, h('button', { class: 'link', type: 'button', onclick: () => sit(s, chair) }, 'a chair'), '.'] : `${many(n, 'artist')}, in an order known to one person.`) : h('p', { class: 'soft' }, none, s.ctx.level >= 3 ? [' ', h('a', { href: '#/settings/programs' }, 'Connect where they are kept')] : null), chair, stand, t.length ? [h('h3', {}, 'One for tonight, perhaps'), posters(s, t)] : null];
}

// Sit down, and there is a book open at a page. One they are in the middle of, if there is one, and never further than they have got.
async function sit(s, chair, not) {
  const vs = (await api('town/shop?id=book&' + zone()).catch(oops) || []).filter(v => v.form !== 'audiobook' && v.row !== not), begun = vs.filter(v => v.part > 0 && !v.done);
  const from = begun.length && Math.random() < .7 ? begun : vs, order = from.toSorted(() => Math.random() - .5).concat(vs).slice(0, 6);
  for (const v of order) {
    const p = await api(`game/media?kind=page&row=${encodeURIComponent(v.row)}&seed=${Math.random().toString(36).slice(2)}`).catch(() => null); if (!p) continue;
    return put(chair, h('div', { class: 'sitting' }, p.pic ? h('img', { class: 'leaf', alt: `A page of ${v.name}`, src: `data:${p.mime};base64,${p.pic}` }) : h('blockquote', { class: 'leaf' }, (p.text || []).map(x => h('p', {}, x))),
      h('p', {}, h('button', { class: 'film asname', type: 'button', onclick: () => openTitle(v.row, s.ctx) }, v.name), v.by ? `, ${v.by}` : ''), h('p', { class: 'bar small' }, h('button', { class: 'link small', type: 'button', onclick: () => sit(s, chair, v.row) }, 'Another book'), h('button', { class: 'link small', type: 'button', onclick: () => put(chair) }, 'Get up'))));
  }
  put(chair, h('p', { class: 'soft' }, 'It is a good chair, but none of these books can be opened from here.'));
}

// Books stand by who wrote them. One that was read has a creased back, one that was left has a ribbon where they left it,
// and one nobody has opened is as stiff as the day it came.
function spine(s, v) {
  let r = 7; for (const c of v.name) r = (r * 31 + c.codePointAt(0)) >>> 0;
  const wide = Math.round(Math.max(28, Math.min(56, 24 + Math.log2(1 + (v.size || 1e6) / (v.form ? 2e7 : 5e5)) * 7))), tall = v.form ? 168 : 178 + r % 44;
  const state = v.done ? 'read' : v.part > 0 ? `${Math.round(v.part * 100)}% read` : 'not opened yet';
  const [r1, g1, b1] = (/^#(..)(..)(..)/.exec(v.color || '') || [0, 0, 0, 0]).slice(1).map(x => parseInt(x, 16) || 0), pale = r1 * .3 + g1 * .59 + b1 * .11 > 150; // gold on cream cannot be read
  const name = v.name.split(/ [([]|[:;] /)[0], by = v.by && wide > 32 ? v.by.split(' ').at(-1) : '', long = tall - 32 - by.length * 6.4; let size = 15.5, lines; // set smaller until it fits, as a printer would
  do { size -= .5; lines = Math.max(1, Math.floor((wide - 4) / (size * 1.05))); } while (size > 9.5 && name.length * size * .47 > lines * long * (lines > 1 ? .82 : 1));
  return h('button', { type: 'button', class: ['spine', v.form || 'pages', pale ? 'pale' : '', v.done ? 'worn' : ''].filter(Boolean).join(' '), title: `${v.name}${v.by ? ', ' + v.by : ''}`, 'aria-label': `${v.name}${v.by ? ' by ' + v.by : ''}, ${state}`, style: { width: wide + 'px', height: tall + 'px', 'margin-top': 236 - tall + 'px', 'margin-bottom': '14px', '--c': v.color || clothOf(v.name) }, onclick: () => openTitle(v.row, s.ctx) },
    h('span', { class: 'film', style: { 'font-size': size + 'px', 'max-width': lines * size * 1.05 + 'px' } }, name), by ? h('small', {}, by) : null, v.part > 0 && !v.done ? h('i', { class: 'ribbon' }) : null);
}
const cases = (s, vs) => [['', null], ['audiobook', 'To listen to'], ['comic', 'Comics']].map(([form, name]) => {
  const xs = vs.filter(v => (v.form || '') === form); if (!xs.length) return null;
  return [name ? h('h3', {}, name) : null, form === 'comic' ? h('div', { class: 'rack' }, xs.map(v => h('button', { type: 'button', class: 'case', 'aria-label': 'Look closer at ' + v.name, onclick: () => openTitle(v.row, s.ctx) }, workCover(v)))) : h('div', { class: 'boards' }, xs.map(v => spine(s, v)))];
});
const crate = (s, vs) => h('div', { class: 'rack crate' }, vs.map(v => h('figure', {}, h('button', { type: 'button', class: 'case', 'aria-label': 'Look closer at ' + v.name, onclick: () => openTitle(v.row, s.ctx) }, workCover(v)), h('figcaption', { class: 'film' }, v.name))));

function paper(s, p) {
  if (!p) return [h('h2', {}, 'The kiosk'), h('p', { class: 'soft' }, 'There is only a paper when there is news.')];
  const it = x => h('article', {}, h('h3', {}, x.head), h('p', {}, x.text)), back = async id => { const o = await api('town/paper?' + zone() + '&id=' + encodeURIComponent(id)).catch(oops); if (o) { const e = document.querySelector('.sheetpaper'); e.replaceWith(sheetOf(s, o, it)); } };
  return [sheetOf(s, p, it), p.back?.length ? h('details', {}, h('summary', {}, 'Earlier papers'), h('p', { class: 'bar' }, p.back.map(id => h('button', { class: 'chip', type: 'button', onclick: () => back(id) }, day(noon(id)))))) : null];
}
const sheetOf = (s, p, it) => h('div', { class: 'sheetpaper' }, h('header', {}, h('h2', {}, 'The Evening Tide'), h('p', {}, `${long(p.day)}. Number ${p.no}. High water: ${p.tide}.`)), p.items.map(it), p.poem?.length ? h('div', { class: 'poem' }, h('h3', {}, 'Found on the shelves'), p.poem.map(x => h('p', { class: 'film' }, x.name))) : null, p.yours?.length ? h('div', { class: 'yours' }, h('h3', {}, 'In your copy only'), p.yours.map(it)) : null, keep(s, { kind: 'paper', name: p.items[0]?.head || 'The Evening Tide', text: p.items.map(i => i.head + '\n' + i.text).join('\n\n').slice(0, 3500) }));

// A string is something several evenings turn out to have in common. It can be cut, and nobody asks why.
function string(s, x) {
  return h('div', { class: 'string' }, h('p', {}, h('b', {}, x.name[0].toUpperCase() + x.name.slice(1)), ` ${list([...new Set(x.panes.map(p => p.name))].slice(0, 5))}.`, x.with ? ` ${s.house[x.with] || x.with} too.` : ''), h('p', { class: 'beads', 'aria-hidden': 'true' }, x.panes.slice(-24).map(p => h('i', { style: { '--c': p.color || '#d9a867' }, title: p.name }))), x.next ? h('p', { class: 'soft small' }, 'It could go on with ', h('button', { class: 'film asname', type: 'button', onclick: () => openTitle(x.next.row, s.ctx) }, x.next.name), '. ', h('button', { class: 'link small', type: 'button', onclick: busy(null, async () => { await api('street/down', { ID: x.id }); s.again(); }) }, 'Take this one down')) : null);
}

function street(s, d) {
  if (!s.street.lit) return firstLight(s);
  const by = s.street.panes.filter(p => p.day === d), out = h('div');
  if (d) put(out, by.length ? by.map(p => evening(s, p)) : h('p', { class: 'soft' }, d === s.street.today ? 'Tonight is still dark. Whatever you put on will light it.' : 'Nothing was on that evening.'));
  const ts = s.street.trails || [];
  return [h('h2', {}, d ? long(d) : 'Your evenings'), d ? out : h('p', { class: 'soft' }, `${many(new Set(s.street.panes.filter(p => !p.by).map(p => p.day)).size, 'lit window')}. A house is a month and a window is a day. Look into any of them.`),
    h('h3', {}, 'Where it began'), ts.length ? null : h('p', { class: 'soft small' }, 'An aunt with a record player, a friend with opinions. Open an evening to remember who put you onto something, or start with the person.'), h('ul', { class: 'trails' }, ts.map(t => h('li', {}, h('a', { href: '#/trail/' + t.id }, h('span', { class: 'lampdot', 'aria-hidden': 'true' }), h('b', {}, t.who || t.name || 'A trail'), h('span', { class: 'soft' }, ` ${t.steps.slice(0, 3).map(x => x.name).join(', ')}`)))), h('li', {}, h('a', { href: '#/trail/new' }, h('span', { class: 'lampdot off', 'aria-hidden': 'true' }), ts.length ? 'Somebody new' : 'Start with a person')))];
}

export function evening(s, p) {
  const line = h('input', { type: 'text', maxlength: 390, value: p.line || '', placeholder: 'A line about that evening, for yourself', 'aria-label': 'A line about that evening', onchange: async () => { await api('street/evening', { ID: p.id, Line: line.value }).then(() => { p.line = line.value; say('Written on the sill.'); }).catch(oops); } });
  const more = [p.nth > 1 ? `Your ${p.nth}${['th', 'st', 'nd', 'rd'][p.nth % 100 > 10 && p.nth % 100 < 14 ? 0 : p.nth % 10] || 'th'} evening with it` : null, p.parts?.length ? p.parts.slice(0, 4).join(', ') : null, p.start ? `from ${time(p.start)} to ${time(p.end)}` : null, p.left ? `you stopped with ${many(p.left, 'minute')} to go` : null, p.gone ? 'it has left the house since' : null].filter(Boolean).join(', ');
  return h('article', { class: 'evening', style: { '--c': p.color || null } }, h('div', { class: 'case' }, workCover(p)), h('div', {}, h('p', { class: 'film big' }, p.name), h('p', { class: 'soft' }, more ? more[0].toUpperCase() + more.slice(1) + '.' : ''), p.by ? h('p', {}, `That was ${s.house[p.by] || p.by}'s.`) : [line, h('p', { class: 'bar small' }, p.row ? h('button', { class: 'link small', type: 'button', onclick: () => openTitle(p.row, s.ctx) }, 'Look at it') : null, h('button', { class: 'link small', type: 'button', onclick: busy(null, async () => { await api('street/evening', { ID: p.id, Private: !p.private }); p.private = !p.private; say(p.private ? 'Only you can see it.' : 'Whoever may see your evenings can see it.'); }) }, p.private ? 'Stop hiding it' : 'Keep it to myself'), h('button', { class: 'link small', type: 'button', onclick: busy(null, async () => { await api('street/evening', { ID: p.id, Out: true }); s.again(); }) }, 'Put this window out'))]));
}

function firstLight(s) {
  const out = h('div');
  const dare = async k => { const d = await api('street/dare', { Account: k }).catch(oops); if (!d) return; put(out, h('div', { class: 'dare' }, cover(d.row, d.name, true, d), h('div', {}, h('p', {}, d.kind === 'book' ? 'Open ' : 'Put on ', h('b', { class: 'film' }, d.name), ` in ${d.in} for a moment. That is how the town knows it is you.`), h('p', { class: 'soft small' }, `Any time before ${time(d.until)}. You can stop it as soon as a window lights up here.`))));
    const t = setInterval(async () => { if (!out.isConnected) return clearInterval(t); const x = await api('street?' + zone()).catch(() => null); if (x?.street.lit) { clearInterval(t); s.again(); } }, 5000); };
  return [h('h2', {}, 'The windows are dark'), h('p', {}, 'Pick something and play it for a moment on your TV. That first light will start your street.'), h('p', { class: 'soft' }, 'Your evenings are yours to share, or to keep to yourself.'),
    s.unlit.length ? h('p', { class: 'bar' }, s.unlit.map(u => h('button', { class: 'chip', type: 'button', onclick: () => dare(u.key) }, `I watch as ${u.name}`, u.in ? h('span', { class: 'soft' }, ' ' + u.in) : null))) : h('p', { class: 'soft' }, s.ctx.away ? 'This copy only knows you as home does, so light your first window there. It shows up here by itself.' : s.ctx.level >= 3 ? ['No program here knows who watches what yet. ', h('a', { href: '#/settings/programs' }, 'Connect Plex, Jellyfin or Emby')] : 'No program here knows who watches what yet.'), out];
}

function flat(s) {
  const f = s.town.flat, wall = h('div', { class: 'flatwall', style: { '--paint': f.paint || null } }), save = (id, x) => api('town/flat?' + zone(), { ID: id, Put: x }).catch(oops);
  const hang = ([id, x]) => {
    const e = h('figure', { class: 'stuff ' + x.kind, tabindex: 0, 'aria-label': `${x.name}. Arrow keys move it, plus and minus turn it, Delete takes it down` }, x.pic ? h('img', { src: x.pic, alt: '' }) : x.kind === 'cover' ? workCover(x) : h('div', { class: 'scrap' }, h('b', {}, x.name), x.text ? h('p', {}, x.text.slice(0, 220)) : null)), set = () => { e.style.left = x.x + '%'; e.style.top = x.y + '%'; e.style.transform = `translate(-50%,-50%) rotate(${x.turn}deg) scale(${x.big})`; }; set();
    e.onpointerdown = ev => { ev.preventDefault(); e.focus({ preventScroll: true }); e.setPointerCapture(ev.pointerId); const b = wall.getBoundingClientRect(); e.onpointermove = m => { x.x = Math.max(0, Math.min(100, (m.clientX - b.left) / b.width * 100)); x.y = Math.max(0, Math.min(100, (m.clientY - b.top) / b.height * 100)); set(); }; e.onpointerup = e.onpointercancel = () => { e.onpointermove = e.onpointerup = null; save(id, x); }; };
    e.onkeydown = k => { const d = { ArrowLeft: [-2, 0], ArrowRight: [2, 0], ArrowUp: [0, -2], ArrowDown: [0, 2] }[k.key]; if (d) { x.x = Math.max(0, Math.min(100, x.x + d[0])); x.y = Math.max(0, Math.min(100, x.y + d[1])); } else if (k.key === '+' || k.key === '=') x.turn += 3; else if (k.key === '-') x.turn -= 3; else if (k.key === 'Delete' || k.key === 'Backspace') { delete f.stuff[id]; api('town/flat?' + zone(), { ID: id, Out: true }).catch(oops); e.remove(); return; } else return; k.preventDefault(); set(); save(id, x); };
    e.onwheel = w => { w.preventDefault(); x.big = Math.max(.4, Math.min(3, x.big * (w.deltaY < 0 ? 1.06 : .94))); set(); clearTimeout(e.t); e.t = setTimeout(() => save(id, x), 400); }; return e;
  };
  put(wall, Object.entries(f.stuff).map(hang));
  const paint = h('input', { type: 'color', value: f.paint || '#6b5a72', 'aria-label': 'Paint', onchange: async () => { await api('town/flat?' + zone(), { Paint: paint.value }).catch(oops); f.paint = paint.value; wall.style.setProperty('--paint', paint.value); } });
  return [h('h2', {}, 'Your flat'), wall, h('p', { class: 'soft small' }, Object.keys(f.stuff).length ? 'Drag things about, scroll to make them larger. Nobody else ever moves anything in here.' : 'It is empty. Wherever something says “Take this with me”, it ends up on this wall.'), h('p', { class: 'bar' }, h('label', { class: 'paint' }, paint, ' Paint'), h('button', { class: 'btn', type: 'button', onclick: async () => { await api('town/flat?' + zone(), { Lamp: !f.lamp }).catch(oops); s.again(); } }, f.lamp ? 'Put the lamp out' : 'Leave a lamp on'))];
}

// Two covers go in, and come out wearing each other's colors.
function laundry(s) {
  const all = [...new Map([...s.street.tonight, ...s.street.ahead, ...s.town.museum.flatMap(r => r.items)].filter(x => x.row).map(x => [x.row, x])).values()], two = [all[0], all[1]], out = h('div', { class: 'line' }), pair = h('div', { class: 'pair' });
  const any = i => { two[i] = all[Math.floor(Math.random() * all.length)]; draw(); }, img = x => new Promise((ok, no) => { const i = new Image(); i.onload = () => ok(i); i.onerror = no; i.src = 'api/art?row=' + encodeURIComponent(x.row); });
  const draw = () => put(pair, two.map((x, i) => h('button', { type: 'button', class: 'drum', 'aria-label': `${x.name}. Put in something else`, onclick: () => any(i) }, workCover(x))));
  if (all.length < 2) return [h('h2', {}, 'The laundrette'), h('p', { class: 'soft' }, 'You need two things to wash.')];
  draw();
  const wash = h('button', { class: 'btn main', type: 'button', onclick: busy(null, async () => {
    const px = async x => { const c = h('canvas', { width: 200, height: 300 }), g = c.getContext('2d', { willReadFrequently: true }); try { const i = await img(x), k = Math.max(200 / i.width, 300 / i.height); g.drawImage(i, 100 - i.width * k / 2, 150 - i.height * k / 2, i.width * k, i.height * k); } catch { throw new Error(`${x.name} has no cover to wash.`); } return { c, g, d: g.getImageData(0, 0, 200, 300) }; };
    const [a, b] = await Promise.all(two.map(px)), look = d => { const m = [0, 0, 0], v = [0, 0, 0], n = d.data.length / 4; for (let i = 0; i < d.data.length; i += 4) for (let j = 0; j < 3; j++) m[j] += d.data[i + j] / n; for (let i = 0; i < d.data.length; i += 4) for (let j = 0; j < 3; j++) v[j] += (d.data[i + j] - m[j]) ** 2 / n; return { m, v: v.map(Math.sqrt) }; }, A = look(a.d), B = look(b.d);
    const dye = (p, from, to) => { for (let i = 0; i < p.d.data.length; i += 4) for (let j = 0; j < 3; j++) p.d.data[i + j] = (p.d.data[i + j] - from.m[j]) * Math.min(3, to.v[j] / (from.v[j] || 1)) + to.m[j]; p.g.putImageData(p.d, 0, 0); return p.c.toDataURL('image/jpeg', .8); };
    const pics = [dye(a, A, B), dye(b, B, A)]; put(out, pics.map((p, i) => h('figure', {}, h('img', { src: p, alt: `${two[i].name}, in the colors of ${two[1 - i].name}` }), keep(s, { kind: 'washed', name: two[i].name, pic: p }))));
  }) }, 'Wash them together');
  return [h('h2', {}, 'The laundrette'), h('p', { class: 'soft' }, 'There is a sign about mixing colors. Click a machine to put in something else.'), pair, h('p', { class: 'bar' }, wash), out];
}
