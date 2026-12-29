// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/syncshell/syncshell-gui/core/files"
	"github.com/syncshell/syncshell-gui/core/syncthing"
)

const (
	entryLimit = 1000 // rows of one directory
	listLimit  = 2000 // files that are not in sync, per folder
)

// Entry is one row of the file tree. Local is what this device has: "" for
// nothing, "yes" for the latest version in the cluster, "old" for another one.
type Entry struct {
	Name   string `json:"name"`
	Dir    bool   `json:"dir"`
	Size   string `json:"size"`
	When   string `json:"when"`
	Local  string `json:"local"`
	Sync   Role   `json:"sync"`   // Muted if Syncthing does not compare it
	Status Status `json:"status"` // empty if there is nothing to say
	Help   string `json:"help"`   // what all of this means
}

// Listing is one directory. Note says what it cannot tell.
type Listing struct {
	Entries []Entry `json:"entries"`
	More    int     `json:"more"` // entries that are left out
	Note    string  `json:"note"`
}

// exceptions are the files of a folder that are not in sync. All others are, so
// nobody has to ask for each file.
type exceptions struct {
	read     time.Time
	state    string // of the folder
	need     []syncthing.File
	loading  int // so many of need, from the start, are being downloaded
	queued   int // and so many are next
	changed  []syncthing.File
	failed   []syncthing.FileError
	complete bool
}

func (s *Session) exceptions(ctx context.Context, client *syncthing.Client, id, state string) (exceptions, error) {
	s.mu.Lock()
	known := s.special[id]
	s.mu.Unlock()
	if known.state == state && time.Since(known.read) < exceptionsAge {
		return known, nil
	}
	found := exceptions{read: time.Now(), state: state, complete: true}
	status, err := client.FolderStatus(ctx, id)
	if err != nil {
		return found, err
	}
	page := url.Values{"folder": {id}, "page": {"1"}, "perpage": {strconv.Itoa(listLimit)}}
	if status.NeedTotalItems > 0 {
		var need syncthing.Need
		if err := client.Get(ctx, "db/need", page, &need); err != nil {
			return found, err
		}
		found.need = slices.Concat(need.Progress, need.Queued, need.Rest)
		found.loading, found.queued = len(need.Progress), len(need.Queued)
	}
	if status.ReceiveOnlyTotalItems > 0 {
		var changed struct {
			Files []syncthing.File `json:"files"`
		}
		if err := client.Get(ctx, "db/localchanged", page, &changed); err != nil {
			return found, err
		}
		found.changed = changed.Files
	}
	if status.Errors > 0 || status.PullErrors > 0 {
		if found.failed, err = client.FolderErrors(ctx, id, listLimit); err != nil {
			return found, err
		}
	}
	found.complete = len(found.need) < listLimit && len(found.changed) < listLimit
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.special == nil {
		s.special = map[string]exceptions{}
	}
	s.special[id] = found
	return found, nil
}

func (e *Entry) say(text string, role Role) { e.Status, e.Help = Status{text, role}, meanings[text] }

