#!/usr/bin/env bash
# Trägt den Prüfschlüssel der Releases (docs/release-key.pub) als UPDATE_PUBKEY in eine Konfiguration ein, wenn dort
# noch keiner steht. Nur für Vorlagen und Erstinstallationen: auf einem eingerichteten Lautsprecher bestätigt ihn der
# Nutzer in der Weboberfläche. Genutzt von scripts/assemble.sh und install.sh.
#   scripts/set-update-key.sh <config>
set -euo pipefail
cfg=${1:?Konfigurationsdatei fehlt}
pub=$(grep -v '^#' "$(dirname "$0")/../docs/release-key.pub" 2>/dev/null | head -n 1 || true)
[ -n "$pub" ] || exit 0
! grep -Eq "^UPDATE_PUBKEY=[\"']?[^\"' #]" "$cfg" || exit 0
if grep -q '^UPDATE_PUBKEY=' "$cfg"; then
  sed -i "s|^UPDATE_PUBKEY=.*|UPDATE_PUBKEY=\"$pub\"|" "$cfg"
else
  printf 'UPDATE_PUBKEY="%s"\n' "$pub" >> "$cfg"
fi
