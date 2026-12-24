# Changelog

## [1.1.0] — 2026-12-23

### English

Several speakers play the same music as a group, one command puts Leuchtfeuer on a Raspberry Pi, and announcements reach every room. Alarms keep their station, ring on the night the clocks change, and can be moved once from the overview.

#### New
- Groups: several Leuchtfeuer speakers play the same music at the same time. Choose them under Speakers > Group; volume, alarms and announcements stay per room. A Raspberry Pi needs `snapclient` and `snapserver` for it (see the installation guide).
- Announcements everywhere: the web interface offers "Here / Everywhere" once other speakers are added, the Home Assistant action `leuchtfeuer.announce` has `everywhere`, the API and MQTT take `targets`. No synchronous playback; if a speaker is off, the others still play, and the web interface and the API name it.
- One command installs Leuchtfeuer on a Raspberry Pi (2 or newer) or another computer with Debian 12 or newer: it picks and checks the package, asks for name and sound card, and installs everything needed. The same command updates.
- An image for the Raspberry Pi that needs neither screen nor keyboard: it opens a Wi-Fi of its own, and the phone sets up Wi-Fi, name and password. You build it yourself, see the installation guide.
- Raspberry Pi and other Linux computers: the setup assistant and Settings show the sound cards by what they are (headphone jack, HDMI, USB, HAT) and play a short test tone on each before you choose one. A card in use by PipeWire or PulseAudio and a missing card are explained.
- Spotify is now part of the package for any Linux; Debian has none, and nobody has to build it any more.
- Alarms: move the next alarm just this once, for example an hour later tomorrow. The buttons are on the overview; the weekly plan stays as it is.
- Voice timers: a timer set by voice through Home Assistant ("set a timer for 10 minutes") is now a Leuchtfeuer timer. It shows in the timer list and rings on the speaker, also when Home Assistant is gone by then. Pausing, adding time and cancelling by voice carry over. Deleting it in Leuchtfeuer silences it, but Home Assistant is not told. At most 50 timers of up to 24 hours.
- Player buttons: pause, resume, previous and next for Bluetooth and web radio, pause and resume for Cast, shown only where they work. Web interface, Home Assistant media player, MQTT and `POST /api/source/control`. Spotify, AirPlay, UPnP, Sendspin, Tidal and Snapcast have none: control them from the playing device.
- Cover art for AirPlay and Spotify, in the web interface and in Home Assistant. For Spotify the speaker fetches the image over https from `i.scdn.co`.
- Harman Kardon Invoke: `flash.sh` guides through backup and flashing. It writes only with a complete, checked backup of this very speaker and compares the result with it. Boot blocks that are right already are left alone, so that a power cut cannot damage them. Not yet run on a real speaker.
- AirPlay 2 on a Raspberry Pi or PC, as a module you build and add yourself: iPhone and Mac then group Leuchtfeuer with HomePods and Apple TVs. See the installation guide.
- Spotify: the overview and `/api/status` now say why the speaker stays silent when Spotify refuses the account or its service is disrupted. Spotify refuses some accounts, especially new ones; Leuchtfeuer cannot change that.
- Update hint: the web interface tells you when a newer release exists, with a link. The speaker asks shrippen.github.io at most once a day; switch it off in Settings > Backup & update or with `LEUCHTFEUER_UPDATE_CHECK=0`.
- Release signing key: installations without one now offer the key that came with their package in Settings > Backup & update; after you confirm it, updates from the web interface work.
- The web interface can be added to the home screen.

#### Improved
- Sendspin (Music Assistant): the connection is now encrypted. The speaker has a new receiver of its own; Music Assistant finds it by itself, shows no "legacy" notice any more, and the title appears under "Now playing". If Music Assistant asks for a pairing code, the Overview shows it.
- Sendspin is now part of the package for any Linux (Raspberry Pi); nothing to download separately.
- Messages from the speaker appear in the language chosen in the web interface. Many were German only.
- Web interface: on devices other than the Invoke, the names of the Invoke's software no longer appear.
- Home Assistant: the light ring command over MQTT checks its values like the web interface does.
- Home Assistant: the timer field over MQTT goes up to 24 hours, like the web interface (was 10).
- Metrics: new `leuchtfeuer_link_connected`. `leuchtfeuer_wamp_connected` and the field `wamp` in `/api/status` still work but are deprecated and go away with 2.0.

