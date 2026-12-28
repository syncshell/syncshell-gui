// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session_test

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/syncshell/syncshell-gui/core/session"
)

var useFor = flag.Duration("use", 0, "how long TestRandomUse uses the core at random")

// TestRandomUse uses a session at random, with a Syncthing that is late,
// refuses, loses answers, freezes, restarts and is changed by others. It checks
// the rules of the package verification. The time is simulated.
//
//	go test -run TestRandomUse ./core/session -use 1m
//
// It shortens what it finds and keeps it in testdata/random, where every later
// run repeats it.
func TestRandomUse(t *testing.T) {
	kept, _ := filepath.Glob("testdata/random/*.txt")
	for _, path := range kept {
		t.Run(filepath.Base(path), func(t *testing.T) {
			text, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if use := replay(t, parseSteps(string(text))); use.problem != "" {
				t.Error(use.report())
			}
		})
	}
	if *useFor == 0 {
		return
	}
	end := time.Now().Add(*useFor)
	var sessions, steps atomic.Int64
	used := &counts{times: map[string]int{}}
	t.Cleanup(func() { t.Logf("%d sessions, %d steps\n%s", sessions.Load(), steps.Load(), used) })
	for worker := range runtime.GOMAXPROCS(0) {
		t.Run(fmt.Sprintf("worker %d", worker), func(t *testing.T) {
			t.Parallel()
			for time.Now().Before(end) && !t.Failed() {
				random := rand.New(rand.NewPCG(uint64(sessions.Add(1)), uint64(end.UnixNano())))
				var all []step
				for range 5 + random.IntN(40) {
					all = append(all, used.anyStep(random))
				}
				steps.Add(int64(len(all)))
				use := replay(t, all)
				used.add(use)
				if use.problem == "" {
					continue
				}
				use = shorten(t, use)
				text := use.text()
				path := fmt.Sprintf("testdata/random/%.8x.txt", sha256.Sum256([]byte(text)))
				if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
					t.Error(err)
				}
				t.Errorf("%s\nkept in %s", use.report(), path)
			}
		})
	}
}

// step is one thing that happens, as it stands in testdata/random. to picks
// what it is about, and long after how many milliseconds the next one comes.
type step struct {
	what     string
	to, long int
}

func parseSteps(text string) (steps []step) {
	for line := range strings.Lines(text) {
		var one step
		if n, _ := fmt.Sscan(line, &one.what, &one.to, &one.long); n == 3 {
			steps = append(steps, one)
		}
	}
	return steps
}

