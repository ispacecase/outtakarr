// The front page: the town, and the story that goes on in it. A click and a typed line do the same thing, because it is
// the same town. What is really inside a building is in within.js; how it is drawn is in draw.js.
import { h, put, api, saved, oops, say, cover, day } from './lib.js';
import { draw, spot, hourName } from './draw.js';
import { within, evening } from './within.js';

const zone = () => encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC');
const goes = { cinema: 'cinema', hotel: 'hotel', station: 'station', kiosk: 'square', museum: 'square', end: 'end of the pier', books: 'bookshop', records: 'record shop', post: 'post office', shut: 'shop' };
const verbs = /^(look|sail|sign|ask|listen|sit|out|in|up|down|undo|help|hint|wait|score|north|south|east|west|northeast|northwest|southeast|southwest|again|quiet|inventory|chart|errands?|go .+|take .+|read .+|say .+|knock.*|through|leave)$/i;
let playing;

export async function town(main, ctx, arg) {
  const [t, st, g] = await Promise.all([api('town?zone=' + zone()), api('street?zone=' + zone()), api('game')]);
  const s = { ...t, street: st.street, unlit: st.unlit, one: st.one, ai: g.ai, ctx, go: cmd => line(cmd), again: () => ctx.again() };
  if (ctx.demo) { const n = new Date(s.now), r = new Date(); n.setHours(saved.get('hour') ?? r.getHours(), r.getMinutes()); s.now = n; } // the demo stands still, but it gets dark there when it does here
  const scene = h('div', { class: 'scene', tabindex: 0, 'aria-label': 'The town. Arrow keys walk along it, Enter goes in.' }), log = h('div', { class: 'log', role: 'log', 'aria-live': 'polite', tabindex: 0, 'aria-label': 'The story so far' }), card = h('section', { class: 'inside', 'aria-live': 'off' });
  const ask = h('input', { type: 'text', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false', maxlength: 400, 'aria-label': 'What do you do?', placeholder: 'What do you do?' });
  const ways = h('div', { class: 'ways' }), stage = h('div', { class: 'stage' });
  const past = []; let back = 0, busy = false, d, here = 'station', left = false, telling = false;

  const quiet = h('button', { class: 'quiet', onclick: () => { saved.set('sound', !saved.get('sound')); hushNow(); ears(); say(saved.get('sound') ? 'Sound is on. Escape stops it at any time.' : 'Quiet.'); } });
  const ears = () => { const on = saved.get('sound'); quiet.setAttribute('aria-pressed', String(!!on)); put(quiet, on ? 'Sound on' : 'Sound off'); };
  const tv = h('button', { class: 'quiet', onclick: () => leaveOn(s, main) }, 'Leave it on the TV');
  const form = h('form', { class: 'prompt', onsubmit: e => { e.preventDefault(); const v = ask.value; ask.value = ''; line(v); } }, h('span', { 'aria-hidden': 'true' }, '>'), ask, h('button', { class: 'btn', 'aria-label': 'Do it' }, 'Go'));
  ask.addEventListener('keydown', e => { if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown' || !past.length) return; e.preventDefault(); back = Math.max(0, Math.min(past.length, back + (e.key === 'ArrowUp' ? 1 : -1))); ask.value = back ? past[past.length - back] : ''; });
  const story = h('section', { class: 'story', 'aria-label': 'The story', hidden: true }, log, stage, ways, form, h('button', { class: 'link small', type: 'button', onclick: () => { hushNow(); put(stage); tell(false); } }, 'Put the story away')), below = h('div', { class: 'below' }, story, card), invite = h('div', { class: 'invite' });
  put(main, h('h1', { class: 'away' }, 'The town'), h('div', { class: 'view' }, scene, h('div', { class: 'aloft' }, h('p', {}, weather(s), saved.get('been') ? null : h('span', { class: 'hint' }, 'Try a lit window, or step into a shop.')), h('div', {}, quiet, tv))), below, invite);
  ears();
  // The story keeps out of the way until somebody wants it. Then it stands next to wherever they are.
  function tell(on) {
    telling = on; below.classList.toggle('telling', on); story.hidden = !on;
    if (on) put(invite); else put(invite, h('p', {}, s.game.at ? 'The story is where you left it.' : 'You can also walk around in it, and it will tell you what happens.'), h('button', { class: 'btn main', type: 'button', onclick: async () => { tell(true); if (!s.game.at) await line(''); else { walk(spot(s.game.at)); show(spot(s.game.at)); top(log.lastElementChild); } below.scrollIntoView({ block: 'start', behavior: 'smooth' }); } }, s.game.at ? 'Go on with it' : 'Get off the train'));
  }

  function paint() {
    d = draw({ town: s.town, panes: { list: s.street.panes.filter(p => !p.by), today: s.street.today }, tonight: s.street.tonight, game: s.game, now: s.now, about: s.about });
    const x = scene.scrollLeft; scene.innerHTML = d.svg; scene.scrollLeft = x;
    scene.querySelectorAll('.eve,.tonight').forEach(e => { const p = s.street.panes.filter(a => a.day === e.dataset.day && !a.by); const tt = document.createElementNS('http://www.w3.org/2000/svg', 'title'); tt.textContent = p.length ? `${day(e.dataset.day + 'T12:00')}: ${p.map(a => a.name).join(', ')}` : 'Tonight. Nothing yet'; e.append(tt); });
  }
  const scale = () => scene.querySelector('svg').getBoundingClientRect().width / d.W;
  function walk(to, soft = true) { const x = d.where[to]; if (x != null) scene.scrollTo({ left: x * scale() - scene.clientWidth / 2, behavior: soft && !matchMedia('(prefers-reduced-motion: reduce)').matches ? 'smooth' : 'auto' }); }
  function stand() { const x = d.where[spot(s.game.at)]; const you = scene.querySelector('.you'); if (x != null && you) you.style.transform = `translate(${x}px,392px)`; }
  function show(id, more) { here = id; scene.querySelectorAll('.place').forEach(p => p.classList.toggle('at', p.dataset.go === id)); within(card, id, s, more); }

  scene.addEventListener('click', e => {
    if (e.target.closest('.eve,.tonight,[data-go]')) { saved.set('been', true); main.querySelector('.hint')?.remove(); }
    const eve = e.target.closest('.eve,.tonight'); if (eve) { show('street', eve.dataset.day); return; }
    const p = e.target.closest('[data-go]'); if (!p) return; const id = p.dataset.go;
    if (id === 'cat') { show('cat'); return; }
    show(id); if (!s.game.at || !telling) return; // the story starts when somebody wants it to
    if (spot(s.game.at) !== id) line('go to ' + (goes[id] || id), true);
  });
  scene.addEventListener('keydown', e => {
    const ps = [...scene.querySelectorAll('.place')].sort((a, b) => (d.where[a.dataset.go] || 0) - (d.where[b.dataset.go] || 0)), i = ps.findIndex(p => p.classList.contains('focus'));
    if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') { e.preventDefault(); const n = ps[Math.max(0, Math.min(ps.length - 1, i < 0 ? ps.findIndex(p => p.dataset.go === here) : i + (e.key === 'ArrowRight' ? 1 : -1)))]; ps.forEach(p => p.classList.toggle('focus', p === n)); walk(n.dataset.go); say(n.getAttribute('aria-label')); }
    if (e.key === 'Enter' && i >= 0) { e.preventDefault(); ps[i].dispatchEvent(new MouseEvent('click', { bubbles: true })); }
  });
  let down = null; // dragging the picture along, the way one would
  scene.addEventListener('pointerdown', e => { if (e.pointerType === 'mouse' && e.button === 0) down = { x: e.clientX, l: scene.scrollLeft, far: 0 }; });
  scene.addEventListener('pointermove', e => { if (!down) return; const dx = e.clientX - down.x; down.far = Math.max(down.far, Math.abs(dx)); if (down.far > 5) { scene.scrollLeft = down.l - dx; scene.classList.add('held'); } });
  const up = () => { if (down?.far > 5) addEventListener('click', e => e.stopPropagation(), { capture: true, once: true }), setTimeout(() => scene.classList.remove('held'), 0); down = null; };
  scene.addEventListener('pointerup', up); scene.addEventListener('pointerleave', () => { down = null; scene.classList.remove('held'); });

  function written(l) {
    const e = h('div', { class: 'turn' + (l.ai ? ' told' : '') }, l.in ? h('p', { class: 'said' }, '> ' + l.in) : null);
    for (const p of l.out || []) {
      if (p === 'CLS') { put(log); continue; }
      if (p.startsWith('## ')) e.append(h('h3', { class: 'isle' }, p.slice(3)));
      else if (p.startsWith('# ')) e.append(h('h3', {}, p.slice(2)));
      else if (p.startsWith('| ')) { const last = e.lastElementChild; if (last?.tagName === 'PRE') last.append('\n' + p.slice(2)); else e.append(h('pre', {}, p.slice(2))); }
      else e.append(h('p', { class: p.startsWith('• ') ? 'item' : '' }, words(p.replace(/^• /, ''))));
    }
    return e;
  }
  const words = p => p.split(/(\*[^*]+\*)/).map(w => w.length > 2 && w[0] === '*' && w.at(-1) === '*' ? h('button', { class: 'word', type: 'button', onclick: () => line(verbs.test(w.slice(1, -1)) ? w.slice(1, -1).toLowerCase() : 'look at ' + w.slice(1, -1)) }, w.slice(1, -1)) : w);

  async function line(text, clicked) {
    if (busy) return; text = String(text).trim(); if (!telling) tell(true);
    if (/^quiet$/i.test(text)) { saved.set('sound', false); ears(); }
    busy = true; form.classList.add('busy'); if (text) past.push(text); back = 0; hushNow(); put(stage);
    const wait = h('p', { class: 'said' }, text ? '> ' + text : '…'); log.append(wait); foot();
    try {
      const r = await api('game', { Line: text, Zone: decodeURIComponent(zone()), AI: true }); if (left) return;
      wait.remove(); const was = s.game, began = !was.at; s.game = r.state; const e = written(r.line); log.append(e); top(e);
      exits(r.line.exit);
      if (r.state.lit !== was.lit || began) { paint(); }
      if (r.state.at !== was.at) { stand(); const to = spot(r.state.at); walk(to); show(to); }
      if (r.line.cue) perform(r.line);
    } catch (e) { wait.remove(); oops(e); }
    busy = false; form.classList.remove('busy'); if (!clicked && matchMedia('(hover: hover)').matches) ask.focus({ preventScroll: true });
  }
  const top = e => { if (e) log.scrollTop += e.offsetHeight > log.clientHeight ? e.getBoundingClientRect().top - log.getBoundingClientRect().top : 1e6; };
  const foot = () => { log.scrollTop = log.scrollHeight; };
  const exits = xs => put(ways, (xs || []).map(x => h('button', { class: 'way', type: 'button', onclick: () => line(x.split(':')[0]) }, x.split(':').pop().trim())));

  function perform(l) { // a song, a moment of a film, or a page. Nothing makes a sound that nobody asked for.
    const c = l.cue, src = n => `api/game/media?line=${l.id}` + (n == null ? '' : '&n=' + n), on = saved.get('sound');
    if (c.kind === 'page') return api(`game/media?line=${l.id}`).then(p => { if (!left) put(stage, p.pic ? h('img', { class: 'leaf', alt: 'A page', src: `data:${p.mime};base64,${p.pic}` }) : h('blockquote', { class: 'leaf' }, (p.text || []).map(x => h('p', {}, x)))); }).catch(() => 0);
    const bar = h('div', { class: 'playing' }), stop = h('button', { class: 'btn', type: 'button', onclick: () => { hushNow(); put(stage); } }, 'Stop');
    if (c.kind === 'song') { const a = h('audio', { src: src(), preload: 'none', onerror: () => put(bar, h('p', { class: 'soft' }, c.say || 'It is too quiet to make out.')) }); playing = a; a.volume = .8;
      const b = h('button', { class: 'btn', type: 'button', onclick: () => { a.paused ? a.play().catch(oops) : a.pause(); } }, 'Listen'); a.onplay = () => put(b, 'Pause'); a.onpause = () => put(b, 'Listen');
      put(bar, h('i', { class: 'wavy', 'aria-hidden': 'true' }), h('span', {}, c.name || 'Something is playing'), b, stop, a); put(stage, bar, !on && c.say && c.say !== (c.name + ' is playing.') ? h('p', { class: 'soft small' }, c.say) : null); if (on) a.play().catch(() => 0); return; }
    const v = h('video', { playsinline: true, preload: 'auto', onerror: () => next() }); v.muted = !on; playing = v; let n = -1; const list = c.kind === 'film' ? c.reel || [] : null, told = h('p', { class: 'told' });
    const next = () => { n++; if (!list) { if (n) return put(stage); v.src = src(); } else { if (n >= list.length) return put(stage, h('p', { class: 'told end' }, c.told?.at(-1) || 'The end.')); v.src = src(n); put(told, c.told?.[n] || ''); } v.play().catch(() => 0); };
    v.onended = next; put(stage, h('figure', { class: 'screen' }, v, told), h('p', { class: 'bar' }, h('button', { class: 'btn', type: 'button', onclick: () => { v.muted = !v.muted; } }, 'Sound'), h('button', { class: 'btn', type: 'button', onclick: () => v.requestFullscreen?.() }, 'Larger'), stop)); next();
  }

  const key = e => { if (e.key === 'Escape') { hushNow(); put(stage); } };
  addEventListener('keydown', key); ctx.leave(() => { left = true; removeEventListener('keydown', key); hushNow(); document.body.classList.remove('ontv'); });

  paint();
  if (g.log.length) { for (const l of g.log.slice(-12)) log.append(written(l)); exits(g.log.at(-1).exit); requestAnimationFrame(() => top(log.lastElementChild)); }
  tell(false);
  const to = arg && d.where[arg] != null ? arg : s.game.at ? spot(s.game.at) : s.street.lit ? 'cinema' : 'street';
  show(to); requestAnimationFrame(() => walk(to, false)); if (arg === 'tv') leaveOn(s, main);
}

function hushNow() { if (playing) { playing.pause(); playing.removeAttribute('src'); playing.load?.(); playing = null; } }

function weather(s) {
  const n = new Date(s.now), t = s.town.tide;
  return [n.toLocaleDateString(undefined, { weekday: 'long' }), ' ', { night: 'night', dawn: 'morning', day: n.getHours() < 12 ? 'morning' : 'afternoon', dusk: 'evening' }[hourName(n)], t.known ? `. The drive is ${t.level}% full, and so is the sea.` : '.'].join('');
}

// The town left on the television: no controls, and nothing to do about it. It goes along the water and back.
function leaveOn(s, main) {
  const scene = main.querySelector('.scene'), calm = matchMedia('(prefers-reduced-motion: reduce)').matches; document.body.classList.add('ontv'); document.documentElement.requestFullscreen?.().catch(() => 0);
  let dir = 1, t0 = performance.now(), on = true, x = scene.scrollLeft; const end = () => { if (!on) return; on = false; document.body.classList.remove('ontv'); if (document.fullscreenElement) document.exitFullscreen(); removeEventListener('keydown', end); document.removeEventListener('fullscreenchange', fs); };
  const fs = () => { if (!document.fullscreenElement) end(); };
  const step = t => { if (!on || !scene.isConnected) return; x += dir * Math.min(60, t - t0) * .012; t0 = t; if (x <= 0 || x >= scene.scrollWidth - scene.clientWidth) dir = -dir; scene.scrollLeft = x; requestAnimationFrame(step); };
  if (!calm) requestAnimationFrame(step); setTimeout(() => { addEventListener('keydown', end); document.addEventListener('fullscreenchange', fs); scene.addEventListener('click', end, { once: true, capture: true }); }, 600);
}
