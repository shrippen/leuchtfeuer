#!/usr/bin/env bash
# Guided flashing of a Harman Kardon Invoke with the rooted image StockRoot (docs/INVOKE.md, parts 1 and 2):
# back up, check the backup, copy it to a second place, only then flash, afterwards compare with the backup.
# Without a complete, checked backup of this very speaker nothing is flashed. Written is only what differs from the backup:
# boot blocks that are right already are never erased (tools/flash-image.py).
#
#   ./flash.sh                     back up, then flash
#   ./flash.sh --backup DIR        use a backup made earlier; the speaker is compared with it first
#
# Needs a terminal: every step asks. The steps by hand are the tools it calls: tools/usb-ramboot.sh,
# scripts/nand-backup.sh, scripts/verify-backup.py, tools/usb-flash.sh, tools/uboot-send.sh, scripts/verify-after-flash.sh.
# Messages are English or German depending on $LANG (override with LEUCHTFEUER_LANG=en|de).
set -euo pipefail
exec 3>&1   # for output inside until_ok, which discards it
CALLER=$PWD
cd "$(dirname "$0")"
# shellcheck source=scripts/lib.sh
. scripts/lib.sh
umask 077   # the backup holds the keys of the speaker

BOOT_WAIT=${LEUCHTFEUER_BOOT_WAIT:-900}     # seconds for the flashing mode, which may take several attempts
ASK_WAIT=${LEUCHTFEUER_ASK_WAIT:-180}        # seconds for the boot loader to answer after the first sign of life
SEND_WAIT=${LEUCHTFEUER_SEND_WAIT:-20}       # seconds to hand a command to the console; it blocks when nobody reads
FLASH_WAIT=${LEUCHTFEUER_FLASH_WAIT:-2400}  # seconds for writing
IDLE_WAIT=${LEUCHTFEUER_IDLE_WAIT:-30}      # a prompt this many seconds old: the boot loader has given up
export ANDROID_SERIAL=invokebackup          # only the speaker in the backup ramdisk, never a phone that is plugged in too
TOOL_GONE=60                                # seconds to wait on when the USB tool has ended
USB_WORK=${TMPDIR:-/tmp}/invoke-flash.current   # folder of the running tools/usb-flash.sh
HEALTH=$PWD/recon/nand-health.txt           # chip, bad blocks and unreadable places of this speaker
BOOT_PARTS="block0 pre-bootloader post-bootloader tz_en"   # damaged, the flashing mode may be gone too
IMAGE_PARTS="$BOOT_PARTS bootimgs bootimgs_B bsl rootfs"   # what the image holds, without app
WRITES=""                                   # what is going to be written
SESSION=""                                  # process group of the running USB tool
BACKUP=""
SKIP_COPY=0                                 # 1 = the backup is an earlier one, a second copy may exist