// actions are what the user can do, with the arguments that the page would send.
var actions = map[string]func(*use, int) (string, session.Args){
	"pause-folder": func(u *use, to int) (string, session.Args) {
		one := pick(u.state().Folders, to)
		return "folder.pause", session.Args{ID: one.ID, Paused: !one.Paused}
	},
	"pause-device": func(u *use, to int) (string, session.Args) {
		one := pick(u.state().Devices, to)
		return "device.pause", session.Args{ID: one.ID, Paused: !one.Paused}
	},
	"pause-folders": func(_ *use, to int) (string, session.Args) { return "folders.pause", session.Args{Paused: to%2 == 0} },
	"pause-devices": func(_ *use, to int) (string, session.Args) { return "devices.pause", session.Args{Paused: to%2 == 0} },
	"rescan": func(u *use, to int) (string, session.Args) {
		return "folder.rescan", session.Args{ID: pick(u.state().Folders, to).ID}
	},
	"rescan-all": func(*use, int) (string, session.Args) { return "folders.rescan", session.Args{} },
	"override": func(u *use, to int) (string, session.Args) {
		return "folder.override", session.Args{ID: pick(u.state().Folders, to).ID}
	},
	"revert": func(u *use, to int) (string, session.Args) {
		return "folder.revert", session.Args{ID: pick(u.state().Folders, to).ID}
	},
	"remove-folder": func(u *use, to int) (string, session.Args) {
		return "folder.remove", session.Args{ID: pick(u.state().Folders, to).ID}
	},
	"remove-device": func(u *use, to int) (string, session.Args) {
		return "device.remove", session.Args{ID: pick(u.state().Devices, to).ID}
	},
	"rename-device": func(u *use, to int) (string, session.Args) {
		return "device.rename", session.Args{ID: pick(u.state().Devices, to).ID, Name: fmt.Sprint("device ", to)}
	},
	"edit-folder": func(u *use, to int) (string, session.Args) {
		one := pick(u.state().Folders, to)
		args := session.Args{ID: one.ID, Name: cmp.Or(one.Label, "x")}
		device := pick(u.state().Devices, to/7).ID
		if slices.ContainsFunc(one.Shares, func(share session.Share) bool { return share.ID == device }) {
			args.Unshare = []string{device}
		} else if device != "" {
			args.Share = []string{device}
		}
		return "folder.edit", args
	},
	"add-folder": func(u *use, to int) (string, session.Args) {
		return "folder.add", session.Args{Name: fmt.Sprint("folder ", to), Path: fmt.Sprint("/data/folder ", to%9), Share: []string{attic}}
	},
	"add-device": func(_ *use, to int) (string, session.Args) {
		return "device.add", session.Args{ID: pick([]string{"NEWDEVA-4", "newdevb-5", here, attic, "nonsense"}, to), Name: "added"}
	},
	"accept": func(u *use, to int) (string, session.Args) {
		one := pick(u.state().Requests, to)
		switch {
		case one.Kind == "device":
			return "device.add", session.Args{ID: one.DeviceID, Name: one.DeviceName}
		case one.Known:
			return "folder.edit", session.Args{ID: one.FolderID, Share: []string{one.DeviceID}}
		}
		return "folder.add", session.Args{ID: one.FolderID, Name: one.Label, Path: "/data/" + one.FolderID, Share: []string{one.DeviceID}}
	},
	"accept-late": func(u *use, to int) (string, session.Args) { // the form was open when somebody else added it
		one := pick(u.state().Folders, to)
		return "folder.add", session.Args{ID: one.ID, Name: "late", Path: "/data/late", Share: []string{attic}}
	},
	"dismiss": func(u *use, to int) (string, session.Args) {
		one := pick(u.state().Requests, to)
		return "request.dismiss", session.Args{DeviceID: one.DeviceID, ID: one.FolderID}
	},
	"ignore": func(u *use, to int) (string, session.Args) {
		one := pick(u.state().Requests, to)
		return "request.ignore", session.Args{DeviceID: one.DeviceID, ID: one.FolderID, Name: one.Label}
	},
	"settings": func(_ *use, to int) (string, session.Args) {
		return "config.patch", session.Args{ID: "options", Values: object{"maxSendKbps": to}}
	},
	"clear-errors": func(*use, int) (string, session.Args) { return "errors.clear", session.Args{} },
}

