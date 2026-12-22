'use strict';
// Seite „setup“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

// Erscheint bei einer frischen Installation von selbst (settings.setupDone = false), sonst unter Sichern & Update.
// Werte vom Browser vorbelegt; erst „Fertig“ speichert alles auf einmal.
let wiz = null;
const WSTEPS = [['name', 'Name', 'Name'], ['sound', 'Sound card', 'Soundkarte'], ['time', 'Time', 'Zeit'], ['place', 'Place', 'Ort'], ['radio', 'Stations', 'Sender'], ['ha', 'Home Assistant', 'Home Assistant']];
// Die Soundkarte nur, wo das Gerät die Soundkarten-Hilfe hat (Raspberry Pi und andere Linux-Rechner).
const wsteps = () => WSTEPS.filter(([k]) => k !== 'sound' || can('soundCards'));
// Karten hören und eine wählen; übernommen wird sie wie alles erst mit „Fertig“.
function soundStep() {
  if (!wiz.outs) return `<p>${T('Loading …', 'Lädt …')}</p>`;
  const cards = wiz.outs.filter(o => o.kind === 'card' && o.available);
  if (!cards.length) return noCardHint();
  const chosen = wiz.card || (wiz.outs.find(o => o.current) || {}).id;
  return `<p>${T('Which sound card is the speaker connected to? Play the test tone and choose the one you hear. Without a choice the output stays as it is.', 'An welcher Soundkarte hängt der Lautsprecher? Testton abspielen und die wählen, die man hört. Ohne Wahl bleibt die Ausgabe, wie sie ist.')}</p>
    <div class="list">${cards.map(o => `<div class="item"><div><div class="t">${cardTitle(o)}</div><div class="s">${cardSub(o)}</div></div>
      <div class="row"><button class="btn btn-outline btn-sm" data-cardtest="${esc(o.id)}">${ico('play')}${T('Test tone', 'Testton')}</button><button class="btn btn-outline btn-sm" data-wzcard="${esc(o.id)}" aria-pressed="${o.id === chosen}">${o.id === chosen ? T('Chosen', 'Gewählt') : T('Choose', 'Wählen')}</button></div></div>`).join('')}</div>`;
}
async function loadWizCards() {
  try {
    const d = await api('/api/outputs');
    if (!wiz) return;
    wiz.outs = d.outputs;
    if (!d.outputs.some(o => o.id === wiz.card && o.available)) wiz.card = null; // gewählte Karte inzwischen abgezogen
    render();
  }
  catch (e) { toast(friendly(e.message), 'error'); }
}
function bindSound() {
  if (!wiz.outs) loadWizCards();
  $$('[data-cardtest]').forEach(x => x.onclick = () => testCard(x.dataset.cardtest));
  $$('[data-wzcard]').forEach(x => x.onclick = () => { wiz.card = x.dataset.wzcard; render(); });
}

