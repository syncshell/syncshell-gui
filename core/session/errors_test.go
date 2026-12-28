// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"slices"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/session"
)

// Syncthing sends no event when its errors are gone.
func TestDismissedErrorsDisappear(t *testing.T) {
	world, l := start(t, 19000)
	world.Phone.Stop()
	l.wait("a quiet world", synced)
	if err := world.Laptop.API(t.Context(), "POST", "system/error", "the disk is on fire", nil); err != nil {
		t.Fatal(err)
	}
	reports := func(s session.State) bool {
		return slices.ContainsFunc(s.Notices, func(one session.Notice) bool { return one.Kind == "error" })
	}
	l.do("config.patch", session.Args{ID: "options", Values: map[string]any{"maxSendKbps": 7}}) // makes it read again
	l.wait("the error", reports)
	dismissed := time.Now()
	l.do("errors.clear", session.Args{})
	l.wait("no error", func(s session.State) bool { return !reports(s) })
	if took := time.Since(dismissed); took > 2*time.Second { // or something else made it read again
		t.Error("the error stayed for", took)
	}
}
