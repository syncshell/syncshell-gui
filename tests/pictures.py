#!/usr/bin/env python3
# Copyright (C) 2026 The Syncshell Authors.
# SPDX-License-Identifier: MIT
"""Pictures of every page, dialog and form with recorded data. So they are the
same each time, and a difference comes from the page.

usage: pictures.py record <replay> <world.json>
       pictures.py take <replay> <world.json> <new directory> [language]
       pictures.py compare <directory> <directory>
The fixture has to lie beside the replay program.
"""

import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import gui  # noqa: E402
from gui import App, Mouse, keys, wait  # noqa: E402

DIST = HERE.parent / "wails/frontend/dist"
SIZES = {"normal": (1200, 760), "small": (860, 480)}  # small is as small as the window gets
THEMES = ("light", "dark", "nord")
LEFTWARD = ("ar", "ur")  # everything is mirrored


def speak(language):
    """The steps name everything in English, so this looks it up."""
    texts = json.loads((HERE.parent / f"wails/frontend/src/languages/{language}.json").read_text())

    def said(name):
        key = name if name in texts else next((one for one in texts if one.startswith(name)), None) if name not in ("", "Web UI", "TUI") else None
        return texts[key] if key and isinstance(texts[key], str) else name

    find = App.find.__func__

    def translated(cls, role, name, left=0, enabled=None):
        box = find(cls, role, said(name), 0 if language in LEFTWARD else left, enabled)
        return box if not left or language not in LEFTWARD or box and box[0] + box[2] <= gui.SCREEN[0] - left else None

    App.find = classmethod(translated)
    look = App.look.__func__  # without the marks that set names apart
    unmarked = str.maketrans("", "", "\u2066\u2067\u2068\u2069")
    App.look = classmethod(lambda cls: (lambda found, whole: ([(d, role, name.translate(unmarked), *rest) for d, role, name, *rest in found], whole))(*look(cls)))
    App.says = classmethod(lambda cls, words: True)  # only what has a name counts


def menu(name):
    App.click("button", "Menu")
    App.click("menu item", name)


def escape():
    keys("-k", "Escape")
    time.sleep(0.2)


def steps(shot, unfold="Right"):
    """Everything there is to see, one after the other."""
    wait("the page", lambda: App.find("button", "Menu"))
    gui.page(6)
    wait("requests", lambda: App.says("wants to share"))
    time.sleep(9)  # what popped up at the start goes away by itself
    shot("notifications")
    App.click("button", "Ignore")
    shot("ignore-device")
    escape()
    App.click("button", "Add Device")
    shot("accept-device")
    escape()
    for number, name in ((1, "file-tree"), (4, "activity"), (5, "conflicts"), (3, "devices")):
        gui.page(number)
        shot(name)
    App.click("list item", "server")
    shot("device")
    for button, name in (("Rename", "rename-device"), ("Remove", "remove-device")):
        App.click("button", button, 300)
        shot(name)
        escape()
    App.click("button", "Add")
    shot("add-device")
    escape()
    gui.page(1)
    App.click("tree item", "Documents")
    keys("-k", unfold)
    shot("directory")
    for file, name in (("Letter.odt", "file"), ("New idea.md", "missing-file"), ("debug.log", "ignored-file")):
        App.click("tree item", file)
        shot(name)
    gui.page(2)
    App.click("list item", "Documents")
    shot("folder")
    for button, name in (("Edit", "edit-folder"), ("Remove", "remove-folder"), ("Override Changes", "override")):
        App.click("button", button, 300)
        shot(name)
        escape()
    App.click("button", "Add")
    shot("add-folder")
    escape()
    App.click("entry", "Search folders")
    keys("-k", "Down")
    keys("-M", "shift", "-k", "Down", "-k", "Down", "-m", "shift")
    shot("three-folders")
    App.click("entry", "Search folders")
    keys("nothing like it")
    shot("no-hit")
    keys("-M", "ctrl", "a", "-m", "ctrl", "-k", "BackSpace")
    App.click("button", "Needs Attention")
    shot("needs-attention")
    escape()
    menu("Settings")
    wait("read", lambda: App.find("page tab", "Access"))
    for tab in ("General", "Access", "Connections", "Web UI", "TUI"):
        App.click("page tab", tab)
        shot("settings-" + tab.lower().replace(" ", "-"))
    escape()
    for entry, name in (("Advanced", "advanced"), ("Show ID", "id"), ("Logs", "logs"), ("Keybindings", "keys"), ("Restart", "restart"),
                        ("Shut Down", "shut-down"), ("Documentation & About", "about")):
        menu(entry)
        shot(name)
        escape()
    App.click("button", "Menu")
    shot("menu")
    escape()
    keys("-M", "ctrl", "k", "-m", "ctrl")
    keys("-d", "30", "Bud")
    shot("search")
    App.click("button", "Close")
    App.click("button", "Hide the sidebar")
    shot("icons-only")


