// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

package session

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/syncshell/syncshell-gui/core/syncthing"
)

// startTimeout is how long a first start may take until Syncthing answers.
var startTimeout = 30 * time.Second

const about = "Syncthing syncs your folders in the background. Syncshell shows and controls it."

// firstStart says what to show after a failed connection. Only a Syncthing
// that never ran on this computer counts, not one that is stopped.
func (s *Session) firstStart(err error) FirstStart {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started.IsZero() {
		if time.Since(s.started) < startTimeout {
			return FirstStart{Text: "Starting Syncthing...", Detail: about, Installed: true, Starting: true}
		}
		s.started, s.failure = time.Time{}, "It did not answer in time."
	}
	if s.ConfigPath != "" || !errors.Is(err, syncthing.ErrNeverRan) {
		return FirstStart{}
	}
	if _, err := exec.LookPath("syncthing"); err != nil {
		return FirstStart{Text: "Syncthing isn't installed on this computer.", Detail: about}
	}
	if s.failure != "" {
		return FirstStart{Text: "Syncthing couldn't be started.", Detail: s.failure, Installed: true}
	}
	return FirstStart{Text: "Syncthing isn't running on this computer yet.", Detail: about, Installed: true}
}

// startFirst starts Syncthing because the user asked for it. Run connects as
// soon as there is a configuration.
func (s *Session) startFirst() {
	s.mu.Lock()
	first := s.state.FirstStart
	if !first.Installed || first.Starting || !s.started.IsZero() {
		s.mu.Unlock()
		return
	}
	s.started, s.failure = time.Now(), ""
	s.mu.Unlock()
	s.showFirst()
	if err := startSyncthing(); err != nil {
		s.mu.Lock()
		s.started, s.failure = time.Time{}, err.Error()
		s.mu.Unlock()
		s.showFirst()
	}
}

func (s *Session) showFirst() {
	state := s.State()
	state.FirstStart = s.firstStart(syncthing.ErrNeverRan)
	s.publish(state, nil)
}

// startSyncthing uses the user's service where there is one. It does not turn
// on the start at login.
func startSyncthing() error {
	const unit = "syncthing.service"
	if runtime.GOOS == "linux" && exec.Command("systemctl", "--user", "cat", unit).Run() == nil {
		output, err := exec.Command("systemctl", "--user", "start", unit).CombinedOutput()
		if err != nil {
			first, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
			return errors.New(first)
		}
		return nil
	}
	command := exec.Command("syncthing", "serve", "--no-browser")
	detach(command)
	if err := command.Start(); err != nil {
		return err
	}
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	select {
	case <-ended:
		return errors.New("It stopped right away.")
	case <-time.After(2 * time.Second):
		return nil
	}
}
