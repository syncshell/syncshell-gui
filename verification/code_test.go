// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

// Package verification holds the promises of the app and what checks them.
//
//	G1   A change runs once, also after a double click or a second Return
//	G2   Every change ends with a result that the user sees
//	G3   A partly saved form says what was saved; no typed text gets lost
//	G4   A question stays until it is answered; only its own result ends it
//	G5   Nothing is removed or overwritten without a yes, and the yes hits
//	     exactly what the question named
//	G6   Cancel means that nothing happens, or the app says it was too late
//	G7   No state looks better than what is known: "Loading", "Unknown"
//	G8   Every page, dialog and form can be left with Escape, and a lost
//	     connection is tried again
//	G9   Waiting ends: for a restart, a first start, a save
//	G10  A newer change made elsewhere is never overwritten
//	G11  Everything works with the keyboard alone, the focus is never lost, and
//	     screen readers get name, state and focus
//
// The models in models/ check them for every order of events, and
// `go test -tags models ./verification` runs them. `go test ./verification`
// fails when a function changed that a model describes. Then:
//
//  1. Read the function and the action of the model that names it.
//  2. If the model still says what the code does, nothing else is needed.
//     Otherwise change the model from the code, before running it. A rule
//     changes only when the promise to the user did.
//  3. Run the models. A broken rule is a model that no longer matches, or a bug:
//     repeat its path in a test of the app before you decide.
//  4. New behavior needs a planted mistake that breaks its rule.
//  5. `go test ./verification -update` notes that both were compared. Never run
//     it only to make the test pass.
package verification

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "the models were compared with the code as it is now")

type model struct {
	name     string
	code     []string          // the functions it describes, those of the page as file:name
	mistakes map[string]string // planted mistake -> the rule that it breaks
	known    map[string]string // exception left on purpose -> the rule that it breaks
}

var models = []model{
	{"Changes", []string{
		"main.jsx:run", "lists.jsx:Form", "dialogs.jsx:Dialogs", "dialogs.jsx:Question", "settings.jsx:save",
		"questions.js:questions", "Session.Do", "run", "restore",
	}, map[string]string{
		"SavesTwice":      "G1_OneSaveAtATime",
		"SettingsTwice":   "G1_OneSaveAtATime",
		"ErrorIgnored":    "G2_EveryResultIsSeen",
		"OnlyInDialog":    "G2_EveryResultIsSeen",
		"HalfwaySilent":   "G3_PartlySavedIsSaid",
		"AnyAnswerCloses": "G4_QuestionStays",
		"SavedClosesAny":  "G4_QuestionStays",
		"NoQuestion":      "G5_OnlyAfterAYes",
		"ActsOnChosen":    "G5_HitsWhatWasNamed",
	}, map[string]string{
		"SecondTryTwice":   "G1_AddedOnce",
		"TypedWhileSaving": "G3_NothingTypedIsLost",
		"CancelTooLate":    "G6_CancelMeansNothing",
	}},
	{"Link", []string{
		"Session.Run", "Session.follow", "pollEvents", "pollConnections", "data.load", "data.apply", "data.forget",
		"Session.publish", "Session.update",
	}, map[string]string{
		"NamesLookKnown":   "G7_OnlyWhatWasRead",
		"DeafWhileLoading": "G7_ALossIsNoticed",
		"NoHeartbeat":      "G7_ALossIsNoticed",
		"GapIgnored":       "G7_NewsAreShown",
		"NoRetry":          "G8_KeepsTrying",
	}, map[string]string{
		"OneReadFailed": "G9_LoadingEnds",
	}},
	{"Offer", []string{
		"data.requests", "addFolder", "editFolder", "members", "ignore", "main.jsx:accept", "forms.jsx:FolderForm",
	}, map[string]string{
		"CardStays":           "G2_TheCardGoes",
		"CardNeverComes":      "G2_TheOfferIsSeen",
		"IgnoreOnlyDismisses": "G5_IgnoredIsForGood",
		"AddsAgain":           "G10_TheirFolderStays",
	}, map[string]string{
		"OfferChanges":       "G5_OnlyWhatIsOffered",
		"JustAddedElsewhere": "G10_TheirFolderStays",
	}},
	{"FirstStart", []string{
		"Session.firstStart", "Session.startFirst", "startSyncthing",
	}, map[string]string{
		"StartsTwice":  "G1_StartedOnce",
		"StartsItself": "G5_OnlyAfterAClick",
		"GivesUp":      "G7_RunningMeansConnected",
		"WaitsForEver": "G9_StartingEnds",
	}, nil},
}

const compared = "compared.txt"

// TestModelsDescribeTheCode fails when a function changed that a model
// describes: until somebody compares the two, the model proves nothing.
func TestModelsDescribeTheCode(t *testing.T) {
	functions := functionSums(t, "../core/session")
	pageSums(t, "../wails/frontend/src", functions)
	var now strings.Builder
	for _, model := range models {
		for _, name := range model.code {
			sum, ok := functions[name]
			if !ok {
				t.Errorf("model %s describes %s, which is gone", model.name, name)
			}
			fmt.Fprintf(&now, "%s %s %s\n", sum, model.name, name)
		}
	}
	if *update {
		if err := os.WriteFile(compared, []byte(now.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	known := make(map[string]bool)
	for line := range strings.Lines(read(t, compared)) {
		known[line] = true
	}
	for line := range strings.Lines(now.String()) {
		if !known[line] {
			fields := strings.Fields(line)
			t.Errorf("%s changed: compare it with the model %s, then run go test ./verification -update", fields[2], fields[1])
		}
	}
}

// functionSums returns a checksum of every function of a package without its
// comments. Methods are "type.name".
func functionSums(t *testing.T, directory string) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(directory, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	sums := make(map[string]string)
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok {
				continue
			}
			var text bytes.Buffer
			if err := printer.Fprint(&text, token.NewFileSet(), function); err != nil {
				t.Fatal(err)
			}
			sums[functionName(function)] = sum(text.String())
		}
	}
	return sums
}

func functionName(function *ast.FuncDecl) string {
	if function.Recv == nil {
		return function.Name.Name
	}
	receiver := function.Recv.List[0].Type
	if pointer, ok := receiver.(*ast.StarExpr); ok {
		receiver = pointer.X
	}
	return receiver.(*ast.Ident).Name + "." + function.Name.Name
}

var (
	pageFunction = regexp.MustCompile(`^( *)(?:export )?(?:const|function) (\w+)`)
	pageComment  = regexp.MustCompile(`(^|\s)//.*`)
)

// pageSums adds those of the page as "file:name". A function ends at the first
// line that is not deeper than its first one.
func pageSums(t *testing.T, directory string, sums map[string]string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(directory, "*.js*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		lines := strings.Split(read(t, path), "\n")
		for first, line := range lines {
			start := pageFunction.FindStringSubmatch(line)
			if start == nil {
				continue
			}
			var text strings.Builder
			for at := first; at < len(lines); at++ {
				code := strings.TrimRight(pageComment.ReplaceAllString(lines[at], ""), " ")
				if code == "" {
					continue
				}
				text.WriteString(code + "\n")
				deep := len(code) - len(strings.TrimLeft(code, " "))
				if deep <= len(start[1]) && (at > first || strings.HasSuffix(code, ";")) {
					break
				}
			}
			sums[filepath.Base(path)+":"+start[2]] = sum(text.String())
		}
	}
}

func sum(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))[:12] }

func read(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Git on Windows may have given the file other line ends.
	return strings.ReplaceAll(string(text), "\r\n", "\n")
}
