#!/usr/bin/env bash
# Builds both launchers into dist/. Works on Linux, macOS or Windows (Git Bash)
# with Go installed; Windows programs are cross-compiled, no Windows needed.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD
DIST="$ROOT/dist"
mkdir -p "$DIST"

WINRES_BIN="$(go env GOPATH)/bin/go-winres"
if [ ! -x "$WINRES_BIN" ] && [ ! -x "$WINRES_BIN.exe" ]; then
  go install github.com/tc-hib/go-winres@v0.3.3
fi
command -v go-winres >/dev/null 2>&1 && WINRES=go-winres || WINRES="$WINRES_BIN"
PY=$(command -v python3 || command -v python)

build() { # folder, output name
  (
    cd "$ROOT/$1"
    "$WINRES" make --arch amd64
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet .
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
      go build -trimpath -ldflags "-s -w -H windowsgui" -o "$DIST/$2" .
  )
  "$PY" "$ROOT/scripts/set-removable-swap.py" "$DIST/$2"
}

build desktop-usb "Claude Desktop USB.exe"
build web-launcher "Claude USB.exe"
(cd "$DIST" && sha256sum *.exe > SHA256SUMS.txt 2>/dev/null || shasum -a 256 *.exe > SHA256SUMS.txt)
ls -la "$DIST"
