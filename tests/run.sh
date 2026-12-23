#!/bin/sh
# Alle Prüfungen, die ohne Lautsprecher laufen (auch in der CI): Strukturgrenzen, Go (vet, gofmt, Tests mit Race-Detector),
# Klang-Plugin, Hook, Update-Skript, Shell-Syntax (shellcheck, falls vorhanden) und die Weboberfläche (node --check).
#   tests/run.sh
set -u
ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"
fail=0
step(){ printf '\n== %s\n' "$1"; shift; "$@" || { echo "FEHLER: $*"; fail=1; }; }
step "Strukturgrenzen" pipx run tools/structure-check.py
for m in wamp lfbus leuchtfeuerd btagent castrecv relsign; do
  [ -d src/$m ] || continue
  step "go vet $m" sh -c "cd src/$m && go vet ./..."
  step "gofmt $m" sh -c "cd src/$m && test -z \"\$(gofmt -l .)\" || { gofmt -l .; exit 1; }"
  step "go test $m" sh -c "cd src/$m && go test -race -count=1 ./..."
done
step "go vet leuchtfeuerd (Demo)" sh -c "cd src/leuchtfeuerd && go vet -tags demo ./..."
step "Klang-Plugin" sh -c "cc -O2 -Wall -Wextra -Werror -o /tmp/leuchtfeuer-eq-test tests/eq_test.c device/src/leuchtfeuer-eq.c -lm && /tmp/leuchtfeuer-eq-test"
step "Visualizer-Plugin übersetzt" sh -c "cc -shared -fPIC -O2 -Wall -Wextra -Werror -o /tmp/leuchtfeuer-tap.so device/src/leuchtfeuer-viz-tap.c"
step "Gruppen-Plugin" sh tests/pipe_test.sh
step "Hook" sh tests/hook_test.sh
step "apply-update.sh" sh tests/apply_update_test.sh
step "Umzug älterer Installationen" sh tests/migrate_test.sh
step "Module (setup.sh --module)" sh tests/module_test.sh
step "Installationsskript (generic)" bash tests/get_test.sh
step "Pi-Abbild: Einrichtung" python3 tests/pi_setup_test.py
step "Sendspin-Empfänger (Ton, Bus, Bau)" sh tests/sendspin_test.sh
step "AirPlay-Dienst (mDNS-Verfahren)" sh tests/shairport_test.sh
step "Paketdateien für Updates erlaubt" sh tests/update_paths_test.sh
step "install.sh: Prüfschlüssel" bash tests/install_key_test.sh
step "flash.sh: geschrieben wird nur mit Sicherung" bash tests/flash_test.sh
step "Abbild nur mit Abweichendem" python3 tests/flash_image_test.py
step "Konsole des Bootloaders: gestörte Befehle" bash tests/uboot_console_test.sh
step "flash.sh gegen nachgebildeten NAND: Stromausfall" bash tests/flash_e2e.sh cut
step "flash.sh gegen nachgebildeten NAND: zu viel gelöscht" bash tests/flash_e2e.sh stray
step "Build: Quellen vom Host laden und prüfen" bash tests/build_fetch_test.sh
step "ELF: schwache Versionsanforderung" sh tests/elf_weak_test.sh
if command -v curl >/dev/null && command -v cc >/dev/null; then
  step "Zielgerät generic (Ende zu Ende)" sh tests/generic_e2e.sh
fi
step "Shell-Syntax" sh -c 'for f in device/leuchtfeuer/*.sh device/leuchtfeuer/services/*.sh targets/*/*.sh targets/*/services/*.sh targets/*/modules/*/services/*.sh targets/*/modules/*/bin/*; do sh -n "$f" || exit 1; done; for f in *.sh scripts/*.sh tools/*.sh tools/experiments/*.sh tests/*.sh; do bash -n "$f" || exit 1; done'
if command -v shellcheck >/dev/null; then
  step "shellcheck (Gerät, POSIX sh)" shellcheck -s sh -S warning -e SC3043 device/leuchtfeuer/*.sh device/leuchtfeuer/services/*.sh targets/*/target.sh targets/*/boot.sh targets/*/setup.sh docs/get.sh targets/*/services/*.sh targets/*/modules/*/services/*.sh targets/*/modules/*/bin/*
fi
step "Weboberfläche (Syntax)" sh -c "node --check src/leuchtfeuerd/web/app.js && node --check src/leuchtfeuerd/web/core.js && node --check src/leuchtfeuerd/web/player.js && node --check src/leuchtfeuerd/web/grid.js && node --check src/leuchtfeuerd/web/lists.js && node --check src/leuchtfeuerd/web/alarmtext.js && node --check src/leuchtfeuerd/web/redraw.js && for f in src/leuchtfeuerd/web/pages/*.js; do node --check \$f || exit 1; done && node --check src/leuchtfeuerd/web/roomeq.js && node --check src/leuchtfeuerd/web/dnsfields.js && node --check src/leuchtfeuerd/web/login.js && node --check scripts/qactl.js && node --check src/leuchtfeuerd/web/lang.js"
step "Raum einmessen (Auswertung)" node tests/roomeq_test.js
step "DNS-Felder der Oberfläche" node tests/dnsfields_test.js
step "Kacheln der Oberfläche" node tests/grid_test.js
step "Sprache der Meldungen" node tests/errmsg_test.js
step "QA-Sitzung" bash tests/qa_test.sh
step "Sprache der Oberfläche" node tests/lang_test.js
step "Datum des einmaligen Weckers" node tests/alarms_test.js
step "Beschriftung der Töne" node tests/tones_test.js
step "Neuzeichnen ohne Fokusverlust" node tests/redraw_test.js
step "Weckzeiten in Worten" node tests/alarmtext_test.js
step "Löschen, Rückgängig, Verschieben" node tests/lists_test.js
step "Reihenfolge der Wecker beim Speichern" node tests/alarmorder_test.js
if python3 -c "import numpy" 2>/dev/null; then step "Versuche: Auswertung des Versatzes" python3 tools/experiments/measure.py selftest; else echo "-- Versuche: übersprungen, numpy fehlt"; fi
step "Beschriftungen und Hinweise der Seiten" node tests/webpages_test.js
step "Home-Assistant-Integration" sh tests/homeassistant/run.sh
# HACS liest die Version aus manifest.json: sie muss die neueste Version in CHANGELOG.md sein.
step "manifest.json-Version = CHANGELOG" sh -c 'm=$(sed -n "s/.*\"version\": *\"\([^\"]*\)\".*/\1/p" custom_components/leuchtfeuer/manifest.json); c=$(sed -n "s/^## \[\([0-9][0-9.]*\)\].*/\1/p" CHANGELOG.md | head -n1); [ -n "$m" ] && [ "$m" = "$c" ] || { echo "manifest.json $m, CHANGELOG.md $c"; exit 1; }'
echo
[ $fail = 0 ] && echo "Alles in Ordnung." || echo "Es gibt Fehler."
exit $fail
