#!/bin/sh
# Build hex-dictate.exe (Windows x64 GUI) from Linux.
# Needs: Go, llvm-mingw windres (for the embedded .ico resource).
set -e
cd "$(dirname "$0")"
python3 make_icon.py
WINDRES=${WINDRES:-x86_64-w64-mingw32-windres}
"$WINDRES" -O coff -o resource_windows_amd64.syso icon.rc
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o hex-dictate.exe .
echo "built hex-dictate.exe"
