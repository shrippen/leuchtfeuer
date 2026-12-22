#!/usr/bin/env bash
# Holt die Original-Assets (nicht im Git). Idempotent.
set -e
mkdir -p "$(dirname "$0")/../firmware"   # nicht im Git
cd "$(dirname "$0")/../firmware"
# dl <Release> <Datei>: erst vollständig geladen bekommt sie ihren Namen
dl(){
  if [ -f "$2" ]; then echo "vorhanden: $2"; return; fi
  curl -fL --retry 3 -o "$2.part" "https://github.com/coggy9/HKHacking/releases/download/$1/$2"
  mv "$2.part" "$2"
}
dl HarmanFlash Harman.Kardon.INVOKE.Flashing.zip
dl StockRoot   83_IMAGE
dl FinalOTA    Harman.Kardon.INVOKE.Driver.OTA2.zip
# Flash-Werkzeug auspacken (usb_boot, U-Boot-Images) – daraus arbeiten tools/usb-ramboot.sh und tools/usb-flash.sh
[ -d extracted/flashing/marvell_flash_tool ] || { mkdir -p extracted/flashing && unzip -q -o Harman.Kardon.INVOKE.Flashing.zip -d extracted/flashing; }
echo "Fertig. Prüfsumme StockRoot: $(sha256sum 83_IMAGE | cut -d' ' -f1)  (erwartet f59d0a56f5d3d4cc90b146e2433ec32da36239e6c4373813d57fe92e19326cc7)"
