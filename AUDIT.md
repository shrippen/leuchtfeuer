# Code-Audit Leuchtfeuer, 06.12.2026, Stand d139e55

## Urteil
Das Repo ist im Großen wartbar, und gegenüber dem letzten Audit hat sich am Code fast nichts verändert. Seitdem gab es fünf gemergte PRs. Nur einer davon ändert Programmcode, die Bluetooth-Lautstärke, und er bringt Tests mit. Keiner der acht Funde vom 14.11. ist behoben. Neu ist `ARCHITECTURE.md` im Wurzelverzeichnis: Sie legt fest, wie das Repo gebaut sein soll, und führt die Abweichungen auf. Deshalb lässt sich jetzt gegen einen festen Soll-Aufbau prüfen. Zwei dieser Abweichungen standen bisher nicht im Audit, sie sind jetzt die Funde 9 und 10. Teuer bleiben die beiden Sammelstellen der Weboberfläche und die Listen, die an mehreren Stellen von Hand gleich gehalten werden.

## Kennzahlen
| | letztes Audit | jetzt |
|---|---|---|
| Quelldateien | 197 | 198 |
| Einträge in der Bestandsliste | 53 | 53 |
| größte Datei (Zeilen) | 1756 (Browserprogramm der Weboberfläche) | 1756 (Browserprogramm der Weboberfläche) |
| längste Funktion (Zeilen) | 561 (Liste aller Adressen der Weboberfläche) | 561 (Liste aller Adressen der Weboberfläche) |

## Funde
Die Nummern 1 bis 8 sind dieselben wie im letzten Audit, weil `ARCHITECTURE.md` auf sie verweist. Nach Nutzen je Aufwand stehen 2, 9 und 1 vorn.

### 1. Die Liste der Aktionen für Tasten steht neunmal von Hand im Repo, und MQTT ruft vier dieser Aktionen an der gemeinsamen Stelle vorbei auf
Eine Aktion ist etwa „Wecker schlummern“ oder „Lieblingssender 3“. Wer eine neue Aktion einführt, ändert:
- den Dienst an zwei Stellen: was die Aktion tut und die Liste der erlaubten Namen,
- die Beschriftungen der Weboberfläche,
- die Home-Assistant-Erweiterung an fünf Stellen: Liste, Dienstbeschreibung und drei Übersetzungsdateien,
- die Doku.

Kein Test merkt, wenn eine Stelle fehlt. Fehlt der Name in der Home-Assistant-Liste, lehnt Home Assistant die Aktion mit einer Fehlermeldung ab.

Dazu kommt MQTT, der Nachrichtenweg zu Home Assistant. Er führt Wecker stoppen, Schlummern, Timer beenden und Gong selbst aus, statt die gemeinsame Stelle zu rufen. Beim Gong verwirft er den Fehler, den die gemeinsame Stelle zurückgibt. Eine Prüfung, die an der gemeinsamen Stelle hinzukommt, gilt für diese vier Befehle nicht.

Neu belegt: Auch das Kopplungsfenster für Bluetooth öffnen drei Wege je für sich. Die gemeinsame Stelle, die Weboberfläche und MQTT schicken die Nachricht an den Bluetooth-Dienst jeweils selbst. Ändert sich diese Nachricht, sind drei Stellen anzupassen.

Vorschlag: Ein Test vergleicht die Namensliste des Dienstes mit der Liste der Home-Assistant-Erweiterung. MQTT und die Weboberfläche rufen für diese Befehle die gemeinsame Stelle.

Aufwand klein. Risiko: Für die gemeinsame Stelle und die MQTT-Befehle gibt es keinen Test, er käme zuerst.

Beleg: `src/leuchtfeuerd/app.go:284`, `src/leuchtfeuerd/app.go:357`, `src/leuchtfeuerd/web/app.js:661`, `custom_components/leuchtfeuer/const.py:23`, `custom_components/leuchtfeuer/services.yaml:37`, `custom_components/leuchtfeuer/strings.json:140`, `custom_components/leuchtfeuer/translations/en.json:161`, `custom_components/leuchtfeuer/translations/de.json:161`, `docs/API.md:136`, `src/leuchtfeuerd/mqtt.go:165`, `src/leuchtfeuerd/mqtt.go:171`, `src/leuchtfeuerd/app.go:326`, `src/leuchtfeuerd/web.go:629`, `src/leuchtfeuerd/mqtt.go:160`.

