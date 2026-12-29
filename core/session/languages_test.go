// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

package session

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const page = "../../wails/frontend/src/"

// Texts that nobody has to translate: names, and what only goes to a program.
var sameEverywhere = regexp.MustCompile(`^([KMGT]iB|Syncthing|Syncshell|LDAP|TUI|Web UI|HTTPS|QR|Backend:|(Config|Device|Folder|Local|Pending|Remote|State|Download)[A-Z]\w+|Unknown (action|question) Xyz|unexpected certificate|Library/.*|.*Xyz['"\n]|(\.\.\./|\n)?Xyz|Arrow|X-API-Key.*|Content-Type|.*(cmd\.exe|do script|tell application|osascript|/c start).*)$`)

// Pieces of texts that are only whole on the screen, where the catalog has them.
var pieces = []string{"Changed only here: ", "Unexpected: ", "Failed", "Changed only here",
	"3 files in 3 folders on this device. Ignored files and old versions are not in it"}

// english has every text and where it stands, for whoever translates.
func english(t *testing.T) map[string]string {
	var places map[string]map[string]string
	readJSON(t, page+"languages/en.json", &places)
	all := map[string]string{}
	for place, texts := range places {
		for text := range texts {
			if all[text] != "" {
				t.Errorf("%q is there twice", text)
			}
			all[text] = place
		}
	}
	notes := map[string]string{}
	readJSON(t, page+"notes.json", &notes)
	for name, text := range notes {
		all[text] = name
	}
	return all
}

func readJSON(t *testing.T, path string, into any) {
	source, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(source, into)
	}
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

var placeholder = regexp.MustCompile(`{\w+}`)

// finds tells whether the page would find a template for a text.
func finds(all map[string]string, text string) bool {
	if all[text] != "" || strings.Trim(text, " ") == "" || text == "Xyz" {
		return true
	}
	if strings.Contains(text, "\n") {
		return !slices.ContainsFunc(strings.Split(text, "\n"), func(line string) bool { return !finds(all, line) })
	}
	for key := range all {
		if !strings.Contains(key, "{") {
			continue
		}
		parts := placeholder.Split(key, -1)
		for at, part := range parts {
			parts[at] = regexp.QuoteMeta(part)
		}
		if regexp.MustCompile("^" + strings.Join(parts, ".+") + "$").MatchString(text) {
			return true
		}
	}
	return false
}

// What the core says. An example stands for whatever it puts in.
func TestEveryTextOfTheCoreCanBeTranslated(t *testing.T) {
	all := english(t)
	files, _ := filepath.Glob("*.go")
	more, _ := filepath.Glob("../syncthing/*.go")
	for _, name := range append(files, more...) {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.ImportSpec, *ast.Field:
				return false
			case *ast.CallExpr: // what is only compared or looked for
				if called, ok := node.Fun.(*ast.SelectorExpr); ok {
					if from, ok := called.X.(*ast.Ident); ok && slices.Contains([]string{"strings", "slices", "exec", "client", "regexp"}, from.Name) && called.Sel.Name != "Join" {
						return false
					}
				}
			case ast.Expr:
				text, fixed := example(node)
				if !fixed {
					return true
				}
				if regexp.MustCompile(`^\W*[A-Z][a-z]|[a-z]{2} [a-z]`).MatchString(text) && !sameEverywhere.MatchString(text) && !slices.Contains(pieces, text) && !finds(all, strings.TrimSpace(text)) {
					t.Errorf("%s: %q", set.Position(node.Pos()), text)
				}
				return false
			}
			return true
		})
	}
}

// example is what a text could look like. fixed: at least a part of it is always
// the same.
func example(node ast.Expr) (text string, fixed bool) {
	switch node := node.(type) {
	case *ast.BasicLit:
		if node.Kind == token.STRING {
			text, _ := strconv.Unquote(node.Value)
			return text, regexp.MustCompile(`[A-Za-z]{2}`).MatchString(text)
		}
	case *ast.BinaryExpr:
		if node.Op == token.ADD {
			a, fixedA := example(node.X)
			b, fixedB := example(node.Y)
			return a + b, fixedA || fixedB
		}
	case *ast.CallExpr:
		if called, ok := node.Fun.(*ast.Ident); ok {
			switch called.Name {
			case "count":
				noun, _ := example(node.Args[1])
				return "3 " + noun + "s", false
			case "need":
				return "3 items, 3.4 GiB", false
			case "size":
				return "3.4 GiB", false
			}
		}
	}
	return "Xyz", false
}

