#!/bin/bash
# Builds what gets shipped, for all systems from Linux and without any C library.
# The same commit and Go version always give the same bytes.
# usage: release.sh <version> <new directory>
set -eu
version=${1#v}
out=$(realpath -m "$2")
cd "$(dirname "$0")/.."
mkdir -p "$out"
(cd wails/frontend && npm ci --no-audit --no-fund >/dev/null && npm run --silent build -- --logLevel warn)
build() { # <system> <processor> <tags> <more linker flags> <name>
  CGO_ENABLED=0 GOOS=$1 GOARCH=$2 GOAMD64=v1 GOARM64=v8.0 go build -tags "production$3" -trimpath -buildvcs=false \
    -ldflags "-s -w -buildid= -X main.version=$version$4" -o "$out/syncshell-gui-$5" ./wails
}
build linux amd64 ,purego "" linux-x86_64
build linux arm64 ,purego "" linux-aarch64
build darwin arm64 ,purego "" macos-arm64
build darwin amd64 ,purego "" macos-x86_64
build windows amd64 "" " -H windowsgui" windows-x86_64.exe
cp LICENSE "$out/"
# Everything that is built in, with its license.
{
  printf 'Syncshell GUI is licensed under the MIT license. It contains the following.\n'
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
sha256sum syncshell-gui-* >SHA256SUMS
