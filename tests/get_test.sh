#!/bin/bash
# docs/get.sh: wählt das Paket nach dem System, installiert nur bei gültiger Signatur, fragt Name und Soundkarte und schaltet
# nur die Dienste ab, deren Pakete es selbst installiert hat. Attrappen für Netz und System, ohne root.
#   bash tests/get_test.sh
set -u
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
fail=0
SH=$(command -v dash || echo sh)   # wie /bin/sh unter Debian
check(){ if eval "$2"; then echo "ok    $1"; else echo "FEHLER $1"; fail=1; fi; }
KEY=$(grep -v '^#' "$ROOT/docs/release-key.pub" | head -n 1)
check "Schlüssel wie docs/release-key.pub" 'grep -q "^PUBKEY=$KEY " "$ROOT/docs/get.sh"'

# Release mit eigenem Schlüssel
(cd "$ROOT/src/relsign" && go run . keygen "$T/key" > "$T/pub.txt") || exit 1
PUB=$(grep -oE '[A-Za-z0-9+/]{43}=' "$T/pub.txt" | head -n 1)
mkdir -p "$T/bin" "$T/web" "$T/lf" "$T/asound" "$T/opt"
printf '#!/bin/sh\necho "$@" > %s/setup.args\n' "$T" > "$T/lf/setup.sh"
for a in arm64 armv7; do
  tar -C "$T/lf" -czf "$T/web/leuchtfeuer-v9.9.9-generic-$a.tar.gz" .
  (cd "$ROOT/src/relsign" && go run . sign "$T/key" "$T/web/leuchtfeuer-v9.9.9-generic-$a.tar.gz") >/dev/null || exit 1
done
printf ' 0 [vc4hdmi0       ]: vc4-hdmi - vc4-hdmi-0\n                      vc4-hdmi-0\n 1 [Headphones     ]: bcm2835_headpho - bcm2835 Headphones\n 2 [Mic            ]: USB-Audio - Mikrofon\n' > "$T/asound/cards"
printf '00-00: x : x : playback 1\n01-00: y : y : playback 8\n02-00: z : z : capture 1\n' > "$T/asound/pcm"
# Skript mit Prüfschlüssel, Pfaden und "Terminal" des Tests
sed -e "s|^PUBKEY=.*|PUBKEY=$PUB|" -e "s|^DIR=.*|DIR=$T/opt|" -e "s|^TTY=.*|TTY=/dev/null ASOUND=$T/asound|" "$ROOT/docs/get.sh" > "$T/get.sh"
stub(){ printf '#!/bin/sh\n%s\n' "$2" > "$T/bin/$1"; chmod +x "$T/bin/$1"; }
stub id 'echo 0'
stub uname 'echo ${UNAME:-aarch64}'
stub dpkg '[ "$1" = --print-architecture ] && { echo ${DPKG:-arm64}; exit; }; [ "$2" = snapclient ]'
stub apt-get "echo \"\$@\" >> $T/apt.log"
stub systemctl "echo \"\$@\" >> $T/systemctl.log; [ \"\$1\" != is-active ] || [ \"\$3\" = snapclient ]"
stub curl 'for a in "$@"; do u=$a; done; case $1 in -fsSLI) echo https://x/releases/tag/v9.9.9 ;; *) cp "'"$T"'/web/${u##*/}" "$3" ;; esac'
run(){ rm -f "$T"/*.log "$T/setup.args"; LANG=C PATH=$T/bin:$PATH $SH "$T/get.sh" "$@" > "$T/out" 2>&1; }

run --name Bad --card Headphones
check "Angaben gehen an setup.sh" 'grep -qx -- "--dir $T/opt --name Bad --card Headphones" "$T/setup.args"'
check "neu installierte Dienste aus" 'grep -q "disable --now shairport-sync" "$T/systemctl.log" && grep -q "disable --now gmediarender" "$T/systemctl.log"'
check "vorhandener Dienst bleibt, mit Hinweis" '! grep -q "^disable --now snapclient" "$T/systemctl.log" && grep -q "snapclient already runs" "$T/out"'
DPKG=armhf UNAME=aarch64 run --name Bad --card x
check "32-Bit-System mit 64-Bit-Kernel: armv7" 'grep -q "(armv7)" "$T/out" && [ -f "$T/setup.args" ]'
DPKG=armhf UNAME=armv6l run
check "ARMv6 abgelehnt" '[ ! -f "$T/setup.args" ] && grep -q ARMv6 "$T/out"'
# Fragen: Karten mit Wiedergabe, Vorgabe die erste (Antworten kommen hier leer)
run
check "fragt nach Name und Karte" 'grep -qx -- "--dir $T/opt --name Leuchtfeuer --card vc4hdmi0" "$T/setup.args"'
sed -i "s|^TTY=/dev/null|TTY=$T/none/tty|" "$T/get.sh"; run
check "ohne Terminal: ohne Fragen, mit Vorgaben" 'grep -qx -- "--dir $T/opt" "$T/setup.args"'
: > "$T/opt/config"; run
check "Update fragt nichts" 'grep -qx -- "--dir $T/opt" "$T/setup.args"'
rm "$T/opt/config"
echo x >> "$T/web/leuchtfeuer-v9.9.9-generic-arm64.tar.gz"; run --name Bad --card x
check "verändertes Paket abgelehnt" '[ ! -f "$T/setup.args" ] && [ ! -f "$T/apt.log" ] && grep -q "signature" "$T/out"'
: > "$T/web/leuchtfeuer-v9.9.9-generic-arm64.tar.gz.sig"; run --name Bad --card x
check "leere Signatur abgelehnt" '[ ! -f "$T/setup.args" ]'
exit $fail
