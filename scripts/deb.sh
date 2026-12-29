#!/bin/bash
# Makes the packages for Debian and Ubuntu out of the programs of a release.
# The same version always gives the same bytes.
# usage: deb.sh <version> <new directory>
set -eu
version=${1#v}
out=$(realpath -m "$2")
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT
mkdir -p "$out"
from=https://github.com/syncshell/syncshell-gui/releases/download/v$version
for name in SHA256SUMS THIRD-PARTY-LICENSES.txt syncshell-gui-linux-{x86_64,aarch64}; do
  curl --fail --location --silent --show-error "$from/$name" --output "$work/$name"
done
(cd "$work" && sha256sum --check --quiet --ignore-missing SHA256SUMS)
{ cat LICENSE; printf '\n\n'; cat "$work/THIRD-PARTY-LICENSES.txt"; } >"$work/copyright"
SOURCE_DATE_EPOCH=$(git log -1 --format=%ct "v$version")
export SOURCE_DATE_EPOCH
for pair in amd64=x86_64 arm64=aarch64; do
  cat >"$work/nfpm.yaml" <<YAML
name: syncshell-gui
version: $version
arch: ${pair%=*}
section: net
maintainer: IlyaZar <36898027+ilyaZar@users.noreply.github.com>
homepage: https://github.com/syncshell/syncshell-gui
license: MIT
description: |
  Small desktop app for Syncthing
  Shows folders, devices, files and their sync state, and handles requests and
  conflicts.
# The program loads it at run time and does not name it.
depends: [libwebkitgtk-6.0-4]
recommends: [syncthing]
contents:
  - { src: $work/syncshell-gui-linux-${pair#*=}, dst: /usr/bin/syncshell-gui, file_info: { mode: 0755 } }
  - { src: wails/linux/syncshell-gui.desktop, dst: /usr/share/applications/syncshell-gui.desktop, file_info: { mode: 0644 } }
  - { src: wails/linux/syncshell-gui.svg, dst: /usr/share/icons/hicolor/scalable/apps/syncshell-gui.svg, file_info: { mode: 0644 } }
  - { src: $work/copyright, dst: /usr/share/doc/syncshell-gui/copyright, file_info: { mode: 0644 } }
YAML
  go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package --config "$work/nfpm.yaml" --packager deb \
    --target "$out/syncshell-gui_${version}_linux_${pair%=*}.deb" >/dev/null
done
