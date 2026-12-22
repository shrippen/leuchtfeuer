#!/usr/bin/env bash
# Baut snapclient und snapserver (Snapcast) für den Invoke. Zig übersetzt gegen glibc 2.23, libasound.so.2 kommt vom Gerät:
# In einer Gruppe spielt snapclient direkt über ALSA, nur so gleicht er seinen Takt genau an. Codecs: FLAC und PCM; ohne
# TLS und Avahi. libFLAC und libc++ sind eingebaut, Boost nur als Header.
#   tools/build-snapclient.sh [tag]   -> build/snapclient/snapclient, build/snapclient/snapserver
# Die Prüfsummen unten sind gegen die veröffentlichten Werte der Projekte geprüft (FLAC: SHA256SUMS.txt von xiph,
# alsa-lib: GPG-Signatur des ALSA Release Teams, Zig: Paket "ziglang" auf PyPI). Bei neuen Versionen Version und
# Prüfsumme zusammen anpassen und die Herkunft erneut kontrollieren.
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd)
. "$here/tools/docker-run.sh"
tag=${1:-v0.35.0}
out=$here/build/snapclient
FLAC_VER=1.5.0
FLAC_SHA=f2c1c76592a82ffff8413ba3c4a1299b6c7ab06c734dee03fd88630485c2b920
ALSA_VER=1.2.16.1
ALSA_SHA=f740db7f488255944ffd4428416ee3390a96742856916433df468c281436480e
ZIG_VER=0.17.1
ZIG_WHEEL=59/e3/2a34676370a11c36b7cd04ffb2439c1089c0530cf4b01408c77cf7f8d9c3/ziglang-$ZIG_VER-py3-none-manylinux_2_12_x86_64.manylinux2010_x86_64.musllinux_1_1_x86_64.whl
ZIG_SHA=ea6cc5d87b033cf0aedfbc8f9549a908cae6c50ac31f1698188fa48a74524b54
mkdir -p "$out"
# downloads.xiph.org: Zertifikat im Container unbekannt, darum auf dem Host laden und prüfen
fetch_verified "https://downloads.xiph.org/releases/flac/flac-$FLAC_VER.tar.xz" $FLAC_SHA "$here/build/dl/flac-$FLAC_VER.tar.xz"
fetch_verified "https://www.alsa-project.org/files/pub/lib/alsa-lib-$ALSA_VER.tar.bz2" $ALSA_SHA "$here/build/dl/alsa-lib-$ALSA_VER.tar.bz2"
fetch_verified "https://files.pythonhosted.org/packages/$ZIG_WHEEL" $ZIG_SHA "$here/build/dl/ziglang-$ZIG_VER.whl"
docker image inspect invoke-armv7-musl >/dev/null 2>&1 || \
  docker build -q -t invoke-armv7-musl -f "$here/tools/docker/armv7-musl.Dockerfile" "$here/tools/docker"
