'use strict';
// Weboberfläche von leuchtfeuerd. Gestaltung: Kante (kante/shrippen.css), keine eigenen Farben.
// Alle sichtbaren Texte gibt es zweisprachig (lang="en" / lang="de"), der Umschalter kommt von Kante.

const $ = (s, e = document) => e.querySelector(s);
const $$ = (s, e = document) => [...e.querySelectorAll(s)];
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const T = (en, de) => `<span lang="en">${en}</span><span lang="de">${de}</span>`;
const tt = (en, de) => (document.documentElement.lang === 'de' ? de : en);

const ICON = {
  play: '<path d="M7 5v14l12-7z"/>', stop: '<rect x="6" y="6" width="12" height="12"/>',
  plus: '<path d="M12 5v14M5 12h14"/>', trash: '<path d="M5 7h14M10 7V4h4v3M7 7l1 13h8l1-13"/>',
  bt: '<path d="M7 7l10 10-5 4V3l5 4L7 17"/>', save: '<path d="M5 4h11l3 3v13H5zM8 4v5h7V4M8 20v-6h8v6"/>',
  snooze: '<path d="M5 6h6L5 12h6M13 9h5l-5 5h5"/>', test: '<circle cx="12" cy="12" r="3"/><path d="M12 3v3M12 18v3M3 12h3M18 12h3"/>',
  restart: '<path d="M4 12a8 8 0 1 0 3-6.2M4 4v5h5"/>', pause: '<path d="M8 5v14M16 5v14"/>', next: '<path d="M6 5l9 7-9 7zM18 5v14"/>', previous: '<path d="M18 5l-9 7 9 7zM6 5v14"/>',
  bell: '<path d="M6 16V11a6 6 0 0 1 12 0v5l2 2H4zM10 20a2 2 0 0 0 4 0"/>', moon: '<path d="M20 14A8 8 0 1 1 10 4a7 7 0 0 0 10 10z"/>',
  down: '<path d="M12 4v12M7 11l5 5 5-5M5 20h14"/>', up: '<path d="M12 20V8M7 13l5-5 5 5M5 4h14"/>', skip: '<path d="M5 5l14 14M12 3a9 9 0 1 0 0 18"/>',
  sun: '<circle cx="12" cy="13" r="4"/><path d="M12 3v3M4.9 6.9l2.1 2.1M19.1 6.9 17 9M2 13h3M19 13h3M3 19h18"/>', mic: '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3"/>',
  search: '<circle cx="11" cy="11" r="6"/><path d="M20 20l-4.5-4.5"/>', key: '<circle cx="8" cy="15" r="4"/><path d="M11 12l9-9M17 6l3 3M15 8l2 2"/>',
  copy: '<rect x="9" y="9" width="11" height="11"/><path d="M5 15V4h11"/>', arrowUp: '<path d="M12 19V5M6 11l6-6 6 6"/>', arrowDown: '<path d="M12 5v14M6 13l6 6 6-6"/>',
  wave: '<path d="M3 12h3l2-6 4 12 3-9 2 3h4"/>',
  home: '<path d="M4 11l8-7 8 7v9H4z"/>', radio: '<circle cx="12" cy="12" r="3"/><path d="M5 5a10 10 0 0 0 0 14M19 5a10 10 0 0 1 0 14"/>',
  clock: '<circle cx="12" cy="13" r="7"/><path d="M12 9v4l3 2"/>', cog: '<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M4.9 19.1 7 17M17 7l2.1-2.1"/>',
  more: '<path d="M5 12h.01M12 12h.01M19 12h.01"/>',
};
const ico = n => `<svg viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICON[n] || ''}</svg>`;

// Verzeichnis der Seiten: jede Datei in pages/ trägt sich ein. view() liefert das HTML, bind() hängt die Bedienung an,
// tick(), falls vorhanden, führt laufende Anzeigen bei jedem Status nach, enter(sub) läuft beim Öffnen der Seite,
// leave(nächste) bei jedem Seitenwechsel.
const PAGES = {};

const TABS = [
  ['overview', 'Overview', 'Übersicht'], ['radio', 'Radio', 'Radio'], ['alarms', 'Alarms & timers', 'Wecker & Timer'], ['briefing', 'Briefing', 'Briefing'],
  ['settings', 'Settings', 'Einstellungen'], ['ha', 'Home Assistant', 'Home Assistant'], ['network', 'Network', 'Netzwerk'],
  ['buttons', 'Buttons', 'Tasten'], ['devices', 'Speakers', 'Lautsprecher'], ['system', 'System', 'System'],
];

let S = null;        // Status
// Fähigkeiten des Zielgeräts (Status device.capabilities: buttons, ring, vendorSounds, vendorVolume, soundCards, dhcpName). Ohne Angabe
// (ältere Version) gilt alles als vorhanden.
const can = c => !S || !S.device || (S.device.capabilities || []).includes(c);
let CFG = null;      // Einstellungen

