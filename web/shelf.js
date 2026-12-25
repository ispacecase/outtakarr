// The shelf: a drive shown as the collection it holds. Covers stand face out, the ones that would be missed the least
// first, and a bookend takes whatever it is pushed past.
import { h, put, api, bytes, G, ago, many, saved, cover, fan, up } from './lib.js';
import { openTitle } from './title.js';
import { review, emptyEarly, wishes } from './review.js';

let home, pool, n = 0, said = new Map(), short = 0; // n: how many covers the bookend has passed. said: titles taken or kept by hand.
const id = s => s.rows[0];
const why = s => [...new Set((s.why || []).filter(w => w.code !== 'size').map(w => w.text.replace(/^\+\d+ /, '')))];

export async function shelf(main, ctx) {
  home = await api('home'); ctx.home(home);
  if (!home.shelves.length) return put(main, h('div', { class: 'empty' }, h('h1', {}, 'An empty shelf'), h('p', {}, 'Tell Outtakarr where your downloads and your library are, and your collection will stand here.'), h('p', { class: 'bar' }, h('a', { class: 'btn main', href: ctx.level >= 3 ? '#/welcome' : '#/library' }, ctx.level >= 3 ? 'Set it up' : 'Open the library'))));
  pool = home.shelves.find(s => s.pool === (pool?.pool || saved.get('pool'))) || [...home.shelves].sort((a, b) => a.free / a.total - b.free / b.total)[0];

  let can, stay, cards, shown, staying;
  const taken = () => can.filter((s, i) => said.get(id(s)) ?? i < n);
  const sum = xs => xs.reduce((t, s) => t + s.bytes, 0);
  const head = h('div'), band = h('canvas', { class: 'band', 'aria-hidden': 'true', onpointerdown: grabBand }), parts = h('div', { class: 'parts', 'aria-hidden': 'true' }), wall = h('div', { class: 'wall' }), rest = h('section', { class: 'staying' }), note = h('p', { class: 'notice hide' });
  const end = h('div', { class: 'bookend', role: 'slider', tabindex: 0, 'aria-label': 'Bookend: how many titles go', 'aria-valuemin': 0, onpointerdown: grab, onkeydown: e => {
    if (e.key === 'Enter' && taken().length) { e.preventDefault(); return look(); }
    const d = { ArrowRight: 1, ArrowUp: 1, ArrowLeft: -1, ArrowDown: -1, PageUp: 5, PageDown: -5, Home: -1e9, End: 1e9 }[e.key]; if (d) { e.preventDefault(); push(n + d); end.scrollIntoView({ block: 'nearest' }); } } }, h('b'));
  const asked = h('div'); if (ctx.level >= 2) wishes(ctx).then(x => put(asked, x));
  put(main, asked, notices(ctx), head, h('div', { class: 'drive' }, band, parts), note, wall, rest, fresh(ctx));

  function open() { // stand one drive on the shelf
    can = pool.spines.filter(s => s.ready).reverse(); stay = pool.spines.filter(s => !s.ready); cards = []; shown = 0; staying = 12; short = 0;
    put(head,
      home.shelves.length > 1 ? h('div', { class: 'pools', role: 'group', 'aria-label': 'Drive' }, home.shelves.map(s => h('button', { 'aria-pressed': String(s === pool), onclick: () => { pool = s; saved.set('pool', s.pool); n = 0; said.clear(); open(); } }, s.name))) : null,
      h('h1', {}, h('span', { class: 'sum' }), h('span', { class: 'after' })),
      h('p', { class: 'lead' }),
      !can.length ? because(stay) : [h('p', { class: 'howmuch' }, 'How much more room do you need?'), h('div', { class: 'ask' }, [25, 50, 100, 250].map(g => h('button', { class: 'chip', disabled: sum(can) < g * G, onclick: () => room(g * G) }, g + ' GiB')), pool.free < pool.total * .2 ? h('button', { class: 'chip', disabled: sum(can) < pool.total * .2 - pool.free, onclick: () => room(pool.total * .2 - pool.free) }, 'Until a fifth is free') : null,
        h('label', { class: 'amount' }, h('input', { type: 'number', min: 0, inputmode: 'decimal', 'aria-label': 'Another amount, in GiB', placeholder: 'Other', onchange: e => room(Math.max(0, +e.target.value || 0) * G) }), h('span', {}, 'GiB')))]);
    wall.classList.toggle('hide', !can.length);
    put(wall, h('div', { class: 'free' }, h('div', { class: 'hole' }, h('b', {}, bytes(pool.free)), h('span', {}, 'free now'))), end);
    more(48); drawStay(); paint();
  }

  // With nothing to push, the shelf says what it would take instead.
  function because(ss) {
    const by = new Map(); for (const s of ss) { const w = why(s)[0]?.replace(s.name + ' ', ''); if (w) by.set(w, [...(by.get(w) || []), s]); }
    const top = [...by].sort((a, b) => b[1].length - a[1].length), some = top.slice(0, 4), left = top.slice(4).reduce((n, x) => n + x[1].length, 0);
    return h('ul', { class: 'because' }, some.map(([w, x]) => h('li', {}, h('b', {}, x.length === 1 ? x[0].name : many(x.length, 'title')), h('span', {}, up(w).replace(/\.$/, '')))), left ? h('li', {}, h('b', {}, many(left, 'title')), h('span', {}, 'Other reasons, shown below each one')) : null, ss.length && ctx.level >= 3 ? h('li', {}, h('a', { href: '#/settings/keep' }, 'Change what stays')) : null);
  }

  function more(k) { // covers are added as they are needed, so two thousand titles open as fast as twenty
    for (const s of can.slice(shown, shown + k)) { const c = card(s, true); cards.push(c); wall.append(c); watch.observe(c); }
    shown = cards.length;
  }
  const watch = new IntersectionObserver(es => { for (const e of es) if (e.isIntersecting && e.target === cards.at(-1) && shown < can.length) { more(48); paint(); } }, { rootMargin: '900px' });

  function card(s, ready) {
    const reasons = why(s), c = h('div', { class: 'card', style: { '--c': s.art || null, '--d': Math.max(2, Math.min(15, Math.sqrt(s.bytes / G) * 1.7)) + 'px' } },
      h('button', { class: 'case', 'aria-label': `${s.name}${s.year ? ', ' + s.year : ''}, ${bytes(s.bytes)}. Look closer`, onclick: () => openTitle(id(s), ctx) }, cover(id(s), s.name, true, s)),
      ready ? h('button', { class: 'take', onclick: () => { said.set(id(s), !taken().includes(s)); paint(); } }) : null,
      h('p', { class: 'film' }, s.name, s.more ? h('span', { class: 'soft' }, ` and ${many(s.more, 'other')} sharing its files`) : null),
      h('p', { class: 'cap' }, h('b', {}, bytes(s.bytes)), up(reasons.slice(0, ready ? 2 : 1).join(', ')).replace(/\.$/, '')));
    c.s = s; return c;
  }

  function drawStay() {
    put(rest, stay.length ? [h('h2', {}, can.length ? 'Staying' : 'Everything here is staying'), h('p', { class: 'soft' }, `${many(stay.length, 'title')}, ${bytes(sum(stay))}. Each has a reason, and no amount of pushing moves them.`),
      h('div', { class: 'wall' }, stay.slice(0, staying).map(s => card(s, false))), staying < stay.length ? h('p', { class: 'bar' }, h('button', { class: 'btn', onclick: () => { staying += 60; drawStay(); } }, `Show more (${staying} of ${stay.length.toLocaleString()})`)) : null] : null);
  }

  // The drive as one band: a line for every title, as wide as the space it takes and the color of its poster.
  let marks = [];
  function drawBand(out) {
    const W = band.clientWidth, H = band.clientHeight, k = devicePixelRatio || 1; if (!W) return;
    band.width = W * k; band.height = H * k; const g = band.getContext('2d'), css = getComputedStyle(band), v = x => css.getPropertyValue(x).trim(); g.scale(k, k);
    const px = b => b / pool.total * W, gone = new Set(out); let x = px(pool.free); marks = [{ x, i: 0 }];
    g.fillStyle = v('--hole'); g.fillRect(0, 0, W, H);
    const line = (b, c, y) => { g.fillStyle = c; g.fillRect(x, y, Math.max(.6, px(b) - (px(b) > 5 ? 1 : 0)), H - y); x += px(b); };
    can.forEach((s, i) => { g.globalAlpha = gone.has(s) ? .28 : 1; line(s.bytes, s.art || v('--sleeve'), gone.has(s) ? H * .45 : 0); marks.push({ x, i: i + 1 }); });
    g.globalAlpha = 1; const a = x; for (const s of stay) line(s.bytes, s.art || v('--sleeve'), H * .2);
    g.fillStyle = v('--sleeve'); g.fillRect(x, H * .72, W - x, H * .28);
    g.fillStyle = v('--brass'); g.fillRect(marks[Math.min(n, marks.length - 1)].x - 1, 0, 3, H);
    const at = (l, r, t) => r - l > 58 ? h('span', { style: { left: l / W * 100 + '%', width: (r - l) / W * 100 + '%' } }, t) : null;
    put(parts, at(0, marks[0].x, 'free'), at(marks[0].x, a, 'can go'), at(a, x, 'staying'), at(x, W, 'other files'));
  }
  function grabBand(e) {
    band.setPointerCapture(e.pointerId);
    const go = ev => { const x = ev.clientX - band.getBoundingClientRect().left; let i = 0; while (i < marks.length - 1 && marks[i + 1].x <= x) i++; push(i); };
    band.onpointermove = go; band.onpointerup = band.onpointercancel = () => band.onpointermove = null; go(e);
  }

  function grab(e) {
    e.preventDefault(); end.setPointerCapture(e.pointerId); end.focus({ preventScroll: true }); end.classList.add('held');
    let last = e, live = true;
    const under = () => { const c = document.elementFromPoint(last.clientX, last.clientY)?.closest('.wall > *'), r = c?.getBoundingClientRect(); if (!c || !wall.contains(c)) return; const i = cards.indexOf(c); push(i < 0 ? 0 : i + (last.clientX > r.left + r.width / 2 ? 1 : 0)); };
    const edge = () => { if (!live) return; const y = last.clientY, d = y > innerHeight - 130 ? 9 : y < 70 ? -9 : 0; if (d) { scrollBy(0, d); under(); } requestAnimationFrame(edge); }; // near the edge, the page follows
    end.onpointermove = ev => { last = ev; under(); };
    end.onpointerup = end.onpointercancel = () => { live = false; end.onpointermove = null; end.classList.remove('held'); };
    edge();
  }

  function push(i) { n = Math.max(0, Math.min(can.length, i)); short = 0; paint(); }
  function room(want) { // push the bookend just far enough
    let got = 0, i = 0; for (; i < can.length && got < want; i++) if (said.get(id(can[i])) !== false) got += can[i].bytes;
    push(i); short = Math.max(0, want - got); paint();
  }

  let was = 0, roll;
  function count(to) { // the headline runs to its new number instead of jumping
    const el = head.querySelector('.sum'), from = was || to, t0 = performance.now(), calm = matchMedia('(prefers-reduced-motion: reduce)').matches; was = to; cancelAnimationFrame(roll);
    const step = t => { const p = calm ? 1 : Math.min(1, (t - t0) / 260); el.textContent = bytes(from + (to - from) * (1 - (1 - p) ** 3)); if (p < 1) roll = requestAnimationFrame(step); }; step(t0);
  }

  const look = () => review({ rows: taken().flatMap(s => s.rows) }, ctx);
  function paint() {
    while (shown < Math.min(can.length, n + 12)) more(48);
    const out = taken(), got = sum(out), going = new Set(out);
    for (const c of cards) { const on = going.has(c.s), t = c.querySelector('.take'); if (c.classList.toggle('going', on) !== (t.ariaPressed === 'true') || !t.ariaLabel) { t.ariaPressed = String(on); t.ariaLabel = (on ? 'Keep ' : 'Take ') + c.s.name; t.title = on ? 'Keep it' : 'Take it'; } }
    count(pool.free + got);
    head.querySelector('.after').textContent = out.length ? ` free, once ${out.length === 1 ? 'this one goes' : `these ${out.length} go`}` : ' free';
    put(head.querySelector('.lead'), out.length ? `${bytes(pool.free)} free now.` : can.length ? 'Push the bookend along the shelf. Nothing goes before you have seen the whole list and said yes. What would be missed least stands first.' : stay.length ? 'Nothing may go from this drive right now.' : 'There are no titles on this drive.',
      pool.waiting ? [' ', h('a', { href: '#/bin' }, `${bytes(pool.waiting)} waits in the recycle bin`), ' and comes back when that is emptied.'] : null, !out.length && ctx.level >= 2 ? [' Or ', h('a', { href: '#/slim' }, 'keep them all, in less room'), '.'] : null);
    note.classList.toggle('hide', !short); put(note, `That is everything that can safely go, and it is ${bytes(short)} short.`);
    end.setAttribute('aria-valuemax', can.length); end.setAttribute('aria-valuenow', n); end.setAttribute('aria-valuetext', out.length ? `${many(out.length, 'title')}, ${bytes(got)}. Enter to look it over` : 'nothing goes');
    end.firstChild.textContent = got ? '+' + bytes(got) : 'Push me'; end.classList.toggle('hide', !can.length);
    place(); drawBand(out);
    ctx.tray(out.length ? [fan(out.map(s => ({ row: id(s), title: s.name }))), h('div', {}, h('b', {}, bytes(got)), h('div', { class: 'soft small' }, 'from ' + many(out.length, 'title'))),
      h('div', { class: 'end' }, h('button', { class: 'btn', onclick: () => { said.clear(); push(0); } }, 'Put back'), h('button', { class: 'btn main', onclick: look }, 'Look it over'))] : null);
  }
  function place() { // the bookend stands right after the last cover it passed
    const a = n ? cards[n - 1] : wall.firstChild, box = a.querySelector('.cover, .hole'); if (!box.offsetWidth) return;
    end.style.left = a.offsetLeft + a.offsetWidth + 'px'; end.style.top = a.offsetTop + 'px'; end.style.height = box.offsetHeight + 'px';
    end.classList.toggle('flip', a.offsetLeft + a.offsetWidth > wall.clientWidth - 90);
  }

  open();
  const ro = new ResizeObserver(() => { place(); drawBand(taken()); }); ro.observe(wall);
  let left = false; ctx.leave(() => { left = true; ro.disconnect(); watch.disconnect(); });
  const hang = async () => { // posters still arriving bring their colors with them
    if (left || !home.hanging) return;
    const f = await api('home').catch(() => null); if (left || !f) return; home.hanging = f.hanging;
    const art = new Map(f.shelves.flatMap(s => s.spines.map(x => [id(x), x.art]))); for (const s of home.shelves) for (const x of s.spines) x.art = art.get(id(x)) || x.art;
    main.querySelectorAll('.card').forEach(c => c.s.art && c.style.setProperty('--c', c.s.art)); drawBand(taken()); setTimeout(hang, 1500);
  };
  setTimeout(hang, 900);
}

