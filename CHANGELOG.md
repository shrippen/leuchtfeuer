# Changelog

## [Unreleased]

### English

Alarms keep their station, ring on the night the clocks change, and can be moved once from the overview.

#### New
- Alarms: move the next alarm just this once, for example an hour later tomorrow. The buttons are on the overview; the weekly plan stays as it is.
- Spotify: the overview and `/api/status` now say why the speaker stays silent when Spotify refuses the account or its service is disrupted. Spotify refuses some accounts, especially new ones; Leuchtfeuer cannot change that.

#### Improved
- Messages from the speaker appear in the language chosen in the web interface. Many were German only.
- Web interface: on devices other than the Invoke, the names of the Invoke's software no longer appear.
- Home Assistant: the light ring command over MQTT checks its values like the web interface does.
- Home Assistant: the timer field over MQTT goes up to 24 hours, like the web interface (was 10).
- Metrics: new `leuchtfeuer_link_connected`. `leuchtfeuer_wamp_connected` and the field `wamp` in `/api/status` still work but are deprecated and go away with 2.0.

#### Fixed
- Alarms and the briefing's "Afterwards" keep their station when you reorder or delete stations. Before, the alarm could play another station. If its station is gone or does not start, the alarm rings with the beeps and the web interface says why. Existing settings are converted. After going back to 1.0.4, or when you copy alarms to a speaker that still runs 1.0.4, alarms with a station play the first station in the list there until you choose again.
- Alarms between 2:00 and 3:00 did not ring on the night summer time begins. They now ring at 3:00. In the doubled hour in October they ring once.
- An alarm whose time passed while the speaker restarted or its clock was set was lost. It now rings up to 30 minutes late.

### Deutsch

Wecker behalten ihren Sender, klingeln auch in der Nacht der Zeitumstellung und lassen sich auf der Übersicht einmalig verschieben.

#### Neu
- Wecker: den nächsten Wecker nur dieses eine Mal verschieben, etwa morgen eine Stunde später. Die Knöpfe stehen auf der Übersicht; der Wochenplan bleibt, wie er ist.
- Spotify: Übersicht und `/api/status` nennen jetzt den Grund, wenn der Lautsprecher stumm bleibt, weil Spotify das Konto ablehnt oder der Dienst gestört ist. Manche Konten, vor allem neue, werden abgelehnt; daran kann Leuchtfeuer nichts ändern.

#### Verbessert
- Meldungen des Lautsprechers erscheinen in der Sprache, die in der Weboberfläche gewählt ist. Viele gab es nur auf Deutsch.
- Weboberfläche: Auf anderen Geräten als dem Invoke tauchen die Namen der Invoke-Software nicht mehr auf.
- Home Assistant: Der Leuchtring-Befehl über MQTT prüft seine Werte wie die Weboberfläche.
- Home Assistant: Das Timer-Feld über MQTT reicht bis 24 Stunden, wie die Weboberfläche (bisher 10).
- Messwerte: neu `leuchtfeuer_link_connected`. `leuchtfeuer_wamp_connected` und das Feld `wamp` in `/api/status` gehen weiter, sind aber veraltet und entfallen mit 2.0.

#### Behoben
- Wecker und „Danach“ im Briefing behalten ihren Sender, wenn man Sender umsortiert oder löscht. Bisher konnte der Wecker einen anderen Sender spielen. Fehlt der Sender oder startet er nicht, klingelt der Wecker mit dem Weckton, und die Weboberfläche sagt, warum. Vorhandene Einstellungen werden umgestellt. Nach einer Rückkehr auf 1.0.4, oder wenn man Wecker auf einen Lautsprecher mit 1.0.4 kopiert, spielen Wecker mit Sender dort den ersten der Liste, bis man neu wählt.
- Wecker zwischen 2:00 und 3:00 Uhr klingelten in der Nacht der Umstellung auf Sommerzeit nicht. Sie klingeln jetzt um 3:00. In der doppelten Stunde im Oktober klingeln sie einmal.
- Ein Wecker, dessen Zeit während eines Neustarts oder beim Stellen der Uhr verging, fiel aus. Er klingelt jetzt bis zu 30 Minuten verspätet.

## [1.0.4] — 2026-12-06

### English

The speaker keeps its volume when a phone reconnects over Bluetooth, subscribed calendars can no longer slow it down or fill its memory, and AirPlay runs on the current Shairport Sync.

#### Improved
- AirPlay: the receiver is now Shairport Sync 5.6.3 instead of 4.3.7, the maintained line with current fixes. Still AirPlay 1, no change to settings.

