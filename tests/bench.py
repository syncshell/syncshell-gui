#!/usr/bin/env python3
# Copyright (C) 2026 The Syncshell Authors.
# SPDX-License-Identifier: MIT
"""Measures how fast desktop apps for Syncthing feel.

usage: headless.sh <new directory> python3 bench.py <results.jsonl> <app> <command...>

The clock runs from the click of a virtual mouse to the picture on the screen,
as the compositor shows it. So it includes everything the app does, and nothing
inside the app has to be changed or trusted.

SIZE=1920x1200 is a larger window. Look at it, too: scrolling that is smooth in
a small one can stutter there. Only for our own app.
"""

import itertools
import json
import multiprocessing
import os
import random
import re
import subprocess
import sys
import time
import urllib.request
import zlib
from xml.etree import ElementTree
from pathlib import Path

import numpy

sys.path.insert(0, str(Path(__file__).resolve().parent))
from cap import Cap  # noqa: E402

OUTPUT, SCREEN = "HEADLESS-1", (1200, 760)  # as in sway.conf
SLOT = 1 / 60  # the screen refreshes 60 times a second

# Where things are in a window of 1200 x 760. "area" leaves out numbers that
# change by themselves, "open" shows the details of a folder with each click.
OURS = {"area": (190, 0, 1010, 760), "open": [(380, 145), (380, 202)], "list": (330, 420)}
APPS = {
    "rune": OURS,
    "wails": OURS,
    "gtk": {"area": (0, 60, 660, 700), "open": [(200, 268), (200, 268)], "list": (300, 500)},
    "tray": {"area": (0, 66, 1200, 650), "open": [(11, 94), (11, 94)], "list": (500, 400)},
    # Lazurite has no details; the click selects a row. It connects by hand.
    "laz": {"area": (135, 84, 1065, 670), "open": [(400, 110), (400, 145)], "list": (600, 400),
            "connect": (110, 41)},
}


class Mouse:
    """A virtual mouse. The app sees a pointer as long as this lives."""

    def __init__(self):
        self.wayland = Cap(OUTPUT, 0, 0, 64, 64)
        manager = self.wayland.bind("zwlr_virtual_pointer_manager_v1", 1)
        self.id = self.wayland.new()
        self.send(manager, 0, 0, self.id)

    def send(self, target, code, *values):
        self.wayland.send(target, code, numpy.array(values, dtype=numpy.int64).astype(numpy.uint32).tobytes())

    def now(self):
        return int(time.monotonic() * 1000) & 0xFFFFFFFF

    def move(self, x, y):
        self.send(self.id, 1, self.now(), x, y, *SCREEN)
        self.send(self.id, 4)

    def button(self, pressed):
        self.send(self.id, 2, self.now(), 272, pressed)
        self.send(self.id, 4)
        return time.monotonic()

    def click(self, recorder):
        """The clock starts when the button goes down. The recorder has to go
        on meanwhile, or it misses pictures."""
        start = self.button(1)
        recorder.sleep(0.02)
        self.button(0)
        return start

    def wheel(self, notch):
        start = time.monotonic()
        self.send(self.id, 5, 0)
        self.send(self.id, 7, self.now(), 0, notch * 15 * 256, notch)
        self.send(self.id, 4)
        return start


def grab(pipe, area):
    screen = Cap(OUTPUT, *area)
    last = None
    while True:
        stamp = screen.frame(True)
        if stamp is None:
            continue
        data = screen.mm[:]
        checksum = zlib.crc32(data)
        if checksum != last:
            last = checksum
            image = numpy.frombuffer(data, numpy.uint8).reshape(area[3], area[2], 4)
            pipe.send((stamp, image[1::3, 1::3, :3].astype(numpy.int16)))  # enough to compare


class Recorder:
    """Collects the time of every new picture, in a process of its own."""

    def __init__(self, area):
        self.pipe, end = multiprocessing.Pipe(False)
        self.process = multiprocessing.Process(target=grab, args=(end, area), daemon=True)
        self.process.start()
        time.sleep(0.5)
        self.frames = []

    def sleep(self, seconds):
        end = time.monotonic() + seconds
        while (left := end - time.monotonic()) > 0:
            if self.pipe.poll(left):
                self.frames.append(self.pipe.recv())

    def stop(self):
        self.sleep(0.15)
        self.process.terminate()
        return self.frames


def reaction(start, frames, limit):
    """ms to the first new picture, ms until it looks as it stays, and the
    longest wait between two pictures on the way. A transition is not a delay:
    what counts is how soon it starts and that it does not stutter. None means
    that nothing changed."""
    frames = [one for one in frames if start < one[0] < start + limit]
    if not frames:
        return None
    done, final = frames[-1]
    for stamp, image in reversed(frames):
        if (numpy.abs(image - final).max(2) > 24).mean() > 0.001:
            break
        done = stamp
    times = [stamp for stamp, _ in frames if stamp <= done]
    gap = max((after - before for before, after in zip(times, times[1:])), default=0)
    return [round(1000 * value, 1) for value in (times[0] - start, done - start, gap)]


