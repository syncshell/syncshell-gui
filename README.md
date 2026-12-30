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
  <a href="https://github.com/syncshell/syncshell-gui/releases/latest">
    <img
      alt="Linux, macOS, Windows"
      src="https://img.shields.io/badge/Linux%20%7C%20macOS%20%7C%20Windows-9ece6a?style=flat-square&amp;logo=gnometerminal&amp;logoColor=white&amp;label=OS&amp;labelColor=2e3440"
    ></a>
  <a href="https://github.com/syncthing/syncthing/releases/tag/v1.27.2">
    <img
      alt="Syncthing ≥ v1.27.2"
      src="https://img.shields.io/badge/Syncthing-%E2%89%A5%20v1.27.2-26b6db?style=flat-square&amp;logo=syncthing&amp;logoColor=white&amp;labelColor=2e3440"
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
need it. It runs on all major Linux platforms, macOS, and Windows, and is a
single file. On Linux, it also needs WebKitGTK.

https://github.com/user-attachments/assets/0647e60e-8c4f-4bd9-96f5-5620da62f028

<table>
  <tr>
    <td width="33%" valign="top">
      <a href="assets/file-tree.png"><img src="assets/file-tree.png"
        alt="File tree, and how much of the latest version of a file has arrived"></a>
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
        alt="Files on their way, and the recent changes"></a>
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

- use **File Tree** to see which files are in sync. Hover over a dot to read
  what it means
- use **Folders** and **Devices** to add, share, pause and remove them, also
  encrypted for devices that must not read the files
  - select a folder for its details. Its name or a double click leads to its
    files, `Ctrl` and click opens it in your file browser
- use **Conflicts** to find conflict copies in all folders
- use **Notifications** to add, dismiss or ignore what other devices offer
- select **Open Web UI** for everything else, **Open TUI** for
  [Syncshell TUI](https://github.com/syncshell/syncshell-tui)

## Install

Install it with your package manager, or download a single file from the [latest
release](https://github.com/syncshell/syncshell-gui/releases/latest). The app
finds your Syncthing on its own. If you have never started Syncthing, the app
offers to do it for you.

The [website](https://syncshell.io/docs/desktop/#install) shows how to install
it on Debian, Ubuntu, Fedora, other Linux systems, macOS and Windows.

### Try it without changing anything

Start it with `syncshell-gui -read-only`. You can look at everything, but the
app won't change anything in Syncthing.

### Remove it

Uninstall it the way you installed it, or delete the file. The app's own
settings are in the `syncshell-gui` folder in your configuration directory, and
you can delete that too. Syncthing and your files stay as they are.

### Tests and building it yourself

We test that each release starts on Ubuntu, Debian, Fedora, Arch, openSUSE,
macOS and Windows. We only use it every day on Linux (x86_64), so please [tell
us](https://github.com/syncshell/syncshell-gui/issues) if something is wrong
elsewhere.

To build it yourself, you need Go, Node.js, GTK and WebKitGTK. Then run
`make wails`.

## Keybindings

You can use the app without a mouse, with the arrow keys or Neovim key bindings.
Press `?` in the app to see them all. They are also on the
[website](https://syncshell.io/docs/desktop/#keybindings).

## Settings

The menu at the top left opens the settings of Syncthing. In the tabs **Web UI**
and **TUI**, you choose what the app opens, see below. The app keeps its own
settings in `syncshell-gui/settings.json` in your configuration directory.

Under **General**, **Appearance**, choose light, dark, or the colors of your
system. On Omarchy, the app follows your theme.

The languages are on the [website](https://syncshell.io/docs/desktop/#settings).

## Bring your own TUI or Web UI

**Open TUI** and **Open Web UI** are not tied to Syncshell. Choose what they
open in the settings.

The [website](https://syncshell.io/docs/desktop/#bring-your-own-tui-or-web-ui)
shows how, also with a Web UI you made yourself.

## Security and license

The app reads the API key from Syncthing's configuration and talks only to that
Syncthing. With this key, the app can change Syncthing's settings. It can only
open or change files that you can too.

Licensed under the [MIT license](LICENSE). Each release lists the licenses of
what is built in.
