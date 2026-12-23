'use strict';
// Seite „settings“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

const vizHTML = () => !S.viz.tap ? T('No music signal found yet (play something; needs the current installation).', 'Noch kein Musiksignal gefunden (etwas abspielen; braucht die aktuelle Installation).')
  : S.viz.active ? `<span class="pill" data-state="applied">${T('showing music', 'zeigt Musik')}</span>` : '';
const GROUPS = { spotify: 'Spotify Connect', upnp: 'UPnP/DLNA', cast: 'Cast', airplay: 'AirPlay', sendspin: 'Sendspin (Music Assistant)', bluetooth: 'Bluetooth', tidal: 'Tidal Connect', snapcast: 'Snapcast (Multiroom)' };
const updHTML = () => {
  const u = S.update || {};
  return `<p class="mono small">${T('Installed', 'Installiert')}: <b class="muted">${esc(u.current || CFG.version)}</b>${u.pending ? ' · ' + T('watching the new version (10 min)', 'neue Version unter Beobachtung (10 Min.)') : ''}</p>
    ${u.rolledBack ? `<div class="callout callout-warn">${T('The last update was rolled back', 'Das letzte Update wurde zurückgenommen')}: ${esc(u.rolledBack.replace('von Hand', tt('by hand', 'von Hand')))}</div>` : ''}
    ${u.busy || u.message ? `<p class="mono small">${esc(errMsg(u.message))}</p>` : ''}`;
};
// ohne Prüfschlüssel: den aus dem Paket zur Bestätigung anbieten (updatekey.go), sonst den Weg ohne ihn nennen
const noKeyHTML = () => {
  const u = S.update || {}, how = can('vendorVolume') ? ['./install.sh.', 'mit ./install.sh aktualisieren.'] : ['setup.sh from a newer package.', 'mit setup.sh aus einem neueren Paket aktualisieren.'];
  if (!u.offerKey) return `<p>${T('Updates from here need the release signing key (UPDATE_PUBKEY in the config file, see README). Until then update with ' + how[0], 'Updates von hier brauchen den Signaturschlüssel der Releases (UPDATE_PUBKEY in der Datei config, siehe README). Bis dahin ' + how[1])}</p>`;
  return `<p>${T('Updates from here need the release signing key. This installation brings one along; compare it with', 'Updates von hier brauchen den Signaturschlüssel der Releases. Diese Installation bringt einen mit; vergleiche ihn mit')} <a href="https://github.com/shrippen/leuchtfeuer/blob/main/docs/release-key.pub" target="_blank" rel="noopener noreferrer">docs/release-key.pub</a>.</p>
    <div class="log" id="u-key">${esc(u.offerKey)}\n${esc(u.offerKeyId)}</div>
    <div class="row"><button class="btn btn-accent btn-sm" id="u-trust">${T('Trust this key', 'Diesem Schlüssel vertrauen')}</button></div>`;
};
// ---- Ausgabe: Soundkarten und Bluetooth-Lautsprecher (output.go, btagent sink.go) ----
let outData = null;
const outName = o => o.kind === 'default' ? T('Built-in output', 'Eingebaute Ausgabe') : o.kind === 'card' ? cardTitle(o) : esc(o.name);
const outSub = o => o.kind === 'default' ? T('as set up for this device', 'wie für dieses Gerät eingerichtet') : o.kind === 'card' ? cardSub(o) : 'Bluetooth ' + esc(o.id.slice(3));
function outItem(o) {
  const off = o.available ? '' : ` <span class="pill" data-state="off">${T('not connected', 'nicht verbunden')}</span>`;
  const test = o.kind === 'card' && o.available && can('soundCards') ? `<button class="btn btn-outline btn-sm" data-cardtest="${esc(o.id)}">${ico('play')}${T('Test tone', 'Testton')}</button>` : '';
  const use = o.current ? '' : `<button class="btn btn-outline btn-sm" data-outset="${esc(o.id)}">${T('Use', 'Verwenden')}</button>`;
  return `<div class="item"><div><div class="t">${outName(o)}${o.current ? ` <span class="pill" data-state="applied">${T('in use', 'aktiv')}</span>` : ''}${off}</div>
      <div class="s">${outSub(o)}</div></div>
      ${test || use ? `<div class="row">${test}${use}</div>` : ''}</div>`;
}
function outputBody() {
  const d = outData;
  let h = `<h3>${T('Output', 'Ausgabe')}</h3>
    <p>${T('Where the sound comes out: the built-in output, another sound card of the hardware or a Bluetooth speaker. Switching restarts the receivers (Spotify, AirPlay …) for a moment.', 'Wo der Ton herauskommt: die eingebaute Ausgabe, eine andere Soundkarte der Hardware oder ein Bluetooth-Lautsprecher. Beim Wechsel starten die Empfänger (Spotify, AirPlay …) kurz neu.')}</p>`;
  if (!d) return h + `<p>${T('Loading …', 'Lädt …')}</p>`;
  h += `<div class="list">${d.outputs.map(outItem).join('')}</div>`;
  if (can('soundCards') && !d.outputs.some(o => o.kind === 'card')) h += noCardHint();
  const bt = d.bluetooth;
  h += `<h4 class="mono muted small">${T('BLUETOOTH SPEAKERS', 'BLUETOOTH-LAUTSPRECHER')}</h4>`;
  if (!bt.available) return h + `<p class="small">${T('Not available: the Bluetooth agent is off or not installed (Settings > Services).', 'Nicht verfügbar: Der Bluetooth-Agent ist aus oder nicht installiert (Einstellungen > Dienste).')}</p>`;
  h += `<p class="small">${T('Switch the speaker on and put it into pairing mode, then search. The speaker is paired and connected with one click; afterwards it appears above and reconnects by itself.', 'Lautsprecher einschalten und in den Kopplungsmodus bringen, dann suchen. Mit einem Klick wird er gekoppelt und verbunden; danach erscheint er oben und verbindet sich von selbst wieder.')}</p>
    <div class="list">${bt.devices.map(x => `<div class="item"><div><div class="t">${esc(x.name)} ${x.connected ? `<span class="pill" data-state="applied">${T('connected', 'verbunden')}</span>` : x.paired ? `<span class="pill" data-state="off">${T('paired', 'gekoppelt')}</span>` : ''}${bt.busy === x.addr ? ' …' : ''}</div><div class="s mono">${esc(x.addr)}${x.rssi ? ' · ' + x.rssi + ' dBm' : ''}</div></div>
      <div class="row">${x.connected ? `<button class="btn btn-outline btn-sm" data-btact="disconnect" data-addr="${esc(x.addr)}">${T('Disconnect', 'Trennen')}</button>` : `<button class="btn btn-outline btn-sm" data-btact="connect" data-addr="${esc(x.addr)}" ${bt.busy ? 'disabled' : ''}>${x.paired ? T('Connect', 'Verbinden') : T('Pair', 'Koppeln')}</button>`}
      ${x.paired ? `<button class="btn btn-outline btn-sm" data-btact="forget" data-addr="${esc(x.addr)}" title="${tt('Remove the pairing', 'Kopplung entfernen')}">${ico('trash')}</button>` : ''}</div></div>`).join('') || `<p class="small">${bt.scanning ? T('Searching …', 'Suche läuft …') : T('No speakers found yet.', 'Noch keine Lautsprecher gefunden.')}</p>`}</div>
    ${bt.error ? `<div class="callout callout-warn">${esc(errMsg(bt.error))}</div>` : ''}
    <div class="row"><button class="btn btn-outline btn-sm" data-btact="${bt.scanning ? 'stop' : 'scan'}">${ico('search')}${bt.scanning ? T('Stop searching', 'Suche beenden') : T('Search (30 s)', 'Suchen (30 s)')}</button></div>`;
  return h;
}
const outputHTML = () => `<div class="card" data-tier="yellow" id="c-out">${outputBody()}</div>`;
async function loadOutputs() {
  try { outData = await api('/api/outputs'); } catch (e) { return; }
  const c = $('#c-out');
  if (c && route === 'settings') c.innerHTML = outputBody();
}
function bindOutput() {
  const c = $('#c-out'); if (!c) return;
  if (!outData) loadOutputs();
  c.onclick = ev => {
    const u = ev.target.closest('[data-outset]'), b = ev.target.closest('[data-btact]'), t = ev.target.closest('[data-cardtest]');
    if (t) {
      testCard(t.dataset.cardtest);
    } else if (u) {
      if (!confirm(tt('Switch the output? The receivers restart for a moment.', 'Ausgabe wechseln? Die Empfänger starten kurz neu.'))) return;
      act(async () => { outData = await api('/api/outputs', 'PUT', { id: u.dataset.outset }); c.innerHTML = outputBody(); }, tt('Output switched', 'Ausgabe gewechselt'));
    } else if (b) {
      act(async () => { await api('/api/outputs/bluetooth', 'POST', { action: b.dataset.btact, addr: b.dataset.addr || '' }); setTimeout(loadOutputs, 800); });
    }
  };
}
setInterval(() => { if (route === 'settings' && S && !document.hidden) loadOutputs(); }, 2500);
// Einstellungen in Unterbereichen (#/settings/<bereich>) statt einer langen Seite
const SUBS = [['sound', 'Sound', 'Klang'], ['output', 'Speaker & output', 'Lautsprecher & Ausgabe'], ['ring', 'Light ring', 'Leuchtring'],
  ['sounds', 'Sounds', 'Klänge'], ['services', 'Services', 'Dienste'], ['maint', 'Backup & update', 'Sichern & Update']];
