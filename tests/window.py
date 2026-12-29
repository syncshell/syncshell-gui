#!/usr/bin/env python3
# Copyright (C) 2026 The Syncshell Authors.
# SPDX-License-Identifier: MIT
"""Uses the real window at random: clicks and keys, with throwaway Syncthings
behind it and no network. Slower than random use in a browser, but it is the
engine that the app has.

usage: window.py <app> [seconds] [seed]
"""

import os
import random
import re
import shutil
import subprocess
import sys
import tempfile
import time
from collections import Counter
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
from gui import App, Daemon, Mouse, keys, page, stand_ins, wait  # noqa: E402

# Ending Syncthing would end the run.
BLOCKED = ("Shut Down", "Restart")
ROLES = {"button": 4, "toggle button": 2, "list item": 2, "tree item": 1, "menu item": 4, "page tab": 3, "check box": 3, "entry": 2,
         "combo box": 1}
KEYS = ([["-k", one] for one in ("Escape", "Return", "Tab", "Down", "Up", "Left", "Right", "Home", "End", "Next", "Prior", "space")]
        + [[one] for one in ("j", "k", "h", "l", "G", "gg", "gt", "gT", "/", "?", "a name")]
        + [["-M", "ctrl", one, "-m", "ctrl"] for one in ("1", "2", "3", "4", "5", "6", "b", "k", "o", "i")]
        + [["-M", "shift", "-k", one, "-m", "shift"] for one in ("Tab", "Down")])


def inside(app, world, seconds, seed):
    chance, used = random.Random(seed), Counter()
    App.mouse = Mouse()
    environment = {**os.environ, "XDG_CONFIG_HOME": str(world / "settings"), "PATH": f"{stand_ins(world)}:{os.environ['PATH']}"}
    process = subprocess.Popen([app, "-config", world / "laptop/home/config.xml"], env=environment)
    App.pid = process.pid
    laptop = Daemon(world / "laptop")
    wait("the window", lambda: App.find("list item", "Documents"))
    steps, end = [], time.monotonic() + seconds

    def broken(why):
        raise SystemExit(f"FAIL {why}\nseed {seed}, the last steps:\n" + "\n".join(steps[-12:]) + f"\n{App.tree()}")

    while time.monotonic() < end:
        nodes = App.nodes()
        if chance.random() < 0.3:
            what = chance.choice(KEYS)
            steps.append("keys " + " ".join(what))
            used["keys"] += 1
            keys(*what)
        else:
            targets = [one for one in nodes if one[1] in ROLES and one[4] and one[3][2] > 1 and 0 <= one[3][1] < 750
                       and 0 <= one[3][0] < 1190 and one[2] not in BLOCKED]
            if not targets:
                broken("nothing can be clicked")
            # The rarest first, or most clicks would go to the longest list.
            rare = min(used[one[1], one[2][:20]] for one in targets)
            target = chance.choices(targets, [ROLES[one[1]] * (6 if used[one[1], one[2][:20]] == rare else 1) for one in targets])[0]
            _, role, name, (x, y, width, height), _ = target
            steps.append(f"click {role} {name[:60]!r}")
            used[role, name[:20]] += 1
            App.mouse.move(min(1195, x + width // 2), min(755, y + height // 2))
            time.sleep(0.05)
            button = 0x111 if role == "list item" and chance.random() < 0.3 else 0x110  # its menu
            App.mouse.button(1, button)
            App.mouse.button(0, button)
            time.sleep(0.1)
        if process.poll() is not None:
            print("\n".join(steps[-12:]))
            raise SystemExit(f"FAIL the app ended with {process.returncode}")
        for _, role, name, (_, y, _, height), _ in App.nodes():
            if role == "menu item" and y + height > 760:
                broken(f"the menu ends below the window: {name!r}")
            if found := re.search(r"\bundefined\b|\bNaN\b|\[object ", name):
                broken(f"{found[0]!r} is on the screen: {name[:100]!r}")

    # It has to come back from wherever it is, and show what is there.
    for _ in range(3):
        keys("-k", "Escape")
    keys("-M", "ctrl", "k", "-m", "ctrl")
    wait("the search for everything", lambda: App.find("heading", "Search"))
    keys("x")
    keys("-k", "Escape")
    wait("Escape leaves it", lambda: not App.find("heading", "Search"))
    page(2)
    wait("the list of folders", lambda: App.find("heading", "Folders"))
    laptop = Daemon(world / "laptop")  # a click can have changed how to reach it
    # A window that has stopped listening would still look right.
    wait("connected", lambda: not App.says("This is the last known state"))
    for one in laptop.get("config/folders")[:1]:
        laptop.request("PATCH", f"config/folders/{one['id']}", {"label": "At the end"})
        wait("news arrive", lambda: App.find("list item", "At the end"))
    laptop.request("POST", "config/folders", {"id": "last", "label": "Last one", "path": str(world / "laptop/last")})
    wait("a new folder, too", lambda: App.find("list item", "Last one"))

    def names():
        listed = {re.sub(r"\s+", " ", name) for _, role, name, _, _ in App.nodes() if role == "list item"}
        there = [one["label"] or one["id"] for one in laptop.get("config/folders")]
        return len(listed) == len(there) and all(any(one.startswith(name) for one in listed) for name in there)

    wait("it shows what Syncthing has", names)
    process.terminate()
    process.wait(5)
    print(f"PASS {len(steps)} steps, {len(used)} different ones, seed {seed}")


def main():
    if os.environ.get("PRIVATE_DESKTOP"):
        app, world, seconds, seed = sys.argv[1:]
        return inside(app, Path(world), float(seconds), int(seed))
    app = Path(sys.argv[1]).resolve()
    seconds, seed = (sys.argv + ["60"])[2] if len(sys.argv) > 2 else "60", sys.argv[3] if len(sys.argv) > 3 else str(random.randrange(10**6))
    if not os.environ.get("NO_NETWORK"):  # discovery can be switched on by a click
        os.execvp("bwrap", ["bwrap", "--dev-bind", "/", "/", "--unshare-net", "--die-with-parent", "--setenv", "NO_NETWORK", "1",
                            sys.executable, "-I", __file__, str(app), seconds, seed])
    temporary = Path(tempfile.mkdtemp(prefix="window-"))
    fixture = subprocess.Popen([app.with_name("fixture"), "-root", temporary / "world", "-port", "18720"], stdout=subprocess.PIPE, text=True)
    code = 1
    try:
        fixture.stdout.readline()
        code = subprocess.run([HERE / "headless.sh", temporary / "desktop", sys.executable, "-I", __file__, app, temporary / "world", seconds, seed]).returncode
    finally:
        fixture.terminate()
        fixture.wait(20)
        shutil.rmtree(temporary, ignore_errors=True)
    sys.exit(code)


if __name__ == "__main__":
    main()
