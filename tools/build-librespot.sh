#!/usr/bin/env bash
# Baut librespot (Spotify Connect) statisch (musl), ohne ALSA: Ausgabe über das subprocess-Backend an das aplay des
# Geräts (Geräte-alsa-lib, dmix "music"). Für den Invoke und, weil Debian kein Paket hat, für generic.
# Patch tools/patches/librespot-fixed-volume.patch: "--volume-ctrl fixed" dämpft gar nicht; die Lautstärke aus der
# Spotify-App setzt leuchtfeuerd (Ereignis volume_changed über --onevent), wie beim Drehrad.
#   tools/build-librespot.sh [amd64|arm64|armv7] [Ziel-Verzeichnis]   -> build/librespot/librespot (Vorgabe: armv7)
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd)
. "$here/tools/docker-run.sh"
arch=${1:-armv7}
out=${2:-$here/build/librespot}
tag=v0.8.0
cflags=""
case $arch in
  amd64) tc=x86_64-linux-musl target=x86_64-unknown-linux-musl ;;
  arm64) tc=aarch64-linux-musl target=aarch64-unknown-linux-musl ;;
  armv7) tc=armv7l-linux-musleabihf target=armv7-unknown-linux-musleabihf cflags="-march=armv7-a -mfpu=neon -mfloat-abi=hard" ;;
  *) echo "Architektur $arch unbekannt (amd64, arm64, armv7)" >&2; exit 2 ;;
esac
mkdir -p "$out"
out=$(cd "$out" && pwd)
tmp=$here/build/librespot-$arch   # eigenes Verzeichnis: drun kopiert es im CI ganz hin und her
mkdir -p "$tmp" "$here/build/cargo-cache"
image=leuchtfeuer-rust-$arch
docker image inspect "$image" >/dev/null 2>&1 || \
  docker build -q -t "$image" --build-arg TC="$tc" --build-arg TARGET="$target" \
    -f "$here/tools/docker/rust-musl.Dockerfile" "$here/tools/docker"
v=${target//-/_}
drun -v "$tmp:/out" -v "$here/build/cargo-cache:/usr/local/cargo/registry" -v "$here/tools/patches:/patches:ro" \
  -e TAG="$tag" -e TARGET="$target" -e "CC_$v=/opt/tc/bin/gcc" -e "AR_$v=/opt/tc/bin/ar" -e "CFLAGS_$v=$cflags" \
  -e "CARGO_TARGET_${v^^}_LINKER=/opt/tc/bin/gcc" "$image" bash -euc '
  cd /tmp && git clone -q --depth 1 --branch "$TAG" https://github.com/librespot-org/librespot.git && cd librespot
  git rev-parse HEAD > /out/source.commit
  git apply /patches/librespot-fixed-volume.patch
  cargo build -q --release --locked --target "$TARGET" \
    --no-default-features --features "rustls-tls-webpki-roots,with-libmdns"
  cp "target/$TARGET/release/librespot" /out/
  /opt/tc/bin/strip /out/librespot
'
cp "$tmp/librespot" "$out/librespot"
file "$out/librespot"; ls -la "$out/librespot"; tee "$out/librespot.commit" < "$tmp/source.commit"
