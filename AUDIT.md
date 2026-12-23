# Code-Audit Leuchtfeuer, 23.12.2026, Stand 2793c3f

## Urteil
Das Repo ist wartbar und steht etwas besser da als beim letzten Audit. Von den sechs alten Funden sind vier behoben, zwei zum größten Teil. Die Liste der Stellen über den Grenzen der Strukturprüfung ist trotz vieler neuer Funktionen von 41 auf 37 Einträge geschrumpft, und die längste ausgelieferte Funktion hat 97 statt 136 Zeilen. Offen ist vor allem Doppeltes: Mehrere Aufgaben, etwa sicheres Speichern oder die Suche im Netz, sind an mehreren Stellen einzeln gebaut. Auch die jüngsten Änderungen an Wecker und Flash-Schutz halten gleiches Wissen an mehreren Stellen fest (Funde 9 und 10).

## Kennzahlen
| | letztes Audit | jetzt |
|---|---|---|
| Quelldateien | 238 | 321 |
| Einträge in der Bestandsliste | 41 | 37 |
| größte Datei (Zeilen) | 647 (Wecker und Timer) | 650 (Kalender) |
| längste Funktion (Zeilen) | 210 (Demo-Programm, wird nie ausgeliefert); im ausgelieferten Code 136 (Start des Dienstes) | 207 (Demo-Programm, wird nie ausgeliefert); im ausgelieferten Code 97 (Nachrichtenverteilung im Cast-Empfänger) |

Die Strukturprüfung meldet keinen Verstoß außerhalb der Bestandsliste. Shell-Skripte misst sie nur nach Dateilänge, nicht nach Länge der Funktionen. Der Bericht beruht auf dem Lesen des Codes. Die vorhandenen Tests wurden dafür nicht ausgeführt; nur das Verhalten in Fund 2 und beim Schlummertimer in Fund 4 wurde mit kurzen Versuchen nachgestellt. Die Skripte zum Bauen der Programme wurden nicht im Einzelnen geprüft.

## Funde
Die Funde 1 bis 8 sind nach Nutzen je Aufwand geordnet. Die Funde 9 und 10 kamen zuletzt dazu und stehen deshalb am Ende, nicht weil sie weniger wichtig sind.

### 1. Home Assistant zeigt jeden Lautsprecher als „Harman Kardon Invoke“
**Behoben am 23.12.2026** (bedcd6c), mit Test.

Die Erweiterung für Home Assistant trägt Hersteller und Modell fest ein. Sie läuft aber auch mit einem Raspberry Pi oder einem anderen Linux-Rechner, und dort ist die Angabe falsch. Der Dienst kennt die richtigen Werte: Über MQTT, den zweiten Weg zu Home Assistant, meldet er sie schon. Das Modell steht auch im Status, den die Erweiterung abruft. Jedes weitere Gerät macht den Widerspruch größer.

Vorschlag: Der Dienst liefert im Status auch den Hersteller, und die Erweiterung übernimmt beide Angaben von dort. Für ältere Versionen des Dienstes bleibt ein neutraler Ersatzwert.

Aufwand: klein. Risiko: gering; einen Test für diese Angaben gibt es nicht, er gehört in den PR.

Beleg: `custom_components/leuchtfeuer/const.py:6`, `custom_components/leuchtfeuer/entity.py:31`, `src/leuchtfeuerd/mqtt.go:416`, `src/leuchtfeuerd/web.go:109`, `src/leuchtfeuerd/target_generic.go:19`.

### 2. Durchsage und Sprachassistent überschreiben sich gegenseitig das Leiserstellen der Musik
**Behoben am 23.12.2026** (a55defe), mit Test.

Wie weit die Musik abgesenkt ist, steht in einem einzigen Wert. Durchsage und Sprachassistent setzen ihn beide und stellen ihn am Ende beide auf null. Endet eine Durchsage, während jemand mit dem Sprachassistenten spricht, wird die Musik deshalb mitten im Gespräch wieder laut. Umgekehrt gilt dasselbe. Jede weitere Funktion, die Musik absenkt, vergrößert das Problem.

