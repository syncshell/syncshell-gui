// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/syncshell/syncshell-gui/core/syncthing"
)

// Args are the arguments of all actions; each one uses a few of them.
type Args struct {
	ID       string   `json:"id"`       // folder or device
	Name     string   `json:"name"`     // device name or folder label
	Path     string   `json:"path"`     // new folder, or the one in a question
	Type     string   `json:"type"`     // of the folder in a question
	Paused   bool     `json:"paused"`   // pause or resume
	Share    []string `json:"share"`    // devices to add to a folder
	Unshare  []string `json:"unshare"`  // devices to remove from a folder
	DeviceID string   `json:"deviceID"` // who sent a request
	// Values are the changed fields of the part of the configuration in ID.
	Values map[string]any `json:"values"`
	// Encrypted is what an offer said when its form was opened. It may be gone.
	Encrypted bool `json:"encrypted"`
	// Passwords are for new members that get the folder encrypted, by device.
	Passwords map[string]string `json:"passwords"`
}

const (
	actionTimeout = 20 * time.Second
	// Syncthing answers a scan request when the scan is done. Errors come at
	// once, so after this wait the scan counts as started.
	scanStart = 1500 * time.Millisecond
)

// Do runs one named action. An error is in words for the user; the new state
// follows through OnState.
func (s *Session) Do(ctx context.Context, action string, raw json.RawMessage) error {
	var args Args
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return err
		}
	}
	args.Name = strings.TrimSpace(args.Name) // but no ID and no path: with a space it is another one
	s.mu.Lock()
	client, state := s.client, s.state
	s.mu.Unlock()
	switch action { // these change nothing in Syncthing
	case "open-webui":
		return openBrowser(state.WebUI)
	case "open-tui":
		return openTUI(state.TUI, s.ConfigPath, state.Self.ID)
	case "open-docs":
		return openDocs(args.ID)
	case "open-page":
		return openPage(args.Path)
	case "app.settings":
		return s.saveSettings(ctx, args.Values)
	}
	if s.ReadOnly {
		return errors.New("This window is read-only")
	}
	if action == "start-syncthing" {
		s.startFirst()
		return nil
	}
	if client == nil {
		return errors.New("Not connected to Syncthing")
	}
	if action == "folder.add" || action == "device.add" {
		s.adding <- struct{}{} // a second click must find what the first one added
		defer func() { <-s.adding }()
	}
	ctx, cancel := context.WithTimeout(ctx, actionTimeout) // the wait before does not count
	defer cancel()
	// What a dismissed offer said still holds.
	s.mu.Lock()
	if from := (share{args.ID, args.DeviceID}); action == "request.dismiss" {
		if offer, ok := state.offers[from]; ok {
			s.remember(from, offer)
		}
	}
	offers := maps.Clone(s.said)
	s.mu.Unlock()
	if offers != nil {
		maps.Copy(offers, state.offers)
		state.offers = offers
	}
	if len(args.Share) > 0 && state.Loading {
		return errors.New("Syncthing has not said yet what is offered. Try again in a moment")
	}
	err := run(ctx, client, state, action, args)
	switch action {
	case "conflict.restore":
		s.forgetNames()
	case "errors.clear":
		select {
		case s.again <- struct{}{}:
		default: // it will, anyway
		}
	}

	// Without an answer, the change may have happened, unless there was not
	// even a connection.
	var failed *syncthing.Error
	var dial *net.OpError
	if errors.As(err, &failed) && failed.Status == 0 && !(errors.As(err, &dial) && dial.Op == "dial") {
		return errors.New("Syncthing did not answer. The change may still have been made.")
	}
	return err
}

