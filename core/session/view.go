// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/syncshell/syncshell-gui/core/syncthing"
)

// view puts everything the session knows into final words.
func (d *data) view(now time.Time) State {
	in, out := d.speed(down, ""), d.speed(up, "")
	least := 1.0
	for _, one := range d.Connections.Connections {
		if one.Connected {
			least += 20 // devices greet each other now and then, also at rest
		}
	}
	state := State{
		Loading: d.early,
		Connection: Connection{
			Online: true, WebURL: d.webURL,
			Down: d.rate(down, ""), Up: d.rate(up, ""),
			Receiving: in >= max(least, out/20), Sending: out >= max(least, in/20),
		},
		Self:       d.self(now),
		FolderRoot: d.folderRoot(),
		Requests:   d.requests(now),
		offers:     d.offers(),
		Notices:    d.notices(now),
		Transfers:  d.transferList(),
		Changes:    d.changeList(now),
		Folders:    []Folder{},
		Devices:    []Device{},
	}
	for _, folder := range d.Config.Folders {
		state.Folders = append(state.Folders, d.folder(folder, now))
	}
	for _, device := range d.Config.Devices {
		if device.DeviceID != d.System.MyID {
			state.Devices = append(state.Devices, d.device(device, now))
		}
	}
	slices.SortStableFunc(state.Folders, func(a, b Folder) int { return compareNames(a.Label, b.Label) })
	slices.SortStableFunc(state.Devices, func(a, b Device) int { return compareNames(a.Name, b.Name) })
	state.Connection.Status = overall(state.Folders, state.Devices)
	state.Connection.Help = overallHelp(state.Connection.Status.Text)
	state.Now = d.now(state.Folders)
	return state
}

func compareNames(a, b string) int {
	return cmp.Compare(strings.ToLower(a), strings.ToLower(b))
}

// overall is the state at the bottom left, the most important one of all
// folders and devices. It never looks better than any of them.
func overall(folders []Folder, devices []Device) Status {
	first := func(texts ...string) (Status, bool) {
		for _, text := range texts {
			for _, folder := range folders {
				if folder.Status.Text == text {
					return folder.Status, true
				}
			}
		}
		return Status{}, false
	}
	if _, found := first("Stopped", "Failed Items"); found {
		return Status{"Needs Attention", Error}
	}
	if status, found := first("Loading"); found {
		return status
	}
	if status, found := first("Syncing", "Preparing to Sync", "Scanning", "Waiting to Sync", "Waiting to Scan",
		"Cleaning Versions", "Waiting to Clean", "Starting", "Unknown"); found {
		return status
	}
	paused, away, connected := 0, 0, 0
	for _, folder := range folders {
		if folder.Paused {
			paused++
		}
	}
	for _, device := range devices {
		switch {
		case device.Paused:
			away++
		case device.Status.Text != "Disconnected":
			connected++
		}
	}
	// Nobody should miss that nothing is synced any more.
	switch {
	case paused > 0 && paused == len(folders):
		return Status{"All Folders Paused", Warning}
	case away > 0 && away == len(devices):
		return Status{"All Devices Paused", Warning}
	case paused > 0:
		return Status{count(paused, "Folder") + " Paused", Warning}
	case away > 0:
		return Status{count(away, "Device") + " Paused", Warning}
	case len(devices) == 0:
		return Status{"No Other Devices", Muted}
	case connected == 0:
		return Status{"No Device Connected", Warning}
	}
	if status, found := first("Waiting for a Device", "Out of Sync", "Unexpected Items", "Local Additions"); found {
		return status
	}
	for _, folder := range folders { // a state of a newer Syncthing
		if folder.Status.Text != "Up to Date" && folder.Status.Text != "Unshared" {
			return folder.Status
		}
	}
	return Status{"Up to Date", Success}
}

// loading says that Syncthing was not asked yet or has not answered. Its own
// Unknown is an answer.
var loading = Status{"Loading", Muted}

