// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"crypto/rand"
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

// The other computer is switched off in the middle of a download. Nobody has to
// repair that, and it goes on by itself.
func TestADeviceGoesAwayDuringADownload(t *testing.T) {
	world, l := start(t, 19140)
	l.wait("a quiet world", synced)
	if err := world.Server.API(t.Context(), "PATCH", "config/options",
		map[string]any{"maxSendKbps": 2000, "limitBandwidthInLan": true}, nil); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 60<<20)
	_, _ = rand.Read(big)
	if err := os.WriteFile(filepath.Join(world.Server.Files(), "big.bin"), big, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := world.Server.API(t.Context(), "POST", "db/scan?folder=documents", nil, nil); err != nil {
		t.Fatal(err)
	}
	l.wait("the download", func(s session.State) bool {
		return len(s.Transfers) == 1 && folder(s, "documents").Status.Text == "Syncing"
	})
	world.Server.Stop()
	red := false
	l.wait("that it waits", func(s session.State) bool {
		one := folder(s, "documents")
		red = red || one.Status.Text == "Failed Items"
		return one.Status.Text == "Waiting for a Device" && one.Sync == session.Warning && len(one.Errors) == 0
	})
	if red {
		t.Error("it said Failed Items on the way")
	}
	if err := world.Server.Serve(t.Context()); err != nil {
		t.Fatal(err)
	}
	l.wait("that it goes on", func(s session.State) bool { return folder(s, "documents").Status.Text == "Syncing" })
}