drun -v "$out:/out" -v "$here/build/dl:/dl:ro" -e TAG="$tag" -e FLAC_VER=$FLAC_VER -e FLAC_SHA=$FLAC_SHA \
  -e ALSA_VER=$ALSA_VER -e ALSA_SHA=$ALSA_SHA -e ZIG_VER=$ZIG_VER -e ZIG_SHA=$ZIG_SHA invoke-armv7-musl sh -euc '
  apk add --no-cache -q bash cmake git make boost-dev pkgconf xz unzip file binutils >/dev/null
  H=arm-linux-gnueabihf P=/opt/deps Z=/opt/zig
  mkdir -p $P $Z/bin; unzip -q /dl/ziglang-$ZIG_VER.whl -d $Z; chmod +x $Z/ziglang/zig
  wrap(){ printf "#!/bin/sh\nexec $Z/ziglang/zig %s \"\$@\"\n" "$2" > $Z/bin/$1; chmod +x $Z/bin/$1; }
  wrap cc "cc -target $H.2.23 -mcpu=cortex_a9"; wrap c++ "c++ -target $H.2.23 -mcpu=cortex_a9"; wrap ar ar; wrap ranlib ranlib
  export CC=$Z/bin/cc CXX=$Z/bin/c++ AR=$Z/bin/ar RANLIB=$Z/bin/ranlib CFLAGS=-O2 CXXFLAGS=-O2
  cd /tmp
  tar xf /dl/flac-$FLAC_VER.tar.xz; tar xf /dl/alsa-lib-$ALSA_VER.tar.bz2
  (cd flac-$FLAC_VER && ./configure -q --host=$H --prefix=$P --enable-static --disable-shared --disable-cpplibs --disable-programs \
     --disable-examples --disable-doxygen-docs --disable-ogg >/dev/null && make -s -j$(nproc) >/dev/null && make -s install >/dev/null)
  # nur zum Binden: auf dem Invoke gilt dessen eigene libasound.so.2
  (cd alsa-lib-$ALSA_VER && ./configure -q --host=$H --prefix=$P --disable-python --disable-ucm --disable-topology --disable-old-symbols \
     >/dev/null && make -s -j$(nproc) >/dev/null && make -s install >/dev/null)
  { echo "flac $FLAC_VER $FLAC_SHA"; echo "alsa-lib $ALSA_VER $ALSA_SHA"; echo "zig $ZIG_VER $ZIG_SHA"; } > /out/deps.sha256
  export PKG_CONFIG_PATH=$P/lib/pkgconfig PKG_CONFIG_LIBDIR=$P/lib/pkgconfig
  git clone -q --depth 1 --branch "$TAG" https://github.com/badaix/snapcast.git && cd snapcast
  git rev-parse HEAD > /out/source.commit
  mkdir -p /opt/boost && cp -r /usr/include/boost /opt/boost/   # ohne die musl-Header daneben
  mkdir build && cd build
  cmake .. -DCMAKE_BUILD_TYPE=Release -DCMAKE_SYSTEM_NAME=Linux -DCMAKE_SYSTEM_PROCESSOR=arm \
    -DCMAKE_FIND_ROOT_PATH="$P" -DCMAKE_PREFIX_PATH="$P" -DBoost_INCLUDE_DIR=/opt/boost -DBUILD_SERVER=ON -DBUILD_CLIENT=ON \
    -DBUILD_WITH_SSL=OFF -DBUILD_WITH_ALSA=ON -DBUILD_WITH_FLAC=ON -DBUILD_WITH_AVAHI=OFF -DBUILD_WITH_VORBIS=OFF \
    -DBUILD_WITH_TREMOR=OFF -DBUILD_WITH_OPUS=OFF -DBUILD_WITH_EXPAT=OFF -DBUILD_SHARED_LIBS=OFF -DBUILD_STATIC_LIBS=ON \
    -DCMAKE_C_COMPILER=$CC -DCMAKE_CXX_COMPILER=$CXX -DCMAKE_AR=$AR -DCMAKE_RANLIB=$RANLIB \
    -DCMAKE_EXE_LINKER_FLAGS=-s >/out/cmake.log 2>&1 || { tail -30 /out/cmake.log; exit 1; }
  make -s -j$(nproc) snapclient snapserver >/out/make.log 2>&1 || { tail -40 /out/make.log; exit 1; }
  for p in snapclient snapserver; do
    cp "$(find .. -name $p -type f -perm -u+x | head -n 1)" /out/
    readelf -d /out/$p | grep NEEDED > /out/$p.needed
    # neueste Version, die das Programm von glibc und alsa-lib verlangt
    readelf -V /out/$p | grep -oE "Name: (GLIBC|ALSA)_[0-9.a-z]+" | sort -uV | tail -n 40 > /out/$p.versions
  done
'
file "$out/snapclient" "$out/snapserver"; cat "$out"/snapclient.needed "$out/source.commit"
