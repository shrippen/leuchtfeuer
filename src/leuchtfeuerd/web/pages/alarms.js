'use strict';
// Seite „alarms“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

const timersHTML = () => S.timers.map(t => `<div class="item"><div><div class="t">${esc(timerName(t))}</div><div class="s">${fmtDur(t.remaining)}${t.paused ? ' · ' + T('paused', 'angehalten') : ''}</div></div><button class="btn btn-outline btn-sm" data-tcancel="${t.id}" ${named(tt('Cancel timer', 'Timer abbrechen'), timerName(t))}>${ico('trash')}</button></div>`).join('');
// was nur für den nächsten Termin gilt und kein Feld hat, bleibt beim Speichern erhalten
// Ein neues Datum ist ein neuer Termin: Aussetzen und Verschieben früherer Termine enden. Beim Wiedereinschalten endet eine
// vergangene Verschiebung, sonst klingelte er nie.
const keepOnce = (a = {}, onDate = '', enabled = false) => {
  if (onDate && onDate !== a.onDate) return { skipDate: '' };
  const again = onDate && enabled && !a.enabled, moveOver = a.move && Date.parse(a.move.to) <= Date.parse(S.now);
  return { skipDate: a.skipDate || '', move: again && moveOver ? undefined : a.move };
};
const movedBtn = a => isMoved(a) ? `<button class="btn btn-outline btn-sm" data-amove="0" data-id="${esc(a.id)}"${named(tt('Undo the one-time move', 'Einmaliges Verschieben zurücknehmen'), a.name)}>${T('Once at', 'Einmal um')} ${fmtTime(ringTime(a) && isMoved(a, ringTime(a)) ? ringTime(a) : a.move.to)} ${T('— undo', '— zurücknehmen')}</button>` : '';
// Einmaliger Wecker (onDate): der nächste Tag, an dem es am Lautsprecher so spät wird: heute oder morgen
function nextDay(time) {
  const day = S.now.slice(0, 10), next = new Date(day + 'T12:00:00Z');
  if (time > S.now.slice(11, 16)) return day;
  next.setUTCDate(next.getUTCDate() + 1);
  return next.toISOString().slice(0, 10);
}
// Ein eingeschalteter Wecker, dessen Tag vorbei ist, bekommt den nächsten: So klingelt er nach dem Einschalten wieder.
// Unverändert bleibt er, wie er ist: Er schlummert vielleicht gerade oder ist verschoben.
function onceDate(date, time, enabled, id) {
  const old = CFG.settings.alarms.find(a => id && a.id === id) || {};
  if (old.enabled && old.onDate === date && old.time === time) return date;
  const past = !date || date + 'T' + time <= S.now.slice(0, 16);
  return past && (enabled || !date) ? nextDay(time) : date;
}
const skipBtn = a => {
  if (!a.id || !a.enabled || (a.onDate && !a.skipDate)) return '';
  const btn = (v, html, label) => `<button class="btn btn-outline btn-sm" data-askip="${esc(a.id)}" data-v="${v}"${named(label, a.name)}>${html}</button>`;
  return a.skipDate ? btn(0, T('Ring after all', 'Doch klingeln'), tt('Ring after all', 'Doch klingeln'))
    : btn(1, ico('skip') + T('Skip next', 'Nächstes Mal aussetzen'), tt('Skip next', 'Nächstes Mal aussetzen'));
};
// Weicht dieser Wecker vom gespeicherten ab? Was fehlt, gilt wie leer: Der Dienst lässt leere Felder weg.
function isEdited(a) {
  if (!dirtySavers.has('a-save')) return false;
  const old = CFG.settings.alarms.find(x => x.id === a.id) || {};
  const plain = v => JSON.stringify(Array.isArray(v) ? [...v].sort() : v || '');
  return Object.keys(a).some(k => k === 'days' ? plain(a.days || []) !== plain(old.days || []) : plain(a[k]) !== plain(old[k]));
}
// Was gespeichert ist, klingelt so; ungespeicherte Änderungen kennt der Dienst noch nicht
const ringLine = a => isEdited(a) ? T('After saving, this line says when it rings.', 'Nach dem Speichern steht hier, wann er klingelt.') : ringHTML(a);
// gewählt, auch wenn noch nicht gespeichert
const holidayRegion = () => draft.holidays ?? CFG.settings.holidays;
const alarmTitle = (name, time) => `${name || tt('Alarm', 'Wecker')}, ${time}`;
// selten Gebrauchtes; aufgeklappt bleibt aufgeklappt, auch nach dem Neuzeichnen (Kennung, neue Wecker ohne: Nummer)
const moreOpen = new Set();
const moreKey = (a, i) => a.id || 'neu' + i;
function moreHTML(a, i) {
  return `<details class="fold wide" data-more="${esc(moreKey(a, i))}" ${moreOpen.has(moreKey(a, i)) ? 'open' : ''}><summary>${can('ring') ? T('Fade-in, snooze, sunrise light', 'Anstieg, Schlummern, Lichtwecker') : T('Fade-in, snooze, stop', 'Anstieg, Schlummern, Stoppen')}</summary>
      <div class="alarm">
      <div>${fld('a-ramp-' + i, 'Fade-in (seconds)', 'Anstieg (Sekunden)', a.rampSecs, 'type="number" min="0" max="1800"')}${presets('a-ramp-' + i, [0, 30, 60, 120], ' s', a.rampSecs)}</div>
      <div>${fld('a-snz-' + i, 'Snooze (minutes)', 'Schlummern (Minuten)', a.snoozeMin, 'type="number" min="0" max="60"')}${presets('a-snz-' + i, [5, 9, 10, 15], ' min', a.snoozeMin)}</div>
      <div>${fld('a-max-' + i, 'Stop after (minutes)', 'Stoppen nach (Minuten)', a.maxMins, 'type="number" min="0" max="240"')}${presets('a-max-' + i, [15, 30, 60], ' min', a.maxMins)}</div>
      ${can('ring') ? fld('a-sun-' + i, 'Sunrise light before (minutes, 0 = off)', 'Lichtwecker vorher (Minuten, 0 = aus)', a.sunriseMin || 0, 'type="number" min="0" max="60"') : ''}
      <div>${fld('a-fade-' + i, 'Fade out when stopped (seconds)', 'Beim Stoppen ausblenden (Sekunden)', a.fadeOutSecs || 0, 'type="number" min="0" max="120"')}${presets('a-fade-' + i, [0, 10, 30], ' s', a.fadeOutSecs || 0)}</div>
      </div></details>`;
}
// Wann der Wecker klingelt: nach Wochentagen oder einmal an einem Datum
function whenHTML(a, i) {
  const once = !!a.onDate, only = rep => (rep === 'once') === once ? '' : 'hidden';
  return `<div class="field wide"><span class="field-label">${T('Rings', 'Klingelt')}</span>${seg('a-rep-' + i, [['days', 'On weekdays', 'Nach Wochentagen'], ['once', 'Once', 'Einmal']], once ? 'once' : 'days')}</div>
      <div class="field wide ${only('once')}" data-rep="once"><label for="a-date-${i}">${T('Date (the alarm switches itself off afterwards)', 'Datum (danach schaltet sich der Wecker aus)')}</label><input class="input date-field" id="a-date-${i}" type="date" min="${S.now.slice(0, 10)}" value="${esc(a.onDate || '')}"></div>
      <div class="field wide ${only('days')}" data-rep="days"><span class="field-label">${T('Days (none = every day)', 'Tage (keine = täglich)')}</span>
        <div class="chips">${DAYS.map(([d, en, de]) => `<button type="button" class="chip is-filter a-day" data-d="${d}" aria-pressed="${(a.days || []).includes(d)}">${T(en, de)}</button>`).join('')}</div></div>
      <div class="wide ${only('days')}" data-rep="days">${sw('a-hol-' + i, a.skipHolidays, 'Not on public holidays', 'Nicht an Feiertagen')}<p class="small" id="a-nohol-${i}" role="status">${noCalendar(a.skipHolidays, holidayRegion()) ? T(...NO_CALENDAR) : ''}</p></div>`;
}
function viewAlarms() {
  const A = draft.alarms || (draft.alarms = JSON.parse(JSON.stringify(CFG.settings.alarms)));
  const radios = CFG.settings.radio;
  const alarmCard = (a, i) => `<div class="card" data-tier="${a.enabled ? 'yellow' : ''}" data-ai="${i}" data-key="${esc(a.id)}" role="group" aria-labelledby="a-h-${i}">
    <h4 class="sr-only" id="a-h-${i}">${esc(alarmTitle(a.name, a.time))}</h4>
    <div class="row between"><input class="input date-field time-in a-time" type="time"${named(tt('Time', 'Uhrzeit'), a.name)} value="${esc(a.time)}">${sw('a-en-' + i, a.enabled, 'Enabled', 'Aktiv', a.name)}</div>
    ${a.id ? `<p class="small" data-ring="${esc(a.id)}">${ringLine(a)}</p>` : ''}
    <div class="alarm">
      ${fld('a-name-' + i, 'Name', 'Name', a.name)}
      <div class="field"><label for="a-src-${i}">${T('Sound', 'Ton')}</label><select class="select a-src" id="a-src-${i}"><option value="tone">${tt('Beeps', 'Signalton')}</option>
        ${radios.map(r => `<option value="radio:${esc(r.id)}" ${a.source === 'radio:' + r.id ? 'selected' : ''}>${esc(r.name)}</option>`).join('')}${goneOption(a.source)}
        <option value="briefing" ${a.source === 'briefing' ? 'selected' : ''}>${tt('Briefing (chime, briefing, then station)', 'Briefing (Gong, Briefing, danach Sender)')}</option>
        <option value="url" ${(a.source || '').startsWith('url:') ? 'selected' : ''}>${tt('Address (stream or file) …', 'Adresse (Stream oder Datei) …')}</option></select></div>
      <div class="field ${(a.source || '').startsWith('url:') ? '' : 'hidden'}" id="a-urlf-${i}"><label for="a-url-${i}">${T('Address', 'Adresse')}</label><input class="input" id="a-url-${i}" value="${esc((a.source || '').startsWith('url:') ? a.source.slice(4) : '')}" placeholder="https://"></div>
      ${goneHint(a.source, 'The chosen station was deleted. The alarm rings with the beeps until you choose another sound.', 'Der gewählte Sender wurde gelöscht. Der Wecker klingelt mit dem Signalton, bis ein anderer Ton gewählt ist.')}
      ${whenHTML(a, i)}
      <div>${fld('a-vol-' + i, 'Volume % (0 = unchanged)', 'Lautstärke % (0 = unverändert)', a.volume, 'type="number" min="0" max="100"')}${presets('a-vol-' + i, [20, 30, 40, 60], ' %', a.volume)}</div>
      ${moreHTML(a, i)}
    </div>
    <div class="row"><button class="btn btn-outline btn-sm" data-adel="${i}"${named(tt('Delete', 'Löschen'), a.name)}>${ico('trash')}${T('Delete', 'Löschen')}</button>
      ${skipBtn(a)}${movedBtn(a)}</div></div>`;
  return `
  <div class="grid">
    <div class="card" data-tier="cyan" data-nodirty><h3>${T('Timers', 'Timer')}</h3>
      <div class="chips">${[1, 3, 5, 10, 15, 30, 45, 60].map(m => `<button class="chip is-filter" data-quick="${m}">${m} min</button>`).join('')}</div>
      <div class="row"><div class="field" style="flex:1;min-width:8rem"><label for="t-name">${T('Name (optional)', 'Name (optional)')}</label><input class="input" id="t-name"></div>
        <div class="field" style="width:7rem"><label for="t-min">${T('Minutes', 'Minuten')}</label><input class="input" id="t-min" type="number" min="1" max="1440" value="20"></div>
        <button class="btn btn-accent btn-sm" id="t-start" style="align-self:end">${ico('play')}${T('Start', 'Start')}</button></div>
      <div class="list" id="t-list">${timersHTML()}</div></div>
    <div class="card"><h3>${T('Time zone', 'Zeitzone')}</h3>
      <p>${T('Alarms, timers and the briefing use this time zone, whatever the system clock of the device is set to.', 'Wecker, Timer und Briefing nutzen diese Zeitzone, egal worauf die Systemuhr des Geräts eingestellt ist.')}</p>
      <div class="stack" id="tz-box"><div class="row"><input class="input" id="tz" list="tzs" aria-label="${tt('Time zone', 'Zeitzone')}" value="${esc(draft.timezone ?? CFG.settings.timezone)}" style="max-width:16rem"><datalist id="tzs">${timeZones().map(z => `<option value="${z}">`).join('')}</datalist>
        <button class="btn btn-outline btn-sm" id="tz-save" data-scope="#tz-box">${ico('save')}${T('Save', 'Speichern')}</button></div>
      ${browserTZ() && browserTZ() !== CFG.settings.timezone ? `<p class="small">${T('This browser uses', 'Dieser Browser nutzt')} <button type="button" class="chip is-filter" id="tz-mine">${esc(browserTZ())}</button></p>` : ''}</div>
      <p class="mono small">${T('Speaker time', 'Zeit am Lautsprecher')}: <span id="spk-time">${fmtTime(S.now)}</span>${S.clock && S.clock.checked ? ` · ${T('deviation', 'Abweichung')} ${(S.clock.offsetMs / 1000).toFixed(1)} s` : ''}</p>
      <div class="field" id="hol-box"><label for="hol">${T('Public holidays (for "not on holidays")', 'Feiertage (für „nicht an Feiertagen“)')}</label><div class="row"><select class="select" id="hol" style="max-width:16rem">${holidayOptions(holidayRegion())}</select>
        <button class="btn btn-outline btn-sm" id="hol-save" data-scope="#hol-box">${ico('save')}${T('Save', 'Speichern')}</button></div>${S.holiday ? `<p class="small">${T('Today', 'Heute')}: ${esc(S.holiday)}</p>` : ''}</div></div>
  </div>
  <h3 class="mono muted small" style="margin:1.6rem 0 .6rem">${T('ALARMS', 'WECKER')}</h3>
  <p class="hint">${T('If a station does not start within 15 s or stops early, the built-in alarm tone rings instead.', 'Startet ein Sender nicht binnen 15 s oder bricht er ab, klingelt stattdessen der eingebaute Weckton.')}</p>
  ${A.length ? '' : `<div class="empty"><p>${T('No alarm yet.', 'Noch kein Wecker.')}</p><button class="btn btn-accent btn-sm" id="a-first" data-for="a-save">${ico('plus')}${T('Alarm at 7:00 on weekdays', 'Wecker um 7:00 an Werktagen')}</button></div>`}
  <div class="grid" id="a-list">${A.map(alarmCard).join('')}</div>
  <div class="row" style="margin-top:1.2rem"><button class="btn btn-outline btn-sm" id="a-add" data-for="a-save">${ico('plus')}${T('Add alarm', 'Wecker hinzufügen')}</button>
    <button class="btn btn-accent btn-sm" id="a-save" data-scope="[data-ai]">${ico('save')}${T('Save alarms', 'Wecker speichern')}</button></div>`;
}
// Die Karten in der Reihenfolge der Liste: Bei mehreren Spalten stehen sie anders im Dokument (layoutGrids).
const alarmCards = () => $$('#view [data-ai]').sort((a, b) => a.dataset.ai - b.dataset.ai);
function collectAlarms() {
  const date = (i, time) => segVal('a-rep-' + i) === 'once' ? onceDate($(`#a-date-${i}`).value, time, swVal('a-en-' + i), (draft.alarms[i] || {}).id) : '';
  return alarmCards().map((c, i) => ({ c, i, time: $('.a-time', c).value || '07:00' })).map(({ c, i, time }) => ({
    id: (draft.alarms[i] || {}).id || '', time,
    name: $(`#a-name-${i}`).value, enabled: swVal('a-en-' + i), source: $(`#a-src-${i}`).value,
    onDate: date(i, time),
    days: $$('.a-day[aria-pressed="true"]', c).map(b => +b.dataset.d),
    volume: +$(`#a-vol-${i}`).value || 0, rampSecs: +$(`#a-ramp-${i}`).value || 0, snoozeMin: +$(`#a-snz-${i}`).value || 0, maxMins: +$(`#a-max-${i}`).value || 0,
    sunriseMin: $(`#a-sun-${i}`) ? +$(`#a-sun-${i}`).value || 0 : (draft.alarms[i] || {}).sunriseMin || 0, fadeOutSecs: +$(`#a-fade-${i}`).value || 0, skipHolidays: swVal('a-hol-' + i),
    ...keepOnce(draft.alarms[i], date(i, time), swVal('a-en-' + i)),
  })).map((a, i) => a.source === 'url' ? { ...a, source: 'url:' + $(`#a-url-${i}`).value.trim() } : a);
}
// Aussetzen und Verschieben sind sofort gespeichert. Der Entwurf übernimmt nur sie: Ungespeichertes bleibt stehen
function takeOnce() {
  draft.alarms.forEach(a => {
    const now = CFG.settings.alarms.find(x => a.id && x.id === a.id);
    if (now) { Object.assign(a, { skipDate: now.skipDate, move: now.move }); }
  });
}
// der neue Wecker steht über dem Knopf, der ihn anlegt, am Handy außerhalb des Bilds
function showNewAlarm() {
  const card = alarmCards().pop(), time = $('.a-time', card);
  card.scrollIntoView({ block: 'center' });
  time.focus({ preventScroll: true });
  toast(tt('New alarm: set the time, then save.', 'Neuer Wecker: Uhrzeit stellen, dann speichern.'), 'ok');
}
// nach dem Speichern: wann klingelt, was gerade geändert wurde?
async function saveAlarms() {
  const old = CFG.settings.alarms, open = (draft.alarms || []).map((a, i) => moreOpen.delete('neu' + i));
  await api('/api/settings/alarms', 'PUT', draft.alarms); delete draft.alarms;
  await loadCfg(); await refresh();
  CFG.settings.alarms.forEach((a, i) => { if (open[i]) { moreOpen.add(a.id); } }); // neue haben jetzt eine Kennung
  const changed = CFG.settings.alarms.filter(a => a.enabled && JSON.stringify(a) !== JSON.stringify(old.find(o => o.id === a.id)));
  if (changed.length !== 1) return null;
  // erst fragen, wenn alles gespeichert ist: Eine neue Zeitzone verschiebt auch den Wecker
  return () => { const text = savedText(changed[0], tt('en', 'de')); return text && tt(`Saved. ${text}`, `Gespeichert. ${text}`); };
}
async function skipAlarm(id, skip) {
  await api('/api/alarms/skip', 'POST', { id, skip });
  await loadCfg(); await refresh();
  draft.alarms = collectAlarms(); takeOnce(); render();
}
// Titel für den Vorleser: die eingestellte Zeit, nicht die gespeicherte
function retitle(card, i) { $('#a-h-' + i).textContent = alarmTitle($('#a-name-' + i).value, $('.a-time', card).value || '07:00'); }
// „Nicht an Feiertagen“ ohne gewählten Kalender bewirkt nichts: gleich beim Einschalten sagen
function showNoCalendar() {
  alarmCards().forEach((c, i) => {
    const html = noCalendar(swVal('a-hol-' + i), $('#hol').value) ? T(...NO_CALENDAR) : '', p = $('#a-nohol-' + i);
    if (p.innerHTML !== html) { p.innerHTML = html; }
  });
}
function bindAlarms() {
  bindSw($('#view'));
  $$('.a-day').forEach(b => b.onclick = () => b.setAttribute('aria-pressed', b.getAttribute('aria-pressed') !== 'true'));
  $('#hol').addEventListener('change', () => { draft.holidays = $('#hol').value; showNoCalendar(); });
  $('#tz').addEventListener('input', () => { draft.timezone = $('#tz').value; });
  alarmCards().forEach((c, i) => {
    bindSeg(c);
    $('#a-hol-' + i).addEventListener('change', showNoCalendar);
    c.addEventListener('input', () => retitle(c, i));
    $('#a-rep-' + i).addEventListener('change', () => {
      const rep = segVal('a-rep-' + i), date = $('#a-date-' + i);
      date.value = date.value || nextDay($('.a-time', c).value || '07:00');
      $$('[data-rep]', c).forEach(e => e.classList.toggle('hidden', e.dataset.rep !== rep));
    });
  });
  const keep = () => { draft.alarms = collectAlarms(); };
  const addAlarm = () => { keep(); draft.alarms.push({ id: '', time: '07:00', name: tt('Alarm', 'Wecker'), days: [1, 2, 3, 4, 5], enabled: true, source: 'tone', volume: 40, rampSecs: 60, snoozeMin: 9, maxMins: 30 }); markDirtyIds(['a-save']); render(); showNewAlarm(); };
  $('#a-add').onclick = addAlarm;
  const af = $('#a-first'); if (af) af.onclick = addAlarm;
  bindPresets($('#view'));
  saver('a-save', () => { keep(); return saveAlarms(); }, tt('Saved', 'Gespeichert'));
  const list = { get: () => draft.alarms, keep, box: '#a-list', entry: 'data-ai', saver: 'a-save' };
  $$('[data-adel]').forEach(b => b.onclick = () => removeEntry(list, +b.dataset.adel, tt('Alarm', 'Wecker')));
  $$('[data-quick]').forEach(b => b.onclick = () => act(() => api('/api/timers', 'POST', { seconds: b.dataset.quick * 60 }), tt('Timer started', 'Timer gestartet')));
  bindTimerCancel();
  const startTimer = () => act(() => api('/api/timers', 'POST', { name: $('#t-name').value, seconds: Math.round($('#t-min').value * 60) }), tt('Timer started', 'Timer gestartet'));
  $('#t-start').onclick = startTimer;
  ['#t-name', '#t-min'].forEach(f => onEnter($(f), startTimer));
  const tm = $('#tz-mine'); if (tm) tm.onclick = () => { $('#tz').value = draft.timezone = browserTZ(); dirty = true; };
  saver('tz-save', async () => { await api('/api/settings/timezone', 'PUT', { timezone: $('#tz').value }); delete draft.timezone; await loadCfg(); }, tt('Saved', 'Gespeichert'));
  saver('hol-save', async () => { await api('/api/settings/holidays', 'PUT', { region: $('#hol').value }); delete draft.holidays; await loadCfg(); }, tt('Saved', 'Gespeichert'));
  $$('.a-src').forEach(sel => sel.onchange = () => $('#a-urlf-' + sel.id.split('-').pop()).classList.toggle('hidden', sel.value !== 'url'));
  bindMove(() => { keep(); takeOnce(); render(); });
  $$('[data-askip]').forEach(b => b.onclick = () => act(() => skipAlarm(b.dataset.askip, b.dataset.v === '1'), () => ringText(CFG.settings.alarms.find(a => a.id === b.dataset.askip) || {}, tt('en', 'de'))));
  $$('[data-more]').forEach(d => d.ontoggle = () => { moreOpen[d.open ? 'add' : 'delete'](d.dataset.more); });
}

function tickAlarms() {
  // ohne Entwurf wird gerade gespeichert
  const shown = dirtySavers.has('a-save') && draft.alarms ? collectAlarms() : CFG.settings.alarms;
  $$('[data-ring]').forEach(e => { const a = shown.find(x => x.id === e.dataset.ring), h = a ? ringLine(a) : ''; if (e.dataset.sig !== h) { e.dataset.sig = h; e.innerHTML = h; } });
  const l = $('#t-list'), sig = JSON.stringify(S.timers);
  if (l && l.dataset.sig !== sig) {
    l.dataset.sig = sig; patch(l, timersHTML());
    bindTimerCancel(l);
  }
  const t = $('#spk-time'); if (t) t.textContent = fmtTime(S.now);
}

PAGES.alarms = { view: viewAlarms, bind: bindAlarms, tick: tickAlarms };
