# Changelog

All notable changes are listed here. Versions follow [Semantic Versioning](https://semver.org).
Each launcher has its own version number.

## [Unreleased]

### Changed
- Releases are now made from GitHub's Releases page; the build attaches both launchers automatically.
- The README now starts with direct downloads of the ready-to-use apps.

## [1.2.0] - 2026-12-27

### Claude Desktop USB 1.2.0

#### Added
- Claude now updates itself. While it is open, the launcher downloads and checks new
  versions in the background, then switches to them when Claude is closed.
- An interrupted download or unpacking continues where it stopped, even on another day.
- Double-clicking the launcher when an update is ready explains how to switch right away.
- `ClaudeDesktopData\updates.log` on the USB records what the updater did.

#### Changed
- Unpacking reads and writes in large pieces, which is faster on a slow USB drive.
- No more question about updating at startup, and no waiting for a check.
- The whole downloaded package must now carry Anthropic's signature, not only `claude.exe`.

#### Fixed
- If the drive is pulled while switching versions, the next start finishes or undoes it.

## [1.1.1] - 2026-12-20

### Claude Desktop USB 1.1.1

#### Fixed
- Leftover Windows settings are now cleaned up even when the USB comes back with a
  different drive letter (for example E: one day and F: the next).
- A download that stops receiving data for a minute now ends with an error instead
  of hanging forever.
- A failed unpack no longer leaves up to 840 MB of partial files on the USB.

#### Added
- Unit tests for version comparison and drive-letter matching.

### Claude USB 1.0.1

#### Changed
- Marked to be loaded fully into memory when run from removable media.

## [1.1.0] - 2026-12-20

### Claude Desktop USB 1.1.0

#### Added
- Loads the main app files into the PC's memory in one pass before opening Claude,
  which is much faster than Windows fetching them from the USB piece by piece.
  Skipped when less than 2 GB of memory is free.

#### Removed
- An unreleased approach that copied the app to the PC's drive. It was dropped
  because it left files on the PC.

## [1.0.0] - 2026-12-20

### Claude Desktop USB 1.0.0

#### Added
- Downloads the official Claude Desktop package from Anthropic onto the USB on first
  run, and offers updates when a newer version is available.
- Verifies Anthropic's code signature before using a download.
- Runs the app with its data folder on the USB, one profile per PC and user.
- Temporary sign-in bridge: points `claude://` links at the USB copy while Claude is
  open, and restores the PC's previous settings when it quits. A record kept on the
  USB lets it finish the cleanup next time if the drive was pulled early.
- Removes any startup, right-click menu and browser-extension entries the app adds.

### Claude USB 1.0.0

#### Added
- Opens claude.ai in an app window using the PC's Edge, Chrome or Brave.
- Keeps the browser profile on the USB, one per PC and user.

[Unreleased]: https://github.com/pacem35/PortableClaude/compare/v1.2.0...HEAD
[1.2.0]: https://github.com/pacem35/PortableClaude/releases/tag/v1.2.0
[1.1.1]: https://github.com/pacem35/PortableClaude/releases/tag/v1.1.1
[1.1.0]: https://github.com/pacem35/PortableClaude/releases/tag/v1.1.0
[1.0.0]: https://github.com/pacem35/PortableClaude/releases/tag/v1.0.0
