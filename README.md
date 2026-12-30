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

https://github.com/user-attachments/assets/c48a8305-5aed-4cbb-a1d7-ce870f54db07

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
- use **Folders** and **Devices** to add, share, pause and remove them, also
  encrypted for devices that must not read the files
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

The [website](https://syncshell.io/docs/desktop/#install) shows how to install
it on Debian, Ubuntu, Fedora, other Linux systems, macOS and Windows.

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

The [website](https://syncshell.io/docs/desktop/#keybindings) has it too.

## Settings

The menu at the top left opens the settings of Syncthing. The tabs **Web UI**
and **TUI** are for what the app opens, see below. The app keeps its own
settings in `syncshell-gui/settings.json` in your configuration directory.

**General**, **Appearance** is for light, dark, or the colors of your system. On
Omarchy, those are the ones of the active theme.

The languages are on the [website](https://syncshell.io/docs/desktop/#settings).

## Bring your own TUI or Web UI

**Open TUI** and **Open Web UI** are not tied to Syncshell. Choose what they
open in the settings.

The [website](https://syncshell.io/docs/desktop/#bring-your-own-tui-or-web-ui)
shows how, also with a Web UI you made yourself.

## Security and license

The app reads the API key from Syncthing's configuration and talks only to that
Syncthing. The key permits changes to Syncthing's configuration. File actions
use your existing permissions.

Licensed under the [MIT license](LICENSE). Each release lists the licenses of
what is built in.
