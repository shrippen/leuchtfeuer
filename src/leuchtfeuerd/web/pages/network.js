'use strict';
// Seite „network“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

function wifiLiveHTML() {
  const w = S.wifi;
  return `<div class="grid kpis" style="margin:0 0 .8rem"><div class="kpi"><b>${esc(w.ssid || '–')}</b><span>SSID</span></div>
      ${kpi(band(w.freq), 'Band', 'Band')}${kpi((w.rssi || '–') + ' dBm', 'Signal', 'Signal')}${kpi(w.lossPct + ' %', 'Loss', 'Verlust')}${kpi(Math.round(w.rttMs) + ' ms', 'Round trip', 'Laufzeit')}</div>
    <p class="mono small">BSSID ${esc(w.bssid || '–')} · ${T('router', 'Router')} ${esc(w.gateway || '–')} · ${w.good ? T('connection good', 'Verbindung gut') : T('connection poor', 'Verbindung schlecht')}</p>`;
}
// Stufen des WLAN-Wächters statt vier Zahlen; die Zahlen stehen unter „Erweitert“
const WLEVELS = [['sensitive', 'Sensitive', 'Empfindlich', { intervalSec: 10, lossPct: 10, rttMs: 80, penaltyMins: 60 }],
  ['normal', 'Normal', 'Normal', { intervalSec: 20, lossPct: 20, rttMs: 150, penaltyMins: 30 }],
  ['relaxed', 'Relaxed', 'Gelassen', { intervalSec: 30, lossPct: 35, rttMs: 300, penaltyMins: 15 }]];
