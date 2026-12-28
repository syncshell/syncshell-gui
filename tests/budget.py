#!/usr/bin/env python3
# Copyright (C) 2026 The Syncshell Authors.
# SPDX-License-Identifier: MIT
"""What a start costs, as counts and as time, for one or two builds in turns.

usage: budget.py <directory of a build> [directory of the new build]
Each has syncshell-wails and syncshell-desktop-core; standin lies in the last.

Counts are the same on a busy computer. The budget fails if one got worse.
Times are only a hint. The app runs on an invisible desktop, against a stand-in
for Syncthing that never changes.

FOLDERS=100 STARTS=10 LATE=0ms IDLE=30 (seconds) JSON=file
"""

import json
import multiprocessing
import os
import shutil
import statistics
import subprocess
import sys
import tempfile
import time
import zlib
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
FOLDERS, STARTS = int(os.environ.get("FOLDERS", 100)), int(os.environ.get("STARTS", 10))
LATE, IDLE = os.environ.get("LATE", "0ms"), float(os.environ.get("IDLE", 30))
SCREEN = (1200, 760)
# In the window, left, top, right, bottom:
FIRST, NAMES = (205, 112, 330, 132), (205, 100, 330, 740)  # of the list of folders
# How much worse a count may get: requests and pictures not at all.
SLACK = {"requests to first name": 0, "requests to complete": 0, "requests idle": 2, "states sent": 0, "KB sent": 1.05,
         "states sent idle": 1, "pictures to complete": 1, "pictures idle": 2, "CPU s to complete": 1.25, "CPU s idle": 1.5,
         "memory MB": 1.1, "processes": 0}


def grab(pipe):
    from cap import Cap
    import numpy

    screen, last = Cap("HEADLESS-1", 0, 0, *SCREEN), None
    while True:
        stamp = screen.frame(True)
        if stamp is None:
            continue
        data = screen.mm[:]
        if (checksum := zlib.crc32(data)) != last:
            last = checksum
            pipe.send((stamp, numpy.frombuffer(data, numpy.uint8).reshape(SCREEN[1], SCREEN[0], 4)[:, :, :3].copy()))


class Recorder:
    """Every new picture with its time, from a process of its own."""

    def __init__(self):
        self.pipe, end = multiprocessing.Pipe(False)
        self.process = multiprocessing.Process(target=grab, args=(end,), daemon=True)
        self.process.start()
        self.frames = []
        self.sleep(0.6)
        self.frames.clear()

    def sleep(self, seconds):
        end = time.monotonic() + seconds
        while (left := end - time.monotonic()) > 0:
            if self.pipe.poll(left):
                self.frames.append(self.pipe.recv())

    def stop(self):
        self.process.terminate()
        self.process.join()


def since(frames, box=None):
    """The time from which on this part looks as it does in the end."""
    import numpy

    left, top, right, bottom = box or (0, 0, *SCREEN)
    final = frames[-1][1][top:bottom, left:right].astype(numpy.int16)
    first = frames[-1][0]
    for stamp, image in reversed(frames):
        if (numpy.abs(image[top:bottom, left:right].astype(numpy.int16) - final).max(2) > 24).mean() > 0.0005:
            break
        first = stamp
    return first


def requests(directory):
    offset = time.time() - time.monotonic()
    lines = (directory / "requests.log").read_text().splitlines()
    return [(float(line.split()[1]) - offset, line.split(" ", 2)[2]) for line in lines]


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
    lines = "".join(Path(f"/proc/{one}/smaps_rollup").read_text() for one in family(pid))
    return sum(int(line.split()[1]) for line in lines.splitlines() if line.startswith("Pss:")) / 1024


def standin(program, directory):
    directory.mkdir(parents=True)
    process = subprocess.Popen([program, "-folders", str(FOLDERS), "-late", LATE, "-dir", directory], stdout=subprocess.PIPE, text=True)
    process.stdout.readline()
    return process


