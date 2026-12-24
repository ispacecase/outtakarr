// The one filter editor: the library narrows its list with it, and settings write keep rules and automatic rules with it.
import { h } from './lib.js';

export const cols = { title: 'Title', size: 'Size', back: 'Space back', watchedAll: 'Everyone watched', watchedAny: 'Anyone watched', watchedBy: 'Watched by', percent: 'Watched %', lastWatched: 'Last watched', ratio: 'Ratio', uploaded: 'Uploaded', age: 'Age', seeded: 'Time seeded', idle: 'No uploads for', added: 'Added', seeders: 'Others sharing', tracker: 'Tracker', quality: 'Quality', resolution: 'Resolution', manager: 'Manager', status: 'Manager status', requester: 'Asked for by', requesterWatched: 'Asker watched', requestEnded: 'Request ended', links: 'File names', copies: 'Copies', protected: 'Protected', protectedBy: 'Protected by', freeleech: 'Freeleech', pool: 'Drive', client: 'Download program', category: 'Category', state: 'Download state', audio: 'Audio', episodes: 'Episodes', year: 'Year', kind: 'Kind', elsewhere: 'Also streaming on', score: 'Missable', ready: 'Can go' };

export function another(f) {
  f ||= { all: [] };
  if (!f.all && !f.any) f = f.field ? { all: [f] } : { all: [] };
  (f.all || f.any).push({ field: 'size', op: '>=', value: 10 * 2 ** 30 });
  return f;
}

// change(filter, typing): typing is true while a value is being written, so the caller can keep the boxes in place.
export function filters(f, ctx, change) {
  if (f.field) f = { all: [f] };
  const any = !!f.any, list = f.any || f.all || [], kind = k => ctx.fields[k], G = 2 ** 30;
  const opsFor = k => ({ yesno: [['is', 'is'], ['unknown', 'is unknown']], text: [['has', 'contains'], ['is', 'is'], ['not', 'is not'], ['unknown', 'is unknown']] })[kind(k)] || [['>=', 'at least'], ['<=', 'at most'], ['unknown', 'is unknown'], ['known', 'is known']];
  const done = typing => change(list.length ? f : null, typing);
  const choose = (label, opts, now, on) => h('select', { 'aria-label': label, onchange: e => { on(e.target.value); done(); } }, opts.map(([k, v]) => h('option', { value: k, selected: now === k }, v)));
  const remove = i => h('button', { class: 'link', type: 'button', onclick: () => { list.splice(i, 1); done(); } }, 'Remove');
  return h('div', {}, list.length > 1 ? h('div', { class: 'rule' }, 'Match', choose('Match all or any', [['all', 'all of these'], ['any', 'any of these']], any ? 'any' : 'all', v => { f = { [v]: list }; })) : null,
    list.map((r, i) => {
      if (!r.field) return h('div', { class: 'rule' }, 'A group of filters', remove(i));
      const t = kind(r.field);
      return h('div', { class: 'rule' }, choose('Column', Object.entries(cols), r.field, v => { r.field = v; r.op = opsFor(v)[0][0]; r.value = kind(v) === 'yesno' ? true : kind(v) === 'text' ? '' : 0; }),
        choose('Test', opsFor(r.field), r.op, v => { r.op = v; }),
        r.op === 'unknown' || r.op === 'known' ? null : t === 'yesno' ? choose('Value', [['yes', 'yes'], ['no', 'no']], r.value ? 'yes' : 'no', v => { r.value = v === 'yes'; })
          : [h('input', { type: t === 'text' ? 'text' : 'number', step: 'any', 'aria-label': 'Value', value: t === 'bytes' ? +(r.value / G).toFixed(2) : r.value, oninput: e => { r.value = t === 'text' ? e.target.value : +e.target.value * (t === 'bytes' ? G : 1); done(true); } }), { bytes: 'GiB', days: 'days' }[t]], remove(i));
    }));
}

export function words(f) { // a filter as one plain sentence
  if (!f) return 'everything';
  if (f.field) { const G = 2 ** 30, v = f.field === 'size' || f.field === 'back' || f.field === 'uploaded' ? +(f.value / G).toFixed(1) + ' GiB' : f.value === true ? 'yes' : f.value === false ? 'no' : f.value; return `${cols[f.field].toLowerCase()} ${{ '>=': 'at least', '<=': 'at most', is: 'is', not: 'is not', has: 'contains', unknown: 'is unknown', known: 'is known' }[f.op]}${['unknown', 'known'].includes(f.op) ? '' : ' ' + v}`; }
  return (f.all || f.any || []).map(words).join(f.any ? ' or ' : ' and ') || 'everything';
}