def other_states(world):
    """The same data in situations that a click does not lead to."""
    empty = {**world["state"], "folders": [], "devices": [], "requests": [], "notices": [], "changes": []}
    connection = world["state"]["connection"]
    first = {"text": "Syncthing isn't running on this computer yet.", "installed": True, "starting": False,
             "detail": "Syncthing syncs your folders in the background. Syncshell shows and controls it."}
    offline = {"online": False, "error": "Syncthing does not answer", "status": {"text": "Not Connected", "role": "muted"}}
    return {
        "offline": {**world["state"], "connection": {**connection, **offline}},
        "empty": {**empty, "connection": {**connection, "status": {"text": "Up to Date", "role": "success"}}},
        "first-start": {**empty, "connection": {**connection, **offline}, "firstStart": first},
        "moving": {**world["state"], "connection": {**connection, "down": "2.4 MiB/s", "up": "12 KiB/s"},
                   "transfers": [{"folder": "Films", "path": "Holiday.mkv", "text": "20.0 MiB of 60.0 MiB", "percent": 33}],
                   "now": {"text": "Downloading 1 file: 20.0 MiB of 60.0 MiB", "role": "info"}},
    }


def start(app, world, home, look):
    environment = {**os.environ, "HOME": str(home), "XDG_CONFIG_HOME": str(home / "config"), "LC_ALL": "C.UTF-8", "TZ": "UTC"}
    process = subprocess.Popen([app, "-dist", DIST, "-world", world, *(["-look"] if look else [])], env=environment)
    App.pid = process.pid
    return process


def take(app, file, target, theme, size, language=None):
    world = json.loads(file.read_text())
    world["state"]["language"] = language or "en"
    if language:
        speak(language)
    home = Path(os.environ["XDG_RUNTIME_DIR"]).parent / "home"
    home.mkdir()
    if theme != "nord":  # without a theme, the page follows the desktop, which is light here
        tokens = json.loads((HERE.parent / "design/tokens.json").read_text())
        world["state"]["theme"] = {**tokens["dark"], "dark": True} if theme == "dark" else None
    gui.SCREEN = SIZES[size]
    subprocess.run(["swaymsg", "output HEADLESS-1 resolution {}x{}".format(*SIZES[size])], check=True, stdout=subprocess.DEVNULL)
    App.mouse = Mouse()

    before = None  # the last picture that was taken

    def shot(name):
        nonlocal before
        App.mouse.move(SIZES[size][0] - 2, SIZES[size][1] - 2)
        last, same = None, 0
        for _ in range(80):  # until it is another picture, and that one stays
            time.sleep(0.12)
            now = subprocess.run(["grim", "-t", "ppm", "-"], check=True, capture_output=True).stdout
            same = same + 1 if now == last and now != before else 0
            if same == 3:
                break
            last = now
        else:
            raise SystemExit(f"FAIL {name}: the picture did not change or did not stay")
        before = now
        subprocess.run(["grim", str(target / f"{name}-{theme}-{size}.png")], check=True)

    used = home / "world.json"
    used.write_text(json.dumps(world))
    process = start(app, used, home, language)
    steps(shot, "Left" if language in LEFTWARD else "Right")
    process.terminate()
    process.wait(5)
    for name, state in other_states(world).items():
        used.write_text(json.dumps({**world, "state": state}))
        process = start(app, used, home, language)
        wait(name, lambda: App.find("button", "Menu"))
        gui.page(4 if name == "moving" else 2)
        shot(name)
        process.terminate()
        process.wait(5)


