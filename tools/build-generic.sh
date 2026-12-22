#!/usr/bin/env bash
# Baut die eigenen Programme für das Zielgerät "generic" (beliebiges Linux): leuchtfeuerd, castrecv, btagent, sendspin-player,
# librespot (Debian hat kein Paket) und die Plugins der Tonkette. Musikdienste anderer Projekte (shairport-sync, gmediarender,
# snapclient) kommen dort aus den Paketen des Systems (Kopfzeile "# requires:" der Dienste).
#   tools/build-generic.sh [amd64|arm64|armv7]   -> build/generic-<arch>/   (Vorgabe: Architektur dieses Rechners)
# C-Compiler: CC, sonst cc (amd64), aarch64-linux-gnu-gcc (arm64), arm-linux-gnueabihf-gcc (armv7).
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd)
# Vorgabe nach dem System, nicht nach dem Kernel: 32-Bit-Raspberry-Pi-OS läuft mit 64-Bit-Kernel
host=$(dpkg --print-architecture 2>/dev/null || uname -m)
arch=${1:-$(case $host in amd64|x86_64) echo amd64 ;; arm64|aarch64) echo arm64 ;; armhf|armv7l) echo armv7 ;; *) echo "$host" ;; esac)}
case $arch in
  amd64) goarch=amd64; cc=${CC:-cc}; cflags="" ;;
  arm64) goarch=arm64; cc=${CC:-aarch64-linux-gnu-gcc}; cflags="" ;;
  armv7) goarch=arm; cc=${CC:-arm-linux-gnueabihf-gcc}; cflags="-mfpu=neon" ;;
  *) echo "Architektur $arch unbekannt (amd64, arm64, armv7)" >&2; exit 2 ;;
esac
out=$here/build/generic-$arch
mkdir -p "$out"
ver=$(git -C "$here" describe --tags --always --dirty 2>/dev/null || echo dev)
for m in leuchtfeuerd castrecv btagent; do
  (cd "$here/src/$m" && CGO_ENABLED=0 GOOS=linux GOARCH=$goarch GOARM=7 go build -trimpath -ldflags "-s -w -X main.version=$ver" -o "$out/$m" .)
done
if grep -aq "LEUCHTFEUER-DEMO-BUILD" "$out/leuchtfeuerd"; then
  rm -f "$out/leuchtfeuerd"; echo "FEHLER: Demo-Code im Release-Programm - abgebrochen" >&2; exit 1
fi
# shellcheck disable=SC2086
"$cc" -shared -fPIC -O2 -Wall -Wextra -o "$out/leuchtfeuer-viz-tap.so" "$here/device/src/leuchtfeuer-viz-tap.c"
# shellcheck disable=SC2086
"$cc" -shared -fPIC -O2 $cflags -Wall -Wextra -o "$out/leuchtfeuer-eq.so" "$here/device/src/leuchtfeuer-eq.c" -lm
sh "$here/device/src/build-pipe.sh" "$cc" "$out/leuchtfeuer-pipe.so"
# Empfänger (dauert Minuten); NO_RECEIVERS=1 lässt sie weg, nur für Tests (auch targets/generic/assemble.sh)
[ "${NO_RECEIVERS:-0}" = 1 ] || { "$here/tools/build-sendspin.sh" "$arch" "$out"; "$here/tools/build-librespot.sh" "$arch" "$out"; }
file "$out"/* 2>/dev/null || ls -la "$out"
