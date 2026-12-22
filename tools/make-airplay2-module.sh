#!/usr/bin/env bash
# Baut das AirPlay-2-Modul für das Zielgerät "generic" (Debian und Raspberry Pi OS ab 12):
#   tools/make-airplay2-module.sh [amd64|arm64|armv7]   -> dist/leuchtfeuer-airplay2-<Version>-<arch>.tar.gz (+ .sha256)
# Installieren: sudo sh /opt/leuchtfeuer/setup.sh --module leuchtfeuer-airplay2-*.tar.gz; entfernen: --remove-module airplay2.
# Inhalt: shairport-sync mit AirPlay 2 (liegt in bin/ und geht damit dem Paket des Systems vor), nqptp (Uhrenabgleich mit
# den anderen AirPlay-2-Geräten) und dessen Dienst aus targets/generic/modules/airplay2.
# Fest eingebunden ist, was sich zwischen den Debian-Ausgaben ändert (FFmpeg, OpenSSL, libplist, libgcrypt, …), FFmpeg nur
# mit den Dekodern, die AirPlay schickt. Vom System kommen glibc, ALSA und Avahi. Sicherheitsupdates der
# eingebundenen Teile kommen nur mit einem neuen Modul: die von Debian bei jedem Bau, FFmpeg, libplist, shairport-sync und
# nqptp mit den Fassungen hier.
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd)
. "$here/tools/docker-run.sh"
SHAIRPORT_TAG=5.6.3
SHAIRPORT_COMMIT=7ce90d89529dd760488f20592a7cbff626672f6c
NQPTP_TAG=1.2.9
NQPTP_COMMIT=ab8fb67483411640fd7f1e193889482f2421c37c
FFMPEG_VER=9.1
FFMPEG_SHA=1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433   # Signatur von ffmpeg.org geprüft
LIBPLIST_TAG=2.7.0          # Debian liefert sie nicht zum festen Einbinden
LIBPLIST_COMMIT=cf5897a71ea412ea2aeb1e2f6b5ea74d4fabfd8c
arch=${1:-arm64}
case $arch in
  amd64) deb=amd64; triplet=x86_64-linux-gnu; ffarch=x86_64 ;;
  arm64) deb=arm64; triplet=aarch64-linux-gnu; ffarch=aarch64 ;;
  armv7) deb=armhf; triplet=arm-linux-gnueabihf; ffarch=arm ;;
  *) echo "Architektur $arch unbekannt (amd64, arm64, armv7)" >&2; exit 2 ;;
esac
out=$here/build/airplay2-$arch
mkdir -p "$out"
fetch_verified https://ffmpeg.org/releases/ffmpeg-$FFMPEG_VER.tar.xz $FFMPEG_SHA "$here/build/dl/ffmpeg-$FFMPEG_VER.tar.xz"
img=leuchtfeuer-bookworm-$deb
# jedes Mal frisch: Daraus kommen die eingebundenen Bibliotheken, ein altes Image brächte alte Lücken mit
docker build -q --pull --no-cache -t "$img" --build-arg ARCH=$deb -f "$here/tools/docker/bookworm-cross.Dockerfile" "$here/tools/docker"

