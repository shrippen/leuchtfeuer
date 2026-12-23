#!/usr/bin/env bash
# Baut das Abbild für den Raspberry Pi: Raspberry Pi OS Lite, dazu nur die Einrichtung aus targets/generic/image.
#   sudo tools/make-pi-image.sh [arm64|armhf]     -> dist/leuchtfeuer-pi-<Version>-<arch>.img.xz (+ .sha256)
#   IMG=1 lässt das ungepackte Abbild stehen
# Leuchtfeuer selbst ist nicht darin: Der erste Start lädt mit docs/get.sh das neueste Release und prüft dessen Signatur.
# Das Abbild veraltet deshalb nicht mit jedem Release; neu bauen, wenn sich die Einrichtung oder das Raspberry Pi OS ändert.
# Braucht root (Einhängen), mtools, xz, curl.
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd)
. "$here/tools/docker-run.sh"   # fetch_verified
arch=${1:-arm64}
OS_DATE=2026-12-22
case $arch in
  arm64) OS_SHA=3b8aa46f9bbac4bbcf38aeda827e2856c610b293deb283e71a9ed07bcaf592dc ;;
  armhf) OS_SHA=d9ead21a4e8d4109a37811b0a84594fc3c0dc095805943cc6a958d0da79a6dee ;;
  *) echo "Architektur $arch unbekannt (arm64, armhf)" >&2; exit 2 ;;
esac
[ "$(id -u)" = 0 ] || { echo "bitte als root (sudo)" >&2; exit 1; }
command -v mcopy >/dev/null || { echo "mcopy fehlt (Paket mtools)" >&2; exit 1; }
SECTOR=512
MBR_TABLE=446   # erster von vier Einträgen zu 16 Byte; Anfang und Länge in Sektoren ab Byte 8
name=$OS_DATE-raspios-trixie-$arch-lite.img.xz
xz=$here/build/dl/$name
fetch_verified "https://downloads.raspberrypi.com/raspios_lite_$arch/images/raspios_lite_$arch-$OS_DATE/$name" "$OS_SHA" "$xz"

ver=$(git -C "$here" describe --tags --always --dirty 2>/dev/null || echo dev)
mkdir -p "$here/dist"
img=$here/dist/leuchtfeuer-pi-$ver-$arch.img
R=$(mktemp -d); trap 'mountpoint -q "$R" && umount "$R"; rmdir "$R"' EXIT
xz -dc "$xz" > "$img"
part(){ od -An -tu4 -j $((MBR_TABLE + 16 * ($1 - 1) + 8)) -N8 "$img"; }   # <Nummer> -> Anfang Länge
read -r boot _ <<< "$(part 1)"
read -r root rootlen <<< "$(part 2)"

mcopy -o -i "$img@@$((boot * SECTOR))" "$here/targets/generic/image/leuchtfeuer.txt" ::leuchtfeuer.txt
mount -o "loop,offset=$((root * SECTOR)),sizelimit=$((rootlen * SECTOR))" "$img" "$R"
src=$here/targets/generic/image
install -d "$R/usr/lib/leuchtfeuer-setup" "$R/usr/share/leuchtfeuer-setup"
install -m 755 "$src/leuchtfeuer-setup.py" "$here/docs/get.sh" "$R/usr/lib/leuchtfeuer-setup/"
install -m 644 "$src/leuchtfeuer-setup.service" "$R/etc/systemd/system/"
install -m 644 "$src/dnsmasq-hotspot.conf" "$R/etc/NetworkManager/dnsmasq-shared.d/leuchtfeuer.conf"
# Aussehen der Einrichtungsseite: dieselben Dateien wie die Weboberfläche
(cd "$here/src/leuchtfeuerd/web" && tar -cf - --owner=0 --group=0 app.css favicon.svg kante) | tar -C "$R/usr/share/leuchtfeuer-setup" -xf -
ln -s ../leuchtfeuer-setup.service "$R/etc/systemd/system/multi-user.target.wants/leuchtfeuer-setup.service"
echo leuchtfeuer > "$R/etc/hostname"
sed -i 's/^127\.0\.1\.1.*/127.0.1.1\tleuchtfeuer/' "$R/etc/hosts"
umount "$R"

if [ -n "${IMG:-}" ]; then echo "$img"; exit 0; fi
xz -T0 -f "$img"
(cd "$here/dist" && sha256sum "$(basename "$img").xz" > "$(basename "$img").xz.sha256")
ls -la "$img.xz"
