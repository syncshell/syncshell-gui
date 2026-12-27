// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

// Command fixture runs the throwaway Syncthing world until it is interrupted.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/syncshell/syncshell-gui/core/fixture"
)

func main() {
	root := flag.String("root", filepath.Join(os.TempDir(), "syncshell-desktop-fixture"), "new directory")
	port := flag.Int("port", 18500, "first of six ports")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	world, err := fixture.Start(ctx, *root, *port)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(world.Laptop.ConfigPath())
	<-ctx.Done()
	world.Stop()
}
