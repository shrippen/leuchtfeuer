#!/usr/bin/env bash
# Guided flashing of a Harman Kardon Invoke with the rooted image StockRoot (docs/INVOKE.md, parts 1 and 2):
# back up, check the backup, copy it to a second place, only then flash, afterwards compare with the backup.
# Without a complete, checked backup of this very speaker nothing is flashed.
#
#   ./flash.sh                     back up, then flash
#   ./flash.sh --backup DIR        use a backup made earlier; the speaker is compared with it first
#
# Needs a terminal: every step asks. The steps by hand are the tools it calls: tools/usb-ramboot.sh,
# scripts/nand-backup.sh, scripts/verify-backup.py, tools/usb-flash.sh, tools/uboot-send.sh, scripts/verify-after-flash.sh.
# Messages are English or German depending on $LANG (override with LEUCHTFEUER_LANG=en|de).
set -euo pipefail
cd "$(dirname "$0")"
# shellcheck source=scripts/lib.sh
. scripts/lib.sh
umask 077   # the backup holds the keys of the speaker

BOOT_WAIT=${LEUCHTFEUER_BOOT_WAIT:-900}     # seconds for the flashing mode, which may take several attempts
ASK_WAIT=${LEUCHTFEUER_ASK_WAIT:-180}        # seconds for the boot loader to answer after the first sign of life
FLASH_WAIT=${LEUCHTFEUER_FLASH_WAIT:-2400}  # seconds for writing
export ANDROID_SERIAL=invokebackup          # only the speaker in the backup ramdisk, never a phone that is plugged in too
TOOL_GONE=60                                # seconds to wait on when the USB tool has ended
USB_WORK=${TMPDIR:-/tmp}/invoke-flash.current   # folder of the running tools/usb-flash.sh
SESSION=""                                  # process group of the running USB tool
BACKUP=""

while [ $# -gt 0 ]; do
  case $1 in
    --backup) BACKUP=${2:?}; shift 2 ;;
    -h|--help) sed -n '2,13p' "$0"; exit 0 ;;
    *) echo "unknown option: $1 (see --help)" >&2; exit 2 ;;
  esac
done

end_session(){ [ -z "$SESSION" ] || kill -- "-$SESSION" 2>/dev/null || true; SESSION=""; }
trap end_session EXIT

# start_session <script> [args]: the USB tool in the background, in its own group: Ctrl+C does not reach it
start_session(){
  mkdir -p recon
  setsid "$@" > recon/flash-guide.log 2>&1 < /dev/null &
  SESSION=$!
}

# until_ok <seconds> <command>: repeats until the command succeeds or time is up. The USB tool may end once the speaker
# runs by itself; then only a minute is left.
until_ok(){
  local end=$((SECONDS + $1)); shift
  until "$@" >/dev/null 2>&1; do
    [ $SECONDS -lt $end ] || return 1
    if [ $end -gt $((SECONDS + TOOL_GONE)) ] && ! kill -0 "$SESSION" 2>/dev/null; then
      tail -n 5 recon/flash-guide.log >&2; end=$((SECONDS + TOOL_GONE))
    fi
    sleep 1
  done
}

explain_flashing_mode(){
  info "Now bring the speaker into flashing mode (it may take several attempts):
  1. Unplug the power. Connect the service USB port to this computer.
  2. Hold the reset pinhole (paper clip), plug the power in, keep holding.
  3. Within 5 seconds press the mic-off button exactly 4 times. The light ring turns yellow.
  4. Keep holding until I report the connection." \
"Jetzt den Lautsprecher in den Flashing-Modus bringen (das kann mehrere Anläufe brauchen):
  1. Strom abziehen. Den Service-USB-Port mit diesem Rechner verbinden.
  2. Das Reset-Loch (Büroklammer) gedrückt halten, Strom anstecken, weiter halten.
  3. Innerhalb von 5 Sekunden genau 4-mal die Mic-aus-Taste drücken. Der Leuchtring wird gelb.
  4. Weiter halten, bis ich die Verbindung melde."
}

# ---- step 1
check_computer(){
  say "Step 1: this computer" "Schritt 1: dieser Rechner"
  local c
  for c in adb python3 socat curl unzip setsid; do command -v $c >/dev/null || die "$c is missing" "$c fehlt"; done
  [ -f /etc/udev/rules.d/99-invoke-marvell.rules ] || [ "$(id -u)" = 0 ] ||
    warn "The udev rule is missing; without it only root may use the USB port (docs/INVOKE.md, part 0)." \
         "Die udev-Regel fehlt; ohne sie darf nur root an den USB-Port (docs/INVOKE.de.md, Teil 0)."

  if [ ! -f firmware/83_IMAGE ] || [ ! -d firmware/extracted/flashing/marvell_flash_tool ]; then
    note "The flashing tool and the image come from github.com/coggy9/HKHacking (about 500 MB)." \
         "Das Flash-Werkzeug und das Abbild kommen von github.com/coggy9/HKHacking (rund 500 MB)."
    ask_yn "Download them now?" "Jetzt laden?" y || die "aborted" "abgebrochen"
    scripts/fetch.sh
  fi
  tools/usb-flash.sh check || die "the image is not the expected one" "das Abbild ist nicht das erwartete"
  ok "tools and image" "Programme und Abbild"
}

