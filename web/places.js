// The quieter rooms: a cleanup as it runs, the recycle bin, loose ends, and history.
import { h, put, api, bytes, many, cover, fan, ago, day, when, up, oops, busy, say, now } from './lib.js';
import { trends } from './trends.js';
import { openTitle } from './title.js';
import { review, confirmPlan, emptyEarly } from './review.js';

const states = { running: 'Running', done: 'Done', partial: 'Partly done', failed: 'Stopped', interrupted: 'Cut off', unsure: 'Unclear' };
const tick = { done: '✓', failed: '!', unsure: '?', skipped: '–' };
const what = o => ({ restore: 'Put back', empty: 'Emptied from the bin', join: 'Made into one shared file', replace: 'Sent for a smaller one', place: 'Smaller one moved in', unreplace: 'Old one put back' })[o.plan.kind] || 'Cleaned up';
const names = o => { const n = o.plan.names?.length ? o.plan.names : o.plan.titles || []; return n.slice(0, 3).join(', ') + (n.length > 3 ? ` and ${n.length - 3} more` : ''); };

// The titles of this cleanup stand together, and each one leaves as its files really go.
function stage(o) {
  const by = new Map();
  for (const s of o.steps) if (['bin', 'delete', 'restore'].includes(s.kind) && s.row) { const t = by.get(s.row) || by.set(s.row, { title: s.name, done: true, kind: s.kind }).get(s.row); t.done &&= s.state === 'done'; }
  return by.size ? h('div', { class: 'stage', 'aria-hidden': 'true' }, [...by].slice(0, 40).map(([row, t]) => h('div', { class: t.done ? 'did-' + t.kind : t.kind === 'restore' ? 'away' : '' }, cover(row, t.title, true)))) : null;
}
const cast = o => fan(o.steps.filter(s => s.row && ['bin', 'delete', 'restore', 'purge'].includes(s.kind)).map(s => ({ row: s.row, title: s.name })), 4);

// act keeps the covers that are already standing and only changes what happened to each, so leaving is something you see.
function act(old, now) { if (!old || !now) return now; [...now.children].forEach((c, i) => old.children[i] && (old.children[i].className = c.className)); return old; }

export async function op(main, ctx, id) {
  let live = true; ctx.leave(() => live = false);
  let stood;
  const draw = async () => {
    const o = await api('op?id=' + encodeURIComponent(id)); if (!live) return;
    const run = o.state === 'running', left = o.steps.filter(s => s.state === 'waiting' || s.state === 'doing').length;
    const gained = o.gained, waits = o.plan.totals.later;
    const headline = run ? `Working. ${many(left, 'step')} to go.` : o.state === 'done' ? (o.plan.kind === 'replace' ? 'The smaller one is on its way.' : o.plan.kind === 'place' ? 'The smaller one is in place.' : o.plan.kind === 'unreplace' ? 'It is as it was.' : gained > 5e7 ? `${bytes(gained)} back.` : o.plan.kind === 'restore' ? 'It is back where it was.' : waits ? (o.plan.titles?.length > 1 ? 'Done. They wait in the recycle bin.' : 'Done. It waits in the recycle bin.') : 'Done.') : o.state === 'unsure' ? 'It is not clear how this ended.' : o.state === 'partial' ? 'Part of it went through.' : 'It stopped.';
    const fr = (o.before || []).map(b => { const a = (o.after || []).find(x => x.path === b.path); return a ? `${bytes(b.free)} free before, ${bytes(a.free)} after, measured on the drive.` : null; }).filter(Boolean);
    put(main, h('h1', {}, headline), h('p', { class: 'film', style: { margin: '12px 0', 'font-size': '21px' } }, names(o)),
      !run && waits > 0 && gained < 5e7 ? h('p', {}, `${bytes(waits)} comes back when the bin is emptied. `, h('a', { href: '#/bin' }, 'Open the recycle bin')) : !run && fr.length ? h('p', {}, fr.join(' '), o.plan.totals.now && Math.abs(gained - o.plan.totals.now) > Math.max(2e8, o.plan.totals.now * .1) ? ` The plan expected ${bytes(o.plan.totals.now)}; other things may have written to the drive meanwhile.` : '') : null,
      ['replace', 'place'].includes(o.plan.kind) && !run ? h('p', {}, 'The old one is safe until you let it go. ', h('a', { href: '#/slim' }, 'See how it is getting on')) : null,
      o.note ? h('p', { class: 'verdict mid' }, up(o.note)) : null, o.settled ? h('p', { class: 'soft' }, up(o.settled)) : null,
      o.state === 'unsure' ? h('div', { class: 'verdict no' }, h('b', {}, 'Its files are locked so nothing else touches them.'), h('p', {}, 'Check again first. If a program was only away for a moment, that settles it.'), h('div', { class: 'bar' }, h('button', { class: 'btn main', onclick: busy(null, async () => { const x = await api('settle', { ID: o.id }); say(x.state === 'unsure' ? 'Still unclear.' : 'Settled.'); draw(); }) }, 'Check again'), h('button', { class: 'btn', onclick: busy(null, async () => { await api('settle', { ID: o.id, Force: true }); draw(); }) }, 'I looked myself, release it'))) : null,
      run ? null : h('div', { class: 'bar' }, o.canRestore && !['restore', 'replace', 'place', 'unreplace'].includes(o.plan.kind) ? h('button', { class: 'btn', onclick: () => confirmPlan('preview/bin', { kind: 'restore', op: o.id }, 'Put it back', 'Put it back', ctx) }, 'Undo: put it back') : null, h('a', { class: 'btn', href: '#/shelf' }, 'Back to the shelf'), h('a', { class: 'link', style: { margin: 0 }, href: 'api/op?file=1&id=' + o.id, download: '' }, 'Save the record')),
      stood = act(stood, stage(o)),
      h('details', { class: 'sect', open: run || o.state !== 'done' || o.steps.length < 9 }, h('summary', {}, `Every step (${o.steps.length})`), h('ol', { class: 'steps' }, o.steps.map(s => h('li', {}, h('span', { class: 'mark ' + s.state, role: 'img', 'aria-label': s.state }, tick[s.state] || ''), h('div', {}, s.text, s.note ? h('div', { class: s.state === 'failed' || s.state === 'unsure' ? 'bad small' : 'soft small' }, up(s.note)) : null))))));
    if (run) setTimeout(() => live && draw().catch(oops), 450);
  };
  await draw();
}

