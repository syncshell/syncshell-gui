// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import "testing"

func TestOnlyTheDocumentationIsOpened(t *testing.T) {
	t.Setenv("PATH", "") // nothing opens
	for _, name := range []string{"options.x#y", "http://evil", "../x", "Options.A", "options.a b", "options."} {
		if err := openDocs(name); err == nil || err.Error() != "There is no such page" {
			t.Errorf("%q: %v", name, err)
		}
	}
}