Vorschlag: Der Teil, der die Lautstärken der Quellen mischt, merkt sich je Auftraggeber eine Absenkung und wendet die stärkste an.

Aufwand: klein. Risiko: gering; das Absenken selbst hat Tests, der gleichzeitige Fall nicht. Ein Test dafür gehört in den PR. Weil sich das Verhalten ändert, ist das eine Fehlerbehebung und kein reiner Umbau.

Beleg: `src/leuchtfeuerd/mixer.go:78`, `src/leuchtfeuerd/mixer.go:152`, `src/leuchtfeuerd/announce.go:185`, `src/leuchtfeuerd/announce.go:209`, `src/leuchtfeuerd/voice.go:371`, `src/leuchtfeuerd/voice.go:383`.

### 3. Die eingebauten Töne stehen im Dienst an vier Stellen
Behoben: #108

Eine Liste nennt die Namen der Töne, zwei weitere Stellen ordnen denselben Namen dieselben Noten zu, und eine vierte Liste nennt die Töne für Durchsagen. Dazu kommen zwei Listen mit Beschriftungen in der Weboberfläche. Ein neuer Ton muss überall nachgetragen werden. Fehlt er in der Weboberfläche bei den Klängen, bricht der Aufbau dieser Einstellungsseite ab, weil es keinen Ersatztext gibt.

Vorschlag: Der Dienst führt eine Tabelle mit Name, Noten und der Angabe „für Durchsagen“, aus der die anderen Stellen lesen. Die Weboberfläche zeigt für unbekannte Töne den Namen, wie sie es bei den Durchsagen schon tut.

Aufwand: klein. Risiko: gering; das Ersetzen von Tönen hat Tests, die Seite der Weboberfläche nicht.

Beleg: `src/leuchtfeuerd/sounds.go:36`, `src/leuchtfeuerd/sounds.go:45`, `src/leuchtfeuerd/sounds.go:560`, `src/leuchtfeuerd/announce.go:59`, `src/leuchtfeuerd/web/pages/overview.js:8`, `src/leuchtfeuerd/web/pages/settings.js:252`, `src/leuchtfeuerd/web/pages/settings.js:265`.

### 4. Der Schlummertimer hält nicht alles an, und vier Adressen der Weboberfläche fügen eigene Schritte hinzu (Rest des alten Funds 1)
Behoben: #114

**Schlummertimer behoben am 23.12.2026** (c168d1f, 10201de), mit Tests: Er beendet ein Briefing; ein klingelnder Wecker klingelt in voller Lautstärke weiter. Die vier Adressen folgten mit #114.

Der Stopp-Knopf der Weboberfläche ist inzwischen in Ordnung: Seine Adresse ruft nur noch eine Funktion des Wecker-Teils auf. Was „alles anhalten“ bedeutet, steht aber weiter zweimal da, mit verschiedenem Ergebnis:
- Die Aktion „alles anhalten“ beendet Briefing, Wecker, Timer und Radio.
- Der Schlummertimer hat eine eigene Fassung, die Briefing und Wecker auslässt. Im Versuch wurde ein laufendes Briefing 30 Sekunden lang leiser und spielte dann in alter Lautstärke weiter. Ein klingelnder Wecker verhielt sich genauso.

Kommt eine weitere Tonquelle dazu, müssen beide Stellen geprüft werden.

