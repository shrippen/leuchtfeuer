#!/usr/bin/env python3
"""Messton und Auswertung für die Versuche in planung/VERSUCHE.md.

    measure.py tone <aus.wav> [minuten]        Messton für das Stereopaar
    measure.py stereo <aufnahme.wav>           Versatz zwischen links und rechts je Sekunde
    measure.py wake <aufnahme.wav> <gesagt>    wie oft „Okay Nabu“ erkannt wurde
    measure.py selftest                        prüft die Auswertung des Versatzes an errechnetem Ton

Braucht numpy, "wake" auch pymicro-wakeword.
"""

import sys
import wave

import numpy as np

RATE = 48000
SWEEP_SECS = 0.25
SWEEP_HZ = (1500, 7000)
SEARCH_SECS = 0.1  # größter Versatz, der noch gesucht wird
LEVEL = 0.4
GOOD_MS, POOR_MS = 1.0, 5.0  # darunter ein Stereobild, darüber ein hörbares Echo
WAKE_CHUNK = 320  # Bytes, 10 ms bei 16 kHz
WAKE_PAUSE_SECS = 2  # Treffer dichter beieinander sind dasselbe Wort


def sweeps():
    """Links steigt der Ton, rechts fällt er: gleichzeitig gespielt und doch zu unterscheiden."""
    t = np.arange(int(RATE * SWEEP_SECS)) / RATE
    low, high = SWEEP_HZ
    up = np.sin(2 * np.pi * (low * t + (high - low) * t**2 / (2 * SWEEP_SECS)))
    window = np.hanning(len(t))
    return up * window, up[::-1] * window


def read(path):
    """Liest eine WAV-Datei (16 bit), mehrere Kanäle gemittelt."""
    with wave.open(path, "rb") as w:
        if w.getsampwidth() != 2:
            sys.exit(f"{path}: 16 bit erwartet")
        data = np.frombuffer(w.readframes(w.getnframes()), "<i2").astype(float)
        return data.reshape(-1, w.getnchannels()).mean(axis=1), w.getframerate()


def tone(path, minutes):
    left, right = sweeps()
    second = np.zeros((RATE, 2))
    second[: len(left), 0], second[: len(right), 1] = left, right
    frames = (second * LEVEL * 32767).astype("<i2").tobytes()

    with wave.open(path, "wb") as w:
        w.setnchannels(2)
        w.setsampwidth(2)
        w.setframerate(RATE)
        for _ in range(int(minutes * 60)):
            w.writeframes(frames)


