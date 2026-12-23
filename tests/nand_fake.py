#!/usr/bin/env python3
"""Nachgebildeter NAND des Invoke und was darauf zugreift, für tests/flash_e2e.sh. Zustand in $NAND_DIR:
data (256 MiB), oob (64 B je Seite), erased (Nummern der gelöschten Blöcke).

  nand_fake.py init <83_IMAGE> [<Eintrag> ...]   Lautsprecher mit dem Inhalt des Abbilds; die genannten Einträge sind anders
  nand_fake.py adb ...                           adb zur Sicherungs-Ramdisk
  nand_fake.py nandread ...                      toolbox nandread, mit den Meldungen des Originals
  burn(<83_IMAGE>)                               "l2nand -m 83", benutzt von uboot_fake.py
"""
import os
import pathlib
import re
import struct
import subprocess
import sys

PAGE, OOB, BLOCK, CHIP = 2048, 64, 128 * 1024, 256 * 1024 * 1024
YAFFS_OOB = 32
BAD = (0x0C000000, 0x0C020000)
PARTS = [("block0", 1), ("pre-bootloader", 8), ("post-bootloader", 16), ("postbootloaderB", 16), ("factory_setting", 40),
         ("tz_en", 40), ("tz_en-B", 8), ("bootimgs_B", 80), ("bsl", 40), ("bootimgs", 80), ("rootfs", 720), ("app", 984),
         ("fw_stat", 8), ("tail", 7)]
DIR = pathlib.Path(os.environ["NAND_DIR"])


def layout():
    """Name -> (Nummer, Anfang, Größe), dazu der ganze Chip."""
    out, pos = {}, 0
    for i, (name, blocks) in enumerate(PARTS):
        out[name] = (i, pos, blocks * BLOCK)
        pos += blocks * BLOCK
    out["nand"] = (len(PARTS), 0, CHIP)
    return out


def entries(path):
    d = pathlib.Path(path).read_bytes()
    count = struct.unpack_from("<I", d, 28)[0]
    off = 64 + 64 * count
    for i in range(count):
        e = d[64 + 64 * i:128 + 64 * i]
        size, _, _, _, _, start, blocks, oob = struct.unpack_from("<QIIIIIII", e, 16)
        yield e[:16].rstrip(b"\0").decode(), d[off:off + size], start, blocks, oob
        off += size


