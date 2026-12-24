// A trail: how somebody put you onto something, and everything it led to. It is laid by hand, one thing at a time. The
// app may say "perhaps this one too", and no is no.
import { h, put, api, busy, say, oops, day, cover } from './lib.js';
import { workCover } from './within.js';
import { openTitle } from './title.js';

const zone = () => encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC');
const looks = { cassette: 'a cassette', record: 'a record', tape: 'a tape', book: 'a book', ticket: 'a ticket', letter: 'a letter', radio: 'the radio', television: 'the television', lamp: 'something else' };
const marks = { cassette: 'M2 6h20v13H2zM7 12a1.800 1.800 0 1 0 .1 0M17 12a1.800 1.800 0 1 0 .1 0M8 19l1-3h6l1 3', record: 'M12 2a10 10 0 1 0 .1 0M12 9a3 3 0 1 0 .1 0', tape: 'M2 6h20v12H2zM6 9h12v5H6z', book: 'M4 3h7q1 0 1 2q0-2 1-2h7v16h-7q-1 0-1 1.500q0-1.500-1-1.500H4zM12 5v15', ticket: 'M2 7h20v3a2 2 0 0 0 0 4v3H2v-3a2 2 0 0 0 0-4zM15 7v10', letter: 'M2 5h20v14H2zM2 5l10 8 10-8', radio: 'M2 8h20v12H2zM5 8l11-6M8 14a3 3 0 1 0 .1 0M14 12h5M14 16h5', television: 'M2 5h20v13H2zM8 21h8M7 1l5 4 5-4', lamp: 'M8 3h8l3 9H5zM12 12v7M8 20h8' };
const mark = k => { const s = h('span', { class: 'markof', 'aria-hidden': 'true' }); s.innerHTML = `<svg viewBox="0 0 24 24"><path d="${marks[k] || marks.lamp}"/></svg>`; return s; };

