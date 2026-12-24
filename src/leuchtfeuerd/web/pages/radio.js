'use strict';
// Seite „radio“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

let playSig = '';  // Stand des Players beim Öffnen: ändert er sich, zeichnet die Seite neu

// Der Entwurf beginnt mit dem Gespeicherten; nach dem Speichern wieder, denn die Seite bleibt stehen
const savedRadio = () => JSON.parse(JSON.stringify(CFG.settings.radio));

const startsText = name => tt(`Starting: ${name}`, `Startet: ${name}`);

function viewRadio() {
  const R = draft.radio || (draft.radio = savedRadio());
  const cur = S.player.kind === 'radio' ? S.player.name : '';
  return `<div class="grid">
  <div class="card" data-tier="yellow">
    <h3>${T('Web radio', 'Webradio')}</h3>
    <p>${T('Stations are plain stream addresses (MP3/AAC over http or https). The first five are favourites for the buttons (actions "Favourite 1 … 5"). If a stream breaks off, the speaker reconnects by itself.', 'Sender sind einfache Stream-Adressen (MP3/AAC über http oder https). Die ersten fünf sind Lieblingssender für die Tasten (Aktionen „Lieblingssender 1 … 5“). Bricht ein Stream ab, verbindet sich der Lautsprecher von selbst neu.')}</p>
    ${R.length ? '' : `<div class="empty"><p>${T('No stations yet. Find one on the right (or below on a phone) and add it.', 'Noch keine Sender. Rechts (am Handy darunter) einen suchen und hinzufügen.')}</p><button class="btn btn-accent btn-sm" id="r-find">${ico('search')}${T('Popular stations', 'Beliebte Sender zeigen')}</button></div>`}
    <div class="list" id="r-list">${R.map((p, i) => `<div class="item" data-i="${i}" data-di="${i}" data-key="${esc(p.id || '')}">
      <div class="stack"><div class="field"><label for="r-name-${i}">${grip()}${i < 5 ? `<span class="pill" data-state="applied">${i + 1}</span> ` : ''}${T('Name', 'Name')}</label><input class="input r-name" id="r-name-${i}" value="${esc(p.name)}"></div>
      <div class="field"><label for="r-url-${i}">${T('Stream address', 'Stream-Adresse')}</label><input class="input r-url" id="r-url-${i}" value="${esc(p.url)}" placeholder="https://"></div>
      ${cur === p.name ? `<span class="pill" id="r-now" data-state="applied">${stateLabel(S.player.state)}</span>` : ''}</div>
      <div class="stack"><button class="btn btn-outline btn-sm" data-play="${i}"${named(tt('Play', 'Abspielen'), p.name)}${cur === p.name ? ' aria-describedby="r-now"' : ''}>${ico('play')}${T('Play', 'Abspielen')}</button>
      <div class="row"><button class="btn btn-outline btn-sm" data-mv="${i}" data-d="-1"${named(tt('Up', 'Nach oben'), p.name)} ${i ? '' : 'disabled'}>${ico('arrowUp')}</button>
      <button class="btn btn-outline btn-sm" data-mv="${i}" data-d="1"${named(tt('Down', 'Nach unten'), p.name)} ${i < R.length - 1 ? '' : 'disabled'}>${ico('arrowDown')}</button>
      <button class="btn btn-outline btn-sm" data-del="${i}"${named(tt('Delete', 'Löschen'), p.name)}>${ico('trash')}</button></div></div></div>`).join('')}</div>
    <div class="row"><button class="btn btn-outline btn-sm" id="r-add">${ico('plus')}${T('Add station', 'Sender hinzufügen')}</button>
      <button class="btn btn-accent btn-sm" id="r-save">${ico('save')}${T('Save', 'Speichern')}</button>
      <button class="btn btn-outline btn-sm" id="r-stop">${ico('stop')}${T('Stop', 'Stopp')}</button></div></div>
  <div class="card" data-tier="cyan">
    <h3>${T('Find stations', 'Sender suchen')}</h3>
    <p>${T('Search the free directory radio-browser.info (only stations that worked at the last check). Listen first, then add.', 'Sucht im freien Verzeichnis radio-browser.info (nur Sender, die bei der letzten Prüfung liefen). Erst anhören, dann hinzufügen.')}</p>
    <div class="row" data-nodirty><label class="sr-only" for="rs-q">${tt('Search', 'Suche')}</label><input class="input" id="rs-q" placeholder="${tt('Name or genre, e.g. jazz – empty = most popular', 'Name oder Richtung, z. B. Jazz – leer = beliebteste')}" style="flex:1;min-width:10rem">
      <label class="sr-only" for="rs-c">${tt('Country', 'Land')}</label><select class="select" id="rs-c" style="width:9rem"><option value="">${tt('All countries', 'Alle Länder')}</option>${COUNTRIES.map(c => `<option value="${c}" ${c === myCountry() ? 'selected' : ''}>${countryName(c)}</option>`).join('')}</select>
      <button class="btn btn-accent btn-sm" id="rs-go">${ico('search')}${T('Search', 'Suchen')}</button></div>
    <div class="list" id="rs-list"></div></div></div>`;
}
function collectRadio() {
  return $$('#view .item[data-i]').map(it => { const old = draft.radio[+it.dataset.i] || {}; return { id: old.id, name: $('.r-name', it).value, url: $('.r-url', it).value, uuid: old.url === $('.r-url', it).value ? old.uuid : undefined }; });
}
let rsResults = [], rsQ = null;
function bindRadio() {
  const R0 = draft.radio || [];
  const keep = () => { draft.radio = collectRadio(); };
  $('#r-add').onclick = () => { keep(); draft.radio.push({ name: '', url: '' }); markDirtyIds(['r-save']); render(); setTimeout(() => { const n = $$('.r-name').pop(); if (n) n.focus(); }); };
  saver('r-save', async () => { keep(); await api('/api/settings/radio', 'PUT', draft.radio); await loadCfg(); draft.radio = savedRadio(); }, tt('Saved', 'Gespeichert'));
  $('#r-stop').onclick = () => act(() => api('/api/radio/stop', 'POST', {}));
  const list = { get: () => draft.radio, keep, box: '#r-list', entry: 'data-i', saver: 'r-save' };
  $$('[data-del]').forEach(b => b.onclick = () => removeEntry(list, +b.dataset.del, tt('Station', 'Sender')));
  bindDrag($('#r-list'), keep, () => draft.radio, 'r-save');
  const rf = $('#r-find'); if (rf) rf.onclick = () => { $('#rs-q').value = ''; search(); };
  $$('[data-mv]').forEach(b => b.onclick = () => moveEntry(list, +b.dataset.mv, +b.dataset.d, 'data-mv'));
  $$('[data-play]').forEach(b => b.onclick = () => { let name; act(async () => {
    keep(); name = draft.radio[+b.dataset.play].name; // die Antwort kommt vielleicht erst nach einem Seitenwechsel
    const saved = JSON.stringify(CFG.settings.radio.map(p => [p.name, p.url])) === JSON.stringify(draft.radio.map(p => [p.name, p.url]));
    if (!saved) { await saveCard('r-save'); }
    await api('/api/radio/play', 'POST', { index: +b.dataset.play });
  }, () => startsText(name)); });
  const showResults = () => {
    const box = $('#rs-list');
    box.innerHTML = rsResults.map((r, i) => `<div class="item" data-key="${esc(r.stationuuid)}"><div><div class="t">${esc(r.name)}</div>
      <div class="s">${esc(r.countrycode || '')} · ${esc(r.codec || '?')} ${r.bitrate ? r.bitrate + ' kbit/s' : ''}${r.tags ? ' · ' + esc(r.tags.split(',').slice(0, 3).join(', ')) : ''}</div></div>
      <div class="row"><button class="btn btn-outline btn-sm" data-rsplay="${i}"${named(tt('Listen', 'Anhören'), r.name)}>${ico('play')}</button>
      <button class="btn btn-outline btn-sm" data-rsadd="${i}" ${draft.radio.some(p => p.url === r.url) ? 'disabled' : ''}${named(tt('Add', 'Hinzufügen'), r.name)}>${ico('plus')}${T('Add', 'Hinzufügen')}</button></div></div>`).join('') || `<p>${T('Nothing found.', 'Nichts gefunden.')}</p>`;
    $$('[data-rsplay]', box).forEach(b => b.onclick = () => { const r = rsResults[+b.dataset.rsplay]; act(() => api('/api/radio/url', 'POST', { name: r.name, url: r.url, uuid: r.stationuuid }), startsText(r.name)); });
    $$('[data-rsadd]', box).forEach(b => b.onclick = () => {
      const r = rsResults[+b.dataset.rsadd]; keep();
      draft.radio.push({ name: r.name, url: r.url, uuid: r.stationuuid }); markDirtyIds(['r-save']); render();
      toast(tt('Added - save to keep it', 'Hinzugefügt - speichern, damit er bleibt'), 'ok');
    });
  };
  const search = async () => {
    rsQ = { q: $('#rs-q').value, c: $('#rs-c').value };
    $('#rs-list').innerHTML = `<p>${T('Searching …', 'Suche läuft …')}</p>`;
    try { rsResults = await api('/api/radio/search?q=' + encodeURIComponent(rsQ.q) + '&country=' + rsQ.c); showResults(); }
    catch (e) { rsResults = []; $('#rs-list').innerHTML = ''; toast(e.message, 'error'); }
  };
  if (rsQ) { $('#rs-q').value = rsQ.q; $('#rs-c').value = rsQ.c; if (rsResults.length) showResults(); }
  $('#rs-go').onclick = search;
  if (!rsQ && !R0.length) search(); // leere Liste: gleich die beliebtesten Sender des Landes zeigen
  $('#rs-q').onkeydown = e => { if (e.key === 'Enter') search(); };
}

function tickRadio() {
  const sig = JSON.stringify(S.player);
  if (sig === playSig) return;
  playSig = sig;
  if (!hasDraft() && !inFormFocus()) { draft = {}; render(CHANGED.OUTSIDE); }
}

PAGES.radio = { view: viewRadio, bind: bindRadio, tick: tickRadio, enter: () => { playSig = JSON.stringify(S.player); } };