// frisch angelegter Schlüssel mit Kopierknopf (Seiten System und Home Assistant)
const newKeyHTML = key => key ? `<div class="callout"><b>${T('New key - shown only now:', 'Neuer Schlüssel - nur jetzt sichtbar:')}</b><div class="log" id="tk-new">${esc(key)}</div><div class="row"><button class="btn btn-outline btn-sm" id="tk-copy">${ico('copy')}${T('Copy', 'Kopieren')}</button></div></div>` : '';
function bindNewKey(key) {
  const cp = $('#tk-copy'); if (cp) cp.onclick = () => { navigator.clipboard ? navigator.clipboard.writeText(key).then(() => toast(tt('Copied', 'Kopiert'), 'ok')) : toast(key); };
}
// Soundkarten-Hilfe (Einstellungen > Ausgabe und Einrichtungsassistent): erklärte Namen, Testton, Hinweis ohne Karte.
const CARD_TYPES = { headphones: ['Headphone jack of the Pi', 'Kopfhörerbuchse des Pi'], hdmi: ['HDMI (monitor or TV)', 'HDMI (Monitor oder Fernseher)'],
  usb: ['USB sound card', 'USB-Soundkarte'], hat: ['Sound board on the Pi (HAT)', 'Aufsteckplatine des Pi (HAT)'] };
const cardTitle = o => CARD_TYPES[o.type] ? T(...CARD_TYPES[o.type]) : esc(o.name);
const cardSub = o => (CARD_TYPES[o.type] ? esc(o.name) + ' · ' : T('sound card', 'Soundkarte') + ' ') + esc(o.id.slice(5));
const noCardHint = () => `<div class="callout callout-warn">${T('No sound card found. Plug in a USB sound card; for a HAT add its dtoverlay line to /boot/firmware/config.txt. Then restart the device.', 'Keine Soundkarte gefunden. USB-Soundkarte einstecken; bei einer HAT-Platine ihre dtoverlay-Zeile in /boot/firmware/config.txt eintragen. Dann das Gerät neu starten.')}</div>`;
// Beschriftung der eingebauten Töne; die Listen liefert der Dienst. Ein Ton ohne Beschriftung zeigt seinen Namen.
const TONE_LABELS = { alarm: ['Alarm', 'Wecker'], timer: ['Timer', 'Timer'], chime: ['Chime', 'Gong'], bell: ['Door bell', 'Türklingel'], beep: ['Beep', 'Piep'] };
const toneLabel = name => TONE_LABELS[name] || [esc(name), esc(name)];
const TONE_PROBLEMS = {
  busy: ['The card is in use by a sound server (PipeWire, PulseAudio) or another program. Stop that program. For a sound server: switch the output to "Built-in output", set ALSA_OUTPUT="pipewire" (or "pulse") in the config file and restart Leuchtfeuer.', 'Die Karte ist von einem Sound-Server (PipeWire, PulseAudio) oder einem anderen Programm belegt. Das Programm beenden. Bei einem Sound-Server: die Ausgabe auf „Eingebaute Ausgabe“ stellen, ALSA_OUTPUT="pipewire" (bzw. "pulse") in die Datei config eintragen und Leuchtfeuer neu starten.'],
  server: ['The card belongs to the sound server. The built-in output plays through it: use "Built-in output" and choose the card in the sound server.', 'Die Karte gehört dem Sound-Server. Die eingebaute Ausgabe spielt über ihn: „Eingebaute Ausgabe“ verwenden und die Karte im Sound-Server wählen.'],
  failed: ['This card did not play the test tone. The log of leuchtfeuerd says why (Settings > Services).', 'Diese Karte hat den Testton nicht gespielt. Den Grund nennt das Protokoll von leuchtfeuerd (Einstellungen > Dienste).'],
};
async function testCard(id) {
  try {
    const { problem } = await api('/api/outputs/test', 'POST', { id });
    if (problem) { toast(tt(...TONE_PROBLEMS[problem]), 'error'); return; }
    toast(tt('Test tone played', 'Testton gespielt'), 'ok');
  } catch (e) { toast(friendly(e.message), 'error'); }
}
let route = 'overview';
let setSub = 'sound'; // Unterseite der Einstellungen (#/settings/<sub>); der Rahmen vergleicht sie beim Wechsel
let draft = {};      // ungespeicherte Änderungen je Ansicht
let dragging = false;
let dirty = false;   // ungespeicherte Eingaben in der aktuellen Ansicht: dann nichts von außen überschreiben
let cfgSig = '';

