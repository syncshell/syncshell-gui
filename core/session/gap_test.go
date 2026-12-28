// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/syncshell/syncshell-gui/core/session"
)

// Syncthing keeps a limited number of events. If too much happens at once, some
// are gone before anybody asked, and the list of changes must not lack them.
func TestLostEventsLeaveNoHole(t *testing.T) {
	world, _ := start(t, 19000)
	world.Phone.Stop()
	config, err := os.ReadFile(world.Laptop.ConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	address := regexp.MustCompile(`(?s)<gui.*?<address>(.*?)</address>`).FindSubmatch(config)[1]
	target, _ := url.Parse("http://" + string(address))
	proxy := httputil.NewSingleHostReverseProxy(target)
	lost := false
	proxy.ModifyResponse = func(response *http.Response) error {
		if response.Request.URL.Path != "/rest/events" {
			return nil
		}
		var events []map[string]any
		if err := json.NewDecoder(response.Body).Decode(&events); err != nil {
			return err
		}
		// Syncthing forgets the oldest ones, so nothing before the lost one stays.
		at := slices.IndexFunc(events, func(event map[string]any) bool {
			data, _ := json.Marshal(event["data"])
			return event["type"] == "LocalChangeDetected" && strings.Contains(string(data), "lost.txt")
		})
		lost = lost || at >= 0
		events = events[at+1:]
		body, _ := json.Marshal(events)
		response.Body = io.NopCloser(bytes.NewReader(body))
		response.ContentLength = int64(len(body))
		response.Header.Set("Content-Length", strconv.Itoa(len(body)))
		return nil
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = target.Host
		proxy.ServeHTTP(w, r)
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "config.xml")
	if err := os.WriteFile(path, bytes.Replace(config, address, []byte(server.Listener.Addr().String()), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &session.Session{ConfigPath: path}
	go s.Run(t.Context())
	l := live{t, s}
	l.wait("a quiet world", synced)
	for _, name := range []string{"lost.txt", "later.txt"} {
		if err := os.WriteFile(filepath.Join(world.Laptop.Files(), name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = l.try("folder.rescan", session.Args{ID: "documents"})
	}
	l.wait("both changes", func(s session.State) bool {
		has := func(name string) bool {
			return slices.ContainsFunc(s.Changes, func(one session.Change) bool { return one.Path == name })
		}
		return has("lost.txt") && has("later.txt")
	})
	if !lost {
		t.Error("no event was lost, so this tested nothing")
	}
}
