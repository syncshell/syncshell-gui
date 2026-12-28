// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package syncthing

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Kind is a part of the configuration with entries of its own.
type Kind string

const (
	Folders Kind = "folder"
	Devices Kind = "device"
)

// Base is every read that costs one request regardless of folder count.
type Base struct {
	Config         Config
	System         SystemStatus
	Connections    Connections
	FolderStats    map[string]FolderStats
	DeviceStats    map[string]DeviceStats
	PendingDevices map[string]PendingDevice
	PendingFolders map[string]PendingFolder
	Errors         struct {
		Errors []Line `json:"errors"`
	}
	Restart struct {
		Required bool `json:"requiresRestart"`
	}
}

type read struct {
	path        string
	destination any
}

// ReadNames reads all folders and devices, but nothing about their state.
func (c *Client) ReadNames(ctx context.Context) (Base, error) {
	var base Base
	err := c.read(ctx, []read{{"config", &base.Config}, {"system/status", &base.System}})
	return base, err
}

// ReadRest adds the connections, statistics and pending requests to the names.
func (c *Client) ReadRest(ctx context.Context, base *Base) error {
	return c.read(ctx, []read{
		{"system/connections", &base.Connections},
		{"stats/folder", &base.FolderStats},
		{"stats/device", &base.DeviceStats},
		{"cluster/pending/devices", &base.PendingDevices},
		{"cluster/pending/folders", &base.PendingFolders},
		{"system/error", &base.Errors},
		{"config/restart-required", &base.Restart},
	})
}

func (c *Client) read(ctx context.Context, all []read) error {
	for _, one := range all {
		if err := c.get(ctx, one.path, nil, one.destination); err != nil {
			return err
		}
	}
	return nil
}

// Connections reads the peer connections and traffic counters.
func (c *Client) Connections(ctx context.Context) (Connections, error) {
	var result Connections
	err := c.get(ctx, "system/connections", nil, &result)
	return result, err
}

// FolderStatus reads one folder's index summary.
func (c *Client) FolderStatus(ctx context.Context, folderID string) (FolderStatus, error) {
	var result FolderStatus
	err := c.get(ctx, "db/status", url.Values{"folder": {folderID}}, &result)
	return result, err
}

// Completion reads what one device still needs from one folder.
func (c *Client) Completion(ctx context.Context, deviceID, folderID string) (Completion, error) {
	var result Completion
	err := c.get(ctx, "db/completion",
		url.Values{"device": {deviceID}, "folder": {folderID}}, &result)
	return result, err
}

// FolderErrors reads the first failed paths of one folder.
func (c *Client) FolderErrors(ctx context.Context, folderID string, limit int) ([]FileError, error) {
	var result struct {
		Errors []FileError `json:"errors"`
	}
	err := c.get(ctx, "folder/errors", url.Values{
		"folder": {folderID}, "page": {"1"}, "perpage": {strconv.Itoa(limit)},
	}, &result)
	return result.Errors, err
}

// RecentChanges reads the newest file changes, oldest first.
func (c *Client) RecentChanges(ctx context.Context, limit int) ([]Event, error) {
	var events []Event
	err := c.get(ctx, "events/disk", url.Values{
		"since": {"0"}, "limit": {strconv.Itoa(limit)}, "timeout": {"0"},
	}, &events)
	return events, err
}

// EventCursor returns the newest event ID of the subscription for types.
// Syncthing numbers every event filter separately, so the cursor must come
// from the same filter that is polled later.
func (c *Client) EventCursor(ctx context.Context, types []string) (int64, error) {
	events, err := c.Events(ctx, 0, 1, 0, types)
	if err != nil || len(events) == 0 {
		return 0, err
	}
	return events[len(events)-1].ID, nil
}

// Events performs one long poll.
func (c *Client) Events(
	ctx context.Context, since int64, limit, timeoutSeconds int, types []string,
) ([]Event, error) {
	var events []Event
	err := c.get(ctx, "events", url.Values{
		"since":   {strconv.FormatInt(since, 10)},
		"limit":   {strconv.Itoa(limit)},
		"timeout": {strconv.Itoa(timeoutSeconds)},
		"events":  {strings.Join(types, ",")},
	}, &events)
	return events, err
}

// Scan asks for a scan of a folder, or of all without an ID, and returns when
// the scan ends.
func (c *Client) Scan(ctx context.Context, folderID string) error {
	query := url.Values{}
	if folderID != "" {
		query.Set("folder", folderID)
	}
	return c.request(ctx, http.MethodPost, "db/scan", query, nil, nil)
}