def envelope(sound, sweep):
    """Stärke des Tons sweep an jeder Stelle (angepasstes Filter, Hüllkurve)."""
    n = len(sound) + len(sweep)
    spectrum = np.fft.fft(sound, n) * np.conj(np.fft.fft(sweep, n))
    spectrum[n // 2 :] = 0
    return np.abs(np.fft.ifft(spectrum))[: len(sound)]


def peak(env, start, stop):
    """Lage des Höchstwerts, genauer als ein Abtastwert (Parabel durch drei Punkte)."""
    i = start + int(np.argmax(env[start:stop]))
    if not 0 < i < len(env) - 1:
        return float(i)
    a, b, c = env[i - 1 : i + 2]
    bend = a - 2 * b + c
    return i + (0.5 * (a - c) / bend if bend else 0.0)


def start(env, span):
    """Lage des ersten Tons, auch wenn die Aufnahme lange vor ihm beginnt."""
    first = int(np.argmax(env > np.max(env) / 2))
    return first + int(np.argmax(env[first : first + span]))


def offsets(sound):
    """Je Sekunde der Versatz rechts gegen links in Millisekunden; schwache Sekunden fallen weg."""
    left, right = (envelope(sound, s) for s in sweeps())
    span = int(SEARCH_SECS * RATE)
    found = []
    at = start(left, span)
    while at + int(SWEEP_SECS * RATE) + span < len(sound):
        lo, hi = max(at - span, 0), at + span
        l, r = peak(left, lo, hi), peak(right, lo, hi)
        clear = left[int(l)] > 8 * np.median(left[lo:hi]) and right[int(r)] > 8 * np.median(right[lo:hi])
        found.append((at / RATE, (r - l) / RATE * 1000 if clear else None))
        at = int(l if clear else at) + RATE
    return found


def stereo(path):
    sound, rate = read(path)
    if rate != RATE:
        sys.exit(f"{path}: {RATE} Hz erwartet, nicht {rate}")
    report(offsets(sound))


def report(found):
    values = np.array([v for _, v in found if v is not None])
    print(f"Sekunden: {len(found)}, davon auswertbar: {len(values)}")
    if len(values) < 10:
        sys.exit("Zu wenig: lauter spielen oder das Mikrofon in die Mitte stellen.")
    middle = np.median(values)
    spread = np.percentile(np.abs(values - middle), 95)
    step = max(1, len(found) // 20)
    for start in range(0, len(found), step):
        part = [v for _, v in found[start : start + step] if v is not None]
        if part:
            print(f"{found[start][0]:6.0f} s  {np.median(part):+7.2f} ms")
    print(f"Mitte {middle:+.2f} ms (enthält den Weg zum Mikrofon: 34 cm sind 1 ms)")
    print(f"Schwankung (95 % der Zeit) {spread:.2f} ms")
    verdict = "reicht für ein Stereopaar" if spread < GOOD_MS else "reicht nicht" if spread > POOR_MS else "Grenzfall, anhören"
    print(verdict)


def wake(path, said):
    from pymicro_wakeword import MicroWakeWord, MicroWakeWordFeatures, Model

    sound, rate = read(path)
    if rate != 16000:
        sys.exit(f"{path}: 16000 Hz erwartet, nicht {rate}")
    data = sound.astype("<i2").tobytes()
    word, features = MicroWakeWord.from_builtin(Model.OKAY_NABU), MicroWakeWordFeatures()
    hits = []
    for i in range(0, len(data) - WAKE_CHUNK + 1, WAKE_CHUNK):
        now = i / 2 / rate
        for f in features.process_streaming(data[i : i + WAKE_CHUNK]):
            if word.process_streaming(f) and (not hits or now - hits[-1] > WAKE_PAUSE_SECS):
                hits.append(now)
    level = 20 * np.log10(max(np.sqrt(np.mean(sound**2)), 1) / 32768)
    print(f"{path}: {len(sound) / rate:.0f} s, Pegel {level:.0f} dBFS, gesagt {said}, erkannt {len(hits)}")
    print("bei Sekunde: " + ", ".join(f"{h:.0f}" for h in hits))


def selftest():
    """Zwei Lautsprecher mit bekanntem, wanderndem Versatz, Nachhall und Rauschen."""
    rng = np.random.default_rng(1)
    left, right = sweeps()
    seconds, lead = 60, 7  # Sekunden Ton und Stille davor
    sound = rng.normal(0, 0.05, (lead + seconds + 1) * RATE)
    echo = np.zeros(4800)
    echo[0], echo[700], echo[2100] = 1, 0.4, 0.25
    want = 0.5 + 0.8 * np.sin(np.arange(seconds) / 10)  # ms
    for s in range(seconds):
        for sweep, late in ((left, 0), (right, round(want[s] * RATE / 1000))):
            wet = np.convolve(sweep, echo) * 0.3
            at = (lead + s) * RATE + 5000 + late
            sound[at : at + len(wet)] += wet
    got = [v for _, v in offsets(sound)][:seconds]  # danach folgt nur Rauschen
    if len(got) < seconds - 1 or None in got:
        sys.exit(f"FEHLER: {len(got)} Sekunden, {got.count(None)} ohne Ergebnis")
    worst = np.max(np.abs(np.array(got) - want[: len(got)]))
    print(f"größter Fehler {worst:.3f} ms")
    if worst > 0.05:
        sys.exit("FEHLER: zu ungenau")


def main():
    args = sys.argv[1:]
    match args:
        case ["tone", path, *rest]:
            tone(path, float(rest[0]) if rest else 10)
        case ["stereo", path]:
            stereo(path)
        case ["wake", path, said]:
            wake(path, int(said))
        case ["selftest"]:
            selftest()
        case _:
            sys.exit(__doc__)


if __name__ == "__main__":
    main()
