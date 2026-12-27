#!/usr/bin/env python3
# Copyright (C) 2026 The Syncshell Authors.
# SPDX-License-Identifier: MPL-2.0
"""Prints the medians of bench.py results. usage: summary.py <results.jsonl>"""

import json
import sys
from collections import defaultdict
from statistics import median

runs = defaultdict(list)
with open(sys.argv[1]) as file:
    for line in file:
        run = json.loads(line)
        runs[run["app"]].append(run)


def middle(values, digits=0):
    values = [value for value in values if value is not None]
    return f"{median(values):.{digits}f}" if values else "-"


def column(app, key, index):
    """One number of every single click, notch or start, over all rounds."""
    return [one[index] for run in runs[app] for one in run[key] if one and len(one) > index]


rows = {
    "start: something shows, ms": lambda app: middle(column(app, "start", 0)),
    "start: complete, ms": lambda app: middle(column(app, "start", 1)),
    "  slowest start, ms": lambda app: f"{max(column(app, 'start', 1)):.0f}",
    "  after Connect, ms": lambda app: middle(column(app, "start", 3)),
    "open folder: reacts, ms": lambda app: middle(column(app, "open", 0)),
    "open folder: done, ms": lambda app: middle(column(app, "open", 1)),
    "  longest gap, median ms": lambda app: middle(column(app, "open", 2)),
    "wheel notch: reacts, ms": lambda app: middle(column(app, "notch", 0)),
    "wheel notch: done, ms": lambda app: middle(column(app, "notch", 1)),
    "scrolling: pictures/s": lambda app: middle([run["scroll"]["fps"] for run in runs[app]]),
    "  longest gap, worst ms": lambda app: f"{max(run['scroll']['longest'] for run in runs[app]):.0f}",
    "  CPU, % of a core": lambda app: middle([run["scroll_cpu"] for run in runs[app]]),
    "resting CPU, %": lambda app: middle([run["idle_cpu"] for run in runs[app]], 1),
    "memory, MiB": lambda app: middle([run["memory"] for run in runs[app]]),
    "graphics memory, MiB": lambda app: middle([run["graphics"] for run in runs[app]]),
    "rounds": lambda app: str(len(runs[app])),
}
print(f"{'':28}" + "".join(f"{app:>8}" for app in runs))
for name, value in rows.items():
    print(f"{name:28}" + "".join(f"{value(app):>8}" for app in runs))
