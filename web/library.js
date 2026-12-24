// The library as a list: everything known, to sort, narrow, group and choose from.
import { h, put, api, bytes, many, ago, saved, sheet, cover, up, oops, say } from './lib.js';
import { openTitle } from './title.js';
import { review } from './review.js';

export const cols = { title: 'Title', size: 'Size', back: 'Space back', watchedAll: 'Everyone watched', watchedAny: 'Anyone watched', watchedBy: 'Watched by', percent: 'Watched %', lastWatched: 'Last watched', ratio: 'Ratio', uploaded: 'Uploaded', age: 'Age', seeded: 'Time seeded', idle: 'No uploads for', added: 'Added', seeders: 'Others sharing', tracker: 'Tracker', quality: 'Quality', resolution: 'Resolution', manager: 'Manager', status: 'Manager status', requester: 'Asked for by', requesterWatched: 'Asker watched', requestEnded: 'Request ended', links: 'File names', copies: 'Copies', protected: 'Protected', protectedBy: 'Protected by', freeleech: 'Freeleech', pool: 'Drive', client: 'Download program', category: 'Category', state: 'Download state', audio: 'Audio', episodes: 'Episodes', year: 'Year', kind: 'Kind', score: 'Missable', ready: 'Can go' };
const levels = { title: 'Titles', group: 'Seasons and albums', unit: 'Episodes and tracks', job: 'Downloads', file: 'Files' };
const plain = ['title', 'size', 'back', 'watchedAll', 'ratio', 'age', 'score', 'ready'];
const yn = v => v == null ? null : v ? 'Yes' : 'No';
const show = {
  size: r => bytes(r.size), back: r => r.back == null ? null : bytes(r.back), watchedAll: r => yn(r.watchedAll), watchedAny: r => yn(r.watchedAny), watchedBy: r => r.viewers?.filter(v => v.watched).map(v => v.name).join(', ') || 'Nobody',
  percent: r => r.percent == null ? null : Math.round(r.percent) + '%', lastWatched: r => ago(r.lastWatched), ratio: r => r.ratio == null ? null : r.ratio.toFixed(2), uploaded: r => r.uploaded == null ? null : bytes(r.uploaded), age: r => ago(r.done)?.replace(' ago', ''), seeded: r => r.seeded == null ? null : many(Math.round(r.seeded), 'day'), idle: r => ago(r.active)?.replace(' ago', ''), added: r => ago(r.added),
  tracker: r => r.trackers?.join(', '), quality: r => r.quality?.join(', '), resolution: r => r.resolution ? r.resolution + 'p' : null, manager: r => r.managers?.join(', ') || 'None', requester: r => r.requester?.join(', ') || 'Nobody', requesterWatched: r => r.requester?.length ? yn(r.requesterWatched) : 'Not asked for', requestEnded: r => r.requester?.length ? yn(r.requestEnded) : 'Not asked for',
  protected: r => r.reasons?.length ? 'Yes' : 'No', protectedBy: r => r.reasons?.map(x => x.text).join('; ') || 'Nothing', pool: r => r.pools?.join(', '), client: r => r.clients?.join(', ') || 'None', category: r => r.category?.join(', ') || 'None', state: r => r.state?.join(', ') || 'No download', audio: r => r.audio?.join(', '), episodes: r => r.episodes || null, year: r => r.year || null, score: r => Math.round(r.score), ready: r => yn(r.ready), freeleech: r => yn(r.freeleech),
};
// On a phone a row is one plain sentence instead of a line of unlabelled numbers.
const line = r => [r.watchedAll ? 'Everyone has watched it' : r.watchedAny ? 'Some have watched it' : r.watchedAny === false ? 'Nobody has watched it' : 'Not known who watched it', r.ratio == null ? null : `ratio ${r.ratio.toFixed(2)}`, r.done ? `${ago(r.done).replace(' ago', '')} old` : null, r.back != null && r.back < r.size * .95 ? `${bytes(r.back)} would come back` : null].filter(Boolean).join(', ') + '. ' + (r.ready ? 'Can go.' : r.ready === false ? 'Stays: ' + (r.reasons?.[0]?.text || 'something needs it') : 'Not sure it can go.');
const right = new Set(['size', 'back', 'ratio', 'uploaded', 'percent', 'score', 'seeders', 'links', 'copies', 'episodes', 'year', 'resolution']);

