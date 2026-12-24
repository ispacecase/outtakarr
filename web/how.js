// What to do with a title. The same few choices are asked in three places: what you usually want (Settings), what this
// cleanup does, and what one title in it does differently. They are asked by the same code, so they always mean the same.
import { h, pick } from './lib.js';

const side = { library: ['library', 'other'], download: ['download'] };
export const has = (how, k) => how.copies.includes(k);
const copies = (how, k, on) => on ? [...new Set([...how.copies, ...side[k]])] : how.copies.filter(x => !side[k].includes(x));

// where the files go: two cards for a whole cleanup, one line for a single title
export const fate = (how, set, bin, gone) => h('fieldset', { class: 'two bare' }, h('legend', { class: 'hide' }, 'Where the files go'),
  [[false, 'Recycle bin first', bin], [true, 'Delete for good', gone]].map(([v, t, d]) => h('label', { class: 'fate' }, h('input', { type: 'radio', name: 'fate', 'aria-label': t, checked: how.forever === v, onchange: () => set({ forever: v }) }), h('b', {}, t), h('span', { class: 'small' }, d))));

const line = (t, p) => h('div', { class: 'opt' }, h('span', {}, t), p);
const box = (t, on, set) => h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: on, 'aria-label': t, onchange: e => set(e.target.checked) }), t);

export const choices = (how, set, one) => [
  one ? line('The files', pick('The files', how.forever, [[false, 'Recycle bin first'], [true, 'Delete for good']], v => set({ forever: v }))) : null,
  line('In the download program', pick('In the download program', how.jobs || 'keep', [['keep', 'Keep sharing'], ['stop', 'Stop'], ['remove', 'Remove']], v => set({ jobs: v }))),
  line('Download copy', pick('Download copy', has(how, 'download'), [[false, 'Keep'], [true, 'Remove']], v => set({ copies: copies(how, 'download', v) }))),
  line('Library copy', pick('Library copy', has(how, 'library'), [[false, 'Keep'], [true, 'Remove']], v => set({ copies: copies(how, 'library', v) }))),
  line('In the manager', pick('In the manager', how.manager || 'leave', [['leave', 'Leave as is'], ['unmonitor', 'Stop watching'], ['remove', 'Take off the list']], v => set({ manager: v }))),
  box('Never let it be added again by a list or a request', !!how.block, v => set({ block: v })),
  one ? null : box('Tell the media server to look again', !!how.refresh, v => set({ refresh: v })),
];

const said = {
  forever: v => v ? 'deleted for good' : 'recycle bin first',
  jobs: v => ({ stop: 'sharing stops', remove: 'download removed' })[v] || 'keeps sharing',
  manager: v => ({ unmonitor: 'no longer watched for', remove: 'taken off the list' })[v] || 'manager left as is',
  block: v => v ? 'never added again' : 'may be added again',
  copies: v => v.includes('download') ? v.includes('library') ? 'both copies go' : 'library copy stays' : v.includes('library') ? 'download copy stays' : 'files stay',
};
// tell puts choices that differ from the rest into a few words
export const tell = how => { const s = Object.keys(said).filter(k => k in how).map(k => said[k](how[k])).join(', '); return s && s[0].toUpperCase() + s.slice(1); };
export const same = (a, b) => Object.keys(said).concat('refresh').every(k => k === 'copies' ? String([...a.copies].sort()) === String([...b.copies].sort()) : (a[k] || '') === (b[k] || ''));