#### Fixed
- New installations had no release signing key, so the web interface refused every update. A first installation now sets it.
- Output to another sound card: the choice was stored as the card number, which can change at a restart. It is now stored by the card's name; an existing choice is converted at start.
- A ringing alarm or timer no longer goes silent when you switch the output or a Bluetooth speaker drops out: the tone starts again. "Stop" next to "Now playing" now ends the alarm. A station you start while an alarm rings is no longer replaced by the beeps.
- Alarms with "Fade out" could leave the speaker at volume 0, also for the next alarm. The volume from before now returns, also after snoozing and when a second alarm takes over, and a second "Stop" ends the alarm at once.
- Sleep timer: it now also ends a running briefing, and an alarm that rings then keeps ringing at full volume. Before, both faded out and then went on at full volume.
- An announcement during a conversation with the voice assistant no longer turns the music up again before the conversation ends, and the other way round.
- Home Assistant: the integration names the real device, for example a Raspberry Pi as "Linux (Leuchtfeuer)", no longer every speaker as "Harman Kardon Invoke".
- `install.sh --config`: with a settings file that did not end in a line break, the web password was lost in an update; an own signing key in single quotes was overwritten.
- Alarms and the briefing's "Afterwards" keep their station when you reorder or delete stations. Before, the alarm could play another station. If its station is gone or does not start, the alarm rings with the beeps and the web interface says why. Existing settings are converted. After going back to 1.0.4, or when you copy alarms to a speaker that still runs 1.0.4, alarms with a station play the first station in the list there until you choose again.
- Alarms between 2:00 and 3:00 did not ring on the night summer time begins. They now ring at 3:00. In the doubled hour in October they ring once.
- An alarm whose time passed while the speaker restarted or its clock was set was lost. It now rings up to 30 minutes late.
- The web interface no longer jumps to the top while you scroll or read; on wide windows it did so with every change the speaker reported.
- Voice assistant: any device in the home network could connect and get the sound of the microphone, and Home Assistant was cut off. Microphone and voice timers now go only to the address of your Home Assistant. Name and abilities stay visible to all, so that it is found.
- The web password a first start made up was written to the log in plain text, and from there into the diagnostics package. The setup now shows it once instead, and wherever logs are read it is taken out of the old line.
- The diagnostics package contained the full addresses of calendars, podcasts, stations and text-to-speech, with keys and passwords in them. Now only the server name is left of each address, also in old log lines. When a station does not work, its full address is therefore missing too.
- After five wrong passwords the login was shut for only a minute each time. The wait now doubles, up to one hour, and tries sent at the same moment or from another IPv6 address of the same network no longer get past it.
- Whoever could change settings could have the stored Home Assistant token or MQTT password sent to a computer of their own by changing only the address. If the address points to another computer, the token or password must now be entered again.
- Security update of the Go network library (GO-2026-7051).
- Saving alarms could swap time and weekdays between two alarms when the page shows the cards in several columns.

#### Note
- Speakers without a release signing key cannot install this version from the web interface; the card "Update" in the settings says so. Update once by hand: on the Invoke with `./install.sh --prebuilt`, on other Linux with the install command from the installation guide. Then confirm the key in Settings > Backup & update; later updates work from there. With Tidal Connect on the Invoke, build and run `./install.sh` without `--prebuilt` instead: the release package has no Tidal, and `--prebuilt` removes it.
- Servers that speak only the old, unencrypted Sendspin no longer connect. Update Music Assistant first.
- Voice assistant: if no matching address of Home Assistant is entered, the speaker asks once after the update. Until you choose "Allow" on the overview, the voice assistant is disconnected.
- Raspberry Pi and other Linux: if you installed 1.0.4 or older without a password of your own and still use the one made up then, change it in System > Web password. It is in old logs.
- If you gave away a diagnostics package of 1.0.4 or older and use calendars in the briefing, renew the secret calendar address at your provider. The same goes for passwords and keys in the addresses of stations, podcasts and text-to-speech.
- Without a web password the login stays shut and names the command that sets one. `/api/diag` needs a login; an API key is no longer enough.

All changes: https://github.com/shrippen/leuchtfeuer/compare/v1.0.4...v1.1.0

### Deutsch

