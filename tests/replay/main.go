// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

// Command replay shows the page of the Wails app without a core: it always gives
// the same recorded answers. So two pictures differ only if the page does.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/syncshell/syncshell-gui/core/session"
)

// What moves by itself would make each picture a matter of luck.
const still = "*, *::before, *::after, ::backdrop { animation: none !important; transition: none !important; " +
	"caret-color: transparent !important; scrollbar-width: none !important; }"

// World is everything the page can learn. Asks has the answers by question.
type World struct {
	State json.RawMessage            `json:"state"`
	Asks  map[string]json.RawMessage `json:"asks"`
}

// Service has the same methods as the one of the app.
type Service struct {
	mu     sync.Mutex
	world  World
	real   *session.Session // only while recording
	record string
}

// Answer is what Ask returns: an answer, or why there is none.
type Answer struct {
	Value any    `json:"value"`
	Error string `json:"error"`
}

// ServiceStartup starts the core, but only for a recording.
func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if s.real != nil {
		go s.real.Run(ctx)
	}
	return nil
}

// State returns the state of the recording.
func (s *Service) State() any {
	if s.real != nil {
		return s.real.State()
	}
	return s.world.State
}

// Do does nothing when it replays.
func (s *Service) Do(ctx context.Context, action string, args json.RawMessage) string {
	fmt.Println("do", action, string(args))
	if s.real != nil {
		if err := s.real.Do(ctx, action, args); err != nil {
			return err.Error()
		}
	}
	return ""
}

// Ask gives the recorded answer.
func (s *Service) Ask(ctx context.Context, name string, args json.RawMessage) Answer {
	key := name + " " + string(args)
	if s.real == nil {
		if value, ok := s.world.Asks[key]; ok {
			return Answer{Value: value}
		}
		fmt.Println("not recorded:", key)
		return Answer{Error: "not recorded: " + key}
	}
	value, err := s.real.Ask(ctx, name, args)
	if err != nil {
		return Answer{Error: err.Error()}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.world.Asks[key], err = json.Marshal(value); err != nil {
		return Answer{Error: err.Error()}
	}
	s.save()
	return Answer{Value: value}
}

func (s *Service) save() {
	s.world.State, _ = json.Marshal(s.real.State())
	data, _ := json.MarshalIndent(s.world, "", " ")
	if err := os.WriteFile(s.record, data, 0o600); err != nil {
		log.Fatal(err)
	}
}

func main() {
	dist := flag.String("dist", "wails/frontend/dist", "the built page")
	config := flag.String("config", "", "record from the Syncthing of this config.xml")
	file := flag.String("world", "world.json", "the recording")
	flag.Parse()
	service := &Service{record: *file, world: World{Asks: map[string]json.RawMessage{}}}
	var app *application.App
	if *config != "" {
		service.real = &session.Session{ConfigPath: *config, Version: "dev",
			OnState: func(state session.State) { app.Event.Emit("state", state) }}
	} else {
		data, err := os.ReadFile(*file)
		if err == nil {
			err = json.Unmarshal(data, &service.world)
		}
		if err != nil {
			log.Fatal(err)
		}
	}
	app = application.New(application.Options{
		Name:     "Syncshell",
		Services: []application.Service{application.NewService(service)},
		Assets:   application.AssetOptions{Handler: application.BundledAssetFileServer(os.DirFS(*dist))},
		Linux:    application.LinuxOptions{ApplicationID: "io.syncshell.desktop.replay"},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Syncshell", Width: 1080, Height: 680, MinWidth: 860, MinHeight: 480, URL: "/", CSS: still, Linux: application.LinuxWindow{WebviewGpuPolicy: application.WebviewGpuPolicyNever},
	})
	if service.real != nil {
		go func() {
			for range time.Tick(time.Second) {
				service.mu.Lock()
				service.save()
				service.mu.Unlock()
			}
		}()
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
