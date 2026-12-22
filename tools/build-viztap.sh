#!/usr/bin/env bash
# Baut die Plugins der Tonkette (asound-music.conf) gegen glibc 2.23 armhf (Xenial-Cross):
#   leuchtfeuer-viz-tap.so  Tonabgriff für den Leuchtring-Visualizer (device/src/leuchtfeuer-viz-tap.c)
#   leuchtfeuer-eq.so       Klang: Bass, Höhen, Raumkorrektur, Loudness, Nachtmodus (device/src/leuchtfeuer-eq.c)
# Beide sind Pflicht: asound-music.conf bindet sie ein, ohne sie gibt es keinen Ton. Dazu ein ALSA-Plugin:
#   leuchtfeuer-pipe.so     Ausgabe in eine Pipe, für die Leitung einer Gruppe (device/src/leuchtfeuer-pipe.c)
#   tools/build-viztap.sh   -> build/viztap/*.so
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd)
. "$here/tools/docker-run.sh"
mkdir -p "$here/build/viztap"
docker image inspect invoke-xenial-armhf >/dev/null 2>&1 || \
  docker build -q -t invoke-xenial-armhf -f "$here/tools/docker/xenial-armhf.Dockerfile" "$here/tools/docker"
drun -v "$here/device/src:/src:ro" -v "$here/build/viztap:/out" invoke-xenial-armhf bash -euc '
  arm-linux-gnueabihf-gcc -shared -fPIC -O2 -Wall -Wextra -o /out/leuchtfeuer-viz-tap.so /src/leuchtfeuer-viz-tap.c
  arm-linux-gnueabihf-gcc -shared -fPIC -O2 -mfpu=neon -Wall -Wextra -o /out/leuchtfeuer-eq.so /src/leuchtfeuer-eq.c -lm
  sh /src/build-pipe.sh arm-linux-gnueabihf-gcc /out/leuchtfeuer-pipe.so
'
file "$here"/build/viztap/*.so