// IgnoreDevice stops a device from asking. Syncthing has no smaller request for
// this than the whole configuration.
func (c *Client) IgnoreDevice(ctx context.Context, device any) error {
	var config map[string]json.RawMessage
	if err := c.get(ctx, "config", nil, &config); err != nil {
		return err
	}
	if fillsVersioning(config) {
		return errors.New("Ignoring it would also change the file versioning of your folders, " +
			"and old versions could be deleted. Dismiss it instead")
	}
	var ignored []any
	if err := json.Unmarshal(config["remoteIgnoredDevices"], &ignored); err != nil {
		return err
	}
	list, err := json.Marshal(append(ignored, device))
	if err != nil {
		return err
	}
	config["remoteIgnoredDevices"] = list
	return c.request(ctx, http.MethodPut, "config", nil, config, nil)
}

// fillsVersioning tells whether a PUT of this configuration would change a
// folder: Syncthing then takes the parameters of the versioning that a folder
// lacks from the defaults, and a number of days there deletes old versions.
func fillsVersioning(config map[string]json.RawMessage) bool {
	type folder struct {
		Versioning struct {
			Type   string            `json:"type"`
			Params map[string]string `json:"params"`
		} `json:"versioning"`
	}
	var defaults struct {
		Folder folder `json:"folder"`
	}
	var folders []folder
	if json.Unmarshal(config["defaults"], &defaults) != nil || json.Unmarshal(config["folders"], &folders) != nil {
		return true
	}
	for name := range defaults.Folder.Versioning.Params {
		for _, one := range folders {
			if _, has := one.Versioning.Params[name]; !has && one.Versioning.Type != "" {
				return true
			}
		}
	}
	return false
}

// Template reads the user's defaults for a new folder or device.
func (c *Client) Template(ctx context.Context, kind Kind) (map[string]any, error) {
	var document map[string]any
	err := c.get(ctx, "config/defaults/"+string(kind), nil, &document)
	return document, err
}

// Read reads one complete folder or device.
func (c *Client) Read(ctx context.Context, kind Kind, id string) (map[string]any, error) {
	var document map[string]any
	err := c.get(ctx, entry(kind, id), nil, &document)
	return document, err
}

// Add adds a complete folder or device. Syncthing overwrites an existing one
// with the same ID, so callers check for that first.
func (c *Client) Add(ctx context.Context, kind Kind, document map[string]any) error {
	return c.request(ctx, http.MethodPost, "config/"+string(kind)+"s", nil, document, nil)
}

// Patch writes only the given fields, so other edits survive.
func (c *Client) Patch(
	ctx context.Context, kind Kind, id string, fields map[string]any,
) error {
	return c.request(ctx, http.MethodPatch, entry(kind, id), nil, fields, nil)
}

// Delete removes a folder or device from the configuration. Files on
// disk are not touched.
func (c *Client) Delete(ctx context.Context, kind Kind, id string) error {
	return c.request(ctx, http.MethodDelete, entry(kind, id), nil, nil, nil)
}

// DismissPending drops a device offer, or a folder offer if folderID is set.
func (c *Client) DismissPending(ctx context.Context, deviceID, folderID string) error {
	path, query := "cluster/pending/devices", url.Values{"device": {deviceID}}
	if folderID != "" {
		path = "cluster/pending/folders"
		query.Set("folder", folderID)
	}
	return c.request(ctx, http.MethodDelete, path, query, nil, nil)
}

// NormalizeDeviceID returns the canonical form, or "" for an invalid ID.
func (c *Client) NormalizeDeviceID(ctx context.Context, deviceID string) (string, error) {
	var result struct {
		ID string `json:"id"`
	}
	err := c.get(ctx, "svc/deviceid", url.Values{"id": {deviceID}}, &result)
	return result.ID, err
}

func entry(kind Kind, id string) string {
	return "config/" + string(kind) + "s/" + url.PathEscape(id)
}

// Get reads any other path as it is.
func (c *Client) Get(ctx context.Context, path string, query url.Values, result any) error {
	return c.get(ctx, path, query, result)
}

// Post asks for something that has no body.
func (c *Client) Post(ctx context.Context, path string, query url.Values) error {
	return c.request(ctx, http.MethodPost, path, query, nil, nil)
}

// PatchConfig changes only the given fields of one part of the configuration.
func (c *Client) PatchConfig(ctx context.Context, part string, fields map[string]any) error {
	return c.request(ctx, http.MethodPatch, "config/"+part, nil, fields, nil)
}

// GetPage reads something that is not below /rest/.
func (c *Client) GetPage(ctx context.Context, path string, result any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/"+path, nil)
	if err != nil {
		return err
	}
	request.Header.Set("X-API-Key", c.key)
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("Syncthing did not answer")
	}
	return json.NewDecoder(response.Body).Decode(result)
}

// QR returns a picture of a text.
func (c *Client) QR(ctx context.Context, text string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/qr/?text="+url.QueryEscape(text), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("X-API-Key", c.key)
	response, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return io.ReadAll(response.Body)
}
