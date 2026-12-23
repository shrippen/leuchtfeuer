#!/usr/bin/env bash
# flash.sh mit allen echten Skripten und dem echten StockRoot-Abbild gegen einen nachgebildeten NAND (tests/nand_fake.py)
# und Bootloader (tests/uboot_fake.py). Braucht firmware/ (scripts/fetch.sh), sonst übersprungen.
#   bash tests/flash_e2e.sh cut     Stromausfall beim Schreiben, dann ein neuer Anlauf
#   bash tests/flash_e2e.sh stray   der Bootloader löscht mehr als verlangt
set -u
# shellcheck disable=SC2034  # rc und before liest check
case ${1:-} in cut) port=18142 hex=46DE ;; stray) port=18143 hex=46DF ;; *) echo "cut | stray" >&2; exit 2 ;; esac
ROOT=$(cd "$(dirname "$0")/.." && pwd)
FW=$ROOT/firmware TOOL=firmware/extracted/flashing/marvell_flash_tool
[ -f "$FW/83_IMAGE" ] && [ -d "$ROOT/$TOOL" ] || { echo "übersprungen: firmware/ fehlt (scripts/fetch.sh)"; exit 0; }
command -v socat >/dev/null && command -v 7z >/dev/null || { echo "übersprungen: socat oder 7z fehlt"; exit 0; }
T=$(mktemp -d); trap 'left; rm -rf "$T"' EXIT
fail=0
check(){ if eval "$2"; then echo "ok    $1"; else echo "FEHLER $1"; fail=1; fi; }

R=$T/repo; mkdir -p "$R/$TOOL" "$R/tools" "$T/bin" "$T/tmp" "$T/stick" "$T/nand"
cp -R "$ROOT/flash.sh" "$ROOT/scripts" "$R/"; cp "$ROOT"/tools/*.sh "$ROOT"/tools/*.py "$R/tools/"
ln -s "$FW/83_IMAGE" "$R/firmware/83_IMAGE"
cp "$ROOT/$TOOL"/{bcm_erom.bin.usb,bootloader.img,drm_erom.img,sysinit.img,0[6-9]_IMAGE,81_IMAGE,82_IMAGE} "$R/$TOOL/"
cp "$ROOT/tests/uboot_fake.py" "$R/$TOOL/usb_boot"
(cd "$R/$TOOL" && sha256sum usb_boot ./*.img ./*.usb 0[89]_IMAGE 8?_IMAGE) > "$R/tools/flash-tool.sha256"
sed -i -e "s/8141/$port/g" -e "s/1FCD/$hex/" "$R"/tools/usb-*.sh   # nie die Konsole eines echten Geräts
printf '#!/bin/sh\nexec python3 %s/tests/nand_fake.py adb "$@"\n' "$ROOT" > "$T/bin/adb"; chmod +x "$T/bin/adb"
export NAND_DIR=$T/nand NAND_FAKE=$ROOT/tests UBOOT_STATE=$T/state TMPDIR=$T/tmp PATH=$T/bin:$PATH
export LEUCHTFEUER_LANG=en LEUCHTFEUER_BOOT_WAIT=30 LEUCHTFEUER_ASK_WAIT=20 LEUCHTFEUER_FLASH_WAIT=30 LEUCHTFEUER_IDLE_WAIT=3

# das USB-Werkzeug dieses Tests beenden (es arbeitet in $T/repo oder $T/tmp), nie ein echtes
left(){ local p; for p in $(pgrep -f 'tools/usb-(flash|ramboot).sh'); do case $(readlink "/proc/$p/cwd") in "$T"/*) kill -- "-$p" 2>/dev/null ;; esac; done; }
run(){ : > "$UBOOT_STATE"; rc=0; printf '%s' "$1" | tr '|' '\n' > "$T/in"; shift
  timeout 100 script -qec "bash $R/flash.sh $*" /dev/null < "$T/in" > "$T/out" 2>&1 || rc=$?; }
erased(){ sort -nu "$NAND_DIR/erased"; }
certs(){ dd if="$NAND_DIR/data" bs=128k skip=41 count=40 status=none | sha256sum; }

# ein Lautsprecher, bei dem nur rootfs (und immer app) anders ist
python3 "$ROOT/tests/nand_fake.py" init "$FW/83_IMAGE" rootfs
before=$(certs)
power_cut(){
  NAND_CUT=rootfs; export NAND_CUT; run "y|$T/stick|y|flash|n|"; unset NAND_CUT; left
  check "Strom weg beim Schreiben: kein Erfolg gemeldet" '[ $rc != 0 ] && ! grep -q "Done. Unplug" "$T/out"'
  check "gelöscht nur rootfs" '[ "$(erased | head -n 1)-$(erased | tail -n 1)" = 329-1048 ]'
  run "y|skip|flash|" --backup "$R"/backup/*
  check "neuer Anlauf mit der Sicherung gelingt" '[ $rc = 0 ] && grep -q "Done. Unplug" "$T/out"'
  check "kein Startblock je gelöscht" '[ "$(erased | head -n 1)" = 329 ] && [ "$(erased | tail -n 1)" = 2032 ]'
  check "Zertifikate unberührt" '[ "$(certs)" = "$before" ]'
}
stray(){
  NAND_ALSO=3; export NAND_ALSO; run "y|$T/stick|y|flash|"; unset NAND_ALSO; left
  check "eine der acht Kopien des pre-bootloader ungeplant gelöscht: nicht abziehen" '[ $rc != 0 ] && grep -q "Do NOT unplug" "$T/out" && ! grep -q "unplug the speaker, then" "$T/out"'
}
case $1 in cut) power_cut ;; stray) stray ;; esac
[ $fail = 0 ] || { cat "$UBOOT_STATE"; tail -n 40 "$T/out"; }
exit $fail
