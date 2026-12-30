// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/syncthing"
)

func TestEachFolderStateHasAMeaning(t *testing.T) {
	two := []syncthing.FolderDevice{{}, {}}
	texts := map[string]bool{}
	see := func(folder syncthing.Folder, answer syncthing.FolderStatus) string {
		t.Helper()
		state := folderState{FolderStatus: answer}
		if answer.Errors+answer.PullErrors > 0 {
			state.failed = []syncthing.FileError{{Path: "x", Error: "permission denied"}}
		}
		status := folderStatus(folder, state)
		texts[status.Text] = true
		if meanings[status.Text] == "" {
			t.Errorf("%+v: %q has no meaning", state, status.Text)
		}
		return folderHelp(folder, status, state)
	}
	// All of lib/model/folderstate.go.
	for _, state := range []string{"", "idle", "starting", "scanning", "scan-waiting", "sync-waiting", "sync-preparing",
		"syncing", "cleaning", "clean-waiting", "error"} {
		see(syncthing.Folder{Devices: two}, syncthing.FolderStatus{State: state})
	}
	see(syncthing.Folder{}, syncthing.FolderStatus{State: "idle"})
	see(syncthing.Folder{Paused: true}, syncthing.FolderStatus{})
	see(syncthing.Folder{Devices: two, Type: "receiveonly"}, syncthing.FolderStatus{State: "idle", ReceiveOnlyTotalItems: 1})
	see(syncthing.Folder{Devices: two, Type: "receiveencrypted"}, syncthing.FolderStatus{State: "idle", ReceiveOnlyTotalItems: 1})
	help := see(syncthing.Folder{Devices: two, Type: "sendonly"},
		syncthing.FolderStatus{State: "idle", NeedTotalItems: 3, NeedBytes: 2048, Errors: 1})
	for _, want := range []string{"Failed: 1 item\nOut of sync: 3 items, 2.0 KiB\n", "Send only: "} {
		if !strings.Contains(help, want) {
			t.Errorf("%q is not in %q", want, help)
		}
	}
	if len(texts) != 16 {
		t.Errorf("%d different states: %v", len(texts), texts)
	}
}

func TestTroubleShowsUpToTheTop(t *testing.T) {
	file := func(name string) syncthing.File { return syncthing.File{Name: name} }
	x := exceptions{
		need: []syncthing.File{file("now.txt"), file("next.txt"), file("old.txt"), file("both.txt"), file("new.txt"), {Name: "gone.txt", Deleted: true},
			file("a/b/one"), file("a/b/two"), file("a/broken"), file("c/one")},
		loading: 1,
		queued:  1,
		changed: []syncthing.File{file("mine.txt"), file("both.txt"), {Name: "removed.txt", Deleted: true}, file("d/mine")},
		failed:  []syncthing.FileError{{Path: "a/broken", Error: "denied"}},
	}
	see := func(directory string, here ...string) map[string]*Entry {
		rows := map[string]*Entry{}
		for _, name := range here {
			rows[name] = &Entry{Name: name, Local: "yes", Sync: Success}
		}
		x.mark(rows, directory, "Send & Receive", time.Now())
		return rows
	}
	check := func(rows map[string]*Entry, name, local string, sync Role, text string) {
		t.Helper()
		one := rows[name]
		if one == nil || one.Local != local || one.Sync != sync || one.Status.Text != text {
			t.Errorf("%s = %+v", name, one)
		}
	}
	top := see("", "now.txt", "next.txt", "both.txt", "old.txt", "gone.txt", "same.txt", "mine.txt", "a", "c", "d", "e")
	check(top, "now.txt", "old", Warning, "Syncing")
	check(top, "next.txt", "old", Warning, "Queued")
	check(top, "both.txt", "old", Warning, "Newer Elsewhere")
	check(top, "old.txt", "old", Warning, "Newer Elsewhere")
	check(top, "new.txt", "", Warning, "Not Here Yet")
	check(top, "gone.txt", "old", Warning, "Deleted Elsewhere")
	check(top, "same.txt", "yes", Success, "")
	check(top, "mine.txt", "old", Warning, "Locally Changed")
	check(top, "removed.txt", "", Warning, "Locally Deleted")
	check(top, "a", "old", Error, "1 item failed")
	check(top, "c", "old", Warning, "1 item out of sync")
	check(top, "d", "old", Warning, "1 item changed only here")
	check(top, "e", "yes", Success, "")
	if !strings.Contains(top["a"].Help, "Out of sync: 2 items\n") {
		t.Errorf("help = %q", top["a"].Help)
	}
	inside := see("a", "b", "broken", "fine")
	check(inside, "b", "old", Warning, "2 items out of sync")
	check(inside, "broken", "old", Error, "Failed: denied")
	check(inside, "fine", "yes", Success, "")
	if len(inside) != 3 {
		t.Errorf("rows of a = %v", inside)
	}
}

