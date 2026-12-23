'use strict';
// Kachel-Seiten: jede Kachel in die jeweils kürzeste Spalte. CSS-Spalten balancieren nur die Höhen und lassen eine Spalte
// leer, sobald eine Kachel so hoch ist wie die übrigen zusammen (Briefing, Einstellungen). Spaltenzahl nach Breite.
//
//	.grid.mason ── .mrow ── .mcol ── Kacheln
//	            ── .wide-card (volle Breite, trennt die Zeilen)
const COLUMN_MIN_PX = 300;
const isWide = x => x.classList.contains('wide-card');

let laying = false, laidWidth = 0;
function layoutGrids() {
  const view = $('#view'); if (!view) return;
  laying = true;
  const held = document.activeElement;
  laidWidth = view.clientWidth;
  view.style.minHeight = view.offsetHeight + 'px'; // sonst ist die Seite kurz leer und springt nach oben
  const gap = 1.2 * parseFloat(getComputedStyle(document.documentElement).fontSize);
  $$('.grid:not(.kpis)', view).forEach(g => layoutGrid(g, gap));
  view.style.minHeight = '';
  laying = false;
  if (held && held !== document.activeElement && view.contains(held)) held.focus({ preventScroll: true });
}

function layoutGrid(g, gap) {
  const fit = Math.max(1, Math.floor((g.clientWidth + gap) / (COLUMN_MIN_PX + gap)));
  const items = [...g.children].flatMap(c => c.classList.contains('mrow') ? [...c.children].flatMap(col => [...col.children]) : [c]);
  const n = Math.min(fit, items.filter(x => !isWide(x)).length || 1); // nie mehr Spalten als Kacheln
  items.forEach((x, i) => { if (x.dataset.mi === undefined) x.dataset.mi = i; });
  items.sort((a, b) => a.dataset.mi - b.dataset.mi);
  if (isLaid(g, items, n, gap)) return;

  g.replaceChildren();
  g.classList.toggle('mason', n > 1);
  if (n === 1) { g.append(...items); return; }
  let cols = null;
  items.forEach(x => {
    if (isWide(x)) { cols = null; g.append(x); return; }
    if (!cols) {
      const row = document.createElement('div'); row.className = 'mrow';
      cols = Array.from({ length: n }, () => { const c = document.createElement('div'); c.className = 'mcol'; row.append(c); return c; });
      g.append(row);
    }
    cols.reduce((a, b) => b.offsetHeight < a.offsetHeight ? b : a).append(x);
  });
}

// Steht schon alles richtig? Dann bleibt es stehen: Umhängen unterbricht Bildschirmleser und Auswahl.
function isLaid(g, items, n, gap) {
  if (g.classList.contains('mason') !== n > 1) return false;
  if (n === 1) return items.every((x, i) => g.children[i] === x);
  let row = null, heights = null, at = 0;
  const fits = x => {
    if (isWide(x)) { row = null; return g.children[at++] === x; }
    if (!row) {
      row = g.children[at++];
      if (!row || row.children.length !== n) return false;
      heights = Array.from({ length: n }, () => ({ height: 0, count: 0 }));
    }
    const k = heights.reduce((a, b, i) => b.height < heights[a].height ? i : a, 0), col = heights[k];
    if (row.children[k].children[col.count] !== x) return false;
    col.height += x.offsetHeight + (col.count ? gap : 0);
    col.count++;
    return true;
  };
  return items.every(fits) && at === g.children.length;
}
