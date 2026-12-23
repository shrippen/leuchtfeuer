'use strict';
// Neu zeichnen, ohne die Stelle zu verlieren, an der Tastatur oder Bildschirmleser gerade sind.
// Wer nur Anzeigen nachführt (Übersicht, Timer), nimmt patch(): die Elemente bleiben, nur Abweichendes ändert sich.
// Wer die Seite neu aufbaut (render in app.js), merkt sich die Stelle mit heldFocus() und kehrt mit holdFocus() zurück.

function patch(el, html) {
  const t = document.createElement('template');
  t.innerHTML = html;
  patchKids(el, t.content);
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
