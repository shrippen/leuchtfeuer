#!/usr/bin/env bash
# Quellarchive von downloads.xiph.org kennt der CA-Speicher der Build-Container nicht (Xenial). Kein Build-Skript lädt sie
# im Container; fetch_verified (tools/docker-run.sh) lädt auf dem Host und weist eine falsche Prüfsumme ab. Ohne Netz.
#   bash tests/build_fetch_test.sh
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT

if grep -n 'wget.*downloads\.xiph\.org' "$ROOT"/tools/build-*.sh; then
  echo "FEHLER: wget von downloads.xiph.org im Container (fetch_verified nutzen)"; exit 1
fi

. "$ROOT/tools/docker-run.sh"
echo payload > "$T/src"
good=$(sha256sum "$T/src" | cut -d' ' -f1)

fetch_verified "file://$T/src" "$good" "$T/dl/ok" || { echo "FEHLER: gültige Prüfsumme abgewiesen"; exit 1; }
[ -f "$T/dl/ok" ] || { echo "FEHLER: Datei fehlt"; exit 1; }

if fetch_verified "file://$T/src" "$(printf 0%.0s $(seq 64))" "$T/dl/bad" 2>/dev/null; then
  echo "FEHLER: falsche Prüfsumme angenommen"; exit 1
fi
[ ! -f "$T/dl/bad" ] || { echo "FEHLER: Datei mit falscher Prüfsumme bleibt liegen"; exit 1; }
echo "ok"
