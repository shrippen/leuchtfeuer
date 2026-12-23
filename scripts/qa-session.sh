#!/usr/bin/env bash
# Unsichtbare Sitzung für eine QA-Runde mit Personas: die Weboberfläche mit den Demodaten in einem eigenen Browser ohne Fenster.
#   scripts/qa-session.sh start <arbeitsordner> [de|en] [BREITExHÖHE] [invoke|generic]
# Legt im Arbeitsordner das Bedienwerkzeug "qa" an (qactl.js; "qa stop" beendet alles). Je Tester ein Ordner, mehrere zugleich möglich.
#
#   ./qa click 100 200 ──► qactl.js serve ──► Chromium (headless) ──► leuchtfeuerd (Demo) auf 127.0.0.1
#        shot-007.png  ◄──┘ actions.log
#                           └────────── eigene Namensräume: nur 127.0.0.1, nur eigene Prozesse ──────────┘
#
# Aus der Sitzung führt kein Weg ins Netz, auch nicht für den Dienst. Er findet dort keine Programme dieses Rechners, also
# liest er weder dessen Protokolle noch dessen WLAN. Endet qactl.js, auch durch einen Absturz, enden alle Programme mit ihm. Was der Browser draußen sucht, steht als VORFALL im Protokoll.
#
# Braucht Linux mit unshare und ip, dazu Go, Node und Playwright mit Chromium (NODE_PATH wird gesetzt, wenn Playwright global installiert ist).
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
readonly WAIT_SECS=60

usage() { sed -n '3p' "$0" | cut -c3- >&2; exit 2; }
[ "${1:-}" = start ] && [ -n "${2:-}" ] || usage
mkdir -p "$2"
dir=$(cd "$2" && pwd) lang=${3:-de} size=${4:-1280x800} target=${5:-invoke}
case $lang in de|en) ;; *) usage ;; esac
[[ $size =~ ^[0-9]+x[0-9]+$ ]] || usage
if [ -e "$dir/.sitzung/socket" ] && ! "$dir/qa" ping >/dev/null 2>&1; then rm -f "$dir/.sitzung/socket"; fi # Rest einer abgestürzten Sitzung
[ ! -e "$dir/.sitzung/socket" ] || { echo "In $dir läuft schon eine Sitzung (./qa stop)." >&2; exit 1; }

mkdir -p "$dir/.sitzung/home" "$dir/.sitzung/tmp" "$dir/downloads"
(cd "$ROOT/src/leuchtfeuerd" && go build -tags demo -o "$dir/.sitzung/leuchtfeuerd" .)
cp "$ROOT/demo/world.json" "$ROOT/scripts/qactl.js" "$dir/.sitzung/"
# Die Demo sucht Dienste und Soundkarten in ihrem Startordner (src/leuchtfeuerd/demo.go)
(cd "$ROOT" && cp -R --parents device/leuchtfeuer/services targets/*/services demo/raspberry-pi "$dir/.sitzung/")
modules=${NODE_PATH:-$(npm root -g)}

cat > "$dir/qa" <<EOF
#!/bin/sh
cd '$dir' && exec node .sitzung/qactl.js "\$@"
EOF
chmod +x "$dir/qa"

cd "$dir"
NODE_PATH=$modules QA_LANG=$lang QA_SIZE=$size QA_TARGET=$target TMPDIR=$dir/.sitzung/tmp \
  setsid nohup unshare -rnpf --mount-proc sh -c 'ip link set lo up && exec node .sitzung/qactl.js serve' > .sitzung/serve.log 2>&1 < /dev/null &
for _ in $(seq $WAIT_SECS); do
  [ -S .sitzung/socket ] && { echo "$dir/qa"; exit 0; }
  sleep 1
done
echo "Sitzung startet nicht:" >&2
cat .sitzung/serve.log >&2
exit 1
