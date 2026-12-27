// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

package session

import (
	"slices"
	"strings"

	"github.com/syncshell/syncshell-gui/core/syncthing"
)

// What a state means, close to the words of Syncthing's documentation: "An
// Intro to the GUI", "Folder Types", "Understanding Synchronization" and GET
// /rest/db/status. Failed Items, Unexpected Items and Starting are not in
// there; their words are from its Web UI and engine.
var meanings = map[string]string{
	"Unknown":           "Syncthing has not said anything about this folder yet.",
	"Unshared":          "This folder is not shared with another device yet.",
	"Paused":            "The folder's activity has been put on hold. Syncthing does not compare its files.",
	"Stopped":           "The folder has experienced an error. Syncthing does not compare its files until that is solved.",
	"Up to Date":        "What is on this computer is the same as the latest version in the cluster.",
	"Starting":          "Syncthing is starting the folder.",
	"Waiting to Scan":   "Waiting for other folders to idle before scanning the folder.",
	"Scanning":          "Syncthing is looking in the folder for local changes.",
	"Waiting to Sync":   "Waiting for other folders to idle before syncing the folder.",
	"Preparing to Sync": "Syncthing is gathering file changes to synchronize.",
	"Syncing":           "This computer is downloading changes from the network.",
	"Waiting to Clean":  "Waiting for the folder to idle before cleaning versions.",
	"Cleaning Versions": "Removing obsolete files from the .stversions folder.",
	"Out of Sync":       "Some items on this computer are not the latest version in the cluster.",
	"Failed Items":      "Some items could not be synchronized.",
	"Local Additions":   "Items were added or changed on this computer. This is a receive only folder, so they are not sent to other devices.",
	"Unexpected Items":  "Unexpected items have been found in this folder. It should only hold encrypted data from other devices.",

	"Ignored":           "The ignore patterns leave it out. It is not synchronized to or from other devices.",
	"Conflict Copy":     "The file was changed on two devices at the same time, and this is the version that lost. It is synced like any other file.",
	"Not Here Yet":      "Out of sync: the latest version in the cluster is not on this computer yet.",
	"Newer Elsewhere":   "Out of sync: the latest version in the cluster is from another device. This computer has another one.",
	"Deleted Elsewhere": "Out of sync: it was deleted in the cluster, but is still on this computer.",
	"Locally Changed":   "It was changed on this computer. This is a receive only folder, so that is not sent to other devices.",
	"Locally Deleted":   "It was deleted on this computer. This is a receive only folder, so that is not sent to other devices.",
	"Unexpected Item":   "It was not expected in this folder, which should only hold encrypted data from other devices.",
}

const notTaken = "This is a send only folder: changes from other devices are received, but not applied."

// folderHelp explains the state of a folder with its numbers.
func folderHelp(folder syncthing.Folder, status Status, state syncthing.FolderStatus) string {
	lines := []string{meanings[status.Text]}
	add := func(line string) { lines = append(lines, line) }
	if folder.Paused || status.Text == "Unknown" {
		return lines[0]
	}
	if state.Error != "" {
		add(state.Error)
	}
	if state.WatchError != "" {
		add("Changes are only found by a full scan: " + state.WatchError)
	}
	if state.NeedTotalItems > 0 {
		add("Out of sync: " + need(state.NeedTotalItems, state.NeedBytes) + ".")
		if folder.Type == "sendonly" {
			add(notTaken)
		}
	}
	if failed := max(state.Errors, state.PullErrors); failed > 0 {
		add("Failed: " + count(failed, "item") + ".")
	}
	if state.ReceiveOnlyTotalItems > 0 {
		add("Changed only here: " + count(state.ReceiveOnlyTotalItems, "item") + ".")
	}
	return strings.Join(lines, "\n")
}

// folderLocal tells whether this computer has the latest version of all.
func folderLocal(state syncthing.FolderStatus) string {
	if state.NeedTotalItems > 0 || state.ReceiveOnlyTotalItems > 0 {
		return "old"
	}
	return "yes"
}

// folderSync is the color of the dot in the file tree. It must mean the same for
// a folder as for the files in it: a folder that is being scanned was in sync at
// the last scan, just like they were. That it is scanned is for the words.
// Before the first scan nobody knows.
func folderSync(status Status, local string, scanned bool) Role {
	switch {
	case status.Role == Error:
		return Error
	case !scanned:
		return Muted
	case slices.Contains([]string{"Paused", "Unshared", "Unknown"}, status.Text):
		return Muted
	case local == "old":
		return Warning
	}
	return Success
}

// trouble counts what is wrong below a directory.
type trouble struct{ failed, behind, changed int }

func (t trouble) status() Status {
	switch {
	case t.failed > 0:
		return Status{count(t.failed, "item") + " failed", Error}
	case t.behind > 0:
		return Status{count(t.behind, "item") + " out of sync", Warning}
	}
	return Status{count(t.changed, "item") + " changed only here", Warning}
}

func (t trouble) help() string {
	lines := []string{"Not everything in this directory is up to date. Open it to see where."}
	for _, one := range []struct {
		name  string
		items int
	}{{"Failed", t.failed}, {"Out of sync", t.behind}, {"Changed only here", t.changed}} {
		if one.items > 0 {
			lines = append(lines, one.name+": "+count(one.items, "item")+".")
		}
	}
	return strings.Join(lines, "\n")
}
