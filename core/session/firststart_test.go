// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

package session

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/fixture"
)

// computer is one where Syncthing never ran. PATH holds nothing but stand-ins
// that note how they were called, so a test can never reach the real
// Syncthing or the real systemctl.
type computer struct {
	*testing.T
	*Session
	bin, home, calls string
}

func newComputer(t *testing.T) computer {
	root := t.TempDir()
	c := computer{t, &Session{}, filepath.Join(root, "bin"), filepath.Join(root, "home"), filepath.Join(root, "calls")}
	for _, directory := range []string{c.bin, c.home} {
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", c.bin)
	t.Setenv("HOME", c.home)
	for _, name := range []string{"STHOMEDIR", "STCONFDIR", "XDG_CONFIG_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, "")
	}
	return c
}

func (c computer) install(name, script string) {
	script = "#!/bin/sh\necho \"" + name + " $*\" >> '" + c.calls + "'\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(c.bin, name), []byte(script), 0o700); err != nil {
		c.Fatal(err)
	}
}

func (c computer) called() string {
	calls, _ := os.ReadFile(c.calls)
	return string(calls)
}

func (c computer) wait(want string) FirstStart {
	c.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if first := c.State().FirstStart; first.Text == want {
			return first
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.Fatalf("got %+v, want %q", c.State().FirstStart, want)
	return FirstStart{}
}

func (c computer) press() {
	c.Helper()
	if err := c.Do(context.Background(), "start-syncthing", nil); err != nil {
		c.Fatal(err)
	}
}

const (
	never    = "Syncthing isn't running on this computer yet."
	starting = "Starting Syncthing..."
	failed   = "Syncthing couldn't be started."
	missing  = "Syncthing isn't installed on this computer."
)

func TestNotInstalled(t *testing.T) {
	c := newComputer(t)
	go c.Session.Run(t.Context())
	if first := c.wait(missing); first.Installed || first.Detail != about {
		t.Errorf("there must be the line and no button: %+v", first)
	}
	c.press()
	if first := c.State().FirstStart; first.Text != missing {
		t.Errorf("got %+v", first)
	}
}

func TestFirstStartUsesTheServiceAndConnects(t *testing.T) {
	if _, err := exec.LookPath("syncthing"); err != nil || testing.Short() {
		t.Skip("needs a syncthing binary")
	}
	world, err := fixture.Start(t.Context(), filepath.Join(t.TempDir(), "world"), 18630)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(world.Stop)
	c := newComputer(t)
	c.install("syncthing", "")
	// The stand-in service leaves the configuration of a running daemon.
	state := filepath.Join(c.home, ".local/state/syncthing")
	c.install("systemctl", "[ $2 = start ] || exit 0; (/bin/sleep 1; /bin/mkdir -p '"+state+
		"'; /bin/cp '"+world.Laptop.ConfigPath()+"' '"+state+"') >/dev/null 2>&1 &")
	go c.Session.Run(t.Context())
	if first := c.wait(never); first.Detail != about || !first.Installed {
		t.Errorf("got %+v", first)
	}
	time.Sleep(3 * retryDelay)
	if calls := c.called(); calls != "" {
		t.Fatalf("nothing may start by itself: %s", calls)
	}
	c.press()
	if first := c.State().FirstStart; first.Text != starting || first.Detail != about || !first.Starting {
		t.Errorf("got %+v", first)
	}
	c.press() // a second press must not start it twice
	c.wait("")
	deadline := time.Now().Add(10 * time.Second)
	for !c.State().Connection.Online && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if state := c.State(); !state.Connection.Online || state.Self.Name != "laptop" {
		t.Errorf("not connected: %+v", state.Connection)
	}
	want := "systemctl --user cat syncthing.service\nsystemctl --user start syncthing.service\n"
	if calls := c.called(); calls != want {
		t.Errorf("calls:\n%swant:\n%s", calls, want)
	}
}

func TestFirstStartWithoutServiceFails(t *testing.T) {
	c := newComputer(t)
	c.install("systemctl", "exit 1")
	c.install("syncthing", "exit 1")
	go c.Session.Run(t.Context())
	c.wait(never)
	c.press()
	if first := c.wait(failed); first.Detail != "It stopped right away." || !first.Installed || first.Starting {
		t.Errorf("got %+v", first)
	}
	if calls := c.called(); !strings.HasSuffix(calls, "\nsyncthing serve --no-browser\n") {
		t.Errorf("calls:\n%s", calls)
	}
}

func TestServiceRefusesOrStaysSilent(t *testing.T) {
	c := newComputer(t)
	c.install("syncthing", "")
	c.install("systemctl", "[ $2 = start ] || exit 0; echo 'Unit is masked.'; exit 1")
	go c.Session.Run(t.Context())
	c.wait(never)
	c.press()
	if first := c.wait(failed); first.Detail != "Unit is masked." {
		t.Errorf("got %+v", first)
	}

	c.install("systemctl", "")
	defer func(before time.Duration) { startTimeout = before }(startTimeout)
	startTimeout = 1500 * time.Millisecond
	c.press()
	c.wait(starting)
	if first := c.wait(failed); first.Detail != "It did not answer in time." {
		t.Errorf("got %+v", first)
	}
}

func TestAnAddressOfTheUsersIsNoFirstStart(t *testing.T) {
	c := newComputer(t)
	c.install("syncthing", "")
	c.ConfigPath = filepath.Join(c.home, "missing.xml")
	go c.Session.Run(t.Context())
	time.Sleep(2 * retryDelay)
	if state := c.State(); state.FirstStart.Text != "" || state.Connection.Error == "" {
		t.Errorf("got %+v", state)
	}
}
