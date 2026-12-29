// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/session"
)

func TestAllAtOnceAndIgnore(t *testing.T) {
	world, l := start(t, 18880)
	server, phone := world.Server.ID, world.Phone.ID
	l.wait("two requests", func(s session.State) bool { return synced(s) && len(s.Requests) == 2 })

	says := func(text string) func(session.State) bool {
		return func(s session.State) bool { return s.Connection.Status.Text == text }
	}
	l.do("folder.add", session.Args{Name: "Own", Path: filepath.Join(t.TempDir(), "own")})
	l.wait("two folders", func(s session.State) bool { return len(s.Folders) == 2 })
	l.do("folder.pause", session.Args{ID: "documents", Paused: true})
	l.wait("a visible pause", says("1 Folder Paused"))
	l.do("folders.pause", session.Args{Paused: true})
	l.wait("a visible pause of all", says("All Folders Paused"))
	l.do("folders.pause", session.Args{})
	l.wait("all folders again", says("Up to Date"))
	scans := func() string {
		var stats map[string]struct{ LastScan string }
		if err := world.Laptop.API(t.Context(), "GET", "stats/folder", nil, &stats); err != nil {
			t.Fatal(err)
		}
		return stats["documents"].LastScan
	}
	before := scans()
	time.Sleep(1100 * time.Millisecond) // it counts in seconds
	l.do("folders.rescan", session.Args{})
	for end := time.Now().Add(20 * time.Second); scans() == before; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the folder was not scanned")
		}
	}
	l.do("devices.pause", session.Args{Paused: true})
	l.wait("all devices paused", says("All Devices Paused"))
	var devices []struct {
		DeviceID string
		Paused   bool
	}
	if err := world.Laptop.API(t.Context(), "GET", "config/devices", nil, &devices); err != nil {
		t.Fatal(err)
	}
	for _, one := range devices {
		if one.Paused == (one.DeviceID == world.Laptop.ID) {
			t.Errorf("paused = %v, this device = %v", one.Paused, one.DeviceID == world.Laptop.ID)
		}
	}
	l.do("devices.pause", session.Args{})
	l.wait("all devices again", says("Up to Date"))

	// Ignored means that they no longer ask, although they keep trying. What was
	// ignored before stays ignored.
	older := []any{map[string]any{"id": "older", "label": "Older", "time": "2026-12-01T12:00:00Z"}}
	if err := world.Laptop.API(t.Context(), "PATCH", "config/devices/"+server, map[string]any{"ignoredFolders": older}, nil); err != nil {
		t.Fatal(err)
	}
	l.wait("both to ask", func(s session.State) bool { return len(s.Requests) == 2 })
	l.do("request.ignore", session.Args{DeviceID: phone, Name: "phone"})
	l.do("request.ignore", session.Args{DeviceID: server, ID: "photos", Name: "Photos"})
	l.wait("no request", func(s session.State) bool { return len(s.Requests) == 0 })
	var config struct {
		RemoteIgnoredDevices []struct{ DeviceID, Name string }
		Folders              []struct{ ID string }
		Devices              []struct {
			DeviceID       string
			IgnoredFolders []struct{ ID, Label string }
		}
	}
	if err := world.Laptop.API(t.Context(), "GET", "config", nil, &config); err != nil {
		t.Fatal(err)
	}
	if len(config.RemoteIgnoredDevices) != 1 || config.RemoteIgnoredDevices[0].DeviceID != phone ||
		len(config.Folders) != 2 || len(config.Devices) != 2 {
		t.Errorf("config = %+v", config)
	}
	for _, one := range config.Devices {
		names := []string{}
		for _, folder := range one.IgnoredFolders {
			names = append(names, folder.ID)
		}
		slices.Sort(names)
		if one.DeviceID == server && !slices.Equal(names, []string{"older", "photos"}) {
			t.Errorf("ignored folders = %+v", one)
		}
	}
}

