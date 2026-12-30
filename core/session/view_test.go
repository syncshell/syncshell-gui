// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/syncthing"
)

func TestFolderStatusWordsAndColors(t *testing.T) {
	shared := []syncthing.FolderDevice{{DeviceID: "A"}, {DeviceID: "B"}}
	for _, test := range []struct {
		folder syncthing.Folder
		status syncthing.FolderStatus
		want   Status
	}{
		{syncthing.Folder{Devices: shared}, syncthing.FolderStatus{State: "idle"}, Status{"Up to Date", Success}},
		{syncthing.Folder{Devices: shared, Paused: true}, syncthing.FolderStatus{State: "error"}, Status{"Paused", Warning}},
		{syncthing.Folder{Devices: shared}, syncthing.FolderStatus{}, Status{"Unknown", Muted}},
		{syncthing.Folder{Devices: shared}, syncthing.FolderStatus{State: "syncing"}, Status{"Syncing", Warning}},
		{syncthing.Folder{Devices: shared}, syncthing.FolderStatus{State: "idle", NeedTotalItems: 1}, Status{"Out of Sync", Warning}},
		{syncthing.Folder{Devices: shared}, syncthing.FolderStatus{State: "idle", PullErrors: 1}, Status{"Failed Items", Error}},
		{syncthing.Folder{Devices: shared}, syncthing.FolderStatus{State: "error", Error: "gone"}, Status{"Stopped", Error}},
		{syncthing.Folder{Devices: shared, Type: "receiveonly"}, syncthing.FolderStatus{State: "idle", ReceiveOnlyTotalItems: 2}, Status{"Local Additions", Warning}},
		{syncthing.Folder{}, syncthing.FolderStatus{State: "idle"}, Status{"Unshared", Muted}},
	} {
		if got := folderStatus(test.folder, folderState{FolderStatus: test.status}); got != test.want {
			t.Errorf("folderStatus(%+v, %+v) = %v, want %v", test.folder, test.status, got, test.want)
		}
	}
}

func TestPercentNeverClaimsCompletionEarly(t *testing.T) {
	for _, test := range []struct {
		total, missing int64
		items, want    int
	}{{0, 0, 0, 100}, {100, 0, 0, 100}, {100000, 1, 1, 99}, {100, 0, 3, 95}, {0, 5, 1, 0}, {200, 100, 1, 50}} {
		if got := percent(test.total, test.missing, test.items); got != test.want {
			t.Errorf("percent(%d, %d, %d) = %d, want %d", test.total, test.missing, test.items, got, test.want)
		}
	}
}

