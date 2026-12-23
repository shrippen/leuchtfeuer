# Leuchtfeuer: Konzept für den Ausbau

Stand 22.12.2026, Grundlage: `main` nach 1.0.4 (77e4cdb), Code und Doku gelesen, nichts am Gerät getestet.

## Kurzfassung

Leuchtfeuer kann schon viel. Es fehlt weniger an Funktionen als an drei anderen Dingen:

1. **Zwei Empfänger stehen auf wackligem Grund.** Sendspin und Spotify hängen an Projekten, denen der Boden wegbricht.
2. **Der Einstieg auf dem Raspberry Pi ist zu schwer.** Pakete, Empfänger und Einstellungen sind Handarbeit auf der Kommandozeile.
3. **Mehrere Lautsprecher sind nur eine Liste.** Man kann sie verwalten, aber nicht zusammen spielen lassen.

Reihenfolge: 1.1, 1.2 und 1.3. Die Sprachsteuerung folgt danach.

## Entschieden am 22.12.2026

| Frage | Entscheidung | Folge |
|---|---|---|
| Für wen? | Besitzer eines Invoke und eines Raspberry Pi | Beide Geräte zählen gleich: Eine Stufe ist erst fertig, wenn sie auf beiden läuft oder die Ausnahme begründet ist. |
| Gruppen selbst bauen? | Ja | Auch ein Haushalt nur mit Invokes braucht eine Leitung. Der Versuch in 3.1 prüft das zuerst. |
| Empfänger mitliefern? | Nur wenn unbedingt nötig | Auf dem Pi nur librespot, weil es bei Debian fehlt. Alles andere kommt vom System. |

## Was gut ist und bleibt

- Ein gemeinsamer Kern für alle Geräte; was ein Gerät besonders macht, steht in seinem Zielgerät.
- Eine Tonkette für alle Quellen. Durchsagen, Klang und Pegel gelten dadurch überall.
- Ohne Cloud, mit signierten Paketen und automatischem Rückfall bei einem gescheiterten Update.
- Wecker mit Ersatzton, Morgen-Briefing, Raumkorrektur per Handy.

## Stufe 1 (1.1): Fundament sichern

### 1.1 Sendspin auf das verschlüsselte Protokoll bringen (dringend)

- **Problem:** Leuchtfeuer nutzt `sendspin-go` 1.8.2. Das Projekt nennt sich selbst „unmaintained“ [1]; Hinweise auf Verschlüsselung oder Kopplung stehen weder in README noch in den Release-Notizen.
- **Frist:** Music Assistant lässt alte Clients nur noch über „Allow legacy clients“ zu. Der Schalter ist an, künftige Versionen sollen ihn aber streichen [2]. Dann fällt Sendspin auf jedem Leuchtfeuer aus.
- **Vorschlag:** Empfänger austauschen. Zuerst `sendspin-cpp` prüfen (spricht laut einem Drittprojekt das neue Protokoll [3]), auch auf dem Invoke (ARMv7, alte glibc). Der Kopplungscode erscheint in der Weboberfläche.
- **Fertig, wenn:** Ein `generic`-Gerät und ein Invoke spielen mit ausgeschaltetem „Allow legacy clients“.
- **Aufwand:** mittel bis groß, je nach Invoke. **Risiko:** Music Assistant legt den Lautsprecher womöglich als neues Gerät an; Gruppen und Einstellungen dort wären neu zu setzen.

### 1.2 Spotify ehrlich machen

- **Problem:** Spotify verweigert manchen Konten den Schlüssel zum Abspielen. Laut einer im librespot-Projekt zitierten Auskunft laufen solche Geräte „for security reasons“ aus, neue Konten werden nicht mehr freigeschaltet [4]. Die Auskunft liegt nur aus zweiter Hand vor. Eine Lösung ist nicht veröffentlicht; neueste Version ist 0.8.0, die Leuchtfeuer schon nutzt.
- **Folge:** Für Betroffene bleibt der Lautsprecher stumm, ohne dass er einen Grund nennt.
- **Vorschlag:** `leuchtfeuerd` erkennt den Fehler im librespot-Protokoll und zeigt ihn an: „Spotify lässt dieses Konto hier nicht zu“, mit den Auswegen AirPlay, Bluetooth und Music Assistant. README und Landing Page nennen die Einschränkung, Spotify steht dort nicht mehr als erstes Verkaufsargument.
- **Aufwand:** klein. Das behebt den Ausfall nicht; das kann hier niemand.

