#!/usr/bin/env python3
"""Attrappe für usb_boot samt Bootloader: Konsole auf 127.0.0.1:<Port>. Wie das Original (nachgesehen im Programm) sammelt
sie die Zeichen bis zum Zeilenende und schickt die Zeile dann in einem Stück.

Aufruf wie das Original: uboot_fake.py <vid> <pid> <ordner> <port> <terminal>. Verhalten über die Umgebung:
  UBOOT_STATE   Datei; je Befehl eine Zeile. ERASE_ALL: der ganze Chip wäre gelöscht, WRITE: nur die Einträge des Abbilds
  UBOOT_LINE    lost (" -m" geht unterwegs verloren), noise:<zahl> (zufällig gestörte Zeichen)
  NAND_DIR      nachgebildeter NAND, NAND_FAKE: Ordner von nand_fake.py
"""
import os
import random
import socket
import sys
import time

PROMPT = b"MV88DE3100|> "
ENV = {}
LINE = os.environ.get("UBOOT_LINE", "")
NOISE = random.Random(int(LINE.split(":")[1])) if LINE.startswith("noise") else None


def disturbed(data):
    """Was von den gesendeten Zeichen ankommt."""
    if LINE == "lost":
        return data.replace(b" -m", b"")
    if not NOISE:
        return data
    out = b""
    for c in data:
        kind = NOISE.random()
        if kind < 0.08:
            continue
        out += bytes([NOISE.randrange(32, 127) if kind < 0.12 else c]) * (2 if kind > 0.95 else 1)
    return out


def run(cmd):
    """Führt einen Befehl aus und gibt die Ausgabe zurück."""
    with open(os.environ["UBOOT_STATE"], "a", encoding="utf-8") as f:
        f.write(cmd + "\n")
    args = cmd.split()
    if args[:1] == ["run"] and len(args) == 2 and args[1] in ENV:
        return run(ENV[args[1]])
    if args[:1] in (["set"], ["setenv"]) and len(args) > 1:
        ENV[args[1]] = " ".join(args[2:])
        return b""
    if args[:1] == ["printenv"] and len(args) == 2:
        name = args[1]
        return f"{name}={ENV[name]}\r\n".encode() if name in ENV else f'## Error: "{name}" not defined\r\n'.encode()
    if args == ["help", "l2nand"]:
        return b"l2nand 83 - erase all NAND content, and burn the image\r\nl2nand -m 84 - burn it to NAND, without\r\n erase all NAND content.\r\n"
    if args[:1] == ["l2nand"]:
        return l2nand(args)
    if args[:1] == ["usbload"]:
        return b"all done\r\n"
    return b"" if not args or args[0] == "bootm" else b"Unknown command\r\n"


def l2nand(args):
    with open(os.environ["UBOOT_STATE"], "a", encoding="utf-8") as f:
        f.write("ERASE_ALL\n" if "-m" not in args else "WRITE\n" if args[1:] == ["-m", "83"] else "")
    if os.environ.get("NAND_DIR"):   # mit nachgebildetem NAND (tests/flash_e2e.sh)
        sys.path.insert(0, os.environ["NAND_FAKE"])
        import nand_fake
        if not nand_fake.burn("83_IMAGE"):
            os._exit(1)
    return b"Congratulations! u2nand succeed!\r\n"


def console(con):
    con.sendall(b"U-Boot 2013.04 (Attrappe)\r\n" + PROMPT)
    pending = b""
    while data := con.recv(4096):
        pending += data.replace(b"\r", b"\n")
        while b"\n" in pending:
            line, pending = pending.split(b"\n", 1)
            line = disturbed(line)
            con.sendall(line + b"\r\n" + run(line.decode("latin1")).replace(b"\n", b"\n\0") + PROMPT + b"\0")


srv = socket.socket()
srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
srv.bind(("127.0.0.1", int(sys.argv[4])))
srv.listen(1)
time.sleep(0.2)
console(srv.accept()[0])