#### Fixed
- Bluetooth volume: when a phone connected or reconnected, the speaker could take over the phone's old volume. The phone reports its own value right after connecting, and that counted as a change made at the phone; a quick reconnect was not noticed at all. Leuchtfeuer now notices every connect at once and gives the phone the speaker's volume. A change at the phone in the first two seconds after connecting is set back.
- Calendar: a subscribed calendar with a repeat rule that lists the same month or weekday many times could fill the memory and take seconds per briefing. Repeated entries now count once.
- Calendar: many monthly or yearly series that began long ago made the briefing slow. They are now skipped in one step.
- Calendar: daily and weekly events at a time that does not exist on the day summer time begins (for instance 02:30) moved one hour later for some weeks after the switch. They now stay at their time.

All changes: https://github.com/shrippen/leuchtfeuer/compare/v1.0.3...v1.0.4

### Deutsch

Der Lautsprecher behält seine Lautstärke, wenn sich ein Handy über Bluetooth neu verbindet, abonnierte Kalender können ihn nicht mehr ausbremsen oder seinen Speicher füllen, und AirPlay läuft mit dem aktuellen Shairport Sync.

#### Verbessert
- AirPlay: Der Empfänger ist jetzt Shairport Sync 5.6.3 statt 4.3.7, die gepflegte Linie mit aktuellen Korrekturen. Weiter AirPlay 1, an den Einstellungen ändert sich nichts.

#### Behoben
- Bluetooth-Lautstärke: Verband sich ein Handy oder verband es sich neu, konnte der Lautsprecher dessen alte Lautstärke übernehmen. Das Handy meldet gleich nach dem Verbinden seinen eigenen Wert, und der galt als Änderung am Handy; ein schnelles Neuverbinden wurde gar nicht bemerkt. Leuchtfeuer bemerkt jetzt jedes Verbinden sofort und gibt dem Handy die Lautstärke des Lautsprechers. Eine Änderung am Handy in den ersten zwei Sekunden nach dem Verbinden wird zurückgestellt.
- Kalender: Ein abonnierter Kalender mit einer Wiederholungsregel, die denselben Monat oder Wochentag vielfach nennt, konnte den Speicher füllen und je Briefing Sekunden kosten. Wiederholte Einträge zählen jetzt einmal.
- Kalender: Viele monatliche oder jährliche Serien, die vor langer Zeit begannen, machten das Briefing langsam. Sie werden jetzt in einem Schritt übersprungen.
- Kalender: Tägliche und wöchentliche Termine zu einer Uhrzeit, die es am Tag der Umstellung auf Sommerzeit nicht gibt (etwa 02:30), rutschten danach einige Wochen lang eine Stunde später. Sie bleiben jetzt bei ihrer Uhrzeit.

## [1.0.3] — 2026-12-06

### English

AirPlay on the Invoke now works with iPhone, iPad and Mac, and the volume stays where you set it, over Bluetooth and on the Invoke. Speakers on 1.0.2 need one update by hand (see Note).

#### Improved
- The Home Assistant integration links its documentation and issue tracker to the public project page and GitHub; web radio search and the voice satellite name GitHub as the project address.
- Briefing and room measurement now appear among the playing sources: in the web interface, in Home Assistant and in the metrics.
- HTTPS settings: the fields of a DNS provider come first, its secret (token, password) after them.
- A setting that cannot be saved is now written to the log instead of being lost silently.
- Cast sets the volume only through Leuchtfeuer, like Bluetooth; if the service is not reachable, it logs an error instead of changing the mixer itself.
- The web interface uses the current Kante design; a paired but disconnected device shows “–”.

#### Fixed
- Bluetooth volume: several quick volume steps on the phone could make the volume jump back and forth between a few levels without end. The speaker's late confirmations went back to the phone as new changes. Leuchtfeuer now recognises its own values for two seconds, and after two quiet seconds it brings the phone to the speaker's volume, so the speaker always has the final say.
- Invoke volume: quick changes (knob, phone, Home Assistant) could overshoot or jump back. The speaker read its volume with a command that itself changed it, and two changes could run at once. It now reads without changing and runs one change at a time. Found and fixed by Eddy Zhiqiang Ji.
- AirPlay on the Invoke: iPhone, iPad and Mac broke off the connection before playing. The receiver answered Apple's sign-in challenge with an encryption instead of a signature. Found and fixed by Eddy Zhiqiang Ji.
- AirPlay fell silent after a second when the phone was also connected over Bluetooth: its player status counted as Bluetooth playback. Now only sound that really arrives over Bluetooth counts. Found and fixed by Eddy Zhiqiang Ji.
- Update from the web interface: it refused Leuchtfeuer's own release packages.
- Security: a signed update package could delete settings, keys and files outside the program folder. Only program files may now be removed.
- Calendar: a subscribed calendar could crash Leuchtfeuer or keep it busy for minutes, for instance during the briefing: with a short or out-of-range weekday in a repeat rule, with very many continued lines, or with many old daily or weekly series. Further such cases follow in a later release.

