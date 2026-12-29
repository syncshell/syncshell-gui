// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/files"
	"github.com/syncshell/syncshell-gui/core/session"
	"github.com/syncshell/syncshell-gui/core/syncthing"
)

func ask[T any](l live, name string, q session.Question) T {
	l.Helper()
	raw, _ := json.Marshal(q)
	answer, err := l.Ask(l.Context(), name, raw)
	if err != nil {
		l.Fatalf("%s: %v", name, err)
	}
	return answer.(T)
}

func TestFilesOfAFolder(t *testing.T) {
	world, l := start(t, 18610+200)
	world.Phone.Stop()
	l.wait("a quiet world", synced)
	here, there := world.Laptop.Files(), world.Server.Files()
	put := func(root, name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(here, ".stignore", "*.log\n")
	put(here, "same.txt", "one")
	put(here, "own.log", "mine")
	put(here, "plan.sync-conflict-20261226-101112-ABCDEFG.txt", "copy")
	put(there, "sub/deep.txt", "deep")
	_ = l.try("folder.rescan", session.Args{ID: "documents"})
	q := session.Question{ID: "documents"}
	find := func(q session.Question, name string) *session.Entry {
		entries := ask[session.Listing](l, "files.list", q).Entries
		at := slices.IndexFunc(entries, func(one session.Entry) bool { return one.Name == name })
		if at < 0 {
			return nil
		}
		return &entries[at]
	}
	l.wait("the server's file", func(s session.State) bool { return synced(s) && find(q, "sub") != nil })
	for name, want := range map[string]session.Entry{
		"same.txt": {Local: "yes", Sync: session.Success},
		"own.log":  {Local: "yes", Sync: session.Muted, Status: session.Status{Text: "Ignored", Role: session.Muted}},
		"sub":      {Local: "yes", Sync: session.Success},
		"plan.sync-conflict-20261226-101112-ABCDEFG.txt": {Local: "yes", Sync: session.Success,
			Status: session.Status{Text: "Conflict Copy", Role: session.Warning}},
	} {
		got := find(q, name)
		if got == nil || got.Local != want.Local || got.Sync != want.Sync || got.Status != want.Status || got.Help == "" {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
	if find(q, ".stignore") != nil || find(q, ".stfolder") != nil {
		t.Error("Syncthing's own files must not show")
	}

	info := func(path string) session.FileInfo {
		return ask[session.FileInfo](l, "files.info", session.Question{ID: "documents", Path: path})
	}
	l.wait("the server to have it", func(session.State) bool {
		one := info("same.txt")
		return one.Same && len(one.Available) == 1 && one.Available[0].Name == "server" && one.Global.By == "laptop"
	})
	if one := info("own.log"); one.Global.Exists || !one.Local.Exists {
		t.Errorf("ignored: %+v", one)
	}

	// Send only: the server changes and adds something that is not taken.
	if err := world.Laptop.API(t.Context(), "PATCH", "config/folders/documents", map[string]any{"type": "sendonly"}, nil); err != nil {
		t.Fatal(err)
	}
	l.wait("send only", func(s session.State) bool { return folder(s, "documents").Type == "Send Only" && synced(s) })
	put(there, "same.txt", "two, and longer")
	put(there, "new.txt", "new")
	put(there, "sub/more.txt", "more")
	l.wait("both to differ", func(s session.State) bool { return folder(s, "documents").Need != "" && find(q, "new.txt") != nil })
	l.wait("their states", func(session.State) bool {
		old, fresh, sub := find(q, "same.txt"), find(q, "new.txt"), find(q, "sub")
		return old.Local == "old" && old.Status.Text == "Newer Elsewhere" &&
			fresh != nil && fresh.Local == "" && fresh.Sync == session.Warning && fresh.Status.Text == "Not Here Yet" &&
			sub.Status.Text == "1 item out of sync" && sub.Local == "old"
	})
	if one := info("new.txt"); one.Local.Exists || !one.Global.Exists || one.Same {
		t.Errorf("only elsewhere: %+v", one)
	}

	hits := ask[[]files.Hit](l, "files.search", session.Question{Text: "same"})
	if len(hits) != 1 || hits[0].Path != "same.txt" {
		t.Errorf("hits: %+v", hits)
	}
	put(here, "fresh.txt", "new")
	_ = l.try("folder.rescan", session.Args{ID: "documents"})
	l.wait("a search that knows the new file", func(session.State) bool {
		return len(ask[[]files.Hit](l, "files.search", session.Question{Text: "fresh"})) == 1
	})
	if _, err := l.Ask(t.Context(), "files.list", []byte(`{"id":"documents","path":"../.."}`)); err == nil {
		t.Error("a path outside the folder must be refused")
	}
}

func TestConflictGetsItsNameBack(t *testing.T) {
	world, l := start(t, 18840)
	world.Phone.Stop()
	l.wait("a quiet world", synced)
	here := world.Laptop.Files()
	copy := "plan.sync-conflict-20261226-101112-ABCDEFG.txt"
	for name, text := range map[string]string{copy: "copy", "plan.txt": "current"} {
		if err := os.WriteFile(filepath.Join(here, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list := ask[[]session.Conflict](l, "conflicts", session.Question{})
	if len(list) != 1 || list[0].Path != "plan.txt" || list[0].Current == nil || len(list[0].Copies) != 1 {
		t.Fatalf("conflicts: %+v", list)
	}
	args := session.Args{ID: "documents", Path: copy}
	l.refused("Nothing was changed", "conflict.restore", args)
	if text, _ := os.ReadFile(filepath.Join(here, "plan.txt")); string(text) != "current" {
		t.Fatalf("the current file was replaced: %q", text)
	}
	if err := os.Remove(filepath.Join(here, "plan.txt")); err != nil {
		t.Fatal(err)
	}
	l.do("conflict.restore", args)
	if text, _ := os.ReadFile(filepath.Join(here, "plan.txt")); string(text) != "copy" {
		t.Errorf("restored: %q", text)
	}
	if list := ask[[]session.Conflict](l, "conflicts", session.Question{}); len(list) != 0 {
		t.Errorf("conflicts left: %+v", list)
	}
}

// A space at the start makes it another file, not a typing mistake.
func TestTheRightCopyGetsItsNameBack(t *testing.T) {
	world, l := start(t, 19060)
	world.Phone.Stop()
	l.wait("a quiet world", synced)
	here, copy := world.Laptop.Files(), "plan.sync-conflict-20261226-101112-ABCDEFG.txt"
	for name, text := range map[string]string{copy: "without", " " + copy: "with"} {
		if err := os.WriteFile(filepath.Join(here, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l.do("conflict.restore", session.Args{ID: "documents", Path: " " + copy})
	for name, want := range map[string]string{" plan.txt": "with", copy: "without"} {
		if text, _ := os.ReadFile(filepath.Join(here, name)); string(text) != want {
			t.Errorf("%q has %q", name, text)
		}
	}
}

func TestSettingsAndLogs(t *testing.T) {
	world, l := start(t, 18850+20)
	world.Phone.Stop()
	l.wait("a quiet world", synced)
	l.do("config.patch", session.Args{ID: "options", Values: map[string]any{"maxSendKbps": 7}})
	config := ask[map[string]any](l, "config", session.Question{})
	if options := config["options"].(map[string]any); options["maxSendKbps"] != 7.0 || options["urAccepted"] != -1.0 {
		t.Errorf("options: %+v", options)
	}
	if picture := ask[[]byte](l, "qr", session.Question{}); len(picture) < 100 || string(picture[1:4]) != "PNG" {
		t.Errorf("the picture of the ID has %d bytes", len(picture))
	}
	lines := ask[[]syncthing.Line](l, "logs", session.Question{})
	if !slices.ContainsFunc(lines, func(one syncthing.Line) bool { return strings.Contains(one.Message, "Ready to synchronize") }) {
		t.Errorf("logs: %+v", lines)
	}
	if later := ask[[]syncthing.Line](l, "logs", session.Question{Text: lines[len(lines)-1].When.Format(time.RFC3339Nano)}); len(later) >= len(lines) {
		t.Errorf("%d of %d lines are new", len(later), len(lines))
	}
}

func TestLocalChangesInAReceiveOnlyFolder(t *testing.T) {
	world, l := start(t, 18860)
	world.Phone.Stop()
	l.wait("a quiet world", synced)
	here, there := world.Laptop.Files(), world.Server.Files()
	put := func(root, name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"changed.txt", "deleted.txt", "both.txt"} {
		put(there, name, "one")
	}
	is := func(name, local, text string) func(session.State) bool {
		return func(session.State) bool {
			entries := ask[session.Listing](l, "files.list", session.Question{ID: "documents"}).Entries
			at := slices.IndexFunc(entries, func(one session.Entry) bool { return one.Name == name })
			return at >= 0 && entries[at].Local == local && entries[at].Status.Text == text
		}
	}
	for _, name := range []string{"changed.txt", "deleted.txt", "both.txt"} {
		l.wait(name, is(name, "yes", ""))
	}
	if err := world.Laptop.API(t.Context(), "PATCH", "config/folders/documents", map[string]any{"type": "receiveonly"}, nil); err != nil {
		t.Fatal(err)
	}
	l.wait("receive only", func(s session.State) bool { return folder(s, "documents").Type == "Receive Only" && synced(s) })
	put(here, "changed.txt", "mine, and longer")
	put(here, "added.txt", "mine")
	if err := os.Remove(filepath.Join(here, "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	_ = l.try("folder.rescan", session.Args{ID: "documents"})
	l.wait("a local change", is("changed.txt", "old", "Locally Changed"))
	l.wait("a local file", is("added.txt", "old", "Locally Changed"))
	l.wait("a local deletion", is("deleted.txt", "", "Locally Deleted"))
	l.wait("the folder's state", func(s session.State) bool {
		one := folder(s, "documents")
		return one.Status.Text == "Local Additions" && one.Local == "old"
	})

	// Changed here first, then there: the cluster wins. What was here becomes a
	// conflict copy, which is a local change too (docs: "Folder Types").
	put(here, "both.txt", "mine")
	_ = l.try("folder.rescan", session.Args{ID: "documents"})
	l.wait("changed here", is("both.txt", "old", "Locally Changed"))
	put(there, "both.txt", "theirs, and much longer")
	l.wait("the version from there", is("both.txt", "yes", ""))
	l.wait("a conflict copy that is a local change", func(session.State) bool {
		entries := ask[session.Listing](l, "files.list", session.Question{ID: "documents"}).Entries
		return slices.ContainsFunc(entries, func(one session.Entry) bool {
			return files.Original(one.Name) == "both.txt" && one.Status.Text == "Locally Changed"
		})
	})
}