async function api(path, method = 'GET', body) {
  const r = await fetch(path, { method, headers: { 'Content-Type': 'application/json' }, body: body === undefined ? undefined : JSON.stringify(body) });
  const j = await r.json().catch(() => ({}));
  if (r.status === 401 && path !== '/api/login') { location.reload(); throw new Error('login'); }
  if (!r.ok) throw new Error(errMsg(j.error) || r.statusText);
  return j;
}
// toast(text, art, {label, fn}): mit Aktion (z. B. Rückgängig) bleibt er länger stehen
function toast(msg, kind, action) {
  const d = document.createElement('div');
  d.className = 'toast';
  if (kind) d.dataset.kind = kind;
  const t = document.createElement('span'); t.textContent = msg; d.appendChild(t);
  if (action) {
    const b = document.createElement('button');
    b.type = 'button'; b.className = 'toast-action'; b.textContent = action.label;
    b.onclick = () => { d.remove(); action.fn(); };
    if (action.draft) { b.dataset.draft = ''; }
    d.appendChild(b);
  }
  $('#toasts').appendChild(d);
  setTimeout(() => d.remove(), action ? 9000 : 4500);
}
// Meldungen des Dienstes sind zweisprachig ("Deutsch / Englisch", errtext.go): Teil der gewählten Sprache.
// Alles ohne genau einen Trenner bleibt ganz: errMsg('a / b') => 'b' (en), errMsg('EOF') => 'EOF'.
const errMsg = s => { const p = String(s ?? '').split(' / '); return p.length === 2 ? tt(p[1], p[0]) : p.join(' / '); };
// Fehlermeldungen mit Lösungsweg: bekannte Ursachen erklären, die Originalmeldung bleibt in Klammern
const ERRHINTS = [
  [/\b401\b|unauthori[sz]ed/i, ['The key or token was refused: check it (Home Assistant: profile > security > long-lived access token).', 'Schlüssel oder Token wurde abgelehnt: bitte prüfen (Home Assistant: Profil > Sicherheit > langlebiges Zugriffstoken).']],
  [/\b403\b|forbidden/i, ['Not allowed: templates and lists need the token of an administrator.', 'Nicht erlaubt: Vorlagen und Auswahllisten brauchen das Token eines Administrators.']],
  [/no such host|server misbehaving|lookup /i, ['Address not found: check the spelling or use the IP address.', 'Adresse nicht gefunden: Schreibweise prüfen oder die IP-Adresse nehmen.']],
  [/connection refused/i, ['Nothing answers there: is the service running and the port right?', 'Dort antwortet nichts: Läuft der Dienst, stimmt der Port?']],
  [/timeout|deadline exceeded/i, ['No answer in time: is the device switched on and in the same network?', 'Keine Antwort: Ist das Gerät an und im selben Netz?']],
  [/certificate|x509|zertifikat/i, ['Certificate problem: for a self-signed certificate use http or allow it where offered.', 'Zertifikatsproblem: bei selbst signiertem Zertifikat http nehmen oder es dort erlauben, wo angeboten.']],
  [/failed to fetch|networkerror|load failed/i, ['The speaker is not reachable from this browser right now.', 'Der Lautsprecher ist von diesem Browser aus gerade nicht erreichbar.']],
  [/device or resource busy/i, ['The microphone is in use (voice assistant). Try again in a moment.', 'Das Mikrofon ist belegt (Sprachassistent). Gleich noch einmal versuchen.']],
];
const hintOf = msg => { const h = ERRHINTS.find(([re]) => re.test(msg)); return h ? tt(...h[1]) : ''; };
const friendly = text => { const msg = errMsg(text), h = hintOf(msg); return h ? `${h} (${msg})` : msg; };
// okMsg: Text oder Funktion, die ihn nach fn liefert
async function act(fn, okMsg) {
  try { await fn(); const msg = typeof okMsg === 'function' ? okMsg() : okMsg; if (msg) toast(msg, 'ok'); await refresh(); }
  catch (e) { toast(friendly(e.message), 'error'); }
}
// Ziehen zum Sortieren (Kante .is-picked / .drop-gap): Griff [data-grip] in einem Eintrag [data-di]; die Pfeile bleiben
// für Tastatur und Touch. before() sammelt die Eingaben ein, getList() liefert die Liste, after() zeichnet neu.
function bindDrag(box, before, getList, sid) {
  if (!box) return;
  let from = null;
  $$('[data-grip]', box).forEach(g => {
    const it = g.closest('[data-di]');
    g.onpointerdown = () => it.setAttribute('draggable', 'true');
    it.ondragstart = e => { from = +it.dataset.di; it.classList.add('is-picked'); e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', String(from)); };
    it.ondragend = () => { it.removeAttribute('draggable'); it.classList.remove('is-picked'); $$('.drop-gap', box).forEach(x => x.classList.remove('drop-gap')); from = null; };
    it.ondragover = e => { if (from === null) return; e.preventDefault(); $$('.drop-gap', box).forEach(x => x !== it && x.classList.remove('drop-gap')); it.classList.add('drop-gap'); };
    it.ondrop = e => {
      e.preventDefault();
      const to = +it.dataset.di; if (from === null || to === from) return;
      before(); const L = getList(); const [x] = L.splice(from, 1); L.splice(to, 0, x); from = null;
      markDirtyIds([sid]); render();
    };
  });
}
const grip = () => `<span class="grip" data-grip title="${tt('Drag to sort', 'Ziehen zum Sortieren')}" aria-hidden="true"></span> `;
// Schnellwahl unter einem Zahlenfeld: Chips, die den Wert setzen
const presets = (id, vals, unit, cur) => `<div class="chips presets">${vals.map(v => `<button type="button" class="chip is-filter" data-set="${id}" data-v="${v}" aria-pressed="${+cur === v}">${v}${unit}</button>`).join('')}</div>`;
function bindPresets(root = document) {
  $$('[data-set]', root).forEach(b => b.onclick = () => {
    const inp = $('#' + b.dataset.set); inp.value = b.dataset.v; inp.dispatchEvent(new Event('input', { bubbles: true }));
    $$(`[data-set="${b.dataset.set}"]`, root).forEach(x => x.setAttribute('aria-pressed', x === b));
  });
}

// ---------------------------------------------------------------- Bausteine
const STATES = { playing: ['playing', 'spielt'], paused: ['paused', 'pausiert'], stopped: ['stopped', 'gestoppt'], idle: ['idle', 'bereit'], buffering: ['buffering', 'lädt'], reconnecting: ['reconnecting …', 'verbindet neu …'] };
const stateLabel = st => (STATES[st] ? T(...STATES[st]) : esc(st));
// of: wozu der Schalter gehört, wenn es mehrere gleiche gibt (für den Vorleser)
const sw = (id, on, en, de, of = '') => `<button class="switch" role="switch" id="${id}" aria-checked="${!!on}"${of ? named(tt(en, de), of) : ''} type="button"><span class="switch-track"></span><span class="switch-label">${T(en, de)}</span></button>`;
const GLOSS = {
  https: ['Own certificate: encrypted at once, the browser warns on the first visit. Let\'s Encrypt: a trusted certificate for a domain of yours, fetched over the DNS challenge - the speaker does not have to be reachable from the internet.', 'Eigenes Zertifikat: sofort verschlüsselt, der Browser warnt beim ersten Besuch. Let\'s Encrypt: ein vertrauenswürdiges Zertifikat für eine eigene Domain, abgeholt über die DNS-Challenge - der Lautsprecher muss dafür nicht aus dem Internet erreichbar sein.'],
  acmedomain: ['A name in a domain you manage at the DNS provider, e.g. speaker.example.com. In your own network it must point to the speaker (router, Pi-hole or local DNS); a public entry is not needed.', 'Ein Name in einer Domain, die du beim DNS-Anbieter verwaltest, z. B. lautsprecher.example.de. Im eigenen Netz muss er auf den Lautsprecher zeigen (Router, Pi-hole oder eigener DNS); ein öffentlicher Eintrag ist nicht nötig.'],
  acmealias: ['Optional. Keeps the access data on the speaker small: point _acme-challenge of your domain by CNAME to a name in another zone (e.g. a free deSEC zone) and enter that name here. The speaker then only needs a token for that zone, not for your domain - important with netcup, whose API key may change every zone of the account. The DNS provider above is then the one of that zone.', 'Optional. Hält die Zugangsdaten auf dem Lautsprecher klein: _acme-challenge deiner Domain per CNAME auf einen Namen in einer anderen Zone zeigen lassen (z. B. eine kostenlose deSEC-Zone) und diesen Namen hier eintragen. Der Lautsprecher braucht dann nur ein Token für diese Zone, nicht für deine Domain - wichtig bei netcup, dessen API-Schlüssel alle Zonen des Kontos ändern darf. Der DNS-Anbieter oben ist dann der dieser Zone.'],
  staging: ['Let\'s Encrypt test service: browsers do not trust its certificates, but its limits are generous. Use it to check the settings, then switch it off.', 'Testdienst von Let\'s Encrypt: Browser vertrauen seinen Zertifikaten nicht, dafür sind die Grenzen großzügig. Zum Prüfen der Angaben, danach ausschalten.'],
  q: ['Q is the width of a filter: higher = narrower. Room modes need about 3 to 6.', 'Q ist die Breite eines Filters: höher = schmaler. Für Raummoden etwa 3 bis 6.'],
  db: ['Decibel: +6 dB is roughly twice as loud, −6 dB half as loud.', 'Dezibel: +6 dB ist etwa doppelt so laut, −6 dB halb so laut.'],
  duck: ['How much quieter the music gets meanwhile (in dB). 20 dB is clearly quieter, 40 dB almost silent.', 'Wie viel leiser die Musik solange wird (in dB). 20 dB ist deutlich leiser, 40 dB fast stumm.'],
  trim: ['Makes a source that is always too loud quieter, in dB (e.g. Bluetooth from a phone).', 'Macht eine Quelle, die immer zu laut ist, leiser, in dB (z. B. Bluetooth vom Handy).'],
  discovery: ['Topic prefix under which Home Assistant looks for new devices. Keep "homeassistant" unless you changed it in the MQTT integration.', 'Themen-Präfix, unter dem Home Assistant neue Geräte sucht. „homeassistant“ lassen, außer du hast es in der MQTT-Integration geändert.'],
  broker: ['The MQTT server, usually the Mosquitto add-on of Home Assistant: then the address of Home Assistant.', 'Der MQTT-Server, meist das Mosquitto-Add-on von Home Assistant: dann die Adresse von Home Assistant.'],
  wyoming: ['Wyoming is the protocol Home Assistant uses for voice satellites. Home Assistant finds the speaker by itself (Settings > Devices > Wyoming).', 'Wyoming ist das Protokoll, mit dem Home Assistant Sprach-Satelliten anbindet. Home Assistant findet den Lautsprecher von selbst (Einstellungen > Geräte > Wyoming).'],
  dhcp: ['The name the speaker gives the router. Most routers then reach it as name.lan or name.fritz.box.', 'Der Name, den der Lautsprecher dem Router nennt. Die meisten Router erreichen ihn dann als name.lan oder name.fritz.box.'],
  sendspin: ['Sendspin is how Music Assistant streams to speakers. Leave empty: Music Assistant finds the speaker by itself. If that fails (router blocks multicast), pick it here.', 'Sendspin ist der Weg, auf dem Music Assistant an Lautsprecher streamt. Leer lassen: Music Assistant findet den Lautsprecher von selbst. Klappt das nicht (Router sperrt Multicast), hier auswählen.'],
  tts: ['Text-to-speech entity in Home Assistant, e.g. tts.piper (local) or tts.home_assistant_cloud.', 'Sprachausgabe-Entität in Home Assistant, z. B. tts.piper (lokal) oder tts.home_assistant_cloud.'],
  token: ['A long-lived access token: in Home Assistant click your profile > Security > Long-lived access tokens > Create. For templates and lists it must belong to an administrator.', 'Ein langlebiges Zugriffstoken: in Home Assistant aufs Profil klicken > Sicherheit > Langlebige Zugriffstoken > Erstellen. Für Vorlagen und Auswahllisten muss es einem Administrator gehören.'],
  template: ['A Home Assistant template: text with {{ states(\'sensor.name\') }} for current values. Pick a sensor to insert it.', 'Eine Home-Assistant-Vorlage: Text mit {{ states(\'sensor.name\') }} für aktuelle Werte. Sensor auswählen, dann wird er eingefügt.'],
  ics: ['The address of a calendar in iCalendar format (.ics or webcal://). Most calendars offer a "secret address" or "subscribe" link.', 'Die Adresse eines Kalenders im iCalendar-Format (.ics oder webcal://). Die meisten Kalender bieten eine „geheime Adresse“ oder einen Abo-Link.'],
  peer: ['Only this address may hear the microphone and answer. Leave it empty if Home Assistant is entered under "Home Assistant for the speaker" or if you want to confirm its first connection here.', 'Nur diese Adresse darf das Mikrofon hören und antworten. Leer lassen, wenn Home Assistant unter „Home Assistant für den Lautsprecher“ eingetragen ist oder du die erste Verbindung hier bestätigen willst.'],
  area: ['Suggested room when Home Assistant adds the voice satellite.', 'Vorgeschlagener Raum, wenn Home Assistant den Sprach-Satelliten hinzufügt.'],
  rtt: ['Round trip: how long a packet takes to the router and back. Under 30 ms is good in Wi-Fi.', 'Laufzeit: wie lange ein Paket zum Router und zurück braucht. Unter 30 ms ist im WLAN gut.'],
  loss: ['Share of packets that never arrive. Above a few percent music starts to drop out.', 'Anteil der Pakete, die nie ankommen. Ab wenigen Prozent setzt Musik aus.'],
  loudness: ['Loudness adds bass and treble the quieter the speaker plays, as our hearing loses them at low volume.', 'Loudness hebt Bass und Höhen an, je leiser der Lautsprecher spielt, weil das Gehör sie leise schlechter wahrnimmt.'],
  night: ['A compressor: brings loud and quiet passages closer together, so dialogue stays understandable at low volume. It sets no times and no volume limit: that is what quiet hours do.', 'Ein Kompressor: bringt laute und leise Stellen näher zusammen, damit Sprache auch leise verständlich bleibt. Er stellt keine Zeiten und keine Höchstlautstärke ein: Das macht die Ruhezeit.'],
  apikey: ['A key for programs (Home Assistant, scripts, other speakers): "full" may change settings, "read" only read.', 'Ein Schlüssel für Programme (Home Assistant, Skripte, andere Lautsprecher): „voll“ darf Einstellungen ändern, „lesen“ nur lesen.'],
};
const hp = (k, right) => GLOSS[k] ? `<details class="help${right ? ' is-right' : ''}"><summary aria-label="${tt('Explain', 'Erklären')}">?</summary><div class="help-text">${T(...GLOSS[k])}</div></details>` : '';
// Knöpfe in Listen: „Löschen: Frühschicht“ statt lauter gleicher „Löschen“
const named = (what, of) => ` aria-label="${esc(what)}: ${esc(of)}"`;
const fld = (id, en, de, val, extra = '', help = '') => `<div class="field"><label for="${id}">${T(en, de)}${hp(help)}</label><input class="input" id="${id}" value="${esc(val)}" ${extra}></div>`;
const kpi = (v, en, de) => `<div class="kpi"><b>${v}</b><span>${T(en, de)}</span></div>`;
function seg(id, opts, val) {
  return `<div class="seg" id="${id}" role="group">${opts.map(([v, en, de]) => `<button type="button" data-v="${v}" aria-pressed="${v === val}">${T(en, de)}</button>`).join('')}</div>`;
}
// Enter in einem Feld; gehalten zählt es nur einmal
function onEnter(field, fn) { field.onkeydown = e => { if (e.key === 'Enter' && !e.repeat) { fn(); } }; }
function bindSw(root = document) {
  $$('.switch', root).forEach(b => b.onclick = () => { b.setAttribute('aria-checked', b.getAttribute('aria-checked') !== 'true'); b.dispatchEvent(new Event('change')); });
}
function bindSeg(root = document) {
  $$('.seg', root).forEach(g => $$('button', g).forEach(b => b.onclick = () => {
    $$('button', g).forEach(x => x.setAttribute('aria-pressed', x === b));
    g.dispatchEvent(new Event('change'));
  }));
}
const segVal = id => { const b = $(`#${id} button[aria-pressed="true"]`); return b ? b.dataset.v : ''; };
const swVal = id => $(`#${id}`).getAttribute('aria-checked') === 'true';
const fmtDur = s => { s = Math.max(0, Math.round(s)); const h = Math.floor(s / 3600), m = Math.floor(s % 3600 / 60), x = s % 60; return (h ? h + ':' + String(m).padStart(2, '0') : m) + ':' + String(x).padStart(2, '0'); };
const fmtUp = s => { const d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600), m = Math.floor(s % 3600 / 60); return d ? `${d}d ${h}h` : h ? `${h}h ${m}m` : `${m}m`; };
const band = f => (f > 4000 ? '5 GHz' : f ? '2.4 GHz' : '–');
// Zeiten vom Dienst gelten am Lautsprecher: so anzeigen, wie sie dort stehen, egal in welcher Zeitzone der Browser ist.
// "2026-09-17T06:00:00+02:00" -> 06:00
const wall = iso => new Date(iso.slice(0, 19) + 'Z');
const wallText = (iso, locale, parts) => wall(iso).toLocaleString(locale, { ...parts, timeZone: 'UTC' });
const fmtTime = iso => iso ? wallText(iso, [], { weekday: 'short', hour: '2-digit', minute: '2-digit' }) : '–';
// Ab einer Woche mit Datum: „Do 06:00“ hieße sonst nächsten Donnerstag
const WEEK_MS = 7 * 24 * 3600 * 1000;
const fmtNext = iso => Date.parse(iso) - Date.parse(S.now) < WEEK_MS ? fmtTime(iso) : wallText(iso, [], { weekday: 'short', day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });

// ---------------------------------------------------------------- Speichern-Leiste
// Statt eines Knopfs je Karte sammelt eine Leiste unten alle ungespeicherten Änderungen der Ansicht. Jede Karte meldet
// ihre Speicher-Funktion mit saver(id, fn) an; Bereich ist die Karte des Knopfs oder data-scope (Selektor).
// Liefert fn eine Funktion, meldet die Leiste nach dem Speichern aller Karten deren Text statt „Gespeichert“. Was
// geändert wurde, steht in dirtySavers (bleibt beim Neuzeichnen erhalten), bis gespeichert oder verworfen ist.
let SAVERS = [];
const dirtySavers = new Set();
function saver(id, fn, okMsg) {
  const b = $('#' + id); if (!b) return;
  b.classList.add('card-save');
  let said;
  b.onclick = () => act(async () => { said = await saveCard(id); }, () => (said && said()) || okMsg);
  SAVERS.push({ id, b, fn });
}
// Speichert eine Karte und nimmt sie aus der Leiste. Auch Knöpfe wie „Jetzt abspielen“, die vorher speichern, gehen hier durch.
async function saveCard(id) {
  const s = SAVERS.find(x => x.id === id);
  const said = s && await s.fn();
  dirtySavers.delete(id); showSavebar();
  return said;
}
const scopesOf = b => b.dataset.scope ? $$(b.dataset.scope) : [b.closest('.card') || $('#view')];
const currentSavers = () => SAVERS.map(s => s.id);
let edits = 0; // zählt die Änderungen: war seit einem Zeitpunkt noch eine?
function markDirtyIds(ids) { edits++; ids.forEach(id => dirtySavers.add(id)); if (ids.length) dirty = true; showSavebar(); }
function markDirty(el) {
  if (!el || el.closest('[data-nodirty]')) return;
  const f = el.closest('[data-for]');
  markDirtyIds(f ? f.dataset.for.split(' ') : SAVERS.filter(s => scopesOf(s.b).some(sc => sc.contains(el))).map(s => s.id));
}
function showSavebar() {
  const n = [...dirtySavers].filter(id => SAVERS.some(s => s.id === id)).length;
  $('#savebar').hidden = !n;
  $('#sb-n').textContent = n;
}
async function saveAll() {
  const btn = $('#sb-save'); btn.classList.add('is-busy');
  try {
    const said = [];
    for (const id of [...dirtySavers]) { said.push(await saveCard(id)); }
    dirty = false; draft = {}; await refresh(); render(); leaveSavebar(LEFT.SAVE);
    toast(said.filter(Boolean).map(f => f()).filter(Boolean).join(' ') || tt('Saved', 'Gespeichert'), 'ok');
  } catch (e) { toast(friendly(e.message), 'error'); }
  btn.classList.remove('is-busy'); showSavebar();
}
function discardAll() { dirtySavers.clear(); dirty = false; draft = {}; dropUndo(); render(); leaveSavebar(LEFT.DISCARD); }
const unsaved = () => [...dirtySavers].some(id => SAVERS.some(s => s.id === id));
// Steht etwas da, das ein Neuzeichnen verlöre? dirty allein reicht nicht: loadCfg() setzt es auch beim Aussetzen zurück
const hasDraft = () => dirty || unsaved();
window.addEventListener('beforeunload', e => { if (unsaved()) { e.preventDefault(); e.returnValue = ''; } });

