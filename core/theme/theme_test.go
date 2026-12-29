// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package theme

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const nord = "mode = \"dark\"\naccent = \"#81a1c1\"\nmuted = \"#4c566a\"\nbackground = \"#2e3440\"\n" +
	"dark_background = \"#222730\"\nforeground = \"#d8dee9\"\nred = \"#bf616a\"\nyellow = \"#ebcb8b\"\n" +
	"green = \"#a3be8c\"\ncyan = \"#88c0d0\"\n"

func value(t *testing.T, color string) rgb {
	t.Helper()
	var c rgb
	for i := range c {
		c[i] = float64(digit(color[1+2*i])*16 + digit(color[2+2*i]))
	}
	return c
}

func digit(letter byte) int {
	if letter >= 'a' {
		return int(letter-'a') + 10
	}
	return int(letter - '0')
}

func readableOrFail(t *testing.T, name string, theme *Theme) {
	t.Helper()
	bg := value(t, theme.Bg)
	limit := min(readable, value(t, theme.Text).contrast(bg)) - 0.05
	for role, color := range map[string]string{"muted": theme.Muted, "success": theme.Success,
		"warning": theme.Warning, "error": theme.Error, "info": theme.Info} {
		if got := value(t, color).contrast(bg); got < limit {
			t.Errorf("%s: %s %s has a contrast of %.1f", name, role, color, got)
		}
	}
	if got := value(t, theme.OnAccent).contrast(value(t, theme.Accent)); got < readable {
		t.Errorf("%s: words on the accent have a contrast of %.1f", name, got)
	}
}

func TestThePlainBackgroundsAreThoseOfThePage(t *testing.T) {
	var tokens map[string]map[string]string
	source, err := os.ReadFile("../../design/tokens.json")
	if err != nil || json.Unmarshal(source, &tokens) != nil || len(tokens) != len(Plain) {
		t.Fatal(err)
	}
	for name, colors := range tokens {
		if Plain[name] != colors["bg"] {
			t.Errorf("%s: %s instead of %s", name, Plain[name], colors["bg"])
		}
	}
}

func TestColorsAreReadable(t *testing.T) {
	theme := parse(nord)
	if !theme.Dark || theme.Bg != "#2e3440" || theme.Text != "#d8dee9" || theme.Success != "#a3be8c" || theme.Side != "#222730" {
		t.Errorf("theme = %+v", theme)
	}
	readableOrFail(t, "nord", theme)
	readableOrFail(t, "numbers", parse("color0 = \"#ffffff\"\ncolor7 = \"#222222\"\ncolor3 = \"#ffee88\"\n"))
	if parse("background = \"#2e34") != nil {
		t.Error("half a file is no theme")
	}
	// On an Omarchy computer: all themes it brings along.
	files, _ := filepath.Glob("/usr/share/omarchy/themes/*/colors.toml")
	for _, file := range files {
		source, _ := os.ReadFile(file)
		name := filepath.Base(filepath.Dir(file))
		if theme := parse(string(source)); theme == nil {
			t.Errorf("%s: not understood", name)
		} else {
			readableOrFail(t, name, theme)
		}
	}
}

func TestFollowsASwitch(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	write := func(text string) {
		t.Helper()
		// As Omarchy does it: the directory goes and comes back.
		_ = os.RemoveAll(filepath.Dir(path()))
		if err := os.MkdirAll(filepath.Dir(path()), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path(), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	seen := make(chan *Theme, 9)
	go Follow(t.Context().Done(), func(theme *Theme) { seen <- theme })
	next := func(bg string) {
		t.Helper()
		select {
		case theme := <-seen:
			if theme.Bg != bg {
				t.Errorf("background = %s, want %s", theme.Bg, bg)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no theme")
		}
	}
	write(nord)
	next("#2e3440")
	write("background = \"#ffffff\"\nforeground = \"#111111\"\n")
	next("#ffffff")
}