func run(ctx context.Context, client *syncthing.Client, state State, action string, args Args) error {
	switch action {
	case "folder.add":
		return addFolder(ctx, client, state, args)
	case "folder.edit":
		return editFolder(ctx, client, state, args)
	case "folder.pause":
		return setPaused(ctx, client, syncthing.Folders, args.ID, args.Paused)
	case "folders.pause":
		var failed error // one of them must not keep the others from it
		for _, folder := range state.Folders {
			if folder.Paused != args.Paused {
				if err := setPaused(ctx, client, syncthing.Folders, folder.ID, args.Paused); err != nil {
					failed = errors.New(folder.Label + ": " + err.Error())
				}
			}
		}
		return failed
	case "devices.pause":
		var failed error
		for _, device := range state.Devices { // without this one
			if device.Paused != args.Paused {
				if err := setPaused(ctx, client, syncthing.Devices, device.ID, args.Paused); err != nil {
					failed = errors.New(device.Name + ": " + err.Error())
				}
			}
		}
		return failed
	case "folder.override": // makes the others like this device
		if err := sameFolder(ctx, client, args); err != nil {
			return err
		}
		return client.Post(ctx, "db/override", url.Values{"folder": {args.ID}})
	case "folder.revert": // makes this device like the others
		if err := sameFolder(ctx, client, args); err != nil {
			return err
		}
		return client.Post(ctx, "db/revert", url.Values{"folder": {args.ID}})
	case "folder.remove":
		if err := sameFolder(ctx, client, args); err != nil {
			return err
		}
		return client.Delete(ctx, syncthing.Folders, args.ID)
	case "folder.rescan":
		return rescan(ctx, client, args.ID)
	case "folders.rescan":
		err := rescan(ctx, client, "")
		var failed *syncthing.Error
		if errors.As(err, &failed) && failed.Status == http.StatusInternalServerError {
			return errors.New("Some folders could not be scanned. Each of them says why") // its answer is raw data
		}
		return err
	case "device.add":
		return addDevice(ctx, client, state, args)
	case "device.rename":
		return client.Patch(ctx, syncthing.Devices, args.ID, map[string]any{"name": args.Name})
	case "device.pause":
		return setPaused(ctx, client, syncthing.Devices, args.ID, args.Paused)
	case "device.remove":
		return client.Delete(ctx, syncthing.Devices, args.ID)
	case "config.patch":
		return patchConfig(ctx, client, args)
	case "errors.clear":
		return client.Post(ctx, "system/error/clear", nil)
	case "syncthing.restart":
		return client.Post(ctx, "system/restart", nil)
	case "syncthing.shutdown":
		return client.Post(ctx, "system/shutdown", nil)
	case "conflict.restore":
		if err := restore(state, args); err != nil {
			return err
		}
		return rescan(ctx, client, args.ID)
	case "request.dismiss":
		return client.DismissPending(ctx, args.DeviceID, args.ID)
	case "request.ignore":
		if err := ignore(ctx, client, state, args); err != nil {
			return err
		}
		return client.DismissPending(ctx, args.DeviceID, args.ID)
	}
	return errors.New("Unknown action " + action)
}

// sameFolder tells whether the folder is still the one that the question showed.
// Another one can have its ID by now.
func sameFolder(ctx context.Context, client *syncthing.Client, args Args) error {
	// All of them, because one with a slash in its ID cannot be read alone.
	var folders []syncthing.Folder
	if err := client.Get(ctx, "config/folders", nil, &folders); err != nil {
		return err
	}
	for _, folder := range folders {
		if folder.ID == args.ID && (args.Path != "" && folder.Path != args.Path || args.Type != "" && folderType(folder.Type) != args.Type) {
			return errors.New("Another folder has taken its place. Look at it again")
		}
	}
	return nil
}

// setPaused changes nothing else. A PUT of all at once would be one request, but
// also fill in versioning parameters from the defaults, see IgnoreDevice.
func setPaused(ctx context.Context, client *syncthing.Client, kind syncthing.Kind, id string, paused bool) error {
	return client.Patch(ctx, kind, id, map[string]any{"paused": paused})
}

// ignore puts an offer on the list of those that Syncthing no longer reports.
func ignore(ctx context.Context, client *syncthing.Client, state State, args Args) error {
	now := time.Now().Format(time.RFC3339)
	if args.ID == "" {
		address := "" // for the list of ignored devices in the Web UI
		for _, request := range state.Requests {
			if request.Kind == "device" && request.DeviceID == args.DeviceID {
				address = request.address
			}
		}
		return client.IgnoreDevice(ctx, map[string]any{"deviceID": args.DeviceID, "name": args.Name, "address": address, "time": now})
	}
	device, err := client.Read(ctx, syncthing.Devices, args.DeviceID)
	if err != nil {
		return err
	}
	ignored, _ := device["ignoredFolders"].([]any)
	return client.Patch(ctx, syncthing.Devices, args.DeviceID, map[string]any{
		"ignoredFolders": append(ignored, map[string]any{"id": args.ID, "label": args.Name, "time": now}),
	})
}

