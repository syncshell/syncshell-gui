#!/bin/bash
# Writes the manifests of a release for winget, as microsoft/winget-pkgs wants
# them.
# usage: winget.sh <version> <new directory>
set -eu
version=${1#v}
out=$2
id=Syncshell.SyncshellGUI schema=1.28.0
repository=https://github.com/syncshell/syncshell-gui
release=$repository/releases/download/v$version
file=syncshell-gui-windows-x86_64.exe
sum=$(curl --fail --location --silent --show-error "$release/SHA256SUMS" | awk -v file="$file" '$2 == file { print toupper($1) }')
[ -n "$sum" ] || { echo "no checksum for $file" >&2; exit 1; }
mkdir -p "$out"

manifest() { # <kind> <file>, adds what all three have in common
  cat >"$out/$2" <<YAML
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.$1.$schema.schema.json

PackageIdentifier: $id
PackageVersion: $version
$(cat)
ManifestType: $1
ManifestVersion: $schema
YAML
}

manifest version "$id.yaml" <<<'DefaultLocale: en-US'
manifest installer "$id.installer.yaml" <<YAML
InstallerType: portable
Commands:
- syncshell-gui
Dependencies:
  PackageDependencies:
  - PackageIdentifier: Microsoft.EdgeWebView2Runtime
Installers:
- Architecture: x64
  InstallerUrl: $release/$file
  InstallerSha256: $sum
YAML
manifest defaultLocale "$id.locale.en-US.yaml" <<YAML
PackageLocale: en-US
Publisher: Syncshell
PublisherUrl: https://syncshell.io
PublisherSupportUrl: $repository/issues
PackageName: Syncshell
PackageUrl: https://syncshell.io/docs/desktop/
License: MIT
LicenseUrl: $repository/blob/v$version/LICENSE
ShortDescription: Small desktop app for Syncthing
Description: Shows folders, devices, files and their sync state, and handles requests and conflicts. It needs a Syncthing on the same computer.
Moniker: syncshell-gui
Tags:
- desktop
- file-sync
- sync
- syncthing
ReleaseNotesUrl: $repository/releases/tag/v$version
YAML
