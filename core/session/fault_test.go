// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

package session_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/syncshell/syncshell-gui/core/session"
)

func synced(s session.State) bool {
	f := folder(s, "documents")
	return s.Connection.Online && f != nil && f.Status.Text == "Up to Date" &&
		len(f.Shares) == 1 && f.Shares[0].Status.Text == "Up to Date"
}

func TestARepairedFolderLosesItsError(t *testing.T) {
	world, l := start(t, 18690)
	world.Phone.Stop()
	l.wait("a quiet world", synced)
	away := world.Laptop.Files() + "-away"
	if err := os.Rename(world.Laptop.Files(), away); err != nil {
		t.Fatal(err)
	}
	_ = l.try("folder.rescan", session.Args{ID: "documents"})
	l.wait("the error", func(s session.State) bool {
		return folder(s, "documents").Status.Text == "Stopped" && folder(s, "documents").Error != ""
	})
	if err := os.Rename(away, world.Laptop.Files()); err != nil {
		t.Fatal(err)
	}
	_ = l.try("folder.rescan", session.Args{ID: "documents"})
	l.wait("a healthy folder", func(s session.State) bool { return synced(s) && folder(s, "documents").Error == "" })
}

func TestFailedFilesAreNamedWhileRunning(t *testing.T) {
	world, l := start(t, 18700+30)
	world.Phone.Stop()
	l.wait("a quiet world", synced)
	named := func(path string) func(session.State) bool {
		return func(s session.State) bool {
			f := folder(s, "documents")
			return f.Status.Text == "Failed Items" && slices.ContainsFunc(f.Errors, func(one session.PathError) bool {
				return one.Path == path && one.Error != ""
			})
		}
	}
	locked := filepath.Join(world.Laptop.Files(), "locked.txt")
	if err := os.WriteFile(locked, []byte("x"), 0); err != nil {
		t.Fatal(err)
	}
	_ = l.try("folder.rescan", session.Args{ID: "documents"})
	l.wait("the unreadable file", named("locked.txt"))
	if err := os.Remove(locked); err != nil {
		t.Fatal(err)
	}
	_ = l.try("folder.rescan", session.Args{ID: "documents"})
	l.wait("no failure", synced)

	// A download that cannot be finished.
	if err := os.MkdirAll(filepath.Join(world.Laptop.Files(), ".syncthing.bad.txt.tmp", "in"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(world.Server.Files(), "bad.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	l.wait("the failed download", named("bad.txt"))
}

func TestAnEncryptedOfferIsAcceptedAsOne(t *testing.T) {
	world, l := start(t, 18750)
	world.Phone.Stop()
	l.wait("a quiet world", synced)
	server := world.Server
	vault := map[string]any{"id": "vault", "label": "Vault", "path": filepath.Join(server.Root, "Vault"), "devices": []any{
		map[string]any{"deviceID": server.ID},
		map[string]any{"deviceID": world.Laptop.ID, "encryptionPassword": "secret"},
	}}
	if err := server.API(t.Context(), "POST", "config/folders", vault, nil); err != nil {
		t.Fatal(err)
	}
	l.wait("the offer", func(s session.State) bool {
		return slices.ContainsFunc(s.Requests, func(r session.Request) bool { return r.FolderID == "vault" })
	})
	l.do("folder.add", session.Args{ID: "vault", Name: "Vault", Path: filepath.Join(world.Laptop.Root, "Vault"),
		Share: []string{server.ID}})
	l.wait("a working folder", func(s session.State) bool {
		f := folder(s, "vault")
		return f != nil && f.Type == "Receive Encrypted" && f.Status.Text == "Up to Date" && f.Shares[0].Status.Text == "Up to Date"
	})
}