def starting(command, app):
    """ms until something shows, and until the window looks as it stays."""
    area = app["area"]
    recorder = Recorder(area)
    start = time.monotonic()
    process = subprocess.Popen(command, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    recorder.sleep(3)
    result = reaction(start, recorder.frames, 5)
    if "connect" in app and result:
        mouse = Mouse()
        mouse.move(*app["connect"])
        recorder.sleep(0.5)
        recorder.frames.clear()
        clicked = mouse.click(recorder)
        recorder.sleep(3)
        result += reaction(clicked, recorder.frames, 4)[1:2]
    recorder.stop()
    return process, result


def opening(app, mouse, count):
    """Opens the details of a folder, again and again."""
    recorder, starts = Recorder(app["area"]), []
    for index in range(count):
        x, y = app["open"][index % 2]
        mouse.move(x + index % 2, y)
        recorder.sleep(0.3)  # the row may react to the pointer itself
        starts.append(mouse.click(recorder))
        recorder.sleep(random.uniform(0.5, 0.55))
    frames = recorder.stop()
    return [reaction(start, frames, 0.5) for start in starts]


def notching(app, mouse, count):
    """Turns the wheel by single notches."""
    mouse.move(*app["list"])
    recorder, starts = Recorder(app["area"]), []
    for index in range(count):
        starts.append(mouse.wheel(1 if index % 8 < 4 else -1))
        recorder.sleep(random.uniform(0.5, 0.55))
    frames = recorder.stop()
    return [reaction(start, frames, 0.5) for start in starts]


def scrolling(app, mouse, seconds):
    """Keeps the wheel turning, 40 notches a second, down and up again."""
    mouse.move(*app["list"])
    recorder, begin, index = Recorder(app["area"]), time.monotonic(), 0
    while time.monotonic() - begin < seconds:
        mouse.wheel(1 if index % 24 < 12 else -1)
        recorder.sleep(0.025)
        index += 1
    times = numpy.array([stamp for stamp, _ in recorder.stop() if begin < stamp < begin + seconds])
    gaps = numpy.diff(times) * 1000
    return {"fps": round(len(times) / seconds, 1), "p95": round(float(numpy.percentile(gaps, 95)), 1),
            "longest": round(float(gaps.max()), 1), "stalls": int((gaps > 50).sum())}


def disturb(world):
    """Keeps Syncthing busy: the server changes 20 folders a second."""
    gui = ElementTree.parse(f"{world}/server/home/config.xml").find("gui")
    for index in itertools.count():
        folder = index % 99 + 1
        Path(f"{world}/server/Folder {folder:03}/a.txt").write_text(str(time.time()))
        url = f"http://{gui.findtext('address')}/rest/db/scan?folder=folder-{folder:03}"
        request = urllib.request.Request(url, headers={"X-API-Key": gui.findtext("apikey")}, method="POST")
        urllib.request.urlopen(request).close()
        time.sleep(0.05)


def family(pid):
    found = [pid]
    for one in found:
        for task in Path(f"/proc/{one}/task").glob("*/children"):
            found += map(int, task.read_text().split())
    return found


def cpu(pid):
    fields = [Path(f"/proc/{one}/stat").read_text().rsplit(")", 1)[1].split() for one in family(pid)]
    return sum(int(one[11]) + int(one[12]) for one in fields) / os.sysconf("SC_CLK_TCK")


def memory(pid):
    """MiB of main memory, shared parts counted once, and of graphics memory."""
    main, graphics = 0, {}
    for one in family(pid):
        main += int(re.search(r"^Pss:\s+(\d+)", Path(f"/proc/{one}/smaps_rollup").read_text(), re.M)[1])
        for info in Path(f"/proc/{one}/fdinfo").glob("*"):
            try:
                text = info.read_text()
            except FileNotFoundError:
                continue  # closed meanwhile
            client = re.search(r"drm-client-id:\s+(\d+)", text)
            size = re.search(r"drm-(?:total|memory)-vram:\s+(\d+) KiB", text)
            if client and size:
                graphics[client[1]] = int(size[1])
    return round(main / 1024), round(sum(graphics.values()) / 1024)


def main():
    global SCREEN
    out, name, *command = sys.argv[1:]
    app, busy = APPS[name], os.environ.get("BUSY")  # the fixture's directory
    if size := os.environ.get("SIZE"):
        subprocess.run(["swaymsg", f"output {OUTPUT} resolution {size}"], check=True, stdout=subprocess.DEVNULL)
        SCREEN = width, height = tuple(map(int, size.split("x")))
        app = {**app, "area": (190, 0, width - 190, height)}
        time.sleep(0.5)
    result = {"app": name, "busy": bool(busy), "load": os.getloadavg()[0], "start": []}
    for _ in range(int(os.environ.get("STARTS", 4))):
        process, times = starting(command, app)
        result["start"].append(times)
        last = _ == int(os.environ.get("STARTS", 4)) - 1
        if not last:
            process.terminate()
            process.wait(10)
            time.sleep(0.5)
    if shots := os.environ.get("SHOTS"):
        subprocess.run(["grim", f"{shots}/{name}.png"], check=True)
    if busy:
        multiprocessing.Process(target=disturb, args=(busy,), daemon=True).start()
        time.sleep(2)
    mouse = Mouse()
    time.sleep(10)  # some apps still tidy up after they look ready
    before, begin = cpu(process.pid), time.monotonic()
    time.sleep(6)
    result["idle_cpu"] = round(100 * (cpu(process.pid) - before) / (time.monotonic() - begin), 1)
    result["open"] = opening(app, mouse, 20)
    if shots:
        subprocess.run(["grim", f"{shots}/{name}-open.png"], check=True)
    result["notch"] = notching(app, mouse, 16)
    before, begin = cpu(process.pid), time.monotonic()
    result["scroll"] = scrolling(app, mouse, 6)
    result["scroll_cpu"] = round(100 * (cpu(process.pid) - before) / (time.monotonic() - begin), 1)
    result["memory"], result["graphics"] = memory(process.pid)
    process.terminate()
    with open(out, "a") as file:
        file.write(json.dumps(result) + "\n")


if __name__ == "__main__":
    main()
