# Architecture

How this repository is meant to be built. Where the code differs today is listed under
"Known deviations". Change this file in the PR that changes the structure. How the
installed system runs (boot, audio path, services, updates) is described in
`docs/ARCHITECTURE.md`.

## What it does

Leuchtfeuer turns a small computer with a speaker into a smart speaker: audio receivers
(Spotify, AirPlay, Cast, UPnP, Bluetooth and others), web radio, alarms, a morning
briefing, a web interface and Home Assistant. One shared platform runs on every device;
a device adds only what it has (target `invoke`: Harman Kardon Invoke; `generic`: any
Linux).

## Building blocks

| Path | Its one task |
|---|---|
| `src/leuchtfeuerd/` | The service on the speaker, one Go program, one file per topic: alarms and timers (`sched`, `timer`, `sleep`), sources, briefing with calendar, announcements, sound, light ring, voice satellite, other speakers, groups of speakers, updates, backup, HTTPS, access. |
| `src/leuchtfeuerd/web.go`, `mqtt.go`, `bus.go`, `events.go` | The ways in: the HTTP API with the web interface (`web.go` builds the mux; each topic's addresses stand in `<topic>_api.go`), Home Assistant over MQTT, the local bus for the own receivers, the events of foreign receivers. |
| `src/leuchtfeuerd/app.go` | The core's state, the small interfaces it works against (volume, player, LED), web radio (play, stop), the device's buttons (multiple press, button to action), and `Do`, which gives actions a name and runs them through the functions of the topics. |
| `src/leuchtfeuerd/store.go`, `cfg.go` | The settings: the service's own (JSON) and the shell configuration the hook shares. Each section's `check()` sits in the file of its topic; `settings_api.go` maps a section of `PUT /api/settings` to its check. |
| `src/leuchtfeuerd/target.go`, `target_<id>.go` | What a device provides: volume (required), and the extensions buttons, light ring, vendor sounds, sound card help. The only Go files that know a device. |
| `src/leuchtfeuerd/web/` | The web interface in the browser: `app.js` (frame: navigation, header, the tick that calls the open page), `core.js` (shared helpers, state, labels of the sources), `player.js` (the overview's now-playing card: cover art and player buttons), `grid.js` (spreads the cards over the columns), `pages/<page>.js` (one file per page: view, handlers, its own tick, registered in `PAGES`), `lang.js` (the language, before the first drawing), `redraw.js` (updating a view without losing the focus), `lists.js` (editable lists: delete with undo, move), `alarmtext.js` (when an alarm rings, in words), `roomeq.js` (analysis of the room measurement), `dnsfields.js` (the HTTPS fields of each DNS provider, from the service's table), login. `kante/` is a synced copy of the design system, never edited here. |
| `src/castrecv/`, `src/btagent/`, `src/sendspin/` | The own receivers: Cast, the Bluetooth agent (pairing, volume, media keys), and Sendspin for Music Assistant (C++ on the library sendspin-cpp, with its own small client of the local bus in `bus.cpp`). |
| `src/lfbus/`, `src/wamp/`, `src/relsign/` | The client of the local bus; the client for the Invoke's vendor software; signing and checking a release. |
| `device/leuchtfeuer/` | The shared part installed on the device: the hook (services, firewall, logs, updates, watchdog), the audio chain, one start script per receiver in `services/`, update and migration. |
| `device/src/` | The audio plug-ins in C: equalizer, the tap for the visualizer, the output into a pipe for groups, two shims. |
| `targets/<id>/` | The device's part: its hook functions (`target.sh`), audio output, own services, packaging, optional modules (Tidal, AirPlay 2). `generic/image/` is the setup of the Raspberry Pi image, which runs before Leuchtfeuer is installed. |
| `custom_components/leuchtfeuer/` | The Home Assistant integration (installed through HACS). |
| `tools/`, `build.sh`, `scripts/` | Building each program (`build-*.sh`, Docker toolchains), the release package, Kante sync, the structure check (synced copy); assembling and checking an installation; the hidden session for QA rounds (`qa-session.sh`, `qactl.js`); scripts for measurements on a real speaker (`tools/experiments/`, steps in `planung/VERSUCHE.md`). The Invoke's tools for flashing and backup lie here too, beside the shared ones. |
| `flash.sh`, `install.sh`, `uninstall.sh` | Flashing the Invoke step by step with the tools from `tools/` and `scripts/`; installing on and removing from the Invoke over the network. An exception at the top level, where the guides point; `generic` has `targets/generic/setup.sh`, and `docs/get.sh`, the public one-command installer that fetches and checks the package, installs the programs and starts `setup.sh`. |
| `tests/` | Everything that runs without a speaker (`run.sh`); Go tests lie beside their file. |
| `demo/`, `docs/` | The demo world for screenshots; guides, the API, the landing page. |

## Layers

```
 browser (web/)   Home Assistant            castrecv, btagent,  librespot, shairport
      │           (integration)   (MQTT)    sendspin │ local bus      │
      ▼                │            │            ▼                    ▼
   web.go: HTTP API ◄──┘         mqtt.go      bus.go             events.go
      └───────────────────┬─────────┴────────────┴───────────────────┘
                          ▼
   the core: app.go (state, named actions) and one file per topic
                          │                         │
                          ▼                         ▼
   volume, player, LED, clock (interfaces)    store.go, cfg.go (settings)
                          │
                          ▼
   target_<id>.go ─► the device (Invoke: vendor software over src/wamp; generic: ALSA)

 hook.sh ─► services/*.sh (shared) + targets/<id>/ (target.sh, services) ─► the programs
```

- The shared part knows no device. What one device needs stands in `target_<id>.go`
  and `targets/<id>/`; the rest asks the target what it has and shows only that.
  The installer and the flash tools of the Invoke are the exception named above.
- The own receivers talk to the service over the local bus only, so they run on every
  device unchanged. They set the device's volume through the bus, never at a mixer
  or the vendor software.
- The web interface in the browser and the Home Assistant integration know the
  service through the HTTP API in `docs/API.md` only.
- A way in translates and decides nothing. What a step does stands once, in the
  file of its topic (scheduler, announcements; web radio in `app.go`). `Do` gives
  actions a name: it calls these functions and may combine several or choose by
  state (`smart`, `stop_all`). A way in calls `Do` or a topic's function, handles its
  error and adds no step of its own.
- What a setting may be is checked beside the setting, one check per section; every
  way that changes it calls that check. A failed save is logged or reported.
- A list both sides need (action names, the fields of a DNS provider) stands once in
  the service; the browser gets it from the API, and a test holds the copy in the
  Home Assistant integration equal.
- The access to an outside service (Home Assistant, a calendar, a DNS provider) is
  one block each, used by everyone who needs it.
- The core works against the small interfaces and an injected clock, so its rules
  run in tests without a speaker.
- One file per topic. The web interface has one file per page; the page brings its
  own structure, controls and live update.
- Optional things (a receiver, Tidal) are a service or a module of their own that can
  be left out; the web interface is always there.
- Demo code is in the build only with the tag `demo`; the release build stops if it
  finds the demo marker.

## Where new things go

| Change | Touch |
|---|---|
| A new device | `src/leuchtfeuerd/target_<id>.go`, `targets/<id>/`, `docs/TARGETS.md` |
| A new receiver | Its start script in `device/leuchtfeuer/services/` (or `targets/<id>/services/`), `tools/build-<name>.sh` and `build.sh`, the packaging of each target (`targets/<id>/assemble.sh`, `targets/generic/setup.sh`, `install.sh`), its name in `mixer.go`, the audio chain; until they are derived, its labels in `web/core.js`, `web/pages/settings.js` and `custom_components/leuchtfeuer/` |
| A new named action | Its steps in the file of their topic, the action in `Do` and the list of names in `app.go`; `docs/API.md`; until they are derived, the labels in `web/pages/buttons.js` and the lists in `custom_components/leuchtfeuer/` |
| A new setting | `store.go` (field and default), its check, the page in `web/`, `docs/API.md` |
| A new address of the API | Its routes function in `<topic>_api.go`, called from `newMux` in `web.go`; `routes_test.go`; `docs/API.md`; for Home Assistant also `custom_components/leuchtfeuer/api.py` |
| A new source for the briefing | `briefing_fetch.go` (fetching) and `briefing.go` (its text), with a test; its editor in `web/pages/briefing.js`, `docs/API.md` |
| A new DNS provider for HTTPS | `https.go` (a file `dns_<name>.go` where no library has it), with a test |
| Something only the Invoke has | `target_invoke.go`, `targets/invoke/` |
| A design element that is missing | Kante, then `tools/sync-kante.sh`; never `web/kante/` here |
| A release | The steps in `RELEASE.md` |

## Known deviations

- `web.go` still holds the addresses of buttons and actions, services, logs, the light
  ring test, the microphone, Home Assistant options, the network search and the voice
  assistant instead of
  `<topic>_api.go`; `sendspin.go` holds its own.
