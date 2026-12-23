'use strict';
// Seite „briefing“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

const BTYPES = {
  greeting: ['Greeting, date, holiday', 'Begrüßung, Datum, Feiertag'], weather: ['Weather (Open-Meteo)', 'Wetter (Open-Meteo)'],
  warnings: ['Severe weather warnings (DWD)', 'Unwetterwarnungen (DWD)'], pollen: ['Pollen (DWD)', 'Pollenflug (DWD)'],
  calendar: ['Calendar (ICS)', 'Kalender (ICS)'], podcast: ['News / podcast', 'Nachrichten / Podcast'],
  ha: ['Home Assistant template', 'Home-Assistant-Vorlage'], text: ['Own text', 'Eigener Text'],
};
let pollenRegions = null;
function briefItemHTML(it, i, n) {
  const name = tt(...BTYPES[it.type]);
  const head = `<div class="row between"><b>${grip()}${T(...BTYPES[it.type])}</b><div class="row">${sw('bi-on-' + i, it.on, 'On', 'An', name)}
    <button class="btn btn-outline btn-sm" data-bmv="${i}" data-d="-1" ${i ? '' : 'disabled'}${named(tt('Up', 'Nach oben'), name)}>${ico('arrowUp')}</button>
    <button class="btn btn-outline btn-sm" data-bmv="${i}" data-d="1" ${i < n - 1 ? '' : 'disabled'}${named(tt('Down', 'Nach unten'), name)}>${ico('arrowDown')}</button>
    <button class="btn btn-outline btn-sm" data-bdel2="${i}"${named(tt('Delete', 'Löschen'), name)}>${ico('trash')}</button></div></div>`;
  let body = '';
  if (it.type === 'calendar') body = `<div class="alarm">${fld('bi-name-' + i, 'Name (spoken)', 'Name (wird gesprochen)', it.name)}
      <div class="field"><label for="bi-days-${i}">${T('Day', 'Tag')}</label><select class="select" id="bi-days-${i}">${[[0, 'today', 'heute'], [1, 'tomorrow (e.g. waste collection)', 'morgen (z. B. Müllabfuhr)'], [2, 'in 2 days', 'übermorgen']].map(([v, en, de]) => `<option value="${v}" ${+it.days === v ? 'selected' : ''}>${tt(en, de)}</option>`).join('')}</select></div>
      <div class="field wide"><label for="bi-url-${i}">${T('Calendar address (ICS / webcal)', 'Kalender-Adresse (ICS / webcal)')}${hp('ics')}</label><input class="input" id="bi-url-${i}" value="${esc(it.url)}" placeholder="https://…/basic.ics"></div>
      <div class="wide"><span class="field-label">${T('Where to find the address', 'Wo es die Adresse gibt')}</span><div class="chips">${Object.keys(CALHELP).map(k => `<button type="button" class="chip is-filter" data-calhelp="${i}" data-k="${k}" data-nodirty>${Array.isArray(CALHELP[k][0]) ? T(...CALHELP[k][0]) : esc(CALHELP[k][0])}</button>`).join('')}</div>
        <p class="small hidden" id="bi-calhelp-${i}"></p>
        <div class="row"><button type="button" class="btn btn-outline btn-sm" data-calcheck="${i}" data-nodirty>${ico('test')}${T('Check address', 'Adresse prüfen')}</button></div><p class="small mono" id="bi-calres-${i}"></p></div></div>`;
  else if (it.type === 'podcast') body = `<div class="alarm"><div class="field wide"><label for="bi-pre-${i}">${T('Podcast', 'Podcast')}</label><select class="select bi-pre" id="bi-pre-${i}" data-i="${i}">
      ${CFG.podcasts.map(p => `<option value="${esc(p.url)}" ${p.url === it.url ? 'selected' : ''}>${esc(p.name)}</option>`).join('')}<option value="" ${CFG.podcasts.some(p => p.url === it.url) ? '' : 'selected'}>${tt('Other feed …', 'Anderer Feed …')}</option></select></div>
      <div class="field wide ${CFG.podcasts.some(p => p.url === it.url) ? 'hidden' : ''}" id="bi-urlf-${i}"><label for="bi-url-${i}">${T('Feed address (RSS)', 'Feed-Adresse (RSS)')}</label><input class="input" id="bi-url-${i}" value="${esc(it.url)}" placeholder="https://"></div></div>`;
  else if (it.type === 'ha') body = `<div class="field"><label for="bi-sens-${i}">${T('Insert a sensor', 'Sensor einfügen')}${hp('template')}</label><select class="select bi-sens" id="bi-sens-${i}" data-i="${i}" data-nodirty><option value="">${haOpts && haOpts.sensors && haOpts.sensors.length ? tt('Choose a sensor …', 'Sensor wählen …') : (CFG.settings.homeAssistant || {}).url ? tt('loading sensors …', 'Sensoren laden …') : tt('Set up Home Assistant first', 'Erst Home Assistant einrichten')}</option>${(haOpts && haOpts.sensors || []).map(x => `<option value="${esc(x.id)}" data-unit="${esc(x.unit || '')}">${esc(x.name)} (${esc(x.id)})</option>`).join('')}</select></div>
      <div class="field"><label for="bi-text-${i}">${T('Spoken text with values', 'Gesprochener Text mit Werten')}</label><textarea class="input" rows="2" id="bi-text-${i}" placeholder="${tt('Travel time to work: ', 'Fahrzeit zur Arbeit: ')}{{ states('sensor.travel_time') }} ${tt('minutes.', 'Minuten.')}">${esc(it.text)}</textarea></div>`;
  else if (it.type === 'text') body = `<div class="field"><label for="bi-text-${i}">${T('Text', 'Text')}</label><textarea class="input" rows="2" id="bi-text-${i}">${esc(it.text)}</textarea></div>`;
  else if (it.type === 'pollen') body = `<div class="field"><label for="bi-reg-${i}">${T('Region', 'Region')}</label><select class="select bi-reg" id="bi-reg-${i}" data-v="${it.region || 0}">
      ${pollenRegions ? pollenRegions.map(r => `<option value="${r.id}" ${r.id === it.region ? 'selected' : ''}>${esc(r.name)}</option>`).join('') : `<option value="${it.region || 0}">${it.region ? tt('Region ', 'Region ') + it.region : tt('loading …', 'lädt …')}</option>`}</select></div>`;
  return `<div class="item" data-bi2="${i}" data-di="${i}"><div class="stack" style="width:100%">${head}${body}</div></div>`;
}
// Wo es die Kalender-Adresse gibt (je Anbieter ein kurzer Weg)
const CALHELP = {
  nextcloud: ['Nextcloud', 'Calendar > ⋯ beside the calendar > Share > "Share link" > copy the subscription link (ends in ?export).', 'Kalender > ⋯ neben dem Kalender > Teilen > „Link teilen“ > Abo-Link kopieren (endet auf ?export).'],
  google: ['Google', 'Google Calendar on the web > Settings > the calendar > "Secret address in iCal format".', 'Google Kalender im Browser > Einstellungen > den Kalender wählen > „Privatadresse im iCal-Format“.'],
  outlook: ['Outlook / Microsoft 365', 'Outlook on the web > Settings > Calendar > Shared calendars > Publish a calendar > ICS link.', 'Outlook im Browser > Einstellungen > Kalender > Freigegebene Kalender > Kalender veröffentlichen > ICS-Link.'],
  icloud: ['Apple iCloud', 'iCloud calendar > share icon beside the calendar > "Public calendar" > copy the webcal:// link.', 'iCloud-Kalender > Teilen-Symbol neben dem Kalender > „Öffentlicher Kalender“ > webcal://-Link kopieren.'],
  waste: [['Waste collection', 'Abfuhrkalender'], 'Most towns offer the collection dates as an .ics file or a subscription link on their waste website (look for "iCal", "Kalender abonnieren").', 'Die meisten Städte bieten die Abfuhrtermine als .ics-Datei oder Abo-Link auf ihrer Abfall-Seite an (nach „iCal“ oder „Kalender abonnieren“ suchen).'],
};
// Der Entwurf beginnt mit dem Gespeicherten; nach dem Speichern wieder, denn die Seite bleibt stehen
const savedBriefing = () => JSON.parse(JSON.stringify(CFG.settings.briefing));