func TestOverrideAndRevert(t *testing.T) {
	world, l := start(t, 18900+20)
	world.Phone.Stop()
	l.wait("a quiet world", synced)
	here, there := world.Laptop.Files(), world.Server.Files()
	put := func(root, name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	holds := func(root, name, text string) func(session.State) bool {
		return func(session.State) bool {
			found, err := os.ReadFile(filepath.Join(root, name))
			return err == nil && string(found) == text || err != nil && text == ""
		}
	}
	kind := func(value string) {
		t.Helper()
		if err := world.Laptop.API(t.Context(), "PATCH", "config/folders/documents", map[string]any{"type": value}, nil); err != nil {
			t.Fatal(err)
		}
	}
	settle := func(want string) func(session.State) bool {
		return func(s session.State) bool { return folder(s, "documents").Settle == want }
	}
	put(there, "plan.txt", "one")
	l.wait("the plan", holds(here, "plan.txt", "one"))

	kind("sendonly")
	l.wait("send only", func(s session.State) bool { return folder(s, "documents").Type == "Send Only" && synced(s) })
	put(there, "plan.txt", "changed there")
	l.wait("override offered", settle("override"))
	l.do("folder.override", session.Args{ID: "documents"})
	l.wait("the old plan there", holds(there, "plan.txt", "one"))
	l.wait("nothing to settle", settle(""))

	kind("receiveonly")
	l.wait("receive only", func(s session.State) bool { return folder(s, "documents").Type == "Receive Only" && synced(s) })
	put(here, "plan.txt", "changed here")
	put(here, "extra.txt", "extra")
	_ = l.try("folder.rescan", session.Args{ID: "documents"})
	l.wait("revert offered", settle("revert"))
	l.do("folder.revert", session.Args{ID: "documents"})
	l.wait("the plan from there", holds(here, "plan.txt", "one"))
	l.wait("no extra file", holds(here, "extra.txt", ""))
}

// A PUT fills in what the versioning of a folder lacks from the defaults, and
// then old versions could be deleted.
func TestNothingTouchesTheVersioning(t *testing.T) {
	world, l := start(t, 18940+20)
	phone := world.Phone.ID
	l.wait("two requests", func(s session.State) bool { return synced(s) && len(s.Requests) == 2 })
	api := func(method, path string, body, result any) {
		t.Helper()
		if err := world.Laptop.API(t.Context(), method, path, body, result); err != nil {
			t.Fatal(err)
		}
	}
	params := func() map[string]string {
		var folder struct {
			Versioning struct{ Params map[string]string }
		}
		api("GET", "config/folders/documents", nil, &folder)
		return folder.Versioning.Params
	}
	api("PATCH", "config/folders/documents", map[string]any{
		"versioning": map[string]any{"type": "simple", "params": map[string]string{"keep": "9"}}}, nil)
	api("PATCH", "config/defaults/folder", map[string]any{ // last, or the folder has it already
		"versioning": map[string]any{"type": "simple", "params": map[string]string{"keep": "5", "cleanoutDays": "3"}}}, nil)
	if _, has := params()["cleanoutDays"]; has {
		t.Fatal("the test needs a folder without this parameter")
	}
	for _, all := range []string{"Folders", "Devices"} {
		action := strings.ToLower(all) + ".pause"
		l.do(action, session.Args{Paused: true})
		l.wait("all paused", func(s session.State) bool { return s.Connection.Status.Text == "All "+all+" Paused" })
		l.do(action, session.Args{})
	}
	l.refused("versioning", "request.ignore", session.Args{DeviceID: phone, Name: "phone"})
	if now := params(); len(now) != 1 || now["keep"] != "9" {
		t.Errorf("versioning = %v", now)
	}
}

// Syncthing lays a new list of devices over the old one, place by place. What an
// entry does not name, it takes from the one that was there.
func TestANewMemberGetsNothingFromARemovedOne(t *testing.T) {
	world, l := start(t, 18980)
	server, phone := world.Server.ID, world.Phone.ID
	l.wait("two requests", func(s session.State) bool { return synced(s) && len(s.Requests) == 2 })
	l.do("device.add", session.Args{ID: phone, Name: "phone"})
	type member struct{ DeviceID, EncryptionPassword, IntroducedBy string }
	var folder struct{ Devices []member }
	api := func(method string, body, result any) {
		t.Helper()
		if err := world.Laptop.API(t.Context(), method, "config/folders/documents", body, result); err != nil {
			t.Fatal(err)
		}
	}
	// Syncthing sorts the members by ID and gives a new one what was in its place.
	// IDs are random here, so both of the old ones have something to take over.
	api("PATCH", map[string]any{"devices": []member{{world.Laptop.ID, "own", server}, {server, "secret", server}}}, nil)
	api("GET", nil, &folder)
	for _, one := range folder.Devices {
		if one.EncryptionPassword == "" || one.IntroducedBy == "" {
			t.Fatalf("nothing to take over: %+v", folder.Devices)
		}
	}
	folder.Devices = nil
	l.do("folder.edit", session.Args{ID: "documents", Share: []string{phone}, Unshare: []string{server}})
	api("GET", nil, &folder)
	found := false
	for _, one := range folder.Devices {
		found = found || one.DeviceID == phone
		if one.DeviceID == server || one.DeviceID == phone && (one.EncryptionPassword != "" || one.IntroducedBy != "") {
			t.Errorf("member = %+v", one)
		}
	}
	if !found {
		t.Errorf("members = %+v", folder.Devices)
	}
}

// A directory of the user becomes a Web UI that Syncthing serves.
func TestAnOwnWebUI(t *testing.T) {
	world, l := start(t, 19020)
	l.wait("a synced folder", synced)
	known := func() (names []string) {
		for _, one := range ask[session.WebUIs](l, "webuis", session.Question{}).Known {
			names = append(names, one.Theme+"="+one.Label)
		}
		return names
	}
	if all := known(); !slices.Contains(all, "default=Syncthing") || !slices.Contains(all, "dark=Syncthing, dark") {
		t.Errorf("known = %v", all)
	}
	place := filepath.Join(ask[session.WebUIs](l, "webuis", session.Question{}).Directory, "mine")
	if !strings.HasPrefix(place, world.Laptop.Root) {
		t.Fatalf("the directory is not in the test world: %s", place)
	}
	if err := os.MkdirAll(place, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(place, "index.html"), []byte("<title>mine</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	world.Laptop.Stop()
	l.wait("syncthing gone", func(s session.State) bool { return !s.Connection.Online })
	if err := world.Laptop.Serve(t.Context()); err != nil {
		t.Fatal(err)
	}
	l.wait("syncthing again", func(s session.State) bool { return s.Connection.Online })
	if all := known(); !slices.Contains(all, "mine=mine") {
		t.Fatalf("known = %v", all)
	}
	// Its web server starts again, which can cut off its own answer.
	change, _ := json.Marshal(session.Args{ID: "gui", Values: map[string]any{"theme": "mine"}})
	if err := l.Session.Do(t.Context(), "config.patch", change); err != nil && !strings.Contains(err.Error(), "may still have been made") {
		t.Fatal(err)
	}
	l.wait("my page", func(s session.State) bool {
		response, err := http.Get(s.WebUI)
		if err != nil {
			return false
		}
		defer response.Body.Close()
		page, _ := io.ReadAll(response.Body)
		return strings.Contains(string(page), "<title>mine</title>")
	})
}