export async function bin(main, ctx) {
  const [all, home] = await Promise.all([api('bin'), api('home')]), here = all.filter(b => b.state === 'here' && !b.pin), pins = all.filter(b => b.pin), odd = all.filter(b => b.state !== 'here'), chosen = new Set();
  const size = bs => [...new Map(bs.map(b => [b.file, b.size])).values()].reduce((a, b) => a + b, 0); // two names, one file, one size
  const groups = Object.values(Object.groupBy(here, b => b.op + b.row + (b.row === 't:' ? b.title : ''))), ids = gs => gs.flat().map(b => b.id), total = bytes(size(here));
  const empty = gs => confirmPlan('preview/bin', { kind: 'empty', rows: ids(gs) }, 'Delete for good', `Delete ${many(gs.length, 'title')} for good`, ctx, true);
  const back = gs => confirmPlan('preview/bin', { kind: 'restore', rows: ids(gs) }, 'Put back', `Put back ${many(gs.length, 'title')}`, ctx);
  const tray = () => { const gs = [...chosen]; ctx.tray(gs.length ? [fan(gs.map(g => g[0])), h('div', {}, h('b', {}, bytes(size(gs.flat()))), h('div', { class: 'soft small' }, many(gs.length, 'title'))), h('div', { class: 'end' }, h('button', { class: 'btn', onclick: () => empty(gs) }, 'Delete for good'), h('button', { class: 'btn main', onclick: () => back(gs) }, 'Put back'))] : null); };
  put(main, h('h1', {}, here.length ? `${total} waiting here` : 'The recycle bin is empty'),
    h('p', { class: 'lead' }, here.length ? 'Still on your drive, so none of this space has come back yet. It does when the bin is emptied, by you or when the time is up. Until then you can put anything back.' : 'What you clean up waits here first, unless you choose to delete it for good.'),
    home.shelves.filter(s => s.early).map(s => emptyEarly(s, ctx)),
    here.length ? h('div', { class: 'bar' }, h('button', { class: 'btn danger', onclick: () => empty(groups) }, `Empty it and get ${total} back`)) : null,
    h('ul', { class: 'rowlist sect' }, groups.map(g => h('li', { style: { 'grid-template-columns': '24px auto minmax(0, 1fr) auto' } }, h('input', { type: 'checkbox', 'aria-label': 'Choose ' + g[0].title, onchange: e => { e.target.checked ? chosen.add(g) : chosen.delete(g); tray(); } }), cover(g[0].row, g[0].title),
      h('div', {}, h('div', { class: 'name film' }, g[0].title), h('div', { class: 'small' }, `Gone for good ${ago(g[0].expires)}, on ${day(g[0].expires)}`), h('details', { class: 'small soft' }, h('summary', {}, `From ${many(g.length, 'place')}`), g.slice(0, 40).map(b => h('div', { class: 'path' }, b.shown)))), h('span', { class: 'size' }, bytes(size(g)))))),
    pins.length ? h('p', { class: 'soft small sect' }, `${many(pins.length, 'file')} also held for a day in case a server deletes ${pins.length === 1 ? 'it' : 'them'} later. This takes no extra space, and ends by itself.`) : null,
    odd.length ? h('p', { class: 'verdict mid' }, `${many(odd.length, 'file')} in an unclear state. Open the cleanup in History to settle it.`) : null);
}

