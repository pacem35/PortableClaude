#!/usr/bin/env python3
"""Set IMAGE_FILE_REMOVABLE_RUN_FROM_SWAP on a Windows .exe.

With this flag, Windows reads the whole launcher into memory when it is started
from a USB drive, so pulling the drive can't crash the launcher mid-run.
Usage: set-removable-swap.py FILE.exe
"""
import struct
import sys

path = sys.argv[1]
data = bytearray(open(path, "rb").read())
if data[:2] != b"MZ":
    sys.exit(f"{path} is not a Windows program")
pe = struct.unpack_from("<I", data, 0x3C)[0]
if data[pe:pe + 4] != b"PE\0\0":
    sys.exit(f"{path} has no PE header")
chars = pe + 22
flags = struct.unpack_from("<H", data, chars)[0] | 0x0400
struct.pack_into("<H", data, chars, flags)
open(path, "wb").write(data)
print(f"{path}: characteristics 0x{flags:04x}")
