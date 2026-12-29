// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type object = map[string]any

// fakeSyncthing keeps what is written, answers from that, and can be late,
// refuse, lose an answer, freeze, stop and forget events, as the real one can.
// It is in memory, so that it works with the simulated time of synctest.
type fakeSyncthing struct {
	mu       sync.Mutex
	config   object // folders and devices as in Syncthing's own
	status   map[string]object
	remote   map[string]object // completion by "device folder"
	devices  object            // pending
	folders  object            // pending
	errors   []object
	events   []object
	number   int
	news     chan struct{} // closed with every event
	thawed   chan struct{} // nil unless frozen
	down     bool
	starts   int
	troubles []string // for the next requests: "refuse", "lose" or "late"
	failed   bool     // some request will be refused or lose its answer
	writes   []write
	problems []string
	seen     map[any]string // what an action read before it writes: members, or the whole configuration
}

// write is a change that Syncthing was asked for.
type write struct {
	by    any // the action
	what  string
	body  object
	done  bool // Syncthing did it
	known bool // and said so
}

type actionKey struct{}

const (
	here  = "HEREAAA-1"
	attic = "ATTICAA-2"
	phone = "PHONEAA-3"
)

func newFake() *fakeSyncthing {
	member := func(ids ...string) (list []any) {
		for _, id := range ids {
			list = append(list, object{"deviceID": id, "encryptionPassword": ""})
		}
		return list
	}
	f := &fakeSyncthing{
		config: object{
			"folders": []any{
				object{"id": "docs", "label": "Docs", "path": "/data/docs", "type": "sendreceive", "paused": false, "devices": member(here, attic)},
				object{"id": "music", "label": "Music", "path": "/data/music", "type": "sendonly", "paused": false, "devices": member(here, attic, phone)},
			},
			"devices": []any{
				object{"deviceID": here, "name": "here", "paused": false}, object{"deviceID": attic, "name": "attic", "paused": false},
				object{"deviceID": phone, "name": "phone", "paused": false},
			},
			"defaults": object{"folder": object{"id": "", "label": "", "path": "~", "type": "sendreceive", "paused": false, "devices": member(here)},
				"device": object{"deviceID": "", "name": "", "paused": false}},
			"options": object{"maxSendKbps": 0.0}, "remoteIgnoredDevices": []any{},
		},
		status: map[string]object{}, remote: map[string]object{}, news: make(chan struct{}), seen: map[any]string{},
		devices: object{"NEWDEVA-4": object{"name": "new", "address": "192.0.2.7:22000", "time": "2026-12-01T12:00:00Z"}},
		folders: object{"photos": object{"offeredBy": object{attic: object{"label": "Photos", "time": "2026-12-01T12:00:00Z"}}}},
	}
	return f
}

// list is the folders or devices of the configuration.
func (f *fakeSyncthing) list(kind string) []any { return f.config[kind].([]any) }

func idOf(kind string) string { return map[string]string{"folders": "id", "devices": "deviceID"}[kind] }

func (f *fakeSyncthing) find(kind, id string) object {
	for _, one := range f.list(kind) {
		if one.(object)[idOf(kind)] == id {
			return one.(object)
		}
	}
	return nil
}

// event tells everybody who listens. Syncthing keeps only the last ones.
func (f *fakeSyncthing) event(kind string, data any) {
	f.number++
	f.events = append(f.events, object{"id": f.number, "globalID": f.number, "type": kind, "data": data,
		"time": time.Now().Format(time.RFC3339Nano)})
	f.events = f.events[max(0, len(f.events)-6):]
	close(f.news)
	f.news = make(chan struct{})
}

