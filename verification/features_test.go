// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package verification

import (
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestFeatureMap compares features.txt with the code and looks at its proofs.
// With -v it lists the gaps.
func TestFeatureMap(t *testing.T) {
	left, actions, proofs := ways(t), calls(t), readProofs(t)
	labels := maps.Clone(left)
	var class, feature string
	for number, line := range strings.Split(read(t, "features.txt"), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.HasPrefix(line, "  ") {
			class, feature, _ = strings.Cut(line, " ")
			if !strings.Contains("ABC", class) || !regexp.MustCompile(` \| (G\d+ ?)+$`).MatchString(feature) {
				t.Errorf("line %d: %q is no feature", number+1, line)
			}
			continue
		}
		way, proof := strings.TrimSpace(line), ""
		if at := strings.LastIndex(way, " = "); at > 0 { // a handler can have one, too
			way, proof = way[:at], way[at+3:]
		}
		if name, call := strings.CutPrefix(way, "call "); call {
			if !actions[name] {
				t.Errorf("%s: the core has no %s", feature, name)
			}
			delete(actions, name)
		} else {
			if _, known := labels[way]; !known {
				t.Errorf("%s: %s is gone", feature, way)
			}
			delete(left, way)
		}
		why, gap := strings.CutPrefix(proof, "gap: ")
		switch {
		case gap:
			t.Logf("gap: %s %s: %s", class, way, why)
		case proof == "" && class != "C":
			t.Errorf("%s: %s has no proof and no reason", feature, way)
		case proof != "":
			for name := range strings.SplitSeq(proof, "; ") {
				if problem := proofs.lack(class, name, labels[way]); problem != "" {
					t.Errorf("%s: %s: %q %s", feature, way, name, problem)
				}
			}
		}
	}
	for _, way := range slices.Sorted(maps.Keys(left)) {
		t.Errorf("features.txt lacks %q", way)
	}
	for _, name := range slices.Sorted(maps.Keys(actions)) {
		t.Errorf("features.txt lacks the call %s", name)
	}
}

// proofs are the checks of the click test and the tests of the core, by name.
type proofs struct {
	checks, tests map[string]string
	clicks        string // the whole click test
}

var (
	check     = regexp.MustCompile(`(?m)^\s*(?:\w+ = )?wait\(f?"([^"]+)",(.*(?:\n\s{8,}.*)*)`)
	goTest    = regexp.MustCompile(`(?m)^func (Test\w+)\(`)
	looksDeep = regexp.MustCompile(`laptop\.|\(laptop\)|server\.|phone\.|all_of\(|\.exists\(\)|\.exists\b|read_text\(\)|\.poll\(\)`)
	realWorld = regexp.MustCompile(`:?= start\(t, |newComputer\(t\)|os\.ReadFile\(|readSettings\(\)`)
)

func readProofs(t *testing.T) proofs {
	t.Helper()
	found := proofs{checks: map[string]string{}, tests: map[string]string{}, clicks: read(t, "../tests/gui.py")}
	for _, one := range check.FindAllStringSubmatch(found.clicks, -1) {
		found.checks[one[1]] += one[2] + "\n"
	}
	// The one check that stands in a loop, with the names of its links.
	for _, name := range []string{"TUI", "Documentation", "Website"} {
		found.checks[name+" opens our website"] = found.checks["{name} opens our website"]
	}
	files, err := filepath.Glob("../core/session/*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		source := read(t, path)
		starts := goTest.FindAllStringSubmatchIndex(source, -1)
		for _, at := range starts {
			body, _, _ := strings.Cut(source[at[0]:], "\n}\n")
			found.tests[source[at[2]:at[3]]] = body
		}
	}
	return found
}

// lack says what is missing for a proof, or "".
func (p proofs) lack(class, name, label string) string {
	if strings.HasPrefix(name, "Test") {
		body, ok := p.tests[name]
		if !ok {
			return "is gone"
		}
		if class == "A" && !realWorld.MatchString(body) {
			return "does not look at a real Syncthing or the disk"
		}
		return ""
	}
	source, ok := p.checks[name]
	if !ok {
		return "is gone"
	}
	if class == "A" && !looksDeep.MatchString(source) {
		return "does not look at Syncthing or the disk"
	}
	if label != "" && !strings.Contains(p.clicks, `"`+label) {
		return "is there, but nothing in tests/gui.py goes to " + label
	}
	return ""
}
