'use strict';
// Sprache beim ersten Besuch (web/lang.js) und deutsche Reste in der Oberfläche: node tests/lang_test.js
const fs = require('fs');
const path = require('path');
const vm = require('vm');

let fails = 0;
const ok = (cond, msg) => { console.log((cond ? 'ok     ' : 'FEHLER ') + msg); if (!cond) fails++; };
const web = path.join(__dirname, '..', 'src', 'leuchtfeuerd', 'web');
const read = f => (fs.existsSync(path.join(web, f)) ? fs.readFileSync(path.join(web, f), 'utf8') : '');

// Kante setzt vorher 'en' bzw. die gespeicherte Wahl
function langAfter(browser, saved) {
  const ctx = {
    document: { documentElement: { lang: saved || 'en' } },
    navigator: { language: browser },
    localStorage: { getItem: () => saved },
  };
  vm.createContext(ctx);
  vm.runInContext(read('lang.js'), ctx);
  return ctx.document.documentElement.lang;
}
for (const [browser, saved, want] of [['de-DE', null, 'de'], ['de', null, 'de'], ['en-US', null, 'en'], ['fr-FR', null, 'en'], ['de-DE', 'en', 'en'], ['en-US', 'de', 'de']]) {
  ok(langAfter(browser, saved) === want, `Browser ${browser}, gewählt ${saved}: ${want}`);
}

// vor dem ersten Zeichnen: im <head>, direkt nach Kante
for (const page of ['index.html', 'login.html']) {
  ok(/kante\/shrippen\.js"><\/script>\s*<script src="lang\.js"><\/script>[\s\S]*<\/head>/.test(read(page)), `${page} lädt lang.js`);
}

// Dienstnamen zeigt die Oberfläche in ihrer Sprache
const pages = ['core.js', 'pages/overview.js', 'pages/settings.js'].map(read).join('\n');
ok(!/esc\(v\.title\b/.test(pages), 'Dienstnamen über errMsg');
// Messrauschen und Hörprobe kommen deutsch vom Dienst
ok(/x\.name !== 'measure'/.test(read('player.js')), 'Raummessung ohne deutschen Titel');
ok(/PLAYER_NAMES/.test(read('pages/overview.js')), 'Hörprobe in der Sprache der Oberfläche');
// Zeilen des WLAN-Protokolls: jede in der Sprache der Oberfläche
const net = { ...{ T: en => en, tt: (en, de) => de, PAGES: {} }, errMsg: s => s.split(' / ')[0] };
vm.createContext(net);
vm.runInContext(read('pages/network.js') + "\nthis.lines = typeof wifiLog === 'function' ? wifiLog(['1 a / 1 b', '2 c']) : '';", net);
ok(net.lines === '1 a\n2 c', 'WLAN-Protokoll je Zeile in einer Sprache');
ok((read('pages/network.js').match(/wifiLog\(/g) || []).length === 2, 'beide Anzeigen des Protokolls nutzen das');
// Verweise auf Sicherung und Diagnose nennen die Sprache
for (const p of ['backup', 'diag']) {
  ok(read('pages/settings.js').includes(`href="/api/${p}?lang=\${tt('en', 'de')}"`), `Verweis ${p} mit Sprache`);
}
ok(read('pages/settings.js').includes("tt('by hand', 'von Hand')"), 'Rücknahme von Hand übersetzt');
ok(!/placeholder="[^"$]*(rechner|lautsprecher|kueche)/.test(read('pages/system.js') + read('pages/devices.js')), 'Platzhalter nicht nur deutsch');
// jede Seite lädt: ein Syntaxfehler nähme sie ganz weg
for (const f of fs.readdirSync(path.join(web, 'pages'))) {
  let err = '';
  try { new vm.Script(read(`pages/${f}`)); } catch (e) { err = ': ' + e.message; }
  ok(!err, `pages/${f} lädt${err}`);
}
process.exit(fails ? 1 : 0);
