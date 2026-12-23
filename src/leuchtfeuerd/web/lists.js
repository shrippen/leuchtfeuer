'use strict';
// Listen, die man auf einer Seite bearbeitet (Sender, Wecker, Briefing, Tasten, Filter): löschen mit Rückgängig, verschieben.
// Danach steht der Fokus auf dem Eintrag an dieser Stelle, nie auf dessen Knopf: Ein zweites Enter träfe den Nachbarn.
//
// Eine Liste beschreibt sich so:
//   { get: () => draft.radio, keep, box: '#r-list', entry: 'data-i', saver: 'r-save' }
//   keep() übernimmt die Eingaben in den Entwurf, entry ist das Attribut mit der Nummer des Eintrags

function focusEntry(l, i) {
  const at = Math.min(i, l.get().length - 1);
  const e = (at >= 0 && $(`${l.box} [${l.entry}="${at}"]`)) || $('#page-title');
  e.tabIndex = -1; // nur vom Programm aus erreichbar
  e.focus();
}

function removeEntry(l, i, what) {
  l.keep();
  const untouched = !dirtySavers.has(l.saver), wasDirty = dirty;
  const [item] = l.get().splice(i, 1);
  markDirtyIds([l.saver]);
  const edit = edits;
  render();
  focusEntry(l, i);

  const undo = () => {
    if (!l.get()) { render(); } // Entwurf inzwischen gespeichert: das Zeichnen legt ihn neu an
    l.keep();
    l.get().splice(i, 0, item);
    // Seit dem Löschen nichts geändert, auch nicht neben der Liste: nichts mehr zu speichern. Ist das Löschen schon gespeichert, muss auch das Rückgängig gespeichert werden.
    const back = untouched && dirtySavers.has(l.saver) && edits === edit;
    if (back) { dirtySavers.delete(l.saver); dirty = wasDirty; } else { markDirtyIds([l.saver]); }
    render();
    focusEntry(l, i);
  };
  toast(tt(`${what} removed`, `${what} entfernt`), 'ok', { label: tt('Undo', 'Rückgängig'), fn: undo, draft: true });
}
// Rückgängig gilt nur für den Entwurf, aus dem gelöscht wurde: nach „Verwerfen“ oder auf einer anderen Seite nicht mehr.
// Andere Meldungen mit Knopf nehmen etwas schon Gespeichertes zurück und bleiben.
const dropUndo = () => $$('#toasts [data-draft]').forEach(b => b.closest('.toast').remove());

// Verschieben mit den Pfeilen; der Fokus geht mit. Am Ende der Liste ist der Pfeil gesperrt: dann der Eintrag.
function moveEntry(l, i, step, arrow) {
  const j = i + step;
  l.keep();
  const list = l.get();
  if (j < 0 || j >= list.length) return;
  [list[i], list[j]] = [list[j], list[i]];
  markDirtyIds([l.saver]);
  render();
  const b = $(`${l.box} [${arrow}="${j}"][data-d="${step}"]`);
  if (b && !b.disabled) { b.focus(); return; }
  focusEntry(l, j);
}
