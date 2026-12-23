'use strict';
// Seite „buttons“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

function actionLabel(a) {
  const m = { sleep_toggle: ['Sleep timer 30 min on/off', 'Schlummertimer 30 Min. an/aus'], chime: ['Chime', 'Gong'], none: ['Nothing', 'Nichts'], smart: ['Smart: snooze alarm / end timer / mute', 'Smart: Wecker schlummern / Timer beenden / Stumm'], mute_toggle: ['Toggle mute', 'Stumm umschalten'], volume_up: ['Volume +5', 'Lauter +5'], volume_down: ['Volume −5', 'Leiser −5'], radio_toggle: ['Radio on/off', 'Radio an/aus'], radio_next: ['Next station', 'Nächster Sender'], alarm_stop: ['Stop alarm', 'Wecker stoppen'], alarm_snooze: ['Snooze alarm', 'Wecker schlummern'], timer_dismiss: ['End ringing timer', 'Klingelnden Timer beenden'], timers_cancel: ['Cancel all timers', 'Alle Timer abbrechen'], stop_all: ['Stop everything', 'Alles stoppen'], bt_pairing: ['Bluetooth pairing window', 'Bluetooth-Kopplungsfenster'],
    radio_1: ['Favourite 1', 'Lieblingssender 1'], radio_2: ['Favourite 2', 'Lieblingssender 2'], radio_3: ['Favourite 3', 'Lieblingssender 3'], radio_4: ['Favourite 4', 'Lieblingssender 4'], radio_5: ['Favourite 5', 'Lieblingssender 5'],
    briefing: ['Play briefing', 'Briefing abspielen'], voice: ['Voice assistant: listen', 'Sprachassistent: zuhören'], voice_mute: ['Voice assistant: microphone on/off', 'Sprachassistent: Mikrofon an/aus'] }[a];
  return m ? tt(m[0], m[1]) : a;
}
function evListHTML() {
  return S.buttons.slice().reverse().map(e => `<div class="item"><div><div class="t mono">${esc(e.name)} <span class="muted">/ ${esc(e.value)}</span></div><div class="s">${new Date(e.time).toLocaleTimeString()} ${e.action ? '→ ' + esc(actionLabel(e.action)) : ''}</div></div></div>`).join('') || `<p>${T('No events yet. Press a button on the speaker.', 'Noch keine Ereignisse. Drücke eine Taste am Lautsprecher.')}</p>`;
}
const PRESSES = [['short', 'short press', 'kurz'], ['double', 'double press', 'doppelt'], ['triple', 'triple press', 'dreifach'], ['long', 'long press', 'lang'], ['0', 'value 0 (e.g. switch off)', 'Wert 0 (z. B. Schalter aus)'], ['1', 'value 1 (e.g. switch on)', 'Wert 1 (z. B. Schalter an)']];
const pressLabel = p => { const x = PRESSES.find(([v]) => v === p); return x ? tt(x[1], x[2]) : p; };
// Gespeicherte Belegungen stehen als Liste da (Taste · Druckart → Aktion); erst „Bearbeiten“ oder eine neue Belegung
// zeigt die Eingabefelder. edit ist nur ein Merker der Ansicht und wird nicht gespeichert.
function viewButtons() {
  const order = p => { const i = PRESSES.findIndex(([v]) => v === p); return i < 0 ? 99 : i; };
  const rows = draft.buttons || (draft.buttons = Object.entries(CFG.settings.buttons).flatMap(([b, m]) => Object.entries(m).map(([p, a]) => ({ b, p, a })))
    .sort((x, y) => x.b.localeCompare(y.b) || order(x.p) - order(y.p)));
  const seen = [...new Set(S.buttons.map(e => e.name))];
  const mapName = r => `${r.b} ${pressLabel(r.p)}`;
  const showRow = (r, i) => `<div class="item" data-bi="${i}"><div><div class="t"><span class="mono">${esc(r.b)}</span> <span class="muted">· ${esc(pressLabel(r.p))}</span></div>
      <div class="s">→ ${esc(actionLabel(r.a))}</div></div>
      <div class="row"><button class="btn btn-outline btn-sm" data-bedit="${i}"${named(tt('Edit', 'Bearbeiten'), mapName(r))}>${T('Edit', 'Bearbeiten')}</button>
      <button class="btn btn-outline btn-sm" data-bdel="${i}"${named(tt('Delete', 'Löschen'), mapName(r))}>${ico('trash')}</button></div></div>`;
  const editRow = (r, i) => `<div class="item" data-bi="${i}" data-bform><div class="stack">
      <div class="row"><div class="field" style="width:9rem"><label for="b-name-${i}">${T('Button', 'Taste')}</label><input class="input b-name" id="b-name-${i}" list="b-seen" value="${esc(r.b)}" autocomplete="off" placeholder="${tt('pick or press', 'wählen oder drücken')}"></div>
      <div class="field" style="width:8rem"><label for="b-press-${i}">${T('Press / value', 'Druck / Wert')}</label><input class="input b-press" id="b-press-${i}" list="b-press" value="${esc(r.p)}" autocomplete="off"></div></div>
      <div class="field"><label for="b-act-${i}">${T('Action', 'Aktion')}</label><select class="select b-act" id="b-act-${i}">${CFG.actions.map(a => `<option value="${a}" ${a === r.a ? 'selected' : ''}>${esc(actionLabel(a))}</option>`).join('')}</select></div></div>
      <div class="stack"><button class="btn btn-outline btn-sm" data-learn="${i}">${learn && learn.i === i ? T('Press the button …', 'Taste drücken …') : ico('test') + T('Learn', 'Anlernen')}</button>
      <button class="btn btn-outline btn-sm" data-bdel="${i}"${named(tt('Delete', 'Löschen'), mapName(r))}>${ico('trash')}</button></div></div>`;
  return `<div class="grid"><div class="card" data-tier="yellow"><h3>${T('Button mapping', 'Tastenbelegung')}</h3>
    <p>${T('The speaker reports button presses to this program. Press a button and watch the log on the right to learn its name and value, then assign an action. The volume knob and the Bluetooth button keep their own function (their presses are only logged and sent to Home Assistant).', 'Der Lautsprecher meldet Tastendrücke an dieses Programm. Drücke eine Taste und sieh rechts im Protokoll ihren Namen und Wert, dann ordne eine Aktion zu. Drehrad und Bluetooth-Knopf behalten ihre eigene Funktion (ihre Ereignisse werden nur protokolliert und an Home Assistant gesendet).')}</p>
    ${rows.length ? `<div class="list" id="b-list">${rows.map((r, i) => r.edit ? editRow(r, i) : showRow(r, i)).join('')}</div>`
      : `<div class="empty"><p>${T('No button is mapped yet.', 'Noch keine Taste belegt.')}</p></div>`}
    <datalist id="b-seen">${[...new Set([...(CFG.buttonNames || []), ...seen])].map(n => `<option value="${esc(n)}">`).join('')}</datalist><datalist id="b-press">${PRESSES.map(([v, en, de]) => `<option value="${v}" label="${esc(tt(en, de))}">`).join('')}</datalist>
    <p class="small">${T('"double" and "triple" are counted by this program: once one of them is mapped, a short press waits a moment for more.', '„double“ und „triple“ zählt dieses Programm selbst: Ist eins davon belegt, wartet ein kurzer Druck einen Moment auf weitere.')}</p>
    <div class="row"><button class="btn btn-accent btn-sm" id="b-learn-new" data-for="b-save">${ico('test')}${T('Press a button to map it', 'Taste drücken und belegen')}</button><button class="btn btn-outline btn-sm" id="b-add">${ico('plus')}${T('Add mapping', 'Belegung hinzufügen')}</button>
      <button class="btn btn-accent btn-sm" id="b-save">${ico('save')}${T('Save', 'Speichern')}</button></div></div>
    <div class="card"><h3>${T('Recent button events', 'Letzte Tasten-Ereignisse')}</h3>
      <div class="list" id="ev-list">${evListHTML()}</div></div></div>`;
}
// Anlernen: der nächste Tastendruck am Lautsprecher füllt Name und Druckart der Zeile (tick() schaut nach)
let learn = null;
function learnTick() {
  if (!learn) return;
  const e = S.buttons.slice().reverse().find(x => new Date(x.time).getTime() > learn.since);
  if (!e) return;
  const it = $(`[data-bi="${learn.i}"]`);
  learn = null;
  if (!it) return;
  $('.b-name', it).value = e.name; $('.b-press', it).value = e.value;
  draft.buttons = collectButtons(); markDirtyIds(['b-save']); render();
  toast(tt(`Learned: ${e.name} / ${e.value}`, `Angelernt: ${e.name} / ${e.value}`), 'ok');
}
function collectButtons() {
  return (draft.buttons || []).map((r, i) => {
    const it = $(`#view [data-bi="${i}"][data-bform]`);
    return it ? { b: $('.b-name', it).value.trim(), p: $('.b-press', it).value.trim() || 'short', a: $('.b-act', it).value, edit: true } : r;
  });
}
function bindButtons() {
  const keep = () => { draft.buttons = collectButtons(); };
  $('#b-add').onclick = () => { keep(); draft.buttons.push({ b: '', p: 'short', a: 'none', edit: true }); render(); };
  $$('[data-bedit]').forEach(b => b.onclick = () => { keep(); draft.buttons[+b.dataset.bedit].edit = true; render(); });
  saver('b-save', async () => {
    keep(); const o = {}; draft.buttons.filter(r => r.b).forEach(r => { (o[r.b] = o[r.b] || {})[r.p] = r.a; });
    await api('/api/settings/buttons', 'PUT', o); delete draft.buttons; await loadCfg();
  }, tt('Saved', 'Gespeichert'));
  const list = { get: () => draft.buttons, keep, box: '#b-list', entry: 'data-bi', saver: 'b-save' };
  $$('[data-bdel]').forEach(b => b.onclick = () => removeEntry(list, +b.dataset.bdel, tt('Mapping', 'Belegung')));
  $$('[data-learn]').forEach(b => b.onclick = () => { keep(); learn = { i: +b.dataset.learn, since: Date.now() }; render(); });
  $('#b-learn-new').onclick = () => { keep(); draft.buttons.push({ b: '', p: 'short', a: 'none', edit: true }); learn = { i: draft.buttons.length - 1, since: Date.now() }; markDirtyIds(['b-save']); render(); };
}

function tickButtons() {
  const e = $('#ev-list'); if (e) e.innerHTML = evListHTML();
  learnTick();
}

PAGES.buttons = { view: viewButtons, bind: bindButtons, tick: tickButtons, leave: () => { learn = null; } };
