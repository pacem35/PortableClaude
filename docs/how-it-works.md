# How it works

## Claude Desktop USB

### Getting the app
On first run the launcher asks Anthropic's download address
(`claude.ai/api/desktop/win32/x64/msix/latest/redirect`) for the current package.
It only accepts an `https` link on `downloads.claude.ai`, reads the version from it,
and downloads the `.msix` (a zip file) to the USB.

It unpacks only the `app/` folder into `ClaudeDesktopApp.new`, decoding the
percent-encoded names MSIX uses (`%40ant` becomes `@ant`) and refusing any path
that would escape the folder. It runs PowerShell's `Get-AuthenticodeSignature` on the
whole package before unpacking, and on `claude.exe` after, and requires a valid
signature from Anthropic both times.

### Updates
Claude's own updater only works in an installed copy, so the launcher does it. A minute
after Claude opens, and every four hours after that, it compares the version in the
download link with `usb-version.txt`. A newer one is downloaded (continuing a partial
`.msix.part` if there is one), checked and unpacked into `ClaudeDesktopApp.new`.
`usb-version.txt` is written there last, so an unfinished folder is never used.
Unpacking that was cut off continues with the files that aren't complete yet.

Once Claude has been closed for five seconds and the registry is tidied, the launcher
renames `ClaudeDesktopApp` to `.old` and `.new` to `ClaudeDesktopApp`. If the drive is
pulled in between, the next start finishes or undoes the swap. Double-clicking the
launcher while an update is waiting offers to reopen Claude after quitting. What happened
is written to `ClaudeDesktopData\updates.log`.

### Running from a folder
Claude Desktop is an Electron app. Outside its MSIX install it runs as an
ordinary program, and it accepts Chromium's `--user-data-dir`, so the launcher
starts it with:

```
ClaudeDesktopApp\claude.exe --user-data-dir=<USB>\ClaudeDesktopData\<PC>_<user>
```

Each PC and Windows user gets its own data folder, because Windows encrypts
saved sign-ins with a key that only works on the PC that saved them. The app
notices it isn't installed (it looks for an `update.exe` in the folder above) and
turns off its own auto-updater.

### The sign-in bridge
Signing in happens in the browser, which hands you back to the app through a
`claude://` link. Windows only knows where to send that link from a registry
entry under `HKCU\Software\Classes\claude`.

1. Before starting, the launcher saves the current state of every per-user
   registry key the app might write (the `claude` link, the Code right-click
   menu, browser-extension hosts) to `usb-bridge-restore.json` on the USB.
2. It points `claude://` at the USB copy, including the `--user-data-dir`. The
   app rewrites this entry without the data folder when it starts, so the
   launcher checks it every second and puts it back.
3. When Claude has been closed for five seconds, it deletes only the entries
   that point at the USB, restores whatever was there before, and removes any
   "start with Windows" entry pointing at the USB. Then it deletes the record.

If the drive is pulled or the PC crashes, the record is still on the USB and
the cleanup runs on the next launch on that PC. Matching ignores the drive
letter, so it still works if Windows assigns a different one.

### Speed
Running a 1 GB app from USB is slow mostly because Windows fetches its files in
many small reads. The launcher first reads the main files in large blocks. For
`.exe`, `.dll` and `.node` files it maps them the way Windows does when running
them and asks Windows to prefetch them, so Claude reuses those exact pages. The
less urgent `ion-dist.asar` loads in the background. Nothing is written to the
PC's drive, and the step is skipped when less than 2 GB of memory is free.

## Claude USB (web launcher)
Finds Edge, Chrome or Brave, then starts it with `--app=https://claude.ai/new`
and `--user-data-dir` on the USB. It makes no registry changes.

## Both
Both `.exe` files are flagged `IMAGE_FILE_REMOVABLE_RUN_FROM_SWAP`
(`scripts/set-removable-swap.py`), so Windows loads the launcher itself into
memory when it is started from removable media.

## Testing so far
Tested on Windows 11 with version 1.2.0 of the desktop launcher, on a slow FAT32 USB drive:

- A real sign-in, and an update from Claude 19.39161.4 to 20.3155.1.
- Continuing the download after Claude was closed partway through.
- Anthropic's signature on the whole package and on `claude.exe`.
- Switching versions after closing Claude, and reopening it when asked to.

Unpacking took about ten minutes on that drive, in the background.

Tested under Wine on Linux with earlier versions:

- The bridge forwarding a `claude://` link with the right data folder, and
  cleanup restoring another program's entry and removing the app's own.
- Cleanup with a different drive letter.
- No new files on the PC's drive after a run.

Covered by unit tests only: continuing an interrupted unpacking, and recovering when the
drive is pulled during the switch. Not yet tested: the speed gain from preloading.