var (
	quoted   = regexp.MustCompile(`'((?:[^'\\\n]|\\.)*)'`)
	sentence = regexp.MustCompile(`^[A-Z][a-z]+( |$|\?|\.)|[a-z]{2} [a-z]{2}`)
	between  = regexp.MustCompile(`(?:[^=]>|})([^<>{}()=;]*[A-Za-z]{2}[^<>{}()=;]*)</`)
	// Class names, keys and the words that the core and the page compare.
	notText = regexp.MustCompile(`^(Arrow\w+|Page(Up|Down)|Home|End|Enter|Escape|Tab|Shift|(half|link|status|dot|card|toast|version|icon|name|menu|rates|small|details|app)\b.*|dialog .*|main .*|.*\.search input.*|Content.*|Fragment)$`)
)

// What the page says itself.
func TestEveryTextOfThePageCanBeTranslated(t *testing.T) {
	all := english(t)
	files, _ := filepath.Glob(page + "*.js*")
	for _, name := range files {
		source, _ := os.ReadFile(name)
		if strings.HasSuffix(name, ".json") || strings.HasSuffix(name, "i18n.js") {
			continue
		}
		for number, line := range strings.Split(string(source), "\n") {
			if code := strings.TrimSpace(line); strings.HasPrefix(code, "//") || strings.HasPrefix(code, "import ") {
				continue
			}
			for _, found := range quoted.FindAllStringSubmatch(line, -1) {
				text := strings.ReplaceAll(found[1], `\'`, "'")
				if sentence.MatchString(text) && !notText.MatchString(text) && !sameEverywhere.MatchString(text) && all[text] == "" {
					t.Errorf("%s:%d: %q", filepath.Base(name), number+1, text)
				}
			}
			if strings.Contains(line, "rich(") {
				continue
			}
			for _, found := range between.FindAllStringSubmatch(line, -1) {
				if !sameEverywhere.MatchString(strings.TrimSpace(found[1])) {
					t.Errorf("%s:%d: %q is not translated", filepath.Base(name), number+1, found[1])
				}
			}
		}
	}
}

// How many forms a whole number needs in each language, besides "other".
var forms = map[string][]string{
	"ar": {"zero", "one", "two", "few", "many"}, "be": {"one", "few", "many"}, "ru": {"one", "few", "many"}, "uk": {"one", "few", "many"},
	"bn": {"one"}, "de": {"one"}, "hi": {"one"}, "tr": {"one"}, "ur": {"one"},
	"es": {"one", "many"}, "fr": {"one", "many"}, "it": {"one", "many"}, "pt-BR": {"one", "many"},
	"id": nil, "zh-CN": nil, "zh-TW": nil,
}

func TestEveryLanguageIsComplete(t *testing.T) {
	all := english(t)
	marks := regexp.MustCompile(`{\w+}|</?\w>`)
	of := func(text string) []string { return slices.Sorted(slices.Values(marks.FindAllString(text, -1))) }
	for language, needed := range forms {
		t.Run(language, func(t *testing.T) {
			texts := map[string]any{}
			readJSON(t, page+"languages/"+language+".json", &texts)
			for text := range all {
				switch found := texts[text].(type) {
				case string:
					if strings.TrimSpace(found) == "" || !slices.Equal(of(text), of(found)) {
						t.Errorf("%q: %q", text, found)
					}
				case map[string]any:
					for _, form := range append(needed, "other") {
						one, _ := found[form].(string)
						if one == "" || !slices.Equal(of(text), of(one)) && !slices.Equal(of(strings.Replace(text, "{n}", "", 1)), of(one)) {
							t.Errorf("%q, %s: %q", text, form, one)
						}
					}
				default:
					t.Errorf("%q is missing", text)
				}
				delete(texts, text)
			}
			for _, text := range slices.Sorted(maps.Keys(texts)) {
				t.Errorf("%q is not used any more", text)
			}
		})
	}
}
