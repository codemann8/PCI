#!/bin/sh
# Builds PCI for Linux or macOS and writes ../pci next to this folder.
#   ./build.sh          vet + build
#   ./build.sh test     vet + test + build
# Linux needs: gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev
# macOS needs: Xcode command line tools.
set -eu
cd "$(dirname "$0")"
VERSION=${VERSION:-$(cat VERSION 2>/dev/null || echo 1.0.0.0)}
export CGO_ENABLED=1
go vet ./...
if [ "${1:-}" = "test" ]; then
	go test ./...
fi
go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o ../pci ./cmd/pci
echo "built $(cd .. && pwd)/pci"
