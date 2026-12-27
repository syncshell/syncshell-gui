// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

package session

import (
	"os/exec"
	"syscall"
)

// detach lets the program outlive this app, and keeps its console away.
func detach(command *exec.Cmd) {
	const detachedProcess = 0x00000008
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess}
}

// rawCommand passes a line as it is, because cmd.exe has its own rules for
// quotes, and hides the console of cmd.exe itself.
func rawCommand(command *exec.Cmd, line string) {
	const noWindow = 0x08000000
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: line, CreationFlags: noWindow}
}
