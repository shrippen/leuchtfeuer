# Versuche am Gerät

Zwei Messungen, bevor etwas gebaut wird. Beide ändern nichts dauerhaft am Lautsprecher; bis zum `undo` weder Ausgabe noch
Gruppe ändern und kein Update einspielen. Stand und Ergebnisse stehen in
Issue #127.

Vorbereitung am Rechner: `python3 -m venv v && v/bin/pip install numpy pymicro-wakeword`, dann `v/bin/python` statt
`python3`. SSH-Zugang zum Lautsprecher einrichten (Seite System → SSH-Schlüssel).

## Aktivierungswort auf dem Gerät

**Frage:** Erkennt microWakeWord „Okay Nabu“ über die Mikrofone des Invoke zuverlässig genug? Heute hört Home Assistant
dauernd mit; mit einem Modell auf dem Gerät ginge erst nach dem Wort Ton ins Netz.

1. Sprachassistent ausschalten, sonst ist das Mikrofon belegt.
2. Aufnehmen und dabei zehnmal „Okay Nabu“ sagen, aus 1 m und aus 3 m, je einmal still und mit Musik:
   `tools/experiments/record-mic.sh <adresse> still-3m.wav 120`
3. Auswerten: `python3 tools/experiments/measure.py wake still-3m.wav 10`
4. Zehn Minuten Gespräch oder Fernsehen ohne das Wort aufnehmen und mit `0` auswerten: Fehlauslöser.

**Bauen, wenn** still mindestens 9 von 10 und bei Musik mindestens 7 von 10 Treffer kommen und in zehn Minuten kein
Fehlauslöser. Die Rechenlast am Gerät ist damit nicht gemessen: Das Python-Paket läuft dort wegen der alten glibc nicht.
Am PC braucht das Modell 0,3 % eines Kerns.

## Stereopaar

**Frage:** Spielen zwei Lautsprecher einer Gruppe so gleichzeitig, dass links und rechts ein Bild ergeben?

1. Messton erzeugen: `python3 tools/experiments/measure.py tone messton.wav 10`
2. Zwei Lautsprecher zur Gruppe verbinden, gleich weit von einem Handy oder Mikrofon in der Mitte aufstellen. 34 cm
   Unterschied im Abstand sind schon 1 ms.
3. `tools/experiments/split-channel.sh <adresse 1> left` und `… <adresse 2> right`
4. Den Messton am leitenden Lautsprecher abspielen (AirPlay, Bluetooth …), 10 Minuten aufnehmen und als WAV mit 48 kHz und 16 bit speichern.
5. Auswerten: `python3 tools/experiments/measure.py stereo aufnahme.wav`
6. Zurückstellen: `tools/experiments/split-channel.sh <adresse> undo` an beiden. Ein Neustart tut dasselbe und ist nötig,
   wenn die Gruppe vorher endete oder doch ein Update kam.

**Bauen, wenn** die Schwankung über zehn Minuten unter 1 ms bleibt; über 5 ms nicht. Ein fester Versatz lässt sich ausgleichen, er
enthält auch den Weg zum Mikrofon.
