// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

package session

import (
	"strings"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/syncthing"
)

func TestEachFolderStateHasAMeaning(t *testing.T) {
	two := []syncthing.FolderDevice{{}, {}}
	texts := map[string]bool{}
	see := func(folder syncthing.Folder, state syncthing.FolderStatus) string {
		t.Helper()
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
	for _, want := range []string{"Out of sync: 3 items, 2.0 KiB.", "send only", "Failed: 1 item."} {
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
	if !strings.Contains(top["a"].Help, "Out of sync: 2 items.") {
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