const subList = () => SUBS.filter(([k]) => k !== 'ring' || can('ring'));
// Der Router führt den Lautsprecher unter dem DHCP-Hostnamen: nur ein anderer Name braucht den Hinweis („Küche“ = „kueche“)
const hostForm = s => String(s || '').toLowerCase().replace(/[äöüß]/g, c => ({ ä: 'ae', ö: 'oe', ü: 'ue', ß: 'ss' }[c])).replace(/[^a-z0-9]/g, '');
function routerNameHTML(d) {
  if (!can('dhcpName')) return `<p class="small">${T('The router lists it by the host name of the system.', 'Im Router steht der Rechnername des Systems.')}</p>`;
  if (!d.dhcpHostname || hostForm(d.name) === hostForm(d.dhcpHostname)) return '';
  const host = esc(d.dhcpHostname);
  return `<p class="small">${T(`The router still lists it as <b>${host}</b>.`, `Im Router heißt er weiter <b>${host}</b>.`)} ${T('A new name reaches the router within 6 h, or after a restart.', 'Ein neuer Name kommt dort nach höchstens 6 h oder einem Neustart an.')} <a href="#/network">${T('Change', 'Ändern')}</a></p>`;
}
function viewSettings() {
  if (!subList().some(([k]) => k === setSub)) setSub = 'sound';
  const d = CFG.device, v = CFG.settings.viz, e = CFG.settings.eq || {}, so = CFG.settings.sources || { policy: 'last', limits: {} };
  const lim = so.limits || {};
  const nav = `<div class="chips set-subs" role="group" aria-label="${tt('Settings areas', 'Bereiche der Einstellungen')}">${subList().map(([k, en, de]) => `<button type="button" class="chip is-filter" data-sub="${k}" aria-pressed="${k === setSub}">${T(en, de)}</button>`).join('')}</div>`;
  const cards = {
    sound: () => `<div class="card" data-tier="yellow" data-nodirty><h3>${T('Sound', 'Klang')}</h3>
    <p>${T('Applies to every source and takes effect at once.', 'Gilt für alle Quellen und wirkt sofort.')}</p>
    <div class="range field"><label for="e-bass">${T('Bass (dB)', 'Bass (dB)')}${hp('db')}</label><div class="range-row"><input id="e-bass" type="range" min="-12" max="12" step="1" value="${e.bass || 0}"><output class="range-out" id="e-bass-o">${e.bass || 0}</output></div></div>
    <div class="range field"><label for="e-treb">${T('Treble (dB)', 'Höhen (dB)')}</label><div class="range-row"><input id="e-treb" type="range" min="-12" max="12" step="1" value="${e.treble || 0}"><output class="range-out" id="e-treb-o">${e.treble || 0}</output></div></div>
    <div class="row">${sw('e-loud', e.loudness, 'Loudness', 'Loudness')}${hp('loudness')}</div><div class="row">${sw('e-night', e.night, 'Even out loud and quiet', 'Leise und laut angleichen')}${hp('night')}</div>
    <div class="row"><button class="btn btn-outline btn-sm" id="e-prev">${ico('play')}${T('Listen (quiet, 6 s)', 'Hörprobe (leise, 6 s)')}</button></div></div>
  ${quietHTML()}
  ${roomHTML()}
  <div class="card" data-tier="cyan"><h3>${T('Sources and volume', 'Quellen und Lautstärke')}${hp('trim')}</h3>
    <div class="field"><span class="field-label">${T('When a second source starts', 'Wenn eine zweite Quelle beginnt')}</span>${seg('q-pol', [['last', 'The newest plays, the others pause', 'Die neueste spielt, die anderen pausieren'], ['mix', 'All play together', 'Alle spielen zusammen']], so.policy)}</div>
    <div class="alarm">${fld('q-max', 'Highest volume % (0 = no limit)', 'Höchste Lautstärke % (0 = keine Grenze)', so.max || 0, 'type="number" min="0" max="100"')}
      ${fld('q-duck', 'Lower music during announcements (dB)', 'Musik bei Durchsagen absenken (dB)', so.duckDB || 0, 'type="number" min="0" max="40"', 'duck')}</div>
    <p>${T('Per source: highest volume, the volume it starts with (0 = no rule) and how much quieter it plays. When a source takes over, the others fade out instead of stopping hard.', 'Je Quelle: höchste Lautstärke, Lautstärke beim Start (0 = keine Regel) und wie viel leiser sie spielt. Übernimmt eine Quelle, blenden die anderen aus, statt hart zu verstummen.')}</p>
    <div class="item" aria-hidden="true"><div class="t small mono muted">${T('Source', 'Quelle')}</div><div class="row small mono muted"><span style="width:3.9rem">${T('max %', 'max %')}</span><span style="width:3.9rem">${T('start %', 'Start %')}</span><span style="width:3.9rem">−dB</span></div></div>
    <div class="list">${CFG.sourceNames.map(n => `<div class="item"><div class="t">${srcName(n)}</div><div class="row">
      <label class="sr-only" for="q-lmax-${n}">${srcNameT(n)}: ${tt('highest volume %', 'höchste Lautstärke %')}</label><input class="input q-lmax" id="q-lmax-${n}" data-n="${n}" type="number" min="0" max="100" value="${(lim[n] || {}).max || 0}" style="width:3.9rem">
      <label class="sr-only" for="q-lst-${n}">${srcNameT(n)}: ${tt('start volume %', 'Lautstärke beim Start %')}</label><input class="input q-lst" id="q-lst-${n}" data-n="${n}" type="number" min="0" max="100" value="${(lim[n] || {}).start || 0}" style="width:3.9rem">
      <label class="sr-only" for="q-trim-${n}">${srcNameT(n)}: ${tt('quieter by dB', 'leiser um dB')}</label><input class="input q-trim" id="q-trim-${n}" data-n="${n}" type="number" min="0" max="20" value="${(lim[n] || {}).trimDB || 0}" style="width:3.9rem"></div></div>`).join('')}</div>
    <div class="row"><button class="btn btn-accent btn-sm" id="q-save">${ico('save')}${T('Save', 'Speichern')}</button></div></div>`,
    output: () => `<div class="card" data-tier="yellow"><h3>${T('Speaker', 'Lautsprecher')}</h3>
    ${fld('s-name', 'Name (Spotify, UPnP, Cast, AirPlay, Bluetooth)', 'Name (Spotify, UPnP, Cast, AirPlay, Bluetooth)', d.name)}
    ${routerNameHTML(d)}
    <div class="field"><span class="field-label">${T('Bluetooth pairing', 'Bluetooth-Kopplung')}</span>${seg('s-bt', [['button', can('buttons') ? 'Only after button press' : 'Only after opening (here or Home Assistant)', can('buttons') ? 'Nur nach Knopfdruck' : 'Nur nach Öffnen (hier oder Home Assistant)'], ['always', 'Always open', 'Immer offen']], d.bluetoothPairing)}</div>
    <div class="row"><button class="btn btn-accent btn-sm" id="s-save">${ico('save')}${T('Save', 'Speichern')}</button></div></div>
  ${outputHTML()}`,
    ring: () => `<div class="card" data-tier="cyan"><h3>${T('Light ring', 'Leuchtring')}</h3>
    <p>${T('The ring can follow the music of all receivers or glow as a lamp. Volume knob, mute, alarm, timer and buttons keep showing their own animations.', 'Der Ring kann der Musik aller Empfänger folgen oder als Lampe leuchten. Drehrad, Stumm, Wecker, Timer und Tasten zeigen weiter ihre eigenen Animationen.')} <span id="v-st">${vizHTML()}</span></p>
    <div class="field"><span class="field-label">${T('Display', 'Anzeige')}</span>${seg('v-mode', [['off', 'Off', 'Aus'], ['spectrum', 'Spectrum', 'Spektrum'], ['level', 'Level', 'Pegel'], ['pulse', 'Pulse', 'Puls'], ['static', 'Lamp', 'Lampe']], v.mode)}</div>
    <div class="field"><span class="field-label">${T('Colour', 'Farbe')}</span>${seg('v-col', [['rainbow', 'Rainbow', 'Regenbogen'], ['white', 'White', 'Weiß'], ['warm', 'Warm', 'Warm'], ['blue', 'Blue', 'Blau'], ['green', 'Green', 'Grün'], ['red', 'Red', 'Rot'], ['purple', 'Purple', 'Lila'], ['custom', 'Own', 'Eigene']], v.color)}</div>
    <div class="alarm"><div class="field"><label for="v-rgb">${T('Own colour', 'Eigene Farbe')}</label><input class="input" id="v-rgb" type="color" value="${'#' + ((v.rgb || []).some(x => x) ? v.rgb : [255, 190, 110]).map(x => x.toString(16).padStart(2, '0')).join('')}" style="height:2.4rem;padding:.2rem"></div>
      <div class="range field"><label for="v-bri">${T('Brightness %', 'Helligkeit %')}</label>
        <div class="range-row"><input id="v-bri" type="range" min="5" max="100" step="5" value="${v.brightness}"><output class="range-out" id="v-bri-o">${v.brightness}</output></div></div>
      <div class="field wide"><span class="field-label">${T('Start LED (click where the display should begin)', 'Start-LED (dort klicken, wo die Anzeige beginnen soll)')}</span>
        <div class="ring-pick" role="radiogroup" aria-label="${tt('Start LED', 'Start-LED')}">${Array.from({ length: 12 }, (_, i) => `<button type="button" role="radio" data-led="${i}" style="--i:${i}" aria-checked="${+v.rotate === i}" aria-label="LED ${i}"></button>`).join('')}<span class="ring-pick-n" id="v-rot-o">${+v.rotate || 0}</span></div>
        <input type="hidden" id="v-rot" value="${+v.rotate || 0}"></div>
      <div class="wide">${sw('v-timer', v.timerRing, 'Show the remaining time of a timer on the ring', 'Restzeit eines Timers auf dem Ring zeigen')}</div></div>
    <div class="row"><button class="btn btn-accent btn-sm" id="v-save">${ico('save')}${T('Save', 'Speichern')}</button><button class="btn btn-outline btn-sm" id="l-test">${ico('test')}${T('Test ring', 'Ring testen')}</button></div></div>`,
    sounds: () => soundsHTML(),
    services: () => `<div class="card"><h3>${T('Services', 'Dienste')}</h3>
    <p>${T('Switched-off services are not started and their network ports stay closed.', 'Ausgeschaltete Dienste werden nicht gestartet, ihre Netzwerk-Ports bleiben zu.')}</p>
    <div class="stack">${CFG.groups.map(g => sw('g-' + g.group, g.enabled, GROUPS[g.group] || g.group, GROUPS[g.group] || g.group)).join('')}</div>
    <p>${T('Restarting stops a service; the supervisor starts it again within 30 seconds.', 'Neustart beendet einen Dienst; der Überwacher startet ihn binnen 30 Sekunden neu.')}</p>
    <div class="list" id="svc-list">${svcListHTML()}</div></div>
  <div class="card" id="logcard"><h3 id="log-t">${T('Log', 'Protokoll')}</h3><div class="log" id="logbox">${tt('Choose a service.', 'Wähle einen Dienst.')}</div></div>`,
    maint: () => `<div class="card"><h3>${T('Back up and restore', 'Sichern und wiederherstellen')}</h3>
    <p>${T('The backup holds the settings, Bluetooth pairings, Spotify login and SSH keys. It contains secrets: keep it safe.', 'Die Sicherung enthält Einstellungen, Bluetooth-Kopplungen, Spotify-Anmeldung und SSH-Schlüssel. Sie enthält Geheimnisse: sicher aufbewahren.')}</p>
    <div class="row"><a class="btn btn-outline btn-sm" href="/api/backup?lang=${tt('en', 'de')}">${ico('down')}${T('Download backup', 'Sicherung herunterladen')}</a>
      <label class="btn btn-outline btn-sm">${ico('up')}${T('Restore …', 'Wiederherstellen …')}<input type="file" id="b-file" accept=".gz,.tgz,application/gzip" hidden></label></div>
    <p>${T('For a bug report: status, settings without secrets and the logs.', 'Für einen Fehlerbericht: Status, Einstellungen ohne Geheimnisse und die Protokolle.')}</p>
    <div class="row"><a class="btn btn-outline btn-sm" href="/api/diag?lang=${tt('en', 'de')}">${ico('down')}${T('Diagnostics package', 'Diagnosepaket')}</a></div>
    <p>${T('Go through the first steps again (name, time zone, place, stations, Home Assistant).', 'Die ersten Schritte noch einmal durchgehen (Name, Zeitzone, Ort, Sender, Home Assistant).')}</p>
    <div class="row"><a class="btn btn-outline btn-sm" href="#/setup">${T('Start setup assistant', 'Einrichtungsassistent starten')}</a></div></div>
  <div class="card"><h3>${T('Update', 'Update')}</h3>
    <div id="u-st">${updHTML()}</div>
    ${(S.update || {}).keySet ? `<div class="row"><button class="btn btn-outline btn-sm" id="u-check">${T('Check', 'Prüfen')}</button><button class="btn btn-accent btn-sm hidden" id="u-inst">${T('Install', 'Installieren')}</button></div>
      <p class="small">${T('Without internet on the speaker: upload the package and its .sig file.', 'Ohne Internet am Lautsprecher: Paket und .sig-Datei hochladen.')}</p>
      <div class="row"><input type="file" id="u-pkg" accept=".gz"><input type="file" id="u-sig" accept=".sig"><button class="btn btn-outline btn-sm" id="u-up">${ico('up')}${T('Upload', 'Hochladen')}</button></div>`
      : noKeyHTML()}
    ${(S.update || {}).noticeLocked ? `<p class="small">${T('The notice about new versions is switched off outside this page (LEUCHTFEUER_UPDATE_CHECK=0 in the file config or for the service).', 'Der Hinweis auf neue Versionen ist außerhalb dieser Seite abgeschaltet (LEUCHTFEUER_UPDATE_CHECK=0 in der Datei config oder für den Dienst).')}</p>`
      : `${sw('u-notice', !(CFG.settings.update || {}).noCheck, 'Tell me about new versions', 'Auf neue Versionen hinweisen')}
    <p class="small">${T('Asks shrippen.github.io at most once a day; nothing is sent along.', 'Fragt höchstens einmal am Tag bei shrippen.github.io nach; es wird nichts mitgeschickt.')}</p>`}
    <div class="row"><button class="btn btn-outline btn-sm" id="u-back">${ico('restart')}${T('Roll back last update', 'Letztes Update zurücknehmen')}</button></div></div>`,
  };
  return nav + `<div class="grid">${cards[setSub]()}</div>`;
}
// ---------------------------------------------------------------- Ruhezeit (quiet.go)
function quietHTML() {
  const q = CFG.settings.quiet, time = (id, en, de, v) => fld(id, en, de, v, 'type="time" required').replace('class="input"', 'class="input date-field"');
  const pct = (id, en, de, v) => fld(id, en, de, v, 'type="number" min="0" max="100"');
  return `<div class="card" data-tier="cyan" id="c-quiet"><h3 id="qt-title" tabindex="-1">${T('Quiet hours', 'Ruhezeit')}</h3>
    <p>${T('Every day at these times the speaker stays quieter. Alarms ring as loud as set; an alarm with volume 0 takes the speaker\'s volume, so the quiet one. Afterwards the volume stays where it is.', 'Jeden Tag zu dieser Zeit bleibt der Lautsprecher leiser. Wecker klingeln so laut wie eingestellt; ein Wecker mit Lautstärke 0 nimmt die des Lautsprechers, also die leise. Danach bleibt die Lautstärke, wie sie ist.')}</p>
    ${sw('qt-on', q.enabled, 'Quiet hours on', 'Ruhezeit an')}
    <div class="alarm">${time('qt-from', 'From', 'Von', q.from)}${time('qt-to', 'To', 'Bis', q.to)}
      ${pct('qt-max', 'Highest volume % (0 = no limit)', 'Höchste Lautstärke % (0 = keine Grenze)', q.max)}
      ${pct('qt-ann', 'Announcements at most % (0 = no limit)', 'Durchsagen höchstens % (0 = keine Grenze)', q.announce)}
      ${can('ring') ? pct('qt-ring', 'Light ring: % of its brightness (0 = off)', 'Leuchtring: % seiner Helligkeit (0 = aus)', q.ring) : ''}</div>
    <div class="row"><button class="btn btn-accent btn-sm" id="qt-save">${ico('save')}${T('Save', 'Speichern')}</button></div></div>`;
}
// Verweis von der Übersicht (data-toquiet): nach dem Seitenwechsel, der nach oben rollt, zur Karte
let toQuiet = false;
document.addEventListener('click', e => { if (e.target.closest('[data-toquiet]')) toQuiet = true; });
function showQuiet() {
  if (!toQuiet) return;
  toQuiet = false;
  setTimeout(() => { const h = $('#qt-title'); if (h) { h.focus({ preventScroll: true }); h.scrollIntoView({ block: 'center' }); } }); // Mitte: oben verdeckte die Kopfzeile die Überschrift
}
function bindQuiet() {
  showQuiet();
  saver('qt-save', async () => {
    const ring = $('#qt-ring') ? +$('#qt-ring').value || 0 : CFG.settings.quiet.ring;
    await api('/api/settings/quiet', 'PUT', { enabled: swVal('qt-on'), from: $('#qt-from').value, to: $('#qt-to').value, max: +$('#qt-max').value || 0, announce: +$('#qt-ann').value || 0, ring });
    await loadCfg();
  }, tt('Saved', 'Gespeichert'));
}
// ---------------------------------------------------------------- Raumkorrektur
let roomCurves = [], roomNoise = null, roomSuggest = null, roomBusy = false;
const eqBody = () => { const e = CFG.settings.eq || {}; return { bass: e.bass || 0, treble: e.treble || 0, loudness: !!e.loudness, night: !!e.night, roomOn: !!e.roomOn, room: e.room || [] }; };
function roomBandsHTML(bands) {
  if (!bands.length) return `<p class="small">${T('No filters.', 'Keine Filter.')}</p>`;
  return `<div class="rb rb-head small mono muted"><span aria-hidden="true">Hz</span><span aria-hidden="true">dB</span><span><span aria-hidden="true">Q</span>${hp('q', true)}</span><span></span></div>`
    + bands.map((b, i) => `<div class="rb" data-rb="${i}">
    <label class="sr-only" for="rb-hz-${i}">${tt('Filter', 'Filter')} ${i + 1}: Hz</label><input class="input rb-hz" id="rb-hz-${i}" type="number" min="20" max="20000" step="1" value="${b.hz}">
    <label class="sr-only" for="rb-db-${i}">${tt('Filter', 'Filter')} ${i + 1}: dB</label><input class="input rb-db" id="rb-db-${i}" type="number" min="-15" max="6" step="0.1" value="${b.db}">
    <label class="sr-only" for="rb-q-${i}">${tt('Filter', 'Filter')} ${i + 1}: ${tt('Q (width)', 'Güte (Breite)')}</label><input class="input rb-q" id="rb-q-${i}" type="number" min="0.3" max="10" step="0.1" value="${b.q}">
    <button class="btn btn-outline btn-sm" data-rbdel="${i}"${named(tt('Delete', 'Löschen'), tt('Filter', 'Filter') + ' ' + (i + 1))}>${ico('trash')}</button></div>`).join('');
}
function roomHTML() {
  const e = CFG.settings.eq || {};
  const bands = draft.room || (draft.room = JSON.parse(JSON.stringify(e.room || [])));
  return `<div class="card" data-tier="yellow"><h3>${T('Room correction', 'Raumkorrektur')}</h3>
    <p>${T('Rooms boost single bass notes (room modes): they boom. Measure with your phone at the listening place; the speaker plays pink noise and the page suggests filters that only cut.', 'Räume verstärken einzelne Basstöne (Raummoden): es dröhnt. Miss mit dem Handy am Hörplatz; der Lautsprecher spielt rosa Rauschen, die Seite schlägt Filter vor, die nur absenken.')}</p>
    ${window.isSecureContext ? '' : `<div class="callout callout-warn">${T('Measuring needs the microphone, and browsers allow it only over HTTPS: switch it on under System > HTTPS. Filters can still be entered by hand.', 'Messen braucht das Mikrofon, und Browser geben es nur über HTTPS frei: unter System > HTTPS einschalten. Filter lassen sich auch von Hand eintragen.')}</div>`}
    ${sw('rq-on', e.roomOn, 'Room correction on', 'Raumkorrektur an')}
    <div class="list" id="rq-bands">${roomBandsHTML(bands)}</div>
    <div class="row"><button class="btn btn-outline btn-sm" id="rq-add" ${bands.length >= 6 ? 'disabled' : ''}>${ico('plus')}${T('Add filter', 'Filter hinzufügen')}</button>
      <button class="btn btn-accent btn-sm" id="rq-save">${ico('save')}${T('Save', 'Speichern')}</button></div>
    <p class="small">${T('1. Usual listening volume. 2. Phone at ear height at your seat, room quiet. 3. Measure; 2 or 3 positions make it more reliable.', '1. Übliche Lautstärke. 2. Handy in Ohrhöhe am Sitzplatz, Raum ruhig. 3. Messen; 2 oder 3 Positionen machen es verlässlicher.')}</p>
    <div class="row"><button class="btn btn-outline btn-sm" id="rq-measure" ${window.isSecureContext && navigator.mediaDevices ? '' : 'disabled'}>${ico('wave')}${T('Measure position', 'Position messen')} ${roomCurves.length + 1}</button>
      ${roomCurves.length ? `<button class="btn btn-outline btn-sm" id="rq-reset">${T('Discard measurements', 'Messungen verwerfen')}</button>` : ''}</div>
    <div id="rq-result">${roomResultHTML()}</div></div>`;
}
function chartSVG(lines) {
  const W = 600, H = 200, x = f => Math.log10(f / 20) / 3 * W, y = d => H / 2 - d * (H / 2) / 15;
  const grid = [50, 100, 200, 500, 1000, 2000, 5000, 10000].map(f => `<line class="chart-grid" x1="${x(f)}" x2="${x(f)}" y1="0" y2="${H}"/><text class="chart-label" x="${x(f) + 3}" y="${H - 4}">${f >= 1000 ? f / 1000 + 'k' : f}</text>`).join('')
    + [-10, 10].map(d => `<line class="chart-grid" x1="0" x2="${W}" y1="${y(d)}" y2="${y(d)}"/><text class="chart-label" x="3" y="${y(d) - 3}">${d > 0 ? '+' : ''}${d} dB</text>`).join('');
  const pl = (pts, cls) => `<polyline class="${cls}" points="${pts.filter(p => p.hz >= 20 && p.hz <= 20000).map(p => `${x(p.hz).toFixed(1)},${y(Math.max(-15, Math.min(15, p.db))).toFixed(1)}`).join(' ')}"/>`;
  return `<svg class="chart" viewBox="0 0 ${W} ${H}" role="img" aria-label="${tt('Frequency response', 'Frequenzgang')}"><line class="chart-zero" x1="0" x2="${W}" y1="${y(0)}" y2="${y(0)}"/>${grid}${lines.map(l => pl(l[0], l[1])).join('')}</svg>`;
}
function roomResultHTML() {
  if (!roomSuggest) return '';
  const s = roomSuggest;
  return `${chartSVG([[s.before, 'chart-before'], [s.after, 'chart-after']])}
    <p class="small"><span class="chart-key chart-before"></span>${T('measured', 'gemessen')} (${roomCurves.length} ${tt('position(s)', 'Position(en)')}) <span class="chart-key chart-after"></span>${T('with the suggested filters', 'mit den vorgeschlagenen Filtern')}</p>
    ${s.warn ? `<div class="callout callout-warn">${s.warn}</div>` : ''}
    <p class="mono small">${s.bands.length ? s.bands.map(b => `${b.hz} Hz ${b.db} dB Q ${b.q}`).join(' · ') : T('No boom found - nothing to correct.', 'Kein Dröhnen gefunden - nichts zu korrigieren.')}</p>
    ${s.bands.length ? `<div class="row"><button class="btn btn-accent btn-sm" id="rq-apply">${T('Use these filters', 'Diese Filter übernehmen')}</button></div>` : ''}`;
}
function collectRoom() {
  draft.room = $$('#rq-bands [data-rb]').map(el => ({ hz: +$('.rb-hz', el).value || 100, db: +$('.rb-db', el).value || 0, q: +$('.rb-q', el).value || 1 }));
  return draft.room;
}
// Mikrofon aufnehmen: mittlere Leistung je FFT-Bin über secs Sekunden
async function capturePower(an, secs) {
  const n = an.frequencyBinCount, acc = new Float64Array(n), buf = new Float32Array(n);
  let k = 0;
  const end = performance.now() + secs * 1000;
  while (performance.now() < end) {
    await new Promise(r => setTimeout(r, 120));
    an.getFloatFrequencyData(buf);
    for (let i = 0; i < n; i++) acc[i] += Math.pow(10, buf[i] / 10);
    k++;
  }
  for (let i = 0; i < n; i++) acc[i] /= Math.max(1, k);
  return acc;
}
async function measureRoom() {
  if (roomBusy) return;
  roomBusy = true;
  const btn = $('#rq-measure'), say = m => { if (btn) btn.textContent = m; };
  let stream = null, ctx = null;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: false, noiseSuppression: false, autoGainControl: false } });
    ctx = new (window.AudioContext || window.webkitAudioContext)();
    const an = ctx.createAnalyser(); an.fftSize = 32768; an.smoothingTimeConstant = 0;
    ctx.createMediaStreamSource(stream).connect(an);
    const binHz = ctx.sampleRate / an.fftSize;
    say(tt('Quiet please …', 'Bitte Ruhe …'));
    const noise = RoomEQ.smooth(binHz, await capturePower(an, 2));
    await api('/api/measure/start', 'POST', { seconds: 12 });
    say(tt('Measuring …', 'Misst …'));
    await new Promise(r => setTimeout(r, 1500));
    const curve = RoomEQ.smooth(binHz, await capturePower(an, 8));
    await api('/api/measure/stop', 'POST', {});
    const snr = RoomEQ.snr(curve, noise);
    roomCurves.push(curve); roomNoise = noise;
    roomSuggest = RoomEQ.suggest(RoomEQ.average(roomCurves));
    roomSuggest.warn = snr < 10 ? tt(`Only ${snr.toFixed(0)} dB above the room noise: turn the speaker up and measure again.`, `Nur ${snr.toFixed(0)} dB über dem Raumgeräusch: lauter stellen und neu messen.`) : '';
  } catch (e) {
    api('/api/measure/stop', 'POST', {}).catch(() => {});
    toast(e.message || String(e), 'error');
  } finally {
    if (stream) stream.getTracks().forEach(t => t.stop());
    if (ctx) ctx.close();
    roomBusy = false;
    collectRoomSafe(); render();
  }
}
const collectRoomSafe = () => { if ($('#rq-bands')) collectRoom(); };
function bindRoom() {
  const saveRoom = async () => { collectRoom(); await api('/api/settings/eq', 'PUT', { ...eqBody(), roomOn: swVal('rq-on'), room: draft.room }); delete draft.room; await loadCfg(); };
  $('#rq-add').onclick = () => { collectRoom(); draft.room.push({ hz: 100, db: -3, q: 4 }); dirty = true; render(); };
  const filters = { get: () => draft.room, keep: collectRoom, box: '#rq-bands', entry: 'data-rb', saver: 'rq-save' };
  $$('[data-rbdel]').forEach(b => b.onclick = () => removeEntry(filters, +b.dataset.rbdel, tt('Filter', 'Filter')));
  saver('rq-save', saveRoom, tt('Saved', 'Gespeichert'));
  $('#rq-measure').onclick = () => measureRoom();
  const r = $('#rq-reset'); if (r) r.onclick = () => { roomCurves = []; roomSuggest = null; render(); };
  const ap = $('#rq-apply'); if (ap) ap.onclick = () => act(async () => { draft.room = roomSuggest.bands.slice(0, 6); $('#rq-bands').innerHTML = roomBandsHTML(draft.room); $('#rq-on').setAttribute('aria-checked', 'true'); await saveRoom(); }, tt('Room correction on', 'Raumkorrektur an'));
}

