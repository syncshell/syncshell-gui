// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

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
			s := &session.Session{ConfigPath: fakes.serve(t, fake)}
			go s.Run(t.Context())
			time.Sleep(2 * time.Second)
			args, _ := json.Marshal(session.Args{ID: "photos", Name: "Photos", Path: "/data/photos", Share: []string{device}})
			if err := s.Do(t.Context(), "folder.add", args); err != nil {
				t.Fatal(err)
			}
			if got := fake.find("folders", "photos")["type"]; got != want {
				t.Errorf("the offer of %s became %v", device, got)
			}
		})
	}
}