### 2. Scheitert das Speichern der Einstellungen, merkt es an sieben Stellen niemand
Das Speichern schreibt die Einstellungsdatei und meldet einen Fehler zurück, etwa wenn der Speicher voll ist. Auf dem Invoke sind es nur 123 MB. Diese Stellen werten die Rückmeldung nicht aus:
- neuer Timer,
- abgebrochener Timer,
- abgelaufener Timer,
- „Wecker einmal aussetzen“ zurücksetzen,
- Leuchtring über Home Assistant,
- zwei Stellen beim Start.

Im Speicher gilt die Änderung, nach einem Neustart ist sie weg, und kein Protokoll nennt den Grund. Die Weboberfläche dagegen meldet denselben Fehler. Wer später nach verlorenen Weckern sucht, findet keine Spur.

Vorschlag: An diesen Stellen den Fehler wie überall sonst ins Protokoll schreiben.

Aufwand klein. Risiko gering, der Wecker hat Tests.

Beleg: `src/leuchtfeuerd/store.go:177`, `src/leuchtfeuerd/sched.go:104`, `src/leuchtfeuerd/sched.go:566`, `src/leuchtfeuerd/sched.go:572`, `src/leuchtfeuerd/sched.go:600`, `src/leuchtfeuerd/mqtt.go:264`, `src/leuchtfeuerd/main.go:59`, `src/leuchtfeuerd/main.go:112`.

### 3. Der Zugang zu Home Assistant und der Kalenderabruf stecken im Briefing; andere Teile greifen hinein oder bauen sie nach
Wie man Home Assistant anfragt (Adresse, Schlüssel, Antwort prüfen), steht im Morgenbriefing. Die Einrichtungshilfe benutzt dessen innere Teile. Für den Verbindungstest baut sie eine eigene Anfrage nach.

Die Kalenderprüfung vor dem Speichern wiederholt den Kalenderabruf des Briefings fast Zeile für Zeile, samt Umwandlung von „webcal://“-Adressen. Ändert sich, wie Home Assistant angesprochen wird (anderer Pfad, Zeitlimit, Zertifikat) oder wie ein Kalender geladen wird, muss man das an zwei Stellen finden. Wer das Briefing umbaut, bricht unbemerkt die Einrichtungshilfe.

Vorschlag: ein kleiner eigener Baustein für Home Assistant und eine gemeinsame Funktion „Kalender laden“, die beide Seiten benutzen.

Aufwand klein. Risiko mittel: Das Briefing hat Tests, Verbindungstest und Kalenderprüfung haben keine.

Beleg: `src/leuchtfeuerd/briefing.go:534`, `src/leuchtfeuerd/briefing.go:557`, `src/leuchtfeuerd/options.go:95`, `src/leuchtfeuerd/options.go:219`, `src/leuchtfeuerd/options.go:232`, `src/leuchtfeuerd/briefing.go:426`, `src/leuchtfeuerd/options.go:254`.

### 4. Der Cast-Empfänger hat noch einen eigenen Lautstärkeweg, der nur auf dem Invoke passt
Laut Architektur sprechen die eigenen Programme nur über den lokalen Bus mit dem Dienst und laufen deshalb auf jedem Gerät unverändert. Der lokale Bus ist eine interne Verbindung auf dem Gerät.

Ist der Bus nicht verbunden, stellt der Cast-Empfänger die Lautstärke aber selbst am Regler „system“ der ersten Soundkarte. Diesen Regler gibt es nur auf dem Invoke. Außerdem führt er dafür einen zweiten, eigenen Stummzustand. Die Verbindung heißt im Code noch nach der Herstellersoftware des Invoke, obwohl sie längst der Bus ist.

Der Bluetooth-Dienst zeigt seit dem letzten PR, wie es geht: Ohne Bus meldet er einen Fehler und stellt nichts selbst. Wer die Lautstärke ändert, muss beim Cast-Empfänger dagegen diesen Sonderweg kennen. Auf anderen Geräten tut er nichts.

Vorschlag: den Rückweg entfernen und die Verbindung nach dem Bus benennen. Das ändert das Verhalten bei ausgefallenem Dienst, deshalb entscheidet der Eigentümer.

