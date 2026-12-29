// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

// Command standin answers like a quiet Syncthing with many folders and writes
// down each request. Real ones answer differently each time, which is no good
// for counting. It proves nothing about how the app behaves with a real one.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const key = "standin"

type object = map[string]any

func device(number int) string { // valid enough for the app, which only compares
	part := fmt.Sprintf("%07d", number)
	return strings.Repeat(part+"-", 7) + part
}

func main() {
	folders := flag.Int("folders", 100, "")
	devices := flag.Int("devices", 3, "connected devices that share everything")
	late := flag.Duration("late", 0, "how long each answer takes")
	directory := flag.String("dir", "", "gets a config.xml and requests.log")
	flag.Parse()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	config := fmt.Sprintf(`<configuration version="51"><gui enabled="true" tls="false"><address>%s</address><apikey>%s</apikey></gui></configuration>`,
		listener.Addr(), key)
	if err := os.WriteFile(filepath.Join(*directory, "config.xml"), []byte(config), 0o600); err != nil {
		log.Fatal(err)
	}
	requests, err := os.Create(filepath.Join(*directory, "requests.log"))
	if err != nil {
		log.Fatal(err)
	}

	past := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	members, connections, seen := []object{{"deviceID": device(0)}}, object{}, object{}
	known := []object{{"deviceID": device(0), "name": "here"}}
	for number := 1; number <= *devices; number++ {
		id := device(number)
		members = append(members, object{"deviceID": id})
		known = append(known, object{"deviceID": id, "name": fmt.Sprintf("Device %d", number)})
		connections[id] = object{"connected": true, "address": "192.0.2.1:22000", "clientVersion": "v2.1.7", "at": past}
		seen[id] = object{"lastSeen": past}
	}
	all, stats := []object{}, object{}
	for number := range *folders {
		id := fmt.Sprintf("folder-%03d", number)
		all = append(all, object{"id": id, "label": fmt.Sprintf("Folder %03d", number), "path": "/srv/standin/" + id,
			"type": "sendreceive", "devices": members})
		stats[id] = object{"lastScan": past}
	}
	answers := map[string]any{
		"config":                  object{"folders": all, "devices": known, "defaults": object{"folder": object{"path": "~"}}},
		"system/status":           object{"myID": device(0), "tilde": "/home/standin", "pathSeparator": "/"},
		"system/connections":      object{"connections": connections, "total": object{"at": past}},
		"stats/folder":            stats,
		"stats/device":            seen,
		"cluster/pending/devices": object{}, "cluster/pending/folders": object{},
		"system/error":            object{"errors": nil},
		"config/restart-required": object{"requiresRestart": false},
		"events/disk":             []object{},
		"db/status":               object{"state": "idle", "globalFiles": 12, "globalBytes": 34567, "localFiles": 12, "localBytes": 34567},
		"db/completion":           object{"remoteState": "valid", "completion": 100, "globalBytes": 34567},
	}
	var mu sync.Mutex
	number := 0
	http.HandleFunc("/rest/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/rest/")
		mu.Lock()
		number++
		fmt.Fprintf(requests, "%d %.6f %s %s?%s\n", number, float64(time.Now().UnixNano())/1e9, r.Method, name, r.URL.RawQuery)
		mu.Unlock()
		if r.Header.Get("X-API-Key") != key {
			http.Error(w, "no key", http.StatusForbidden)
			return
		}
		time.Sleep(*late)
		if name == "events" { // nothing ever happens
			seconds, _ := strconv.Atoi(r.URL.Query().Get("timeout"))
			select {
			case <-time.After(time.Duration(seconds) * time.Second):
			case <-r.Context().Done():
			}
			fmt.Fprint(w, "[]")
			return
		}
		answer, ok := answers[name]
		if !ok || r.Method != http.MethodGet {
			http.Error(w, "the stand-in does not know this", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answer)
	})
	fmt.Println("ready")
	log.Fatal(http.Serve(listener, nil))
}
