#!/bin/sh
# Jede Datei der Pakete (invoke, generic), wie scripts/assemble.sh sie zusammenstellt, muss ein Update aus der
# Weboberfläche annehmen (allowedUpdatePath in src/leuchtfeuerd/update.go). Programme sind Attrappen.
#   sh tests/update_paths_test.sh
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
mkdir -p "$T/repo"
cp -r "$ROOT/scripts" "$ROOT/device" "$ROOT/targets" "$T/repo/"
cd "$T/repo"
touch_x(){ for f in "$@"; do mkdir -p "$(dirname "$f")"; echo x > "$f"; done; }
touch_x build/dropbear/dropbearmulti build/librespot/librespot build/gmrender/gmediarender \
  build/sendspin/sendspin-player build/castrecv/castrecv build/btagent/btagent build/leuchtfeuerd/leuchtfeuerd \
  build/shairport/shairport-sync build/snapclient/snapclient \
  build/bluez/bluetoothd build/bluez/bluealsa build/bluez/bluealsa-aplay build/bluez/hciconfig build/bluez/hcitool \
  build/bluez/lib/libsbc.so.1 build/bluez/libasound_module_pcm_bluealsa.so \
  build/viztap/leuchtfeuer-viz-tap.so build/viztap/leuchtfeuer-eq.so \
  build/generic-amd64/leuchtfeuerd build/generic-amd64/castrecv build/generic-amd64/btagent \
  build/generic-amd64/leuchtfeuer-viz-tap.so build/generic-amd64/leuchtfeuer-eq.so
chmod +x build/generic-amd64/*
bash scripts/assemble.sh "$T/invoke" --target invoke >/dev/null
bash scripts/assemble.sh "$T/generic" --target generic --arch amd64 >/dev/null
: > "$T/list"
for p in invoke generic; do (cd "$T/$p" && find . -type f) >> "$T/list"; done
cd "$ROOT/src/leuchtfeuerd"
LEUCHTFEUER_PACKAGE_LIST="$T/list" go test -count=1 -run TestPackageFilesAllowed .
