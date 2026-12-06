#!/bin/sh
# Baut und startet tests/shairport_auth_test.c gegen mbedTLS 3 (uebersprungen, wenn es fehlt).
#   tests/shairport_auth_test.sh
set -eu
here=$(cd "$(dirname "$0")" && pwd)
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
