// The town, drawn from the water. Every line of it comes from something true: a house for each month, a window for each
// day, a plank for each letter of the longest title, and a sea that is as high as the drive is full.
export const TALL = 600;
const Q = 392, DEEP = 586; // the top of the quay, and the bottom of the harbor

export function dice(...words) { // falls the same way for the same words, so the town does not move about between visits
  let s = 2166136261; for (const c of words.join('\n')) s = Math.imul(s ^ c.charCodeAt(0), 16777619);
  return () => { s = Math.imul(s ^ s >>> 15, s | 1); s ^= s + Math.imul(s ^ s >>> 7, s | 61); return ((s ^ s >>> 14) >>> 0) / 4294967296; };
}
const x = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
const r1 = n => Math.round(n * 10) / 10;
export function moon(t) { return ((t / 864e5 - 10962.76) / 29.530588 % 1 + 1) % 1; } // 0 is new, a half is full
export function hourName(d) { const n = d.getHours() + d.getMinutes() / 60; return n < 5.5 || n >= 20 ? 'night' : n < 8 ? 'dawn' : n < 17 ? 'day' : 'dusk'; }
export const level = t => Q + 14 + (100 - (t.known ? t.level : 60)) / 100 * (DEEP - Q - 40);

const paints = ['#C2604F', '#D79A54', '#5E8E9B', '#7F9A70', '#B07E97', '#CBB37A', '#7A78A8', '#9A6A54'];
const poly = (ps, c, more = '') => `<path d="M${ps.map(p => r1(p[0]) + ' ' + r1(p[1])).join('L')}Z" class="${c}" ${more}/>`;
const box = (l, t, w, hh, c, more = '') => `<rect x="${r1(l)}" y="${r1(t)}" width="${r1(w)}" height="${r1(hh)}" class="${c}" ${more}/>`;
const text = (l, t, s, c, more = '') => `<text x="${r1(l)}" y="${r1(t)}" class="${c}" ${more}>${x(s)}</text>`;
const wall = p => `style="--p:${p}"`;
// a cut edge is never quite straight
const cut = (r, l, t, w, hh, k = 1.6) => [[l + (r() - .5) * k, t + (r() - .5) * k], [l + w + (r() - .5) * k, t + (r() - .5) * k], [l + w, t + hh], [l, t + hh]];

function lit(l, t, w, hh, on = true, more = '') { return `<g class="${on ? 'lit' : 'pane'}" ${more}>${box(l, t, w, hh, 'glass')}<path class="bars" d="M${l + w / 2} ${t}v${hh}M${l} ${t + hh * .45}h${w}"/></g>`; }
function place(id, name, l, w, body) { return { id, at: l + w / 2, svg: `<g class="place" data-go="${id}" role="button" tabindex="-1" aria-label="${x(name)}"><rect class="hit" x="${r1(l)}" y="150" width="${r1(w)}" height="${Q - 150}"/>${body}</g>` }; }