// addFolder adds a new folder or, with an ID, accepts an offered one.
func addFolder(ctx context.Context, client *syncthing.Client, state State, args Args) error {
	args.Path = strings.TrimSpace(args.Path) // typed
	if args.ID == "" {
		random := strings.ToLower(rand.Text()) // letters and digits, as in the Web UI
		args.ID = random[:5] + "-" + random[5:10]
	}
	home := args.Path == "~" || strings.HasPrefix(filepath.ToSlash(args.Path), "~/") // only Windows takes ~\
	if !filepath.IsAbs(args.Path) && !home {
		return errors.New("Enter the full path of the directory") // Syncthing would take it and fail
	}
	// The form proposes a location by name. An offer named "." must not share the
	// whole home, and two with the same name must not end up in one directory,
	// or files reach devices they are not for.
	if place(args.Path) == place(state.FolderRoot) {
		return errors.New("New folders go into this directory. Choose one inside it")
	}
	folder, err := client.Template(ctx, syncthing.Folders)
	if err != nil {
		return err
	}
	var config syncthing.Config // the last look before adding, which would replace a folder
	if err := client.Get(ctx, "config", nil, &config); err != nil {
		return err
	}
	for _, folder := range config.Folders {
		if folder.ID == args.ID { // Add would overwrite it
			return errors.New("This folder is already in your list")
		}
		if place(folder.Path) == place(args.Path) {
			return errors.New("\"" + folderName(folder) + "\" already syncs this directory")
		}
	}
	folder["id"], folder["label"], folder["path"] = args.ID, args.Name, args.Path
	folder["devices"] = members(nil, append([]string{state.Self.ID}, args.Share...), nil, args.Passwords)
	for _, id := range args.Share {
		offer, offered := state.offers[share{args.ID, id}]
		if offer.ReceiveEncrypted || !offered && args.Encrypted && id == args.DeviceID { // gone while its form was open
			// The same as in the Web UI. As a plain folder, it would break the
			// connection to that device for all other folders, too.
			folder["type"], folder["ignorePerms"], folder["fsWatcherEnabled"] = "receiveencrypted", true, false
			folder["blockIndexing"] = false
			if every := folder["rescanIntervalS"]; every == 60.0 || every == 3600.0 { // not a chosen one
				folder["rescanIntervalS"] = 24 * 60 * 60
			}
			delete(folder, "versioning")
		}
	}
	if err := needsPassword(state, args, folder); err != nil {
		return err
	}
	return client.Add(ctx, syncthing.Folders, folder)
}

// overlaps names a folder that lies in this path or contains it. Files in both
// go to the devices of both.
func overlaps(state State, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	within := func(a, b string) bool {
		inside, err := filepath.Rel(place(b), place(a))
		return err == nil && inside != "." && filepath.IsLocal(inside)
	}
	for _, folder := range state.Folders {
		if within(path, folder.Path) || within(folder.Path, path) {
			return folder.Label
		}
	}
	return ""
}

// patchConfig changes values in Advanced and the settings.
func patchConfig(ctx context.Context, client *syncthing.Client, args Args) error {
	id, of := strings.CutPrefix(args.ID, "folders/")
	if path, moved := args.Values["path"].(string); of && moved {
		if plain, err := url.PathUnescape(id); err == nil {
			id = plain
		}
		var folders []syncthing.Folder
		if err := client.Get(ctx, "config/folders", nil, &folders); err != nil {
			return err
		}
		for _, folder := range folders {
			if folder.ID != id && place(folder.Path) == place(path) {
				return errors.New("\"" + folderName(folder) + "\" already syncs this directory")
			}
		}
	}
	return client.PatchConfig(ctx, args.ID, args.Values)
}

// place makes two ways to a location comparable, also through symbolic links. The
// end of it may not exist yet.
func place(path string) string {
	if rest, home := strings.CutPrefix(path, "~"); home {
		root, _ := os.UserHomeDir()
		path = root + rest
	}
	path = filepath.Clean(path)
	for above, end := path, ""; ; above, end = filepath.Dir(above), filepath.Join(filepath.Base(above), end) {
		if real, err := filepath.EvalSymlinks(above); err == nil {
			return filepath.Join(real, end)
		}
		if above == filepath.Dir(above) {
			return path
		}
	}
}

// editFolder adds and removes single devices, so that changes made elsewhere
// in the meantime and the settings of other members survive.
func editFolder(ctx context.Context, client *syncthing.Client, state State, args Args) error {
	folder, err := client.Read(ctx, syncthing.Folders, args.ID)
	if err != nil {
		return err
	}
	current, _ := folder["devices"].([]any)
	folder["devices"] = members(current, args.Share, args.Unshare, args.Passwords)
	if err := needsPassword(state, args, folder); err != nil {
		return err
	}
	changes := map[string]any{"devices": folder["devices"]}
	if args.Name != "" {
		changes["label"] = args.Name
	}
	return client.Patch(ctx, syncthing.Folders, args.ID, changes)
}

