// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

// Package fixture runs throwaway Syncthing daemons on loopback for tests and
// demos. It never touches the user's own Syncthing.
package fixture

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Daemon is one throwaway Syncthing.
type Daemon struct {
	Name, Root, ID string

	gui, sync, key string
	process        *exec.Cmd
}

// ConfigPath is the config.xml a front end is pointed at.
func (d *Daemon) ConfigPath() string { return filepath.Join(d.Root, "home", "config.xml") }

// Files is the directory of the folder shared by laptop and server.
func (d *Daemon) Files() string { return filepath.Join(d.Root, "Documents") }

// World is a laptop, the server it syncs with, and a phone. The phone asks
// the laptop for a connection and the server offers it a second folder.
type World struct{ Laptop, Server, Phone *Daemon }

// Start creates the world below root, which must not exist yet. It uses six
// ports from port on.
func Start(ctx context.Context, root string, port int) (*World, error) {
	if err := os.Mkdir(root, 0o700); err != nil {
		return nil, err
	}
	w := &World{}
	for index, slot := range []**Daemon{&w.Laptop, &w.Server, &w.Phone} {
		name := []string{"laptop", "server", "phone"}[index]
		d := &Daemon{
			Name: name, Root: filepath.Join(root, name),
			gui: fmt.Sprintf("127.0.0.1:%d", port+index), sync: fmt.Sprintf("tcp://127.0.0.1:%d", port+3+index),
		}
		*slot = d
		if err := d.create(ctx); err != nil {
			w.Stop()
			return nil, err
		}
	}
	if err := w.connect(ctx); err != nil {
		w.Stop()
		return nil, err
	}
	return w, nil
}

// Stop ends all daemons. The files stay for inspection.
func (w *World) Stop() {
	for _, d := range []*Daemon{w.Laptop, w.Server, w.Phone} {
		if d != nil {
			d.Stop()
		}
	}
}

func (w *World) connect(ctx context.Context) error {
	for _, d := range []*Daemon{w.Laptop, w.Server, w.Phone} {
		if err := d.API(ctx, "PATCH", "config/devices/"+d.ID, map[string]any{"name": d.Name}, nil); err != nil {
			return err
		}
	}
	steps := []func() error{
		func() error { return w.Laptop.addDevice(ctx, w.Server) },
		func() error { return w.Server.addDevice(ctx, w.Laptop) },
		func() error { return w.Phone.addDevice(ctx, w.Laptop) },
		func() error { return w.Laptop.AddFolder(ctx, "documents", "Documents", w.Laptop.Files(), w.Server) },
		func() error { return w.Server.AddFolder(ctx, "documents", "Documents", w.Server.Files(), w.Laptop) },
		func() error {
			return w.Server.AddFolder(ctx, "photos", "Photos", filepath.Join(w.Server.Root, "Photos"), w.Laptop)
		},
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func (d *Daemon) addDevice(ctx context.Context, other *Daemon) error {
	var document map[string]any
	if err := d.API(ctx, "GET", "config/defaults/device", nil, &document); err != nil {
		return err
	}
	document["deviceID"], document["name"], document["addresses"] = other.ID, other.Name, []string{other.sync}
	return d.API(ctx, "POST", "config/devices", document, nil)
}

// AddFolder shares a folder with another daemon, on this side only.
func (d *Daemon) AddFolder(ctx context.Context, id, label, path string, other *Daemon) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	var document map[string]any
	if err := d.API(ctx, "GET", "config/defaults/folder", nil, &document); err != nil {
		return err
	}
	document["id"], document["label"], document["path"] = id, label, path
	document["fsWatcherDelayS"] = 1
	document["devices"] = []map[string]string{{"deviceID": d.ID}, {"deviceID": other.ID}}
	return d.API(ctx, "POST", "config/folders", document, nil)
}

var settings = map[string]string{
	"globalAnnounceEnabled": "false", "localAnnounceEnabled": "false", "relaysEnabled": "false",
	"natEnabled": "false", "startBrowser": "false", "urAccepted": "-1", "crashReportingEnabled": "false",
	"reconnectionIntervalS": "2", "progressUpdateIntervalS": "1",
}

func (d *Daemon) create(ctx context.Context) error {
	home := filepath.Dir(d.ConfigPath())
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	generate := exec.CommandContext(ctx, "syncthing", "generate", "--home", home, "--no-port-probing")
	generate.Env = d.environment()
	if output, err := generate.CombinedOutput(); err != nil {
		return fmt.Errorf("generate %s: %w: %s", d.Name, err, output)
	}
	config, err := os.ReadFile(d.ConfigPath())
	if err != nil {
		return err
	}
	var parsed struct {
		Key string `xml:"gui>apikey"`
	}
	if err := xml.Unmarshal(config, &parsed); err != nil {
		return err
	}
	d.key = parsed.Key
	text := regexp.MustCompile(`(?s)\n    <folder id=.*?</folder>`).ReplaceAllString(string(config), "")
	text = regexp.MustCompile(`(<gui [^>]*>\s*<address>)[^<]*`).ReplaceAllString(text, "${1}"+d.gui)
	text = regexp.MustCompile(`<listenAddress>[^<]*`).ReplaceAllString(text, "<listenAddress>"+d.sync)
	for name, value := range settings {
		text = regexp.MustCompile(`<`+name+`>[^<]*`).ReplaceAllString(text, "<"+name+">"+value)
	}
	if err := os.WriteFile(d.ConfigPath(), []byte(text), 0o600); err != nil {
		return err
	}
	return d.Serve(ctx)
}

// Serve starts the daemon, also again after Stop.
func (d *Daemon) Serve(ctx context.Context) error {
	log, err := os.OpenFile(filepath.Join(d.Root, "syncthing.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	d.process = exec.Command("syncthing", "serve", "--home", filepath.Dir(d.ConfigPath()),
		"--no-browser", "--no-restart", "--no-upgrade", "--no-port-probing")
	d.process.Env, d.process.Stdout, d.process.Stderr = d.environment(), log, log
	if err := d.process.Start(); err != nil {
		return err
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		var status struct {
			MyID string `json:"myID"`
		}
		if err = d.API(ctx, "GET", "system/status", nil, &status); err == nil {
			d.ID = status.MyID
			return nil
		}
		if time.Now().After(deadline) {
			d.Stop()
			return fmt.Errorf("%s did not start, see %s: %w", d.Name, log.Name(), err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Stop ends the daemon and waits for it.
func (d *Daemon) Stop() {
	if d.process == nil {
		return
	}
	d.interrupt()
	_ = d.process.Wait()
	d.process = nil
}

func (d *Daemon) environment() []string {
	home := filepath.Dir(d.ConfigPath())
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if name != "HOME" && !strings.HasPrefix(name, "ST") && !strings.HasPrefix(name, "XDG_") {
			env = append(env, entry)
		}
	}
	// Without its monitor process, a signal reaches the daemon itself.
	return append(env, "HOME="+home, "STMONITORED=yes")
}

// API calls the daemon's REST API directly, past the code under test.
func (d *Daemon) API(ctx context.Context, method, path string, body, result any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://"+d.gui+"/rest/"+path, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	request.Header.Set("X-API-Key", d.key)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	contents, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s %s: %s: %s", method, path, response.Status, contents)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(contents, result)
}
