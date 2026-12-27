// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package session

import (
	"os/exec"
	"syscall"
)

// detach lets the program outlive this app.
func detach(command *exec.Cmd) { command.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// rawCommand is only for Windows.
func rawCommand(*exec.Cmd, string) {}
