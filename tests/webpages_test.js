'use strict';
// Prüft Beschriftungen und Hinweise der Seiten Übersicht, Einstellungen, Netzwerk, Home Assistant, System und
// Lautsprecher, Wecker und Radio (QA-Runde 1 und Nachtest): node tests/webpages_test.js
const fs = require('fs');
const path = require('path');
const vm = require('vm');

let fails = 0;
const ok = (cond, msg) => { console.log((cond ? 'ok     ' : 'FEHLER ') + msg); if (!cond) fails++; };

// So viel Browser, wie das Laden der Dateien und das Anlegen einer Gruppe brauchen
const nodes = {};
const node = () => ({ classList: { add() {}, remove() {}, toggle() {} }, dataset: {}, attrs: {}, appendChild() {}, remove() { this.gone = true; }, setAttribute(k, v) { this.attrs[k] = v; }, getAttribute(k) { return this.attrs[k]; } });
let replies = {};
const ctx = {
  document: { documentElement: { lang: 'en' }, addEventListener() {}, createElement: node, querySelector: s => nodes[s] || null, querySelectorAll: s => nodes[s + '[]'] || [] },
  navigator: { language: 'de-DE' }, window: { addEventListener() {} }, setInterval() {}, setTimeout() {}, location: { host: 'x', origin: 'http://x' },
  fetch: async url => { const r = replies[url] || {}; return { ok: !r.error, status: r.error ? 400 : 200, json: async () => r }; },
};
vm.createContext(ctx);
const web = path.join(__dirname, '..', 'src', 'leuchtfeuerd', 'web');
for (const file of ['core.js', 'alarmtext.js', 'pages/alarms.js', 'pages/radio.js', 'pages/settings.js', 'pages/overview.js', 'pages/network.js', 'pages/ha.js', 'pages/system.js', 'pages/devices.js']) {
  vm.runInContext(fs.readFileSync(path.join(web, file), 'utf8'), ctx, { filename: file });
}
const run = code => { try { return vm.runInContext(code, ctx); } catch (e) { return 'FEHLT: ' + e.message; } };

run(`var render = () => {}, renderBottomNav = () => {};
  S = { device: { capabilities: ['dhcpName'] }, viz: {}, wifi: { log: [] }, sys: { services: [] }, update: {}, mqtt: false, voice: null, quiet: false, output: null, player: {}, alarm: {} };
  CFG = { device: { name: 'Workshop', dhcpHostname: 'leuchtfeuer', sendspinServer: '', snapcastServer: '' }, sourceNames: [], services: [{ name: 'snapclient', group: 'snapcast' }], groups: [{ group: 'snapcast', enabled: true }],
    settings: { viz: {}, eq: {}, quiet: {}, mqtt: {}, homeAssistant: {}, voice: {}, wifi: {}, radio: [], syslog: {}, peers: [] }, https: {}, copySections: [], holidayRegions: ['DE', 'DE-BW', 'DE-HH', 'DE-TH'] };`);
const view = (sub, code) => run(`setSub = '${sub}'; ${code}`);

// Q1-07: Kompressor und Ruhezeit
const sound = view('sound', 'viewSettings()');
ok(sound.includes('Leise und laut angleichen') && sound.includes('Even out loud and quiet'), 'Klang: Kompressor heißt nach dem, was er tut');
ok(!/Nachtmodus|Night mode/.test(sound + run('GLOSS.night.join()')), 'Klang: kein „Nachtmodus“ mehr, auch nicht in der Hilfe');
const at = s => sound.indexOf(s);
ok(at('id="c-quiet"') > 0 && at('id="c-quiet"') < at('Room correction') && at('id="c-quiet"') < at('Sources and volume'), 'Klang: Ruhezeit direkt nach der ersten Karte');
const hint = run('quietLineHTML()');
ok(hint.includes('Nachts leiser: Ruhezeit') && hint.includes('Quieter at night: quiet hours') && hint.includes('data-toquiet'), 'Übersicht: Verweis zur Ruhezeit');

// Q1-09: Snapcast-Server
ok(run('viewNetwork()').includes('id="d-snap"'), 'Netzwerk: Feld für den Snapcast-Server');
ok(run('svcListHTML()').includes('Kein Snapcast-Server eingetragen'), 'Dienste: Hinweis ohne Server');
run(`CFG.device.snapcastServer = 'nas'`);
ok(!run('svcListHTML()').includes('Kein Snapcast-Server'), 'Dienste: kein Hinweis mit Server');
run(`CFG.device.snapcastServer = ''; CFG.groups[0].enabled = false`);
ok(!run('svcListHTML()').includes('Kein Snapcast-Server'), 'Dienste: kein Hinweis, wenn Snapcast aus ist');

