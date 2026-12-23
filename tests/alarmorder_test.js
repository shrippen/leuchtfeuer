'use strict';
// Prüft, dass Speichern jedem Wecker seine eigene Uhrzeit lässt (pages/alarms.js): node tests/alarmorder_test.js
// Bei zwei Spalten stehen die Karten in anderer Reihenfolge im Dokument als in der Liste (layoutGrids in app.js).
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const alarms = [{ id: 'a', time: '05:45', days: [1] }, { id: 'b', time: '07:30', days: [3] }, { id: 'c', time: '09:00', days: [6] }];
const card = i => ({ dataset: { ai: String(i) }, time: { value: alarms[i].time }, days: alarms[i].days.map(d => ({ dataset: { d: String(d) } })) });
const cards = [0, 2, 1].map(card);
const ctx = {
  PAGES: {}, draft: { alarms }, swVal: () => true, segVal: () => 'days',
  $: (sel, el) => el ? el.time : { value: '' },
  $$: (sel, el) => el ? el.days : cards.slice(),
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(path.join(__dirname, '../src/leuchtfeuerd/web/pages/alarms.js'), 'utf8'), ctx);

const short = list => list.map(a => `${a.id} ${a.time} ${a.days}`).join(', ');
const got = short(ctx.collectAlarms()), want = short(alarms), ok = got === want;
console.log((ok ? 'ok     ' : 'FEHLER ') + 'Uhrzeit und Tage bleiben beim Wecker' + (ok ? '' : `: ${got} statt ${want}`));
process.exit(ok ? 0 : 1);
