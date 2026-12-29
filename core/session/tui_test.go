// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

//go:build linux

package session

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/syncshell/syncshell-gui/core/theme"
)

func install(t *testing.T, path, script string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestOpenTUI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	bin, seen := filepath.Join(home, "bin"), filepath.Join(home, "seen")
	t.Setenv("PATH", bin)
	started := func(want string) {
		t.Helper()
		for range 100 {
			if text, err := os.ReadFile(seen); err == nil && strings.TrimSpace(string(text)) == want {
				_ = os.Remove(seen)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		text, _ := os.ReadFile(seen)
		t.Fatalf("started %q, want %q", text, want)
	}
	fails := func(err error, why string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("error = %v, want %q", err, why)
		}
	}
	fails(openTUI(defaultTUI, "", ""), "syncshell-tui was not found")
	local := filepath.Join(home, ".local/bin/syncshell-tui") // not in PATH
	install(t, local, "")
	fails(openTUI(defaultTUI, "", ""), "No terminal was found")
	install(t, filepath.Join(bin, "xdg-terminal-exec"), `for one; do printf '[%s]' "$one"; done > "$HOME/seen"`)
	if err := openTUI(defaultTUI, "/a b/config.xml", "ID"); err != nil {
		t.Fatal(err)
	}
	started("[" + local + "][-config][/a b/config.xml][-expected-device-id][ID]")

	// The app's own settings are no change to Syncthing.
	s := &Session{ReadOnly: true}
	save := func(values string) error { return s.Do(t.Context(), "app.settings", []byte(`{"values":`+values+`}`)) }
	if err := save(`{"language":"de"}`); err != nil || s.State().Language != "de" || readSettings().Language != "de" {
		t.Errorf("language: %q, %v", s.State().Language, err)
	}
	s.paint(&theme.Theme{Bg: "#2e3440"})
	for _, one := range []struct{ value, kept string }{{"light", "light"}, {"pink", "light"}, {"dark", "dark"}, {"", ""}} {
		err := save(`{"appearance":"` + one.value + `"}`)
		if state := s.State(); err != nil || state.Appearance != one.kept || Appearance() != one.kept || (state.Theme == nil) != (one.kept != "") {
			t.Errorf("appearance %q: %q, theme %v, %v", one.value, state.Appearance, state.Theme, err)
		}
	}
	spaced := filepath.Join(home, "my tools", "other tui")
	install(t, spaced, "")
	for _, one := range []struct{ typed, opens string }{
		{"~/my tools/other tui", "[" + spaced + "]"},
		{`\"` + spaced + `\" --flag 'x y'`, "[" + spaced + "][--flag][x y]"},
	} {
		if err := save(`{"tui":" ` + one.typed + ` "}`); err != nil {
			t.Fatal(err)
		}
		if err := s.Do(t.Context(), "open-tui", nil); err != nil {
			t.Fatal(err)
		}
		started(one.opens)
	}
	kept := s.State().TUI
	if readSettings().TUI != kept {
		t.Errorf("state %q, file %q", kept, readSettings().TUI)
	}
	plain := filepath.Join(home, "note.txt")
	_ = os.WriteFile(plain, nil, 0o600)
	fails(save(`{"tui":"/nowhere/tui"}`), "There is no file")
	fails(save(`{"tui":"nonsense"}`), "nonsense was not found")
	fails(save(`{"tui":"`+home+`"}`), "directory")
	fails(save(`{"tui":"`+plain+`"}`), "not a program")
	fails(save(`{"tui":"./tui.go"}`), "Enter the full path")
	if s.State().TUI != kept {
		t.Errorf("a wrong command was kept: %q", s.State().TUI)
	}
	if err := save(`{"tui":""}`); err != nil || s.State().TUI != "" || readSettings().TUI != "" {
		t.Errorf("empty: %v, %q", err, s.State().TUI)
	}
	if found := check(t.Context(), State{}, Question{ID: "tui", Text: "stui"}); found.Error == "" || len(found.Found) != 1 {
		t.Errorf("check = %+v", found)
	}
}

func TestOpenAnotherWebUI(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	page := httptest.NewTLSServer(http.NotFoundHandler()) // signs its own certificate, as Syncthing does
	defer page.Close()
	s := &Session{settings: readSettings()}
	s.publish(State{Connection: Connection{WebURL: "http://127.0.0.1:8384"}}, nil)
	is := func(want string) {
		t.Helper()
		if s.State().WebUI != want {
			t.Errorf("web ui = %q, want %q", s.State().WebUI, want)
		}
	}
	is("http://127.0.0.1:8384")
	save := func(address string) error { return s.saveSettings(t.Context(), map[string]any{"webUI": address}) }
	for _, wrong := range []string{"file:///etc/passwd", "javascript://x", "http://", "127.0.0.1:1"} {
		if err := save(wrong); err == nil {
			t.Errorf("%q was taken", wrong)
		}
	}
	is("http://127.0.0.1:8384")
	if err := save(page.URL + "/"); err != nil {
		t.Fatal(err)
	}
	is(page.URL)
	if err := save(""); err != nil {
		t.Fatal(err)
	}
	is("")
	if again := readSettings(); again.webUI("x") != "" {
		t.Errorf("settings = %+v", again)
	}
	// The address of Syncthing itself is no choice of its own: it follows.
	s.publish(State{Connection: Connection{WebURL: page.URL}}, nil)
	if err := save(page.URL); err != nil {
		t.Fatal(err)
	}
	s.publish(State{Connection: Connection{WebURL: "https://127.0.0.1:9"}}, nil)
	is("https://127.0.0.1:9")
}

// These run elsewhere; here, only the lines are checked.
func TestTerminalLinesOfOtherSystems(t *testing.T) {
	words := []string{`C:\Program Files\a & b\tui.exe`, "-config", `C:\x y\config.xml`}
	if got := windowsLine(words); got != `cmd.exe /c start "Syncshell" "C:\Program Files\a & b\tui.exe" "-config" "C:\x y\config.xml"` {
		t.Errorf("windows: %s", got)
	}
	if got := macScript([]string{"/a b/it's", "x"}); !strings.HasSuffix(got, "\nexec '/a b/it'\\''s' 'x'\n") {
		t.Errorf("macos: %s", got)
	}
}

func TestLanguagesOfTheSystem(t *testing.T) {
	for _, one := range []struct{ all, messages, lang, language, want string }{
		{"", "", "de_DE.UTF-8", "", "de_DE"},
		{"", "fr_CH.UTF-8", "de_DE.UTF-8", "", "fr_CH"},
		{"", "", "ca_ES@valencia", "ca:es:en", "ca es en"},
		{"C", "de_DE.UTF-8", "de_DE.UTF-8", "de", ""},
		{"", "", "C.UTF-8", "", ""},
		{"", "", "", "", ""},
	} {
		t.Setenv("LC_ALL", one.all)
		t.Setenv("LC_MESSAGES", one.messages)
		t.Setenv("LANG", one.lang)
		t.Setenv("LANGUAGE", one.language)
		if got := strings.Join(systemLanguages(), " "); got != one.want {
			t.Errorf("%v: %q", one, got)
		}
	}
}

func TestOpenAFile(t *testing.T) {
	root := t.TempDir()
	seen := filepath.Join(root, "seen")
	t.Setenv("PATH", filepath.Join(root, "bin")+":/bin")
	t.Setenv("SEEN", seen)
	for name, script := range map[string]string{
		"bin/gio":      `case "$2" in *.txt) echo "gio $*" >> "$SEEN";; *) exit 2;; esac`,
		"bin/xdg-open": `echo "xdg-open $*" >> "$SEEN"`,
		"f/note.txt":   "", "f/index": "", "f/app.desktop": "", "f/sub/x": "",
	} {
		path := filepath.Join(root, name)
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	folder := filepath.Join(root, "f")
	state := State{Folders: []Folder{{ID: "f", Path: folder}, {ID: "file", Path: folder + "/index"}}}
	for _, one := range []struct{ path, opened, says string }{
		{"", "xdg-open " + folder, ""},
		{"note.txt", "gio open " + folder + "/note.txt", ""},
		{"index", "xdg-open " + folder, "No program is set"}, // never to a browser
		{"app.desktop", "xdg-open " + folder, ""},            // never as a program
		{"dir note.txt", "xdg-open " + folder, ""},           // a directory was meant, and it was one
		{"dir sub", "xdg-open " + folder + "/sub", ""},
		{"dir file", "xdg-open " + folder, ""}, // the folder itself is a file now
	} {
		path, dir := strings.CutPrefix(one.path, "dir ")
		q := Question{ID: "f", Path: path, Dir: dir}
		if path == "file" {
			q.ID, q.Path = "file", ""
		}
		err := open(state, q)
		if (err == nil) != (one.says == "") || err != nil && !strings.Contains(err.Error(), one.says) {
			t.Errorf("%q: %v", one.path, err)
		}
		var text []byte
		for range 100 {
			if text, _ = os.ReadFile(seen); len(text) > 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if strings.TrimSpace(string(text)) != one.opened {
			t.Errorf("%q: %q, want %q", one.path, text, one.opened)
		}
		_ = os.Remove(seen)
	}
}
