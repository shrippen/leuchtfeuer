'use strict';
// Wann ein Wecker klingelt, in Worten: „Klingelt morgen um 06:00“, „Fällt Donnerstag, 17. September, aus“. Für die Seite Wecker
// und die Übersicht. Die Zeiten rechnet der Dienst (Status alarmTimes: Id des Weckers -> nächster Weckzeitpunkt).

const DAY_MS = 24 * 3600 * 1000;
// Englisch so, wie der Browser es schreibt (6:00 AM oder 06:00), sonst britisch
const localeOf = lang => lang === 'de' ? 'de-DE' : /^en/.test(navigator.language) ? navigator.language : 'en-GB';
const longDay = (date, lang) => date.toLocaleDateString(localeOf(lang), { weekday: 'long', day: 'numeric', month: 'long' });
// "2026-09-17" -> „Donnerstag, 17. September“; mittags, damit keine Zeitzone den Tag verschiebt
const dayText = (day, lang) => longDay(new Date(day + 'T12:00:00'), lang);

// „heute um 06:00“, „morgen um 06:00“, „Freitag um 06:00“, ab einer Woche mit Datum
function whenText(iso, lang) {
  const at = new Date(iso), de = lang === 'de', midnight = d => new Date(d).setHours(0, 0, 0, 0);
  const days = Math.round((midnight(at) - midnight(S.now)) / DAY_MS);
  const day = days === 0 ? (de ? 'heute' : 'today') : days === 1 ? (de ? 'morgen' : 'tomorrow')
    : (de ? '' : 'on ') + (days < 7 ? at.toLocaleDateString(localeOf(lang), { weekday: 'long' }) : longDay(at, lang));
  return `${day} ${de ? 'um' : 'at'} ${at.toLocaleTimeString(localeOf(lang), { hour: '2-digit', minute: '2-digit' })}`;
}

const ringTime = a => (S.alarmTimes || {})[a.id];
const isSkipped = a => a.enabled && a.skipDate >= S.now.slice(0, 10);
const skipText = (a, lang) => lang === 'de' ? `Fällt ${dayText(a.skipDate, lang)}, aus.` : `Skipped on ${dayText(a.skipDate, lang)}.`;
// alles in einem Satz je Sprache; leer, wenn der Wecker aus ist
function ringText(a, lang) {
  const at = a.enabled && ringTime(a), skip = isSkipped(a) ? skipText(a, lang) : '';
  if (!at) return skip;
  const rings = (lang === 'de' ? (skip ? 'Klingelt wieder ' : 'Klingelt ') : (skip ? 'Rings again ' : 'Rings ')) + whenText(at, lang) + '.';
  return skip ? skip + ' ' + rings : rings;
}
const ringHTML = a => T(esc(ringText(a, 'en')), esc(ringText(a, 'de')));

// Ohne Namen heißt ein Timer nach seiner Dauer („8:00“): das liest sich wie eine Uhrzeit. Dann „Timer 8 min“
function timerName(t) {
  const min = Math.floor(t.total / 60), sec = String(t.total % 60).padStart(2, '0');
  if (t.name !== `${min}:${sec}`) return t.name;
  return `Timer ${sec === '00' ? min : t.name} min`;
}
