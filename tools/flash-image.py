#!/usr/bin/env python3
"""Macht aus firmware/83_IMAGE ein Abbild nur mit dem, was im NAND anders ist als in der Sicherung.

"l2nand -m 83" löscht jeden Eintrag des Abbilds, bevor es ihn schreibt. Fällt dabei in block0 oder im pre-bootloader der
Strom aus, startet der Lautsprecher vielleicht auch den Flashing-Modus nicht mehr. Was schon gleich ist, bleibt darum weg:

  83_IMAGE:  Kopf(9) | block0 | pre-bootloader | ... | rootfs | app | bsl
  Ergebnis:  Kopf(2) | rootfs | app

Vorher prüft es Aufteilung, Größen und defekte Blöcke; bei jedem Fehler entsteht kein Abbild.

Aufruf: flash-image.py <83_IMAGE> <sicherung> <zustand> [ziel]
  <zustand>: was flash.sh über den ganzen Chip gelesen hat: die Kernelzeile "NAND device: ...", die Zeilen
             "badblock at <hex>" und "ecc failed, <n>, at <hex>" von nandread -v und am Ende "rc=0"
Gibt die Namen der Einträge aus, die geschrieben werden, einen je Zeile.
"""
import pathlib
import re
import struct
import sys
import zlib

PAGE, BLOCK, CHIP = 2048, 128 * 1024, 256 * 1024 * 1024
HEAD = ENTRY = 64
COUNT_AT = 28                       # Stelle der Zahl der Einträge im Kopf
PRE_COPIES = 8                      # pre-bootloader: in jedem seiner Blöcke eine Kopie
NO_BAD = {"block0", "pre-bootloader", "post-bootloader"}   # hier wird ohne Ausweichen geschrieben oder gestartet
CERTS = "factory_setting"
CHIP_LINE = re.compile(r"NAND device: Manufacturer ID: 0x98, Chip ID: 0xda .*, 256MiB, page size: 2048,")
PAGE_OOB = PAGE + 32                # app ist ein yaffs2-Abbild: Daten und Zusatzbytes je Seite


def stop(msg):
    sys.exit(f"FEHLER: {msg}; es wird nichts geschrieben")


def entries(img):
    """Einträge des Abbilds: (Name, Kopf des Eintrags, Daten, erster Block, Zahl der Blöcke)."""
    count = struct.unpack_from("<I", img, COUNT_AT)[0]
    off = HEAD + ENTRY * count
    for i in range(count):
        head = img[HEAD + ENTRY * i:HEAD + ENTRY * (i + 1)]
        size, crc, _, _, _, start, blocks = struct.unpack_from("<QIIIIII", head, 16)
        data = img[off:off + size]
        off += size
        name = head[:16].rstrip(b"\0").decode()
        if len(data) != size or zlib.crc32(data) != crc:
            stop(f"{name} im Abbild ist beschädigt")
        yield name, head, data, start, blocks


def partitions(backup):
    """Aufteilung bei der Sicherung: Name -> (Datei, Anfang, Größe)."""
    found, pos = {}, 0
    for line in (backup / "proc_mtd.txt").read_text().splitlines():
        m = re.match(r'mtd(\d+): ([0-9a-f]+) ([0-9a-f]+) "(.*)"', line)
        if not m or m[4] in ("nand", "mv_nand"):
            continue
        if int(m[3], 16) != BLOCK:
            stop(f"Blockgröße {m[3]} statt {BLOCK:x}")
        found[m[4]] = (backup / f"{int(m[1]):02d}_{m[4]}.bin", pos, int(m[2], 16))
        pos += int(m[2], 16)
    if pos != CHIP:
        stop(f"der Chip hat {pos} Bytes statt {CHIP}")
    return found


def bad_blocks(health, parts):
    """Nummern der defekten Blöcke. Unlesbare Stellen bei den Zertifikaten: dann taugt auch deren Sicherung nicht."""
    if not re.search(r"^rc=0$", health, re.M):
        stop("der Chip wurde nicht vollständig gelesen")
    if not CHIP_LINE.search(health):
        stop("das ist nicht der Speicherchip des Invoke")
    _, start, size = parts[CERTS]
    for x in re.findall(r"ecc failed, \d+, at ([0-9a-f]+)", health):
        if start <= int(x, 16) < start + size:
            stop(f"{CERTS} ist bei {x} nicht lesbar, die Sicherung davon also unsicher")
    return {int(x, 16) // BLOCK for x in re.findall(r"badblock at ([0-9a-f]+)", health)}


def same(name, data, held):
    """Steht im NAND schon genau das? Was dahinter kommt, muss leer sein."""
    if name == "app":
        return False   # Einstellungen der alten Firmware, immer neu
    want = data * PRE_COPIES if name == "pre-bootloader" else data
    return held[:len(want)] == want and not held[len(want):].strip(b"\xff")


def fits(name, data, start, blocks, bad):
    """Passt der Eintrag auch dann in seine Partition, wenn defekte Blöcke übersprungen werden?"""
    broken = sum(start <= b < start + blocks for b in bad)
    if broken and name in NO_BAD:
        stop(f"defekter Block in {name}")
    size = len(data) // PAGE_OOB * PAGE if name == "app" else len(data)
    if -(-size // BLOCK) > blocks - broken:
        stop(f"{name} passt nicht: {broken} defekte Blöcke")


def main():
    img = pathlib.Path(sys.argv[1]).read_bytes()
    parts = partitions(pathlib.Path(sys.argv[2]))
    bad = bad_blocks(pathlib.Path(sys.argv[3]).read_text(), parts)

    write = []
    for name, head, data, start, blocks in entries(img):
        if name not in parts or parts[name][1:] != (start * BLOCK, blocks * BLOCK):
            stop(f"{name} liegt auf diesem Lautsprecher woanders als im Abbild")
        if not same(name, data, parts[name][0].read_bytes()):
            fits(name, data, start, blocks, bad)
            write.append((name, head, data))

    if len(sys.argv) > 4:
        head = bytearray(img[:HEAD])
        struct.pack_into("<I", head, COUNT_AT, len(write))
        pathlib.Path(sys.argv[4]).write_bytes(bytes(head) + b"".join(h for _, h, _ in write) + b"".join(d for _, _, d in write))
    print("\n".join(name for name, _, _ in write))


main()