// others is what happens without the user.
var others = map[string]func(*fakeSyncthing, int){
	"they-pause-folder": func(f *fakeSyncthing, to int) { f.toggle("folders", to) },
	"they-pause-device": func(f *fakeSyncthing, to int) { f.toggle("devices", to) },
	"they-rename-folder": func(f *fakeSyncthing, to int) {
		if one, ok := pick(f.list("folders"), to).(object); ok {
			f.change("folders", one["id"].(string), object{"label": fmt.Sprint("theirs ", to)})
		}
	},
	"they-add-folder": func(f *fakeSyncthing, to int) {
		id := pick([]string{"photos", "films"}, to)
		if f.find("folders", id) == nil {
			f.add("folders", object{"id": id, "label": "theirs", "path": "/data/" + id, "type": "receiveonly", "paused": false,
				"devices": []any{object{"deviceID": here}, object{"deviceID": attic}}})
		}
	},
	"they-remove-folder": func(f *fakeSyncthing, to int) {
		if one, ok := pick(f.list("folders"), to).(object); ok {
			f.remove("folders", one["id"].(string))
		}
	},
	"they-share": func(f *fakeSyncthing, to int) {
		one, ok := pick(f.list("folders"), to).(object)
		device := pick([]string{attic, phone}, to/5)
		if !ok || f.find("devices", device) == nil {
			return
		}
		members, _ := one["devices"].([]any)
		without := slices.DeleteFunc(slices.Clone(members), func(member any) bool { return member.(object)["deviceID"] == device })
		if len(without) == len(members) {
			without = append(without, object{"deviceID": device, "encryptionPassword": "theirs"})
		}
		f.change("folders", one["id"].(string), object{"devices": without})
	},
	"offer-folder": func(f *fakeSyncthing, to int) {
		id := pick([]string{"photos", "films", "docs"}, to)
		if f.find("devices", attic) == nil {
			return
		}
		f.folders[id] = object{"offeredBy": object{attic: object{"label": "Offer " + id, "time": "2026-12-01T12:00:00Z", "receiveEncrypted": to%3 == 0}}}
		f.event("PendingFoldersChanged", object{})
	},
	"withdraw": func(f *fakeSyncthing, to int) {
		f.withdraw(pick([]string{"photos", "films", "docs"}, to), attic)
		f.event("PendingFoldersChanged", object{})
	},
	"files-change": func(f *fakeSyncthing, to int) {
		one, ok := pick(f.list("folders"), to).(object)
		if !ok || one["paused"] == true {
			return
		}
		id := one["id"].(string)
		state := object{"state": pick([]string{"idle", "syncing", "scanning", "error"}, to/3), "globalFiles": to, "globalBytes": 1000 + to, "localFiles": 1,
			"localBytes": 1000, "needTotalItems": to % 4, "needBytes": to % 4 * 10}
		if to%5 == 0 {
			state["errors"] = 1
		}
		if state["state"] == "error" {
			state["error"] = "folder marker missing"
		}
		before := f.summary(id)
		f.status[id] = state
		if to%2 == 0 {
			f.event("StateChanged", object{"folder": id, "from": before["state"], "to": state["state"]})
		}
		f.event("FolderSummary", object{"folder": id, "summary": state})
	},
	"repair": func(f *fakeSyncthing, _ int) {
		for id, state := range f.status {
			if state["error"] != nil {
				state["state"], state["error"] = "idle", nil
				f.event("StateChanged", object{"folder": id, "from": "error", "to": "scanning"})
				f.event("StateChanged", object{"folder": id, "from": "scanning", "to": "idle"})
			}
		}
	},
	"device-progress": func(f *fakeSyncthing, to int) {
		one, ok := pick(f.list("folders"), to).(object)
		if !ok {
			return
		}
		id, device := one["id"].(string), attic
		if !f.connected(device) { // Syncthing says nothing about others
			return
		}
		state := object{"remoteState": pick([]string{"valid", "paused", "notSharing"}, to/2), "globalBytes": 100, "needBytes": to % 100, "needItems": to % 3}
		f.remote[device+" "+id] = state
		event := maps.Clone(state)
		event["folder"], event["device"] = id, device
		f.event("FolderCompletion", event)
	},
	"downloads": func(f *fakeSyncthing, to int) {
		f.event("DownloadProgress", object{"docs": object{"film": object{"bytesDone": to, "bytesTotal": to + 50}}})
	},
	"error": func(f *fakeSyncthing, to int) {
		f.errors = append(f.errors, object{"when": time.Now().Format(time.RFC3339Nano), "message": fmt.Sprint("trouble ", to)})
	},
	"refuses": func(f *fakeSyncthing, to int) { f.trouble("refuse", to) },
	"loses":   func(f *fakeSyncthing, to int) { f.trouble("lose", to) },
	"is-late": func(f *fakeSyncthing, to int) { f.trouble("late", to) },
	"freezes": func(f *fakeSyncthing, to int) {
		f.freeze()
		time.AfterFunc(time.Duration(to)*400*time.Millisecond, func() { f.mu.Lock(); defer f.mu.Unlock(); f.thaw() })
	},
	"restarts": func(f *fakeSyncthing, to int) {
		f.down, f.starts = true, f.starts+1
		start := f.starts
		close(f.news) // whoever waits loses the connection
		f.news = make(chan struct{})
		time.AfterFunc(time.Duration(400+to*100)*time.Millisecond, func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.starts == start { // and not stopped again meanwhile
				f.down, f.events, f.number, f.errors = false, nil, 0, nil
			}
		})
	},
}

