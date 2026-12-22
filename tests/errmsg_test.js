'use strict';
// Prüft die Sprachwahl der Meldungen (errMsg, friendly in src/leuchtfeuerd/web/core.js): node tests/errmsg_test.js
const fs = require('fs');
const path = require('path');
const vm = require('vm');

let fails = 0;
const ok = (cond, msg) => { console.log((cond ? 'ok     ' : 'FEHLER ') + msg); if (!cond) fails++; };

// core.js braucht einen Browser: nur die Zeilen von tt und von errMsg bis friendly ausführen
const src = fs.readFileSync(path.join(__dirname, '..', 'src', 'leuchtfeuerd', 'web', 'core.js'), 'utf8');
const code = src.match(/^const tt = .*$/m)[0] + '\n' + src.match(/^const errMsg = [\s\S]*?^const friendly = .*$/m)[0];
const ctx = { document: { documentElement: { lang: 'en' } } };
vm.createContext(ctx);
vm.runInContext(code + '\nthis.errMsg = errMsg; this.friendly = friendly; this.HINTS = ERRHINTS.length;', ctx);

const BOTH = 'Dauer 1 s bis 24 h / duration 1 s to 24 h';
// Je Hinweis eine Meldung des Dienstes, deren Teile sich unterscheiden
const HINTED = [
  'Antwort 401 Unauthorized (Schlüssel falsch) / response 401 Unauthorized (wrong key)',
  'Home Assistant /api/template: 403 Forbidden',
  'nicht erreichbar: lookup x: no such host / not reachable: lookup x: no such host',
  'nicht erreichbar: connection refused / not reachable: connection refused',
  'nicht erreichbar: i/o timeout / not reachable: i/o timeout',
  'Zertifikat hat sich geändert / certificate has changed',
  'Failed to fetch',
  'Mikrofon x: device or resource busy / microphone x: device or resource busy',
];
ok(HINTED.length === ctx.HINTS, 'je Hinweis ein Beispiel');

for (const [lang, i] of [['de', 0], ['en', 1]]) {
  ctx.document.documentElement.lang = lang;
  ok(ctx.errMsg(BOTH) === BOTH.split(' / ')[i], `${lang}: Teil der Sprache`);
  ok(ctx.errMsg(ctx.errMsg(BOTH)) === ctx.errMsg(BOTH), `${lang}: zweimal gewählt wie einmal`);
  ok(ctx.errMsg('unexpected EOF') === 'unexpected EOF', `${lang}: Text ohne Trenner bleibt`);
  ok(ctx.errMsg('a / b / c') === 'a / b / c', `${lang}: mehrere Trenner bleiben`);
  ok(ctx.errMsg(undefined) === '' && ctx.errMsg('') === '', `${lang}: leer`);
  for (const msg of HINTED) {
    const out = ctx.friendly(msg);
    ok(out !== ctx.errMsg(msg) && out.endsWith(`(${ctx.errMsg(msg)})`), `${lang}: Hinweis für ${ctx.errMsg(msg)}`);
  }
}
process.exit(fails ? 1 : 0);
