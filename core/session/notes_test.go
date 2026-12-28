// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Advanced shows whatever Syncthing has. A new version can bring fields that
// nobody has explained yet, and take others away.
func TestEveryFieldInAdvancedHasANote(t *testing.T) {
	world, _ := start(t, 19120)
	var notes map[string]string
	text, err := os.ReadFile("../../wails/frontend/src/notes.json")
	if err == nil {
		err = json.Unmarshal(text, &notes)
	}
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Options, GUI, LDAP map[string]any
		Folders, Devices   []map[string]any
	}
	if err := world.Laptop.API(t.Context(), "GET", "config", nil, &config); err != nil {
		t.Fatal(err)
	}
	for part, fields := range map[string]map[string]any{
		"options": config.Options, "gui": config.GUI, "ldap": config.LDAP, "folder": config.Folders[0], "device": config.Devices[0],
	} {
		for key, value := range fields {
			name := part + "." + key
			if _, inner := value.(map[string]any); inner || key == "id" || key == "deviceID" {
				delete(notes, name) // not shown, or only its parts are
				continue
			}
			if list, isList := value.([]any); isList && len(list) > 0 {
				if _, inner := list[0].(map[string]any); inner {
					continue
				}
			}
			if notes[name] == "" {
				t.Errorf("%s has no note", name)
			}
			delete(notes, name)
		}
	}
	for name := range notes {
		if !strings.HasPrefix(name, "app.") {
			t.Errorf("Syncthing has no %s any more", name)
		}
	}
}
