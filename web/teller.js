// Somebody may lend the town a voice: a model of their own choosing, with their own key.
import { h, put, api, sheet, busy, say, oops } from './lib.js';

export async function storyteller(ctx, again) {
  const t = (await api('game')).ai, s = sheet('Who tells the story');
  s.d.addEventListener('close', again);
  if (!t.allowed) return put(s.body, h('p', {}, ctx.demo ? 'In the demo the town tells its own story.' : 'The owner has switched this off for this copy of Outtakarr. The town tells its own story, all of it.'));
  let co = t.companies.find(c => c.id === t.company);
  const draw = () => {
    const key = h('input', { type: 'password', autocomplete: 'off', spellcheck: 'false', placeholder: t.key ? 'A key is saved. Type another to replace it' : 'Your key', 'aria-label': 'Your key' }), url = h('input', { type: 'url', value: t.url || 'http://127.0.0.1:11434/v1', 'aria-label': 'Address of the model' });
    const models = h('datalist', { id: 'models' }), model = h('input', { type: 'text', list: 'models', value: t.model || '', placeholder: 'Which model', 'aria-label': 'Which model' });
    const keep = async x => { Object.assign(t, await api('teller', { Company: co.id, URL: co.local ? url.value : '', Key: key.value, Model: model.value, ...x })); key.value = ''; };
    const find = h('button', { class: 'btn', onclick: busy(null, async () => { await keep({}); const ms = await api('teller/models', {}); put(models, ms.map(m => h('option', { value: m }))); if (!model.value && ms.length) model.value = ms[0]; say(ms.length ? `It works. ${ms.length} models to choose from.` : 'It answered, and named no models.'); draw2(); }) }, 'Check it');
    const draw2 = () => 0;
    put(s.body, h('p', {}, 'The whole game works without this. A model tells the parts nobody has written: whatever you try that the town has no words for, and more town where there was none.'),
      h('fieldset', { class: 'who' }, h('legend', {}, 'Where does it come from?'), t.companies.filter(c => !c.local || ctx.level >= 3).map(c => h('label', {}, h('input', { type: 'radio', name: 'co', checked: c === co, onchange: () => { co = c; t.model = c.id === t.company ? t.model : ''; draw(); } }), ' ', c.name))),
      co ? [co.local ? h('p', {}, h('label', {}, 'Address ', url)) : null, h('p', {}, key, ' ', co.keys ? h('a', { href: co.keys, target: '_blank', rel: 'noreferrer' }, 'Where to get one') : null), h('p', { class: 'bar' }, model, models, find),
        h('div', { class: 'notice' }, h('p', {}, h('b', {}, co.local ? 'What it is told. ' : `What ${co.name.replace(/ \(.*/, '')} is sent. `), 'With each line you type: that line, the last few turns of your game, and the names of up to a few dozen things from your shelves, with their year, how far you got with them and a sentence about some of them. Not your files, not your notes about evenings, not what anybody else here watches.', co.local ? ' It goes to the address above and nowhere else.' : ` It leaves this machine, and ${co.name.replace(/ \(.*/, '')} may charge you for it.`)),
        h('p', { class: 'soft small' }, 'It can only tell. It cannot see or touch a file or a setting. Your key is locked away on this machine and is never shown again.'),
        h('p', { class: 'bar' }, h('button', { class: 'btn main', onclick: busy(null, async () => { await keep({ On: !t.on }); say(t.on ? 'It has a voice now.' : 'The town tells its own story again.'); draw(); }) }, t.on ? 'Turn it off' : 'Let it tell'), t.key ? h('button', { class: 'btn', onclick: busy(null, async () => { await api('teller', { Forget: true }); Object.assign(t, { key: false, on: false, company: '', model: '' }); co = null; say('Forgotten.'); draw(); }) }, 'Forget my key') : null)] : null);
  };
  draw();
}
