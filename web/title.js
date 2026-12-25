// One title, and everything holding on to it. A file is only really gone when every thread is cut, so the page
// draws the threads and lets each be cut on its own.
import { h, put, api, bytes, cover, did, many, pick, sheet, svg, ago, oops, say, up, busy, day, now } from './lib.js';
import { review } from './review.js';
import { smaller } from './slim.js';

const roleName = { download: 'Download folder', library: 'Library', other: 'Somewhere else' };

export async function openTitle(row, ctx) {
  let d; try { d = await api('detail?row=' + encodeURIComponent(row)); } catch (e) { return oops(e); }
  const r = d.row, op = ctx.level >= 2;
  const s = sheet(r.title, [r.name && r.name !== r.title ? r.name : null, r.year, bytes(r.size), r.quality?.join(', ')].filter(Boolean).join(', '), cover(row, r.title, false, r));
  if (d.art) s.d.style.setProperty('--c', d.art);

  const groups = new Map(); // files that are held in the same way are drawn as one block
  for (const f of d.files) { const sig = [...new Set(f.names.filter(n => !n.missing).map(n => n.role))].sort().join() + (f.unseen ? ',unseen' : ''); const g = groups.get(sig) || groups.set(sig, { roles: new Set(sig.split(',').filter(Boolean)), files: [], bytes: 0 }).get(sig); g.files.push(f); g.bytes += f.alloc || f.size; }
  const jobs = new Map(), managers = new Map(), players = new Set(), count = {}, one = {}; let unseen = 0;
  for (const f of d.files) { unseen += f.unseen; for (const n of f.names) { if (!n.missing) { count[n.role] = (count[n.role] || 0) + 1; one[n.role] ||= n.shown; } for (const x of n.threads) { if (x.kind === 'download') jobs.set(x.row, x); else if (x.kind === 'manager') managers.set(x.in, x); else players.add(x.in); } } }
  for (const x of d.lone) if (x.kind === 'manager') managers.set(x.in, x);

  const ch = { rows: [r.key], jobs: 'keep', copies: [], manager: 'leave', block: false, refresh: true, forever: true };
  const web = h('div', { class: 'web' }), verdict = h('div'), foot = h('div');
  const strings = svg('svg', { 'aria-hidden': 'true' });
  const G = [...groups.values()], reels = G.map(g => h('div', { class: 'reel' }));
  const holders = [];
  const hold = (kind, role, info, ...kids) => { const e = h('div', { class: 'holder' + (info ? ' info' : '') }, kids); holders.push({ e, kind, role, info }); return e; };

  function draw() {
    holders.length = 0;
    const cut = v => ({ onchange: v });
    const list = h('div', { class: 'holders' },
      jobs.size ? hold('job', 'download', false, h('div', { class: 'what' }, h('h3', {}, many(jobs.size, 'download') + ' in ' + [...new Set([...jobs.values()].map(j => j.in))].join(', '))),
        [...jobs.values()].slice(0, 4).map(j => h('div', { class: 'small' }, h('span', { class: 'path' }, j.name), h('br'), up(j.facts.join(', ')), j.ok === false || j.ok == null ? h('div', { class: 'bad' }, up((j.ok === false ? 'Seeding rule not met: ' : 'Seeding rule unknown: ') + j.why?.replace(/^its seeding rule is not met: /, ''))) : h('div', { class: 'good' }, 'Seeding rule met.'), op ? jobMarks(j) : null)),
        op ? pick('Download', ch.jobs, [['keep', 'Keep'], ['stop', 'Stop'], ['remove', 'Remove']], v => { ch.jobs = v; again(); }) : null) : null,
      ['download', 'library', 'other'].filter(k => count[k]).map(k => hold('copy', k, false, h('h3', { class: 'what' }, roleName[k]), h('div', { class: 'path' }, count[k] > 1 ? `${many(count[k], 'file')}, such as ${one[k]}` : one[k]),
        op ? pick(roleName[k], ch.copies.includes(k), [[false, 'Keep'], [true, 'Remove']], v => { ch.copies = v ? [...ch.copies, k] : ch.copies.filter(x => x !== k); again(); }) : null)),
      [...managers].map(([name, m], i) => hold('manager', 'library', true, h('h3', { class: 'what' }, name), h('div', { class: 'small' }, up(m.facts?.join(', ') || 'Knows about it')),
        op && i === 0 ? [pick('Manager', ch.manager, [['leave', 'Leave as is'], ['unmonitor', 'Stop watching for it'], ['remove', 'Take off the list']], v => { ch.manager = v; again(); }), h('label', { class: 'check small' }, h('input', { type: 'checkbox', checked: ch.block, onchange: e => { ch.block = e.target.checked; again(); } }), 'Never add it again by itself')] : null)),
      players.size ? hold('player', 'library', true, h('h3', {}, [...players].join(', ')), h('div', { class: 'small' }, 'Shows it to people. It is told to look again after a cleanup.')) : null,
      unseen ? hold('unseen', 'unseen', false, h('h3', { class: 'bad' }, `${many(unseen, 'name')} Outtakarr cannot see`), h('div', { class: 'small' }, 'Something outside your folders also holds these files. Their space cannot come back until that goes too.')) : null);
    put(web, strings, h('div', { class: 'reels' }, reels), list);
    paint();
  }

  // Two things only a person may know about a download: that it was free, and that its rule does not matter here.
  const jobMarks = j => {
    const mine = k => d.marks.find(m => m.row === j.row && m.kind === k), set = async (k, off) => { for (const x of off) if (mine(x)) await api('unmark', { ID: mine(x).id }); if (k) await api('mark', { kind: k, row: j.row }); s.close(); ctx.again(); openTitle(row, ctx); };
    return h('details', {}, h('summary', { class: 'soft' }, j.free ? 'Freeleech' : j.free === false ? 'Not freeleech' : 'Freeleech unknown', mine('waive') ? ', rule set aside' : ''),
      j.said && !mine('freeleech') && !mine('notfree') ? h('p', { class: 'small soft' }, j.said) : null,
      pick('Freeleech', mine('freeleech') ? 'freeleech' : mine('notfree') ? 'notfree' : '', [['', 'Go by the tracker'], ['freeleech', 'It was free'], ['notfree', 'It was not']], v => set(v, ['freeleech', 'notfree']).catch(oops)),
      h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: !!mine('waive'), onchange: e => set(e.target.checked ? 'waive' : '', ['waive']).catch(oops) }), 'Let this one off its seeding rule'));
  };

  const gone = x => x.kind === 'job' ? ch.jobs === 'remove' : x.kind === 'copy' && ch.copies.includes(x.role);
  function paint() {
    G.forEach((g, i) => {
      const free = [...g.roles].length && [...g.roles].every(k => ch.copies.includes(k));
      reels[i].className = 'reel' + (free ? ' free' : '');
      put(reels[i], h('b', {}, bytes(g.bytes)), h('span', {}, many(g.files.length, 'file')), free ? h('span', {}, 'let go') : g.roles.size > 1 ? h('span', {}, 'one copy, ' + many(g.roles.size, 'name')) : null);
    });
    for (const x of holders) x.e.classList.toggle('cut', gone(x));
    requestAnimationFrame(thread);
  }
  function thread() {
    const o = web.getBoundingClientRect(); strings.replaceChildren();
    G.forEach((g, i) => { const a = reels[i].getBoundingClientRect(); const mine = holders.filter(x => x.role === 'unseen' ? g.roles.has('unseen') : g.roles.has(x.role));
      mine.forEach((x, n) => { const b = x.e.getBoundingClientRect(), x1 = a.right - o.left, y1 = a.top - o.top + a.height * (n + 1) / (mine.length + 1), x2 = b.left - o.left, y2 = b.top - o.top + Math.min(26, b.height / 2), m = (x1 + x2) / 2;
        strings.append(svg('path', { d: `M${x1} ${y1} C${m} ${y1} ${m} ${y2} ${x2} ${y2}`, class: gone(x) ? 'cut' : x.info ? 'info' : '' })); }); });
  }

  let turn = 0;
  async function again() {
    paint(); const me = ++turn, any = ch.jobs !== 'keep' || ch.copies.length || ch.manager !== 'leave' || ch.block;
    if (!any) { put(verdict, h('p', { class: 'verdict mid' }, `${many(d.files.length, 'file')}, held as shown. Cut the threads you want gone and see what comes back.`)); put(foot); return; }
    let p; try { p = await api('whatif', ch); } catch (e) { return put(verdict, h('p', { class: 'verdict no' }, e.message)); }
    if (me !== turn) return;
    const T = p.totals, b = p.blocks || [];
    put(verdict, b.length ? h('div', { class: 'verdict no' }, h('b', {}, 'This cannot go ahead.'), b.slice(0, 4).map(x => h('p', {}, x.text, x.fix ? ' ' + x.fix : ''))) :
      h('div', { class: 'verdict' + (T.now ? '' : ' mid') }, h('b', {}, T.now ? `${bytes(T.now)} would come back.` : 'No space would come back.'), T.unsure ? h('p', {}, `${bytes(T.unsure)} more cannot be promised.`) : null, (p.stays || []).slice(0, 3).map(x => h('p', { class: 'small' }, up(`${x.title}: ${x.text}`))), (p.returns || []).slice(0, 2).map(x => h('p', { class: 'small' }, up(x)))));
    put(foot, b.length ? null : h('button', { class: 'btn main', onclick: () => { s.close(); review({ ...ch, forever: ctx.how.forever }, ctx); } }, 'Look it over'));
  }

  const everything = () => { ch.jobs = jobs.size ? 'remove' : 'keep'; ch.copies = Object.keys(count); ch.manager = managers.size ? ctx.how.manager : 'leave'; ch.block = !!managers.size && ctx.how.block; draw(); again(); };
  const until = (q, at) => busy(null, async () => { await api('end', { Request: q.key, At: at }); s.close(); say(at ? `Until ${day(at)}. After that it shows up under Loose ends.` : 'It has no end date any more.'); ctx.again(); });
  const request = q => h('li', {}, h('b', {}, q.name || 'Someone'), ` ${{ pending: 'is waiting for an answer', approved: 'is waiting for it', available: 'asked for it', declined: 'was told no', failed: 'asked, but it could not be fetched' }[q.status] || q.status}${q.at ? ' ' + ago(q.at) : ''}${q.groups?.length ? ' (' + q.groups.join(', ') + ')' : ''}${q.is4k ? ', in 4K' : ''}. `, q.seen == null ? h('span', { class: 'unk' }, 'Whether they have played it is unknown.') : q.seen ? 'They have played it.' : 'They have not played it.',
    q.end ? h('div', { class: 'small' }, `Only until ${day(q.end)}. `, h('button', { class: 'link', onclick: until(q, null) }, 'Forget the date')) : h('label', { class: 'small until' }, 'Only until ', h('input', { type: 'date', 'aria-label': `End date for the request by ${q.name || 'someone'}`, min: new Date(now()).toISOString().slice(0, 10), onchange: e => e.target.value && until(q, new Date(e.target.value + 'T23:59:59').toISOString())({ currentTarget: e.target }) })));
  const viewers = (r.viewers || []).map(v => h('li', {}, h('b', {}, v.name), ' ', v.watched == null ? h('span', { class: 'unk' }, 'unknown') : v.watched ? `${did(r)} it${v.last ? ' ' + ago(v.last) : ''}` : v.percent > 0 ? `is ${Math.round(v.percent)}% through` : `has not ${did(r)} it`));
  const keep = d.marks.find(m => m.kind === 'keep'), asked = d.marks.filter(m => m.kind === 'ask');
  put(s.body,
    r.reasons?.length ? h('div', { class: 'verdict mid' }, h('b', {}, 'Why it stays'), r.reasons.map(x => h('p', {}, up(x.text)))) : r.ready ? h('p', { class: 'good' }, 'Nothing is protecting this, and its seeding rules are met.') : null,
    asked.map(m => h('p', { class: 'verdict mid' }, h('b', {}, m.by), ` asked to keep this${m.why ? ': ' + m.why : '.'}`)),
    h('div', { class: 'bar' }, op ? h('button', { class: 'btn', onclick: everything }, 'Cut every thread') : null,
      op ? [h('button', { class: 'btn', onclick: busy(null, async () => { if (keep) await api('unmark', { ID: keep.id }); else await api('mark', { kind: 'keep', row: r.key }); s.close(); say(keep ? `${r.title} is no longer kept.` : `${r.title} will always be kept.`); ctx.again(); }) }, keep ? 'Stop keeping it' : 'Always keep it'), op && !keep ? h('label', { class: 'small until' }, 'or until', h('input', { type: 'date', 'aria-label': 'Keep it until', min: new Date(now()).toISOString().slice(0, 10), onchange: async e => { if (!e.target.value) return; try { await api('mark', { kind: 'keep', row: r.key, until: new Date(e.target.value + 'T23:59:59').toISOString() }); s.close(); say(`${r.title} stays until ${day(e.target.value)}.`); ctx.again(); } catch (x) { oops(x); } } })) : keep?.until ? h('span', { class: 'small soft' }, `Kept until ${day(keep.until)}.`) : null]
        : h('button', { class: 'btn main', onclick: busy(null, async () => { await api('mark', { kind: 'ask', row: r.key }); s.close(); say('Asked. An operator will see it.'); }) }, 'Ask to keep it')),
    verdict, foot, web,
    op && d.files.length && r.level !== 'file' && !['book', 'music'].includes(r.kind) ? h('p', { class: 'sect' }, 'Want to keep it in less room? ', h('button', { class: 'link', onclick: () => { s.close(); smaller(r.key, r.title, ctx); } }, 'Look for a smaller version')) : null,
    viewers.length ? h('section', { class: 'sect' }, h('h2', {}, 'Who has seen it'), h('ul', { class: 'plain' }, viewers)) : null,
    r.elsewhere?.length ? h('section', { class: 'sect' }, h('h2', {}, 'Where else you can watch it'), h('p', {}, `It is also on ${r.elsewhere.join(' and ')}.`), h('p', { class: 'soft small' }, 'From JustWatch, through TMDB. These lists change often.')) : null,
    d.requests?.length ? h('section', { class: 'sect' }, h('h2', {}, 'Who asked for it'), h('ul', { class: 'plain' }, d.requests.map(request))) : null,
    d.parts.length ? h('section', { class: 'sect' }, h('h2', {}, r.level === 'title' ? 'Take only part of it' : 'One at a time'), h('ul', { class: 'plain' }, d.parts.map(p => h('li', { style: { display: 'flex', gap: '12px', 'justify-content': 'space-between' } }, h('button', { class: 'link', onclick: () => { s.close(); openTitle(p.key, ctx); } }, p.name), h('span', {}, bytes(p.size)))))) : null,
    r.scoreWhy?.length ? h('section', { class: 'sect' }, h('h2', {}, `How missable it is: ${Math.round(r.score)}`), h('p', { class: 'soft small' }, 'Higher means it would be missed less. Protections always win over this.'), h('ul', { class: 'plain' }, r.scoreWhy.map(x => h('li', {}, x.text)))) : null,
    h('details', { class: 'sect' }, h('summary', {}, 'Every file, and how it was matched'), d.why.length ? h('ul', { class: 'plain small' }, d.why.map(x => h('li', {}, up(x)))) : null,
      h('ul', { class: 'plain small' }, d.files.slice(0, 300).map(f => h('li', {}, h('b', {}, bytes(f.alloc || f.size)), f.part ? ` ${f.part}` : '', f.names.map(n => h('div', { class: 'path' }, n.shown, n.missing ? ' (missing)' : '')))))));
  const ro = new ResizeObserver(thread); ro.observe(web); s.d.addEventListener('close', () => ro.disconnect());
  draw(); again();
}
