// Adding or changing one connection: which program, where it is, does it answer, and do its folders line up.
import { h, put, api, busy, sheet, up, say, oops } from './lib.js';

const names = { user: 'User name', password: 'Password', apiKey: 'API key', token: 'Token' };
const groups = { downloads: 'Download programs', manager: 'Managers', player: 'Films, shows and music', books: 'Books, audiobooks and comics', requests: 'Requests', extra: 'Extras' };
export const order = Object.keys(groups);
export const familyName = f => groups[f] || 'Others';

export function family(kinds, on) {
  return h('div', { class: 'kinds' }, Object.entries(groups).map(([f, t]) => { const ks = kinds.filter(k => (k.shelf || k.family) === f); return ks.length ? h('div', {}, h('h3', {}, t), h('div', { class: 'dirs' }, ks.map(k => h('button', { class: 'chip', type: 'button', onclick: () => on(k) }, k.name)))) : null; }));
}

// Signing in happens on Plex's own page, in its own tab. The tab is opened at once, because browsers only allow that on a click.
export async function plexSign(out, ask, done) {
  const tab = window.open('', '_blank'); if (tab) tab.opener = null;
  put(out, h('p', { class: 'soft' }, 'Asking Plex…'));
  let page; try { ({ page } = await api('plex/start', {})); } catch (e) { tab?.close(); put(out, h('p', { class: 'bad' }, e.message)); return; }
  if (tab) tab.location = page;
  put(out, h('p', {}, 'Sign in on the page from Plex, then come back here. ', h('a', { href: page, target: '_blank', rel: 'noopener noreferrer', class: 'link' }, tab ? 'Open that page again' : 'Open that page')), h('p', { class: 'soft small' }, 'Waiting for you to sign in…'));
  const mark = out.firstChild;
  for (let n = 0; n < 500 && mark.isConnected; n++) {
    await new Promise(r => setTimeout(r, 2000)); if (!mark.isConnected) return;
    let r; try { r = await api(ask, {}); } catch (e) { put(out, h('p', { class: 'bad' }, e.message)); return; }
    if (!r.waiting) return done(r);
  }
  if (mark.isConnected) put(out, h('p', { class: 'soft' }, 'Nobody signed in. Press the button to start again.'));
}

