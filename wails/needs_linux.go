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
func init() {
	needs = func() {
		if _, err := purego.Dlopen("libwebkitgtk-6.0.so.4", purego.RTLD_LAZY); err == nil {
			return
		}
		const text = "Install WebKitGTK 6 first. The package is called webkitgtk-6.0 on Arch and Omarchy, libwebkitgtk-6.0-4 on Debian and Ubuntu."
		fmt.Fprintln(os.Stderr, "syncshell-gui: "+text)
		_ = exec.Command("notify-send", "Syncshell GUI cannot start", text).Run()
		os.Exit(3)
	}
}