func (d *data) folder(folder syncthing.Folder, now time.Time) Folder {
	state, known := d.status[folder.ID]
	view := Folder{
		ID: folder.ID, Label: folderName(folder), Path: folder.Path, Short: shortPath(folder.Path),
		Type: folderType(folder.Type), Paused: folder.Paused,
		Status: folderStatus(folder, state),
		Error:  cmp.Or(state.Error, state.WatchError),
		Failed: state.broken, Errors: []PathError{}, Shares: []Share{},
	}
	if !known && !folder.Paused {
		view.Status = loading
	}
	if !d.early {
		view.LastScan = ago(d.FolderStats[folder.ID].LastScan, now)
	}
	if known && !folder.Paused {
		view.Percent = percent(state.GlobalBytes, state.NeedBytes, state.NeedTotalItems)
		view.Files, view.Bytes = number(state.LocalFiles), size(state.LocalBytes)
		view.Size = count(state.LocalFiles, "file") + ", " + view.Bytes
		view.Need = need(state.NeedTotalItems, state.NeedBytes)
		view.Sequence = state.Sequence
	}
	view.Help, view.Local = folderHelp(folder, view.Status, state), folderLocal(state.FolderStatus)
	view.Sync = folderSync(view.Status, view.Local, view.LastScan != notYet, state.fails())
	switch {
	case folder.Paused:
	case folder.Type == "sendonly" && state.NeedTotalItems > 0:
		view.Settle = "override"
	case state.ReceiveOnlyTotalItems > 0 && folder.Type == "receiveencrypted":
		view.Settle = "unexpected"
	case state.ReceiveOnlyTotalItems > 0:
		view.Settle = "revert"
	}
	if folder.Paused {
		view.LastScan = "" // Syncthing does not say
	}
	for _, failed := range state.failed {
		view.Errors = append(view.Errors, PathError(failed))
	}
	for _, member := range folder.Devices {
		if member.DeviceID != d.System.MyID {
			one := d.share(folder, member.DeviceID)
			one.ID, one.Name = member.DeviceID, d.deviceName(member.DeviceID)
			one.Encrypted = member.EncryptionPassword != ""
			view.Shares = append(view.Shares, one)
		}
	}
	slices.SortStableFunc(view.Shares, func(a, b Share) int { return compareNames(a.Name, b.Name) })
	return view
}

func (d *data) device(device syncthing.Device, now time.Time) Device {
	connection := d.Connections.Connections[device.DeviceID]
	view := Device{
		ID: device.DeviceID, Name: d.deviceName(device.DeviceID), Paused: device.Paused, Shares: []Share{},
		Untrusted: device.Untrusted,
	}
	if !d.early {
		view.LastSeen = ago(d.DeviceStats[device.DeviceID].LastSeen, now)
	}
	var total syncthing.Completion
	unread := false
	for _, folder := range d.Config.Folders {
		if !sharedWith(folder, device.DeviceID) {
			continue
		}
		one := d.share(folder, device.DeviceID)
		one.ID, one.Name = folder.ID, folderName(folder)
		view.Shares = append(view.Shares, one)
		completion, known := d.completion[share{folder.ID, device.DeviceID}]
		unread = unread || !known && !folder.Paused
		if !folder.Paused && (completion.RemoteState == "valid" || completion.RemoteState == "paused") {
			total.GlobalBytes += completion.GlobalBytes
			total.NeedBytes += completion.NeedBytes
			total.NeedItems += completion.NeedItems + completion.NeedDeletes
		}
	}
	slices.SortStableFunc(view.Shares, func(a, b Share) int { return compareNames(a.Name, b.Name) })
	view.Percent = percent(total.GlobalBytes, total.NeedBytes, total.NeedItems)
	view.Need = need(total.NeedItems, total.NeedBytes)
	switch {
	case device.Paused:
		view.Status = Status{"Paused", Warning}
	case d.early:
		view.Status = loading
	case !connection.Connected:
		view.Status = Status{"Disconnected", Muted}
	case len(view.Shares) == 0:
		view.Status = Status{"Connected", Success}
	case total.NeedItems > 0:
		view.Status = Status{"Syncing", Warning}
	case unread:
		view.Status = loading
	default:
		view.Status = Status{"Up to Date", Success}
	}
	if connection.Connected {
		view.LastSeen = "now"
		view.Address, view.Version = connection.Address, connection.ClientVersion
		view.Down, view.Up = d.rate(down, device.DeviceID), d.rate(up, device.DeviceID)
	}
	return view
}

