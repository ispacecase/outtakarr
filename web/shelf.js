// The shelf: a drive drawn as what it is, a shelf of tapes. Empty space comes first, then a bookend, then the
// tapes that would be missed the least. Pushing the bookend says how much room is needed.
import { h, put, api, bytes, G, tint, ago, many, saved, say } from './lib.js';
import { openTitle } from './title.js';
import { review } from './review.js';

let home, pool, need = 0, skip = new Set(), hand = new Set(), tab = 0;
const plainWhy = w => w.text.replace(/^\+\d+ /, '');

// choose mirrors the engine's own rule, so the shelf can answer while the bookend is still moving.
// The review asks the engine again before anything is offered to run.
function choose(sh) {
  const can = sh.spines.filter(s => s.ready).reverse();
  let got = 0; const out = [];
  for (const s of can) if (s.rows.some(r => hand.has(r))) { out.push(s); got += s.bytes; }
  for (const s of can) {
    if (got >= need) break;
    if (out.includes(s) || s.rows.some(r => skip.has(r))) continue;
    out.push(s); got += s.bytes;
  }
  for (let i = out.length - 1; i >= 0; i--) if (!out[i].rows.some(r => hand.has(r)) && got - out[i].bytes >= need) { got -= out[i].bytes; out.splice(i, 1); }
  return { out, got, short: Math.max(0, need - got), all: can.reduce((n, s) => n + (s.rows.some(r => skip.has(r)) ? 0 : s.bytes), 0) };
}

function lay(sh, W) { // where every tape goes
  const phone = W < 640, maxRows = phone ? 9 : 5;
  const order = [...sh.spines].reverse(), ready = order.filter(s => s.ready), stay = order.filter(s => !s.ready).reverse();
  const list = [...ready, ...stay];
  const mid = [...list].map(s => s.bytes).sort((a, b) => a - b)[Math.floor(list.length / 2)] || G;
  const scale = Math.min(phone ? 25 : 31, W * maxRows / 14) / mid; // px per byte; a middling tape is wide enough to read
  const rows = [[]]; let x = Math.max(phone ? 104 : 132, Math.min(sh.free * scale, W * (phone ? .42 : .3)));
  const gap = x, places = []; let left = [];
  for (const s of list) {
    const w = Math.min(Math.max(4, s.bytes * scale), W * (phone ? .7 : .34)); // a giant box set still leaves room for others
    if (left.length) { left.push(s); continue; }
    if (x + w > W + .5) { if (rows.length === maxRows) { left.push(s); continue; } rows.push([]); x = 0; }
    const p = { s, x, w, row: rows.length - 1 }; rows.at(-1).push(p); places.push(p); x += w;
  }
  if (left.length) { // make room at the very end for a box holding the rest
    const last = rows.at(-1); while (last.length && last.at(-1).x > W - (phone ? 150 : 210)) { left.unshift(places.pop().s); last.pop(); }
    x = last.length ? last.at(-1).x + last.at(-1).w : 0;
  }
  return { rows, places, gap, left, restX: x, phone };
}

