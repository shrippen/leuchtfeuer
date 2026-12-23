#!/bin/sh
# title: AirPlay
# group: airplay
# process: shairport-sync
# ports: tcp 5000, udp 6001:6011
# requires: shairport-sync
# default: on
# uses: DEVICE_NAME
# AirPlay-Empfänger (shairport-sync 5.6.3, AirPlay 1; mit dem Modul airplay2 AirPlay 2): iPhone, iPad und Mac spielen auf
# Leuchtfeuer. Ausgabe über ALSA
# "leuchtfeuer_airplay" (Quellen-Regler, dann wie alle Musikdienste), mDNS über das eingebaute tinysvcmdns,
# bei Paketen des Systems über Avahi.
# Abschalten: Weboberfläche (Einstellungen > Dienste) oder SERVICE_AIRPLAY="off" (alt: AIRPLAY="off"); dann startet der
# Hook den Dienst nicht und schließt seine Ports.
# Lautstärke: shairport dämpft nicht selbst (ignore_volume_control); den Regler des iPhones meldet es an leuchtfeuerd, das
# die Gerätelautstärke setzt (wie Drehrad und Bluetooth). Wiedergabe-Beginn/-Ende und Titel (Metadaten-Pipe) gehen
# ebenfalls an leuchtfeuerd ("Läuft gerade", Quellen-Regel).
D=${LEUCHTFEUER_DIR:-/data/leuchtfeuer}; PATH=$D/bin:$PATH
. $D/config 2>/dev/null
NAME=$(printf '%s' "${DEVICE_NAME:-${LEUCHTFEUER_NAME:-Leuchtfeuer}}" | tr -d '"\\')
EV=$D/bin/leuchtfeuerd
export ALSA_CONFIG=$D/asound-music.conf
case $(shairport-sync -V 2>/dev/null) in *tinysvcmdns*) MDNS=tinysvcmdns ;; *) MDNS=avahi ;; esac
cat > ${LEUCHTFEUER_RUN:-/run}/shairport-sync.conf <<CFG
general = {
  name = "$NAME";
  mdns_backend = "$MDNS";
  ignore_volume_control = "yes";
  run_this_when_volume_is_set = "$EV -source-event airplay volume";
};
sessioncontrol = {
  run_this_before_play_begins = "$EV -source-event airplay playing";
  run_this_after_play_ends = "$EV -source-event airplay idle";
  wait_for_completion = "no";
};
metadata = {
  enabled = "yes";
  include_cover_art = "yes";
  cover_art_cache_directory = "/dev/null/coverart";
  pipe_name = "${LEUCHTFEUER_RUN:-/run}/shairport-sync-metadata";
};
alsa = { output_device = "leuchtfeuer_airplay"; };
CFG
exec shairport-sync -c ${LEUCHTFEUER_RUN:-/run}/shairport-sync.conf
