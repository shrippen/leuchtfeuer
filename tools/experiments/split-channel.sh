#!/usr/bin/env bash
# Lässt einen Lautsprecher in der Gruppe nur den linken oder rechten Kanal spielen, für den Versuch Stereopaar
# (planung/VERSUCHE.md).
#   tools/experiments/split-channel.sh <adresse> left|right|undo
#
# Über output.conf, die letzte Datei der Tonkette, wird eine ergänzte Kopie im Arbeitsspeicher gelegt (bind mount). Auf dem
# Speicher des Geräts ändert sich nichts, und Updates enthalten diese Datei nicht. "undo" oder ein Neustart stellt alles
# wieder her. Während des Versuchs lassen sich Ausgabe und Gruppe nicht ändern. Endet die Gruppe vor dem "undo"
# oder kam ein Update, danach den Lautsprecher neu starten.
set -euo pipefail

usage() { sed -n '4p' "$0" | cut -c3- >&2; exit 2; }
[ $# -eq 2 ] || usage
case $2 in left) from=0 ;; right) from=1 ;; undo) from= ;; *) usage ;; esac

ssh "root@$1" sh -s -- "$from" <<'REMOTE'
set -e
copy=/dev/shm/leuchtfeuer-stereo.conf
for dir in /data/leuchtfeuer /opt/leuchtfeuer; do [ -f "$dir/asound-music.conf" ] && break; done
conf=$dir/output.conf
grep -q '^pcm.leuchtfeuer_group {' "$dir/asound-music.conf" && [ -f "$conf" ] || { echo "Kein Leuchtfeuer mit Gruppen gefunden, nichts geändert." >&2; exit 1; }
grep -q " $conf " /proc/mounts && umount "$conf"
rm -f "$copy"

if [ -n "$1" ]; then
  # der gewählte Kanal geht auf beide Ausgänge, der andere fällt weg
  { cat "$conf"; cat <<EOF

pcm.!leuchtfeuer_group {
    type plug
    slave { pcm "leuchtfeuer_group_vol" rate 48000 channels 2 }
    ttable.$1.0 1
    ttable.$1.1 1
}
EOF
  } > "$copy"
  mount --bind "$copy" "$conf"
fi

# leuchtfeuerd startet den Empfänger der Gruppe gleich wieder
killall snapclient 2>/dev/null || echo "Hinweis: Der Lautsprecher ist in keiner Gruppe." >&2
REMOTE
echo "$1: ${2/undo/wieder beide Kanäle}"
