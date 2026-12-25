// The way in: making the first account, signing in, and the guided setup that fills an empty shelf.
import { h, put, api, busy, say, up, bytes, many } from './lib.js';
import { connect, family } from './connect.js';

const field = (label, props, hint) => h('label', { class: 'f' }, label, hint ? h('small', {}, hint) : null, h('input', props));

export function door(main, me, done) {
  const wrong = h('p', { class: 'bad', role: 'alert' }), first = me.fresh, code = first ? /^#code=([a-z0-9-]{4,20})$/.exec(location.hash)?.[1] || '' : '';
  const send = async e => {
    e.preventDefault(); const f = new FormData(e.target), b = e.submitter; wrong.textContent = ''; b.disabled = true;
    try { await api(first ? 'first' : 'login', first ? { Code: f.get('code'), Name: f.get('name'), Password: f.get('password') } : { Name: f.get('name'), Password: f.get('password') }); await done(); }
    catch (x) { wrong.textContent = x.message; b.disabled = false; }
  };
  put(main, h('div', { class: 'door' }, h('div', { class: 'doorart', 'aria-hidden': 'true' }, [[9, '#35505A'], [5, '#8A4B3C'], [12, '#3E3A57'], [7, '#A9823F'], [4, '#5B6B4A'], [10, '#6E3A4C'], [6, '#4A6B78']].map(([w, c], i) => h('i', { style: { '--w': w, '--i': i, '--c': c } })), h('b')),
    h('div', {}, h('h1', {}, first ? 'Make it yours.' : 'Welcome back.'),
      h('p', { class: 'lead' }, first ? 'This first account can do everything. You can add others later.' : 'Sign in to see your shelf.'),
      h('form', { class: 'form', onsubmit: send },
        first ? field('Setup code', { name: 'code', type: 'text', required: true, value: code, autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false' }, code ? 'It came along with the address you opened.' : 'It was shown in the terminal. “outtakarr code” shows it again.') : null,
        field('Your name', { name: 'name', type: 'text', required: true, autocomplete: 'username', autocapitalize: 'none' }),
        field('Password', { name: 'password', type: 'password', required: true, minlength: first ? 10 : null, autocomplete: first ? 'new-password' : 'current-password' }, first ? 'At least 10 characters.' : null),
        wrong, h('div', { class: 'bar' }, h('button', { class: 'btn main' }, first ? 'Make my account' : 'Sign in'))))));
  if (location.hash.startsWith('#code=')) history.replaceState(null, '', location.pathname); // it is not left behind in the address
  main.querySelector(code ? 'input[name=name]' : 'input').focus();
}

// Guided setup. Each step shows what is already true, so it can be left at any point, and gone through again from Settings.
export async function welcome(main, ctx) {
  let step = 0, live = true, wait; ctx.leave(() => { live = false; clearTimeout(wait); });
  const first = ctx.setup, steps = [['Programs', programs], ['Folders', folders], ['Sharing', sharing], ['Check', ready]];
  const body = h('div', { class: 'guide' }), rail = h('ol', { class: 'rail' });
  put(main, h('div', { class: 'railbar' }, rail, first ? h('button', { class: 'link', onclick: busy(null, async () => { await finish(); location.hash = '#/shelf'; say('You can go on with this from Settings.'); }) }, 'Do the rest later') : null), body);
  const finish = async () => { const s = (await api('settings')).settings; if (!s.setupDone) { s.setupDone = true; await api('settings', s); } ctx.setup = false; };
  const go = async n => {
    step = n; clearTimeout(wait); scrollTo(0, 0);
    put(rail, steps.map(([t], i) => h('li', { 'aria-current': i === n ? 'step' : null, class: i < n ? 'past' : '' }, i !== n ? h('button', { onclick: () => go(i) }, t) : t)));
    await steps[n][1]().catch(e => put(body, h('p', { class: 'verdict no' }, e.message)));
  };
  const foot = (n, text, minor) => h('div', { class: 'bar sect' }, h('button', { class: minor ? 'btn' : 'btn main', onclick: () => go(n) }, text));
  const names = { apiKey: 'API key', user: 'User name', password: 'Password', token: 'Token' };

  async function programs() {
    const mine = () => live && step === 0;
    put(body, h('h1', {}, 'Looking for your programs.'), h('p', { class: 'lead' }, 'In their settings files, and by asking what answers on this machine.'));
    const [found, kinds, before] = await Promise.all([api('find', {}), api('kinds'), api('conns')]), done = [];
    const easy = () => found.filter(f => !f.needs?.length && !f.wrong);
    const take = async (f, secret = {}) => { const r = await api('find/take', { ID: f.id, Name: f.name, Secret: secret }); found.splice(found.indexOf(f), 1); return r; };
    // The first time, everything that needs no answer is connected right away. That only reads.
    if (first && !before.length && easy().length) {
      const list = h('ul', { class: 'picks sect' }); put(body, h('h1', {}, `Found ${many(found.length, 'program')}.`), h('p', { class: 'lead' }, 'Connecting them. That only reads from them; nothing is changed.'), list);
      await Promise.all(easy().map(async f => { const li = h('li', {}, h('div', {}, h('b', { class: 'big' }, f.name), h('div', { class: 'soft small' }, 'Asking…'))); list.append(li);
        try { const r = await take(f); done.push(r.conn.id); put(li.lastChild, h('b', { class: 'big' }, f.name), h('div', { class: 'good small' }, `Connected. It is version ${r.probe.version || 'unknown'}.`)); } catch (e) { f.wrong = e.message; } }));
      if (!mine()) return;
    }
    const draw = async () => {
      const have = await api('conns'); if (!mine()) return;
      const row = f => {
        const keys = f.needs || [], sheetful = f.kind === 'plex' && keys.length; // signing in on Plex's own page is easier than finding a token
        const boxes = keys.map(k => [k, h('input', { type: k === 'user' ? 'text' : 'password', 'aria-label': `${f.name}: ${names[k] || k}`, placeholder: names[k] || k, autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false' })]);
        const note = h('p', { class: f.wrong ? 'small bad' : 'small', 'aria-live': 'polite' }, f.wrong || '');
        const send = async e => { e.preventDefault(); const b = e.submitter; b.disabled = true; try { const r = await take(f, Object.fromEntries(boxes.map(([k, x]) => [k, x.value.trim()]))); say(`${r.probe.product} ${r.probe.version} is connected.`); await draw(); } catch (x) { note.className = 'small bad'; note.textContent = x.message; b.disabled = false; } };
        return h('li', { class: keys.length ? 'tall' : '' }, h('div', {}, h('b', { class: 'big' }, f.name), h('div', { class: 'soft small path' }, f.folder || f.url.replace('http://127.0.0.1:', 'on this machine, port ').replace('http://', '')), keys.length ? h('p', { class: 'where' }, up(f.hint.replace(/^(Its|The) address,? and (the |an? )?/, (_, a, b) => b || 'the '))) : null, note),
          sheetful ? h('div', { class: 'acts' }, h('button', { class: 'btn main', onclick: () => connect({ kind: 'plex', url: f.url }, kinds, async () => { found.splice(found.indexOf(f), 1); await draw(); }) }, 'Sign in with Plex')) : h('form', { class: 'acts', onsubmit: send }, boxes.map(b => b[1]), h('button', { class: 'btn main' }, f.wrong && !keys.length ? 'Try again' : 'Connect')));
      };
      put(body, h('h1', {}, have.length ? `${have.length === 1 ? 'One program is' : `${have.length} programs are`} connected.` : found.length ? `Found ${many(found.length, 'program')}.` : 'Which programs do you use?'),
        h('p', { class: 'lead' }, found.length ? 'The rest needs something only you can look up. Leave out what you do not want in here.' : have.length ? 'Is something missing? Add it below.' : 'None could be found on this machine, so point Outtakarr to them. Start with your download program.'),
        have.length ? null : h('p', { class: 'soft' }, 'Is Outtakarr already running next to your files, on a server or a seedbox? ', h('a', { href: '#/settings/copies' }, 'Bring this copy together with that one')),
        found.length ? h('ul', { class: 'picks sect' }, found.map(row)) : null,
        have.length ? h('ul', { class: 'joined sect' }, have.map(c => h('li', {}, c.name))) : null,
        h('div', { class: 'sect' }, h('h2', {}, have.length || found.length ? 'Add another' : 'Choose one'), family(kinds, k => connect({ kind: k.id }, kinds, draw))), foot(1, have.length ? 'On to your folders' : 'Skip this for now', !have.length));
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
        here.length ? h('div', { class: 'sect' }, h('h2', {}, 'Your programs use these'), h('ul', { class: 'picks' }, here.map(p => h('li', {}, h('div', {}, h('b', { class: 'big path' }, p.near || p.path), h('div', { class: 'soft small' }, `${{ library: 'Library', downloads: 'Downloads', both: 'Library and downloads' }[p.for]}, says ${p.by.join(', ')}`, p.near ? h('div', { class: 'path' }, `They call it ${p.path}. The same files are in both, so it is the same folder.`) : null)), h('button', { class: here.length > 1 ? 'btn' : 'btn main', onclick: take([p]) }, 'Allow')))), here.length > 1 ? h('div', { class: 'bar' }, h('button', { class: 'btn main', onclick: take(here) }, here.length === 2 ? 'Allow both' : `Allow all ${here.length}`)) : null) : reading ? h('p', { class: 'soft sect' }, 'Asking your programs which folders they use. This can take a minute.') : null,
        far.length ? h('p', { class: 'soft small sect' }, `Your programs also mention ${far.map(p => p.path).join(', ')}, and no single folder here holds those same files. If they are on another machine, that is normal. Otherwise choose the folder yourself, and Outtakarr works out how the names line up.`) : null,
        h('div', { class: 'sect' }, h('h2', {}, roots.length || here.length ? 'Choose another' : 'Choose a folder'), chooser(async (path, purpose) => { const s = (await api('settings')).settings; s.roots = [...(s.roots || []), { path, purpose, host: 'local', label: '' }]; await api('settings', s); draw(); })),
        foot(2, roots.length ? 'On to sharing' : 'Skip: my files are out of reach', !roots.length));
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
      h('div', { class: 'bar sect' }, h('button', { class: 'btn', onclick: () => go(3) }, any ? 'Leave it as it is' : 'Decide later'), any ? null : h('span', { class: 'soft small' }, 'Until then, nothing that is still being shared can be cleaned up.')),
      st.trackers?.length ? h('p', { class: 'soft small' }, `This covers all your trackers for now (${st.trackers.slice(0, 6).join(', ')}${st.trackers.length > 6 ? ' and more' : ''}). Give any of them its own rule in Settings.`) : null);
  }

  // The last step looks whether everything really answers, and goes on by itself when it does.
  async function ready() {
    if (first) await finish();
    if (!(await api('conns')).length) return put(body, h('h1', {}, 'That is all for now.'), h('p', { class: 'lead' }, 'No program is connected yet, so there is nothing to show. You can add one whenever you like.'), h('div', { class: 'bar sect' }, h('button', { class: 'btn main', onclick: () => go(0) }, 'Add a program'), h('a', { class: 'btn', href: '#/town' }, 'Look around first')));
    api('sync', {}).catch(() => {});
    const began = Date.now(), here = () => live && step === 3; let gone = false;
    const draw = async () => {
      const [home, st] = await Promise.all([api('home'), api('settings')]); if (!here()) return;
      const roots = st.roots || [], on = home.sources.filter(s => !s.off), reading = on.filter(s => !s.at && !s.trouble), ill = on.filter(s => s.trouble), shut = roots.filter(r => !r.ok), rules = (st.settings.seeding || []).length;
      const line = (state, name, text, to, fix) => h('li', { class: state }, h('div', {}, h('b', { class: 'big' }, name), h('div', { class: 'small ' + ({ good: 'good', bad: 'bad' }[state] || 'soft') }, text)), to != null ? h('button', { class: 'btn', onclick: () => to === 'programs' ? location.hash = '#/settings/programs' : go(to) }, fix) : null);
      const well = !reading.length && !ill.length && !shut.length;
      put(body, h('h1', {}, reading.length ? 'Seeing if everything works.' : well ? 'Everything works.' : 'Nearly there.'),
        h('p', { class: 'lead', 'aria-live': 'polite' }, reading.length ? 'Outtakarr is reading everything for the first time. A big library takes a few minutes.' : well ? 'Here comes your shelf.' : 'Something still needs you. The rest is ready.'),
        h('ul', { class: 'picks checks sect' }, on.map(s => s.trouble ? line('bad', s.name, up(s.trouble), 'programs', 'Look at it') : s.at ? line('good', s.name, s.counts.join(', ') || 'It answers. There is nothing in it yet.') : line('', s.name, 'Reading…')),
          roots.length ? roots.map(r => line(r.ok ? 'good' : 'bad', r.path, r.ok ? `${bytes(r.free)} free` : r.problem, r.ok ? null : 1, 'Look at it')) : line('', 'Your folders', 'None yet. You can look at everything, but not see which files are the same, or clean up through the files.', 1, 'Add them'),
          rules ? line('good', 'Sharing', 'Your rule is set.') : line('', 'Sharing', 'No rule yet, so nothing that is being shared can be cleaned up.', 2, 'Set it')),
        h('ul', { class: 'plain sect', style: { 'max-width': '62ch' } }, ['Whatever you remove waits in a recycle bin first, so you can change your mind.', 'Favorites, things somebody is part way through, and requests nobody has played yet are protected.', 'Nothing is ever removed by itself, unless you turn that on.'].map(t => h('li', {}, t))),
        h('div', { class: 'bar sect' }, h('a', { class: 'btn main', href: '#/shelf' }, 'Show me the shelf'), h('a', { class: 'btn', href: '#/settings/people' }, 'Say who watches')));
      if (reading.length) wait = setTimeout(draw, 1500);
      else if (well && first && !gone) { gone = true; wait = setTimeout(() => { if (here()) location.hash = '#/shelf'; }, Math.max(2500, 4000 - (Date.now() - began))); }
    };
    await draw();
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