Aufwand klein. Risiko: Für die Lautstärke gibt es keinen Test, nur für das Cast-Protokoll (die Sprache, in der Cast-Geräte miteinander reden).

Beleg: `src/castrecv/main.go:46`, `src/castrecv/main.go:104`, `src/castrecv/main.go:119`, `src/castrecv/main.go:123`, `src/castrecv/link.go:17`, `src/btagent/volume.go:48`, `docs/ARCHITECTURE.md:25`.

### 5. Die Regeln für gültige Einstellungen stehen in der Weboberfläche statt bei den Einstellungen, in einer Funktion von 320 Zeilen
Was eine Einstellung erlaubt, prüft eine einzige Funktion des Webservers für alle 18 Bereiche, etwa Sender, Wecker, Ton, Briefing und MQTT. Ihre Komplexität beträgt 114. Komplexität zählt die Verzweigungen; erlaubt sind 15.

Andere Wege, die Einstellungen ändern, kennen diese Regeln nicht und wiederholen sie. Die Helligkeit des Leuchtrings (5 bis 100) steht viermal im Code. Die Hilfsfunktion, die einen Wert in Grenzen hält, gibt es zweimal mit gleichem Inhalt. Die Prüfung „Adresse beginnt mit http:// oder https://“ steht neunmal, jedes Mal leicht anders geschrieben.

Wer eine Einstellung hinzufügt, ändert die große Funktion. Wer eine Grenze ändert, muss alle Kopien finden.

Vorschlag: Jeder Bereich bekommt seine Prüfung neben seiner Beschreibung im Einstellungsteil, und der Webserver ruft sie nur noch auf. Dazu je eine gemeinsame Funktion für die Adressprüfung und für die Grenzen.

Aufwand mittel. Risiko hoch: Für diese Prüfungen gibt es keinen Test, nur einen für die Zugriffsrechte. Tests je Bereich kämen zuerst.

Beleg: `src/leuchtfeuerd/web.go:183`, `src/leuchtfeuerd/web.go:284`, `src/leuchtfeuerd/mqtt.go:280`, `src/leuchtfeuerd/viz.go:368`, `src/leuchtfeuerd/viz.go:386`, `src/leuchtfeuerd/viz.go:446`, `src/leuchtfeuerd/audio.go:16`, `src/leuchtfeuerd/web.go:193`, `src/leuchtfeuerd/web.go:221`, `src/leuchtfeuerd/web.go:335`, `src/leuchtfeuerd/web.go:356`, `src/leuchtfeuerd/app.go:178`, `src/leuchtfeuerd/announce.go:42`, `src/leuchtfeuerd/briefing.go:429`, `src/leuchtfeuerd/options.go:257`, `src/leuchtfeuerd/radiosearch.go:124`, `src/leuchtfeuerd/access_test.go:65`.

### 6. Was ein DNS-Anbieter für HTTPS braucht, steht an drei Stellen
Für ein Zertifikat von Let's Encrypt meldet sich der Lautsprecher beim DNS-Anbieter des Nutzers an, etwa bei Cloudflare, netcup oder Porkbun. Dieses Wissen ist verteilt:
- Welche Zugangsdaten ein Anbieter braucht und welche Pflicht sind, prüft der Dienst einmal beim Speichern und ein zweites Mal beim Verbinden, jeweils mit eigenen Fehlermeldungen.
- Die Weboberfläche weiß es ein drittes Mal: Sie legt selbst fest, welche Felder sie je Anbieter zeigt.

Ein neuer Anbieter heißt also vier Stellen ändern. Vergisst man eine, fordert die Oberfläche ein Feld nicht an, das der Dienst dann vermisst.

Vorschlag: eine Tabelle je Anbieter mit Name und benötigten Feldern im Dienst. Die Weboberfläche bekommt sie mit den übrigen Einstellungen, so wie sie die Anbieterliste heute schon bekommt.

Aufwand mittel. Risiko gering: Für beide Prüfungen gibt es Tests.

Beleg: `src/leuchtfeuerd/https.go:40`, `src/leuchtfeuerd/https.go:71`, `src/leuchtfeuerd/https.go:320`, `src/leuchtfeuerd/web/app.js:1339`, `src/leuchtfeuerd/web/app.js:1351`, `src/leuchtfeuerd/web/app.js:1396`, `src/leuchtfeuerd/https_test.go:20`, `src/leuchtfeuerd/https_test.go:167`.