// share is how far a device is with a folder. The caller adds the name.
func (d *data) share(folder syncthing.Folder, deviceID string) Share {
	devicePaused := slices.ContainsFunc(d.Config.Devices, func(device syncthing.Device) bool {
		return device.DeviceID == deviceID && device.Paused
	})
	completion, known := d.completion[share{folder.ID, deviceID}]
	missing := completion.NeedItems + completion.NeedDeletes
	one := Share{Percent: 100}
	switch {
	case folder.Paused || devicePaused:
		one.Status = Status{"Paused", Warning}
	case d.early:
		one.Status = loading
	case !d.Connections.Connections[deviceID].Connected:
		one.Status = Status{"Disconnected", Muted}
	case !known:
		one.Status = loading
	case completion.RemoteState == "unknown":
		one.Status = Status{"Unknown", Muted}
	case completion.RemoteState == "notSharing":
		one.Status = Status{"Not Accepted", Muted}
	case completion.RemoteState == "paused":
		one.Status = Status{"Paused", Warning}
	case missing > 0:
		one.Status = Status{"Syncing", Warning}
		one.Percent = percent(completion.GlobalBytes, completion.NeedBytes, missing)
	default:
		one.Status = Status{"Up to Date", Success}
	}
	return one
}

// waitsForDevice tells what nobody has to repair from what failed. Syncthing
// lists both, and only the text says which it is.
func waitsForDevice(file syncthing.FileError) bool {
	return slices.ContainsFunc([]string{
		"no connected device has the required version of this file", "peers who had this file went away",
		"no connection to device", "connection closed", "read timeout",
	}, func(text string) bool { return strings.Contains(file.Error, text) })
}

// fails is about more than files that wait for a device. Before the texts are
// read, only a scan can have failed for sure: nothing is missing then.
func (f folderState) fails() bool {
	if f.Errors == 0 && f.PullErrors == 0 || f.waits {
		return false
	}
	return len(f.failed) > 0 || f.NeedTotalItems == 0
}

// folderStatus uses the words of Syncthing's own Web UI, as the TUI does.
func folderStatus(folder syncthing.Folder, status folderState) Status {
	switch {
	case folder.Paused:
		return Status{"Paused", Warning}
	case status.Error != "" || status.State == "error":
		return Status{"Stopped", Error}
	case status.State == "":
		return Status{"Unknown", Muted}
	case status.State == "syncing": // one unreadable file would hide a whole download
		return Status{"Syncing", Warning}
	case status.fails():
		return Status{"Failed Items", Error}
	case status.waits:
		return Status{"Waiting for a Device", Warning}
	case status.State == "sync-waiting":
		return Status{"Waiting to Sync", Warning}
	case status.State == "sync-preparing":
		return Status{"Preparing to Sync", Warning}
	case status.State == "scan-waiting":
		return Status{"Waiting to Scan", Warning}
	case status.State == "clean-waiting":
		return Status{"Waiting to Clean", Warning}
	case status.State == "cleaning":
		return Status{"Cleaning Versions", Warning}
	case status.State != "idle":
		return Status{strings.ToUpper(status.State[:1]) + status.State[1:], Warning}
	case status.NeedTotalItems > 0:
		return Status{"Out of Sync", Warning}
	case folder.Type == "receiveonly" && status.ReceiveOnlyTotalItems > 0:
		return Status{"Local Additions", Warning}
	case folder.Type == "receiveencrypted" && status.ReceiveOnlyTotalItems > 0:
		return Status{"Unexpected Items", Warning}
	case len(folder.Devices) <= 1:
		return Status{"Unshared", Muted}
	}
	return Status{"Up to Date", Success}
}