const heads = { ended: ['Asked for, but only for a while', 'The date somebody set for these has passed.'], vanished: ['Downloads that disappeared', 'They were removed outside Outtakarr. The library copy is safe, but it may be the only thing still using the space.'], orphan: ['Files nothing knows about', 'No download, manager or media server mentions them.'], copies: ['The same file, stored twice', 'Two identical copies can become one shared file. Both names keep working, and one copy’s space comes back.'], import: ['Finished but never imported', ''], stuck: ['Downloads going nowhere', ''], ghost: ['Listed, but the file is missing', ''] };
// Twenty episodes stored twice are one problem, not twenty.
const some = fs => { let n = 0; return fs.filter((f, i) => (n += f.size) < 40 * 2 ** 30 || i === 0); }; // every byte is compared, so a sitting has a limit
const tally = fs => fs.filter(f => f.kind !== 'copies' && f.kind !== 'orphan').length + ['copies', 'orphan'].reduce((n, k) => n + gather(k, fs.filter(f => f.kind === k)).length, 0);
function pairs(fs) {
  const by = new Map(); for (const f of fs) by.has(f.title) ? by.get(f.title).push(f) : by.set(f.title, [f]);
  return [...by.values()].map(g => g.length === 1 ? g[0] : { ...g[0], all: g, size: g.reduce((n, f) => n + f.size, 0), text: `${g.length} files, each stored twice at exactly the same size. If their contents match, each pair can share one copy.`, detail: g.slice(0, 2).flatMap(f => f.detail) });
}

// The chapters of one audiobook, or the songs of one record, are one thing nobody knows about. Films in one folder are not.
const heard = /\.(mp3|m4a|m4b|flac|ogg|opus|wav)$/i;
function folders(fs) {
  const by = new Map(), at = f => heard.test(f.title) && f.finish ? f.detail[0].replace(/\/[^/]*$/, '') : f.id;
  for (const f of fs) by.has(at(f)) ? by.get(at(f)).push(f) : by.set(at(f), [f]);
  return [...by].map(([dir, g]) => g.length === 1 ? g[0] : { ...g[0], all: g, title: dir.split('/').at(-1), size: g.reduce((n, f) => n + f.size, 0), rows: null, text: `No download, manager or media server knows these ${g.length} files.`, finish: { ...g[0].finish, rows: g.flatMap(f => f.finish.rows) }, detail: [dir, ...g.slice(0, 3).map(f => f.title), ...(g.length > 3 ? [`and ${g.length - 3} more`] : [])] });
}
const gather = (k, fs) => k === 'copies' ? pairs(fs) : k === 'orphan' ? folders(fs) : fs;

