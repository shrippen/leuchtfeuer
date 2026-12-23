# Leuchtfeuer auf dem Harman Kardon Invoke

Der **Harman Kardon Invoke** (der Cortana-Lautsprecher, den Harman aufgegeben hat) ist ein Zielgerät von Leuchtfeuer, und
das, für das es zuerst entstanden ist. Diese Anleitung enthält alles, was nur den Invoke betrifft: den Zugang zur Hardware,
den Installer und was auf diesem Lautsprecher anders ist. Leuchtfeuer selbst (Empfänger, Weboberfläche, Wecker, Home
Assistant) beschreibt die [README](README.de.md); andere Geräte richtet die [allgemeine Anleitung](INSTALL.de.md) ein.
[English](INVOKE.md)

## Was Leuchtfeuer auf dem Invoke macht

Nach der Installation erscheint der Lautsprecher als **„HK Invoke“** (in der Weboberfläche änderbar) und spielt alles über
den eigenen DSP und Verstärker. Zusätzlich zu dem, was jedes Leuchtfeuer kann, nutzt das Zielgerät Invoke die Hardware des
Lautsprechers:

- das **Drehrad** regelt alle Quellen und bleibt über Bluetooth in beide Richtungen mit der Handy-Lautstärke synchron;
- der **Bluetooth-Knopf** öffnet ein Kopplungsfenster für 2 Minuten (der Leuchtring reagiert); sonst ist der Lautsprecher
  unsichtbar, und er koppelt ohne Abfrage;
- der **Mikrofon-Knopf** und die anderen Tasten lassen sich mit Aktionen belegen (Reiter Tasten);
- der **Leuchtring** dient als Musik-Visualizer, Lampe, Lichtwecker und Timer-Anzeige und erscheint in Home Assistant als
  Licht;
- die eigenen **Start-, Fehler- und Kopplungstöne** des Lautsprechers lassen sich in der Weboberfläche ersetzen;
- seine **Mikrofone** speisen den optionalen Sprach-Satelliten für Home Assistant (`leuchtfeuer_mic`).

Außerdem wird der Lautsprecher abgesichert: SSH nur mit Schlüssel (eigenes dropbear), die offene Root-Shell auf Port 5555
(adb) ist zu, eine Firewall lässt nur die nötigen Ports herein, und die Harman-Clouddienste (Cortana, OTA-Updates,
Absturzberichte, das tote Harman-Spotify) sowie der Bluetooth-Stack des Herstellers (ersetzt durch BlueZ) sind
abgeschaltet. **Kein Ziel:** Cortana wiederherzustellen.

**Funktionsweise (kurz).** Der Invoke läuft mit Linux 3.8 (Yocto + Android-Teile) auf einem Marvell BG2CD. Die
beschreibbare Partition `/data` übersteht Neustarts, deshalb wird nach dem ersten Flashen nichts mehr am
schreibgeschützten Systemabbild geändert:

