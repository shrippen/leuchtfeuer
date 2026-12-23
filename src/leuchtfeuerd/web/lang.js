'use strict';
// Ohne gespeicherte Wahl gilt die Sprache des Browsers; Kante (kante/shrippen.js) beginnt immer englisch. Läuft im
// <head> nach Kante, also vor dem ersten Zeichnen. Eine eigene Datei: die Sicherheitsrichtlinie erlaubt keine
// eingebetteten Skripte, und die Anmeldeseite braucht sie auch.
(function () {
  let saved = null;
  try { saved = localStorage.getItem('shrippen-lang'); } catch (e) { /* Speicher gesperrt: wie ohne Wahl */ }
  if (saved === 'de' || saved === 'en') return;
  document.documentElement.lang = /^de\b/i.test(navigator.language || '') ? 'de' : 'en';
})();
