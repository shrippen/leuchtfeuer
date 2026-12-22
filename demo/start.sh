#!/usr/bin/env bash
# Startet die Weboberfläche von leuchtfeuerd mit den gemeinsamen Demodaten (Studio Weber) – intern, nur für Screenshots.
#   demo/start.sh [de|en]        Port: $PORT (Standard 8099), Adresse http://127.0.0.1:<Port>/
#   LEUCHTFEUER_TARGET=generic demo/start.sh   zeigt einen Raspberry Pi mit Soundkarten-Hilfe (Standard: Invoke)
# Baut dafür ein eigenes Programm mit dem Build-Tag "demo" nach build-demo/ (nie Teil eines Release-Builds).
# Der Demo-Modus braucht kein Gerät: Wiedergabe, Wecker, Timer und Messwerte sind nachgebildet, nichts greift auf echte
# Server, Konten oder Dateien zu. DEMO_TODAY=YYYY-MM-DD fixiert das Datum (sonst demo/world.json screenshot_today).
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
lang=${1:-en}
case $lang in de|en) ;; *) echo "Sprache: de | en" >&2; exit 2 ;; esac
cd "$ROOT/src/leuchtfeuerd"
go build -tags demo -o "$ROOT/build-demo/leuchtfeuerd-demo" .
cd "$ROOT"
export DEMO_LANG=$lang
echo "http://127.0.0.1:${PORT:-8099}/"
exec "$ROOT/build-demo/leuchtfeuerd-demo" -demo "$ROOT/demo/world.json" -listen "127.0.0.1:${PORT:-8099}"
