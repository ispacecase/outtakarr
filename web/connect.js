// Adding or changing one connection: which program, where it is, does it answer, and do its folders line up.
import { h, put, api, busy, sheet, up, say, oops } from './lib.js';

const names = { user: 'User name', password: 'Password', apiKey: 'API key', token: 'Token' };
const groups = { downloads: 'Download programs', manager: 'Managers', player: 'Media servers', requests: 'Requests', extra: 'Extras' };
export const order = Object.keys(groups);
export const familyName = f => groups[f] || 'Others';

export function family(kinds, on) {
  return h('div', { class: 'kinds' }, Object.entries(groups).map(([f, t]) => { const ks = kinds.filter(k => k.family === f); return ks.length ? h('div', {}, h('h3', {}, t), h('div', { class: 'dirs' }, ks.map(k => h('button', { class: 'chip', type: 'button', onclick: () => on(k) }, k.name)))) : null; }));
}

export async function connect(c, kinds, saved) {
  const k = kinds.find(x => x.id === c.kind), hosts = await api('hosts');
  const s = sheet(c.id ? c.name : k.name, k.hint), out = h('div', { 'aria-live': 'polite' });
  const now = { mappings: [], options: {}, secret: {}, ...structuredClone(c) }; now.mappings ||= []; now.options ||= {}; now.secret ||= {};
  const text = (label, get, set, props = {}) => h('label', { class: 'f' }, label, h('input', { type: 'text', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false', value: get() || '', oninput: e => set(e.target.value), ...props }));
  const maps = h('div');
  const drawMaps = () => put(maps, now.mappings.map((m, i) => h('div', { class: 'rule' }, h('input', { type: 'text', 'aria-label': 'Folder as the program knows it', placeholder: 'as the program knows it', value: m.remote, oninput: e => m.remote = e.target.value }), 'is', h('input', { type: 'text', 'aria-label': 'Folder as this machine knows it', placeholder: 'as this machine knows it', value: m.local, oninput: e => m.local = e.target.value }), h('button', { class: 'link', type: 'button', onclick: () => { now.mappings.splice(i, 1); drawMaps(); } }, 'Remove'))), h('button', { class: 'link', type: 'button', onclick: () => { now.mappings.push({ remote: '', local: '' }); drawMaps(); more.open = true; } }, 'Add a folder name'));
  const more = h('details', { class: 'sect', open: now.mappings.length > 0 }, h('summary', {}, 'More'),
    h('div', { class: 'form', style: { 'margin-top': '10px' } }, h('div', {}, h('b', {}, 'Folder names'), h('p', { class: 'soft small' }, 'When this program runs in a container or on another machine, it may know the same folder by another name.'), maps),
      hosts.length ? h('label', { class: 'f' }, 'Its files are on', h('select', { onchange: e => now.host = e.target.value }, h('option', { value: 'local' }, 'This machine'), hosts.map(x => h('option', { value: x.id, selected: now.host === x.id }, x.name)))) : null,
      (k.asks || []).map(a => h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: now.options[a.id] === 'yes', onchange: e => { e.target.checked ? now.options[a.id] = 'yes' : delete now.options[a.id]; } }), h('span', {}, h('b', {}, a.text), h('div', { class: 'soft small' }, a.why)))),
      text('Extra login in front of it', () => now.options.proxyUser, v => now.options.proxyUser = v, { placeholder: 'user name, if a web server asks for one first' }),
      text('Password for that login', () => now.secret.proxyPassword, v => now.secret.proxyPassword = v, { type: 'password' }),
      h('label', { class: 'f' }, 'Its own certificate', h('small', {}, 'Paste it here if the program uses one your machine does not know.'), h('textarea', { rows: 3, oninput: e => now.options.ca = e.target.value }, now.options.ca || ''))));
  drawMaps();

  const check = async () => {
    put(out, h('p', { class: 'soft' }, 'Asking…'));
    let r; try { r = await api('conn/test', now); } catch (e) { put(out, h('div', { class: 'verdict no' }, h('b', {}, 'It did not work.'), h('p', {}, e.message))); return false; }
    const fits = new Map(); for (const f of r.folders) if (!f.there && f.from && f.to) fits.set(f.from, f.to);
    const lost = r.folders.filter(f => !f.found && !(f.from && f.to));
    put(out, h('div', { class: 'verdict' }, h('b', {}, `${r.probe.product} ${r.probe.version} answers.`), Object.entries(r.probe.can || {}).filter(([, v]) => v !== 'yes').map(([a, v]) => h('p', {}, `${up(a).replace('.', '')}: ${v}`)), (r.probe.notes || []).map(n => h('p', {}, n))),
      [...fits].map(([a, b]) => h('div', { class: 'verdict mid' }, h('b', {}, 'It uses another name for the same folder.'), h('p', { class: 'path' }, `It says ${a}. Here that is ${b}.`), h('button', { class: 'btn', type: 'button', onclick: () => { now.mappings = [...now.mappings.filter(m => m.remote && m.remote !== a), { remote: a, local: b }]; drawMaps(); check(); } }, 'Use that'))),
      lost.length ? h('p', { class: 'soft small' }, `Not in an allowed folder yet: ${lost.slice(0, 3).map(f => f.path).join(', ')}`) : null);
    return true;
  };
  put(s.body, h('form', { class: 'form', onsubmit: async e => {
    e.preventDefault(); const b = e.submitter; b.disabled = true;
    try { if (await check()) { await api('conn', now); say(`${now.name || k.name} is connected.`); s.close(); await saved(); } } catch (x) { oops(x); } b.disabled = false;
  } }, text('Address', () => now.url, v => now.url = v, { required: true, placeholder: k.url }),
  k.fields.map(f => f === 'user' ? text(names.user, () => now.user, v => now.user = v) : text(names[f] || up(f), () => now.secret[f], v => now.secret[f] = v, { type: 'password' })),
  text('Call it', () => now.name, v => now.name = v, { placeholder: k.name }), more, out,
  h('div', { class: 'bar' }, h('button', { class: 'btn main' }, c.id ? 'Test and save' : 'Test and connect'), h('button', { class: 'btn', type: 'button', onclick: busy(null, check) }, 'Only test'),
    c.id ? h('button', { class: 'link', type: 'button', style: { 'margin-left': 'auto' }, onclick: busy(null, async () => { await api('conn/drop', { ID: c.id }); say(`${c.name} is forgotten. Nothing in it was changed.`); s.close(); await saved(); }) }, 'Forget this connection') : null)));
  s.body.querySelector('input')?.focus();
}
