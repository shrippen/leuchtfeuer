#!/usr/bin/env bash
# Prüft die QA-Sitzung (scripts/qa-session.sh): Oberfläche vollständig, kein Weg ins Netz, übersteht einen abgebrochenen
# Aufruf und lässt nach dem Ende nichts zurück.
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
if ! unshare -rnpf --mount-proc true 2>/dev/null || ! NODE_PATH=${NODE_PATH:-$(npm root -g 2>/dev/null)} node -e 'require("playwright")' 2>/dev/null; then
  echo "übersprungen: braucht unshare und Playwright"
  exit 0
fi

dir=$(mktemp -d)
qa=$dir/qa
fails=0
check() { # check <Text> <Befehl …>
  local text=$1
  shift
  if "$@"; then echo "ok     $text"; else echo "FEHLER $text"; fails=1; fi
}
has() { grep -q -- "$2" <<<"$("$qa" "$1")"; }
api() { grep -q -- "$2" <<<"$("$qa" api "$1")"; }
trap 'pkill -f "$dir/.sitzung/" || true; rm -rf "$dir"' EXIT

"$ROOT/scripts/qa-session.sh" start "$dir" en 1280x800 generic >/dev/null
check "Dienste sind da" api /api/status '"services":\[{'
check "Soundkarten sind da" api /api/outputs 'USB Audio Device'
check "kein Weg ins Netz" api '/api/radio/search?q=jazz' 'nicht erreichbar'
"$qa" shot >/dev/null
check "Bild liegt im Arbeitsordner" test -s "$dir/shot-001.png"
timeout 1 "$qa" press button GibtEsNicht >/dev/null 2>&1 || true
check "übersteht einen abgebrochenen Aufruf" has ping läuft
"$qa" stop >/dev/null
sleep 1
check "nach dem Ende läuft nichts mehr" sh -c "! pgrep -f '^$dir/.sitzung/leuchtfeuerd'"

"$ROOT/scripts/qa-session.sh" start "$dir" de 390x844 >/dev/null
"$qa" shot >/dev/null
check "Bilder zählen nach einem Neustart weiter" test -s "$dir/shot-002.png"
pkill -9 -f "^$dir/.sitzung/leuchtfeuerd"
"$qa" stop >/dev/null
exit $fails
