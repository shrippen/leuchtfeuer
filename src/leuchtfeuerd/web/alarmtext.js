'use strict';
// Wann ein Wecker klingelt, in Worten: „Klingelt morgen um 06:00“, „Fällt Donnerstag, 17. September, aus“. Für die Seite Wecker
// und die Übersicht. Die Zeiten rechnet der Dienst (Status alarmTimes: Id des Weckers -> nächster Weckzeitpunkt).

const DAY_MS = 24 * 3600 * 1000;
// Englisch so, wie der Browser es schreibt (6:00 AM oder 06:00), sonst britisch
const localeOf = lang => lang === 'de' ? 'de-DE' : /^en/.test(navigator.language) ? navigator.language : 'en-GB';
const LONG_DAY = { weekday: 'long', day: 'numeric', month: 'long' };
// "2026-09-17" -> „Donnerstag, 17. September“
const dayText = (day, lang) => wallText(day + 'T12:00:00', localeOf(lang), LONG_DAY);

// „heute um 06:00“, „morgen um 06:00“, „Freitag um 06:00“, ab einer Woche mit Datum
function whenText(iso, lang) {
  const de = lang === 'de', dayOf = t => Date.parse(t.slice(0, 10));
  const days = (dayOf(iso) - dayOf(S.now)) / DAY_MS;
  const day = days === 0 ? (de ? 'heute' : 'today') : days === 1 ? (de ? 'morgen' : 'tomorrow')
    : (de ? '' : 'on ') + wallText(iso, localeOf(lang), days < 7 ? { weekday: 'long' } : LONG_DAY);
  return `${day} ${de ? 'um' : 'at'} ${wallText(iso, localeOf(lang), { hour: '2-digit', minute: '2-digit' })}`;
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
// nach dem Speichern: wann er klingelt, und was dem entgegensteht (ein früherer Wecker, kein Feiertagskalender)
function savedText(a, lang) {
  const text = ringText(a, lang), de = lang === 'de', at = a.enabled && ringTime(a);
  if (!at) return text;
  const said = [text], ms = b => Date.parse(ringTime(b));
  if (!a.onDate && noCalendar(a.skipHolidays, CFG.settings.holidays)) { said.push(de ? NO_CALENDAR[1] : NO_CALENDAR[0]); }
  const first = CFG.settings.alarms.filter(b => b.enabled && ringTime(b) && ringTime(b).slice(0, 10) === at.slice(0, 10) && ms(b) < ms(a)).sort((x, y) => ms(x) - ms(y))[0];
  if (first) {
    const name = first.name || (de ? 'Wecker' : 'Alarm'), time = wallText(ringTime(first), localeOf(lang), { hour: '2-digit', minute: '2-digit' });
    said.push(de ? `Vorher klingelt schon „${name}“ um ${time}.` : `“${name}” rings before that, at ${time}.`);
  }
  return said.join(' ');
}
const NO_CALENDAR = ['It also rings on public holidays: no holiday calendar is chosen.', 'Er klingelt auch an Feiertagen: Es ist kein Feiertagskalender gewählt.'];
const noCalendar = (skipHolidays, region) => skipHolidays && !region;

const ringHTML = a => T(esc(ringText(a, 'en')), esc(ringText(a, 'de')));

// Ohne Namen heißt ein Timer nach seiner Dauer („8:00“): das liest sich wie eine Uhrzeit. Dann „Timer 8 min“
function timerName(t) {
  const min = Math.floor(t.total / 60), sec = String(t.total % 60).padStart(2, '0');
  if (t.name !== `${min}:${sec}`) return t.name;
  return `Timer ${sec === '00' ? min : t.name} min`;
}