// a month: a tall house that is also a calendar
function month(key, panes, l, today) {
  const [y, m] = key.split('-').map(Number), r = dice('house', key), days = new Date(y, m, 0).getDate(), first = (new Date(y, m - 1, 1).getDay() + 6) % 7;
  const cols = 7, cw = 12.4, ch = 17, rows = Math.ceil((first + days) / 7), w = cols * cw + 13, top = Q - 43 - rows * ch - 12, p = paints[Math.floor(r() * paints.length)];
  const by = new Map(); for (const a of panes) by.set(a.day, [...(by.get(a.day) || []), a]);
  let s = poly(cut(r, l, top, w, Q - top), 'wall', wall(p));
  const roof = Math.floor(r() * 5), mid = l + w / 2;
  if (roof === 0) s = poly([[l - 4, top + 1], [mid, top - 34 - r() * 12], [l + w + 4, top + 1]], 'roof') + s;
  else if (roof === 1) s = poly([[l - 3, top + 1], [l + 9, top - 22], [l + w - 9, top - 22], [l + w + 3, top + 1]], 'roof') + s + lit(mid - 5, top - 17, 10, 11, false);
  else if (roof === 2) s = poly([[l, top + 1], [l, top - 12], [l + 14, top - 12], [l + 14, top - 24], [l + 28, top - 24], [l + 28, top - 36], [l + w - 28, top - 36], [l + w - 28, top - 24], [l + w - 14, top - 24], [l + w - 14, top - 12], [l + w, top - 12], [l + w, top + 1]], 'wall', wall(p)) + s;
  else if (roof === 3) s = box(l - 3, top - 6, w + 6, 8, 'roof') + `<path class="wire" d="M${l + 18} ${top - 6}v-26M${l + 8} ${top - 28}h20M${l + 12} ${top - 22}h12"/>` + s;
  else s = `<path class="roof" d="M${l - 3} ${top + 1}Q${mid} ${top - 48} ${l + w + 3} ${top + 1}Z"/>` + s;
  if (roof < 2) s = box(l + w * (r() > .5 ? .2 : .72), top - 30, 9, 26, 'roof') + s;
  for (let d = 1; d <= days; d++) {
    const i = first + d - 1, wx = l + 7.5 + i % 7 * cw, wy = top + 9 + Math.floor(i / 7) * ch, k = `${key}-${String(d).padStart(2, '0')}`, a = by.get(k);
    if (k > today) continue;
    if (a) s += `<rect class="eve" data-day="${k}" x="${r1(wx)}" y="${r1(wy)}" width="8.6" height="11.6" style="--c:${a.find(z => z.color)?.color || '#d9a867'}"/>`;
    else s += `<rect class="dark${k === today ? ' tonight' : ''}" ${k === today ? 'data-day="' + k + '"' : ''} x="${r1(wx)}" y="${r1(wy)}" width="8.6" height="11.6"/>`;
  }
  const name = new Date(y, m - 1, 1).toLocaleDateString(undefined, { month: 'long' }), long = name.length * 6.6 + 12, lit1 = [...by.values()].filter(a => a.length).length;
  s += box(mid - 7, Q - 26, 14, 26, 'door') + `<circle class="knob" cx="${mid + 4}" cy="${Q - 12}" r="1.2"/>` + `<g class="plaque"><title>${x(name)} ${y}, ${lit1 === 1 ? '1 evening' : lit1 + ' evenings'}</title>` + box(mid - long / 2, Q - 45, long, 16, 'enamel') + text(mid, Q - 33.2, name, 'month') + '</g>';
  return { w, svg: `<g class="house">${s}</g>` };
}

const lamp = (l, year) => `<g class="post"><path class="iron" d="M${l} ${Q}v-66M${l - 5} ${Q - 66}h10M${l} ${Q - 66}v-3"/><path class="bulb" d="M${l - 4.5} ${Q - 79}h9l-2 11h-5z"/><circle class="halo" cx="${l}" cy="${Q - 74}" r="26"/>${year ? box(l + 3, Q - 60, 27, 12, 'plate') + text(l + 16.5, Q - 51, year, 'year') : ''}</g>`;
const door = (l, w = 17, t = 32) => box(l, Q - t, w, t, 'door') + `<circle class="knob" cx="${l + w - 4}" cy="${Q - t / 2}" r="1.3"/>`;
const sign = (l, t, w, s, c = 'sign') => box(l, t, w, 17, 'board') + text(l + w / 2, t + 12.6, s, c, `textLength="${r1(Math.min(w - 10, s.length * 8.4))}" lengthAdjust="spacingAndGlyphs"`);
const awning = (l, t, w, p) => { let s = ''; const n = Math.round(w / 10), k = w / n; for (let i = 0; i < n; i++) s += `<path d="M${r1(l + i * k)} ${t}h${r1(k)}v12a${r1(k / 2)} 5 0 0 1 ${r1(-k)} 0z" class="${i % 2 ? 'cloth' : 'wall'}" ${wall(p)}/>`; return s; };

function shop(id, name, word, l, w, hh, p, inside, seed) {
  const r = dice(seed || id), t = Q - hh;
  let s = poly(cut(r, l, t, w, hh), 'wall', wall(p)) + box(l - 3, t - 5, w + 6, 7, 'roof');
  for (let i = 0; i < Math.floor(w / 34); i++) s += lit(l + 14 + i * 34, t + 14, 13, 19, r() > .45);
  s += awning(l + 4, Q - 58, w - 8, p) + sign(l + 5, Q - 77, w - 10, word) + `<g class="lit">${box(l + 9, Q - 41, w - 42, 30, 'glass')}</g>` + inside(l + 9, Q - 41, w - 42) + door(l + w - 26);
  return place(id, name, l, w, s);
}

