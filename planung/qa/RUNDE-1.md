# QA-Runde 1, Leuchtfeuer, 23.12.2026, Stand 913adc8

Der Stand liegt auf dem Zweig `ha-ausbau` und enthält noch nicht gemergte PRs (#112 bis #120).

Jonas spielte J1 und J4 bis J6 ein zweites Mal, mit den neueren Commits aus #119 und mit #131 und #132: Im ersten Lauf störten
der Seitensprung (Q1-01) und ein Fehler im Werkzeug. Gespielt wurde die Demo, kein echter Lautsprecher.

## Kurz

Die drei Testpersonen erreichten jede prüfbare Aufgabe, vier davon mit Umweg. Am meisten stört, dass Miriam mit dem Vorleser nach
dem Speichern, Löschen und Abbrechen ihre Stelle verliert und die Wecker nicht auseinanderhalten kann. Renate findet, was sie braucht, aber
Timer, Schlummertimer, Nachtmodus und Ruhezeit verwechselt sie.

## Die wichtigsten Funde

- **Q1-01** (hoch): Am Rechner springt die Seite nach oben, sobald sich etwas ändert.
- **Q1-02** (hoch): Nach „Speichern“, „Verwerfen“, „Timer abbrechen“ und „Löschen“ (Tasten) verliert die Tastatur ihre Stelle.
- **Q1-03** (hoch): Wecker klingen für den Vorleser alle gleich.
- **Q1-04** (mittel): Ein neuer Wecker entsteht außerhalb des Bilds und ohne Meldung.
- **Q1-05** (mittel): Nach dem Speichern ist nicht zu sehen, wann der eigene Wecker klingelt.
- **Q1-06** (mittel): Timer und Schlummertimer sind auf der Übersicht nicht zu unterscheiden.
- **Q1-07** (mittel): Die Ruhezeit ist schwer zu finden, „Nachtmodus“ führt in die Irre.
- **Q1-08** (mittel): Hilfetexte ragen am Handy aus dem Bild.
- **Q1-09** (mittel): Snapcast lässt sich einschalten, läuft aber nie.
- **Q1-10** (mittel): Der Gerätename gilt nicht für den Namen im Router.

## Aufgaben

| Aufgabe | Persona | Ausgang |
|---|---|---|
| R1 | Renate | erreicht |
| R2 | Renate | mit Umweg: erst den Schlummertimer für den Timer gehalten |
| R3 | Renate | mit Umweg: erst „Nachtmodus“, dann die Ruhezeit weiter unten |
| R4 | Renate | erreicht |
| R5 | Renate | frei |
| J1 | Jonas | mit Umweg: Name im Router getrennt unter Netzwerk geändert |
| J2 | Jonas | erreicht |
| J3 | Jonas | erreicht |
| J4 | Jonas | Weg gefunden, Ausführen in der Demo nicht möglich |
| J5 | Jonas | erreicht |
| J6 | Jonas | frei |
| M1 | Miriam | erreicht |
| M2 | Miriam | mit Umweg: rückwärts durch die Felder, Schalter abgezählt |
| M3 | Miriam | erreicht |
| M4 | Miriam | erreicht |
| M5 | Miriam | frei |

## Funde

Wo nichts anderes steht, in frischer Sitzung nachgestellt. Belege unter `~/.cache/claude/leuchtfeuer-qa/`, ohne Zusatz unter `runde-1/`.

### Q1-01 Am Rechner springt die Seite nach oben, sobald sich etwas ändert

- **Art, Stufe:** Fehler, hoch
- **Wo:** Jonas, alle Aufgaben
- **Gesehen:** Nach dem Blättern steht die Seite spätestens nach einer Sekunde wieder oben, bei laufendem Timer immer wieder.
- **Erwartet:** Die Seite bleibt stehen.
- **Beleg:** jonas/actions.log Z. 80–86, Bild 31, 32
- **Einordnung:** Auch in 1.0.4.
- **Status:** behoben in #132

### Q1-02 Nach „Speichern“, „Verwerfen“, „Timer abbrechen“ und „Löschen“ (Tasten) verliert die Tastatur ihre Stelle

- **Art, Stufe:** Fehler, hoch
- **Wo:** Miriam, M2–M5
- **Gesehen:** Der Vorleser steht wieder am Seitenanfang.
- **Erwartet:** Die Stelle bleibt oder rückt zum Nachbarn.
- **Beleg:** miriam/actions.log Z. 382, 615, 632, 652, 656, 668
- **Einordnung:** #119 behandelt das Neuzeichnen, diese Fälle nicht. Beim Aussetzen bleibt die Stelle inzwischen.
- **Status:** behoben in #142

### Q1-03 Wecker klingen für den Vorleser alle gleich

- **Art, Stufe:** fehlt in der Oberfläche, hoch
- **Wo:** Miriam, M2, M3
- **Gesehen:** „Uhrzeit“, „Aktiv“, „Nächstes Mal aussetzen“ je Wecker gleich, keine Überschrift, rund 40 Tab-Schritte je Wecker.
- **Erwartet:** Name und Uhrzeit des Weckers gehören dazu.
- **Beleg:** miriam/tabs.log
- **Einordnung:** Ebenso ohne Namen: Sender, Briefing-Bausteine, Filter.
- **Status:** behoben in #143

### Q1-04 Ein neuer Wecker entsteht außerhalb des Bilds und ohne Meldung

- **Art, Stufe:** Reibung, mittel
- **Wo:** Renate R1, Miriam M2
- **Gesehen:** „Wecker hinzufügen“ steht ganz unten, der neue Wecker weiter oben; zu merken ist nur „Ungespeicherte Änderungen“.
- **Erwartet:** Der neue Wecker ist zu sehen und die Stelle springt dorthin.
- **Beleg:** miriam/actions.log Z. 13; renate/actions.log Z. 11–31
- **Status:** behoben in #143

### Q1-05 Nach dem Speichern ist nicht zu sehen, wann der eigene Wecker klingelt

- **Art, Stufe:** fehlt in der Oberfläche, mittel
- **Wo:** Renate R1
- **Gesehen:** Die Meldung sagt nur „Gespeichert“. Die Übersicht nennt nur den frühesten Wecker („Drehtag · Do., 05:45“); der neue um 06:00 fehlt dort.
- **Erwartet:** „Klingelt morgen um 06:00“.
- **Beleg:** renate Bild 12, 14; Bild 42 erst nach dem Aussetzen des früheren Weckers
- **Status:** behoben in #143

### Q1-06 Timer und Schlummertimer sind auf der Übersicht nicht zu unterscheiden

- **Art, Stufe:** unverständlich, mittel
- **Wo:** Renate R2, Miriam M5
- **Gesehen:** „15 min“, „30 min“ und „60 min“ stehen zweimal untereinander.
- **Erwartet:** Klar getrennt, auch für den Vorleser.
- **Beleg:** renate/actions.log Z. 33–43
- **Status:** behoben in #143

### Q1-07 Die Ruhezeit ist schwer zu finden, „Nachtmodus“ führt in die Irre

- **Art, Stufe:** unverständlich, mittel
- **Wo:** Renate R3
- **Gesehen:** Sie steht unter Einstellungen → Klang ganz unten; weiter oben steht „Nachtmodus“, der etwas anderes tut.
- **Erwartet:** Bei „nachts leise“ landet man richtig.
- **Beleg:** renate/actions.log Z. 46–72, Bild 21, 28
- **Einordnung:** Vorhanden, aber nicht auffindbar.
- **Status:** behoben in #141

### Q1-08 Hilfetexte ragen am Handy aus dem Bild

- **Art, Stufe:** Fehler, mittel
- **Wo:** Renate R3, Jonas J6
- **Gesehen:** Auf der Seite Klang bei 390 px, in der Nachprüfung alle fünf, einer um 132 px. Am Rechner sah Jonas es bei Sendspin; dort nicht nachgestellt.
- **Erwartet:** Ganz lesbar.
- **Beleg:** renate Bild 21; runde-1b/jonas Bild 34
- **Einordnung:** Der Baustein kommt aus Kante; dort zu beheben.
- **Status:** behoben in #144

### Q1-09 Snapcast lässt sich einschalten, läuft aber nie

- **Art, Stufe:** fehlt in der Oberfläche, mittel
- **Wo:** Jonas J6
- **Gesehen:** „Startet in 30 s“, danach dauerhaft „off“.
- **Erwartet:** Ein Feld für den Server oder ein Hinweis, was fehlt.
- **Beleg:** runde-1b/jonas Bild 29–32
- **Einordnung:** Am Code geprüft: Der Server steht nur in der Datei `config` (`SNAPCAST_SERVER`); in der Oberfläche fehlt das Feld.
- **Status:** behoben in #141

### Q1-10 Der Gerätename gilt nicht für den Namen im Router

- **Art, Stufe:** greift nicht ineinander, mittel
- **Wo:** Jonas J1
- **Gesehen:** Nach „Workshop“ bleibt „leuchtfeuer“ unter Netzwerk stehen, ohne Verweis.
- **Erwartet:** Ein Verweis oder eine Frage beim Umbenennen.
- **Beleg:** runde-1b/jonas Bild 18, 21
- **Status:** behoben in #141

### Q1-11 „API-Schlüssel anlegen“ bei Home Assistant erzeugt keinen

- **Art, Stufe:** unverständlich, mittel
- **Wo:** Jonas J5
- **Gesehen:** Der Knopf springt nur zur Seite System. Dort lässt sich ein zweiter Schlüssel gleichen Namens anlegen, und die Rückfrage beim Löschen nennt den Namen nicht.
- **Erwartet:** Schlüssel sofort, doppelte Namen abgefangen, Name in der Rückfrage.
- **Beleg:** runde-1b/jonas Bild 13–15
- **Status:** behoben in #141

### Q1-12 Verweise auf „System > Access“, die Karte heißt „API keys“

- **Art, Stufe:** Fehler, niedrig
- **Wo:** Jonas J2, J5
- **Gesehen:** Der Name im Text kommt auf der Seite nicht vor.
- **Erwartet:** Gleiche Namen.
- **Beleg:** runde-1b/jonas Bild 13
- **Einordnung:** Steht bei Home Assistant und bei Lautsprechern.
- **Status:** behoben in #141

### Q1-13 „Authorization: Bearer “ ohne Platzhalter

- **Art, Stufe:** Fehler, niedrig
- **Wo:** Jonas J2, J5
- **Gesehen:** Nach „Bearer“ kommt nichts.
- **Erwartet:** „Bearer <Schlüssel>“.
- **Beleg:** runde-1b/jonas Bild 15
- **Status:** behoben in #141

### Q1-14 Bei 12-Stunden-Anzeige ist AM/PM abgeschnitten

- **Art, Stufe:** Fehler, mittel
- **Wo:** Jonas J6
- **Gesehen:** „05:45 A“.
- **Erwartet:** AM oder PM lesbar, sonst klingelt der Wecker zwölf Stunden falsch.
- **Beleg:** runde-1b/jonas Bild 35
- **Einordnung:** Nur mit 12-Stunden-Uhr im Browser.
- **Status:** behoben in #143

### Q1-15 Die Liste der Lautsprecher ist gequetscht

- **Art, Stufe:** kosmetisch, niedrig
- **Wo:** Jonas J4
- **Gesehen:** Adresse und Status in einer schmalen Spalte, dazu rohe Meldungen wie „dial tcp … i/o timeout“.
- **Erwartet:** Eine Zeile, verständliche Meldung.
- **Beleg:** runde-1b/jonas Bild 9, 12
- **Status:** behoben in #141

### Q1-16 Eine gescheiterte Gruppe meldet sich nur fünf Sekunden

- **Art, Stufe:** Reibung, niedrig
- **Wo:** Jonas J4
- **Gesehen:** Die Meldung verschwindet, danach ist nichts zu sehen.
- **Erwartet:** Der Fehler bleibt an der Gruppe stehen.
- **Beleg:** runde-1b/jonas Bild 11
- **Status:** behoben in #141

### Q1-17 Ausgesetzter Wecker: Datum als „2026-09-17“

- **Art, Stufe:** kosmetisch, niedrig
- **Wo:** Renate R5, Miriam M3
- **Gesehen:** Kein Wochentag, der Knopf bricht um; die Übersicht sagt nichts vom Aussetzen.
- **Erwartet:** „Fällt Donnerstag, 17. September, aus“.
- **Beleg:** miriam/actions.log Z. 621
- **Status:** behoben in #143

### Q1-18 Kein Wort nach „Timer abbrechen“ und „Aussetzen“

- **Art, Stufe:** fehlt in der Oberfläche, niedrig
- **Wo:** Renate R2, Miriam M3, M4
- **Gesehen:** Es passiert, aber keine Meldung.
- **Erwartet:** Kurze Bestätigung.
- **Beleg:** miriam/actions.log Z. 621, 632
- **Status:** behoben in #143

### Q1-19 Nach „Rückgängig“ bleibt „Ungespeicherte Änderungen“

- **Art, Stufe:** Fehler, niedrig
- **Wo:** Miriam M5
- **Gesehen:** Die Belegung ist wieder da, die Leiste bleibt, und beim Seitenwechsel wird gewarnt.
- **Erwartet:** Nichts mehr offen.
- **Beleg:** miriam/actions.log Z. 652–660
- **Status:** behoben in #142

### Q1-20 Der erste Besuch ist englisch, auch mit deutschem Browser

- **Art, Stufe:** greift nicht ineinander, mittel
- **Wo:** Renate, Start
- **Gesehen:** Die Sprache muss von Hand umgestellt werden.
- **Erwartet:** Sprache des Browsers.
- **Beleg:** renate Bild 1
- **Status:** behoben in #140

### Q1-21 Deutsch in der englischen Oberfläche

- **Art, Stufe:** Fehler, niedrig
- **Wo:** Jonas J1, J6
- **Gesehen:** WLAN-Protokoll und einige Dienstnamen („Bluetooth-Wiedergabe“, „Weboberfläche“).
- **Erwartet:** Englisch.
- **Beleg:** runde-1b/jonas Bild 18, 26
- **Einordnung:** Name der Sicherungsdatei laut Jonas ebenso; nicht nachgestellt.
- **Status:** behoben in #140

## Nicht bestätigt

- „Restart now“ scheitert mit „no PID“ (Jonas): In der Demo laufen keine echten Dienste. Richtig ist, dass die Meldung den Dienst nicht nennt.
- Tab bleibt am Uhrzeitfeld hängen (Miriam): Tab lief in der Nachprüfung weiter.
- Bluetooth sei aus, heiße aber „läuft“ (Jonas): In frischer Sitzung war der Schalter an.
- Timer zählen nicht herunter (Jonas): Sie zählen.
- „Läuft gerade“ zeigt nach dem Wechsel den alten Sender; ein Timer ohne Namen heißt „8:00“ (Renate): nicht nachgestellt.

## Nicht getestet

Alles, was Ton braucht, Bluetooth-Kopplung, echte Gruppen, ein laufendes Home Assistant, Update und Rückfall, der
Einrichtungsassistent, HTTPS und Passwort. Miriams Vorleser war nachgebildet, kein echter.

## Vorfälle (Testumgebung)

- Im ersten Lauf konnte der Dienst der Demo ins Netz und das Diagnosepaket enthielt Angaben des Testrechners (behoben in #131).
- Miriam brauchte rund 370 statt 90 Aktionen.

# Nachtest, 23.12.2026, Stand fda112d

Drei neue Tester spielten R1 bis R4, J1, J2, J4 bis J6 und M1 bis M5 auf dem Zweig `entwicklung-1.2`, ohne die Änderungen zu
kennen. Belege unter `~/.cache/claude/leuchtfeuer-qa/nachtest-1/`.

## Ergebnis

Alle prüfbaren Aufgaben erreicht, zwei davon mit Umweg. Eieruhr und Ruhezeit gelingen Renate jetzt ohne Umweg. Miriam behält nach
Speichern, Aussetzen und Abbrechen ihre Stelle.

| Aufgabe | Runde 1 | Nachtest |
|---|---|---|
| R1, R4 | erreicht | erreicht |
| R2, R3 | mit Umweg | erreicht |
| J1 | mit Umweg | mit Umweg: der Name im Router bleibt ein eigenes Feld, jetzt mit Verweis darauf |
| J2, J5 | erreicht | erreicht |
| J4 | in der Demo nicht möglich | in der Demo nicht möglich |
| M1, M3, M4 | erreicht | erreicht |
| M2 | mit Umweg | mit anderem Umweg: Feiertagskalender steht auf „Keine“ (Q1-22) |

Im Nachtest nicht berührt: Q1-08, Q1-14 (im PR von Hand am Browser geprüft) und bei Q1-09 der Hinweis beim Einschalten.

## Neue Funde

In frischer Sitzung nachgestellt oder auf dem genannten Bild zu sehen, Q1-23 am Code geprüft. Alle behoben in #148.

| Id | Fund | Art, Stufe | Beleg |
|---|---|---|---|
| Q1-22 | „Nicht an Feiertagen“ lässt sich einschalten, obwohl kein Feiertagskalender gewählt ist. Der Wecker klingelt dann an Feiertagen; weder Schalter noch Meldung sagen es. | greift nicht ineinander, mittel | miriam/actions.log Z. 56–60 |
| Q1-23 | „Jetzt neu starten“ hört beim ersten Dienst auf, der sich nicht neu starten lässt; die übrigen startet er nicht neu, und die Meldung nennt nur den ersten. | Fehler, mittel | jonas Bild 6, 7; `core.js`, `renderRestart` |
| Q1-24 | „Nachts leiser: Ruhezeit“ auf der Übersicht sieht tagsüber gleich aus, ob die Ruhezeit an oder aus ist. | unverständlich, mittel | renate Bild 1, 16, 26 |
| Q1-25 | In der Senderliste gehört „spielt“ für den Vorleser nicht zum Sender; nach „Abspielen“ kommt keine Meldung. | fehlt in der Oberfläche, mittel | miriam/actions.log Z. 97 |
| Q1-26 | Solange eine Änderung ungespeichert ist, sagt kein Wecker mehr, wann er klingelt, auch kein unveränderter. Ein neuer behält als Titel „07:00“, bis er gespeichert ist. | Reibung, niedrig | miriam/actions.log Z. 18–59, 119–121 |
| Q1-28 | Enter im Namensfeld des Timers startet ihn nicht. | Reibung, niedrig | miriam/actions.log Z. 116, 126 |
| Q1-29 | Den Feiertagskalender ändern zählt als zwei ungespeicherte Änderungen. | Fehler, niedrig | miriam/actions.log Z. 67–70 |
| Q1-30 | Bundesländer stehen nur als Kürzel da („DE-HH“). | unverständlich, niedrig | miriam/actions.log Z. 62–68 |
| Q1-31 | Beim Speichern eines Weckers sagt nichts, dass vorher schon ein anderer klingelt. | Reibung, niedrig | renate Bild 9, 23 |
| Q1-32 | Neue API-Schlüssel haben „full“ vorgewählt. „API-Schlüssel anlegen“ bei Home Assistant legt ohne Hinweis einen zweiten an, wenn es schon einen gibt. | Reibung, niedrig | jonas Bild 8, 11, 16, 20 |
| Q1-33 | Die Karte der API-Schlüssel nennt keine Adresse, die ein Skript abfragen könnte. | fehlt in der Oberfläche, niedrig | jonas Bild 8 |
| Q1-34 | „Gemeinsam spielen“ sagt nicht, welcher Lautsprecher führt. | unverständlich, niedrig | jonas Bild 13, 14 |
| Q1-35 | Am Handy sind Sendernamen und Adressen abgeschnitten. | Reibung, niedrig | renate Bild 19 |

## Nicht bestätigt

- Alter Titel nach dem Senderwechsel, springende Restzeiten, „no PID“ beim Neustart, deutsches WLAN-Protokoll (Renate, Jonas): liegen an der Demo; das Programm setzt Titel und Sprache richtig.
- Sicherung ohne Bluetooth und Spotify (Jonas): In der Demo gibt es diese Dateien nicht.
- Gleiche Namen „Mo“, „Nicht an Feiertagen“ je Wecker (Miriam): Sie stehen in einer Gruppe mit Namen und Uhrzeit des Weckers.
- Q1-27, nach „Löschen“ liest der Vorleser den ganzen Nachbarwecker vor (Miriam): Das Testwerkzeug gab die ganze Karte aus; ihr Name für Vorleser ist nur „Wecker, 06:30“.
- Doppelte Geräte durch MQTT und Integration, Schlummertimer weit vom Radio (Jonas, Renate): Fragen und Wünsche, kein Fehler.

## Vorfälle

Keine.