function notices(ctx) {
  const n = []; // what is wrong comes first; the shelf itself should not have to wait below a pile of these
  if (ctx.was && ctx.level >= 3 && !saved.get('renamed')) { const b = h('div', { class: 'notice' }, h('span', {}, h('b', {}, 'Reclaimarr is now called Outtakarr. '), 'Everything you had is here. The command is now outtakarr, and the old one still works.'), h('button', { class: 'link', onclick: () => { saved.set('renamed', 1); b.remove(); } }, 'All right')); n.push(b); }
  for (const o of home.unsure) n.push(h('div', { class: 'notice no' }, h('span', {}, h('b', {}, 'One cleanup has an unclear ending. '), 'The files it touched are locked until that is sorted out.'), h('a', { href: '#/op/' + o.id }, 'Sort it out')));
  for (const f of home.folders) n.push(h('div', { class: 'notice no' }, h('span', {}, h('b', {}, f.label), ': ' + f.problem), h('a', { href: '#/settings/folders' }, 'Check it')));
  for (const s of home.sources) if (s.held) n.push(h('div', { class: 'notice' }, h('span', {}, h('b', {}, s.name), ' suddenly reported far less than before, so its last good list is still being used.'), h('button', { class: 'link', onclick: async () => { await api('believe', { ID: s.id }); ctx.again(); } }, 'It is right, use the new list')));
    else if (s.trouble) n.push(h('div', { class: 'notice' }, h('span', {}, h('b', {}, s.name), ` cannot be reached: ${s.trouble}. What it holds stays put until it answers.`), h('a', { href: '#/settings/programs' }, 'Check it')));
  for (const m of (home.asks || []).slice(0, 5)) n.push(h('div', { class: 'notice' }, h('span', {}, h('b', {}, m.by), ' would like to keep ', h('span', { class: 'film' }, m.name), m.why ? `: “${m.why}”` : '.'), h('button', { class: 'link', onclick: async () => { await api('mark', { kind: 'keep', row: m.row, why: m.by + ' asked for it' }); await api('unmark', { ID: m.id }); ctx.again(); } }, 'Keep it'), h('button', { class: 'link', onclick: async () => { await api('unmark', { ID: m.id }); ctx.again(); } }, 'No, it may go')));
  for (const s of home.shelves) if (s.early) n.push(emptyEarly(s, ctx));
  if (home.leaving) n.push(h('div', { class: 'notice' }, h('span', {}, h('b', {}, 'Some titles are leaving soon. '), 'There is still time to save them.'), h('a', { href: '#/soon' }, 'See which')));
  return n.length < 2 ? n : [n[0], h('details', { class: 'notes' }, h('summary', {}, `${n.length - 1} more to know`), n.slice(1))];
}

function fresh(ctx) {
  const b = h('button', { class: 'link', onclick: async () => { b.disabled = true; b.textContent = 'Looking…'; await api('sync', {}).catch(() => 0); ctx.again(); } }, 'Look again now');
  return h('div', { class: 'fresh' }, home.sources.filter(s => !s.off).map(s => h('span', {}, `${s.name}: ${s.at ? ago(s.at) : 'not read yet'}`)), b);
}
