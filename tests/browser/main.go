// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

// Command browser serves the page of the app to a browser, with the real core
// and throwaway Syncthings behind it. Random use needs a browser it can drive,
// which the window of the app is not.
//
// It changes things on its own meanwhile, as other people and programs do. What
// would end the run or start programs on this computer does nothing.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/syncshell/syncshell-gui/core/fixture"
	"github.com/syncshell/syncshell-gui/core/session"
)

type request struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

type reply struct {
	Value any    `json:"value,omitempty"`
	Error string `json:"error"`
}

// blocked are the actions that would end the run or leave it.
var blocked = []string{"syncthing.shutdown", "syncthing.restart", "open-webui", "open-tui", "open-page", "app.settings"}

func main() {
	page := flag.String("page", "", "the built page")
	address := flag.String("address", "127.0.0.1:18990", "")
	root := flag.String("root", "", "a new directory for the Syncthings")
	quiet := flag.Bool("quiet", false, "change nothing on its own")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	world, err := fixture.Start(ctx, *root, 18950)
	if err != nil {
		log.Fatal(err)
	}
	defer world.Stop()

	var mu sync.Mutex
	var last session.State
	news := make(chan struct{})
	s := &session.Session{ConfigPath: world.Laptop.ConfigPath(), OnState: func(state session.State) {
		mu.Lock()
		defer mu.Unlock()
		last = state
		close(news)
		news = make(chan struct{})
	}}
	go s.Run(ctx)
	if !*quiet {
		go others(ctx, world)
	}

	http.Handle("/", http.FileServer(http.Dir(*page)))
	http.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for {
			mu.Lock()
			state, more := last, news
			mu.Unlock()
			text, _ := json.Marshal(state)
			fmt.Fprintf(w, "data: %s\n\n", text)
			w.(http.Flusher).Flush()
			select {
			case <-more:
			case <-r.Context().Done():
				return
			}
		}
	})
	answer := func(run func(context.Context, request) reply) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var in request
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(run(r.Context(), in))
		}
	}
	// What the run really did, so that nothing is left out unnoticed.
	used := map[string]int{}
	count := func(name string) {
		mu.Lock()
		defer mu.Unlock()
		used[name]++
	}
	http.HandleFunc("/used", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(w).Encode(used)
	})
	http.HandleFunc("/do", answer(func(ctx context.Context, in request) reply {
		if slices.Contains(blocked, in.Name) || in.Name == "config.patch" && opens(in.Args) {
			count("blocked: " + in.Name)
			return reply{}
		}
		count(in.Name)
		if err := s.Do(ctx, in.Name, in.Args); err != nil {
			return reply{Error: err.Error()}
		}
		return reply{}
	}))
	http.HandleFunc("/ask", answer(func(ctx context.Context, in request) reply {
		count("ask: " + in.Name)
		if in.Name == "files.open" {
			return reply{}
		}
		value, err := s.Ask(ctx, in.Name, in.Args)
		if err != nil {
			return reply{Error: err.Error()}
		}
		return reply{Value: value}
	}))
	// What Syncthing has and had in the last seconds, past the code under test.
	var truths []truth
	go func() {
		for ctx.Err() == nil {
			if names, err := foldersOf(ctx, world.Laptop); err == nil {
				mu.Lock()
				if last := len(truths) - 1; last >= 0 && slices.Equal(truths[last].Names, names) {
					truths[last].until = time.Now()
				} else {
					truths = append(truths, truth{names, time.Now()})
				}
				truths = slices.DeleteFunc(truths, func(one truth) bool { return time.Since(one.until) > 8*time.Second })
				mu.Unlock()
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
	http.HandleFunc("/truth", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(w).Encode(truths)
	})
	server := &http.Server{Addr: *address}
	go func() { <-ctx.Done(); _ = server.Close() }()
	fmt.Println("ready")
	if err := server.ListenAndServe(); ctx.Err() == nil {
		log.Print(err)
	}
}

// truth is a list of folders as Syncthing had it until then.
type truth struct {
	Names []string
	until time.Time
}

func foldersOf(ctx context.Context, laptop *fixture.Daemon) ([]string, error) {
	var folders []struct {
		ID, Label string
		Paused    bool
	}
	if err := laptop.API(ctx, "GET", "config/folders", nil, &folders); err != nil {
		return nil, err
	}
	names := []string{}
	for _, folder := range folders {
		name := cmp.Or(strings.TrimSpace(folder.Label), folder.ID)
		if folder.Paused {
			name += " Paused"
		}
		names = append(names, name)
	}
	return names, nil
}

// opens tells whether a change would lock the test out, let Syncthing talk to
// the world, or stop it for lack of space.
func opens(args json.RawMessage) bool {
	text := string(args)
	return strings.Contains(text, `"id":"gui"`) || strings.Contains(text, `"id":"ldap"`) || strings.Contains(text, "listenAddresses") ||
		strings.Contains(text, "nnounce") || strings.Contains(text, "relays") || strings.Contains(text, "nat") ||
		strings.Contains(text, "minHomeDiskFree") || strings.Contains(text, "crash")
}

// others renames, pauses, adds and removes folders, writes files, and lets
// Syncthing freeze for a moment.
func others(ctx context.Context, world *fixture.World) {
	number, freezes := 0, 0
	added := []string{}
	do := func(method, path string, body any) { _ = world.Laptop.API(ctx, method, path, body, nil) }
	var server map[string]any
	_ = world.Laptop.API(ctx, "GET", "config/devices/"+world.Server.ID, nil, &server)
	for ctx.Err() == nil {
		time.Sleep(time.Duration(1000+rand.IntN(4000)) * time.Millisecond)
		if number++; number%4 == 0 { // or there is nothing left to do with devices
			do("POST", "config/devices", server)
		}
		switch rand.IntN(11) {
		case 0:
			do("PATCH", "config/folders/documents", map[string]any{"label": fmt.Sprint("Theirs ", number)})
		case 1, 2:
			do("PATCH", "config/folders/documents", map[string]any{"paused": number%2 == 0})
		case 3, 10:
			if len(added) < 6 {
				id := fmt.Sprint("added-", number)
				path := filepath.Join(world.Laptop.Root, id)
				if world.Laptop.AddFolder(ctx, id, fmt.Sprint("Added ", number), path, world.Server) == nil {
					added = append(added, id)
				}
			}
		case 4, 9:
			if len(added) > 0 {
				do("DELETE", "config/folders/"+added[0], nil)
				added = added[1:]
			}
		case 5:
			_ = os.WriteFile(filepath.Join(world.Server.Files(), fmt.Sprint("file-", number%20, ".txt")), []byte(fmt.Sprint(number)), 0o600)
			_ = world.Server.API(ctx, "POST", "db/scan?folder=documents", nil, nil)
		case 6:
			do("PATCH", "config/folders/documents", map[string]any{"type": []string{"sendreceive", "sendonly", "receiveonly"}[number%3]})
		case 7:
			do("POST", "system/error", fmt.Sprint("trouble ", number))
		case 8:
			if world.Laptop.Freeze() == nil {
				// Every third one is long enough to lose the connection.
				time.Sleep(time.Duration(rand.IntN(2500)+max(0, 1-freezes%3)*9000) * time.Millisecond)
				freezes++
				_ = world.Laptop.Thaw()
			}
		}
	}
}