while [ $# -gt 0 ]; do
  case $1 in
    --backup) case ${2:?} in /*) BACKUP=$2 ;; *) BACKUP=$CALLER/$2 ;; esac; shift 2 ;;
    -h|--help) sed -n '2,14p' "$0"; exit 0 ;;
    *) echo "unknown option: $1 (see --help)" >&2; exit 2 ;;
  esac
done

end_session(){ [ -z "$SESSION" ] || kill -- "-$SESSION" 2>/dev/null || true; SESSION=""; }
trap end_session EXIT

# one at a time: two sessions would send commands to each other's speaker. The USB tool keeps the lock while it runs.
lock(){
  exec 9> "${TMPDIR:-/tmp}/invoke-flash.lock"
  flock -n 9 || die "flash.sh is already running, or the USB tool of an earlier run still is" \
    "flash.sh läuft schon, oder das USB-Werkzeug eines früheren Laufs läuft noch"
}
# adb leaves a server behind, which must not keep the lock
adb(){ command adb "$@" 9>&-; }

# start_session <script> [args]: the USB tool in the background, in its own group: Ctrl+C does not reach it
start_session(){
  mkdir -p recon
  local awake=(systemd-inhibit --what=sleep:idle:handle-lid-switch --who=flash.sh --why=flash)
  "${awake[@]}" true > /dev/null 2>&1 < /dev/null || awake=()
  setsid "${awake[@]}" "$@" > recon/flash-guide.log 2>&1 < /dev/null &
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
  for c in adb python3 socat curl unzip setsid flock; do command -v $c >/dev/null || die "$c is missing" "$c fehlt"; done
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
  scripts/nand-backup.sh 9>&- || die "the backup failed; nothing was changed on the speaker" "die Sicherung ist gescheitert; am Lautsprecher wurde nichts geändert"
  after=$(ls backup)
  BACKUP=$PWD/backup/$(comm -13 <(printf '%s\n' "$before" | sort) <(printf '%s\n' "$after" | sort) | tail -n 1)
}

# unchanged <partition>: the speaker holds what the backup holds. Only checksums, never contents.
unchanged(){
  local n want got
  n=$(sed -n "s/^mtd\([0-9]*\): .*\"$1\"\$/\1/p" "$BACKUP/proc_mtd.txt")
  want=$(sha256sum "$(printf '%s/%02d_%s.bin' "$BACKUP" "$n" "$1")" | cut -d' ' -f1)
  got=$(adb shell "nandread -d /dev/mtd/mtd$n -f /tmp/id.bin -s 0 >/dev/null 2>&1; /bin/busybox sha256sum /tmp/id.bin; rm /tmp/id.bin" < /dev/null |
    tr -d '\r' | grep -oE '^[0-9a-f]{64}' || true)
  [ -n "$want" ] && [ "$want" = "$got" ]
}

# reads the whole chip once more, only for its messages (formats: tools/flash-image.py)
chip_health(){
  local n
  n=$(sed -n 's/^mtd\([0-9]*\): .*"nand"$/\1/p' "$BACKUP/proc_mtd.txt")
  mkdir -p recon
  adb shell "dmesg | /bin/busybox grep 'NAND device'; nandread -d /dev/mtd/mtd$n -f /dev/null -v > /tmp/health.txt 2>&1; rc=\$?
/bin/busybox grep -E 'badblock at|ecc failed' /tmp/health.txt; echo rc=\$rc" < /dev/null | tr -d '\r' > "$HEALTH"
}

has(){ case " $1 " in *" $2 "*) return 0 ;; esac; return 1; }

# plan: what is written; what is left out must be on the speaker as it is in the backup
plan(){
  note "Reads the whole flash once more and looks for bad blocks." "Liest den ganzen Flash noch einmal und sucht defekte Blöcke."
  chip_health || true
  WRITES=$(tools/usb-flash.sh plan "$BACKUP" "$HEALTH" | tr '\n' ' ') ||
    die "the image does not fit this speaker (reason above); nothing is flashed" "das Abbild passt nicht zu diesem Lautsprecher (Grund oben); es wird nichts geflasht"
  WRITES=${WRITES% }
  [ -n "$WRITES" ] || die "no plan; nothing is flashed" "kein Plan; es wird nichts geflasht"
  local p
  for p in $IMAGE_PARTS; do
    has "$WRITES" "$p" || [ $SKIP_COPY = 0 ] || unchanged "$p" || out_of_date "$p"
  done
  ok "bad blocks: $(grep -c 'badblock at' "$HEALTH" || true)" "defekte Blöcke: $(grep -c 'badblock at' "$HEALTH" || true)"
}
out_of_date(){
  die "$BACKUP is out of date ($1 has changed); start again without --backup" "$BACKUP ist überholt ($1 hat sich geändert); ohne --backup neu starten"
}

check_backup(){ [ -d "$BACKUP" ] && python3 scripts/verify-backup.py "$BACKUP"; }

backup_step(){
  say "Step 2: backup" "Schritt 2: Sicherung"
  if [ -n "$BACKUP" ]; then
    check_backup || die "$BACKUP is not a complete backup; nothing is flashed" "$BACKUP ist keine vollständige Sicherung; es wird nichts geflasht"
    boot_ramdisk
    unchanged factory_setting || die "$BACKUP belongs to another speaker; nothing is flashed" "$BACKUP gehört zu einem anderen Lautsprecher; es wird nichts geflasht"
    # these stay as they are when flashing, and step 5 expects them as in the backup
    local p
    for p in postbootloaderB tz_en-B fw_stat tail; do
      unchanged $p || out_of_date $p
    done
    ok "the backup belongs to this speaker and is current" "die Sicherung gehört zu diesem Lautsprecher und ist aktuell"
    SKIP_COPY=1
  else
    note "Reads the whole flash twice. Nothing is written to the speaker." "Liest den ganzen Flash zweimal. Am Lautsprecher wird nichts geschrieben."
    boot_ramdisk
    make_backup
    check_backup || die "the backup is not complete; nothing is flashed" "die Sicherung ist nicht vollständig; es wird nichts geflasht"
  fi
  plan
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
  [ $SKIP_COPY = 0 ] || note "If you have a second copy already, enter: skip" "Gibt es schon eine zweite Kopie, eingeben: skip"
  local dir="" dst
  while :; do
    ask dir "Folder on another disk or USB stick" "Ordner auf einer anderen Platte oder einem USB-Stick"
    if [ $SKIP_COPY = 1 ] && [ "$dir" = skip ]; then return 0; fi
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
FROM=0   # only what the console says after this many bytes counts
console(){ tail -c +$((FROM + 1)) "$(cat "$USB_WORK/.log")"; }
# written: done? Shows each new line of the console, so that an error is seen at once.
SHOWN=0
written(){
  local n; n=$(console | wc -l)
  if [ "$n" -gt $SHOWN ]; then console | tail -n +$((SHOWN + 1)) | head -n $((n - SHOWN)) | tr -d '\r\0' >&3; SHOWN=$n; fi
  says "u2nand succeed"
}
# over: written, or the boot loader is back at its prompt without saying so
over(){
  written && return
  local age; age=$(($(date +%s) - $(stat -c %Y "$(cat "$USB_WORK/.log")")))
  [ $age -ge "$IDLE_WAIT" ] && grep -q '|> *$' <<< "$(console | tr -d '\r\0' | tail -n 1)"
}
console_open(){ [ -s "$(cat "$USB_WORK/.log")" ]; }
says(){ grep -qF "$1" <<< "$(console | tr -d '\0' | tr -s ' \r\n' ' ')"; }

# send <seconds> <command>: fails when the console is gone (the USB tool has ended, or the speaker was unplugged).
# -k: this script ignores TERM while writing, and a command may inherit that; then only KILL ends it
send(){ timeout -k 2 "$1" tools/uboot-send.sh "$2"; }

# asks again until the boot loader is up and answers
keeps_blocks(){
  says "without erase all" && return
  send "$SEND_WAIT" "help l2nand" || return 1
  sleep 4
  says "without erase all"
}

flash_step(){
  say "Step 4: flash" "Schritt 4: Flashen"
  rm -f "$USB_WORK"   # left over from an earlier session
  start_session tools/usb-flash.sh "$BACKUP" "$HEALTH"
  warn "It must be the same speaker as in step 2, with its power supply at the mains and USB straight at this computer." \
       "Es muss derselbe Lautsprecher sein wie in Schritt 2, das Netzteil fest in der Steckdose, USB direkt an diesem Rechner."
  explain_flashing_mode
  until_ok "$BOOT_WAIT" console_open || die "no connection to the speaker; nothing was written" "keine Verbindung zum Lautsprecher; es wurde nichts geschrieben"

  # the boot loader itself has to say that -m keeps the other blocks (factory_setting)
  until_ok "$ASK_WAIT" keeps_blocks ||
    die "the boot loader did not confirm that 'l2nand -m' keeps the rest of the flash; nothing was written. Its console: $(cat "$USB_WORK/.log")" \
        "der Bootloader hat nicht bestätigt, dass 'l2nand -m' den übrigen Flash schont; es wurde nichts geschrieben. Seine Konsole: $(cat "$USB_WORK/.log")"
  ok "connected to the boot loader" "mit dem Bootloader verbunden"

  ask_boot
  info "Written: $WRITES. Everything else stays as it is." "Geschrieben: $WRITES. Alles andere bleibt, wie es ist."
  local word a=""; word=$(t flash flashen)
  warn "Now the flash of the speaker is written. Do not unplug power or USB until I say so." \
       "Jetzt wird der Flash des Lautsprechers beschrieben. Strom und USB nicht abziehen, bis ich es sage."
  ask a "Type '$word' to start" "Zum Starten '$word' eingeben"
  [ "$a" = "$word" ] || die "aborted; nothing was written" "abgebrochen; es wurde nichts geschrieben"

  # from here on this script never ends the USB tool by itself, and Ctrl+C does nothing
  trap '' INT HUP TERM; trap - EXIT
  write_image
  ok "written" "geschrieben"
}

# the boot blocks differ from the image: the one case in which a power cut may cost the speaker
ask_boot(){
  local p boot=""
  for p in $BOOT_PARTS; do if has "$WRITES" "$p"; then boot="$boot $p"; fi; done
  [ -n "$boot" ] || return 0
  warn "This speaker has other boot blocks than the image:$boot. They are erased and written. If the power fails in these
seconds, the speaker may be beyond repair: that the flashing mode still works then is not proven." \
"Dieser Lautsprecher hat andere Startblöcke als das Abbild:$boot. Sie werden gelöscht und neu geschrieben. Fällt in
diesen Sekunden der Strom aus, ist er vielleicht nicht mehr zu retten: Dass der Flashing-Modus dann noch geht, ist nicht belegt."
  ask_yn "Write the boot blocks?" "Die Startblöcke schreiben?" n || die "aborted; nothing was written" "abgebrochen; es wurde nichts geschrieben"
}

# writes, and again when the boot loader gives up: what is half written is best repaired in the same session
write_image(){
  while :; do
    FROM=$(stat -c %s "$(cat "$USB_WORK/.log")"); SHOWN=0
    send "$SEND_WAIT" "l2nand -m 83" || not_sent $?
    info "Writing; this takes some minutes. Console: $(cat "$USB_WORK/.log")" \
         "Schreibe; das dauert einige Minuten. Konsole: $(cat "$USB_WORK/.log")"
    until_ok "$FLASH_WAIT" over || true
    if written; then return; fi
    over || leave_on "The boot loader did not report success." "Der Bootloader hat keinen Erfolg gemeldet."
    warn "The boot loader has stopped without success." "Der Bootloader hat ohne Erfolg aufgehört."
    ask_yn "Write again now? That is the best repair." "Jetzt noch einmal schreiben? Das ist die beste Reparatur." y ||
      leave_on "The flash is incomplete." "Der Flash ist unvollständig."
  done
}

# the command did not get through. Only when it surely never started (tools/uboot-send.sh) the speaker may be unplugged.
GARBLED=5   # tools/uboot-send.sh: arrived differently, not run
not_sent(){
  [ ! -e "$USB_WORK/.written" ] || leave_on "The connection is gone; the speaker may be writing." "Die Verbindung ist weg; der Lautsprecher schreibt vielleicht gerade."
  end_session
  [ "$1" != $GARBLED ] || die "the boot loader did not take the command as it was sent; nothing was written. Unplug the speaker and start again with --backup $BACKUP" \
    "der Bootloader hat den Befehl nicht so angenommen, wie er gesendet wurde; es wurde nichts geschrieben. Lautsprecher abziehen und neu starten mit --backup $BACKUP"
  die "the connection is gone; nothing was written. Unplug the speaker and start again with --backup $BACKUP" \
      "die Verbindung ist weg; es wurde nichts geschrieben. Lautsprecher abziehen und neu starten mit --backup $BACKUP"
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
  send 300 ramdisk || leave_on "The speaker did not start the check." "Der Lautsprecher hat die Prüfung nicht gestartet."
  until_ok 300 in_ramdisk || leave_on "The speaker did not start the check." "Der Lautsprecher hat die Prüfung nicht gestartet."
  local rc=0
  scripts/verify-after-flash.sh "$BACKUP" 9>&- || rc=$?
  [ $rc = 0 ] || differs $rc
  end_session; trap - INT HUP TERM
  ok "certificates untouched, image complete" "Zertifikate unberührt, Abbild vollständig"
}

RETRY_OK=10   # scripts/verify-after-flash.sh: boot blocks and certificates are right, so the flashing mode will work again
differs(){
  [ "$1" = $RETRY_OK ] || leave_on "The flash differs from what it should hold." "Im Flash steht nicht, was dort stehen soll."
  end_session
  die "the flash differs from what it should hold. The boot blocks and certificates are right: unplug the speaker, then ./flash.sh --backup $BACKUP" \
      "im Flash steht nicht, was dort stehen soll. Startblöcke und Zertifikate stimmen: Lautsprecher abziehen, dann ./flash.sh --backup $BACKUP"
}

[ "$INTERACTIVE" = 1 ] || die "flash.sh needs a terminal: it asks before every step" "flash.sh braucht ein Terminal: Es fragt vor jedem Schritt"
say "Flash a Harman Kardon Invoke" "Harman Kardon Invoke flashen"
warn "This can brick the speaker. You do it at your own risk." "Das kann den Lautsprecher unbrauchbar machen. Du tust es auf eigene Gefahr."
ask_yn "Continue?" "Weiter?" n || die "aborted" "abgebrochen"
lock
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
