#!/usr/bin/env bash
# flash.sh mit allen echten Skripten und dem echten StockRoot-Abbild gegen einen nachgebildeten NAND (tests/nand_fake.py)
# und Bootloader (tests/uboot_fake.py). Braucht firmware/ (scripts/fetch.sh), sonst übersprungen.
#   bash tests/flash_e2e.sh
set -u
ROOT=$(cd "$(dirname "$0")/.." && pwd)
FW=$ROOT/firmware TOOL=firmware/extracted/flashing/marvell_flash_tool
[ -f "$FW/83_IMAGE" ] && [ -d "$ROOT/$TOOL" ] || { echo "übersprungen: firmware/ fehlt (scripts/fetch.sh)"; exit 0; }
command -v socat >/dev/null && command -v 7z >/dev/null || { echo "übersprungen: socat oder 7z fehlt"; exit 0; }
T=$(mktemp -d); trap 'left; rm -rf "$T"' EXIT
fail=0
check(){ if eval "$2"; then echo "ok    $1"; else echo "FEHLER $1"; fail=1; fi; }

R=$T/repo; mkdir -p "$R/$TOOL" "$R/tools" "$T/bin" "$T/tmp" "$T/stick" "$T/nand"
cp -r "$ROOT/flash.sh" "$ROOT/scripts" "$R/"; cp "$ROOT"/tools/*.sh "$ROOT"/tools/*.py "$R/tools/"
ln -s "$FW/83_IMAGE" "$R/firmware/83_IMAGE"
cp "$ROOT/$TOOL"/{bcm_erom.bin.usb,bootloader.img,drm_erom.img,sysinit.img,0[6-9]_IMAGE,81_IMAGE,82_IMAGE} "$R/$TOOL/"
cp "$ROOT/tests/uboot_fake.py" "$R/$TOOL/usb_boot"
(cd "$R/$TOOL" && sha256sum usb_boot ./*.img ./*.usb 0[89]_IMAGE 8?_IMAGE) > "$R/tools/flash-tool.sha256"
sed -i -e "s/8141/18142/g" -e "s/1FCD/46DE/" "$R"/tools/usb-*.sh   # nie die Konsole eines echten Geräts
printf '#!/bin/sh\nexec python3 %s/tests/nand_fake.py adb "$@"\n' "$ROOT" > "$T/bin/adb"; chmod +x "$T/bin/adb"
export NAND_DIR=$T/nand NAND_FAKE=$ROOT/tests UBOOT_STATE=$T/state TMPDIR=$T/tmp PATH=$T/bin:$PATH
export LEUCHTFEUER_LANG=en LEUCHTFEUER_BOOT_WAIT=30 LEUCHTFEUER_ASK_WAIT=20 LEUCHTFEUER_FLASH_WAIT=30 LEUCHTFEUER_IDLE_WAIT=3

left(){ local p; for p in $(pgrep -f 'tools/usb-(flash|ramboot).sh'); do [ "$(readlink "/proc/$p/cwd")" != "$R" ] || kill -- "-$p" 2>/dev/null; done; }
run(){ : > "$UBOOT_STATE"; rc=0; printf '%s' "$1" | tr '|' '\n' > "$T/in"; shift
  timeout 100 script -qec "bash $R/flash.sh $*" /dev/null < "$T/in" > "$T/out" 2>&1 || rc=$?; }
erased(){ sort -nu "$NAND_DIR/erased"; }
certs(){ dd if="$NAND_DIR/data" bs=128k skip=41 count=40 status=none | sha256sum; }

# ein Lautsprecher, bei dem nur rootfs anders ist: Strom fällt beim Schreiben von rootfs aus, dann ein neuer Anlauf
python3 "$ROOT/tests/nand_fake.py" init "$FW/83_IMAGE" rootfs
before=$(certs)
NAND_CUT=rootfs; export NAND_CUT; run "y|$T/stick|y|flash|n|"; unset NAND_CUT; left
check "Strom weg beim Schreiben: kein Erfolg gemeldet" '[ $rc != 0 ] && ! grep -q "Done. Unplug" "$T/out"'
check "gelöscht nur rootfs" '[ "$(erased | head -n 1)-$(erased | tail -n 1)" = 329-1048 ]'
run "y|skip|flash|" --backup "$R"/backup/*
check "neuer Anlauf mit der Sicherung gelingt" '[ $rc = 0 ] && grep -q "Done. Unplug" "$T/out"'
check "kein Startblock je gelöscht" '[ "$(erased | head -n 1)" = 329 ] && [ "$(erased | tail -n 1)" = 2032 ]'
check "Zertifikate unberührt" '[ "$(certs)" = "$before" ]'
[ $fail = 0 ] || { cat "$UBOOT_STATE"; tail -n 40 "$T/out"; }
exit $fail
