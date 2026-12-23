# Installationsanleitung

Leuchtfeuer läuft auf jedem kleinen Rechner mit Lautsprecher: einem Raspberry Pi mit Sound-HAT oder USB-DAC, einem Mini-PC
am HiFi-Verstärker, einem alten Laptop. Diese Anleitung richtet es auf **jedem Linux mit systemd und ALSA** ein (Zielgerät
`generic`). [English](INSTALL.md)

Für den **Harman Kardon Invoke** gibt es eine eigene Anleitung, weil er vorher einen Hardware-Schritt braucht:
**[INVOKE.de.md](INVOKE.de.md)**.

## Was du brauchst

- **Das Gerät:** Linux mit systemd und ALSA (Raspberry Pi OS, Debian, Ubuntu, Fedora, Arch, …) auf `amd64`, `arm64` oder
  `armv7`, mit Lautsprecher oder Verstärker an einer Soundkarte (3,5 mm, HDMI, USB-DAC, I²S-HAT). Netzwerk, am besten per
  Kabel oder gutem WLAN.
- **Das Paket:** von den [Releases](https://github.com/shrippen/leuchtfeuer/releases); bauen musst du nichts.
- **Empfänger** kommen aus deiner Distribution (siehe Schritt 3); Leuchtfeuer bringt seine Weboberfläche, die Empfänger für Spotify, Sendspin und Cast
  und den Bluetooth-Agenten selbst mit.

## Raspberry Pi ohne Bildschirm und Tastatur

Für den Raspberry Pi ab Modell 2 gibt es ein Abbild: Raspberry Pi OS Lite, das sich per Handy einrichten lässt.

1. Auf einem Linux-PC bauen: `sudo tools/make-pi-image.sh arm64` (ab Raspberry Pi 3; `armhf` für den 2). Nötig sind `mtools`,
   `xz` und rund 4 GB Platz.
2. `dist/leuchtfeuer-pi-<version>-arm64.img.xz` auf eine Karte ab 8 GB schreiben, z. B. mit dem
   [Raspberry Pi Imager](https://www.raspberrypi.com/software/) („Eigenes Image“), und den Raspberry Pi damit starten.
3. Nach etwa drei Minuten das Handy mit dem WLAN **Leuchtfeuer-XXXX** verbinden, Passwort `leuchtfeuer`. Die Einrichtungsseite
   öffnet sich von selbst, sonst `http://10.42.0.1/` aufrufen. Mit Netzwerkkabel stattdessen
   `http://leuchtfeuer.local/` öffnen.
4. WLAN, Namen und ein Passwort für die Weboberfläche wählen. Der Lautsprecher lädt dann das neueste Leuchtfeuer, prüft die
   Signatur und installiert es, das dauert rund zehn Minuten; so lange eingeschaltet lassen. Weiter geht es unter `http://leuchtfeuer.local:8080/`; die
   Soundkarte steht unter Einstellungen > Ausgabe.

- Das Passwort des Einrichtungs-WLANs steht in dieser Anleitung, jemand in der Nähe könnte also mitlesen. Wen das stört, der
  nimmt ein Kabel oder ändert es vor dem ersten Start in `leuchtfeuer.txt` auf der Karte.
- Das Einrichtungs-WLAN schließt nach zehn Minuten ohne Aufruf und öffnet nach einem Versuch mit dem bekannten Netz wieder.
  Später kommt es nur, wenn der Lautsprecher startet und kein Netz findet (neuer Router, Umzug); dann verlangt die
  Seite das Passwort der Weboberfläche.
- Scheitert die Installation ohne Kabel dreimal, kommt das Einrichtungs-WLAN zurück, damit du ein anderes Netz mit Internet wählen kannst.
- Anmelden per SSH geht nicht. `user-data` und `network-config` auf der Karte (cloud-init) können Benutzer und WLAN einrichten.

## Der kurze Weg (Debian 12, Raspberry Pi OS 12 oder neuer)

```sh
curl -fsSL https://shrippen.github.io/leuchtfeuer/get.sh | sudo sh
```

Das Skript wählt das Paket für dein Gerät, prüft die Signatur, fragt nach Name und Soundkarte, installiert die Programme für
Wiedergabe und Empfänger und startet Leuchtfeuer. Zum Aktualisieren einfach noch einmal aufrufen; die Einstellungen
bleiben. Weiter mit Schritt 4. Vorher lesen: [get.sh](get.sh). Ohne Fragen:
`… | sudo sh -s -- --name Küche --card Headphones`.

Die Schritte 1 bis 3 sind dasselbe von Hand, auch für andere Distributionen.

## 1. Paket holen

Auf dem Gerät das neueste `leuchtfeuer-<Version>-generic-<arch>.tar.gz` und die zugehörige `.sha256` von den
[Releases](https://github.com/shrippen/leuchtfeuer/releases) laden. Welche Architektur, sagt unter Debian und Raspberry Pi OS
`dpkg --print-architecture`: `arm64`, `amd64` oder `armhf` = `armv7`. (`uname -m` täuscht: Auch das 32-Bit-System läuft mit
einem 64-Bit-Kernel.) Den Download prüfen:

```sh
sha256sum -c leuchtfeuer-*-generic-arm64.tar.gz.sha256
```

### Oder selbst bauen

Braucht einen 64-Bit-Rechner (x86-64 oder ARM) mit `git`, `curl`, `make`, `cmake`, `python3`, Docker (für
librespot), Go ≥ 1.22 und einen C-Compiler für das Gerät (`cc` für den Rechner selbst oder ein Cross-Compiler:
`aarch64-linux-gnu-gcc` für `arm64`, `arm-linux-gnueabihf-gcc` für `armv7`).

```sh
git clone https://github.com/shrippen/leuchtfeuer.git && cd leuchtfeuer
tools/build-generic.sh arm64                         # amd64, arm64 oder armv7; ohne Angabe: Architektur dieses Rechners
tools/make-release.sh --target generic --arch arm64  # -> dist/leuchtfeuer-<Version>-generic-arm64.tar.gz
```

## 2. Installieren

Das Paket auf dem Gerät entpacken und sein `setup.sh` starten:

```sh
mkdir lf && tar -xzf leuchtfeuer-*-generic-arm64.tar.gz -C lf
sudo sh lf/setup.sh --name Küche --password 'dein Web-Passwort'
```

`setup.sh` installiert nach `/opt/leuchtfeuer` (`--dir` ändert das), schreibt die Einstellungsdatei `config`
(Weboberfläche auf Port 8080, `--port` ändert das; Zeitzone vom System) und aktiviert `leuchtfeuer.service`. Ohne
`--password` erzeugt es ein Passwort und zeigt es einmal im Terminal. Vergessen, oder lief `setup.sh` ohne
Terminal: `sudo sh /opt/leuchtfeuer/setup.sh --password 'neues Passwort'` (mindestens 6 Zeichen).

## 3. Empfänger

Leuchtfeuer startet jeden Empfänger, dessen Programm installiert ist; die anderen erscheinen als „nicht installiert“. Unter
Debian und Raspberry Pi OS:

```sh
sudo apt install alsa-utils gstreamer1.0-tools gstreamer1.0-plugins-good gstreamer1.0-plugins-bad gstreamer1.0-alsa
sudo apt install shairport-sync avahi-daemon gmediarender snapclient
```

Die erste Zeile braucht Leuchtfeuer für den eigenen Ton (Webradio, Wecker, Durchsagen), die zweite holt die Empfänger.
Deren Pakete starten je einen eigenen Dienst. Den ausschalten, Leuchtfeuer startet die Programme selbst:

```sh
sudo systemctl disable --now shairport-sync gmediarender snapclient
```

| Empfänger | Programm | Hinweise |
|---|---|---|
| Spotify Connect | `librespot`, im Paket enthalten | braucht Spotify Premium |
| AirPlay 1 | `shairport-sync` | AirPlay 2 als Modul, siehe unten |
| UPnP / DLNA | `gmediarender` (gmrender-resurrect) | |
| Snapcast | `snapclient` | anfangs aus; Server unter Netzwerk eintragen (`SNAPCAST_SERVER`) |
| Sendspin (Music Assistant) | `sendspin-player`, im Paket enthalten | Music Assistant findet den Lautsprecher von selbst; sonst `SENDSPIN_SERVER` setzen |
| Cast (für Music Assistant, Home Assistant, VLC) | `castrecv`, im Paket enthalten | |
| Bluetooth A2DP | `bluetoothd` und bluez-alsa des Systems (`sudo apt install bluez bluez-alsa-utils`) | dessen eigene Wiedergabe abschalten (`sudo systemctl disable --now bluealsa-aplay`), dann Bluetooth unter Einstellungen > Dienste einschalten; Leuchtfeuer ergänzt seinen Agenten |

### AirPlay 2 (optionales Modul)

Der Empfänger von Debian und Raspberry Pi OS spricht AirPlay 1: ein Lautsprecher zur Zeit. Mit dem Modul gruppieren iPhone
und Mac Leuchtfeuer mit HomePods, Apple TVs und anderen AirPlay-2-Lautsprechern. Es läuft ab Debian 12, nicht auf dem Invoke.
Du baust es selbst, auf einem PC mit Docker:

```sh
tools/make-airplay2-module.sh arm64      # oder armv7 (32-Bit-System), amd64 -> dist/leuchtfeuer-airplay2-<version>-arm64.tar.gz
# auf dem Gerät:
sudo sh /opt/leuchtfeuer/setup.sh --module leuchtfeuer-airplay2-<version>-arm64.tar.gz
sudo sh /opt/leuchtfeuer/setup.sh --remove-module airplay2                # zurück zu AirPlay 1
```

- Das Modul bringt [Shairport Sync](https://github.com/mikebrady/shairport-sync) mit AirPlay 2 und dessen Uhrendienst
  [nqptp](https://github.com/mikebrady/nqptp). nqptp braucht die UDP-Ports 319 und 320 für sich allein.
- Mit `FIREWALL="on"` braucht AirPlay 2 auch die Ports, die Linux selbst wählt: `tcp 32768:60999` und `udp 32768:60999` in
  `/opt/leuchtfeuer/ports.local` eintragen. Das öffnet jedes Programm, das dort lauscht; mit dem Modul auch die Zeilen entfernen.
- FFmpeg, OpenSSL und andere Bibliotheken sind fest eingebaut, Updates des Systems erreichen sie nicht. Dafür ab und zu
  `git pull`, das Modul neu bauen und wieder einrichten.

### Tidal Connect (optionales Modul, nur ARM)

Tidal Connect nutzt das proprietäre `tidal_connect_application` von iFi audio mit iFis Gerätezertifikat (aus
[TonyTromp/tidal-connect-docker](https://github.com/TonyTromp/tidal-connect-docker)). Das ist **für dein Gerät nicht
lizenziert**, Tidal kann es jederzeit sperren. Deshalb ist es nie in einem Paket: du baust es selbst als Modul und rüstest
es nur auf Wunsch nach. Das Programm gibt es nur für 32-Bit-ARM, es läuft also auf einem Raspberry Pi und ähnlichen
Platinen (auch auf 64-Bit-Systemen per Multiarch), nicht auf x86.

```sh
tools/build-tidal-bundle.sh generic && tools/make-tidal-module.sh      # -> dist/leuchtfeuer-tidal-<version>-armhf.tar.gz
# auf dem Gerät:
sudo sh /opt/leuchtfeuer/setup.sh --module leuchtfeuer-tidal-*-armhf.tar.gz
sudo sh /opt/leuchtfeuer/setup.sh --remove-module tidal                # wieder entfernen
```

Das Modul (gepackt etwa 3,4 MB) bringt nur mit, was aktuellen Systemen fehlt; der Rest kommt vom System. Fehlt etwas,
nennt `setup.sh` die `apt install`-Zeile (auf 64 Bit mit `:armhf`): `libstdc++6 libasound2 libportaudio2 libavahi-client3
zlib1g libogg0`, dazu `alsa-utils` und `avahi-daemon`. Danach erscheint der Lautsprecher unter seinem Namen in der
Tidal-App; Tidal spielt wie jede andere Quelle in die Tonkette von Leuchtfeuer.

Das Programm ist von 2019 und erwartet alte Schnittstellen. Damit es so sicher wie möglich läuft, ersetzt das Modul, was
geht: HTTPS läuft über eine aktuelle curl mit mbedTLS, sein eigenes TLS über OpenSSL 1.0.2u aus den
Debian-Sicherheitsupdates (SSLv3 bleibt aus), FFmpeg 3.4.13 ist ohne Netzwerk und TLS gebaut. Das Programm selbst lässt
sich nicht aktualisieren; es lauscht im Netz auf Port 2019/tcp.

### Gruppen: dieselbe Musik in mehreren Räumen

Mehrere Leuchtfeuer können gleichzeitig dieselbe Musik spielen. Jeder Lautsprecher braucht `snapclient`, der leitende
auch `snapserver`. Deren eigene Systemdienste braucht es nicht, sie würden die Soundkarte belegen:

```sh
sudo apt install snapclient snapserver
sudo systemctl disable --now snapclient snapserver
```

Die anderen Lautsprecher unter **Lautsprecher** eintragen, in der Karte **Gruppe** wählen und **Gemeinsam spielen**
drücken. Ein Raspberry Pi leitet vor einem Invoke; unter Gleichen leitet der, den du gerade bedienst.

- Was auf dem leitenden Lautsprecher spielt, spielt auf allen, rund eine Sekunde später. Webradio, Spotify, AirPlay und
  die anderen Quellen gehen an den leitenden Lautsprecher.
- Lautstärke, Wecker, Timer, Durchsagen und Briefing bleiben je Raum. Wecker, Timer und Briefing auf dem leitenden
  Lautsprecher beenden dessen Webradio und damit das der Gruppe; ein Sender nach einem von Hand gestarteten Briefing spielt in allen Räumen.
- Die anderen müssen den leitenden über TCP-Port 1714 und seine Weboberfläche erreichen. Der Ton ist nicht verschlüsselt.
- Die Gruppe gilt, bis du sie auflöst oder der leitende Lautsprecher neu startet. Ist er eine Minute lang nicht
  erreichbar, spielen die anderen wieder für sich.

## 4. Erster Start

`http://<gerät>:8080/` öffnen und anmelden. Eine frische Installation beginnt mit dem **Einrichtungsassistenten**: Name, Soundkarte (auf jeder einen Testton abspielen und die hörbare wählen; später auch unter Einstellungen > Lautsprecher & Ausgabe),
Zeitzone und Feiertage, Ort für das Wetter, ein paar Webradio-Sender und ob du Home Assistant nutzt. Danach erscheint das
Gerät unter seinem Namen in Spotify, AirPlay, UPnP-Apps und Music Assistant.

## Einstellungen

Fast alles lässt sich in der Weboberfläche einstellen. Die Datei `/opt/leuchtfeuer/config` enthält, was schon vor der
Weboberfläche gebraucht wird:

| Einstellung | Bedeutung |
|---|---|
| `ALSA_CARD` | Soundkarte für Ausgabe und Lautstärke (Nummer oder Name aus `aplay -l`) |
| `ALSA_OUTPUT` | `"pipewire"` oder `"pulse"`, wenn ein Sound-Server die Karte belegt (Desktop-Systeme); wirkt nur bei „Eingebaute Ausgabe“, nach einem Neustart |
| `WEB_PORT`, `WEB_TLS` | Port der Weboberfläche; HTTPS: `on` (eigenes Zertifikat) oder `acme` (Let's Encrypt, `ACME_*`, siehe `config.example`; auch System > HTTPS) |
| `WIFI_IFACE` | Netzwerk-Schnittstelle (leer = die der Standardroute) |
| `SERVICE_<NAME>` | welche Empfänger laufen (auch unter Einstellungen > Dienste) |
| `SNAPCAST_SERVER`, `SENDSPIN_SERVER` | Server, wenn sie nicht von selbst gefunden werden |
| `FIREWALL` | `on` baut eine iptables-Kette für die eingeschalteten Dienste (anfangs aus) |
| `UPDATE_PUBKEY` | Signaturschlüssel der Releases für Updates aus der Weboberfläche (bei der Erstinstallation gesetzt) |
| `LEUCHTFEUER_UPDATE_CHECK` | `0` schaltet den Update-Hinweis ab (auch unter Einstellungen > Sichern & Update) |

Nach einer Änderung an der Datei: `sudo systemctl restart leuchtfeuer`.

Was die Weboberfläche alles kann, steht in der [README](README.de.md); die HTTP-API in [API.md](API.md) (englisch), die
Home-Assistant-Integration in [HOMEASSISTANT.de.md](HOMEASSISTANT.de.md).

## Aktualisieren und entfernen

- **Aktualisieren:** ein neueres Paket laden und dessen `setup.sh` erneut ausführen; Einstellungen, Schlüssel und
  Kopplungen bleiben. Mit einem Signaturschlüssel (`UPDATE_PUBKEY`) installiert Einstellungen > Sichern & Update signierte
  Pakete und nimmt ein fehlerhaftes Update von selbst zurück. Eine Installation ohne Schlüssel bietet dort den aus ihrem
  Paket mit Fingerabdruck zur Bestätigung an.
- **Entfernen:** `sudo sh /opt/leuchtfeuer/setup.sh --uninstall` (Einstellungen bleiben), `--purge` löscht auch die.

## Fehlersuche

| Anzeichen | Prüfen |
|---|---|
| Weboberfläche geht nicht auf | `systemctl status leuchtfeuer`; ist der Port (`WEB_PORT`) belegt oder von einer Firewall gesperrt? |
| Ein Empfänger ist „nicht installiert“ | sein Programm fehlt (Tabelle in Schritt 3); installieren, er startet binnen 30 s |
| Kein Ton | Einstellungen > Lautsprecher & Ausgabe: Testton abspielen und die hörbare Karte wählen. Keine Karte gelistet: Eine HAT-Platine braucht ihre `dtoverlay`-Zeile in `/boot/firmware/config.txt`, dann neu starten. `ALSA_CARD` legt die Karte für Standard-Ausgang und Lautstärke fest. Belegt ein Sound-Server die Karte: Ausgabe auf „Eingebaute Ausgabe“ stellen, `ALSA_OUTPUT="pipewire"` (bzw. `"pulse"`) in `config` eintragen und Leuchtfeuer neu starten; ist es schon gesetzt, die Karte im Sound-Server wählen |
| Protokolle | `/opt/leuchtfeuer/log/` und `/opt/leuchtfeuer/hook.log`, oder Einstellungen > Dienste > Protokoll, oder `journalctl -u leuchtfeuer` |
| Spotify bleibt stumm, die Weboberfläche sagt, das Konto sei nicht zugelassen | Manche Konten, vor allem neue, lehnt Spotify ab ([librespot #1649](https://github.com/librespot-org/librespot/issues/1649)). Daran kann Leuchtfeuer nichts ändern; AirPlay oder Bluetooth nutzen |
| In Apps nicht zu finden | mDNS zwischen WLAN und LAN (siehe [INVOKE.de.md](INVOKE.de.md#erkennung-zwischen-wlan--lan), gilt für jedes Gerät) |

## Ein Gerät mit eigener Hardware

Tasten, ein Leuchtring oder Hersteller-Software sind **Erweiterungen** eines Zielgeräts. Wie man ein Gerät ergänzt
(Treiber in leuchtfeuerd, Hook, Ton und Paket): [TARGETS.md](TARGETS.md) (englisch).
