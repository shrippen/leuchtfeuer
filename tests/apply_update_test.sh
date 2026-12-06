#!/bin/sh
# Prüft device/leuchtfeuer/apply-update.sh: Sichern, Ersetzen (Bind-Mount-Dateien an Ort und Stelle), Entfernen, Rückfall.
#   sh tests/apply_update_test.sh
set -u
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
export LEUCHTFEUER_DIR=$T/d LEUCHTFEUER_RUN=$T/r
mkdir -p $T/d/bin $T/d/services $T/r $T/s/bin
fail=0
check(){ if eval "$2"; then echo "ok    $1"; else echo "FEHLER $1"; fail=1; fi; }
echo alt > $T/d/bin/a; echo bleibt > $T/d/bin/k; echo weg > $T/d/services/volume-sync.sh
echo v1 > $T/d/VERSION; echo pod1 > $T/d/podium.conf; : > $T/d/hook.log
echo neu > $T/s/bin/a; echo frisch > $T/s/bin/n; echo pod2 > $T/s/podium.conf; echo v2 > $T/s/VERSION
echo services/volume-sync.sh > $T/s/.remove
ino=$(ls -i $T/d/podium.conf | awk '{print $1}')
ino_a=$(ls -i $T/d/bin/a | awk '{print $1}')
sh "$ROOT/device/leuchtfeuer/apply-update.sh" apply $T/s norestart >/dev/null
check "neue Datei ersetzt" '[ "$(cat $T/d/bin/a)" = neu ] && [ "$(cat $T/d/bin/n)" = frisch ]'
check "Version" '[ "$(cat $T/d/VERSION)" = v2 ]'
check "podium.conf an Ort und Stelle (gleiche Inode)" '[ "$(cat $T/d/podium.conf)" = pod2 ] && [ "$(ls -i $T/d/podium.conf | awk "{print \$1}")" = "$ino" ]'
check "entfallene Datei entfernt" '[ ! -e $T/d/services/volume-sync.sh ]'
check "Sicherung als Hardlink (keine zweite Kopie), podium.conf kopiert" '[ "$(ls -i $T/d/.prev/bin/a | awk "{print \$1}")" = "$ino_a" ] && [ "$(cat $T/d/.prev/bin/a)" = alt ] && [ "$(cat $T/d/.prev/podium.conf)" = pod1 ]'
check "update-pending gesetzt" '[ -f $T/d/update-pending ]'
check "Stufe aufgeräumt" '[ ! -e $T/s ]'
# Rückfall ohne Neustart der Dienste prüfen
sed 's/rollback "${2:-}"; restart_all/rollback "${2:-}"/' "$ROOT/device/leuchtfeuer/apply-update.sh" > $T/au.sh
sh $T/au.sh rollback Test >/dev/null
check "alter Stand zurück" '[ "$(cat $T/d/bin/a)" = alt ] && [ "$(cat $T/d/VERSION)" = v1 ] && [ "$(cat $T/d/podium.conf)" = pod1 ]'
check "neue Datei wieder weg, entfernte wieder da" '[ ! -e $T/d/bin/n ] && [ "$(cat $T/d/services/volume-sync.sh)" = weg ]'
check "Rückfall vermerkt" 'grep -q Test $T/d/update-rolledback && [ ! -e $T/d/update-pending ]'

# Rückfall, während das ersetzte Programm läuft (Tidal, Spotify ...): darf nicht an "Text file busy" scheitern
# (die laufende Datei wird ersetzt, nicht überschrieben). Alt = Kopie von sleep, neu = Kopie von bash (läuft).
# Nicht tail: uutils coreutils (Ubuntu 26.04) ist ein Programm, das das Werkzeug am Dateinamen
# erkennt, und verweigert "prog".
rm -rf $T/d $T/s; mkdir -p $T/d/bin $T/d/lib $T/s/bin $T/s/lib
SLEEP=$(command -v sleep) BASH=$(command -v bash)
cp "$SLEEP" $T/d/bin/prog; echo alt-lib > $T/d/lib/libx.so; echo v1 > $T/d/VERSION; : > $T/d/hook.log
cp "$BASH" $T/s/bin/prog; echo neu-lib > $T/s/lib/libx.so; echo v2 > $T/s/VERSION
sh "$ROOT/device/leuchtfeuer/apply-update.sh" apply $T/s norestart >/dev/null 2>&1
$T/d/bin/prog -c 'while :; do sleep 1; done' & sp=$!
sleep 0.2
check "neue Fassung läuft" 'cmp -s $T/d/bin/prog "$BASH" && kill -0 $sp'
sh $T/au.sh rollback Test2 >/dev/null 2>&1
check "Rückfall bei laufendem Programm vollständig" 'cmp -s $T/d/bin/prog "$SLEEP" && [ "$(cat $T/d/lib/libx.so)" = alt-lib ] && [ "$(cat $T/d/VERSION)" = v1 ]'
kill $sp 2>/dev/null

