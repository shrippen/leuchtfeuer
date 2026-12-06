'use strict';
// Prüft die DNS-Felder der Oberfläche (src/leuchtfeuerd/web/dnsfields.js) mit der echten JSON-Ausgabe des Dienstes
// (dnsProviders in https.go, wie GET /api/settings sie sendet): node tests/dnsfields_test.js
const fs = require('fs');
const os = require('os');
const path = require('path');
const { execFileSync } = require('child_process');
const F = require('../src/leuchtfeuerd/web/dnsfields.js');

let fails = 0;
const ok = (cond, msg) => { console.log((cond ? 'ok     ' : 'FEHLER ') + msg); if (!cond) fails++; };

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'dnsfields-'));
const out = path.join(dir, 'providers.json');
execFileSync('go', ['test', '-count=1', '-run', 'TestDNSProvidersDump', '.'], {
  cwd: path.join(__dirname, '..', 'src', 'leuchtfeuerd'), env: { ...process.env, DNS_JSON_OUT: out }, stdio: 'pipe',
});
const list = JSON.parse(fs.readFileSync(out, 'utf8'));
fs.rmSync(dir, { recursive: true });

ok(list.length >= 8 && list.every(d => d.id && d.name), `${list.length} Anbieter aus dem Dienst`);
ok(list.every(d => Array.isArray(d.fields)), 'fields ist immer eine Liste (auch ohne Zusatzfelder)');
ok(list.every(d => d.fields.every(f => F.LABELS[f.id])), 'jedes Feld hat eine Beschriftung');

const ui = { T: (en) => en, tt: (en) => en, fld: (id, en, de, val) => `<input id="${id}" value="${val}">` };
const ids = [...F.fieldIds(list, false), ...F.fieldIds(list, true)];
for (const d of list) {
  // Anbieter wählen: genau seine Felder sind sichtbar, bei allen anderen ist "hidden" gesetzt
  const html = F.render(ui, list, { dns: d.id }, false) + F.render(ui, list, { dns: d.id }, true);
  const visible = [...html.matchAll(/<div class="(?:field|stack) (hidden)?" data-dnsf="(\w+)"/g)].filter(m => !m[1]).map(m => m[2]).sort();
  const want = d.fields.map(f => f.id).sort();
  ok(JSON.stringify(visible) === JSON.stringify(want), `${d.id}: sichtbar ${JSON.stringify(visible)}`);

  // Speichern: jedes Feld kommt mit seinem Wert an; offene getrimmt, geheime unverändert
  const vals = F.values(list, () => ' x ');
  ok(ids.every(i => vals[i] === (F.fieldIds(list, true).includes(i) ? ' x ' : 'x')), `${d.id}: Werte`);
}
ok(F.fieldsOf(list, '').length === 0 && F.fieldsOf(null, 'x').length === 0, 'kein Anbieter, keine Liste: leer');
ok(F.fieldsOf([{ id: 'a', fields: null }], 'a').length === 0 && F.fieldIds([{ id: 'a', fields: null }], false).length === 0, 'fields null: kein Absturz');

if (fails) { console.log('Es gibt Fehler.'); process.exit(1); }
console.log('alles ok');
