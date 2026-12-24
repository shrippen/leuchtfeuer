'use strict';
// Seite „overview“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

let lastSig = '';  // letzter gezeichneter Stand: nur bei Änderung neu zeichnen
let sleepMin = ''; // Schlummertimer: eingetippte Minuten, bleiben beim Neuzeichnen erhalten
let annTo = 'self'; // Durchsage: „Hier“ ('self') oder „Überall“ ('*'), bleibt beim Neuzeichnen erhalten

// Knopf eines Durchsage-Tons; die Liste liefert der Dienst (GET /api/settings: announceTones).
function annChip(tone) {
  return `<button class="chip is-filter" data-ann="${esc(tone)}">${T(...toneLabel(tone))}</button>`;
}

// ---------------------------------------------------------------- Ansichten
const kpisHTML = s => `
  ${kpi(s.volumeKnown ? s.volume + ' %' : '–', 'Volume', 'Lautstärke')}
  ${kpi(Math.round(s.sys.tempC) + ' °C', 'Temperature', 'Temperatur')}
  ${kpi(s.wifi.rssi ? s.wifi.rssi + ' dBm' : '–', 'Wi-Fi signal', 'WLAN-Signal')}
  ${kpi(s.wifi.lossPct + ' %', 'Packet loss', 'Paketverlust')}
  ${kpi(s.sys.dataFreeMB + ' MB', 'Free storage', 'Freier Speicher')}
  ${kpi(fmtUp(s.sys.uptimeSecs), 'Uptime', 'Laufzeit')}`;
