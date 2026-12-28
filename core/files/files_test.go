// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package files

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("*.tmp\n/build\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func paths(hits []Hit) (list []string) {
	for _, hit := range hits {
		list = append(list, hit.Folder+":"+hit.Path)
	}
	return list
}

func TestSearchAndConflicts(t *testing.T) {
	root := t.TempDir()
	inner := filepath.Join(root, "inner")
	write(t, root, ".stignore", ".stfolder/x", "a.tmp", "build/out.txt", "Notes.md", "old/holiday-notes.txt",
		"nothing/else.txt", "old/plan.sync-conflict-20261226-101112-ABCDEFG.txt")
	write(t, inner, "notebook.txt")
	index := Read(t.Context(), []Folder{{"a", root}, {"b", inner}})
	for _, test := range []struct {
		text, folder, first string
		count               int
	}{
		{"notes", "", "a:Notes.md", 2},
		{"notes", "b", "", 0},
		{"notebook", "", "b:notebook.txt", 1}, // not a second time in the folder around it
		{"note", "b", "b:notebook.txt", 1},
		{"old notes", "", "a:old/holiday-notes.txt", 1},
		{"hldy", "", "a:old/holiday-notes.txt", 1},
		{"out", "", "", 0},
		{"tmp", "", "", 0},
		{" ", "", "", 0},
	} {
		got := paths(index.Search(test.text, test.folder, 10))
		if len(got) != test.count || test.count > 0 && got[0] != test.first {
			t.Errorf("search %q in %q: %q", test.text, test.folder, got)
		}
	}
	if got := paths(index.Conflicts()); len(got) != 1 || Original(got[0][2:]) != "old/plan.txt" {
		t.Errorf("conflicts: %q", got)
	}
}

func TestUpdateReadsOnlyWhatChanged(t *testing.T) {
	one, two := Folder{"one", t.TempDir()}, Folder{"two", t.TempDir()}
	put := func(folder Folder, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(folder.Root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(one, "old.txt")
	put(two, "old.txt")
	index := Read(t.Context(), []Folder{one, two})
	put(one, "new.txt")
	put(two, "new.txt")
	index = index.Update(t.Context(), []Folder{two, one}, func(id string) bool { return id == "one" })
	count := func(text, folder string) int { return len(index.Search(text, folder, 9)) }
	if count("old", "") != 2 || count("old", "two") != 1 || count("new", "one") != 1 || count("new", "two") != 0 {
		t.Errorf("old %+v, new %+v", index.Search("old", "", 9), index.Search("new", "", 9))
	}
	index = index.Update(t.Context(), []Folder{two}, func(string) bool { return false })
	if count("old", "") != 1 {
		t.Errorf("a folder that is gone is still there: %+v", index.Search("old", "", 9))
	}
	if hits := index.Search("nothing", "", 9); hits == nil || len(hits) != 0 {
		t.Errorf("hits = %#v, want an empty list", hits)
	}
}