### 7. Das Browserprogramm der Weboberfläche ist eine Datei für alle elf Seiten
Alle Seiten der Weboberfläche stehen in einer Datei von 1756 Zeilen, darunter Übersicht, Radio, Wecker, Einstellungen und System. Diese Datei hat sich in der Geschichte am häufigsten geändert. Acht Einträge der Bestandsliste kommen aus ihr: die Datei selbst und sieben Funktionen.

Die laufende Aktualisierung aller Seiten steckt in einer Funktion mit einer Kette „wenn Seite X, dann …“. Ihre Komplexität ist 44, sie ist zehn Ebenen tief verschachtelt. Wer an einer Seite arbeitet, muss die ganze Datei durchsuchen und die zentrale Kette mit ändern.

Die Seiten sind schon in einem Verzeichnis eingetragen. Das ist die natürliche Naht.

Vorschlag: eine Datei je Seite. Jede Seite trägt im Verzeichnis neben Aufbau und Bedienung auch ihre laufende Aktualisierung ein.

Aufwand groß, mehrere PRs. Risiko hoch: Für die Seiten gibt es keine Tests, nur für die Raumeinmessung. Vor dem Umbau Bildschirmfotos der Seiten als Vergleich aufnehmen.

Beleg: `src/leuchtfeuerd/web/app.js:1566`, `src/leuchtfeuerd/web/app.js:1591`.

### 8. Bestandsliste: was sich an einer natürlichen Naht teilen lässt und was in Ordnung ist
Die Bestandsliste ist die Liste der Stellen, die heute über den Grenzen der Strukturprüfung liegen. Sie hat unverändert 53 Einträge. Die Strukturprüfung meldet keinen Verstoß außerhalb der Liste.

An einer natürlichen Naht teilen lassen sich diese:
- Die Liste aller Adressen der Weboberfläche (561 Zeilen) zerfällt in die Bereiche, die sie schon mit Kommentaren abgrenzt: Klänge, Raum einmessen, andere Lautsprecher, Zugang, Update.
- Die Prüfung der Einstellungen teilt sich je Bereich, siehe Fund 5.
- Das Browserprogramm teilt sich je Seite, siehe Fund 7.
- Das Briefing (908 Zeilen) teilt sich in „Quellen abrufen“ (Wetter, Warnungen, Pollen, Kalender, Podcast) und „Abspielen“.
- Die Berechnung wiederkehrender Kalendertermine (177 Zeilen) ließe sich je Wiederholungsart teilen; sie hat Tests.

In Ordnung, wie sie sind:
- die Feiertage: eine flache Tabelle,
- die Nachrichtenverteilung im Cast-Empfänger: ein Zweig je Protokollbereich,
- die Verteilung der Aktionen und der MQTT-Befehle: ein Zweig je Name,
- der Leser für WAV-Dateien,
- das Demo-Programm, das nie ausgeliefert wird,
- die zwei Leseschleifen der Home-Assistant-Erweiterung,
- die 13 Testfunktionen: lange Prüftabellen.

Aufwand: je Naht ein PR. Risiko wie bei den Funden 5 und 7.

Beleg: `src/leuchtfeuerd/web.go:504`, `src/leuchtfeuerd/web.go:652`, `src/leuchtfeuerd/briefing.go:229`, `src/leuchtfeuerd/briefing.go:692`, `src/leuchtfeuerd/ical.go:229`, `src/leuchtfeuerd/holidays.go:28`, `src/castrecv/main.go:197`, `src/leuchtfeuerd/app.go:283`, `src/leuchtfeuerd/mqtt.go:140`.

### 9. Die Namen der Quellen stehen an fünf Stellen, und sie sind schon auseinandergelaufen
Eine Quelle ist alles, was spielen kann: Spotify, AirPlay, Bluetooth, Radio, aber auch Wecker, Durchsage, Briefing und Raumeinmessung. Ihre Namen stehen
- im Dienst einmal als Liste der Empfänger,
- im Dienst zweimal mit den Zusätzen „Wecker“ und „Durchsage“ angehängt: für die Liste „was spielt gerade“ und für die Messwerte,
- in der Weboberfläche zweimal als Beschriftung (kurz und lang),
- in der Home-Assistant-Erweiterung als eigene Liste,
- in der Doku.

