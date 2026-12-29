// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

//go:build models

package verification

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TLC checks a model in every state it can reach. It needs Java 11 or later.
const (
	tlcURL = "https://github.com/tlaplus/tlaplus/releases/download/v1.7.4/tla2tools.jar"
	tlcSum = "936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88"
)

// TestModels checks the rules of every model. It also checks that each planted
// mistake breaks its rule, because a rule that cannot fail says nothing, and
// that each known exception is still one.
func TestModels(t *testing.T) {
	jar := tlc(t)
	for _, model := range models {
		config := read(t, filepath.Join("models", model.name+".cfg"))
		t.Run(model.name, func(t *testing.T) {
			t.Parallel()
			if broken := check(t, jar, model.name, config); broken != "" {
				t.Errorf("%s; read the path with the statechart skill", broken)
			}
		})
		proven := slices.Concat(slices.Collect(maps.Values(model.mistakes)), slices.Collect(maps.Values(model.known)))
		for _, rule := range regexp.MustCompile(`G\d+_\w+`).FindAllString(config, -1) {
			if !slices.Contains(proven, rule) {
				t.Errorf("%s: nothing shows that %s can break", model.name, rule)
			}
		}
		breaks := func(what, rule, changed string) {
			t.Run(model.name+"/"+what, func(t *testing.T) {
				t.Parallel()
				if changed == config {
					t.Fatalf("%s.cfg does not know %s", model.name, what)
				}
				if broken := check(t, jar, model.name, only(rule, changed)); broken == "" {
					t.Errorf("does not break %s", rule)
				}
			})
		}
		for mistake, rule := range model.mistakes {
			breaks(mistake, rule, strings.Replace(config, `Mistake = "none"`, `Mistake = "`+mistake+`"`, 1))
		}
		for exception, rule := range model.known {
			breaks("without "+exception, rule, regexp.MustCompile(`"`+exception+`"(, )?`).ReplaceAllString(config, ""))
		}
	}
}

// only leaves one rule in a configuration, so that nothing else can break.
func only(rule, config string) string {
	settings, _, _ := strings.Cut(config, "INVARIANTS")
	_, properties, _ := strings.Cut(config, "PROPERTIES")
	kind := "INVARIANT "
	if strings.Contains(properties, rule) {
		kind = "PROPERTY "
	}
	return regexp.MustCompile(`, }`).ReplaceAllString(settings, "}") + kind + rule + "\n"
}

// check runs one model and returns what breaks, or "" when all rules hold.
func check(t *testing.T, jar, name, config string) string {
	t.Helper()
	directory := t.TempDir()
	module := read(t, filepath.Join("models", name+".tla"))
	for file, text := range map[string]string{name + ".tla": module, name + ".cfg": config} {
		if err := os.WriteFile(filepath.Join(directory, file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// TLC unpacks its library under a fixed name, so every run needs its own
	// temporary directory.
	command := exec.CommandContext(t.Context(), "java", "-Djava.io.tmpdir="+directory, "-XX:+UseSerialGC", "-Xmx600m",
		"-cp", jar, "tlc2.TLC", "-workers", "1", name)
	command.Dir = directory
	output, _ := command.CombinedOutput() // a broken rule is an error, too
	broken := regexp.MustCompile(`Invariant \w+ is violated|Action property .* is violated|Temporal properties were violated`)
	if found := broken.Find(output); found != nil {
		return string(found)
	}
	if !strings.Contains(string(output), "No error has been found") {
		t.Fatalf("TLC did not finish:\n%s", output)
	}
	return ""
}

// tlc returns the pinned checker, fetched once into the user's cache.
func tlc(t *testing.T) string {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	jar := filepath.Join(cache, "syncshell-gui-models", "tla2tools-1.7.4.jar")
	pinned := func(text []byte) bool {
		sum := sha256.Sum256(text)
		return hex.EncodeToString(sum[:]) == tlcSum
	}
	if text, err := os.ReadFile(jar); err == nil && pinned(text) {
		return jar
	}
	response, err := http.Get(tlcURL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !pinned(text) {
		t.Fatalf("%s is not the pinned TLC", tlcURL)
	}
	// Renamed when complete, as another run may read it.
	part := filepath.Join(filepath.Dir(jar), "part-"+strconv.Itoa(os.Getpid()))
	if err := errors.Join(os.MkdirAll(filepath.Dir(jar), 0o700), os.WriteFile(part, text, 0o600), os.Rename(part, jar)); err != nil {
		t.Fatal(err)
	}
	return jar
}