drun -v "$here/build/dl:/dl:ro" -v "$out:/out" -e H=$triplet -e FFARCH=$ffarch -e FFMPEG_VER=$FFMPEG_VER \
  -e SHAIRPORT_TAG=$SHAIRPORT_TAG -e SHAIRPORT_COMMIT=$SHAIRPORT_COMMIT -e NQPTP_TAG=$NQPTP_TAG -e NQPTP_COMMIT=$NQPTP_COMMIT \
  -e LIBPLIST_TAG=$LIBPLIST_TAG -e LIBPLIST_COMMIT=$LIBPLIST_COMMIT \
  "$img" bash -euc '
  export PKG_CONFIG_LIBDIR=/opt/st/lib/pkgconfig:/usr/lib/$H/pkgconfig:/usr/share/pkgconfig
  L=/usr/lib/$H
  # ohne die .so-Verweise bindet der Linker diese Bibliotheken fest ein
  rm -f $L/lib{sodium,gcrypt,gpg-error,ssl,crypto,uuid,popt,config}.so
  src(){ # <Adresse> <Tag> <Commit>
    git -c advice.detachedHead=false clone -q --depth 1 --branch "$2" "$1" "/tmp/${1##*/}" && cd "/tmp/${1##*/}"
    [ "$(git rev-parse HEAD)" = "$3" ] || { echo "FEHLER: $1 $2 ist nicht mehr $3" >&2; exit 1; }
    autoreconf -fi >/dev/null 2>&1
  }

  cd /tmp && tar -xJf /dl/ffmpeg-$FFMPEG_VER.tar.xz && cd ffmpeg-$FFMPEG_VER
  ./configure --prefix=/opt/st --enable-cross-compile --cross-prefix=$H- --arch=$FFARCH --target-os=linux --enable-static --disable-shared \
    --disable-everything --disable-autodetect --disable-programs --disable-doc --disable-network --enable-pic \
    --disable-avfilter --disable-avdevice --disable-swscale \
    --enable-decoder=aac,alac,pcm_s16be >/dev/null
  make -s -j$(nproc) >/dev/null 2>/tmp/ff.log || { tail -n 20 /tmp/ff.log >&2; exit 1; }   # viele Warnungen
  make -s install >/dev/null

  src https://github.com/libimobiledevice/libplist $LIBPLIST_TAG $LIBPLIST_COMMIT
  ./configure -q --host=$H --prefix=/opt/st --enable-static --disable-shared --without-cython --without-tools >/dev/null
  make -s -j$(nproc) >/dev/null && make -s install >/dev/null

  src https://github.com/mikebrady/nqptp $NQPTP_TAG $NQPTP_COMMIT
  ./configure -q --host=$H >/dev/null && make -s -j$(nproc) >/dev/null

  src https://github.com/mikebrady/shairport-sync $SHAIRPORT_TAG $SHAIRPORT_COMMIT
  PKG_CONFIG="pkg-config --static" ./configure -q --host=$H --sysconfdir=/etc --with-airplay-2 --with-alsa --with-avahi --with-ssl=openssl --with-metadata \
    LIBS="-lgpg-error" >/dev/null
  make -s -j$(nproc) >/dev/null

  cp /tmp/nqptp/nqptp /tmp/shairport-sync/shairport-sync /out/
  $H-strip /out/nqptp /out/shairport-sync
  for f in nqptp shairport-sync; do $H-readelf -d /out/$f | sed -n "s/.*NEEDED.*\[\(.*\)\]/\1/p"; done | sort -u > /out/needed.txt
' || exit

# nur was jedes unterstützte System hat, sonst startet das Modul auf dem nächsten Debian nicht mehr
if grep -vE '^(ld-linux.*|lib(c|m|asound|avahi-client|avahi-common|gcc_s)\.so\..*)$' "$out/needed.txt"; then
  echo "FEHLER: unerwartete Bibliotheken (oben)" >&2; exit 1
fi

ver=$(git -C "$here" describe --tags --always --dirty 2>/dev/null || echo dev)
S=$(mktemp -d); trap 'rm -rf "$S"' EXIT
cp -a "$here/targets/generic/modules/airplay2/." "$S/"
install -m 755 "$out/shairport-sync" "$out/nqptp" "$S/bin/"
printf 'name=airplay2\nversion=%s\narch=%s\ncheck=bin/airplay2-check\n' "$ver" "$deb" > "$S/MODULE"
mkdir -p "$here/dist"
pkg=leuchtfeuer-airplay2-$ver-$arch.tar.gz
tar -C "$S" --owner=0 --group=0 -czf "$here/dist/$pkg" .
(cd "$here/dist" && sha256sum "$pkg" > "$pkg.sha256")
ls -la "$here/dist/$pkg"
