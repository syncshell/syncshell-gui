// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

// Package session follows one Syncthing and turns it into one state that
// every front end draws, plus named actions that change it.
package session

import (
	"cmp"
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/syncshell/syncshell-gui/core/files"
	"github.com/syncshell/syncshell-gui/core/syncthing"
	"github.com/syncshell/syncshell-gui/core/theme"
)

const (
	eventLimit    = 1000
	eventWait     = 25 // seconds Syncthing holds an empty poll open
	changeLimit   = 50
	errorLimit    = 20
	pulseInterval = 3 * time.Second
	pulseTimeout  = 5 * time.Second
	reloadDelay   = 250 * time.Millisecond
	eventPause    = 250 * time.Millisecond // events come in bursts, and each state costs the page some work
	loadPause     = 250 * time.Millisecond // until a slow load shows what it has, then twice as long
	retryDelay    = time.Second
)

var eventTypes = []string{
	"ConfigSaved", "DeviceConnected", "DeviceDisconnected", "DevicePaused",
	"DeviceResumed", "DownloadProgress", "FolderCompletion", "FolderErrors",
	"FolderPaused", "FolderResumed", "FolderSummary", "LocalChangeDetected",
	"PendingDevicesChanged", "PendingFoldersChanged", "RemoteChangeDetected",
	"StateChanged",
}

// Session follows one Syncthing.
type Session struct {
	// ConfigPath selects a config.xml; empty means the one of this computer.
	ConfigPath string
	// ReadOnly refuses every change.
	ReadOnly bool
	// Version of the program, for its users.
	Version string
	// OnState receives every new state, one at a time.
	OnState func(State)

	publishing sync.Mutex    // keeps OnState in order
	again      chan struct{} // read again after a change that has no event
	adding     chan struct{} // one new folder or device after the other

	mu       sync.Mutex
	state    State
	client   *syncthing.Client // nil while offline
	started  time.Time         // when the user started Syncthing for the first time
	failure  string            // why that did not work
	theme    *theme.Theme      // nil without Omarchy
	settings settings
	read     int                   // how often the names of files were read in the background
	special  map[string]exceptions // folder: what is not in sync
	// What offers said that may be gone now. The folder can still be shared.
	said map[share]syncthing.FolderOffer

	indexing sync.Mutex
	index    *files.Index // nil until somebody asks for it
	indexed  time.Time    // the last look, readAll the last at all folders
	readAll  time.Time
	sequence map[string]int64 // of the folders at that look
}

// State returns the latest state.
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Run connects, follows and reconnects until ctx ends.
func (s *Session) Run(ctx context.Context) {
	s.settings, s.again, s.adding = readSettings(), make(chan struct{}, 1), make(chan struct{}, 1)
	s.update(func(state *State) { *state = emptyState() })
	go theme.Follow(ctx.Done(), s.paint)
	for ctx.Err() == nil {
		err := s.follow(ctx)
		s.update(func(state *State) { // the last known one
			s.client = nil
			state.Connection.Online = false
			state.Connection.Status, state.Connection.Help = Status{"Not Connected", Error}, ""
			state.Connection.Error = err.Error()
			state.Transfers = []Transfer{}
			state.FirstStart = s.firstStart(err)
		})
		select {
		case <-ctx.Done():
		case <-time.After(retryDelay):
		}
	}
}

func (s *Session) paint(colors *theme.Theme) {
	s.update(func(*State) { s.theme = colors })
}

// publish shows a new state from Syncthing.
func (s *Session) publish(state State, client *syncthing.Client) {
	s.update(func(shown *State) {
		*shown, s.client, s.started, s.failure = state, client, time.Time{}, ""
		// Sharing a folder as it is with a device that wants it encrypted breaks the
		// connection. Whether such an offer was taken back or dismissed somewhere
		// else, Syncthing does not say.
		for from, offer := range state.offers {
			if _, known := s.said[from]; known || offer.RemoteEncrypted {
				s.remember(from, offer)
			}
		}
	})
}

func (s *Session) remember(from share, offer syncthing.FolderOffer) {
	if s.said == nil {
		s.said = map[share]syncthing.FolderOffer{}
	}
	s.said[from] = offer
}