#### Note
- Speakers on 1.0.2 cannot install this update from the web interface (the bug fixed above). Update once by hand: on the Invoke with `./install.sh --prebuilt`, on other Linux by running `setup.sh` from the new package. With Tidal Connect on the Invoke, build and run `./install.sh` without `--prebuilt` instead: the release package has no Tidal, and `--prebuilt` removes it. Settings, keys and pairings stay; later updates work from the web interface again.

All changes: https://github.com/shrippen/leuchtfeuer/compare/v1.0.2...v1.0.3

### Deutsch

AirPlay am Invoke geht jetzt mit iPhone, iPad und Mac, und die Lautstärke bleibt, wo man sie einstellt, über Bluetooth und am Invoke. Lautsprecher mit 1.0.2 brauchen ein Update von Hand (siehe Hinweis).

#### Verbessert
- Die Home-Assistant-Integration verweist für Dokumentation und Fehlermeldungen auf die öffentliche Projektseite und GitHub; Webradio-Suche und Sprachsatellit nennen GitHub als Projektadresse.
- Briefing und Raumeinmessung erscheinen jetzt unter den spielenden Quellen: in der Weboberfläche, in Home Assistant und in den Metriken.
- HTTPS-Einstellungen: Die Felder eines DNS-Anbieters stehen zuerst, sein Geheimnis (Token, Passwort) danach.
- Eine Einstellung, die sich nicht speichern lässt, steht jetzt im Protokoll, statt still verloren zu gehen.
- Cast stellt die Lautstärke nur über Leuchtfeuer, wie Bluetooth; ist der Dienst nicht erreichbar, protokolliert es einen Fehler, statt den Regler selbst zu verstellen.
- Die Weboberfläche nutzt das aktuelle Kante-Design; ein gekoppeltes, nicht verbundenes Gerät zeigt „–“.

#### Behoben
- Bluetooth-Lautstärke: Mehrere schnelle Lautstärkestufen am Handy konnten die Lautstärke endlos zwischen einigen Werten hin und her springen lassen. Die verspäteten Bestätigungen des Lautsprechers gingen als neue Änderung ans Handy zurück. Leuchtfeuer erkennt seine eigenen Werte jetzt zwei Sekunden lang, und nach zwei ruhigen Sekunden bringt es das Handy auf die Lautstärke des Lautsprechers; der Lautsprecher hat immer das letzte Wort.
- Invoke-Lautstärke: Schnelle Änderungen (Drehknopf, Handy, Home Assistant) konnten überschießen oder zurückspringen. Der Lautsprecher las seine Lautstärke mit einem Befehl, der sie selbst änderte, und zwei Änderungen konnten gleichzeitig laufen. Jetzt liest er, ohne zu ändern, und führt eine Änderung nach der anderen aus. Gefunden und behoben von Eddy Zhiqiang Ji.
- AirPlay am Invoke: iPhone, iPad und Mac brachen die Verbindung vor der Wiedergabe ab. Der Empfänger beantwortete Apples Anmeldeprüfung mit einer Verschlüsselung statt einer Signatur. Gefunden und behoben von Eddy Zhiqiang Ji.
- AirPlay verstummte nach einer Sekunde, wenn das Handy auch über Bluetooth verbunden war: Sein Player-Status galt als Bluetooth-Wiedergabe. Jetzt zählt nur Ton, der wirklich über Bluetooth ankommt. Gefunden und behoben von Eddy Zhiqiang Ji.
- Update aus der Weboberfläche: Es lehnte die eigenen Release-Pakete von Leuchtfeuer ab.
- Sicherheit: Ein signiertes Update-Paket konnte Einstellungen, Schlüssel und Dateien außerhalb des Programmordners löschen. Jetzt dürfen nur Programmdateien entfernt werden.
- Kalender: Ein abonnierter Kalender konnte Leuchtfeuer abstürzen lassen oder minutenlang beschäftigen, etwa beim Briefing: mit einem zu kurzen oder ungültigen Wochentag in einer Wiederholungsregel, mit sehr vielen Folgezeilen oder mit vielen alten täglichen oder wöchentlichen Serien. Weitere solche Fälle folgen in einem späteren Release.

#### Hinweis
- Lautsprecher mit 1.0.2 können dieses Update nicht aus der Weboberfläche einspielen (der oben behobene Fehler). Einmal von Hand aktualisieren: am Invoke mit `./install.sh --prebuilt`, auf anderem Linux mit `setup.sh` aus dem neuen Paket. Mit Tidal Connect am Invoke stattdessen selbst bauen und `./install.sh` ohne `--prebuilt` ausführen: Das Release-Paket enthält kein Tidal, und `--prebuilt` entfernt es. Einstellungen, Schlüssel und Kopplungen bleiben; spätere Updates gehen wieder aus der Weboberfläche.

