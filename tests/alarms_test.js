'use strict';
// Prüft, welches Datum ein einmaliger Wecker beim Speichern bekommt (pages/alarms.js): node tests/alarms_test.js
const fs = require('fs');
const path = require('path');
const vm = require('vm');

let fails = 0;
const ok = (got, want, msg) => { console.log((got === want ? 'ok     ' : 'FEHLER ') + msg + (got === want ? '' : `: ${got} statt ${want}`)); if (got !== want) fails++; };

const now = '2026-12-31T08:00:00+01:00';
const stored = [{ id: 'a', enabled: true, time: '07:00', onDate: '2026-12-31' }, { id: 'b', enabled: false, time: '07:00', onDate: '2026-12-01' }];
const ctx = { PAGES: {}, S: { now }, CFG: { settings: { alarms: stored } } };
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
process.exit(fails ? 1 : 0);