# ---- step 2
boot_ramdisk(){
  start_session tools/usb-ramboot.sh backup
  explain_flashing_mode
  until_ok "$BOOT_WAIT" in_ramdisk || die "no connection to the speaker; start again" "keine Verbindung zum Lautsprecher; bitte neu starten"
  ok "connected; the speaker runs from memory, its flash is read-only" "verbunden; der Lautsprecher läuft im Arbeitsspeicher, sein Flash ist nur lesbar"
}
in_ramdisk(){ grep -qx ok <<< "$(adb shell "cat /tmp/INVOKE_BACKUP_RAMDISK" < /dev/null | tr -d '\r')"; }

make_backup(){
  local before after
  before=$(ls backup 2>/dev/null || true)
  scripts/nand-backup.sh || die "the backup failed; nothing was changed on the speaker" "die Sicherung ist gescheitert; am Lautsprecher wurde nichts geändert"
  after=$(ls backup)
  BACKUP=backup/$(comm -13 <(printf '%s\n' "$before" | sort) <(printf '%s\n' "$after" | sort) | tail -n 1)
}

# same_speaker: factory_setting (certificates, MAC) exists once per speaker. Only checksums, never contents.
same_speaker(){
  local n want got
  n=$(sed -n 's/^mtd\([0-9]*\): .*"factory_setting"$/\1/p' "$BACKUP/proc_mtd.txt")
  want=$(sha256sum "$(printf '%s/%02d_factory_setting.bin' "$BACKUP" "$n")" | cut -d' ' -f1)
  got=$(adb shell "nandread -d /dev/mtd/mtd$n -f /tmp/id.bin -s 0 >/dev/null 2>&1; /bin/busybox sha256sum /tmp/id.bin; rm /tmp/id.bin" < /dev/null |
    tr -d '\r' | grep -oE '^[0-9a-f]{64}' || true)
  [ -n "$want" ] && [ "$want" = "$got" ]
}

check_backup(){ [ -d "$BACKUP" ] && python3 scripts/verify-backup.py "$BACKUP"; }

backup_step(){
  say "Step 2: backup" "Schritt 2: Sicherung"
  if [ -n "$BACKUP" ]; then
    check_backup || die "$BACKUP is not a complete backup; nothing is flashed" "$BACKUP ist keine vollständige Sicherung; es wird nichts geflasht"
    boot_ramdisk
    same_speaker || die "$BACKUP belongs to another speaker; nothing is flashed" "$BACKUP gehört zu einem anderen Lautsprecher; es wird nichts geflasht"
    ok "the backup belongs to this speaker" "die Sicherung gehört zu diesem Lautsprecher"
  else
    note "Reads the whole flash twice. Nothing is written to the speaker." "Liest den ganzen Flash zweimal. Am Lautsprecher wird nichts geschrieben."
    boot_ramdisk
    make_backup
    check_backup || die "the backup is not complete; nothing is flashed" "die Sicherung ist nicht vollständig; es wird nichts geflasht"
  fi
  end_session
  ok "$BACKUP"
}

