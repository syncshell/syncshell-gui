// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package verification

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The core and the page only agree by the names of fields. A wrong one is no
// error anywhere: the core ignores it, and the page shows nothing.
func TestThePageAndTheCoreUseTheSameNames(t *testing.T) {
	core, page := "", ""
	for path, text := range map[string]*string{"../core/session/*.go": &core, "../wails/frontend/src/*.js*": &page} {
		files, _ := filepath.Glob(path)
		for _, file := range files {
			if !strings.HasSuffix(file, "_test.go") {
				*text += read(t, file) + "\n"
			}
		}
	}
	tags := map[string][]string{}
	tag := regexp.MustCompile("`json:\"(\\w+)")
	for _, one := range regexp.MustCompile(`(?ms)^type (\w+) struct \{\n(.*?)^\}`).FindAllStringSubmatch(core, -1) {
		for _, name := range tag.FindAllStringSubmatch(one[2], -1) {
			tags[one[1]] = append(tags[one[1]], name[1])
		}
	}

	// What the page sends: run('x', { a, b: c }), does: ['x', { a }, done].
	sent := 0
	for _, one := range regexp.MustCompile(`(ask|act|run|save|does:)\s*[(\[]'[\w.-]+', \{([^{}]*)\}`).FindAllStringSubmatch(page, -1) {
		to := "Args"
		if one[1] == "ask" {
			to = "Question"
		}
		for _, field := range strings.Split(one[2], ",") {
			name, _, _ := strings.Cut(strings.TrimSpace(field), ":")
			if name == "" {
				continue
			}
			if sent++; !slices.Contains(tags[to], name) {
				t.Errorf("the page sends %q, which %s does not have: %s", name, to, one[0])
			}
		}
	}
	if sent < 30 {
		t.Errorf("only %d names found, so this tests little", sent)
	}

	// What it gets, as one.name or taken apart with { name }.
	for kind, names := range tags {
		if slices.Contains([]string{"Args", "Question", "settings", "transfer"}, kind) {
			continue
		}
		for _, name := range names {
			if !regexp.MustCompile(`\.` + name + `\b|\{[^{}()]*\b` + name + `\b[^{}()]*\}\)? (=|=>) |\(\{[^()]*\b` + name + `\b[^()]*\}`).MatchString(page) {
				t.Errorf("the page never looks at %s.%s", kind, name)
			}
		}
	}
}
