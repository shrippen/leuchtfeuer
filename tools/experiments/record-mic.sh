#!/usr/bin/env bash
# Nimmt mit den Mikrofonen des Lautsprechers auf, für den Versuch Aktivierungswort (planung/VERSUCHE.md).
#   tools/experiments/record-mic.sh <adresse> <datei.wav> [sekunden]
# Am Lautsprecher entsteht keine Datei; der Ton kommt über SSH hierher.
set -euo pipefail
readonly RATE=16000 # Hz, was microWakeWord erwartet

[ $# -ge 2 ] || { sed -n '3p' "$0" | cut -c3- >&2; exit 2; }
host=$1 out=$2 secs=${3:-120}
[[ $secs =~ ^[0-9]+$ ]] || { echo "Sekunden: $secs?" >&2; exit 2; }

trap 'rm -f "$out.part"' EXIT
dir=$(ssh "root@$host" 'for d in /data/leuchtfeuer /opt/leuchtfeuer; do [ -f $d/asound-music.conf ] && { echo $d; break; }; done')
[ -n "$dir" ] || { echo "Auf $host ist kein Leuchtfeuer." >&2; exit 1; }
echo "Aufnahme $secs s …" >&2
ssh "root@$host" "ALSA_CONFIG=$dir/asound-music.conf arecord -q -D leuchtfeuer_mic -t raw -f S16_LE -r $RATE -c 1 -d $secs" |
  python3 -c 'import sys, wave
w = wave.open(sys.argv[1], "wb"); w.setnchannels(1); w.setsampwidth(2); w.setframerate(int(sys.argv[2])); w.writeframes(sys.stdin.buffer.read()); w.close()' "$out.part" "$RATE"
mv "$out.part" "$out" # erst jetzt: Eine frühere Aufnahme bleibt, wenn diese scheitert
echo "$out" >&2