const wLevel = c => (WLEVELS.find(([, , , v]) => Object.keys(v).every(k => +c[k] === v[k])) || ['custom'])[0];
// jede Zeile steht im Protokoll in beiden Sprachen
const wifiLog = log => (log || []).map(errMsg).join('\n') || tt('Nothing to report.', 'Nichts zu melden.');
function viewNetwork() {
  const w = S.wifi, c = CFG.settings.wifi, d = CFG.device;
  return `<div class="grid">
  <div class="card" data-tier="cyan"><h3>${T('Wi-Fi guard', 'WLAN-Wächter')}</h3>
    <div id="w-live">${wifiLiveHTML()}</div>
    <p>${T('Measures the real quality to the router. If it stays poor, the speaker switches to another access point of the same network and avoids the poor one for a while.', 'Misst die tatsächliche Qualität zum Router. Bleibt sie schlecht, wechselt der Lautsprecher zu einem anderen Access Point desselben Netzes und meidet den schlechten eine Weile.')}</p>
    ${sw('w-en', c.enabled, 'Guard enabled', 'Wächter aktiv')}${sw('w-5', c.prefer5GHz, 'Prefer 5 GHz', '5 GHz bevorzugen')}${sw('w-dry', c.dryRun, 'Dry run (log only, do not switch)', 'Probelauf (nur protokollieren, nicht wechseln)')}
    <div class="field"><span class="field-label">${T('How quickly it switches', 'Wie schnell er wechselt')}</span>${seg('w-lvl', WLEVELS.map(([k, en, de]) => [k, en, de]).concat(wLevel(c) === 'custom' ? [['custom', 'Own values', 'Eigene Werte']] : []), wLevel(c))}</div>
    <details class="fold"><summary>${T('Advanced', 'Erweitert')}</summary>
    <div class="alarm">${fld('w-int', 'Check every (seconds)', 'Prüfen alle (Sekunden)', c.intervalSec, 'type="number" min="10" max="600"')}${fld('w-loss', 'Poor from loss %', 'Schlecht ab Verlust %', c.lossPct, 'type="number" min="1" max="100"', 'loss')}
      ${fld('w-rtt', 'Poor from round trip (ms)', 'Schlecht ab Laufzeit (ms)', c.rttMs, 'type="number" min="20" max="5000"', 'rtt')}${fld('w-pen', 'Avoid a poor AP for (minutes)', 'Schlechten AP meiden (Minuten)', c.penaltyMins, 'type="number" min="1" max="1440"')}</div></details>
    <div class="row"><button class="btn btn-accent btn-sm" id="w-save">${ico('save')}${T('Save', 'Speichern')}</button>
      <button class="btn btn-outline btn-sm" id="w-scan">${ico('test')}${T('Find access points', 'Access Points suchen')}</button></div>
    <div class="list" id="w-aps"></div></div>
  <div class="card"><h3>${T('Guard log', 'Wächter-Protokoll')}</h3><div class="log" id="w-log">${esc(wifiLog(w.log))}</div></div>
  <div class="card"><h3>${T('Names & discovery', 'Namen & Erkennung')}</h3>
    ${can('dhcpName') ? fld('d-host', 'DHCP host name (router lists it as name.lan)', 'DHCP-Hostname (der Router führt ihn als name.lan)', d.dhcpHostname, '', 'dhcp') : fld('d-host', 'Host name for certificate and syslog', 'Rechnername für Zertifikat und Syslog', d.dhcpHostname)}
    ${fld('d-ss', 'Music Assistant for Sendspin (host:8927, empty = find automatically)', 'Music Assistant für Sendspin (host:8927, leer = automatisch finden)', d.sendspinServer, 'placeholder="192.168.1.20:8927"', 'sendspin')}
    <div class="row"><button type="button" class="btn btn-outline btn-sm" id="d-ss-find" data-nodirty>${ico('search')}${T('Find Music Assistant', 'Music Assistant suchen')}</button></div><div id="d-ss-found"></div>
    ${fld('d-snap', 'Snapcast server (name or IP address, port optional)', 'Snapcast-Server (Name oder IP-Adresse, Port wahlweise)', d.snapcastServer, 'placeholder="192.168.1.20"')}
    <div class="row"><button class="btn btn-accent btn-sm" id="d-save">${ico('save')}${T('Save', 'Speichern')}</button></div></div></div>`;
}
function bindNetwork() {
  bindSw($('#view'));
  $('#w-lvl').addEventListener('change', () => { const l = WLEVELS.find(x => x[0] === segVal('w-lvl')); if (l) Object.entries({ intervalSec: 'w-int', lossPct: 'w-loss', rttMs: 'w-rtt', penaltyMins: 'w-pen' }).forEach(([k, id]) => { $('#' + id).value = l[3][k]; }); });
  $('#d-ss-find').onclick = () => discoverInto('sendspin', $('#d-ss-found'), f => { $('#d-ss').value = f.host + ':' + f.port; markDirtyIds(['d-save']); });
  saver('w-save', async () => {
    await api('/api/settings/wifi', 'PUT', { enabled: swVal('w-en'), prefer5GHz: swVal('w-5'), dryRun: swVal('w-dry'), intervalSec: +$('#w-int').value, lossPct: +$('#w-loss').value, rttMs: +$('#w-rtt').value, penaltyMins: +$('#w-pen').value });
    await loadCfg();
  }, tt('Saved', 'Gespeichert'));
  $('#w-scan').onclick = async () => {
    const box = $('#w-aps'); box.innerHTML = `<p>${T('Scanning ...', 'Suche läuft ...')}</p>`;
    try {
      const aps = await api('/api/wifi/scan');
      box.innerHTML = aps.map(a => `<div class="item"><div><div class="t mono">${esc(a.bssid)} ${a.current ? `<span class="pill" data-state="applied">${T('connected', 'verbunden')}</span>` : ''}</div>
        <div class="s">${band(a.freq)} · ${a.rssi} dBm${a.avoidedMins ? ' · ' + tt('avoided for', 'gemieden noch') + ' ' + a.avoidedMins + ' min' : ''}</div></div>
        ${a.current ? '' : `<button class="btn btn-outline btn-sm" data-roam="${esc(a.bssid)}">${T('Switch', 'Wechseln')}</button>`}</div>`).join('') || `<p>${T('No access point of this network found.', 'Kein Access Point dieses Netzes gefunden.')}</p>`;
      $$('[data-roam]', box).forEach(b => b.onclick = () => act(() => api('/api/wifi/roam', 'POST', { bssid: b.dataset.roam }), tt('Switching ...', 'Wechsle ...')));
    } catch (e) { box.innerHTML = ''; toast(e.message, 'error'); }
  };
  saver('d-save', async () => {
    const ss = $('#d-ss').value.trim(), old = CFG.device.sendspinServer || '';
    const snap = $('#d-snap').value.trim(), oldSnap = CFG.device.snapcastServer || '';
    await api('/api/settings/device', 'PUT', { ...CFG.device, dhcpHostname: $('#d-host').value, sendspinServer: ss, snapcastServer: snap }); await loadCfg();
    if (ss !== old) needsRestart(['SENDSPIN_SERVER']);
    if (snap !== oldSnap) needsRestart(['SNAPCAST_SERVER']);
  }, tt('Saved', 'Gespeichert'));
}

function tickNetwork() {
  const e = $('#w-live'); if (e) e.innerHTML = wifiLiveHTML();
  const l = $('#w-log'); if (l) l.textContent = wifiLog(S.wifi.log);
}

PAGES.network = { view: viewNetwork, bind: bindNetwork, tick: tickNetwork };