function viewOverview() {
  const s = S;
  const tier = s.wifi.good ? 'ok' : 'warn';
  return `
  <div class="editbar is-sticky vol-strip" data-nodirty><button class="btn btn-outline btn-sm" id="vm2" aria-label="${tt('Quieter', 'Leiser')}">−</button><label class="sr-only" for="vol2">${tt('Volume', 'Lautstärke')}</label><input id="vol2" type="range" min="0" max="100" value="${s.volume}"><output class="range-out" id="vol2-out">${s.volume}</output><button class="btn btn-outline btn-sm" id="vp2" aria-label="${tt('Louder', 'Lauter')}">+</button></div>
  <div class="grid kpis" id="c-kpi">${kpisHTML(s)}</div>
  <div id="c-warn"></div>
  <div class="grid">
    <div class="card" data-tier="yellow" id="c-play"></div>
    <div class="card" data-tier="yellow" id="c-now"></div>
    <div class="card" data-tier="cyan" id="c-time"></div>
    <div class="card" id="c-bt"></div>
    <div class="card" id="c-ann"></div>
    <div class="card hidden" data-tier="cyan" id="c-voice"></div>
  </div>
  <h3 class="mono muted small" style="margin:1.6rem 0 .6rem">${T('SERVICES', 'DIENSTE')}</h3>
  <div class="grid kpis" id="c-svc"></div>`;
}
function warnHTML() {
  const w = [], c = S.clock || {}, u = S.update || {};
  if (c.checked && !c.error && !c.synced) w.push(T(`The speaker clock is off by ${Math.round(c.offsetMs / 1000)} s; alarms may ring at the wrong time.`, `Die Uhr des Lautsprechers geht ${Math.round(c.offsetMs / 1000)} s falsch; Wecker klingeln dann zur falschen Zeit.`));
  if (u.rolledBack) w.push(T('The last update was rolled back because a service kept failing. See Settings > Update.', 'Das letzte Update wurde zurückgenommen, weil ein Dienst wiederholt ausfiel. Siehe Einstellungen > Update.'));
  const bad = (S.sys.services || []).filter(v => v.failing);
  const spotifyOn = (S.sys.services || []).some(v => v.group === 'spotify' && v.enabled);
  if (spotifyOn && S.spotify === 'account') w.push(T('Spotify probably does not allow this account on this speaker: it refused three tracks in a row. Leuchtfeuer cannot change that. Use AirPlay or Bluetooth instead.', 'Spotify lässt dieses Konto hier vermutlich nicht zu: Drei Titel nacheinander wurden abgelehnt. Daran kann Leuchtfeuer nichts ändern. Auswege: AirPlay oder Bluetooth.'));
  if (spotifyOn && S.spotify === 'service') w.push(T('The Spotify service was disrupted at sign-in. Try again later.', 'Der Spotify-Dienst war beim Anmelden gestört. Später noch einmal versuchen.'));
  if (bad.length) w.push(T('Keeps failing: ', 'Fällt wiederholt aus: ') + bad.map(v => esc(errMsg(v.title))).join(', '));
  (CFG.settings.alarms || []).filter(a => a.enabled && stationGone(a.source)).forEach(a => w.push(T(`The station of the alarm “${esc(a.name)}” was deleted; it rings with the beeps. See Alarms & timers.`, `Der Sender des Weckers „${esc(a.name)}“ wurde gelöscht; er klingelt mit dem Signalton. Siehe Wecker & Timer.`)));
  return w.map(x => `<div class="callout callout-warn" style="margin-bottom:1rem">${x}</div>`).join('');
}
// nächster Wecker: Zeit und einmaliges Verschieben, ohne den Wochenplan zu ändern
function nextAlarmHTML(s) {
  const list = CFG.settings.alarms || [], head = T('Next alarm', 'Nächster Wecker');
  if (!s.nextAlarm) return `<p class="mono">${head}: <b class="muted">–</b> <a href="#/alarms">${list.length ? T('Alarms', 'Wecker') : T('Set an alarm', 'Wecker anlegen')}</a></p>`;
  const a = list.find(x => x.id === s.nextAlarmId), chip = (m, en, de) => `<button class="chip is-filter" data-amove="${m}" data-id="${esc(s.nextAlarmId)}">${T(en, de)}</button>`;
  return `<p class="mono">${head}: <b class="muted">${esc(s.nextAlarmName)} · ${fmtNext(s.nextAlarm)}</b></p>
    <p class="small">${isMoved(a, s.nextAlarm) ? T(`Moved once, usually ${esc(a.time)}.`, `Einmal verschoben, sonst ${esc(a.time)}.`) : T('Move just this once:', 'Nur dieses eine Mal verschieben:')}</p>
    <div class="chips">${chip(-30, '30 min earlier', '30 min früher')}${chip(30, '30 min later', '30 min später')}${chip(60, '1 h later', '1 h später')}${isMoved(a, s.nextAlarm) ? chip(0, 'Undo', 'Zurücknehmen') : ''}</div>`;
}
// was nach dem nächsten Wecker kommt und was einmal ausfällt
const MAX_LATER = 3;
function laterAlarmsHTML(s) {
  const line = (a, text) => `<p class="small">${esc(a.name)}: ${text}</p>`;
  const list = CFG.settings.alarms || [], at = a => Date.parse(ringTime(a));
  const later = list.filter(a => a.enabled && ringTime(a) && a.id !== s.nextAlarmId).sort((a, b) => at(a) - at(b)).slice(0, MAX_LATER);
  const skipped = list.filter(a => isSkipped(a) && !later.includes(a));
  return later.map(a => line(a, ringHTML(a))).join('') + skipped.map(a => line(a, T(esc(skipText(a, 'en')), esc(skipText(a, 'de'))))).join('');
}
// warum statt des gewählten Tons der Signalton klingelt (alarm.reason)
const ALARMWHY = {
  station_gone: ['Beeps, because the chosen station was deleted.', 'Signalton, weil der gewählte Sender gelöscht wurde.'],
  stream_failed: ['Beeps, because the station or file could not be played.', 'Signalton, weil der Sender oder die Datei nicht spielte.'],
  briefing_empty: ['Beeps, because the briefing had nothing to play.', 'Signalton, weil das Briefing nichts abzuspielen hatte.'],
};
const alarmWhy = r => ALARMWHY[r] ? `<br><span class="small">${T(...ALARMWHY[r])}</span>` : '';
function annHTML() {
  const others = (CFG.settings.peers || []).length > 0; // Wahl nur mit eingetragenen Lautsprechern
  return `<h3>${T('Announcement', 'Durchsage')}</h3>
    <p>${T('Plays over the music, which is lowered meanwhile. Home Assistant can send text-to-speech or any audio address.', 'Spielt über die Musik, die solange leiser wird. Home Assistant kann Sprachausgabe oder jede Audio-Adresse schicken.')}</p>
    ${others ? `<div class="field" data-nodirty><span class="field-label">${T('Where', 'Wo')}</span><div class="row">${seg('ann-to', [['self', 'Here', 'Hier'], ['*', 'Everywhere', 'Überall']], annTo)}</div></div>` : ''}
    <div class="chips">${CFG.announceTones.map(annChip).join('')}</div>`;
}
// Kopplung mit Music Assistant (sendspin.go): Code hier ablesen, dort eintippen
function pairHTML() {
  const p = S.sendspin || {}, who = esc(p.server || 'Music Assistant');
  if (!p.pairing) return '';
  const no = l => `<button class="btn btn-outline btn-sm" data-ssp="cancel">${l}</button>`;
  const body = {
    asked: `<p>${T(`<b>${who}</b> wants to pair with this speaker.`, `<b>${who}</b> möchte sich mit diesem Lautsprecher koppeln.`)}</p><div class="row"><button class="btn btn-accent btn-sm" data-ssp="allow">${T('Allow', 'Erlauben')}</button>${no(T('Decline', 'Ablehnen'))}</div>`,
    code: `<p>${T(`Pairing code for <b>${who}</b>, type it in there:`, `Kopplungscode für <b>${who}</b>, dort eintippen:`)} <b class="mono">${esc(p.code.slice(0, 3))}-${esc(p.code.slice(3))}</b></p><div class="row">${no(T('Cancel', 'Abbrechen'))}</div>`,
    failed: `<p>${T(`Pairing with <b>${who}</b> failed. Start it there again.`, `Die Kopplung mit <b>${who}</b> ist gescheitert. Dort noch einmal beginnen.`)}</p><div class="row">${no(T('Close', 'Schließen'))}</div>`,
  }[p.pairing] || '';
  return body && `<div class="callout" role="status" style="margin-bottom:1rem">${body}</div>`;
}
// Wecker, der klingelt oder geschlummert ist, mit Knöpfen
function alarmBoxHTML(al) {
  return al.active ? `<div class="callout callout-warn"><b>${al.state === 'ringing' ? T('Alarm ringing', 'Wecker klingelt') : T('Alarm snoozed', 'Wecker geschlummert')}:</b> ${esc(al.name)}${alarmWhy(al.reason)}</div>
      <div class="row"><button class="btn btn-accent btn-sm" id="a-stop">${ico('stop')}${T('Stop', 'Stopp')}</button>
      ${al.state === 'ringing' ? `<button class="btn btn-outline btn-sm" id="a-snooze">${ico('snooze')}${T('Snooze', 'Schlummern')}</button>` : ''}</div>` : '';
}
// Arten des Players, deren Namen der Dienst nur deutsch kennt
const PLAYER_NAMES = { preview: ['Preview', 'Hörprobe'], measure: ['Room measurement', 'Raummessung'] };
// laufendes Radio, sonst die Favoriten
function playingHTML(pl) {
  return pl.kind ? `<p class="mono">${T('Now playing', 'Läuft')}: <b class="muted">${PLAYER_NAMES[pl.kind] ? T(...PLAYER_NAMES[pl.kind]) : esc(pl.name)}</b> ${pl.title ? '— ' + esc(pl.title) : ''}<br><span class="small">${stateLabel(pl.state)}</span></p>
      <button class="btn btn-outline btn-sm" id="p-stop">${ico('stop')}${T('Stop', 'Stopp')}</button>` :
      `<p>${T('Sources play through the speaker: Spotify, UPnP/DLNA, Cast, AirPlay, Bluetooth, Sendspin. Web radio, alarms and timers start from here.', 'Quellen spielen über den Lautsprecher: Spotify, UPnP/DLNA, Cast, AirPlay, Bluetooth, Sendspin. Webradio, Wecker und Timer starten hier.')}</p>
      ${CFG.settings.radio.length ? `<div class="chips">${CFG.settings.radio.slice(0, 5).map(r => `<button class="chip is-filter" data-fav="${esc(r.id)}">${ico('play')}${esc(r.name)}</button>`).join('')}</div>` : `<p><a href="#/radio">${T('Add web radio stations', 'Webradio-Sender hinzufügen')}</a></p>`}`;
}
// gewählte Ausgabe, nur wenn nicht Standard
function outputLineHTML() {
  return S.output && S.output.id !== 'default' ? `<p class="mono small">${T('Output', 'Ausgabe')}: <b class="${S.output.ok ? 'muted' : ''}">${esc(S.output.name)}</b>${S.output.ok ? '' : ' — ' + T('not connected', 'nicht verbunden')}</p>` : '';
}
// warum es gerade nicht lauter wird
function quietLineHTML() {
  const q = CFG.settings.quiet;
  const state = q.enabled ? T(`Quieter at night: quiet hours from ${esc(q.from)}`, `Nachts leiser: Ruhezeit ab ${esc(q.from)}`) : T('Quieter at night: quiet hours are off', 'Nachts leiser: Ruhezeit ist aus');
  if (!S.quiet) return `<p class="small"><a href="#/settings/sound" data-toquiet>${state}</a></p>`;
  return `<p class="mono small"><a href="#/settings/sound" data-toquiet>${T('Quiet hours', 'Ruhezeit')}</a> ${T('until', 'bis')} ${esc(q.to)}${q.max ? ' · ' + T(`at most ${q.max} %`, `höchstens ${q.max} %`) : ''}</p>`;
}
function playHTML(s) {
  return `
    <h3>${T('Playback', 'Wiedergabe')}</h3>
    <div class="range field"><label for="vol">${T('Volume', 'Lautstärke')}</label>
      <div class="range-row"><input id="vol" type="range" min="0" max="100" value="${s.volume}"><output class="range-out" id="vol-out">${s.volume}</output></div></div>
    <div class="row">
      ${sw('mute', s.muted, 'Mute', 'Stumm')}
      <button class="btn btn-outline btn-sm" id="vm" aria-label="${tt('Volume −5', 'Lautstärke −5')}">−5</button><button class="btn btn-outline btn-sm" id="vp" aria-label="${tt('Volume +5', 'Lautstärke +5')}">+5</button>
    </div>
    ${quietLineHTML()}
    ${alarmBoxHTML(s.alarm)}
    ${playingHTML(s.player)}
    ${outputLineHTML()}
    <div class="row"><button class="btn btn-outline btn-sm" id="br-go">${ico('sun')}${T('Briefing', 'Briefing')}</button>
      ${S.voice && S.voice.state !== 'off' ? `<button class="btn btn-outline btn-sm" id="vo-go" ${S.voice.connected && !S.voice.muted ? '' : 'disabled'}>${ico('mic')}${T('Listen', 'Zuhören')}</button>` : ''}</div>`;
}
function timeHTML(s) {
  const timers = s.timers.map(t => `<div class="item"><div><div class="t">${esc(timerName(t))}</div><div class="s">${fmtDur(t.remaining)} / ${fmtDur(t.total)}${t.paused ? ' · ' + T('paused', 'angehalten') : ''}</div>
      <div class="bar"><i style="width:${t.total ? (100 - 100 * t.remaining / t.total) : 0}%"></i></div></div>
      <button class="btn btn-outline btn-sm" data-tcancel="${t.id}" ${named(tt('Cancel timer', 'Timer abbrechen'), timerName(t))}>${ico('trash')}</button></div>`).join('');
  return `
    <h3>${T('Alarms & timers', 'Wecker & Timer')}</h3>
    ${nextAlarmHTML(s)}
    ${laterAlarmsHTML(s)}
    <div role="group" aria-labelledby="ti-h"><h4 class="part" id="ti-h">${T('Timer (rings at the end)', 'Timer (klingelt am Ende)')}</h4>
    <div class="list">${timers || `<p>${T('No timer running.', 'Kein Timer läuft.')}</p>`}</div>
    <div class="chips">${[1, 5, 10, 15, 30, 60].map(m => `<button class="chip is-filter" data-quick="${m}"${named(tt('Start timer', 'Timer starten'), m + ' min')}>${m} min</button>`).join('')}</div></div>
    <div role="group" aria-labelledby="sl-h"><h4 class="part" id="sl-h">${T('Sleep timer (stops the music)', 'Schlummertimer (beendet die Musik)')}: <b class="muted">${s.sleepSecs ? fmtDur(s.sleepSecs) : T('off', 'aus')}</b></h4>
    <div class="chips">${[15, 30, 45, 60, 90].map(m => `<button class="chip is-filter" data-sleep="${m}"${named(tt('Sleep timer', 'Schlummertimer'), m + ' min')}>${m} min</button>`).join('')}${s.sleepSecs ? `<button class="chip is-filter" data-sleep="0"${named(tt('Sleep timer', 'Schlummertimer'), tt('off', 'aus'))}>${T('Off', 'Aus')}</button>` : ''}</div>
    <form class="row" id="sl-form" data-nodirty><div class="field"><label for="sl-min">${T('Other time (minutes)', 'Andere Zeit (Minuten)')}</label><input class="input" id="sl-min" type="number" min="1" max="600" required value="${esc(sleepMin)}"></div>
      <button class="btn btn-outline btn-sm" style="align-self:end">${ico('play')}${T('Start', 'Start')}</button></form></div>`;
}
function btHTML(s) {
  const bt = s.bluetooth;
  return `
    <h3>Bluetooth</h3>
    <p>${s.btMode === 'always' ? T('Always visible and ready to pair.', 'Immer sichtbar und koppelbereit.')
      : bt.open ? T('Pairing window <b>open</b>: pair now.', 'Kopplungs-Fenster <b>offen</b>: jetzt koppeln.')
        : can('buttons') ? T('Not visible. Press the Bluetooth button on the speaker or open the window here; paired phones reconnect by themselves.',
          'Nicht sichtbar. Bluetooth-Knopf am Lautsprecher drücken oder hier das Fenster öffnen; gekoppelte Handys verbinden sich selbst.')
          : T('Not visible. Open the window here or in Home Assistant; paired phones reconnect by themselves.',
            'Nicht sichtbar. Hier oder in Home Assistant das Fenster öffnen; gekoppelte Handys verbinden sich selbst.')}</p>
    ${s.btMode === 'always' ? '' : `<button class="btn btn-outline btn-sm" id="bt-toggle">${ico('bt')}${bt.open ? T('Close pairing', 'Kopplung schließen') : T('Open pairing (2 min)', 'Kopplung öffnen (2 Min.)')}</button>`}`;
}
function svcHTML(s) {
  return (s.sys.services || []).filter(v => v.enabled).map(v => `<div class="status" data-state="${v.failing ? 'bad' : v.running ? 'ok' : 'off'}"><span class="name">${esc(errMsg(v.title))}</span><span class="row">${v.missing ? T('not installed', 'nicht installiert') : v.failing ? T(`keeps failing, retry in ${v.waitSecs} s`, `fällt aus, neuer Versuch in ${v.waitSecs} s`) : v.running ? T('running', 'läuft') : T('not running', 'läuft nicht')}</span></div>`).join('') +
    (!(s.device && s.device.link) ? '' : `<div class="status" data-state="${s.device.linkOK ? 'ok' : 'bad'}"><span class="name">${esc(s.device.link)}</span><span class="row">${s.device.linkOK ? T('connected', 'verbunden') : T('not connected', 'nicht verbunden')}</span></div>`);
}
function fillOverview() {
  const s = S;
  patch($('#c-play'), playHTML(s));
  $('#c-voice').classList.toggle('hidden', !(S.voice && S.voice.state !== 'off'));
  patch($('#c-voice'), voiceHTML());
  patch($('#c-warn'), pairHTML() + warnHTML());
  patch($('#c-now'), nowHTML());
  patch($('#c-ann'), annHTML());
  patch($('#c-time'), timeHTML(s));
  // Bluetooth-Karte nur, wenn der Agent eingeschaltet und installiert ist (ältere Versionen ohne Dienstliste: immer)
  const agent = (s.sys.services || []).find(v => v.process === 'btagent');
  $('#c-bt').classList.toggle('hidden', !!(s.sys.services && s.sys.services.length) && !(agent && agent.enabled && !agent.missing));
  patch($('#c-bt'), btHTML(s));
  patch($('#c-svc'), svcHTML(s));
  bindOverview();
}
function bindOverview() {
  ['vol', 'vol2'].forEach(id => {
    const vol = $('#' + id); if (!vol) return;
    vol.oninput = () => { dragging = true; $('#' + id + '-out').textContent = vol.value; };
    vol.onchange = () => { dragging = false; act(() => api('/api/volume', 'POST', { volume: +vol.value })); };
  });
  $$('[data-fav]').forEach(b => b.onclick = () => act(() => api('/api/radio/play', 'POST', { index: CFG.settings.radio.findIndex(r => r.id === b.dataset.fav) })));
  bindSw($('#c-play'));
  const m = $('#mute'); if (m) m.onchange = () => act(() => api('/api/mute', 'POST', { muted: swVal('mute') }));
  const f = (id, fn) => { const e = $(id); if (e) e.onclick = fn; };
  f('#vm', () => act(() => api('/api/volume', 'POST', { delta: -5 })));
  f('#vp', () => act(() => api('/api/volume', 'POST', { delta: 5 })));
  f('#vm2', () => act(() => api('/api/volume', 'POST', { delta: -5 })));
  f('#vp2', () => act(() => api('/api/volume', 'POST', { delta: 5 })));
  f('#a-stop', () => act(() => api('/api/alarm/stop', 'POST', {})));
  f('#a-snooze', () => act(() => api('/api/alarm/snooze', 'POST', {})));
  f('#p-stop', () => act(() => api('/api/radio/stop', 'POST', {})));
  f('#bt-toggle', () => act(() => api('/api/bluetooth/pairing', 'POST', { action: 'toggle' })));
  $$('[data-quick]').forEach(b => b.onclick = () => act(() => api('/api/timers', 'POST', { seconds: b.dataset.quick * 60 }), tt('Timer started', 'Timer gestartet')));
  bindTimerCancel();
  bindMove();
  bindNow();
  $$('[data-ssp]').forEach(b => b.onclick = () => act(() => api('/api/sendspin/pairing', 'POST', { action: b.dataset.ssp })));
  const sleep = m => act(() => api('/api/sleep', 'POST', { minutes: m }), m ? tt('Sleep timer set', 'Schlummertimer gesetzt') : tt('Sleep timer off', 'Schlummertimer aus'));
  $$('[data-sleep]').forEach(b => b.onclick = () => sleep(+b.dataset.sleep));
  $('#sl-min').oninput = e => { sleepMin = e.target.value; };
  $('#sl-form').onsubmit = e => {
    e.preventDefault();
    const minutes = +$('#sl-min').value;
    sleepMin = '';
    $('#sl-min').blur();
    sleep(minutes);
  };
  bindAnnounce();
  f('#br-go', () => act(() => api('/api/briefing/start', 'POST', {}), tt('Briefing starts', 'Briefing beginnt')));
  f('#vo-go', () => act(() => api('/api/voice/listen', 'POST', {})));
}
function bindAnnounce() {
  bindSeg($('#c-ann'));
  const to = $('#ann-to'); if (to) to.onchange = () => { annTo = segVal('ann-to'); };
  $$('[data-ann]').forEach(b => b.onclick = () => act(() => announce(b.dataset.ann)));
}
// Überall: nennt die Lautsprecher, die die Durchsage nicht angenommen haben
async function announce(tone) {
  const everywhere = annTo === '*' && !!$('#ann-to');
  const r = await api('/api/announce', 'POST', everywhere ? { tone, targets: ['*'] } : { tone });
  const missed = (r.failed || []).map(x => x.name).join(', ');
  if (missed) toast(tt('Not reached: ', 'Nicht erreicht: ') + missed, 'error');
}
// Anzeigen, die sich laufend ändern; die Elemente bleiben (redraw.js), auch der Fokus und Eingetipptes
function tickOverview() {
  if (dragging || !$('#c-kpi')) return; // Regler in der Hand, oder noch nicht gezeichnet
  const sig = JSON.stringify({ ...S, now: 0, buttons: 0, sys: { ...S.sys, uptimeSecs: Math.floor(S.sys.uptimeSecs / 60) } }) + (S.timers.map(t => t.remaining).join());
  if (sig === lastSig) return;
  lastSig = sig;
  $('#vol2').value = S.volume;
  $('#vol2-out').textContent = S.volume;
  patch($('#c-kpi'), kpisHTML(S));
  fillOverview();
}

PAGES.overview = { view: viewOverview, bind: fillOverview, tick: tickOverview, enter: () => { lastSig = ''; } };
