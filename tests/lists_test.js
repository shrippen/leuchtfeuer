'use strict';
// Prüft Löschen, Rückgängig und Verschieben in den bearbeitbaren Listen (web/lists.js): node tests/lists_test.js
const fs = require('fs');
const path = require('path');
const vm = require('vm');

let fails = 0;
const ok = (got, want, msg) => { console.log((got === want ? 'ok     ' : 'FEHLER ') + msg + (got === want ? '' : `: ${got} statt ${want}`)); if (got !== want) fails++; };

// Eine gezeichnete Liste: je Eintrag die Zeile und zwei Pfeile; der Fokus ist der Name dessen, was ihn bekam
let focus = '', undo = null, typed = null;
const ctx = {
  draft: { list: [] }, dirtySavers: new Set(), dirty: false, edits: 0,
  tt: en => en, toast: (_msg, _kind, action) => { undo = action.fn; },
  markDirtyIds: ids => { ids.forEach(id => ctx.dirtySavers.add(id)); ctx.dirty = true; ctx.edits++; },
  render: () => { focus = 'verloren'; },
  $$: () => [],
  $: css => {
    if (css === '#page-title') return { focus: () => { focus = 'Überschrift'; } };
    const n = +/="(\d+)"/.exec(css)[1], arrow = /data-d="(-?1)"/.exec(css);
    if (n >= ctx.draft.list.length) return null;
    const name = ctx.draft.list[n].name;
    const end = arrow && (arrow[1] === '-1' ? n === 0 : n === ctx.draft.list.length - 1);
    return { disabled: !!end, focus: () => { focus = arrow ? `Pfeil ${name}` : `Eintrag ${name}`; } };
  },
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(path.join(__dirname, '../src/leuchtfeuerd/web/lists.js'), 'utf8'), ctx);

const list = {
  get: () => ctx.draft.list, box: '#l', entry: 'data-i', saver: 'save',
  // wie auf den Seiten: legt bei jedem Aufruf eine neue Liste an, mit dem, was in den Feldern steht
  keep: () => { ctx.draft.list = ctx.draft.list.map((e, i) => ({ ...e, ...(typed && typed.i === i ? { name: typed.name } : {}) })); typed = null; },
};
const start = names => { ctx.draft.list = names.map(name => ({ name })); ctx.dirtySavers.clear(); ctx.dirty = false; undo = null; };
const names = () => ctx.draft.list.map(e => e.name).join(' ');
const unsaved = () => ctx.dirtySavers.has('save');

start(['A', 'B', 'C']);
ctx.removeEntry(list, 1, 'x');
ok(names(), 'A C', 'gelöscht');
ok(focus, 'Eintrag C', 'Fokus auf dem Nachbarn, nicht auf dessen Knopf');
ok(unsaved(), true, 'Löschen ist zu speichern');
undo();
ok(names(), 'A B C', 'Rückgängig legt den Eintrag zurück');
ok(focus, 'Eintrag B', 'Fokus auf dem zurückgeholten Eintrag');
ok(unsaved() || ctx.dirty, false, 'nach dem Rückgängig ist nichts mehr zu speichern');

ctx.removeEntry(list, 2, 'x');
ok(focus, 'Eintrag B', 'letzter gelöscht: Fokus auf dem neuen letzten');
start(['A']);
ctx.removeEntry(list, 0, 'x');
ok(focus, 'Überschrift', 'Liste leer: Fokus auf der Überschrift');

start(['A', 'B', 'C']);
ctx.removeEntry(list, 0, 'x');
typed = { i: 1, name: 'C2' };
ctx.markDirtyIds(['save']); // meldet jedes Feld beim Tippen
undo();
ok(names(), 'A B C2', 'danach Eingetipptes bleibt beim Rückgängig');
ok(unsaved(), true, 'und ist weiter zu speichern');

start(['A', 'B']);
ctx.removeEntry(list, 0, 'x');
ctx.markDirtyIds(['save']); // ein Feld außerhalb der Liste mit demselben Speichern-Knopf (Briefing: Sprache)
undo();
ok(unsaved(), true, 'Geändertes neben der Liste bleibt zu speichern');

start(['A', 'B']);
ctx.markDirtyIds(['save']); // vorher schon etwas geändert
ctx.removeEntry(list, 0, 'x');
undo();
ok(unsaved(), true, 'frühere Änderung bleibt zu speichern');

start(['A', 'B']);
ctx.removeEntry(list, 0, 'x');
ctx.dirtySavers.clear(); ctx.dirty = false; // inzwischen gespeichert
undo();
ok(unsaved(), true, 'Löschen schon gespeichert: das Rückgängig ist zu speichern');

