// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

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
	"path"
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
}

const (
	entryLimit    = 1000             // rows of one directory
	hitLimit      = 100              // files a search shows
	listLimit     = 2000             // files that are not in sync, per folder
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
	sizes := map[string]string{}
	for _, folder := range state.Folders {
		folders = append(folders, files.Folder{ID: folder.ID, Root: place(folder.Path)})
		sizes[folder.ID] = folder.Size
	}
	if s.index == nil {
		s.index, s.sizes = files.Read(ctx, folders), sizes
		s.indexed, s.readAll = time.Now(), time.Now()
		return s.index
	}
	old, all := s.sizes, time.Since(s.readAll) > indexAge // a new name alone changes no size
	if time.Since(s.indexed) < indexPause || !all && maps.Equal(old, sizes) {
		return s.index
	}
	s.indexed, s.sizes = time.Now().Add(time.Hour), sizes // one at a time
	index := s.index
	go func() {
		next := index.Update(context.WithoutCancel(ctx), folders, func(id string) bool {
			size, known := old[id]
			return all || !known || size != sizes[id]
		})
		s.indexing.Lock()
		defer s.indexing.Unlock()
		if s.index != nil { // nobody forgot it meanwhile
			s.index = next
		}
		s.indexed = time.Now()
		if all {
			s.readAll = s.indexed
		}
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
		return errors.New("This is not on this computer")
	}
	if strings.HasSuffix(path, ".desktop") { // it could start a program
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

// Entry is one row of the file tree. Local is what this computer has: "" for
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
	page := url.Values{"folder": {id}, "page": {"1"}, "perpage": {"2000"}}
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
// what is not on this computer. What is further down counts for its directory.
func (x exceptions) mark(rows map[string]*Entry, directory, folderKind string, now time.Time) {
	failed := map[string]bool{}
	for _, one := range x.failed {
		failed[one.Path] = true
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
		if inside != nil {
			inside.failed++
		}
		if one != nil {
			one.Sync, one.Status = Error, Status{"Failed: " + file.Error, Error}
			one.Help = "It could not be synchronized. Syncthing reports this error from scanning or pulling:\n" + file.Error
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
		listing.Note = "This folder is paused. Only what is on this computer is shown."
	case "Stopped":
		listing.Note = "This folder has stopped. Only what is on this computer is shown."
	case "Unshared":
		listing.Note = "This folder is not shared with another device."
	case "Unknown":
	default:
		compared = folder.LastScan != notYet
	}
	var special exceptions
	if compared {
		if special, err = s.exceptions(ctx, client, folder.ID, folder.Status.Text); err != nil {
			return listing, err
		}
	}
	usual := Entry{Local: "yes", Sync: Success, Help: "Up to Date: the same as the latest version in the cluster, as of the last scan."}
	if text := folder.Status.Text; text == "Scanning" || text == "Waiting to Scan" {
		usual.Help += "\nSyncthing is looking for newer changes."
	}
	if !compared {
		usual.Sync, usual.Help = Muted, meanings[folder.Status.Text]
		if folder.LastScan == notYet {
			usual.Help = "Syncthing has not scanned this folder yet, so nothing is known about its files."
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
		listing.Entries = listing.Entries[:entryLimit]
	}
	return listing, nil
}

// Version is a file as this computer has it, or as all devices agree on.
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
			result.Text = "The ignore patterns of this folder leave it out. It stays on this computer."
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
		result.Text = "This computer has the newest version."
	case result.Same:
		result.Text = "It was deleted on all devices."
	case !result.Global.Exists:
		result.Text = "It was deleted on another device and will be deleted here."
	case !result.Local.Exists:
		result.Text = "It is not on this computer yet."
	default:
		result.Text = "Another device has a newer version. This computer still has the old one."
	}
	return result, nil
}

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
