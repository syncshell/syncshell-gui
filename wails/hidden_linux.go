// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package main

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

// WebKitGTK does not notice that its window is on another workspace. It goes on
// drawing for nobody and keeps what it drew: with many changes 400 MiB an hour.
// GTK knows since 4.12; with an older one, all stays as it was.
func init() {
	followHidden = func(window unsafe.Pointer, changed func(hidden bool)) {
		gtk, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY)
		if err != nil {
			return
		}
		isSuspended, err := purego.Dlsym(gtk, "gtk_window_is_suspended")
		if err != nil {
			return
		}
		connect, err := purego.Dlsym(gtk, "g_signal_connect_data")
		if err != nil {
			return
		}
		tell := func(window, _, _ uintptr) {
			suspended, _, _ := purego.SyscallN(isSuspended, window)
			changed(int32(suspended) != 0)
		}
		signal := []byte("notify::suspended\x00")
		purego.SyscallN(connect, uintptr(window), uintptr(unsafe.Pointer(&signal[0])), purego.NewCallback(tell), 0, 0, 0)
		tell(uintptr(window), 0, 0) // it may have opened out of sight
	}
}
