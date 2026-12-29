// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

//go:build !windows

package session

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// "Check Again" reads all names anew. A read from before that ends later must
// not bring the old list back.
func TestAnOlderReadDoesNotReplaceANewerOne(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	put := func(name string) {
		if err := os.WriteFile(filepath.Join(first, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("note.txt")
	s := &Session{}
	state := State{Folders: []Folder{{ID: "first", Path: first}, {ID: "second", Path: second}}}
	s.names(t.Context(), state)

	// The next read gets through the first folder and waits in the second.
	pipe := filepath.Join(second, ".stignore")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	state.Folders = []Folder{{ID: "first", Path: first, Sequence: 1}, {ID: "second", Path: second, Sequence: 1}}
	s.indexed = time.Time{}
	s.names(t.Context(), state)
	var held *os.File
	for end := time.Now().Add(10 * time.Second); held == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the second read did not start")
		}
		held, _ = os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0) // fails without a reader
	}

	if err := os.Remove(pipe); err != nil {
		t.Fatal(err)
	}
	put("note.sync-conflict-20261226-101112-ABCDEFG.txt")
	s.forgetNames()
	if found := s.names(t.Context(), state).Conflicts(); len(found) != 1 {
		t.Fatal("the new read misses the copy:", found)
	}
	held.Close()
	for range 50 {
		if found := s.names(t.Context(), state).Conflicts(); len(found) != 1 {
			t.Fatal("the older list came back")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