// needsPassword refuses to share where only encrypted data may go, or arrives.
// Syncthing would take it, and then drop the connection to that device again and
// again, or quietly not share the folder.
func needsPassword(state State, args Args, folder map[string]any) error {
	encrypted := folder["type"] == "receiveencrypted"
	devices, _ := folder["devices"].([]any)
	for _, entry := range devices {
		member, _ := entry.(map[string]any)
		id, _ := member["deviceID"].(string)
		password := args.Passwords[id] != ""
		if !password && member["encryptionPassword"] != "" || !slices.Contains(args.Share, id) {
			continue // it has one, or nobody asked for it now
		}
		offer, offered := state.offers[share{args.ID, id}]
		for _, device := range state.Devices {
			switch {
			case device.ID != id:
			case offer.RemoteEncrypted && !encrypted && !password:
				return errors.New(device.Name + " may only have this folder encrypted. Choose Encrypt beside it and enter a password")
			case offer.ReceiveEncrypted && !encrypted:
				return errors.New(device.Name + " sends this folder encrypted, but yours is not")
			case offered && encrypted && !offer.ReceiveEncrypted && !offer.RemoteEncrypted:
				return errors.New(device.Name + " sends this folder as it is, but yours is encrypted")
			case offered && password && !offer.RemoteEncrypted:
				return errors.New(device.Name + " sends this folder as it is. Share it without a password")
			case device.Untrusted && !encrypted && !password:
				return errors.New(device.Name + " is marked as untrusted. Choose Encrypt beside it and enter a password")
			}
		}
	}
	return nil
}

// members keeps the entries of all devices that stay.
func members(current []any, share, unshare []string, passwords map[string]string) []any {
	result := []any{}
	for _, entry := range current {
		member, _ := entry.(map[string]any)
		id, _ := member["deviceID"].(string)
		if password := passwords[id]; password != "" {
			member["encryptionPassword"] = password
		}
		if !slices.Contains(unshare, id) {
			result = append(result, entry)
		}
		share = slices.DeleteFunc(slices.Clone(share), func(one string) bool { return one == id })
	}
	for _, id := range share {
		// All fields, or Syncthing takes them from a removed device in this place,
		// even its encryption password.
		result = append(result, map[string]any{"deviceID": id, "encryptionPassword": passwords[id], "introducedBy": ""})
	}
	return result
}

func rescan(ctx context.Context, client *syncthing.Client, id string) error {
	done := make(chan error, 1)
	go func() {
		// The scan outlives this action, so it does not use its deadline.
		scan, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Hour)
		defer cancel()
		done <- client.Scan(scan, id)
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(scanStart):
		return nil
	}
}

func addDevice(ctx context.Context, client *syncthing.Client, state State, args Args) error {
	id, err := client.NormalizeDeviceID(ctx, strings.TrimSpace(args.ID))
	if err != nil {
		return err
	}
	if id == "" {
		return errors.New("This is not a valid device ID")
	}
	if id == state.Self.ID {
		return errors.New("This is the ID of this device")
	}
	device, err := client.Template(ctx, syncthing.Devices)
	if err != nil {
		return err
	}
	var devices []syncthing.Device
	if err := client.Get(ctx, "config/devices", nil, &devices); err != nil {
		return err
	}
	if slices.ContainsFunc(devices, func(device syncthing.Device) bool { return device.DeviceID == id }) {
		return errors.New("This device is already in your list")
	}
	device["deviceID"], device["name"] = id, args.Name // without one, it gets its own name when it connects
	return client.Add(ctx, syncthing.Devices, device)
}

// openPage opens a page of our website or where mistakes are reported, and
// nothing else.
func openPage(name string) error {
	if name == "issues" {
		return openBrowser("https://github.com/syncshell/syncshell-gui/issues")
	}
	if !slices.Contains([]string{"", "docs/", "docs/desktop/", "docs/tui/", "docs/web/", "docs/plugin/"}, name) {
		return errors.New("There is no such page")
	}
	return openBrowser("https://syncshell.io/" + name)
}

var optionName = regexp.MustCompile(`^[a-z]+\.[a-z]+$`)

// openDocs opens the documentation of Syncthing: its start, the page of all
// options, or there the place of one option.
func openDocs(name string) error {
	address := "https://docs.syncthing.net/"
	switch {
	case name == "options":
		address += "users/config.html"
	case optionName.MatchString(name):
		address += "users/config.html#config-option-" + name
	case name != "":
		return errors.New("There is no such page")
	}
	return openBrowser(address)
}

func openBrowser(address string) error {
	command := exec.Command("xdg-open", address)
	switch runtime.GOOS {
	case "darwin":
		command = exec.Command("open", address)
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	}
	if err := command.Start(); err != nil {
		return errors.New("Could not open a browser")
	}
	go func() { _ = command.Wait() }()
	return nil
}