// ---------------------------------------------------------------- Klänge
let soundsData = null, soundsBusy = false;
// Wo die Klänge genauer beschrieben sind als sonst (core.js, toneLabel).
const TONES = { chime: ['Chime (also briefing)', 'Gong (auch Briefing)'] };
function soundRowHTML(target, title, sub, replaced, canOriginal) {
  const t = esc(target);
  return `<div class="item"><div><div class="t">${title}${replaced ? ` <span class="pill" data-state="applied">${T('own', 'eigener')}</span>` : ''}</div><div class="s">${sub}</div></div>
    <div class="row"><button class="btn btn-outline btn-sm" data-snplay="${t}" aria-label="${tt('Play on the speaker', 'Auf dem Lautsprecher abspielen')}" title="${tt('Play on the speaker', 'Auf dem Lautsprecher abspielen')}">${ico('play')}</button>
      <label class="btn btn-outline btn-sm" title="${tt('Replace with a file (WAV, MP3, OGG, FLAC)', 'Durch eine Datei ersetzen (WAV, MP3, OGG, FLAC)')}">${ico('up')}${T('Replace', 'Ersetzen')}<input type="file" accept="audio/*,.wav,.mp3,.ogg,.flac" data-snup="${t}" hidden></label>
      ${replaced && canOriginal ? `<button class="btn btn-outline btn-sm" data-snreset="${t}">${T('Original', 'Original')}</button>` : ''}</div></div>`;
}
function soundsHTML() {
  const d = soundsData;
  return `<div class="card wide-card"><h3>${T('Sounds', 'Klänge')}</h3>
    <p>${!can('vendorSounds') ? T('Replace the tones of Leuchtfeuer (alarm, timer, chime …) with your own files. Uploads are converted to the format of the original; "Original" brings it back.', 'Die Töne von Leuchtfeuer (Wecker, Timer, Gong …) durch eigene Dateien ersetzen. Hochgeladenes wird ins Format des Originals gewandelt; „Original“ stellt es wieder her.') : T('Replace the speaker\'s own sounds (start, error, pairing … of the vendor software) and the tones of Leuchtfeuer with your own files. Uploads are converted to the format of the original; "Original" brings it back.', 'Die Klänge des Lautsprechers (Start, Fehler, Kopplung … der Hersteller-Software) und die Töne von Leuchtfeuer durch eigene Dateien ersetzen. Hochgeladenes wird ins Format des Originals gewandelt; „Original“ stellt es wieder her.')}</p>
    <h4 class="mono muted small">${T('LEUCHTFEUER TONES', 'TÖNE VON LEUCHTFEUER')}</h4>
    <div class="list">${d ? d.tones.map(x => soundRowHTML('tone:' + x.id, T(...(TONES[x.id] || toneLabel(x.id))), x.replaced ? `${x.seconds} s` : T('built in', 'eingebaut'), x.replaced, true)).join('') : `<p>${T('Loading …', 'Lädt …')}</p>`}</div>
    ${can('vendorSounds') ? `<h4 class="mono muted small">${T('SOUNDS OF THE SPEAKER', 'KLÄNGE DES LAUTSPRECHERS')}</h4>
    <p class="small">${T('Found on the speaker (WAV). Which one is the start or the error sound: listen. They take effect when the vendor software plays them next; at the latest after a restart.', 'Auf dem Lautsprecher gefunden (WAV). Welcher der Start- oder Fehlerton ist: anhören. Sie gelten, sobald die Hersteller-Software sie das nächste Mal spielt, spätestens nach einem Neustart.')}</p>
    <div class="list" id="sn-vendor">${d ? (d.vendor.map(v => soundRowHTML('vendor:' + v.path, esc(v.name), `${esc(v.path)} · ${v.format.rate} Hz · ${v.format.channels === 1 ? tt('mono', 'mono') : tt('stereo', 'stereo')} · ${v.seconds} s${v.replaced && !v.mounted ? ' · ' + tt('not mounted yet', 'noch nicht eingehängt') : ''}`, v.replaced, true)).join('') || `<p class="small">${T('No WAV sounds found.', 'Keine WAV-Klänge gefunden.')}</p>`) : ''}</div>
    <div class="row"><button class="btn btn-outline btn-sm" id="sn-scan">${ico('search')}${T('Search again', 'Neu suchen')}</button></div>` : ''}</div>`;
}
async function loadSounds(rescan) {
  try { soundsData = await api('/api/sounds' + (rescan ? '?rescan=1' : '')); } catch (e) { toast(e.message, 'error'); return; }
  if (route === 'settings' && !inFormFocus()) render(CHANGED.OUTSIDE);
}
function bindSounds() {
  if (!soundsData) loadSounds(false);
  $$('[data-snplay]').forEach(b => b.onclick = () => act(() => api('/api/sounds/play', 'POST', { target: b.dataset.snplay })));
  $$('[data-snreset]').forEach(b => b.onclick = () => act(async () => { await api('/api/sounds/reset', 'POST', { target: b.dataset.snreset }); await loadSounds(false); }, tt('Original restored', 'Original wiederhergestellt')));
  $$('[data-snup]').forEach(inp => inp.onchange = async () => {
    const f = inp.files[0]; if (!f || soundsBusy) return;
    soundsBusy = true;
    try {
      const r = await fetch('/api/sounds/upload?target=' + encodeURIComponent(inp.dataset.snup), { method: 'POST', headers: { 'Content-Type': f.type || 'application/octet-stream' }, body: f });
      const j = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(errMsg(j.error) || r.statusText);
      toast(tt('Replaced', 'Ersetzt'), 'ok'); await loadSounds(false);
    } catch (e) { toast(e.message, 'error'); }
    soundsBusy = false;
  });
  if ($('#sn-scan')) $('#sn-scan').onclick = () => act(() => loadSounds(true));
}

