// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/session"
)

// A busy Syncthing can take a minute for everything. The names must not wait
// for that, and nothing may look better than what is known.
func TestTheNamesDoNotWaitForTheRest(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := map[string]string{
			"events": "[]",
			"config": `{"devices":[{"deviceID":"ME","name":"here"},{"deviceID":"YOU","name":"there"}],
				"folders":[{"id":"a","label":"A","devices":[{"deviceID":"ME"},{"deviceID":"YOU"}]}]}`,
			"system/status": `{"myID":"ME"}`,
		}[strings.TrimPrefix(r.URL.Path, "/rest/")]
		if answer == "" {
			<-release // everything else takes for ever
		}
		fmt.Fprint(w, answer)
	}))
	defer server.Close()
	defer close(release)
	config := filepath.Join(t.TempDir(), "config.xml")
	text := `<configuration><gui><address>` + server.Listener.Addr().String() + `</address><apikey>k</apikey></gui></configuration>`
	if err := os.WriteFile(config, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	states := make(chan session.State, 10)
	s := &session.Session{ConfigPath: config, OnState: func(state session.State) { states <- state }}
	go s.Run(t.Context())
	var state session.State
	for late := time.After(10 * time.Second); len(state.Folders) == 0; {
		select {
		case state = <-states:
		case <-late:
			t.Fatal("no names")
		}
	}
	folder, device := state.Folders[0], state.Devices[0]
	if folder.Label != "A" || device.Name != "there" || state.Self.Name != "here" {
		t.Errorf("names = %q, %q, %q", folder.Label, device.Name, state.Self.Name)
	}
	loading := session.Status{Text: "Loading", Role: session.Muted}
	for what, got := range map[string]session.Status{"folder": folder.Status, "member": folder.Shares[0].Status,
		"device": device.Status, "all": state.Connection.Status} {
		if got != loading {
			t.Errorf("%s = %+v", what, got)
		}
	}
	if !state.Loading || folder.Sync != session.Muted || folder.LastScan != "" || device.LastSeen != "" || folder.Size != "" {
		t.Errorf("something looks known: %+v, %+v", folder, device)
	}
}
