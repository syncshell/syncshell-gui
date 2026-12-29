// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package syncthing

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Whatever is asked for, a refusal is an error and never the answer.
func TestARefusalIsNoAnswer(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Header.Get("X-API-Key")+" "+r.URL.String())
		http.Error(w, "not today", http.StatusForbidden)
	}))
	defer server.Close()
	client := &Client{URL: server.URL, key: "secret"}
	var result any
	_, picture := client.QR(t.Context(), "A B")
	for name, err := range map[string]error{
		"Get":     client.Get(t.Context(), "system/status", nil, &result),
		"GetPage": client.GetPage(t.Context(), "themes.json", &result),
		"QR":      picture,
	} {
		var refused *Error
		if !errors.As(err, &refused) || refused.Status != http.StatusForbidden || !strings.Contains(err.Error(), "not today") {
			t.Errorf("%s: %v", name, err)
		}
	}
	want := "secret /qr/?text=A+B|secret /rest/system/status?|secret /themes.json?"
	if got := strings.Join(asked, "|"); got != want {
		t.Errorf("asked for %s", got)
	}
}

// Ubuntu 24.04 and Debian 13 still have Syncthing 1, where the level is a number.
func TestLinesOfTheLogBeforeSyncthing2(t *testing.T) {
	for _, level := range []string{`2`, `"WARN"`} {
		var line Line
		text := `{"when":"2026-12-29T12:00:00Z","message":"no space","level":` + level + `}`
		if err := json.Unmarshal([]byte(text), &line); err != nil || line.Message != "no space" {
			t.Errorf("%s: %v, %+v", level, err, line)
		}
	}
}
