// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"cmp"
	"slices"
	"strings"

	"github.com/syncshell/syncshell-gui/core/syncthing"
)

// What a state means, in one short line. The facts are from Syncthing's
// documentation: "An Intro to the GUI", "Folder Types", "Understanding
// Synchronization" and GET /rest/db/status. Failed Items, Unexpected Items and
// Starting are not in there, but in its Web UI and engine.
var meanings = map[string]string{
	"Unknown":              "Syncthing has said nothing about this folder yet.",
	"Unshared":             "Not shared with another device yet.",
	"Paused":               "On hold. Its files are not compared.",
	"Stopped":              "Stopped by an error. Its files are not compared.",
	"Up to Date":           "This device has the latest version.",
	"Starting":             "Syncthing is starting the folder.",
	"Waiting to Scan":      "Waiting for other folders before scanning.",
	"Scanning":             "Looking for changes on this device.",
	"Waiting to Sync":      "Waiting for other folders before syncing.",
	"Preparing to Sync":    "Gathering the changes to synchronize.",
	"Syncing":              "Downloading changes from other devices.",
	"Waiting to Clean":     "Waiting to remove old versions of files.",
	"Cleaning Versions":    "Removing old versions of files.",
	"Out of Sync":          "Not everything here is the latest version.",
	"Failed Items":         "Some items could not be synchronized.",
	"Waiting for a Device": "No connected device can send the missing files.\nIt goes on when one is there.",
	"Local Additions":      "Receive only: changes made here are not sent.",
	"Unexpected Items":     "Only encrypted data belongs here.",

	"Ignored":           "Left out by the ignore patterns, not synchronized.",
	"Conflict Copy":     "Changed on two devices, and this copy lost.\nIt is synced like any other file.",
	"Not Here Yet":      "The latest version is not here yet.",
	"Newer Elsewhere":   "Another device has the latest version.",
	"Deleted Elsewhere": "Deleted on another device, still here.",
	"Locally Changed":   "Changed only here.\nReceive only: this is not sent to others.",
	"Locally Deleted":   "Deleted only here.\nReceive only: this is not sent to others.",
	"Unexpected Item":   "Only encrypted data belongs here.",
}

// What the state of everything means, where a folder has no such state or the
// line would speak of one folder only.
var allMeanings = map[string]string{
	"Up to Date":          "This device has the latest version of all files.\nYou are all set!",
	"Out of Sync":         "Some folders do not have the latest version of everything.",
	"All Folders Paused":  "Nothing is synced until you resume one.",
	"All Devices Paused":  "Nothing is synced until you resume one.",
	"No Other Devices":    "Add a device to sync with.",
	"No Device Connected": "Changes are synced as soon as another device is there.",
}

func overallHelp(text string) string {
	if help := cmp.Or(allMeanings[text], meanings[text]); help != "" || !strings.HasSuffix(text, "Paused") {
		return help
	}
	return "The others are still synced."
}

const notTaken = "Send only: changes from others are not applied."

// folderHelp has the numbers first, as headings, and then what they mean.
func folderHelp(folder syncthing.Folder, status Status, state folderState) string {
	if folder.Paused || status.Text == "Unknown" {
		return meanings[status.Text]
	}
	var lines []string
	add := func(line string) { lines = append(lines, line) }
	if failed := max(state.Errors, state.PullErrors); state.fails() {
		add("Failed: " + count(failed, "item"))
	}
	if state.NeedTotalItems > 0 {
		add("Out of sync: " + need(state.NeedTotalItems, state.NeedBytes))
	}
	if state.ReceiveOnlyTotalItems > 0 {
		name := "Changed only here: "
		if folder.Type == "receiveencrypted" {
			name = "Unexpected: "
		}
		add(name + count(state.ReceiveOnlyTotalItems, "item"))
	}
	add(meanings[status.Text])
	if state.Error != "" {
		add(state.Error)
	}
	if state.WatchError != "" {
		add("Changes are only found by a full scan: " + state.WatchError)
	}
	if state.NeedTotalItems > 0 && folder.Type == "sendonly" {
		add(notTaken)
	}
	return strings.Join(lines, "\n")
}

// folderLocal tells whether this device has the latest version of all.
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
func folderSync(status Status, local string, scanned, fails bool) Role {
	switch {
	case status.Role == Error || fails:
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
	var lines []string
	for _, one := range []struct {
		name  string
		items int
	}{{"Failed", t.failed}, {"Out of sync", t.behind}, {"Changed only here", t.changed}} {
		if one.items > 0 {
			lines = append(lines, one.name+": "+count(one.items, "item"))
		}
	}
	return strings.Join(append(lines, "Open this directory to see where."), "\n")
}
