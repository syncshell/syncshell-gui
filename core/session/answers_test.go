// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/syncshell/syncshell-gui/core/syncthing"
)

// clientOf is a client of a stand-in that answers every request with answer.
func clientOf(t *testing.T, answer http.HandlerFunc) *syncthing.Client {
	t.Helper()
	server := httptest.NewServer(answer)
	t.Cleanup(server.Close)
	config := filepath.Join(t.TempDir(), "config.xml")
	text := `<configuration><gui><address>` + server.Listener.Addr().String() + `</address><apikey>k</apikey></gui></configuration>`
	if err := os.WriteFile(config, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	client, err := syncthing.NewClient(config)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// Syncthing's lists have an end. What is behind it must not look up to date.
func TestAFullListSaysNothingAboutTheRest(t *testing.T) {
	client := clientOf(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/db/need" {
			fmt.Fprintf(w, `{"state":"idle","needTotalItems":%d}`, listLimit+1)
			return
		}
		fmt.Fprint(w, `{"rest":[{"name":"a"}`+strings.Repeat(`,{"name":"a"}`, listLimit-1)+`]}`)
	})
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "behind.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state := State{Folders: []Folder{{ID: "a", Path: root, Status: Status{"Out of Sync", Warning}}}}
	listing, err := (&Session{}).list(t.Context(), client, state, Question{ID: "a"})
	if err != nil || len(listing.Entries) != 2 {
		t.Fatalf("%+v, %v", listing, err)
	}
	if one := listing.Entries[1]; one.Name != "behind.txt" || one.Sync != Muted || listing.Note == "" {
		t.Errorf("%+v, note %q", one, listing.Note)
	}
}

// A Syncthing that ends in the middle resets the connection. By then, it can
// have done what it was asked for.
func TestAResetConnectionMayHaveChangedSomething(t *testing.T) {
	client := clientOf(t, func(w http.ResponseWriter, r *http.Request) {
		connection, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = connection.(*net.TCPConn).SetLinger(0)
		_ = connection.Close()
	})
	s := &Session{client: client}
	err := s.Do(t.Context(), "folder.pause", []byte(`{"id":"a","paused":true}`))
	if err == nil || !strings.Contains(err.Error(), "may still have been made") {
		t.Errorf("got %v", err)
	}
}
