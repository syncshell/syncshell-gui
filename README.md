<h1 align="center">Syncshell</h1>

<p align="center">
  <a href="https://github.com/syncshell/syncshell-gui/actions/workflows/test.yml">
    <img
      alt="CI"
      src="https://img.shields.io/github/actions/workflow/status/syncshell/syncshell-gui/test.yml?branch=main&amp;style=flat-square&amp;logo=github&amp;logoColor=white&amp;label=CI&amp;labelColor=2e3440"
    ></a>
  <a href="https://app.codecov.io/gh/syncshell/syncshell-gui">
    <img
      alt="Go core coverage"
      src="https://img.shields.io/codecov/c/github/syncshell/syncshell-gui/main?label=core%20coverage&amp;flag=core&amp;style=flat-square&amp;logo=codecov&amp;logoColor=white&amp;labelColor=2e3440&amp;color=F01F7A"
    ></a>
  <a href="https://github.com/syncshell/syncshell-gui/releases">
    <img
      alt="Latest version"
      src="https://img.shields.io/github/v/tag/syncshell/syncshell-gui?sort=semver&amp;style=flat-square&amp;label=version&amp;logo=git&amp;logoColor=white&amp;labelColor=2e3440&amp;color=5e81ac"
    ></a>
  <a href="https://omarchy.org">
    <img
      alt="Follows the Omarchy theme"
      src="https://img.shields.io/badge/Omarchy-theme%20aware-9ece6a?style=flat-square&amp;logo=archlinux&amp;logoColor=white&amp;labelColor=2e3440"
    ></a>
  <a href="https://github.com/syncthing/syncthing/releases/tag/v2.1.7">
    <img
      alt="Tested with Syncthing v2.1.7"
      src="https://img.shields.io/badge/tested%20Syncthing-v2.1.7-26b6db?style=flat-square&amp;logo=syncthing&amp;logoColor=white&amp;labelColor=2e3440"
    ></a>
  <a href="LICENSE">
    <img
      alt="License"
      src="https://img.shields.io/github/license/syncshell/syncshell-gui?label=license&amp;style=flat-square&amp;logo=opensourceinitiative&amp;logoColor=white&amp;labelColor=2e3440&amp;color=ebcb8b"
    ></a>
</p>

