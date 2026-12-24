// Looking a cleanup over before it runs: what goes, what stays, what comes back, and how sure that is.
import { h, put, api, bytes, many, fan, pick, sheet, busy, up, day, now, say, oops } from './lib.js';

export async function review(start, ctx) {
  const c = { jobs: 'remove', copies: ['download', 'library', 'other'], manager: 'unmonitor', block: false, refresh: true, forever: false, ...start };
  const s = sheet('Look it over', 'Nothing has happened yet.');
  put(s.body, h('p', { class: 'soft' }, 'Checking every file again…'));
  let sure = false, home = ctx.last(), turn = 0;
  const load = async () => {
    const me = ++turn; let p;
    try { p = await api('preview', c); } catch (e) { return put(s.body, h('p', { class: 'verdict no' }, e.message)); }
    if (me === turn) show(p);
  };
  const change = (k, v) => { c[k] = v; sure = false; load(); };

  function show(p, changed) {
    const T = p.totals, gain = Math.max(T.now, T.later), blocks = p.blocks || [];
    const n = p.titles?.length || p.names?.length || 0;
    const days = ctx.binDays ?? 14, back = new Date(now() + days * 864e5);
    const shelf = pool => home?.shelves.find(x => x.pool === pool);
    const go = h('button', { class: 'btn ' + (c.forever ? 'danger' : 'main'), disabled: blocks.length > 0 || c.forever && !sure || !p.steps.length, onclick: busy(null, async () => {
      try { const o = await api('run', { Plan: p.id }); s.close(); ctx.tray(null); location.hash = '#/op/' + o.id; }
      catch (e) { if (e.code === 409) { show(e.data, true); s.d.scrollTo(0, 0); } else oops(e); } }) }, c.forever ? `Delete ${many(n, 'title')} for good` : c.copies.length ? `Move ${many(n, 'title')} to the recycle bin` : 'Do it');
    put(s.body,
      changed ? h('p', { class: 'verdict mid' }, h('b', {}, 'Something changed since you looked, so nothing was done.'), h('br'), 'This is the new picture. Check it and confirm again.') : null,
      blocks.length ? h('div', { class: 'verdict no' }, h('b', {}, 'This cannot go ahead yet.'), blocks.map(b => h('p', {}, b.text, b.fix ? ' ' + b.fix : '', b.row && c.rows.length > 1 && c.rows.includes(b.row) ? [' ', h('button', { class: 'link', onclick: () => change('rows', c.rows.filter(r => r !== b.row)) }, `Leave ${b.title || 'it'} out`)] : null))) : null,
      h('div', { class: 'these' }, fan(c.rows.map((row, i) => ({ row, title: '' })), 14), h('p', { class: 'film' }, (p.titles || []).slice(0, 4).join(', ') + (n > 4 ? ` and ${n - 4} more` : ''))),
      c.copies.length ? [h('fieldset', { class: 'two', style: { border: 0, padding: 0 } }, h('legend', { class: 'hide' }, 'Where the files go'),
        fate(false, 'Recycle bin first', days ? `Can be put back until ${day(back)}. The space comes back when it is emptied.` : 'Can be put back until you empty it.'),
        fate(true, 'Delete for good', T.now || T.later ? 'The space comes back right away. The files cannot be put back.' : 'The files cannot be put back.')),
      (p.pools || []).map(x => { const sh = shelf(x.pool), g = c.forever ? x.now : x.later; if (!sh) return h('p', {}, `${x.name}: ${bytes(g)}`);
        const f = sh.free / sh.total * 100, w = g / sh.total * 100;
        return h('div', {}, h('div', { class: 'meter', role: 'img', 'aria-label': `${bytes(sh.free)} free now, ${bytes(sh.free + g)} after` }, h('i', { style: { width: f + '%' } }), h('u', { class: c.forever ? '' : 'wait', style: { right: f + '%', width: w + '%' } })),
          h('p', {}, h('b', {}, x.name), ': ', c.forever ? [bytes(sh.free), ' free now, ', h('b', { class: 'good' }, bytes(sh.free + g) + ' after')] : [bytes(sh.free), ' free now, and still that after. ', h('b', {}, bytes(g)), ' waits in the bin.'], x.unsure ? ` Another ${bytes(x.unsure)} cannot be promised.` : '')); }),
      !(p.pools || []).length ? h('p', {}, 'No space comes back from this.') : null] : h('p', { class: 'verdict mid' }, 'All files stay where they are.'),
      h('section', { class: 'sect' }, h('h2', {}, 'What to do'),
        h('div', { class: 'opt' }, h('span', {}, 'In the download program'), pick('Downloads', c.jobs, [['keep', 'Keep sharing'], ['stop', 'Stop'], ['remove', 'Remove']], v => change('jobs', v))),
        h('div', { class: 'opt' }, h('span', {}, 'Download copy'), pick('Download copy', c.copies.includes('download'), [[false, 'Keep'], [true, 'Remove']], v => side('download', v))),
        h('div', { class: 'opt' }, h('span', {}, 'Library copy'), pick('Library copy', c.copies.includes('library'), [[false, 'Keep'], [true, 'Remove']], v => side('library', v))),
        h('div', { class: 'opt' }, h('span', {}, 'In the manager'), pick('Manager', c.manager, [['leave', 'Leave as is'], ['unmonitor', 'Stop watching'], ['remove', 'Take off the list']], v => change('manager', v))),
        h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: c.block, onchange: e => change('block', e.target.checked) }), 'Never let these be added again by a list or a request'),
        h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: c.refresh, onchange: e => change('refresh', e.target.checked) }), 'Tell the media server to look again')),
      h('div', { class: 'cols' },
        part('What could bring it back', p.returns, x => up(x)), part('Worth knowing', p.warn, x => up(x)),
        part('What stays', p.stays, x => up(`${x.title}: ${x.text}`))),
      h('details', { class: 'sect', open: p.steps.length < 9 }, h('summary', {}, h('b', {}, `Every step, in order (${p.steps.length})`)), h('ol', { class: 'plain small', style: { 'margin-top': '14px' } }, p.steps.map(x => h('li', {}, x.text)))),
      h('div', { class: 'sheetfoot' }, c.forever ? h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: sure, onchange: e => { sure = e.target.checked; go.disabled = !sure || blocks.length > 0; } }), 'I know these files cannot be put back') : null, h('div', { class: 'bar' }, go, h('button', { class: 'btn', onclick: s.close }, 'Not now'))));
  }
  const side = (k, v) => { const ks = k === 'library' ? ['library', 'other'] : [k]; change('copies', v ? [...new Set([...c.copies, ...ks])] : c.copies.filter(x => !ks.includes(x))); };
  const fate = (v, t, d) => h('label', { class: 'fate' }, h('input', { type: 'radio', name: 'fate', checked: c.forever === v, onchange: () => change('forever', v) }), h('b', {}, t), h('span', { class: 'small' }, d));
  const part = (t, xs, f) => xs?.length ? h('section', { class: 'sect' }, h('h2', {}, t), h('ul', { class: 'plain small' }, xs.slice(0, 12).map(x => h('li', {}, f(x))), xs.length > 12 ? h('li', {}, `and ${xs.length - 12} more`) : null)) : null;
  load();
}