Mehrere Lautsprecher spielen als Gruppe dieselbe Musik, ein Befehl bringt Leuchtfeuer auf einen Raspberry Pi, und Durchsagen erreichen jeden Raum. Wecker behalten ihren Sender, klingeln auch in der Nacht der Zeitumstellung und lassen sich auf der Übersicht einmalig verschieben.

#### Neu
- Gruppen: Mehrere Leuchtfeuer spielen gleichzeitig dieselbe Musik. Auswahl unter Geräte > Gruppe; Lautstärke, Wecker und Durchsagen bleiben je Raum. Ein Raspberry Pi braucht dafür `snapclient` und `snapserver` (siehe Installationsanleitung).
- Durchsagen überall: Die Weboberfläche bietet „Hier / Überall“, sobald andere Lautsprecher eingetragen sind, die Home-Assistant-Aktion `leuchtfeuer.announce` hat `everywhere`, API und MQTT nehmen `targets`. Ohne Gleichlauf; ist ein Lautsprecher aus, spielen die anderen trotzdem, und Weboberfläche und API nennen ihn.
- Ein Befehl installiert Leuchtfeuer auf einem Raspberry Pi (ab 2) oder einem anderen Rechner mit Debian ab Version 12: Er wählt und prüft das Paket, fragt nach Name und Soundkarte und installiert alles Nötige. Derselbe Befehl aktualisiert.
- Ein Abbild für den Raspberry Pi, das weder Bildschirm noch Tastatur braucht: Es öffnet ein eigenes WLAN, am Handy richtest du WLAN, Name und Passwort ein. Zum Selbstbauen, siehe Installationsanleitung.
- Raspberry Pi und andere Linux-Rechner: Einrichtungsassistent und Einstellungen zeigen die Soundkarten verständlich (Kopfhörerbuchse, HDMI, USB, HAT) und spielen vor der Wahl auf jeder einen kurzen Testton. Eine von PipeWire oder PulseAudio belegte und eine fehlende Karte werden erklärt.
- Spotify gehört jetzt zum Paket für jedes Linux; Debian hat keines, und niemand muss es mehr selbst bauen.
- Wecker: den nächsten Wecker nur dieses eine Mal verschieben, etwa morgen eine Stunde später. Die Knöpfe stehen auf der Übersicht; der Wochenplan bleibt, wie er ist.
- Sprach-Timer: Ein per Sprache über Home Assistant gestellter Timer („Timer auf 10 Minuten“) ist jetzt ein Leuchtfeuer-Timer. Er steht in der Timer-Liste und klingelt am Lautsprecher, auch wenn Home Assistant dann weg ist. Anhalten, Verlängern und Abbrechen per Sprache werden übernommen. In Leuchtfeuer gelöscht bleibt er still, Home Assistant erfährt davon aber nichts. Höchstens 50 Timer bis 24 Stunden.
- Player-Tasten: Pause, Weiter, Zurück und Nächster bei Bluetooth und Webradio, Pause und Weiter bei Cast, nur wo sie wirken. In Weboberfläche, Home-Assistant-Mediaplayer, MQTT und `POST /api/source/control`. Spotify, AirPlay, UPnP, Sendspin, Tidal und Snapcast haben keine: Sie werden am abspielenden Gerät bedient.
- Titelbilder bei AirPlay und Spotify, in der Weboberfläche und in Home Assistant. Bei Spotify holt der Lautsprecher das Bild per https von `i.scdn.co`.
- Harman Kardon Invoke: `flash.sh` führt durch Sicherung und Flashen. Geschrieben wird nur mit vollständiger, geprüfter Sicherung genau dieses Lautsprechers, danach wird das Ergebnis mit ihr verglichen. Startblöcke, die schon stimmen, bleiben unangetastet, damit ein Stromausfall sie nicht beschädigen kann. Noch nicht an einem echten Lautsprecher gelaufen.
- AirPlay 2 auf Raspberry Pi oder PC, als Modul zum Selbstbauen und Nachrüsten: iPhone und Mac gruppieren Leuchtfeuer dann mit HomePods und Apple TVs. Siehe Installationsanleitung.
- Spotify: Übersicht und `/api/status` nennen jetzt den Grund, wenn der Lautsprecher stumm bleibt, weil Spotify das Konto ablehnt oder der Dienst gestört ist. Manche Konten, vor allem neue, werden abgelehnt; daran kann Leuchtfeuer nichts ändern.
- Update-Hinweis: Die Weboberfläche weist mit Link auf ein neueres Release hin. Der Lautsprecher fragt höchstens einmal am Tag bei shrippen.github.io nach; abschalten unter Einstellungen > Sichern & Update oder mit `LEUCHTFEUER_UPDATE_CHECK=0`.
- Signaturschlüssel: Installationen ohne Schlüssel bieten jetzt unter Einstellungen > Sichern & Update den aus ihrem Paket an; nach der Bestätigung gehen Updates aus der Weboberfläche.
- Die Weboberfläche lässt sich auf den Startbildschirm legen.