const SRC = { spotify: 'Spotify', upnp: 'UPnP/DLNA', cast: 'Cast', airplay: 'AirPlay', bluetooth: 'Bluetooth', sendspin: 'Sendspin', tidal: 'Tidal', snapcast: 'Snapcast', radio: ['Web radio', 'Webradio'], group: ['Group', 'Gruppe'], alarm: ['Alarm', 'Wecker'], announce: ['Announcement', 'Durchsage'], briefing: 'Briefing', measure: ['Room measurement', 'Raummessung'] };
// einmal verschobener Wecker (alarm.move): gilt das Verschieben für den Termin at (ohne at: für einen künftigen)?
const isMoved = (a, at) => !!(a && a.move && a.move.from === a.time && (at ? Date.parse(a.move.to) === Date.parse(at) : Date.parse(a.move.to) > Date.parse(S.now)));
function bindTimerCancel(root = document) {
  $$('[data-tcancel]', root).forEach(b => b.onclick = () => act(() => api('/api/timers/cancel', 'POST', { id: b.dataset.tcancel }), tt('Timer cancelled', 'Timer abgebrochen')));
}
function bindMove(done) {
  $$('[data-amove]').forEach(b => b.onclick = () => act(async () => { await api('/api/alarms/move', 'POST', { id: b.dataset.id, minutes: +b.dataset.amove }); await loadCfg(); if (done) done(); }));
}
// Verweis eines Weckers oder des Briefings auf einen Sender: gibt es ihn noch?
const stationGone = ref => (ref || '').startsWith('radio:') && !CFG.settings.radio.some(r => 'radio:' + r.id === ref);
const goneOption = ref => stationGone(ref) ? `<option value="${esc(ref)}" selected>${tt('Station no longer in the list', 'Sender nicht mehr in der Liste')}</option>` : '';
const goneHint = (ref, en, de) => stationGone(ref) ? `<p class="small wide">${T(en, de)}</p>` : '';
const srcName = n => { const v = SRC[n]; return Array.isArray(v) ? T(v[0], v[1]) : esc(v || n); };
const srcNameT = n => { const v = SRC[n]; return Array.isArray(v) ? tt(v[0], v[1]) : (v || n); };

