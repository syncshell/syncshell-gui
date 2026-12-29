// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/syncshell/syncshell-gui/core/fixture"
	"github.com/syncshell/syncshell-gui/core/session"
)

// Two devices offer one folder, one of them encrypted. What counts is whose
// offer is accepted.
func TestOnlyTheOffersOwnDeviceMakesItEncrypted(t *testing.T) {
	for device, want := range map[string]string{attic: "receiveencrypted", phone: "sendreceive"} {
		synctest.Test(t, func(t *testing.T) {
			fake := newFake()
			fake.folders = object{"photos": object{"offeredBy": object{
				attic: object{"label": "Photos", "receiveEncrypted": true}, phone: object{"label": "Photos"}}}}
			fake.config["defaults"].(object)["folder"].(object)["rescanIntervalS"] = 7200.0
			s := &session.Session{ConfigPath: fakes.serve(t, fake)}
			go s.Run(t.Context())
			time.Sleep(2 * time.Second)
			args, _ := json.Marshal(session.Args{ID: "photos", Name: "Photos", Path: "/data/photos", Share: []string{device}})
			if err := s.Do(t.Context(), "folder.add", args); err != nil {
				t.Fatal(err)
			}
			both, _ := json.Marshal(session.Args{ID: "photos", Share: []string{attic, phone}})
			if err := s.Do(t.Context(), "folder.edit", both); err == nil || !strings.Contains(err.Error(), "sends this folder") {
				t.Errorf("a plain and an encrypted one at once: %v", err)
			}
			if got := fake.find("folders", "photos")["type"]; got != want {
				t.Errorf("the offer of %s became %v", device, got)
			}
			if every := fake.find("folders", "photos")["rescanIntervalS"]; every != 7200.0 {
				t.Errorf("a chosen interval became %v", every)
			}
		})
	}
}

// Where a password is needed, sharing without one is refused. Syncthing would
// take it, and then drop the connection to that device again and again.
func TestNothingIsSharedWithoutThePasswordItNeeds(t *testing.T) {
	for _, one := range []struct {
		what, action string
		args         session.Args
		offer        object
		untrusted    bool
		want         string
		password     string // that it has already
	}{
		{"the device expects it", "folder.edit", session.Args{ID: "docs", Share: []string{phone}}, object{"remoteEncrypted": true}, false, "may only have this folder encrypted", ""},
		{"the same as a new folder", "folder.add", session.Args{ID: "new", Name: "New", Path: "/data/new", Share: []string{phone}}, object{"remoteEncrypted": true}, false, "may only have this folder encrypted", ""},
		{"it sends it so", "folder.edit", session.Args{ID: "docs", Share: []string{phone}}, object{"receiveEncrypted": true}, false, "but yours is not", ""},
		{"it is not trusted", "folder.edit", session.Args{ID: "docs", Share: []string{phone}}, nil, true, "marked as untrusted", ""},
		{"it is not trusted, but has the password", "folder.edit", session.Args{ID: "docs", Share: []string{phone}}, nil, true, "", "secret"},
		{"the device expects it, and gets it", "folder.edit", session.Args{ID: "docs", Share: []string{phone}, Passwords: map[string]string{phone: "new"}}, object{"remoteEncrypted": true}, false, "", ""},
		{"also in a new folder", "folder.add", session.Args{ID: "new", Name: "New", Path: "/data/new", Share: []string{phone}, Passwords: map[string]string{phone: "new"}}, object{"remoteEncrypted": true}, false, "", ""},
		{"it is not trusted, and gets one", "folder.edit", session.Args{ID: "docs", Share: []string{phone}, Passwords: map[string]string{phone: "new"}}, nil, true, "", ""},
		{"it sends the folder as it is", "folder.edit", session.Args{ID: "docs", Share: []string{phone}, Passwords: map[string]string{phone: "new"}}, object{}, false, "without a password", ""},
		{"none of it", "folder.edit", session.Args{ID: "docs", Share: []string{phone}}, object{}, false, "", ""},
	} {
		synctest.Test(t, func(t *testing.T) {
			fake := newFake()
			fake.folders = object{}
			if one.offer != nil {
				fake.folders[one.args.ID] = object{"offeredBy": object{phone: one.offer}}
			}
			fake.find("devices", phone)["untrusted"] = one.untrusted
			if one.password != "" {
				docs := fake.find("folders", "docs")
				docs["devices"] = append(docs["devices"].([]any), object{"deviceID": phone, "encryptionPassword": one.password})
			}
			s := &session.Session{ConfigPath: fakes.serve(t, fake)}
			go s.Run(t.Context())
			time.Sleep(2 * time.Second)
			for id := range fake.folders { // it still counts when it is dismissed
				gone, _ := json.Marshal(session.Args{ID: id, DeviceID: phone})
				if err := s.Do(t.Context(), "request.dismiss", gone); err != nil {
					t.Fatal(err)
				}
			}
			time.Sleep(2 * time.Second)
			fake.writes = nil
			args, _ := json.Marshal(one.args)
			err := s.Do(t.Context(), one.action, args)
			if (err == nil) != (one.want == "") || err != nil && !strings.Contains(err.Error(), one.want) {
				t.Errorf("%s: %v", one.what, err)
			}
			if err == nil && one.args.Passwords != nil {
				fake.at(func() {
					folder := fake.find("folders", one.args.ID)
					if !slices.ContainsFunc(folder["devices"].([]any), func(member any) bool {
						return member.(object)["deviceID"] == phone && member.(object)["encryptionPassword"] == "new"
					}) {
						t.Errorf("%s: %v", one.what, folder["devices"])
					}
				})
			}
			if err != nil && len(fake.writes) > 0 {
				t.Errorf("%s: refused, but %v", one.what, fake.writes)
			}
		})
	}
}

