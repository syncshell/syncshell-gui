// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/session"
	"github.com/syncshell/syncshell-gui/core/syncthing"
)

// A field that Syncthing calls differently one day would be empty here and
// nobody would notice. So every name that is read has to be in a real answer.
func TestARealSyncthingUsesTheNamesWeRead(t *testing.T) {
	world, l := start(t, 19100)
	l.wait("both offers", func(s session.State) bool { return synced(s) && len(s.Requests) == 2 })
	folder, server := url.QueryEscape("documents"), world.Server.ID
	for path, of := range map[string]any{
		"config":        syncthing.Config{},
		"system/status": syncthing.SystemStatus{},
		"system/connections": struct { // the total has no address and so on
			Connections map[string]syncthing.Connection `json:"connections"`
			Total       struct {
				At  time.Time `json:"at"`
				In  int64     `json:"inBytesTotal"`
				Out int64     `json:"outBytesTotal"`
			} `json:"total"`
		}{},
		"db/status?folder=" + folder:                           syncthing.FolderStatus{},
		"db/completion?folder=" + folder + "&device=" + server: syncthing.Completion{},
		"stats/folder":            map[string]syncthing.FolderStats{},
		"stats/device":            map[string]syncthing.DeviceStats{},
		"cluster/pending/devices": map[string]syncthing.PendingDevice{},
		"cluster/pending/folders": map[string]syncthing.PendingFolder{},
		"events?since=0&limit=5":  []syncthing.Event{},
		"config/restart-required": struct {
			X bool `json:"requiresRestart"`
		}{},
	} {
		var answer any
		if err := world.Laptop.API(t.Context(), "GET", path, nil, &answer); err != nil {
			t.Fatal(err)
		}
		hasNames(t, strings.SplitN(path, "?", 2)[0], answer, reflect.TypeOf(of))
	}
}

func hasNames(t *testing.T, where string, answer any, of reflect.Type) {
	switch {
	case of == reflect.TypeFor[time.Time]() || of == reflect.TypeFor[json.RawMessage]():
	case of.Kind() == reflect.Slice:
		list, _ := answer.([]any)
		if len(list) == 0 {
			t.Errorf("%s is empty, so this shows nothing", where)
			return
		}
		hasNames(t, where+"[0]", list[0], of.Elem())
	case of.Kind() == reflect.Map:
		some, _ := answer.(map[string]any)
		if len(some) == 0 {
			t.Errorf("%s is empty, so this shows nothing", where)
		}
		for _, one := range some {
			hasNames(t, where+"[...]", one, of.Elem())
		}
	case of.Kind() == reflect.Struct:
		fields, _ := answer.(map[string]any)
		for index := range of.NumField() {
			name, _, _ := strings.Cut(of.Field(index).Tag.Get("json"), ",")
			value, there := fields[name]
			if !there {
				t.Errorf("Syncthing has no %s.%s any more", where, name)
				continue
			}
			hasNames(t, where+"."+name, value, of.Field(index).Type)
		}
	}
}
