#!/bin/sh
# Jede Datei der Pakete (invoke, generic), wie scripts/assemble.sh sie zusammenstellt, muss ein Update aus der
# Weboberfläche annehmen (allowedUpdatePath in src/leuchtfeuerd/update.go). Programme sind Attrappen.
#   sh tests/update_paths_test.sh
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
mkdir -p "$T/repo"
cp -r "$ROOT/scripts" "$ROOT/device" "$ROOT/targets" "$T/repo/"
mkdir "$T/repo/docs" && cp "$ROOT/docs/release-key.pub" "$T/repo/docs/"
cd "$T/repo"
touch_x(){ for f in "$@"; do mkdir -p "$(dirname "$f")"; echo x > "$f"; done; }
touch_x build/dropbear/dropbearmulti build/librespot/librespot build/gmrender/gmediarender \
  build/sendspin/sendspin-player build/castrecv/castrecv build/btagent/btagent build/leuchtfeuerd/leuchtfeuerd \
  build/shairport/shairport-sync build/snapclient/snapclient build/snapclient/snapserver \
  build/bluez/bluetoothd build/bluez/bluealsa build/bluez/bluealsa-aplay build/bluez/hciconfig build/bluez/hcitool \
  build/bluez/lib/libsbc.so.1 build/bluez/libasound_module_pcm_bluealsa.so \
  build/viztap/leuchtfeuer-viz-tap.so build/viztap/leuchtfeuer-eq.so build/viztap/leuchtfeuer-pipe.so \
  build/generic-amd64/leuchtfeuerd build/generic-amd64/castrecv build/generic-amd64/btagent build/generic-amd64/sendspin-player \
  build/generic-amd64/librespot \
  build/generic-amd64/leuchtfeuer-viz-tap.so build/generic-amd64/leuchtfeuer-eq.so build/generic-amd64/leuchtfeuer-pipe.so
chmod +x build/generic-amd64/*
bash scripts/assemble.sh "$T/invoke" --target invoke >/dev/null
bash scripts/assemble.sh "$T/generic" --target generic --arch amd64 >/dev/null
# Prüfschlüssel: als Datei in beiden Paketen (für die Bestätigung in der Weboberfläche), in der Vorlage eingetragen
KEY=$(grep -v '^#' docs/release-key.pub | head -n 1)
for p in invoke generic; do
  [ "$(cat "$T/$p/lib/release-key.pub")" = "$KEY" ] || { echo "FEHLER $p: lib/release-key.pub fehlt"; exit 1; }
done
grep -qx "UPDATE_PUBKEY=\"$KEY\"" "$T/generic/config.example" || { echo "FEHLER config.example ohne Prüfschlüssel"; exit 1; }
: > "$T/list"
for p in invoke generic; do (cd "$T/$p" && find . -type f) >> "$T/list"; done
# Jede Zeile der .remove beider Pakete muss die Go-Prüfung und removelist (apply-update.sh) passieren
: > "$T/remove"
for p in invoke generic; do cat "$T/$p/.remove" >> "$T/remove"; done
sed -n '/^removelist(){/,/^}/p' "$ROOT/device/leuchtfeuer/apply-update.sh" > "$T/removelist.sh"
log(){ echo "$*"; }
. "$T/removelist.sh"
cp "$T/remove" "$T/.remove"
(cd "$T" && removelist > "$T/kept" 2>&1)
[ "$(grep -c . "$T/remove")" = "$(grep -c '^\./' "$T/kept")" ] || { echo "FEHLER removelist überspringt Zeilen der .remove:"; grep -v '^\./' "$T/kept"; exit 1; }
cd "$ROOT/src/leuchtfeuerd"
LEUCHTFEUER_REMOVE_LIST="$T/remove" LEUCHTFEUER_PACKAGE_LIST="$T/list" go test -count=1 -run "TestPackageFilesAllowed|TestPackageRemoveAllowed" .