// RoundTrip answers one request.
func (f *fakeSyncthing) RoundTrip(r *http.Request) (*http.Response, error) {
	ctx := r.Context()
	var body object
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	what := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/rest/")
	one := write{by: ctx.Value(actionKey{}), what: strings.TrimSuffix(what+"?"+r.URL.RawQuery, "?"), body: body}

	f.mu.Lock()
	start, trouble := f.starts, ""
	refused := &net.OpError{Op: "dial", Err: errors.New("connection refused")}
	if f.down {
		f.mu.Unlock()
		return nil, refused
	}
	if len(f.troubles) > 0 && !strings.HasPrefix(what, "GET events") {
		trouble, f.troubles = f.troubles[0], f.troubles[1:]
	}
	f.mu.Unlock()
	delay := time.Millisecond
	if trouble == "late" {
		delay = 3 * time.Second
	}
	if err := sleep(ctx, delay); err != nil {
		return nil, err
	}
	f.mu.Lock()
	for f.thawed != nil {
		thawed := f.thawed
		f.mu.Unlock()
		select {
		case <-thawed:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		f.mu.Lock()
	}
	defer f.mu.Unlock()
	if f.starts != start { // a restart ends every connection
		return nil, io.ErrUnexpectedEOF
	}
	if f.down {
		return nil, refused
	}
	if what == "GET events" {
		return f.poll(r)
	}
	status, answer := http.StatusInternalServerError, any("no")
	if trouble != "refuse" {
		f.guard(one)
		status, answer = f.answer(what, r.URL.Query(), body)
	}
	if r.Method != http.MethodGet {
		one.done, one.known = status == http.StatusOK, trouble != "lose"
		f.writes = append(f.writes, one)
	}
	if trouble == "lose" {
		return nil, io.ErrUnexpectedEOF
	}
	return reply(status, answer), nil
}

// guard looks whether a change undoes what others did. What they do between the
// read and the write of one action gets lost; that is a known exception.
func (f *fakeSyncthing) guard(one write) {
	d, ok := one.by.(*doing)
	if !ok {
		return
	}
	method, path, _ := strings.Cut(one.what, " ")
	text := func(value any) string { text, _ := json.Marshal(value); return string(text) }
	switch id, folder := strings.CutPrefix(path, "config/folders/"); {
	case method == "GET" && (folder || path == "config"):
		f.seen[d] = text(f.config)
	case method == "PATCH" && folder && one.body["devices"] != nil && f.seen[d] == text(f.config):
		for _, member := range f.find("folders", id)["devices"].([]any) {
			kept := slices.ContainsFunc(one.body["devices"].([]any), func(other any) bool { return text(other) == text(member) })
			if !kept && !slices.Contains(d.args.Unshare, member.(object)["deviceID"].(string)) {
				f.problems = append(f.problems, "a member got lost or changed: "+one.String())
			}
		}
	case method == "PUT" && f.seen[d] == text(f.config):
		for _, kind := range []string{"folders", "devices", "options", "defaults"} {
			if text(one.body[kind]) != text(f.config[kind]) {
				f.problems = append(f.problems, "ignoring changed the "+kind+": "+one.String())
			}
		}
	case method == "POST" && path == "config/folders":
		seen, looked := f.seen[d]
		if id := one.body["id"].(string); f.find("folders", id) != nil && slices.Contains(d.knew, id) && (!looked || seen == text(f.config)) {
			f.problems = append(f.problems, "a folder that was there got replaced: "+one.String())
		}
	}
}

func sleep(ctx context.Context, wait time.Duration) error {
	select {
	case <-time.After(wait):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func reply(status int, answer any) *http.Response {
	text, _ := json.Marshal(answer)
	if words, ok := answer.(string); ok {
		text = []byte(words)
	}
	return &http.Response{StatusCode: status, Status: strconv.Itoa(status), Body: io.NopCloser(bytes.NewReader(text)), Header: http.Header{}}
}

// poll answers with the events after "since", or waits for one. f.mu is held.
func (f *fakeSyncthing) poll(r *http.Request) (*http.Response, error) {
	query := r.URL.Query()
	since, _ := strconv.Atoi(query.Get("since"))
	limit, _ := strconv.Atoi(query.Get("limit"))
	seconds, _ := strconv.Atoi(query.Get("timeout"))
	late := time.After(time.Duration(seconds) * time.Second)
	for start := f.starts; ; {
		if f.starts != start {
			return nil, io.ErrUnexpectedEOF
		}
		found := []object{}
		for _, one := range f.events {
			if one["id"].(int) > since {
				found = append(found, one)
			}
		}
		if len(found) > 0 || seconds == 0 {
			return reply(http.StatusOK, found[max(0, len(found)-limit):]), nil
		}
		news, over := f.news, false
		f.mu.Unlock()
		select {
		case <-news:
		case <-late:
			over = true
		case <-r.Context().Done():
			f.mu.Lock()
			return nil, r.Context().Err()
		}
		f.mu.Lock()
		if over {
			return reply(http.StatusOK, found), nil
		}
	}
}

func (f *fakeSyncthing) answer(what string, query map[string][]string, body object) (int, any) {
	first := func(name string) string { return append(query[name], "")[0] }
	method, path, _ := strings.Cut(what, " ")
	parts := strings.Split(path, "/")
	if parts[0] == "config" && len(parts) == 3 && (parts[1] == "folders" || parts[1] == "devices") {
		one := f.find(parts[1], parts[2])
		switch {
		case one == nil:
			return http.StatusNotFound, "No " + parts[1] + " with given ID"
		case method == "GET":
			return http.StatusOK, one
		case method == "PATCH":
			f.change(parts[1], parts[2], body)
		case method == "DELETE":
			f.remove(parts[1], parts[2])
		}
		return http.StatusOK, object{}
	}
	switch what {
	case "GET config":
		return http.StatusOK, f.config
	case "GET config/folders", "GET config/devices":
		return http.StatusOK, f.config[parts[1]]
	case "PUT config":
		f.config = body
		f.event("ConfigSaved", object{})
		return http.StatusOK, object{}
	case "PATCH config/options":
		maps.Copy(f.config["options"].(object), body)
		f.event("ConfigSaved", object{})
		return http.StatusOK, object{}
	case "POST config/folders", "POST config/devices":
		f.add(parts[1], body)
		return http.StatusOK, object{}
	case "GET config/defaults/folder", "GET config/defaults/device":
		return http.StatusOK, f.config["defaults"].(object)[parts[2]]
	case "GET config/restart-required":
		return http.StatusOK, object{"requiresRestart": false}
	case "GET system/status":
		return http.StatusOK, object{"myID": here, "tilde": "/home/me", "pathSeparator": "/"}
	case "GET system/connections":
		all := object{}
		for _, one := range f.list("devices") {
			device := one.(object)
			if device["deviceID"] != here {
				all[device["deviceID"].(string)] = object{"connected": f.connected(device["deviceID"].(string))}
			}
		}
		return http.StatusOK, object{"connections": all, "total": object{"at": time.Now()}}
	case "GET stats/folder":
		all := object{}
		for _, one := range f.list("folders") {
			all[one.(object)["id"].(string)] = object{"lastScan": "2026-12-01T12:00:00Z"}
		}
		return http.StatusOK, all
	case "GET stats/device", "POST db/scan", "POST db/override", "POST db/revert":
		return http.StatusOK, object{}
	case "GET cluster/pending/devices":
		return http.StatusOK, f.devices
	case "GET cluster/pending/folders":
		return http.StatusOK, f.folders
	case "DELETE cluster/pending/devices":
		delete(f.devices, first("device"))
		f.event("PendingDevicesChanged", object{})
		return http.StatusOK, object{}
	case "DELETE cluster/pending/folders":
		f.withdraw(first("folder"), first("device"))
		f.event("PendingFoldersChanged", object{})
		return http.StatusOK, object{}
	case "GET system/error":
		return http.StatusOK, object{"errors": f.errors}
	case "POST system/error/clear":
		f.errors = nil // and no event
		return http.StatusOK, object{}
	case "GET events/disk":
		return http.StatusOK, []object{}
	case "GET db/status":
		if f.find("folders", first("folder")) == nil {
			return http.StatusNotFound, "no such folder"
		}
		return http.StatusOK, f.summary(first("folder"))
	case "GET db/completion":
		return http.StatusOK, f.completion(first("device"), first("folder"))
	case "GET folder/errors":
		return http.StatusOK, object{"errors": []object{{"path": "x", "error": "denied"}}}
	case "GET svc/deviceid":
		if id := strings.ToUpper(first("id")); strings.HasSuffix(id, "-4") || strings.HasSuffix(id, "-5") || f.find("devices", id) != nil {
			return http.StatusOK, object{"id": id}
		}
		return http.StatusOK, object{"error": "wrong"}
	}
	panic("the fake does not know " + what)
}

func (f *fakeSyncthing) connected(device string) bool {
	one := f.find("devices", device)
	return one != nil && one["paused"] != true && device != phone
}

func (f *fakeSyncthing) summary(folder string) object {
	if one, ok := f.status[folder]; ok {
		return one
	}
	return object{"state": "idle", "globalFiles": 3, "globalBytes": 100, "localFiles": 3, "localBytes": 100}
}

func (f *fakeSyncthing) completion(device, folder string) object {
	if one, ok := f.remote[device+" "+folder]; ok {
		return one
	}
	return object{"remoteState": "valid", "globalBytes": 100}
}

func (f *fakeSyncthing) change(kind, id string, fields object) {
	one := f.find(kind, id)
	if paused, ok := fields["paused"].(bool); ok && paused != one["paused"] {
		name := map[bool]string{true: "Paused", false: "Resumed"}[paused]
		if kind == "folders" {
			f.event("Folder"+name, object{"id": id})
		} else {
			f.event("Device"+name, object{"device": id})
		}
	}
	maps.Copy(one, fields)
	f.event("ConfigSaved", object{})
}

func (f *fakeSyncthing) add(kind string, one object) {
	f.remove(kind, one[idOf(kind)].(string)) // the real one replaces it, too
	f.config[kind] = append(f.list(kind), one)
	if kind == "folders" {
		delete(f.folders, one["id"].(string))
		f.event("PendingFoldersChanged", object{})
	} else {
		delete(f.devices, one["deviceID"].(string))
		f.event("PendingDevicesChanged", object{})
	}
	f.event("ConfigSaved", object{})
}

func (f *fakeSyncthing) remove(kind, id string) {
	f.config[kind] = slices.DeleteFunc(slices.Clone(f.list(kind)), func(one any) bool { return one.(object)[idOf(kind)] == id })
	if kind == "devices" {
		for _, one := range f.list("folders") {
			folder := one.(object)
			members, _ := folder["devices"].([]any)
			folder["devices"] = slices.DeleteFunc(slices.Clone(members), func(member any) bool { return member.(object)["deviceID"] == id })
		}
	}
	f.event("ConfigSaved", object{})
}

func (f *fakeSyncthing) withdraw(folder, device string) {
	if offer, ok := f.folders[folder].(object); ok {
		delete(offer["offeredBy"].(object), device)
		if len(offer["offeredBy"].(object)) == 0 {
			delete(f.folders, folder)
		}
	}
}

func (f *fakeSyncthing) freeze() {
	if f.thawed == nil {
		f.thawed = make(chan struct{})
	}
}

func (f *fakeSyncthing) thaw() {
	if f.thawed != nil {
		close(f.thawed)
		f.thawed = nil
	}
}

func (w write) String() string {
	text, _ := json.Marshal(w.body)
	return fmt.Sprintf("%s %s done=%v known=%v", w.what, text, w.done, w.known)
}