Laut `ARCHITECTURE.md` soll eine Adresse der Weboberfläche nur übersetzen und keine eigenen Schritte hinzufügen. Vier tun es noch:
- Das Vorhören eines Klangs legt selbst eine Zwischendatei an und übergeht einen Schreibfehler.
- Das Zurückspielen einer Sicherung startet selbst alle Dienste neu, obwohl die Beschreibung der zuständigen Funktion sagt, sie tue das.
- Das Umschalten einer Dienstgruppe meldet die Änderung selbst.
- Die ältere Adresse für die Bluetooth-Steuerung prüft und verschickt ihre Befehle selbst, obwohl es für die Player-Tasten eine gemeinsame Funktion gibt. Im Repo ruft sie niemand mehr auf; in der Doku der Schnittstelle steht sie noch.

Vorschlag: Die Schritte der vier Adressen wandern in Funktionen des jeweiligen Themas.

Aufwand: klein bis mittel. Risiko: gering.

Beleg: `src/leuchtfeuerd/app.go:323`, `src/leuchtfeuerd/sources.go:314`, `src/leuchtfeuerd/sched.go:514`, `src/leuchtfeuerd/ring.go:131`, `src/leuchtfeuerd/web.go:302`, `src/leuchtfeuerd/sounds_api.go:59`, `src/leuchtfeuerd/backup_api.go:24`, `src/leuchtfeuerd/backup.go:94`, `src/leuchtfeuerd/web.go:440`, `src/leuchtfeuerd/web.go:490`, `src/leuchtfeuerd/control.go:84`, `docs/API.md:132`.

### 5. Sicheres Speichern ist 13-mal einzeln gebaut
Behoben: #113

Damit eine Datei beim Speichern nie halb geschrieben zurückbleibt, schreibt der Dienst erst eine Zwischendatei und benennt sie dann um. Dafür gibt es eine gemeinsame Funktion, die aber nur Tonausgabe, Soundkarten und Netzwerk-Ports nutzen. An 13 weiteren Stellen steht derselbe Ablauf noch einmal, mit verschiedenen Endungen. Zwei davon, die Anmeldungen und die Lautstärke auf allgemeinen Linux-Geräten, verschweigen einen Fehler. Eine Verbesserung am Speichern muss man heute überall einzeln einbauen.

Vorschlag: Die gemeinsame Funktion bekommt die Zugriffsrechte als Angabe, alle Stellen nutzen sie, und Fehler kommen ins Protokoll. Wichtig ist, dass Dateien mit Geheimnissen weiter nur für den Administrator lesbar sind.

Aufwand: mittel. Risiko: gering, wenn ein Test die Zugriffsrechte prüft.

Beleg: gemeinsame Funktion `src/leuchtfeuerd/output.go:388`; eigene Fassungen `src/leuchtfeuerd/auth.go:165`, `src/leuchtfeuerd/target_generic.go:75`, `src/leuchtfeuerd/backup.go:149`, `src/leuchtfeuerd/cfg.go:97`, `src/leuchtfeuerd/cfg.go:126`, `src/leuchtfeuerd/notice.go:70`, `src/leuchtfeuerd/secrets.go:56`, `src/leuchtfeuerd/sounds.go:347`, `src/leuchtfeuerd/sounds.go:452`, `src/leuchtfeuerd/sounds.go:533`, `src/leuchtfeuerd/sshkeys.go:99`, `src/leuchtfeuerd/store.go:200`, `src/leuchtfeuerd/tokens.go:57`.

### 6. Vier Abfragen von Gerät und Netz sind mehrfach gebaut
Behoben: #110

- **Kennung des Lautsprechers:** MQTT und die Verbindung zu anderen Lautsprechern leiten sie getrennt, aber gleich aus der WLAN-Adresse ab. Ohne WLAN heißen dadurch alle Geräte gleich. Die Gruppenfunktion umgeht das bereits mit einer eigenen Kennung.
- **Suche im Netz:** Die Suche nach anderen Lautsprechern und die nach Home Assistant, MQTT-Server und Sendspin-Server haben fast denselben Ablauf.
- **Soundkarten:** Die Liste der Ausgaben und die der Mikrofone lesen dieselben Systemdateien mit verschiedenen Mustern.
- **Bluetooth-Geräte:** Das Bluetooth-Programm hat eine Funktion, die die Geräteliste abfragt. An drei weiteren Stellen steht dieselbe Abfrage noch einmal.

