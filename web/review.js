// Looking a cleanup over before it runs: what goes, what stays, what comes back, and how sure that is.
import { h, put, api, bytes, many, fan, cover, sheet, busy, up, day, ago, now, say, oops, steady } from './lib.js';
import { fate, choices, tell, same } from './how.js';

export async function review(start, ctx) {
  const { rows: picked, ...asked } = start;
  let rows = picked, how = { ...ctx.how, ...asked }, touched = false; // starts from what the owner usually wants
  const own = new Map(); // row: only what was set by hand for it, so the rest keeps following the batch
  const s = sheet('Look it over', 'Nothing has happened yet.');
  put(s.body, h('p', { class: 'soft' }, 'Checking every file again…'));
  let sure = false, home = ctx.last(), turn = 0, listed = false, long = 60, open = '', steps = null;
  const load = async () => {
    const me = ++turn; let p;
    try { p = await api('preview', picks()); asOf = p.asOf || null; p = p.plan || p; }
    catch (e) { if (me === turn) put(s.body, h('p', { class: 'verdict no' }, e.message)); return; }
    if (me === turn) steady(s.body, () => show(p));
  };
  const picks = () => ({ rows, ...how, own: Object.fromEntries([...own].filter(([r]) => rows.includes(r)).map(([r, x]) => [r, { ...how, ...x }])) });
  let asOf = null; // home is out of reach, so this is made of what is known here
  const change = f => { f(); sure = false; load(); };
  const all = x => change(() => { how = { ...how, ...x }; touched = true; });

  function show(p, changed) {
    const T = p.totals, blocks = p.blocks || [], items = p.items || [], n = items.length;
    const days = ctx.binDays ?? 14, back = new Date(now() + days * 864e5);
    const gone = items.filter(i => i.forever), binned = items.filter(i => !i.forever && i.how.copies.length), files = gone.length + binned.length, kind = items.every(i => i.row.startsWith('f:')) ? 'file' : 'title';
    const shelf = pool => home?.shelves.find(x => x.pool === pool);
    const ready = () => !blocks.length && p.steps.length && (sure || !gone.length);
    const go = h('button', { class: 'btn ' + (gone.length ? 'danger' : 'main'), disabled: !ready(), onclick: busy(null, async () => {
      if (asOf) { try { await api('wish', picks()); s.close(); ctx.tray(null); say('Kept. It happens when home is back, if nothing changed by then.'); ctx.again(); } catch (e) { oops(e); } return; }
      try { const o = await api('run', { Plan: p.id }); s.close(); ctx.tray(null); location.hash = '#/op/' + o.id; }
      catch (e) { if (e.code === 409) { show(e.data, true); s.d.scrollTo(0, 0); } else oops(e); } }) },
      gone.length && binned.length ? `Delete ${gone.length.toLocaleString()} for good, move ${binned.length.toLocaleString()} to the bin` : gone.length ? `Delete ${many(gone.length, kind)} for good` : binned.length ? `Move ${many(binned.length, kind)} to the recycle bin` : 'Do it');
    if (asOf) put(go, 'Do this when home is back');
    put(s.body,
      asOf ? h('p', { class: 'verdict mid' }, h('b', {}, 'Home is out of reach.'), ` This is made of what was true ${ago(asOf)}. Once home is back, every file is checked again there. If anything is different by then, nothing happens until you have looked again.`) : null,
      changed ? h('p', { class: 'verdict mid' }, h('b', {}, 'Something changed since you looked, so nothing was done.'), h('br'), 'This is the new picture. Check it and confirm again.') : null,
      blocks.length ? h('div', { class: 'verdict no' }, h('b', {}, 'This cannot go ahead yet.'), blocks.map(b => h('p', {}, b.text, b.fix ? ' ' + b.fix : '', b.row && rows.length > 1 && rows.includes(b.row) ? [' ', h('button', { class: 'link', onclick: () => change(() => { rows = rows.filter(r => r !== b.row); }) }, `Leave ${b.title || 'it'} out`)] : null))) : null,
      h('div', { class: 'these' }, fan(rows.map(row => ({ row, title: '' })), 14), h('p', { class: 'film' }, items.slice(0, 4).map(i => i.title).join(', ') + (n > 4 ? ` and ${n - 4} more` : ''))),
      how.copies.length ? fate(how, all, days ? `Can be put back until ${day(back)}. The space comes back only when the bin is emptied.` : 'Can be put back until you empty it. The space comes back only then.', 'The space comes back right away. The files cannot be put back.') : null,
      files ? [(p.pools || []).map(x => { const sh = shelf(x.pool); if (!sh) return h('p', {}, `${x.name}: ${bytes(x.now + x.later)}`);
        const pc = b => b / sh.total * 100 + '%', left = pc(sh.free);
        return h('div', {}, h('div', { class: 'meter', role: 'img', 'aria-label': `${bytes(sh.free)} free now, ${bytes(sh.free + x.now)} after${x.later ? `, and ${bytes(x.later)} more once the bin is emptied` : ''}` }, h('i', { style: { width: left } }), x.now ? h('u', { style: { right: left, width: pc(x.now) } }) : null, x.later ? h('u', { class: 'wait', style: { right: pc(sh.free + x.now), width: pc(x.later) } }) : null),
          h('p', {}, h('b', {}, x.name), ': ', bytes(sh.free), ' free now, ', x.now ? h('b', { class: 'good' }, bytes(sh.free + x.now) + ' after. ') : 'and still that after. ', x.later ? [h('b', {}, bytes(x.later)), ' waits in the bin.'] : null, x.unsure ? ` Another ${bytes(x.unsure)} cannot be promised.` : '')); }),
      !(p.pools || []).length ? h('p', {}, 'No space comes back from this.') : null] : h('p', { class: 'verdict mid' }, 'All files stay where they are.'),
      h('section', { class: 'sect' }, h('h2', {}, n > 1 ? 'What to do with them' : 'What to do'), choices(how, all),
        touched && ctx.level >= 3 && !same(how, ctx.how) ? h('p', { class: 'usual' }, h('button', { class: 'link', onclick: busy(null, async () => { ctx.how = await api('how', how); say('Every cleanup starts from these now.'); steady(s.body, () => show(p)); }) }, 'Use these choices from now on')) : null),
      n > 1 ? oneByOne(items) : null,
      h('div', { class: 'cols' },
        part('What could bring it back', p.returns, x => up(x)), part('Worth knowing', p.warn, x => up(x)),
        part('What stays', p.stays, x => up(`${x.title}: ${x.text}`))),
      h('details', { class: 'sect', open: steps ?? p.steps.length < 9, ontoggle: e => { steps = e.target.open; } }, h('summary', {}, h('b', {}, `Every step, in order (${p.steps.length})`)), h('ol', { class: 'plain small', style: { 'margin-top': '14px' } }, p.steps.map(x => h('li', {}, x.text)))),
      h('div', { class: 'sheetfoot' }, gone.length ? [n > 1 ? h('p', { class: 'small forgood' }, h('b', { class: 'bad' }, gone.length === n ? `All ${n.toLocaleString()} are deleted for good.` : `${gone.length.toLocaleString()} of ${n.toLocaleString()} ${gone.length === 1 ? 'is' : 'are'} deleted for good`), gone.length === n ? '' : `: ${gone.slice(0, 3).map(i => i.title).join(', ')}${gone.length > 3 ? ` and ${gone.length - 3} more` : ''}.`) : null,
        h('label', { class: 'check' }, h('input', { type: 'checkbox', 'aria-label': 'I know these files cannot be put back', checked: sure, onchange: e => { sure = e.target.checked; go.disabled = !ready(); } }), gone.length === 1 && n > 1 ? 'I know its files cannot be put back' : 'I know these files cannot be put back')] : null, h('div', { class: 'bar' }, go, h('button', { class: 'btn', onclick: s.close }, 'Not now'))));
  }

  // The list of what was picked. It stays folded until somebody wants it, and says how many are set by hand.
  function oneByOne(items) {
    const mine = items.filter(i => own.has(i.row)).length;
    const row = i => {
      const x = own.get(i.row), at = open === i.row, name = i.title + (i.part ? ', ' + i.part : ''), gain = i.now + i.later;
      const set = y => change(() => own.set(i.row, { ...x, ...y }));
      return h('li', { class: x ? 'own' : '' },
        h('button', { class: 'pickrow', 'aria-expanded': String(at), 'aria-label': `${name}. ${x ? tell(x) : 'Like the rest'}`, onclick: () => { open = at ? '' : i.row; redraw(); } }, cover(i.row, i.title), h('span', {}, h('span', { class: 'film' }, i.title), i.part ? h('span', { class: 'soft' }, ' ' + i.part) : null, h('span', { class: 'small ' + (x ? 'differs' : 'soft') }, x ? tell(x) : 'Like the rest')), h('span', { class: 'num' }, gain ? bytes(gain) : '')),
        at ? h('div', { class: 'ownhow' }, choices({ ...how, ...x }, set, true), h('p', { class: 'bar' }, x ? h('button', { class: 'btn', 'aria-label': `Make ${name} like the rest`, onclick: () => change(() => own.delete(i.row)) }, 'Make it like the rest') : null, h('button', { class: 'link', onclick: () => change(() => { rows = rows.filter(r => r !== i.row); own.delete(i.row); }) }, 'Leave it out'))) : null);
    };
    const list = h('div');
    const redraw = () => steady(list, () => put(list, h('ul', { class: 'picked' }, items.slice(0, long).map(row)), items.length > long ? h('p', { class: 'bar' }, h('button', { class: 'btn', onclick: () => { long += 200; redraw(); } }, `Show more (${long} of ${items.length.toLocaleString()})`)) : null));
    if (listed) redraw();
    return h('details', { class: 'sect', open: listed, ontoggle: e => { if (e.target.open !== listed) { listed = e.target.open; if (listed) redraw(); } } }, h('summary', {}, h('b', {}, `One by one (${items.length.toLocaleString()})`), mine ? h('span', { class: 'differs' }, ` ${many(mine, 'title')} with ${mine === 1 ? 'its' : 'their'} own choices`) : h('span', { class: 'soft' }, ' Treat one of them differently')),
      mine > 1 ? h('p', { class: 'small' }, h('button', { class: 'link', onclick: () => change(() => own.clear()) }, 'Make them all like the rest')) : null, list);
  }
  const part = (t, xs, f) => xs?.length ? h('section', { class: 'sect' }, h('h2', {}, t), h('ul', { class: 'plain small' }, xs.slice(0, 12).map(x => h('li', {}, f(x))), xs.length > 12 ? h('li', {}, `and ${xs.length - 12} more`) : null)) : null;
  load();
}

