#!/usr/bin/env bash
# Lässt einen Lautsprecher in der Gruppe nur den linken oder rechten Kanal spielen, für den Versuch Stereopaar
# (planung/VERSUCHE.md).
#   tools/experiments/split-channel.sh <adresse> left|right|undo
#
# Über die Tonkette wird eine geänderte Kopie im Arbeitsspeicher gelegt (bind mount). Auf dem Speicher des Geräts ändert sich
# nichts: "undo" oder ein Neustart stellt alles wieder her.
set -euo pipefail

usage() { sed -n '4p' "$0" | cut -c3- >&2; exit 2; }
[ $# -eq 2 ] || usage
case $2 in left) from=0 ;; right) from=1 ;; undo) from= ;; *) usage ;; esac

ssh "root@$1" sh -s -- "$from" <<'REMOTE'
set -e
conf=/data/leuchtfeuer/asound-music.conf copy=/dev/shm/leuchtfeuer-stereo.conf
grep -q " $conf " /proc/mounts && umount "$conf"
rm -f "$copy"

if [ -n "$1" ]; then
  # der gewählte Kanal geht auf beide Ausgänge, der andere fällt weg
  sed "/^pcm.leuchtfeuer_group {/,/^}/ s/^    type plug/&\n    ttable.$1.0 1\n    ttable.$1.1 1/" "$conf" > "$copy"
  grep -q "ttable.$1.0" "$copy" || { echo "Tonkette sieht anders aus als erwartet, nichts geändert." >&2; rm -f "$copy"; exit 1; }
  mount --bind "$copy" "$conf"
fi

# leuchtfeuerd startet den Empfänger der Gruppe gleich wieder
killall snapclient 2>/dev/null || echo "Hinweis: Der Lautsprecher ist in keiner Gruppe." >&2
REMOTE
echo "$1: ${2/undo/wieder beide Kanäle}"