const VSTATE = { off: ['off', 'aus'], idle: ['waiting for the wake word', 'wartet auf das Aktivierungswort'], listening: ['listening …', 'hört zu …'], thinking: ['thinking …', 'denkt nach …'], speaking: ['answering', 'antwortet'] };
function voiceHTML(head = true) {
  const v = S.voice || { state: 'off' };
  const st = v.state === 'idle' && (CFG.settings.voice || {}).mode === 'button' ? T('ready (button)', 'bereit (Taste)') : T(...(VSTATE[v.state] || [v.state, v.state]));
  return `${head ? `<h3>${T('Voice assistant', 'Sprachassistent')}</h3>` : ''}
    <p class="mono">${v.state === 'off' ? T('off', 'aus') : v.connected ? st : T('Home Assistant not connected', 'Home Assistant nicht verbunden')}${v.muted ? ' · ' + T('microphone off', 'Mikrofon aus') : ''}</p>
    ${v.lastHeard ? `<p><b class="muted">${T('Heard', 'Gehört')}:</b> ${esc(v.lastHeard)}<br><b class="muted">${T('Answer', 'Antwort')}:</b> ${esc(v.lastAnswer || '–')}</p>` : ''}
    ${v.error ? `<p class="small">${esc(errMsg(v.error))}</p>` : ''}
    ${(v.waiting || []).map(voiceAskHTML).join('')}`;
}