#### Verbessert
- Sendspin (Music Assistant): Die Verbindung ist jetzt verschlüsselt. Der Lautsprecher hat dafür einen neuen, eigenen Empfänger; Music Assistant findet ihn von selbst, der „Legacy“-Hinweis entfällt, und der Titel erscheint unter „Läuft gerade“. Fragt Music Assistant nach einem Kopplungscode, zeigt ihn die Übersicht.
- Sendspin gehört jetzt zum Paket für jedes Linux (Raspberry Pi); nichts mehr einzeln zu laden.
- Meldungen des Lautsprechers erscheinen in der Sprache, die in der Weboberfläche gewählt ist. Viele gab es nur auf Deutsch.
- Weboberfläche: Auf anderen Geräten als dem Invoke tauchen die Namen der Invoke-Software nicht mehr auf.
- Home Assistant: Der Leuchtring-Befehl über MQTT prüft seine Werte wie die Weboberfläche.
- Home Assistant: Das Timer-Feld über MQTT reicht bis 24 Stunden, wie die Weboberfläche (bisher 10).
- Messwerte: neu `leuchtfeuer_link_connected`. `leuchtfeuer_wamp_connected` und das Feld `wamp` in `/api/status` gehen weiter, sind aber veraltet und entfallen mit 2.0.

#### Behoben
- Neue Installationen hatten keinen Signaturschlüssel, deshalb lehnte die Weboberfläche jedes Update ab. Die Erstinstallation trägt ihn jetzt ein.
- Ausgabe auf eine andere Soundkarte: Gespeichert wurde die Kartennummer, die beim Neustart wechseln kann. Jetzt wird der Name der Karte gespeichert; eine bestehende Wahl wird beim Start umgestellt.
- Ein klingelnder Wecker oder Timer verstummt nicht mehr, wenn man die Ausgabe wechselt oder ein Bluetooth-Lautsprecher ausfällt: Der Ton beginnt neu. „Stopp“ bei „Läuft“ beendet jetzt den Wecker. Einen Sender, den man während des Klingelns startet, verdrängt der Weckton nicht mehr.
- Wecker mit „Ausblenden“ konnten den Lautsprecher auf Lautstärke 0 zurücklassen, auch für den nächsten Wecker. Jetzt kehrt die Lautstärke von vorher zurück, auch nach dem Schlummern und wenn ein zweiter Wecker übernimmt, und ein zweites „Stopp“ beendet den Wecker sofort.
- Schlummertimer: Er beendet jetzt auch ein laufendes Briefing, und ein Wecker, der dann klingelt, klingelt in voller Lautstärke weiter. Bisher wurden beide leiser und liefen danach in voller Lautstärke weiter.
- Eine Durchsage während eines Gesprächs mit dem Sprachassistenten macht die Musik nicht mehr wieder laut, bevor das Gespräch endet, und umgekehrt.
- Home Assistant: Die Integration nennt das tatsächliche Gerät, einen Raspberry Pi etwa als „Linux (Leuchtfeuer)“, nicht mehr jeden Lautsprecher als „Harman Kardon Invoke“.
- `install.sh --config`: Mit einer Einstellungsdatei ohne Zeilenumbruch am Ende ging beim Update das Web-Passwort verloren; ein eigener Signaturschlüssel in einfachen Anführungszeichen wurde überschrieben.
- Wecker und „Danach“ im Briefing behalten ihren Sender, wenn man Sender umsortiert oder löscht. Bisher konnte der Wecker einen anderen Sender spielen. Fehlt der Sender oder startet er nicht, klingelt der Wecker mit dem Weckton, und die Weboberfläche sagt, warum. Vorhandene Einstellungen werden umgestellt. Nach einer Rückkehr auf 1.0.4, oder wenn man Wecker auf einen Lautsprecher mit 1.0.4 kopiert, spielen Wecker mit Sender dort den ersten der Liste, bis man neu wählt.
- Wecker zwischen 2:00 und 3:00 Uhr klingelten in der Nacht der Umstellung auf Sommerzeit nicht. Sie klingeln jetzt um 3:00. In der doppelten Stunde im Oktober klingeln sie einmal.
- Ein Wecker, dessen Zeit während eines Neustarts oder beim Stellen der Uhr verging, fiel aus. Er klingelt jetzt bis zu 30 Minuten verspätet.
- Die Weboberfläche springt beim Blättern und Lesen nicht mehr nach oben; in breiten Fenstern tat sie das bei jeder Änderung, die der Lautsprecher meldete.
- Sprachassistent: Jedes Gerät im Heimnetz konnte sich verbinden und bekam den Ton des Mikrofons, Home Assistant wurde dabei getrennt. Mikrofon und Sprach-Timer gibt es jetzt nur noch für die Adresse deines Home Assistant. Name und Fähigkeiten bleiben für alle sichtbar, damit es den Lautsprecher findet.
- Das beim ersten Start erzeugte Web-Passwort stand im Klartext im Protokoll und kam von dort ins Diagnosepaket. Jetzt zeigt es die Einrichtung einmal an, und wo Protokolle gelesen werden, ist es aus der alten Zeile entfernt.
- Das Diagnosepaket enthielt die vollständigen Adressen von Kalendern, Podcasts, Sendern und Sprachausgabe, samt Schlüsseln und Passwörtern darin. Jetzt bleibt von jeder Adresse nur der Rechnername, auch in alten Protokollzeilen. Spielt ein Sender nicht, fehlt damit auch seine ganze Adresse.
- Nach fünf falschen Passwörtern war die Anmeldung immer nur eine Minute gesperrt. Die Sperre verdoppelt sich jetzt, höchstens auf eine Stunde, und gleichzeitige Versuche oder eine andere IPv6-Adresse im selben Netz umgehen sie nicht mehr.
- Wer Einstellungen ändern durfte, konnte sich das gespeicherte Token von Home Assistant oder das MQTT-Passwort an einen eigenen Rechner schicken lassen, indem er nur die Adresse änderte. Zeigt die Adresse auf einen anderen Rechner, muss das Token oder Passwort jetzt neu eingegeben werden.
- Sicherheitsupdate der Go-Netzwerkbibliothek (GO-2026-7051).
- Beim Speichern konnten Uhrzeit und Wochentage zwischen zwei Weckern vertauscht werden, wenn die Seite die Karten in mehreren Spalten zeigt.

