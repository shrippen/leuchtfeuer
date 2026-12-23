#!/usr/bin/env bash
# flash.sh: Geschrieben wird nur mit vollständiger Sicherung genau dieses Lautsprechers, einem Bootloader, der -m kennt, und
# ausdrücklicher Bestätigung. Werkzeuge und adb sind Attrappen, die Eingaben kommen über ein Pseudo-Terminal.
#   bash tests/flash_test.sh
set -u
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
fail=0
check(){ if eval "$2"; then echo "ok    $1"; else echo "FEHLER $1"; fail=1; fi; }

R=$T/repo
mkdir -p "$R/scripts" "$R/tools" "$R/firmware/extracted/flashing/marvell_flash_tool" "$T/bin" "$T/stick" "$T/tmp" "$T/work"
cp "$ROOT/flash.sh" "$R/"; cp "$ROOT/scripts/lib.sh" "$ROOT/scripts/verify-backup.py" "$ROOT/scripts/fetch.sh" "$R/scripts/"; : > "$R/firmware/83_IMAGE"

# eine kleine, vollständige Sicherung; das Kennzeichen steht in factory_setting
cat > "$T/mkbackup.py" <<'P'
import hashlib, pathlib, sys
d = pathlib.Path(sys.argv[1]); d.mkdir(parents=True)
names = "block0 pre-bootloader post-bootloader postbootloaderB factory_setting tz_en tz_en-B bootimgs_B bsl bootimgs rootfs app fw_stat tail".split()
mtd, data = "", b""
for i, n in enumerate(names):
    b = {"rootfs": b"hsqs", "factory_setting": sys.argv[2].encode()}.get(n, n.encode()).ljust(2048, b"\0")
    (d / f"{i:02d}_{n}.bin").write_bytes(b); mtd += f'mtd{i}: 00000800 00020000 "{n}"\n'; data += b
