# Home Assistant

Leuchtfeuer bringt eine eigene Integration für Home Assistant mit (`custom_components/leuchtfeuer`, ab Home Assistant
2024.11). Sie spricht direkt mit der Web-API des Lautsprechers ([API.md](API.md)) und bekommt Änderungen sofort über den
Ereignisstrom `/api/events` (kein Polling). [English](HOMEASSISTANT.md)

## Installieren

**HACS:** HACS > Integrationen > Menü > *Benutzerdefinierte Repositories* >
`https://github.com/shrippen/leuchtfeuer`, Typ *Integration*. Danach „Leuchtfeuer“ installieren und Home Assistant neu
starten. Die Integration liegt im Repository unter `custom_components/leuchtfeuer`.

**Von Hand:** den Ordner `custom_components/leuchtfeuer` nach `<config>/custom_components/leuchtfeuer` kopieren und Home
Assistant neu starten.

## Einrichten

1. Am Lautsprecher unter **System > API-Schlüssel** einen API-Schlüssel mit Bereich **full** erstellen (`lf_...`). Er wird nur
   einmal angezeigt. Ein Schlüssel mit Bereich `read` wird abgelehnt, weil die Integration auch steuert.
2. Home Assistant findet den Lautsprecher per Zeroconf (`_leuchtfeuer._tcp`) und zeigt ihn unter *Einstellungen > Geräte &
   Dienste* als gefunden an. Nur noch den Schlüssel eingeben.
3. Ohne Erkennung: *Integration hinzufügen > Leuchtfeuer*, Adresse (z. B. `kueche.lan` oder `http://192.168.1.23`) und
   Schlüssel eingeben. HTTPS mit dem selbstsignierten Zertifikat des Lautsprechers geht (`https://...`, ohne
   Zertifikatsprüfung).

Ändert sich die IP-Adresse, übernimmt die Zeroconf-Erkennung die neue Adresse. Wird der Schlüssel gelöscht, fragt Home
Assistant nach einem neuen. Ist der Lautsprecher nicht erreichbar, sind seine Entitäten „nicht verfügbar“; die
Integration verbindet sich selbst wieder (2 bis 60 s Abstand).

## Entitäten

