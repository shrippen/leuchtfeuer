'use strict';
// Kachel „Läuft gerade“ der Übersicht: Titelbild und die Player-Tasten, die die Quelle laut Status (controls) kann.

// Taste, Platz (Pause und Weiter teilen sich einen), Symbol, Beschriftung; Reihenfolge = Anordnung
const CONTROLS = [
  ['previous', 'previous', 'previous', 'Previous', 'Zurück'],
  ['pause', 'toggle', 'pause', 'Pause', 'Pause'],
  ['play', 'toggle', 'play', 'Resume', 'Weiter'],
  ['next', 'next', 'next', 'Next', 'Nächster'],
];

function controlsHTML(x) {
  return CONTROLS.filter(([action]) => (x.controls || []).includes(action)).map(([action, slot, icon, en, de]) => {
    const label = `${tt(en, de)}: ${esc(srcNameT(x.name))}`;
    return `<button type="button" class="btn btn-outline btn-sm btn-icon" data-ctl="${action}" data-slot="${slot}" data-src="${x.name}" aria-label="${label}" title="${label}">${ico(icon)}</button>`;
  }).join('');
}
// Das Bild liefert der Lautsprecher selbst; der Schlüssel in der Adresse lädt es nur bei einem neuen Bild neu
const coverHTML = x => x.cover ? `<span class="launch-icon"><img src="/api/source/cover?source=${x.name}&k=${x.cover}" alt=""></span>` : '';

function nowHTML() {
  const list = S.sources || [];
  if (!list.length) return `<h3>${T('Now playing', 'Läuft gerade')}</h3><p>${T('Nothing is playing.', 'Es spielt nichts.')}</p>`;
  return `<h3>${T('Now playing', 'Läuft gerade')}</h3><div class="list">${list.map(x => `<div class="item${x.cover ? ' has-cover' : ''}">${coverHTML(x)}<div>
      <div class="t">${x.title ? esc(x.title) : srcName(x.name)}</div>
      <div class="s">${srcName(x.name)}${x.artist ? ' · ' + esc(x.artist) : ''}${x.album ? ' · ' + esc(x.album) : ''} · ${stateLabel(x.state)}</div></div>
      <div class="row">${x.muted ? `<span class="pill" data-state="pending">${T('paused (other source)', 'pausiert (andere Quelle)')}</span>` : ''}
      ${controlsHTML(x)}</div></div>`).join('')}</div>`;
}
function bindNow() {
  $$('[data-ctl]').forEach(b => b.onclick = () => act(() => api('/api/source/control', 'POST', { source: b.dataset.src, action: b.dataset.ctl })));
}
// Die Übersicht wird bei jeder Änderung neu gezeichnet; der Fokus einer Player-Taste und von „Erlauben“ bleibt erhalten
function heldControl() {
  const d = document.activeElement ? document.activeElement.dataset : {};
  if (d.voiceAllow) return `[data-voice-allow="${CSS.escape(d.voiceAllow)}"]`;
  return d.ctl ? `[data-src="${d.src}"][data-slot="${d.slot}"]` : '';
}
function holdControl(selector) {
  const b = selector && $(selector);
  if (b) { b.focus({ preventScroll: true }); }
}