function viewSetup() {
  if (!wiz) {
    const tz = browserTZ() || CFG.settings.timezone;
    wiz = { step: 0, name: CFG.device.name, tz, hol: CFG.settings.holidays || (myCountry() === 'DE' ? 'DE' : ''), place: null, places: [], radio: [], found: null, ha: null };
  }
  const steps = wsteps(), k = steps[wiz.step][0], B = CFG.settings.briefing || {};
  const body = {
    sound: soundStep,
    name: () => `<p>${T('This is how the speaker shows up in Spotify, AirPlay, Cast, UPnP and Bluetooth.', 'So erscheint der Lautsprecher in Spotify, AirPlay, Cast, UPnP und Bluetooth.')}</p>
      ${fld('wz-name', 'Name', 'Name', wiz.name, 'placeholder="' + tt('e.g. Kitchen', 'z. B. Küche') + '"')}`,
    time: () => `<p>${T('Alarms and the briefing use this time zone. Taken from this browser.', 'Wecker und Briefing nutzen diese Zeitzone. Vom Browser übernommen.')}</p>
      <div class="field"><label for="wz-tz">${T('Time zone', 'Zeitzone')}</label><input class="input" id="wz-tz" list="tzs" value="${esc(wiz.tz)}"><datalist id="tzs">${timeZones().map(z => `<option value="${z}">`).join('')}</datalist></div>
      <div class="field"><label for="wz-hol">${T('Public holidays (alarms can skip them)', 'Feiertage (Wecker können sie auslassen)')}</label><select class="select" id="wz-hol"><option value="">${tt('None', 'Keine')}</option>${CFG.holidayRegions.map(r => `<option value="${r}" ${wiz.hol === r ? 'selected' : ''}>${r === 'DE' ? tt('Germany (nationwide)', 'Deutschland (bundesweit)') : r}</option>`).join('')}</select></div>`,
    place: () => `<p>${T('For weather and warnings in the briefing. Optional.', 'Für Wetter und Warnungen im Briefing. Freiwillig.')}</p>
      <p class="mono">${wiz.place ? esc(wiz.place.name) : B.place ? esc(B.place) + ' ' + tt('(kept)', '(bleibt)') : T('No place yet.', 'Noch kein Ort.')}</p>
      <div class="row"><label class="sr-only" for="wz-geo">${tt('Search a place', 'Ort suchen')}</label><input class="input" id="wz-geo" placeholder="${tt('Town or postcode', 'Ort oder Postleitzahl')}" style="flex:1;min-width:9rem"><button class="btn btn-outline btn-sm" id="wz-geo-go">${ico('search')}${T('Search', 'Suchen')}</button></div>
      <div class="list">${wiz.places.map((p, i) => `<div class="item"><div><div class="t">${esc(p.name)}</div><div class="s">${esc([p.admin, p.country].filter(Boolean).join(', '))}</div></div><button class="btn btn-outline btn-sm" data-wzplace="${i}">${T('Choose', 'Wählen')}</button></div>`).join('')}</div>`,
    radio: () => `<p>${T('Pick a few favourite stations; the first five can go on buttons later.', 'Ein paar Lieblingssender wählen; die ersten fünf lassen sich später auf Tasten legen.')}</p>
      <div class="row"><label class="sr-only" for="wz-rq">${tt('Search', 'Suche')}</label><input class="input" id="wz-rq" placeholder="${tt('Name or genre – empty = most popular', 'Name oder Richtung – leer = beliebteste')}" style="flex:1;min-width:9rem">
        <label class="sr-only" for="wz-rc">${tt('Country', 'Land')}</label><select class="select" id="wz-rc" style="width:9rem">${COUNTRIES.map(c => `<option value="${c}" ${c === (myCountry() || 'DE') ? 'selected' : ''}>${countryName(c)}</option>`).join('')}</select>
        <button class="btn btn-outline btn-sm" id="wz-rgo">${ico('search')}${T('Search', 'Suchen')}</button></div>
      ${wiz.radio.length ? `<div class="chips">${wiz.radio.map((r, i) => `<button class="chip" data-wzdel="${i}" title="${tt('Remove', 'Entfernen')}">${esc(r.name)} ✕</button>`).join('')}</div>` : ''}
      <div class="list">${(wiz.found || []).slice(0, 15).map((r, i) => `<div class="item"><div><div class="t">${esc(r.name)}</div><div class="s">${esc(r.codec || '')} ${r.bitrate ? r.bitrate + ' kbit/s' : ''}</div></div>
        <div class="row"><button class="btn btn-outline btn-sm" data-wzplay="${i}" aria-label="${tt('Listen', 'Anhören')}">${ico('play')}</button><button class="btn btn-outline btn-sm" data-wzadd="${i}" ${wiz.radio.some(x => x.url === r.url) ? 'disabled' : ''}>${ico('plus')}</button></div></div>`).join('')}</div>`,
    ha: () => `<p>${T('Do you use Home Assistant? Then the speaker can become a media player, voice satellite and announcement speaker there.', 'Nutzt du Home Assistant? Dann wird der Lautsprecher dort Mediaplayer, Sprach-Satellit und Durchsage-Lautsprecher.')}</p>
      ${seg('wz-ha', [['yes', 'Yes, connect it next', 'Ja, gleich verbinden'], ['no', 'No', 'Nein']], wiz.ha || '')}`,
  };
  const last = wiz.step === steps.length - 1;
  return `<div class="card" data-tier="yellow" data-nodirty style="max-width:44rem;margin:0 auto">
    <h3>${T('Set up the speaker', 'Lautsprecher einrichten')}</h3>
    <ol class="steps is-row">${steps.map(([, en, de], i) => `<li ${i < wiz.step ? 'class="is-done"' : ''} ${i === wiz.step ? 'aria-current="step"' : ''}>${T(en, de)}</li>`).join('')}</ol>
    ${body[k]()}
    <div class="row between"><button class="btn btn-quiet btn-sm" id="wz-skip">${T('Skip the assistant', 'Assistent überspringen')}</button>
      <div class="row">${wiz.step ? `<button class="btn btn-outline btn-sm" id="wz-back">${T('Back', 'Zurück')}</button>` : ''}<button class="btn btn-accent btn-sm" id="wz-next">${last ? T('Done', 'Fertig') : T('Next', 'Weiter')}</button></div></div></div>`;
}
function bindSetup() {
  bindSeg($('#view'));
  const steps = wsteps();
  if (steps[wiz.step][0] === 'sound') bindSound();
  const keep = () => {
    const v = id => { const e = $('#' + id); return e ? e.value : undefined; };
    if (v('wz-name') !== undefined) wiz.name = v('wz-name').trim() || wiz.name;
    if (v('wz-tz') !== undefined) wiz.tz = v('wz-tz').trim();
    if (v('wz-hol') !== undefined) wiz.hol = v('wz-hol');
    if ($('#wz-ha')) wiz.ha = segVal('wz-ha') || wiz.ha;
  };
  const done = async () => { await api('/api/settings/setup', 'PUT', { done: true }); await loadCfg(); };
  $('#wz-skip').onclick = () => act(async () => { await done(); wiz = null; location.hash = '#/'; });
  const b = $('#wz-back'); if (b) b.onclick = () => { keep(); wiz.step--; wiz.outs = null; render(); };
  $('#wz-next').onclick = () => {
    keep();
    if (wiz.step < steps.length - 1) { wiz.step++; wiz.outs = null; render(); if (steps[wiz.step][0] === 'radio' && !wiz.found) radioSearch(); return; }
    act(async () => {
      if (wiz.name && wiz.name !== CFG.device.name) { await api('/api/settings/device', 'PUT', { ...CFG.device, name: wiz.name }); needsRestart(['DEVICE_NAME']); }
      if (wiz.tz && wiz.tz !== CFG.settings.timezone) await api('/api/settings/timezone', 'PUT', { timezone: wiz.tz });
      if ((wiz.hol || '') !== (CFG.settings.holidays || '')) await api('/api/settings/holidays', 'PUT', { region: wiz.hol });
      if (wiz.place) await api('/api/settings/briefing', 'PUT', { ...CFG.settings.briefing, place: wiz.place.name, lat: wiz.place.lat, lon: wiz.place.lon });
      const have = CFG.settings.radio || [], add = wiz.radio.filter(r => !have.some(h => h.url === r.url));
      if (add.length) await api('/api/settings/radio', 'PUT', [...add, ...have]);
      if (wiz.card) await api('/api/outputs', 'PUT', { id: wiz.card });
      await done();
      const toHA = wiz.ha === 'yes'; wiz = null; location.hash = toHA ? '#/ha' : '#/';
    }, tt('Set up', 'Eingerichtet'));
  };
  const geo = async () => {
    try { wiz.places = await api('/api/briefing/geocode?lang=' + document.documentElement.lang + '&q=' + encodeURIComponent($('#wz-geo').value)); render(); }
    catch (e) { toast(friendly(e.message), 'error'); }
  };
  const radioSearch = async () => {
    const q = $('#wz-rq') ? $('#wz-rq').value : '', c = $('#wz-rc') ? $('#wz-rc').value : (myCountry() || 'DE');
    try { wiz.found = await api('/api/radio/search?q=' + encodeURIComponent(q) + '&country=' + c); render(); if ($('#wz-rq')) $('#wz-rq').value = q; }
    catch (e) { toast(friendly(e.message), 'error'); }
  };
  const on = (id, fn) => { const e = $('#' + id); if (e) e.onclick = fn; };
  on('wz-geo-go', geo);
  if ($('#wz-geo')) $('#wz-geo').onkeydown = e => { if (e.key === 'Enter') geo(); };
  $$('[data-wzplace]').forEach(x => x.onclick = () => { wiz.place = wiz.places[+x.dataset.wzplace]; wiz.places = []; render(); });
  on('wz-rgo', radioSearch);
  if ($('#wz-rq')) $('#wz-rq').onkeydown = e => { if (e.key === 'Enter') radioSearch(); };
  $$('[data-wzadd]').forEach(x => x.onclick = () => { const r = wiz.found[+x.dataset.wzadd]; wiz.radio.push({ name: r.name, url: r.url, uuid: r.stationuuid }); render(); });
  $$('[data-wzdel]').forEach(x => x.onclick = () => { wiz.radio.splice(+x.dataset.wzdel, 1); render(); });
  $$('[data-wzplay]').forEach(x => x.onclick = () => { const r = wiz.found[+x.dataset.wzplay]; act(() => api('/api/radio/url', 'POST', { name: r.name, url: r.url, uuid: r.stationuuid })); });
}

PAGES.setup = { view: viewSetup, bind: bindSetup };
