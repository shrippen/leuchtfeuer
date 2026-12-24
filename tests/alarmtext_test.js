'use strict';
// Prüft, was über einen Wecker und Timer in Worten steht (alarmtext.js) und was nach dem Speichern gemeldet wird:
// node tests/alarmtext_test.js
const fs = require('fs');
const path = require('path');
const vm = require('vm');

process.env.TZ = 'America/New_York'; // der Browser steht anderswo als der Lautsprecher
let fails = 0;
const ok = (got, want, msg) => { console.log((got === want ? 'ok     ' : 'FEHLER ') + msg + (got === want ? '' : `: ${got} statt ${want}`)); if (got !== want) fails++; };

const web = f => fs.readFileSync(path.join(__dirname, '../src/leuchtfeuerd/web', f), 'utf8');
const ctx = {
  navigator: { language: 'en-US' }, T: (en, de) => de, tt: (en, de) => de, esc: x => x, ico: () => '', named: () => '', PAGES: {}, dirtySavers: new Set(),
  S: { now: '2026-09-16T21:00:00+02:00', alarmTimes: {} }, CFG: { settings: { alarms: [] } }, draft: {}, loadCfg: async () => {}, refresh: async () => {}, api: async () => {},
};
vm.createContext(ctx);
const core = web('core.js'), clock = core.includes('const wall =') ? core.slice(core.indexOf('const wall ='), core.indexOf('const fmtTime')) : '';
vm.runInContext(clock + web('alarmtext.js') + web('pages/alarms.js'), ctx);
const alarm = (id, at, more = {}) => { ctx.S.alarmTimes[id] = at; return { id, enabled: true, name: 'Früh', time: '06:00', skipDate: '', ...more }; };
const said = (a, lang) => ctx.ringText(a, lang).replace(/ /g, ' ');

ok(said(alarm('a', '2026-09-16T23:00:00+02:00'), 'de'), 'Klingelt heute um 23:00.', 'heute');
ok(said(alarm('a', '2026-09-17T06:00:00+02:00'), 'de'), 'Klingelt morgen um 06:00.', 'morgen');
ok(said(alarm('a', '2026-09-17T06:00:00+02:00'), 'en'), 'Rings tomorrow at 06:00 AM.', 'Englisch mit AM und PM, wie der Browser');
ok(said(alarm('a', '2026-09-18T06:00:00+02:00'), 'de'), 'Klingelt Freitag um 06:00.', 'in dieser Woche: der Wochentag');
ok(said(alarm('a', '2026-09-23T06:00:00+02:00'), 'de'), 'Klingelt Mittwoch, 23. September um 06:00.', 'ab einer Woche mit Datum');
ok(said(alarm('a', '2026-10-25T06:00:00+01:00'), 'en'), 'Rings on Sunday, October 25 at 06:00 AM.', 'nach der Zeitumstellung');
ok(said(alarm('a', '2026-09-18T06:00:00+02:00', { skipDate: '2026-09-17' }), 'de'), 'Fällt Donnerstag, 17. September, aus. Klingelt wieder Freitag um 06:00.', 'ausgesetzt');
ok(said(alarm('a', '2026-09-17T06:00:00+02:00', { skipDate: '2026-09-10' }), 'de'), 'Klingelt morgen um 06:00.', 'altes Aussetzen zählt nicht');
ok(said({ id: 'b', enabled: false, skipDate: '2026-09-17' }, 'de'), '', 'ausgeschaltet: nichts');

ok(ctx.timerName({ name: '8:00', total: 480 }), 'Timer 8 min', 'Timer ohne Namen');
ok(ctx.timerName({ name: '90:00', total: 5400 }), 'Timer 90 min', 'langer Timer ohne Namen');
ok(ctx.timerName({ name: '1:30', total: 90 }), 'Timer 1:30 min', 'mit Sekunden');
ok(ctx.timerName({ name: 'Nudeln', total: 480 }), 'Nudeln', 'eigener Name bleibt');

// nach dem Speichern: der Wecker, der gerade geändert wurde
async function saved(before, after) {
  ctx.CFG.settings.alarms = before;
  ctx.loadCfg = async () => { ctx.CFG.settings.alarms = after; };
  const said = await ctx.saveAlarms();
  return (said ? said() : '').replace(/ /g, ' ');
}
(async () => {
  const early = alarm('x', '2026-09-17T05:45:00+02:00'), late = alarm('y', '2026-09-17T06:00:00+02:00');
  ok(await saved([early], [early, late]), 'Gespeichert. Klingelt morgen um 06:00. Vorher klingelt schon „Früh“ um 05:45.', 'neuer Wecker: seine Zeit zuerst, dann der frühere');
  ok(await saved([early], [early, { ...late, enabled: false }]), '', 'ausgeschalteter Wecker: nur „Gespeichert“');
  ok(await saved([], [early, late]), '', 'zwei auf einmal: nur „Gespeichert“');
  // „Anstieg, Schlummern …“ bleibt offen, wenn der neue Wecker beim Speichern seine Kennung bekommt
  vm.runInContext("moreOpen.add('neu1'); draft.alarms = [{ id: 'x' }, { id: '' }]", ctx);
  await saved([early], [early, late]);
  ok(vm.runInContext("moreOpen.has('y')", ctx), true, 'Aufgeklapptes bleibt nach dem Speichern offen');
  process.exit(fails ? 1 : 0);
})();