Ein Test, der die Listen vergleicht, fehlt. Die Folge ist schon zu sehen: Doku und Home-Assistant-Erweiterung nennen auch „Briefing“ und „Raumeinmessung“. Der Dienst meldet beide als spielend, nimmt sie aber nicht in die Liste „was spielt gerade“ auf, weil sie dort nicht angehängt sind. Während das Briefing läuft, nennt die Schnittstelle es als vorrangige Quelle, die Liste der spielenden Quellen zeigt es aber nicht.

Wer eine Quelle hinzufügt, muss alle Stellen kennen.

Vorschlag: eine vollständige Liste aller Quellen im Dienst, die alle Stellen dort benutzen. Die Weboberfläche bekommt sie über die Schnittstelle, wie die Empfängerliste schon heute. Ein Test hält die Home-Assistant-Liste gleich.

Aufwand klein. Risiko gering: Für die Quellen gibt es Tests.

Beleg: `src/leuchtfeuerd/mixer.go:28`, `src/leuchtfeuerd/sources.go:88`, `src/leuchtfeuerd/metrics.go:121`, `src/leuchtfeuerd/sources.go:103`, `src/leuchtfeuerd/briefing.go:753`, `src/leuchtfeuerd/measure.go:43`, `src/leuchtfeuerd/web.go:177`, `src/leuchtfeuerd/web/app.js:241`, `src/leuchtfeuerd/web/app.js:911`, `custom_components/leuchtfeuer/const.py:51`, `docs/API.md:48`, `src/leuchtfeuerd/sources_test.go:136`.

### 10. Der gemeinsame Teil kennt den Invoke noch an drei Stellen
Laut Architektur weiß nur der Teil je Zielgerät, welches Gerät es ist. Drei Stellen im gemeinsamen Teil wissen es trotzdem:
- Der Zustand des Dienstes enthält die Verbindung zur Herstellersoftware des Invoke. Dazu kommt eine eigene Datei mit Hilfsnamen dafür, die nur der Invoke-Teil benutzt.
- Das Update erlaubt die Konfigurationsdatei dieser Herstellersoftware als Paketinhalt.
- Das Update-Skript startet die Herstellersoftware neu, wenn sich diese Datei geändert hat.

Wer ein weiteres Gerät mit eigener Herstellersoftware hinzufügt, muss diese Sonderfälle im gemeinsamen Teil finden und erweitern, statt nur den Teil des Geräts zu schreiben.

Vorschlag: Verbindung und Hilfsnamen in den Invoke-Teil des Dienstes verlegen. Den Neustart der Herstellersoftware als Funktion des Zielgeräts im Startskript anbieten.

Aufwand klein. Risiko: Für das Update-Skript gibt es einen Test, für die Verbindung zur Herstellersoftware keinen.

Beleg: `src/leuchtfeuerd/app.go:44`, `src/leuchtfeuerd/wampx.go:1`, `src/leuchtfeuerd/target_invoke.go:59`, `src/leuchtfeuerd/update.go:100`, `device/leuchtfeuer/apply-update.sh:20`, `device/leuchtfeuer/apply-update.sh:36`, `tests/apply_update_test.sh`.

## Seit dem letzten Audit
- Behoben: keiner der Funde 1 bis 8. Die geänderten Dateien seit f968d4e betreffen nur den Bluetooth-Dienst und Regel- und Doku-Dateien.
- Neu ist `ARCHITECTURE.md` im Wurzelverzeichnis. Der Hinweis im letzten Urteil, dass sie fehlt, ist damit erledigt. Sie nennt die Funde 1 bis 8 als bekannte Abweichungen.
- Die Abweichungen aus `ARCHITECTURE.md`, die bisher nicht im Audit standen, sind jetzt erfasst: Kopplung über Bluetooth in Fund 1, Namen der Quellen als Fund 9, Invoke im gemeinsamen Teil als Fund 10.
- Die neue Bluetooth-Lautstärke ergibt keinen Fund. Sie stellt die Lautstärke nur über den Bus, hat Tests und bleibt unter den Grenzen der Strukturprüfung.
- Vom Eigentümer abgelehnt: keine Entscheidung festgehalten.
