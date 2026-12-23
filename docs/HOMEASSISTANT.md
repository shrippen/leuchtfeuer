# Home Assistant

Leuchtfeuer has its own integration for Home Assistant (`custom_components/leuchtfeuer`, Home Assistant 2024.11 or
newer). It talks to the speaker's web API ([API.md](API.md)) and gets changes at once over the event stream
`/api/events` (no polling). [Deutsch](HOMEASSISTANT.de.md)

## Install

**HACS:** HACS > Integrations > menu > *Custom repositories* >
`https://github.com/shrippen/leuchtfeuer`, type *Integration*. Then install "Leuchtfeuer" and restart Home Assistant.
The integration is in the repository under `custom_components/leuchtfeuer`.

**By hand:** copy the folder `custom_components/leuchtfeuer` to `<config>/custom_components/leuchtfeuer` and restart
Home Assistant.

## Set up

1. On the speaker, create an API key with scope **full** under **System > API keys** (`lf_...`). It is shown only once. A
   key with scope `read` is rejected, because the integration also controls.
2. Home Assistant finds the speaker by Zeroconf (`_leuchtfeuer._tcp`) and shows it under *Settings > Devices &
   services* as discovered. Just enter the key.
3. Without discovery: *Add integration > Leuchtfeuer*, enter the host (e.g. `kitchen.lan` or `http://192.168.1.23`) and
   the key. HTTPS with the speaker's self-signed certificate works (`https://...`, without certificate check).

If the IP address changes, Zeroconf discovery takes over the new one. If the key is deleted, Home Assistant asks for a
new one. While the speaker is unreachable, its entities are "unavailable"; the integration reconnects by itself (every 2
to 60 s).

## Entities

| Entity | Content |
|---|---|
| `media_player` | State (playing, paused, buffering, idle), volume, mute, title/artist of the active source, station list as sources, stop, pause, resume, next and previous (only if the source can, see [API](API.md#player-buttons-and-cover-art)), cover art (AirPlay, Spotify), browse media (audio from Home Assistant's media sources, and the speaker's stations, from 1.1.0; they play as radio, also with `announce`), `play_media` as web radio stream or as announcement (`announce: true`, e.g. for TTS) |
| `button` | Briefing, Listen (voice assistant), Stop all, Chime; from 1.2.0: Leave group (only while in one; groups are created in the web interface only) |
| `sensor` | SoC temperature, Wi-Fi signal (diagnostic), Next alarm (time), Active source, Voice assistant (state), Last heard (diagnostic); from 1.2.0: Timers (number of running timers, their names as attribute), Group (none, leader, member; attributes `leader`, `members`) |
| `switch` | Voice microphone (on = not muted). From 1.2.0: one per alarm ("Alarm <name>", without a name of its own its time; attributes `time`, `days`, `date` of a one-time alarm; added and removed with the alarm list) and Quiet hours (attributes `from`, `to`, `active`) |
| `number` | Sleep timer in minutes, 0 = off (from 1.2.0) |
| `update` | Notice of a new version, installing happens on the speaker (from 1.2.0). Also shows "up to date" when the notice is hidden or turned off on the speaker |

## Actions (services)

All take a Leuchtfeuer `media_player` as target, `move_alarm` the switch of an alarm:

- `leuchtfeuer.announce`: announcement over the music, `url` (also `media-source://...`) or `tone` (`chime`, `bell`,
  `beep`), optional `volume` (%). With `everywhere: true` it also plays on all speakers added on this one (web
  interface > Speakers; not in sync). Unreachable ones are listed in the speaker's log. Over MQTT the same with the text
  `{"tone":"bell","targets":["*"]}`.
- `leuchtfeuer.action`: an action as in the button mapping, e.g. `radio_next`, `sleep_toggle`, `alarm_snooze`
  (list in [API.md](API.md#playback-and-control)).
- `leuchtfeuer.briefing`: starts the briefing.
- `leuchtfeuer.start_timer` (from 1.2.0): `minutes` (1 to 1440, decimals allowed), optional `name`.
- `leuchtfeuer.cancel_timers` (from 1.2.0): cancels all timers.
- `leuchtfeuer.move_alarm` (from 1.2.0): moves the alarm once by `minutes` (-720 to 720, negative: earlier; `0`
  undoes it). The weekly plan stays. Target: the switch of the alarm, e.g. `switch.kitchen_alarm_work`.

On a speaker older than 1.2.0 there are no alarm switches, so no `move_alarm`; Quiet hours, Group and Leave group are
unavailable. The update notice needs 1.1.0 on the speaker.

```yaml
action: leuchtfeuer.announce
target:
  entity_id: media_player.kitchen
data:
  tone: bell
  volume: 40
```

## Relation to MQTT discovery

MQTT discovery (web interface > Home Assistant) can run in parallel. Its four player buttons (pause, resume, next,
previous; topic `leuchtfeuer/<id>/control/set`) are only available when the source in front can. It provides separate
entities (volume as a number, light ring as a light and button events – only on devices that have them –, timers ...)
and needs an MQTT broker. This integration needs no broker and brings a real `media_player`: TTS and announcements from
automations, media browser, station selection and the media card on the dashboard. Using both gives you two devices for
the same speaker.

## Voice assistant (Wyoming)

The voice satellite is separate. Once the voice assistant is enabled on the speaker, it announces itself by Zeroconf as
`_wyoming._tcp` (port 10700). In Home Assistant, add the discovered **Wyoming Protocol** integration (or by hand: the
speaker's address, port 10700) and assign an Assist pipeline to the satellite under *Settings > Voice assistants*.

The Wyoming protocol has no login, so the speaker only accepts the address of Home Assistant, entered under *Voice
assistant* or under *Home Assistant for the speaker*. If another address connects, the speaker turns it away and asks in
the web interface (Overview and Home Assistant) whether that is your Home Assistant. Only allow it if the address is
right: whoever is allowed hears the microphone. If the two fields name different machines, both may connect. If Home
Assistant gets a new address, the speaker asks again; a fixed address in the router avoids that.

This integration's sensors "Voice assistant" and "Last heard" and its switch "Voice microphone" show or control its state.

Timers set by voice ("set a timer for 10 minutes") are ordinary Leuchtfeuer timers: they are in the timer list and ring
by the speaker's clock, even if the connection to Home Assistant is gone by then. Pausing, resuming, extending,
shortening and cancelling by voice are taken over; changes Home Assistant makes while disconnected do not arrive. Timers
deleted in Leuchtfeuer do not ring, but keep running in Home Assistant. The speaker holds at most 50 timers of up to 24
hours; it does not take a longer one, or one extended beyond that (note in the log).
