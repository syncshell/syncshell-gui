#!/usr/bin/env python3
# Copyright (C) 2026 The Syncshell Authors.
# SPDX-License-Identifier: MIT
"""Makes light pictures of the app in a window of Windows, with the data of shots.py.

usage: shots_windows.py <app.exe> <directory for the pictures>
fixture.exe has to lie beside the app, and syncthing.exe in the PATH. Needs Pillow.
"""

import ctypes
import json
import os
import subprocess
import sys
import time
from ctypes import wintypes
from pathlib import Path

from PIL import Image, ImageDraw, ImageGrab

sys.path.insert(0, str(Path(__file__).resolve().parent))
import shots  # noqa: E402

user32, dwm = ctypes.WinDLL("user32"), ctypes.WinDLL("dwmapi")
user32.SetProcessDPIAware()
SIZE = 1200, 760
CTRL = 0x11


def until(what, check, seconds=60):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if check():
            return print("ok  ", what, flush=True)
        time.sleep(0.3)
    raise SystemExit(f"FAIL {what}")


def page(number):
    for code, up in ((CTRL, 0), (0x30 + number, 0), (0x30 + number, 2), (CTRL, 2)):
        user32.keybd_event(code, 0, up, 0)
        time.sleep(0.05)
    time.sleep(1.5)


def shot(window, path):
    frame = wintypes.RECT()
    dwm.DwmGetWindowAttribute(window, 9, ctypes.byref(frame), ctypes.sizeof(frame))  # without the shadow
    # Its outermost line lets the desktop through.
    picture = ImageGrab.grab((frame.left + 1, frame.top + 1, frame.right - 1, frame.bottom - 1)).convert("RGBA")
    # What is behind the round corners does not belong to the window.
    mask = Image.new("L", [side * 4 for side in picture.size])
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, mask.width - 1, mask.height - 1), 8 * 4, fill=255)
    picture.putalpha(mask.resize(picture.size, Image.LANCZOS))
    picture.save(path)
    print("    ", path, picture.size, flush=True)


def start(app, world, appearance):
    """Opens the app in this look, at its place, and returns it with its window."""
    settings = Path(os.environ["APPDATA"], "syncshell-gui/settings.json")
    settings.parent.mkdir(exist_ok=True)
    settings.write_text(json.dumps({"tui": "syncshell-tui", "appearance": appearance}))
    process = subprocess.Popen([app, "-config", world / "laptop/home/config.xml"])
    until("the window", lambda: user32.FindWindowW(None, "Syncshell"))
    window = user32.FindWindowW(None, "Syncshell")
    user32.SetWindowPos(window, 0, 40, 40, *SIZE, 0)
    user32.SetForegroundWindow(window)
    user32.SetCursorPos(1900, 1000)
    return process, window


def main():
    app, to = Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve()
    to.mkdir(parents=True, exist_ok=True)
    world = Path("C:/demo")
    fixture = subprocess.Popen([app.with_name("fixture.exe"), "-root", world, "-port", "18950"], stdout=subprocess.PIPE, text=True)
    if not fixture.stdout.readline():
        raise SystemExit("the fixture did not start")
    laptop, server, both = shots.fill(world)
    for scan in (world / "laptop/Scans").iterdir():  # here, a mode does not keep anybody out
        scan.chmod(0o600)
        os.utime(scan, (1, 1))  # or it would not be read again
        subprocess.run(["icacls", str(scan), "/deny", "*S-1-1-0:(R)"], check=True, stdout=subprocess.DEVNULL)
    laptop.request("POST", "db/scan?folder=scans")

    process, window = start(app, world, "light")
    until("the requests", lambda: laptop.get("cluster/pending/devices") and laptop.get("cluster/pending/folders"))
    time.sleep(20)  # the messages in the corner go

    for number, name in ((6, "notifications"), (5, "conflicts"), (2, "folders")):
        page(number)
        shot(window, to / f"{name}.png")
    laptop.request("PATCH", "config/options", {"maxRecvKbps": 2500, "limitBandwidthInLan": True})
    laptop.request("POST", "config/folders", {"id": "films", "label": "Films", "path": str(world / "laptop/Films"), "devices": both[:2]})
    for name, size in (("Trailer.mkv", 700_000), ("Holiday 2026.mkv", 60 << 20)):
        shots.write(world / "server/Films" / name, size)
    server.request("POST", "config/folders", {"id": "films", "label": "Films", "path": str(world / "server/Films"), "devices": both[:2]})
    page(4)
    until("a download", lambda: 0 < laptop.get("db/status?folder=films")["inSyncBytes"] or laptop.get("db/status?folder=films")["state"] == "syncing")
    time.sleep(6)
    shot(window, to / "activity.png")
    assert process.poll() is None, "the app has stopped"
    process.terminate()
    process.wait(10)

    process, window = start(app, world, "dark")  # also the bar at the top, which is the system's
    time.sleep(10)
    shot(window, to / "dark.png")
    process.terminate()
    fixture.terminate()


if __name__ == "__main__":
    main()
