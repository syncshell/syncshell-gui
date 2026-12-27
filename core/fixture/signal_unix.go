// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package fixture

import (
	"os"
	"syscall"
)

// Freeze stops the process without closing its sockets; Thaw continues it.
func (d *Daemon) Freeze() error { return d.process.Process.Signal(syscall.SIGSTOP) }

// Thaw continues a frozen daemon.
func (d *Daemon) Thaw() error { return d.process.Process.Signal(syscall.SIGCONT) }

func (d *Daemon) interrupt() {
	_ = d.Thaw() // a frozen process would never end
	_ = d.process.Process.Signal(os.Interrupt)
}