// mark puts the exceptions into the rows of one directory, and adds rows for
// what is not on this device. What is further down counts for its directory.
func (x exceptions) mark(rows map[string]*Entry, directory, folderKind string, now time.Time) {
	failed := map[string]bool{}
	for _, one := range x.failed {
		failed[one.Path] = !waitsForDevice(one)
	}
	needed := map[string]bool{}
	below := map[string]*trouble{}
	// row returns the row of a path. If the path is further down, it returns
	// nil and what to count it in; for one elsewhere, both are nil.
	row := func(name string) (*Entry, *trouble) {
		rest, ok := name, true
		if directory != "" {
			if rest, ok = strings.CutPrefix(name, directory+"/"); !ok {
				return nil, nil
			}
		}
		first, _, isBelow := strings.Cut(rest, "/")
		if rows[first] == nil {
			rows[first] = &Entry{Name: first, Dir: isBelow, Sync: Warning}
		}
		if !isBelow {
			return rows[first], nil
		}
		if below[first] == nil {
			below[first] = &trouble{}
		}
		return nil, below[first]
	}
	for at, file := range x.need {
		needed[file.Name] = true
		one, inside := row(file.Name)
		if inside != nil && !failed[file.Name] {
			inside.behind++
		}
		if one == nil {
			continue
		}
		one.Sync = Warning
		switch {
		case one.Local == "" && !file.Deleted:
			one.Dir = file.Type == "FILE_INFO_TYPE_DIRECTORY"
			one.When = ago(file.Modified, now)
			if !one.Dir {
				one.Size = size(file.Size)
			}
			one.say("Not Here Yet", Warning)
		case file.Deleted:
			one.Local = "old"
			one.say("Deleted Elsewhere", Warning)
		default:
			one.Local = "old"
			one.say("Newer Elsewhere", Warning)
		}
		if at < x.loading {
			one.Status = Status{"Syncing", Warning}
			one.Help += "\nIt is being downloaded now."
		} else if at < x.loading+x.queued {
			one.Status = Status{"Queued", Warning}
			one.Help += "\nIt is queued to be downloaded next."
		} else if folderKind == folderType("sendonly") {
			one.Help += "\n" + notTaken
		}
	}
	for _, file := range x.changed {
		if needed[file.Name] {
			continue // changed here and then elsewhere: the cluster wins
		}
		one, inside := row(file.Name)
		if inside != nil && !failed[file.Name] {
			inside.changed++
		}
		if one == nil {
			continue
		}
		one.Sync = Warning
		switch {
		case folderKind == folderType("receiveencrypted"):
			one.say("Unexpected Item", Warning)
		case file.Deleted:
			one.say("Locally Deleted", Warning)
		default:
			one.say("Locally Changed", Warning)
		}
		if one.Local == "yes" {
			one.Local = "old"
		}
	}
	for _, file := range x.failed {
		one, inside := row(file.Path)
		if waitsForDevice(file) {
			if one != nil {
				one.Sync = Warning
				one.say("Waiting for a Device", Warning)
			}
			continue // what it is in counts it as out of sync
		}
		if inside != nil {
			inside.failed++
		}
		if one != nil {
			one.Sync, one.Status = Error, Status{"Failed: " + file.Error, Error}
			one.Help = "It could not be synchronized:\n" + file.Error
		}
	}
	for name, inside := range below {
		one := rows[name]
		if one.Status.Text != "" && one.Status.Text != "Ignored" && one.Status.Text != "Conflict Copy" {
			continue // it has a state of its own
		}
		one.Status, one.Help = inside.status(), inside.help()
		one.Sync = one.Status.Role
		if one.Local == "yes" {
			one.Local = "old"
		}
	}
}

func (s *Session) list(ctx context.Context, client *syncthing.Client, state State, q Question) (Listing, error) {
	folder, here, err := inside(state, q)
	if err != nil {
		return Listing{}, err
	}
	listing := Listing{Entries: []Entry{}}
	rows := map[string]*Entry{}
	patterns, now := files.ReadPatterns(place(folder.Path)), time.Now()
	entries, err := os.ReadDir(here)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return listing, errors.New("This directory cannot be read")
	}
	compared := false
	switch folder.Status.Text {
	case "Paused":
		listing.Note = "This folder is paused. Only what is on this device is shown."
	case "Stopped":
		listing.Note = "This folder has stopped. Only what is on this device is shown."
	case "Unshared":
		listing.Note = "This folder is not shared with another device."
	case "Loading", "Unknown":
	default:
		compared = folder.LastScan != notYet
	}
	var special exceptions
	if compared {
		if special, err = s.exceptions(ctx, client, folder.ID, folder.Status.Text); err != nil {
			return listing, err
		}
	}
	usual := Entry{Local: "yes", Sync: Success, Help: "This device has the latest version,\nas of the last scan."}
	if text := folder.Status.Text; text == "Scanning" || text == "Waiting to Scan" {
		usual.Help += "\nLooking for newer changes now."
	}
	if !compared {
		usual.Sync, usual.Help = Muted, meanings[folder.Status.Text]
		if folder.LastScan == notYet {
			usual.Help = "Not scanned yet: nothing is known about its files."
		}
	} else if !special.complete {
		listing.Note = "Very much is out of sync. Not every file below is marked yet."
		usual.Sync, usual.Help = Muted, listing.Note
	}
	for _, entry := range entries {
		if files.Internal(entry.Name()) {
			continue
		}
		row := usual
		row.Name, row.Dir = entry.Name(), entry.IsDir()
		if about, err := entry.Info(); err == nil {
			row.When = ago(about.ModTime(), now)
			if !row.Dir {
				row.Size = size(about.Size())
			}
		}
		if patterns.Ignore(path.Join(q.Path, row.Name)) {
			row.Sync = Muted
			row.say("Ignored", Muted)
		} else if files.Original(row.Name) != "" {
			row.say("Conflict Copy", Warning) // for Syncthing a file like all others
		}
		rows[row.Name] = &row
	}
	special.mark(rows, q.Path, folder.Type, now)

	for _, row := range rows {
		listing.Entries = append(listing.Entries, *row)
	}
	slices.SortFunc(listing.Entries, func(a, b Entry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return cmp.Or(compareNames(a.Name, b.Name), cmp.Compare(a.Name, b.Name))
	})
	if listing.More = len(listing.Entries) - entryLimit; listing.More > 0 {
		all := listing.Entries
		listing.Entries = all[:entryLimit:entryLimit]
		// What somebody looks for is there, wherever it stands.
		if at := slices.IndexFunc(all, func(one Entry) bool { return one.Name == q.Text }); at >= entryLimit {
			listing.Entries, listing.More = append(listing.Entries, all[at]), listing.More-1
		}
	}
	return listing, nil
}

