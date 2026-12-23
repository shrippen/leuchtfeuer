'use strict';
// Neu zeichnen, ohne die Stelle zu verlieren, an der Tastatur oder Bildschirmleser gerade sind.
// Wer nur Anzeigen nachführt (Übersicht, Timer), nimmt patch(): die Elemente bleiben, nur Abweichendes ändert sich.
// Wer die Seite neu aufbaut (render in app.js), merkt sich die Stelle mit heldFocus() und kehrt mit holdFocus() zurück.

function patch(el, html) {
  const t = document.createElement('template');
  t.innerHTML = html;
  const focused = el.contains(document.activeElement) ? document.activeElement : null, key = focused && ownKey(focused);
  const around = [];
  for (let n = focused; n && n !== el; n = n.parentElement) { around.push(n.parentElement); }
  patchKids(el, t.content);
  if (!focused || el.contains(focused)) return;
  // Einträge haben den Platz getauscht: Der Knopf ist neu angelegt, gibt es aber noch
  const again = [...el.querySelectorAll(CONTROLS_KEYED.join())].find(n => ownKey(n) === key);
  if (again && key !== again.nodeName) { again.focus({ preventScroll: true }); return; }
  // Der Eintrag ist weg (Timer abgebrochen): das Nächste drumherum, das geblieben ist, meist die Liste
  const left = around.find(n => el.contains(n));
  left.tabIndex = -1;
  left.focus({ preventScroll: true });
}
// Woran ein Bedienelement wiederzuerkennen ist: id, Adresse oder data-Angaben. Es darf nie zu einem anderen werden, sonst löst
// Enter etwas Falsches aus. data-slot fasst zusammen, was sich an derselben Stelle abwechselt (Pause und Weiter).
const CONTROLS_KEYED = ['BUTTON', 'INPUT', 'SELECT', 'A', 'FORM'];
function ownKey(n) {
  if (n.id) return '#' + n.id;
  if (n.dataset.slot) return n.dataset.src + ' ' + n.dataset.slot;
  return [...n.attributes].filter(a => a.name === 'href' || a.name.startsWith('data-')).map(a => a.name + '=' + a.value).join(' ') || n.nodeName;
}
// Ein Kasten ist derselbe, wenn er eines seiner Bedienelemente behält
function keysOf(n) {
  if (n.nodeType !== 1) return [];
  if (n.id || CONTROLS_KEYED.includes(n.nodeName)) return [ownKey(n)];
  return [...n.childNodes].flatMap(keysOf);
}
function sameNode(a, b) {
  if (a.nodeType !== b.nodeType || a.nodeName !== b.nodeName) return false;
  const have = keysOf(a), want = keysOf(b);
  return have.length || want.length ? have.some(k => want.includes(k)) : true;
}

function patchKids(old, want) {
  const kids = [...want.childNodes];
  let i = 0;
  kids.forEach((n, j) => {
    // Das passende Element suchen; dabei wegfallen darf nur, was auch später nicht mehr vorkommt
    const later = o => keysOf(o).length > 0 && kids.slice(j + 1).some(w => sameNode(o, w));
    let at = i;
    while (at < old.childNodes.length && !sameNode(old.childNodes[at], n)) at = later(old.childNodes[at]) ? Infinity : at + 1;
    if (at >= old.childNodes.length) {
      old.insertBefore(n, old.childNodes[i++] || null);
      return;
    }
    while (at-- > i) old.childNodes[i].remove();
    patchNode(old.childNodes[i++], n);
  });
  while (old.childNodes.length > i) old.childNodes[i].remove();
}
function patchNode(o, n) {
  if (n.nodeType !== 1) { if (o.nodeValue !== n.nodeValue) o.nodeValue = n.nodeValue; return; }
  const held = a => a.name === 'tabindex' && o === document.activeElement; // ohne verlöre eine Liste den Fokus wieder
  [...o.attributes].forEach(a => { if (!n.hasAttribute(a.name) && !held(a)) o.removeAttribute(a.name); });
  [...n.attributes].forEach(a => { if (o.getAttribute(a.name) !== a.value) o.setAttribute(a.name, a.value); });
  if (n.nodeName === 'INPUT' && o.value !== n.value) o.value = n.value;
  patchKids(o, n);
}

// Woher der Anlass zum Neuzeichnen kommt: Nach einer Änderung von außen kann hinter derselben Nummer ein anderer Eintrag stehen.
const CHANGED = { HERE: 'here', OUTSIDE: 'outside' };
const LIST_ENTRY = '.item, .rb, [data-ai]';
// Nur an seiner Nummer in der Liste zu erkennen, z. B. data-bdel="2" oder id="bi-on-2"
const byNumber = e => e.id ? /-\d+$/.test(e.id) : !Object.values(e.dataset).some(v => v && !/^-?\d+$/.test(v));
const idAbove = e => (e.parentElement.closest('[id]') || {}).id;
// Bedienelemente eines Eintrags; er kann selbst eines sein (Auswahl der Gruppe)
const controlsOf = item => CONTROLS_KEYED.includes(item.nodeName) ? [item] : [...item.querySelectorAll('button, input, select, a, summary')];

// Element mit Fokus. Trägt sein Eintrag eine Kennung (data-key), gehört der Fokus zum Eintrag und folgt ihm. Sonst über id
// oder data-Angaben und seine Nummer unter gleichen, außer wo in einer Liste nur die Nummer zählt und sie sich von außen geändert hat: dann die Liste.
function heldFocus(view, changed, e = document.activeElement) {
  if (!e || e === view || !view.contains(e)) return null;
  const item = e.closest('[data-key]'), entry = e.closest(LIST_ENTRY);
  if (item && item.dataset.key) return { key: item.dataset.key, nth: controlsOf(item).indexOf(e), box: idAbove(item) };
  if (entry && changed === CHANGED.OUTSIDE && byNumber(e)) return { box: idAbove(entry) };
  const data = [...e.attributes].filter(a => a.name.startsWith('data-')).map(a => `[${a.name}="${CSS.escape(a.value)}"]`).join('');
  const css = e.id ? '#' + CSS.escape(e.id) : e.tagName + data;
  return { css, nth: [...view.querySelectorAll(css)].indexOf(e) };
}
function findHeld(view, held) {
  if (held.css) return view.querySelectorAll(held.css)[held.nth];
  const item = held.key && view.querySelector(`[data-key="${CSS.escape(held.key)}"]`);
  return item && controlsOf(item)[held.nth];
}
// Ein gesperrtes oder verschwundenes Element wird nie durch einen anderen Knopf ersetzt: Enter täte etwas anderes.
function holdFocus(view, held) {
  if (!held) return;
  let e = findHeld(view, held);
  if (e && document.activeElement === e) return;
  if (!e || e.disabled) {
    const entry = e && e.closest(LIST_ENTRY);
    e = entry || (held.box && view.querySelector('#' + CSS.escape(held.box)));
  }
  if (!e) return;
  if (e.tabIndex < 0) e.tabIndex = -1; // Eintrag oder Liste: nur vom Programm aus erreichbar
  e.focus({ preventScroll: true });
}