// confirmBin is the same careful look for the recycle bin: putting things back, or emptying it.
export async function confirmPlan(path, body, title, verb, ctx, danger) {
  const s = sheet(title, 'Nothing has happened yet.');
  const back = path === 'preview/bin' && body.kind === 'restore', also = {}; if (back) body = { jobs: 'remove', manager: 'remove', ...body };
  let p; try { p = await api(path, body); } catch (e) { return put(s.body, h('p', { class: 'verdict no' }, e.message)); }
  let sure = !danger;
  // Putting something back can also undo what the download program and the manager were told. Each only shows when there is something to undo.
  if (back) { also.jobs = p.steps.some(x => x.kind === 'rejoin'); also.manager = p.steps.some(x => ['readd', 'monitor', 'unexclude'].includes(x.kind)); }
  const again = (k, text) => also[k] ? h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: body[k] === 'remove', onchange: async e => { body[k] = e.target.checked ? 'remove' : ''; try { show(await api(path, body)); } catch (x) { oops(x); } } }), text) : null;
  const show = (p, changed) => {
    const blocks = p.blocks || [];
    const go = h('button', { class: 'btn ' + (danger ? 'danger' : 'main'), disabled: !sure || blocks.length > 0, onclick: busy(null, async () => { try { const o = await api('run', { Plan: p.id }); s.close(); location.hash = '#/op/' + o.id; } catch (e) { if (e.code === 409) show(e.data, true); else oops(e); } }) }, verb);
    put(s.body, changed ? h('p', { class: 'verdict mid' }, 'Something changed since you looked, so nothing was done. Check it again.') : null,
      blocks.length ? h('div', { class: 'verdict no' }, h('b', {}, 'This cannot go ahead yet.'), blocks.map(b => h('p', {}, b.text, b.fix ? ' ' + b.fix : ''))) : null,
      p.totals.now ? h('p', { class: 'verdict' }, h('b', {}, bytes(p.totals.now)), ' comes back.') : null,
      (p.stays || []).map(x => h('p', {}, up(x.text))), (p.warn || []).map(w => h('p', { class: 'verdict mid' }, up(w))),
      again('jobs', 'Start sharing it again'), again('manager', 'Have the manager look after it again'),
      h('ol', { class: 'plain small' }, p.steps.map(x => h('li', {}, x.text))),
      danger ? h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: sure, onchange: e => { sure = e.target.checked; go.disabled = !sure || blocks.length > 0; } }), 'I know these files cannot be put back') : null,
      h('div', { class: 'bar' }, go, h('button', { class: 'btn', onclick: s.close }, 'Not now')));
  };
  show(p);
}