Syncshell is a small desktop app for
[Syncthing](https://github.com/syncthing/syncthing). It shows folders, devices,
files and their sync state, and handles requests and conflicts. It talks to the
Syncthing that already runs on your computer.

It belongs to the [Syncshell family](https://syncshell.io), like the
[plugin for Linux shells](https://github.com/syncshell/syncshell), but does not
need it: it runs on all major Linux platforms, macOS, and Windows as a single
binary without dependencies. Only on Linux, it uses the web engine of the
system, WebKitGTK.

https://github.com/user-attachments/assets/5ea02287-8526-4aac-b9c6-55542320e49f

<table>
  <tr>
    <td width="33%" valign="top">
      <a href="assets/file-tree.png"><img src="assets/file-tree.png"
        alt="File tree with the local and the global version of a file"></a>
      <p><strong>File Tree</strong></p>
    </td>
    <td width="33%" valign="top">
      <a href="assets/folders.png"><img src="assets/folders.png"
        alt="List of folders and the details of one"></a>
      <p><strong>Folders</strong></p>
    </td>
    <td width="33%" valign="top">
      <a href="assets/devices.png"><img src="assets/devices.png"
        alt="List of devices and the folders shared with one"></a>
      <p><strong>Devices</strong></p>
    </td>
  </tr>
  <tr>
    <td width="33%" valign="top">
      <a href="assets/activity.png"><img src="assets/activity.png"
        alt="A running download and the recent changes"></a>
      <p><strong>Activity</strong></p>
    </td>
    <td width="33%" valign="top">
      <a href="assets/conflicts.png"><img src="assets/conflicts.png"
        alt="Two files with conflict copies"></a>
      <p><strong>Conflicts</strong></p>
    </td>
    <td width="33%" valign="top">
      <a href="assets/notifications.png"><img src="assets/notifications.png"
        alt="A device that wants to connect, an offered folder and an error"></a>
      <p><strong>Notifications</strong></p>
    </td>
  </tr>
</table>

## Quick start

- use **File Tree** to see what is in sync, down to the single file. Hover over
  a dot to read what it means
- use **Folders** and **Devices** to add, share, pause and remove them
  - select a folder for its details. Its name or a double click leads to its
    files, `Ctrl` and click opens it in your file browser
- use **Conflicts** to find conflict copies in all folders
- use **Notifications** to add, dismiss or ignore what other devices offer
- select **Open Web UI** for everything else, **Open TUI** for
  [Syncshell TUI](https://github.com/syncshell/syncshell-tui)

## Install

Everything is a single file from the
[latest release](https://github.com/syncshell/syncshell-gui/releases/latest). It
finds the Syncthing of your user by itself. If none has ever run, it offers to
start it.

### Debian and Ubuntu

From Debian 13 and Ubuntu 24.04 on, also for Linux Mint 22. Updates come with
those of the system:

```bash
sudo mkdir -p /etc/apt/keyrings
curl -fsSL https://syncshell.github.io/packages/syncshell.asc |
  sudo tee /etc/apt/keyrings/syncshell.asc > /dev/null
printf '%s %s\n' \
  "deb [signed-by=/etc/apt/keyrings/syncshell.asc]" \
  "https://syncshell.github.io/packages/deb stable main" |
  sudo tee /etc/apt/sources.list.d/syncshell.list
sudo apt update && sudo apt install syncshell-gui
```

If you installed the single file before, remove `~/.local/bin/syncshell-gui`, or
the old one keeps starting.

### Other Linux systems

Install WebKitGTK first:

```bash
omarchy pkg add webkitgtk-6.0            # Omarchy
sudo pacman -S webkitgtk-6.0             # Arch
sudo dnf install webkitgtk6.0            # Fedora
sudo zypper install libwebkitgtk-6_0-4   # openSUSE
```

Then get the program, for x86_64 or aarch64. With [mise](https://mise.jdx.dev),
which Omarchy brings along, one command installs and one removes it. It offers a
new release after 24 hours:

```bash
mise use -g github:syncshell/syncshell-gui
mise unuse -g github:syncshell/syncshell-gui
```

Or by hand:

```bash
url=https://github.com/syncshell/syncshell-gui/releases/latest/download
curl -fLO "$url/syncshell-gui-linux-$(uname -m)" -fLO "$url/SHA256SUMS"
sha256sum --check --ignore-missing SHA256SUMS
install -Dm755 "syncshell-gui-linux-$(uname -m)" ~/.local/bin/syncshell-gui
```

### macOS

```bash
url=https://github.com/syncshell/syncshell-gui/releases/latest/download
curl -fL "$url/syncshell-gui-macos-$(uname -m)" -o syncshell-gui
chmod +x syncshell-gui && ./syncshell-gui
```

The program is not signed by Apple. Downloaded with a browser instead of `curl`,
macOS refuses to open it at first.

### Windows

Download `syncshell-gui-windows-x86_64.exe` from the release and start it. It is
not signed either, so Windows warns before the first start.

### Look around first

`syncshell-gui -read-only` refuses every change to Syncthing. To remove the app,
delete the file and the directory `syncshell-gui` in your configuration
directory. Syncthing and your files stay as they are.

Every release is started on Ubuntu, Debian, Fedora, Arch, openSUSE, macOS and
Windows beside a real Syncthing. Only Linux on x86_64 is in daily use. To build
it yourself, with Go, Node.js, GTK and WebKitGTK: `make wails`.

## Keybindings

The app can be used without a mouse, with arrows or with the keys of Neovim.
Press `?` for this list.

| Key                       | Action                                         |
| ------------------------- | ---------------------------------------------- |
| `h` `j` `k` `l`           | move in lists and between parts of the window  |
| `gg`, `G`                 | first, last                                    |
| `Ctrl+D`, `Ctrl+U`        | further down, up                               |
| `Return`                  | open, with `Ctrl` in the file browser          |
| `/`, `Escape`             | search on this page, leave the search          |
| `Ctrl+K`                  | search files, folders and devices              |
| `gt`, `gT`                | next, previous page. Also `Ctrl+1` to `Ctrl+6` |
| `Ctrl+O`, `Ctrl+I`        | back, forward. Also `Alt` with left, right     |
| `Shift` with `j`, `k`     | take several folders or devices                |
| `Ctrl+B`                  | hide or show the sidebar                       |
| `Ctrl` with `+`, `-`, `0` | everything larger, smaller, as usual           |

## Settings

The menu at the top left opens the settings of Syncthing. The tabs **Web UI**
and **TUI** are for what the app opens, see below. The app keeps its own
settings in `syncshell-gui/settings.json` in your configuration directory.

The app is light or dark like your desktop, and on Omarchy it takes the colors
of the active theme. To choose one yourself, open **Settings**, **General**,
**Appearance**.

The app speaks the language of your system, and **Settings**, **General** has all
of them: Arabic, Belarusian, Bengali, Chinese (simplified and traditional),
English, French, German, Hindi, Indonesian, Italian, Portuguese (Brazil),
Russian, Spanish, Turkish, Ukrainian and Urdu. Most are translated by a machine,
with the terms of Syncthing's own translations. If something is wrong,
[tell us](https://github.com/syncshell/syncshell-gui/issues) or correct it in
`wails/frontend/src/languages`.

## Bring your own TUI or Web UI

**Open TUI** and **Open Web UI** are not tied to Syncshell. Choose what they
open in the settings.

- **Any TUI:** enter a command or the path of a program, with arguments if you
  like, for example [stui](https://github.com/corcoran/stui) or
  [syncthingtui](https://github.com/Evidlo/syncthingtui) instead of
  [Syncshell TUI](https://github.com/syncshell/syncshell-tui). The app checks
  that the program is there before it saves.
- **Any Web UI that Syncthing serves:** the app lists what your Syncthing knows,
  the classic one and all others. Syncthing calls them themes, but each one can
  be a [completely different GUI](https://docs.syncthing.net/users/faq.html).
- **Any other Web UI:** enter its address.

If you make your own Web UI for Syncthing, put it into a directory of its own in
Syncthing's GUI override directory, with an `index.html`, and restart Syncthing:

```text
$ syncthing --paths
GUI override directory:
        ~/.local/state/syncthing/gui

~/.local/state/syncthing/gui/my-web-ui/index.html
```

Then `my-web-ui` is in the list. It talks to the same
[REST API](https://docs.syncthing.net/dev/rest.html) as all the others.

## Security and license

The app reads the API key from Syncthing's configuration and talks only to that
Syncthing. The key permits changes to Syncthing's configuration. File actions
use your existing permissions.

Licensed under the [MIT license](LICENSE). Each release lists the licenses of
what is built in.
