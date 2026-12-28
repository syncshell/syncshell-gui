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
	"sync/atomic"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/session"
)

// Each folder is a request of its own. If all of them had to wait until their
// time is up, a window with many folders would look connected for half an hour.
func TestAFreezeDuringTheLoadIsNoticed(t *testing.T) {
	t.Parallel()
	var frozen atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/rest/")
		if path == "db/status" {
			frozen.Store(true)
		}
		if frozen.Load() || path == "events" && r.URL.Query().Get("timeout") != "0" {
			<-r.Context().Done()
			return
		}
		answer := map[string]string{
			"config": `{"devices":[{"deviceID":"ME"}],"folders":[{"id":"a","devices":[{"deviceID":"ME"}]},
				{"id":"b","devices":[{"deviceID":"ME"}]}]}`,
			"system/status": `{"myID":"ME"}`,
			"events":        "[]",
			"events/disk":   "[]",
		}[path]
		if answer == "" {
			answer = "{}"
		}
		fmt.Fprint(w, answer)
	}))
	defer server.Close()
	config := filepath.Join(t.TempDir(), "config.xml")
	text := `<configuration><gui><address>` + server.Listener.Addr().String() + `</address><apikey>k</apikey></gui></configuration>`
	if err := os.WriteFile(config, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &session.Session{ConfigPath: config}
	go s.Run(t.Context())
	l := live{t, s}
	l.wait("the folders", func(s session.State) bool { return s.Connection.Online && len(s.Folders) == 2 })
	start := time.Now()
	l.wait("the loss", func(s session.State) bool { return !s.Connection.Online })
	if took := time.Since(start); took > 12*time.Second { // the heartbeat: 3 s, and 5 s for its answer
		t.Error("it looked connected for", took)
	}
}
