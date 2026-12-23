#!/usr/bin/env bash
# Schickt einen Befehl an die U-Boot-Konsole von tools/usb-flash.sh.
#   tools/uboot-send.sh "<befehl>"
#   tools/uboot-send.sh ramdisk   -> Sicherungs-Ramdisk (alle mtd read-only) aus dem RAM booten
set -euo pipefail
work=${TMPDIR:-/tmp}/invoke-flash.current
fifo=$work/console.in
[ -p "$fifo" ] || { echo "Keine laufende Sitzung von tools/usb-flash.sh" >&2; exit 1; }
log=$(cat "$work/.log")
ANSWER_TENTHS=${LEUCHTFEUER_ANSWER_TENTHS:-50}   # Zehntelsekunden bis zur Antwort der Konsole
VAR=lfgo                                          # Variable im Bootloader (nur im RAM) für den geprüften Befehl

# usb_boot sammelt die Zeichen bis zum Zeilenende und schickt die Zeile dann in einem Stück; Antworten enden mit NUL.
send(){ printf '%s\r' "$1" > "$fifo"; }

# answers <befehl> <zeile>: antwortet der Bootloader auf den Befehl mit genau dieser Zeile?
answers(){
  local n
  n=$(stat -c %s "$log"); send "$1"
  for _ in $(seq "$ANSWER_TENTHS"); do
    if grep -qxF -- "$2" < <(tail -c +$((n+1)) "$log" | tr -d '\r\0'); then return 0; fi
    sleep 0.1
  done
  return 1
}

# Kommt "l2nand -m 83" ohne "-m" an, ist der ganze NAND gelöscht. Darum den Befehl erst im Bootloader ablegen, von dort
# zurücklesen und nur diesen geprüften Text ausführen:
#   set lfgo l2nand -m 83  ->  printenv lfgo: "lfgo=l2nand -m 83"  ->  run lfgo
run_checked(){
  send "set $VAR $1"; sleep 1
  answers "printenv $VAR" "$VAR=$1" || {
    echo "Der Bootloader hat den Befehl nicht so gespeichert wie gesendet; nichts ausgeführt." >&2; exit 5; }
  # Ab hier kann geschrieben werden; flash.sh sagt nur ohne dieses Zeichen "nichts geschrieben"
  case $1 in help*) ;; *) : > "$work/.written" ;; esac
  send "run $VAR"
}

# Schutz: "l2nand 83" (ohne -m) löscht den GANZEN NAND, auch factory_setting (gerätespezifische Zertifikate,
# MAC, Kalibrierung). Die steht in keinem Abbild und ist ohne eigene Sicherung unwiederbringlich verloren.
# Alle anderen Befehle, die den NAND beschreiben, sind ganz gesperrt.
if [[ $1 =~ 2nand|nanderase|nandwr|nandmarkbad|nandinit && ! $1 =~ ^(help\ [a-z0-9]+|l2nand\ -m\ 83)$ ]]; then
  echo "Abbruch: Zum Schreiben ist nur 'l2nand -m 83' erlaubt; ohne -m löscht l2nand den ganzen NAND inkl. factory_setting." >&2
  [ "${ALLOW_FULL_ERASE:-}" = 1 ] || exit 4
fi

if [ "$1" = ramdisk ]; then
  size=$(cat "$work/.ramdisk_size")
  mtd="mtdparts=mv_nand:128K(block0)ro,1M(pre-bootloader)ro,2M(post-bootloader)ro,2M(postbootloaderB)ro,5M(factory_setting)ro,5M(tz_en)ro,1M(tz_en-B)ro,10M(bootimgs_B)ro,5M(bsl)ro,10M(bootimgs)ro,90M(rootfs)ro,123M(app)ro,1M(fw_stat)ro,896K(tail)ro,256M@0(nand)ro"
  n=$(stat -c %s "$log"); send "usbload 0x81 0x0c400000"; sleep 1
  for _ in $(seq 120); do grep -q 'all done' < <(tail -c +$((n+1)) "$log") && break; sleep 1; done
  n=$(stat -c %s "$log"); send "usbload 0x82 0x08000000"; sleep 1
  for _ in $(seq 120); do grep -q 'all done' < <(tail -c +$((n+1)) "$log") && break; sleep 1; done
  sleep 1
  send "set bootargs console=ttyS0,115200 debug init=/bin/sh root=/dev/ram $mtd initrd=0x08000000,$size"; sleep 1
  send "bootm 0x0c400000"
elif [[ $1 == *l2nand* ]]; then
  run_checked "$1"
else
  send "$1"
fi