func (f *fakeSyncthing) toggle(kind string, to int) {
	if one, ok := pick(f.list(kind), to).(object); ok && one["deviceID"] != here {
		f.change(kind, one[idOf(kind)].(string), object{"paused": one["paused"] != true})
	}
}

// trouble comes with one of the next requests.
func (f *fakeSyncthing) trouble(kind string, to int) {
	f.troubles = append(append(f.troubles, make([]string, to%4)...), kind)
	f.failed = f.failed || kind != "late"
}

func pick[T any](list []T, to int) (one T) {
	if len(list) > 0 {
		one = list[to%len(list)]
	}
	return one
}

// use is one session with all that was done in it.
type use struct {
	*session.Session
	fake    *fakeSyncthing
	mu      sync.Mutex
	did     []*doing
	steps   []step
	problem string // the rule that broke, and how
}

// doing is one action of the user, and what became of it.
type doing struct {
	step   step
	action string
	args   session.Args
	knew   []string // the folders that the window showed
	err    error
	took   time.Duration
	over   bool
}

func (u *use) state() session.State { return u.Session.State() }

func (u *use) breaks(rule, format string, values ...any) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.problem == "" {
		u.problem = rule + ": " + fmt.Sprintf(format, values...)
	}
}

// replay does these steps in a new session and checks the rules.
func replay(t *testing.T, steps []step) *use {
	t.Helper()
	u := &use{steps: steps}
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		u.fake = newFake() // in here, or its channels would stop the time
		config := fakes.serve(t, u.fake)
		var revision uint64
		u.Session = &session.Session{ConfigPath: config, OnState: func(state session.State) {
			if state.Revision <= revision && revision > 0 {
				u.breaks("G7", "state %d came after %d", state.Revision, revision)
			}
			revision = state.Revision
		}}
		go u.Run(ctx)
		time.Sleep(2 * time.Second)
		for _, one := range steps {
			if action, ok := actions[one.what]; ok {
				u.act(ctx, one, action)
			} else if other, ok := others[one.what]; ok {
				u.fake.mu.Lock()
				other(u.fake, one.to)
				u.fake.mu.Unlock()
			}
			time.Sleep(time.Duration(one.long) * time.Millisecond)
		}
		u.settle(ctx, t)
		cancel()
		synctest.Wait()
	})
	return u
}

func (u *use) act(ctx context.Context, one step, choose func(*use, int) (string, session.Args)) {
	name, args := choose(u, one.to)
	d := &doing{step: one, action: name, args: args}
	for _, folder := range u.state().Folders {
		d.knew = append(d.knew, folder.ID)
	}
	u.did = append(u.did, d)
	raw, _ := json.Marshal(args)
	go func() {
		start := time.Now()
		err := u.Do(context.WithValue(ctx, actionKey{}, d), name, raw)
		u.fake.mu.Lock()
		d.err, d.took, d.over = err, time.Since(start), true
		u.fake.mu.Unlock()
	}()
}

// settle ends all trouble. Then the window must show what a new one would.
func (u *use) settle(ctx context.Context, t *testing.T) {
	time.Sleep(45 * time.Second) // freezing and restarting end, and each action has its time
	u.fake.mu.Lock()
	u.fake.thaw()
	u.fake.troubles = nil
	missed := u.fake.failed // a value that could not be read waits for the next event
	u.fake.event("DownloadProgress", object{})
	u.fake.mu.Unlock()
	time.Sleep(10 * time.Second)
	if !missed {
		u.compare(ctx, t, "after all events", func(state *session.State) { state.Notices = nil }) // an error is no event
	}
	u.fake.mu.Lock()
	u.fake.event("ConfigSaved", object{})
	u.fake.mu.Unlock()
	time.Sleep(10 * time.Second)
	u.compare(ctx, t, "after a load", func(*session.State) {})
	u.fake.mu.Lock()
	defer u.fake.mu.Unlock()
	for _, problem := range u.fake.problems {
		u.breaks("G10", "%s", problem)
	}
	for _, one := range u.did {
		u.judge(one)
	}
}

