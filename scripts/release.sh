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
# Everything that is built in, with its license.
{
  printf 'Syncshell GUI is licensed under the MPL-2.0. It contains the following.\n'
  printf '\n==== Go standard library\n\n' && cat "$(go env GOROOT)/LICENSE"
  CGO_ENABLED=0 GOOS=linux go list -deps -tags production,purego \
    -f '{{with .Module}}{{if .Version}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./wails | LC_ALL=C sort -u |
    while read -r name found place; do
      printf '\n==== %s %s\n\n' "$name" "$found"
      cat "$place"/LICENSE* 2>/dev/null || cat "$place"/COPYING*
    done
  for name in @wailsio/runtime lucide-preact preact; do
    place=wails/frontend/node_modules/$name
    printf '\n==== %s %s\n\n' "$name" "$(node -p "require('./$place/package.json').version")"
    cat "$place"/LICENSE* 2>/dev/null || printf 'License: %s\n' "$(node -p "require('./$place/package.json').license")"
  done
} >"$out/THIRD-PARTY-LICENSES.txt"
cd "$out"
sha256sum syncshell-gui-linux-* >SHA256SUMS
