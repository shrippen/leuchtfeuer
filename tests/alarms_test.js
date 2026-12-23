'use strict';
// Prüft, welches Datum ein einmaliger Wecker beim Speichern bekommt (pages/alarms.js): node tests/alarms_test.js
const fs = require('fs');
const path = require('path');
const vm = require('vm');

let fails = 0;
const ok = (got, want, msg) => { console.log((got === want ? 'ok     ' : 'FEHLER ') + msg + (got === want ? '' : `: ${got} statt ${want}`)); if (got !== want) fails++; };

const now = '2026-12-31T08:00:00+01:00';
const stored = [{ id: 'a', enabled: true, time: '07:00', onDate: '2026-12-31' }, { id: 'b', enabled: false, time: '07:00', onDate: '2026-12-01' }];
const ctx = { named: () => '', T: en => en, tt: en => en, esc: x => x, ico: () => '', PAGES: {}, S: { now }, CFG: { settings: { alarms: stored } } };
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(path.join(__dirname, '../src/leuchtfeuerd/web/pages/alarms.js'), 'utf8'), ctx);
const date = (...args) => ctx.onceDate(...args);

ok(ctx.nextDay('09:00'), '2026-12-31', 'heute noch');
ok(ctx.nextDay('08:00'), '2027-01-01', 'morgen, über den Jahreswechsel');
ok(date('', '07:00', true, ''), '2027-01-01', 'ohne Datum: der nächste Tag');
ok(date('2027-02-03', '07:00', true, ''), '2027-02-03', 'gewähltes Datum bleibt');
ok(date('2026-12-01', '07:00', true, 'b'), '2027-01-01', 'vergangener Wecker wieder eingeschaltet');
ok(date('2026-12-01', '07:00', false, 'b'), '2026-12-01', 'ausgeschaltet bleibt das Datum');
ok(date('2026-12-31', '07:00', true, 'a'), '2026-12-31', 'schlummernder Wecker bekommt keinen zweiten Tag');

// Was nur einmal galt, darf den neuen Termin nicht verhindern.
const page = vm.runInContext('({ keepOnce, skipBtn, movedBtn })', ctx);
const once = (a, onDate, enabled = true) => JSON.stringify(page.keepOnce(a, onDate, enabled));
const early = { from: '09:00', to: '2026-12-31T07:30:00+01:00' }, late = { from: '09:00', to: '2026-12-31T09:30:00+01:00' };
ok(once({ skipDate: '2027-01-01' }, '2027-01-01'), '{"skipDate":""}', 'ausgesetzter Wecker auf „Einmal“ gestellt klingelt');
ok(once({ skipDate: '2027-01-01', onDate: '2027-01-01' }, '2027-01-01'), '{"skipDate":"2027-01-01"}', 'ausgesetzter einmaliger Wecker bleibt es');
ok(once({ skipDate: '2027-01-01' }, ''), '{"skipDate":"2027-01-01"}', 'nach Wochentagen bleibt „aussetzen“');
ok(once({ onDate: '2026-12-31', enabled: false, move: early }, '2026-12-31'), '{"skipDate":""}', 'wieder eingeschaltet: vergangene Verschiebung entfällt');
ok(once({ onDate: '2026-12-31', enabled: false, move: late }, '2026-12-31'), JSON.stringify({ skipDate: '', move: late }), 'kommende Verschiebung bleibt');
ok(once({ enabled: true, move: early }, '2026-12-31'), '{"skipDate":""}', 'heute schon früher geklingelt, dann „Einmal“ heute: vergangene Verschiebung entfällt');
const tomorrow = { day: '2027-01-01', from: '09:00', to: '2027-01-01T09:30:00+01:00', prev: { day: '2026-12-31', ...early } };
ok(once({ enabled: true, move: tomorrow }, '2026-12-31'), '{"skipDate":""}', 'heute früher geklingelt, morgen verschoben, dann „Einmal“ heute: beide Verschiebungen entfallen');
ok(page.skipBtn({ id: 'a', enabled: true, onDate: '2027-01-01', skipDate: '2027-01-01' }).includes('data-askip'), true, 'ausgesetzter einmaliger Wecker zeigt es');
ok(page.skipBtn({ id: 'a', enabled: false, skipDate: '' }), '', 'ausgeschaltet: nichts auszusetzen');
// Nach einem Wechsel der Zeitzone trägt „move“ noch den alten Versatz; die Weckzeit vom Dienst gilt schon in der neuen
const core = fs.readFileSync(path.join(__dirname, '../src/leuchtfeuerd/web/core.js'), 'utf8');
vm.runInContext(/^const isMoved = .*$/m.exec(core)[0], ctx);
Object.assign(ctx, { ringTime: a => ctx.S.alarmTimes[a.id], fmtTime: iso => iso.slice(8, 16), S: { now, alarmTimes: { a: '2026-12-31T03:30:00-05:00' } } });
const button = a => /\d+T\d\d:\d\d/.exec(page.movedBtn({ id: 'a', time: '09:00', enabled: true, move: late, ...a }))[0];
ok(button({}), '31T03:30', 'verschoben: der Knopf nennt die Zeit am Lautsprecher');
ctx.S.alarmTimes.a = '2027-01-01T09:00:00+01:00';
ok(button({ skipDate: '2026-12-31' }), '31T09:30', 'verschoben und ausgesetzt: der Knopf nennt weiter den verschobenen Termin');
ctx.S = { now };
// Aussetzen und Verschieben gelten sofort; der Entwurf bleibt, auch das, was noch nicht gespeichert ist
ctx.draft = { alarms: [{ id: 'b', name: 'neu', skipDate: '' }, { id: '', name: 'Wecker' }] };
ctx.CFG.settings.alarms = [{ id: 'a' }, { id: 'b', name: 'alt', skipDate: '2027-01-01', move: late }];
vm.runInContext("typeof takeOnce === 'function' && takeOnce()", ctx);
ok(JSON.stringify(ctx.draft.alarms), JSON.stringify([{ id: 'b', name: 'neu', skipDate: '2027-01-01', move: late }, { id: '', name: 'Wecker' }]), 'Gelöschtes kommt nicht zurück, Name bleibt, ausgesetzt ist übernommen');
process.exit(fails ? 1 : 0);
