'use strict';
// Prüft Beschriftungen und Hinweise der Seiten Übersicht, Einstellungen, Netzwerk, Home Assistant, System und
// Lautsprecher (QA-Runde 1): node tests/webpages_test.js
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
  window: { addEventListener() {} }, setInterval() {}, setTimeout() {}, location: { host: 'x' },
  fetch: async url => { const r = replies[url] || {}; return { ok: !r.error, status: r.error ? 400 : 200, json: async () => r }; },
};
vm.createContext(ctx);
const web = path.join(__dirname, '..', 'src', 'leuchtfeuerd', 'web');
for (const file of ['core.js', 'pages/settings.js', 'pages/overview.js', 'pages/network.js', 'pages/ha.js', 'pages/system.js', 'pages/devices.js']) {
  vm.runInContext(fs.readFileSync(path.join(web, file), 'utf8'), ctx, { filename: file });
}
const run = code => { try { return vm.runInContext(code, ctx); } catch (e) { return 'FEHLT: ' + e.message; } };

run(`var render = () => {}, renderBottomNav = () => {};
  S = { device: { capabilities: ['dhcpName'] }, viz: {}, wifi: { log: [] }, sys: { services: [] }, update: {}, mqtt: false, voice: null, quiet: false, output: null, player: {}, alarm: {} };
  CFG = { device: { name: 'Workshop', dhcpHostname: 'leuchtfeuer', sendspinServer: '', snapcastServer: '' }, sourceNames: [], services: [{ name: 'snapclient', group: 'snapcast' }], groups: [{ group: 'snapcast', enabled: true }],
    settings: { viz: {}, eq: {}, quiet: {}, mqtt: {}, homeAssistant: {}, voice: {}, wifi: {}, radio: [], syslog: {}, peers: [] }, https: {}, copySections: [] };`);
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

(async () => {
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
