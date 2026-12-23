#!/bin/sh
# title: Sendspin
# group: sendspin
# process: sendspin-player
# ports: tcp 8928
# requires: sendspin-player
# default: on
# uses: DEVICE_NAME SENDSPIN_SERVER
# Sendspin-Empfänger für Music Assistant (src/sendspin, verschlüsselt). leuchtfeuerd lädt den Server per mDNS ein, er
# verbindet sich mit Port 8928. Findet er den Lautsprecher nicht (mDNS kommt nicht durch jeden Router), verbindet sich
# der Lautsprecher mit SENDSPIN_SERVER="host:8927" in $LEUCHTFEUER_DIR/config selbst. Ausgabe über "leuchtfeuer_sendspin"
# (Quellen-Regler); die Lautstärke führt leuchtfeuerd (lokaler Bus). Schlüssel und Kopplungen: sendspin/state.json.
D=${LEUCHTFEUER_DIR:-/data/leuchtfeuer}; PATH=$D/bin:$PATH
. $D/config 2>/dev/null
NAME=${DEVICE_NAME:-${LEUCHTFEUER_NAME:-Leuchtfeuer}}
export ALSA_CONFIG=$D/asound-music.conf
mkdir -p "$D/sendspin" && chmod 700 "$D/sendspin"
exec sendspin-player --name "$NAME" --device leuchtfeuer_sendspin --server "$SENDSPIN_SERVER" \
  --state "$D/sendspin/state.json" --version-info "$(cat "$D/VERSION" 2>/dev/null)"