export async function trail(main, ctx, id) {
  const all = (await api('street?zone=' + zone())).street; let t = (all.trails || []).find(x => x.id === id) || { who: '', name: '', steps: [], end: '', said: '' };
  if (!all.lit) return put(main, h('div', { class: 'empty' }, h('h1', {}, 'Nobody has lit your street yet'), h('p', {}, 'A trail goes through your own evenings, so the town has to know which are yours first.'), h('p', { class: 'bar' }, h('a', { class: 'btn main', href: '#/town/street' }, 'Light the first window'))));
  let edit = !t.id;
  const save = async () => { const n = await api('trail', { id: t.id || '', who: t.who, name: t.name, steps: t.steps, end: t.end, said: t.said }); const fresh = !t.id; t = n; if (fresh) history.replaceState(null, '', '#/trail/' + t.id); };
  const keep = async then => { try { await save(); then?.(); } catch (e) { oops(e); } };
  const whose = () => t.who ? t.who + "'s trail" : t.name || 'A trail';

  function draw() {
    if (!t.steps.length) return begin();
    document.title = whose() + ' | Outtakarr';
    const list = h('ol', { class: 'steps' }, t.steps.map((s, i) => step(s, i)));
    const end = h('textarea', { rows: 2, maxlength: 580, placeholder: 'And now?', 'aria-label': 'The last words', onchange: () => { t.end = end.value; keep(); } }); end.value = t.end || '';
    const said = h('textarea', { rows: 2, maxlength: 1900, placeholder: 'If they ever write back, you could keep it here', 'aria-label': 'What they said', onchange: () => { t.said = said.value; keep(); } }); said.value = t.said || '';
    const more = h('div');
    put(main, h('div', { class: 'trailpage' + (edit ? ' editing' : '') }, h('p', {}, h('a', { href: '#/town/street' }, 'Back to the street')), h('header', {}, h('span', { class: 'lampdot', 'aria-hidden': 'true' }), h('h1', {}, whose())), list,
      edit ? [adder(), h('label', { class: 'endline' }, h('span', { class: 'soft' }, 'Where it has got to'), end)] : t.end ? h('p', { class: 'lastwords' }, t.end) : null,
      !edit && t.said ? h('blockquote', { class: 'hand' }, t.said, t.who ? h('footer', { class: 'soft small' }, t.who) : null) : null, edit ? h('label', { class: 'endline' }, h('span', { class: 'soft' }, `From ${t.who || 'them'}`), said) : null, more,
      h('p', { class: 'bar' }, h('button', { class: 'btn', onclick: () => { edit = !edit; draw(); } }, edit ? 'Done' : 'Add to it'), h('button', { class: 'btn' + (edit ? '' : ' main'), onclick: busy(null, () => picture(t, whose())) }, 'Make a picture of it'), h('button', { class: 'btn', onclick: ev => perhaps(more, ev.currentTarget) }, 'What else belongs here?'), edit && t.id ? h('button', { class: 'link', onclick: async () => { if (!confirm('Take this trail up? What you wrote on it goes with it.')) return; await api('trail', { id: t.id, Out: true }).catch(oops); location.hash = '#/town/street'; } }, 'Take it up') : null)));
  }

  function step(s, i) {
    const note = h('input', { type: 'text', maxlength: 580, value: s.note || '', placeholder: 'What about it?', 'aria-label': `About ${s.name}`, onchange: () => { s.note = note.value; keep(); } }), at = h('input', { type: 'text', maxlength: 110, value: s.when || '', placeholder: 'When? Summer of 1987', 'aria-label': `When was ${s.name}`, onchange: () => { s.when = at.value; keep(); } });
    const move = d => { const j = i + d; if (j < 0 || j >= t.steps.length) return; [t.steps[i], t.steps[j]] = [t.steps[j], t.steps[i]]; keep(draw); };
    return h('li', { style: { '--c': s.color || null } }, s.work ? h(s.row ? 'button' : 'span', { class: 'case', type: s.row ? 'button' : null, 'aria-label': s.row ? 'Look closer at ' + s.name : null, onclick: s.row ? () => openTitle(s.row, ctx) : null }, workCover(s)) : mark(s.look), h('div', {}, h('p', { class: s.work ? 'film big' : 'big' }, s.name), edit ? [at, note, h('p', { class: 'bar' }, i ? h('button', { class: 'link small', onclick: () => move(-1) }, 'Earlier') : null, i < t.steps.length - 1 ? h('button', { class: 'link small', onclick: () => move(1) }, 'Later') : null, t.steps.length > 1 ? h('button', { class: 'link small', onclick: () => { t.steps.splice(i, 1); keep(draw); } }, 'Take it off') : null)] : [h('p', { class: 'soft small' }, s.when || (s.day ? 'Since ' + day(s.day + 'T12:00') : '')), s.note ? h('p', { class: 'hand' }, s.note) : null]));
  }

  function finder(on, hint) {
    const q = h('input', { type: 'search', placeholder: hint, 'aria-label': hint, oninput: () => { clearTimeout(q.t); q.t = setTimeout(async () => { const xs = q.value.trim().length > 1 ? await api('trail/find?q=' + encodeURIComponent(q.value)).catch(() => []) : []; put(out, h('ul', { class: 'posters' }, xs.slice(0, 6).map(x => h('li', { class: 'poster' }, h('button', { class: 'case', type: 'button', 'aria-label': x.name, onclick: () => { q.value = ''; put(out); on({ ...x, work: x.work || x.row }); } }, workCover(x)), h('div', {}, h('p', { class: 'film' }, x.name), h('p', { class: 'soft small' }, x.year || '')))))); }, 250); } }), out = h('div');
    return h('div', { class: 'finder' }, q, out);
  }
  const thing = on => { const what = h('input', { type: 'text', maxlength: 280, placeholder: 'A tape with no label', 'aria-label': 'What was it?' }), look = h('select', { 'aria-label': 'What does it look like?' }, Object.entries(looks).map(([k, v]) => h('option', { value: k }, v))); return h('div', { class: 'bar' }, what, look, h('button', { class: 'btn', type: 'button', onclick: () => what.value.trim() && on({ name: what.value.trim(), look: look.value }) }, 'Put it down')); };
  const adder = () => h('details', { class: 'adder' }, h('summary', {}, 'Then came something else'), finder(x => { t.steps.push(x); keep(draw); }, 'Something you have, or once watched'), h('p', { class: 'soft small' }, 'Or something that was never on a drive.'), thing(x => { t.steps.push(x); keep(draw); }));

  function begin() {
    const who = h('input', { type: 'text', maxlength: 76, value: t.who, placeholder: 'Nora', 'aria-label': 'Who was it?' }), rest = h('div');
    const first = x => { if (!who.value.trim()) return say('Who was it? A first name will do, or what you call them.'); t.who = who.value.trim(); t.steps = [x]; edit = true; keep(async () => { draw(); }); };
    put(main, h('div', { class: 'trailpage begin' }, h('p', {}, h('a', { href: '#/town/street' }, 'Back to the street')), h('h1', {}, 'Who put you onto this?'), h('p', { class: 'lead' }, 'Somebody did. An aunt, a friend, a person on a train.'), h('p', {}, who), h('h3', {}, 'And what was it?'), finder(first, 'Something you have, or once watched'), h('p', { class: 'soft small' }, 'It may be something that was never on a drive.'), thing(first), rest));
  }

  async function perhaps(el, b, no) {
    b.disabled = true; const xs = await api('trail/next', { ID: t.id, Many: 3, No: no || '' }).catch(oops); b.disabled = false; if (!xs) return;
    put(el, xs.length ? [h('h3', {}, 'Perhaps?'), h('ul', { class: 'posters maybe' }, xs.map(x => h('li', { class: 'poster' }, h('span', { class: 'case' }, workCover(x)), h('div', {}, h('p', { class: 'film' }, x.name), h('p', { class: 'soft small' }, x.why), h('p', { class: 'bar' }, h('button', { class: 'btn', onclick: () => { t.steps.push(x); keep(async () => { draw(); perhaps(main.querySelector('.trailpage > div:not([class])') || el, b); }); } }, 'Yes'), h('button', { class: 'btn', onclick: () => perhaps(el, b, x.work || x.row) }, 'No'))))))] : h('p', { class: 'soft' }, 'Nothing else that the town knows of. You may know better.'));
  }
  draw();
}

