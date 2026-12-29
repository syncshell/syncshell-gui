// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"

	"github.com/syncshell/syncshell-gui/core/files"
)

// ConflictFile is the current file or one of its conflict copies.
type ConflictFile struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size string `json:"size"`
	When string `json:"when"`
}

// Conflict is a file with all copies that Syncthing put beside it.
type Conflict struct {
	Folder  string         `json:"folder"`
	Label   string         `json:"label"`
	Path    string         `json:"path"` // the original name
	Current *ConflictFile  `json:"current"`
	Copies  []ConflictFile `json:"copies"`
}

func conflicts(state State, index *files.Index) []Conflict {
	list := []Conflict{}
	now := time.Now()
	for _, hit := range index.Conflicts() {
		original := files.Original(hit.Path)
		folder, _, err := inside(state, Question{ID: hit.Folder})
		if err != nil {
			continue
		}
		look := func(name string) *ConflictFile {
			about, err := os.Lstat(filepath.Join(place(folder.Path), filepath.FromSlash(name)))
			if err != nil {
				return nil
			}
			return &ConflictFile{name, path.Base(name), size(about.Size()), ago(about.ModTime(), now)}
		}
		copy := look(hit.Path)
		if copy == nil {
			continue // it went since the names were read
		}
		same := func(one Conflict) bool { return one.Folder == hit.Folder && one.Path == original }
		at := slices.IndexFunc(list, same)
		if at < 0 {
			at = len(list)
			list = append(list, Conflict{Folder: hit.Folder, Label: folder.Label, Path: original, Current: look(original)})
		}
		list[at].Copies = append(list[at].Copies, *copy)
	}
	return list
}

// restore gives a conflict copy its original name back. It never replaces a file.
func restore(state State, args Args) error {
	original := files.Original(args.Path)
	_, from, err := inside(state, Question{ID: args.ID, Path: args.Path})
	if err != nil {
		return err
	}
	_, to, err := inside(state, Question{ID: args.ID, Path: original})
	if err != nil || original == "" {
		return errors.New("This is not a conflict copy")
	}
	if about, err := os.Lstat(from); err != nil || !about.Mode().IsRegular() {
		return errors.New("The conflict copy is not there any more")
	}
	// A link fails if the name exists, a rename would replace the file.
	if err := os.Link(from, to); errors.Is(err, os.ErrExist) {
		return errors.New("A file with the original name exists. Nothing was changed")
	} else if err != nil {
		return errors.New("The copy could not be renamed: " + errors.Unwrap(err).Error())
	}
	return os.Remove(from)
}
