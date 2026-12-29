// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

// Command core serves one session over JSON lines, without a window. The budget
// counts with it what the core gives to the page. It ends when its input ends.
//
//	in:  {"id":"1","action":"folder.pause","args":{"id":"docs","paused":true}}
//	out: {"type":"state","state":{...}}
//	out: {"type":"result","id":"1"} with an "error" text if it failed
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"
	"sync"

	"github.com/syncshell/syncshell-gui/core/session"
)

type request struct {
	ID     string          `json:"id"`
	Action string          `json:"action"`
	Args   json.RawMessage `json:"args"`
}

type reply struct {
	Type  string         `json:"type"`
	State *session.State `json:"state,omitempty"`
	ID    string         `json:"id,omitempty"`
	Error string         `json:"error,omitempty"`
}

func main() {
	config := flag.String("config", "", "Syncthing config.xml, default: the local Syncthing")
	readOnly := flag.Bool("read-only", false, "refuse every change")
	flag.Parse()

	var mu sync.Mutex
	encoder := json.NewEncoder(os.Stdout)
	send := func(message reply) {
		mu.Lock()
		defer mu.Unlock()
		if err := encoder.Encode(message); err != nil {
			os.Exit(1) // the front end is gone
		}
	}
	s := &session.Session{
		ConfigPath: *config, ReadOnly: *readOnly,
		OnState: func(state session.State) { send(reply{Type: "state", State: &state}) },
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)

	lines := bufio.NewScanner(os.Stdin)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var in request
		if err := json.Unmarshal(lines.Bytes(), &in); err != nil {
			log.Fatalf("invalid request: %v", err)
		}
		go func() {
			result := reply{Type: "result", ID: in.ID}
			if err := s.Do(ctx, in.Action, in.Args); err != nil {
				result.Error = err.Error()
			}
			send(result)
		}()
	}
}