1. Ein **gerootetes Stock-Abbild** („StockRoot“ aus [coggy9/HKHacking](https://github.com/coggy9/HKHacking)) liefert den
   ersten Zugang. Es wird mit dem Hersteller-Werkzeug über den Service-USB-Port geflasht, **ohne die gerätespezifische
   Partition `factory_setting` zu löschen** (Teile 1-3 unten).
2. `dnsmasq` (läuft beim Start als root) dient über ein paar Zeilen in `/data/dnsmasq.conf` als **Autostart-Haken** und
   startet `/data/leuchtfeuer/hook.sh`, den Überwacher: SSH und Firewall einrichten, Harman-Dienste kürzen, die Dienste am
   Laufen halten.
3. Alle Programme werden mit Docker und Go für das Gerät gebaut (glibc 2.23 / musl, ARMv7; `build.sh`).

Einzelheiten: [ARCHITECTURE.md](ARCHITECTURE.md) (englisch); Forschungsnotizen: [RESEARCH-NOTES.md](RESEARCH-NOTES.md).

## Risiken

- **Du kannst den Lautsprecher unbrauchbar machen.** Flashen des NAND über USB geschieht auf eigene Gefahr. Mach zuerst
  die Sicherung aus Teil 1 und bewahre sie an zwei Orten auf: Die Partition `factory_setting` (Zertifikate, MAC,
  Kalibrierung) gibt es nur im Lautsprecher und in dieser Sicherung. Niemals `l2nand 83` ohne `-m`.
- Dieses Projekt **enthält keine Harman- oder Marvell-Firmware**; `scripts/fetch.sh` lädt sie aus den öffentlichen
  Releases von coggy9/HKHacking. Die NAND-Sicherung nicht weitergeben (enthält die Geräteschlüssel).
- **Tidal Connect** (als Modul auch für andere ARM-Geräte, siehe [INSTALL.de.md](INSTALL.de.md)) nutzt das proprietäre
  `tidal_connect_application` von iFi audio mit iFis Gerätezertifikat (aus
  [TonyTromp/tidal-connect-docker](https://github.com/TonyTromp/tidal-connect-docker)). Das ist für diesen Lautsprecher nicht lizenziert, Tidal kann es jederzeit sperren. Es ist freiwillig: `./build.sh --no-tidal` und
  `./install.sh --no-tidal` lassen es weg, Release-Pakete enthalten es nie.

### Alte Systemsoftware des Geräts (wichtig)

Leuchtfeuer bringt seine eigene Software aktuell mit, **das Betriebssystem des Invoke lässt sich aber nicht
erneuern**. Harmans Stand von 2018 bleibt und enthält Programme, die seit Jahren keine Sicherheitsfixes mehr
bekommen und trotzdem am WLAN hängen:

| Teil | Stand auf dem Gerät | bekannt verwundbar |
|---|---|---|
| Kernel | 3.8.13 (2013) | zahlreiche, nicht nachrüstbar |
| glibc | 2.23 | – (Grundlage für alles andere) |
| wpa_supplicant | 2.5 (2015) | u. a. KRACK (CVE-2017-13077 ff.) |
| dnsmasq | 2.75 (2015) | u. a. CVE-2017-14491 ff., DNSpooq |
| OpenSSL (System) | 1.0.2h (2016) | EOL seit 2019 |
| GnuTLS / libcurl / libxml2 | 3.4.9 / 7.47.1 / 2.9.4 | alle EOL |
| GStreamer | 1.8.3 | EOL |
| BusyBox / dhcpcd | 1.24.1 / 5.5.6 | EOL |

Leuchtfeuer nutzt diese Teile so wenig wie möglich und bringt für alles Eigene aktuelle Bibliotheken mit
(eigene curl mit mbedTLS, eigenes mbedTLS für AirPlay, aktueller
CA-Bestand). Was bleibt, mildert die Einrichtung ab: Die Firewall endet auf `DROP` und lässt nur die
nötigen Ports herein, adbd ist aus, IPv6 ist aus, SSH nimmt nur Schlüssel, und die Update-Server des
Herstellers sind über `/etc/hosts` gesperrt.

**Daraus folgt für den Betrieb:** Stell den Lautsprecher nur in ein Netz, dem du traust. Gib ihn nicht aus
dem Internet frei (keine Portweiterleitung, kein DMZ), und hänge ihn möglichst in ein Gäste- oder IoT-Netz.
Auf Zielgeräten wie dem Raspberry Pi stellt sich das nicht: dort kommen diese Teile aus der Distribution
und werden mit ihr aktualisiert.

## Installation

Der vollständige Weg vom Werkszustand eines Invoke bis zu einem laufenden Leuchtfeuer. Die Hardware-Teile (1-3) wurden
einmal an einem Gerät durchgeführt; der Software-Teil (4) ist mit `build.sh` und `install.sh` automatisiert.

> **Teststand.** Der Update-Weg von `install.sh` (SSH, Übertragung per Prüfsummenvergleich, Neustart,
> `verify-install.sh`) wurde gegen das fertige Gerät ausgeführt und hat den Zustand exakt reproduziert. Der Weg der
> **Erstinstallation über adb** (Teil 4, „frisches StockRoot-Gerät“) ist umgesetzt und durchgesehen, wurde aber **noch nicht
> an einem fabrikfrischen Gerät ausgeführt**; das gilt auch für `wifi-setup.sh` und `uninstall.sh` (die Formularfelder der
> WLAN-Einrichtung stammen aus der Hersteller-Bibliothek). Probleme bitte als Issue melden. **Alles einmal lesen, bevor
> es losgeht.**

> ⚠️ Teile 1-3 schreiben in den NAND-Flash des Lautsprechers. Ein Fehler kann ihn unbrauchbar machen. Teil 1
> (Sicherung) ist Pflicht. Den U-Boot-Befehl `l2nand 83` **niemals ohne `-m`** ausführen: Er löscht den ganzen Flash
> inklusive `factory_setting` (Zertifikate, MAC, Kalibrierung des Geräts), die in keinem Firmware-Abbild steht.

## 0. Vorbereitung (PC)

Linux-PC. Nötig: `adb`, `docker`, `go` (≥ 1.22), `curl`, `git`, `unzip`, `python3`, `socat`, `telnet`.

```sh
git clone <dieses Repo> leuchtfeuer && cd leuchtfeuer
./scripts/fetch.sh                      # lädt Hersteller-Flashwerkzeug, das geroottete Abbild „StockRoot“ und das OTA aus den
                                        # Releases von github.com/coggy9/HKHacking nach firmware/ (nicht im Git)
sudo cp tools/99-invoke-marvell.rules /etc/udev/rules.d/ && sudo udevadm control --reload && sudo udevadm trigger
```

Von Hand: `Harman.Kardon.INVOKE.Flashing.zip` (Release *HarmanFlash*), `83_IMAGE` (Release *StockRoot*) und
`Harman.Kardon.INVOKE.Driver.OTA2.zip` (Release *FinalOTA*) nach `firmware/` legen, dann
`unzip firmware/Harman.Kardon.INVOKE.Flashing.zip -d firmware/extracted/flashing`. Das StockRoot-Abbild muss die
SHA-256 `f59d0a56f5d3d4cc90b146e2433ec32da36239e6c4373813d57fe92e19326cc7` haben.

### Flashing-Modus (für Teil 1 und 2)

Im Normalbetrieb meldet sich der Invoke nicht am USB. So kommt man ins Marvell-Boot-ROM (USB-ID `1286:8174`):

1. Strom abziehen, den **Service-USB-Port** mit dem PC verbinden.
2. Das **Reset-Loch** (Büroklammer) gedrückt halten, Strom anstecken, weiter halten.
3. Innerhalb von 5 s **genau 4× die Mic-aus-Taste** drücken. Der Leuchtring wird gelb.
4. Reset loslassen, sobald Konsole/U-Boot in der Skriptausgabe erscheint.

Das kann mehrere Anläufe brauchen (das Boot-ROM setzt sich manchmal 2-3× zurück, bevor die Kette durchläuft).

## Geführt: Teil 1 und 2 in einem Zug

```sh
./flash.sh
```

Es liest den Flash, prüft die Sicherung, kopiert sie an einen zweiten Ort, fragt nach, flasht und vergleicht das Ergebnis
mit der Sicherung. Ohne vollständige Sicherung genau dieses Lautsprechers schreibt es nichts. Geschrieben
wird nur, was anders ist als in der Sicherung: Startblöcke, die schon stimmen, werden nie gelöscht; stimmen sie nicht, sagt es das
und fragt. `app` (Einstellungen, WLAN, ein installiertes Leuchtfeuer) wird immer neu geschrieben: Ein Lautsprecher, auf dem
Leuchtfeuer schon läuft, muss nicht geflasht werden, `./install.sh` aktualisiert ihn. Mit einer früheren Sicherung:
`./flash.sh --backup backup/<zeit>`. Weiter mit Teil 3. Teil 1 und 2 sind dasselbe von Hand.

> `flash.sh` ruft die Werkzeuge unten auf, die einmal an einem Gerät benutzt wurden. Der geführte Ablauf selbst ist nur mit
> Attrappen getestet, **noch nicht an einem Lautsprecher**. Ob am eigenen Gerät alles bis zum Schreiben klappt, zeigt ein Lauf,
> bei dem man auf die letzte Frage etwas anderes als `flashen` eingibt: Bis dahin ist nichts geschrieben.
>
> Was endgültig schiefgehen kann: ein Stromausfall in den Sekunden, in denen `block0`, die Bootloader oder `tz_en` gelöscht sind. Dass
> der Flashing-Modus dann noch geht, hat niemand gezeigt. Ein Ausfall beim Schreiben von allem anderen ist mit einem neuen Lauf
> von `flash.sh` behoben.

## 1. NAND sichern (Pflicht)

```sh
tools/usb-ramboot.sh backup         # starten, dann den Flashing-Modus auslösen; bootet Kernel + Ramdisk nur im RAM,
                                    # alle Partitionen read-only, nichts eingehängt, NAND unberührt
scripts/nand-backup.sh              # (zweites Terminal) liest jede Partition zweimal per adb, vergleicht Prüfsummen,
                                    # danach den ganzen Chip roh inkl. OOB -> backup/<zeit>/
python3 scripts/verify-backup.py backup/<zeit>
```

`backup/<zeit>/` **sicher und an zwei Orten** aufbewahren. Es enthält die Geräteschlüssel (`factory_setting`) und
eventuelle WLAN-Zugangsdaten in `app`; nie veröffentlichen. Eine beschädigte `factory_setting` lässt sich nur aus
dieser Sicherung wiederherstellen.

## 2. Gerootetes Abbild flashen

```sh
tools/usb-flash.sh                  # starten; dann Flashing-Modus auslösen. Lädt U-Boot in den RAM, Konsole in recon/
tools/uboot-send.sh "help l2nand"   # muss zu -m "without erase all NAND content" antworten
tools/uboot-send.sh "l2nand -m 83"  # flasht firmware/83_IMAGE (StockRoot 11.1842). -m = nur die beschriebenen Blöcke
                                    # löschen. (uboot-send.sh verweigert l2nand ohne -m und liest den
                                    # Befehl vor dem Ausführen aus dem Bootloader zurück)
```

Von Hand wird das ganze Abbild geschrieben, auch die Startblöcke; `flash.sh` lässt weg, was schon stimmt.

Im Log auf `Congratulations! u2nand succeed!` warten. Empfohlene Prüfung, dass `factory_setting`, die B-Partitionen
und die Bad-Block-Tabelle noch mit der Sicherung übereinstimmen:

```sh
tools/uboot-send.sh ramdisk         # bootet wieder die read-only-Ramdisk, ohne Neustart dazwischen
scripts/verify-after-flash.sh backup/<zeit>
```

Lautsprecher aus- und einstecken. StockRoot ist die Hersteller-Version 11.1842 plus Root-Login, adbd an (Port 5555,
ohne Anmeldung) und gesperrte OTA-Server in `/etc/hosts`.

## 3. Lautsprecher ins WLAN bringen

Nach dem Flashen öffnet der Lautsprecher einen unverschlüsselten Zugangspunkt `HK Invoke_XXXXXX` (Adresse
192.168.43.1). PC damit verbinden, dann:

```sh
scripts/wifi-setup.sh "<deine SSID>" "<deine WLAN-Passphrase>"    # WPA2-PSK, 2,4 GHz
```

Die Antwort `continue` heißt: Er verbindet sich mit deinem Netz. PC wieder ins Heimnetz, die IP des Lautsprechers im
Router nachsehen. Prüfen: `adb connect <ip>:5555 && adb shell id` muss `uid=0(root)` ausgeben.

> Der Lautsprecher reagiert empfindlich auf die WLAN-Qualität. Am Rand der Reichweite zeigen Pings Verlust und hohe
> Laufzeiten; näher stellen oder an einen guten Access Point binden (`wpa_cli` / Router). Alles Folgende läuft über das
> WLAN; eine schlechte Verbindung macht `install.sh` langsam, aber es setzt fort (nur geänderte Dateien werden übertragen).

## 4. Installieren (baut die Software bei Bedarf)

```sh
./install.sh
```

Der Installer ist **interaktiv**: Er erklärt jeden Schritt und fragt, was er braucht. Er
1. prüft deinen Rechner (`ssh`, `tar`, `adb`),
2. fragt nach der IP-Adresse des Lautsprechers (steht im Router) und prüft, dass sie antwortet,
3. lässt dich einen SSH-Schlüssel wählen (oder erzeugen); der **öffentliche** Schlüssel kommt auf den Lautsprecher, der
   private bleibt bei dir,
4. stellt fest, ob es eine Erstinstallation (über adb) oder ein Update (über SSH) ist,
5. fragt die Einstellungen ab: Name des Lautsprechers, Adresse deines Music Assistant für Sendspin, DHCP-Hostname,
6. fragt, ob **Tidal Connect** installiert werden soll (Standard: nein, weil für diesen Lautsprecher nicht lizenziert),
7. baut die Programme, falls sie fehlen (`./build.sh`: Docker + Go, beim ersten Mal 20-60 Minuten, Ergebnis in `build/`;
   dazu die beiden LADSPA-Plugins der Tonkette: Visualizer-Abgriff und Klang), oder lädt mit `--prebuilt` stattdessen das
   Release-Paket,
8. zeigt eine Zusammenfassung und fragt, bevor etwas geändert wird,
9. bei einem **frischen StockRoot-Gerät**: verbindet sich per adb (Port 5555), prüft Root, Firmware und freien Platz,
   richtet das eigene dropbear mit gerätespezifischem Host-Schlüssel und deinem Schlüssel ein, hängt den Autostart-Haken
   an `/data/dnsmasq.conf` (Original als `dnsmasq.conf.orig` gesichert), wartet auf SSH (und prüft dabei den selbst
   erzeugten Host-Schlüssel),
10. kopiert alle Dateien per SSH (nur geänderte), schließt adb, bietet einen Neustart an und führt zuletzt
    `scripts/verify-install.sh` aus.

Die Meldungen sind je nach `$LANG` englisch oder deutsch (erzwingen mit `LEUCHTFEUER_LANG=en|de`). Optionen überspringen
Fragen: `--ip`, `--key`, `--config`, `--tidal`/`--no-tidal`, `--no-reboot`, `--dry-run`. **Nicht interaktiv** (Skripte):
`./install.sh --non-interactive --ip <ip> --key <pub> [--config DATEI] [--no-tidal]`. Späteres erneutes Ausführen
aktualisiert den Lautsprecher; nur geänderte Dateien werden übertragen, und deine Einstellungen auf dem Lautsprecher
bleiben, außer du wählst neue. Separat bauen: `./build.sh [--no-tidal] [--force]`.

**Ohne Bauen:** `./install.sh --prebuilt [TAG]` nimmt das Release-Paket von GitHub (neuestes Release oder der angegebene Tag),
statt zu bauen: kein Docker, wenige Minuten. Es wird gegen seine `.sha256` geprüft und, wenn `docs/release-key.pub` den
Release-Schlüssel enthält und Go installiert ist, gegen seine Signatur. Tidal Connect ist nicht enthalten (proprietär, nicht
unseres zum Weitergeben); wer es will, baut selbst.

Nach dem Neustart kommen die Dienste binnen etwa 90 s hoch.

## 5. Benutzen

| Quelle | Wie |
|---|---|
| Bluetooth | am Lautsprecher den **Bluetooth-Knopf kurz drücken** (der Leuchtring reagiert; erneutes Drücken schließt das Fenster), dann „HK Invoke“ innerhalb von 2 Minuten am Handy koppeln (ohne PIN). Es bleibt gekoppelt und verbindet sich selbst wieder, auch wenn der Lautsprecher nicht sichtbar ist. Mit `BLUETOOTH_PAIRING="always"` bleibt er dauerhaft sichtbar |
| Spotify | „HK Invoke“ erscheint in der Geräteliste der Spotify-App (gleiches WLAN; Premium) |
| UPnP/DLNA | „HK Invoke“ in der UPnP-App als Renderer wählen; https://-Streams gehen (aktueller CA-Bestand) |
| Music Assistant | Der Player erscheint über Sendspin (falls nicht, `SENDSPIN_SERVER` setzen) und, wenn der Cast-Anbieter ihn findet, als Chromecast; sonst im Google-Cast-Anbieter unter „known hosts“ per IP eintragen, wenn mDNS nicht zwischen WLAN und LAN durchkommt |
| AirPlay | „HK Invoke“ erscheint im AirPlay-Menü von iPhone, iPad und Mac (AirPlay 1, nur Audio) |
| Weboberfläche | `http://<ip-des-lautsprechers>/` (Port 80): Anmeldeseite, Passwort von `install.sh` gesetzt (oder bei der Erstinstallation ein zufälliges, das am Ende einmal angezeigt wird). Der Lautsprecher speichert nur einen gesalzenen PBKDF2-Hash. Änderbar in den Einstellungen oder später mit `scripts/set-web-password.sh` |
| Tidal | „HK Invoke“ erscheint in der Tidal-Connect-Liste der Tidal-App |
| Snapcast | anfangs aus. Einstellungen > Dienste > Snapcast an, und den Server unter Netzwerk > Namen & Erkennung eintragen (oder `SNAPCAST_SERVER="host"` in `/data/leuchtfeuer/config`); der Lautsprecher meldet sich dann als Client bei deinem snapserver an (Multiroom, synchron mit den anderen Räumen). Der Server sollte 48000:16:2 senden (FLAC oder PCM); in snapweb für diesen Client etwa 100 ms Latenz einstellen |

Das Drehrad regelt alle Quellen; der Lautstärkeregler in Spotify, AirPlay, Cast und Bluetooth bewegt dieselbe Lautstärke
(UPnP behält zusätzlich seine eigene Software-Lautstärke). Logs liegen unter `/data/leuchtfeuer/log/` auf dem Lautsprecher
(`ssh root@<ip> 'tail -f /data/leuchtfeuer/log/*.log'`).

### Weboberfläche, Wecker, Home Assistant

- **Gruppen:** Mehrere Leuchtfeuer spielen gleichzeitig dieselbe Musik (**Lautsprecher** > **Gruppe**). Wie es geht:
  [INSTALL.de.md](INSTALL.de.md#gruppen-dieselbe-musik-in-mehreren-räumen); auf dem Invoke muss dafür nichts installiert werden.
- **Wecker/Timer:** zuerst die Zeitzone einstellen (Reiter Wecker & Timer). Ein Wecker kann über N Sekunden auf eine Ziellautstärke
  ansteigen, Signaltöne oder einen Webradio-Sender spielen, schlummern und sich nach einer Grenze selbst stoppen. Timer
  nutzen die Timer-Animation des Leuchtrings. Die Mikrofon-Taste ist standardmäßig auf *smart* gelegt (Wecker schlummern /
  Timer beenden / Stumm); der Reiter Tasten protokolliert Name und Wert jeder gemeldeten Taste, damit du sie belegen kannst.
- **WLAN-Wächter:** Reiter Netzwerk. Er pingt alle 20 s den Router; nach zwei schlechten Messungen in Folge (Standard: 20 % Verlust
  oder 150 ms) sucht er andere Access Points deines Netzes, wechselt zum besten, der nicht als schlecht markiert ist, und prüft
  erneut. „Access Points suchen“ listet sie auf und erlaubt den Wechsel von Hand; *Probelauf* protokolliert nur.
- **Home Assistant:** Reiter Home Assistant: MQTT-Broker eintragen. Der Lautsprecher meldet sich per MQTT-Erkennung selbst an
  (Gerät mit Lautstärke, Stumm, Webradio, Kopplung, Timern, Wecker-Tasten, Sensoren, Tasten-Ereignissen).
- **Leuchtring:** kann als Visualizer der Musik aller Empfänger folgen (Einstellungen > Leuchtring: Spektrum, Pegel oder
  Puls, Farbe, Helligkeit, Start-LED; anfangs aus) oder als Lampe in jeder Farbe leuchten. Ein laufender Timer zeigt seine
  Restzeit als Füllstand. Drehrad, Stumm, Wecker, Timer und Tasten zeigen weiter ihre eigenen Animationen. In Home Assistant
  ist der Ring ein Licht mit Farbe, Helligkeit und Effekten.
- **Wecker, mehr:** *Lichtwecker* (der Ring wird N Minuten vor der Weckzeit von tiefrot bis warmweiß heller), *nicht an
  Feiertagen* (Bundesland unter Wecker & Timer wählen), *einmal* (nur an einem Datum, danach schaltet sich der Wecker aus), *nächstes Mal aussetzen* (einmalig), *einmal verschieben* (auf der Übersicht), *beim Stoppen ausblenden*, und
  jede Stream- oder Datei-Adresse als Ton (z. B. eine Datei auf dem Musikserver).
- **Schlummertimer:** Übersicht, 15-90 Minuten oder eine eigene Zeit bis 600: die Musik wird über 30 s leiser und alle Quellen halten an, auch ein Briefing. Ein klingelnder Wecker oder Timer klingelt in voller Lautstärke weiter.
- **Läuft gerade:** Titel und Interpret von Spotify, AirPlay, Bluetooth, Cast, Sendspin und Webradio; UPnP, Tidal und
  Snapcast erscheinen als spielend, solange sie den Lautsprecher nutzen. AirPlay und Spotify zeigen das Titelbild.
  Tasten gibt es nur, wo sie wirken: Bluetooth (Pause/Weiter, Zurück, Nächster), Webradio (Pause stoppt, Weiter spielt
  den letzten Sender, Zurück/Nächster gehen durch die gespeicherten) und Cast (Pause/Weiter). Spotify, AirPlay, UPnP,
  Sendspin, Tidal und Snapcast werden am abspielenden Gerät bedient.
- **Quellen und Lautstärke** (Einstellungen): Beginnt eine zweite Quelle, spielt die neueste, die anderen pausieren
  (Bluetooth und Cast halten wirklich an, das Webradio stoppt, die übrigen sind stumm, bis sie wieder beginnen, und kommen
  5 s nach dem Ende der neuesten zurück). *Alle spielen zusammen* stellt das alte Verhalten her. Höchste Lautstärke gesamt und
  je Quelle, Startlautstärke je Quelle (z. B. Bluetooth beginnt immer mit 25 %).
- **Klang** (Einstellungen): Bass und Höhen (±12 dB), *Loudness* (mehr Bass und Höhen, je leiser er spielt) und
  *Leise und laut angleichen* (Kompressor). Gilt für alle Quellen, wirkt sofort.
- **Ruhezeit** (Einstellungen > Klang): Zwischen zwei Uhrzeiten bleibt die Lautstärke unter einer Grenze, Durchsagen sind
  leiser und der Leuchtring dunkler. Wecker behalten ihre Lautstärke, der Lichtwecker seine Helligkeit. Die Animationen der
  Originalsoftware (Drehrad, Tasten) werden nicht dunkler.
- **Durchsagen:** Home Assistant schickt eine Audio-Adresse (Sprachausgabe, Türklingel) oder `chime` / `bell` / `beep` an die
  Text-Entität *Durchsage*; die Musik wird solange leiser (Einstellungen > Quellen: um wie viel dB). Die Übersicht hat
  Probe-Knöpfe, eine Taste lässt sich auf den Gong legen.
- **Dienste** (Einstellungen): Spotify, UPnP, Cast, AirPlay, Sendspin, Bluetooth, Tidal und Snapcast ein- oder ausschalten.
  Ein ausgeschalteter Dienst startet nicht, seine Ports bleiben zu. Ein Dienst, der immer wieder abstürzt, wird mit
  wachsenden Pausen (30 s ... 30 Min.) neu gestartet und als fehlerhaft angezeigt.
- **Sichern und wiederherstellen** (Einstellungen): eine Datei mit Einstellungen, Kopplungen, Spotify-Anmeldung und
  SSH-Schlüsseln (enthält Geheimnisse); zurückgespielt ist alles wieder da, z. B. nach einem Zurücksetzen, außer den
  Zugangsdaten für Let's Encrypt (verschlüsselt mit einem Geräteschlüssel, der auf dem Lautsprecher bleibt; nach einem
  Zurücksetzen oder auf einem anderen Gerät neu eintragen). Das
  *Diagnosepaket* (Status, Einstellungen ohne Geheimnisse, Protokolle) ist für Fehlerberichte.
- **HTTPS:** System > HTTPS (oder `WEB_TLS` in `/data/leuchtfeuer/config`) schaltet die Weboberfläche auf HTTPS; HTTP leitet
  dann um. *Eigenes Zertifikat* (`WEB_TLS="on"`) gilt sofort, der Browser warnt einmal. *Let's Encrypt* (`WEB_TLS="acme"`)
  holt über die DNS-Challenge ein vertrauenswürdiges Zertifikat für einen Namen in der eigenen Domain (Cloudflare, Hetzner
  Console, deSEC, netcup, Gandi, Porkbun, Namecheap oder ACME-DNS): Der Lautsprecher muss dafür nicht aus dem Internet erreichbar sein, der Name muss aber im
  eigenen Netz auf ihn zeigen (Router, Pi-hole, eigener DNS). Bis das Zertifikat da ist, und beim Aufruf über die
  IP-Adresse, gilt das eigene Zertifikat; erneuert wird es etwa 30 Tage vor Ablauf von selbst. Die Zugangsdaten des
  DNS-Anbieters stehen verschlüsselt in der config (AES-256-GCM mit einem Geräteschlüssel `secret.key`, der nicht in die
  Sicherung kommt; nach dem Zurückspielen auf ein anderes Gerät neu eintragen) und erscheinen weder in der Oberfläche noch
  im Diagnosepaket. Gegen jemanden mit Root auf dem Lautsprecher hilft das nicht, deshalb dem Token die kleinsten Rechte
  geben, die der Anbieter erlaubt (nur DNS, nur diese Zone). Mit einer *Challenge-Domain* (`ACME_DNS_ALIAS`) zeigt
  `_acme-challenge.<name>` per CNAME auf einen Namen in einer anderen Zone (z. B. eine kostenlose deSEC-Zone), und der
  Lautsprecher braucht nur ein Token für diese Zone; empfohlen bei netcup, dessen API-Schlüssel alle Zonen des Kontos
  ändern darf. Auch MQTT kann TLS nutzen (Reiter
  Home Assistant).
- **Uhr:** Der Lautsprecher stellt seine Uhr nach dem Start und alle 6 h per NTP (`NTP_SERVER`); die Übersicht warnt, wenn
  sie mehr als 2 s falsch geht.

### Erkennung zwischen WLAN ↔ LAN

Viele Router (z. B. FRITZ!Box) leiten Multicast nicht zwischen WLAN und LAN weiter. Ein PC im LAN sieht den
Lautsprecher dann nicht per mDNS, obwohl Handys im WLAN ihn sehen. Auswege: die IP verwenden (Cast „known hosts“,
`SENDSPIN_SERVER`) oder den Client ins WLAN setzen.

## 6. Wartung

- **Aktualisieren:** `git pull && ./build.sh && ./install.sh --ip <ip> --key <pub>` (oder `./install.sh --prebuilt`). Bevor
  neue Dateien an ihren Platz kommen, werden die alten nach `/data/leuchtfeuer/.prev` gesichert; fällt danach binnen 10 Minuten
  ein Dienst wiederholt aus, kehrt der Lautsprecher von selbst zur vorigen Version zurück (Einstellungen > Update zeigt das
  und hat einen Knopf zum Zurücknehmen von Hand). Nach bestandener Beobachtung wird die Sicherung verworfen, wenn weniger
  als 60 MB frei sind (beim Invoke der Normalfall, sie belegt rund 40 MB); der Knopf entfällt dann.
- **Update aus der Weboberfläche:** Einstellungen > Update prüft die Release-Seite und installiert ein neueres Release. Dafür
  braucht es den Signaturschlüssel der Releases in `/data/leuchtfeuer/config` (`UPDATE_PUBKEY`, setzt `install.sh` bei der
  Erstinstallation aus `docs/release-key.pub`; eine bestehende bietet ihn dort zur Bestätigung an): nur damit signierte
  Pakete werden angenommen. Ohne Internet am Lautsprecher dort Paket und `.sig`
  hochladen.
- **Releases (Betreuer):** einmal einen Schlüssel erzeugen mit `(cd src/relsign && go run . keygen ~/.config/leuchtfeuer/release.key)`,
  den ausgegebenen öffentlichen Schlüssel in `docs/release-key.pub` eintragen, den geheimen als Secret
  `LEUCHTFEUER_SIGNING_KEY` im GitHub-Repository für `.github/workflows/release.yml` hinterlegen. Ein Tag
  `v*` baut, signiert und veröffentlicht dann das Paket; von Hand: `./build.sh --no-tidal && tools/make-release.sh --key <datei>`.
- **Tests ohne Lautsprecher:** `tests/run.sh` (läuft auch in der CI).
- **Prüfen:** `scripts/verify-install.sh --ip <ip> --key <pub>` (prüft auch die Plugins der Tonkette, die Quellen-Regler und den Hersteller-Dienst `audio-ui`).
- **Gerätetest:** `scripts/smoke.sh --ip <ip> --key <pub> [--token lf_…] [--listen]`. Geht tiefer als verify und schreibt
  einen Bericht als Markdown:
  - jedes Quellen-PCM öffnet
  - Regler und die Datei des Klang-Plugins sind da
  - CPU-Last der Tonkette
  - Uhr, NTP und Watchdog
  - jedes Aufnahmegerät wird mit Pegel aufgenommen, um das Mikrofon für den Sprachassistenten zu finden
  - mit Schlüssel: API, Sicherheits-Header und Herkunftsprüfung
  - mit `--listen`: Gong, Radio, Absenken, Überblenden und Briefing, einzeln abgefragt
- **Hardware-Watchdog:** `WATCHDOG="on"` in `/data/leuchtfeuer/config` (nur wenn `smoke.sh` ein `/dev/watchdog` gefunden hat und
  es nicht belegt ist). `leuchtfeuerd -watchdog` setzt eine Frist von 60 s und füttert ihn nur, solange der Hook lebt. Nach
  3 Starts ohne 30 Minuten stabile Laufzeit bleibt er aus; wieder scharf schalten: `/data/leuchtfeuer/watchdog-unstable`
  löschen. Die Notbremse schließt ihn ordentlich.
- **`mcu-interface` nicht beenden** (Hersteller-Dienst für Ring und Verstärker): Der Hersteller-Überwacher startet dann seinen
  Stapel im Wiederherstellungsmodus neu, `audio-ui` verliert die Verbindung zum Router und der Verstärker bleibt stumm.
  Ein Neustart des Lautsprechers behebt das.
- **Notbremse:** `ssh root@<ip> 'touch /data/leuchtfeuer/disable-hook'`, neu starten → Originalverhalten.
- **Deinstallieren:** `./uninstall.sh --ip <ip> --key <pub> [--purge]` (entfernt den Autostart-Haken, stellt
  `dnsmasq.conf` wieder her, startet neu; `--purge` löscht auch `/data/leuchtfeuer`).
- **Werkszustand:** Die Hersteller-Firmware lässt sich mit dem Hersteller-Werkzeug erneut flashen (`l2nand -m 83` mit
  dem Hersteller-Abbild); eine beschädigte `factory_setting` aus der Sicherung wiederherstellen.

## 7. Fehlersuche

| Symptom | Prüfen |
|---|---|
| `adb shell id` zeigt nicht root | Kein StockRoot (Firmware 12.x hat adbd aus und Port 22 zu) – Teil 2 |
| `install.sh` langsam oder Zeitüberschreitung | WLAN-Verbindung (Ping-Verlust); Lautsprecher näher stellen, erneut starten – unveränderte Dateien werden übersprungen |
| SSH verweigert | `--key` muss der öffentliche Schlüssel zum privaten Schlüssel/Agenten sein; zu viele Agent-Schlüssel erschöpfen die 10 Versuche von dropbear → `-o IdentitiesOnly=yes` |
| Dienst fehlt | `ssh root@<ip> 'ps; tail /data/leuchtfeuer/log/<dienst>.log'`; der Haken startet tote Dienste alle 30 s neu |
| Bluetooth nicht sichtbar | `scripts/verify-install.sh`; `/data/leuchtfeuer/log/bluetooth-*.log`; `hciconfig hci0` muss `UP RUNNING PSCAN ISCAN` zeigen |
| Sendspin verbindet sich nicht, das Protokoll nennt einen unverschlüsselten Server | Music Assistant ist zu alt: aktualisieren. Leuchtfeuer spricht seit dieser Version nur noch das verschlüsselte Protokoll |
| Music Assistant fragt nach einem Kopplungscode | Dort die Kopplung beginnen und den Code eintippen, den die Übersicht des Lautsprechers zeigt |
| Kein Ton, „audio-ui nicht erreichbar“ | `scripts/verify-install.sh` (Plugins, `audio-ui`, Quellen-Regler); meist hilft ein Neustart des Lautsprechers. Fehlt `/data/leuchtfeuer/lib/ladspa/leuchtfeuer-viz-tap.so` oder `leuchtfeuer-eq.so`, erneut `install.sh` ausführen (die Tonkette braucht beide) |
| Spotify bleibt stumm, die Weboberfläche sagt, das Konto sei nicht zugelassen | Manche Konten, vor allem neue, lehnt Spotify ab ([librespot #1649](https://github.com/librespot-org/librespot/issues/1649)). Daran kann Leuchtfeuer nichts ändern; AirPlay oder Bluetooth nutzen |
| Eine Quelle ist stumm | Einstellungen > Quellen: steht sie auf *pausiert (andere Quelle)*? Sie kommt 5 s nach dem Ende der anderen zurück, oder *Alle spielen zusammen* wählen. `amixer -c 0 sget "Quelle spotify"` sollte 255 sein |
| Ein Dienst fällt wiederholt aus | Die Übersicht zeigt es; Einstellungen > Dienste > Protokoll. Nach einem Update geht der Lautsprecher von selbst zurück; sonst den Dienst ausschalten |
| Wecker zur falschen Zeit | Die Übersicht warnt, wenn die Uhr falsch geht; `NTP_SERVER` prüfen und ob der Lautsprecher ihn erreicht (`/data/leuchtfeuer/hook.log`) |
| Tidal-Anmeldung scheitert | Das iFi-Zertifikat wurde evtl. gesperrt; hier nicht behebbar |
