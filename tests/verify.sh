#!/bin/bash
# verify.sh [--long]: every check, and one table that says what each one covers
# and how it went. --long adds random use for ten minutes and the click test in
# a real window. BOMBADIL is a directory with node_modules for the browser.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
long=false; [ "${1:-}" = --long ] && long=true
# Short, because the path of a socket has at most 108 letters.
export TMPDIR=${TMPDIR:-${XDG_CACHE_HOME:-$HOME/.cache}/sdt}; mkdir -p "$TMPDIR"
out=$(mktemp -d "$TMPDIR/verify.XXXX") || exit 1
trap 'rm -rf "$out"' EXIT
export out
names=()

# check NAME COVERS SECONDS COMMAND...: runs beside the others, until its time is up.
check() {
  local name=$1 covers=$2 limit=$3; shift 3
  names+=("$name"); echo "$covers" > "$out/$name.covers"
  { SECONDS=0; if limited "$limit" "$@" > "$out/$name" 2>&1; then echo ok; else echo FAILED; fi > "$out/$name.result"
    echo "$SECONDS" > "$out/$name.time"; } &
}
limited() { export -f "$2" 2> /dev/null; timeout --kill-after=10 $(($1 * ${PATIENCE:-1})) bash -c '"$@"' _ "${@:2}"; }

formatting() { local files; files=$(gofmt -l core wails tests verification); echo "$files"; [ -z "$files" ]; }
vet() { go vet ./core/... ./wails ./tests/... ./verification && go vet -tags models ./verification; }
core() { go test -count=1 -race -parallel 6 -skip TestRandomUse ./core/...; }
random_cases() { go test -count=1 -run TestRandomUse ./core/session -use 20s; }
feature_map() { go test -count=1 -v -run TestFeatureMap ./verification; }
code() { go test -count=1 -run TestModelsDescribeTheCode ./verification; }
models() { command -v java > /dev/null || { echo "needs Java 11 or later"; return 1; }; go test -count=1 -parallel 4 -tags models -run 'TestModels$' ./verification; }
random_core() { go test -count=1 -timeout 15m -run TestRandomUse ./core/session -use 10m; }
random_page() { tests/browser/run.sh 10m; }
window() { make BUILD="$out/build" build-wails build-fixture && python3 -I tests/gui.py "$out/build/bin/syncshell-wails" "$out/shots"; }

check formatting "style" 60 formatting
check vet "suspicious code" 120 vet
check core "every action against real Syncthings" 170 core
check random-cases "G1-G10, 20 s of random use of the core" 120 random_cases
check feature-map "every button, key, action and question" 60 feature_map
check code "the models describe the code of today" 60 code
check models "G1-G10 for every order of events" 170 models
wait
if $long; then
  check random-core "G1-G10, ten minutes of the core" 900 random_core
  wait
  check random-page "the page in a browser, ten minutes" 900 random_page
  wait
  check window "clicks in a real window, results in Syncthing" 900 window
  wait
fi

failed=0
for name in "${names[@]}"; do
  [ "$(cat "$out/$name.result")" = ok ] && continue
  failed=1; printf '== %s\n' "$name"
  # The reasons first: a state that is printed whole would push them out.
  grep -E '^ *--- FAIL|_test\.go:[0-9]+:|^panic:|violated|^FAIL .|Error: ' "$out/$name" | cut -c1-400 | head -20
  echo ...; grep -vE '^(ok|PASS|FAIL|=== )|no test files|gap: ' "$out/$name" | cut -c1-400 | tail -20
done
printf '\n%-14s %-46s %-7s %s\n' check covers result seconds
for name in "${names[@]}"; do
  printf '%-14s %-46s %-7s %s\n' "$name" "$(cat "$out/$name.covers")" "$(cat "$out/$name.result")" "$(cat "$out/$name.time")"
done
$long || echo "not run: ten minutes of random use, and the window (make verify-long)"
sed -n 's/.*gap: \([AB]\) /gap in class \1: /p' "$out/feature-map"
exit $failed