function viewBriefing() {
  const B = draft.briefing || (draft.briefing = savedBriefing());
  const H = CFG.settings.homeAssistant || {};
  const radios = CFG.settings.radio;
  return `<div class="grid">
  <div class="card" data-tier="yellow"><h3>${T('Briefing', 'Briefing')}</h3>
    <p>${T('A short morning overview: greeting, weather, warnings, appointments, news. It plays from a button (action "Play briefing"), from here, from Home Assistant or as an alarm sound (Alarms > Sound > Briefing).', 'Ein kurzer Überblick am Morgen: Begrüßung, Wetter, Warnungen, Termine, Nachrichten. Er spielt per Taste (Aktion „Briefing abspielen“), von hier, aus Home Assistant oder als Weckton (Wecker > Ton > Briefing).')}</p>
    ${B.items.length ? '' : `<div class="empty"><p>${T('The briefing is empty. Add parts below, e.g. greeting and weather.', 'Das Briefing ist leer. Unten Bausteine hinzufügen, z. B. Begrüßung und Wetter.')}</p></div>`}
    <div class="list" id="bi-list">${B.items.map((it, i) => briefItemHTML(it, i, B.items.length)).join('')}</div>
    <div class="row" data-for="bi-save"><label class="sr-only" for="bi-new">${tt('Kind of part', 'Art des Bausteins')}</label><select class="select" id="bi-new" style="max-width:16rem">${Object.keys(BTYPES).map(k => `<option value="${k}">${tt(...BTYPES[k])}</option>`).join('')}</select>
      <button class="btn btn-outline btn-sm" id="bi-add">${ico('plus')}${T('Add', 'Hinzufügen')}</button></div>
    <div class="row"><button class="btn btn-accent btn-sm" id="bi-save" data-scope="#view .card">${ico('save')}${T('Save', 'Speichern')}</button>
      <button class="btn btn-outline btn-sm" id="bi-play">${ico('play')}${T('Play now', 'Jetzt abspielen')}</button>
      <button class="btn btn-outline btn-sm" id="bi-stop">${ico('stop')}${T('Stop', 'Stopp')}</button></div></div>
  <div class="stack" style="gap:1.2rem" data-for="bi-save">
  <div class="card" data-tier="cyan"><h3>${T('Place and language', 'Ort und Sprache')}</h3>
    <p class="mono">${B.place ? esc(B.place) + ` <span class="muted small">(${(+B.lat).toFixed(2)}, ${(+B.lon).toFixed(2)})</span>` : T('No place set.', 'Kein Ort eingestellt.')}</p>
    <div class="row" data-nodirty><label class="sr-only" for="bi-geo">${tt('Search a place', 'Ort suchen')}</label><input class="input" id="bi-geo" placeholder="${tt('Search a place', 'Ort suchen')}" style="flex:1;min-width:9rem"><button class="btn btn-outline btn-sm" id="bi-geo-go">${ico('search')}${T('Search', 'Suchen')}</button></div>
    <div class="list" id="bi-geo-list"></div>
    <div class="field"><span class="field-label">${T('Language', 'Sprache')}</span>${seg('bi-lang', [['de', 'German', 'Deutsch'], ['en', 'English', 'Englisch']], B.lang || 'de')}</div>
    <div class="field"><label for="bi-then">${T('Afterwards', 'Danach')}</label><select class="select" id="bi-then"><option value="">${tt('Nothing', 'Nichts')}</option>${radios.map(r => `<option value="radio:${esc(r.id)}" ${B.then === 'radio:' + r.id ? 'selected' : ''}>${esc(r.name)}</option>`).join('')}${goneOption(B.then)}</select>${goneHint(B.then, 'The chosen station was deleted. As an alarm, the beeps ring after the briefing instead.', 'Der gewählte Sender wurde gelöscht. Als Wecker klingelt nach dem Briefing stattdessen der Signalton.')}</div></div>
  <div class="card"><h3>${T('Speech', 'Sprachausgabe')}</h3>
    <p>${T('Texts are spoken by a text-to-speech service. Without one, the briefing plays only the news and shows the texts in the preview.', 'Texte spricht ein Sprachausgabe-Dienst. Ohne ihn spielt das Briefing nur die Nachrichten und zeigt die Texte in der Vorschau.')}</p>
    ${B.items.length ? '' : ''}${seg('bi-tts', [['', 'None', 'Keine'], ['ha', 'Home Assistant', 'Home Assistant'], ['url', 'Own address', 'Eigene Adresse']], B.tts || '')}
    <p class="small ${B.tts === 'ha' ? '' : 'hidden'}" id="bi-tts-ha">${H.url && H.ttsEngine ? T('Uses ', 'Nutzt ') + esc(H.ttsEngine) + ' @ ' + esc(H.url) : T('Set address, token and TTS entity under Home Assistant.', 'Adresse, Token und TTS-Entität unter Home Assistant eintragen.')}</p>
    <div class="field ${B.tts === 'url' ? '' : 'hidden'}" id="bi-tts-urlf"><label for="bi-tts-url">${T('Address with {text} (and {lang})', 'Adresse mit {text} (und {lang})')}</label><input class="input" id="bi-tts-url" value="${esc(B.ttsUrl || '')}" placeholder="http://piper.lan:5000/?text={text}"></div></div>
  <div class="card"><h3>${T('Preview', 'Vorschau')}</h3>
    <p>${T('What the briefing would say right now (data is fetched fresh).', 'Was das Briefing jetzt sagen würde (Daten werden frisch geholt).')}</p>
    <div class="row"><button class="btn btn-outline btn-sm" id="bi-prev">${ico('test')}${T('Show preview', 'Vorschau zeigen')}</button></div>
    <div class="list" id="bi-prev-list"></div></div></div></div>`;
}
function collectBriefing() {
  const B = draft.briefing;
  B.items = $$('#view [data-bi2]').map(el => {
    const i = +el.dataset.bi2, it = { ...B.items[i] };
    it.on = swVal('bi-on-' + i);
    const v = id => { const e = $(`#${id}-${i}`); return e ? e.value : undefined; };
    if (it.type === 'calendar') { it.name = v('bi-name'); it.days = +v('bi-days'); it.url = v('bi-url').trim(); }
    if (it.type === 'podcast') { const pre = v('bi-pre'); it.url = pre || v('bi-url').trim(); const p = CFG.podcasts.find(x => x.url === it.url); it.name = p ? p.name : (it.name || 'Podcast'); }
    if (it.type === 'ha' || it.type === 'text') it.text = v('bi-text');
    if (it.type === 'pollen') it.region = +v('bi-reg') || 0;
    return it;
  });
  B.lang = segVal('bi-lang') || 'de'; B.then = $('#bi-then').value; B.tts = segVal('bi-tts'); B.ttsUrl = $('#bi-tts-url').value.trim();
  return B;
}
async function loadPollenRegions() {
  if (pollenRegions || !$('.bi-reg')) return;
  try { pollenRegions = await api('/api/briefing/pollen-regions'); } catch (e) { toast(e.message, 'error'); return; }
  $$('.bi-reg').forEach(sel => { const v = +sel.dataset.v; sel.innerHTML = `<option value="0">${tt('Choose …', 'Wählen …')}</option>` + pollenRegions.map(r => `<option value="${r.id}" ${r.id === v ? 'selected' : ''}>${esc(r.name)}</option>`).join(''); });
}
function bindBriefing() {
  bindSw($('#view')); bindSeg($('#view'));
  const keep = () => collectBriefing();
  $('#bi-add').onclick = () => { keep(); markDirtyIds(['bi-save']); const t = $('#bi-new').value; draft.briefing.items.push({ type: t, on: true, name: t === 'calendar' ? tt('Calendar', 'Kalender') : '', url: t === 'podcast' ? CFG.podcasts[0].url : '', days: 0, text: '', region: 0 }); dirty = true; render(); };
  const list = { get: () => draft.briefing.items, keep, box: '#bi-list', entry: 'data-bi2', saver: 'bi-save' };
  $$('[data-bdel2]').forEach(b => b.onclick = () => removeEntry(list, +b.dataset.bdel2, tt('Part', 'Baustein')));
  bindDrag($('#bi-list'), keep, () => draft.briefing.items, 'bi-save');
  $$('[data-calhelp]').forEach(b => b.onclick = () => { const h = CALHELP[b.dataset.k], p = $('#bi-calhelp-' + b.dataset.calhelp); p.innerHTML = T(h[1], h[2]); p.classList.remove('hidden'); $$(`[data-calhelp="${b.dataset.calhelp}"]`).forEach(x => x.setAttribute('aria-pressed', x === b)); });
  $$('[data-calcheck]').forEach(b => b.onclick = async () => {
    const i = b.dataset.calcheck, out = $('#bi-calres-' + i), days = +$('#bi-days-' + i).value;
    out.textContent = tt('Checking …', 'Prüfe …');
    try {
      const r = await api('/api/briefing/check-calendar', 'POST', { url: $('#bi-url-' + i).value, days });
      const when = [tt('today', 'heute'), tt('tomorrow', 'morgen'), tt('in 2 days', 'übermorgen')][days] || '';
      out.textContent = tt(`Works: ${r.total} events in the calendar, ${r.day} ${when}`, `Klappt: ${r.total} Termine im Kalender, ${r.day} ${when}`) + (r.next.length ? ': ' + r.next.join(', ') : '.');
    } catch (e) { out.textContent = friendly(e.message); }
  });
  $$('.bi-sens').forEach(sel => sel.onchange = () => {
    const o = sel.selectedOptions[0]; if (!sel.value) return;
    const ta = $('#bi-text-' + sel.dataset.i), ins = `{{ states('${sel.value}') }}${o.dataset.unit ? ' ' + o.dataset.unit : ''}`;
    const p = ta.selectionStart ?? ta.value.length;
    ta.value = ta.value.slice(0, p) + ins + ta.value.slice(p); ta.focus(); ta.selectionStart = ta.selectionEnd = p + ins.length;
    sel.value = ''; markDirtyIds(['bi-save']);
  });
  if ($('.bi-sens')) loadHAOptions();
  $$('[data-bmv]').forEach(b => b.onclick = () => moveEntry(list, +b.dataset.bmv, +b.dataset.d, 'data-bmv'));
  $$('.bi-pre').forEach(sel => sel.onchange = () => $('#bi-urlf-' + sel.dataset.i).classList.toggle('hidden', sel.value !== ''));
  $('#bi-tts').addEventListener('change', () => { const v = segVal('bi-tts'); $('#bi-tts-ha').classList.toggle('hidden', v !== 'ha'); $('#bi-tts-urlf').classList.toggle('hidden', v !== 'url'); });
  const save = async () => { await api('/api/settings/briefing', 'PUT', keep()); await loadCfg(); draft.briefing = savedBriefing(); };
  saver('bi-save', save, tt('Saved', 'Gespeichert'));
  $('#bi-play').onclick = () => act(async () => { if (dirtySavers.has('bi-save')) { await saveCard('bi-save'); } await api('/api/briefing/start', 'POST', {}); }, tt('Briefing starts', 'Briefing beginnt'));
  $('#bi-stop').onclick = () => act(() => api('/api/briefing/stop', 'POST', {}));
  const geo = async () => {
    const box = $('#bi-geo-list'); box.innerHTML = `<p>${T('Searching …', 'Suche läuft …')}</p>`;
    try {
      const r = await api('/api/briefing/geocode?lang=' + document.documentElement.lang + '&q=' + encodeURIComponent($('#bi-geo').value));
      box.innerHTML = r.map((p, i) => `<div class="item"><div><div class="t">${esc(p.name)}</div><div class="s">${esc([p.admin, p.country].filter(Boolean).join(', '))}</div></div><button class="btn btn-outline btn-sm" data-geo="${i}">${T('Choose', 'Wählen')}</button></div>`).join('') || `<p>${T('Nothing found.', 'Nichts gefunden.')}</p>`;
      $$('[data-geo]', box).forEach(b => b.onclick = () => { keep(); const p = r[+b.dataset.geo]; Object.assign(draft.briefing, { place: p.name, lat: p.lat, lon: p.lon }); markDirtyIds(['bi-save']); render(); });
    } catch (e) { box.innerHTML = ''; toast(e.message, 'error'); }
  };
  $('#bi-geo-go').onclick = geo;
  $('#bi-geo').onkeydown = e => { if (e.key === 'Enter') geo(); };
  $('#bi-prev').onclick = async () => {
    const box = $('#bi-prev-list'); box.innerHTML = `<p>${T('Fetching …', 'Wird geholt …')}</p>`;
    try {
      if (dirtySavers.has('bi-save')) { await saveCard('bi-save'); }
      const segs = await api('/api/briefing/preview');
      box.innerHTML = segs.map(x => `<div class="item"><div><div class="s">${esc(x.type)}</div><div class="t">${x.audio ? ico('play') + ' ' + esc(x.audio) : esc(x.text || '')}</div>${x.error ? `<div class="s">${esc(errMsg(x.error))}</div>` : ''}</div></div>`).join('') || `<p>${T('Nothing to say right now.', 'Gerade nichts zu sagen.')}</p>`;
    } catch (e) { box.innerHTML = ''; toast(e.message, 'error'); }
  };
  loadPollenRegions();
}

PAGES.briefing = { view: viewBriefing, bind: bindBriefing };