def one_start(build, program, directory, idle):
    server = standin(program, directory)
    recorder = Recorder()
    environment = {**os.environ, "HOME": str(directory), "XDG_CONFIG_HOME": str(directory / "config"), "XDG_DATA_HOME": str(directory / "data")}
    begin = time.monotonic()
    app = subprocess.Popen([build / "syncshell-wails", "-config", directory / "config.xml"], env=environment,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    last = begin
    while time.monotonic() - begin < 60:  # until nothing is asked or drawn any more
        recorder.sleep(0.25)
        asked = [stamp for stamp, name in requests(directory) if "system/connections" not in name and "events?" not in name]
        last = max([begin, *asked[-1:], *(stamp for stamp, _ in recorder.frames[-1:])])
        if len(asked) > 8 and recorder.frames and time.monotonic() - last > 1.5:
            break
    used, frames = cpu(app.pid), list(recorder.frames)
    asked = requests(directory)
    result = {"window ms": frames[0][0], "first name ms": since(frames, FIRST), "all names ms": since(frames, NAMES), "complete ms": since(frames)}
    done = result["complete ms"]
    counts = {
        "requests to first name": sum(stamp < result["first name ms"] for stamp, name in asked if "system/connections" not in name),
        "requests to complete": len([1 for stamp, name in asked if "system/connections" not in name]),
        "pictures to complete": sum(stamp <= done for stamp, _ in frames), "CPU s to complete": round(used, 2),
        "processes": len(family(app.pid)), "memory MB": round(memory(app.pid)),
    }
    if idle:
        recorder.sleep(5)  # the scroll bar fades out, once
        recorder.frames.clear()
        before, asked = cpu(app.pid), len(requests(directory))
        recorder.sleep(idle)
        counts |= {"CPU s idle": round((cpu(app.pid) - before) * 60 / idle, 2), "pictures idle": round(len(recorder.frames) * 60 / idle),
                   "requests idle": round((len(requests(directory)) - asked) * 60 / idle)}
    recorder.stop()
    app.terminate()
    app.wait(10)
    server.terminate()
    server.wait()
    return {**{name: round(1000 * (stamp - begin)) for name, stamp in result.items()}, **counts}


def sent(build, program, directory, idle):
    """What the core gives to the page. The same core as a program of its own shows it."""
    server = standin(program, directory)
    out = directory / "states"
    with open(out, "wb") as file:
        core = subprocess.Popen([build / "syncshell-desktop-core", "-config", directory / "config.xml"], stdin=subprocess.PIPE, stdout=file)
        size = -1
        while size != (size := out.stat().st_size) or size == 0:
            time.sleep(1.2 + FOLDERS / 100)
        begin = out.read_bytes()
        time.sleep(idle)
        core.terminate()
        core.wait()
    server.terminate()
    server.wait()
    rest = out.read_bytes()[len(begin):]
    return {"states sent": begin.count(b"\n"), "KB sent": round(len(begin) / 1000), "states sent idle": round(rest.count(b"\n") * 60 / idle)}


def inside(program, temporary, builds):
    try:
        return compare(program, temporary, builds)
    finally:  # whatever is left would keep the output open
        for one in multiprocessing.active_children():
            one.terminate()
        subprocess.run(["pkill", "-f", str(temporary) + "/[0-9s]"])


def compare(program, temporary, builds):
    results = [[] for _ in builds]
    for number in range(STARTS):
        for index, build in list(enumerate(builds))[:: 1 if number % 2 else -1]:
            results[index].append(one_start(build, program, temporary / f"{number}-{index}", IDLE if number == 0 else 0))
    tables = []
    for index, build in enumerate(builds):
        table = {name: [run[name] for run in results[index] if name in run] for name in results[index][0]}
        table |= {name: [value] for name, value in sent(build, program, temporary / f"sent-{index}", IDLE).items()}
        tables.append(table)
    if target := os.environ.get("JSON"):
        Path(target).write_text(json.dumps(tables, indent=1))
    worse = []
    print(f"{FOLDERS} folders, 3 devices, {STARTS} starts each in turns, answers late by {LATE}, load {os.getloadavg()[0]:.0f}")
    print(f"{'':26}" + "".join(f"{name:>22}" for name in (("before", "after") if len(builds) == 2 else ("now",))))
    for name in tables[0]:
        middle = [statistics.median(table[name]) for table in tables]
        cells = []
        for table, value in zip(tables, middle):
            spread = f" ({min(table[name]):g}-{max(table[name]):g})" if len(table[name]) > 1 else ""
            cells.append(f"{value:g}{spread}".rjust(22))
        mark = ""
        if len(middle) == 2 and name in SLACK:
            slack = SLACK[name]
            most = middle[0] + slack if isinstance(slack, int) else middle[0] * slack
            if middle[1] > most:
                worse.append(name)
                mark = "  WORSE"
        elif len(middle) == 2 and name.endswith(" ms"):
            # The best half of the starts, because a busy computer only ever adds.
            best = [statistics.mean(sorted(table[name])[: (len(table[name]) + 1) // 2]) for table in tables]
            if best[1] > best[0] + 25:
                mark = f"  slower? by {best[1] - best[0]:.0f}"
        print(f"{name:26}" + "".join(cells) + mark)
    print("the budget is broken: " + ", ".join(worse) if worse else "the budget holds" if len(builds) == 2 else "")
    return bool(worse)


def main():
    if os.environ.get("PRIVATE_DESKTOP"):
        program, temporary, *builds = map(Path, sys.argv[1:])
        sys.exit(inside(program, temporary, builds))
    builds = [Path(one).resolve() for one in sys.argv[1:]]
    temporary = Path(tempfile.mkdtemp(prefix="budget-"))
    command = [HERE / "headless.sh", temporary / "desktop", sys.executable, "-I", __file__, builds[-1] / "standin", temporary, *builds]
    try:
        code = subprocess.run(command).returncode
    finally:
        shutil.rmtree(temporary, ignore_errors=True)
    sys.exit(code)


if __name__ == "__main__":
    main()
