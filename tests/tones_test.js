'use strict';
// Prüft die Beschriftung der Töne (core.js, pages/settings.js, pages/overview.js): ein Ton ohne Beschriftung erscheint
// mit seinem Namen, statt den Aufbau der Seite abzubrechen: node tests/tones_test.js
const fs = require('fs');
const path = require('path');
const vm = require('vm');

let fails = 0;
const ok = (cond, msg) => { console.log((cond ? 'ok     ' : 'FEHLER ') + msg); if (!cond) fails++; };

// So viel Browser, wie das Laden der drei Dateien braucht
const ctx = { document: { documentElement: { lang: 'en' }, addEventListener() {} }, window: { addEventListener() {} }, setInterval() {} };
vm.createContext(ctx);
for (const file of ['core.js', 'pages/settings.js', 'pages/overview.js']) {
  const full = path.join(__dirname, '..', 'src', 'leuchtfeuerd', 'web', file);
  vm.runInContext(fs.readFileSync(full, 'utf8'), ctx, { filename: file });
}
const page = code => { try { return vm.runInContext(code, ctx); } catch (e) { return e.message; } };

const sounds = id => page(`soundsData = { tones: [{ id: '${id}', replaced: false }], vendor: [] }; soundsHTML()`);
ok(sounds('chime').includes('Gong (auch Briefing)'), 'Klänge: Beschriftung');
ok(sounds('hupe').includes('<span lang="de">hupe</span>'), 'Klänge: Name ohne Beschriftung');
ok(page(`annChip('chime')`).includes('<span lang="de">Gong</span>'), 'Durchsage: Beschriftung');
ok(page(`annChip('hupe')`).includes('<span lang="de">hupe</span>'), 'Durchsage: Name ohne Beschriftung');
process.exit(fails ? 1 : 0);
