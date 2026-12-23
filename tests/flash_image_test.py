#!/usr/bin/env python3
"""tools/flash-image.py: Geschrieben wird nur, was im NAND anders ist; Zweifel verhindern das Abbild.
  python3 tests/flash_image_test.py"""
import pathlib
import struct
import subprocess
import sys
import tempfile
import unittest
import zlib

TOOL = pathlib.Path(__file__).parent.parent / "tools/flash-image.py"
BLOCK = 128 * 1024
CHIP = "<6>NAND device: Manufacturer ID: 0x98, Chip ID: 0xda (Toshiba NAND 256MiB 3,3V 8-bit), 256MiB, page size: 2048, OOB size: 64\n"
# Name, Blöcke, Bytes im Abbild (None: steht nicht im Abbild)
LAYOUT = [("block0", 1, BLOCK), ("pre-bootloader", 8, BLOCK), ("post-bootloader", 16, 2 * BLOCK), ("postbootloaderB", 16, None),
          ("factory_setting", 40, None), ("rootfs", 720, 5 * BLOCK - 7), ("app", 984, 2080 * 3), ("tail", 263, None)]


def content(name, size):
    return (name.encode() * (size // len(name) + 1))[:size]


class FlashImage(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = pathlib.Path(tmp.name)
        self.bad = self.dir / "bad"
        self.health()
        self.out = self.dir / "out"
        heads, datas, mtd, pos = b"", b"", 'mtd8: 10000000 00020000 "nand"\n', 0
        for i, (name, blocks, size) in enumerate(LAYOUT):
            mtd += f'mtd{i}: {blocks * BLOCK:08x} 00020000 "{name}"\n'
            data = content(name, size) if size else b""
            held = data * 8 if name == "pre-bootloader" else data
            (self.dir / f"{i:02d}_{name}.bin").write_bytes(held.ljust(blocks * BLOCK, b"\xff"))
            if size:
                heads += name.encode().ljust(16, b"\0") + struct.pack("<QIIIIIII", size, zlib.crc32(data), 1, 2, 0, pos, blocks, 0) + bytes(12)
                datas += data
            pos += blocks
        (self.dir / "proc_mtd.txt").write_text(mtd)
        self.image = self.dir / "83"
        self.image.write_bytes(b"\xf1\xa3\xad\xd2".ljust(28, b"\0") + struct.pack("<I", len(heads) // 64) + bytes(32) + heads + datas)

    def health(self, lines="", chip=CHIP, end="rc=0\n"):
        self.bad.write_text(chip + lines + end)

    def held(self, name, change):
        f = next(self.dir.glob(f"??_{name}.bin"))
        f.write_bytes(change(f.read_bytes()))

    def run_tool(self):
        return subprocess.run([sys.executable, TOOL, self.image, self.dir, self.bad, self.out], capture_output=True, text=True, check=False)

    def writes(self):
        r = self.run_tool()
        self.assertEqual(r.returncode, 0, r.stderr)
        return r.stdout.split()

    def refused(self, why):
        r = self.run_tool()
        self.assertNotEqual(r.returncode, 0)
        self.assertIn(why, r.stderr)
        self.assertFalse(self.out.exists())

    def test_boot_blocks_that_match_stay_out(self):
        self.held("rootfs", lambda b: b"alt" + b[3:])
        self.assertEqual(self.writes(), ["rootfs", "app"])
        d = self.out.read_bytes()
        self.assertEqual(struct.unpack_from("<I", d, 28)[0], 2)
        pos = 64 + 2 * 64
        for i, (name, size) in enumerate((("rootfs", 5 * BLOCK - 7), ("app", 2080 * 3))):
            head = d[64 + 64 * i:128 + 64 * i]
            self.assertEqual(head[:16].rstrip(b"\0").decode(), name)
            self.assertEqual(d[pos:pos + size], content(name, size))
            self.assertEqual(struct.unpack_from("<I", head, 24)[0], zlib.crc32(d[pos:pos + size]))
            pos += size
        self.assertEqual(pos, len(d))

    def test_different_boot_blocks_are_named(self):
        self.held("block0", lambda b: b"x" + b[1:])
        self.assertEqual(self.writes(), ["block0", "app"])

    def test_one_bad_copy_of_the_pre_bootloader(self):
        self.held("pre-bootloader", lambda b: b[:-1] + b"x")
        self.assertEqual(self.writes(), ["pre-bootloader", "app"])

    def test_leftovers_behind_the_data(self):
        self.held("rootfs", lambda b: b[:-1] + b"x")
        self.assertIn("rootfs", self.writes())

    def test_other_layout(self):
        f = self.dir / "proc_mtd.txt"
        f.write_text(f.read_text().replace("00200000", "00220000", 1).replace("00200000", "001e0000", 1))
        self.refused("woanders")

    def test_other_chip(self):
        f = self.dir / "proc_mtd.txt"
        f.write_text(f.read_text() + 'mtd9: 10000000 00020000 "mehr"\n')
        self.refused("Chip")

    def test_damaged_image(self):
        d = bytearray(self.image.read_bytes())
        d[-1] ^= 1
        self.image.write_bytes(d)
        self.refused("beschädigt")

    def test_bad_block_in_the_boot_loader(self):
        self.held("post-bootloader", lambda b: b"x" + b[1:])
        self.health(f"badblock at {24 * BLOCK:x}\n")
        self.refused("defekter Block in post-bootloader")

    def test_bad_blocks_use_up_the_spare_ones(self):
        self.held("rootfs", lambda b: b"x" + b[1:])
        self.health("".join(f"badblock at {b * BLOCK:x}\n" for b in range(81, 81 + 715)))
        self.assertIn("rootfs", self.writes())
        self.out.unlink()
        self.health("".join(f"badblock at {b * BLOCK:x}\n" for b in range(81, 81 + 716)))
        self.refused("rootfs passt nicht")

    def test_reading_the_chip_broke_off(self):
        self.health(end="")
        self.refused("nicht vollständig gelesen")

    def test_another_memory_chip(self):
        self.health(chip=CHIP.replace("0xda", "0xdc"))
        self.refused("nicht der Speicherchip")

    def test_certificates_that_cannot_be_read(self):
        self.health(f"ecc failed, 1, at {(41 + 40) * BLOCK:x}\n")
        self.writes()
        self.out.unlink()
        self.health(f"ecc failed, 1, at {(41 + 40) * BLOCK - 2048:x}\n")
        self.refused("factory_setting")


if __name__ == "__main__":
    unittest.main()