// self adds up what Syncthing calls the local state, as its Web UI does.
func (d *data) self(now time.Time) Self {
	self := Self{ID: d.System.MyID, Name: d.deviceName(d.System.MyID)}
	if !d.started.IsZero() {
		self.Uptime = lasting(now.Sub(d.started))
	}
	files, bytes, folders, paused := 0, int64(0), 0, 0
	for _, folder := range d.Config.Folders {
		state, known := d.status[folder.ID]
		switch {
		case folder.Paused:
			paused++
		case !known:
			return self // a part of the sum would look like all of it
		default:
			files, bytes, folders = files+state.LocalFiles, bytes+state.LocalBytes, folders+1
		}
	}
	if folders == 0 {
		return self
	}
	self.Size = size(bytes)
	self.Help = count(files, "file") + " in " + count(folders, "folder") + " on this device. Ignored files and old versions are not in it"
	if paused > 0 {
		self.Help += ", nor " + count(paused, "paused folder")
	}
	self.Help += "."
	return self
}

func lasting(past time.Duration) string {
	switch hours := int(past.Hours()); {
	case hours >= 24:
		return fmt.Sprintf("%d d %d h", hours/24, hours%24)
	case hours > 0:
		return fmt.Sprintf("%d h", hours)
	default:
		return fmt.Sprintf("%d min", int(past.Minutes()))
	}
}

func (d *data) notices(now time.Time) []Notice {
	notices := []Notice{}
	if d.Restart.Required {
		notices = append(notices, Notice{Key: "restart", Kind: "restart", Title: "Restart Needed",
			Detail: "The settings are saved. Syncthing uses them after a restart."})
	}
	for _, line := range d.Errors.Errors {
		text := line.Message
		for _, device := range d.Config.Devices {
			text = strings.ReplaceAll(text, device.DeviceID, d.deviceName(device.DeviceID))
		}
		notices = append(notices, Notice{Key: "error:" + line.When.String(), Kind: "error",
			Title: "Syncthing Reports an Error", Detail: text, When: ago(line.When, now)})
	}
	return notices
}

func (d *data) offers() map[share]syncthing.FolderOffer {
	offers := map[share]syncthing.FolderOffer{}
	for folder, pending := range d.PendingFolders {
		for device, offer := range pending.OfferedBy {
			offers[share{folder, device}] = offer
		}
	}
	return offers
}

func (d *data) requests(now time.Time) []Request {
	requests := []Request{}
	for id, offer := range d.PendingDevices {
		name := cmp.Or(offer.Name, shortID(id))
		requests = append(requests, Request{
			Key: "device:" + id, Kind: "device", DeviceID: id, DeviceName: name, address: offer.Address,
			Title:  name + " wants to connect",
			Detail: "Device " + shortID(id) + " at " + offer.Address + ", " + ago(offer.Time, now),
		})
	}
	for folderID, pending := range d.PendingFolders {
		known := slices.ContainsFunc(d.Config.Folders, func(folder syncthing.Folder) bool {
			return folder.ID == folderID
		})
		for deviceID, offer := range pending.OfferedBy {
			label := cmp.Or(offer.Label, folderID)
			detail := "Folder ID " + folderID + ", " + ago(offer.Time, now)
			if known {
				detail = "You already have this folder. Share adds the device to it."
			}
			requests = append(requests, Request{
				Key: "folder:" + deviceID + ":" + folderID, Kind: "folder",
				DeviceID: deviceID, DeviceName: d.deviceName(deviceID),
				FolderID: folderID, Label: label, Known: known, Encrypted: offer.ReceiveEncrypted, Password: offer.RemoteEncrypted,
				Title:  d.deviceName(deviceID) + " wants to share \"" + label + "\"",
				Detail: detail,
			})
		}
	}
	slices.SortFunc(requests, func(a, b Request) int { return cmp.Compare(a.Key, b.Key) })
	return requests
}

