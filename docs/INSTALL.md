# Installation guide

Leuchtfeuer runs on any small computer with a speaker: a Raspberry Pi with a sound HAT or a USB DAC, a mini PC on the
hi-fi amplifier, an old laptop. This guide installs it on **any Linux with systemd and ALSA** (target `generic`).
[Deutsch](INSTALL.de.md)

For the **Harman Kardon Invoke** there is a separate guide, because it needs a hardware step first:
**[INVOKE.md](INVOKE.md)**.

## What you need

- **The device:** Linux with systemd and ALSA (Raspberry Pi OS, Debian, Ubuntu, Fedora, Arch, …) on `amd64`, `arm64` or
  `armv7`, with a speaker or amplifier on a sound card (3.5 mm, HDMI, USB DAC, I²S HAT). Network, preferably wired or good
  Wi-Fi.
- **The package:** from the [releases](https://github.com/shrippen/leuchtfeuer/releases); nothing to build.
- **Receivers** come from your distribution (see step 3); Leuchtfeuer brings its web interface, Spotify, Sendspin and Cast receivers and
  Bluetooth agent.

## Raspberry Pi without screen and keyboard

For a Raspberry Pi 2 or newer there is an image: Raspberry Pi OS Lite that sets itself up over the phone.

1. Build it on a Linux PC: `sudo tools/make-pi-image.sh arm64` (Raspberry Pi 3 or newer; `armhf` for the 2). It needs `mtools`,
   `xz` and about 4 GB of space.
2. Write `dist/leuchtfeuer-pi-<version>-arm64.img.xz` to a card of 8 GB or more, e.g. with the
   [Raspberry Pi Imager](https://www.raspberrypi.com/software/) ("Use custom"), and start the Raspberry Pi with it.
3. After about three minutes connect the phone to the Wi-Fi **Leuchtfeuer-XXXX**, password `leuchtfeuer`. The setup page opens by
   itself, otherwise go to `http://10.42.0.1/`. With a network cable open `http://leuchtfeuer.local/` instead.
4. Choose your Wi-Fi, a name and a password for the web interface. The speaker then loads the newest Leuchtfeuer, checks its
   signature and installs it, in about ten minutes; leave the power on until then. Go on at `http://leuchtfeuer.local:8080/`; the sound card is under
   Settings > Output.

- The password of the setup Wi-Fi stands in this guide, so somebody nearby could listen while you type. If that bothers you, use
  a cable, or change it in `leuchtfeuer.txt` on the card before the first start.
- The setup Wi-Fi closes after ten minutes without use and opens again after another try with the known network. Later it
  only comes when the speaker starts and finds no network (new router, moved house), and then the page wants the password of the
  web interface.
- Without a cable, if the installation fails three times, the setup Wi-Fi comes back so that you can choose another network with internet access.
- There is no login over SSH. `user-data` and `network-config` on the card (cloud-init) can set up a user and your Wi-Fi.

## The short way (Debian 12, Raspberry Pi OS 12 or newer)

```sh
curl -fsSL https://shrippen.github.io/leuchtfeuer/get.sh | sudo sh
```

The script picks the package for your device, checks its signature, asks for the name and the sound card, installs the programs
for playback and the receivers, and starts Leuchtfeuer. Run it again to update; settings stay. Then go to
[First start](#4-first-start). To read it first: [get.sh](get.sh). Without questions:
`… | sudo sh -s -- --name Kitchen --card Headphones`.

Steps 1 to 3 are the same by hand, for other distributions too.

## 1. Get the package

On the device, download the newest `leuchtfeuer-<version>-generic-<arch>.tar.gz` and its `.sha256` from the
[releases](https://github.com/shrippen/leuchtfeuer/releases). On Debian and Raspberry Pi OS `dpkg --print-architecture` says
which one: `arm64`, `amd64`, or `armhf` = `armv7`. (`uname -m` misleads: a 32-bit Raspberry Pi OS runs a 64-bit kernel.) Check the download:

```sh
sha256sum -c leuchtfeuer-*-generic-arm64.tar.gz.sha256
```

### Or build it yourself

Needs a 64-bit computer (x86-64 or ARM) with `git`, `curl`, `make`, `cmake`, `python3`, Docker (for librespot),
Go ≥ 1.22 and a C compiler for the device (`cc` for the computer itself, or a cross compiler: `aarch64-linux-gnu-gcc` for
`arm64`, `arm-linux-gnueabihf-gcc` for `armv7`).

```sh
git clone https://github.com/shrippen/leuchtfeuer.git && cd leuchtfeuer
tools/build-generic.sh arm64                         # amd64, arm64 or armv7; without an argument: this computer's architecture
tools/make-release.sh --target generic --arch arm64  # -> dist/leuchtfeuer-<version>-generic-arm64.tar.gz
```

## 2. Install

Unpack the package on the device and run its `setup.sh`:

```sh
mkdir lf && tar -xzf leuchtfeuer-*-generic-arm64.tar.gz -C lf
sudo sh lf/setup.sh --name Kitchen --password 'your web password'
```

`setup.sh` installs to `/opt/leuchtfeuer` (`--dir` changes it), writes the settings file `config` (web interface on port
8080, `--port` changes it; time zone from the system) and enables `leuchtfeuer.service`. Without `--password` it creates a
password and shows it once in the terminal. If you forgot it, or `setup.sh` ran without a terminal:
`sudo sh /opt/leuchtfeuer/setup.sh --password 'new password'` (at least 6 characters).

## 3. Receivers

Leuchtfeuer starts every receiver whose program is installed; the others show up as "not installed". On Debian and
Raspberry Pi OS:

```sh
sudo apt install alsa-utils gstreamer1.0-tools gstreamer1.0-plugins-good gstreamer1.0-plugins-bad gstreamer1.0-alsa
sudo apt install shairport-sync avahi-daemon gmediarender snapclient
```

The first line is for Leuchtfeuer's own playback (web radio, alarms, announcements), the second for the receivers. The
packages of `shairport-sync`, `gmediarender` and `snapclient` start a service of their own; switch it off, Leuchtfeuer
starts the programs itself:

```sh
sudo systemctl disable --now shairport-sync gmediarender snapclient
```

| Receiver | Program | Notes |
|---|---|---|
| Spotify Connect | `librespot`, part of the package | needs Spotify Premium |
| AirPlay 1 | `shairport-sync` | AirPlay 2 as a module, see below |
| UPnP / DLNA | `gmediarender` (gmrender-resurrect) | |
| Snapcast | `snapclient` | off by default; enter the server under Network (`SNAPCAST_SERVER`) |
| Sendspin (Music Assistant) | `sendspin-player`, part of the package | Music Assistant finds the speaker by itself; if not, set `SENDSPIN_SERVER` |
| Cast (for Music Assistant, Home Assistant, VLC) | `castrecv`, part of the package | |
| Bluetooth A2DP | the system's `bluetoothd` and bluez-alsa (`sudo apt install bluez bluez-alsa-utils`) | switch off its own playback (`sudo systemctl disable --now bluealsa-aplay`), then switch Bluetooth on in Settings > Services; Leuchtfeuer adds its agent |

### AirPlay 2 (optional module)

The receiver of Debian and Raspberry Pi OS speaks AirPlay 1: one speaker at a time. With the module an iPhone or a Mac
groups Leuchtfeuer with HomePods, Apple TVs and other AirPlay 2 speakers. It runs on Debian 12 or newer, not on the Invoke.
You build it yourself, on any PC with Docker:

```sh
tools/make-airplay2-module.sh arm64      # or armv7 (32-bit system), amd64 -> dist/leuchtfeuer-airplay2-<version>-arm64.tar.gz
# on the device:
sudo sh /opt/leuchtfeuer/setup.sh --module leuchtfeuer-airplay2-<version>-arm64.tar.gz
sudo sh /opt/leuchtfeuer/setup.sh --remove-module airplay2                # back to AirPlay 1
```

- The module brings [Shairport Sync](https://github.com/mikebrady/shairport-sync) with AirPlay 2 and its clock service
  [nqptp](https://github.com/mikebrady/nqptp). nqptp needs the UDP ports 319 and 320 for itself.
- With `FIREWALL="on"`, AirPlay 2 also needs the ports Linux picks by itself: put `tcp 32768:60999` and `udp 32768:60999`
  into `/opt/leuchtfeuer/ports.local`. That opens every program listening there; take the lines out again with the module.
- FFmpeg, OpenSSL and other libraries are built in, so the system's updates do not reach them. To get them, run
  `git pull` and build and add the module again from time to time.

### Tidal Connect (optional module, ARM only)

Tidal Connect uses the proprietary `tidal_connect_application` of iFi audio with iFi's device certificate (from
[TonyTromp/tidal-connect-docker](https://github.com/TonyTromp/tidal-connect-docker)). It is **not licensed for your
device**, and Tidal may block it any time. That is why it is never part of a package: you build it yourself as a module
and add it only if you want it. The program exists for 32-bit ARM only, so it runs on a Raspberry Pi and similar boards
(also on 64-bit systems via multiarch), not on x86.

```sh
tools/build-tidal-bundle.sh generic && tools/make-tidal-module.sh      # -> dist/leuchtfeuer-tidal-<version>-armhf.tar.gz
# on the device:
sudo sh /opt/leuchtfeuer/setup.sh --module leuchtfeuer-tidal-*-armhf.tar.gz
sudo sh /opt/leuchtfeuer/setup.sh --remove-module tidal                # remove it again
```

The module (about 3.4 MB packed) brings only what current systems lack; the rest comes from the system. If something is
missing, `setup.sh` prints the `apt install` line (on 64-bit with `:armhf`): `libstdc++6 libasound2 libportaudio2
libavahi-client3 zlib1g libogg0`, plus `alsa-utils` and `avahi-daemon`. The speaker then appears in the Tidal app under
its name; Tidal plays into Leuchtfeuer's sound chain like every other source.

The program is from 2019 and expects old interfaces. To keep it as safe as possible, the module replaces what it can:
HTTPS goes through a current curl with mbedTLS, its own TLS uses OpenSSL 1.0.2u from Debian's security updates (SSLv3
stays off), FFmpeg 3.4.13 is built without network and TLS. The program itself cannot be updated; it listens on port
2019/tcp in your network.

### Groups: the same music in several rooms

Several Leuchtfeuer speakers can play the same music at the same time. Every speaker needs `snapclient`, the one that
leads also `snapserver`. Their own system services are not needed and would occupy the sound card:

```sh
sudo apt install snapclient snapserver
sudo systemctl disable --now snapclient snapserver
```

Add the other speakers under **Speakers**, choose them in the card **Group** and press **Play together**. A Raspberry Pi
leads before an Invoke; between equals, the speaker you are using leads.

- What plays on the leading speaker plays on all of them, about one second later. Web radio, Spotify, AirPlay and the
  other sources go to the leading speaker.
- Volume, alarms, timers, announcements and the briefing stay per room. An alarm, a timer or the briefing on the leading
  speaker ends its web radio, and with it the group's; a station after a briefing you started yourself plays in all rooms.
- The other speakers must reach the leading one on TCP port 1714 and on its web interface. The stream is not encrypted.
- The group lasts until you dissolve it or the leading speaker restarts. If the leading speaker is unreachable for a
  minute, the others play on their own again.

## 4. First start

Open `http://<device>:8080/` and sign in. A fresh installation starts with the **setup assistant**: name, sound card (play a test tone on each and choose the one you hear; also later under Settings > Speaker & output), time zone and
public holidays, the place for the weather, a few web radio stations and whether you use Home Assistant. After that the
device appears under its name in Spotify, AirPlay, UPnP apps and Music Assistant.

## Settings

Most things can be set in the web interface. The file `/opt/leuchtfeuer/config` holds what is needed before the web
interface runs:

| Setting | Meaning |
|---|---|
| `ALSA_CARD` | sound card for output and volume (number or name from `aplay -l`) |
| `ALSA_OUTPUT` | set to `"pipewire"` or `"pulse"` when a sound server holds the card (desktop systems); applies to the "Built-in output" only, after a restart |
| `WEB_PORT`, `WEB_TLS` | port of the web interface; HTTPS: `on` (own certificate) or `acme` (Let's Encrypt, `ACME_*`, see `config.example`; also System > HTTPS) |
| `WIFI_IFACE` | network interface (empty = the one of the default route) |
| `SERVICE_<NAME>` | which receivers run (also in Settings > Services) |
| `SNAPCAST_SERVER`, `SENDSPIN_SERVER` | servers when they are not found automatically |
| `FIREWALL` | `on` builds an iptables chain for the switched-on services (off by default) |
| `UPDATE_PUBKEY` | release signing key for updates from the web interface (set on a first installation) |
| `LEUCHTFEUER_UPDATE_CHECK` | `0` switches the update hint off (also in Settings > Backup & update) |

After changing the file: `sudo systemctl restart leuchtfeuer`.

Everything the web interface offers is listed in the [README](../README.md); the HTTP API is in [API.md](API.md), the Home
Assistant integration in [HOMEASSISTANT.md](HOMEASSISTANT.md).

## Update and uninstall

- **Update:** download a newer package and run its `setup.sh` again; settings, keys and pairings stay. With a release signing
  key (`UPDATE_PUBKEY`) Settings > Backup & update can install signed packages and rolls a failing update back by itself.
  An installation without the key offers the one from its package there, with its fingerprint, to confirm.
- **Uninstall:** `sudo sh /opt/leuchtfeuer/setup.sh --uninstall` (settings stay), `--purge` deletes them too.

## Troubleshooting

| Symptom | Check |
|---|---|
| Web interface does not open | `systemctl status leuchtfeuer`; is the port (`WEB_PORT`) taken or blocked by a firewall? |
| A receiver says "not installed" | its program is missing (table in step 3); install it, it starts within 30 s |
| No sound | Settings > Speaker & output: play the test tone and choose the card you hear. No card listed: a HAT needs its `dtoverlay` line in `/boot/firmware/config.txt`, then reboot. `ALSA_CARD` sets the card of the default output and volume. A sound server holds the card: switch the output to "Built-in output", set `ALSA_OUTPUT="pipewire"` (or `"pulse"`) in `config` and restart Leuchtfeuer; if it is already set, choose the card in the sound server |
| Logs | `/opt/leuchtfeuer/log/` and `/opt/leuchtfeuer/hook.log`, or Settings > Services > Log, or `journalctl -u leuchtfeuer` |
| Spotify stays silent, the web interface says the account is not allowed | Spotify refuses some accounts, especially new ones ([librespot #1649](https://github.com/librespot-org/librespot/issues/1649)). Leuchtfeuer cannot change that; use AirPlay or Bluetooth |
| Not found in apps | mDNS between Wi-Fi and LAN (see [INVOKE.md](INVOKE.md#discovery-across-wi-fi--lan), same for every device) |

## Another device with its own hardware

Buttons, a light ring or vendor software are **extensions** of a target. How to add a device (driver in leuchtfeuerd,
hook, audio and package): [TARGETS.md](TARGETS.md).