export async function shelf(main, ctx) {
  home = await api('home'); ctx.home(home);
  if (!home.shelves.length) {
    put(main, h('div', { class: 'empty' }, h('h2', {}, 'No folders yet'), h('p', {}, 'Tell Reclaimarr where your downloads and your library are, and your drive will show up here as a shelf.'), h('p', { style: { 'margin-top': '16px' } }, h('a', { class: 'btn main', href: '#/settings' }, 'Choose folders'))));
    return;
  }
  pool = home.shelves.find(s => s.pool === (pool?.pool || saved.get('pool'))) || [...home.shelves].sort((a, b) => a.free / a.total - b.free / b.total)[0];
  const top = h('div'), box = h('div', { class: 'case' }), list = h('section', { class: 'pulled' });
  put(main, notices(ctx), top, box, h('p', { class: 'key' }, h('span', {}, h('i'), 'can go'), h('span', {}, h('i', { class: 'k2' }), 'staying; pick one to see why')), list, fresh(ctx));
  const tip = h('div', { class: 'tip hide' }); main.append(tip);

  let L, tapes = new Map(), end, passed = [];
  const readyBytes = () => { const a = []; let n = 0; for (const p of L.places) if (p.s.ready) { a.push({ p, from: n }); n += p.s.bytes; } return a; };

  function drawTop() {
    const pct = Math.round(pool.free / pool.total * 100);
    put(top,
      home.shelves.length > 1 ? h('div', { class: 'pools', role: 'group', 'aria-label': 'Drive' }, home.shelves.map(s => h('button', { 'aria-pressed': String(s === pool), onclick: () => { pool = s; saved.set('pool', s.pool); need = 0; skip.clear(); hand.clear(); all(); } }, s.name, ' ', h('span', { class: 'num' }, bytes(s.free), ' free')))) : null,
      h('h1', {}, pct < 5 ? `Only ${bytes(pool.free)} left.` : `${bytes(pool.free)} free.`, ' How much do you need?'),
      h('p', { class: 'soft', style: { 'margin-top': '8px' } }, `${bytes(pool.total)} in all`, pool.waiting ? [', and ', h('a', { href: '#/bin' }, bytes(pool.waiting) + ' waiting in the recycle bin')] : null, '. Push the bookend, or pick an amount.'),
      h('div', { class: 'ask' },
        h('div', { class: 'chips' }, [25, 50, 100, 250].map(n => h('button', { class: 'chip', 'data-n': n, onclick: () => set(n * G) }, n + ' GiB')), h('button', { class: 'chip', 'data-n': 'pct', onclick: () => set(Math.max(0, pool.total * .2 - pool.free)) }, '20% free')),
        h('label', { class: 'amount' }, h('input', { type: 'number', min: 0, step: 1, inputmode: 'decimal', 'aria-label': 'Amount to free, in GiB', id: 'amt', oninput: e => set(Math.max(0, +e.target.value || 0) * G, true) }), h('span', {}, 'GiB'))));
  }

  function drawCase() {
    const W = box.clientWidth; L = lay(pool, W); tapes.clear();
    box.style.setProperty('--h', (L.phone ? 118 : 158) + 'px');
    const rows = L.rows.map(r => h('div', { class: 'shelfrow' }));
    rows[0].append(h('div', { class: 'gap', style: { left: 0, width: L.gap + 'px' } }, h('b', {}, bytes(pool.free)), h('span', {}, 'free')));
    const flat = [];
    for (const p of L.places) {
      const t = tint(p.s.name), lab = p.w >= 24, parts = p.s.kind === 'show' && p.w > 60, flat_ = p.w >= 84, room = (L.phone ? 118 : 158) * .57;
      const b = h('button', {
        class: `tape p${t.p}${lab ? ' lab' : ''}${p.s.ready ? '' : ' stay'}${parts ? ' box' : ''}${flat_ ? ' face' : ''}`, tabindex: -1,
        style: { left: p.x + 'px', width: Math.max(3, p.w - 1) + 'px', height: (88 + (p.s.name.length * 7) % 12) + '%', '--c': t.c, '--c2': t.c2, '--part': Math.max(22, p.w / 4) + 'px' },
        'aria-label': `${p.s.name}, ${bytes(p.s.bytes)}, ${p.s.ready ? 'can go' : 'staying: ' + (p.s.why?.[0]?.text || '')}`,
        onclick: () => { hideTip(); openTitle(p.s.rows[0], ctx); }, onpointerenter: e => e.pointerType === 'mouse' && showTip(p.s, b), onpointerleave: hideTip, onfocus: () => b.matches(':focus-visible') && showTip(p.s, b), onblur: hideTip,
        onkeydown: e => { const d = { ArrowRight: 1, ArrowLeft: -1, Home: -1e9, End: 1e9 }[e.key]; if (d) { e.preventDefault(); const n = flat[Math.max(0, Math.min(flat.length - 1, flat.indexOf(b) + d))]; b.tabIndex = -1; n.tabIndex = 0; n.focus(); } },
      }, p.w >= 13 ? h('span', { class: 't', style: { 'font-size': (flat_ ? (L.phone ? 14 : p.w < 112 ? 15.5 : 18) : Math.max(10.5, Math.min(L.phone ? 16 : 19, (p.w - (lab ? 10 : 2)) * .82, room / (p.s.name.length * .44)))) + 'px' } }, p.s.name, flat_ ? h('small', {}, bytes(p.s.bytes)) : null) : null, h('i'));
      flat.push(b); tapes.set(p.s, b); rows[p.row].append(b);
    }
    if (flat[0]) flat[0].tabIndex = 0;
    if (L.left.length) rows.at(-1).append(h('button', { class: 'tape rest', style: { left: L.restX + 'px', right: 0, height: '94%' }, onclick: () => location.hash = '#/library' }, h('span', {}, `and ${many(L.left.length, 'more')}, ${bytes(L.left.reduce((n, s) => n + s.bytes, 0))}`)));
    end = h('div', { class: 'bookend', role: 'slider', tabindex: 0, 'aria-label': 'Room to make', 'aria-valuemin': 0, onkeydown: e => {
      const s = { ArrowRight: 5, ArrowUp: 5, ArrowLeft: -5, ArrowDown: -5, PageUp: 25, PageDown: -25, Home: -1e9 }[e.key]; if (s) { e.preventDefault(); set(Math.max(0, need + s * G)); } }, onpointerdown: drag });
    put(box, rows); box.rows = rows;
  }

  function drag(e) {
    e.preventDefault(); end.setPointerCapture(e.pointerId); end.focus({ preventScroll: true }); hideTip();
    const off = e.clientX - end.getBoundingClientRect().left - 8, rb = readyBytes();
    const move = ev => {
      const x = ev.clientX - box.getBoundingClientRect().left - Math.min(off, 20);
      let row = box.rows.findIndex(r => ev.clientY < r.getBoundingClientRect().bottom + 16); if (row < 0) row = box.rows.length - 1;
      let v = 0;
      for (const { p, from } of rb) { if (p.row < row || p.row === row && p.x + p.w <= x) v = from + p.s.bytes; else if (p.row === row && p.x < x) { v = from + p.s.bytes * (x - p.x) / p.w; break; } }
      set(Math.round(v / G) * G);
    };
    const stop = () => { end.removeEventListener('pointermove', move); end.removeEventListener('pointerup', stop); end.removeEventListener('pointercancel', stop); };
    end.addEventListener('pointermove', move); end.addEventListener('pointerup', stop); end.addEventListener('pointercancel', stop);
  }

  function set(n, typed) { need = n; paint(typed); }

  function paint(typed) {
    const c = choose(pool), rb = readyBytes();
    for (const [s, b] of tapes) b.classList.toggle('out', c.out.includes(s));
    let at = { row: 0, x: L.gap };
    for (const { p, from } of rb) { if (need <= from) break; at = { row: p.row, x: p.x + p.w * Math.min(1, (need - from) / p.s.bytes) }; }
    end.style.left = at.x + 'px'; end.classList.toggle('flip', at.x > box.clientWidth - 130);
    if (end.parentNode !== box.rows[at.row]) { const f = document.activeElement === end; box.rows[at.row].append(end); if (f) end.focus({ preventScroll: true }); }
    put(end, h('span', {}, need ? '+' + bytes(need) : 'Push me'));
    end.setAttribute('aria-valuenow', Math.round(need / G)); end.setAttribute('aria-valuemax', Math.round(c.all / G)); end.setAttribute('aria-valuetext', need ? `${bytes(need)} more room, ${many(c.out.length, 'title')} would go` : 'no more room asked for');
    passed.forEach(x => x.remove()); passed = [];
    if (need) for (let r = 0; r <= at.row; r++) { const a = r ? 0 : L.gap, z = r === at.row ? at.x : box.clientWidth; passed.push(h('div', { class: 'passed', style: { left: a + 'px', width: Math.max(0, z - a) + 'px' } })); box.rows[r].append(passed.at(-1)); }
    const pctNeed = Math.max(0, pool.total * .2 - pool.free);
    for (const b of top.querySelectorAll('[data-n]')) b.setAttribute('aria-pressed', String(need > 0 && (b.dataset.n === 'pct' ? need === pctNeed : need === b.dataset.n * G)));
    if (!typed) { const a = top.querySelector('#amt'); if (a) a.value = need ? Math.round(need / G * 10) / 10 : ''; }
    drawList(c);
  }

  function drawList(c) {
    if (!c.out.length) {
      put(list, need && !c.out.length ? h('p', {}, 'Nothing can safely go from this drive right now. Pick a muted tape to see what is keeping it.') : null); ctx.tray(null); return;
    }
    put(list, h('h2', {}, `${many(c.out.length, 'title')} would go, in the order they would be missed the least`),
      c.short ? h('p', { class: 'notice', style: { 'margin-top': '12px' } }, `That is everything that can safely go, and it is ${bytes(c.short)} short. The rest is being kept for a reason.`) : null,
      h('ul', { class: 'rowlist', style: { 'margin-top': '12px' } }, c.out.map(s => h('li', { style: { '--c': tint(s.name).c } }, h('span', { class: 'dot' }),
        h('div', {}, h('div', { class: 'name' }, h('button', { onclick: () => openTitle(s.rows[0], ctx) }, s.name), s.more ? h('span', { class: 'soft' }, ` and ${many(s.more, 'other')} that share its files`) : null), h('div', { class: 'soft small' }, [...new Set((s.why || []).filter(w => w.code !== 'size').map(plainWhy))].slice(0, 3).join(', '))),
        h('span', { class: 'size' }, bytes(s.bytes)),
        h('button', { class: 'link', 'aria-label': 'Keep ' + s.name, onclick: () => { s.rows.forEach(r => { skip.add(r); hand.delete(r); }); paint(); say(`${s.name} stays. The next best took its place.`); } }, 'Not this one')))),
      skip.size ? h('p', { class: 'small', style: { 'margin-top': '12px' } }, h('button', { class: 'link', onclick: () => { skip.clear(); paint(); } }, `Forget the ${many(skip.size, 'title')} I said no to`)) : null);
    ctx.tray([h('div', {}, h('b', {}, bytes(c.got)), ' from ', many(c.out.length, 'title'), h('div', { class: 'soft small' }, `leaves ${bytes(pool.free + c.got)} free`)),
      h('div', { class: 'end' }, h('button', { class: 'btn', onclick: () => set(0) }, 'Put back'), h('button', { class: 'btn main', onclick: () => review({ rows: c.out.flatMap(s => s.rows) }, ctx) }, 'Look it over'))]);
  }

  function showTip(s, b) {
    const w = (s.why || []).filter(x => x.code !== 'size').slice(0, 2).map(plainWhy).join(', ');
    put(tip, h('b', {}, s.name, s.year ? ` (${s.year})` : ''), bytes(s.bytes), '. ', s.ready ? 'Can go' : 'Stays', w ? ': ' + w : ''); tip.classList.remove('hide');
    const r = b.getBoundingClientRect(), t = tip.getBoundingClientRect(); tip.style.left = Math.max(8, Math.min(innerWidth - t.width - 8, r.left + r.width / 2 - t.width / 2)) + 'px'; tip.style.top = Math.max(8, r.top - t.height - 12) + 'px';
  }
  const hideTip = () => tip.classList.add('hide');
  const all = () => { drawTop(); drawCase(); paint(); };
  all();
  let was = box.clientWidth; const ro = new ResizeObserver(() => { if (Math.abs(box.clientWidth - was) > 4) { was = box.clientWidth; drawCase(); paint(); } }); ro.observe(box);
  ctx.leave(() => ro.disconnect());
}

