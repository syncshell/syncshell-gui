#!/usr/bin/env python3
# Copyright (C) 2026 The Syncshell Authors.
# SPDX-License-Identifier: MIT
"""Clicks through one of the two apps and checks the result in Syncthing.

usage: gui.py <app> [directory for screenshots]

The app runs as a real window on a private desktop (headless.sh) against
throwaway daemons (core/fixture). Controls are found by their accessible role
and name, so the test does not know which app it drives.
"""

import json
import os
import shutil
import ssl
import subprocess
import sys
import tempfile
import time
import urllib.request
import xml.etree.ElementTree as ElementTree
from pathlib import Path

HERE = Path(__file__).resolve().parent
SCREEN = 1200, 760  # as in sway.conf


class Daemon:
    def __init__(self, root):
        self.root = root
        gui = ElementTree.parse(root / "home/config.xml").find("gui")
        scheme = "https" if gui.get("tls") == "true" else "http"
        self.url, self.key = f"{scheme}://{gui.findtext('address')}/rest/", gui.findtext("apikey")
        self.id = self.get("system/status")["myID"]

    def request(self, method, path, body=None):
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(self.url + path, data, {"X-API-Key": self.key}, method=method)
        with urllib.request.urlopen(request, timeout=10, context=ssl._create_unverified_context()) as response:  # signed by itself
            text = response.read()
        return json.loads(text) if text.strip() else None

    def get(self, path):
        return self.request("GET", path)

    def folder(self, label):
        return next((one for one in self.get("config/folders") if one["label"] == label), None)

    def device(self, name):
        return next((one for one in self.get("config/devices") if one["name"] == name), None)


def wait(what, check, seconds=20):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        try:
            if result := check():
                print("ok  ", what, flush=True)
                return result
        except (LookupError, TypeError, AttributeError, OSError):  # not there yet; new access data restart Syncthing's server
            pass
        time.sleep(0.05)
    raise SystemExit(f"FAIL {what}\n{App.tree()}")