Eine Korrektur, etwa für Geräte mit Netzwerkkabel, muss man heute an jeder dieser Stellen einzeln machen.

Vorschlag: Je Abfrage eine gemeinsame Funktion. Bei der Kennung muss der Wert für Geräte mit WLAN gleich bleiben, sonst legt Home Assistant sie über MQTT neu an.

Aufwand: mittel, je Punkt ein kleiner PR. Risiko: gering bis mittel; für andere Lautsprecher, Mikrofonliste und Ausgaben gibt es Tests, für die Suche im echten Netz nicht.

Beleg: Kennung `src/leuchtfeuerd/mqtt.go:35`, `src/leuchtfeuerd/peers.go:74`, `src/leuchtfeuerd/group.go:94`; Suche `src/leuchtfeuerd/peers.go:353`, `src/leuchtfeuerd/options.go:132`; Soundkarten `src/leuchtfeuerd/soundcard.go:36`, `src/leuchtfeuerd/soundcard.go:57`, `src/leuchtfeuerd/options.go:39`; Bluetooth `src/btagent/sink.go:111` (Funktion), `src/btagent/main.go:112`, `src/btagent/pairing.go:47`, `src/btagent/media.go:42`.

### 7. Drei große Dateien enthalten mehrere Themen
Behoben: #115

- **Wecker und Timer** hat 633 Zeilen. Weckzeiten, Verschieben, Klingeln und Ausblenden haben inzwischen eigene Dateien. Schlummertimer und Küchentimer stehen aber noch zwischen dem Wecker und der Prüfung seiner Einstellungen, und das Klingeln des Küchentimers liegt in einer anderen Datei als der Rest des Timers.
- **Quellen** (528 Zeilen) enthält neben der Regel, welche Quelle spielen darf, auch die Übersetzung der Meldungen von Spotify und AirPlay und die Erkennung laufender Programme.
- **Der Rahmen der Weboberfläche** (598 Zeilen) enthält noch die Adressen für Radio, Wecker, Timer, Lautstärke, WLAN und Bluetooth. Laut `ARCHITECTURE.md` gehören sie in je eine Datei pro Thema, wie es bei anderen Themen schon ist.

Wer eines dieser Themen ändert, muss die anderen mitlesen.

Vorschlag: Schlummertimer und Küchentimer, die Meldungen von Spotify und AirPlay und die Adressen je Thema in eigene Dateien verschieben, ohne den Inhalt zu ändern.

Aufwand: mittel, je Datei ein PR. Risiko: gering, weil nur verschoben wird; für Wecker, Quellen und Adressen gibt es Tests.

Beleg: `src/leuchtfeuerd/sched.go:476`, `src/leuchtfeuerd/sched.go:529`, `src/leuchtfeuerd/sched.go:604`, `src/leuchtfeuerd/ring.go:77`, `src/leuchtfeuerd/sources.go:352`, `src/leuchtfeuerd/sources.go:391`, `src/leuchtfeuerd/sources.go:426`, `src/leuchtfeuerd/web.go:257`.

### 8. Bestandsliste: was sich noch teilen lässt und was in Ordnung ist
Behoben: #117

Die Bestandsliste nennt die Stellen, die heute über den Grenzen der Strukturprüfung liegen. Sie hat 37 Einträge.

An einer natürlichen Naht teilen lassen sich:
- **Abgleich der Lautstärken je Quelle:** Die Lautstärke der Durchsagen und das Ein- und Ausblenden der Quellen sind getrennte Schritte. Am besten geschieht das zusammen mit Fund 2.
- **Übersicht der Weboberfläche:** Eine Funktion baut Wiedergabe, Zeiten, Bluetooth und Dienste. Je Karte eine Funktion wäre leichter zu ändern.
- **Systemseite der Weboberfläche:** Auch sie lässt sich je Karte teilen; der Nutzen ist geringer, weil sie sich seltener ändert.

