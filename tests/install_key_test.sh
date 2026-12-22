#!/bin/bash
# Der Prüfschlüssel (docs/release-key.pub) kommt mit install.sh nur bei einer Erstinstallation in die config; ein Update
# setzt ihn nie, behält aber einen vorhandenen. Probelauf mit Attrappen für ssh, adb und ping; die rm-Attrappe lässt den
# Zwischenstand von install.sh zum Nachsehen stehen.
#   bash tests/install_key_test.sh
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
mkdir -p "$T/repo/docs" "$T/bin"
cp -r "$ROOT/scripts" "$ROOT/device" "$ROOT/targets" "$ROOT/install.sh" "$T/repo/"
cp "$ROOT/docs/release-key.pub" "$T/repo/docs/"
KEY=$(grep -v '^#' "$ROOT/docs/release-key.pub" | head -n 1)
# Programme als Attrappen, damit install.sh das Paket wirklich zusammenstellt
for f in dropbear/dropbearmulti librespot/librespot gmrender/gmediarender sendspin/sendspin-player castrecv/castrecv \
  btagent/btagent leuchtfeuerd/leuchtfeuerd shairport/shairport-sync snapclient/snapclient snapclient/snapserver viztap/leuchtfeuer-pipe.so shim/avahi-user-shim.so \
  bluez/bluetoothd bluez/bluealsa bluez/bluealsa-aplay bluez/hciconfig bluez/hcitool bluez/lib/libsbc.so.1 \
  bluez/libasound_module_pcm_bluealsa.so viztap/leuchtfeuer-viz-tap.so viztap/leuchtfeuer-eq.so; do
  mkdir -p "$(dirname "$T/repo/build/$f")"; echo x > "$T/repo/build/$f"
done
echo "ssh-ed25519 AAAA test" > "$T/id.pub"
# ssh: ohne SPEAKER keine Anmeldung (Erstinstallation), sonst liefert es die config des Lautsprechers
cat > "$T/bin/ssh" <<'STUB'
#!/bin/sh
[ -n "${SPEAKER:-}" ] || exit 1
for a in "$@"; do case $a in "cat /data/leuchtfeuer/config") cat "$SPEAKER" ;; esac; done
STUB
for c in adb ping rm; do printf '#!/bin/sh\nexit 0\n' > "$T/bin/$c"; done
chmod +x "$T"/bin/*

fail=0
# staged <Name> <weitere Argumente ...>: config, die install.sh übertragen würde
staged(){
  local out=$T/$1; shift; mkdir -p "$out"
  (cd "$T/repo" && TMPDIR=$out PATH=$T/bin:$PATH bash install.sh --dry-run --non-interactive --ip 192.0.2.1 \
    --key "$T/id.pub" --no-tidal "$@" > "$out/log" 2>&1 < /dev/null) || { cat "$out/log" >&2; return 1; }
  cat "$out"/*/data/config
}
want(){ # <Beschreibung> <erwartete Zeile oder "keine"> <config>
  local got; got=$(printf '%s\n' "$3" | grep '^UPDATE_PUBKEY=' || echo keine)
  [ "$got" = "$2" ] || { echo "FEHLER $1: $got statt $2"; fail=1; }
}

c=$(staged first); want "Erstinstallation" "UPDATE_PUBKEY=\"$KEY\"" "$c"
printf 'DEVICE_NAME="A"\n' > "$T/new.conf"
printf 'DEVICE_NAME="A"\n' > "$T/speaker-without"
printf 'DEVICE_NAME="A"\nUPDATE_PUBKEY="eigener"\n' > "$T/speaker-with"
c=$(SPEAKER=$T/speaker-without staged update-without --config "$T/new.conf"); want "Update ohne Schlüssel" keine "$c"
c=$(SPEAKER=$T/speaker-with staged update-with --config "$T/new.conf"); want "Update mit eigenem Schlüssel" 'UPDATE_PUBKEY="eigener"' "$c"
# Die Vorlage enthält die Zeile leer: auch dann bleibt der vorhandene Schlüssel
c=$(SPEAKER=$T/speaker-with staged update-template --config "$T/repo/device/leuchtfeuer/config.example"); want "Update mit der Vorlage" 'UPDATE_PUBKEY="eigener"' "$c"
grep -qx 'UPDATE_PUBKEY=""' "$T/repo/device/leuchtfeuer/config.example" || { echo "FEHLER: Vorlage verändert"; fail=1; }
# andere Schreibweisen in der neuen Datei gelten; endet sie ohne Zeilenumbruch, bleibt der übernommene Wert ganz
printf "DEVICE_NAME=\"A\"\nUPDATE_PUBKEY='neu'\n" > "$T/quotes.conf"
c=$(SPEAKER=$T/speaker-with staged update-quotes --config "$T/quotes.conf"); want "Schlüssel in einfachen Anführungszeichen" "UPDATE_PUBKEY='neu'" "$c"
printf 'DEVICE_NAME="A"\nexport UPDATE_PUBKEY=""\n' > "$T/export.conf"
c=$(SPEAKER=$T/speaker-with staged update-export --config "$T/export.conf"); want "leere Zeile mit export" 'UPDATE_PUBKEY="eigener"' "$c"
printf "DEVICE_NAME=\"A\"\nUPDATE_PUBKEY='eigener'\n" > "$T/speaker-single"
c=$(SPEAKER=$T/speaker-single staged update-single --config "$T/new.conf"); want "Schlüssel des Lautsprechers in einfachen Anführungszeichen" 'UPDATE_PUBKEY="eigener"' "$c"
printf 'DEVICE_NAME="A"\nUPDATE_PUBKEY=""   # leer\n' > "$T/comment.conf"
c=$(SPEAKER=$T/speaker-with staged update-comment --config "$T/comment.conf"); want "leere Zeile mit Kommentar" 'UPDATE_PUBKEY="eigener"' "$c"
printf 'DEVICE_NAME="A"' > "$T/nonl.conf"
c=$(SPEAKER=$T/speaker-with staged update-nonl --config "$T/nonl.conf"); want "Datei ohne Zeilenumbruch am Ende" 'UPDATE_PUBKEY="eigener"' "$c"
[ $fail = 0 ] && echo "install.sh: Prüfschlüssel in Ordnung"
exit $fail
