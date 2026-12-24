// The way in: making the first account, signing in, and the guided setup that fills an empty shelf.
import { h, put, api, busy, say, up, bytes, many } from './lib.js';
import { connect, family } from './connect.js';

const field = (label, props, hint) => h('label', { class: 'f' }, label, hint ? h('small', {}, hint) : null, h('input', props));

export function door(main, me, done) {
  const wrong = h('p', { class: 'bad', role: 'alert' }), first = me.fresh;
  const send = async e => {
    e.preventDefault(); const f = new FormData(e.target), b = e.submitter; wrong.textContent = ''; b.disabled = true;
    try { await api(first ? 'first' : 'login', first ? { Code: f.get('code'), Name: f.get('name'), Password: f.get('password') } : { Name: f.get('name'), Password: f.get('password') }); await done(); }
    catch (x) { wrong.textContent = x.message; b.disabled = false; }
  };
  put(main, h('div', { class: 'door' }, h('div', { class: 'doorart', 'aria-hidden': 'true' }, [[9, '#35505A'], [5, '#8A4B3C'], [12, '#3E3A57'], [7, '#A9823F'], [4, '#5B6B4A'], [10, '#6E3A4C'], [6, '#4A6B78']].map(([w, c], i) => h('i', { style: { '--w': w, '--i': i, '--c': c } })), h('b')),
    h('div', {}, h('h1', {}, first ? 'Make it yours.' : 'Welcome back.'),
      h('p', { class: 'lead' }, first ? 'This first account can do everything. You can add others later.' : 'Sign in to see your shelf.'),
      h('form', { class: 'form', onsubmit: send },
        first ? field('Setup code', { name: 'code', type: 'text', required: true, autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false' }, 'It was shown in the terminal. “outtakarr code” shows it again.') : null,
        field('Your name', { name: 'name', type: 'text', required: true, autocomplete: 'username', autocapitalize: 'none' }),
        field('Password', { name: 'password', type: 'password', required: true, minlength: first ? 10 : null, autocomplete: first ? 'new-password' : 'current-password' }, first ? 'At least 10 characters.' : null),
        wrong, h('div', { class: 'bar' }, h('button', { class: 'btn main' }, first ? 'Make my account' : 'Sign in'))))));
  main.querySelector('input').focus();
}

// Guided setup. Each step shows what is already true, so it can be left and picked up at any point.
export async function welcome(main, ctx) {
  let step = 0, live = true, wait; ctx.leave(() => { live = false; clearTimeout(wait); });
  const steps = [['Programs', programs], ['Folders', folders], ['Sharing', sharing], ['Ready', ready]];
  const body = h('div', { class: 'guide' }), rail = h('ol', { class: 'rail' });
  put(main, rail, body);
  const go = async n => {
    step = n; clearTimeout(wait);
    put(rail, steps.map(([t], i) => h('li', { 'aria-current': i === n ? 'step' : null, class: i < n ? 'past' : '' }, i < n ? h('button', { onclick: () => go(i) }, t) : t)));
    await steps[n][1]().catch(e => put(body, h('p', { class: 'verdict no' }, e.message)));
  };
  const foot = (n, text, off) => h('div', { class: 'bar sect' }, h('button', { class: 'btn main', disabled: off, onclick: () => go(n) }, text));

  async function programs() {
    put(body, h('h1', {}, 'Looking for your programs.'), h('p', { class: 'lead' }, 'Reading their settings files in your home folder.'));
    const [found, kinds] = await Promise.all([api('find', {}), api('kinds')]);
    const easy = () => found.filter(f => !f.needs?.length);
    const draw = async () => {
      const have = await api('conns');
      const row = f => {
        const boxes = Object.fromEntries((f.needs || []).map(k => [k, h('input', { type: 'password', 'aria-label': `${f.name} ${k === 'apiKey' ? 'API key' : k}`, placeholder: k === 'apiKey' ? 'API key' : up(k).replace('.', ''), autocomplete: 'off' })])), note = f.wrong ? h('p', { class: 'small bad' }, f.wrong) : h('p', { class: 'small soft' }, f.needs?.length ? 'Its settings file does not say this, so it is up to you.' : `Read from ${f.from}`);
        return h('li', {}, h('div', {}, h('b', { class: 'big' }, f.name), h('div', { class: 'soft small path' }, f.url.replace('http://', '')), note), h('div', { class: 'acts' }, Object.values(boxes), h('button', { class: easy().includes(f) && easy().length > 1 ? 'btn' : 'btn main', onclick: busy(null, async () => {
          try { const r = await api('find/take', { ID: f.id, Name: f.name, Secret: Object.fromEntries(Object.entries(boxes).map(([k, e]) => [k, e.value])) }); say(`${r.probe.product} ${r.probe.version} is connected.`); found.splice(found.indexOf(f), 1); await draw(); }
          catch (e) { note.className = 'small bad'; note.textContent = e.message; } }) }, 'Connect')));
      };
      put(body, h('h1', {}, found.length ? `Found ${many(found.length, 'program')}.` : have.length ? 'Your programs.' : 'Which programs do you use?'),
        h('p', { class: 'lead' }, ctx.away ? '' : found.length ? 'Connecting only reads from them. Nothing is changed or removed.' : have.length ? 'Add as many as you like, even several of the same kind.' : 'None left their settings where Outtakarr can read them, so point it to them. Start with your download program.'),
        have.length ? null : h('p', { class: 'soft' }, 'Is Outtakarr already running next to your files, on a server or a seedbox? ', h('a', { href: '#/settings/copies' }, 'Bring this copy together with that one')),
        have.length ? h('ul', { class: 'picks sect' }, have.map(c => h('li', {}, h('div', {}, h('b', { class: 'big' }, c.name), h('div', { class: 'good small' }, 'Connected'))))) : null,
        easy().length > 1 ? h('div', { class: 'bar' }, h('button', { class: 'btn main', onclick: busy(null, async () => {
          const got = []; for (const f of easy()) try { await api('find/take', { ID: f.id, Name: f.name, Secret: {} }); got.push(f.name); found.splice(found.indexOf(f), 1); } catch (e) { f.wrong = e.message; }
          if (got.length) say(`Connected ${got.join(', ')}.`); await draw(); }) }, `Connect these ${easy().length} at once`)) : null,
        found.length ? h('ul', { class: 'picks sect' }, [...easy(), ...found.filter(f => f.needs?.length)].map(row)) : null,
        h('div', { class: 'sect' }, h('h2', {}, found.length || have.length ? 'Anything else?' : ''), family(kinds, k => connect({ kind: k.id }, kinds, draw))), foot(1, 'On to your folders', !have.length));
    };
    await draw();
  }

  async function folders() {
    const draw = async () => {
      if (!live || step !== 1) return;
      const [ps, st, conns] = await Promise.all([api('places'), api('settings'), api('conns')]), roots = st.settings.roots || [];
      const home = await api('home'), reading = home.sources.some(s => !s.at && !s.trouble);
      const take = ps => busy(null, async () => { for (const p of ps) await api('place', { Path: p.path }); draw(); });
      const here = ps.filter(p => (p.here || p.near) && !p.known), far = ps.filter(p => !p.here && !p.near && !p.known);
      put(body, h('h1', {}, 'Which folders may it touch?'), h('p', { class: 'lead' }, 'Outtakarr can only ever reach the folders you add here. Add both the library and the downloads, so it can tell when they share one file.'),
        roots.length ? h('ul', { class: 'picks sect' }, st.roots.map(r => h('li', {}, h('div', {}, h('b', { class: 'big path' }, r.path), h('div', { class: 'small ' + (r.ok ? 'good' : 'bad') }, r.ok ? `Allowed, on a drive with ${bytes(r.free)} free` : r.problem))))) : null,
        here.length ? h('div', { class: 'sect' }, h('h2', {}, 'Your programs use these'), h('ul', { class: 'picks' }, here.map(p => h('li', {}, h('div', {}, h('b', { class: 'big path' }, p.near || p.path), h('div', { class: 'soft small' }, `${{ library: 'Library', downloads: 'Downloads', both: 'Library and downloads' }[p.for]}, says ${p.by.join(', ')}`, p.near ? h('div', { class: 'path' }, `They call it ${p.path}. The same files are in both, so it is the same folder.`) : null)), h('button', { class: here.length > 1 ? 'btn' : 'btn main', onclick: take([p]) }, 'Allow')))), here.length > 1 ? h('div', { class: 'bar' }, h('button', { class: 'btn main', onclick: take(here) }, `Allow all ${here.length}`)) : null) : reading ? h('p', { class: 'soft sect' }, 'Asking your programs which folders they use. This can take a minute.') : null,
        far.length ? h('p', { class: 'soft small sect' }, `Your programs also mention ${far.map(p => p.path).join(', ')}, and no single folder here holds those same files. If they are on another machine, that is normal. Otherwise choose the folder yourself, and Outtakarr works out how the names line up.`) : null,
        h('div', { class: 'sect' }, h('h2', {}, roots.length || here.length ? 'Choose another' : 'Choose a folder'), chooser(async (path, purpose) => { const s = (await api('settings')).settings; s.roots = [...(s.roots || []), { path, purpose, host: 'local', label: '' }]; await api('settings', s); draw(); })),
        foot(2, roots.length ? 'On to sharing' : 'Skip: my files are out of reach'));
      if (reading) wait = setTimeout(draw, 2500);
    };
    await draw();
  }

  async function sharing() {
    const st = await api('settings'), s = st.settings, any = (s.seeding || []).find(r => !r.tracker);
    const ratio = h('input', { type: 'number', step: '0.1', min: 0, style: { width: '96px' }, 'aria-label': 'Ratio', value: any?.minRatio ?? 1 }), dayz = h('input', { type: 'number', min: 0, style: { width: '96px' }, 'aria-label': 'Days', value: any?.minHours != null ? any.minHours / 24 : 14 });
    const save = r => busy(null, async () => { s.seeding = [...(s.seeding || []).filter(x => x.tracker), r]; await api('settings', s); go(3); });
    put(body, h('h1', {}, 'How long do you share?'), h('p', { class: 'lead' }, 'Many trackers expect you to keep sharing for a while. Nothing leaves before it has met your rule.'),
      h('ul', { class: 'picks sect' }, h('li', {}, h('div', {}, h('b', { class: 'big' }, 'Until a ratio or a time'), h('div', { class: 'rule' }, 'ratio', ratio, 'or', dayz, 'days')), h('button', { class: 'btn main', onclick: ev => save({ tracker: '', minRatio: +ratio.value, minHours: +dayz.value * 24 })(ev) }, 'Use this')),
        h('li', {}, h('div', {}, h('b', { class: 'big' }, 'I have no rules to keep'), h('div', { class: 'soft small' }, 'Public trackers, or only Usenet.')), h('button', { class: 'btn', onclick: save({ tracker: '', none: true }) }, 'Use this'))),
      st.trackers?.length ? h('p', { class: 'soft small' }, `This covers all your trackers for now (${st.trackers.slice(0, 6).join(', ')}${st.trackers.length > 6 ? ' and more' : ''}). Give any of them its own rule in Settings.`) : null);
  }

  async function ready() {
    const s = (await api('settings')).settings; s.setupDone = true; await api('settings', s); ctx.setup = false;
    put(body, h('h1', {}, 'Your shelf is filling up.'), h('p', { class: 'lead' }, 'Outtakarr is reading everything for the first time. Big libraries take a few minutes; you can already look around.'),
      h('ul', { class: 'plain sect', style: { 'max-width': '62ch' } }, ['Whatever you remove waits in a recycle bin for 14 days, so you can change your mind.', 'Favorites, things somebody is part way through, and requests nobody has played yet are protected.', 'Nothing is ever removed by itself, unless you turn that on.'].map(t => h('li', {}, t))),
      h('div', { class: 'bar sect' }, h('a', { class: 'btn main', href: '#/shelf' }, 'Show me the shelf'), h('a', { class: 'btn', href: '#/settings/people' }, 'Say who watches')));
    api('sync', {}).catch(() => {});
  }
  await go(0);
}

// chooser walks folders on this machine, one tap at a time.
export function chooser(pick) {
  const box = h('div', { class: 'chooser' });
  const open = async path => {
    let r; try { r = await api('folders', { Path: path }); } catch (e) { return say(e.message); }
    const parts = r.path.split('/').filter(Boolean), use = h('select', { 'aria-label': 'What is in it' }, [['library', 'Library'], ['downloads', 'Downloads'], ['both', 'Both']].map(([v, t]) => h('option', { value: v }, t)));
    put(box, h('p', { class: 'path' }, h('button', { class: 'link', type: 'button', onclick: () => open('/') }, '/'), parts.map((p, i) => [h('button', { class: 'link', type: 'button', onclick: () => open('/' + parts.slice(0, i + 1).join('/')) }, p), i < parts.length - 1 ? '/' : ''])),
      h('div', { class: 'dirs' }, r.folders.map(f => h('button', { class: 'chip', type: 'button', onclick: () => open(r.path + '/' + f) }, f)), r.folders.length ? null : h('span', { class: 'soft' }, 'No folders inside.')),
      h('div', { class: 'bar' }, use, h('button', { class: 'btn', type: 'button', disabled: r.path === '/', onclick: busy(null, () => pick(r.path, use.value)) }, 'Allow this folder')));
  };
  open(''); return box;
}