func TestTexts(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	for got, want := range map[string]string{
		size(0): "0 B", size(1536): "1.5 KiB", size(200 << 20): "200 MiB", size(5 << 30): "5.0 GiB",
		count(1, "file"): "1 file", count(1234567, "file"): "1,234,567 files",
		ago(time.Time{}, now): "never", ago(time.Unix(0, 0), now): "never",
		ago(now.Add(-30*time.Second), now): "just now", ago(now.Add(-3*time.Hour), now): "3 h ago",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestFolderRootFollowsTheDaemonsSystem(t *testing.T) {
	for _, test := range []struct{ path, tilde, separator, want string }{
		{"~", "/home/me", "/", "/home/me/"},
		{"", "/home/me", "", "/home/me/"},
		{"/data/", "/home/me", "/", "/data/"},
		{"~", `C:\Users\me`, `\`, `C:\Users\me\`},
		{`~\Sync`, `C:\Users\me`, `\`, `C:\Users\me\Sync\`},
	} {
		d := &data{}
		d.Config.Defaults.Folder.Path = test.path
		d.System.Tilde, d.System.PathSeparator = test.tilde, test.separator
		if got := d.folderRoot(); got != test.want {
			t.Errorf("folderRoot(%+v) = %s", test, got)
		}
	}
}

func TestStateHasNoNullLists(t *testing.T) {
	d := &data{}
	d.Config.Folders = []syncthing.Folder{{ID: "a"}}
	d.Config.Devices = []syncthing.Device{{DeviceID: "B"}}
	for _, state := range []State{d.view(time.Now()), (&data{}).view(time.Now()), emptyState()} {
		encoded, err := json.Marshal(state)
		if err != nil || strings.Contains(strings.ReplaceAll(string(encoded), `"theme":null`, ""), "null") {
			t.Errorf("state = %s, %v", encoded, err)
		}
	}
}

func TestApplyReadsOrForgets(t *testing.T) {
	d := newData()
	d.status["a"] = folderState{FolderStatus: syncthing.FolderStatus{State: "idle", GlobalBytes: 7}}
	event := func(id int64, kind, body string) syncthing.Event {
		return syncthing.Event{GlobalID: id, Type: kind, Data: json.RawMessage(body)}
	}
	change := event(1, "LocalChangeDetected", `{"folder":"a","action":"modified","path":"x"}`)
	if d.apply([]syncthing.Event{
		event(2, "StateChanged", `{"folder":"a","to":"scanning"}`),
		event(3, "FolderCompletion", `{"folder":"a","device":"B","needItems":4}`),
		event(4, "DownloadProgress", `{"a":{"x":{"bytesDone":1,"bytesTotal":2}}}`),
		change, change,
	}) {
		t.Errorf("events with all values must not cause a load")
	}
	if got := d.status["a"]; got.State != "scanning" || got.GlobalBytes != 7 {
		t.Errorf("status = %+v", got)
	}
	if d.completion[share{"a", "B"}].NeedItems != 4 || d.transfers["a"]["x"].Total != 2 || len(d.changes) != 1 {
		t.Errorf("data = %+v", d)
	}
	if !d.apply([]syncthing.Event{event(5, "ConfigSaved", `{"version":52}`)}) {
		t.Errorf("a new configuration must be loaded")
	}
	if !d.apply([]syncthing.Event{event(6, "FolderErrors", `{"folder":"a"}`)}) || !d.status["a"].again {
		t.Errorf("a folder with new errors must be read again")
	}
}

func TestAPausedFolderDoesNotClaimItWasNeverScanned(t *testing.T) {
	d := newData()
	// Syncthing gives no time and no content for a paused folder.
	d.apply([]syncthing.Event{{Type: "FolderSummary", Data: []byte(`{"folder":"a","summary":{}}`)}})
	if got := d.folder(syncthing.Folder{ID: "a", Paused: true}, time.Now()); got.LastScan != "" || got.Size != "" {
		t.Errorf("last scan = %q, content = %q", got.LastScan, got.Size)
	}
	if got := d.folder(syncthing.Folder{ID: "a"}, time.Now()).LastScan; got != "never" {
		t.Errorf("last scan = %q", got)
	}
}

func TestAFolderPausedThereIsNotSyncing(t *testing.T) {
	d := newData()
	d.Config.Devices = []syncthing.Device{{DeviceID: "b"}}
	d.Connections.Connections = map[string]syncthing.Connection{"b": {Connected: true}}
	d.completion[share{"a", "b"}] = syncthing.Completion{RemoteState: "paused", NeedItems: 1}
	if got := d.share(syncthing.Folder{ID: "a"}, "b").Status.Text; got != "Paused" {
		t.Errorf("status = %q", got)
	}
}

func TestARecoveredFolderIsReadAgain(t *testing.T) {
	d := newData()
	d.status["a"] = folderState{FolderStatus: syncthing.FolderStatus{State: "error", Error: "gone"}}
	recovered := syncthing.Event{Type: "StateChanged", Data: []byte(`{"folder":"a","from":"error","to":"idle"}`)}
	if !d.apply([]syncthing.Event{recovered}) || !d.status["a"].again {
		t.Error("the old error stays")
	}
}

func TestTheLogoMovesWithDownAndUp(t *testing.T) {
	at := time.Now()
	read := func(in, out int64, when time.Time) syncthing.Connections {
		return syncthing.Connections{Total: syncthing.Connection{InBytesTotal: in, OutBytesTotal: out, At: when}}
	}
	d := newData()
	d.previous, d.Connections = read(5, 5, at), read(5, 5, at.Add(3*time.Second))
	if now := d.view(at).Connection; now.Receiving || now.Sending || now.Down != "0 B/s" || now.Up != "0 B/s" {
		t.Errorf("at rest: %+v", now)
	}
	d.Connections = read(5, 305, at.Add(3*time.Second))
	if now := d.view(at).Connection; now.Receiving || !now.Sending || now.Up != "100 B/s" {
		t.Errorf("with something going up: %+v", now)
	}
	d.Connections = read(35, 3005, at.Add(3*time.Second))
	if now := d.view(at).Connection; now.Receiving || !now.Sending || now.Down != "10 B/s" {
		t.Errorf("an upload with its answers: %+v", now)
	}
	d.Connections = read(605, 3005, at.Add(3*time.Second))
	if now := d.view(at).Connection; !now.Receiving || !now.Sending {
		t.Errorf("both ways: %+v", now)
	}
	d.Connections = read(20, 65, at.Add(3*time.Second))
	d.Connections.Connections = map[string]syncthing.Connection{"a": {Connected: true}, "b": {}}
	if now := d.view(at).Connection; now.Receiving || now.Sending || now.Up != "20 B/s" {
		t.Errorf("a greeting: %+v", now)
	}
}

func TestTransfersOfTwoFoldersWithOneName(t *testing.T) {
	d := newData()
	d.Config.Folders = []syncthing.Folder{{ID: "a", Label: "Photos"}, {ID: "b", Label: "Photos"}}
	d.transfers = map[string]map[string]transfer{"a": {"x": {Done: 1, Total: 2}}, "b": {"x": {Done: 1, Total: 4}}}
	want := []Transfer{
		{Folder: "Photos", FolderID: "a", Path: "x", Text: "1 B of 2 B", Percent: 50, Parts: []Part{}},
		{Folder: "Photos", FolderID: "b", Path: "x", Text: "1 B of 4 B", Percent: 25, Parts: []Part{}},
	}
	if got := d.transferList(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestADeviceIsNotUpToDateBeforeAllItsFoldersAreRead(t *testing.T) {
	d := newData()
	d.Connections.Connections = map[string]syncthing.Connection{"B": {Connected: true}}
	for _, id := range []string{"a", "b", "c"} {
		d.Config.Folders = append(d.Config.Folders, syncthing.Folder{ID: id, Devices: []syncthing.FolderDevice{{DeviceID: "B"}}})
	}
	for _, unread := range d.Config.Folders {
		for _, folder := range d.Config.Folders {
			d.completion[share{folder.ID, "B"}] = syncthing.Completion{RemoteState: "valid"}
		}
		delete(d.completion, share{unread.ID, "B"})
		if got := d.device(syncthing.Device{DeviceID: "B"}, time.Now()).Status; got != loading {
			t.Errorf("without %s: %v", unread.ID, got)
		}
	}
}

// The sum only shows when nothing is missing from it.
func TestTheSizeOfAllFolders(t *testing.T) {
	d := newData()
	d.Config.Folders = []syncthing.Folder{{ID: "a"}, {ID: "b"}, {ID: "c", Paused: true}}
	d.status["a"] = folderState{FolderStatus: syncthing.FolderStatus{LocalFiles: 1000, LocalBytes: 1 << 30}}
	if self := d.self(time.Now()); self.Size != "" || self.Uptime != "" {
		t.Errorf("before all is known: %+v", self)
	}
	d.status["b"] = folderState{FolderStatus: syncthing.FolderStatus{LocalFiles: 200, LocalBytes: 1 << 30}}
	now := time.Now()
	d.started = now.Add(-(2*24 + 23) * time.Hour)
	self := d.self(now)
	if self.Size != "2.0 GiB" || self.Uptime != "2 d 23 h" ||
		self.Help != "1,200 files in 2 folders on this device. Ignored files and old versions are not in it, nor 1 paused folder." {
		t.Errorf("got %+v", self)
	}
}

func TestTheStateOfAllSaysWhatItMeans(t *testing.T) {
	for text, want := range map[string]string{
		"Up to Date": "all files", "Syncing": "Downloading", "1 Folder Paused": "until you resume it", "All Folders Paused": "Nothing", "Something New": "",
	} {
		if help := overallHelp(text); !strings.Contains(help, want) || (help == "") != (want == "") {
			t.Errorf("%s: %q", text, help)
		}
	}
}

// Syncthing counts a file that no connected device can send as an error, too.
func TestAFileThatWaitsForADeviceHasNotFailed(t *testing.T) {
	broken := []syncthing.FileError{{Path: "x", Error: "permission denied"}}
	folder := syncthing.Folder{Devices: []syncthing.FolderDevice{{}, {}}}
	for _, one := range []struct {
		what  string
		state folderState
		want  string
		dot   Role
	}{
		{"waits", folderState{FolderStatus: syncthing.FolderStatus{State: "idle", NeedTotalItems: 1, Errors: 1}, waits: true}, "Waiting for a Device", Warning},
		{"fails", folderState{FolderStatus: syncthing.FolderStatus{State: "idle", NeedTotalItems: 1, Errors: 1}, failed: broken}, "Failed Items", Error},
		{"not known yet", folderState{FolderStatus: syncthing.FolderStatus{State: "idle", NeedTotalItems: 1, Errors: 1}}, "Out of Sync", Warning},
		{"a scan fails", folderState{FolderStatus: syncthing.FolderStatus{State: "idle", Errors: 1}}, "Failed Items", Error},
		{"fails while data moves", folderState{FolderStatus: syncthing.FolderStatus{State: "syncing", NeedTotalItems: 2, Errors: 1}, failed: broken}, "Syncing", Error},
		{"fails while it scans", folderState{FolderStatus: syncthing.FolderStatus{State: "scanning", Errors: 1}, failed: broken}, "Failed Items", Error},
	} {
		status := folderStatus(folder, one.state)
		if dot := folderSync(status, folderLocal(one.state.FolderStatus), true, one.state.fails()); status.Text != one.want || dot != one.dot {
			t.Errorf("%s: %s with a dot in %s", one.what, status.Text, dot)
		}
	}
	for text, waits := range map[string]bool{
		"syncing: no connected device has the required version of this file": true,
		"syncing: finishing: pull: connection closed":                        true,
		"syncing: insufficient space in folder":                              false,
	} {
		if waitsForDevice(syncthing.FileError{Error: text}) != waits {
			t.Errorf("%s: %v", text, !waits)
		}
	}
}

// The same numbers as in Syncthing's Web UI: parts of all blocks, and what is on
// its way is seen from the first moment.
func TestThePartsOfATransfer(t *testing.T) {
	for name, one := range map[string]struct {
		event, want string
	}{
		"all kinds":                      {`{"total":200,"reused":20,"copiedFromOrigin":40,"copiedFromElsewhere":10,"pulled":60,"pulling":50}`, "reused 10, original 20, elsewhere 5, pulled 30, pulling 25"},
		"just begun":                     {`{"total":1000}`, "pulling 1"},
		"nearly there":                   {`{"total":1000,"pulled":995,"pulling":5}`, "pulled 99.5, pulling 0.5"},
		"copying ends":                   {`{"total":10,"copiedFromOrigin":10}`, "original 100"},
		"old Syncthing or an empty file": {`{"bytesDone":1,"bytesTotal":2}`, ""},
	} {
		var file transfer
		if err := json.Unmarshal([]byte(one.event), &file); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, part := range file.parts() {
			got = append(got, fmt.Sprintf("%s %g", part.Kind, part.Percent))
		}
		if strings.Join(got, ", ") != one.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}
