#!/usr/bin/env bash
# Die echte Kette bis zur Konsole des Bootloaders (tools/usb-flash.sh, tools/uboot-send.sh, socat) gegen eine Attrappe:
# Kommt ein Befehl unterwegs verändert an, wird er nie ausgeführt. "l2nand 83" ohne -m löschte den ganzen Chip.
#   [ROUNDS=<Anzahl gestörter Leitungen>] bash tests/uboot_console_test.sh
# shellcheck disable=SC2034  # rc und bad liest check
set -u
ROOT=$(cd "$(dirname "$0")/.." && pwd)
command -v socat >/dev/null || { echo "übersprungen: socat fehlt"; exit 0; }
T=$(mktemp -d); trap 'stop; rm -rf "$T"' EXIT
fail=0
check(){ if eval "$2"; then echo "ok    $1"; else echo "FEHLER $1"; fail=1; fi; }

R=$T/repo; tool=$R/firmware/extracted/flashing/marvell_flash_tool
mkdir -p "$R/tools" "$tool" "$T/tmp"
cp "$ROOT/tools/uboot-send.sh" "$R/tools/"
# Prüfsumme und Port der Attrappe statt der echten
printf abbild > "$R/firmware/83_IMAGE"
sed -e "s/^SHA_STOCKROOT=.*/SHA_STOCKROOT=$(sha256sum "$R/firmware/83_IMAGE" | cut -d' ' -f1)/" -e "s/8141/18141/g" -e "s/1FCD/46DD/" "$ROOT/tools/usb-flash.sh" > "$R/tools/usb-flash.sh"
printf 'print("Barracuda_rooted_libre-11.1842.0")\n' > "$R/tools/check83.py"
printf 'import shutil,sys\nshutil.copy(sys.argv[1],sys.argv[2])\n' > "$R/tools/mkramdisk.py"
chmod +x "$R"/tools/*.sh
for f in bcm_erom.bin.usb bootloader.img drm_erom.img sysinit.img 0{6,7,8,9}_IMAGE 81_IMAGE 82_IMAGE; do echo x > "$tool/$f"; done
cp "$ROOT/tests/uboot_fake.py" "$tool/usb_boot"
(cd "$tool" && sha256sum usb_boot *.img *.usb 0[89]_IMAGE 8?_IMAGE) > "$R/tools/flash-tool.sha256"

export LEUCHTFEUER_ANSWER_TENTHS=8 TMPDIR=$T/tmp UBOOT_STATE=$T/state
PID=""
stop(){ [ -z "$PID" ] || kill -- "-$PID" 2>/dev/null; PID=""; }
start(){
  stop; : > "$UBOOT_STATE"; rm -f "$TMPDIR/invoke-flash.current"
  setsid env "$@" "$R/tools/usb-flash.sh" > "$T/log" 2>&1 < /dev/null & PID=$!
  for _ in $(seq 100); do grep -qs '|> ' "$(cat "$TMPDIR/invoke-flash.current/.log" 2>/dev/null)" && return; sleep 0.1; done
  echo "FEHLER keine Konsole"; cat "$T/log"; fail=1
}
send(){ timeout 20 "$R/tools/uboot-send.sh" "$@" > "$T/out" 2>&1; }
erased(){ grep -q ERASE_ALL "$UBOOT_STATE"; }

start A=1
send "help l2nand"; rc=$?; sleep 0.3
check "Probe mit help: Weg bewiesen, nichts geschrieben" '[ $rc = 0 ] && grep -qx "run lfgo" "$UBOOT_STATE" && ! grep -q WRITE "$UBOOT_STATE" && [ ! -e "$TMPDIR/invoke-flash.current/.written" ]'
send "l2nand -m 83"; rc=$?; sleep 0.3
check "Befehl kommt an und wird ausgeführt" '[ $rc = 0 ] && grep -qx WRITE "$UBOOT_STATE" && ! erased && [ -e "$TMPDIR/invoke-flash.current/.written" ]'
for c in "l2nand 83" "l2nand  83 -m" "l2nand" " l2nand 83" "l2nand -m 83; l2nand 83" "l2nand -mx 83" "run l2nand" "nanderase 0 2048" "tftp2nand -m -d 1 2" "usbload 83 1; u2nand"; do send "$c" && { echo "FEHLER angenommen: $c"; fail=1; }; done
check "andere Fassungen von l2nand abgelehnt" '! erased'
start UBOOT_LINE=lost
send "l2nand -m 83"; rc=$?; sleep 0.3
check "-m geht verloren: Befehl nicht ausgeführt" '[ $rc != 0 ] && ! grep -q "^run\|^l2nand\|ERASE" "$UBOOT_STATE" && [ ! -e "$TMPDIR/invoke-flash.current/.written" ]'
bad=0
for n in $(seq "${ROUNDS:-6}"); do
  start UBOOT_LINE=noise:$n
  for _ in 1 2 3; do send "l2nand -m 83"; done
  ! erased || { bad=1; echo "Störung $n:"; cat "$UBOOT_STATE"; }
done
check "gestörte Leitung: nie der ganze Chip gelöscht" '[ $bad = 0 ]'
rc=0; timeout 20 "$R/tools/usb-flash.sh" > "$T/log" 2>&1 < /dev/null || rc=$?
check "zweite Sitzung abgelehnt" '[ $rc = 1 ] && grep -q "läuft schon" "$T/log"'
stop; mkdir "$T/bin"; printf '#!/bin/sh\ncase $* in */83_IMAGE) printf abb > "$2"; exit 1 ;; esac\nexec /bin/cp "$@"\n' > "$T/bin/cp"; chmod +x "$T/bin/cp"
rc=0; PATH=$T/bin:$PATH timeout 5 "$R/tools/usb-flash.sh" > "$T/log" 2>&1 < /dev/null || rc=$?
check "Platte voll beim Kopieren des Abbilds: keine Sitzung" '[ $rc = 1 ] && ! grep -q "Flashing-Modus" "$T/log"'
echo x >> "$tool/bootloader.img"
rc=0; timeout 20 "$R/tools/usb-flash.sh" > "$T/log" 2>&1 < /dev/null || rc=$?
check "anderer Bootloader abgelehnt" '[ $rc = 1 ] && grep -q "nicht das bekannte" "$T/log"'
exit $fail