class Chip:
    def __enter__(self):
        self.data, self.oob = open(DIR / "data", "r+b"), open(DIR / "oob", "r+b")
        return self

    def __exit__(self, *_):
        self.data.close()
        self.oob.close()

    def put(self, f, pos, b):
        f.seek(pos)
        f.write(b)

    def erase(self, block):
        self.put(self.data, block * BLOCK, b"\xff" * BLOCK)
        self.put(self.oob, block * BLOCK // PAGE * OOB, b"\xff" * (BLOCK // PAGE * OOB))

    def write(self, name, data, start, with_oob):
        if with_oob:
            step = PAGE + YAFFS_OOB
            pages = [data[i:i + step] for i in range(0, len(data), step)]
            for i, p in enumerate(pages):
                self.put(self.data, start * BLOCK + i * PAGE, p[:PAGE])
                self.put(self.oob, (start * BLOCK // PAGE + i) * OOB, p[PAGE:].ljust(OOB, b"\0"))
            return
        self.put(self.data, start * BLOCK, data * 8 if name == "pre-bootloader" else data)


def burn(image):
    """Wie l2nand -m: Eintrag für Eintrag löschen und schreiben. NAND_CUT=<Eintrag>: dort fällt der Strom aus.
    NAND_ALSO=<Block>: der Bootloader löscht ihn zusätzlich."""
    with Chip() as c, open(DIR / "erased", "a", encoding="utf-8") as log:
        for name, data, start, blocks, with_oob in entries(image):
            for b in range(start, start + blocks):
                if b * BLOCK not in BAD:
                    c.erase(b)
                    log.write(f"{b}\n")
            if name == os.environ.get("NAND_CUT"):
                c.write(name, data[:len(data) // 2], start, with_oob)
                return False
            c.write(name, data, start, with_oob)
    if "NAND_ALSO" in os.environ:
        with Chip() as c:
            c.erase(int(os.environ["NAND_ALSO"]))
    return True


def init(image, *other):
    (DIR / "data").write_bytes(b"\xff" * CHIP)
    (DIR / "oob").write_bytes(b"\xff" * (CHIP // PAGE * OOB))
    (DIR / "erased").write_text("")
    parts = layout()
    with Chip() as c:
        for name, data, start, _, with_oob in entries(image):
            if name in other:
                data = data[:4] + data[4:][::-1]
            c.write(name, data, start, with_oob)
        for name in ("postbootloaderB", "factory_setting", "tz_en-B", "fw_stat", "tail"):
            c.write(name, os.urandom(PAGE * 40), parts[name][1] // BLOCK, 0)
        c.put(c.oob, parts["factory_setting"][1] // PAGE * OOB, os.urandom(OOB * 40))


def nandread(args):
    opt = dict(zip(args[::2], args[1::2])) if len(args) % 2 == 0 else dict(zip(args[:-1:2], args[1:-1:2]))
    number = int(re.search(r"mtd(\d+)$", opt["-d"])[1])
    _, base, size = next(p for p in layout().values() if p[0] == number)
    off, spare = int(opt.get("-S", 0)), int(opt.get("-s", 0))
    length = int(opt.get("-L", size - off))
    with Chip() as c, open(opt["-f"], "wb") as out:
        c.data.seek(base + off)
        c.oob.seek((base + off) // PAGE * OOB)
        data = c.data.read(length)
        if spare:
            oob = c.oob.read(length // PAGE * OOB)
            data = b"".join(data[i * PAGE:(i + 1) * PAGE] + oob[i * OOB:(i + 1) * OOB] for i in range(length // PAGE))
        out.write(data)
    if args[-1] == "-v":
        for b in BAD:
            if base + off <= b < base + off + length:
                print(f"badblock at {b - base:x}")


def adb(args):
    if args[:1] == ["-s"]:
        args = args[2:]
    dev = DIR / "dev"
    if args[0] == "pull":
        (pathlib.Path(args[2])).write_bytes((dev / args[1].lstrip("/")).read_bytes())
    if args[0] != "shell":
        return 0
    (dev / "tmp").mkdir(parents=True, exist_ok=True)
    (dev / "proc").mkdir(exist_ok=True)
    (dev / "tmp/INVOKE_BACKUP_RAMDISK").write_text("ok\n")
    (dev / "proc/mtd").write_text("dev:    size   erasesize  name\n" + "".join(
        f'mtd{n}: {size:08x} {BLOCK:08x} "{name}"\n' for name, (n, _, size) in layout().items()))
    for name in ("cmdline", "cpuinfo", "meminfo", "mounts", "version"):
        (dev / "proc" / name).write_text("")
    cmd = " ".join(args[1:]).replace("/bin/busybox ", "").replace("/tmp/", f"{dev}/tmp/").replace("/proc/", f"{dev}/proc/")
    cmd = re.sub(r"ls /dev/mtd/(mtd\d+)", r"echo /dev/mtd/\1", cmd)
    prelude = f'''nandread(){{ {sys.executable} {__file__} nandread "$@"; }}
dmesg(){{ echo "<6>NAND device: Manufacturer ID: 0x98, Chip ID: 0xda (Toshiba NAND 256MiB 3,3V 8-bit), 256MiB, page size: 2048, OOB size: 64"; }}
echo /
'''
    subprocess.run(["sh", "-c", prelude + cmd], check=False)
    return 0   # das alte adbd gibt den Rückgabewert nicht weiter


if __name__ == "__main__":
    what, rest = sys.argv[1], sys.argv[2:]
    sys.exit({"init": lambda: init(*rest), "nandread": lambda: nandread(rest), "adb": lambda: adb(rest)}[what]())