// now is the line above the activity: what moves, or why nothing does.
func (d *data) now(folders []Folder) Status {
	files, done, total := 0, int64(0), int64(0)
	for _, folder := range d.transfers {
		for _, file := range folder {
			files, done, total = files+1, done+file.Done, total+file.Total
		}
	}
	if files > 0 {
		return Status{"Downloading " + count(files, "file") + ": " + size(done) + " of " + size(total), Info}
	}
	// which names one folder or counts several.
	which := func(is func(Folder) bool) (string, int) {
		found, name := 0, ""
		for _, folder := range folders {
			if is(folder) {
				found, name = found+1, folder.Label
			}
		}
		if found == 1 {
			return name, 1
		}
		return count(found, "folder"), found
	}
	in := func(texts ...string) func(Folder) bool {
		return func(folder Folder) bool { return slices.Contains(texts, folder.Status.Text) }
	}
	if name, found := which(in("Syncing", "Preparing to Sync")); found > 0 {
		return Status{"Syncing " + name, Info}
	}
	if name, found := which(in("Scanning")); found > 0 {
		return Status{"Scanning " + name, Warning}
	}
	if _, paused := which(in("Paused")); paused > 0 && paused == len(folders) {
		return Status{"All folders paused", Warning}
	}
	if name, behind := which(func(folder Folder) bool { return folder.Need != "" }); behind > 0 {
		if behind == 1 {
			return Status{"Nothing is moving, " + name + " is out of sync", Warning}
		}
		return Status{"Nothing is moving, " + name + " are out of sync", Warning}
	}
	return Status{"Nothing to download", Success}
}

func (d *data) transferList() []Transfer {
	list := []Transfer{}
	for _, folderID := range slices.Sorted(maps.Keys(d.transfers)) {
		files := d.transfers[folderID]
		for _, path := range slices.Sorted(maps.Keys(files)) {
			file := files[path]
			list = append(list, Transfer{
				Folder: d.folderLabel(folderID), FolderID: folderID, Path: path,
				Text:    size(file.Done) + " of " + size(file.Total),
				Percent: percent(file.Total, file.Total-file.Done, 1),
				Parts:   file.parts(),
			})
		}
	}
	return list
}

// parts are computed like in Syncthing's Web UI. What is on its way counts as one
// percent at least, to be seen.
func (t transfer) parts() []Part {
	here := t.Reused + t.Original + t.Elsewhere + t.Pulled
	if t.Blocks > 0 && here <= 0.99*t.Blocks {
		t.Pulling = max(t.Pulling, 0.01*t.Blocks)
	}
	list := []Part{}
	for _, one := range []struct {
		kind, label string
		blocks      float64
	}{
		{"reused", "Reused", t.Reused}, {"original", "Copied from original", t.Original},
		{"elsewhere", "Copied from elsewhere", t.Elsewhere}, {"pulled", "Downloaded", t.Pulled}, {"pulling", "Downloading", t.Pulling},
	} {
		if t.Blocks > 0 && one.blocks > 0 {
			list = append(list, Part{one.kind, one.label, 100 * one.blocks / t.Blocks})
		}
	}
	return list
}

func (d *data) changeList(now time.Time) []Change {
	list := []Change{}
	for _, event := range slices.Backward(d.changes) {
		var change struct {
			Folder     string `json:"folder"`
			Action     string `json:"action"`
			Path       string `json:"path"`
			ModifiedBy string `json:"modifiedBy"`
		}
		if json.Unmarshal(event.Data, &change) != nil {
			continue
		}
		action := Status{"Changed", Success}
		if change.Action == "deleted" {
			action = Status{"Deleted", Error}
		}
		by := change.ModifiedBy
		for _, device := range d.Config.Devices {
			if by != "" && strings.HasPrefix(device.DeviceID, by) {
				by = d.deviceName(device.DeviceID)
				break
			}
		}
		list = append(list, Change{
			Key: strconv.FormatInt(event.GlobalID, 10), Folder: d.folderLabel(change.Folder), FolderID: change.Folder,
			Path: change.Path, Gone: change.Action == "deleted", Action: action, By: by, When: ago(event.Time, now),
		})
	}
	return list
}

func (d *data) deviceName(id string) string {
	for _, device := range d.Config.Devices {
		if device.DeviceID == id && device.Name != "" {
			return device.Name
		}
	}
	return shortID(id)
}

func (d *data) folderLabel(id string) string {
	for _, folder := range d.Config.Folders {
		if folder.ID == id {
			return folderName(folder)
		}
	}
	return id
}

