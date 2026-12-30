// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"github.com/syncshell/syncshell-gui/core/syncthing"
	"github.com/syncshell/syncshell-gui/core/theme"
)

// Role is the meaning behind a color, see docs/status-colors.md in the plugin.
type Role string

const (
	Success Role = "success"
	Warning Role = "warning"
	Error   Role = "error"
	Muted   Role = "muted"
	Info    Role = "info"
)

// Status is a state in words plus its color role.
type Status struct {
	Text string `json:"text"`
	Role Role   `json:"role"`
}

// State is everything a front end draws. All texts are final, so that every
// front end shows the same words. Lists are never null.
type State struct {
	Revision   uint64     `json:"revision"`
	Loading    bool       `json:"loading"` // lists other than folders and devices may still be empty
	Names      int        `json:"names"`   // how often the names of files were read, for who asked before
	Connection Connection `json:"connection"`
	FirstStart FirstStart `json:"firstStart"`
	Self       Self       `json:"self"`
	Requests   []Request  `json:"requests"`
	offers     map[share]syncthing.FolderOffer
	Notices    []Notice   `json:"notices"`
	Folders    []Folder   `json:"folders"`
	Devices    []Device   `json:"devices"`
	Now        Status     `json:"now"` // what is going on, in one line
	Transfers  []Transfer `json:"transfers"`
	Changes    []Change   `json:"changes"`
	// FolderRoot is where new folders go unless the user says otherwise. It
	// ends with a separator, so that a front end only appends the name.
	FolderRoot string `json:"folderRoot"`
	// Theme is the desktop's. Without one, a front end has its own colors.
	Theme *theme.Theme `json:"theme"`
	// What "Open TUI" and "Open Web UI" open. Empty: the button is off.
	TUI   string `json:"tui"`
	WebUI string `json:"webUI"`

	// For the page, which translates. Without a language, it takes the first of
	// the system that it knows.
	Language        string   `json:"language"`
	SystemLanguages []string `json:"systemLanguages,omitempty"`
	Appearance      string   `json:"appearance"` // "light", "dark", or "": as in the system
	// Version of the program that shows all this.
	Version string `json:"version"`
}

func emptyState() State {
	return State{
		Connection: Connection{Status: Status{"Connecting", Muted}}, Requests: []Request{}, Notices: []Notice{}, SystemLanguages: systemLanguages(),
		Folders: []Folder{}, Devices: []Device{}, Transfers: []Transfer{}, Changes: []Change{},
	}
}

// Connection is the link to Syncthing. While Online is false, the rest is the
// last known state, and front ends draw its colors as muted.
type Connection struct {
	Online bool   `json:"online"`
	Status Status `json:"status"`
	Help   string `json:"help"` // what the status means
	Error  string `json:"error"`
	WebURL string `json:"webURL"`
	Down   string `json:"down"`
	Up     string `json:"up"`
	// Where data goes. Every transfer has a little traffic the other way, which
	// does not count.
	Receiving bool `json:"receiving"`
	Sending   bool `json:"sending"`
}

// FirstStart replaces everything else while Syncthing has never run here. An
// empty Text means that it has.
type FirstStart struct {
	Text      string `json:"text"`
	Detail    string `json:"detail"`    // what this is about, or why the start failed
	Installed bool   `json:"installed"` // whether there is a button to start it
	Starting  bool   `json:"starting"`  // the button waits
}

// Self is the device Syncthing runs on.
type Self struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Size   string `json:"size"`   // of all folders here, "" until each one is known
	Help   string `json:"help"`   // what that number is
	Uptime string `json:"uptime"` // of Syncthing
}

// Notice is something Syncthing itself wants to say.
type Notice struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"` // error or restart
	Title  string `json:"title"`
	Detail string `json:"detail"`
	When   string `json:"when"`
}

// Request is a device that wants to connect, or a folder a device offers.
type Request struct {
	Key        string `json:"key"`
	Kind       string `json:"kind"` // device or folder
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	DeviceID   string `json:"deviceID"`
	DeviceName string `json:"deviceName"`
	FolderID   string `json:"folderID"`
	Label      string `json:"label"`
	// Known means the offered folder exists here. Accepting it is an edit
	// that shares it with the device.
	Known     bool   `json:"known"`
	Encrypted bool   `json:"encrypted"` // the folder is stored encrypted here
	Password  bool   `json:"password"`  // the device wants it encrypted, so it needs one
	address   string // of a device
}

// Folder is one row and its details.
type Folder struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Path   string `json:"path"`
	Short  string `json:"short"` // the end of the path, for lists
	Type   string `json:"type"`
	Status Status `json:"status"`
	Help   string `json:"help"`  // what the status means
	Local  string `json:"local"` // "yes", or "old" if something differs
	Sync   Role   `json:"sync"`  // whether its files are in sync, whatever goes on
	// Settle is what solves it if this device and the others stay different on
	// purpose: "override" the others, "revert" this one, delete what is
	// "unexpected" among encrypted data, or "".
	Settle   string      `json:"settle"`
	Percent  int         `json:"percent"`
	Paused   bool        `json:"paused"`
	Size     string      `json:"size"`  // files and bytes in words
	Files    string      `json:"files"` // the same as two columns
	Bytes    string      `json:"bytes"`
	Need     string      `json:"need"`
	Sequence int64       `json:"sequence"` // another one: a file has changed, or its name
	Error    string      `json:"error"`
	Failed   int         `json:"failed"` // files; Errors has the first ones
	Errors   []PathError `json:"errors"`
	LastScan string      `json:"lastScan"`
	Shares   []Share     `json:"shares"`
}

// PathError is one file that could not be synced.
type PathError struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Share is one device a folder is shared with, or one folder of a device.
type Share struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  Status `json:"status"`
	Percent int    `json:"percent"`
	// Encrypted means that the device gets this folder with a password only.
	Encrypted bool `json:"encrypted"`
}

// Device is one row and its details.
type Device struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Status    Status  `json:"status"`
	Percent   int     `json:"percent"`
	Paused    bool    `json:"paused"`
	Need      string  `json:"need"`
	LastSeen  string  `json:"lastSeen"`
	Address   string  `json:"address"`
	Version   string  `json:"version"`
	Down      string  `json:"down"`
	Up        string  `json:"up"`
	Shares    []Share `json:"shares"`
	Untrusted bool    `json:"untrusted"` // it may only get encrypted data
}

// Transfer is one file being downloaded.
type Transfer struct {
	Folder   string `json:"folder"`
	FolderID string `json:"folderID"`
	Path     string `json:"path"`
	Text     string `json:"text"`
	Percent  int    `json:"percent"`
	Parts    []Part `json:"parts"`
}

// Part is how much of a file comes from one source, or is on its way.
type Part struct {
	Kind    string  `json:"kind"`
	Label   string  `json:"label"`
	Percent float64 `json:"percent"`
}

// Change is one finished file change.
type Change struct {
	Key      string `json:"key"`
	Folder   string `json:"folder"`
	FolderID string `json:"folderID"`
	Path     string `json:"path"`
	Gone     bool   `json:"gone"` // nothing is there to open
	Action   Status `json:"action"`
	By       string `json:"by"`
	When     string `json:"when"`
}
