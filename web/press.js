// Making a file smaller out of itself. The new one is made and checked first; the old one only steps aside after that.
import { h, put, api, bytes, many, cover, sheet, ago, up, oops, busy, say, pick, steady } from './lib.js';
import { confirmPlan } from './review.js';

const lasts = s => s < 90 ? 'a minute' : s < 5400 ? `${Math.max(2, Math.round(s / 60))} minutes` : s < 36 * 3600 ? `${Math.round(s / 3600)} hours` : `${Math.round(s / 86400)} days`;
const src = b => 'data:image/jpeg;base64,' + b;

// One moment of the film as it is and as it would be, with a bar to draw across it.
function look(t) {
  const over = h('img', { src: src(t.after), alt: 'The same moment, made smaller', draggable: false }), box = h('div', { class: 'wipe' });
  const move = v => box.style.setProperty('--at', v + '%');
  put(box, h('img', { src: src(t.before), alt: 'A moment as it is now', draggable: false }), over, h('span', { class: 'now' }, 'Now'), h('span', { class: 'then' }, 'Smaller'),
    h('input', { type: 'range', min: 0, max: 100, value: 50, 'aria-label': 'Compare the picture as it is with the smaller one', oninput: e => move(e.target.value) }));
  move(50); return box;
}

export async function press(rows, title, ctx, art) {
  let level = 'same', forever = false, turn = 0, tastes = new Map(), trying = '', sure = false, steps = false, stop = false;
  const s = sheet(title, 'Make it smaller here. Nothing has happened yet.', art); s.d.addEventListener('close', () => { stop = true; });
  put(s.body, h('p', { class: 'soft', role: 'status' }, 'Looking at the files, and at what this machine can do…'));
  let studio = {}; const asked = api('press/studio').then(x => { studio = x; }).catch(() => {});
  const load = async () => { const me = ++turn; await asked;
    let p; try { p = await api('preview/press', { Rows: rows, Level: level, Forever: forever }); } catch (e) { if (me === turn) put(s.body, h('p', { class: 'verdict no' }, e.message)); return; }
    if (me !== turn || stop) return; draw(p);
    // One film is tried at once, so the numbers are real by the time anybody has read them.
    if (rows.length === 1 && p.press?.length === 1 && !p.press[0].tried && !tastes.has(p.press[0].row + level) && !(p.blocks || []).some(b => ['studio', 'remote', 'refuse'].includes(b.code))) tryAll(p); };
  const tryAll = async p => { const at = level;
    for (const f of p.press.filter(f => !f.tried || !tastes.has(f.row + at))) { if (stop || at !== level) break; trying = f.title; draw(p);
      try { tastes.set(f.row + at, await api('press/try', { Row: f.row, Level: at })); } catch (e) { tastes.set(f.row + at, { refuse: up(e.message), failed: true }); } }
    trying = ''; if (!stop && at === level) load(); };
  const draw = (p, changed) => steady(s.body, () => show(p, changed));
  function show(p, changed) {
    const fs = p.press || [], was = fs.reduce((n, f) => n + f.alloc, 0), is = fs.reduce((n, f) => n + f.likely, 0), blocks = p.blocks || [], real = fs.length && fs.every(f => f.tried);
    const secs = fs.reduce((n, f) => n + (f.secs || 0), 0), known = fs.every(f => f.secs), wait = fs.filter(f => f.waits), t = fs.length === 1 && tastes.get(fs[0].row + level), hosts = [...new Set(fs.map(f => f.host))].map(x => studio[x]).filter(x => x?.ready);
    const go = h('button', { class: 'btn ' + (forever ? 'danger' : 'main'), disabled: blocks.length > 0 || !!trying || forever && !sure, onclick: busy(null, async () => {
      try { await api('press/begin', { Plan: p.id }); s.close(); ctx.tray(null); say('It is lined up.'); if (location.hash === '#/slim') ctx.again(); else location.hash = '#/slim'; }
      catch (e) { if (e.code === 409) { draw(e.data, true); s.d.scrollTo(0, 0); } else oops(e); } }) }, fs.length > 1 ? `Make these ${fs.length} smaller` : 'Make it smaller');
    put(s.body,
      changed ? h('p', { class: 'verdict mid' }, h('b', {}, 'Something changed since you looked, so nothing was started.'), ' This is the new picture.') : null,
      blocks.length ? h('div', { class: 'verdict no' }, h('b', {}, 'This cannot start yet.'), blocks.map(b => h('p', {}, b.text, b.fix ? ' ' + b.fix : '', b.row && rows.length > 1 && rows.includes(b.row) ? [' ', h('button', { class: 'link', onclick: () => { rows = rows.filter(r => r !== b.row); load(); } }, `Leave ${b.title || 'it'} out`)] : null))) : null,
      fs.length ? h('div', { class: 'shrinks' }, h('div', { class: 'scale' }, h('i', { style: { width: '100%' } }), h('b', {}, bytes(was)), h('span', { class: 'soft' }, ' now')),
        h('div', { class: 'scale new' }, h('i', { style: { width: Math.min(100, Math.max(2, is / was * 100)) + '%' } }), h('b', {}, (real ? '' : 'about ') + bytes(is)), h('span', { class: 'soft' }, is < was ? ` saves ${bytes(was - is)}` : ' and that is no use'))) : null,
      trying ? h('p', { role: 'status', class: 'trying' }, `Making a few seconds of ${trying} smaller, to see what really comes of it…`) : null,
      t && !trying ? t.refuse ? h('p', { class: 'verdict no' }, t.refuse) : [t.before && t.after ? look(t) : null, t.loses?.length ? h('ul', { class: 'plain small' }, t.loses.map(x => h('li', {}, up(x)))) : null] : null,
      fs.length ? h('p', { class: 'verdict mid' }, h('b', {}, 'Some quality is lost, and that does not come back. '), level === 'same' ? 'On most screens you should not be able to tell.' : 'You may see it in dark scenes and fast movement.', forever ? '' : ' Until the recycle bin lets the original go, you can still change your mind.') : null,
      h('div', { class: 'opt' }, h('span', {}, 'How small'), pick('How small', level, [['same', 'Should look the same'], ['small', 'Smaller still']], v => { level = v; load(); })),
      h('div', { class: 'opt' }, h('span', {}, 'The original'), pick('The original', forever, [[false, 'Recycle bin first'], [true, 'Delete once the new one plays']], v => { forever = v; sure = false; load(); })),
      fs.length ? h('p', {}, known ? `It takes ${lasts(secs)} or so${hosts.some(x => x.card) ? ', on the graphics card' : ''}. ` : `${hosts.some(x => x.card) ? 'The graphics card does the work' : 'The processor does the work, and that can take hours for each film'}. `, 'It works quietly in the background and waits while somebody is watching. You can pause it or call it off.') : null,
      wait.length ? h('div', { class: 'verdict mid' }, h('b', {}, wait.length === fs.length ? 'It waits until the seeding is done. ' : `${wait.length} of them ${wait.length === 1 ? 'waits until its' : 'wait until their'} seeding is done. `), 'A changed file cannot be shared any more, so nothing starts and no space comes back before that. Then its torrent is removed.', h('ul', { class: 'plain small' }, wait.slice(0, 5).map(f => h('li', {}, `${f.title}: ${f.waits}`)))) : null,
      (p.warn || []).map(w => h('p', { class: 'verdict mid' }, up(w))),
      fs.length > 1 ? h('details', { class: 'sect', open: fs.length < 12 }, h('summary', {}, h('b', {}, `One by one (${fs.length})`)), h('ul', { class: 'picked' }, fs.map(f => h('li', {}, h('div', { class: 'pickrow' }, cover(f.row, f.title), h('span', {}, h('span', { class: 'film' }, f.title), h('span', { class: 'small soft' }, tastes.get(f.row + level)?.refuse || (f.tried ? 'Tried' : 'Not tried yet, so this is a guess'))), h('span', { class: 'num' }, `${bytes(f.alloc)} to ${bytes(f.likely)}`))))),
        real || trying ? null : h('p', { class: 'bar' }, h('button', { class: 'btn', onclick: () => tryAll(p) }, 'Try a few seconds of each'))) : null,
      h('details', { class: 'sect', open: steps, ontoggle: e => { steps = e.target.open; } }, h('summary', {}, h('b', {}, `Every step, in order (${p.steps.length})`)), h('ol', { class: 'plain small' }, p.steps.map(x => h('li', {}, x.text)))),
      h('div', { class: 'sheetfoot' }, forever ? h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: sure, onchange: e => { sure = e.target.checked; go.disabled = !sure || blocks.length > 0 || !!trying; } }), 'I know the originals cannot be put back') : null, h('div', { class: 'bar' }, go, h('button', { class: 'btn', onclick: s.close }, 'Not now'))));
  }
  load();
}

