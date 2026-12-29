// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/syncshell/syncshell-gui/core/session"
)

// online runs a test against a fake Syncthing that the core has read.
func online(t *testing.T, prepare func(*fakeSyncthing), test func(*fakeSyncthing, *session.Session, func(string, session.Args) string)) {
	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		prepare(fake)
		s := &session.Session{ConfigPath: fakes.serve(t, fake)}
		go s.Run(t.Context())
		time.Sleep(2 * time.Second)
		test(fake, s, func(action string, args session.Args) string {
			raw, _ := json.Marshal(args)
			if err := s.Do(t.Context(), action, raw); err != nil {
				return err.Error()
			}
			return ""
		})
	})
}

func nothing(*fakeSyncthing) {}

// at changes or reads the fake while the core is asking it.
func (f *fakeSyncthing) at(what func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	what()
}

// Cancel and Add again: the second one comes before the first is in the state.
func TestASecondAddFindsTheFirst(t *testing.T) {
	online(t, nothing, func(fake *fakeSyncthing, _ *session.Session, do func(string, session.Args) string) {
		before := len(fake.list("folders"))
		said := make(chan string, 2)
		for range 2 {
			go func() { said <- do("folder.add", session.Args{Name: "New", Path: "/data/new"}) }()
		}
		if both := <-said + <-said; both != `"New" already syncs this directory` || len(fake.list("folders")) != before+1 {
			t.Errorf("%q, %d folders", both, len(fake.list("folders"))-before)
		}
		do("device.add", session.Args{ID: "NEWDEVA-4"})
		if got := do("device.add", session.Args{ID: "NEWDEVA-4", Name: "Again"}); got != "This device is already in your list" {
			t.Errorf("device: %q", got)
		}
	})
}

// The question was about another folder that had the same ID.
func TestOnlyTheFolderInTheQuestionIsTouched(t *testing.T) {
	for _, action := range []string{"folder.remove", "folder.revert", "folder.override"} {
		online(t, nothing, func(fake *fakeSyncthing, _ *session.Session, do func(string, session.Args) string) {
			var shown string
			fake.at(func() {
				docs := fake.find("folders", "docs")
				shown = docs["path"].(string)
				docs["path"], fake.writes = "/somewhere/else", nil
			})
			got := do(action, session.Args{ID: "docs", Path: shown})
			fake.at(func() {
				if !strings.Contains(got, "taken its place") || len(fake.writes) > 0 {
					t.Errorf("%s: %q, %v", action, got, fake.writes)
				}
			})
			if got := do(action, session.Args{ID: "docs", Path: "/somewhere/else", Type: "Receive Encrypted"}); !strings.Contains(got, "taken its place") {
				t.Errorf("%s of another type: %q", action, got)
			}
			if got := do(action, session.Args{ID: "docs", Path: "/somewhere/else", Type: "Send & Receive"}); got != "" {
				t.Errorf("%s: %q", action, got)
			}
		})
	}
}

// Syncthing reads and changes no single folder with a slash in its ID, but does this.
func TestRevertAndOverrideWorkWithASlashInTheID(t *testing.T) {
	add := func(fake *fakeSyncthing) {
		fake.config["folders"] = append(fake.list("folders"), object{"id": "a/b", "label": "Slash", "path": "/data/slash", "devices": []any{}})
	}
	online(t, add, func(_ *fakeSyncthing, _ *session.Session, do func(string, session.Args) string) {
		for _, action := range []string{"folder.revert", "folder.override"} {
			if got := do(action, session.Args{ID: "a/b", Path: "/data/slash"}); got != "" {
				t.Errorf("%s: %q", action, got)
			}
			if got := do(action, session.Args{ID: "a/b", Path: "/data/before"}); !strings.Contains(got, "taken its place") {
				t.Errorf("%s of another one: %q", action, got)
			}
		}
	})
}