// folderRoot follows the system Syncthing runs on, not the one this runs on.
func (d *data) folderRoot() string {
	root := cmp.Or(d.Config.Defaults.Folder.Path, "~")
	if rest, home := strings.CutPrefix(root, "~"); home && d.System.Tilde != "" {
		root = d.System.Tilde + rest
	}
	return strings.TrimRight(root, `/\\`) + cmp.Or(d.System.PathSeparator, "/")
}

func folderName(folder syncthing.Folder) string { return cmp.Or(folder.Label, folder.ID) }

func sharedWith(folder syncthing.Folder, deviceID string) bool {
	return slices.ContainsFunc(folder.Devices, func(member syncthing.FolderDevice) bool {
		return member.DeviceID == deviceID
	})
}

func folderType(kind string) string {
	switch kind {
	case "sendonly":
		return "Send Only"
	case "receiveonly":
		return "Receive Only"
	case "receiveencrypted":
		return "Receive Encrypted"
	}
	return "Send & Receive"
}

func shortID(id string) string {
	short, _, _ := strings.Cut(id, "-")
	return short
}

// percent never says 100 while something is missing.
func percent(total, missing int64, items int) int {
	if missing <= 0 && items <= 0 {
		return 100
	}
	if missing <= 0 {
		return 95 // only deletes or metadata left, as in the Web UI
	}
	if total <= 0 {
		return 0
	}
	return int(max(0, min(99, 100*(total-missing)/total)))
}

func need(items int, bytes int64) string {
	if items == 0 {
		return ""
	}
	return count(items, "item") + ", " + size(bytes)
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return number(n) + " " + noun + "s"
}

// number has a comma every three digits.
func number(n int) string {
	digits := strconv.Itoa(n)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}

func size(bytes int64) string {
	if bytes < 1024 {
		return strconv.FormatInt(max(0, bytes), 10) + " B"
	}
	value, unit := float64(bytes), 0
	for value >= 1024 && unit < 4 {
		value /= 1024
		unit++
	}
	precision := 1
	if value >= 100 {
		precision = 0
	}
	return strconv.FormatFloat(value, 'f', precision, 64) + " " + []string{"", "KiB", "MiB", "GiB", "TiB"}[unit]
}

func down(c syncthing.Connection) int64 { return c.InBytesTotal }
func up(c syncthing.Connection) int64   { return c.OutBytesTotal }

func (d *data) rate(counter func(syncthing.Connection) int64, deviceID string) string {
	return size(int64(d.speed(counter, deviceID))) + "/s"
}

// speed is in bytes per second since the previous read, for one device or in total.
func (d *data) speed(counter func(syncthing.Connection) int64, deviceID string) float64 {
	before, after := d.previous.Total, d.Connections.Total
	if deviceID != "" {
		before, after = d.previous.Connections[deviceID], d.Connections.Connections[deviceID]
	}
	seconds := after.At.Sub(before.At).Seconds()
	if before.At.IsZero() || seconds <= 0 {
		return 0
	}
	return float64(counter(after)-counter(before)) / seconds
}

const notYet = "never"

func ago(when, now time.Time) string {
	if when.Unix() <= 0 {
		return notYet
	}
	past := now.Sub(when)
	switch {
	case past < time.Minute:
		return "just now"
	case past < time.Hour:
		return fmt.Sprintf("%d min ago", int(past.Minutes()))
	case past < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(past.Hours()))
	case past < 7*24*time.Hour:
		return fmt.Sprintf("%d d ago", int(past.Hours()/24))
	}
	return when.Local().Format("2006-01-02")
}

// shortPath has the last two names of a path, which tell folders apart.
func shortPath(path string) string {
	path = strings.TrimRight(filepath.ToSlash(path), "/")
	if home, err := os.UserHomeDir(); err == nil {
		if inside, ok := strings.CutPrefix(path+"/", filepath.ToSlash(home)+"/"); ok {
			path = strings.TrimRight("~/"+inside, "/")
		}
	}
	names := strings.Split(path, "/")
	if len(names) <= 3 {
		return path
	}
	return ".../" + strings.Join(names[len(names)-2:], "/")
}
