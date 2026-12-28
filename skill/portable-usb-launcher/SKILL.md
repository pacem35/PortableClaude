---
name: portable-usb-launcher
description: Build, test, update and release PortableClaude (github.com/pacem35/PortableClaude), the USB launchers that run Claude Desktop or claude.ai on Windows without installing. Use for any change, bug, new Claude Desktop version or release of it.
---

# PortableClaude

Two Windows launchers in Go, in the repo `pacem35/PortableClaude`:

- `desktop-usb/` → **Claude Desktop USB.exe**: downloads Anthropic's official Claude Desktop
  `.msix` onto the USB, verifies its signature, runs `claude.exe --user-data-dir=<USB>`,
  bridges `claude://` sign-in links while open, preloads files into RAM, and restores
  every registry change on quit.
- `web-launcher/` → **Claude USB.exe**: opens claude.ai with `--app` in the PC's Edge,
  Chrome or Brave, profile on the USB. No registry changes.

Read `docs/how-it-works.md` in the repo before changing the bridge or cleanup.

## Rules that must not regress

- **Leave nothing on the PC's drive.** An earlier idea that copied the app to
  `%LOCALAPPDATA%` was rejected by the owner for leaving traces. Speedups go into RAM only.
- **Only undo what points at the USB.** Cleanup deletes a key only if `readKey(p).ours()`,
  and restores the saved pre-launch value. Never delete another install's entries.
- **`ours()` ignores the drive letter**, since the USB can return as a different letter.
- **The restore record lives on the USB** (`usb-bridge-restore.json` in the data folder)
  and is deleted only after cleanup, so a yanked drive is cleaned up next launch.
- **Verify Anthropic's signature** before swapping a new download into place, and
  only accept `https://downloads.claude.ai/...` package links.
- Don't claim it hides use of the PC; Windows and the browser keep their own records.
  Don't add anything aimed at evading a workplace's IT controls.
- **An update must never replace a working copy until it is complete and verified.**
  `usb-version.txt` is written last in `ClaudeDesktopApp.new`; swap only while Claude is closed.
- **Don't fake an installed copy** (for example with a stand-in `update.exe`) to make Claude's
  own Update button work: the app could then try to install itself on the PC.

## Building

```bash
git clone --depth 1 https://github.com/pacem35/PortableClaude && cd PortableClaude
scripts/build.sh            # → dist/Claude Desktop USB.exe, dist/Claude USB.exe, SHA256SUMS.txt
```

Needs Go 1.26+ and Python 3. `build.sh` runs go-winres (icon, manifest, version info),
`go vet`, a stripped GUI build, and `scripts/set-removable-swap.py`.

## Testing without Windows (Wine)

Wine crashes with `free(): invalid pointer` inside some sandboxes because of inherited
environment variables. Always run it with a clean environment and its own prefix:

```bash
apt-get install -y --no-install-recommends wine wine64 xvfb xdotool imagemagick openbox
W="env -i PATH=/usr/bin:/bin HOME=$PWD/t WINEPREFIX=$PWD/t/pfx WINEDEBUG=-all HTTPS_PROXY=$HTTPS_PROXY"
$W xvfb-run -a wineboot -i
# unit tests
(cd desktop-usb && GOOS=windows GOARCH=amd64 go test -c -o ../t/tests.exe .) && $W xvfb-run -a wine t/tests.exe -test.v
```

For bridge tests, put a stand-in `claude.exe` in `"<usb>/ClaudeDesktopApp/"` that logs
its arguments to `C:\runs.txt` and writes the same registry entries the real app does
(`claude://` command without the data folder, a ClaudeCode right-click key, a `Run`
value). Seed other programs' entries first, run the launcher, then confirm with
`wine reg query` that ours are gone and theirs are back. Compare
`find pfx/drive_c | sort` before and after to prove no files were left on the PC.

Known emulator limits: `Get-AuthenticodeSignature` fails, so a real download stops at
"signature check did not pass ()"; the real app's window doesn't appear. Say so when
reporting results; never describe emulator results as tested on Windows.

When deleting test files in scripts, use `"${VAR:?}"` or literal paths; plain
`rm "$A/$B"` is blocked by the sandbox's safety check.

## When Claude Desktop updates

Download the package and run the inspector:

```bash
curl -sSL -o c.msix https://claude.ai/api/desktop/win32/x64/msix/latest/redirect
python3 -I scripts/inspect-package.py c.msix
```

Every check should say `yes`. Then compare its browser-extension host list and
`Software\Classes` keys with `watchedKeys()` in `desktop-usb/main.go`, and add any new
ones. Also confirm the package still has `app/claude.exe` and `app/resources/app.asar`.
If `--user-data-dir` stops being honoured, the desktop launcher can't keep data on the
USB: tell the owner rather than patching Anthropic's app.

## Releasing

1. Bump the launcher's version in its `winres/winres.json` (`version`, `file_version`,
   `product_version`, `FileVersion`).
2. Add a section to `CHANGELOG.md` under a `## [x.y.z] - YYYY-MM-DD` heading, with a
   `### <launcher> x.y.z` subheading and Added/Changed/Fixed/Removed lists, plus the
   compare link at the bottom. Write entries for the user, not the code.
3. Work on a branch and open a pull request; don't push to `main` directly.
4. After merge, the owner publishes a release in GitHub's web page (Releases → Draft a
   new release → new tag `vX.Y.Z` on `main` → paste the changelog section → Publish).
   `.github/workflows/build.yml` runs on `release: published`, builds on Windows, runs
   tests, and uploads `Claude-Desktop-USB.exe`, `Claude-USB.exe` and `SHA256SUMS.txt`.
   Claude Code sessions can't create releases or push tags, so leave Publish to the owner.

## Talking to the owner

The owner is not a developer by trade. Explain results in plain words, say what was
and wasn't tested, and give one next step. Mention that Windows will warn about the
unsigned `.exe` ("More info" → "Run anyway").
