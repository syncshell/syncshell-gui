// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package syncthing

import (
	"encoding/json"
	"time"
)

// Config is the part of the daemon configuration the desktop app shows.
type Config struct {
	Folders  []Folder `json:"folders"`
	Devices  []Device `json:"devices"`
	Defaults struct {
		Folder struct {
			Path string `json:"path"`
		} `json:"folder"`
	} `json:"defaults"`
}

// Folder is a configured Syncthing folder.
type Folder struct {
	ID      string         `json:"id"`
	Label   string         `json:"label"`
	Path    string         `json:"path"`
	Type    string         `json:"type"`
	Paused  bool           `json:"paused"`
	Devices []FolderDevice `json:"devices"`
}

// FolderDevice is one folder-sharing relationship.
type FolderDevice struct {
	DeviceID           string `json:"deviceID"`
	EncryptionPassword string `json:"encryptionPassword"`
}

// Device is a configured peer.
type Device struct {
	DeviceID  string `json:"deviceID"`
	Name      string `json:"name"`
	Paused    bool   `json:"paused"`
	Untrusted bool   `json:"untrusted"`
}

// SystemStatus contains the daemon identity.
type SystemStatus struct {
	MyID          string `json:"myID"`
	Tilde         string `json:"tilde"`
	PathSeparator string `json:"pathSeparator"`
	Uptime        int64  `json:"uptime"` // in seconds, of Syncthing and not of the computer
}

// FolderStatus is the current indexed folder summary.
type FolderStatus struct {
	State                 string `json:"state"`
	Error                 string `json:"error"`
	Errors                int    `json:"errors"`
	PullErrors            int    `json:"pullErrors"`
	NeedTotalItems        int    `json:"needTotalItems"`
	NeedBytes             int64  `json:"needBytes"`
	GlobalFiles           int    `json:"globalFiles"`
	GlobalBytes           int64  `json:"globalBytes"`
	LocalFiles            int    `json:"localFiles"`
	LocalBytes            int64  `json:"localBytes"`
	ReceiveOnlyTotalItems int    `json:"receiveOnlyTotalItems"`
	WatchError            string `json:"watchError"`
	Sequence              int64  `json:"sequence"` // grows with every change here
}

// Connections is the daemon's current peer connection state.
type Connections struct {
	Connections map[string]Connection `json:"connections"`
	Total       Connection            `json:"total"` // only the counters
}

// Connection describes one peer connection.
type Connection struct {
	Connected     bool      `json:"connected"`
	Address       string    `json:"address"`
	ClientVersion string    `json:"clientVersion"`
	At            time.Time `json:"at"`
	InBytesTotal  int64     `json:"inBytesTotal"`
	OutBytesTotal int64     `json:"outBytesTotal"`
}

// FolderStats contains timestamps for one folder.
type FolderStats struct {
	LastScan time.Time `json:"lastScan"`
}

// DeviceStats contains last-seen state for one device.
type DeviceStats struct {
	LastSeen time.Time `json:"lastSeen"`
}

// PendingDevice is an unaccepted device offer.
type PendingDevice struct {
	Name    string    `json:"name"`
	Address string    `json:"address"`
	Time    time.Time `json:"time"`
}

// PendingFolder contains offers grouped by remote device.
type PendingFolder struct {
	OfferedBy map[string]FolderOffer `json:"offeredBy"`
}

// FolderOffer is one unaccepted folder offer.
type FolderOffer struct {
	Label            string    `json:"label"`
	Time             time.Time `json:"time"`
	ReceiveEncrypted bool      `json:"receiveEncrypted"` // the device keeps the password
	RemoteEncrypted  bool      `json:"remoteEncrypted"`  // it may only have it encrypted
}

// Completion describes one peer's remaining work for a folder. RemoteState is
// valid or paused, notSharing until the peer accepts the folder, or unknown
// until it has said anything about it.
type Completion struct {
	RemoteState string `json:"remoteState"`
	GlobalBytes int64  `json:"globalBytes"`
	NeedBytes   int64  `json:"needBytes"`
	NeedItems   int    `json:"needItems"`
	NeedDeletes int    `json:"needDeletes"`
}

// FileError is one path that failed to sync.
type FileError struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Event is one event stream record. ID counts within one subscription,
// GlobalID across all of them.
type Event struct {
	ID       int64           `json:"id"`
	GlobalID int64           `json:"globalID"`
	Time     time.Time       `json:"time"`
	Type     string          `json:"type"`
	Data     json.RawMessage `json:"data"`
}

// Line is one line of the log.
type Line struct {
	When    time.Time `json:"when"`
	Level   any       `json:"level"` // a word, but a number before Syncthing 2
	Message string    `json:"message"`
}

// File is one version of a file in the index: the local or the global one.
type File struct {
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	Size       int64     `json:"size"`
	Modified   time.Time `json:"modified"`
	ModifiedBy string    `json:"modifiedBy"` // the start of a device ID
	Deleted    bool      `json:"deleted"`
	Ignored    bool      `json:"ignored"`
	Invalid    bool      `json:"invalid"`
	Version    []string  `json:"version"`
}

// Need lists files whose global version is not the local one.
type Need struct {
	Progress []File `json:"progress"`
	Queued   []File `json:"queued"`
	Rest     []File `json:"rest"`
}