// Version is a file as this device has it, or as all devices agree on.
type Version struct {
	Exists bool   `json:"exists"`
	Size   string `json:"size"`
	When   string `json:"when"`
	By     string `json:"by"`
}

// Holder is a device that has a file.
type Holder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// FileInfo compares both versions of a file.
type FileInfo struct {
	Local     Version  `json:"local"`
	Global    Version  `json:"global"`
	Same      bool     `json:"same"`
	Available []Holder `json:"available"` // connected devices that can send it now
	Text      string   `json:"text"`      // what this means
}

func info(ctx context.Context, client *syncthing.Client, state State, q Question) (FileInfo, error) {
	folder, here, err := inside(state, q)
	if err != nil {
		return FileInfo{}, err
	}
	var answer struct {
		Local, Global syncthing.File
		Availability  []struct{ ID string }
	}
	result := FileInfo{Available: []Holder{}}
	err = client.Get(ctx, "db/file", url.Values{"folder": {q.ID}, "file": {q.Path}}, &answer)
	var refused *syncthing.Error
	if errors.As(err, &refused) && refused.Status == 404 {
		if about, err := os.Lstat(here); err == nil {
			result.Local = Version{Exists: true, Size: size(about.Size()), When: about.ModTime().Format(time.DateTime)}
		}
		result.Text = "Syncthing does not know this file yet. It appears after the next scan."
		switch {
		case files.ReadPatterns(place(folder.Path)).Ignore(q.Path):
			result.Text = "The ignore patterns of this folder leave it out. It stays on this device."
		case folder.Paused:
			result.Text = "This folder is paused, so Syncthing says nothing about its files."
		}
		return result, nil
	}
	if err != nil {
		return result, err
	}
	name := func(short string) string {
		if short != "" && strings.HasPrefix(state.Self.ID, short) {
			return state.Self.Name
		}
		for _, device := range state.Devices {
			if short != "" && strings.HasPrefix(device.ID, short) {
				return device.Name
			}
		}
		return short
	}
	version := func(file syncthing.File) Version {
		if file.Name == "" || file.Deleted || file.Invalid || file.Ignored {
			return Version{By: name(file.ModifiedBy)}
		}
		return Version{true, size(file.Size), file.Modified.Local().Format(time.DateTime), name(file.ModifiedBy)}
	}
	result.Local, result.Global = version(answer.Local), version(answer.Global)
	result.Same = slices.Equal(answer.Local.Version, answer.Global.Version)
	for _, device := range answer.Availability {
		if one := (Holder{device.ID, name(device.ID)}); one.ID != state.Self.ID && !slices.Contains(result.Available, one) {
			result.Available = append(result.Available, one)
		}
	}
	switch {
	case result.Same && result.Global.Exists:
		result.Text = meanings["Up to Date"]
	case result.Same:
		result.Text = "It was deleted on all devices."
	case !result.Global.Exists:
		result.Text = "It was deleted on another device and will be deleted here."
	case !result.Local.Exists:
		result.Text = meanings["Not Here Yet"]
	default:
		result.Text = meanings["Newer Elsewhere"]
	}
	return result, nil
}

// trouble counts what is wrong below a directory.
type trouble struct{ failed, behind, changed int }

func (t trouble) status() Status {
	switch {
	case t.failed > 0:
		return Status{count(t.failed, "item") + " failed", Error}
	case t.behind > 0:
		return Status{count(t.behind, "item") + " out of sync", Warning}
	}
	return Status{count(t.changed, "item") + " changed only here", Warning}
}

func (t trouble) help() string {
	var lines []string
	for _, one := range []struct {
		name  string
		items int
	}{{"Failed", t.failed}, {"Out of sync", t.behind}, {"Changed only here", t.changed}} {
		if one.items > 0 {
			lines = append(lines, one.name+": "+count(one.items, "item"))
		}
	}
	return strings.Join(append(lines, "Open this directory to see where."), "\n")
}