// Snapcast eingeschaltet, aber ohne Server wartet snapclient.sh nur: sagen, was fehlt
function snapHintHTML(group) {
  const on = (CFG.groups || []).some(g => g.group === 'snapcast' && g.enabled);
  if (group !== 'snapcast' || !on || CFG.device.snapcastServer) return '';
  return `<div class="s">${T('No Snapcast server entered:', 'Kein Snapcast-Server eingetragen:')} <a href="#/network">${T('Network > Names & discovery', 'Netzwerk > Namen & Erkennung')}</a></div>`;
}
function svcListHTML() {
  const st = Object.fromEntries((S.sys.services || []).map(v => [v.name, v]));
  return [...CFG.services.map(d => d.name), 'hook'].map(n => {
    const v = st[n] || {};
    const label = n === 'hook' ? T('Supervisor (hook)', 'Überwacher (Hook)') : esc(errMsg(v.title || n));
    const state = n === 'hook' ? '' : !v.enabled ? T('off', 'aus') : v.missing ? T(`not installed (needs ${v.requires})`, `nicht installiert (braucht ${v.requires})`) : v.failing ? T(`keeps failing (${v.fails}×), retry in ${v.waitSecs} s`, `fällt aus (${v.fails}×), neuer Versuch in ${v.waitSecs} s`) : v.running ? T('running', 'läuft') + (v.restarts ? ` · ${v.restarts}× ${tt('restarted', 'neu gestartet')}` : '') : T('not running', 'läuft nicht');
    const hint = snapHintHTML((CFG.services.find(d => d.name === n) || {}).group);
    return `<div class="item"><div><div class="t">${label}</div><div class="s">${n}${state ? ' · ' : ''}${state}</div>${hint}</div><div class="row"><button class="btn btn-outline btn-sm" data-log="${n}">${T('Log', 'Protokoll')}</button>${n === 'hook' || !v.running ? '' : `<button class="btn btn-outline btn-sm" data-rs="${n}" aria-label="${tt('Restart', 'Neu starten')}">${ico('restart')}</button>`}</div></div>`;
  }).join('');
}
function bindSvcList() {
  $$('[data-rs]').forEach(b => b.onclick = () => act(() => api('/api/services/restart', 'POST', { name: b.dataset.rs }), tt('Stopped, will restart within 30 s', 'Gestoppt, startet binnen 30 s neu')));
  $$('[data-log]').forEach(b => b.onclick = async () => {
    try { const r = await api('/api/logs?name=' + b.dataset.log); $('#logbox').textContent = r.log || '–'; $('#logbox').scrollTop = 1e9; } catch (e) { toast(e.message, 'error'); }
  });
}
// Klang wirkt sofort; der vorige Stand lässt sich zurückholen
let eqTimer = null, eqBefore = null;
function eqLive() {
  if (!eqBefore) eqBefore = eqBody();
  clearTimeout(eqTimer);
  eqTimer = setTimeout(async () => {
    const before = eqBefore; eqBefore = null;
    try {
      await api('/api/settings/eq', 'PUT', { ...eqBody(), bass: +$('#e-bass').value, treble: +$('#e-treb').value, loudness: swVal('e-loud'), night: swVal('e-night') });
      await loadCfg();
      toast(tt('Sound applied', 'Klang übernommen'), 'ok', { label: tt('Undo', 'Rückgängig'), fn: () => act(async () => { await api('/api/settings/eq', 'PUT', before); await loadCfg(); render(); }) });
    } catch (e) { toast(friendly(e.message), 'error'); }
  }, 350);
}
function bindSettings() {
  bindSw($('#view')); bindSeg($('#view'));
  $$('[data-sub]').forEach(b => b.onclick = () => { location.hash = '#/settings/' + b.dataset.sub; });
  const rng = (id) => { const el = $('#' + id); if (el) el.oninput = () => { $('#' + id + '-o').textContent = el.value; }; };
  if (setSub === 'sound') {
    rng('e-bass'); rng('e-treb');
    ['e-bass', 'e-treb'].forEach(id => $('#' + id).addEventListener('change', eqLive));
    ['e-loud', 'e-night'].forEach(id => $('#' + id).addEventListener('change', eqLive));
    $('#e-prev').onclick = () => act(() => api('/api/eq/preview', 'POST', {}), tt('Playing a short sample', 'Spielt eine kurze Hörprobe'));
    saver('q-save', async () => {
      const limits = {};
      CFG.sourceNames.forEach(n => { limits[n] = { max: +$(`.q-lmax[data-n="${n}"]`).value || 0, start: +$(`.q-lst[data-n="${n}"]`).value || 0, trimDB: +$(`.q-trim[data-n="${n}"]`).value || 0 }; });
      await api('/api/settings/sources', 'PUT', { policy: segVal('q-pol'), max: +$('#q-max').value || 0, duckDB: +$('#q-duck').value || 0, limits }); await loadCfg();
    }, tt('Saved', 'Gespeichert'));
    bindQuiet();
    bindRoom();
  }
  if (setSub === 'output') {
    bindOutput();
    saver('s-save', async () => {
      const name = $('#s-name').value, old = CFG.device.name;
      await api('/api/settings/device', 'PUT', { ...CFG.device, name, bluetoothPairing: segVal('s-bt') }); await loadCfg();
      if (name !== old) needsRestart(['DEVICE_NAME']);
    }, tt('Saved', 'Gespeichert'));
  }
  if (setSub === 'ring') {
    $('#l-test').onclick = () => act(() => api('/api/led/test', 'POST', {}));
    rng('v-bri');
    $('#v-rgb').oninput = () => $$('#v-col button').forEach(x => x.setAttribute('aria-pressed', x.dataset.v === 'custom'));
    $$('.ring-pick [data-led]').forEach(b => b.onclick = () => { $$('.ring-pick [data-led]').forEach(x => x.setAttribute('aria-checked', x === b)); $('#v-rot').value = b.dataset.led; $('#v-rot-o').textContent = b.dataset.led; });
    saver('v-save', async () => {
      const h = $('#v-rgb').value, rgb = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16));
      await api('/api/settings/viz', 'PUT', { mode: segVal('v-mode'), color: segVal('v-col'), rgb, brightness: +$('#v-bri').value, rotate: +$('#v-rot').value || 0, timerRing: swVal('v-timer') }); await loadCfg();
    }, tt('Saved', 'Gespeichert'));
  }
  if (setSub === 'sounds') bindSounds();
  if (setSub === 'services') {
    CFG.groups.forEach(g => { const el = $('#g-' + g.group); el.onchange = () => act(async () => { await api('/api/services/group', 'POST', { group: g.group, enabled: swVal('g-' + g.group) }); await loadCfg(); const sl = $('#svc-list'); if (sl) delete sl.dataset.sig; }, swVal('g-' + g.group) ? tt('Switched on, starts within 30 s', 'Eingeschaltet, startet binnen 30 s') : tt('Switched off', 'Ausgeschaltet')); });
    bindSvcList();
  }
  if (setSub === 'maint') {
    $('#b-file').onchange = async () => {
      const f = $('#b-file').files[0]; if (!f) return;
      if (!confirm(tt('Restore this backup? Settings, pairings and keys are replaced and all services restart.', 'Diese Sicherung zurückspielen? Einstellungen, Kopplungen und Schlüssel werden ersetzt, alle Dienste starten neu.'))) return;
      try { const r = await fetch('/api/restore', { method: 'POST', headers: { 'Content-Type': 'application/gzip' }, body: f }); const j = await r.json().catch(() => ({})); if (!r.ok) throw new Error(errMsg(j.error) || r.statusText); toast(tt('Restored, services restart', 'Wiederhergestellt, Dienste starten neu'), 'ok'); }
      catch (e) { toast(friendly(e.message), 'error'); }
    };
    const uc = $('#u-check');
    if (uc) uc.onclick = () => act(async () => {
      const r = await api('/api/update');
      $('#u-st').innerHTML = updHTML() + `<p class="mono small">${r.message ? esc(errMsg(r.message)) : r.available ? T('New version', 'Neue Version') + ': <b>' + esc(r.latest) + '</b>' : T('Up to date', 'Aktuell') + (r.latest ? ' (' + esc(r.latest) + ')' : '')}</p>${r.notes ? `<div class="log">${esc(r.notes)}</div>` : ''}`;
      $('#u-inst').classList.toggle('hidden', !r.available);
    });
    const ut = $('#u-trust');
    if (ut) ut.onclick = () => { if (confirm(tt('Trust this key for updates? Only packages signed with it can then be installed from here.', 'Diesem Schlüssel für Updates vertrauen? Von hier lassen sich dann nur damit signierte Pakete installieren.'))) act(async () => { await api('/api/update/trust-key', 'POST', {}); await refresh(); render(); }, tt('Key saved', 'Schlüssel gespeichert')); };
    if ($('#u-notice')) $('#u-notice').onchange = () => act(async () => { await api('/api/settings/update', 'PUT', { url: (CFG.settings.update || {}).url || '', noCheck: !swVal('u-notice') }); await loadCfg(); }, tt('Saved', 'Gespeichert'));
    const ui = $('#u-inst');
    if (ui) ui.onclick = () => { if (confirm(tt('Install the update now? All services restart; a failing update is rolled back automatically.', 'Update jetzt installieren? Alle Dienste starten neu; ein fehlerhaftes Update wird von selbst zurückgenommen.'))) act(() => api('/api/update/install', 'POST', {}), tt('Update is being installed', 'Update wird installiert')); };
    const uu = $('#u-up');
    if (uu) uu.onclick = async () => {
      const p = $('#u-pkg').files[0], g = $('#u-sig').files[0];
      if (!p || !g) { toast(tt('Choose package and .sig file', 'Paket und .sig-Datei wählen'), 'error'); return; }
      const fd = new FormData(); fd.append('file', p); fd.append('sig', await g.text());
      try { const r = await fetch('/api/update/upload', { method: 'POST', body: fd }); const j = await r.json().catch(() => ({})); if (!r.ok) throw new Error(errMsg(j.error) || r.statusText); toast(tt('Update is being installed', 'Update wird installiert'), 'ok'); }
      catch (e) { toast(friendly(e.message), 'error'); }
    };
    $('#u-back').onclick = () => { if (confirm(tt('Restore the version before the last update?', 'Den Stand vor dem letzten Update wiederherstellen?'))) act(() => api('/api/update/rollback', 'POST', {}), tt('Rolling back, services restart', 'Wird zurückgenommen, Dienste starten neu')); };
  }
}

function tickSettings() {
  const v = $('#v-st'); if (v) v.innerHTML = vizHTML();
  const sl = $('#svc-list'), sig = JSON.stringify(S.sys.services);
  if (sl && sl.dataset.sig !== sig) { sl.dataset.sig = sig; sl.innerHTML = svcListHTML(); bindSvcList(); }
  const u = $('#u-st'), us = JSON.stringify(S.update);
  if (u && u.dataset.sig !== us && !$('#u-inst:not(.hidden)')) { u.dataset.sig = us; u.innerHTML = updHTML(); }
}

PAGES.settings = {
  view: viewSettings, bind: bindSettings, tick: tickSettings,
  enter: sub => { setSub = SUBS.some(x => x[0] === sub) ? sub : (setSub || 'sound'); }, // Unterseite aus #/settings/<sub>
};
