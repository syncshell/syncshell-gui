// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/fixture"
	"github.com/syncshell/syncshell-gui/core/session"
	"github.com/syncshell/syncshell-gui/core/syncthing"
)

type live struct {
	*testing.T
	*session.Session
}

func (l live) wait(what string, ok func(session.State) bool) session.State {
	l.Helper()
	deadline := time.Now().Add(30 * time.Second) // a request that hangs takes 20
	for time.Now().Before(deadline) {
		if state := l.State(); ok(state) {
			return state
		}
		time.Sleep(50 * time.Millisecond)
	}
	state, _ := json.MarshalIndent(l.State(), "", " ")
	l.Fatalf("timed out waiting for %s; state: %s", what, state)
	return session.State{}
}

func (l live) do(action string, args session.Args) {
	l.Helper()
	if err := l.try(action, args); err != nil {
		l.Fatalf("%s: %v", action, err)
	}
}

func (l live) try(action string, args session.Args) error {
	raw, _ := json.Marshal(args)
	return l.Do(context.Background(), action, raw)
}

func (l live) refused(reason, action string, args session.Args) {
	l.Helper()
	if err := l.try(action, args); err == nil || !strings.Contains(err.Error(), reason) {
		l.Errorf("%s: got %v, want %q", action, err, reason)
	}
}

func folder(state session.State, id string) *session.Folder {
	index := slices.IndexFunc(state.Folders, func(f session.Folder) bool { return f.ID == id })
	if index < 0 {
		return nil
	}
	return &state.Folders[index]
}

func device(state session.State, id string) *session.Device {
	index := slices.IndexFunc(state.Devices, func(d session.Device) bool { return d.ID == id })
	if index < 0 {
		return nil
	}
	return &state.Devices[index]
}

