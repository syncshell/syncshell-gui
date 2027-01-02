// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

// Command wails is the Wails front end. The core runs in this process.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"sync/atomic"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/syncshell/syncshell-gui/core/session"
	"github.com/syncshell/syncshell-gui/core/theme"
)

//go:embed all:frontend/dist
var assets embed.FS

// Service is what the page can call.
type Service struct{ session *session.Session }

// ServiceStartup follows Syncthing for as long as the app runs.
func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go s.session.Run(ctx)
	return nil
}

// State returns the latest state; later ones arrive as "state" events.
func (s *Service) State() session.State { return s.session.State() }

// Do runs a named action and returns why it failed, or "".
func (s *Service) Do(ctx context.Context, action string, args json.RawMessage) string {
	if err := s.session.Do(ctx, action, args); err != nil {
		return err.Error()
	}
	return ""
}

// Answer is what Ask returns: an answer, or why there is none.
type Answer struct {
	Value any    `json:"value"`
	Error string `json:"error"`
}

// Ask answers a question about what is not part of the state.
func (s *Service) Ask(ctx context.Context, name string, args json.RawMessage) Answer {
	value, err := s.session.Ask(ctx, name, args)
	if err != nil {
		return Answer{Error: err.Error()}
	}
	return Answer{Value: value}
}

var version = "dev" // set by a release build

var needs = func() {} // stops with a message if a library is missing

// followHidden tells whether anybody can see the window, now and after each change.
var followHidden = func(window unsafe.Pointer, changed func(hidden bool)) {}

func main() {
	config := flag.String("config", "", "Syncthing config.xml, default: the local Syncthing")
	readOnly := flag.Bool("read-only", false, "refuse every change")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	needs()

	var app *application.App
	var hidden atomic.Bool
	service := &Service{&session.Session{
		ConfigPath: *config, ReadOnly: *readOnly, Version: version,
		OnState: func(state session.State) {
			if !hidden.Load() { // the page asks for the newest one when it is seen again
				app.Event.Emit("state", state)
			}
		},
	}}
	app = application.New(application.Options{
		Name:     "Syncshell",
		Services: []application.Service{application.NewService(service)},
		Assets:   application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Mac:      application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Linux:    application.LinuxOptions{ApplicationID: "io.syncshell.desktop.wails"},
	})
	// The color of the window until the page is there, or it would flash white.
	var background application.RGBA
	look := session.Appearance()
	bg := theme.Plain[look]
	if colors := theme.Now(); colors != nil && bg == "" {
		bg = colors.Bg
	}
	if bg != "" {
		background.Alpha = 255
		_, _ = fmt.Sscanf(bg, "#%02x%02x%02x", &background.Red, &background.Green, &background.Blue)
	}
	// The bar at the top is the system's and only listens when a window opens.
	bar := map[string]application.Theme{"light": application.Light, "dark": application.Dark}[look]
	mac := map[string]application.MacAppearanceType{"light": application.NSAppearanceNameAqua, "dark": application.NSAppearanceNameDarkAqua}[look]
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Syncshell", Width: 1080, Height: 680, MinWidth: 860, MinHeight: 480,
		URL: "/?" + look, BackgroundColour: background,
		Windows: application.WindowsWindow{Theme: bar}, Mac: application.MacWindow{Appearance: mac},
	})
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		application.InvokeSync(func() {
			followHidden(window.NativeWindow(), func(now bool) {
				hidden.Store(now)
				app.Event.Emit("hidden", now)
			})
		})
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
