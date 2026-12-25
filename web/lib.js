// Small shared helpers: asking the server, building elements, and saying numbers plainly.
export const $ = (s, r = document) => r.querySelector(s);

export function h(tag, props, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'class') e.className = v;
    else if (k === 'style' && typeof v === 'object') for (const [a, b] of Object.entries(v)) e.style.setProperty(a, b);
    else if (['value', 'checked', 'disabled', 'indeterminate', 'selected'].includes(k)) e[k] = v;
    else e.setAttribute(k, v === true ? '' : v);
  }
  add(e, kids);
  return e;
}
export function add(e, kids) {
  for (const k of kids.flat(9)) if (k != null && k !== false) e.append(k.nodeType ? k : String(k));
  return e;
}
export function put(e, ...kids) { e.replaceChildren(); return add(e, kids); }
export function svg(tag, props) { const e = document.createElementNS('http://www.w3.org/2000/svg', tag); for (const k in props) e.setAttribute(k, props[k]); return e; }

export class Problem extends Error { constructor(code, text, data) { super(text); this.code = code; this.data = data; } }

export async function api(path, body) {
  let r;
  try {
    r = await fetch('api/' + path, body === undefined ? { headers: { 'X-Outtakarr': '1' } } : { method: 'POST', headers: { 'X-Outtakarr': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  } catch { throw new Problem(0, 'Outtakarr is not answering. Check that it is still running.'); }
  let j = null;
  try { j = await r.json(); } catch { throw new Problem(r.status, 'Outtakarr gave an answer this page could not read.'); }
  const at = r.headers.get('X-Outtakarr-As-Of');
  if (at) dispatchEvent(new CustomEvent('asof', { detail: at === 'now' ? null : at }));
  if (!r.ok) {
    if (r.status === 401 && path !== 'login') dispatchEvent(new Event('signedout'));
    throw new Problem(r.status, up(j.error || 'That did not work'), j.data);
  }
  return j;
}

export const up = s => s ? s[0].toUpperCase() + s.slice(1) + (/[.!?”]$/.test(s) ? '' : '.') : s;
export const G = 2 ** 30;
export function bytes(n) {
  if (n == null) return 'unknown';
  const u = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']; let i = 0, x = Math.abs(n);
  while (x >= 1024 && i < 5) { x /= 1024; i++; }
  return (n < 0 ? '−' : '') + (x >= 100 || i < 2 || Number.isInteger(x) ? Math.round(x) : x.toFixed(i === 4 ? 2 : 1)) + ' ' + u[i];
}
export const many = (n, one, more) => n.toLocaleString() + ' ' + (n === 1 ? one : more || one + 's');
export let now = () => Date.now(), skew = 0;
export function clock(t) { const d = new Date(t) - Date.now(); now = () => Date.now() + d; }
export function ago(t) {
  if (!t) return null;
  const s = (now() - new Date(t)) / 1000, a = Math.abs(s);
  const f = a < 90 ? 'a minute' : a < 5400 ? many(Math.round(a / 60), 'minute') : a < 129600 ? many(Math.round(a / 3600), 'hour') : a < 5.2e6 ? many(Math.round(a / 86400), 'day') : a < 6.3e7 ? many(Math.round(a / 2.63e6), 'month') : (a / 3.156e7).toFixed(1) + ' years';
  return a < 45 ? 'just now' : s > 0 ? f + ' ago' : 'in ' + f;
}
export const day = t => new Date(t).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
export const when = t => new Date(t).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });

// A cover starts as a plain sleeve with the title set on it. The real poster slides in over that once it arrives, and
// if there is none, the sleeve is the cover.
// What it looks like follows from what it is: a film comes in a case, a record in a jewel box, a book has a spine to
// open, a comic has staples.
export const shape = x => !x ? '' : x.of ? x.of : x.kind === 'book' ? x.form || 'pages' : { movie: 'disc' + (x.resolution > 1080 ? ' uhd' : x.resolution && x.resolution < 720 ? ' dvd' : ''), show: 'set', music: 'cd' }[x.kind] || '';
export const did = x => x?.kind === 'book' ? x.form === 'audiobook' ? 'heard' : 'read' : x?.kind === 'music' ? 'heard' : 'played'; // "Nobody has read it"
export function cover(row, title, wide, x) {
  const i = row && row !== 't:' ? h('img', { alt: '', loading: 'lazy', decoding: 'async', onload: () => i.classList.add('in'), onerror: () => { i.remove(); cloth(c, title); } }) : null;
  const c = h('span', { class: ('cover ' + shape(x)).trim() }, wide ? h('span', { class: 'film', style: { '--long': Math.max(...String(title).split(/[\s-]+/).map(w => w.length), 6) } }, title) : null, i);
  if (i) i.src = 'api/art?row=' + encodeURIComponent(row); else cloth(c, title);
  return c;
}
// With no picture of its own it is bound in cloth, in a color that is always the same for the same title.
const cloths = ['#7a2e35', '#2f5148', '#2c4668', '#6b4a26', '#5a3a5e', '#8a5a2b', '#38505a', '#5f6b3a', '#883f2c', '#454a72'];
export function clothOf(title = '') { let n = 7; for (const x of title) n = (n * 31 + x.codePointAt(0)) >>> 0; return cloths[n % cloths.length]; }
function cloth(c, title) {
  c.classList.add('cloth'); for (const e of [c, c.closest('.case')]) e?.style.setProperty('--c', clothOf(title));
}
export function fan(items, most = 5) { // a few covers, overlapping, to say "these"
  const seen = new Map(items.filter(x => x.row).map(x => [x.row, x]));
  return h('span', { class: 'fan', 'aria-hidden': 'true' }, [...seen.values()].slice(0, most).map(x => cover(x.row, x.title, false, x)));
}

let hush;
export function say(t) { const e = $('#say'); e.textContent = t; clearTimeout(hush); hush = setTimeout(() => e.textContent = '', 5000); }
export const oops = e => say(e.message || String(e));
export function busy(b, f) { return async ev => { b = ev.currentTarget; b.disabled = true; try { await f(ev); } catch (e) { oops(e); } finally { b.disabled = false; } }; }

// steady redraws a part of the page and leaves the keyboard where it was.
export function steady(el, draw) {
  const name = e => (e.closest('[role=radiogroup]')?.ariaLabel || '') + '|' + (e.getAttribute('aria-label') || e.closest('label')?.textContent || e.textContent);
  const at = document.activeElement, was = el.contains(at) && name(at); draw();
  if (was) [...el.querySelectorAll('button, input, a, summary')].find(e => name(e) === was)?.focus({ preventScroll: true });
}

export function pick(name, value, opts, on, off) { // a row of choices, one of which is always on
  const id = name + Math.random().toString(36).slice(2);
  const long = opts.reduce((n, o) => n + o[1].length, 0) > 28; // stands as a stack where a phone has no room for it beside each other
  return h('div', { class: long ? 'pick long' : 'pick', role: 'radiogroup', 'aria-label': name }, opts.map(([v, t]) => h('label', {}, h('input', { type: 'radio', name: id, checked: v === value, disabled: off, onchange: () => on(v) }), h('span', {}, t))));
}
export function sheet(title, sub, art) {
  const back = document.activeElement;
  const body = h('div', { class: 'sheetbody' });
  const head = h('div', {}, h('h2', { class: art ? 'film' : '' }, title), sub ? h('p', { class: 'soft' }, sub) : null);
  const d = h('dialog', { class: 'sheet', 'aria-label': title }, h('div', { class: 'sheethead' + (art ? ' arty' : '') }, art, head, h('button', { class: 'x', 'aria-label': 'Close', onclick: () => d.close() }, '×')), body);
  d.addEventListener('close', () => { d.remove(); back?.focus?.(); });
  d.addEventListener('click', e => { if (e.target === d) d.close(); });
  document.body.append(d); d.showModal();
  return { d, head, body, close: () => d.close() };
}
export const saved = { get(k, d) { try { return JSON.parse(localStorage.getItem('ott.' + k) ?? localStorage.getItem('rcl.' + k)) ?? d; } catch { return d; } }, set(k, v) { try { localStorage.setItem('ott.' + k, JSON.stringify(v)); } catch { /* private window */ } } };