func TestANewDeviceKeepsTheNameItHas(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		s := &session.Session{ConfigPath: fakes.serve(t, fake)}
		go s.Run(t.Context())
		time.Sleep(2 * time.Second)
		args, _ := json.Marshal(session.Args{ID: "NEWDEVA-4"})
		if err := s.Do(t.Context(), "device.add", args); err != nil {
			t.Fatal(err)
		}
		if name := fake.find("devices", "NEWDEVA-4")["name"]; name != "" { // Syncthing fills it in
			t.Errorf("name = %q", name)
		}
	})
}

// The same with real Syncthings: a server that stores a folder encrypted offers
// it to somebody who has it as it is.
func TestARealServerExpectsThePassword(t *testing.T) {
	const port = 19080
	world, l := start(t, port)
	post := func(d *fixture.Daemon, path string, body object) {
		if err := d.API(t.Context(), "POST", path, body, nil); err != nil {
			t.Fatal(err)
		}
	}
	laptop, server, phone := world.Laptop, world.Server, world.Phone
	mine := func(d *fixture.Daemon, kind string, members ...any) object {
		return object{"id": "mine", "label": "Mine", "path": filepath.Join(d.Root, "Mine"), "type": kind, "devices": members}
	}
	id := func(d *fixture.Daemon) object { return object{"deviceID": d.ID} }
	at := func(port int) []string { return []string{fmt.Sprintf("tcp://127.0.0.1:%d", port)} }
	post(server, "config/devices", object{"deviceID": phone.ID, "name": "phone", "addresses": at(port + 5)})
	post(phone, "config/devices", object{"deviceID": server.ID, "name": "server", "addresses": at(port + 4)})
	post(phone, "config/folders", mine(phone, "sendreceive", id(phone), object{"deviceID": server.ID, "encryptionPassword": "secret"}))
	post(server, "config/folders", mine(server, "receiveencrypted", id(server), id(phone), id(laptop)))
	post(laptop, "config/folders", mine(laptop, "sendreceive", id(laptop)))
	l.wait("the server's offer", func(s session.State) bool {
		return slices.ContainsFunc(s.Requests, func(one session.Request) bool { return one.FolderID == "mine" && one.Known })
	})
	l.refused("may only have this folder encrypted", "folder.edit", session.Args{ID: "mine", Share: []string{server.ID}})
}