// update is the only way to a new state. change runs with s.mu held. What does
// not come from Syncthing is the same in every state.
func (s *Session) update(change func(*State)) {
	s.publishing.Lock()
	defer s.publishing.Unlock()
	s.mu.Lock()
	state := s.state
	change(&state)
	state.Revision, state.Version, state.Theme, state.Names = s.state.Revision, s.Version, s.theme, s.read
	state.TUI, state.WebUI = s.settings.TUI, s.settings.webUI(state.Connection.WebURL)
	state.Language, state.SystemLanguages = s.settings.Language, systemLanguages()
	if state.Appearance = s.settings.Appearance; state.Appearance != "" {
		state.Theme = nil // that of the desktop is not wanted
	}
	changed := !reflect.DeepEqual(state, s.state)
	if changed {
		state.Revision++
		s.state = state
	}
	s.mu.Unlock()
	if changed && s.OnState != nil {
		s.OnState(state)
	}
}

type eventBatch struct {
	events []syncthing.Event
	gap    bool
}

// follow keeps the state current over one connection, until that fails.
func (s *Session) follow(ctx context.Context) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	client, err := syncthing.NewClient(s.ConfigPath)
	if err != nil {
		return err
	}
	// The cursor comes first, so nothing that happens during the load is lost.
	cursor, err := client.EventCursor(ctx, eventTypes)
	if err != nil {
		return err
	}
	d := newData()
	d.webURL = client.URL
	publish := func() { s.publish(d.view(time.Now()), client) }
	batches := make(chan eventBatch)
	pulses := make(chan syncthing.Connections)
	// Beside the load, or a frozen Syncthing would hold up each of its requests.
	go func() { stop(pollConnections(ctx, client, pulses)) }()
	if err := d.load(ctx, client, publish); err != nil {
		return cmp.Or(context.Cause(ctx), err)
	}
	go func() { stop(pollEvents(ctx, client, cursor, batches)) }()

	var reload <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case batch := <-batches:
			if batch.gap {
				d.forget()
				// Lost events also leave a hole among the changes, and a download
				// whose end was lost would stay for ever.
				d.transfers = nil
				if d.changes, err = client.RecentChanges(ctx, changeLimit); err != nil {
					return err
				}
			}
			if (d.apply(batch.events) || batch.gap) && reload == nil {
				reload = time.After(reloadDelay)
			}
			publish()
		case <-s.again:
			reload = time.After(0)
		case <-reload:
			reload = nil
			if err := d.load(ctx, client, publish); err != nil {
				return cmp.Or(context.Cause(ctx), err)
			}
		case connections := <-pulses:
			d.previous, d.Connections = d.Connections, connections
			publish()
		}
	}
}

func pollEvents(ctx context.Context, client *syncthing.Client, cursor int64, out chan<- eventBatch) error {
	for {
		poll, cancel := context.WithTimeout(ctx, (eventWait+10)*time.Second)
		events, err := client.Events(poll, cursor, eventLimit, eventWait, eventTypes)
		cancel()
		if err != nil {
			return err
		}
		if len(events) == 0 {
			continue
		}
		batch := eventBatch{events, events[0].ID != cursor+1}
		cursor = events[len(events)-1].ID
		select {
		case out <- batch:
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case <-time.After(eventPause):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// pollConnections feeds the transfer rates, for which there is no event. It
// also notices a frozen Syncthing long before the event poll would.
func pollConnections(ctx context.Context, client *syncthing.Client, out chan<- syncthing.Connections) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pulseInterval):
		}
		pulse, cancel := context.WithTimeout(ctx, pulseTimeout)
		connections, err := client.Connections(pulse)
		cancel()
		if err != nil {
			return err
		}
		select {
		case out <- connections:
		default: // it is loading; the next one will do
		}
	}
}

// data is what the session knows. Folder states and completions cost one
// request each, so they are read once and then kept current by events.
// Whatever is missing here gets read by the next load.
type data struct {
	syncthing.Base
	started    time.Time // of Syncthing
	webURL     string
	previous   syncthing.Connections // for the transfer rates
	status     map[string]folderState
	completion map[share]syncthing.Completion
	transfers  map[string]map[string]transfer // folder, path
	changes    []syncthing.Event              // oldest first
	early      bool                           // only the names are there yet
}

type folderState struct {
	syncthing.FolderStatus
	failed []syncthing.FileError // without those that only wait for a device
	broken int                   // so many of them
	waits  bool                  // for a device, and nothing else is wrong
	again  bool                  // shown until the next load reads it again
}

type share struct{ folder, device string }

type transfer struct {
	Done  int64 `json:"bytesDone"`
	Total int64 `json:"bytesTotal"`
	// Blocks, and where they came from.
	Blocks    float64 `json:"total"`
	Reused    float64 `json:"reused"`
	Original  float64 `json:"copiedFromOrigin"`
	Elsewhere float64 `json:"copiedFromElsewhere"`
	Pulled    float64 `json:"pulled"`
	Pulling   float64 `json:"pulling"`
}

func newData() *data {
	d := &data{}
	d.forget()
	return d
}