func TestPauseAllDoesNotStopAtAFolderItCannotChange(t *testing.T) {
	add := func(fake *fakeSyncthing) {
		fake.config["folders"] = append([]any{object{"id": "a/b", "label": "Slash", "path": "/data/slash", "devices": []any{}}}, fake.list("folders")...)
	}
	online(t, add, func(fake *fakeSyncthing, _ *session.Session, do func(string, session.Args) string) {
		if got := do("folders.pause", session.Args{Paused: true}); got != "Slash: Its ID has a slash, so only the Web UI can change it" {
			t.Errorf("said %q", got)
		}
		for _, one := range fake.list("folders") {
			if folder := one.(object); folder["paused"] != true && folder["id"] != "a/b" {
				t.Errorf("%v goes on syncing", folder["id"])
			}
		}
	})
}

func TestWhatAnOfferSaidStillCounts(t *testing.T) {
	offer := func(kind string) func(*fakeSyncthing) {
		return func(fake *fakeSyncthing) {
			fake.folders = object{"new": object{"offeredBy": object{phone: object{"label": "New", kind: true}}}}
		}
	}
	add := session.Args{ID: "new", Name: "New", Path: "/data/new", Share: []string{phone}, DeviceID: phone}
	// Dismissed here, and then the connection to Syncthing is lost: it still counts.
	online(t, offer("remoteEncrypted"), func(fake *fakeSyncthing, _ *session.Session, do func(string, session.Args) string) {
		do("request.dismiss", session.Args{ID: "new", DeviceID: phone})
		fake.at(fake.freeze)
		time.Sleep(time.Minute)
		fake.at(fake.thaw)
		time.Sleep(time.Minute)
		if got := do("folder.add", add); !strings.Contains(got, "may only have this folder encrypted") {
			t.Errorf("dismissed: %q", got)
		}
	})
	online(t, offer("remoteEncrypted"), func(_ *fakeSyncthing, _ *session.Session, do func(string, session.Args) string) {
		do("request.ignore", session.Args{ID: "new", DeviceID: phone, Name: "New"})
		time.Sleep(5 * time.Second)
		if got := do("folder.add", add); !strings.Contains(got, "may only have this folder encrypted") {
			t.Errorf("ignored: %q", got)
		}
	})
	// The device changed its offer while the form was open.
	online(t, offer("plain"), func(fake *fakeSyncthing, _ *session.Session, do func(string, session.Args) string) {
		encrypted := add
		encrypted.Encrypted = true
		if got := do("folder.add", encrypted); got != "" || fake.find("folders", "new")["type"] == "receiveencrypted" {
			t.Errorf("changed: %q, %v", got, fake.find("folders", "new"))
		}
	})
	// Dismissed in the Web UI, or taken back: that looks the same, and sharing it
	// as it is could break the connection.
	online(t, offer("remoteEncrypted"), func(fake *fakeSyncthing, _ *session.Session, do func(string, session.Args) string) {
		fake.at(func() {
			fake.withdraw("new", phone)
			fake.event("PendingFoldersChanged", object{})
		})
		time.Sleep(5 * time.Second)
		if got := do("folder.add", add); !strings.Contains(got, "may only have this folder encrypted") {
			t.Errorf("gone: %q", got)
		}
	})
	// Any other offer that was taken back is forgotten.
	online(t, offer("receiveEncrypted"), func(fake *fakeSyncthing, _ *session.Session, do func(string, session.Args) string) {
		fake.at(func() {
			fake.withdraw("new", phone)
			fake.event("PendingFoldersChanged", object{})
		})
		time.Sleep(5 * time.Second)
		if got := do("folder.add", add); got != "" || fake.find("folders", "new")["type"] == "receiveencrypted" {
			t.Errorf("taken back: %q, %v", got, fake.find("folders", "new"))
		}
	})
	// Its form was open when it went.
	online(t, offer("receiveEncrypted"), func(fake *fakeSyncthing, s *session.Session, do func(string, session.Args) string) {
		if requests := s.State().Requests; !slices.ContainsFunc(requests, func(one session.Request) bool { return one.Encrypted }) {
			t.Errorf("the page does not learn it: %+v", requests)
		}
		fake.at(func() {
			fake.withdraw("new", phone)
			fake.event("PendingFoldersChanged", object{})
		})
		time.Sleep(5 * time.Second)
		encrypted := add
		encrypted.Encrypted = true
		if got := do("folder.add", encrypted); got != "" || fake.find("folders", "new")["type"] != "receiveencrypted" {
			t.Errorf("%q, %v", got, fake.find("folders", "new"))
		}
	})
}

