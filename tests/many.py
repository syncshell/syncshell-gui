#!/usr/bin/env python3
# Copyright (C) 2026 The Syncshell Authors.
# SPDX-License-Identifier: MPL-2.0
"""Fills a running fixture world with many folders and devices.

usage: many.py <world> [folders] [devices]
"""

import base64
import hashlib
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from gui import Daemon  # noqa: E402

NAMES = ["Фотографии с отпуска", "家族の写真", "صور العائلة", "Ünïcödé àéîõü", "תמונות", "🎄 Weihnachten",
         "a-very-long-name-without-any-space-" * 6, "A very long name with spaces " * 8, "  spaces  ", "<b>&amp;"]
LETTERS = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"


def device_id(seed):
    """A valid ID: 52 letters in four groups, each with a check letter."""
    text = base64.b32encode(hashlib.sha256(seed.encode()).digest()).decode().rstrip("=")
    result = ""
    for start in range(0, 52, 13):
        group, total = text[start:start + 13], 0
        for index, letter in enumerate(group):
            value = LETTERS.index(letter) * (1 + index % 2)
            total += value // 32 + value % 32
        result += group + LETTERS[-total % 32]
    return "-".join(result[start:start + 7] for start in range(0, 56, 7))


def name(kind, index):
    return NAMES[index] if index < len(NAMES) else f"{kind} {index:03}"


def fill(world, folders=300, devices=100):
    laptop, server = Daemon(world / "laptop"), Daemon(world / "server")
    everyone = [{"deviceID": device_id(f"device {index}"), "name": name("Device", index)} for index in range(devices)]
    laptop.request("PUT", "config/devices", laptop.get("config/devices") + everyone)
    for daemon, other in ((server, laptop), (laptop, server)):
        added = []
        for index in range(folders):
            path = daemon.root / "many" / f"{index:03}"
            path.mkdir(parents=True)
            (path / "a.txt").write_text("a")
            members = [{"deviceID": other.id}]
            if daemon is laptop and devices:  # and three of the many
                members += [{"deviceID": everyone[(index + step) % devices]["deviceID"]} for step in range(3)]
            added.append({"id": f"many-{index:03}", "label": name("Folder", index), "path": str(path), "devices": members})
        daemon.request("PUT", "config/folders", daemon.get("config/folders") + added)


if __name__ == "__main__":
    fill(Path(sys.argv[1]), *map(int, sys.argv[2:]))
    print(json.dumps("ready"))
