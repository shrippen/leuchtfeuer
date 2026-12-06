#!/bin/sh
# Baut und startet tests/shairport_auth_test.c gegen mbedTLS 3 (uebersprungen, wenn es fehlt).
#   tests/shairport_auth_test.sh
set -eu
here=$(cd "$(dirname "$0")" && pwd)

# Der Test prüft eine Kopie des Aufrufs; der Patch muss genau diesen Aufruf bringen.
patch=$here/../tools/patches/shairport-sync-4.3.7-mbedtls3-auth.patch
if ! grep -q '^+.*mbedtls_pk_sign(&pkctx, MBEDTLS_MD_NONE' "$patch"; then
  echo "FEHLER: $patch bringt mbedtls_pk_sign nicht"
  exit 1
fi
inc=/usr/include/mbedtls3
lib=/usr/lib/mbedtls3
if [ ! -f "$inc/mbedtls/build_info.h" ] || [ ! -f "$lib/libmbedcrypto.a" ]; then
  echo "uebersprungen: mbedTLS 3 nicht gefunden ($inc)"
  exit 0
fi
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
cc -O2 -Wall -Wextra -Werror -I"$inc" -o "$dir/t" "$here/shairport_auth_test.c" \
  "$lib/libmbedtls.a" "$lib/libmbedx509.a" "$lib/libmbedcrypto.a"
"$dir/t"