(d / "proc_mtd.txt").write_text(mtd)
(d / "nand_raw_oob.bin").write_bytes(b"".join(data[i:i + 2048] + b"o" * 64 for i in range(0, len(data), 2048)))
(d / "SHA256SUMS").write_text("".join(f"{hashlib.sha256(f.read_bytes()).hexdigest()}  ./{f.name}\n" for f in sorted(d.glob("*.bin"))))
P
stub(){ printf '#!/bin/bash\n%s\n' "$2" > "$1"; chmod +x "$1"; }
stub "$R/tools/usb-ramboot.sh" 'sleep 60'
stub "$R/scripts/nand-backup.sh" "[ -z \"\${BAD_READ:-}\" ] || exit 1; python3 $T/mkbackup.py backup/neu geraet1; [ -z \"\${CUT:-}\" ] || rm backup/neu/11_app.bin"
stub "$R/tools/usb-flash.sh" "case \${1:-} in check) exit 0 ;; plan) cp \$3 $T/health; [ -z \"\${REFUSED:-}\" ] || exit 1; printf '%s\\n' \${PLAN:-rootfs app}; exit ;; esac
echo \"\$*\" > $T/session; rm -f $T/work/.written; echo U-Boot > $T/console; echo $T/console > $T/work/.log; ln -sfn $T/work \"\$TMPDIR/invoke-flash.current\"; sleep 60"
# flash.sh ignoriert SIGTERM beim Schreiben, und nicht jedes timeout hebt das für seinen Befehl auf (Ubuntu 26.04)
stub "$R/tools/uboot-send.sh" "trap '' TERM
[ -z \"\${HANGS:-}\" ] || case \$1 in l2nand*) exec /bin/sleep 60 ;; esac
[ -z \"\${GARBLED:-}\" ] || case \$1 in l2nand*) exit 5 ;; esac
echo \"\$1\" >> $T/sent
case \$1 in 'help l2nand') [ -n \"\${OLD_BOOT:-}\" ] || printf 'burn it to NAND, without\\r\\n erase all NAND content\\n' >> $T/console ;; l2nand*) : > $T/work/.written; [ -z \"\${LATE:-}\" ] || exec /bin/sleep 60
  if [ -n \"\${FAILS_ONCE:-}\" ] && [ ! -e $T/failed ]; then touch $T/failed; printf 'write error\\r\\nMV88DE3100|> ' >> $T/console; exit; fi
  [ -n \"\${NO_SUCCESS:-}\" ] || echo 'Congratulations! u2nand succeed!' >> $T/console ;; esac"
stub "$R/scripts/verify-after-flash.sh" "echo \"\$1\" > $T/compared; exit \${DIFFERS:-0}"
# adb: factory_setting steht in $T/id, der Rest wie in der Sicherung; mit CHANGED weicht er ab
cat > "$T/bin/adb" <<A
#!/bin/bash
(exec > /dev/null 2>&1; exec /bin/sleep 3) &   # wie der Dienst, den adb zurücklässt
case \$* in *INVOKE_BACKUP*) echo ok; exit ;; esac
case \$* in *'NAND device'*) printf 'NAND device\nbadblock at c000000\nrc=0\n'; exit ;; esac
n=\$(sed 's/.*mtd\([0-9]*\) .*/\1/' <<< "\$*")
[ "\$n" != 4 ] || exec sha256sum $T/id
[ -z "\${CHANGED:-}" ] || exec sha256sum $T/id
sha256sum \$(printf '%s/%02d_*' "\${OLDDIR:-$R/backup/alt}" "\$n")
A
chmod +x "$T/bin/adb"
stub "$T/bin/curl" 'while [ "$1" != -o ]; do shift; done; echo x > "$2"'
stub "$T/bin/unzip" 'mkdir -p extracted/flashing/marvell_flash_tool'
stub "$T/bin/socat" 'exit 0'; stub "$T/bin/sleep" '[ "$1" = 60 ] && exec /bin/sleep 60; exec /bin/sleep 0.05'
printf geraet1 > "$T/id"; truncate -s 2048 "$T/id"

# nach einem Fehler beim Schreiben lässt flash.sh das USB-Werkzeug laufen; nur das aus diesem Test beenden, nie ein echtes
running(){ local p; for p in $(pgrep -f 'tools/usb-(flash|ramboot).sh'); do [ "$(readlink "/proc/$p/cwd")" != "$R" ] || echo "$p"; done; }
left(){ local p; for p in $(running); do kill -- "-$p" 2>/dev/null; done; sleep 0.2; }
# run <Eingaben, durch | getrennt> [Angaben]: Ausgabe in $T/out, Rückgabe in $rc
run(){
  local in=$1; shift
  rm -rf "$R/backup" "$T/failed" "$T/session" "$T/health" "$T/sent" "$T/compared" "$T/stick"/*; touch "$T/sent"
  [ -z "${OLD:-}" ] || python3 "$T/mkbackup.py" "$R/backup/alt" "$OLD"
  printf '%s' "$in" | tr '|' '\n' > "$T/in"
  rc=0
  TMPDIR=$T/tmp LEUCHTFEUER_LANG=en LEUCHTFEUER_BOOT_WAIT=5 LEUCHTFEUER_SEND_WAIT=2 LEUCHTFEUER_ASK_WAIT=2 LEUCHTFEUER_FLASH_WAIT=2 LEUCHTFEUER_IDLE_WAIT=1 PATH=$T/bin:$PATH \
    timeout 50 script -qec "bash $R/flash.sh $*" /dev/null < "$T/in" > "$T/out" 2>&1 || rc=$?
}
written(){ grep -q '^l2nand' "$T/sent"; }

run "y|$T/stick|y|flash|"
check "vollständiger Ablauf" '[ $rc = 0 ] && [ "$(cat "$T/sent" | tr "\n" ",")" = "help l2nand,l2nand -m 83,ramdisk," ] && [ "$(cat "$T/compared")" = "$R/backup/neu" ]'
check "nur die abweichenden Einträge kommen ins Abbild" '[ "$(cat "$T/session")" = "$R/backup/neu $R/recon/nand-health.txt" ] && grep -q "badblock at c000000" "$T/health"'
check "sagt, was geschrieben wird" 'grep -q "Written: rootfs app" "$T/out" && ! grep -q "boot blocks" "$T/out"'
check "zweite Kopie geprüft abgelegt" '(cd "$T/stick/invoke-neu" && sha256sum --quiet -c SHA256SUMS)'
run "y|$T/stick|y|yes|"
check "ohne das Wort: nichts geschrieben" '[ $rc != 0 ] && ! written'
BAD_READ=1; export BAD_READ; run "y|skip|flash|"; unset BAD_READ
check "Sicherung gescheitert: nichts geschrieben" '[ $rc != 0 ] && [ ! -s "$T/sent" ]'
CUT=1; export CUT; run "y|skip|flash|"; unset CUT
check "Sicherung unvollständig: nichts geschrieben" '[ $rc != 0 ] && [ ! -s "$T/sent" ]'
OLD=geraet2 run "y|skip|flash|" --backup "$R/backup/alt"
check "Sicherung eines anderen Lautsprechers: nichts geschrieben" '[ $rc != 0 ] && [ ! -s "$T/sent" ] && grep -q "another speaker" "$T/out"'
OLD=geraet1 run "y|skip|flash|" --backup "$R/backup/alt"
check "eigene ältere Sicherung genügt" '[ $rc = 0 ] && [ "$(cat "$T/compared")" = "$R/backup/alt" ]'
python3 "$T/mkbackup.py" "$T/fern/b" geraet1
(cd "$T/fern" && export OLDDIR=$T/fern/b && run "y|skip|flash|" --backup b; [ $rc = 0 ] && [ "$(cat "$T/compared")" = "$T/fern/b" ])
check "Sicherung mit Pfad ab dem Ordner des Aufrufs" '[ '$?' = 0 ]'
CHANGED=1; export CHANGED; OLD=geraet1 run "y|skip|flash|" --backup "$R/backup/alt"; unset CHANGED
check "Sicherung überholt: nichts geschrieben" '[ $rc != 0 ] && [ ! -s "$T/sent" ] && grep -q "out of date" "$T/out"'
run "y|skip|$T/stick|y|flash|"
check "neue Sicherung: ohne zweite Kopie geht es nicht weiter" '[ $rc = 0 ] && [ -f "$T/stick/invoke-neu/SHA256SUMS" ]'
HANGS=1; export HANGS; run "y|$T/stick|y|flash|"; unset HANGS
check "USB-Werkzeug beendet: Abbruch statt Warten, nichts geschrieben" '[ $rc != 0 ] && [ $rc != 124 ] && ! written && grep -q "nothing was written" "$T/out"'
check "Abbruch nennt den ganzen Pfad der Sicherung" 'grep -q -- "--backup $R/backup/neu" "$T/out"'
rm -rf "$R/firmware"; run "y|y|$T/stick|y|flash|"
check "frischer Klon ohne firmware/: lädt und läuft durch" '[ $rc = 0 ] && [ -f "$R/firmware/83_IMAGE" ]'
OLD_BOOT=1; export OLD_BOOT; run "y|$T/stick|y|flash|"; unset OLD_BOOT
check "Bootloader ohne -m: nichts geschrieben" '[ $rc != 0 ] && ! written'
NO_SUCCESS=1; export NO_SUCCESS; run "y|$T/stick|y|flash|"; unset NO_SUCCESS
check "kein Erfolg gemeldet: Warnung, nicht abziehen" '[ $rc != 0 ] && grep -q "Do NOT unplug" "$T/out" && [ ! -f "$T/compared" ]'
left
DIFFERS=10; export DIFFERS; run "y|$T/stick|y|flash|"; unset DIFFERS
check "Vergleich scheitert ohne Startblöcke: neuer Anlauf, kein Ende im Unklaren" '[ $rc != 0 ] && grep -q "boot blocks and certificates are right" "$T/out"'
DIFFERS=2; export DIFFERS; run "y|$T/stick|y|flash|"; unset DIFFERS
check "Vergleich scheitert bei Startblöcken oder Zertifikaten, auch ungeplant: nicht abziehen" '[ $rc != 0 ] && grep -q "Do NOT unplug" "$T/out"'
left
PLAN="block0 app"; export PLAN; run "y|$T/stick|y|n|flash|"
check "andere Startblöcke: eigene Frage, bei Nein nichts geschrieben" '[ $rc != 0 ] && ! written && grep -q "boot blocks" "$T/out"'
unset PLAN
GARBLED=1; export GARBLED; run "y|$T/stick|y|flash|"; unset GARBLED
check "Schreibbefehl verändert angekommen: richtige Ursache, nichts geschrieben" '[ $rc != 0 ] && ! written && grep -q "did not take the command" "$T/out"'
REFUSED=1; export REFUSED; run "y|$T/stick|y|flash|"; unset REFUSED
check "Abbild passt nicht zum Gerät: nichts geschrieben" '[ $rc != 0 ] && [ ! -s "$T/sent" ]'
LATE=1; export LATE; run "y|$T/stick|y|flash|"; unset LATE
check "Zeit läuft nach dem Schreibbefehl ab: nicht abziehen" '[ $rc != 0 ] && grep -q "Do NOT unplug" "$T/out" && ! grep -q "nothing was written" "$T/out" && [ -n "$(running)" ]'
left
FAILS_ONCE=1; export FAILS_ONCE; run "y|$T/stick|y|flash|y|"; unset FAILS_ONCE
check "Schreiben gescheitert: gleich noch einmal, in derselben Sitzung" '[ $rc = 0 ] && [ "$(grep -c "^l2nand" "$T/sent")" = 2 ]'
exec 8> "$T/tmp/invoke-flash.lock"; flock 8
run "y|$T/stick|y|flash|"
check "zweites flash.sh zugleich abgelehnt" '[ $rc != 0 ] && [ ! -s "$T/sent" ] && grep -q "already running" "$T/out"'
exec 8>&-
rc=0; (cd "$R" && PATH=$T/bin:$PATH bash flash.sh < /dev/null > "$T/out" 2>&1) || rc=$?
check "ohne Terminal: Abbruch" '[ $rc != 0 ] && grep -q terminal "$T/out"'
left
exit $fail