### 1.3 Updates, die ankommen

- **Problem A:** Der Prüfschlüssel (`UPDATE_PUBKEY`) ist in beiden Vorlagen der Konfiguration leer. `install.sh` trägt ihn nur ein, wenn die Zeile ganz fehlt, bei Neuinstallationen also nie. Ohne ihn lehnt die Weboberfläche jedes Update ab.
- **Problem B:** Das Gerät sagt nie von selbst, dass es eine neue Version gibt (seit 1.1.0 erledigt).
- **Vorschlag:** Neue Installationen bekommen den Schlüssel aus `docs/release-key.pub`. Bestehende bieten ihn einmal zur Bestätigung an, statt ihn still zu setzen. Dazu der Update-Hinweis, wie in `shrippen.github.io/overview/VERSIONS.md` beschrieben.
- **Aufwand:** klein.

### 1.4 „Alles stoppen“ stoppt das Briefing nicht (erledigt)

Nach dem Code läuft der aktuelle Abschnitt weiter, etwa eine ganze Podcast-Folge. Erst Test, dann Fix; dabei die Grenzen für Timer und Schlummertimer an eine Stelle legen. **Aufwand:** klein.

## Stufe 2 (1.2): Leichter Einstieg

### 2.1 Anleitung berichtigen (mit diesem Konzept erledigt, bis auf die Projektübersicht)

- `docs/INSTALL.md` sagte, es gebe keine fertigen Pakete. Seit 1.0.2 gibt es sie für `amd64`, `arm64` und `armv7`.
- `sudo apt install … librespot …` scheiterte auf Debian und Raspberry Pi OS: Ein Paket `librespot` gibt es dort nicht [5]. `apt` bricht dann ganz ab, es wird also **keiner** der Empfänger installiert.
- Die Projektübersicht führt Leuchtfeuer noch als „In Entwicklung“.

### 2.2 Ein Befehl statt Bauanleitung

- Ein Installationsskript erkennt die Architektur, lädt das passende Paket, prüft die Signatur und fragt nur Name und Soundkarte ab.
- Empfänger kommen aus den Paketen des Systems. Mitgeliefert wird auf dem Pi nur librespot, weil Debian es nicht hat. Shairport Sync 4.3.7 aus Debian reicht für AirPlay 1; der Dienst wählt dort Avahi statt des eingebauten mDNS.
- Für librespot übernimmt Leuchtfeuer damit die Sicherheitsupdates, wie heute schon auf dem Invoke.
- **Aufwand:** mittel.

### 2.3 Fertiges Abbild für den Raspberry Pi

- Karte beschreiben, einstecken, per Handy einrichten. Ohne bekanntes WLAN öffnet das Gerät kurz ein eigenes, passwortgeschütztes Einrichtungsnetz.
- Erst nach 2.2, denn das Abbild ist Raspberry Pi OS plus dieses Skript. Kein eigenes Betriebssystem pflegen.
- **Aufwand:** mittel, dazu dauerhaft Pflege je Release.

### 2.4 Soundkarten-Hilfe im Assistenten

Der Einrichtungsassistent listet die Karten, spielt auf jeder einen Testton und übernimmt die gehörte. Umschalten und Kartenliste gibt es schon unter Einstellungen > Ausgabe. **Aufwand:** klein.

### 2.5 Einstieg für den Invoke