// Abgewiesene Verbindung: Nur wer die Adresse seines Home Assistant erkennt, gibt das Mikrofon frei.
const voiceAskHTML = ip => `<div class="callout callout-warn" style="margin:.75rem 0"><p>${T(`<b>${esc(ip)}</b> wants to connect as Home Assistant and hear the microphone. Is this your Home Assistant?`, `<b>${esc(ip)}</b> möchte sich als Home Assistant verbinden und das Mikrofon hören. Ist das dein Home Assistant?`)}</p>
  <div class="row"><button type="button" class="btn btn-outline btn-sm" data-voice-allow="${esc(ip)}">${ico('mic')}${T('Allow', 'Erlauben')}</button></div></div>`;
document.addEventListener('click', e => {
  const b = e.target.closest('[data-voice-allow]');
  if (b) act(async () => { await api('/api/voice/allow', 'POST', { address: b.dataset.voiceAllow }); await loadCfg(); const f = $('#vo-peer'); if (f) f.value = CFG.settings.voice.peer; }, tt('Allowed. Home Assistant connects again by itself.', 'Erlaubt. Home Assistant verbindet sich von selbst wieder.'));
});

const COUNTRIES = ['DE', 'AT', 'CH', 'LU', 'BE', 'NL', 'DK', 'SE', 'NO', 'FI', 'PL', 'CZ', 'FR', 'IT', 'ES', 'PT', 'GB', 'IE', 'US', 'CA', 'AU'];
// Land des Browsers (de-AT -> AT), sonst Deutschland bei deutscher Oberfläche
const myCountry = () => { const c = ((navigator.language || '').split('-')[1] || '').toUpperCase(); return COUNTRIES.includes(c) ? c : document.documentElement.lang === 'de' ? 'DE' : ''; };
const countryName = c => { try { return new Intl.DisplayNames([document.documentElement.lang || 'en'], { type: 'region' }).of(c); } catch (e) { return c; } };

// Feiertagskalender: Kennung aus holidays.go -> Name
const REGION_NAMES = { DE: ['Germany (nationwide)', 'Deutschland (bundesweit)'], 'DE-BW': ['Baden-Württemberg', 'Baden-Württemberg'], 'DE-BY': ['Bavaria', 'Bayern'],
  'DE-BE': ['Berlin', 'Berlin'], 'DE-BB': ['Brandenburg', 'Brandenburg'], 'DE-HB': ['Bremen', 'Bremen'], 'DE-HH': ['Hamburg', 'Hamburg'], 'DE-HE': ['Hesse', 'Hessen'],
  'DE-MV': ['Mecklenburg-Western Pomerania', 'Mecklenburg-Vorpommern'], 'DE-NI': ['Lower Saxony', 'Niedersachsen'], 'DE-NW': ['North Rhine-Westphalia', 'Nordrhein-Westfalen'],
  'DE-RP': ['Rhineland-Palatinate', 'Rheinland-Pfalz'], 'DE-SL': ['Saarland', 'Saarland'], 'DE-SN': ['Saxony', 'Sachsen'], 'DE-ST': ['Saxony-Anhalt', 'Sachsen-Anhalt'],
  'DE-SH': ['Schleswig-Holstein', 'Schleswig-Holstein'], 'DE-TH': ['Thuringia', 'Thüringen'] };
