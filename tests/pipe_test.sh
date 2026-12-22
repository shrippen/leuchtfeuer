#!/bin/sh
# Plugin der Gruppen (device/src/leuchtfeuer-pipe.c): übersetzt ohne ALSA-Header; ist alsa-lib da, spielt es wirklich: im
# Takt der Uhr, alles kommt in der Pipe an, und ohne oder mit verschwundenem Leser wartet und stirbt nichts.
#   sh tests/pipe_test.sh
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
sh "$ROOT/device/src/build-pipe.sh" cc "$T/pipe.so"
if ! [ -f /usr/share/alsa/alsa.conf ] || ! python3 -c "import ctypes; ctypes.CDLL('libasound.so.2')" 2>/dev/null; then
  echo "alsa-lib fehlt: nur übersetzt"; exit 0
fi
mkfifo "$T/fifo"
cat > "$T/asound.conf" <<EOF_CONF
pcm_type.leuchtfeuer_pipe { lib "$T/pipe.so" }
pcm.t { type leuchtfeuer_pipe path "$T/fifo" }
EOF_CONF
ALSA_CONFIG_PATH=/usr/share/alsa/alsa.conf:$T/asound.conf python3 - "$T/fifo" <<'EOF_PY'
import array, ctypes, os, sys, threading, time

RATE, FRAMES = 48000, 24000  # eine halbe Sekunde
alsa = ctypes.CDLL("libasound.so.2", use_errno=True)
alsa.snd_pcm_writei.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.c_ulong]
alsa.snd_pcm_writei.restype = ctypes.c_long
ramp = array.array("h", (v for i in range(FRAMES) for v in (i % 30000 + 1, -(i % 30000) - 1))).tobytes()


def check(name, ok):
    print("ok   " if ok else "FEHLER", name)
    if not ok:
        sys.exit(1)


def play():
    pcm = ctypes.c_void_p()
    assert alsa.snd_pcm_open(ctypes.byref(pcm), b"t", 0, 0) == 0
    assert alsa.snd_pcm_set_params(pcm, 2, 3, 2, RATE, 0, 100000) == 0
    start = time.monotonic()
    for i in range(0, len(ramp), 4096):
        part = ramp[i : i + 4096]
        assert alsa.snd_pcm_writei(pcm, part, len(part) // 4) == len(part) // 4
    alsa.snd_pcm_drain(pcm)
    alsa.snd_pcm_close(pcm)
    return time.monotonic() - start


check("ohne Leser: spielt im Takt, wartet nicht", 0.45 < play() < 0.8)

fd = os.open(sys.argv[1], os.O_RDONLY | os.O_NONBLOCK)
got, stop = bytearray(), threading.Event()


def read():
    while not stop.is_set():
        try:
            got.extend(os.read(fd, 65536))
        except BlockingIOError:
            pass
        time.sleep(0.005)


t = threading.Thread(target=read)
t.start()
took = play()
time.sleep(0.05)
stop.set()
t.join()
check("mit Leser: im Takt", 0.45 < took < 0.8)
check("alles kommt unverändert an", bytes(got) == ramp)

threading.Timer(0.2, os.close, [fd]).start()
check("Leser verschwindet: Programm läuft weiter", 0.45 < play() < 0.8)
EOF_PY