function notices(ctx) {
  const n = [];
  for (const o of home.unsure) n.push(h('div', { class: 'notice no' }, h('span', {}, h('b', {}, 'One cleanup has an unclear ending. '), 'The files it touched are locked until that is sorted out.'), h('a', { href: '#/op/' + o.id }, 'Sort it out')));
  for (const s of home.sources) if (s.held) n.push(h('div', { class: 'notice' }, h('span', {}, h('b', {}, s.name), ' suddenly reported far less than before, so its last good list is still being used.'), h('button', { class: 'link', onclick: async () => { await api('believe', { ID: s.id }); ctx.again(); } }, 'It is right, use the new list')));
    else if (s.trouble) n.push(h('div', { class: 'notice' }, h('span', {}, h('b', {}, s.name), ` cannot be reached: ${s.trouble}. What it holds stays put until it answers.`), h('a', { href: '#/settings/connections' }, 'Check it')));
  for (const f of home.folders) n.push(h('div', { class: 'notice no' }, h('span', {}, h('b', {}, f.label), ': ' + f.problem), h('a', { href: '#/settings/folders' }, 'Check it')));
  return n;
}

function fresh(ctx) {
  const b = h('button', { class: 'link', onclick: async () => { b.disabled = true; b.textContent = 'Looking…'; await api('sync', {}).catch(() => 0); ctx.again(); } }, 'Look again now');
  return h('div', { class: 'fresh' }, home.sources.filter(s => !s.off).map(s => h('span', {}, `${s.name}: ${s.at ? ago(s.at) : 'not read yet'}`)), b);
}