# ---- step 3
second_copy(){
  say "Step 3: a second copy" "Schritt 3: eine zweite Kopie"
  note "If this backup is lost, a damaged speaker cannot be repaired: its certificates exist nowhere else. The copy holds
the keys of the speaker and your Wi-Fi password; do not share it." \
"Geht diese Sicherung verloren, lässt sich ein beschädigter Lautsprecher nicht mehr reparieren: Seine Zertifikate gibt es
sonst nirgends. Die Kopie enthält die Schlüssel des Lautsprechers und dein WLAN-Passwort; nicht weitergeben."
  local dir="" dst
  while :; do
    ask dir "Folder on another disk or USB stick (or: skip, if you have a copy already)" \
            "Ordner auf einer anderen Platte oder einem USB-Stick (oder: skip, wenn es schon eine Kopie gibt)"
    [ "$dir" != skip ] || return 0
    [ -d "$dir" ] || { warn "no such folder" "diesen Ordner gibt es nicht"; continue; }
    dst=$dir/invoke-$(basename "$BACKUP")
    if [ "$(stat -c %d "$dir")" = "$(stat -c %d "$BACKUP")" ]; then
      warn "That is the same disk as the first copy." "Das ist dieselbe Platte wie die erste Kopie."
      ask_yn "Use it anyway?" "Trotzdem nehmen?" n || continue
    fi
    if mkdir -p "$dst" && cp "$BACKUP"/* "$dst/" && sync && (cd "$dst" && sha256sum --quiet -c SHA256SUMS); then
      ok "$dst"; return 0
    fi
    warn "the copy failed" "die Kopie ist gescheitert"
  done
}

# ---- step 4
console(){ cat "$(cat "$USB_WORK/.log")"; }
console_open(){ [ -s "$(cat "$USB_WORK/.log")" ]; }
says(){ grep -qF "$1" <<< "$(console | tr -s ' \r\n' ' ')"; }

# asks again until the boot loader is up and answers
keeps_blocks(){
  says "without erase all" && return
  tools/uboot-send.sh "help l2nand"; sleep 4
  says "without erase all"
}

flash_step(){
  say "Step 4: flash" "Schritt 4: Flashen"
  rm -f "$USB_WORK"   # left over from an earlier session
  start_session tools/usb-flash.sh
  explain_flashing_mode
  until_ok "$BOOT_WAIT" console_open || die "no connection to the speaker; nothing was written" "keine Verbindung zum Lautsprecher; es wurde nichts geschrieben"

  # the boot loader itself has to say that -m keeps the other blocks (factory_setting)
  until_ok "$ASK_WAIT" keeps_blocks ||
    die "the boot loader does not know 'l2nand -m'; nothing was written" "der Bootloader kennt 'l2nand -m' nicht; es wurde nichts geschrieben"
  ok "connected to the boot loader" "mit dem Bootloader verbunden"

  local word a=""; word=$(t flash flashen)
  warn "Now the flash of the speaker is written. Do not unplug power or USB until I say so." \
       "Jetzt wird der Flash des Lautsprechers beschrieben. Strom und USB nicht abziehen, bis ich es sage."
  ask a "Type '$word' to start" "Zum Starten '$word' eingeben"
  [ "$a" = "$word" ] || die "aborted; nothing was written" "abgebrochen; es wurde nichts geschrieben"

  # from here on this script never ends the USB tool by itself, and Ctrl+C does nothing
  trap '' INT; trap - EXIT
  tools/uboot-send.sh "l2nand -m 83"
  info "Writing; this takes some minutes. Console: $(cat "$USB_WORK/.log")" \
       "Schreibe; das dauert einige Minuten. Konsole: $(cat "$USB_WORK/.log")"
  until_ok "$FLASH_WAIT" says "u2nand succeed" || leave_on "The boot loader did not report success." "Der Bootloader hat keinen Erfolg gemeldet."
  ok "written" "geschrieben"
}

leave_on(){
  warn "$1" "$2"
  die "Do NOT unplug the speaker and do not close the USB tool. The console is in $(cat "$USB_WORK/.log"), the
backup in $BACKUP. Ask for help with both facts (never share the backup): https://github.com/shrippen/leuchtfeuer/issues" \
"Den Lautsprecher NICHT abziehen und das USB-Werkzeug nicht beenden. Die Konsole steht in $(cat "$USB_WORK/.log"),
die Sicherung in $BACKUP. Mit beidem um Hilfe bitten (die Sicherung nie weitergeben): https://github.com/shrippen/leuchtfeuer/issues"
}

# ---- step 5
compare_step(){
  say "Step 5: compare with the backup" "Schritt 5: mit der Sicherung vergleichen"
  tools/uboot-send.sh ramdisk || leave_on "The speaker did not start the check." "Der Lautsprecher hat die Prüfung nicht gestartet."
  until_ok 300 in_ramdisk || leave_on "The speaker did not start the check." "Der Lautsprecher hat die Prüfung nicht gestartet."
  scripts/verify-after-flash.sh "$BACKUP" || leave_on "The flash differs from what it should hold." "Im Flash steht nicht, was dort stehen soll."
  end_session; trap - INT
  ok "certificates untouched, image complete" "Zertifikate unberührt, Abbild vollständig"
}

[ "$INTERACTIVE" = 1 ] || die "flash.sh needs a terminal: it asks before every step" "flash.sh braucht ein Terminal: Es fragt vor jedem Schritt"
say "Flash a Harman Kardon Invoke" "Harman Kardon Invoke flashen"
warn "This can brick the speaker. You do it at your own risk." "Das kann den Lautsprecher unbrauchbar machen. Du tust es auf eigene Gefahr."
ask_yn "Continue?" "Weiter?" n || die "aborted" "abgebrochen"
check_computer
backup_step
second_copy
flash_step
compare_step
info "
Done. Unplug the speaker and plug it in again. Next: put it into your Wi-Fi with scripts/wifi-setup.sh (docs/INVOKE.md, part 3),
then ./install.sh." "
Fertig. Den Lautsprecher aus- und wieder einstecken. Weiter: mit scripts/wifi-setup.sh ins WLAN (docs/INVOKE.de.md, Teil 3),
dann ./install.sh."