// compare looks at the same Syncthing with a new session.
func (u *use) compare(ctx context.Context, t *testing.T, when string, forgive func(*session.State)) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	fresh := &session.Session{ConfigPath: u.ConfigPath}
	go fresh.Run(ctx)
	time.Sleep(3500 * time.Millisecond) // with one heartbeat, as both have rates then
	text := func(state session.State) string {
		state.Revision, state.TUI, state.WebUI = 0, "", ""
		state.Self.Uptime = "" // it goes on, and the other one began later
		forgive(&state)
		for at := range state.Notices {
			state.Notices[at].When = ""
		}
		for at, one := range state.Devices {
			if one.Status.Text == "Paused" || one.Status.Text == "Disconnected" { // the last thing that was known
				state.Devices[at].Need, state.Devices[at].Percent = "", 0
			}
		}
		text, _ := json.MarshalIndent(state, "", " ")
		return string(text)
	}
	ours, theirs := strings.Split(text(u.state()), "\n"), strings.Split(text(fresh.State()), "\n")
	for at := range min(len(ours), len(theirs)) {
		if ours[at] != theirs[at] {
			u.breaks("G7", "%s, the window says %s, but it is %s", when, strings.Join(ours[max(0, at-3):at+1], ""), theirs[at])
			return
		}
	}
	if len(ours) != len(theirs) {
		u.breaks("G7", "%s, the window shows more or less than there is", when)
	}
}

// several are the actions that take more than one change. The first one stays if
// a later one fails.
var several = []string{"folders.pause", "devices.pause", "request.ignore"}

// writesOf are the changes that an action may ask for.
func writesOf(d *doing) []string {
	folder, device := "config/folders/"+d.args.ID, "config/devices/"+d.args.ID
	switch d.action {
	case "folder.pause", "folder.edit":
		return []string{"PATCH " + folder}
	case "device.pause", "device.rename":
		return []string{"PATCH " + device}
	case "folders.pause":
		return []string{"PATCH config/folders/"}
	case "devices.pause":
		return []string{"PATCH config/devices/"}
	case "folder.remove":
		return []string{"DELETE " + folder}
	case "device.remove":
		return []string{"DELETE " + device}
	case "folder.add":
		return []string{"POST config/folders"}
	case "device.add":
		return []string{"POST config/devices"}
	case "folder.rescan", "folders.rescan":
		return []string{"POST db/scan"}
	case "folder.override":
		return []string{"POST db/override?folder=" + d.args.ID}
	case "folder.revert":
		return []string{"POST db/revert?folder=" + d.args.ID}
	case "config.patch":
		return []string{"PATCH config/options"}
	case "errors.clear":
		return []string{"POST system/error/clear"}
	case "request.dismiss":
		return []string{"DELETE cluster/pending/"}
	case "request.ignore":
		return []string{"DELETE cluster/pending/", "PUT config", "PATCH config/devices/" + d.args.DeviceID}
	}
	return nil
}

func (u *use) judge(d *doing) {
	what := fmt.Sprintf("%s %+v ended with %v after %v", d.action, d.args, d.err, d.took)
	if !d.over || d.took > 21*time.Second {
		u.breaks("G9", "%s", what)
	}
	// Known: after 1.5 seconds without an answer, a scan counts as started.
	scanning := strings.HasSuffix(d.action, ".rescan") && d.took >= 1500*time.Millisecond
	done, seen := 0, map[string]bool{}
	for _, one := range u.fake.writes {
		if one.by != d {
			continue
		}
		what := what + "; " + one.String()
		if !slices.ContainsFunc(writesOf(d), func(start string) bool { return strings.HasPrefix(one.what, start) }) {
			u.breaks("G5", "it did something else: %s", what)
		}
		if paused, ok := one.body["paused"]; strings.HasSuffix(d.action, ".pause") && (!ok || paused != d.args.Paused || len(one.body) != 1) {
			u.breaks("G5", "it changed something else: %s", what)
		}
		if !one.done {
			if d.err == nil && !scanning {
				u.breaks("G2", "a refusal was not told: %s", what)
			}
			continue
		}
		done++
		if text := one.String(); seen[text] {
			u.breaks("G1", "it ran twice: %s", what)
		} else {
			seen[text] = true
		}
		if d.err != nil && !slices.Contains(several, d.action) && !strings.Contains(d.err.Error(), "may still have been made") {
			u.breaks("G2", "it was done, but told as failed: %s", what)
		}
	}
	if d.err == nil && done == 0 && !slices.Contains(several, d.action) && !scanning {
		u.breaks("G2", "nothing was done, but told as done: %s", what)
	}
}