In Ordnung, wie sie sind: die Tabelle der Feiertage, die Verteilung von Aktionen und MQTT-Befehlen, die Nachrichtenverteilung im Cast-Empfänger, der Leser für WAV-Dateien, die Prüfung des HTTPS-Formulars, das Demo-Programm, die Leseschleifen der Home-Assistant-Erweiterung und die Testfunktionen. Die übrigen Einträge lohnen keinen eigenen PR.

Aufwand: je Naht klein. Risiko: gering beim Abgleich der Lautstärken, der Tests hat; bei den Seiten der Weboberfläche ist eine Sichtprüfung nötig.

Beleg: `structure.baseline`, `src/leuchtfeuerd/mixer.go:221`, `src/leuchtfeuerd/web/pages/overview.js:89`, `src/leuchtfeuerd/web/pages/system.js:30`.

### 9. Wie der Speicher des Invoke aufgeteilt ist, steht in den Flash-Werkzeugen mehrfach
Das Flashen beschreibt den fest eingebauten Speicher des Lautsprechers, der in benannte Bereiche geteilt ist. Dieses Wissen steht an mehreren Stellen, die von Hand gleich gehalten werden:
- Die vollständige Aufteilung steht wortgleich in zwei Skripten: im Start der Sicherung und im Start der Prüfung nach dem Flashen.
- Drei Programme lesen den Aufbau des Abbilds jeweils mit eigenem Code. Zwei davon wissen getrennt, dass ein Startbereich acht Kopien enthält.
- Welche Bereiche zum Starten nötig sind, steht im Flash-Skript als Liste und in der Prüfung danach als Gegenliste. Von der Gegenliste hängt ab, ob der Nutzer nach einem Fehler den Stecker ziehen darf.

Wer eine Stelle ändert und eine andere vergisst, bekommt im schlimmsten Fall einen falschen Rat, während der Lautsprecher noch zu retten wäre. Heute stimmen die Stellen überein.

Vorschlag: Eine gemeinsame Datei für die Flash-Werkzeuge enthält Aufteilung, nötige Startbereiche und das Lesen des Abbilds; alle Werkzeuge benutzen sie.

Aufwand: mittel. Risiko: mittel, weil ein Fehler hier einen Lautsprecher kosten kann. Es gibt Tests, darunter einen vollständigen Durchlauf mit nachgebildetem Speicher. Dieser läuft aber nur auf einem Rechner, auf dem das Original-Abbild liegt; sonst wird er übersprungen. Er muss vor und nach dem Umbau dort laufen. Nicht kurz vor einem Release umbauen.

Beleg: Aufteilung `tools/usb-ramboot.sh:28`, `tools/uboot-send.sh:49`; Lesen des Abbilds `tools/flash-image.py:37`, `tools/check83.py:23`, `scripts/verify-after-flash.sh:63`; acht Kopien `tools/flash-image.py:26`, `scripts/verify-after-flash.sh:71`; Startbereiche `flash.sh:30`, `scripts/verify-after-flash.sh:44`; weitere Namenslisten `flash.sh:31`, `scripts/verify-backup.py:16`, `scripts/verify-after-flash.sh:49`; Test `tests/flash_e2e.sh:11`.

### 10. Beim klingelnden Wecker stehen dieselben Regeln an mehreren Stellen
Behoben: #109

