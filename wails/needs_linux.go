// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

//go:build linux && purego

package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/ebitengine/purego"
)

// A shipped build has no package that brings along what it needs. Started by a
// button, its words on the terminal reach nobody, so the desktop says it, too.
// The Omarchy plugin relies on this message and on the exit code.
func init() {
	needs = func() {
		if _, err := purego.Dlopen("libwebkitgtk-6.0.so.4", purego.RTLD_LAZY); err == nil {
			return
		}
		text := "Install WebKitGTK 6 first. The package is called webkitgtk-6.0 on Arch, libwebkitgtk-6.0-4 on Debian and Ubuntu."
		if _, err := exec.LookPath("omarchy"); err == nil {
			text = "Install WebKitGTK 6 first: omarchy pkg add webkitgtk-6.0"
		}
		fmt.Fprintln(os.Stderr, "syncshell-gui: "+text)
		_ = exec.Command("notify-send", "Syncshell GUI cannot start", text).Run()
		os.Exit(3)
	}
}
