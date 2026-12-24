// What automatic cleanup means to remove, while there is still time to say no.
import { h, put, api, bytes, many, ago, busy, cover, say, up, when } from './lib.js';
import { review } from './review.js';

export async function leaving(main, ctx) {
  const x = await api('proposals'), open = x.list.filter(p => p.state === 'waiting'), past = x.list.filter(p => p.state !== 'waiting'), op = ctx.level >= 2;
  const one = p => {
    const spared = new Set(p.kept || []), left = p.picks.filter(k => !k.rows.some(r => spared.has(r))), sum = left.reduce((n, k) => n + k.bytes, 0);
    return h('section', { class: 'sect' }, h('h2', {}, p.auto ? `Going ${ago(p.runAt)}` : 'Could go'), h('p', { class: 'soft' }, `${p.where} is getting full. ${many(left.length, 'title')}, ${bytes(sum)}. `, p.auto ? `This happens on ${when(p.runAt)} unless somebody objects.` : 'Nothing happens until you say so.'), p.why ? h('p', { class: 'verdict mid' }, up(p.why)) : null,
      h('div', { class: 'wall soon' }, p.picks.map(k => h('div', { class: 'card' + (k.rows.some(r => spared.has(r)) ? ' spared' : '') }, cover(k.rows[0], k.names[0], true), h('div', { class: 'film' }, k.names.join(', ')), h('div', { class: 'cap' }, bytes(k.bytes)),
        k.rows.some(r => spared.has(r)) ? h('span', { class: 'good small' }, 'Staying') : h('button', { class: 'btn', onclick: busy(null, async () => { if (op) await api('answer', { ID: p.id, Keep: k.rows }); else await api('mark', { kind: 'ask', row: k.rows[0] }); say(op ? 'It stays, for at least 90 days.' : 'Asked. It stays until somebody answers.'); ctx.again(); }) }, op ? 'Keep it' : 'Ask to keep it')))),
      op ? h('div', { class: 'bar' }, h('button', { class: 'btn main', onclick: () => review({ rows: left.flatMap(k => k.rows), jobs: 'remove', copies: ['download', 'library', 'other'], manager: 'unmonitor', refresh: true }, ctx) }, 'Look it over now'), h('button', { class: 'btn', onclick: busy(null, async () => { await api('answer', { ID: p.id, Off: true }); say('Called off.'); ctx.again(); }) }, 'Call it off')) : null);
  };
  put(main, h('h1', {}, open.length ? 'Leaving soon' : 'Nothing is leaving'), h('p', { class: 'lead' }, open.length ? 'There is still time to save something.' : x.mode === 'manual' ? 'Automatic cleanup is off, so things only go when somebody decides it.' : 'There is enough room for now.'),
    x.stop ? h('p', { class: 'verdict no' }, h('b', {}, 'The emergency stop is on. '), 'Nothing runs by itself.') : x.doubt ? h('p', { class: 'verdict mid' }, h('b', {}, 'On hold: '), x.doubt + '.') : null,
    op && !x.stop && x.mode !== 'manual' ? h('div', { class: 'bar' }, h('button', { class: 'btn danger', onclick: busy(null, async () => { await api('stop', { On: true }); say('Stopped.'); ctx.again(); }) }, 'Emergency stop')) : null, open.map(one),
    op && past.length ? h('section', { class: 'sect' }, h('h2', {}, 'Before'), h('ul', { class: 'plain' }, past.slice(0, 15).map(p => h('li', {}, h('b', {}, p.name || 'A rule'), `, ${{ done: 'done', vetoed: 'called off', dropped: 'dropped' }[p.state]} ${ago(p.ended)}. `, p.op ? h('a', { href: '#/op/' + p.op }, 'See what happened') : p.why ? up(p.why) : '')))) : null);
}