# Hersteller-Software: nur das Zielgerät kennt sie (target_update_note / target_update_restart in target.sh).
# generic (ohne Funktionen): kein Vermerk, kein Neustart von podium, auch nicht bei einem alten Vermerk.
rm -rf $T/d $T/s $T/r; mkdir -p $T/d $T/s $T/r $T/bin
echo v1 > $T/d/VERSION; echo pod1 > $T/d/podium.conf; : > $T/d/hook.log
echo v2 > $T/s/VERSION; echo pod2 > $T/s/podium.conf
sh "$ROOT/device/leuchtfeuer/apply-update.sh" apply $T/s norestart >/dev/null 2>&1
check "generic: kein podium-Vermerk" '[ ! -e $T/r/leuchtfeuer-podium-changed ]'
# restart_all ohne die Dienst- und Boot-Schritte, stop/start als Attrappen
printf '#!/bin/sh\necho "$0 $*" >> %s/calls\n' "$T" > $T/bin/stop; cp $T/bin/stop $T/bin/start; chmod +x $T/bin/stop $T/bin/start
sed -e 's|sh $D/boot.sh init|echo boot >> $T/calls|' -e '/^case /,$d' "$ROOT/device/leuchtfeuer/apply-update.sh" > $T/au2.sh
echo restart_all >> $T/au2.sh
: > $T/d/boot.sh; : > $T/r/leuchtfeuer-hook.pid; echo 1 > $T/r/leuchtfeuer-podium-changed
T=$T PATH=$T/bin:$PATH sh $T/au2.sh >/dev/null 2>&1
check "generic: Dienste neu gestartet" 'grep -q boot $T/calls'
check "generic: podium wird nicht neu gestartet" '! grep -q "stop\|start" $T/calls'

# Invoke (target.sh): geänderte podium.conf wird vermerkt, Rückfall ebenfalls; unverändert nicht.
cp "$ROOT/targets/invoke/target.sh" $T/d/target.sh
mkdir -p $T/s; echo v3 > $T/s/VERSION; echo pod3 > $T/s/podium.conf
sh "$ROOT/device/leuchtfeuer/apply-update.sh" apply $T/s norestart >/dev/null 2>&1
check "Invoke: geänderte podium.conf vermerkt" '[ "$(cat $T/r/leuchtfeuer-podium-changed)" = 1 ]'
mkdir -p $T/s; echo v4 > $T/s/VERSION; cp $T/d/podium.conf $T/s/podium.conf
sh "$ROOT/device/leuchtfeuer/apply-update.sh" apply $T/s norestart >/dev/null 2>&1
check "Invoke: unveränderte podium.conf nicht vermerkt" '[ "$(cat $T/r/leuchtfeuer-podium-changed)" = 0 ]'
sh $T/au.sh rollback Test3 >/dev/null 2>&1
check "Invoke: Rückfall vermerkt" '[ "$(cat $T/r/leuchtfeuer-podium-changed)" = 1 ]'

# Update von einem Stand mit alter target.sh (ohne die Funktionen): die neue target.sh aus der Stufe gilt.
echo 'TARGET_ID=invoke' > $T/d/target.sh; rm -f $T/r/leuchtfeuer-podium-changed
rm -rf $T/s; mkdir -p $T/s; echo v5 > $T/s/VERSION; echo pod5 > $T/s/podium.conf
cp "$ROOT/targets/invoke/target.sh" $T/s/target.sh
sh "$ROOT/device/leuchtfeuer/apply-update.sh" apply $T/s norestart >/dev/null 2>&1
check "Invoke: alte target.sh installiert, Paket bringt neue: podium.conf vermerkt" '[ "$(cat $T/r/leuchtfeuer-podium-changed)" = 1 ]'

# .remove darf nichts löschen, was aus dem Installationsordner hinausführt oder Einstellungen betrifft
rm -rf $T/d $T/s; mkdir -p $T/d/bin $T/s/bin
echo v1 > $T/d/VERSION; : > $T/d/hook.log; echo cfg > $T/d/config; echo key > $T/d/authorized_keys
echo aussen > $T/out; echo alt > $T/d/bin/weg
echo v2 > $T/s/VERSION
printf '%s\n' ../out "$T/out" /../out config authorized_keys bin/weg > $T/s/.remove
sh "$ROOT/device/leuchtfeuer/apply-update.sh" apply $T/s norestart >/dev/null 2>&1
check ".remove: Pfad mit .. oder / am Anfang wird nicht gelöscht" '[ -f $T/out ]'
check ".remove: Einstellungen und Schlüssel bleiben" '[ -f $T/d/config ] && [ -f $T/d/authorized_keys ]'
check ".remove: gültige Zeile wird weiter entfernt" '[ ! -e $T/d/bin/weg ]'

# Umgehungsversuche der Sperre: nur Pfade unter bin/ lib/ services/ bluez/{bin,lib,libexec}/ dürfen entfernt werden
rm -rf $T/d $T/s; mkdir -p $T/d/bin $T/s
echo v1 > $T/d/VERSION; : > $T/d/hook.log; echo v2 > $T/s/VERSION
for n in config authorized_keys host_ed25519 host_ecdsa sessions.json tokens.json leuchtfeuerd.json; do echo x > $T/d/$n; done
printf '%s\n' ./config .//authorized_keys host_ed25519 host_ecdsa sessions.json tokens.json ./leuchtfeuerd.json > $T/s/.remove
sh "$ROOT/device/leuchtfeuer/apply-update.sh" apply $T/s norestart >/dev/null 2>&1
check ".remove: Einstellungen und Schlüssel in Umgehungsschreibweise bleiben" '[ $(ls $T/d | grep -c -x -e config -e authorized_keys -e host_ed25519 -e host_ecdsa -e sessions.json -e tokens.json -e leuchtfeuerd.json) = 7 ]'
check ".remove: übersprungene Zeile nur einmal protokolliert" '[ "$(grep -c "host_ed25519" $T/d/hook.log)" = 1 ]'
exit $fail