#### Hinweis
- Lautsprecher ohne Signaturschlüssel können diese Version nicht über die Weboberfläche installieren; die Karte „Update“ in den Einstellungen sagt es. Aktualisiere einmal von Hand: am Invoke mit `./install.sh --prebuilt`, auf anderem Linux mit dem Installationsbefehl aus der Installationsanleitung. Bestätige danach den Schlüssel unter Einstellungen > Sichern & Update; spätere Updates gehen dann von dort. Mit Tidal Connect auf dem Invoke stattdessen bauen und `./install.sh` ohne `--prebuilt` ausführen: Das Release-Paket enthält kein Tidal, und `--prebuilt` entfernt es.
- Server, die nur das alte, unverschlüsselte Sendspin sprechen, verbinden sich nicht mehr. Aktualisiere zuerst Music Assistant.
- Sprachassistent: Ist keine passende Adresse von Home Assistant eingetragen, fragt der Lautsprecher nach dem Update einmal nach. Bis du auf der Übersicht „Erlauben“ wählst, ist der Sprachassistent getrennt.
- Raspberry Pi und anderes Linux: Wer 1.0.4 oder älter ohne eigenes Passwort installiert hat und noch das damals erzeugte nutzt, sollte es unter System > Web-Passwort ändern. Es steht in alten Protokollen.
- Wer ein Diagnosepaket von 1.0.4 oder älter weitergegeben hat und Kalender im Briefing nutzt, sollte die geheime Kalenderadresse beim Anbieter erneuern. Dasselbe gilt für Passwörter und Schlüssel in den Adressen von Sendern, Podcasts und Sprachausgabe.
- Ohne Web-Passwort bleibt die Anmeldung zu und nennt den Befehl, der eines setzt. `/api/diag` braucht eine Anmeldung; ein API-Schlüssel reicht nicht mehr.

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
