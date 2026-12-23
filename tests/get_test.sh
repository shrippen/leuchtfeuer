#!/bin/bash
# docs/get.sh: wählt das Paket nach dem System, installiert nur bei gültiger Signatur, fragt Name und Soundkarte und schaltet
# nur die Dienste ab, deren Pakete es selbst installiert hat. Attrappen für Netz und System, ohne root.
#   bash tests/get_test.sh
set -u
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
fail=0
SH=$(command -v dash || echo sh)   # wie /bin/sh unter Debian
check(){ if eval "$2"; then echo "ok    $1"; else echo "FEHLER $1"; fail=1; fi; }
KEY=$(grep -v '^#' "$ROOT/docs/release-key.pub" | head -n 1)
check "Schlüssel wie docs/release-key.pub" 'grep -q "^PUBKEY=$KEY " "$ROOT/docs/get.sh"'

# Release mit eigenem Schlüssel
(cd "$ROOT/src/relsign" && go run . keygen "$T/key" > "$T/pub.txt") || exit 1
PUB=$(grep -oE '[A-Za-z0-9+/]{43}=' "$T/pub.txt" | head -n 1)
mkdir -p "$T/bin" "$T/web" "$T/lf" "$T/asound" "$T/opt"
printf '#!/bin/sh\ncase "$*" in --check*"&"*) exit 2 ;; --check*) exit 0 ;; esac\necho "$@" > %s/setup.args\n' "$T" > "$T/lf/setup.sh"
sign(){ for a in arm64 armv7; do
  tar -C "$T/lf" -czf "$T/web/leuchtfeuer-v9.9.9-generic-$a.tar.gz" .
  (cd "$ROOT/src/relsign" && go run . sign "$T/key" "$T/web/leuchtfeuer-v9.9.9-generic-$a.tar.gz") >/dev/null || exit 1
done; }
sign
printf ' 0 [vc4hdmi0       ]: vc4-hdmi - vc4-hdmi-0\n                      vc4-hdmi-0\n 1 [Headphones     ]: bcm2835_headpho - bcm2835 Headphones\n 2 [Mic            ]: USB-Audio - Mikrofon\n' > "$T/asound/cards"
printf '00-00: x : x : playback 1\n01-00: y : y : playback 8\n02-00: z : z : capture 1\n' > "$T/asound/pcm"
# Skript mit Prüfschlüssel, Pfaden und "Terminal" des Tests
sed -e "s|^PUBKEY=.*|PUBKEY=$PUB|" -e "s|^DIR=.*|DIR=$T/opt|" -e "s|^UNIT=.*|UNIT=$T/unit|" -e "s|^FRESH=.*|FRESH=$T/var/fresh|" -e "s|^TTY=.*|TTY=/dev/null ASOUND=$T/asound|" "$ROOT/docs/get.sh" > "$T/get.sh"
stub(){ printf '#!/bin/sh\n%s\n' "$2" > "$T/bin/$1"; chmod +x "$T/bin/$1"; }
stub id 'echo 0'
stub uname 'echo ${UNAME:-aarch64}'
stub dpkg "[ \"\$1\" = --print-architecture ] && { echo \${DPKG:-arm64}; exit; }; echo dpkg \"\$@\" >> $T/apt.log"
# snapclient ist da und festgehalten (apt-mark hold), shairport-sync war es (nur seine Einstellungen liegen noch)
stub dpkg-query '[ -z "$HALF" ] || { echo half-configured; exit; }; case "${ALL:-0}$*" in 1*|*snapclient*) case $3 in *db:*) echo installed ;; *) echo hold ok installed ;; esac ;; *shairport-sync*) echo config-files ;; *) exit 1 ;; esac'
stub apt-get "echo \"\$@\" >> $T/apt.log; [ -z \"\$KILL\" ] || [ \"\$1\" != install ] || kill -9 \$PPID; [ \"\$1\" != install ] || exit \${APT:-0}"
stub openssl "[ -z \"\$OLDSSL\" ] || [ \"\$2\" != -help ] || exit 0; exec $(command -v openssl) \"\$@\""
stub systemctl "echo \"\$@\" >> $T/systemctl.log; [ \"\$1\" != is-active ] || [ \"\$3\" = snapclient ]"
stub curl 'for a in "$@"; do u=$a; done; case $1 in -fsSLI) echo https://x/releases/tag/v9.9.9 ;; *) cp "'"$T"'/web/${u##*/}" "$3" ;; esac'
run(){ rm -f "$T"/*.log "$T/setup.args"; LANG=C PATH=$T/bin:$PATH $SH "$T/get.sh" "$@" > "$T/out" 2>&1; }

run --name Bad --card Headphones
check "Angaben gehen an setup.sh" 'grep -qx -- "--dir $T/opt --name Bad --card Headphones" "$T/setup.args"'
check "Bluetooth dabei, dessen eigene Wiedergabe aus" 'grep -q "bluez-alsa-utils" "$T/apt.log" && grep -q "disable --now bluealsa-aplay" "$T/systemctl.log"'
check "neu installierte Dienste aus" 'grep -q "disable --now shairport-sync" "$T/systemctl.log" && grep -q "disable --now gmediarender" "$T/systemctl.log"'
check "vorhandener Dienst bleibt, mit Hinweis" '! grep -q "^disable --now snapclient" "$T/systemctl.log" && grep -q "snapclient already runs" "$T/out"'
check "unterbrochenes dpkg wird zuerst fertig eingerichtet" 'grep -n "configure -a" "$T/apt.log" | grep -q "^[12]:"'
check "fehlende Abhängigkeiten nach einem Abbruch werden nachgeholt" 'grep -q "^-f --no-remove install" "$T/apt.log" && [ ! -e "$T/var/fresh" ]'
# Stromausfall, während apt einrichtet: der nächste Lauf findet alle Pakete fertig vor
KILL=1 run --name Bad --card Headphones
ALL=1 run --name Bad --card Headphones
check "nach Stromausfall: neue Dienste im zweiten Lauf aus" 'grep -q "disable --now shairport-sync" "$T/systemctl.log" && ! grep -q "^disable --now snapclient" "$T/systemctl.log" && [ ! -e "$T/var/fresh" ]'
KILL=1 run --name Bad --card Headphones
HALF=1 run --name Bad --card Headphones
check "nach Stromausfall: halb eingerichteter eigener Dienst bleibt" 'grep -q "disable --now gmediarender" "$T/systemctl.log" && ! grep -q "^disable --now snapclient" "$T/systemctl.log"'
APT=100 run --name Bad --card Headphones
check "apt scheitert: neue Dienste trotzdem aus, kein setup.sh" '[ ! -f "$T/setup.args" ] && grep -q "disable --now gmediarender" "$T/systemctl.log"'
DPKG=armhf UNAME=aarch64 run --name Bad --card 1
check "32-Bit-System mit 64-Bit-Kernel: armv7" 'grep -q "(armv7)" "$T/out" && [ -f "$T/setup.args" ]'
DPKG=armhf UNAME=armv6l run
check "ARMv6 abgelehnt" '[ ! -f "$T/setup.args" ] && grep -q ARMv6 "$T/out"'
OLDSSL=1 run --name Bad --card Headphones
check "altes OpenSSL: eigene Meldung" '[ ! -f "$T/setup.args" ] && grep -q "Debian 12" "$T/out"'
run --name Bad --card Tippfehler
check "unbekannte Karte abgelehnt, nichts installiert" '[ ! -f "$T/setup.args" ] && [ ! -f "$T/apt.log" ] && grep -q "Headphones" "$T/out"'
run --name 'Küche & Bad'
check "Name geprüft, bevor etwas installiert wird" '[ ! -f "$T/apt.log" ]'
# Fragen: Karten mit Wiedergabe, Vorgabe die erste (Antworten kommen hier leer)
run
check "fragt nach Name und Karte" 'grep -qx -- "--dir $T/opt --name Leuchtfeuer --card vc4hdmi0" "$T/setup.args"'
sed "s|^TTY=/dev/null|TTY=/dev/tty|" "$T/get.sh" > "$T/get-tty.sh"; rm -f "$T"/*.log "$T/setup.args"
printf 'Bad\nTippfehler\n' | LANG=C PATH=$T/bin:$PATH script -qc "$SH $T/get-tty.sh" /dev/null > "$T/out" 2>&1
check "eingetippte unbekannte Karte abgelehnt" '[ ! -f "$T/setup.args" ] && [ ! -f "$T/apt.log" ] && grep -q "No sound card Tippfehler" "$T/out"'
sed -i "s|^TTY=/dev/null|TTY=$T/none/tty|" "$T/get.sh"; run
check "ohne Terminal: ohne Fragen, mit Vorgaben" 'grep -qx -- "--dir $T/opt" "$T/setup.args"'
: > "$T/opt/config"; run
check "Update fragt nichts" 'grep -qx -- "--dir $T/opt" "$T/setup.args"'
rm "$T/opt/config"
echo x >> "$T/web/leuchtfeuer-v9.9.9-generic-arm64.tar.gz"; run --name Bad --card 1
check "verändertes Paket abgelehnt" '[ ! -f "$T/setup.args" ] && [ ! -f "$T/apt.log" ] && grep -q "signature" "$T/out"'
: > "$T/web/leuchtfeuer-v9.9.9-generic-arm64.tar.gz.sig"; run --name Bad --card 1
check "leere Signatur abgelehnt" '[ ! -f "$T/setup.args" ]'
# Installation in einem anderen Ordner (setup.sh --dir)
printf 'Environment=LEUCHTFEUER_DIR=%s/anders\n' "$T" > "$T/unit"; mkdir -p "$T/anders"; : > "$T/anders/config"
sign; run
check "Installation in anderem Ordner aktualisiert" 'grep -qx -- "--dir $T/anders" "$T/setup.args"'
rm "$T/unit"

# setup.sh selbst: Name und Karte landen in config, Shell-Zeichen nicht
mkdir -p "$T/s"; sed "s|^UNIT=.*|UNIT=$T/unit2|" "$ROOT/targets/generic/setup.sh" > "$T/s/setup.sh"
cp "$ROOT/targets/generic/config.example" "$ROOT/targets/generic/leuchtfeuer.service" "$T/s/"; mkdir "$T/s/bin"; : > "$T/s/bin/leuchtfeuerd"; : > "$T/s/hook.sh"; : > "$T/s/target.sh"; echo arm64 > "$T/s/ARCH"; echo v9.9.9 > "$T/s/VERSION"
set_up(){ PATH=$T/bin:$PATH $SH "$T/s/setup.sh" --dir "$T/inst" "$@" > "$T/out" 2>&1; }
set_up --name Küche --card Headphones
check "setup.sh schreibt Name und Karte" 'grep -qx "DEVICE_NAME=\"Küche\"" "$T/inst/config" && grep -qx "ALSA_CARD=\"Headphones\"" "$T/inst/config"'
before=$(cat "$T/inst/config")
for bad in 'a"$(id)' 'a`id`' 'a\\' 'a & b'; do set_up --name "$bad" && { echo "FEHLER angenommen: $bad"; fail=1; }; done
set_up --card 'x"; id' && { echo "FEHLER Karte angenommen"; fail=1; }
check "Shell-Zeichen abgelehnt, config unverändert" '[ -n "$before" ] && [ "$before" = "$(cat "$T/inst/config")" ]'

# Passwort: ohne Angabe eines erzeugen, aber nur am Terminal zeigen; ohne Terminal bleibt die Anmeldung zu
printf '#!/bin/sh\ncat > "%s/pw"\n' "$T" > "$T/s/bin/leuchtfeuerd"; chmod +x "$T/s/bin/leuchtfeuerd"
fresh(){ rm -rf "$T/inst" "$T/pw"; "$@"; }
at_terminal(){ python3 -c 'import os, pty, sys; sys.exit(os.waitstatus_to_exitcode(pty.spawn(sys.argv[1:])))' env PATH="$T/bin:$PATH" $SH "$T/s/setup.sh" --dir "$T/inst" > "$T/out" 2>&1 < /dev/null; }
fresh set_up
check "ohne Terminal: kein Passwort gesetzt, Hinweis" '[ ! -s "$T/pw" ] && grep -q -- "--password" "$T/out"'
fresh at_terminal
check "am Terminal: erzeugtes Passwort gesetzt und gezeigt" '[ "$(tr -d "\n" < "$T/pw" | wc -c)" = 16 ] && grep -q "Passwort der Weboberfläche: $(cat "$T/pw")" "$T/out"'
fresh set_up; at_terminal
check "erst ohne, dann am Terminal: Passwort nachgeholt" 'grep -q "Passwort der Weboberfläche: $(cat "$T/pw")" "$T/out"'
echo 'WEB_PASSWORD_HASH="pbkdf2-sha256:1:aa:bb"' >> "$T/inst/config"; rm "$T/pw"; at_terminal
check "vorhandenes Passwort bleibt" '[ ! -e "$T/pw" ] && ! grep -q "Passwort" "$T/out"'
: > "$T/systemctl.log"; set_up --password abc && { echo "FEHLER zu kurzes Passwort angenommen"; fail=1; }
check "zu kurzes Passwort: der Dienst läuft weiter" '! grep -q "stop" "$T/systemctl.log"'
# Lehnt leuchtfeuerd das Passwort ab (Umlaute: die Shell zählt Bytes, leuchtfeuerd Zeichen), läuft der Dienst wieder
echo 'exit 1' >> "$T/s/bin/leuchtfeuerd"; stub systemctl "echo \"\$@\" >> $T/systemctl.log"; : > "$T/systemctl.log"
set_up --password äöüäö && { echo "FEHLER abgelehntes Passwort angenommen"; fail=1; }
check "abgelehntes Passwort: der Dienst startet wieder" 'sed -n "/^stop/,\$p" "$T/systemctl.log" | grep -q "^start leuchtfeuer.service"'
printf '#!/bin/sh\ncat > "%s/pw"\n' "$T" > "$T/s/bin/leuchtfeuerd"
fresh set_up --password geheim123
check "angegebenes Passwort gesetzt, nicht gezeigt" 'grep -qx geheim123 "$T/pw" && ! grep -q "geheim123\|Kein Passwort" "$T/out"'
exit $fail