func start(t *testing.T, port int) (*fixture.World, live) {
	if _, err := exec.LookPath("syncthing"); err != nil || testing.Short() {
		t.Skip("needs a syncthing binary")
	}
	t.Parallel() // each world has its own ports
	world, err := fixture.Start(t.Context(), filepath.Join(t.TempDir(), "world"), port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(world.Stop)
	s := &session.Session{ConfigPath: world.Laptop.ConfigPath()}
	go s.Run(t.Context())
	return world, live{t, s}
}

func TestEveryActionAgainstRealDaemons(t *testing.T) {
	world, l := start(t, 18600)
	server, phone := world.Server.ID, world.Phone.ID

	l.wait("a synced folder and two requests", func(s session.State) bool {
		f := folder(s, "documents")
		return f != nil && f.Status.Text == "Up to Date" && len(s.Requests) == 2 &&
			len(f.Shares) == 1 && f.Shares[0].Status.Text == "Up to Date"
	})

	// A change on the server arrives by events alone.
	if err := os.WriteFile(filepath.Join(world.Server.Files(), "note.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	l.wait("the server's change", func(s session.State) bool {
		return len(s.Changes) == 1 && s.Changes[0].Path == "note.txt" && s.Changes[0].By == "server" &&
			folder(s, "documents").Size == "1 file, 5 B"
	})

	l.do("folder.pause", session.Args{ID: "documents", Paused: true})
	l.wait("a paused folder", func(s session.State) bool { return folder(s, "documents").Status.Text == "Paused" })
	l.refused("refused", "folder.rescan", session.Args{ID: "documents"})
	l.do("folder.pause", session.Args{ID: "documents"})
	l.wait("a resumed folder", func(s session.State) bool { return folder(s, "documents").Status.Text == "Up to Date" })
	l.do("folder.rescan", session.Args{ID: "documents"})

	l.do("device.pause", session.Args{ID: server, Paused: true})
	l.wait("a paused device", func(s session.State) bool { return device(s, server).Status.Text == "Paused" })
	l.do("device.pause", session.Args{ID: server})
	l.wait("a connected device", func(s session.State) bool { return device(s, server).Status.Text == "Up to Date" })
	l.do("device.rename", session.Args{ID: server, Name: "attic"})
	l.wait("a new name", func(s session.State) bool { return device(s, server).Name == "attic" })

	// Dismissing is "not now": the phone asks again when it reconnects. Until
	// then it must be quiet, or it can ask again before anybody looks.
	quiet := func(paused bool) {
		t.Helper()
		err := world.Phone.API(t.Context(), "PATCH", "config/devices/"+world.Laptop.ID, map[string]any{"paused": paused}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	quiet(true)
	l.do("request.dismiss", session.Args{DeviceID: phone})
	l.wait("one request less", func(s session.State) bool { return len(s.Requests) == 1 })
	quiet(false)
	l.wait("the phone to ask again", func(s session.State) bool { return len(s.Requests) == 2 })
	// Accept both requests: the phone as a device, the photos as a folder.
	l.do("device.add", session.Args{ID: phone, Name: "phone"})
	l.wait("the phone", func(s session.State) bool {
		d := device(s, phone)
		return d != nil && d.Status.Text == "Connected" && len(s.Requests) == 1
	})
	// The phone offers a folder that is already here. Accepting only shares it.
	if err := world.Phone.AddFolder(t.Context(), "documents", "Documents", world.Phone.Files(), world.Laptop); err != nil {
		t.Fatal(err)
	}
	l.wait("an offer of a known folder", func(s session.State) bool {
		return slices.ContainsFunc(s.Requests, func(r session.Request) bool {
			return r.Known && r.FolderID == "documents" && r.DeviceID == phone
		})
	})
	l.do("folder.edit", session.Args{ID: "documents", Share: []string{phone}})
	l.wait("both devices in the folder", func(s session.State) bool {
		return len(folder(s, "documents").Shares) == 2 && len(s.Requests) == 1
	})
	if label := folder(l.State(), "documents").Label; label != "Documents" {
		t.Errorf("sharing it changed its name to %q", label)
	}
	photos := filepath.Join(world.Laptop.Root, "Photos")
	l.do("folder.add", session.Args{ID: "photos", Name: "Photos", Path: photos, Share: []string{server}})
	l.wait("the photos", func(s session.State) bool {
		f := folder(s, "photos")
		return f != nil && f.Status.Text == "Up to Date" && len(f.Shares) == 1 && len(s.Requests) == 0
	})

	l.do("folder.edit", session.Args{ID: "photos", Name: "Pictures", Share: []string{phone}, Unshare: []string{server}})
	l.wait("other members", func(s session.State) bool {
		f := folder(s, "photos")
		return f.Label == "Pictures" && len(f.Shares) == 1 && f.Shares[0].ID == phone
	})

	own := filepath.Join(world.Laptop.Root, "Own")
	l.do("folder.add", session.Args{Name: "Own", Path: " " + own + " ", Share: []string{server}})
	added := l.wait("a new folder", func(s session.State) bool { return len(s.Folders) == 3 })
	index := slices.IndexFunc(added.Folders, func(f session.Folder) bool { return f.Label == "Own" })
	if index < 0 || len(added.Folders[index].ID) != 11 || added.Folders[index].Path != own {
		t.Fatalf("folders = %+v", added.Folders)
	}
	// The server knows nothing of it until it reconnects, and then declines.
	l.do("device.pause", session.Args{ID: server, Paused: true})
	l.wait("a paused device", func(s session.State) bool { return device(s, server).Status.Text == "Paused" })
	l.do("device.pause", session.Args{ID: server})
	l.wait("the server not to have it", func(s session.State) bool {
		f := folder(s, added.Folders[index].ID)
		return f.Shares[0].Status.Text == "Not Accepted" && device(s, server).Status.Text == "Up to Date"
	})
	kept := filepath.Join(own, "kept.txt")
	if err := os.WriteFile(kept, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	l.do("folder.remove", session.Args{ID: added.Folders[index].ID})
	l.wait("one folder less", func(s session.State) bool { return len(s.Folders) == 2 })
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("removing a folder must keep its files: %v", err)
	}
	l.do("device.remove", session.Args{ID: phone})
	l.wait("one device less", func(s session.State) bool {
		return len(s.Devices) == 1 && len(folder(s, "photos").Shares) == 0
	})

	l.refused("valid device ID", "device.add", session.Args{ID: "nonsense"})
	l.refused("ID of this device", "device.add", session.Args{ID: world.Laptop.ID})
	l.refused("already", "device.add", session.Args{ID: server})
	l.refused("already syncs this directory", "folder.add", session.Args{Name: "Second", Path: world.Laptop.Files() + "/"})
	l.refused("New folders go into", "folder.add", session.Args{Name: ".", Path: l.State().FolderRoot + "."})
	l.refused("full path", "folder.add", session.Args{Name: "Music", Path: "Music"})
	l.refused("full path", "folder.add", session.Args{Name: "Music", Path: "~music"})
	if runtime.GOOS != "windows" {
		l.refused("full path", "folder.add", session.Args{Name: "Music", Path: `~\music`})
	}
	l.refused("already", "folder.add", session.Args{ID: "documents", Name: "x", Path: own})
	l.refused("refused", "folder.pause", session.Args{ID: "missing"})
	l.refused("Unknown", "folder.destroy", session.Args{})

	readOnly := live{t, &session.Session{ReadOnly: true}}
	readOnly.refused("read-only", "folder.pause", session.Args{ID: "documents"})
}

func TestReconnectAndFreeze(t *testing.T) {
	world, l := start(t, 18610)
	// Loaded, not just online: a read that hangs is noticed later than a pulse.
	online := func(s session.State) bool {
		return s.Connection.Online && len(s.Folders) == 1 && len(s.Folders[0].Shares) == 1 &&
			s.Folders[0].Status.Text == "Up to Date" && s.Folders[0].Shares[0].Status.Text == "Up to Date"
	}
	offline := func(s session.State) bool {
		return !s.Connection.Online && len(s.Folders) == 1
	}
	l.wait("a connection", online)

	world.Laptop.Stop()
	l.wait("a lost connection that keeps the last state", offline)
	l.refused("Not connected", "folder.pause", session.Args{ID: "documents"})
	if err := world.Laptop.Serve(t.Context()); err != nil {
		t.Fatal(err)
	}
	l.wait("a new connection", online)

	if err := world.Laptop.Freeze(); errors.Is(err, errors.ErrUnsupported) {
		return
	} else if err != nil {
		t.Fatal(err)
	}
	l.wait("a frozen Syncthing to be noticed", offline)
	if err := world.Laptop.Thaw(); err != nil {
		t.Fatal(err)
	}
	l.wait("the thawed Syncthing", online)
}

// Syncthing numbers each event filter on its own. A cursor from the default
// filter can lie far ahead of the filtered one and then hides new events.
func TestCursorBelongsToItsFilter(t *testing.T) {
	world, l := start(t, 18620)
	l.wait("a connection", func(s session.State) bool { return s.Connection.Online })
	client, err := syncthing.NewClient(world.Laptop.ConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	types := []string{"FolderPaused"}
	var all []struct{ ID int64 }
	if err := world.Laptop.API(t.Context(), "GET", "events?limit=1&timeout=0", nil, &all); err != nil {
		t.Fatal(err)
	}
	cursor, err := client.EventCursor(t.Context(), types)
	if err != nil || cursor != 0 || len(all) != 1 || all[0].ID < 10 {
		t.Fatalf("filtered cursor %d, unfiltered %v, %v", cursor, all, err)
	}
	l.do("folder.pause", session.Args{ID: "documents", Paused: true})
	if events, err := client.Events(t.Context(), all[0].ID, 10, 2, types); err != nil || len(events) != 0 {
		t.Errorf("the wrong cursor saw %v, %v", events, err)
	}
	if events, err := client.Events(t.Context(), cursor, 10, 2, types); err != nil || len(events) != 1 {
		t.Errorf("the right cursor saw %v, %v", events, err)
	}
}