const holidayOptions = chosen => `<option value="">${tt('None', 'Keine')}</option>` +
  CFG.holidayRegions.map(r => `<option value="${r}" ${chosen === r ? 'selected' : ''}>${REGION_NAMES[r] ? tt(...REGION_NAMES[r]) : r}</option>`).join('');

const browserTZ = () => { try { return Intl.DateTimeFormat().resolvedOptions().timeZone || ''; } catch (e) { return ''; } };
// alle Zeitzonen, die der Browser kennt (ältere Browser: eine kurze Liste)
const timeZones = () => { try { return Intl.supportedValuesOf('timeZone'); } catch (e) { return ['Europe/Berlin', 'Europe/Vienna', 'Europe/Zurich', 'Europe/London', 'Europe/Paris', 'America/New_York', 'America/Chicago', 'America/Los_Angeles', 'UTC']; } };
const DAYS = [[1, 'Mo', 'Mo'], [2, 'Tu', 'Di'], [3, 'We', 'Mi'], [4, 'Th', 'Do'], [5, 'Fr', 'Fr'], [6, 'Sa', 'Sa'], [0, 'Su', 'So']];

// Suche im Netz (mDNS) und Treffer als Chips, die ein Feld füllen
async function discoverInto(kind, box, fill) {
  box.innerHTML = `<span class="small">${T('Searching the network …', 'Suche im Netz …')}</span>`;
  try {
    const r = await api('/api/discover?kind=' + kind);
    box.innerHTML = r.length ? `<div class="chips">${r.map((f, i) => `<button type="button" class="chip is-filter" data-found="${i}">${esc(f.name)} · ${esc(f.url || f.host + ':' + f.port)}</button>`).join('')}</div>`
      : `<span class="small">${T('Nothing found (the router may not pass mDNS on). Enter it by hand.', 'Nichts gefunden (der Router reicht mDNS evtl. nicht weiter). Von Hand eintragen.')}</span>`;
    $$('[data-found]', box).forEach(b => b.onclick = () => { fill(r[+b.dataset.found]); $$('[data-found]', box).forEach(x => x.setAttribute('aria-pressed', x === b)); });
  } catch (e) { box.innerHTML = `<span class="small">${esc(friendly(e.message))}</span>`; }
}

// Dienste, die eine geänderte Einstellung nur beim Start lesen (# uses in ihrem Skript): Hinweis mit Neustart-Knopf
let needRestart = []; // Namen der Dienste
const restartSvcs = () => (S.sys.services || []).filter(v => v.running && needRestart.includes(v.name));
// Einer, der sich nicht neu starten lässt, hält die übrigen nicht auf; nur er bleibt im Hinweis
async function restartAll(list) {
  const failed = [];
  for (const v of list) {
    try { await api('/api/services/restart', 'POST', { name: v.name }); }
    catch (e) { failed.push({ name: v.name, why: errMsg(e.message) }); }
  }
  needRestart = failed.map(f => f.name); renderRestart();
  if (!failed.length) return;
  const rest = failed.length < list.length ? tt(' The others are restarting.', ' Die übrigen starten neu.') : '';
  throw new Error(`${tt('Not restarted', 'Nicht neu gestartet')}: ${failed.map(f => f.why).join('; ')}.${rest}`);
}
function renderRestart() {
  const box = $('#restart'), list = needRestart.length ? restartSvcs() : [];
  if (!list.length) { box.innerHTML = ''; return; }
  box.innerHTML = `<div class="callout callout-warn"><b>${T('Restart needed', 'Neustart nötig')}:</b> ${T('the change applies after restarting', 'die Änderung gilt nach dem Neustart von')} ${list.map(v => esc(errMsg(v.title))).join(', ')}.
    <div class="row" style="margin-top:.6rem"><button class="btn btn-accent btn-sm" id="rs-go">${ico('restart')}${T('Restart now', 'Jetzt neu starten')}</button><button class="btn btn-quiet btn-sm" id="rs-later">${T('Later', 'Später')}</button></div></div>`;
  $('#rs-go').onclick = () => act(() => restartAll(list), tt('Restarting, back within 30 s', 'Startet neu, in 30 s wieder da'));
  $('#rs-later').onclick = () => { needRestart = []; renderRestart(); };
}
// Update-Hinweis (notice.go): „Ausblenden“ merkt sich der Lautsprecher bis zur nächsten Version
function renderUpdateHint() {
  const box = $('#newver'), u = S.update || {}, v = u.newVersion || '';
  if (box.dataset.v === v) return; // nicht bei jedem Status neu bauen (Fokus)
  box.dataset.v = v;
  box.innerHTML = v ? `<div class="callout has-x"><strong>${T('New version', 'Neue Version')} ${esc(v)}</strong> · <a href="${esc(u.newUrl)}" target="_blank" rel="noopener noreferrer">${T('Release notes', 'Zum Release')}</a>
    <button type="button" class="callout-x" id="nv-x" aria-label="${tt('Hide until the next version', 'Bis zur nächsten Version ausblenden')}" title="${tt('Hide until the next version', 'Bis zur nächsten Version ausblenden')}">✕</button></div>` : '';
  const x = $('#nv-x'); if (x) x.onclick = () => act(() => api('/api/update/dismiss', 'POST', {}));
}
function needsRestart(keys) {
  const readers = (S.sys.services || []).filter(v => (v.uses || '').split(/\s+/).some(k => keys.includes(k)));
  needRestart = [...new Set([...needRestart, ...readers.map(v => v.name)])]; renderRestart();
}