func (d *data) forget() {
	d.status = make(map[string]folderState)
	d.completion = make(map[share]syncthing.Completion)
}

// load reads the configuration and all missing values. It publishes in steps,
// because a busy Syncthing can take a minute for the completions of many
// folders. The very first step has nothing but the names.
func (d *data) load(ctx context.Context, client *syncthing.Client, publish func()) error {
	base, err := client.ReadNames(ctx)
	if err != nil {
		return err
	}
	d.started = time.Now().Add(-time.Duration(base.System.Uptime) * time.Second)
	var shown time.Time
	pause := loadPause
	step := func() {
		if time.Since(shown) > pause {
			publish()
			shown, pause = time.Now(), 2*pause
		}
	}
	if d.System.MyID == "" {
		d.Base, d.early = base, true
		publish()
		shown = time.Now()
		if d.changes, err = client.RecentChanges(ctx, changeLimit); err != nil {
			return err
		}
	}
	if err := client.ReadRest(ctx, &base); err != nil {
		return err
	}
	d.Base, d.early = base, false
	var folders []string
	var shares []share
	for _, folder := range d.Config.Folders {
		if folder.Paused {
			delete(d.status, folder.ID)
			continue
		}
		if state, known := d.status[folder.ID]; !known || state.again {
			folders = append(folders, folder.ID)
		}
		for _, member := range folder.Devices {
			one := share{folder.ID, member.DeviceID}
			if _, known := d.completion[one]; !known && d.Connections.Connections[member.DeviceID].Connected {
				shares = append(shares, one)
			}
		}
	}
	step()

	// A failed read only leaves its value unknown until the next load. One after
	// the other: Syncthing answers in about a millisecond, but a connection that
	// Go opens in advance and does not use holds up all others for a second.
	for _, id := range folders {
		status, err := client.FolderStatus(ctx, id)
		if err != nil {
			continue
		}
		state := folderState{FolderStatus: status}
		if status.Errors > 0 || status.PullErrors > 0 {
			all, err := client.FolderErrors(ctx, id, listLimit)
			state.again = err != nil
			state.failed = slices.DeleteFunc(all, waitsForDevice)
			state.waits = len(all) > 0 && len(state.failed) == 0
			if state.broken = len(state.failed); len(all) >= listLimit { // there are more
				state.broken = max(status.Errors, status.PullErrors)
			}
			state.failed = state.failed[:min(len(state.failed), errorLimit)]
		}
		d.status[id] = state
		step()
	}
	publish()
	for _, one := range shares {
		if completion, err := client.Completion(ctx, one.device, one.folder); err == nil {
			d.completion[one] = completion
		}
		step()
	}
	publish()
	return ctx.Err()
}

// apply folds events into d and reports whether d must be loaded again.
func (d *data) apply(events []syncthing.Event) (reload bool) {
	for _, event := range events {
		var body struct {
			ID      string                 `json:"id"`
			Folder  string                 `json:"folder"`
			Device  string                 `json:"device"`
			From    string                 `json:"from"`
			To      string                 `json:"to"`
			Summary syncthing.FolderStatus `json:"summary"`
			syncthing.Completion
		}
		// Not every event has this shape, but those we read values from do.
		_ = json.Unmarshal(event.Data, &body)
		switch event.Type {
		case "DownloadProgress":
			d.transfers = nil
			_ = json.Unmarshal(event.Data, &d.transfers)
		case "LocalChangeDetected", "RemoteChangeDetected":
			known := func(old syncthing.Event) bool { return old.GlobalID == event.GlobalID }
			if !slices.ContainsFunc(d.changes, known) {
				d.changes = append(d.changes, event)
				d.changes = d.changes[max(0, len(d.changes)-changeLimit):]
			}
		case "FolderSummary":
			state := folderState{FolderStatus: body.Summary}
			if state.Errors > 0 || state.PullErrors > 0 { // it does not say which
				old := d.status[body.Folder]
				state.failed, state.broken, state.waits, state.again = old.failed, old.broken, old.waits, true
				reload = true
			}
			d.status[body.Folder] = state
		case "FolderCompletion":
			d.completion[share{body.Folder, body.Device}] = body.Completion
		case "StateChanged":
			state, known := d.status[body.Folder]
			if !known {
				continue
			}
			// The event says nothing about errors, and a scan can find new ones.
			if body.To == "error" || state.Error != "" || body.From == "scanning" {
				state.again, reload = true, true
			}
			state.State = body.To
			d.status[body.Folder] = state
		case "FolderErrors":
			state := d.status[body.Folder]
			state.again, reload = true, true
			d.status[body.Folder] = state
		default:
			reload = true
		}
	}
	return reload
}
