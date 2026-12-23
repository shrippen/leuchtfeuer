#!/usr/bin/env bash
# Baut den Sendspin-Empfänger (src/sendspin auf der offiziellen Bibliothek sendspin-cpp) für jede Architektur auf dem
# eigenen Rechner. Zig übersetzt dabei gegen eine alte glibc, armv7 gegen 2.23: Das Programm läuft so auch auf dem Invoke.
# libc++ ist eingebaut, libasound.so.2 des Geräts lädt das Programm zur Laufzeit.
#   tools/build-sendspin.sh <amd64|arm64|armv7> <Ziel-Verzeichnis>   -> <Ziel-Verzeichnis>/sendspin-player
# Die Prüfsummen von Zig (Paket "ziglang" von PyPI) sind die dort veröffentlichten; bei einer neuen Version anpassen.
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd)
. "$here/tools/docker-run.sh"
arch=${1:?Architektur fehlt (amd64, arm64, armv7)}
out=${2:?Ziel-Verzeichnis fehlt}
TAG=v0.9.5
COMMIT=b95cf854a784ed308b1f8fe9697f414b02768ddd
ZIG=0.17.1
PYPI=https://files.pythonhosted.org/packages
# armv7: Cortex-A9 des Invoke, läuft auch auf jedem Raspberry Pi ab Modell 2
case $arch in
  amd64) target=x86_64-linux-gnu.2.31 cpu=x86_64 proc=x86_64 ;;
  arm64) target=aarch64-linux-gnu.2.31 cpu=generic proc=aarch64 ;;
  armv7) target=arm-linux-gnueabihf.2.23 cpu=cortex_a9 proc=arm ;;
  *) echo "Architektur $arch unbekannt (amd64, arm64, armv7)" >&2; exit 2 ;;
esac
case $(uname -m) in
  x86_64) wheel=59/e3/2a34676370a11c36b7cd04ffb2439c1089c0530cf4b01408c77cf7f8d9c3/ziglang-$ZIG-py3-none-manylinux_2_12_x86_64.manylinux2010_x86_64.musllinux_1_1_x86_64.whl
    sha=ea6cc5d87b033cf0aedfbc8f9549a908cae6c50ac31f1698188fa48a74524b54 ;;
  aarch64) wheel=91/72/bb7c4f098ba3e535fa2ebefd9f26327ba63fb0672562959255cb5dd37aff/ziglang-$ZIG-py3-none-manylinux_2_17_aarch64.manylinux2014_aarch64.musllinux_1_1_aarch64.whl
    sha=b7c5f02fccd40f89b999ee16a1f5ddced56e6182370f8affe494bcf8a28cf07e ;;
  *) echo "Bauen geht nur auf x86_64 oder aarch64" >&2; exit 2 ;;
esac
for c in cmake git python3 curl make; do command -v $c >/dev/null || { echo "$c fehlt" >&2; exit 1; }; done

# Zig auspacken
zig=$here/build/zig-$ZIG
if [ ! -x "$zig/ziglang/zig" ]; then
  fetch_verified "$PYPI/$wheel" "$sha" "$here/build/dl/ziglang-$ZIG.whl"
  mkdir -p "$zig"
  python3 -m zipfile -e "$here/build/dl/ziglang-$ZIG.whl" "$zig"
  chmod +x "$zig/ziglang/zig"
fi

# Bibliothek holen; der Commit steht fest, ein verschobener Tag fällt auf
lib=$here/build/sendspin-cpp-$TAG
[ -d "$lib/.git" ] || git -c advice.detachedHead=false clone -q --depth 1 --branch "$TAG" https://github.com/Sendspin/sendspin-cpp.git "$lib"
[ "$(git -C "$lib" rev-parse HEAD)" = "$COMMIT" ] || { echo "sendspin-cpp $TAG ist nicht $COMMIT" >&2; exit 1; }

# CMake braucht je Werkzeug ein einzelnes Programm
work=$here/build/sendspin-$arch
mkdir -p "$work/bin" "$out"
wrap(){ printf '#!/bin/sh\nexec "%s/ziglang/zig" %s "$@"\n' "$zig" "$2" > "$work/bin/$1"; chmod +x "$work/bin/$1"; }
wrap cc "cc -target $target -mcpu=$cpu"
wrap c++ "c++ -target $target -mcpu=$cpu"
wrap ar ar
wrap ranlib ranlib

cmake -S "$here/src/sendspin" -B "$work" -DCMAKE_BUILD_TYPE=Release -DCMAKE_SYSTEM_NAME=Linux -DCMAKE_SYSTEM_PROCESSOR=$proc \
  -DCMAKE_C_COMPILER="$work/bin/cc" -DCMAKE_CXX_COMPILER="$work/bin/c++" -DCMAKE_AR="$work/bin/ar" -DCMAKE_RANLIB="$work/bin/ranlib" \
  -DCMAKE_EXE_LINKER_FLAGS=-s -DSENDSPIN_CPP_DIR="$lib" > "$work/cmake.log" 2>&1 || { tail -30 "$work/cmake.log"; exit 1; }
cmake --build "$work" --target sendspin-player -j "$(nproc)" > "$work/make.log" 2>&1 || { tail -40 "$work/make.log"; exit 1; }
cp "$work/sendspin-player" "$out/sendspin-player"
echo "$COMMIT" > "$out/sendspin-player.commit"
file "$out/sendspin-player"
