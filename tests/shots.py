#!/usr/bin/env python3
# Copyright (C) 2026 The Syncshell Authors.
# SPDX-License-Identifier: MPL-2.0
"""Makes the pictures of the README: the six pages with invented data.

usage: shots.py <app> <new directory for the pictures> [omarchy theme]
The fixture has to lie beside the app.
"""

import os
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
from gui import DETAILS, App, Daemon, Mouse, keys, wait  # noqa: E402
from many import device_id  # noqa: E402


def write(path, size):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(os.urandom(size))


def fill(world):
    """Something of everything: older, missing, ignored, failed, in conflict."""
    laptop, server = Daemon(world / "laptop"), Daemon(world / "server")
    here, there = world / "laptop/Documents", world / "server/Documents"
    both = [{"deviceID": laptop.id}, {"deviceID": server.id}]
    for name in ("studio", "Mia's phone", "NAS"):  # they never connect
        both.append({"deviceID": device_id(name)})
        laptop.request("POST", "config/devices", {"deviceID": device_id(name), "name": name})
    for number, name in enumerate(("Camera", "Music", "Recipes", "Taxes 2026", "Thesis", "Ünïcödé", "Фотографии", "家族の写真", "🎄 Weihnachten")):
        path = world / f"laptop/more/{number}"
        for file in range(number * 7 % 11 + 2):
            write(path / f"IMG_{1000 + number * 90 + file}.jpg", 3000 * (number + file + 1))
        laptop.request("POST", "config/folders", {"id": f"more-{number}", "label": name, "path": str(path),
                                                  "devices": both[: 2 + number % 4]})
        server.request("POST", "config/folders", {"id": f"more-{number}", "label": name, "path": str(world / f"server/more/{number}"),
                                                  "devices": both[:2]})
    (here / ".stignore").write_text("*.log\nbuild\n")
    for name, size in (("Reports/2026/january.pdf", 81000), ("Reports/2026/february.pdf", 64000), ("Reports/summary.md", 2100),
                       ("Letter.odt", 5000), ("Holiday plan.txt", 1200), ("Budget.ods", 9000), ("build/main.o", 7000),
                       ("debug.log", 3000), ("Budget.sync-conflict-20261226-101112-ABCDEFG.ods", 8000),
                       ("Guests.sync-conflict-20261224-093000-ABCDEFG.txt", 400)):
        write(here / name, size)
    laptop.request("POST", "db/scan?folder=documents")
    wait("all of it there", lambda: (there / "Reports/2026/february.pdf").exists() and (there / "Budget.ods").exists())
    laptop.request("PATCH", "config/folders/documents", {"type": "sendonly", "devices": both[:4]})
    time.sleep(2)
    for name, size in (("Letter.odt", 7000), ("Reports/2026/march.pdf", 4000), ("New idea.md", 900)):
        write(there / name, size)
    server.request("POST", "db/scan?folder=documents")
    scans = world / "laptop/Scans"
    for name in ("passport.pdf", "contract.pdf"):
        write(scans / name, 2000)
        (scans / name).chmod(0)
    laptop.request("POST", "config/folders", {"id": "scans", "label": "Scans", "path": str(scans), "devices": both[:2]})
    return laptop, server, both


def inside(app, world, shots, theme):
    laptop, server, both = fill(world)
    home = world / "home"
    colors = home / ".local/state/omarchy/current/theme"
    colors.mkdir(parents=True)
    shutil.copy(f"/usr/share/omarchy/themes/{theme}/colors.toml", colors)
    App.mouse = Mouse()
    process = subprocess.Popen([app, "-config", world / "laptop/home/config.xml"], env={**os.environ, "HOME": str(home)})
    App.pid = process.pid
    wait("out of sync", lambda: App.find("list item", "Documents Out of Sync"))
    wait("failed", lambda: App.find("list item", "Scans Failed Items"))

    def page(number):
        keys("-M", "ctrl", str(number), "-m", "ctrl")
        App.mouse.move(700, 755)  # nothing there reacts
        time.sleep(0.6)

    def shot(name):
        time.sleep(0.5)
        subprocess.run(["grim", str(shots / f"{name}.png")], check=True)

    page(6)
    wait("requests", lambda: App.says("phone wants to connect") and App.says("wants to share"))
    shot("notifications")
    page(1)
    App.click("tree item", "Documents")
    keys("-k", "Right")
    App.click("tree item", "Letter.odt")
    wait("both versions", lambda: App.says("Can be fetched from"))
    page(1)
    shot("file-tree")
    page(5)
    wait("conflicts", lambda: App.find("button", "Rename Back"))
    shot("conflicts")
    page(2)
    App.click("entry", "Search folders")
    wait("documents", lambda: App.find("heading", "Documents", DETAILS) or keys("-k", "Down") or time.sleep(0.2))
    page(2)
    shot("folders")
    page(3)
    App.click("list item", "server")
    App.click("toggle button" if App.find("toggle button", "Shared Folders") else "button", "Shared Folders", DETAILS)
    page(3)
    shot("devices")
    laptop.request("PATCH", "config/options", {"maxRecvKbps": 2500, "limitBandwidthInLan": True})
    laptop.request("POST", "config/folders", {"id": "films", "label": "Films", "path": str(world / "laptop/Films"), "devices": both[:2]})
    films = world / "server/Films"
    for name, size in (("Trailer.mkv", 700_000), ("Holiday 2026.mkv", 60 << 20)):
        write(films / name, size)
    server.request("POST", "config/folders", {"id": "films", "label": "Films", "path": str(films), "devices": both[:2]})
    page(4)
    wait("a download", lambda: App.says(" MiB of "))
    time.sleep(6)
    shot("activity")
    process.terminate()
    process.wait(5)


def main():
    if os.environ.get("PRIVATE_DESKTOP"):
        app, world, shots, theme = sys.argv[1:]
        return inside(app, Path(world), Path(shots), theme)
    app, shots = Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve()
    theme = sys.argv[3] if len(sys.argv) > 3 else "nord"
    shots.mkdir(parents=True, exist_ok=True)
    temporary = Path(tempfile.gettempdir(), "demo")  # the pictures show it
    temporary.mkdir()
    fixture = subprocess.Popen([app.with_name("fixture"), "-root", temporary / "home", "-port", "18950"],
                               stdout=subprocess.PIPE, text=True)
    try:
        if not fixture.stdout.readline():
            raise SystemExit("the fixture did not start")
        command = [HERE / "headless.sh", temporary / "desktop", sys.executable, "-I", __file__, app, temporary / "home", shots, theme]
        code = subprocess.run(command).returncode
    finally:
        fixture.terminate()
        fixture.wait(20)
    shutil.rmtree(temporary)
    sys.exit(code)


if __name__ == "__main__":
    main()