start(['A', 'B', 'C']);
ctx.moveEntry(list, 0, 1, 'data-mv');
ok(names() + ', ' + focus, 'B A C, Pfeil A', 'verschoben: der Fokus geht mit');
ctx.moveEntry(list, 1, 1, 'data-mv');
ok(names() + ', ' + focus, 'B C A, Eintrag A', 'unten angekommen: der Eintrag, nie der andere Pfeil');
ok(unsaved(), true, 'Verschieben ist zu speichern');
ctx.moveEntry(list, 2, 1, 'data-mv');
ok(names(), 'B C A', 'nicht über das Ende hinaus');
// Aussetzen lädt die Einstellungen neu (dirty = false); der Entwurf ist trotzdem noch nicht gespeichert
const web = f => fs.readFileSync(path.join(__dirname, '../src/leuchtfeuerd/web', f), 'utf8');
const part = (f, from, to) => { const s = web(f), i = s.indexOf(from); return s.slice(i, s.indexOf(to, i) + to.length); };
const page = { SAVERS: [{ id: 'save' }], dirtySavers: new Set(['save']), dirty: false, route: 'alarms', cfgSig: 'alt', cfgSigOf: () => 'neu', inFormFocus: () => false, api: async () => ({}), render: () => {}, CHANGED: {}, CFG: {}, draft: { alarms: ['Entwurf'] } };
vm.createContext(page);
vm.runInContext(part('core.js', 'const unsaved =', ';\n') + (web('core.js').includes('const hasDraft') ? part('core.js', 'const hasDraft =', ';\n') : '') + part('app.js', 'async function pollCfg', '\n}\n'), page);

// Knöpfe, die vor dem Abspielen speichern: danach ist nichts mehr ungespeichert, sonst hielte „Rückgängig“ das Löschen für ungespeichert
let said = ''; // Meldung nach dem Abspielen; der Entwurf kann dann schon weg sein (Seite gewechselt)
async function playSaves(file, from, button, draft) {
  const els = {}, el = css => els[css] = els[css] || { classList: { add() {}, remove() {}, toggle() {} }, dataset: { play: 0 }, addEventListener() {} };
  const sent = [];
  const c = { SAVERS: [], dirtySavers: new Set(['r-save', 'bi-save']), dirty: true, edits: 0, draft, CFG: { settings: { radio: [] } }, T: en => en, tt: en => en,
    $: el, $$: css => css === '[data-play]' ? [el(css)] : [], act: async (fn, okMsg) => { await fn(); const d = c.draft; c.draft = {}; said = typeof okMsg === 'function' ? okMsg() : okMsg; c.draft = d; }, startsText: n => 'Startet: ' + n, keep: () => draft.briefing, refresh: async () => {}, render: () => {}, showSavebar: () => {}, toast: () => {},
    loadCfg: async () => { c.dirty = false; c.CFG = { settings: { radio: ['neu'], briefing: ['neu'] } }; }, api: async (url, method) => { sent.push(`${method || 'GET'} ${url}`); return []; }, list: {}, moveEntry: () => {} };
  vm.createContext(c);
  vm.runInContext(part('core.js', 'function saver(', '\n}\n') + (web('core.js').includes('async function saveCard') ? part('core.js', 'async function saveCard', '\n}\n') : ''), c);
  for (const [a, b] of from) { vm.runInContext(part(file, a, b), c); }
  await els[button].onclick();
  await new Promise(r => setTimeout(r, 0));
  return [sent.join(', '), [...c.dirtySavers].join(' '), JSON.stringify(draft)].join(' | ');
}
const BRIEFING = [['const savedBriefing =', ';\n'], ['  const save = async', ';\n'], ["  saver('bi-save'", ';\n'], ["  $('#bi-play').onclick", ';\n'], ["  $('#bi-prev').onclick", '\n  };\n']];
const RADIO = [['const savedRadio =', ';\n'], ["  $$('[data-play]')", 'startsText(name)); });\n'], ["  saver('r-save'", ';\n']];
(async () => {
  ok(await playSaves('pages/radio.js', RADIO, '[data-play]', { radio: [{ name: 'A', url: 'a' }] }), 'PUT /api/settings/radio, POST /api/radio/play | bi-save | {"radio":["neu"]}', 'Sender abspielen speichert und räumt die Leiste');
  ok(said, 'Startet: A', 'Abspielen meldet den Sender, auch nach einem Seitenwechsel');
  ok(await playSaves('pages/briefing.js', BRIEFING, '#bi-play', { briefing: {} }), 'PUT /api/settings/briefing, POST /api/briefing/start | r-save | {"briefing":["neu"]}', 'Briefing abspielen ebenso');
  ok(await playSaves('pages/briefing.js', BRIEFING, '#bi-prev', { briefing: {} }), 'PUT /api/settings/briefing, GET /api/briefing/preview | r-save | {"briefing":["neu"]}', 'Vorschau ebenso');
  await vm.runInContext('pollCfg()', page);
  ok(JSON.stringify(page.draft), '{"alarms":["Entwurf"]}', 'Änderung von außen: Ungespeichertes bleibt');
  process.exit(fails ? 1 : 0);
})();