let open = false, q = { level: 'title', sort: 'size', desc: true, q: '', group: '', filter: null }, columns = saved.get('cols', plain), chosen = new Map(), view = 'all', views = [];

export async function library(main, ctx) {
  views = await api('views');
  const bar = h('div'), info = h('p', { class: 'soft small' }), body = h('div', { class: 'tablewrap' }), rules = h('div');
  put(main, h('h1', {}, 'Library'), bar, rules, info, body);
  let rows = [], total = 0, res;

  const load = async more => {
    try { res = await api('rows', { ...q, offset: more ? rows.length : 0, limit: 100 }); } catch (e) { return put(body, h('p', { class: 'verdict no' }, e.message)); }
    rows = more ? rows.concat(res.rows) : res.rows; total = res.total; table();
  };
  let wait; const soon = () => { clearTimeout(wait); wait = setTimeout(load, 180); };
  const set = o => { Object.assign(q, o); view = ''; head(); load(); };

  function head() {
    put(bar, h('div', { class: 'views', role: 'group', 'aria-label': 'Saved views' }, views.map(v => h('button', { class: 'chip', 'aria-pressed': String(view === v.id), onclick: () => { view = v.id; Object.assign(q, { level: v.level, sort: v.sort || 'size', desc: !!v.desc, group: v.group || '', filter: v.filter || null, q: '' }); if (v.columns?.length) columns = v.columns; chosen.clear(); head(); load(); } }, v.name))),
      h('div', { class: 'bar tools' + (open ? ' open' : '') }, h('input', { type: 'search', placeholder: 'Search titles, people, trackers', 'aria-label': 'Search', value: q.q, oninput: e => { q.q = e.target.value; soon(); } }),
        h('button', { class: 'chip phoneonly', 'aria-expanded': String(open), onclick: () => { open = !open; head(); } }, open ? 'Hide choices' : 'Sort, group, filter'),
        h('select', { 'aria-label': 'Show', onchange: e => { chosen.clear(); set({ level: e.target.value }); } }, Object.entries(levels).map(([k, v]) => h('option', { value: k, selected: q.level === k }, v))),
        h('select', { 'aria-label': 'Sort by', onchange: e => set({ sort: e.target.value }) }, Object.entries(cols).map(([k, v]) => h('option', { value: k, selected: q.sort === k }, 'By ' + v.toLowerCase()))),
        h('button', { class: 'chip', 'aria-label': q.desc ? 'Largest first. Switch the order' : 'Smallest first. Switch the order', onclick: () => set({ desc: !q.desc }) }, q.desc ? 'High to low' : 'Low to high'),
        h('select', { 'aria-label': 'Group by', onchange: e => set({ group: e.target.value }) }, h('option', { value: '' }, 'No groups'), Object.entries(cols).filter(([k]) => k !== 'title').map(([k, v]) => h('option', { value: k, selected: q.group === k }, 'Group by ' + v.toLowerCase()))),
        h('button', { class: 'chip', onclick: chooseCols }, 'Columns'), h('button', { class: 'chip', onclick: () => { q.filter ||= { all: [] }; if (!q.filter.all && !q.filter.any) q.filter = { all: [q.filter] }; (q.filter.all || q.filter.any).push({ field: 'size', op: '>=', value: 10 * 2 ** 30 }); view = ''; head(); load(); } }, 'Add a filter')));
    drawRules();
  }

  function drawRules() {
    if (!q.filter) return put(rules);
    let f = q.filter; if (f.field) f = q.filter = { all: [f] };
    const any = !!f.any, list = f.any || f.all || [];
    const kind = k => ctx.fields[k];
    const opsFor = k => ({ yesno: [['is', 'is'], ['unknown', 'is unknown']], text: [['has', 'contains'], ['is', 'is'], ['not', 'is not'], ['unknown', 'is unknown']] })[kind(k)] || [['>=', 'at least'], ['<=', 'at most'], ['unknown', 'is unknown'], ['known', 'is known']];
    const done = () => { if (!list.length) q.filter = null; view = ''; drawRules(); load(); };
    put(rules, h('div', {}, list.length > 1 ? h('div', { class: 'rule' }, 'Match', h('select', { 'aria-label': 'Match all or any', onchange: e => { q.filter = { [e.target.value]: list }; done(); } }, h('option', { value: 'all', selected: !any }, 'all of these'), h('option', { value: 'any', selected: any }, 'any of these'))) : null,
      list.map((r, i) => r.field ? h('div', { class: 'rule' },
        h('select', { 'aria-label': 'Column', onchange: e => { r.field = e.target.value; r.op = opsFor(r.field)[0][0]; r.value = kind(r.field) === 'yesno' ? true : kind(r.field) === 'text' ? '' : 0; done(); } }, Object.entries(cols).map(([k, v]) => h('option', { value: k, selected: r.field === k }, v))),
        h('select', { 'aria-label': 'Test', onchange: e => { r.op = e.target.value; done(); } }, opsFor(r.field).map(([k, v]) => h('option', { value: k, selected: r.op === k }, v))),
        r.op === 'unknown' || r.op === 'known' ? null : kind(r.field) === 'yesno' ? h('select', { 'aria-label': 'Value', onchange: e => { r.value = e.target.value === 'yes'; done(); } }, h('option', { value: 'yes', selected: r.value === true }, 'yes'), h('option', { value: 'no', selected: r.value === false }, 'no'))
          : [h('input', { type: kind(r.field) === 'text' ? 'text' : 'number', step: 'any', 'aria-label': 'Value', value: kind(r.field) === 'bytes' ? +(r.value / 2 ** 30).toFixed(2) : r.value, oninput: e => { r.value = kind(r.field) === 'text' ? e.target.value : +e.target.value * (kind(r.field) === 'bytes' ? 2 ** 30 : 1); view = ''; soon(); } }), { bytes: 'GiB', days: 'days' }[kind(r.field)]],
        h('button', { class: 'link', onclick: () => { list.splice(i, 1); done(); } }, 'Remove')) : h('div', { class: 'rule' }, 'A group of filters', h('button', { class: 'link', onclick: () => { list.splice(i, 1); done(); } }, 'Remove'))),
      ctx.level >= 2 ? h('button', { class: 'link', onclick: saveView }, 'Save this as a view') : null));
  }

  async function saveView() {
    const s = sheet('Save this view'), i = h('input', { type: 'text', 'aria-label': 'Name', placeholder: 'Name' });
    put(s.body, h('form', { class: 'form', onsubmit: async e => { e.preventDefault(); if (!i.value.trim()) return; try { views = await api('views', [...views, { name: i.value.trim(), level: q.level, filter: q.filter, sort: q.sort, desc: q.desc, group: q.group, columns }]); view = views.at(-1).id; s.close(); head(); } catch (x) { oops(x); } } }, i, h('button', { class: 'btn main' }, 'Save view'),
      views.length ? h('div', {}, h('h3', {}, 'Your views'), views.map(v => h('div', { class: 'rule' }, v.name, h('button', { class: 'link', type: 'button', onclick: async () => { views = await api('views', views.filter(x => x !== v)); s.close(); head(); } }, 'Delete')))) : null)); i.focus();
  }

  function chooseCols() {
    const s = sheet('Columns', 'Tick what to show. Move the shown ones up or down.');
    const draw = () => put(s.body, h('ul', { class: 'plain' }, [...columns, ...Object.keys(cols).filter(k => !columns.includes(k))].filter(k => k !== 'title').map(k => { const i = columns.indexOf(k), mv = d => { const j = i + d; [columns[i], columns[j]] = [columns[j], columns[i]]; keep(); };
      return h('li', { style: { display: 'flex', gap: '12px', 'align-items': 'center' } }, h('label', { class: 'check', style: { flex: 1, padding: 0 } }, h('input', { type: 'checkbox', checked: i > 0, onchange: () => { if (i > 0) columns.splice(i, 1); else columns.push(k); keep(); } }), cols[k]), i > 0 ? [h('button', { class: 'link', disabled: i < 2, 'aria-label': `Move ${cols[k]} up`, onclick: () => mv(-1) }, 'Up'), h('button', { class: 'link', disabled: i === columns.length - 1, 'aria-label': `Move ${cols[k]} down`, onclick: () => mv(1) }, 'Down')] : null); })), h('p', { class: 'bar' }, h('button', { class: 'link', onclick: () => { columns = [...plain]; keep(); } }, 'Back to the usual ones')));
    const keep = () => { saved.set('cols', columns); draw(); table(); }; draw();
  }

  function table() {
    put(info, `${many(total, 'match', 'matches')}, ${bytes(res.size)}.`, res.unsure ? [' ', h('b', {}, `${res.unsure.toLocaleString()} left out`), ' because the answer is not known for them.'] : '');
    if (!rows.length) return put(body, h('div', { class: 'empty' }, h('h2', {}, 'Nothing matches'), h('p', {}, res.of ? 'Loosen a filter, or pick “Everything” above.' : 'Connect a download program or a manager in Settings to fill your library.')));
    const allOn = rows.every(r => chosen.has(r.key)), op = ctx.level >= 2, starts = new Map((res.groups || []).map(g => [g.start, g]));
    const cell = (r, k, i) => { const v = show[k] ? show[k](r) : r[k]; return h('td', { class: (right.has(k) ? 'r' : '') + (k === 'size' ? ' big' : i > 4 ? ' x2 wide' : ' x2') }, v == null || v === '' ? h('span', { class: 'unk' }, 'unknown') : v); };
    put(body, h('table', { class: 'lib' }, h('thead', {}, h('tr', {}, op ? h('th', { class: 'sel' }, h('input', { type: 'checkbox', 'aria-label': 'Choose everything on this page', checked: allOn, onchange: () => { rows.forEach(r => allOn ? chosen.delete(r.key) : chosen.set(r.key, r)); table(); } })) : null,
      columns.map(k => h('th', { class: right.has(k) ? 'r' : '', 'aria-sort': q.sort === k ? (q.desc ? 'descending' : 'ascending') : null }, h('button', { onclick: () => set({ sort: k, desc: q.sort === k ? !q.desc : true }) }, cols[k], q.sort === k ? (q.desc ? ' ↓' : ' ↑') : ''))))),
      h('tbody', {}, rows.map((r, i) => [starts.has(i) ? h('tr', { class: 'grouprow' }, h('td', { colspan: columns.length + 1 }, `${starts.get(i).name} `, h('span', { class: 'soft' }, `${many(starts.get(i).count, 'row')}, ${bytes(starts.get(i).size)}`))) : null,
        h('tr', { class: chosen.has(r.key) ? 'on' : '' }, op ? h('td', { class: 'sel' }, h('input', { type: 'checkbox', 'aria-label': 'Choose ' + r.name, checked: chosen.has(r.key), onchange: e => { e.target.checked ? chosen.set(r.key, r) : chosen.delete(r.key); table(); } })) : null,
          columns.map((k, n) => k === 'title' ? h('td', { class: 'ttl' }, h('button', { class: 'thumb', tabindex: -1, 'aria-hidden': 'true', onclick: () => openTitle(r.key, ctx) }, cover(r.key, r.title)), h('div', { class: 'name film' }, h('button', { onclick: () => openTitle(r.key, ctx) }, r.level === 'title' ? r.title : r.name)), h('div', { class: 'soft small' }, [r.level !== 'title' && r.title !== r.name ? r.title : null, r.year || null, r.sub].filter(Boolean).join(', '))) : cell(r, k, n)), h('td', { class: 'line' }, line(r)))]))),
      rows.length < total ? h('p', { class: 'bar' }, h('button', { class: 'btn', onclick: () => load(true) }, `Show more (${rows.length} of ${total.toLocaleString()})`)) : null);
    if (!op) return;
    ctx.tray(chosen.size ? [h('div', {}, h('b', {}, many(chosen.size, 'chosen', 'chosen')), h('div', { class: 'soft small' }, `${bytes([...chosen.values()].reduce((n, r) => n + (r.size || 0), 0))} on paper`)),
      total > rows.length && chosen.size < total ? h('button', { class: 'btn', onclick: async () => { const a = await api('rows', { ...q, keys: true, limit: 1 }); a.keys.forEach(k => chosen.has(k) || chosen.set(k, rows.find(r => r.key === k) || { key: k, size: 0 })); table(); say(`All ${a.total.toLocaleString()} matches are chosen.`); } }, `Choose all ${total.toLocaleString()} matches`) : null,
      h('div', { class: 'end' }, h('button', { class: 'btn', onclick: () => { chosen.clear(); table(); } }, 'Clear'), h('button', { class: 'btn main', onclick: () => review({ rows: [...chosen.keys()] }, ctx) }, 'Look it over'))] : null);
  }
  head(); await load();
}
