// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/syncshell/syncshell-gui/core/files"
	"github.com/syncshell/syncshell-gui/core/syncthing"
)

// Question holds the arguments of all questions; each one uses a few of them.
type Question struct {
	ID   string `json:"id"`   // folder
	Path string `json:"path"` // inside the folder, "" is the folder itself
	Text string `json:"text"` // what to search for, or the time of the last log line
	Dir  bool   `json:"dir"`  // the path was a directory for the user, so no file is opened
}

const (
	hitLimit      = 100              // files a search shows
	indexAge      = 5 * time.Minute  // then all names are read again
	indexPause    = 5 * time.Second  // between two looks at folders that changed
	exceptionsAge = 10 * time.Second // one look at a folder opens several directories
)

// Ask answers a front end's question about what is not part of State, because
// it is large or only needed at times. It changes nothing.
func (s *Session) Ask(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	var q Question
	if err := json.Unmarshal(raw, &q); err != nil {
		return nil, err
	}
	s.mu.Lock()
	client, state := s.client, s.state
	s.mu.Unlock()
	if name == "files.open" {
		return nil, open(state, q)
	}
	if name == "app.check" {
		return check(ctx, state, q), nil
	}
	if client == nil {
		return nil, errors.New("Not connected to Syncthing")
	}
	switch name {
	case "files.list":
		return s.list(ctx, client, state, q)
	case "files.info":
		return info(ctx, client, state, q)
	case "folder.overlap":
		return overlaps(state, q.Text), nil
	case "files.search":
		return s.names(ctx, state).Search(q.Text, q.ID, hitLimit), nil
	case "conflicts":
		return conflicts(state, s.names(ctx, state)), nil
	case "conflicts.recheck":
		s.forgetNames()
		return conflicts(state, s.names(ctx, state)), nil
	case "changes":
		d := newData() // Syncthing keeps the last 1000 changes
		if err := client.Get(ctx, "config", nil, &d.Config); err != nil {
			return nil, err
		}
		var err error
		d.changes, err = client.RecentChanges(ctx, 1000)
		return d.changeList(time.Now()), err
	case "logs":
		var log struct {
			Messages []syncthing.Line `json:"messages"`
		}
		err := client.Get(ctx, "system/log", url.Values{"since": {q.Text}}, &log)
		return log.Messages, err
	case "config":
		var config map[string]any
		err := client.Get(ctx, "config", nil, &config)
		return config, err
	case "webuis":
		return webUIs(ctx, client)
	case "qr":
		return client.QR(ctx, state.Self.ID)
	}
	return nil, errors.New("Unknown question " + name)
}

// names returns the names of all files. The first time takes a while. Later the
// old list answers at once, while folders that changed are read again.
func (s *Session) names(ctx context.Context, state State) *files.Index {
	s.indexing.Lock()
	defer s.indexing.Unlock()
	var folders []files.Folder
	sequence := map[string]int64{}
	for _, folder := range state.Folders {
		folders = append(folders, files.Folder{ID: folder.ID, Root: place(folder.Path)})
		sequence[folder.ID] = folder.Sequence
	}
	if s.index == nil {
		s.index, s.sequence = files.Read(ctx, folders), sequence
		s.indexed, s.readAll = time.Now(), time.Now()
		return s.index
	}
	old, all := s.sequence, time.Since(s.readAll) > indexAge // what is ignored changes no number
	pause := indexPause - time.Since(s.indexed)
	if pause > indexPause || !all && maps.Equal(old, sequence) { // it is being read, or there is nothing new
		return s.index
	}
	s.indexed, s.sequence = time.Now().Add(time.Hour), sequence // one at a time
	index := s.index
	go func() {
		time.Sleep(pause)
		next := index.Update(context.WithoutCancel(ctx), folders, func(id string) bool {
			before, known := old[id]
			return all || !known || before != sequence[id]
		})
		s.indexing.Lock()
		defer s.indexing.Unlock()
		if s.index != index {
			return // forgotten or read again meanwhile, so next is older
		}
		s.index, s.indexed = next, time.Now()
		if all {
			s.readAll = s.indexed
		}
		go s.update(func(*State) { s.read++ })
	}()
	return s.index
}

func (s *Session) forgetNames() {
	s.indexing.Lock()
	defer s.indexing.Unlock()
	s.index = nil
}

// inside returns a folder and where a path in it is on this disk.
func inside(state State, q Question) (Folder, string, error) {
	index := slices.IndexFunc(state.Folders, func(folder Folder) bool { return folder.ID == q.ID })
	if index < 0 {
		return Folder{}, "", errors.New("This folder is not in your list")
	}
	folder := state.Folders[index]
	within := filepath.FromSlash(cmp.Or(q.Path, "."))
	if !filepath.IsLocal(within) {
		return Folder{}, "", errors.New("This path is outside the folder")
	}
	return folder, filepath.Join(place(folder.Path), within), nil
}

// open shows a file or a directory in the program that is meant for it.
func open(state State, q Question) error {
	_, path, err := inside(state, q)
	if err != nil {
		return err
	}
	about, err := os.Stat(path)
	if err != nil {
		return errors.New("This is not on this device")
	}
	if strings.HasSuffix(path, ".desktop") || q.Dir && !about.IsDir() { // it could start a program
		path = filepath.Dir(path)
	} else if !about.IsDir() && runtime.GOOS == "linux" {
		// xdg-open gives a file that no program is set for to the browser, which
		// downloads it. gio says so instead, and knows that a script is a text.
		if gio, err := exec.LookPath("gio"); err == nil {
			if exec.Command(gio, "open", path).Run() == nil {
				return nil
			}
			if err := openBrowser(filepath.Dir(path)); err != nil {
				return err
			}
			return errors.New("No program is set for this kind of file. Its folder was opened instead")
		}
	}
	return openBrowser(path)
}