// The same directory by another way is still the same.
func TestALinkIsNoOtherPlace(t *testing.T) {
	root := t.TempDir()
	real, link := filepath.Join(root, "real"), filepath.Join(root, "link")
	if err := errors.Join(os.Mkdir(real, 0o700), os.Symlink(real, link)); err != nil {
		t.Skip(err)
	}
	online(t, func(fake *fakeSyncthing) { fake.find("folders", "docs")["path"] = real }, func(_ *fakeSyncthing, s *session.Session, do func(string, session.Args) string) {
		if got := do("folder.add", session.Args{Name: "New", Path: link}); !strings.Contains(got, "already syncs this directory") {
			t.Errorf("%q", got)
		}
		inside, _ := json.Marshal(session.Question{Text: filepath.Join(link, "not/there/yet")})
		if name, err := s.Ask(t.Context(), "folder.overlap", inside); err != nil || name == "" {
			t.Errorf("inside: %v, %v", name, err)
		}
	})
}

// Two folders share the files that lie in both, and Syncthing says nothing.
func TestOverlappingFolders(t *testing.T) {
	online(t, nothing, func(fake *fakeSyncthing, s *session.Session, do func(string, session.Args) string) {
		docs := fake.find("folders", "docs")["path"].(string)
		above := docs[:strings.LastIndex(docs, "/")]
		for path, want := range map[string]bool{docs + "/inside": true, docs + "/a/b/": true, docs + "x": false, "/elsewhere": false, "": false, above: true} {
			raw, _ := json.Marshal(session.Question{Text: path})
			if name, err := s.Ask(t.Context(), "folder.overlap", raw); err != nil || (name != "") != want {
				t.Errorf("%q: %v, %v", path, name, err)
			}
		}
		var other string
		for _, one := range fake.list("folders") {
			if id := one.(object)["id"].(string); id != "docs" {
				other = id
			}
		}
		move := session.Args{ID: "folders/" + other, Values: map[string]any{"path": docs + "/"}}
		if got := do("config.patch", move); !strings.Contains(got, "already syncs this directory") {
			t.Errorf("%s moved: %q", other, got)
		}
		if got := do("config.patch", session.Args{ID: "folders/docs", Values: map[string]any{"path": docs}}); got != "" {
			t.Errorf("its own path: %q", got)
		}
		// The page escapes a plus, Go does not.
		do("folder.add", session.Args{ID: "a+b", Name: "Plus", Path: "/data/plus"})
		if got := do("config.patch", session.Args{ID: "folders/a%2Bb", Values: map[string]any{"path": "/data/plus/"}}); strings.Contains(got, "already syncs") {
			t.Errorf("its own path, with a plus: %q", got)
		}
	})
}

// A file behind the first 1,000 is there when somebody looks for it.
func TestAFileBehindTheFirstThousandIsListed(t *testing.T) {
	world, l := start(t, 19160)
	l.wait("a synced folder", synced)
	if err := os.MkdirAll(world.Laptop.Files()+"/many", 0o700); err != nil {
		t.Fatal(err)
	}
	for number := range 1200 {
		if err := os.WriteFile(fmt.Sprintf("%s/many/f%04d", world.Laptop.Files(), number), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l.do("folder.rescan", session.Args{ID: "documents"})
	list := func(name string) session.Listing {
		raw, _ := json.Marshal(session.Question{ID: "documents", Path: "many", Text: name})
		got, err := l.Session.Ask(t.Context(), "files.list", raw)
		if err != nil {
			t.Fatal(err)
		}
		return got.(session.Listing)
	}
	has := func(listing session.Listing, name string) bool {
		return slices.ContainsFunc(listing.Entries, func(one session.Entry) bool { return one.Name == name })
	}
	if got := list(""); len(got.Entries) != 1000 || got.More != 200 || has(got, "f1150") {
		t.Errorf("%d entries, %d more", len(got.Entries), got.More)
	}
	if got := list("f1150"); len(got.Entries) != 1001 || got.More != 199 || !has(got, "f1150") {
		t.Errorf("asked for: %d entries, %d more", len(got.Entries), got.More)
	}
}
