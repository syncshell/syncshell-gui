// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

package fixture

import "errors"

// Freeze is not possible on Windows.
func (d *Daemon) Freeze() error { return errors.ErrUnsupported }

// Thaw is not possible on Windows.
func (d *Daemon) Thaw() error { return errors.ErrUnsupported }

// Windows has no interrupt signal for another process.
func (d *Daemon) interrupt() { _ = d.process.Process.Kill() }
