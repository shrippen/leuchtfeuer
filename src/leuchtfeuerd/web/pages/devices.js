'use strict';
// Seite „devices“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

let peersData = null, peersAt = 0, group = null;
const groupPick = new Set(); // Adressen der gewählten Lautsprecher; bleibt, wenn die Seite neu zeichnet
const SECTIONS = { radio: ['Stations', 'Sender'], alarms: ['Alarms', 'Wecker'], buttons: ['Buttons', 'Tasten'], viz: ['Light ring', 'Leuchtring'], sources: ['Sources', 'Quellen'], quiet: ['Quiet hours', 'Ruhezeit'], eq: ['Sound', 'Klang'], holidays: ['Holidays', 'Feiertage'], timezone: ['Time zone', 'Zeitzone'], briefing: ['Briefing', 'Briefing'], homeAssistant: ['Home Assistant (API)', 'Home Assistant (API)'], mqtt: ['MQTT', 'MQTT'], syslog: ['Syslog', 'Syslog'], wifi: ['Wi-Fi guard', 'WLAN-Wächter'] };
// verständlicher Grund, die technische Meldung nur im title
function peerErrorHTML(p) {
  if (!p.error) return '';
  const msg = errMsg(p.error);
  return ` · <span title="${esc(msg)}">${esc(hintOf(msg) || msg)}</span>`;
}
function peersHTML() {
  if (!peersData) return `<p>${T('Loading …', 'Lädt …')}</p>`;
  // Text und darunter die Knöpfe: neben drei Knöpfen wird die Zeile am Handy zur schmalen Spalte
  return peersData.peers.map((p, i) => `<div class="item" data-key="${esc(p.url)}"><div class="stack"><div><div class="t">${esc(p.name)} <span class="pill" data-state="${p.online ? 'applied' : 'pending'}">${p.online ? T('online', 'erreichbar') : T('offline', 'nicht erreichbar')}</span></div>
      <div class="s">${esc(p.url)}${p.online ? ` · ${esc(p.version)} · ${p.muted ? tt('muted', 'stumm') : p.volume + ' %'} · ${p.tempC} °C${p.playing ? ' · ' + esc(p.playing) : ''}` : peerErrorHTML(p)}</div></div>
    <div class="row"><button class="btn btn-outline btn-sm" data-pstop="${i}" ${p.online ? '' : 'disabled'}${named(tt('Stop everything', 'Alles stoppen'), p.name)}>${ico('stop')}</button>
      <button class="btn btn-outline btn-sm" data-pupd="${i}" ${p.online ? '' : 'disabled'}${named(tt('Update', 'Update'), p.name)}>${ico('down')}${T('Update', 'Update')}</button>
      <button class="btn btn-outline btn-sm" data-pdel="${i}"${named(tt('Remove', 'Entfernen'), p.name)}>${ico('trash')}</button></div></div></div>`).join('') || `<p>${T('No other speaker added yet.', 'Noch kein anderer Lautsprecher eingetragen.')}</p>`;
}
// Gescheitertes Anlegen bleibt an der Karte stehen, bis neu versucht oder die Auswahl geändert wird
let groupError = '', groupErrorSaid = false;
function groupErrorHTML() {
  if (!groupError) return '';
  // role="alert" nur beim ersten Zeichnen: die Seite zeichnet alle 15 s neu, der Vorleser soll nicht jedes Mal rufen
  const role = groupErrorSaid ? '' : ' role="alert"';
  groupErrorSaid = true;
  return `<div class="callout callout-warn" id="gr-err"${role}>${esc(groupError)}</div>`;
}
function setGroupError(msg) {
  groupError = msg; groupErrorSaid = false;
  const box = $('#gr-err'); if (box && !msg) box.remove();
}
// Gruppe: dieser Lautsprecher spielt mit den gewählten gleichzeitig dasselbe
function groupHTML() {
  if (!group || !peersData) return `<p>${T('Loading …', 'Lädt …')}</p>`;
  const end = label => `<div class="row"><button class="btn btn-outline btn-sm" id="gr-leave">${ico('stop')}${label}</button></div>`;
  if (group.role === 'lead') {
    return `<p>${T('This speaker leads: what plays here plays on all of them. Volume, alarms and announcements stay per room.', 'Dieser Lautsprecher leitet: Was hier spielt, spielt auf allen. Lautstärke, Wecker und Durchsagen bleiben je Raum.')}</p>
      <div class="list">${group.members.map(m => `<div class="item"><div class="t">${esc(m.name)} <span class="pill" data-state="${m.online ? 'applied' : 'pending'}">${m.online ? T('connected', 'verbunden') : T('connecting …', 'verbindet …')}</span></div></div>`).join('')}</div>
      ${end(T('Dissolve group', 'Gruppe auflösen'))}`;
  }
  if (group.role === 'member') {
    return `<p>${T(`Plays what <b>${esc(group.leader)}</b> plays. Choose the music there.`, `Spielt, was <b>${esc(group.leader)}</b> spielt. Die Musik dort wählen.`)}</p>${end(T('Leave group', 'Gruppe verlassen'))}`;
  }
  if (!group.canJoin) return `<p>${T('Groups need the program <code>snapclient</code>, which is not installed here.', 'Gruppen brauchen das Programm <code>snapclient</code>; es ist hier nicht installiert.')}</p>`;
  if (!peersData.peers.length) return `<p>${T('Add another speaker first.', 'Zuerst einen anderen Lautsprecher eintragen.')}</p>`;
  const me = esc(CFG.device.name);
  return `<p>${T(`This speaker (“${me}”) leads: the chosen ones play the same music at the same time. Music that is playing stops; start it again here.`, `Dieser Lautsprecher („${me}“) führt: Die gewählten spielen gleichzeitig dieselbe Musik. Laufende Musik endet dabei; danach hier neu starten.`)}</p>
    <div class="chips">${peersData.peers.map((p, i) => `<button type="button" class="chip is-filter gr-peer" data-i="${i}" data-key="group ${esc(p.url)}" aria-pressed="${groupPick.has(p.url)}" ${p.online ? '' : 'disabled'}>${esc(p.name)}</button>`).join('')}</div>
    <div class="row"><button class="btn btn-accent btn-sm" id="gr-create">${ico('play')}${T('Play together', 'Gemeinsam spielen')}</button></div>`;
}
function bindGroup() {
  const again = () => loadPeers(true);
  if ($('#gr-leave')) $('#gr-leave').onclick = () => act(async () => { setGroupError(''); await api('/api/group/leave', 'POST', {}); await again(); }, tt('Group left', 'Gruppe beendet'));
  $$('.gr-peer').forEach(b => b.onclick = () => {
    const url = peersData.peers[+b.dataset.i].url;
    if (!groupPick.delete(url)) groupPick.add(url);
    setGroupError('');
    b.setAttribute('aria-pressed', groupPick.has(url));
  });
  if (!$('#gr-create')) return;
  $('#gr-create').onclick = () => {
    const members = peersData.peers.filter(p => p.online && groupPick.has(p.url)).map(p => p.url);
    if (!members.length) { toast(tt('Choose at least one speaker', 'Mindestens einen Lautsprecher wählen'), 'error'); return; }
    setGroupError('');
    act(async () => {
      try { await api('/api/group/create', 'POST', { members }); }
      catch (e) { setGroupError(friendly(e.message)); throw e; }
      finally { await again(); }
    }, tt('Playing together', 'Spielen jetzt gemeinsam'));
  };
}
function viewDevices() {
  const found = peersData ? peersData.found.filter(f => !f.known) : [];
  return `<div class="grid">
  <div class="card" data-tier="yellow"><h3>${T('Speakers', 'Lautsprecher')}</h3>
    <p>${T('Other Leuchtfeuer speakers in the network: state at a glance, copy settings, start updates. Each one is added with one of its API keys (there: System > API keys, scope "full").', 'Andere Leuchtfeuer im Netz: Zustand auf einen Blick, Einstellungen kopieren, Updates anstoßen. Eingetragen wird jedes mit einem seiner API-Schlüssel (dort: System > API-Schlüssel, Umfang „voll“).')}</p>
    <div class="list" id="pe-list">${peersHTML()}</div>
    <div class="row"><button class="btn btn-outline btn-sm" id="pe-upd-all" ${peersData && peersData.peers.some(p => p.online) ? '' : 'disabled'}>${ico('down')}${T('Update all', 'Alle aktualisieren')}</button></div></div>
  <div class="card" data-tier="yellow"><h3>${T('Group', 'Gruppe')}</h3>${groupErrorHTML()}${groupHTML()}</div>
  <div class="card" data-tier="cyan"><h3>${T('Copy settings', 'Einstellungen kopieren')}</h3>
    <p>${T('Copies the chosen sections of this speaker to the others (device name, password and voice assistant stay).', 'Kopiert die gewählten Bereiche dieses Lautsprechers auf die anderen (Gerätename, Passwort und Sprachassistent bleiben).')}</p>
    <div class="chips">${(CFG.copySections || []).map(k => `<button type="button" class="chip is-filter pe-sec" data-s="${k}" aria-pressed="${['radio', 'alarms', 'eq'].includes(k)}">${T(...(SECTIONS[k] || [k, k]))}</button>`).join('')}</div>
    <div class="field"><label for="pe-target">${T('To', 'Nach')}</label><select class="select" id="pe-target"><option value="*">${tt('all online speakers', 'alle erreichbaren Lautsprecher')}</option>${peersData ? peersData.peers.map(p => `<option value="${esc(p.url)}">${esc(p.name)}</option>`).join('') : ''}</select></div>
    <div class="row"><button class="btn btn-accent btn-sm" id="pe-copy">${ico('copy')}${T('Copy', 'Kopieren')}</button></div></div>
  <div class="card"><h3>${T('Add speaker', 'Lautsprecher eintragen')}</h3>
    ${found.length ? `<p>${T('Found in the network:', 'Im Netz gefunden:')}</p><div class="list">${found.map(f => `<div class="item"><div><div class="t">${esc(f.name)}</div><div class="s">${esc(f.url)} · ${esc(f.version)}</div></div><button class="btn btn-outline btn-sm" data-pfill="${esc(f.url)}" data-pname="${esc(f.name)}">${T('Use', 'Übernehmen')}</button></div>`).join('')}</div>` : `<p class="small">${T('None found automatically (the router may not pass mDNS on). Enter the address by hand.', 'Keiner automatisch gefunden (der Router reicht mDNS evtl. nicht weiter). Adresse von Hand eintragen.')}</p>`}
    ${fld('pe-url', 'Address', 'Adresse', '', `placeholder="http://${tt('kitchen', 'kueche')}.lan"`)}${fld('pe-name', 'Name (optional)', 'Name (optional)', '')}
    <div class="field"><label for="pe-tok">${T('API key of that speaker', 'API-Schlüssel dieses Lautsprechers')}</label><input class="input" id="pe-tok" type="password" autocomplete="off" placeholder="lf_…"></div>
    <div class="row"><button class="btn btn-accent btn-sm" id="pe-add">${ico('plus')}${T('Add', 'Eintragen')}</button></div></div></div>`;
}
async function loadPeers(force) {
  if (!force && peersData && Date.now() - peersAt < 15000) return;
  try { [peersData, group] = await Promise.all([api('/api/peers'), api('/api/group')]); peersAt = Date.now(); } catch (e) { toast(e.message, 'error'); peersData = { peers: [], found: [] }; }
  if (route === 'devices' && !inFormFocus()) render(CHANGED.OUTSIDE);
}
function bindDevices() {
  if (!peersData) loadPeers(true);
  bindGroup();
  $$('.pe-sec').forEach(b => b.onclick = () => b.setAttribute('aria-pressed', b.getAttribute('aria-pressed') !== 'true'));
  const P = () => (peersData ? peersData.peers : []);
  $$('[data-pstop]').forEach(b => b.onclick = () => act(() => api('/api/peers/action', 'POST', { url: P()[+b.dataset.pstop].url, action: 'stop_all' })));
  $$('[data-pupd]').forEach(b => b.onclick = () => { if (confirm(tt('Start the update on this speaker?', 'Update auf diesem Lautsprecher starten?'))) act(() => api('/api/peers/update', 'POST', { url: P()[+b.dataset.pupd].url }), tt('Update started', 'Update gestartet')); });
  $$('[data-pdel]').forEach(b => b.onclick = () => act(async () => { await api('/api/peers/delete', 'POST', { url: P()[+b.dataset.pdel].url }); await loadPeers(true); }));
  $('#pe-upd-all').onclick = () => { if (confirm(tt('Start the update on all reachable speakers?', 'Update auf allen erreichbaren Lautsprechern starten?'))) act(async () => { for (const p of P().filter(x => x.online)) await api('/api/peers/update', 'POST', { url: p.url }); }, tt('Updates started', 'Updates gestartet')); };
  $('#pe-copy').onclick = () => {
    const sections = $$('.pe-sec[aria-pressed="true"]').map(b => b.dataset.s), to = $('#pe-target').value;
    if (!sections.length) { toast(tt('Choose at least one section', 'Mindestens einen Bereich wählen'), 'error'); return; }
    const targets = to === '*' ? P().filter(p => p.online).map(p => p.url) : [to];
    act(async () => { for (const u of targets) await api('/api/peers/copy', 'POST', { url: u, sections }); }, tt('Copied', 'Kopiert'));
  };
  $$('[data-pfill]').forEach(b => b.onclick = () => { $('#pe-url').value = b.dataset.pfill; $('#pe-name').value = b.dataset.pname; $('#pe-tok').focus(); });
  $('#pe-add').onclick = () => act(async () => { await api('/api/peers/add', 'POST', { url: $('#pe-url').value.trim(), name: $('#pe-name').value.trim(), token: $('#pe-tok').value.trim() }); await loadPeers(true); }, tt('Added', 'Eingetragen'));
}

PAGES.devices = { view: viewDevices, bind: bindDevices, tick: () => loadPeers(false) };
