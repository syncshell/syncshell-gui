// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/syncshell/syncshell-gui/core/syncthing"
)

const defaultTUI = "syncshell-tui"

// knownTUIs are offered if they are installed.
var knownTUIs = []string{defaultTUI, "stui", "synctui", "syncthingtui"}

// settings are those of the app itself, not of Syncthing. Empty means that the
// button is off.
type settings struct {
	TUI   string  `json:"tui"`             // the command that "Open TUI" starts
	WebUI *string `json:"webUI,omitempty"` // nil: where Syncthing has it

	Language   string `json:"language,omitempty"`   // empty: that of the system
	Appearance string `json:"appearance,omitempty"` // "light", "dark", or empty: as in the system
}

// Appearance is what the window needs to know before it opens.
func Appearance() string { return readSettings().Appearance }

func settingsPath() string {
	root, _ := os.UserConfigDir()
	return filepath.Join(root, "syncshell-gui", "settings.json")
}

func readSettings() settings {
	found := settings{TUI: defaultTUI}
	if source, err := os.ReadFile(settingsPath()); err == nil {
		_ = json.Unmarshal(source, &found)
	}
	return found
}

// systemLanguages are those of the environment, the best first, by the rules of
// gettext. WebKitGTK would always say English. macOS and Windows have none here,
// but their web views know.
func systemLanguages() []string {
	locale := cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"))
	var found []string
	for one := range strings.SplitSeq(cmp.Or(os.Getenv("LANGUAGE"), locale), ":") {
		one, _, _ = strings.Cut(one, ".")
		if one, _, _ = strings.Cut(one, "@"); one != "" && locale != "C" && locale != "POSIX" && one != "C" {
			found = append(found, one)
		}
	}
	return found
}

func (s settings) webUI(syncthing string) string {
	if s.WebUI != nil {
		return *s.WebUI
	}
	return syncthing
}

// saveSettings takes only what works.
func (s *Session) saveSettings(ctx context.Context, values map[string]any) error {
	next := readSettings()
	if tui, ok := values["tui"].(string); ok {
		next.TUI = strings.TrimSpace(tui)
		if _, _, err := findProgram(next.TUI); next.TUI != "" && err != nil {
			return err
		}
	}
	if webUI, ok := values["webUI"].(string); ok {
		address := ""
		if strings.TrimSpace(webUI) != "" {
			var err error
			if address, err = findPage(ctx, webUI); err != nil {
				return err
			}
		}
		next.WebUI = &address
		if address == s.State().Connection.WebURL {
			next.WebUI = nil // so that it follows when Syncthing moves
		}
	}
	if language, ok := values["language"].(string); ok {
		next.Language = language
	}
	if appearance, ok := values["appearance"].(string); ok && slices.Contains([]string{"", "light", "dark"}, appearance) {
		next.Appearance = appearance
	}
	text, _ := json.MarshalIndent(next, "", "  ")
	if err := os.MkdirAll(filepath.Dir(settingsPath()), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(settingsPath(), append(text, '\n'), 0o600); err != nil {
		return err
	}
	s.update(func(*State) { s.settings = next })
	return nil
}

// Check is what is wrong with a typed setting, and what else there is.
type Check struct {
	Error string   `json:"error"`
	Found []string `json:"found"`
}

func check(ctx context.Context, state State, q Question) Check {
	result := Check{Found: []string{}}
	var err error
	if q.ID == "webUI" {
		result.Found = append(result.Found, state.Connection.WebURL)
		_, err = findPage(ctx, q.Text)
	} else {
		for _, name := range knownTUIs {
			if _, _, err := findProgram(name); err == nil {
				result.Found = append(result.Found, name)
			}
		}
		_, _, err = findProgram(q.Text)
	}
	if strings.TrimSpace(q.Text) != "" && err != nil {
		result.Error = err.Error()
	}
	return result
}

// WebUIs are those that Syncthing can serve. It serves one at a time, always at
// the same address; "theme" is its word for which. Besides the ones it brings
// along, each directory in its GUI override directory is one.
type WebUIs struct {
	Known     []WebUI `json:"known"`
	Directory string  `json:"directory"`
}

// WebUI is a theme and what it is called here.
type WebUI struct {
	Theme string `json:"theme"`
	Label string `json:"label"`
}

func webUIs(ctx context.Context, client *syncthing.Client) (WebUIs, error) {
	var themes struct{ Themes []string }
	if err := client.GetPage(ctx, "themes.json", &themes); err != nil {
		return WebUIs{}, err
	}
	var paths struct {
		GUIAssets string `json:"guiAssets"`
	}
	if err := client.Get(ctx, "system/paths", nil, &paths); err != nil {
		return WebUIs{}, err
	}
	result := WebUIs{Known: []WebUI{}, Directory: paths.GUIAssets}
	for _, theme := range themes.Themes {
		result.Known = append(result.Known, WebUI{theme, webUILabel(theme)})
	}
	return result, nil
}

func webUILabel(theme string) string {
	switch {
	case theme == "default":
		return "Syncthing"
	case theme == "light" || theme == "dark" || theme == "black":
		return "Syncthing, " + theme
	case theme == "syncthing-omarchy" || strings.HasPrefix(theme, "syncshell-") && strings.HasSuffix(theme, "-themed"):
		return "Syncshell, colors of the desktop"
	case strings.HasPrefix(theme, "syncshell-") && strings.HasSuffix(theme, "-modern"):
		return "Syncshell"
	}
	return theme
}

// findPage returns the address of a web page that answers.
func findPage(ctx context.Context, text string) (string, error) {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "://") {
		text = "http://" + text
	}
	address, err := url.Parse(text)
	if err != nil || address.Host == "" || address.Scheme != "http" && address.Scheme != "https" {
		return "", errors.New("This is not the address of a web page")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return "", errors.New("This is not the address of a web page")
	}
	// Syncthing signs its certificate itself. Nothing secret is sent here.
	client := http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	if err != nil {
		return "", errors.New("Nothing answers at this address")
	}
	_ = response.Body.Close()
	return strings.TrimSuffix(address.String(), "/"), nil
}