// emptyEarly offers the oldest things in the bin when their drive is nearly full.
export const emptyEarly = (s, ctx) => h('div', { class: 'notice early' }, h('span', {}, h('b', {}, `${s.name} is nearly full. `), `The oldest ${s.early.titles === 1 ? 'title' : s.early.titles + ' titles'} in the recycle bin would give ${bytes(s.early.bytes)} back now, instead of waiting out ${s.early.titles === 1 ? 'its' : 'their'} time.${s.early.enough ? '' : ' That helps, but it takes more to be out of trouble.'}`),
  h('button', { class: 'link', onclick: () => confirmPlan('preview/bin', { kind: 'empty', rows: s.early.rows }, 'Empty the oldest early', `Delete ${many(s.early.titles, 'title')} for good`, ctx, true) }, s.early.titles === 1 ? 'Look at it' : 'Look at them'));

// wishes are cleanups chosen while home was out of reach: some still on their way, some that need another look.
export async function wishes(ctx) {
  const ws = await api('wishes').catch(() => []), out = h('div');
  const names = w => w.titles.slice(0, 3).join(', ') + (w.titles.length > 3 ? ` and ${w.titles.length - 3} more` : '');
  const no = w => busy(null, async () => { await api('wish/no', { ID: w.id }); ctx.again(); });
  return put(out, ws.filter(w => w.state !== 'done').map(w => h('div', { class: 'notice' }, h('span', {}, w.state === 'kept' ? [h('b', {}, 'Waiting for home: '), h('span', { class: 'film' }, names(w)), '. You chose this ', ago(w.at), '.'] : [h('b', {}, 'Please look again: '), h('span', { class: 'film' }, names(w)), '. ', up(w.why)]),
    w.state === 'kept' ? null : h('button', { class: 'link', onclick: async () => { await api('wish/no', { ID: w.id }).catch(() => {}); review(w.choice, ctx); } }, 'Look at it'), h('button', { class: 'link', onclick: no(w) }, 'Never mind'))));
}
