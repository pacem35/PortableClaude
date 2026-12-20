#!/usr/bin/env python3
"""Check a Claude Desktop .msix for changes that could break PortableClaude.

Usage: inspect-package.py Claude.msix
Prints the version and signer, then looks inside app.asar for the pieces the
USB launcher depends on: the claude:// link scheme, --user-data-dir handling,
registry keys the app writes, and the browser-extension host list. Compare the
output with watchedKeys() in desktop-usb/main.go after each app update.
Reads only; run with python3 -I.
"""
import json
import re
import struct
import sys
import zipfile

pkg = zipfile.ZipFile(sys.argv[1])
names = pkg.namelist()
manifest = pkg.read("AppxManifest.xml").decode("utf-8", "replace")
ident = re.search(r"<Identity[^>]*>", manifest)
print("Identity:", ident.group(0) if ident else "not found")
for m in re.findall(r'<uap3:Protocol Name="[^"]+"', manifest):
    print("Link scheme:", m.split('"')[1])

exe = pkg.read("app/claude.exe")
pe = struct.unpack_from("<I", exe, 0x3C)[0]
magic = struct.unpack_from("<H", exe, pe + 24)[0]
dd = pe + 24 + (96 if magic == 0x10B else 112) + 4 * 8
off, size = struct.unpack_from("<II", exe, dd)
signer = set(re.findall(rb"Anthropic[ ,A-Za-z.]*", exe[off:off + size]))
print("Signer in claude.exe:", sorted(s.decode() for s in signer) or "none found")

with pkg.open("app/resources/app.asar") as f:
    head = f.read(16)
    _, hsize, _, jsize = struct.unpack("<4I", head)
    header = json.loads(f.read(jsize))
    base = 8 + hsize

    code = []

    def walk(node, path):
        for k, v in node.get("files", {}).items():
            p = path + "/" + k
            if "files" in v:
                walk(v, p)
            elif "offset" in v and p.endswith(".js") and "node_modules" not in p and "worker" not in p.lower():
                code.append((p, int(v["offset"]), v["size"]))

    walk(header, "")
    text = ""
    for p, o, s in code:
        f.seek(base + o)
        text += f.read(s).decode("utf-8", "replace")

checks = {
    "honours --user-data-dir": r'getSwitchValue\("user-data-dir"\)',
    "ignores CLAUDE_USER_DATA_DIR (signed builds)": r"signed builds ignore it",
    "registers claude:// itself": r"setAsDefaultProtocolClient",
    "turns off updater when not installed": r"App is not installed, not enabling auto-updates",
    "run-on-startup via setLoginItemSettings": r"setLoginItemSettings\(\{",
}
print()
for label, pat in checks.items():
    print(f"[{'yes' if re.search(pat, text) else 'NO '}] {label}")

print("\nBrowser-extension host keys:")
for k in sorted(set(re.findall(r'key:"(SOFTWARE\\\\[^"]*NativeMessagingHosts)"', text))):
    print("  ", k.replace("\\\\", "\\"))
print("\nHKCU Software\\Classes keys:")
for k in sorted(set(re.findall(r'"(Software\\\\Classes\\\\[^"$]{3,80})"', text))):
    print("  ", k.replace("\\\\", "\\"))
print("\nPercent-encoded paths in package:", sum("%" in n for n in names))
