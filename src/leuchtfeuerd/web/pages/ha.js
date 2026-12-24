'use strict';
// Seite „ha“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

const mqttHTML = () => S.mqtt ? T('Connected to the MQTT broker.', 'Mit dem MQTT-Broker verbunden.') : T('Not connected.', 'Nicht verbunden.');
// hier angelegter Schlüssel, bis die Seite verlassen wird
let haKey = '';
// „Home Assistant“, bei vergebenem Namen „Home Assistant 2“ usw. (der Dienst lehnt doppelte ab)
function freeKeyName(base, taken) {
  const used = new Set(taken.map(n => n.toLowerCase()));
  let name = base;
  for (let i = 2; used.has(name.toLowerCase()); i++) { name = `${base} ${i}`; }
  return name;
}
const HA_KEY = 'Home Assistant';
async function createHAKey() {
  const taken = (await api('/api/tokens')).map(k => k.name), name = freeKeyName(HA_KEY, taken);
  if (name !== HA_KEY && !confirm(tt(`There is already a key “${HA_KEY}”. Create another one with full access, “${name}”?`, `Es gibt schon einen Schlüssel „${HA_KEY}“. Noch einen mit vollem Zugriff anlegen, „${name}“?`))) { return; }
  haKey = (await api('/api/tokens', 'POST', { name, scope: 'full' })).token;
  tokensList = null; // die Seite System lädt die Liste neu
  // nur diesen Kasten füllen: ungespeicherte Eingaben der anderen Karten bleiben
  $('#ha-key').innerHTML = newKeyHTML(haKey);
  bindNewKey(haKey);
}
function leaveHA(next) {
  stopMic();
  if (next !== 'ha') haKey = '';
}
const peerFieldHTML = V => fld('vo-peer', 'Address of Home Assistant', 'Adresse von Home Assistant', V.peer || '', 'autocomplete="off" placeholder="192.168.1.10"', 'peer');
function viewHA() {
  const m = CFG.settings.mqtt, H = CFG.settings.homeAssistant || {}, V = CFG.settings.voice || {};
  return `<div class="grid">
  <div class="card" data-tier="yellow"><h3>${T('Integration', 'Integration')}</h3>
    <p>${T('The Leuchtfeuer integration for Home Assistant (folder custom_components/leuchtfeuer, also via HACS) finds the speaker by itself and offers a real media player, buttons and sensors. It needs an API key with scope "full" (all keys: System > API keys).', 'Die Leuchtfeuer-Integration für Home Assistant (Ordner custom_components/leuchtfeuer, auch über HACS) findet den Lautsprecher von selbst und bietet einen echten Mediaplayer, Knöpfe und Sensoren. Sie braucht einen API-Schlüssel mit Umfang „voll“ (alle Schlüssel: System > API-Schlüssel).')}</p>
    <p>${T('MQTT (below) keeps working in addition.', 'MQTT (unten) funktioniert weiterhin zusätzlich.')}</p>
    <div class="row"><button type="button" class="btn btn-outline btn-sm" id="ha-key-add" data-nodirty>${ico('key')}${T('Create API key', 'API-Schlüssel anlegen')}</button></div>
    <div id="ha-key">${newKeyHTML(haKey)}</div></div>
  <div class="card" data-tier="cyan"><h3>${T('Voice assistant (Assist)', 'Sprachassistent (Assist)')}${hp('wyoming')}</h3>
    <p>${T('The speaker becomes a voice satellite for Home Assistant (Wyoming protocol, port 10700). Home Assistant finds it in the Wyoming integration. Wake word, speech recognition and answers come from Home Assistant.', 'Der Lautsprecher wird ein Sprach-Satellit für Home Assistant (Wyoming-Protokoll, Port 10700). Home Assistant findet ihn in der Wyoming-Integration. Aktivierungswort, Spracherkennung und Antworten kommen von Home Assistant.')}</p>
    <div id="vo-st">${voiceHTML(false)}</div>
    ${sw('vo-en', V.enabled, 'Enabled', 'Aktiv')}${sw('vo-mute', V.muted, 'Microphone off', 'Mikrofon aus')}
    <div class="field"><span class="field-label">${T('Listening', 'Zuhören')}</span>${seg('vo-mode', [['wake', 'Wake word (Home Assistant)', 'Aktivierungswort (Home Assistant)'], ['button', 'Only after a button press', 'Nur nach Tastendruck']], V.mode || 'wake')}</div>
    <div class="alarm">${micFieldHTML(V.mic || '')}
      ${fld('vo-area', 'Area (Home Assistant)', 'Bereich (Home Assistant)', V.area || '', 'list="ha-areas" autocomplete="off"', 'area')}
      ${peerFieldHTML(V)}
      ${fld('vo-duck', 'Lower music meanwhile (dB)', 'Musik solange absenken (dB)', V.duckDB ?? 20, 'type="number" min="0" max="40"', 'duck')}
      <div class="field wide" data-nodirty><span class="field-label">${T('Microphone level', 'Mikrofonpegel')}</span><div class="row"><div class="progress-bar" style="flex:1 1 6rem" aria-hidden="true"><i id="mic-bar" style="width:0%"></i></div><span class="mono small" id="mic-db">${T('not measured', 'nicht gemessen')}</span>
        <button type="button" class="btn btn-outline btn-sm" id="mic-chk">${ico('mic')}${micPoll ? T('Stop', 'Stopp') : T('Check level', 'Pegel prüfen')}</button></div></div>
      ${fld('vo-port', 'Port', 'Port', V.port || 10700, 'type="number" min="1024" max="65535"')}</div>
    <p class="small">${T('No echo cancellation: while it answers, the microphone sends silence. Map the action "Voice assistant: listen" to a button for push-to-talk.', 'Keine Echounterdrückung: Während der Antwort schickt das Mikrofon Stille. Für Drücken-und-Sprechen die Aktion „Sprachassistent: zuhören“ auf eine Taste legen.')}</p>
    <div class="row"><button class="btn btn-accent btn-sm" id="vo-save">${ico('save')}${T('Save', 'Speichern')}</button><button class="btn btn-outline btn-sm" id="vo-listen">${ico('mic')}${T('Listen now', 'Jetzt zuhören')}</button></div></div>
  <div class="card"><h3>${T('Home Assistant for the speaker', 'Home Assistant für den Lautsprecher')}</h3>
    <p>${T('So that the briefing can speak (text-to-speech) and read templates, the speaker needs the address of Home Assistant and a long-lived access token (profile > security; for templates of an administrator).', 'Damit das Briefing sprechen (Sprachausgabe) und Vorlagen lesen kann, braucht der Lautsprecher die Adresse von Home Assistant und ein langlebiges Zugriffstoken (Profil > Sicherheit; für Vorlagen von einem Administrator).')}</p>
    ${fld('ha-url', 'Address', 'Adresse', H.url || '', 'placeholder="http://homeassistant.local:8123"')}
    <div class="row"><button type="button" class="btn btn-outline btn-sm" id="ha-find" data-nodirty>${ico('search')}${T('Find Home Assistant', 'Home Assistant suchen')}</button></div><div id="ha-found"></div>
    <div class="field"><label for="ha-tok">${T('Token', 'Token')}${hp('token')}</label><input class="input" id="ha-tok" type="password" autocomplete="off" placeholder="${tt('empty = keep', 'leer = behalten')}"></div>
    ${fld('ha-tts', 'Text-to-speech entity', 'Sprachausgabe-Entität', H.ttsEngine || '', 'list="ha-tts-list" autocomplete="off" placeholder="tts.piper"', 'tts')}
    <p class="small" id="ha-opt-st">${haOptsHTML()}</p>
    <datalist id="ha-tts-list">${(haOpts ? haOpts.tts : []).map(x => `<option value="${esc(x.id)}" label="${esc(x.name)}">`).join('')}</datalist>
    <datalist id="ha-areas">${(haOpts ? haOpts.areas : []).map(x => `<option value="${esc(x.name)}">`).join('')}</datalist>
    <div class="row"><button class="btn btn-accent btn-sm" id="ha-save">${ico('save')}${T('Save', 'Speichern')}</button><button type="button" class="btn btn-outline btn-sm" id="ha-test" data-nodirty>${ico('test')}${T('Test connection', 'Verbindung testen')}</button></div><p class="small" id="ha-test-res"></p></div>
  <div class="card"><h3>Home Assistant (MQTT)</h3>
    <p><span id="mq-st">${mqttHTML()}</span>
    ${T('Enter the broker that Home Assistant uses (Mosquitto add-on). The speaker then shows up automatically as a device with volume, mute, web radio, Bluetooth pairing, timers, alarm buttons, sensors (temperature, Wi-Fi, uptime) and button events.', 'Trage den Broker ein, den Home Assistant nutzt (Mosquitto-Add-on). Der Lautsprecher erscheint dann automatisch als Gerät mit Lautstärke, Stumm, Webradio, Bluetooth-Kopplung, Timern, Wecker-Tasten, Sensoren (Temperatur, WLAN, Laufzeit) und Tasten-Ereignissen.')}</p>
    ${sw('m-en', m.enabled, 'Enabled', 'Aktiv')}
    <div class="row"><button type="button" class="btn btn-outline btn-sm" id="m-find" data-nodirty>${ico('search')}${T('Find broker', 'Broker suchen')}</button></div><div id="m-found"></div>
    <div class="alarm">${fld('m-host', 'Broker host', 'Broker-Adresse', m.host || ((H.url || '').match(/\/\/([^:/]+)/) || [])[1] || '', 'placeholder="homeassistant.local"', 'broker')}${fld('m-port', 'Port', 'Port', m.port, 'type="number"')}
      ${fld('m-user', 'User', 'Benutzer', m.user)}<div class="field"><label for="m-pass">${T('Password', 'Passwort')}</label><input class="input" id="m-pass" type="password" autocomplete="new-password" placeholder="${tt('empty = keep', 'leer = behalten')}"></div>
      ${fld('m-disc', 'Discovery prefix', 'Präfix', m.discovery, 'placeholder="homeassistant"', 'discovery')}</div>
    ${sw('m-tls', m.tls, 'Encrypted (TLS, port 8883)', 'Verschlüsselt (TLS, Port 8883)')}${sw('m-ins', m.insecure, 'Accept self-signed broker certificate', 'Selbst signiertes Broker-Zertifikat annehmen')}
    <p>${can('ring') ? T('Also offered: the light ring as a light (colour, brightness, effects), announcements (text entity: audio address or chime / bell / beep), sleep timer, now playing, briefing and voice buttons.', 'Außerdem: der Leuchtring als Licht (Farbe, Helligkeit, Effekte), Durchsagen (Text-Entität: Audio-Adresse oder chime / bell / beep), Schlummertimer, „Läuft gerade“, Knöpfe für Briefing und Sprachassistent.') : T('Also offered: announcements (text entity: audio address or chime / bell / beep), sleep timer, now playing, briefing and voice buttons.', 'Außerdem: Durchsagen (Text-Entität: Audio-Adresse oder chime / bell / beep), Schlummertimer, „Läuft gerade“, Knöpfe für Briefing und Sprachassistent.')}</p>
    <div class="row"><button class="btn btn-accent btn-sm" id="m-save">${ico('save')}${T('Save', 'Speichern')}</button></div></div></div>`;
}
// Mikrofonpegel live: alle 0,8 s ein kurzer Pegel vom gewählten Gerät (oder aus der laufenden Aufnahme des Sprachassistenten)
let micPoll = null;
function startMic() {
  const tickMic = async () => {
    const dev = $('#vo-mic') ? ($('#vo-mic').value || $('#vo-mic-x').value.trim()) : '';
    try {
      const r = await api('/api/audio/level?dev=' + encodeURIComponent(dev));
      const bar = $('#mic-bar'), txt = $('#mic-db'); if (!bar) { stopMic(); return; }
      bar.style.width = Math.max(0, Math.min(100, (r.rms + 60) / 60 * 100)) + '%'; txt.textContent = r.rms <= -119 ? tt('silence', 'Stille') : r.rms.toFixed(0) + ' dBFS';
    } catch (e) { stopMic(); toast(friendly(e.message), 'error'); const b = $('#mic-chk'); if (b) b.innerHTML = ico('mic') + T('Check level', 'Pegel prüfen'); }
  };
  micPoll = setInterval(tickMic, 800); tickMic();
}
function stopMic() { clearInterval(micPoll); micPoll = null; }
// Auswahllisten: Aufnahmegeräte des Lautsprechers und (mit Adresse und Token) Sprachausgabe und Bereiche aus Home Assistant
let audioIns = null, haOpts = null, haOptsErr = '';
const haOptsHTML = () => !(CFG.settings.homeAssistant || {}).url ? T('Enter address and token below to choose entities and areas from Home Assistant.', 'Adresse und Token eintragen, dann lassen sich Entitäten und Bereiche aus Home Assistant auswählen.')
  : haOptsErr ? T('Could not load the lists from Home Assistant: ', 'Listen aus Home Assistant nicht geladen: ') + esc(haOptsErr)
    : haOpts ? T(`From Home Assistant: ${haOpts.tts.length} text-to-speech entities, ${haOpts.areas.length} areas (type or pick).`, `Aus Home Assistant: ${haOpts.tts.length} Sprachausgabe-Entitäten, ${haOpts.areas.length} Bereiche (tippen oder auswählen).`) : T('Loading lists from Home Assistant …', 'Lade Listen aus Home Assistant …');