export async function trouble(main, ctx) {
  const fs = await api('trouble'); let hidden = false;
  const draw = () => {
    const open = fs.filter(f => !f.dismissed), gone = fs.filter(f => f.dismissed), size = open.reduce((n, f) => n + (f.size || 0), 0);
    const one = f => h('div', { class: 'finding' + (f.dismissed ? ' gone' : '') }, f.rows?.[0]?.startsWith('t:') ? cover(f.rows[0], f.title) : null, h('div', {}, h('h3', { class: f.rows?.[0] ? 'film' : '' }, f.title, f.size ? h('span', { class: 'soft' }, ', ' + bytes(f.size)) : null), f.kind === 'copies' && !f.all ? null : h('p', {}, up(f.text)), (f.detail || []).slice(0, 5).map(x => h('p', { class: 'path small soft', style: { 'overflow-wrap': 'anywhere' } }, x))),
      h('div', { class: 'acts' }, f.finish ? h('button', { class: 'btn', onclick: () => review({ ...f.finish }, ctx) }, { orphan: f.all ? 'Remove them' : 'Remove it', ended: 'Let it go' }[f.kind] || 'Finish the job') : null, f.keep ? h('button', { class: 'btn', onclick: () => confirmPlan('preview/join', { Pairs: some(f.all || [f]).map(x => [x.keep, x.other]) }, 'Make them one file', 'Join them', ctx) }, 'Join them') : null, f.rows?.length && f.rows[0] ? h('button', { class: 'link', onclick: () => openTitle(f.rows[0], ctx) }, 'Look closer') : null,
        h('button', { class: 'link', onclick: async () => { for (const x of f.all || [f]) { await api('dismiss', { ID: x.id, Back: !!x.dismissed }); x.dismissed = !x.dismissed; } draw(); ctx.count(tally(fs.filter(x => !x.dismissed))); } }, f.dismissed ? 'Bring it back' : 'Leave it be')));
    const joinAll = xs => { const all = xs.flatMap(f => f.all || [f]), now = some(all), n = bytes(now.reduce((n, f) => n + f.size, 0)); return h('button', { class: 'btn', onclick: () => confirmPlan('preview/join', { Pairs: now.map(x => [x.keep, x.other]) }, 'Make each pair one file', 'Join them', ctx) }, now.length === all.length ? `Join them all, ${n}` : `Join the first ${now.length}, ${n}`); };
    put(main, h('h1', {}, open.length ? `${many(tally(open), 'loose end')}` + (size > 1e8 ? `, holding ${bytes(size)}.` : '.') : 'No loose ends.'), open.length ? null : h('p', { class: 'soft', style: { 'margin-top': '10px' } }, 'Everything on your drives is accounted for.'),
      Object.entries(heads).map(([k, [t, d]]) => { const xs = gather(k, open.filter(f => f.kind === k)); return xs.length ? h('section', { class: 'sect' }, h('h2', {}, t), d ? h('p', { class: 'soft', style: { 'max-width': '62ch', 'margin-bottom': '10px' } }, d) : null, k === 'copies' && !xs[1] || k !== 'copies' ? null : h('div', { class: 'bar', style: { 'margin-bottom': '14px' } }, joinAll(xs)), xs.map(one)) : null; }),
      gone.length ? h('section', { class: 'sect' }, h('button', { class: 'link', 'aria-expanded': String(hidden), onclick: () => { hidden = !hidden; draw(); } }, `${many(gone.length, 'thing')} you left alone`), hidden ? [...folders(gone.filter(f => f.kind === 'orphan')), ...gone.filter(f => f.kind !== 'orphan')].map(one) : null) : null);
  };
  draw();
}

export async function history(main, ctx) {
  const os = await api('ops'); let n = 0; for (const o of os) if (o.gained > 0 && o.state !== 'running') n += o.gained;
  const room = h('div'); trends(room).catch(oops);
  put(main, h('h1', {}, os.length ? (n > 1e8 ? `${bytes(n)} won back so far.` : 'What has been done.') : 'Nothing has been done yet.'), h('p', { class: 'soft', style: { margin: '10px 0 20px' } }, os.length ? 'Measured on the drive before and after each cleanup.' : 'Every cleanup is written down here: what happened, who did it, and how much space really came back.'), room, os.length ? h('h2', { class: 'sect' }, 'Every cleanup') : null,
    os.map(o => h('div', { class: 'finding' }, cast(o), h('div', {}, h('h3', { class: 'film' }, h('a', { href: '#/op/' + o.id }, names(o) || what(o))), h('p', { class: 'soft small' }, `${what(o)} by ${o.by}, ${when(o.started)}`)), h('div', { class: 'acts' }, h('b', { class: o.state === 'done' ? 'good' : o.state === 'running' ? '' : 'bad' }, states[o.state]), o.gained > 0 ? h('b', { class: 'num' }, bytes(o.gained)) : null))));
}