export function draw({ town, panes, tonight, game, now, about }) {
  const at = new Date(now), today = panes.today, out = [], where = {}, L = [];
  let l = 90;
  // the street of evenings, the oldest month farthest away
  const months = new Set(panes.list.map(a => a.day.slice(0, 7))), end = new Date(at); end.setDate(1);
  const from = new Date([...months].sort()[0] ? [...months].sort()[0] + '-01T00:00' : at); const least = new Date(end); least.setMonth(least.getMonth() - 5); if (from > least) from.setTime(+least);
  const by = Map.groupBy ? Map.groupBy(panes.list, a => a.day.slice(0, 7)) : panes.list.reduce((m, a) => m.set(a.day.slice(0, 7), [...(m.get(a.day.slice(0, 7)) || []), a]), new Map());
  let street = '', year = 0; const s0 = l;
  for (const d = new Date(from.getFullYear(), from.getMonth(), 1); d <= end; d.setMonth(d.getMonth() + 1)) {
    if (d.getFullYear() !== year) { year = d.getFullYear(); street += lamp(l + 4, year); l += 36; }
    const k = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`, m = month(k, by.get(k) || [], l, today); street += m.svg; where[k] = l + m.w / 2; l += m.w + 3 + Math.floor(dice('gap', k)() * 9);
  }
  out.push(`<g class="place" data-go="street" role="button" tabindex="-1" aria-label="The street of your evenings">${street}</g>`); where.street = where.back = l - 60; where.back = s0 + 60; l += 26;
  const push = p => { out.push(p.svg); where[p.id] = p.at; };

  { // the hotel, which is much too big
    const w = 190, t = Q - 226, r = dice('hotel'); let s = poly(cut(r, l, t, w, 226), 'wall', wall('#7A78A8')) + poly([[l - 6, t + 1], [l + 16, t - 26], [l + w - 16, t - 26], [l + w + 6, t + 1]], 'roof');
    for (let i = 0; i < 7; i++) for (let j = 0; j < 7; j++) s += lit(l + 12 + i * 25, t + 12 + j * 21, 11, 14, r() > .72);
    s += `<g class="neon">${box(l + w - 3, t + 34, 4, 3, 'iron2')}${box(l + w - 3, t + 146, 4, 3, 'iron2')}${box(l + w + 1, t + 20, 27, 142, 'board')}${[...'HOTEL'].map((c, i) => text(l + w + 14.5, t + 45 + i * 26, c, 'tube' + (c === 'H' ? ' tired' : ''))).join('')}</g>` + box(l + 60, Q - 52, 70, 6, 'roof') + box(l + 66, Q - 46, 3, 46, 'iron2') + box(l + 121, Q - 46, 3, 46, 'iron2') + `<g class="lit">${box(l + 80, Q - 40, 30, 40, 'glass')}</g>`;
    push(place('hotel', 'The hotel. A room for everything you have', l, w + 28, s)); l += w + 46;
  }
  { // the clock tower and the square
    const w = 46, t = Q - 232, a = at.getHours() % 12 * 30 + at.getMinutes() / 2 - 90, b = at.getMinutes() * 6 - 90, c = [l + w / 2, t + 26], hand = (deg, n) => `M${c[0]} ${c[1]}l${r1(Math.cos(deg * Math.PI / 180) * n)} ${r1(Math.sin(deg * Math.PI / 180) * n)}`;
    push(place('square', town.thirteen ? 'The square. The clock has struck thirteen' : 'The square', l, w + 60, poly(cut(dice('tower'), l, t, w, 232), 'wall', wall('#CBB37A')) + poly([[l - 4, t], [l + w / 2, t - 44], [l + w + 4, t]], 'roof') + `<circle class="face" cx="${c[0]}" cy="${c[1]}" r="16"/><path class="hands" d="${hand(a, 9)}${hand(b, 13)}"/>` + lit(l + 17, t + 60, 12, 22) + lit(l + 17, t + 110, 12, 22, false) + door(l + 15) +
      `<g class="tree">${box(l + 74, Q - 40, 5, 40, 'iron2')}<circle cx="${l + 76}" cy="${Q - 58}" r="24" class="crown"/></g>`)); l += w + 76;
  }
  { // the cinema, with the flat over it
    const w = 224, t = Q - 168, list = (tonight || []).slice(0, 3); let s = poly(cut(dice('cinema'), l, t, w, 168), 'wall', wall('#C2604F')) + poly([[l + 62, t + 1], [l + 62, t - 26], [l + 78, t - 26], [l + 78, t - 46], [l + 146, t - 46], [l + 146, t - 26], [l + 162, t - 26], [l + 162, t + 1]], 'wall', wall('#C2604F'));
    s += `<g class="flat" data-go="flat" role="button" tabindex="-1" aria-label="Your flat, over the cinema">${lit(l + 84, t - 36, 22, 28, town.flat.lamp)}${lit(l + 118, t - 36, 22, 28, town.flat.lamp)}</g>`;
    const names = list.map(n => n.name.toUpperCase()), miss = town.marquee && names.join('').includes(town.marquee);
    s += box(l - 10, Q - 126, w + 20, 62, 'canopy') + `<path class="bulbs" d="M${l - 5} ${Q - 122}h${w + 10}M${l - 5} ${Q - 68}h${w + 10}"/>`;
    names.forEach((n, i) => { const k = miss && i === names.findIndex(z => z.includes(town.marquee)) ? n.replace(town.marquee, ' ') : n; s += text(l + w / 2, Q - 106 + i * 16, k.length > 28 ? k.slice(0, 27) + '…' : k, 'letters', `xml:space="preserve"`); });
    if (!names.length) s += text(l + w / 2, Q - 90, 'OPEN', 'letters');
    s += `<g class="lit">${box(l + 74, Q - 46, 76, 46, 'glass')}</g><path class="bars" d="M${l + 93} ${Q - 46}v46M${l + 112} ${Q - 46}v46M${l + 131} ${Q - 46}v46"/>` + box(l + 14, Q - 50, 42, 34, 'frame') + box(l + 168, Q - 50, 42, 34, 'frame');
    if (miss) s += `<g class="fell">${text(l + 38, Q - 1, town.marquee, 'letters fallen', `transform="rotate(-14 ${l + 38} ${Q - 4})"`)}</g>`;
    s += `<path class="moth" d="M0 0c-3-4-7-4-7 0s4 4 7 1c3 3 7 3 7-1s-4-4-7 0z" transform="translate(${l + w - 8} ${Q - 136}) scale(.7)"/>`;
    push(place('cinema', 'The cinema' + (list.length ? '. Tonight: ' + list.map(n => n.name).join(', ') : ''), l - 10, w + 20, s)); where.flat = where.cinema; l += w + 26;
  }
  { // the kiosk
    const w = 52; push(place('kiosk', 'The paper kiosk' + (town.paper?.items?.[0] ? ': ' + town.paper.items[0].head : ''), l, w, box(l + 4, Q - 58, w - 8, 58, 'wall', wall('#7F9A70')) + `<path class="roof" d="M${l - 3} ${Q - 56}Q${l + w / 2} ${Q - 92} ${l + w + 3} ${Q - 56}Z"/><g class="lit">${box(l + 10, Q - 48, w - 20, 20, 'glass')}</g>` + (town.paper && !town.paper.old ? `<g class="papers">${box(l + 9, Q - 25, 14, 16, 'sheet')}${box(l + 27, Q - 25, 14, 16, 'sheet')}</g>` : ''))); l += w + 18;
  }
  { // the museum
    const w = 156, t = Q - 116; let s = poly([[l - 6, t], [l + w / 2, t - 40], [l + w + 6, t]], 'wall', wall('#CBB37A')) + box(l, t, w, 116, 'wall', wall('#CBB37A')) + box(l - 6, t - 2, w + 12, 8, 'roof') + box(l + 8, t + 22, w - 16, 94, 'shade');
    for (let i = 0; i < 6; i++) s += box(l + 8 + i * 26.6, t + 14, 10, 102, 'wall', wall('#CBB37A')); s += text(l + w / 2, t + 1.5 - 12, 'EXTREMELY SPECIFIC THINGS', 'carved', 'textLength="92" lengthAdjust="spacingAndGlyphs"') + `<g class="lit">${box(l + 68, Q - 48, 21, 48, 'glass')}</g>`;
    push(place('museum', 'The Municipal Museum of Extremely Specific Things', l - 6, w + 12, s)); l += w + 22;
  }
  const spines = (a, t, w, k) => { const r = dice(k); let s = ''; for (let i = a + 3; i < a + w - 5;) { const b = 3 + r() * 4, u = 12 + r() * 13; s += box(i, t + 29 - u, b, u, 'spine', wall(paints[Math.floor(r() * 8)])); i += b + .8; } return s; };
  push(shop('books', 'The bookshop', 'BOOKS', l, 112, 150, '#5E8E9B', (a, t, w) => spines(a, t, w, 'books'))); l += 114;
  push(shop('records', 'The record shop', 'RECORDS', l, 118, 172, '#B07E97', (a, t, w) => { let s = ''; for (let i = 0; i < 3; i++) s += `<circle class="disc" cx="${a + 14 + i * 24}" cy="${t + 16}" r="10"/><circle class="wall" ${wall(paints[i * 2])} cx="${a + 14 + i * 24}" cy="${t + 16}" r="3.6"/>`; return s; })); l += 120;
  { // one shop is shut, properly
    const w = 78, t = Q - 118; push(place('shut', 'A shop that is shut', l, w, poly(cut(dice('shut'), l, t, w, 118), 'wall', wall('#9A6A54')) + box(l - 2, t - 4, w + 4, 6, 'roof') + lit(l + 14, t + 14, 13, 19, false) + lit(l + 50, t + 14, 13, 19, false) + box(l + 7, Q - 62, w - 14, 15, 'board') + box(l + 9, Q - 44, w - 18, 40, 'shade') + Array.from({ length: 7 }, (_, i) => `<path class="slat" d="M${l + 9} ${Q - 40 + i * 5.4}h${w - 18}"/>`).join('') + box(l + 30, Q - 30, 17, 9, 'sheet'))); l += w + 2;
  }
  push(shop('post', 'The post office' + (town.post?.length ? '. There is something for you' : ''), 'POST', l, 100, 134, '#D79A54', (a, t, w) => town.post?.length ? box(a + 10, t + 12, 16, 11, 'sheet') + `<path class="fold" d="M${a + 10} ${t + 12}l8 6l8-6"/>` : '')); l += 104;
  push(shop('laundrette', 'The municipal laundrette', 'LAUNDRETTE', l, 124, 112, '#7F9A70', (a, t, w) => [0, 1, 2].map(i => `<circle class="disc" cx="${a + 15 + i * 25}" cy="${t + 16}" r="10"/><circle class="drum" cx="${a + 15 + i * 25}" cy="${t + 16}" r="7"/>`).join(''))); l += 142;
  { // the station
    const w = 250, t = Q - 96, come = (town.arrivals || []).length; let s = box(l, t, w, 96, 'wall', wall('#9A6A54')) + poly([[l - 14, t + 2], [l + 10, t - 30], [l + w - 10, t - 30], [l + w + 14, t + 2]], 'roof') + sign(l + 78, t - 25, 94, 'STATION');
    for (let i = 0; i < 4; i++) s += `<g class="lit"><path class="glass" d="M${l + 14 + i * 60} ${Q - 14}v-44a17 17 0 0 1 34 0v44z"/></g>`;
    s += `<g class="train${come ? ' here' : ''}">` + box(l + w + 22, Q - 46, 92, 36, 'wall', wall('#C2604F')) + box(l + w + 22, Q - 50, 92, 5, 'roof') + [0, 1, 2, 3].map(i => `<g class="lit">${box(l + w + 30 + i * 21, Q - 40, 14, 14, 'glass')}</g>`).join('') + [0, 1, 2, 3].map(i => `<circle class="wheel" cx="${l + w + 34 + i * 23}" cy="${Q - 6}" r="6"/>`).join('') + '</g>';
    push(place('station', 'The station' + (come ? `. ${come} just in or on the way` : '') + (town.departures?.length ? `. ${town.departures.length} leaving` : ''), l - 10, w + 126, s)); l += w + 140;
  }
  { // the promenade: a shelter, a bench, and whoever is still waiting in the minute somebody stopped at
    const folk = (town.folk || []).slice(0, 6); let s = poly([[l + 8, Q - 52], [l + 44, Q - 70], [l + 80, Q - 52]], 'roof') + box(l + 14, Q - 52, 4, 52, 'iron2') + box(l + 70, Q - 52, 4, 52, 'iron2') + box(l + 20, Q - 18, 48, 4, 'iron2');
    s += folk.map((f, i) => { const a = l + 112 + i * 19, r = dice('folk', f.name), hh = 24 + r() * 7; return `<g class="folk"><title>${x(f.name)}, still in minute ${f.minute}</title><circle cx="${r1(a)}" cy="${r1(Q - hh - 4)}" r="3.6"/><path d="M${r1(a - 4.6)} ${Q}l1.4-${r1(hh)}h6.4l1.4 ${r1(hh)}z"/></g>`; }).join('');
    push(place('promenade', 'The promenade' + (folk.length ? `. ${town.folk.length} waiting where you left them` : ''), l, 240, s)); where.shelter = l + 44; l += 250;
  }
  { // the boathouse
    const w = 104, t = Q - 62; push(place('boathouse', 'The boathouse. What left, and what came back', l, w, poly([[l - 6, t + 2], [l + w / 2, t - 40], [l + w + 6, t + 2]], 'roof') + box(l, t, w, 62, 'wall', wall('#5E8E9B')) + `<g class="lit"><path class="glass" d="M${l + 24} ${Q}v-26a28 26 0 0 1 56 0v26z"/></g><path class="hull" d="M${l + 32} ${Q - 13}h40l-7 11h-26z"/>`)); l += w + 40;
  }
  const quay = l; let sea = '';
  { // the pier: a plank for every character of the longest title
    const cs = [...(town.pier.title || 'The pier')], k = 15.5, w = cs.length * k + 60; let s = `<path class="rail" d="M${l} ${Q - 17}h${w}"/>`;
    for (let i = 0; i <= w / 46; i++) sea += box(l + 10 + i * 46, Q + 6, 5, DEEP - Q, 'pile');
    cs.forEach((c, i) => { s += box(l + i * k, Q - 3, k - 1.4, 11, 'plank'); if (c.trim()) s += text(l + i * k + k / 2 - .6, Q + 6, c.toUpperCase(), 'cutin'); if (i % 3 === 0) s += box(l + i * k, Q - 17, 1.8, 15, 'iron2'); });
    const e = l + cs.length * k; s += box(e, Q - 3, 60, 11, 'plank') + lamp(e + 52);
    push(place('pier', `The pier, ${cs.length} planks long: ${town.pier.title}`, l, e - l, s)); where.end = e + 20;
    push(place('end', 'The fortune machine, at the end of the pier', e, 60, box(e + 10, Q - 50, 26, 47, 'wall', wall('#D79A54')) + `<g class="lit">${box(e + 13, Q - 46, 20, 22, 'glass')}</g><circle class="folk" cx="${e + 23}" cy="${Q - 34}" r="4"/><path class="folk" d="M${e + 16} ${Q - 24}q7-9 14 0z"/>`)); l = e + 190;
  }
  { // the lighthouse stands on its own rock, and at low water there is a way
    const c = l + 80, lift = 18; let s = poly([[c - 104, DEEP], [c - 66, Q + 26], [c - 30, Q + lift], [c + 34, Q + lift - 3], [c + 72, Q + 30], [c + 112, DEEP]], 'rock') + poly([[c - 21, Q + lift], [c - 13, Q - 196], [c + 13, Q - 196], [c + 21, Q + lift]], 'tower') + poly([[c - 18.6, Q - 48], [c - 16.4, Q - 106], [c + 16.4, Q - 106], [c + 18.6, Q - 48]], 'band') + poly([[c - 14.8, Q - 150], [c - 13, Q - 196], [c + 13, Q - 196], [c + 14.8, Q - 150]], 'band') + box(c - 18, Q - 200, 36, 5, 'roof') + `<g class="${game.lit ? 'lit big' : 'pane'}">${box(c - 10, Q - 224, 20, 24, 'glass')}</g><path class="roof" d="M${c - 13} ${Q - 224}q13-24 26 0z"/>` + box(c - 6, Q + lift - 24, 12, 24, 'door');
    push(place('lighthouse', game.lit ? 'The lighthouse, lit' : 'The lighthouse, dark', c - 60, 120, s)); where.causeway = c - 120; where.lamp = c;
    if (game.lit) L.push(`<g class="beam" style="transform-origin:${c}px ${Q - 212}px"><path d="M${c} ${Q - 212}L${c - 1500} ${Q - 330}V${Q - 60}Z"/><path d="M${c} ${Q - 212}L${c + 1500} ${Q - 330}V${Q - 60}Z"/></g>`);
    l = c + 260;
  }
  const W = Math.round(l), y = level(town.tide), sky = dice('sky'), low = town.tide.known && town.tide.level < 70;
  // behind it all
  let back = ''; for (let i = 0; i < W / 9; i++) back += `<circle class="star" cx="${r1(sky() * W)}" cy="${r1(sky() ** 1.6 * 250 + 4)}" r="${r1(.4 + sky() * .9)}" style="opacity:${r1(.25 + sky() * .75)}"/>`;
  const hx = where.square + 120, ph = moon(+at), mx = where.cinema + 330, my = 74, mr = 25, f = ph < .5 ? 1 : -1, e = Math.cos(ph * 2 * Math.PI) * mr;
  back += `<g class="moon"><circle cx="${mx}" cy="${my}" r="${mr}" class="old"/><path d="M${mx} ${my - mr}A${mr} ${mr} 0 0 ${f > 0 ? 1 : 0} ${mx} ${my + mr}A${r1(Math.abs(e))} ${mr} 0 0 ${(e > 0) === (f > 0) ? 0 : 1} ${mx} ${my - mr}Z"/></g><circle class="sun" cx="${mx - 420}" cy="96" r="30"/>`;
  back += `<path class="far" d="M0 ${Q}V${Q - 60}${Array.from({ length: Math.ceil(W / 220) }, (_, i) => `Q${i * 220 + 110} ${r1(Q - 74 - sky() * 60)} ${i * 220 + 220} ${r1(Q - 50 - sky() * 40)}`).join('')}V${Q}Z"/>`;
  back += `<g class="place" data-go="hill" role="button" tabindex="-1" aria-label="The hill, with ${town.trees === 1 ? 'one tree' : town.trees + ' trees'} on it"><path class="hill" d="M${hx - 420} ${Q}Q${hx - 150} ${Q - 330} ${hx + 60} ${Q - 318}T${hx + 700} ${Q}Z"/>` + Array.from({ length: Math.min(town.trees, 60) }, (_, i) => { const u = dice('tree', i), a = hx - 40 + (u() - .5) * Math.min(420, 60 + town.trees * 26), b = Q - 322 + Math.abs(a - hx - 40) ** 1.7 / 130; return `<g class="tree"><rect x="${r1(a - 1.2)}" y="${r1(b - 14)}" width="2.4" height="16"/><circle class="crown" cx="${r1(a)}" cy="${r1(b - 21)}" r="${r1(8 + u() * 5)}"/></g>`; }).join('') + '</g>'; where.hill = hx;
  // the quay, with the height of the water cut into it
  let front = box(-20, Q, quay + 20, DEEP - Q + 20, 'stone') + `<path class="edge" d="M-20 ${Q}H${quay}"/>`; const br = dice('stone');
  for (let row = 0; row < 8; row++) for (let a = (row % 2) * 34; a < quay - 30; a += 68 + br() * 30) if (br() > .35) front += `<path class="joint" d="M${r1(a)} ${Q + 14 + row * 24}h${r1(26 + br() * 40)}"/>`;
  if (town.tide.known) for (const gx of [where.cinema + 160, where.promenade + 60, where['2025-06'] || where.street - 300]) front += `<g class="gauge">${[0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100].map(n => { const b = level({ known: true, level: n }); return `<path d="M${gx} ${r1(b)}h${n % 50 ? 9 : 16}"/>` + (n % 20 ? '' : text(gx + 20, b + 3.5, n, 'mark')); }).join('')}</g>`;
  front += `<path class="sand" d="M${quay - 460} ${DEEP + 20}Q${quay - 240} ${DEEP - 62} ${quay + 40} ${DEEP - 44}T${where.lighthouse - 60} ${DEEP - 52}V${DEEP + 20}Z"/>`;
  if (low) for (let i = 0; i < 9; i++) { const u = dice('pool', i), a = quay - 200 + u() * (where.lighthouse - quay), b = DEEP - 34 + u() * 20; front += `<ellipse class="pool" cx="${r1(a)}" cy="${r1(b)}" rx="${r1(12 + u() * 20)}" ry="${r1(3 + u() * 3)}"/>`; }
  front += sea + `<g class="place" data-go="beach" role="button" tabindex="-1" aria-label="${low ? 'The beach, with rock pools' : 'The beach. It is under the water now'}"><rect class="hit" x="${quay - 300}" y="${Q + 30}" width="${where.lighthouse - quay + 200}" height="${DEEP - Q - 20}"/></g>`; where.beach = quay + 60;
  const you = where[spot(game.at)] || where.station;
  const other = (about || []).map((o, i) => `<g class="lamplight"><title>${x(o.name)} is out for a walk</title><circle class="halo" cx="${(where[spot(o.at)] || where.square) + 16 + i * 12}" cy="${Q - 14}" r="16"/><circle class="flame" cx="${(where[spot(o.at)] || where.square) + 16 + i * 12}" cy="${Q - 14}" r="2.6"/></g>`).join('');
  const cat = town.cat && { bench: 'promenade', fortune: 'end', harbour: 'boathouse', paper: 'kiosk' }[town.cat.place] || town.cat?.place, cx = (where[cat] || where.square) + 34;
  const things = `<g class="place cat" data-go="cat" role="button" tabindex="-1" aria-label="${x(town.cat?.name ? 'The cat, asleep on ' + town.cat.name : 'The cat')}"><rect class="hit" x="${cx - 12}" y="${Q - 26}" width="30" height="28"/><path d="M${cx - 9} ${Q}c-3-9 3-13 9-12c3 0 4 0 5-1l0-5l3 3h3l3-3v7c0 3-3 4-4 5v6zM${cx - 9} ${Q}c-6 0-6-8-2-8"/></g>`;
  const me = `<g class="you" style="transform:translate(${r1(you)}px,${Q}px)"><circle class="halo" cx="0" cy="-20" r="30"/><path d="M-6 0l2-22h9l2 22z"/><circle cx=".5" cy="-26" r="4.4"/><path class="brolly" d="M-13-33q13.500-16 27 0q-4.500-3-9 0q-4.500-3-9 0q-4.500-3-9 0z"/><path class="iron" d="M.5-42v18"/></g>`;
  const waves = Array.from({ length: Math.ceil(W / 60) * 2 }, (_, i) => { const u = dice('wave', i); return `<path class="ripple" d="M${r1(u() * W)} ${r1(y + 6 + u() ** 1.4 * (TALL - y - 8))}h${r1(14 + u() * 46)}"/>`; }).join('');
  const boats = town.tide.known && town.tide.level >= 70 ? [where.books + 40, where.hotel - 60, where.lighthouse - 210].map((b, i) => `<g class="boat"><path class="hull" d="M${b} ${r1(y - 5)}h54l-9 13h-36z"/><path class="iron" d="M${b + 24} ${r1(y - 5)}v-34"/>${i % 2 ? '' : `<path class="cloth" d="M${b + 26} ${r1(y - 37)}l19 26h-19z"/>`}</g>`).join('') : '';
  const svg = `<svg class="town ${hourName(at)}" viewBox="0 0 ${W} ${TALL}" role="group" aria-label="The town" preserveAspectRatio="xMidYMax slice"><defs><linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="s1"/><stop offset=".55" class="s2"/><stop offset="1" class="s3"/></linearGradient><linearGradient id="deep" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="d1"/><stop offset="1" class="d2"/></linearGradient><linearGradient id="fade" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fff" stop-opacity=".62"/><stop offset="1" stop-color="#fff" stop-opacity="0"/></linearGradient><mask id="under"><rect x="0" y="${r1(y)}" width="${W}" height="${r1(TALL - y)}" fill="url(#fade)"/></mask></defs>
  <rect width="${W}" height="${Q + 10}" fill="url(#sky)"/>${back}<rect class="open" x="${quay - 20}" y="${Q - 2}" width="${W}" height="${TALL}"/>${L.join('')}<g id="land" class="town ${hourName(at)}">${out.join('')}</g>${front}${things}${other}${me}
  <rect class="water" x="0" y="${r1(y)}" width="${W}" height="${r1(TALL - y)}" fill="url(#deep)"/><g mask="url(#under)"><use href="#land" class="mirror" transform="matrix(1 0 0 -1 0 ${r1(2 * Math.max(y, Q) )})"/></g>${waves}<path class="shore" d="M0 ${r1(y)}H${W}"/>${boats}</svg>`;
  return { svg, where, W, you };
}

// spot says which part of the picture a place in the game is in
export function spot(at) {
  at = at || 'platform';
  return { platform: 'station', lost: 'station', passage: 'station', foyer: 'cinema', house: 'cinema', booth: 'cinema', flat: 'cinema', stacks: 'books', lobby: 'hotel', corridor: 'hotel', bar: 'hotel', shelter: 'promenade', steps: 'promenade', under: 'pier', causeway: 'causeway', lamp: 'lighthouse', back: 'back' }[at] || (at.startsWith('room:') ? 'hotel' : at.startsWith('isle:') ? 'lighthouse' : at);
}