// confirmBin is the same careful look for the recycle bin: putting things back, or emptying it.
export async function confirmPlan(path, body, title, verb, ctx, danger) {
  const s = sheet(title, 'Nothing has happened yet.');
  let p; try { p = await api(path, body); } catch (e) { return put(s.body, h('p', { class: 'verdict no' }, e.message)); }
  let sure = !danger;
  const show = (p, changed) => {
    const blocks = p.blocks || [];
    const go = h('button', { class: 'btn ' + (danger ? 'danger' : 'main'), disabled: !sure || blocks.length > 0, onclick: busy(null, async () => { try { const o = await api('run', { Plan: p.id }); s.close(); location.hash = '#/op/' + o.id; } catch (e) { if (e.code === 409) show(e.data, true); else oops(e); } }) }, verb);
    put(s.body, changed ? h('p', { class: 'verdict mid' }, 'Something changed since you looked, so nothing was done. Check it again.') : null,
      blocks.length ? h('div', { class: 'verdict no' }, h('b', {}, 'This cannot go ahead yet.'), blocks.map(b => h('p', {}, b.text, b.fix ? ' ' + b.fix : ''))) : null,
      p.totals.now ? h('p', { class: 'verdict' }, h('b', {}, bytes(p.totals.now)), ' comes back.') : null,
      (p.stays || []).map(x => h('p', {}, up(x.text))), (p.warn || []).map(w => h('p', { class: 'verdict mid' }, up(w))),
      h('ol', { class: 'plain small' }, p.steps.map(x => h('li', {}, x.text))),
      danger ? h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: sure, onchange: e => { sure = e.target.checked; go.disabled = !sure || blocks.length > 0; } }), 'I know these files cannot be put back') : null,
      h('div', { class: 'bar' }, go, h('button', { class: 'btn', onclick: s.close }, 'Not now')));
  };
  show(p);
}