// Q1-10: Name im Router
const speaker = () => view('output', 'viewSettings()');
ok(speaker().includes('Im Router heißt er weiter <b>leuchtfeuer</b>'), 'Gerätename: Hinweis auf den Namen im Router');
ok(speaker().includes('6 h'), 'Gerätename: sagt, wann der Router den neuen Namen bekommt');
run(`S.device.capabilities = ['soundCards']`);
ok(!speaker().includes('Im Router heißt er weiter') && speaker().includes('Rechnername'), 'Gerätename: ohne eigene DHCP-Meldung der Weg über den Rechnernamen');
ok(!run('viewNetwork()').includes('Router führt ihn'), 'Netzwerk: verspricht dann keinen Namen im Router');
run(`S.device.capabilities = ['dhcpName']`);
run(`CFG.device.name = 'Küche Nord'; CFG.device.dhcpHostname = 'kueche-nord'`);
ok(!speaker().includes('Im Router'), 'Gerätename: kein Hinweis bei gleichem Namen');

// Q1-11: Schlüssel auf der HA-Seite
ok(run(`freeKeyName('Home Assistant', [])`) === 'Home Assistant', 'Schlüsselname: frei');
ok(run(`freeKeyName('Home Assistant', ['home assistant', 'Home Assistant 2'])`) === 'Home Assistant 3', 'Schlüsselname: nächste freie Nummer');
const ha = run('viewHA()');
ok(ha.includes('id="ha-key-add"') && !ha.includes('href="#/system"'), 'Home Assistant: der Knopf legt an, statt zu springen');
ok(run(`deleteKeyQuestion('Küche')`).includes('“Küche”'), 'Löschen: die Rückfrage nennt den Namen');

// Q1-12: Name der Karte
const refs = ha + run('viewDevices()') + ['strings.json', 'translations/en.json', 'translations/de.json']
  .map(f => fs.readFileSync(path.join(__dirname, '..', 'custom_components', 'leuchtfeuer', f), 'utf8')).join('');
ok(!/System (>|&gt;) (Access|Zugang)/.test(refs), 'Verweise: kein „System > Access/Zugang“');
ok(refs.includes('System > API keys') && refs.includes('System > API-Schlüssel'), 'Verweise: Name der Karte');

// Q1-13: Platzhalter
const keys = run('apiKeysHTML()');
ok(keys.includes('Bearer &lt;key&gt;') && keys.includes('Bearer &lt;Schlüssel&gt;'), 'API-Schlüssel: Platzhalter in der Kopfzeile');

// Q1-15: Liste der Lautsprecher
run(`peersData = { found: [], peers: [{ url: 'http://kueche.lan', name: 'Küche', online: false, error: 'nicht erreichbar: dial tcp 10.0.0.2:80: i/o timeout / not reachable: dial tcp 10.0.0.2:80: i/o timeout' }] }`);
const peer = run('peersHTML()'), visible = peer.replace(/title="[^"]*"/g, '');
ok(!visible.includes('dial tcp') && visible.includes('No answer in time'), 'Lautsprecher: verständliche Meldung');
ok(/title="[^"]*dial tcp/.test(peer), 'Lautsprecher: technische Meldung im title');