export async function connect(c, kinds, saved) {
  const k = kinds.find(x => x.id === c.kind), hosts = await api('hosts');
  const s = sheet(c.id ? c.name : k.name, k.hint), out = h('div', { 'aria-live': 'polite' });
  const now = { mappings: [], options: {}, secret: {}, ...structuredClone(c) }; now.mappings ||= []; now.options ||= {}; now.secret ||= {};
  const text = (label, get, set, props = {}) => h('label', { class: 'f' }, label, h('input', { type: 'text', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false', value: get() || '', oninput: e => set(e.target.value), ...props }));
  const maps = h('div');
  const drawMaps = () => put(maps, now.mappings.map((m, i) => h('div', { class: 'rule' }, h('input', { type: 'text', 'aria-label': 'Folder as the program knows it', placeholder: 'as the program knows it', value: m.remote, oninput: e => m.remote = e.target.value }), 'is', h('input', { type: 'text', 'aria-label': 'Folder as this machine knows it', placeholder: 'as this machine knows it', value: m.local, oninput: e => m.local = e.target.value }), h('button', { class: 'link', type: 'button', onclick: () => { now.mappings.splice(i, 1); drawMaps(); } }, 'Remove'))), h('button', { class: 'link', type: 'button', onclick: () => { now.mappings.push({ remote: '', local: '' }); drawMaps(); more.open = true; } }, 'Add a folder name'));
  // a file is read here and sent along like a password: it stays on the server and never comes back to a page
  const file = () => h('label', { class: 'f' }, 'File', c.id ? h('small', {}, 'Leave it empty to keep the one it has.') : null, h('input', { type: 'file', accept: '.csv,.json,.tsv,.txt', onchange: async e => { const f = e.target.files[0]; if (!f) return; if (f.size > 3.5e6) { e.target.value = ''; return oops(new Error('That file is over 3.5 MB. Split it, and import each part.')); } now.secret.file = await f.text(); now.name ||= f.name.replace(/\.\w+$/, ''); } }));
  const mine = new Set((now.options.services || '').split(',').filter(Boolean));
  const pick = xs => h('div', { class: 'sect' }, h('b', {}, 'Which ones do you pay for?'), h('input', { type: 'search', placeholder: 'Find a service', 'aria-label': 'Find a service', oninput: e => { for (const b of e.target.nextSibling.children) b.hidden = b.getAttribute('aria-pressed') !== 'true' && !b.textContent.toLowerCase().includes(e.target.value.toLowerCase()); } }),
    h('div', { class: 'dirs', style: { 'max-height': '220px', 'overflow-y': 'auto' } }, xs.toSorted((a, b) => mine.has('' + b.id) - mine.has('' + a.id)).map(x => h('button', { class: 'chip', type: 'button', 'aria-pressed': '' + mine.has('' + x.id), onclick: e => { const k = '' + x.id, on = !mine.has(k); on ? mine.add(k) : mine.delete(k); e.target.setAttribute('aria-pressed', on); now.options.services = [...mine].join(','); } }, x.name))));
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
    put(out, h('div', { class: 'verdict' }, h('b', {}, k.id === 'file' ? 'The file can be read.' : `${r.probe.product} ${r.probe.version ? r.probe.version + ' answers' : 'can be read'}.`), Object.entries(r.probe.can || {}).filter(([, v]) => v !== 'yes').map(([a, v]) => h('p', {}, `${up(a).replace('.', '')}: ${v}`)), (r.probe.notes || []).map(n => h('p', {}, n))), r.probe.choices ? pick(r.probe.choices) : null,
      [...fits].map(([a, b]) => h('div', { class: 'verdict mid' }, h('b', {}, 'It uses another name for the same folder.'), h('p', { class: 'path' }, `It says ${a}. Here that is ${b}.`), h('button', { class: 'btn', type: 'button', onclick: () => { now.mappings = [...now.mappings.filter(m => m.remote && m.remote !== a), { remote: a, local: b }]; drawMaps(); check(); } }, 'Use that'))),
      lost.length ? h('p', { class: 'soft small' }, `Not in an allowed folder yet: ${lost.slice(0, 3).map(f => f.path).join(', ')}`) : null);
    if (r.probe.choices && !mine.size) { out.querySelector('.sect')?.scrollIntoView({ block: 'nearest' }); return null; }
    return true;
  };
  const plexOut = h('div', { 'aria-live': 'polite' }), plex = k.id === 'plex' ? h('div', { class: 'form plexin' }, h('div', {}, h('button', { class: 'btn main', type: 'button', onclick: () => plexSign(plexOut, 'plex/servers', r => {
    const take = m => busy(null, async () => { try { const x = await api('plex/take', { Machine: m, ID: c.id || '' }); say(`${x.conn.name} is connected.`); s.close(); await saved(); } catch (e) { note.className = 'bad'; note.textContent = e.message; } }), note = h('p');
    put(plexOut, r.servers.length ? [h('h3', {}, 'Which server?'), h('p', { class: 'soft small' }, 'Outtakarr has not spoken to any of these. It only ever connects to the one you choose.'), h('ul', { class: 'picks' }, r.servers.map(x => h('li', {}, h('div', {}, h('b', { class: 'big' }, x.name), h('div', { class: 'soft small' }, x.owned ? 'Yours' : 'Shared with you, so only your own evenings can be seen')), h('div', { class: 'acts' }, h('button', { class: 'btn', type: 'button', onclick: take(x.machine) }, c.id ? 'Use this one' : 'Connect')))))] : h('p', {}, 'That account has no Plex server. Sign in with the account the server belongs to.'), note);
  }) }, 'Sign in with Plex')), plexOut) : null;
  const form = h('form', { class: 'form', onsubmit: async e => {
    e.preventDefault(); const b = e.submitter; b.disabled = true;
    try { if (await check()) { await api('conn', now); say(`${now.name || k.name} is connected.`); s.close(); await saved(); } } catch (x) { oops(x); } b.disabled = false;
  } }, k.url ? text('Address', () => now.url || (k.id === 'tmdb' ? now.url = k.url : ''), v => now.url = v, { required: true, placeholder: k.url }) : null, k.id === 'tmdb' ? text('Country', () => now.options.country ||= (navigator.language.split('-')[1] || 'US'), v => now.options.country = v.toUpperCase(), { maxlength: 2, size: 4, style: 'width:5em' }) : null,
  k.fields.map(f => f === 'file' ? file() : f === 'folder' ? text('Folder', () => now.options.folder, v => now.options.folder = v, { required: true, placeholder: '/home/you/books' }) : f === 'web' ? text('Calibre-Web’s app.db, if you use it', () => now.options.web, v => now.options.web = v, { placeholder: '/home/you/calibre-web/app.db' }) : f === 'user' ? text(names.user, () => now.user, v => now.user = v) : text(names[f] || up(f), () => now.secret[f], v => now.secret[f] = v, { type: 'password' })),
  text('Call it', () => now.name, v => now.name = v, { placeholder: k.name }), more, out,
  h('div', { class: 'bar' }, h('button', { class: 'btn main' }, c.id ? 'Test and save' : 'Test and connect'), h('button', { class: 'btn', type: 'button', onclick: busy(null, check) }, 'Only test'),
    c.id ? h('button', { class: 'link', type: 'button', style: { 'margin-left': 'auto' }, onclick: busy(null, async () => { await api('conn/drop', { ID: c.id }); say(`${c.name} is forgotten. Nothing in it was changed.`); s.close(); await saved(); }) }, 'Forget this connection') : null));
  put(s.body, plex, plex ? h('details', { class: 'sect', open: !!c.id }, h('summary', {}, 'Or type its address and token'), h('p', { class: 'soft small' }, 'The token is in Plex under Get Info, View XML: what follows X-Plex-Token= in the address of that page.'), form) : form);
  s.body.querySelector(plex ? '.btn' : 'input')?.focus();
}
