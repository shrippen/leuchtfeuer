#!/bin/sh
# AirPlay-Dienst: Das mDNS-Verfahren muss zum installierten shairport-sync passen. Der eigene Bau kennt nur
# tinysvcmdns, die Pakete von Debian kennen nur Avahi; mit dem falschen beendet sich das Programm sofort.
#   sh tests/shairport_test.sh
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
mkdir -p "$T/bin"; : > "$T/config"
fail=0
check(){ # <Ausgabe von shairport-sync -V> <erwartetes Verfahren>
  printf '#!/bin/sh\n[ "$1" = -V ] && echo "%s"\nexit 0\n' "$1" > "$T/bin/shairport-sync"; chmod +x "$T/bin/shairport-sync"
  LEUCHTFEUER_DIR=$T LEUCHTFEUER_RUN=$T sh "$ROOT/device/leuchtfeuer/services/shairport.sh"
  got=$(sed -n 's/.*mdns_backend = "\(.*\)";/\1/p' "$T/shairport-sync.conf")
  [ "$got" = "$2" ] || { echo "FEHLER $1: mdns_backend $got, erwartet $2"; fail=1; }
}
check "5.6.3-mbedTLS-tinysvcmdns-ALSA-metadata-sysconfdir:/etc" tinysvcmdns
check "4.3.7-OpenSSL-Avahi-ALSA-soxr-metadata-mqtt-sysconfdir:/etc" avahi
check "5.6.3-AirPlay2-smi11-OpenSSL-Avahi-ALSA-metadata-sysconfdir:/etc" avahi
[ $fail = 0 ] && echo "AirPlay-Dienst: mDNS-Verfahren in Ordnung"
exit $fail