// Q1-16: gescheiterte Gruppe
// Jede Schrift, die Kante nennt, ist dabei; Spectral gehört zu Kante Gold und kommt hier nicht vor
const kante = path.join(__dirname, '../src/leuchtfeuerd/web/kante');
const fonts = [...fs.readFileSync(path.join(kante, 'fonts.css'), 'utf8').matchAll(/url\("(fonts\/[^"]+)"\)/g)].map(m => m[1]).filter(f => !f.includes('Spectral'));
const missing = fonts.filter(f => !fs.existsSync(path.join(kante, f)));
ok(fonts.length && !missing.length, 'Schriften sind vollständig' + (missing.length ? ', es fehlen: ' + missing.join(' ') : ''));

// ---- Nachtest
// Q1-24: Der Verweis zur Ruhezeit sagt tagsüber, ob sie an ist
run(`CFG.settings.quiet = { enabled: true, from: '22:00' }`);
ok(run('quietLineHTML()').includes('Ruhezeit ab 22:00'), 'Übersicht: Ruhezeit an, mit Beginn');
run(`CFG.settings.quiet = {}`);
ok(run('quietLineHTML()').includes('Ruhezeit ist aus'), 'Übersicht: Ruhezeit aus');

// Q1-32, Q1-33: neuer Schlüssel
ok(/data-v="read" aria-pressed="true"/.test(keys), 'API-Schlüssel: „lesen“ ist vorgewählt');
ok(keys.includes('http://x/api/status'), 'API-Schlüssel: Beispiel mit Adresse');

// Q1-34: wer führt
run(`CFG.device.name = 'Werkstatt'; group = { canJoin: true }`);
ok(run('groupHTML()').includes('Dieser Lautsprecher („Werkstatt“) führt'), 'Gruppe: sagt, wer führt');

// Q1-30: Namen der Bundesländer
ok(run(`holidayOptions('DE-HH')`).includes('<option value="DE-HH" selected>Hamburg</option>'), 'Feiertage: Land mit Namen');
const regions = fs.readFileSync(path.join(web, '../holidays.go'), 'utf8').match(/"DE-[A-Z]{2}"/g).map(JSON.parse);
ok(regions.length >= 16 && regions.every(r => run(`!!REGION_NAMES['${r}']`)), 'Feiertage: jedes Land hat einen Namen');

// Q1-22, Q1-26, Q1-31: Wecker
run(`S.now = '2026-09-16T18:20:00+02:00'; S.alarmTimes = { a: '2026-09-17T05:45:00+02:00', b: '2026-09-17T06:00:00+02:00', c: '2026-09-18T05:00:00+02:00' };
  CFG.settings.alarms = [{ id: 'a', name: 'Drehtag', time: '05:45', enabled: true, days: [5, 1], volume: 30 }, { id: 'b', name: 'Wecker', time: '06:00', enabled: true }, { id: 'c', time: '05:00', enabled: true }];
  var A = CFG.settings.alarms, taken = a => ({ days: [], onDate: '', skipDate: '', sunriseMin: 0, skipHolidays: false, move: undefined, ...a });
  dirtySavers.add('a-save');`);
ok(run('ringLine(taken({ ...A[0], days: [1, 5] }))').includes('morgen um 05:45'), 'Wecker: ein unveränderter sagt weiter, wann er klingelt');
ok(run('ringLine(taken({ ...A[0], time: "05:50" }))').includes('Nach dem Speichern'), 'Wecker: ein geänderter erst nach dem Speichern');
ok(run(`S.timers = []; draft = {}; tickAlarms(); 'lief'`) === 'lief', 'Wecker: Anzeige läuft weiter, während gespeichert wird (kein Entwurf)');
run('dirtySavers.clear()');
ok(run(`savedText(A[1], 'de')`) === 'Klingelt morgen um 06:00. Vorher klingelt schon „Drehtag“ um 05:45.', 'Wecker: ein früherer am selben Tag wird genannt');
ok(run(`savedText(A[0], 'de')`) === 'Klingelt morgen um 05:45.', 'Wecker: ein späterer nicht');
ok(run(`savedText({ ...A[0], skipHolidays: true }, 'de')`).includes('kein Feiertagskalender'), 'Wecker: Feiertage ohne Kalender, beim Speichern');
ok(!run(`savedText({ ...A[0], skipHolidays: true, onDate: '2026-09-17' }, 'de')`).includes('Feiertag'), 'Wecker: ein einmaliger beachtet keine Feiertage, also kein Hinweis');
run(`CFG.settings.holidays = 'DE'`);
ok(!run(`savedText({ ...A[0], skipHolidays: true }, 'de')`).includes('Feiertagskalender'), 'Wecker: mit Kalender kein Hinweis');

// Q1-26, Q1-28, Q1-29 und die Auswahl der Feiertage
nodes['#a-h-0'] = node(); nodes['#a-name-0'] = { value: 'Früh' };
ctx.card = { querySelector: () => ({ value: '06:30' }) };
run('retitle(card, 0)');
ok(nodes['#a-h-0'].textContent === 'Früh, 06:30', 'Wecker: der Titel folgt der eingestellten Zeit');
let entered = 0;
const field = node(); ctx.field = field; ctx.enter = () => { entered++; };
run('onEnter(field, enter)');
for (const e of [{ key: 'a' }, { key: 'Enter' }, { key: 'Enter', repeat: true }]) { if (field.onkeydown) { field.onkeydown(e); } }
ok(entered === 1, 'Timer: Enter startet einmal, auch gehalten');
run(`CFG.settings.timezone = 'Europe/Berlin'; draft = { holidays: 'DE-HH', timezone: 'Europe/Wien' }`);
const alarms = run('viewAlarms()');
ok(/id="tz-save" data-scope="#tz-box"/.test(alarms) && /id="hol-save" data-scope="#hol-box"/.test(alarms), 'Zeitzone und Feiertage zählen getrennt');
ok(alarms.includes('value="DE-HH" selected') && alarms.includes('value="Europe/Wien"'), 'Ungespeicherte Feiertage und Zeitzone überstehen das Neuzeichnen');
// Q1-35
ok(fs.readFileSync(path.join(web, 'app.css'), 'utf8').includes('@media (max-width:600px){#r-list .item{grid-template-columns:minmax(0,1fr)}}'), 'Radio: am Handy volle Breite');

// Q1-25: Welcher Sender spielt, gehört zu seinem Knopf
run(`CFG.settings.radio = [{ id: '1', name: 'Radio Elbe', url: 'u' }, { id: '2', name: 'Hafenfunk', url: 'v' }]; S.player = { kind: 'radio', name: 'Radio Elbe', state: 'playing' }; draft = {}`);
const radio = run('viewRadio()');
ok(/id="r-now"[^>]*>.*spielt/.test(radio) && /data-play="0"[^>]*aria-describedby="r-now"/.test(radio) && !/data-play="1"[^>]*aria-describedby/.test(radio), 'Radio: „spielt“ gehört zum Knopf des Senders');

(async () => {
  // Q1-23: Ein Dienst, der sich nicht neu starten lässt, hält die übrigen nicht auf
  const asked = [], realFetch = ctx.fetch;
  ctx.fetch = async (url, o) => { const { name } = JSON.parse(o.body); asked.push(name); const bad = name === 'a'; return { ok: !bad, status: bad ? 400 : 200, json: async () => (bad ? { error: 'A läuft nicht / A is not running' } : {}) }; };
  run(`S.sys.services = ['a', 'b', 'c'].map(name => ({ name, title: name, running: true, uses: 'NAME' })); needsRestart(['NAME'])`);
  nodes['#restart'] = node(); nodes['#rs-go'] = node(); nodes['#rs-later'] = node();
  const said = await run(`restartAll(restartSvcs()).then(() => '', e => e.message)`);
  ok(asked.join() === 'a,b,c', 'Neustart: alle Dienste, auch nach einem Fehler');
  ok(/Not restarted: A is not running/.test(said) && run('restartSvcs().map(v => v.name).join()') === 'a', 'Neustart: nennt den gescheiterten, nur er bleibt im Hinweis');
  run(`S.sys.services[2].uses = 'SERVER'; needsRestart(['SERVER'])`);
  ok(run('restartSvcs().map(v => v.name).join()') === 'a,c', 'Neustart: eine neue Änderung holt die schon neu gestarteten nicht zurück');

  // Q1-32: Ein zweiter Schlüssel für Home Assistant nur nach Rückfrage
  const calls = [];
  ctx.fetch = async (url, o) => { calls.push((o && o.method) || 'GET'); return { ok: true, status: 200, json: async () => ((o && o.method) === 'POST' ? { token: 'lf_x' } : [{ name: 'Home Assistant' }]) }; };
  let asks = 0;
  ctx.confirm = () => { asks++; return false; };
  await run('createHAKey()');
  ok(asks === 1 && !calls.includes('POST'), 'Home Assistant: zweiter Schlüssel erst nach Rückfrage');
  ctx.fetch = realFetch;

  replies = { '/api/group/create': { error: 'Gruppe geht nicht / group failed' }, '/api/peers': { peers: [{ url: 'u', name: 'B', online: true }], found: [] }, '/api/group': { canJoin: true } };
  const chip = Object.assign(node(), { dataset: { i: '0' } }), create = node(), box = node(), toasts = node();
  Object.assign(nodes, { '#gr-create': create, '#toasts': toasts, '.gr-peer[]': [chip] });
  run(`peersData = { found: [], peers: [{ url: 'u', name: 'B', online: true }] }; group = { canJoin: true }; route = 'overview'; bindGroup(); groupPick.add('u')`);
  create.onclick();
  await new Promise(r => setImmediate(r));
  const failed = run('viewDevices()');
  ok(/role="alert"[^>]*>[^<]*group failed/.test(failed), 'Gruppe: der Fehler bleibt an der Karte stehen');
  nodes['#gr-err'] = box;
  chip.onclick();
  ok(box.gone && !run('viewDevices()').includes('group failed'), 'Gruppe: neue Auswahl räumt den Fehler weg');
  process.exit(fails ? 1 : 0);
})();
