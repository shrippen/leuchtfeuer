#!/bin/sh
# Sendspin-Empfänger: Tonausgabe und Bus (tests/sendspin_test.cpp), dazu build.sh: Es reicht dem Bau-Skript seine Angaben
# weiter und hält das alte Programm (sendspin-go, gleicher Name) nicht für das neue. Ohne Netz.
#   sh tests/sendspin_test.sh
set -u
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
fail=0
cc -shared -fPIC -o "$T/libasound.so.2" "$ROOT/tests/fake_asound.c" &&
  c++ -std=c++20 -Wall -Wextra -Werror -I"$ROOT/src/sendspin" -o "$T/t" "$ROOT/tests/sendspin_test.cpp" \
    "$ROOT/src/sendspin/alsa_out.cpp" "$ROOT/src/sendspin/bus.cpp" -ldl -pthread &&
  LD_LIBRARY_PATH=$T timeout 30 "$T/t" "$T/bus.sock" || fail=1

# build.sh in einer Kopie, alle Bau-Skripte schreiben nur ihre Angaben auf
mkdir -p "$T/b/tools" "$T/b/scripts" "$T/b/build/sendspin" "$T/bin"
cp "$ROOT/build.sh" "$T/b/"; cp "$ROOT/scripts/lib.sh" "$T/b/scripts/"
for f in "$ROOT"/tools/build-*.sh; do printf '#!/bin/sh\necho "${0##*/} $*" >> %s/calls\n' "$T" > "$T/b/tools/${f##*/}"; chmod +x "$T/b/tools/${f##*/}"; done
for c in docker go cmake; do printf '#!/bin/sh\n' > "$T/bin/$c"; chmod +x "$T/bin/$c"; done
: > "$T/b/build/sendspin/sendspin-player"   # Rest von sendspin-go
PATH=$T/bin:$PATH bash "$T/b/build.sh" --no-tidal > "$T/out" 2>&1
if grep -qx "build-sendspin.sh armv7 build/sendspin" "$T/calls"; then echo "ok    build.sh baut den Empfänger"; else echo "FEHLER build.sh: $(grep sendspin "$T/calls" "$T/out")"; fail=1; fi
exit $fail