class App:
    """The window, seen the way a screen reader sees it."""

    pid = mouse = focused = None

    @classmethod
    def nodes(cls):
        """All that is there. If something vanishes during a look, the rest can
        be missing, too, so this looks again."""
        for _ in range(10):
            found, whole = cls.look()
            if found and whole:
                break
        if not found:
            raise LookupError("no window")
        return found

    @classmethod
    def look(cls):
        import gi

        gi.require_version("Atspi", "2.0")
        from gi.repository import Atspi, GLib

        found, whole = [], True

        def walk(node, depth):
            nonlocal whole
            try:
                try:
                    box = node.get_extents(Atspi.CoordType.WINDOW)
                    box = (box.x, box.y, box.width, box.height)
                except GLib.Error:
                    box = (0, 0, 0, 0)
                enabled = node.get_state_set().contains(Atspi.StateType.SENSITIVE)
                name = node.get_name() or ""
                if node.get_state_set().contains(Atspi.StateType.FOCUSED):
                    cls.focused = name  # the innermost comes last
                if not name and node.get_text_iface():
                    name = Atspi.Text.get_text(node, 0, -1)
                found.append((depth, node.get_role_name(), name, box, enabled))
                if node.get_role_name() == "entry":
                    found.append((depth + 1, "content", Atspi.Text.get_text(node, 0, -1), box, enabled))
                for index in range(node.get_child_count()):
                    if child := node.get_child_at_index(index):
                        walk(child, depth + 1)
                    else:
                        whole = False
            except GLib.Error:
                whole = False

        desktop = Atspi.get_desktop(0)
        for index in range(desktop.get_child_count()):
            app = desktop.get_child_at_index(index)
            if app and app.get_process_id() == cls.pid:
                app.clear_cache()
                walk(app, 0)
        return found, whole

    @classmethod
    def focus(cls):
        cls.focused = None
        cls.nodes()
        return cls.focused

    @classmethod
    def tree(cls):
        return "\n".join(f"{'  ' * d}{role} {name!r} {box} {on}" for d, role, name, box, on in cls.nodes())

    @classmethod
    def find(cls, role, name, left=0, enabled=None):
        """Finds by the start of the name; left skips panes further left."""
        for _, a_role, a_name, box, on in cls.nodes():
            if a_role == role and a_name.startswith(name) and box[0] >= left and box[2] > 1:
                if enabled is None or enabled == on:
                    return box
        return None

    @classmethod
    def says(cls, words):
        return any(words in name for _, _, name, _, _ in cls.nodes())

    @classmethod
    def holds(cls, text):
        """Whether an input field holds exactly this."""
        return any(role == "content" and name == text for _, role, name, _, _ in cls.nodes())

    @classmethod
    def click(cls, role, name, left=0):
        cls.press(role, name, left)
        cls.mouse.button(0)

    @classmethod
    def press(cls, role, name, left=0):
        wait(f"see {role} {name!r}", lambda: cls.find(role, name, left, True))
        time.sleep(0.4)  # let animations end, so the position is final
        x, y, width, height = cls.find(role, name, left, True)
        cls.mouse.move(x + min(width // 2, 60), y + height // 2)
        time.sleep(0.08)
        cls.mouse.button(1)
        time.sleep(0.08)


class Mouse:
    """One virtual mouse for the whole run: apps only see a pointer while one
    is plugged in."""

    def __init__(self):
        sys.path.insert(0, str(HERE))
        import vp

        self.pack, self.ms = vp.struct.pack, vp.ms
        self.wayland = vp.Conn()
        self.wayland.setup()
        manager = self.wayland.bind("zwlr_virtual_pointer_manager_v1", 1)
        self.id = self.wayland.new_id()
        self.send(manager, 0, self.pack("<II", 0, self.id))

    def send(self, target, code, payload=b""):
        self.wayland.send(target, code, payload)
        self.wayland.roundtrip()

    def move(self, x, y):
        self.send(self.id, 1, self.pack("<IIIII", self.ms(), x, y, *SCREEN))
        self.send(self.id, 4)

    def button(self, pressed, code=0x110):
        self.send(self.id, 2, self.pack("<III", self.ms(), code, pressed))
        self.send(self.id, 4)


def keys(*arguments):
    # Every call plugs in a new keyboard. Apps need a moment to notice it, and
    # another one before it goes away.
    subprocess.run(["wtype", "-s", "250", *arguments, "-s", "100"], check=True)
    time.sleep(0.2)


def replace(text):
    keys("-M", "ctrl", "a", "-m", "ctrl")
    keys("-d", "15", text)


def page(number):
    """File Tree, Folders, Devices, Activity, Conflicts, Notifications"""
    keys("-M", "ctrl", str(number), "-m", "ctrl")


def shot(directory, name):
    App.mouse.move(1190, 750)
    time.sleep(0.6)
    subprocess.run(["grim", str(directory / f"{name}.png")], check=True)


DETAILS = 511  # x of the right pane


def first_start(app, world, shots):
    """Syncthing never ran here. PATH holds nothing but stand-ins, so the app
    cannot reach the real Syncthing or its service."""
    home, stand_ins, calls = world / "new/home", world / "new/bin", world / "new/calls"
    for directory in (home, stand_ins):
        directory.mkdir(parents=True)
    environment = {name: value for name, value in os.environ.items() if not name.startswith(("ST", "XDG_CONFIG"))}
    environment |= {"HOME": str(home), "PATH": str(stand_ins), "XDG_STATE_HOME": str(home / "state")}

    def install(name, script):
        (stand_ins / name).write_text(f"#!/bin/sh\necho {name} $* >> {calls}\n{script}\n")
        (stand_ins / name).chmod(0o700)

    process = subprocess.Popen([app], env={**environment, "LC_ALL": "de_DE.UTF-8"})
    App.pid = process.pid
    wait("in the language of the system", lambda: App.says("Syncthing ist auf diesem Computer nicht installiert."))
    process.terminate()
    process.wait(5)

    process = subprocess.Popen([app], env=environment)
    App.pid = process.pid
    wait("not installed", lambda: App.says("Syncthing isn't installed on this computer."))
    wait("what it is about", lambda: App.says("Syncshell shows and controls it."))
    assert not App.find("button", "Start Syncthing"), "there is nothing to start"
    shot(shots, "0-not-installed")

    install("syncthing", "")
    install("systemctl", f"""[ "$2" = start ] || exit 0
        (/bin/sleep 3; /bin/mkdir -p {home}/state/syncthing
        /bin/cp {world}/laptop/home/config.xml {home}/state/syncthing/) >/dev/null 2>&1 &""")
    wait("never ran", lambda: App.says("Syncthing isn't running on this computer yet."))
    shot(shots, "0-first-start")
    assert not calls.exists(), "it must not start by itself"
    App.click("button", "Start Syncthing")
    wait("starting", lambda: App.says("Starting Syncthing..."))
    wait("button off", lambda: App.find("button", "Start Syncthing", enabled=False))
    keys("-k", "space")
    shot(shots, "0-starting")
    wait("connected by itself", lambda: App.find("list item", "Documents Up to Date"))
    wait("syncthing asked to start once", lambda: calls.read_text().count(" start ") == 1, 1)
    process.terminate()
    process.wait(5)


def stand_ins(world):
    """The file browser would be a real one; this only writes down what it gets."""
    place = world / "stand-ins"
    place.mkdir(exist_ok=True)
    (place / "xdg-open").write_text(f'#!/bin/sh\necho "$1" >> {world}/opened\n')
    (place / "xdg-open").chmod(0o700)
    return place


def folder(name):
    """Shows a folder's details."""
    App.click("list item", name)
    wait(f"details of {name}", lambda: App.find("heading", name, DETAILS) and App.find("button", "Edit", DETAILS))


def inside(app, world, shots):
    laptop, server, phone = (Daemon(world / name) for name in ("laptop", "server", "phone"))
    App.mouse = Mouse()
    first_start(app, world, shots)
    # The big file further down must take a few seconds.
    server.request("PATCH", "config/options", {"maxSendKbps": 3000, "limitBandwidthInLan": True})
    environment = {**os.environ, "XDG_CONFIG_HOME": str(world / "settings"),
                   "PATH": f"{stand_ins(world)}:{os.environ['PATH']}"}
    command = [app, "-config", world / "laptop/home/config.xml"]
    process = subprocess.Popen(command, env=environment)
    App.pid = process.pid

    wait("folder up to date", lambda: App.find("list item", "Documents Up to Date"))
    for role, name, left in (("state of all", "Up to Date", 0), ("state", "Up to Date", DETAILS), ("member", "server", DETAILS)):
        wait(f"readable: {role}", lambda: any(
            one[2] == name and one[1] != "list item" and one[3][0] >= left and (left or one[3][0] < 170)
            for one in App.nodes()))
    shot(shots, "1-folders")

    place = str(world / "laptop/Documents")
    wait("the end of a long path", lambda: any(
        role == "description value" and (text == place or text.startswith(".../") and place.endswith(text[3:]))
        or text == place for _, role, text, box, _ in App.nodes() if box[0] >= DETAILS))
    # Nobody clicked yet. A folder that sorts first must not slip under a click.
    archive = {**laptop.folder("Documents"), "id": "archive", "label": "Archive", "path": str(world / "archive")}
    laptop.request("POST", "config/folders", archive)
    wait("new first row", lambda: App.find("list item", "Archive"))
    wait("details stay", lambda: App.find("heading", "Documents", DETAILS))
    folder("Archive")
    laptop.request("DELETE", "config/folders/archive")
    wait("row gone", lambda: not App.find("list item", "Archive"))
    wait("no other folder takes its place", lambda: not App.find("button", "Pause", DETAILS))
    folder("Documents")

    (world / "server/Documents/note.txt").write_text("hello")
    App.click("button", "Activity")
    (world / "server/Documents/film.bin").write_bytes(os.urandom(20 << 20))
    wait("download shown", lambda: App.says(" MiB of "))
    assert App.says("film.bin"), "a screen reader must hear the name, too"
    shot(shots, "2-activity")
    wait("change shown", lambda: App.says("note.txt"))
    wait("download finished", lambda: not App.says(" MiB of "))

    # The same below the two versions of the file, for as long as it takes.
    laptop.request("PATCH", "config/options", {"maxRecvKbps": 2000, "limitBandwidthInLan": True})
    page(1)
    App.click("tree item", "Documents")
    keys("-k", "Right")
    App.click("tree item", "film.bin")
    wait("nothing on its way", lambda: App.says("Can be fetched from") and not App.find("progress bar", "Syncing"))
    (world / "server/Documents/film.bin").write_bytes(os.urandom(20 << 20))
    App.click("progress bar", "Syncing")
    wait("where the parts come from", lambda: App.says("Downloaded") and App.says("Downloading"))
    shot(shots, "2-transfer")
    laptop.request("PATCH", "config/options", {"maxRecvKbps": 0})
    wait("bar gone when all of it is here", lambda: not App.find("progress bar", "Syncing") and not App.says("Downloading"))
    App.click("tree item", "Documents")
    keys("-k", "Left")

    # Many at once must not bury the recent changes.
    laptop.request("PATCH", "config/options", {"maxRecvKbps": 200})
    page(4)
    (world / "server/Documents/many").mkdir()
    for number in range(14):
        (world / f"server/Documents/many/{number:02}.bin").write_bytes(os.urandom(600_000))
    bars = lambda: [name for _, role, name, _, _ in App.nodes() if role == "progress bar"]
    wait("ten downloads of many", lambda: App.find("button", "Show More") and len(bars()) == 10)
    wait("what moves comes first", lambda: bars()[0] != "0%" and "0%" in bars())
    shot(shots, "2-many")
    App.click("button", "Show More")
    wait("all downloads", lambda: len(bars()) > 10 and not App.find("button", "Show More"))
    laptop.request("PATCH", "config/options", {"maxRecvKbps": 0})
    wait("many finished", lambda: not bars())

    page(2)
    App.click("button", "Pause", DETAILS)
    wait("folder paused", lambda: laptop.folder("Documents")["paused"])
    wait("pause shown", lambda: App.find("list item", "Documents Paused"))
    wait("nobody can miss it", lambda: App.says("All Folders Paused"))
    wait("rescan disabled", lambda: App.find("button", "Rescan", DETAILS, enabled=False))
    keys("-k", "space")  # must hit the same button, which now says Resume
    wait("folder resumed", lambda: not laptop.folder("Documents")["paused"])
    wait("folder ready", lambda: App.find("list item", "Documents Up to Date"))
    before = laptop.get("stats/folder")["documents"]["lastScan"]
    time.sleep(1.1)
    App.click("button", "Rescan", DETAILS)
    wait("folder scanned", lambda: laptop.get("stats/folder")["documents"]["lastScan"] != before)

    page(6)
    wait("request in full", lambda: App.says("phone wants to connect") and App.find("button", "Dismiss"))
    shot(shots, "2-notifications")
    # It asks again every few seconds, sometimes at once.
    phone.request("PATCH", f"config/devices/{laptop.id}", {"paused": True})
    App.click("button", "Dismiss")
    wait("request dismissed", lambda: laptop.get("cluster/pending/devices") == {})
    wait("request gone", lambda: not App.says("phone wants to connect"))
    phone.request("PATCH", f"config/devices/{laptop.id}", {"paused": False})
    page(3)
    App.click("button", "Add")
    wait("add form", lambda: App.find("heading", "Add Device"))
    App.click("entry", "Device ID")
    keys("-k", "Escape")
    wait("Escape in a field closes the form", lambda: not App.find("heading", "Add Device"))
    wait("a request pops up", lambda: App.says("phone wants to connect"))
    App.click("button", "Close")
    wait("closed", lambda: not App.says("phone wants to connect"), 3)  # by itself it goes after 8 seconds
    page(6)
    wait("but still in the list", lambda: App.says("phone wants to connect"))
    App.click("button", "Ignore")
    wait("asked before it is for good", lambda: App.find("heading", "Ignore phone?"))
    wait("starts at the safe answer", lambda: App.focus() == "Keep Request")
    shot(shots, "3-ignore")
    keys("-k", "Return")
    App.click("button", "Add Device")
    wait("device form", lambda: App.find("heading", "Add Device"))
    shot(shots, "3-accept-device")
    App.click("button", "Add", DETAILS)
    wait("phone accepted", lambda: laptop.device("phone"))
    wait("phone shown", lambda: App.find("list item", "phone Connected"))

    App.click("list item", "server")
    # The click has hidden our hint. The system must not show its own then.
    time.sleep(0.6)
    x, y, _, height = App.find("list item", "server")
    below = lambda: subprocess.run(["grim", "-t", "ppm", "-g", f"{x + 40},{y + height + 1} 80x9", "-"], capture_output=True, check=True).stdout
    empty = below()
    for step in range(4):
        App.mouse.move(x + 60 + step, y + height // 2)
        time.sleep(0.03)
    time.sleep(1.2)
    wait("no hint of the system after a click", lambda: below() == empty, 0.1)
    App.click("button", "Pause", DETAILS)
    wait("device paused", lambda: laptop.device("server")["paused"])
    App.click("button", "Resume", DETAILS)
    wait("device resumed", lambda: not laptop.device("server")["paused"])
    App.click("button", "Rename", DETAILS)
    wait("rename form", lambda: App.find("heading", "Rename server"))
    time.sleep(0.4)
    replace("attic")
    keys("-k", "Return")
    wait("device renamed", lambda: laptop.device("attic"))
    wait("name shown", lambda: App.find("list item", "attic"))
    shot(shots, "4-devices")

    page(6)
    wait("the folder's request", lambda: App.says("wants to share"))
    App.click("button", "Dismiss")
    wait("offered folder dismissed", lambda: laptop.get("cluster/pending/folders") == {})
    # It offers it again when it reconnects, so it has to be gone in between.
    linked = lambda: laptop.get("system/connections")["connections"][server.id]["connected"]
    server.request("PATCH", f"config/devices/{laptop.id}", {"paused": True})
    wait("the server is gone", lambda: not linked())
    server.request("PATCH", f"config/devices/{laptop.id}", {"paused": False})
    wait("the folder's request again", lambda: App.says("wants to share") and laptop.get("cluster/pending/folders"), 60)
    App.click("button", "Add")
    wait("folder form", lambda: App.find("heading", "Add Folder"))
    shot(shots, "5-accept-folder")
    App.click("button", "Add", DETAILS)
    photos = wait("folder accepted", lambda: laptop.folder("Photos"))
    assert photos["id"] == "photos" and photos["path"].endswith("/Photos"), photos
    assert server.id in [one["deviceID"] for one in photos["devices"]], photos

    folder("Photos")
    App.click("button", "Edit", DETAILS)
    wait("edit form", lambda: App.find("heading", "Edit Photos"))
    time.sleep(0.4)
    replace("Pictures")
    App.click("check box", "attic")
    App.click("entry", "Search folders")
    keys("pho")
    keys("-k", "Escape")
    wait("Escape leaves the search and not the form", lambda: App.holds("Pictures") and not App.holds("pho"), 3)
    # Meanwhile somebody else shares it with the phone, which this form knows nothing about.
    laptop.request("PATCH", "config/folders/photos", {"devices": [*photos["devices"], {"deviceID": phone.id}]})
    time.sleep(1)
    App.click("button", "Save", DETAILS)
    pictures = wait("folder renamed", lambda: laptop.folder("Pictures"))
    assert {one["deviceID"] for one in pictures["devices"]} == {laptop.id, phone.id}, pictures
    # And the other way round: a form that is saved must not bring back who was removed.
    wait("shared with the phone", lambda: App.find("button", "phone", DETAILS))
    App.click("button", "Edit", DETAILS)
    wait("edit form", lambda: App.find("heading", "Edit Pictures"))
    laptop.request("PATCH", "config/folders/photos", {"devices": [{"deviceID": laptop.id}]})
    time.sleep(1)
    App.click("button", "Save", DETAILS)
    wait("saved without a change", lambda: not App.find("heading", "Edit Pictures"))
    pictures = laptop.folder("Pictures")
    assert {one["deviceID"] for one in pictures["devices"]} == {laptop.id}, pictures

    # A form that is saved without a change does not undo a rename made meanwhile.
    App.click("button", "Edit", DETAILS)
    wait("edit form again", lambda: App.find("heading", "Edit Pictures"))
    laptop.request("PATCH", "config/folders/photos", {"label": "Theirs"})
    wait("renamed elsewhere", lambda: App.find("heading", "Edit Theirs"))
    App.click("button", "Save", DETAILS)
    wait("form closed", lambda: App.find("heading", "Theirs", DETAILS))
    wait("their name stays", lambda: laptop.folder("Theirs"))
    laptop.request("PATCH", "config/folders/photos", {"label": "Pictures"})
    wait("as before", lambda: App.find("heading", "Pictures", DETAILS))

    App.click("button", "Edit", DETAILS)
    wait("edit form", lambda: App.find("heading", "Edit Pictures"))
    App.click("check box", "phone", DETAILS)
    App.click("button", "Encrypt for phone")
    wait("not without a password", lambda: App.find("button", "Save", DETAILS, enabled=False))
    keys("secret")
    App.click("button", "Show the password")
    wait("the password can be read", lambda: App.holds("secret"))
    App.click("button", "Save", DETAILS)
    wait("shared encrypted", lambda: {"secret", ""} == {one["encryptionPassword"] for one in laptop.folder("Pictures")["devices"]})
    App.click("button", "Edit", DETAILS)
    wait("the form says so", lambda: App.find("check box", "phone") and App.says("Encrypted"))
    App.click("button", "Cancel", DETAILS)
    laptop.request("PATCH", "config/folders/photos", {"devices": [{"deviceID": laptop.id}]})

    App.click("button", "Add")
    App.click("entry", "Location", DETAILS)
    replace(str(world / "laptop/Documents/inside"))
    wait("an overlap is told", lambda: App.says('This location and that of "Documents" overlap'))
    replace(str(world / "laptop/elsewhere"))
    wait("and only then", lambda: not App.says("overlap"))
    App.click("button", "Cancel", DETAILS)

    App.click("button", "Add")
    wait("add form", lambda: App.find("heading", "Add Folder"))
    time.sleep(0.4)
    keys("-d", "15", "..")
    wait("a name of dots leads nowhere else", lambda: App.holds(str(world / "laptop/home/_")))
    replace("Own")
    App.click("check box", "attic")
    App.click("button", "Add", DETAILS)
    App.mouse.button(1)  # a double click
    App.mouse.button(0)
    own = wait("folder added", lambda: laptop.folder("Own"))
    time.sleep(1)
    assert [one["label"] for one in laptop.get("config/folders")].count("Own") == 1, "a double click added it twice"
    assert own["path"] == str(world / "laptop/home/Own"), own
    kept = Path(own["path"]) / "kept.txt"
    wait("folder created", kept.parent.exists)
    kept.write_text("")

    folder("Own")
    App.click("button", "Remove", DETAILS)
    wait("question", lambda: App.find("heading", "Remove Own?"))
    shot(shots, "6-remove")
    keys("-k", "Escape")
    wait("Escape closes", lambda: not App.find("heading", "Remove Own?"))
    assert laptop.folder("Own"), "Escape must not remove"
    App.click("button", "Remove", DETAILS)
    wait("question again", lambda: App.find("heading", "Remove Own?"))
    App.click("button", "Remove Folder")
    wait("folder removed", lambda: not laptop.folder("Own"))
    assert kept.exists(), "files must stay"

    wait("row gone", lambda: not App.find("list item", "Own"))
    folder("Documents")
    App.click("entry", "Search folders")
    keys("-k", "Down")  # from here, the first arrow only enters the list
    keys("-k", "Down")
    wait("Down selects the next row", lambda: App.find("heading", "Pictures", DETAILS))
    keys("-k", "Up")
    wait("Up goes back", lambda: App.find("heading", "Documents", DETAILS))
    keys("-k", "End")
    wait("End goes to the last row", lambda: App.find("heading", "Pictures", DETAILS))
    laptop.request("POST", "config/folders", archive)
    wait("another row above", lambda: App.find("list item", "Archive"))
    wait("the row keeps the focus", lambda: App.focus().startswith("Pictures"), 2)

    def menu_of(name):
        x, y, width, height = App.find("list item", name)
        App.mouse.move(x + 60, y + height // 2)
        for pressed in (1, 0):
            App.mouse.button(pressed, 0x111)
        wait("the row's menu", lambda: App.find("menu item", "Open in Syncshell") and App.find("menu item", "Open in File Browser"))

    menu_of("Archive")
    laptop.request("DELETE", "config/folders/archive")
    wait("the other row is gone", lambda: not App.find("list item", "Archive"))
    wait("and its menu", lambda: not App.find("menu item", "Open in Syncshell"), 3)
    for close in ("Escape", "Tab", None):
        menu_of("Pictures")
        shot(shots, "6-menu")
        if close:
            keys("-k", close)
            wait(f"{close} closes the menu", lambda: not App.find("menu item", "Open in Syncshell"), 3)
    App.click("menu item", "Open in Syncshell")
    wait("its files", lambda: App.find("tree item", "Pictures") and App.find("heading", "Pictures", DETAILS))
    page(2)
    App.click("entry", "Search folders")
    keys("-k", "Up")
    keys("-k", "End")
    keys("-k", "Tab")  # the list is one stop, so this is the first button
    keys("-k", "Tab")  # and after the name comes Pause
    keys("-k", "Right")
    keys("-k", "Left")
    keys("-k", "Return")
    wait("Return hits the button of the same folder", lambda: laptop.folder("Pictures")["paused"])
    keys("-k", "space")
    wait("so does space", lambda: not laptop.folder("Pictures")["paused"])
    wait("all buttons are on again", lambda: App.find("button", "Rescan", DETAILS, enabled=True))  # Tab leaves out the others
    for _ in range(4):
        keys("-k", "Tab")
    keys("-k", "Return")
    wait("the question starts at the safe button", lambda: App.focus() == "Cancel")
    keys("-k", "Return")
    wait("which leaves it", lambda: App.find("heading", "Pictures", DETAILS))
    for _ in range(12):
        keys("-k", "Tab")
        if App.focus() in ("Menu", ""):
            break
    wait("after the last button, Tab begins again", lambda: App.focus() == "Menu", 3)
    keys("-M", "shift", "-k", "Tab", "-m", "shift")
    wait("and goes back", lambda: App.focus() not in ("Menu", ""), 3)

    App.click("button", "Devices")
    App.click("button", "Add")
    wait("add form", lambda: App.find("heading", "Add Device"))
    time.sleep(0.4)
    keys("-d", "15", "nonsense")
    App.click("button", "Add", DETAILS)
    wait("mistake explained", lambda: App.says("This is not a valid device ID"))
    wait("Add keeps the focus", lambda: App.focus() == "Add")
    keys("-k", "space")
    time.sleep(0.5)
    wait("still the same form", lambda: App.find("heading", "Add Device") and App.says("not a valid device ID"))
    shot(shots, "7-mistake")
    keys("-k", "Down")
    wait("an arrow on a button leaves the form alone", lambda: App.holds("nonsense"))
    App.click("heading", "Add Device")  # nothing has the focus now
    keys("-k", "Down")
    wait("nor does one in an empty place", lambda: App.holds("nonsense"))
    keys("?")
    wait("a dialog above the form", lambda: App.find("heading", "Keybindings"))
    keys("-k", "Escape")
    wait("dialog closed", lambda: not App.find("heading", "Keybindings"))
    wait("Escape closes only the dialog", lambda: App.holds("nonsense"), 3)
    App.click("entry", "Device ID")
    replace(laptop.id)
    App.click("button", "Add", DETAILS)
    wait("a second try after a mistake", lambda: App.says("This is the ID of this device"))
    App.click("button", "Cancel", DETAILS)
    wait("the error goes with its form", lambda: not App.says("This is the ID of this device"))
    App.click("list item", "phone")
    App.click("button", "Remove", DETAILS)
    wait("question", lambda: App.find("heading", "Remove phone?"))
    App.click("button", "Remove Device")
    wait("device removed", lambda: not laptop.device("phone"))

    # Several at once, and from one page to the other.
    page(2)
    folder("Documents")
    App.click("entry", "Search folders")
    keys("-k", "Down")
    keys("-M", "shift", "-k", "Down", "-m", "shift")
    wait("details of two folders", lambda: App.find("heading", "Documents", DETAILS) and App.find("heading", "Pictures", DETAILS))
    folder("Documents")
    App.click("button", "attic", DETAILS)
    wait("a name leads to its device", lambda: App.find("heading", "attic", DETAILS))
    wait("its folders are unfolded", lambda: App.find("button", "Documents", DETAILS))
    App.click("toggle button" if App.find("toggle button", "Shared Folders") else "button", "Shared Folders", DETAILS)
    wait("folded", lambda: not App.find("button", "Documents", DETAILS))
    App.click("button", "Back (Alt+Left)")
    wait("back at the folder", lambda: App.find("heading", "Documents", DETAILS))
    keys("-M", "alt", "-k", "Right", "-m", "alt")
    wait("and forward again", lambda: App.find("heading", "attic", DETAILS))
    App.click("list item", "laptop")
    wait("this device", lambda: App.find("heading", "laptop", DETAILS) and not App.find("button", "Remove", DETAILS))

    # From the list to the files: by the name, a double click and Return.
    page(2)
    folder("Documents")
    x, y, width, height = App.find("list item", "Documents")
    for what, at, times in (("the name", (30, 18), 1), ("a double click", (30, 44), 2)):
        App.mouse.move(x + at[0], y + at[1])
        time.sleep(0.6)
        for _ in range(times):
            App.mouse.button(1)
            App.mouse.button(0)
        wait(f"{what} leads to the files", lambda: App.find("tree item", "Documents"))
        page(2)
        wait("back in the list", lambda: App.find("list item", "Documents"))
    folder("Documents")
    keys("-M", "ctrl", "-k", "Return", "-m", "ctrl")
    wait("ctrl with Return opens the file browser", lambda: (world / "opened").exists()
         and (world / "opened").read_text() == f"{world}/laptop/Documents\n")
    keys("-k", "Return")
    wait("Return leads to the files", lambda: App.find("tree item", "Documents"))

    # The lines between the parts can be moved, and stay where they are put.
    page(2)

    def drag(x, to):
        App.mouse.move(x, 400)
        time.sleep(0.2)
        App.mouse.button(1)
        for step in range(1, 6):
            App.mouse.move(x + (to - x) * step // 5, 400)
            time.sleep(0.04)
        App.mouse.button(0)

    def left_of(role, name):
        return App.find(role, name)[0]

    before = left_of("button", "Pause All Folders")
    drag(491, 591)
    wait("a wider list", lambda: 95 <= left_of("button", "Pause All Folders") - before <= 105)
    drag(591, 1190)
    wait("the details keep their space", lambda: App.find("heading", "Documents", DETAILS)[0] < 960)
    end = App.find("button", "Add")
    edge = end[0] + end[2] + 14
    App.mouse.move(edge, 400)
    time.sleep(0.6)
    for _ in range(2):
        App.mouse.button(1)
        App.mouse.button(0)
    wait("a double click puts it back", lambda: left_of("button", "Pause All Folders") == before)

    # In a low window the logo goes before anything that is of use.
    logo = lambda: App.find("heading", "Syncshell, backend")
    for height, there in ((550, True), (525, True), (515, False), (480, False), (760, True)):
        subprocess.run(["swaymsg", f"output HEADLESS-1 resolution 1200x{height}"], check=True, stdout=subprocess.DEVNULL)
        wait(f"all buttons fit into {height}", lambda: height - 12 <= sum(App.find("button", "Open TUI")[1::2]) <= height - 8, 5)
        wait(f"{'with' if there else 'without'} the logo", lambda: bool(logo()) == there, 3)

    # The keys of nvim.
    page(2)
    keys("G")
    wait("G goes to the last row", lambda: App.focus().startswith("Pictures"))
    keys("gg")
    wait("gg to the first", lambda: App.focus().startswith("Documents"))
    keys("j")
    wait("j moves down", lambda: App.focus().startswith("Pictures"))
    keys("k")
    wait("k moves up", lambda: App.focus().startswith("Documents"))
    keys("l")
    wait("l enters the details", lambda: App.focus() == "Pause")
    keys("l")
    wait("and goes on there", lambda: App.focus() == "Rescan")
    keys("hh")
    wait("h comes back to the row", lambda: App.focus().startswith("Documents"))
    keys("h")
    wait("and goes to the page in the sidebar", lambda: App.focus() == "Folders")
    keys("/")
    time.sleep(0.2)
    keys("pic")
    wait("a slash searches", lambda: not App.find("list item", "Documents"))
    keys("-k", "Tab")  # the chosen folder is hidden, but the list keeps its stop
    wait("Tab goes to the match", lambda: App.focus().startswith("Pictures"), 3)
    keys("/")
    keys("-k", "Return")
    wait("Return goes to the match", lambda: App.focus().startswith("Pictures"))
    keys("/")
    keys("-k", "Escape")
    wait("Escape leaves the search", lambda: App.find("list item", "Documents"))
    keys("gt")
    wait("gt goes to the next page", lambda: App.find("heading", "Devices"))
    keys("-k", "g", "-k", "Shift_L", "T")  # Shift is a key, too
    wait("gT goes back", lambda: App.find("heading", "Folders"))
    keys("gt")
    wait("and gt again", lambda: App.find("heading", "Devices"))
    keys("-M", "ctrl", "o", "-m", "ctrl")
    wait("ctrl-o comes back", lambda: App.find("heading", "Folders"))
    usual = App.find("list item", "Documents")[2]
    keys("-M", "ctrl", "-k", "minus", "-m", "ctrl")
    wait("everything smaller", lambda: App.find("list item", "Documents")[2] < usual)
    keys("-M", "ctrl", "0", "-m", "ctrl")
    wait("and as usual", lambda: App.find("list item", "Documents")[2] == usual)
    keys("?")
    wait("the list of keys", lambda: App.find("heading", "Keybindings"))
    keys("-k", "Escape")

    App.click("button", "Menu")
    App.click("menu item", "Show ID")
    App.click("button", "Show the whole ID")
    wait("the whole ID", lambda: App.find("button", "Shorten the ID") and App.says(laptop.id))
    App.click("button", "Copy the whole ID")
    wait("copied", lambda: App.find("button", "Copied"))
    keys("-k", "Escape")

    App.click("button", "Menu")
    App.click("menu item", "Advanced")
    App.click("button", "Syncthing documentation")
    wait("all options in the documentation", lambda: (world / "opened").read_text().endswith("/users/config.html\n"))
    App.click("button", "Audit file in the Syncthing documentation")
    wait("one option in the documentation", lambda: "config-option-options.auditfile" in (world / "opened").read_text())
    keys("-k", "Escape")

    App.click("button", "Menu")
    App.click("menu item", "Documentation & About")
    wait("about", lambda: App.find("heading", "Documentation & About") and App.says("Development version"))
    for name, link in (("TUI", "docs/tui/"), ("Documentation", "docs/"), ("Website", "")):
        App.click("button", name)
        wait(f"{name} opens our website", lambda: (world / "opened").read_text().endswith(f"\nhttps://syncshell.io/{link}\n"))
    App.click("button", "Syncthing Docs")
    wait("and those of Syncthing", lambda: (world / "opened").read_text().endswith("\nhttps://docs.syncthing.net/\n"))
    keys("-k", "Escape")

    # The file tree, with a file of each kind.
    here = world / "laptop/Documents"
    (here / ".stignore").write_text("*.log\n")
    (here / "own.log").write_text("mine")
    (here / "sub").mkdir()
    (here / "sub/deep-inside.txt").write_text("deep")
    (here / "lost.sync-conflict-20261226-101112-ABCDEFG.txt").write_text("copy")
    laptop.request("POST", "db/scan?folder=documents")
    page(1)
    App.click("tree item", "Documents")
    keys("-k", "Right")
    wait("ignored", lambda: App.find("tree item", "own.log") and App.says("Ignored"))
    wait("conflict copy", lambda: App.says("Conflict Copy"))
    App.click("tree item", "own.log")
    wait("what ignored means", lambda: App.says("Left out by the ignore patterns, not synchronized."))
    App.click("tree item", "note.txt")
    wait("both versions", lambda: App.says("This device has the latest version."))
    shot(shots, "7-file-tree")
    keys("-M", "ctrl", "k", "-m", "ctrl")
    time.sleep(0.4)
    keys("-d", "20", "deep ins")
    wait("found", lambda: App.find("list item", "deep-inside.txt"))
    shot(shots, "7-search")
    keys("-k", "Return")
    wait("shown in the tree", lambda: App.find("tree item", "deep-inside.txt") and App.find("heading", "deep-inside.txt"))

    keys("-M", "ctrl", "k", "-m", "ctrl")
    time.sleep(0.4)
    keys("-d", "20", "deep")
    keys("-k", "Escape")
    wait("Escape closes the search for everything", lambda: not App.find("heading", "Search"), 3)

    for letter in "bc":
        (here / f"mark-{letter}").write_text("old")
    laptop.request("POST", "db/scan?folder=documents")
    keys("-M", "ctrl", "k", "-m", "ctrl")
    time.sleep(0.4)
    keys("-d", "20", "mark-")
    wait("both", lambda: App.find("list item", "mark-b") and App.find("list item", "mark-c"))
    keys("-k", "Down")
    (here / "mark-a").write_text("new")
    laptop.request("POST", "db/scan?folder=documents")
    wait("a new one comes before them", lambda: App.find("list item", "mark-a"))
    keys("-k", "Return")
    wait("the choice stayed on its file", lambda: App.find("heading", "mark-c"))
    keys("-M", "ctrl", "k", "-m", "ctrl")
    time.sleep(0.4)
    keys("mark-b", "-k", "Return")
    wait("Return waits for the search", lambda: App.find("heading", "mark-b"))

    App.click("tree item", "sub")
    App.click("entry", "Search all files")
    keys("nothing like it")
    App.click("button", "Show in Tree")
    wait("the search is left", lambda: App.find("tree item", "note.txt"))
    assert App.find("heading", "sub")
    opens = lambda: any(role == "button" and name == "Open" for _, role, name, _, _ in App.nodes())
    assert not opens(), "a directory is no file"
    shutil.rmtree(here / "sub")
    (here / "sub").write_text("now it is one")
    laptop.request("POST", "db/scan?folder=documents")
    wait("a file took its place", opens)
    App.click("entry", "Search all files")
    keys("nothing like it")
    wait("nothing found", lambda: App.says("No file has a name like this"))
    App.click("button", "Open Folder")
    wait("no file is opened as a folder", lambda: (world / "opened").read_text().rstrip().endswith("laptop/Documents"))
    keys("-k", "Escape")

    App.click("entry", "Search all files")
    keys("-k", "Escape")
    (here / "shelf").mkdir()
    (here / "shelf" / "book.txt").write_text("in it")
    laptop.request("POST", "db/scan?folder=documents")
    wait("it is scanned", lambda: App.find("tree item", "shelf"))
    App.click("entry", "Search all files")
    keys("book.txt")
    App.click("tree item", "book.txt")
    wait("its details", lambda: App.find("heading", "book.txt"))
    shutil.rmtree(here / "shelf")
    (here / "shelf").write_text("a file with the name of its directory")
    before = (world / "opened").read_text()
    App.click("button", "Open Folder")
    wait("what is above a file is never opened as one", lambda: (world / "opened").read_text() == f"{before}{here}\n")
    (here / "shelf").unlink()
    laptop.request("POST", "db/scan?folder=documents")
    App.click("entry", "Search all files")
    keys("-k", "Escape")
    wait("it is scanned to the end", lambda: App.find("tree item", "sub") and not App.find("tree item", "shelf"))

    page(5)
    App.click("button", "Rename Back")
    wait("asked first", lambda: App.find("heading", "Rename the copy back?"))
    (here / "lost.txt").write_text("it came back meanwhile")
    App.click("button", "Rename Copy")
    wait("a refusal shows, and not behind the question", lambda: App.says("A file with the original name exists")
         and not App.find("heading", "Rename the copy back?"))
    (here / "lost.txt").unlink()
    App.click("button", "Check Again")  # it may have been seen while it was there
    App.click("button", "Rename Back")
    App.click("button", "Rename Copy")
    wait("has its name back", lambda: (here / "lost.txt").exists())
    wait("no conflict left", lambda: App.says("No conflicts."))
    late = here / "late.sync-conflict-20261226-101112-ABCDEFG.txt"  # the page is open already
    late.write_text("late")
    laptop.request("POST", "db/scan?folder=documents")
    wait("a new conflict shows by itself", lambda: App.says("late.txt"))
    late.unlink()
    laptop.request("POST", "db/scan?folder=documents")
    wait("and goes by itself", lambda: App.says("No conflicts."))

    # What is wrong shows where one looks first.
    (here / "locked.txt").write_text("x")
    (here / "locked.txt").chmod(0)
    laptop.request("POST", "db/scan?folder=documents")
    App.click("button", "Needs Attention")
    wait("the reason", lambda: App.find("heading", "Needs Attention") and App.says("permission denied") and App.says("locked.txt"))
    shot(shots, "8-problems")
    keys("-k", "Escape")
    many = [here / f"locked-{number}.txt" for number in range(24)]
    for one in many:  # more than the app reads
        one.write_text("x")
        one.chmod(0)
    laptop.request("POST", "db/scan?folder=documents")
    page(2)
    folder("Documents")
    wait("all of them are counted", lambda: App.find("button", "25 files failed", DETAILS))
    for one in (here / "locked.txt", *many):
        one.chmod(0o600)
        one.unlink()
    laptop.request("POST", "db/scan?folder=documents")
    wait("all is well again", lambda: App.find("list item", "Documents Up to Date"))

    # The two buttons that overwrite files, here and on the other devices.
    def settle(button):
        page(2)
        folder("Documents")
        App.click("button", button, DETAILS)
        wait("starts at the safe answer", lambda: App.focus() == "Cancel")

    theirs, ours = world / "server/Documents/note.txt", here / "note.txt"
    kept = ours.read_text()
    laptop.request("PATCH", "config/folders/documents", {"type": "sendonly"})
    theirs.write_text("changed there")
    server.request("POST", "db/scan?folder=documents")
    settle("Override Changes")
    keys("-k", "Return")
    wait("cancelled", lambda: not App.find("heading", "Override the changes in Documents?"))
    time.sleep(1)
    assert theirs.read_text() == "changed there", "a cancelled question must change nothing"
    App.click("button", "Override Changes", DETAILS)
    wait("asked again", lambda: App.focus() == "Cancel")
    keys("-k", "Tab", "-k", "Return")
    wait("the other device has our version again", lambda: theirs.read_text() == kept)
    (here / "only-here.txt").write_text("mine")
    laptop.request("PATCH", "config/folders/documents", {"type": "receiveonly"})
    laptop.request("POST", "db/scan?folder=documents")
    settle("Revert Local Changes")
    keys("-k", "Tab", "-k", "Return")
    wait("what was only here is gone", lambda: not (here / "only-here.txt").exists())
    assert ours.read_text() == kept, "the rest stays"
    laptop.request("PATCH", "config/folders/documents", {"type": "sendreceive"})
    wait("nothing left to settle", lambda: App.find("list item", "Documents Up to Date"))

    page(2)
    folder("Documents")
    App.click("button", "Files", DETAILS)
    wait("the files behind the button", lambda: App.find("tree item", "Documents"))
    App.click("button", "Open Web UI")
    wait("the web ui opens", lambda: (world / "opened").read_text().splitlines()[-1] == laptop.url.removesuffix("/rest/"))

    # All at once.
    def all_of(kind):  # without this device
        return [one["paused"] for one in laptop.get(f"config/{kind}") if one.get("deviceID") != laptop.id]

    page(2)
    App.click("button", "Pause All Folders")
    wait("all folders paused", lambda: all(all_of("folders")))
    App.click("button", "Resume All Folders")
    wait("all folders resumed", lambda: not any(all_of("folders")))
    wait("folders are ready", lambda: App.find("list item", "Documents Up to Date"))
    before = laptop.get("stats/folder")["documents"]["lastScan"]
    time.sleep(1.1)  # it counts in seconds
    App.click("button", "Rescan All Folders")
    wait("all folders scanned", lambda: laptop.get("stats/folder")["documents"]["lastScan"] != before)
    page(3)
    App.click("button", "Pause All Devices")
    wait("all devices paused", lambda: all(all_of("devices")))
    App.click("button", "Resume All Devices")
    wait("all devices resumed", lambda: not any(all_of("devices")))

    # A question for good, and errors of Syncthing.
    page(6)
    App.click("button", "Ignore")
    wait("asked again before it is for good", lambda: App.find("heading", "Ignore phone?"))
    App.click("button", "Ignore Device")
    wait("device ignored", lambda: [one["deviceID"] for one in laptop.get("config")["remoteIgnoredDevices"]] == [phone.id])
    laptop.request("POST", "system/error", "the disk is on fire")
    laptop.request("PATCH", "config/options", {"maxSendKbps": 1})  # an error is no event, this is one
    wait("an error of Syncthing", lambda: App.says("the disk is on fire"))
    App.click("button", "Dismiss All Errors")
    wait("errors dismissed", lambda: not laptop.get("system/error")["errors"])
    wait("and gone", lambda: not App.says("the disk is on fire"), 3)

    menu = "toggle button" if App.find("toggle button", "Menu") else "button"
    App.click(menu, "Menu")
    App.click("menu item", "Advanced")
    wait("advanced", lambda: App.find("heading", "Advanced") and App.says("Wrong values here can stop syncing."))
    App.click("combo box", "Part")
    keys("-k", "Down", "-k", "Down", "-k", "Down", "-k", "Return")
    wait("a folder's part", lambda: App.find("entry", "Copiers"))
    assert not App.find("entry", "Id"), "another ID would make a second folder"
    App.click("combo box", "Part")
    keys("-k", "Home", "-k", "Return")
    App.click("entry", "Connection limit max")
    replace("77")
    App.click("button", "Save")
    wait("advanced setting saved", lambda: laptop.get("config/options")["connectionLimitMax"] == 77)
    App.click(menu, "Menu")
    App.click("menu item", "Settings")
    wait("settings", lambda: App.find("heading", "Settings"))
    App.click("combo box", "Unit")
    keys("-k", "End", "-k", "Return")
    App.click("page tab", "Connections")
    App.click("check box", "Relaying")
    App.click("page tab", "Access")
    App.click("entry", "User")
    keys("-d", "15", "ilse")
    App.click("button", "Save")
    wait("setting saved", lambda: laptop.get("config/options")["relaysEnabled"])
    wait("unit saved", lambda: laptop.get("config/options")["minHomeDiskFree"]["unit"] == "TB")
    wait("text setting saved", lambda: laptop.get("config/gui")["user"] == "ilse")

    # A letter that is typed and deleted again leaves the password as it is.
    # Syncthing's web access starts again after the change before.
    wait("its web access is back", lambda: laptop.request("PATCH", "config/gui", {"password": "geheim"}) or True)
    wait("a password", lambda: laptop.get("config/gui")["password"].startswith("$2"))
    password = laptop.get("config/gui")["password"]
    wait("connected again", lambda: not App.says("This is the last known state"))
    App.click(menu, "Menu")
    App.click("menu item", "Settings")
    App.click("check box", "Open the Web UI")
    App.click("page tab", "Access")
    App.click("password text", "Password")
    keys("x", "-k", "BackSpace")
    keys("-M", "ctrl", "o", "-m", "ctrl")  # must not turn the page behind it
    App.click("button", "Save")
    wait("the other setting saved", lambda: laptop.get("config/options")["startBrowser"])
    assert laptop.get("config/gui")["password"] == password, "the password is gone"
    wait("the page behind is the same", lambda: App.find("heading", "Notifications"))
    # Numbers and lists as a person types them, letter by letter, and slower than
    # the app gets news. Meanwhile somebody else changes the unit.
    App.click(menu, "Menu")
    App.click("menu item", "Settings")
    App.click("entry", "Minimum free disk space")
    laptop.request("PATCH", "config/options", {"minHomeDiskFree": {"value": 5, "unit": "GB"}})
    replace("2.75")
    wait("a decimal number stays as typed", lambda: App.holds("2.75"), 2)
    App.click("page tab", "Connections")
    App.click("entry", "Global discovery servers")
    replace("default https://127.0.0.1:2")  # a space is enough
    time.sleep(3.5)
    keys("-d", "15", "2")
    wait("so does a list", lambda: App.holds("default https://127.0.0.1:22"), 2)
    App.mouse.move(30, 740)
    App.mouse.button(1)
    App.mouse.button(0)
    time.sleep(0.5)
    wait("a click beside typed settings keeps them", lambda: App.holds("default, https://127.0.0.1:22"), 2)
    App.click("button", "Save")
    wait("a unit of somebody else is shown first", lambda: App.says("Somebody else has changed this meanwhile") and App.find("entry", "Minimum free disk space"))
    App.click("button", "Save")
    wait("list saved", lambda: laptop.get("config/options")["globalAnnounceServers"] == ["default", "https://127.0.0.1:22"])
    wait("number saved, and not the old unit", lambda: laptop.get("config/options")["minHomeDiskFree"] == {"value": 2.75, "unit": "GB"})

    App.click(menu, "Menu")
    App.click("menu item", "Settings")
    App.click("page tab", "Connections")
    App.click("entry", "Outgoing limit")
    replace("3.5")
    keys("-k", "Tab")
    wait("a wrong number stays, and cannot be saved", lambda: App.holds("3.5") and App.find("button", "Save", enabled=False), 3)
    laptop.request("PATCH", "config/options", {"maxSendKbps": 4242})  # somebody else, meanwhile
    App.click("page tab", "General")
    time.sleep(0.5)
    assert App.holds("3.5"), "it would be lost with its tab"
    App.click("check box", "Limit in the local network, too")  # nothing moves under the mouse
    old = laptop.get("config/options")
    App.click("button", "Save")
    time.sleep(0.5)
    assert laptop.get("config/options") == old, "saved beside a wrong number"
    App.click("entry", "Outgoing limit")
    replace("77")
    App.click("page tab", "General")
    App.click("check box", "Open the Web UI when Syncthing starts")
    App.click("button", "Save")
    wait("the other setting saved, too", lambda: laptop.get("config/options")["startBrowser"] != old["startBrowser"])
    now = laptop.get("config/options")
    assert now["maxSendKbps"] == 77 and now["limitBandwidthInLan"] != old["limitBandwidthInLan"], "the rest"

    # Syncthing takes the first part and refuses the second one: a password has at most 72 letters.
    App.click(menu, "Menu")
    App.click("menu item", "Settings")
    App.click("page tab", "Connections")
    App.click("entry", "Incoming limit")
    replace("1234")
    App.click("page tab", "Access")
    App.click("password text", "Password")
    keys("-d", "5", "x" * 80)
    App.click("button", "Save")
    wait("a partly saved change says what was saved", lambda: App.says("Saved: Connections. Not saved: Access."))
    assert laptop.get("config/options")["maxRecvKbps"] == 1234
    keys("-k", "Escape")
    wait("settings left", lambda: not App.find("heading", "Settings"))

    # A slow answer comes when something else is open already.
    def freeze(signal):
        subprocess.run(["pkill", signal, "-f", f"serve --home {world}/laptop/home"], check=True)

    App.click(menu, "Menu")
    App.click("menu item", "Settings")
    App.click("page tab", "Connections")
    App.click("entry", "Incoming limit")
    replace("4321")
    freeze("-STOP")
    App.click("button", "Save")
    keys("-k", "Escape")
    App.click(menu, "Menu")
    App.click("menu item", "Restart")
    wait("another question", lambda: App.find("heading", "Restart Syncthing?"))
    freeze("-CONT")
    wait("saved behind it", lambda: laptop.get("config/options")["maxRecvKbps"] == 4321)
    time.sleep(1)
    wait("the question stays until it is answered", lambda: App.find("heading", "Restart Syncthing?"), 1)
    keys("-k", "Return")
    wait("answered", lambda: not App.find("heading", "Restart Syncthing?"))

    App.click(menu, "Menu")
    App.click("menu item", "Settings")
    App.click("page tab", "Web UI")
    wait("a choice of web uis", lambda: App.find("combo box", "Web UI to open"))
    # To an address of one's own, and back.
    kept = world / "settings/syncshell-gui/settings.json"
    App.click("combo box", "Web UI to open")
    keys("-k", "End", "-k", "Return")
    App.click("entry", "Address of the Web UI")
    replace(laptop.url)
    App.click("button", "Save")
    wait("address of the web ui saved", lambda: "/rest" in kept.read_text())
    App.click(menu, "Menu")
    App.click("menu item", "Settings")
    App.click("page tab", "Web UI")
    App.click("combo box", "Web UI to open")
    keys("-k", "Home", "-k", "Return")
    App.click("button", "Save")
    wait("back to the web ui of Syncthing", lambda: "/rest" not in kept.read_text())
    App.click(menu, "Menu")
    App.click("menu item", "Settings")

    App.click("page tab", "TUI")
    App.click("entry", "Command to open a TUI")
    replace("/nowhere/tui")
    wait("a wrong path is told", lambda: App.says("There is no file /nowhere/tui"))
    wait("and cannot be saved", lambda: App.find("button", "Save", enabled=False))
    # Leaving the tab while the last letter is still being checked.
    keys("x", "-M", "shift", "-k", "Tab", "-k", "Tab", "-m", "shift", "-k", "Return")
    wait("another tab", lambda: App.find("combo box", "Web UI to open"))
    wait("an unfinished check does not block Save", lambda: App.find("button", "Save", enabled=True), 3)
    App.click("page tab", "General")
    App.click("entry", "Minimum free disk space")
    replace("9")
    App.click("button", "Save")
    wait("but a wrong path is still refused", lambda: App.says("There is no file /nowhere/tuix"))
    assert laptop.get("config/options")["minHomeDiskFree"]["value"] == 2.75, "saved before the refusal"
    App.click("page tab", "TUI")
    App.click("entry", "Command to open a TUI")
    replace("")
    keys("-k", "BackSpace")
    App.click("button", "Save")
    wait("without a path the button is off", lambda: App.find("button", "Open TUI", enabled=False))
    def choose(steps, menu_name, settings, choice, save):
        App.click(menu, menu_name)
        App.click("menu item", settings)
        App.click("combo box", choice)
        keys(*steps, "-k", "Return")
        App.click("button", save)

    choose(["-k", "Home", *["-k", "Down"] * 5], "Menu", "Settings", "Language", "Save")
    wait("the window speaks German", lambda: App.find("button", "Geräte") and App.find("button", "Web UI öffnen"))
    choose(["-k", "Down", "-k", "Down"], "Menü", "Einstellungen", "Sprache", "Speichern")
    wait("and French", lambda: App.find("button", "Appareils"))
    App.click(menu, "Menu")
    App.click("menu item", "Paramètres")
    App.click("button", "Signaler une erreur")
    wait("where mistakes are reported", lambda: (world / "opened").read_text().endswith("/syncshell-gui/issues\n"))
    keys("-k", "Escape")
    choose(["-k", "Home"], "Menu", "Paramètres", "Langue", "Enregistrer")
    wait("and that of the system again", lambda: App.find("button", "Devices") and '"language"' not in kept.read_text())

    def ground():
        return tuple(subprocess.run(["grim", "-t", "ppm", "-g", "700,700 1x1", "-"], capture_output=True, check=True).stdout[-3:])

    before, light, dark = ground(), (255, 255, 255), (0x18, 0x1a, 0x20)
    choose(["-k", "Home", "-k", "Down"], "Menu", "Settings", "Appearance", "Save")
    wait("light", lambda: ground() == light)
    choose(["-k", "Home"], "Menu", "Settings", "Appearance", "Save")
    wait("as the desktop again", lambda: ground() == before and '"appearance"' not in kept.read_text())
    choose(["-k", "End"], "Menu", "Settings", "Appearance", "Save")
    wait("dark", lambda: ground() == dark)

    App.click(menu, "Menu")
    App.click("menu item", "Logs")
    wait("logs", lambda: App.find("heading", "Logs") and App.says("Ready to synchronize"))
    keys("-k", "Escape")

    for number in range(30):
        (world / f"server/Documents/many-{number}.txt").write_text("hello")
    page(4)
    wait("many changes", lambda: App.find("button", "many-"))
    keys("-k", "Next")
    wait("Page Down scrolls", lambda: App.find("heading", "Activity")[1] < 0)
    page(2)

    App.click(menu, "Menu")
    App.click("menu item", "Shut Down")
    wait("asked before it stops", lambda: App.focus() == "Cancel")
    App.click("button", "Shut Down")

    def stopped(daemon):
        try:
            return not daemon.get("system/ping")
        except OSError:
            return True

    wait("Syncthing stopped", lambda: stopped(laptop))
    wait("loss shown", lambda: App.says("This is the last known state"))
    folder("Documents")
    wait("actions disabled", lambda: App.find("button", "Pause", DETAILS, enabled=False))
    shot(shots, "9-offline")
    App.click(menu, "Menu")
    wait("the menu starts at what works offline", lambda: App.focus() == "Documentation & About", 3)
    keys("-k", "Down")
    wait("and stays there", lambda: App.focus() == "Documentation & About", 3)
    keys("-k", "Escape")
    wait("escape closes the menu", lambda: App.find("heading", "Documents") and not App.find("menu item", "Settings"))

    assert process.poll() is None, "the app must still run"
    process.terminate()
    process.wait(5)
    process = subprocess.Popen(command, env=environment)
    App.pid = process.pid
    wait("opened without syncthing", lambda: App.says("Syncthing does not answer. Trying again."))
    assert not App.says("No folders yet") and not App.says("Add a folder"), "it knows nothing about folders"
    assert ground() == dark, "it starts as it was chosen"
    process.terminate()
    process.wait(5)
    print("PASS", Path(app).name)


def main():
    if os.environ.get("PRIVATE_DESKTOP"):
        app, world, shots = sys.argv[1:]
        return inside(app, Path(world), Path(shots))
    app = Path(sys.argv[1]).resolve()
    temporary = Path(tempfile.mkdtemp(prefix="syncshell-gui-"))
    shots = Path(sys.argv[2] if len(sys.argv) > 2 else temporary / "shots").resolve()
    shots.mkdir(parents=True, exist_ok=True)
    world = temporary / "world"
    port = os.environ.get("PORT") or "18710"  # so that several can run at once
    fixture = subprocess.Popen(
        [app.with_name("fixture"), "-root", world, "-port", port], stdout=subprocess.PIPE, text=True)
    try:
        if not fixture.stdout.readline():
            raise SystemExit("the fixture did not start")
        command = [HERE / "headless.sh", temporary / "desktop", sys.executable, "-I", __file__, app, world, shots]
        code = subprocess.run(command).returncode
    finally:
        fixture.terminate()
        fixture.wait(20)
    for one in (world, temporary / "desktop"):  # about 36 MB, and the pictures stay
        shutil.rmtree(one, ignore_errors=True)
    if not any(temporary.iterdir()):
        temporary.rmdir()
    print("screenshots:", shots)
    sys.exit(code)


if __name__ == "__main__":
    main()
