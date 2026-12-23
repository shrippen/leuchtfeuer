'use strict';
// Neu zeichnen, ohne die Stelle zu verlieren, an der Tastatur oder Bildschirmleser gerade sind.
// Wer nur Anzeigen nachführt (Übersicht, Timer), nimmt patch(): die Elemente bleiben, nur Abweichendes ändert sich.
// Wer die Seite neu aufbaut (render in app.js), merkt sich die Stelle mit heldFocus() und kehrt mit holdFocus() zurück.

function patch(el, html) {
  const t = document.createElement('template');
  t.innerHTML = html;
  patchKids(el, t.content);
}
// Woran ein Element wiederzuerkennen ist; ein Listeneintrag trägt die Kennung seines Knopfs
const KEYED = ['BUTTON', 'INPUT', 'FORM'];
function keyOf(n) {
  if (n.nodeType !== 1) return '';
  if (n.id || n.dataset.tcancel) return n.id || n.dataset.tcancel;
  return KEYED.includes(n.nodeName) ? '' : [...n.childNodes].map(keyOf).find(k => k) || '';
}
const sameNode = (a, b) => a.nodeType === b.nodeType && a.nodeName === b.nodeName && keyOf(a) === keyOf(b);

function patchKids(old, want) {
  let i = 0;
  [...want.childNodes].forEach(n => {
    // Weggefallenes vor dem gesuchten Element entfernen, statt alles dahinter umzuschreiben
    const at = keyOf(n) ? [...old.childNodes].findIndex((o, k) => k >= i && sameNode(o, n)) : i;
    for (let k = i; k < at; k++) old.childNodes[i].remove();
    const o = old.childNodes[i++];
    if (!o) old.append(n);
    else if (sameNode(o, n)) patchNode(o, n);
    else o.replaceWith(n);
  });
  while (old.childNodes.length > i) old.childNodes[i].remove();
}
function patchNode(o, n) {
  if (n.nodeType !== 1) { if (o.nodeValue !== n.nodeValue) o.nodeValue = n.nodeValue; return; }
  [...o.attributes].forEach(a => { if (!n.hasAttribute(a.name)) o.removeAttribute(a.name); });
  [...n.attributes].forEach(a => { if (o.getAttribute(a.name) !== a.value) o.setAttribute(a.name, a.value); });
  if (n.nodeName === 'INPUT' && o.value !== n.value) o.value = n.value;
  patchKids(o, n);
}

// Element mit Fokus, beschrieben über id oder data-Angaben und seine Nummer unter gleichen
function heldFocus(view) {
  const e = document.activeElement;
  if (!e || e === view || !view.contains(e)) return null;
  const data = [...e.attributes].filter(a => a.name.startsWith('data-')).map(a => `[${a.name}="${CSS.escape(a.value)}"]`).join('');
  const css = e.id ? '#' + CSS.escape(e.id) : e.tagName + data;
  return { css, nth: [...view.querySelectorAll(css)].indexOf(e) };
}
function holdFocus(view, held) {
  const e = held && view.querySelectorAll(held.css)[held.nth];
  if (e && document.activeElement !== e) e.focus({ preventScroll: true });
}