const stand = { seeding: 'Waits for its seeding', queued: 'In line', working: 'Being made', made: 'Made and checked', placing: 'Moving in', settling: 'Moving in', ready: 'It took its place', worse: 'Needs a look', stuck: 'Stays as it is' };

// pressing is the part of the page about what is on its way.
export function pressing(d, ctx) {
  if (!d?.items.length) return null;
  const l = d.line, open = d.items.some(x => ['queued', 'working', 'seeding', 'made'].includes(x.state)), held = l.paused || l.yields;
  const steer = b => busy(null, async () => { await api('press/pause', b); ctx.again(); });
  const one = x => { const works = x.state === 'working', bad = x.state === 'stuck' || x.state === 'worse';
    return h('div', { class: 'finding' }, cover(x.rows?.[0] || '', x.name), h('div', {}, h('h3', { class: 'film' }, x.name, x.part ? ' ' + x.part : ''),
      h('p', {}, h('b', { class: x.state === 'ready' ? 'good' : bad ? 'bad' : '' }, works && held ? 'Paused. ' : works && x.doing === 'checking' ? 'Comparing it with the original. ' : stand[x.state] + '. '), up(x.note || (works && l.yields && !l.paused ? l.yields : ''))),
      works ? h('div', { class: 'going', role: 'progressbar', 'aria-valuenow': Math.round(x.share * 100), 'aria-valuemin': 0, 'aria-valuemax': 100, 'aria-label': `${x.name}, how far along` }, h('i', { style: { width: x.share * 100 + '%' } })) : null,
      h('p', { class: 'small soft' }, `${bytes(x.was)} becomes ${x.made ? '' : 'about '}${bytes(x.is)}. ${works && x.left && !held ? `About ${lasts(x.left)} to go.` : `Asked for ${ago(x.at)}.`}`)),
      h('div', { class: 'acts' },
        x.state === 'made' && x.note ? h('button', { class: 'btn main', onclick: () => confirmPlan('preview/shrink', { ID: x.id }, x.name, 'Let it take its place', ctx) }, 'Look it over') : null,
        (x.state === 'ready' || x.state === 'worse') && !x.forever ? h('button', { class: 'btn' + (x.state === 'ready' ? ' main' : ''), onclick: () => confirmPlan('preview/bin', { kind: 'empty', op: x.op }, x.name, 'Let the original go', ctx, true) }, 'Let the original go') : null,
        x.state === 'ready' || x.state === 'worse' ? h('button', { class: 'btn', onclick: () => confirmPlan('preview/bin', { kind: 'restore', op: x.op, jobs: 'remove', manager: 'remove' }, x.name, 'Put the original back', ctx) }, 'Put the original back') : null,
        ['seeding', 'queued', 'working', 'made', 'stuck'].includes(x.state) ? h('button', { class: 'btn', onclick: busy(null, async () => { await api('press/off', { ID: x.id }); ctx.again(); }) }, x.state === 'stuck' ? 'Close this' : 'Call it off') : null)); };
  const made = d.items.filter(x => x.state === 'ready').reduce((n, x) => n + x.was - x.is, 0);
  return h('section', { class: 'sect' }, h('h2', {}, 'Being made smaller'),
    d.stopped ? h('p', { class: 'verdict mid' }, 'Everything that goes by itself is stopped, and so is this. ', h('a', { href: '#/settings/automatic' }, 'Settings')) : null,
    open ? h('div', { class: 'bar' }, h('button', { class: 'btn', onclick: steer({ On: !l.paused }) }, l.paused ? 'Go on' : 'Pause'), h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: l.quiet, onchange: e => api('press/pause', { Quiet: e.target.checked }).then(() => say('Saved.')).catch(oops) }), 'Wait while somebody is watching')) : null,
    d.items.map(one), made ? h('p', { class: 'small soft' }, `${bytes(made)} comes back once ${many(d.items.filter(x => x.state === 'ready').length, 'original')} in the recycle bin ${d.items.filter(x => x.state === 'ready').length === 1 ? 'is' : 'are'} let go.`) : null);
}