- `install.sh --prebuilt` lädt das fertige Paket bereits. Die Hürde ist das Flashen davor, und das kann den Lautsprecher zerstören.
- **Vorschlag:** ein geführter Ablauf um die vorhandenen Werkzeuge: Sicherung lesen, prüfen, erst dann flashen, danach gegen die Sicherung vergleichen. Ohne geprüfte Sicherung flasht er nicht.
- Vorher ein Durchlauf mit jemandem, der die Anleitung nicht kennt, um die echten Stolperstellen zu finden.
- **Aufwand:** mittel. **Risiko:** hoch, Test nur am echten Gerät.

## Stufe 3 (1.3): Aus Lautsprechern wird ein System

### 3.1 Gruppen: überall dasselbe hören

Heute braucht Multiroom einen eigenen Snapcast-Server oder Music Assistant. Künftig wählt man in der Oberfläche „Küche + Bad“, und ein Lautsprecher übernimmt die Leitung.

```
 Handy ──Spotify/AirPlay/Bluetooth──► Küche (Leitung)
                                        │  Musik → Snapcast-Server
                         ┌──────────────┼──────────────┐
                         ▼              ▼              ▼
                    Küche: Client   Bad: Client   Büro: Client
                    + eigene        + eigene      + eigene
                      Durchsagen      Durchsagen    Durchsagen
                      und Wecker      und Wecker    und Wecker
```

- Vorhandenes nutzen: der Snapcast-Client läuft schon auf beiden Zielgeräten, die Lautsprecher kennen einander und haben Schlüssel füreinander. Neu sind Server, Gruppenlogik und Oberfläche.
- Auch die Leitung hört über ihren Client, sonst läuft sie den anderen voraus.
- Wecker, Durchsagen und Lautstärke bleiben je Raum.
- Fällt die Leitung aus, löst sich die Gruppe auf, und jeder spielt wieder für sich.
- Ein Pi leitet bevorzugt, wenn einer da ist. Sind nur Invokes im Haus, muss einer von ihnen leiten; ob Speicher und Rechenleistung reichen, ist offen.
- Der Snapcast-Server ist nur auf dem Invoke mitzuliefern. Auf dem Pi kommt er aus Debian.
- **Grenze:** Snapcast puffert, der Ton kommt verzögert. Für Musik gut, für Filmton nicht.
- **Zuerst ein Versuch:** Invoke und Pi, eine Stunde Wiedergabe, einmal leitet der Pi, einmal der Invoke; Versatz, Aussetzer und Last messen. Schafft der Invoke es nicht, brauchen reine Invoke-Haushalte einen Pi als Leitung, und die Oberfläche sagt das. **Aufwand:** groß.

### 3.2 AirPlay 2 auf `generic`

- iPhone und Mac gruppieren Leuchtfeuer dann selbst mit HomePods und Apple TVs. Shairport Sync kann das [6].
- Nötig sind ein Shairport Sync mit AirPlay 2, der Zusatzdienst NQPTP und die Ports 319 und 320. Der Invoke bleibt bei AirPlay 1.
- Nicht im Paket, sondern als Modul zum Nachrüsten, wie heute Tidal. So bleibt das Mitliefern die Ausnahme.
- Die eigenen Gruppen gehen vor: Sie helfen beiden Geräten, AirPlay 2 nur dem Pi. **Aufwand:** mittel.

### 3.3 Durchsagen an alle

„Essen ist fertig“ an mehrere Lautsprecher, aus der Oberfläche oder Home Assistant. Braucht keine Gruppe und keinen Gleichlauf, nur die vorhandene Verbindung zwischen den Lautsprechern. **Aufwand:** klein, deshalb als Erstes in dieser Stufe.

### 3.4 Player, der sich wie einer anfühlt

- Pause, Weiter und Zurück, wo die Quelle es kann (heute nur Bluetooth). Wo nicht, fehlt die Taste.
- Titelbilder, zuerst für AirPlay (dort bisher abgeschaltet).
- Beides auch im Media-Player von Home Assistant, dazu dort die Gruppen aus 3.1.
- Die Weboberfläche lässt sich als App auf den Startbildschirm legen. Eine eigene Handy-App lohnt nicht.
- **Aufwand:** mittel, je Quelle ein eigener PR.