| Entität | Inhalt |
|---|---|
| `media_player` | Zustand (spielt, pausiert, puffert, bereit), Lautstärke, Stumm, Titel/Interpret der aktiven Quelle, Senderliste als Quellen, Stopp, Pause, Weiter, Nächster und Zurück (nur wenn die Quelle es kann, siehe [API](API.md#player-buttons-and-cover-art)), Titelbild (AirPlay, Spotify), Medien durchsuchen (Audio aus den Medienquellen von Home Assistant, dazu die Sender des Lautsprechers ab 1.1.0; sie spielen auch mit `announce` als Radio), `play_media` als Webradio-Stream oder als Durchsage (`announce: true`, z. B. für TTS) |
| `button` | Briefing, Zuhören (Sprachassistent), Alles stoppen, Gong; ab 1.2.0: Gruppe verlassen (nur in einer Gruppe; Gruppen legt nur die Weboberfläche an) |
| `sensor` | SoC-Temperatur, WLAN-Signal (Diagnose), nächster Wecker (Zeitpunkt), aktive Quelle, Sprachassistent (Zustand), zuletzt gehört (Diagnose); ab 1.2.0: Timer (Zahl der laufenden Timer, Namen als Attribut), Gruppe (keine, Leitung, Mitglied; Attribute `leader`, `members`) |
| `switch` | Mikrofon des Sprachassistenten (an = nicht stumm). Ab 1.2.0: je Wecker einer („Wecker <Name>“, ohne eigenen Namen die Uhrzeit; Attribute `time`, `days`, `date` bei einmaligem Wecker; entsteht und verschwindet mit der Weckerliste) und Ruhezeit (Attribute `from`, `to`, `active`) |
| `number` | Schlummertimer in Minuten, 0 = aus (ab 1.2.0) |
| `update` | Hinweis auf eine neue Version, installiert wird am Lautsprecher (ab 1.2.0). Zeigt auch dann „aktuell“, wenn der Hinweis am Lautsprecher ausgeblendet oder abgeschaltet ist |

## Aktionen (Dienste)

Alle mit einem Leuchtfeuer-`media_player` als Ziel, `move_alarm` mit dem Schalter eines Weckers:

- `leuchtfeuer.announce`: Durchsage über der Musik, `url` (auch `media-source://...`) oder `tone` (`chime`, `bell`,
  `beep`), optional `volume` (%). Mit `everywhere: true` spielt sie auch auf allen Lautsprechern, die auf diesem
  eingetragen sind (Weboberfläche > Lautsprecher; ohne Gleichlauf). Nicht erreichte stehen im Protokoll des Lautsprechers.
  Über MQTT dasselbe mit dem Text `{"tone":"bell","targets":["*"]}`.
- `leuchtfeuer.action`: eine Aktion wie bei der Tastenbelegung, z. B. `radio_next`, `sleep_toggle`, `alarm_snooze`
  (Liste in [API.md](API.md#playback-and-control)).
- `leuchtfeuer.briefing`: startet das Briefing.
- `leuchtfeuer.start_timer` (ab 1.2.0): `minutes` (1 bis 1440, auch Kommazahlen), optional `name`.
- `leuchtfeuer.cancel_timers` (ab 1.2.0): bricht alle Timer ab.
- `leuchtfeuer.move_alarm` (ab 1.2.0): verschiebt den Wecker einmalig um `minutes` (-720 bis 720, negativ:
  früher; `0` hebt das auf). Der Wochenplan bleibt. Ziel: der Schalter des Weckers, z. B. `switch.kuche_wecker_arbeit`.

An Lautsprechern vor 1.2.0 fehlen die Wecker-Schalter und damit `move_alarm`; Ruhezeit, Gruppe und Gruppe verlassen
sind nicht verfügbar. Der Update-Hinweis braucht 1.1.0 am Lautsprecher.

```yaml
action: leuchtfeuer.announce
target:
  entity_id: media_player.kuche
data:
  tone: bell
  volume: 40
```

## Verhältnis zur MQTT-Erkennung

Die MQTT-Erkennung (Weboberfläche > Home Assistant) kann parallel laufen. Ihre vier Player-Tasten (Pause, Weiter,
Nächster, Zurück; Thema `leuchtfeuer/<id>/control/set`) sind nur verfügbar, wenn die Quelle im Vordergrund sie kann. Sie liefert einzelne
Entitäten (Lautstärke als Zahl, Leuchtring als Licht und Tasten-Ereignisse – nur bei Geräten, die sie haben –, Timer ...) und braucht einen MQTT-Broker. Diese
Integration braucht keinen Broker und bringt einen echten `media_player`: TTS und Durchsagen aus Automationen,
Medienbrowser, Senderauswahl und die Media-Karte im Dashboard. Wer beides nutzt, bekommt zwei Geräte für denselben
Lautsprecher.

## Sprachassistent (Wyoming)

Der Sprach-Satellit ist davon getrennt. Sobald der Sprachassistent am Lautsprecher eingeschaltet ist, meldet er sich per
Zeroconf als `_wyoming._tcp` (Port 10700). In Home Assistant die gefundene Integration **Wyoming Protocol** hinzufügen
(oder von Hand: Adresse des Lautsprechers, Port 10700) und dem Satelliten unter *Einstellungen > Sprachassistenten* eine
Assist-Pipeline zuweisen.

Das Wyoming-Protokoll kennt keine Anmeldung, darum nimmt der Lautsprecher nur die Adresse von Home Assistant an,
eingetragen unter *Sprachassistent* oder unter *Home Assistant für den Lautsprecher*. Verbindet sich eine andere, weist er
sie ab und fragt in der Weboberfläche (Übersicht und Home Assistant), ob das dein Home Assistant ist. Gib nur frei, wenn
die Adresse stimmt: Wer freigegeben ist, hört das Mikrofon. Stehen in beiden Feldern
verschiedene Rechner, dürfen beide. Bekommt Home Assistant eine neue Adresse, fragt der
Lautsprecher wieder; eine feste Adresse im Router erspart das.

Die Sensoren „Sprachassistent“ und „Zuletzt gehört“ sowie der Mikrofon-Schalter dieser
Integration zeigen bzw. steuern seinen Zustand.

Per Sprache gestellte Timer („Timer auf 10 Minuten“) sind gewöhnliche Leuchtfeuer-Timer: Sie stehen in der Timer-Liste
und klingeln nach der Uhr des Lautsprechers, auch wenn die Verbindung zu Home Assistant dann fehlt. Anhalten, Fortsetzen,
Verlängern, Kürzen und Abbrechen per Sprache werden übernommen; was Home Assistant während einer getrennten Verbindung
ändert, kommt nicht an. In Leuchtfeuer gelöschte Timer klingeln nicht, laufen in Home Assistant aber weiter. Der Lautsprecher
führt höchstens 50 Timer bis 24 Stunden; einen längeren oder darüber hinaus verlängerten übernimmt er nicht (Hinweis im
Protokoll).