func (u *use) text() string {
	var text strings.Builder
	fmt.Fprintf(&text, "# %s\n", strings.ReplaceAll(u.problem, "\n", " "))
	for _, one := range u.steps {
		fmt.Fprintln(&text, one.what, one.to, one.long)
	}
	return text.String()
}

func (u *use) report() string { return u.text() }

// shorten leaves out steps as long as the same rule still breaks.
func shorten(t *testing.T, broken *use) *use {
	t.Helper()
	rule := func(u *use) string { return u.problem[:min(len(u.problem), 3)] }
	for size := (len(broken.steps) + 1) / 2; size > 0; {
		smaller := false
		for at := 0; at+size <= len(broken.steps); {
			less := replay(t, slices.Delete(slices.Clone(broken.steps), at, at+size))
			if rule(less) == rule(broken) {
				broken, smaller = less, true
			} else {
				at += size
			}
		}
		if !smaller || size > 1 {
			size /= 2
		}
	}
	return broken
}

// counts is what was used in a run, so that nothing is left out.
type counts struct {
	mu    sync.Mutex
	times map[string]int
}

var everything = slices.Sorted(maps.Keys(func() map[string]bool {
	all := map[string]bool{}
	for name := range actions {
		all[name] = true
	}
	for name := range others {
		all[name] = true
	}
	return all
}()))

// anyStep prefers what was used least so far.
func (c *counts) anyStep(random *rand.Rand) step {
	c.mu.Lock()
	defer c.mu.Unlock()
	name := everything[random.IntN(len(everything))]
	if other := everything[random.IntN(len(everything))]; c.times[other] < c.times[name] {
		name = other
	}
	c.times[name]++
	long := []int{0, 1, 20, 300, 1000, 4000}[random.IntN(6)]
	return step{name, random.IntN(100), long}
}

// add counts what the actions really did.
func (c *counts) add(u *use) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, one := range u.did {
		if one.err == nil {
			c.times["worked: "+one.action]++
		} else {
			c.times["failed: "+one.action]++
		}
	}
}

func (c *counts) String() string {
	var text strings.Builder
	for _, name := range slices.Sorted(maps.Keys(c.times)) {
		fmt.Fprintf(&text, "%7d %s\n", c.times[name], name)
	}
	return text.String()
}

// fakes takes over the requests to hosts that only exist in a test.
var fakes = &inMemory{real: http.DefaultTransport}

func init() { http.DefaultTransport = fakes }

type inMemory struct {
	real   http.RoundTripper
	hosts  sync.Map
	number atomic.Int64
}

func (m *inMemory) serve(t *testing.T, fake http.RoundTripper) (config string) {
	host := fmt.Sprintf("fake-%d:1", m.number.Add(1))
	m.hosts.Store(host, fake)
	t.Cleanup(func() { m.hosts.Delete(host) })
	config = filepath.Join(t.TempDir(), "config.xml")
	text := `<configuration><gui><address>` + host + `</address><apikey>k</apikey></gui></configuration>`
	if err := os.WriteFile(config, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return config
}

func (m *inMemory) RoundTrip(r *http.Request) (*http.Response, error) {
	if fake, ok := m.hosts.Load(r.URL.Host); ok {
		return fake.(http.RoundTripper).RoundTrip(r)
	}
	return m.real.RoundTrip(r)
}