## Stufe 4 (später): Sprache

- **Lage:** Leuchtfeuer spricht Wyoming. Das Vorbild `wyoming-satellite` ist seit Januar 2026 archiviert, der Nachfolger nutzt das ESPHome-Protokoll [7]. Ein Ende von Wyoming in Home Assistant habe ich nicht gefunden, es eilt also nicht.
- **Sinnvoll zuerst:** Das Aktivierungswort auf dem Gerät erkennen. Heute schickt das Mikrofon im Modus „wake“ dauernd Ton an Home Assistant. Lokal erkannt verlässt erst nach dem Wort Ton das Gerät.
- **Danach:** per Sprache gestellte Timer übernehmen (Leuchtfeuer schreibt sie heute nur ins Protokoll), dann den Wechsel zum ESPHome-Protokoll prüfen.
- **Grenze:** Ohne Echounterdrückung hört das Gerät bei lauter Musik schlecht. Vor dem Ausbau am Invoke messen, ob sich der Aufwand lohnt.

## Bewusst nicht

| Idee | Warum nicht |
|---|---|
| Eigener Sprachassistent in der Cloud | Laut README kein Ziel |
| Musikbibliothek, eigene Streaming-Kataloge | Kann Music Assistant besser |
| YouTube und Spotify über Cast | Verlangt ein von Google bestätigtes Gerät |
| Tidal ausbauen | Nicht lizenziert, jederzeit sperrbar |
| Weitere aufgegebene Lautsprecher auf Vorrat | Erst wenn jemand das Gerät hat und testet |

## Reihenfolge

| Version | Inhalt | Nutzen | Aufwand |
|---|---|---|---|
| sofort | 2.1 Anleitung berichtigen | hoch | klein |
| 1.1 | Sendspin, Spotify-Hinweis, Updates, „Alles stoppen“ | hoch | mittel bis groß |
| 1.2 | Pi: Installationsskript, Soundkarten-Hilfe, Abbild. Invoke: geführtes Flashen | hoch | mittel |
| 1.3 | Durchsagen an alle, Gruppen, Player, AirPlay 2 als Modul | hoch | groß |
| später | Sprache | mittel | groß |

Dauert Sendspin am Invoke länger, erscheint 1.1 ohne diesen Teil. Die übrigen drei Punkte sollen nicht warten.

## Was ich nicht geprüft habe

- Ob Sendspin und Spotify auf deinen Geräten gerade spielen. Das wäre der erste Schritt vor 1.1.
- Ob `sendspin-cpp` auf dem Invoke läuft. Der Pi müsste es ebenfalls mitgeliefert bekommen, falls kein Paket existiert; heute lädt man den Sendspin-Empfänger dort von Hand.
- Ob ein Invoke eine Gruppe leiten kann.
- Aufwände sind Schätzungen aus Code und Doku.

## Quellen

1. [sendspin-go](https://github.com/Sendspin/sendspin-go)
2. [Music Assistant: Sendspin](https://www.music-assistant.io/player-support/sendspin/) (aus dem Suchauszug, Seite nicht ganz gelesen)
3. [universal_proxy, PR 222](https://github.com/bbangert/universal_proxy/pull/222) (ebenso)
4. [librespot, Issue 1649](https://github.com/librespot-org/librespot/issues/1649), [go-librespot, Issue 279](https://github.com/devgianlu/go-librespot/issues/279)
5. Abfrage des Debian-Archivs (`madison`) am 22.12.2026: `librespot` ohne Treffer, `shairport-sync` stable 4.3.7-1. Raspberry Pi OS (trixie, 32 und 64 Bit) hat `librespot` ebenfalls nicht.
6. [Shairport Sync: AirPlay 2](https://github.com/mikebrady/shairport-sync/blob/master/AIRPLAY2.md)
7. [wyoming-satellite](https://github.com/rhasspy/wyoming-satellite), [linux-voice-assistant](https://github.com/OHF-Voice/linux-voice-assistant)