function micLabel(x) {
  return x.recommended ? tt('Built-in microphones (recommended)', 'Eingebaute Mikrofone (empfohlen)')
    : `${x.name} – ${tt('card', 'Karte')} ${x.card}, ${tt('device', 'Gerät')} ${x.device} (${tt('raw', 'roh')})`;
}
function micFieldHTML(cur) {
  const list = audioIns || [{ id: 'leuchtfeuer_mic', recommended: true }];
  const val = cur || 'leuchtfeuer_mic', known = list.some(x => x.id === val);
  return `<div class="field wide"><label for="vo-mic">${T('Microphone', 'Mikrofon')}</label><select class="select" id="vo-mic">
      ${list.map(x => `<option value="${esc(x.id)}" ${x.id === val ? 'selected' : ''}>${esc(micLabel(x))}</option>`).join('')}
      <option value="" ${known ? '' : 'selected'}>${tt('Other ALSA device …', 'Anderes ALSA-Gerät …')}</option></select></div>
    <div class="field wide ${known ? 'hidden' : ''}" id="vo-micf"><label for="vo-mic-x">${T('ALSA device', 'ALSA-Gerät')}</label><input class="input" id="vo-mic-x" value="${known ? '' : esc(cur)}" placeholder="plughw:2,0"></div>`;
}
async function loadHAOptions() {
  let ch = false;
  if (!audioIns) { try { audioIns = await api('/api/audio/inputs'); } catch (e) { audioIns = []; } ch = true; }
  if ((CFG.settings.homeAssistant || {}).url && !haOpts && !haOptsErr) {
    try { haOpts = await api('/api/ha/options'); } catch (e) { haOptsErr = e.message; }
    ch = true;
  }
  if (ch && (route === 'ha' || route === 'briefing') && !inFormFocus()) { if (route === 'briefing') collectBriefing(); render(CHANGED.OUTSIDE); }
}
function bindHA() {
  bindSw($('#view')); bindSeg($('#view'));
  loadHAOptions();
  $('#ha-key-add').onclick = () => act(createHAKey);
  bindNewKey(haKey);
  $('#vo-mic').onchange = () => $('#vo-micf').classList.toggle('hidden', $('#vo-mic').value !== '');
  $('#mic-chk').onclick = () => { micPoll ? stopMic() : startMic(); $('#mic-chk').innerHTML = ico('mic') + (micPoll ? T('Stop', 'Stopp') : T('Check level', 'Pegel prüfen')); };
  $('#ha-find').onclick = () => discoverInto('ha', $('#ha-found'), f => { $('#ha-url').value = f.url; markDirtyIds(['ha-save']); });
  $('#m-find').onclick = () => discoverInto('mqtt', $('#m-found'), f => { $('#m-host').value = f.host; $('#m-port').value = f.port; markDirtyIds(['m-save']); });
  $('#ha-test').onclick = async () => {
    const out = $('#ha-test-res'); out.textContent = tt('Testing …', 'Teste …');
    try {
      const r = await api('/api/ha/test', 'POST', { url: $('#ha-url').value, token: $('#ha-tok').value });
      out.textContent = !r.ok ? friendly(r.message) : tt(`Connected to Home Assistant ${r.version}. `, `Verbunden mit Home Assistant ${r.version}. `)
        + (r.admin ? tt(`Administrator token: templates and lists work (${r.tts} text-to-speech entities).`, `Administrator-Token: Vorlagen und Auswahllisten gehen (${r.tts} Sprachausgabe-Entitäten).`) : friendly(r.message || '403'));
    } catch (e) { out.textContent = friendly(e.message); }
  };
  $('#m-tls').addEventListener('change', () => { const p = $('#m-port'); if (p.value === '1883' || p.value === '8883' || !p.value) p.value = swVal('m-tls') ? 8883 : 1883; });
  saver('m-save', async () => {
    await api('/api/settings/mqtt', 'PUT', { enabled: swVal('m-en'), host: $('#m-host').value.trim(), port: +$('#m-port').value || 1883, user: $('#m-user').value, pass: $('#m-pass').value, discovery: $('#m-disc').value.trim() || 'homeassistant', tls: swVal('m-tls'), insecure: swVal('m-ins') });
    await loadCfg();
  }, tt('Saved', 'Gespeichert'));
  saver('ha-save', async () => { await api('/api/settings/homeAssistant', 'PUT', { url: $('#ha-url').value.trim(), token: $('#ha-tok').value.trim(), ttsEngine: $('#ha-tts').value.trim() }); $('#ha-tok').value = ''; await loadCfg(); haOpts = null; haOptsErr = ''; dirty = false; loadHAOptions(); }, tt('Saved', 'Gespeichert'));
  saver('vo-save', async () => {
    await api('/api/settings/voice', 'PUT', { enabled: swVal('vo-en'), muted: swVal('vo-mute'), mode: segVal('vo-mode'), mic: $('#vo-mic').value || $('#vo-mic-x').value.trim(), area: $('#vo-area').value.trim(), peer: $('#vo-peer').value.trim(), duckDB: +$('#vo-duck').value || 0, port: +$('#vo-port').value || 10700 });
    await loadCfg();
  }, tt('Saved', 'Gespeichert'));
  $('#vo-listen').onclick = () => act(() => api('/api/voice/listen', 'POST', {}));
}

function tickHA() {
  const m = $('#mq-st'); if (m) m.innerHTML = mqttHTML();
  const v = $('#vo-st'); if (v) patch(v, voiceHTML(false));
}

PAGES.ha = { view: viewHA, bind: bindHA, tick: tickHA, leave: leaveHA };