func TestNowIsOneLine(t *testing.T) {
	folder := func(label, status, need string) Folder {
		return Folder{Label: label, Status: Status{Text: status}, Need: need}
	}
	quiet := folder("Music", "Up to Date", "")
	for _, one := range []struct {
		transfers map[string]map[string]transfer
		folders   []Folder
		want      Status
	}{
		{nil, []Folder{quiet}, Status{"Nothing to download", Success}},
		{nil, nil, Status{"Nothing to download", Success}},
		{map[string]map[string]transfer{"a": {"x": {Done: 1 << 20, Total: 4 << 20}, "y": {Done: 0, Total: 1 << 20}}}, []Folder{quiet},
			Status{"Downloading 2 files: 1.0 MiB of 5.0 MiB", Info}},
		{nil, []Folder{quiet, folder("Films", "Syncing", "2 items")}, Status{"Syncing Films", Info}},
		{nil, []Folder{folder("A", "Scanning", ""), folder("B", "Scanning", "")}, Status{"Scanning 2 folders", Warning}},
		{nil, []Folder{folder("A", "Paused", ""), folder("B", "Paused", "")}, Status{"All folders paused", Warning}},
		{nil, []Folder{folder("A", "Paused", ""), quiet}, Status{"Nothing to download", Success}},
		{nil, []Folder{quiet, folder("Films", "Out of Sync", "1 item")}, Status{"Nothing is moving, Films is out of sync", Warning}},
	} {
		d := newData()
		d.transfers = one.transfers
		if got := d.now(one.folders); got != one.want {
			t.Errorf("now = %+v, want %+v", got, one.want)
		}
	}
}

func TestTheDotOfAFolderMeansTheSameAsThatOfAFile(t *testing.T) {
	two := []syncthing.FolderDevice{{}, {}}
	for _, one := range []struct {
		folder syncthing.Folder
		state  syncthing.FolderStatus
		want   Role
	}{
		{syncthing.Folder{Devices: two}, syncthing.FolderStatus{State: "idle"}, Success},
		{syncthing.Folder{Devices: two}, syncthing.FolderStatus{State: "scanning"}, Success},
		{syncthing.Folder{Devices: two}, syncthing.FolderStatus{State: "scanning", NeedTotalItems: 1}, Warning},
		{syncthing.Folder{Devices: two}, syncthing.FolderStatus{State: "syncing", NeedTotalItems: 1}, Warning},
		{syncthing.Folder{Devices: two}, syncthing.FolderStatus{State: "cleaning"}, Success},
		{syncthing.Folder{Devices: two, Type: "receiveonly"}, syncthing.FolderStatus{State: "idle", ReceiveOnlyTotalItems: 1}, Warning},
		{syncthing.Folder{Devices: two}, syncthing.FolderStatus{State: "idle", Errors: 1}, Error},
		{syncthing.Folder{Devices: two}, syncthing.FolderStatus{State: "error"}, Error},
		{syncthing.Folder{Devices: two, Paused: true}, syncthing.FolderStatus{}, Muted},
		{syncthing.Folder{}, syncthing.FolderStatus{State: "idle"}, Muted},
		{syncthing.Folder{Devices: two}, syncthing.FolderStatus{}, Muted},
	} {
		if got := folderSync(folderStatus(one.folder, folderState{FolderStatus: one.state}), folderLocal(one.state), true, false); got != one.want {
			t.Errorf("%+v: %s, want %s", one.state, got, one.want)
		}
	}
}

func TestNobodyKnowsAFolderBeforeItsFirstScan(t *testing.T) {
	if got := folderSync(Status{"Scanning", Warning}, "yes", false, false); got != Muted {
		t.Errorf("dot = %s", got)
	}
}

func TestTheStateOfAllIsNeverBetterThanOne(t *testing.T) {
	is := func(texts ...string) (folders []Folder) {
		for _, text := range texts {
			folders = append(folders, Folder{Status: Status{Text: text}, Paused: text == "Paused"})
		}
		return folders
	}
	device := func(text string) Device { return Device{Status: Status{Text: text}, Paused: text == "Paused"} }
	near, far := []Device{device("Up to Date"), device("Disconnected")}, []Device{device("Disconnected")}
	for _, one := range []struct {
		folders []Folder
		devices []Device
		want    string
	}{
		{is("Up to Date", "Unshared"), near, "Up to Date"},
		{is("Up to Date", "Out of Sync"), near, "Out of Sync"},
		{is("Local Additions", "Unexpected Items"), near, "Unexpected Items"},
		{is("Out of Sync", "Waiting to Scan"), near, "Waiting to Scan"},
		{is("Scanning", "Syncing", "Out of Sync"), near, "Syncing"},
		{is("Syncing", "Failed Items"), near, "Needs Attention"},
		{is("Up to Date", "Paused"), near, "1 Folder Paused"},
		{is("Paused", "Paused"), far, "All Folders Paused"},
		{is("Up to Date"), []Device{device("Paused")}, "All Devices Paused"},
		{is("Up to Date"), far, "No Device Connected"},
		{is("Unshared"), nil, "No Other Devices"},
		{is("Up to Date", "Dreaming"), near, "Dreaming"},
	} {
		if got := overall(one.folders, one.devices); got.Text != one.want {
			t.Errorf("%+v: %q, want %q", one.folders, got.Text, one.want)
		}
	}
}

func TestShortPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // on Windows
	for path, want := range map[string]string{
		home:                                 "~",
		home + "/Music":                      "~/Music",
		home + "/Syncthing/notes/":           "~/Syncthing/notes",
		home + "/Syncthing/projects/station": ".../projects/station",
		home + "2/a":                         ".../" + filepath.Base(home) + "2/a",
		"/srv/data":                          "/srv/data",
		"/srv/data/films/old":                ".../films/old",
		"~/Syncthing/projects/station":       ".../projects/station",
	} {
		if got := shortPath(path); got != want {
			t.Errorf("%s: %q, not %q", path, got, want)
		}
	}
}