def record(app, file, home):
    import shots

    laptop, _, _ = shots.fill(home)
    App.mouse = Mouse()
    process = subprocess.Popen([app, "-dist", DIST, "-config", home / "laptop/home/config.xml", "-world", file],
                               env={**os.environ, "HOME": str(home / "home"), "XDG_CONFIG_HOME": str(home / "config")})
    App.pid = process.pid
    wait("all states", lambda: App.find("list item", "Documents Out of Sync") and App.find("list item", "Scans Failed Items"), 40)
    gui.page(6)
    wait("requests", lambda: App.says("phone wants to connect") and App.says("wants to share"), 40)
    laptop.request("PATCH", "config/options", {"reconnectionIntervalS": 3600})
    time.sleep(6)
    steps(lambda name: time.sleep(0.8))
    process.terminate()
    process.wait(5)
    world = json.loads(file.read_text())
    connection = world["state"]["connection"]
    connection.update(down="0 B/s", up="0 B/s", receiving=False, sending=False)  # it moves by itself
    assert world["state"]["theme"], "the recording needs an Omarchy theme"
    file.write_text(json.dumps(world, indent=1, ensure_ascii=False))


def private(arguments, temporary):
    command = [HERE / "headless.sh", temporary / "desktop", sys.executable, "-I", __file__, *arguments]
    return subprocess.Popen([str(one) for one in command], env={**os.environ, "TMPDIR": tempfile.gettempdir()})


def compare(old, new):
    from PIL import Image, ImageChops

    names = {one.name for one in old.glob("*.png")} | {one.name for one in new.glob("*.png")}
    different = []
    for name in sorted(names):
        if not (old / name).exists() or not (new / name).exists():
            different.append(f"{name}: only in one")
            continue
        a, b = Image.open(old / name).convert("RGB"), Image.open(new / name).convert("RGB")
        box = ImageChops.difference(a, b).getbbox() if a.size == b.size else (0, 0, *b.size)
        if box and (box[2] - box[0]) * (box[3] - box[1]) > 1:  # the engine rounds one pixel either way
            different.append(f"{name}: {box}")
    print("\n".join(different))
    print(f"{len(names)} pictures, {len(different)} different")
    return bool(different) or not names


def main():
    if os.environ.get("PRIVATE_DESKTOP"):
        kind, app, file, *rest = sys.argv[1:]
        if kind == "record":
            return record(app, Path(file), Path(rest[0]))
        return take(app, Path(file), Path(rest[0]), *rest[1:])
    kind = sys.argv[1]
    if kind == "compare":
        sys.exit(compare(Path(sys.argv[2]), Path(sys.argv[3])))
    app, file = Path(sys.argv[2]).resolve(), Path(sys.argv[3]).resolve()
    temporary = Path(tempfile.mkdtemp(prefix="syncshell-pictures-"))
    code = 0
    try:
        if kind == "record":
            home = temporary / "home"
            fixture = subprocess.Popen([app.with_name("fixture"), "-root", home, "-port", "18930"], stdout=subprocess.PIPE, text=True)
            try:
                fixture.stdout.readline()
                theme = home / "home/.local/state/omarchy/current/theme"
                theme.mkdir(parents=True)
                shutil.copy("/usr/share/omarchy/themes/nord/colors.toml", theme)
                code = private(["record", app, file, home], temporary).wait()
            finally:
                fixture.terminate()
                fixture.wait(20)
        else:
            target = Path(sys.argv[4]).resolve()
            target.mkdir(parents=True)
            language = sys.argv[5:]
            for size in SIZES:  # three at a time
                runs = [private(["take", app, file, target, theme, size, *language], temporary / f"{theme}-{size}")
                        for theme in (["dark"] if language else THEMES)]
                code |= max(run.wait() for run in runs)
    finally:
        shutil.rmtree(temporary, ignore_errors=True)
    sys.exit(code)


if __name__ == "__main__":
    main()
