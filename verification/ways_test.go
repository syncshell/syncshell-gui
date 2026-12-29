// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package verification

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ways reads from the page what a user can click, as "file handler", with the
// label if it is always the same, and what they can type, choose, double click or
// drag, as "file event handler". From the list of keys it reads "key Name".
func ways(t *testing.T) map[string]string {
	t.Helper()
	found := make(map[string]string)
	files, err := filepath.Glob("../wails/frontend/src/*.jsx")
	if err != nil || len(files) == 0 {
		t.Fatal("no page", err)
	}
	for _, path := range files {
		name, source := filepath.Base(path), read(t, path)
		inButton := make(map[int]bool)
		for _, start := range element.FindAllStringIndex(source, -1) {
			tag, rest := attributes(source[start[1]:])
			for at := range tag {
				inButton[start[1]+at] = true
			}
			handler := ""
			for _, on := range []string{"onClick=", "onPress(", "type=\"submit\""} {
				if _, after, ok := strings.Cut(tag, on); ok && handler == "" {
					handler = "submit"
					if on != "type=\"submit\"" {
						handler = braces(after)
					}
				}
			}
			if handler == "" {
				continue // the button itself, in parts.jsx
			}
			text := ""
			if label := fixedLabel.FindStringSubmatch(tag); label != nil {
				text = label[1]
			} else if words := fixedText.FindStringSubmatch(rest); words != nil && !strings.HasSuffix(tag, "/") {
				text = strings.TrimSpace(words[1])
			}
			found[name+" "+handler] = text
		}
		// Fields, and what a click alone does not do.
		for _, at := range otherWays.FindAllStringSubmatchIndex(source, -1) {
			if handler := braces(source[at[2]:]); handler != "" && !(source[at[2]:at[3]] == "Click" && inButton[at[2]]) {
				found[name+" "+source[at[2]:at[3]]+" "+handler] = ""
			}
		}
		for _, one := range menuEntry.FindAllStringSubmatch(source, -1) {
			found[name+" menu "+one[2]] = one[1]
		}
	}
	_, list, _ := strings.Cut(read(t, "../wails/frontend/src/keys.js"), "export const help = [")
	list, _, _ = strings.Cut(list, "\n];")
	for _, one := range helpEntry.FindAllStringSubmatch(list, -1) {
		found["key "+one[1]] = ""
	}
	return found
}

var (
	element    = regexp.MustCompile(`<(?:Button|IconButton|button)\b`)
	fixedLabel = regexp.MustCompile(`(?:aria-label|label)="([^"]+)"`)
	fixedText  = regexp.MustCompile(`^\s*([A-Z][\w& ]+?)\s*</`)
	otherWays  = regexp.MustCompile(`\bon(Click|Input|Change|DblClick|ContextMenu|PointerDown)=`)
	menuEntry  = regexp.MustCompile(`\{entry\('([^']+)', '([^']+)'`)
	helpEntry  = regexp.MustCompile(`(?m)^  \['([^']+)'`)
	space      = regexp.MustCompile(`\s+`)
)

// attributes splits behind the start tag, whose > can also be in a handler.
func attributes(source string) (tag, rest string) {
	deep := 0
	for at, letter := range source {
		switch letter {
		case '{':
			deep++
		case '}':
			deep--
		case '>':
			if deep == 0 {
				return source[:at], source[at+1:]
			}
		}
	}
	return source, ""
}

// braces returns the first {...} without the arrow in front, on one line.
func braces(source string) string {
	deep, first := 0, strings.Index(source, "{")
	for at, letter := range source {
		switch letter {
		case '{':
			deep++
		case '}':
			if deep--; deep == 0 {
				code := space.ReplaceAllString(source[first+1:at], " ")
				if _, body, arrow := strings.Cut(code, "=> "); arrow {
					code = body
				}
				return strings.TrimSpace(code)
			}
		}
	}
	return ""
}

// calls are the actions and questions of the core.
func calls(t *testing.T) map[string]bool {
	t.Helper()
	found := make(map[string]bool)
	for path, functions := range map[string][]string{
		"../core/session/actions.go": {"func (s *Session) Do(", "func run("}, "../core/session/ask.go": {"func (s *Session) Ask("},
	} {
		for _, function := range functions {
			_, body, ok := strings.Cut(read(t, path), "\n"+function)
			if !ok {
				t.Fatalf("%s has no %s", path, function)
			}
			body, _, _ = strings.Cut(body, "\n}")
			for _, one := range caseName.FindAllStringSubmatch(body, -1) {
				found[one[1]] = true
			}
		}
	}
	found["start-syncthing"] = true // an if, not a case
	return found
}

var caseName = regexp.MustCompile(`(?m)^\t(?:case|if name ==) "([^"]+)"`)
