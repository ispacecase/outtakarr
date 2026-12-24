// What one person's town and game are made of. It changes nothing for anybody else, and nothing on the drive.
import { h, put, api, sheet, many, pick, say, oops } from './lib.js';

export async function choose(st) {
  const x = await api('town/shelf'), p = x.pick, s = sheet('What is in your town'); let dirty = false;
  p.only ||= []; p.off ||= []; p.out ||= []; let all = !p.only.length;
  s.d.addEventListener('close', () => dirty && st.again());
  const n = h('p', { class: 'soft' }), save = async () => { dirty = true; try { await api('town/shelf', { ...p, only: all ? [] : p.only }); const y = await api('town/shelf'); x.left = y.left; put(n, `${y.n.toLocaleString()} of ${many(y.all, 'title')} are in it.`); } catch (e) { oops(e); } };
  const tick = (k, name, sub, list, flip) => { const on = list.includes(k) !== flip; return h('label', { class: 'switch' }, h('input', { type: 'checkbox', checked: on, onchange: e => { const i = list.indexOf(k), want = e.target.checked !== flip; if (want && i < 0) list.push(k); if (!want && i >= 0) list.splice(i, 1); save(); } }), h('span', {}, h('b', {}, name), h('small', {}, sub))); };
  const draw = () => {
    const kinds = x.places.filter(q => q.id.startsWith('kind:')), from = x.places.filter(q => !q.id.startsWith('kind:')), q = h('input', { type: 'search', placeholder: 'Leave out a title', 'aria-label': 'Leave out a title', oninput: () => find() }), found = h('div', { class: 'found' }); let t;
    const find = () => { clearTimeout(t); t = setTimeout(async () => { const xs = q.value.trim().length > 1 ? await api('trail/find?q=' + encodeURIComponent(q.value)).catch(() => []) : []; put(found, xs.slice(0, 6).map(y => h('button', { class: 'chip', type: 'button', onclick: async () => { p.out.push(y.row ? y.row.slice(2) : y.work); await save(); draw(); } }, y.name))); }, 250); };
    put(s.body, h('p', {}, 'Your town and your game are made of these. It is only for you.'), n,
      h('h3', {}, 'What sort of things'), kinds.map(k => tick(k.id, k.name, many(k.n, 'title'), p.off, true)),
      h('h3', {}, 'From where'), pick('From where', all, [[true, 'Everything I can see'], [false, 'Only these']], v => { all = v; if (!all && !p.only.length) p.only = []; draw(); save(); }),
      from.map(k => tick(k.id, k.name, (k.in && k.in !== 'folder' ? 'In ' + k.in + '. ' : k.in ? `A folder of ${k.of}. ` : '') + many(k.n, 'title'), all ? p.off : p.only, all)),
      h('h3', {}, 'And'), h('label', { class: 'switch' }, h('input', { type: 'checkbox', checked: p.played, onchange: e => { p.played = e.target.checked; save(); } }), h('span', {}, h('b', {}, 'Only what I have watched, read or listened to'))),
      q, found, x.left.length ? h('p', { class: 'bar' }, x.left.map(y => h('button', { class: 'chip', type: 'button', title: 'Let it back in', onclick: async () => { p.out = p.out.filter(k => k !== y.key); await save(); draw(); } }, y.name, ' ×'))) : null);
  };
  put(n, `${x.n.toLocaleString()} of ${many(x.all, 'title')} are in it.`); draw();
}
