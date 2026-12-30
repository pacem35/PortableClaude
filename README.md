# PortableClaude

Run Claude for Windows from a USB drive, with nothing installed on the PC.

> **Unofficial.** This project is not made, endorsed or supported by Anthropic.
> Anthropic doesn't offer a portable Claude Desktop, so an app update can break
> this at any time.

## Download

**[⬇ Download Claude Desktop USB](https://github.com/pacem35/PortableClaude/releases/latest/download/Claude-Desktop-USB.exe)** (7 MB, for Windows)

This is the ready-to-use app. There is nothing to build or install: put it on a USB
drive and double-click it.

On a slow USB drive, or if you only need chat, use the smaller
[Claude USB](https://github.com/pacem35/PortableClaude/releases/latest/download/Claude-USB.exe) (2 MB) instead.

GitHub also adds "Source code" files to every release. You don't need them.

## Which one to choose

| | **Claude Desktop USB** (`desktop-usb/`) | **Claude USB** (`web-launcher/`) |
|---|---|---|
| What opens | The real Claude Desktop app | claude.ai in its own window |
| Size on the USB | about 1 GB after first run | about 2 MB |
| Needs | Internet for the first download | Edge, Chrome or Brave on the PC |
| Desktop features (Code, MCP, extensions) | Yes, except Cowork | No |
| Speed on a slow USB | Slower to open | Fast |
| Status | Tested on Windows 11 | Tested in a Windows emulator only |

## Quick start

1. Download one of the apps above.
2. Copy it to a USB drive. For the desktop version, use a USB 3 drive with at least 2.5 GB free.
3. Double-click it.
   - Windows may say **"Windows protected your PC"** because the file isn't code-signed.
     Choose **More info**, then **Run anyway**.
   - The first time only, **Claude Desktop USB** asks before downloading the official app
     from Anthropic (about 320 MB) onto the USB, then unpacks it. This can take 10 minutes
     or more on a slow drive. It checks Anthropic's signature before using it.
4. Sign in. You sign in once on each PC, because Windows ties saved sign-ins to one PC.

**Updates:** the desktop version updates itself. It downloads new versions in the
background while Claude is open and switches to them after you quit. Always open it with
the launcher you downloaded, not `claude.exe` or a shortcut to it: Claude's own Update
button doesn't work in a copy that isn't installed.

**Before unplugging:** quit Claude from its icon by the clock (closing the window
can leave it running), wait about 10 seconds, then eject the drive.

## What it leaves on the PC

Both launchers keep your data on the USB, and the desktop version puts back
every Windows setting it changed when you quit (see
[docs/how-it-works.md](docs/how-it-works.md)). They are **not** invisible:

- Windows keeps its own records of USB drives and of programs that were run.
- Your browser keeps its history from signing in.
- Claude may leave some logs or temporary files, and the Code feature can save files on the PC.

Work and shared computers may block programs or USB drives. Get your IT
department's approval before using it on one.

## What doesn't work

- **Cowork** needs a Windows service that only an administrator install can set up.
- **Claude's own Update button.** The launcher does the updating instead.
- **Faster replies:** Claude's answers are generated on Anthropic's servers, so the PC doesn't change their speed.
- **PCs that already have Claude installed:** use the installed app there, since the two compete for the sign-in link.
- Only 64-bit Windows 10 (2004) or later is supported.

## For developers: building from source

You only need this to change the code. To use the app, [download it](#download).

Requires [Go](https://go.dev/dl/) 1.26 or later and Python 3. Works on Linux,
macOS or Windows (Git Bash); no Windows machine is needed to build.

```bash
scripts/build.sh          # builds both into dist/
cd desktop-usb && GOOS=windows go test ./...   # tests run on Windows (or under Wine)
```

Every push and pull request is built by GitHub Actions. To release, publish a
new release on GitHub (**Releases → Draft a new release**) with a tag such as
`v1.2.1`. The workflow then builds both launchers on Windows and attaches them,
with checksums, a couple of minutes later.

## Repository layout

```
desktop-usb/        Claude Desktop USB launcher (Go)
web-launcher/       claude.ai window launcher (Go)
scripts/            build.sh, the USB run flag helper, and inspect-package.py
                    (checks a new Claude Desktop version for breaking changes)
docs/               how-it-works.md: design, bridge, cleanup, testing notes
skill/              a Claude skill for maintaining this project
.github/workflows/  CI build and release
```

## License

No license has been chosen yet, so by default others may view the code but not reuse it.
