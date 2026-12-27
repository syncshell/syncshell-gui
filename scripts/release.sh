#!/bin/bash
# Builds what gets shipped, for both processors, without any C library. The same
# commit and Go version always give the same bytes.
# usage: release.sh <version> <new directory>
set -eu
version=${1#v}
out=$(realpath -m "$2")
cd "$(dirname "$0")/.."
mkdir -p "$out"
(cd wails/frontend && npm ci --no-audit --no-fund >/dev/null && npm run --silent build -- --logLevel warn)
for pair in amd64:x86_64 arm64:aarch64; do
  CGO_ENABLED=0 GOOS=linux GOARCH=${pair%:*} GOAMD64=v1 GOARM64=v8.0 go build -tags production,purego -trimpath -buildvcs=false \
    -ldflags "-s -w -buildid= -X main.version=$version" -o "$out/syncshell-gui-linux-${pair#*:}" ./wails
done
cp LICENSE "$out/"
cd "$out"
sha256sum syncshell-gui-linux-* >SHA256SUMS