## [1.0.2] — 2026-10-10

### English

The first published release of Leuchtfeuer 1.0: any small computer with a speaker, or the abandoned Harman Kardon Invoke, becomes a smart speaker without a cloud. Packages are signed and come from GitHub.

#### New
- Receivers: Spotify Connect, AirPlay, UPnP/DLNA, Cast, Sendspin (Music Assistant), Snapcast multiroom and Bluetooth, through one audio chain into the built-in sound card, HDMI, USB or a Bluetooth speaker.
- At home: a morning briefing with weather, appointments and news, alarms with a backup tone, web radio with station search, room correction measured with your phone, and a setup assistant for the first steps.
- Home Assistant: the speaker registers itself over MQTT, and a custom integration adds a media player with volume, radio, timers, alarms, now playing and announcements over the music.
- Any Linux with systemd and ALSA (Raspberry Pi, mini PC) from one package and `setup.sh`; the Harman Kardon Invoke with its knob, buttons, light ring and microphones.
- A password-protected web interface, a firewall that opens only switched-on services, API keys, Prometheus metrics and a hardware watchdog.
- Signed packages: every package has an Ed25519 signature (`.sig`) next to its checksum (`.sha256`). Updates from the web interface and `install.sh --prebuilt` check it against the key in `docs/release-key.pub` and refuse foreign or altered packages; a failed update rolls back by itself.

#### Improved
- Packages come from GitHub: the release files (`invoke`, `generic-amd64`, `generic-arm64`, `generic-armv7`) are attached to the GitHub releases (https://github.com/shrippen/leuchtfeuer/releases), and `install.sh --prebuilt` and the update from the web interface load them from there.

#### Note
- The tags `v1.0.0` and `v1.0.1` have no release; their builds failed on the runner back then. 1.0.2 contains their state.
- On the Harman Kardon Invoke the installation flashes the speaker, which can brick it: back up the NAND first, as its guide describes.

### Deutsch

Das erste veröffentlichte Release von Leuchtfeuer 1.0: Jeder kleine Rechner mit Lautsprecher, oder der aufgegebene Harman Kardon Invoke, wird ein Smartspeaker ohne Cloud. Die Pakete sind signiert und kommen von GitHub.

#### Neu
- Empfänger: Spotify Connect, AirPlay, UPnP/DLNA, Cast, Sendspin (Music Assistant), Snapcast-Multiroom und Bluetooth, über eine Audiokette in die eingebaute Soundkarte, HDMI, USB oder einen Bluetooth-Lautsprecher.
- Zu Hause: ein Morgen-Briefing mit Wetter, Terminen und Nachrichten, Wecker mit Ersatzton, Webradio mit Sendersuche, eine mit dem Handy gemessene Raumkorrektur und ein Einrichtungsassistent für die ersten Schritte.
- Home Assistant: Der Lautsprecher meldet sich per MQTT an, und eine eigene Integration bringt einen Mediaplayer mit Lautstärke, Radio, Timern, Weckern, aktuellem Titel und Durchsagen über der Musik.
- Jedes Linux mit systemd und ALSA (Raspberry Pi, Mini-PC) aus einem Paket und `setup.sh`; der Harman Kardon Invoke mit Drehknopf, Tasten, Lichtring und Mikrofonen.
- Eine passwortgeschützte Weboberfläche, eine Firewall, die nur eingeschaltete Dienste öffnet, API-Schlüssel, Prometheus-Metriken und ein Hardware-Watchdog.
- Signierte Pakete: Jedes Paket hat eine Ed25519-Signatur (`.sig`) neben der Prüfsumme (`.sha256`). Updates aus der Weboberfläche und `install.sh --prebuilt` prüfen sie gegen den Schlüssel in `docs/release-key.pub` und lehnen fremde oder veränderte Pakete ab; ein gescheitertes Update rollt sich selbst zurück.

#### Verbessert
- Pakete kommen von GitHub: Die Release-Dateien (`invoke`, `generic-amd64`, `generic-arm64`, `generic-armv7`) hängen an den GitHub-Releases (https://github.com/shrippen/leuchtfeuer/releases), und `install.sh --prebuilt` und das Update aus der Weboberfläche laden sie von dort.

#### Hinweis
- Die Tags `v1.0.0` und `v1.0.1` haben kein Release; ihre Builds sind damals im Runner gescheitert. 1.0.2 enthält deren Stand.
- Auf dem Harman Kardon Invoke flasht die Installation den Lautsprecher, was ihn unbrauchbar machen kann: zuerst den NAND sichern, wie es seine Anleitung beschreibt.