// findProgram splits a command into its program, with the full path, and what
// it gets. The whole text can be a path with spaces, as copied from a file
// manager; with arguments, such a path needs quotes.
func findProgram(command string) (program string, arguments []string, err error) {
	words := splitWords(command)
	if len(words) == 0 {
		return "", nil, errors.New("No program is set")
	}
	whole := strings.TrimSpace(command)
	if program, err := lookUp(whole); err == nil && len(words) > 1 {
		return program, nil, nil
	}
	program, err = lookUp(words[0])
	return program, words[1:], err
}

func splitWords(text string) (words []string) {
	var word strings.Builder
	var quote rune
	begun := false
	for _, letter := range text {
		switch {
		case quote != 0 && letter == quote:
			quote = 0
		case quote == 0 && (letter == '"' || letter == '\'' && runtime.GOOS != "windows"):
			quote, begun = letter, true
		case quote == 0 && (letter == ' ' || letter == '\t'):
			if begun {
				words = append(words, word.String())
			}
			word.Reset()
			begun = false
		default:
			word.WriteRune(letter)
			begun = true
		}
	}
	if begun {
		words = append(words, word.String())
	}
	return words
}

// lookUp finds a program by its path or name. On Windows, LookPath also tries
// the endings of programs, like .exe.
func lookUp(name string) (string, error) {
	home, _ := os.UserHomeDir()
	if rest, ok := strings.CutPrefix(name, "~"); ok && (rest == "" || os.IsPathSeparator(rest[0])) {
		name = home + rest
	}
	if strings.ContainsRune(name, filepath.Separator) || strings.Contains(name, "/") {
		about, err := os.Stat(name)
		switch {
		case err != nil:
			return "", errors.New("There is no file " + name)
		case about.IsDir():
			return "", errors.New("This is a directory, not a program")
		case !filepath.IsAbs(name):
			return "", errors.New("Enter the full path")
		}
		if program, err := exec.LookPath(name); err == nil {
			return program, nil
		}
		return "", errors.New("This file is not a program")
	}
	if program, err := exec.LookPath(name); err == nil {
		return program, nil
	}
	// Apps that the desktop starts often do not get the PATH of the terminal.
	places := []string{filepath.Join(home, ".local", "bin"), filepath.Join(home, "go", "bin"), filepath.Join(home, ".cargo", "bin")}
	if runtime.GOOS != "windows" {
		places = append(places, "/opt/homebrew/bin", "/usr/local/bin")
	}
	for _, place := range places {
		if program, err := exec.LookPath(filepath.Join(place, name)); err == nil {
			return program, nil
		}
	}
	return "", errors.New(name + " was not found")
}

// openTUI starts the terminal app in a window of its own.
func openTUI(command, config, self string) error {
	program, arguments, err := findProgram(command)
	if err != nil {
		return errors.New(err.Error() + ". Choose another command in the settings")
	}
	if strings.TrimSuffix(filepath.Base(program), ".exe") == defaultTUI && len(arguments) == 0 {
		if config != "" {
			arguments = append(arguments, "-config", config)
		}
		if self != "" { // surely the same Syncthing
			arguments = append(arguments, "-expected-device-id", self)
		}
	}
	terminal, err := inTerminal(program, arguments)
	if err != nil {
		return err
	}
	if err := terminal.Start(); err != nil {
		return errors.New("The terminal could not be started")
	}
	go func() { _ = terminal.Wait() }()
	return nil
}

func inTerminal(program string, arguments []string) (*exec.Cmd, error) {
	words := append([]string{program}, arguments...)
	switch runtime.GOOS {
	case "windows":
		// "start" opens the terminal that is set in Windows.
		command := exec.Command("cmd.exe")
		rawCommand(command, windowsLine(words))
		return command, nil
	case "darwin":
		// A .command file opens in the terminal that is set for it, and needs no
		// permission to control another app.
		script, err := os.CreateTemp("", "syncshell-*.command")
		if err != nil {
			return nil, err
		}
		_, err = script.WriteString(macScript(words))
		if err := errors.Join(err, script.Chmod(0o700), script.Close()); err != nil {
			return nil, err
		}
		return exec.Command("open", script.Name()), nil
	}
	for _, terminal := range [][]string{{"omarchy-launch-tui"}, {"xdg-terminal-exec"}, {"x-terminal-emulator", "-e"}} {
		if _, err := exec.LookPath(terminal[0]); err == nil {
			command := exec.Command(terminal[0], slices.Concat(terminal[1:], words)...)
			detach(command)
			return command, nil
		}
	}
	return nil, errors.New("No terminal was found")
}

// windowsLine quotes everything: "start" takes the first quoted word as the
// title, and outside of quotes a & would begin another command.
func windowsLine(words []string) string {
	line := `cmd.exe /c start "Syncshell"`
	for _, word := range words {
		line += ` "` + strings.ReplaceAll(word, `"`, "") + `"`
	}
	return line
}

func macScript(words []string) string {
	line := "#!/bin/sh\nrm -- \"$0\"\nexec"
	for _, word := range words {
		line += " '" + strings.ReplaceAll(word, "'", `'\''`) + "'"
	}
	return line + "\n"
}
