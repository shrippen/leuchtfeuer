#!/usr/bin/env bash
# Builds all programs for the Invoke (ARMv7) into build/. Needs Docker (toolchains for glibc 2.23 and musl),
# Go >= 1.22 (castrecv, btagent), cmake, make and python3 (sendspin-player), curl, git. 20-60 minutes depending on the computer; finished parts are skipped
# (--force rebuilds). / Baut alle Programme für den Invoke (ARMv7) nach build/.
#
#   ./build.sh [--force] [--no-tidal]
#
# Result: build/dropbear, librespot, gmrender, sendspin, castrecv, btagent, bluez, shim, leuchtfeuerd, shairport, snapclient,
# viztap (LADSPA plugins), (tidal). A signed release package for web updates: tools/make-release.sh
set -euo pipefail
cd "$(dirname "$0")"
. scripts/lib.sh
force=0; tidal=1
for a in "$@"; do
  case $a in
    --force) force=1 ;;
    --no-tidal) tidal=0 ;;
    -h|--help) sed -n '2,10p' "$0"; exit 0 ;;
    *) echo "unknown option: $a" >&2; exit 2 ;;
  esac
done
for c in docker go cmake make python3 curl git file; do command -v $c >/dev/null || die "$c is missing" "$c fehlt"; done

step(){ # step <Name> <Ergebnisdatei> <Skript> [Angaben ...]
  local name=$1 result=$2; shift 2
  if [ $force = 0 ] && [ -e "$result" ]; then ok "$name: already built ($result)" "$name: schon gebaut ($result)"; return; fi
  say "$name ..." "$name ..."; "$@"
}
step "dropbear (SSH)"         build/dropbear/dropbearmulti    tools/build-dropbear.sh
step "librespot (Spotify)"    build/librespot/librespot       tools/build-librespot.sh
step "gmrender (UPnP/DLNA)"   build/gmrender/gmediarender     tools/build-gmrender.sh
step "sendspin-player"        build/sendspin/sendspin-player.commit tools/build-sendspin.sh armv7 build/sendspin
step "castrecv (Cast)"        build/castrecv/castrecv         tools/build-castrecv.sh
step "btagent"                build/btagent/btagent           tools/build-btagent.sh
step "BlueZ + bluez-alsa"     build/bluez/bluetoothd          tools/build-bluez.sh
step "avahi-Shim"             build/shim/avahi-user-shim.so   tools/build-shim.sh
step "leuchtfeuerd (Web, Wecker, ...)" build/leuchtfeuerd/leuchtfeuerd        tools/build-leuchtfeuerd.sh
step "shairport-sync (AirPlay)" build/shairport/shairport-sync tools/build-shairport.sh
step "Snapcast (Client, Server)" build/snapclient/snapserver     tools/build-snapclient.sh
step "Tonkette (Abgriff, Klang, Gruppen)" build/viztap/leuchtfeuer-pipe.so tools/build-viztap.sh
if [ $tidal = 1 ]; then
  step "Tidal-Connect-Bündel" build/tidal/bin/tidal_connect_application tools/build-tidal-bundle.sh
fi
info "Done. Next: ./install.sh" "Fertig. Weiter mit ./install.sh"
