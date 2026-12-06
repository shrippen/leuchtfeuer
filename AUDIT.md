# Code-Audit Leuchtfeuer, 06.12.2026, Stand f54c44c

## Urteil
Das Repo ist wartbar, deutlich besser als beim letzten Audit. Alle zehn Funde wurden in eigenen PRs bearbeitet (#50 bis #68). Acht davon sind ganz behoben, zwei zum größten Teil. Die Weboberfläche hat jetzt eine Datei je Seite, die Prüfung der Einstellungen steht bei jedem Bereich, und die Listen von Aktionen und Quellen hält ein Test gleich. Die Bestandsliste ist von 53 auf 41 Einträge geschrumpft, und keine Datei liegt mehr über der Grenze von 800 Zeilen. Offen ist vor allem eine Art Mangel: Einige Eingangswege (Weboberfläche, MQTT) legen noch selbst Grenzen und Schritte fest, statt sie dem zuständigen Teil zu überlassen. An einer Stelle hat das schon zu unterschiedlichem Verhalten geführt.

## Kennzahlen
| | letztes Audit | jetzt |
|---|---|---|
| Quelldateien | 198 | 238 |
| Einträge in der Bestandsliste | 53 | 41 |
| größte Datei (Zeilen) | 1756 (Browserprogramm der Weboberfläche) | 647 (Wecker und Timer) |
| längste Funktion (Zeilen) | 561 (Liste aller Adressen der Weboberfläche) | 210 (Demo-Programm, wird nie ausgeliefert); im ausgelieferten Code 136 (Start des Dienstes) |

Mehr Quelldateien bedeuten hier keinen Zuwachs an Code: Große Dateien wurden geteilt, etwa eine Datei je Seite und je Adressbereich.

## Funde
Nach Nutzen je Aufwand geordnet. Die Nummern sind neu. `ARCHITECTURE.md` verweist unter „Known deviations“ noch auf die alten Funde 3 und 5, die jetzt Fund 4 und Fund 5 sind.

### 1. Eingangswege legen Grenzen und Schritte selbst fest, und das Briefing hält deshalb nicht überall gleich an
Laut Architektur übersetzt ein Eingangsweg nur. Eingangswege sind die Weboberfläche, MQTT (der Nachrichtenweg zu Home Assistant) und die Tasten. Was ein Schritt tut, steht einmal, im zuständigen Teil. An diesen Stellen ist es anders:

- **Timer:** Die Weboberfläche erlaubt 1 Sekunde bis 24 Stunden. MQTT prüft nur, dass die Zahl größer als null ist, nach oben gibt es keine Grenze. Home Assistant bietet über MQTT höchstens 600 Minuten an. Der Wecker-Teil selbst prüft nichts.
- **Schlummertimer:** Die Grenze von 600 Minuten steht zweimal, in der Weboberfläche und in MQTT. Home Assistant bietet höchstens 180 Minuten an. Der Wecker-Teil prüft auch hier nichts.
- **Briefing anhalten:** Das Briefing beendet beim Anhalten nur seine Abfolge, nicht den Ton, der gerade läuft. Deshalb hängt jeder Aufrufer selbst „und den Player stoppen“ an: die Weboberfläche und der Wecker an zwei Stellen. Die Aktion „Alles stoppen“ (Taste, Home Assistant) tut das nicht. Nach dem Code spielt bei „Alles stoppen“ der laufende Abschnitt des Briefings zu Ende, etwa eine ganze Podcast-Folge. Über die Weboberfläche endet er sofort.
- Drei weitere Adressen der Weboberfläche fügen eigene Schritte hinzu. Diese Abweichung nennt `ARCHITECTURE.md` schon:
  - „Klang anhören“ legt selbst eine Datei auf dem Gerät an und verwirft dabei einen Schreibfehler.
  - „Sicherung zurückspielen“ startet selbst alle Dienste neu.
  - „Dienstgruppe schalten“ meldet die Änderung selbst.

Wer eine Grenze ändert oder einen neuen Weg anschließt, etwa die Sprachsteuerung, muss diese Kopien kennen. Vergisst er eine, verhält sich derselbe Befehl je nach Weg anders, wie oben beim Briefing.

Vorschlag: Die Grenzen für Timer und Schlummertimer stehen im Wecker-Teil, und das Anhalten des Briefings stoppt seinen Ton selbst. Die drei Adressen rufen je eine Funktion ihres Themas. Danach wird die Liste in `ARCHITECTURE.md` kürzer.

Aufwand klein. Risiko gering: Für Wecker, Schlummertimer und MQTT-Befehle gibt es Tests. Für „Alles stoppen“ und das Anhalten des Briefings gibt es keinen, er käme zuerst.

Beleg: `src/leuchtfeuerd/web.go:318`, `src/leuchtfeuerd/mqtt.go:168`, `src/leuchtfeuerd/mqtt.go:373`, `src/leuchtfeuerd/web.go:462`, `src/leuchtfeuerd/mqtt.go:177`, `src/leuchtfeuerd/mqtt.go:386`, `src/leuchtfeuerd/sched.go:516`, `src/leuchtfeuerd/sched.go:561`, `src/leuchtfeuerd/briefing.go:276`, `src/leuchtfeuerd/briefing_api.go:24`, `src/leuchtfeuerd/sched.go:287`, `src/leuchtfeuerd/sched.go:378`, `src/leuchtfeuerd/app.go:311`, `src/leuchtfeuerd/sounds_api.go:60`, `src/leuchtfeuerd/backup_api.go:24`, `src/leuchtfeuerd/web.go:428`.

### 2. Der gemeinsame Teil nennt die Verbindung zur Herstellersoftware noch nach der Technik des Invoke
Seit #57 weiß nur noch der Invoke-Teil, wie er mit seiner Herstellersoftware spricht. Der Name dieser Technik (WAMP, Programm „audio-ui“) steht aber noch an mehreren Stellen im gemeinsamen Teil:

- Die Statusmeldung des Dienstes liefert denselben Wert zweimal: neutral als `device.linkOK` und als `wamp`. Die Weboberfläche liest `wamp`.
- Fehlt die Angabe des Geräts, schreibt die Weboberfläche ersatzweise „audio-ui (WAMP)“ hin.
- Der Messwert für die Überwachung heißt `wamp_connected` und ist mit „Verbindung zu audio-ui“ beschrieben. Auf anderen Geräten zeigt er immer „verbunden“.
- Zwei Kommentare beschreiben Bluetooth-Kopplung und Quellenmeldung noch als WAMP-Nachrichten. Beides läuft längst über den lokalen Bus. Wer dort etwas ändert, sucht nach einer Nachricht, die es nicht mehr gibt.

Wer ein weiteres Gerät mit eigener Herstellersoftware anschließt, sieht in Oberfläche und Überwachung den Namen eines fremden Geräts.

Vorschlag: Die Weboberfläche liest `device.linkOK` und `device.link`, die Kommentare nennen den Bus. Ob das Feld `wamp` und der Messwert umbenannt oder entfernt werden, entscheidet der Eigentümer. Beide sind veröffentlicht (Doku: „für ältere Clients“).

Aufwand klein. Risiko gering. Für die Statusmeldung gibt es Testdaten in den Home-Assistant-Tests, für die Seite keinen Test.

Beleg: `src/leuchtfeuerd/web.go:61`, `src/leuchtfeuerd/web.go:105`, `src/leuchtfeuerd/web/app.js:26`, `src/leuchtfeuerd/web/pages/overview.js:101`, `src/leuchtfeuerd/metrics.go:106`, `src/leuchtfeuerd/bt.go:9`, `src/leuchtfeuerd/sources.go:18`, `docs/API.md:45`.

### 3. Die Töne für Durchsagen und die Zustände des Sprachassistenten stehen ohne Test an mehreren Stellen
Für Aktionen und Quellen prüft seit #50 und #53 ein Test, dass Dienst und Home-Assistant-Erweiterung dieselben Namen kennen. Für zwei weitere Listen fehlt das:

- **Töne einer Durchsage** („chime“, „bell“, „beep“) stehen an diesen Stellen:
  - im Dienst einmal als Liste und einmal im Fehlertext,
  - in der Home-Assistant-Erweiterung als Liste, in der Dienstbeschreibung und in den Übersetzungen,
  - auf der Übersicht der Weboberfläche als drei feste Knöpfe,
  - in der Doku.

  Ein neuer Ton heißt rund sieben Stellen ändern. Fehlt er in der Home-Assistant-Liste, lehnt Home Assistant ihn ab.
- **Zustände des Sprachassistenten** („hört zu“, „denkt“, „spricht“) setzt der Dienst als einzelne Wörter im Code. Eine Liste dafür gibt es nicht. Die Home-Assistant-Erweiterung hält eine eigene Liste und verwirft jeden Zustand, der dort fehlt.

Vorschlag: Beide Listen stehen einmal im Dienst. Ein Test vergleicht sie mit der Home-Assistant-Erweiterung, wie bei den Aktionen. Die Knöpfe der Übersicht entstehen aus der Liste.

Aufwand klein. Risiko gering, weil der vorhandene Test als Vorlage dient.

Beleg: `src/leuchtfeuerd/announce.go:32`, `src/leuchtfeuerd/announce.go:37`, `custom_components/leuchtfeuer/const.py:48`, `custom_components/leuchtfeuer/services.yaml:15`, `custom_components/leuchtfeuer/strings.json:132`, `src/leuchtfeuerd/web/pages/overview.js:76`, `docs/API.md:117`, `src/leuchtfeuerd/voice.go:286`, `src/leuchtfeuerd/voice.go:364`, `custom_components/leuchtfeuer/const.py:66`, `custom_components/leuchtfeuer/sensor.py:49`.

### 4. Die Einrichtungshilfe holt Home Assistant und Kalender noch über das Briefing (Rest des alten Funds 3)
Seit #55 gibt es einen eigenen Baustein für Home Assistant und eine gemeinsame Funktion zum Kalenderladen. Die Einrichtungshilfe kommt aber weiter über das Briefing an beides: Sie benutzt dessen Netzverbindung, und das Kalenderladen ist eine Funktion des Briefings. Wer das Briefing umbaut, etwa seine Verbindung oder seinen Start, ändert unbemerkt den Verbindungstest und die Kalenderprüfung der Einrichtungshilfe mit. `ARCHITECTURE.md` nennt das als bekannte Abweichung.

Vorschlag: Netzverbindung und Kalenderladen gehören zum Dienst selbst, nicht zum Briefing, und Briefing und Einrichtungshilfe benutzen sie beide.

Aufwand klein. Risiko gering: Für Verbindungstest und Kalenderprüfung gibt es seit #55 Tests.

Beleg: `src/leuchtfeuerd/options.go:94`, `src/leuchtfeuerd/options.go:213`, `src/leuchtfeuerd/options.go:246`, `src/leuchtfeuerd/calendar.go:13`.

### 5. Der Leuchtring über Home Assistant umgeht die Prüfung seiner Einstellungen (Rest des alten Funds 5)
Jeder Bereich der Einstellungen hat seit #59 seine eigene Prüfung. Der MQTT-Befehl für den Leuchtring schreibt die Einstellungen aber direkt und wiederholt die Grenzen für Helligkeit und Farbe von Hand. Kommt für den Ring eine neue Regel hinzu, etwa eine neue Anzeige oder eine andere Grenze, gilt sie für Home Assistant nicht. `ARCHITECTURE.md` nennt das als bekannte Abweichung.

Vorschlag: Der Befehl setzt die Werte und ruft dann die Prüfung des Leuchtrings, wie die Weboberfläche.

Aufwand klein. Risiko: Für die Prüfung des Bereichs gibt es Tests, für den MQTT-Befehl des Rings keinen.

Beleg: `src/leuchtfeuerd/mqtt.go:258`, `src/leuchtfeuerd/mqtt.go:274`, `src/leuchtfeuerd/mqtt.go:277`, `src/leuchtfeuerd/viz.go:529`.

### 6. Bestandsliste: was sich noch teilen lässt und was in Ordnung ist
Die Bestandsliste ist die Liste der Stellen, die heute über den Grenzen der Strukturprüfung liegen. Sie hat 41 Einträge, 12 weniger als beim letzten Audit. Weggefallen sind unter anderem die Prüfung der Einstellungen, die Liste aller Adressen, das große Browserprogramm und das Briefing. Die Strukturprüfung meldet keinen Verstoß außerhalb der Liste.

An einer natürlichen Naht teilen lassen sich:
- **Start des Dienstes** (136 Zeilen): Das Anlegen des ersten Passworts und das Aufräumen abgelaufener Timer sind abgeschlossene Blöcke und können eigene Funktionen werden. Damit läge der Start unter 80 Zeilen.
- **Lesen eines Kalenders**: Der zweite Teil, der die einzelnen Angaben eines Termins übernimmt, kann eine eigene Funktion werden. Dafür gibt es Tests.
- **Übersicht und Systemseite der Weboberfläche**: Sie bauen mehrere Karten in einer Funktion und ließen sich je Karte teilen. Weil jede Seite schon ihre eigene Datei hat, ist der Nutzen gering.

In Ordnung, wie sie sind:
- die Feiertage: eine flache Tabelle,
- die Verteilung der Aktionen und der MQTT-Befehle: ein Zweig je Name,
- die Nachrichtenverteilung im Cast-Empfänger,
- der Leser für WAV-Dateien,
- die Prüfung des HTTPS-Formulars: eine Folge einzelner Prüfungen,
- das Demo-Programm, das nie ausgeliefert wird,
- die zwei Leseschleifen der Home-Assistant-Erweiterung,
- die 13 Testfunktionen mit langen Prüftabellen,
- die übrigen Einträge: Sie liegen knapp über der Grenze, mit Komplexität 16 bis 23. Komplexität zählt die Verzweigungen; erlaubt sind 15.

Aufwand: je Naht ein kleiner PR. Risiko gering für Start und Kalender, ohne Tests für die Seiten.

Beleg: `src/leuchtfeuerd/main.go:17`, `src/leuchtfeuerd/main.go:62`, `src/leuchtfeuerd/main.go:112`, `src/leuchtfeuerd/ical.go:151`, `src/leuchtfeuerd/web/pages/overview.js:49`, `src/leuchtfeuerd/web/pages/system.js:30`, `structure.baseline`.

## Seit dem letzten Audit
- Behoben:
  - Fund 1, Aktionen (#50): MQTT und Weboberfläche rufen die gemeinsame Stelle, und ein Test vergleicht die Namen mit Home Assistant.
  - Fund 2, verlorene Speicherfehler (#51): Alle Stellen schreiben den Fehler ins Protokoll.
  - Fund 4, eigener Lautstärkeweg des Cast-Empfängers (#52): Er ist entfernt.
  - Fund 6, DNS-Anbieter (#56): Es gibt eine Tabelle im Dienst, und die Weboberfläche bekommt sie über die Schnittstelle.
  - Fund 7, Browserprogramm (#60): Es gibt eine Datei je Seite.
  - Fund 8, Bestandsliste (#65, #66, #68): Adressliste, Briefing und Kalenderberechnung sind geteilt.
  - Fund 9, Namen der Quellen (#53): Es gibt eine Liste im Dienst mit Tests gegen Weboberfläche und Home Assistant.
  - Fund 10, Invoke im gemeinsamen Teil (#57): Verbindung und Neustart der Herstellersoftware liegen im Invoke-Teil. Übrig sind die Namen in Fund 2.
- Zum größten Teil behoben, Rest offen:
  - Fund 3, Home Assistant und Kalender (#55): Rest ist Fund 4.
  - Fund 5, Prüfung der Einstellungen (#59): Rest ist Fund 5.
- `ARCHITECTURE.md` verweist unter „Known deviations“ auf die alten Funde 3 und 5. Diese Verweise müssen im PR, der diesen Bericht ablegt, auf die neuen Funde 4 und 5 zeigen.
- Neu erfasst sind die Funde 1 bis 3. Die drei Adressen, die `ARCHITECTURE.md` schon als Abweichung nennt, sind Teil von Fund 1. Die vierte dort genannte Adresse ist das Anhalten des Briefings; sie steht ebenfalls in Fund 1.
- Die PRs #69 bis #72 ergeben keinen eigenen Fund. Sie betreffen das Holen von Quellen beim Bauen, die Bluetooth-Lautstärke beim Wiederverbinden, die Grenzen der Kalenderberechnung und shairport-sync. Sie bringen Tests mit und bleiben unter den Grenzen der Strukturprüfung.
- Vom Eigentümer abgelehnt: keine Entscheidung festgehalten.