// The picture is finished as it is. It says whose trail it is, and it does not ask to be sent.
async function picture(t, title) {
  await Promise.all([document.fonts.load('italic 40px Newsreader'), document.fonts.load('700 40px Archivo')]);
  const W = 1080, n = Math.min(t.steps.length, 9), per = n > 6 ? 176 : 214, H = Math.max(1350, 330 + n * per + 330), c = h('canvas', { width: W, height: H }), g = c.getContext('2d');
  const sky = g.createLinearGradient(0, 0, 0, H); sky.addColorStop(0, '#171329'); sky.addColorStop(.6, '#3a2a48'); sky.addColorStop(1, '#6d4358'); g.fillStyle = sky; g.fillRect(0, 0, W, H);
  for (let i = 0; i < 90; i++) { g.fillStyle = `rgba(255,240,220,${Math.random() * .5})`; g.beginPath(); g.arc(Math.random() * W, Math.random() ** 2 * H * .6, Math.random() * 1.8, 0, 7); g.fill(); }
  const lx = 190, ly = 250; const glow = g.createRadialGradient(lx, ly, 0, lx, ly, 520); glow.addColorStop(0, 'rgba(255,206,128,.55)'); glow.addColorStop(1, 'rgba(255,206,128,0)'); g.fillStyle = glow; g.fillRect(0, 0, W, 900);
  g.fillStyle = '#141020'; g.fillRect(lx - 5, ly + 22, 10, H); g.fillRect(lx - 34, ly + 22, 68, 7); g.fillStyle = '#FFE0A0'; g.beginPath(); g.moveTo(lx - 30, ly - 34); g.lineTo(lx + 30, ly - 34); g.lineTo(lx + 18, ly + 22); g.lineTo(lx - 18, ly + 22); g.fill();
  const wrap = (s, w) => { const out = ['']; for (const x of String(s).split(/\s+/)) { const y = out.at(-1) ? out.at(-1) + ' ' + x : x; if (g.measureText(y).width > w && out.at(-1)) out.push(x); else out[out.length - 1] = y; } return out; };
  g.fillStyle = '#FFF4E2'; g.font = '700 62px Archivo'; g.textBaseline = 'alphabetic'; wrap(title, W - 360).slice(0, 2).forEach((l, i) => g.fillText(l, 280, 170 + i * 68));
  const pic = s => new Promise(ok => { if (!s.work && !s.row) return ok(null); const i = new Image(); i.onload = () => ok(i); i.onerror = () => { if (s.work && !i.two) { i.two = 1; i.src = 'api/street/art?work=' + encodeURIComponent(s.work); } else ok(null); }; i.src = s.row ? 'api/art?row=' + encodeURIComponent(s.row) : (i.two = 1, 'api/street/art?work=' + encodeURIComponent(s.work)); });
  const ps = await Promise.all(t.steps.slice(-n).map(pic)); const y0 = 310, cw = per * .56, ch = per * .84;
  g.strokeStyle = 'rgba(255,214,150,.75)'; g.lineWidth = 3; g.beginPath(); g.moveTo(lx, ly + 24); t.steps.slice(-n).forEach((s, i) => { const x = 300 + (i % 2 ? 44 : 0), y = y0 + i * per; g.quadraticCurveTo(x - 90, y - 10, x + cw / 2, y + 4); }); g.stroke();
  t.steps.slice(-n).forEach((s, i) => { const x = 300 + (i % 2 ? 44 : 0), y = y0 + i * per; g.save(); g.translate(x + cw / 2, y); g.rotate(((i * 37) % 7 - 3) / 90); g.shadowColor = 'rgba(0,0,0,.5)'; g.shadowBlur = 26; g.shadowOffsetY = 12; g.fillStyle = s.color || '#8a6f96'; g.fillRect(-cw / 2, 0, cw, ch); g.shadowColor = 'transparent'; const p = ps[i]; if (p) { const k = Math.max(cw / p.width, ch / p.height); g.beginPath(); g.rect(-cw / 2, 0, cw, ch); g.clip(); g.drawImage(p, -p.width * k / 2, ch / 2 - p.height * k / 2, p.width * k, p.height * k); } else if (!s.work) { g.fillStyle = '#F3E3C8'; g.fillRect(-cw / 2, 0, cw, ch); g.translate(-cw * .36, ch * .24); g.scale(cw * .72 / 24, cw * .72 / 24); g.strokeStyle = '#3a2a48'; g.lineWidth = 1.2; g.stroke(new Path2D(marks[s.look] || marks.lamp)); } else { g.fillStyle = '#1c1626'; g.font = 'italic 500 22px Newsreader'; wrap(s.name, cw - 20).slice(0, 4).forEach((l, j) => g.fillText(l, -cw / 2 + 10, 34 + j * 24)); } g.restore();
    const tx = x + cw + 34, tw = W - tx - 60; g.fillStyle = '#FFF4E2'; g.font = (s.work ? 'italic 500 ' : '600 ') + '36px ' + (s.work ? 'Newsreader' : 'Archivo'); let yy = y + 42; for (const l of wrap(s.name, tw).slice(0, 2)) { g.fillText(l, tx, yy); yy += 40; } g.font = '500 24px Archivo'; g.fillStyle = 'rgba(255,236,210,.72)'; if (s.when) { g.fillText(s.when, tx, yy - 4); yy += 32; } if (s.note) { g.font = 'italic 400 28px Newsreader'; g.fillStyle = 'rgba(255,244,226,.92)'; for (const l of wrap(s.note, tw).slice(0, per > 200 ? 3 : 2)) { g.fillText(l, tx, yy); yy += 32; } } });
  if (t.end) { g.font = 'italic 500 46px Newsreader'; g.fillStyle = '#FFE0A0'; wrap(t.end, W - 380).slice(0, 4).forEach((l, i) => g.fillText(l, 280, y0 + n * per + 80 + i * 54)); }
  const url = c.toDataURL('image/png'), d = h('dialog', { class: 'trailpic', 'aria-label': title, onclick: e => { if (e.target === d) d.close(); }, onclose: () => d.remove() }, h('img', { src: url, alt: title + ', as a picture' }), h('p', { class: 'bar' }, h('a', { class: 'btn main', href: url, download: title.replace(/[^\p{L}\p{N} ]/gu, '') + '.png' }, 'Save it'), h('button', { class: 'btn', onclick: () => d.close() }, 'Close'))); document.body.append(d); d.showModal();
}