Der Wecker hat zuletzt viel dazugelernt: Er klingelt nach einem Wechsel der Ausgabe weiter, blendet aus und stellt die Lautstärke zurück. Dabei sind Regeln doppelt entstanden:
- **Ton beenden:** Stoppen und Schlummern führen dieselben Schritte einzeln aus: Briefing beenden, Ton anhalten, Lautstärke zurückstellen, Leuchtring aus.
- **Wer den Weckton ablösen darf:** Timer und Briefing unterbrechen ihn nur, ein Radio ersetzt ihn endgültig. Diese Regel steht einmal für Wecker mit Sender und einmal für Wecker mit Signalton. Der Stopp-Knopf entscheidet nach denselben Angaben noch einmal selbst.
- **Zustand:** Ob der Wecker klingelt, schlummert, ausblendet oder mit Ersatzton läuft, ergibt sich aus mehreren einzelnen Merkern, die drei Dateien setzen.

Was das kostet, zeigen die letzten Änderungen: Auf die Korrektur, dass ein Wecker hörbar bleibt, folgten vier weitere Korrekturen am selben Ablauf. Jede neue Weckquelle und jede neue Art zu stoppen muss alle Stellen kennen.

Vorschlag: Eine Funktion beendet den Ton für Stoppen und Schlummern, und eine Funktion beantwortet, ob der Weckton noch gebraucht wird, unterbrochen oder ersetzt ist.

Aufwand: mittel. Risiko: gering bis mittel; für Klingeln, Schlummern und Ausblenden gibt es viele Tests, der Ablauf ist aber zeitabhängig.

Beleg: Ton beenden `src/leuchtfeuerd/sched.go:307`, `src/leuchtfeuerd/sched.go:349`; Ablösen `src/leuchtfeuerd/sched.go:219`, `src/leuchtfeuerd/ring.go:47`, `src/leuchtfeuerd/ring.go:137`; Zustand `src/leuchtfeuerd/sched.go:14`, `src/leuchtfeuerd/sched.go:341`, `src/leuchtfeuerd/ring.go:73`, `src/leuchtfeuerd/fade.go:21`; Korrekturen 2a7e534, f24d90f, 4f1acf7, 35518f2, 5bba933.

## Sicherheit
Geprüft am 23.12.2026, Stand 5f90035 (Zweig `ha-ausbau`, Entwicklung 1.2), abgeglichen mit `release-1.1.0`: alle Eingänge aus dem Netz, Anmeldung und Rechte, Eingaben, Anfragen über Dritte, Geheimnisse, Auslieferung und bekannte Lücken der Go-Bibliotheken. Am Code geprüft, nicht an einem laufenden Lautsprecher.

## Seit dem letzten Audit
- Behoben:
  - Fund 2, Namen nach der Technik des Invoke (370ee99, 566753c): Die alten Namen bleiben bis Version 2.0 als veraltet erhalten.
  - Fund 3, Töne für Durchsagen und Zustände des Sprachassistenten (e37575c): Beide haben jetzt je eine Liste im Dienst. Dass die Töne insgesamt noch mehrfach stehen, ist der neue Fund 3.
  - Fund 4, Einrichtungshilfe über das Briefing (75658a0).
  - Fund 5, Leuchtring über Home Assistant ohne Prüfung (2b3bc27): Der Weg nutzt jetzt die gemeinsame Prüfung und hat einen Test.
- Zum größten Teil behoben, Rest offen:
  - Fund 1, Grenzen und Schritte in den Eingangswegen (7fd23ae, f24d90f): Die Grenzen liegen jetzt beim zuständigen Teil, das Briefing beendet seinen Ton selbst, und der Stopp-Knopf ruft nur noch eine Funktion auf. Der Rest ist Fund 4.
  - Fund 6, Bestandsliste (01a80cc): Start des Dienstes und Kalender sind geteilt. Übersicht und Systemseite stehen in Fund 8.
- Neu erfasst sind die Funde 1, 2, 3, 5, 6, 7, 9 und 10.
- Vom Eigentümer vor 1.1.0 ausgewählt und behoben: die Funde 1 und 2 und aus Fund 4 der Schlummertimer. Danach für 1.2 ausgewählt: alle übrigen; bei den behobenen steht der PR am Fund.
- Vom Eigentümer abgelehnt: keiner.
